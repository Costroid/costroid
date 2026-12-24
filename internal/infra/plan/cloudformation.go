package plan

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/infra/mappings"
)

// AWSCloudFormation is the provider of a resource of a change set whose type
// CloudFormationTypes does not list, and aws the one the mappings of AWS are
// written for.
const (
	AWSCloudFormation = "aws/cloudformation"
	aws               = "hashicorp/aws"
)

// CloudFormationTypes is the file, among the mapping files, that says which
// type of the aws provider a CloudFormation type is and which of its
// properties state the attributes.
const CloudFormationTypes = "aws/cloudformation/types.yaml"

// cloudFormationSchema is the version of the format of CloudFormationTypes.
const cloudFormationSchema = "costroid.cloudformation/v1"

// awsSchema is the file that says of what kind each attribute of the aws
// provider is. A change set writes a number and a yes or a no as texts.
const awsSchema = "aws/schema.json"

// nestedStack is the type of a stack in another.
const nestedStack = "AWS::CloudFormation::Stack"

// customResource is the type of a resource that a function or a topic of the
// template's author makes, which the template may give a name of its own, as
// Custom::Seed.
const customResource = "AWS::CloudFormation::CustomResource"

// CloudFormation is what a change set states of a resource.
type CloudFormation struct {
	// Type is the CloudFormation type, as AWS::EC2::EIP.
	Type string
	// Construct is the path of the construct that makes the resource, which
	// the CDK writes into the template, empty when no template states one.
	Construct string
	Body
}

// Stacks is what a plan states beside its resources when it is of change sets.
type Stacks struct {
	// Untold are the stacks whose change set has no template beside it and
	// resources that name another a price may read, which it does not tell.
	Untold []string
	// Rest says a change set may leave out resources that stay as they are.
	Rest bool
	// Secret are the stacks whose change set leaves out nothing but resources
	// that a secret parameter decides on.
	Secret []Secret
}

// Whole says the change sets list every resource of their templates, as those
// of new stacks do, so that no resource of theirs is left out of the plan.
func (s *Stacks) Whole() bool {
	return !s.Rest && len(s.Secret) == 0
}

// Secret is a stack of which the change set does not tell whether it has some
// resources, because their conditions read parameters whose values it masks.
type Secret struct {
	Stack string
	// Resources are the logical ids of those resources, and Parameters the
	// names of the parameters.
	Resources, Parameters []string
}

// ErrUnchanged is a file of change sets that hold no change: the templates
// change nothing in their stacks.
var ErrUnchanged = errors.New("the change set holds no change, so it has nothing to price")

// cloudFormationType is the form of a CloudFormation type: AWS's, one of the
// registry, a module's or a custom one.
var cloudFormationType = regexp.MustCompile(`^[A-Za-z0-9]{2,64}(::[A-Za-z0-9_@-]{1,64}){1,3}$`)

// cloudFormationTypes reads CloudFormationTypes once, by the names of the
// types in lower case, as readTypes answers them.
var cloudFormationTypes = sync.OnceValues(func() (map[string]azapiType, error) {
	text, err := fs.ReadFile(mappings.Files, CloudFormationTypes)
	if err != nil {
		return nil, err
	}
	types, err := readTypes(text, CloudFormationTypes, cloudFormationSchema, cloudFormationType, "aws_")
	if err != nil {
		return nil, err
	}
	schema, err := fs.ReadFile(mappings.Files, awsSchema)
	if err != nil {
		return nil, err
	}
	var kinds struct {
		Types map[string]struct {
			Paths map[string]string `json:"paths"`
		} `json:"types"`
	}
	if err := json.Unmarshal(schema, &kinds); err != nil {
		return nil, fmt.Errorf("%s: %w", awsSchema, err)
	}
	texts, err := jsonTexts()
	if err != nil {
		return nil, err
	}
	for _, of := range types {
		of.each(func(t azapiType) {
			paths := map[string]string{}
			for _, as := range t.makes() {
				maps.Copy(paths, kinds.Types[as].Paths)
				addKinds(paths, "", texts[as].Settings)
			}
			setKinds(t.Settings, "", paths)
		})
	}
	return types, nil
})

// each calls do with the type and with each it holds.
func (t azapiType) each(do func(azapiType)) {
	do(t)
	for _, own := range t.Also {
		own.each(do)
	}
}

// setKinds gives each setting the kind of its attribute, which paths states.
func setKinds(settings map[string]azapiSetting, under string, paths map[string]string) {
	for name, setting := range settings {
		path := under + indexes.ReplaceAllString(name, "[]")
		switch kind := paths[path]; {
		case setting.Items != nil:
			setKinds(setting.Items, path+"[].", paths)
		case slices.Contains([]string{"number", "bool", "string"}, kind):
			setting.kind = kind
		}
		settings[name] = setting
	}
}

// changeSet is the part of what describe-change-set answers that this package
// reads.
type changeSet struct {
	ChangeSetID string `json:"ChangeSetId"`
	StackID     string `json:"StackId"`
	StackName   string `json:"StackName"`
	Status      string `json:"Status"`
	Reason      string `json:"StatusReason"`
	Created     string `json:"CreationTime"`
	NextToken   string `json:"NextToken"`
	Changes     []struct {
		Change *stackChange `json:"ResourceChange"`
	} `json:"Changes"`
	Parameters []stackParameter `json:"Parameters"`

	region string
	// template is the template beside the change set, nil without one.
	template map[string]any
	// in is the change set of the stack this one is nested in, and as its
	// name there.
	in *changeSet
	as string
	// nested are the change sets of the stacks nested in this one, by their
	// names in it.
	nested map[string]*changeSet
	// listed holds the resources the change set names, by their logical ids.
	listed map[string]*Resource
	// stays holds the resources of the template that the change set does not
	// name and one it names refers to, by their logical ids.
	stays map[string]*Resource
	// conditions are those of the template that are worked out, by their names.
	conditions map[string]truth
}

// stackParameter is a parameter of the stack. CloudFormation masks the value
// of one that is declared NoEcho, and Resolved is that of one kept in the
// Parameter Store. Either is nil where the change set does not state it.
type stackParameter struct {
	Key      string  `json:"ParameterKey"`
	Value    *string `json:"ParameterValue"`
	Resolved *string `json:"ResolvedValue"`
}

// stackChange is one resource of a change set.
type stackChange struct {
	PolicyAction string `json:"PolicyAction"`
	Action       string `json:"Action"`
	Replacement  string `json:"Replacement"`
	LogicalID    string `json:"LogicalResourceId"`
	PhysicalID   string `json:"PhysicalResourceId"`
	Type         string `json:"ResourceType"`
	ChangeSetID  string `json:"ChangeSetId"`
	Before       string `json:"BeforeContext"`
	After        string `json:"AfterContext"`
	Details      []struct {
		Target struct {
			Name string `json:"Name"`
			Path string `json:"Path"`
		} `json:"Target"`
		Source string `json:"ChangeSource"`
	} `json:"Details"`
}

// ofCloudFormation says a file is what the AWS CLI writes of a change set, or
// a template: the first of its keys that only one of the two forms has tells.
func ofCloudFormation(data []byte) bool {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		// A template may be YAML.
		return yamlTemplate.Match(data)
	}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return false
		}
		switch key {
		case "Changes", "ChangeSetName", "ChangeSetId", "StackId", "TemplateBody", "StagesAvailable", "AWSTemplateFormatVersion", "Resources":
			return true
		case "format_version", "resource_changes", "planned_values":
			return false
		}
		var skip json.RawMessage
		if decoder.Decode(&skip) != nil {
			return false
		}
	}
	return false
}

// yamlTemplate is a line that only a template in YAML has.
var yamlTemplate = regexp.MustCompile(`(?m)^(AWSTemplateFormatVersion|Resources|Transform):`)

// errNoChangeSet says what to give.
var errNoChangeSet = errors.New("the file is a CloudFormation template with no change set. Give the output of aws cloudformation describe-change-set --include-property-values, which says what the template changes and with which values")

// parseChangeSets reads the change sets of a file as one plan. The file holds
// one JSON value after another: what describe-change-set answers for each
// change set, those of nested stacks among them, and after any of them what
// get-template answers for it. A template is read for the references in it,
// because a change set does not say which new resource another one names, and
// for the resources that stay as they are and that one of the change set
// refers to. No error quotes the file, whose property values may be secrets.
func parseChangeSets(data []byte) (*Plan, error) {
	var sets []*changeSet
	unchanged := false
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	for {
		var raw json.RawMessage
		if err := decoder.Decode(&raw); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			if len(sets) == 0 && yamlTemplate.Match(data) {
				return nil, errNoChangeSet
			}
			return nil, fmt.Errorf("the change set is not the JSON of aws cloudformation describe-change-set: it does not read past byte %d", decoder.InputOffset())
		}
		var keys map[string]json.RawMessage
		if json.Unmarshal(raw, &keys) != nil {
			return nil, errors.New("the file holds a JSON value that is neither a change set nor a template")
		}
		if len(keys) == 1 && bytes.Equal(bytes.Join(bytes.Fields(keys["Changes"]), nil), []byte("[]")) {
			// What a workflow writes when the AWS CLI makes no change set,
			// because the template changes nothing.
			unchanged = true
			continue
		}
		if keys["StackId"] == nil {
			template := templateOf(raw)
			switch {
			case template == nil:
				return nil, errors.New("the file holds a JSON object that is neither the output of aws cloudformation describe-change-set nor of get-template")
			case len(sets) == 0:
				return nil, errNoChangeSet
			case sets[len(sets)-1].template != nil:
				return nil, fmt.Errorf("change set %d of the file has two templates after it: give each change set its own", len(sets))
			}
			sets[len(sets)-1].template = template
			continue
		}
		set := &changeSet{}
		if json.Unmarshal(raw, set) != nil {
			return nil, fmt.Errorf("change set %d of the file is not what aws cloudformation describe-change-set writes: a key has a value of another kind", len(sets)+1)
		}
		sets = append(sets, set)
	}
	if len(sets) == 0 && unchanged {
		return nil, ErrUnchanged
	}
	if err := check(sets); err != nil {
		return nil, err
	}
	types, err := cloudFormationTypes()
	if err != nil {
		return nil, err
	}
	arns, err := arnForms()
	if err != nil {
		return nil, err
	}
	s := stacks{plan: newPlan(), types: types, arns: arns, sets: sets}
	if err := s.read(); err != nil {
		return nil, err
	}
	stood := stacks{plan: s.plan.earlier(), types: types, arns: arns, sets: sets, before: true, change: map[*Resource][2]Object{}, unproven: map[*Resource]map[string]bool{}}
	for _, set := range sets {
		set.stays = nil
		for name := range set.listed {
			set.listed[name] = nil
		}
	}
	if err := stood.read(); err != nil {
		return nil, err
	}
	s.plan.from(stood.plan)
	if err := s.plan.leave(); err != nil {
		return nil, err
	}
	return s.plan, nil
}

// The names of a stack and of a resource in it. A module's has the names of
// the modules around it in front.
var (
	stackName  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,127}$`)
	logicalID  = regexp.MustCompile(`^[A-Za-z0-9.]{1,255}$`)
	stackIDs   = regexp.MustCompile(`^arn:aws[a-z-]*:cloudformation:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:stack/`)
	noChanges  = []string{"didn't contain changes", "No updates are to be performed"}
	knownState = regexp.MustCompile(`^[A-Z_]{1,40}$`)
)

// check readies the change sets, and refuses a file with no change, or with a
// change set that is not whole.
func check(sets []*changeSet) error {
	seen, changes := map[string]bool{}, false
	for n, set := range sets {
		if !stackName.MatchString(set.StackName) {
			return fmt.Errorf("change set %d of the file names no stack", n+1)
		}
		fail := func(format string, args ...any) error {
			return fmt.Errorf("the change set of stack %s %w", set.StackName, fmt.Errorf(format, args...))
		}
		region := stackIDs.FindStringSubmatch(set.StackID)
		if region == nil {
			return fail("states no StackId with a Region, which its prices need")
		}
		set.region, set.nested = region[1], map[string]*changeSet{}
		if seen[set.ChangeSetID] || set.ChangeSetID == "" {
			return fail("is in the file twice, or has no ChangeSetId")
		}
		seen[set.ChangeSetID] = true
		empty := slices.ContainsFunc(noChanges, func(reason string) bool { return strings.Contains(set.Reason, reason) })
		switch {
		case set.Status == "FAILED" && empty, set.Status == "CREATE_COMPLETE" && len(set.Changes) == 0:
			// A stack that stays as it is beside one that does not.
			set.Changes = nil
			continue
		case set.Status == "FAILED":
			return fail("failed, so it does not say what the stack becomes: its StatusReason says why")
		case set.Status != "CREATE_COMPLETE" && knownState.MatchString(set.Status):
			return fail("is in status %s: describe it again when it is in CREATE_COMPLETE", set.Status)
		case set.Status != "CREATE_COMPLETE":
			return fail("states no status")
		case set.NextToken != "":
			return fail("is one page of several: describe it without --max-items and --no-paginate")
		}
		set.listed = map[string]*Resource{}
		stated := false
		for _, change := range set.Changes {
			of := change.Change
			if of == nil {
				continue
			}
			if !logicalID.MatchString(of.LogicalID) || !cloudFormationType.MatchString(of.Type) {
				return fail("names a resource or a type in a form CloudFormation does not have")
			}
			if _, twice := set.listed[of.LogicalID]; twice {
				return fail("lists %s twice", of.LogicalID)
			}
			set.listed[of.LogicalID] = nil
			stated = stated || of.Before != "" || of.After != ""
		}
		if len(set.listed) > 0 && !stated {
			return fail("states no property of its resources: describe it with --include-property-values")
		}
		changes = true
	}
	if !changes {
		return ErrUnchanged
	}
	return nil
}

// home is the account and Region of the stack.
func (c *changeSet) home() string {
	home, _, _ := strings.Cut(c.StackID, ":stack/")
	return home
}

// stacks reads change sets into a plan.
type stacks struct {
	plan  *Plan
	arns  map[string]arnForm
	types map[string]azapiType
	sets  []*changeSet
	// physical are the resources by their physical ids, which name one that
	// is there before the change, and homes the account and Region of each.
	physical map[string][]*Resource
	homes    map[*Resource]string
	// stay counts the resources of the templates that are in no change set and
	// in the plan for those that refer to them alone.
	stay int
	// links are the attributes that may refer to another resource.
	links []link
	// before says to read what stands before the change. change holds then
	// the properties of each resource on both sides, and unproven the
	// attributes that named another resource nothing tells, each with whether
	// it may be one of the plan.
	before   bool
	change   map[*Resource][2]Object
	unproven map[*Resource]map[string]bool
}

// link is an attribute of a resource and where its body states it.
type link struct {
	of         *Resource
	set        *changeSet
	logical    string
	name, path string
	value      Value
	to         []string
}

// read adds the resources of every change set to the plan.
func (s *stacks) read() error {
	byID := map[string]*changeSet{}
	for _, set := range s.sets {
		byID[set.ChangeSetID] = set
		if made, err := time.Parse(time.RFC3339, set.Created); err == nil && made.After(s.plan.Timestamp) {
			s.plan.Timestamp = made.UTC()
		}
	}
	for _, set := range s.sets {
		for _, change := range set.Changes {
			if of := change.Change; of != nil && of.Type == nestedStack && of.ChangeSetID != "" {
				if child := byID[of.ChangeSetID]; child != nil && child != set {
					child.in, child.as = set, of.LogicalID
					set.nested[of.LogicalID] = child
				}
			}
		}
	}
	var all []*Resource
	s.physical, s.homes = map[string][]*Resource{}, map[*Resource]string{}
	for _, set := range s.sets {
		under, err := set.address()
		if err != nil {
			return err
		}
		for _, change := range set.Changes {
			if change.Change == nil {
				continue
			}
			made, err := s.resources(set, *change.Change, under+"/"+change.Change.LogicalID, byID)
			if err != nil {
				return err
			}
			for _, r := range made {
				r.region = set.region
				r.configAddress = fmt.Sprintf("%s.r%d", cmp.Or(strings.ToLower(notName.ReplaceAllString(r.Type, "_")), "x"), len(all))
				r.steps = []addressStep{{name: r.configAddress}}
				all = append(all, r)
			}
			if len(made) == 0 {
				continue
			}
			set.listed[change.Change.LogicalID] = made[0]
			ids := []string{change.Change.PhysicalID}
			if s.before {
				// The template no longer tells what one names, and the name
				// may.
				values, _ := made[0].After.value.(map[string]any)
				ids = append(ids, (&stood{values: values}).ids()...)
			}
			s.homes[made[0]] = set.home()
			for n, id := range ids {
				if id != "" && !slices.Contains(ids[:n], id) {
					s.physical[id] = append(s.physical[id], made[0])
				}
			}
		}
	}
	s.refer()
	for _, r := range all {
		s.plan.add(*r)
		if unproven := s.unproven[r]; unproven != nil {
			s.plan.links[s.plan.number] = &linked{unproven: unproven}
		}
	}
	for _, set := range s.sets {
		for _, r := range set.stays {
			if r != nil {
				s.plan.configuredAt[r.configAddress] = []Resource{*r}
			}
		}
	}
	return nil
}

// leaves says what the change set leaves out of the resources its template
// states, but for those a condition leaves out of the stack. One whose
// condition the change set does not tell may be there and stay as it is, and so
// may what a transform or a module makes. Where masked parameters decide on all
// that is left out, it names them and it, and rest is false.
func (c *changeSet) leaves() (secret Secret, rest bool) {
	resources, _ := c.template["Resources"].(map[string]any)
	if len(resources) == 0 || c.template["Transform"] != nil {
		return Secret{}, true
	}
	masked := map[string]bool{}
	for name, resource := range resources {
		stated, _ := resource.(map[string]any)
		kind, _ := stated["Type"].(string)
		_, listed := c.listed[name]
		if !listed && c.leavesOut(resource) {
			continue
		}
		if kind == "" || strings.HasSuffix(kind, "::MODULE") || listed && kind == nestedStack && c.nested[name] == nil {
			return Secret{}, true
		}
		if !listed {
			behind, _ := stated["Condition"].(string)
			reads := map[string]bool{}
			c.maskedIn(member(c.template["Conditions"], behind), reads, map[string]bool{behind: true})
			// What a condition that holds puts in the stack is there and stays,
			// whatever else the condition reads.
			if len(reads) == 0 || c.condition(behind) == holds || !logicalID.MatchString(name) {
				return Secret{}, true
			}
			maps.Copy(masked, reads)
			secret.Resources = append(secret.Resources, name)
		}
	}
	slices.Sort(secret.Resources)
	secret.Parameters = slices.Sorted(maps.Keys(masked))
	return secret, false
}

// notName are the characters of a CloudFormation type that the address of a
// resource does not take.
var notName = regexp.MustCompile(`[^A-Za-z0-9]+`)

// maxNested bounds the stacks around a stack. CloudFormation has no limit of
// its own.
const maxNested = 64

// address is the name of the stack, after those it is nested in.
func (c *changeSet) address() (string, error) {
	address := ""
	for of, depth := c, 0; of != nil; of, depth = of.in, depth+1 {
		if depth > maxNested {
			return "", fmt.Errorf("the change sets name each other as nested stacks without end, or more than %d deep", maxNested)
		}
		name := of.StackName
		if of.in != nil {
			name = of.as
		}
		address = strings.TrimSuffix(name+"/"+address, "/")
	}
	return address, nil
}

// context is one side of a resource: BeforeContext or AfterContext.
type context struct {
	properties Object
	stated     bool
}

// contextOf reads a side of a change.
func contextOf(text string) (context, error) {
	if text == "" {
		return context{properties: Object{value: map[string]any{}}}, nil
	}
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	var stated struct {
		Properties map[string]any `json:"Properties"`
	}
	if decoder.Decode(&stated) != nil {
		return context{}, errors.New("states properties that do not read as JSON")
	}
	value, unknown := waiting(stated.Properties)
	if value == nil {
		value = map[string]any{}
	}
	return context{properties: Object{value: value, unknown: unknown, ofStack: true}, stated: true}, nil
}

// hidden is what CloudFormation writes for a value it does not show.
var hidden = regexp.MustCompile(`^\*{4,}$`)

// waiting splits a value in what it states and which parts of it only the
// deployment tells: a value of another new resource, one of Secrets Manager
// or the Parameter Store that a template resolves, and one that is not shown.
func waiting(value any) (known, unknown any) {
	switch v := value.(type) {
	case string:
		if strings.Contains(v, "{{changeSet:") || strings.Contains(v, "{{resolve:") || hidden.MatchString(v) {
			return nil, true
		}
	case map[string]any:
		stated, later := make(map[string]any, len(v)), map[string]any{}
		for key, inner := range v {
			value, unknown := waiting(inner)
			if value != nil {
				stated[key] = value
			}
			if unknown != nil {
				later[key] = unknown
			}
		}
		if len(later) == 0 {
			return stated, nil
		}
		return stated, later
	case []any:
		stated, later, waits := make([]any, len(v)), make([]any, len(v)), false
		for n, inner := range v {
			stated[n], later[n] = waiting(inner)
			waits = waits || later[n] != nil
		}
		if !waits {
			return stated, nil
		}
		return stated, later
	}
	return value, nil
}

// keptSuffix ends the address of a resource that goes on beside the one that
// replaces it.
const keptSuffix = " (kept)"

// Replaced is the address that the resource had and that another now has, where
// it goes on beside that one, and empty for any other.
func (r Resource) Replaced() string {
	address, kept := strings.CutSuffix(r.Address, keptSuffix)
	if !kept {
		return ""
	}
	return address
}

// The notes of a change that leaves something behind.
const (
	keptNote     = "Its DeletionPolicy or UpdateReplacePolicy keeps it when the stack lets go of it, so it goes on costing the same."
	snapshotNote = "Its DeletionPolicy or UpdateReplacePolicy takes a snapshot before it is deleted, and the snapshot is billed by its size."
)

// resources answers the resource a change is of, and after it the ones
// Terraform makes of its parts, or that the change leaves behind.
func (s *stacks) resources(set *changeSet, of stackChange, address string, byID map[string]*changeSet) ([]*Resource, error) {
	before, err := contextOf(of.Before)
	if err == nil {
		var after context
		if after, err = contextOf(of.After); err == nil {
			return s.changed(set, of, address, before, after, byID), nil
		}
	}
	return nil, fmt.Errorf("the change set of stack %s: %s %w", set.StackName, of.LogicalID, err)
}

func (s *stacks) changed(set *changeSet, of stackChange, address string, before, after context, byID map[string]*changeSet) []*Resource {
	one := func(address string, actions []string, before, after context, notes ...Part) []*Resource {
		return s.make(set, of, address, actions, before, after, notes)
	}
	policy := func(action string) bool { return of.PolicyAction == action }
	if s.before && of.Action != "Import" && of.Action != "SyncWithActual" {
		if of.Action == "Add" {
			return nil
		}
		if policy("ReplaceAndRetain") {
			address += keptSuffix
		}
		made := one(address, []string{"no-op"}, before, before)
		for _, r := range made {
			s.change[r] = [2]Object{before.properties, after.properties}
		}
		switch {
		case of.Type == nestedStack && of.Action == "Remove":
			made[0].CloudFormation.UntoldAfter = nestedUntold(of, byID)
		case !before.stated && of.Type != nestedStack:
			made[0].CloudFormation.UntoldAfter = "the change set does not state what it is before the change"
		}
		return made
	}
	switch of.Action {
	case "Add":
		made := one(address, []string{"create"}, before, after)
		if of.Type == nestedStack {
			made[0].CloudFormation.UntoldAfter = nestedUntold(of, byID)
		}
		return made
	case "Remove":
		if policy("Retain") {
			return one(address, []string{"no-op"}, before, before, Part{"what stays", keptNote})
		}
		var notes []Part
		if policy("Snapshot") {
			notes = append(notes, Part{"snapshot", snapshotNote})
		}
		gone := one(address, []string{"delete"}, before, after, notes...)
		if of.Type == nestedStack {
			gone[0].CloudFormation.UntoldBefore = nestedUntold(of, byID)
		}
		return gone
	case "Import", "SyncWithActual":
		// It is there before the change, and the change makes nothing.
		return one(address, []string{"no-op"}, after, after)
	}
	actions := []string{"update"}
	if of.Replacement == "True" {
		actions = []string{"delete", "create"}
	}
	switch {
	case policy("ReplaceAndRetain"):
		// The one before goes on beside the new one.
		kept := one(address+keptSuffix, []string{"no-op"}, before, before, Part{"what stays", keptNote})
		return append(one(address, []string{"create"}, context{}, after), kept...)
	case policy("ReplaceAndSnapshot"):
		return one(address, actions, before, after, Part{"snapshot", snapshotNote})
	}
	made := one(address, actions, before, after)
	switch {
	case of.Type == nestedStack:
		made[0].CloudFormation.UntoldAfter = nestedUntold(of, byID)
	case !after.stated && (before.stated || of.Action == "Dynamic"):
		made[0].CloudFormation.UntoldAfter = "the change set does not state what it is after the change"
	case !before.stated:
		made[0].CloudFormation.UntoldBefore = "the change set does not state what it is before the change"
	}
	return made
}

// nestedUntold says why the resources of a nested stack are not in the plan,
// and is empty when they are.
func nestedUntold(of stackChange, byID map[string]*changeSet) string {
	switch {
	case of.ChangeSetID == "":
		return "the change set does not say what changes in this nested stack: create it with --include-nested-stacks"
	case byID[of.ChangeSetID] == nil:
		return "what changes in this nested stack is in a change set of its own, which is not in the file: describe it too, with --include-property-values"
	}
	return ""
}

// constructPath is the key of a resource's Metadata under which the CDK writes
// the path of the construct that makes it.
const constructPath = "aws:cdk:path"

// make makes the resource of a change, and those Terraform makes of its parts.
func (s *stacks) make(set *changeSet, of stackChange, address string, actions []string, before, after context, notes []Part) []*Resource {
	construct, _ := member(member(member(set.template["Resources"], of.LogicalID), "Metadata"), constructPath).(string)
	stated := &CloudFormation{Type: of.Type, Construct: construct, Body: Body{at: map[string]string{}, Notes: notes}}
	r := &Resource{Address: address, Type: of.Type, Provider: AWSCloudFormation, Actions: actions, CloudFormation: stated}
	if strings.HasPrefix(of.Type, "Custom::") {
		r.Type = customResource
	}
	t, listed := s.types[strings.ToLower(of.Type)]
	if !listed {
		return []*Resource{r}
	}
	if t.Here != "" {
		before.properties, after.properties = before.properties.here(t.Here, set.region), after.properties.here(t.Here, set.region)
	}
	s.translate(r, t, set, of, before.properties, after.properties, propertiesOf)
	made := []*Resource{r}
	for _, property := range slices.Sorted(maps.Keys(t.Also)) {
		made = append(made, s.parts(r, t.Also[property], property, set, of, before.properties, after.properties)...)
	}
	return made
}

// here answers the properties with the object of a list that is for the
// stack's own Region taken out of it, as the property Here.
func (o Object) here(list, region string) Object {
	items, _ := member(o.value, list).([]any)
	n := slices.IndexFunc(items, func(item any) bool { return member(item, "Region") == region })
	if n < 0 {
		return o
	}
	without := func(properties any) any {
		all, _ := properties.(map[string]any)
		list := list
		for name := range all {
			if strings.EqualFold(name, list) {
				list = name
			}
		}
		items, _ := all[list].([]any)
		if n >= len(items) {
			return properties
		}
		all = maps.Clone(all)
		all["Here"], all[list] = items[n], slices.Delete(slices.Clone(items), n, n+1)
		return all
	}
	return Object{value: without(o.value), unknown: without(o.unknown), ofStack: o.ofStack}
}

// propertiesOf is where a change set states the properties of a resource.
const propertiesOf = "Properties"

// translate gives r the attributes, from the properties of each side, which
// are at path.
func (s *stacks) translate(r *Resource, t azapiType, set *changeSet, of stackChange, before, after Object, path string) {
	stated := r.CloudFormation
	one := func(properties Object, last bool) (out Object, as, untold string, parts []Part) {
		as, untold = t.kind(properties)
		made := newSides()
		if of.PhysicalID != "" && path == propertiesOf {
			made.put("id", Value{State: Known, Raw: of.PhysicalID})
			// A resource that replaces this one gets an ARN of its own.
			if arn := s.arns[strings.ToLower(of.Type)].of(of.PhysicalID, set.home()); arn != "" && !(last && slices.Contains(r.Actions, "create")) {
				made.put("arn", Value{State: Known, Raw: arn})
			}
		}
		note := func(name, at string, v Value) {
			stated.at[name] = at
			if last && v.State != Null {
				key := indexes.ReplaceAllString(name, "")
				s.links = append(s.links, link{of: r, set: set, logical: of.LogicalID, name: name, path: at, value: v, to: t.refers(key)})
			}
		}
		for name, setting := range t.Settings {
			if setting.Parent {
				made.put(name, Value{State: Unknown})
				note(name, "", Value{State: Unknown})
			}
		}
		told := made.fill(properties, path, t.Settings, note)
		parts, whole := t.parts(properties)
		for n := range parts {
			parts[n].Reason = inProperties(parts[n].Reason, path)
		}
		return made.object(), as, inProperties(cmp.Or(untold, told, whole), path), parts
	}
	r.Provider = aws
	if path == propertiesOf {
		stated.settings = t.Settings
	}
	if !r.Creates() {
		var as string
		r.Before, as, stated.UntoldBefore, stated.UnreadBefore = one(before, r.Deletes())
		stated.before = t.holds(before)
		r.Type = as
	}
	if !r.Deletes() {
		was := r.Type
		after.made = slices.Contains(r.Actions, "create")
		r.After, r.Type, stated.UntoldAfter, stated.UnreadAfter = one(after, true)
		stated.after = t.holds(after)
		if !r.Creates() && was != r.Type && stated.UntoldAfter == "" && stated.UntoldBefore == "" {
			stated.UntoldBefore = otherKind
		}
		if out := takenOut(before.value, after.value, after.unknown); out != nil && !after.made {
			before.value, before.unknown = out, nil
			made := newSides()
			made.alone = true
			made.fill(before, path, t.Settings, func(string, string, Value) {})
			r.After.out = made.value
		}
	}
}

// takenOut is the part of was that a change leaves out, nil for none. now and
// unknown are what stands in its place. The items of a list whose length
// changes are not told from each other, so none of them counts.
func takenOut(was, now, unknown any) any {
	switch {
	case unknown == true || was == nil:
		return nil
	case now == nil && unknown == nil:
		return was
	}
	switch was := was.(type) {
	case map[string]any:
		if _, isMap := now.(map[string]any); !isMap {
			return nil
		}
		out := map[string]any{}
		for name, value := range was {
			if left := takenOut(value, member(now, name), member(unknown, name)); left != nil {
				out[name] = left
			}
		}
		if len(out) > 0 {
			return out
		}
	case []any:
		list, _ := now.([]any)
		if len(list) != len(was) {
			return nil
		}
		out, some := make([]any, len(was)), false
		for n, value := range was {
			out[n] = takenOut(value, list[n], descend(unknown, step{index: n}))
			some = some || out[n] != nil
		}
		if some {
			return out
		}
	}
	return nil
}

// inProperties names the place of a property in a reason by the path of the
// object that holds it.
func inProperties(reason, path string) string {
	if rest, ok := strings.CutPrefix(reason, "body"); ok {
		return path + rest
	}
	return reason
}

// refers answers the types the attribute at key refers to, key without the
// indexes of its blocks.
func (t azapiType) refers(key string) []string {
	settings := t.Settings
	for {
		if setting, ok := settings[key]; ok && setting.Items == nil {
			return setting.To
		}
		found := false
		for name, setting := range settings {
			plain := indexes.ReplaceAllString(name, "")
			if plain == key && setting.Items == nil {
				return setting.To
			}
			if rest, ok := strings.CutPrefix(key, plain+"."); ok && setting.Items != nil {
				settings, key, found = setting.Items, rest, true
				break
			}
		}
		if !found {
			return nil
		}
	}
}

// parts answers the resources Terraform makes of the objects a property
// holds: one for an object, and one for each item of a list.
func (s *stacks) parts(owner *Resource, t azapiType, property string, set *changeSet, of stackChange, before, after Object) []*Resource {
	was, now := before.objects(property), after.objects(property)
	var made []*Resource
	for n := range max(len(was), len(now)) {
		path := property
		if len(was)+len(now) > 0 && (n < len(was) && was[n].listed || n < len(now) && now[n].listed) {
			path = fmt.Sprintf("%s[%d]", property, n)
		}
		r := &Resource{Address: owner.Address + "." + path, Actions: owner.Actions}
		var sides [2]Object
		for i, side := range [][]part{was, now} {
			if n < len(side) {
				sides[i] = side[n].Object
			}
		}
		switch isThere := n < len(now) && !owner.Deletes(); {
		case n >= len(was) && !isThere || owner.Creates() && !isThere:
			continue
		case n >= len(was) || owner.Creates():
			r.Actions = []string{"create"}
		case !isThere:
			r.Actions = []string{"delete"}
		}
		r.CloudFormation = &CloudFormation{Type: of.Type, Construct: owner.CloudFormation.Construct, Body: Body{at: map[string]string{}}}
		s.translate(r, t, set, of, sides[0], sides[1], propertiesOf+"."+path)
		if !r.Deletes() && sides[1].unknown == true {
			r.CloudFormation.UntoldAfter = path + " is not known until the apply, and the price depends on it"
		}
		made = append(made, r)
	}
	return made
}

// part is an object a property holds, and whether it is the item of a list.
type part struct {
	Object
	listed bool
}

// objects answers the objects of the property at path: the one it is, or the
// items of its list.
func (o Object) objects(path string) []part {
	at, above := o.part(path)
	switch {
	case above != "" || at.unknown == true:
		return []part{{Object: Object{unknown: true}}}
	case at.value == nil:
		return nil
	}
	list, isList := at.value.([]any)
	if !isList {
		return []part{{Object: at}}
	}
	out := make([]part, len(list))
	for n := range list {
		out[n] = part{Object{value: list[n], unknown: descend(at.unknown, step{index: n}), ofStack: true}, true}
	}
	return out
}

// unresolved is a reference to a value no reader follows.
const unresolved = "local.unresolved"

// refer writes what each attribute refers to where the configuration of a
// Terraform plan has it.
func (s *stacks) refer() {
	p := s.plan
	p.Stacks = &Stacks{}
	for _, set := range s.sets {
		secret, rest := set.leaves()
		p.Stacks.Rest = p.Stacks.Rest || rest
		if len(secret.Resources) > 0 {
			// The address was read before, so it has no error.
			secret.Stack, _ = set.address()
			p.Stacks.Secret = append(p.Stacks.Secret, secret)
		}
	}
	// A resource that stays as it is may refer to another, so the links grow.
	for n := 0; n < len(s.links); n++ {
		l := s.links[n]
		if version := s.movingVersion(l); version != "" {
			l.of.After, _ = l.of.After.With(l.name, version)
		}
		at := l.of.configAddress
		if p.set[at] == nil {
			p.set[at], p.references[at], p.blocks[at] = map[string]bool{}, map[string][]string{}, map[string][][]string{}
		}
		top, _, _ := strings.Cut(l.name, "[")
		p.set[at][top] = true
		refs := s.refsOf(l)
		if len(refs) == 0 {
			continue
		}
		key := indexes.ReplaceAllString(l.name, "")
		p.references[at][key] = append(p.references[at][key], refs...)
		if strings.Contains(l.name, "[") {
			p.blocks[at][key] = append(p.blocks[at][key], refs)
		}
	}
}

// movingVersion answers $Latest or $Default for the version of a launch template
// that the template of the stack takes from the launch template itself. A change
// set states its number alone, and of a launch template no number. It is empty
// for any other attribute, and for the version from before a change that edits
// it in the template.
func (s *stacks) movingVersion(l link) string {
	if !strings.HasSuffix(l.name, "].version") || !strings.Contains(l.name, "launch_template") || l.set.template == nil {
		return ""
	}
	if s.before && l.set.edits(l.logical, l.path) {
		return ""
	}
	of, _ := member(l.set.template["Resources"], l.logical).(map[string]any)
	found := finder{stacks: s, seen: map[string]bool{}}
	found.at(l.set, of, strings.Split(l.path, "."))
	if len(found.attributes) != 1 {
		return ""
	}
	return map[string]string{"LatestVersionNumber": latestVersion, "DefaultVersionNumber": defaultVersion}[found.attributes[0]]
}

// edits says the change writes another value or function for the property at path
// of a resource into the template, as it does not where only what a function
// gives is new.
func (c *changeSet) edits(logical, path string) bool {
	at := "/" + strings.NewReplacer(".", "/", "[", "/", "]", "").Replace(path)
	top, _, _ := strings.Cut(strings.TrimPrefix(at, "/"+propertiesOf+"/"), "/")
	for _, change := range c.Changes {
		if change.Change == nil || change.Change.LogicalID != logical {
			continue
		}
		for _, detail := range change.Change.Details {
			of := detail.Target
			if detail.Source == "DirectModification" && (of.Path == "" && of.Name == top || of.Path != "" && strings.HasPrefix(at+"/", of.Path+"/")) {
				return true
			}
		}
	}
	return false
}

// byPhysical answers the resources whose physical id an attribute has.
func (s *stacks) byPhysical(l link) []*Resource {
	if l.value.State != Known || len(l.to) == 0 && !s.before {
		return nil
	}
	var found []*Resource
	for _, text := range texts(l.value.Raw) {
		if s.before && s.physical[text] == nil && strings.HasPrefix(text, "arn:") {
			text = s.endOf(text, l.to)
		}
		for _, r := range s.physical[text] {
			// The readers of what stood before ask for a type themselves.
			if len(l.to) == 0 || slices.Contains(l.to, r.Type) {
				found = append(found, r)
			}
		}
	}
	// Another account or Region can have one of the same name.
	if near := slices.DeleteFunc(slices.Clone(found), func(r *Resource) bool { return s.homes[r] != l.set.home() }); len(near) > 0 {
		return near
	}
	return found
}

// endOf answers the physical id that an ARN ends in, which is the name of many
// resources. That of a log group has slashes in it, and its ARN a last part that
// stands for the streams.
func (s *stacks) endOf(arn string, types []string) string {
	arn = strings.TrimSuffix(arn, ":*")
	for at, c := range arn {
		if c != ':' && c != '/' {
			continue
		}
		if slices.ContainsFunc(s.physical[arn[at+1:]], func(r *Resource) bool { return len(types) == 0 || slices.Contains(types, r.Type) }) {
			return arn[at+1:]
		}
	}
	return arn
}

// mayName says the value of an attribute has the physical id of a resource it
// may refer to in it.
func (s *stacks) mayName(l link) bool {
	for id, all := range s.physical {
		for _, r := range all {
			if slices.Contains(l.to, r.Type) && slices.ContainsFunc(texts(l.value.Raw), func(text string) bool { return strings.Contains(text, id) }) {
				return true
			}
		}
	}
	return false
}

// sameAt says two sides of a resource state the same at the path of a
// property, as BlockDeviceMappings[0].Ebs.
func sameAt(a, b Object, path string) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	at := func(node any) any {
		for _, name := range strings.Split(path, ".") {
			name, index, isItem := strings.Cut(strings.TrimSuffix(name, "]"), "[")
			if node = member(node, name); isItem {
				n, _ := strconv.Atoi(index)
				node = descend(node, step{index: n})
			}
		}
		return node
	}
	was, is := at(a.value), at(b.value)
	return was != nil && reflect.DeepEqual(was, is) && reflect.DeepEqual(at(a.unknown), at(b.unknown)) || at(a.unknown) == true && at(b.unknown) == true
}

// refsOf answers what an attribute refers to: the resources its property
// names in the template, those whose physical id it has, and a value that no
// reader follows when only the deployment tells it and nothing else is known.
func (s *stacks) refsOf(l link) []string {
	var found []*Resource
	if l.path == "" {
		// The resource its own body is a part of.
		found = append(found, l.set.listed[l.logical])
	} else {
		found = s.named(l.set, l.logical, l.path)
	}
	if change, both := s.change[l.of]; both && l.path != "" && !sameAt(change[0], change[1], strings.TrimPrefix(l.path, propertiesOf+".")) {
		// The template names what it is after the change. An id that is of no
		// resource of the change sets may be of one they do not list.
		stated := len(found) > 0 || len(l.to) > 0 && l.value.State == Known && !s.plan.Stacks.Whole()
		if found = s.byPhysical(l); len(found) == 0 && stated {
			if s.unproven[l.of] == nil {
				s.unproven[l.of] = map[string]bool{}
			}
			s.unproven[l.of][indexes.ReplaceAllString(l.name, "")] = l.value.State == Unknown || !s.plan.Stacks.Whole() || s.mayName(l)
		}
	} else if len(found) == 0 {
		found = s.byPhysical(l)
	}
	var refs []string
	for _, r := range found {
		if ref := r.configAddress + ".id"; r != l.of && !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
	}
	if len(refs) == 0 && l.value.State == Unknown {
		refs = append(refs, unresolved)
		if untold := &s.plan.Stacks.Untold; l.set.template == nil && len(l.to) > 0 && !slices.Contains(*untold, l.set.StackName) {
			*untold = append(*untold, l.set.StackName)
		}
	}
	return refs
}

// templateOf reads what get-template answers, whose template is an object or
// the text of one in JSON or YAML, or a template by itself. It answers nil for
// anything else.
func templateOf(raw json.RawMessage) map[string]any {
	var answer struct {
		Body      any            `json:"TemplateBody"`
		Resources map[string]any `json:"Resources"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&answer) != nil {
		return nil
	}
	switch body := answer.Body.(type) {
	case map[string]any:
		return body
	case string:
		var node yaml.Node
		if yaml.Unmarshal([]byte(body), &node) != nil || len(node.Content) != 1 {
			return nil
		}
		template, _ := ofYAML(node.Content[0], 0, plain).(map[string]any)
		return template
	}
	if answer.Resources == nil {
		return nil
	}
	decoder = json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var whole map[string]any
	_ = decoder.Decode(&whole)
	return whole
}

// maxDepth bounds the objects of a template inside each other.
const maxDepth = 128

// ofYAML reads a node of a template, with CloudFormation's short forms, as
// !Ref, written out. unquoted reads a scalar that has no quotes. A template has
// no aliases.
func ofYAML(node *yaml.Node, depth int, unquoted func(string) any) any {
	if depth > maxDepth {
		return nil
	}
	var value any
	switch node.Kind {
	case yaml.MappingNode:
		object := map[string]any{}
		for n := 0; n+1 < len(node.Content); n += 2 {
			key, read := node.Content[n].Value, unquoted
			if depth == 0 && (key == "Conditions" || key == "Mappings") {
				read = compared
			}
			object[key] = ofYAML(node.Content[n+1], depth+1, read)
		}
		value = object
	case yaml.SequenceNode:
		list := make([]any, len(node.Content))
		for n, item := range node.Content {
			list[n] = ofYAML(item, depth+1, unquoted)
		}
		value = list
	case yaml.ScalarNode:
		value = node.Value
		if node.Style == 0 {
			value = unquoted(node.Value)
		}
	default:
		return nil
	}
	short, isShort := strings.CutPrefix(node.Tag, "!")
	if !isShort || strings.HasPrefix(short, "!") {
		return value
	}
	if short == "Ref" || short == "Condition" {
		return map[string]any{short: value}
	}
	return map[string]any{"Fn::" + short: value}
}

// plain is a scalar without quotes, where a word that YAML 1.1 reads as a
// boolean is the true or false that CloudFormation makes of it.
func plain(text string) any {
	switch text {
	case "yes", "Yes", "YES", "true", "True", "TRUE", "on", "On", "ON":
		return "true"
	case "no", "No", "NO", "false", "False", "FALSE", "off", "Off", "OFF":
		return "false"
	}
	return text
}

// named answers the resources that the property at path of a resource names in
// its template. One that stays as it is and is behind a condition may not be in
// the stack, so it is answered only when nothing else is.
func (s *stacks) named(c *changeSet, logical, path string) []*Resource {
	if c.template == nil {
		return nil
	}
	of, _ := member(c.template["Resources"], logical).(map[string]any)
	found := finder{stacks: s, seen: map[string]bool{}}
	found.at(c, of, strings.Split(path, "."))
	if len(found.resources) == 0 {
		return found.maybe
	}
	return found.resources
}

// staying answers the resource of a template that no change set names, as the
// template states it, and nil for one whose type is not read. A change set
// lists what changes, so it stays as it is. It is in the plan for the
// resources that refer to it, and in no figure.
func (s *stacks) staying(c *changeSet, name string) *Resource {
	if r, made := c.stays[name]; made {
		return r
	}
	if c.stays == nil {
		c.stays = map[string]*Resource{}
	}
	c.stays[name] = nil
	stated, _ := member(c.template["Resources"], name).(map[string]any)
	kind, _ := stated["Type"].(string)
	if _, read := s.types[strings.ToLower(kind)]; !read || !logicalID.MatchString(name) {
		return nil
	}
	under, err := c.address()
	if err != nil {
		return nil
	}
	properties, _ := c.settled(stated["Properties"], 0).(map[string]any)
	value, unknown := waiting(properties)
	if value == nil {
		value = map[string]any{}
	}
	is := context{properties: Object{value: value, unknown: unknown, ofStack: true}, stated: true}
	links := len(s.links)
	r := s.make(c, stackChange{LogicalID: name, Type: kind}, under+"/"+name, []string{"no-op"}, is, is, nil)[0]
	s.links = append(s.links[:links], slices.DeleteFunc(slices.Clone(s.links[links:]), func(l link) bool { return l.of != r })...)
	r.region, r.stays = c.region, true
	r.configAddress = fmt.Sprintf("%s.s%d", strings.ToLower(notName.ReplaceAllString(r.Type, "_")), s.stay)
	r.steps = []addressStep{{name: r.configAddress}}
	s.stay++
	c.stays[name] = r
	return r
}

// settled is a part of a template with what the functions in it give, as far
// as the change set tells: the value of a parameter, what is known of the stack,
// the value of a mapping and the choice of a condition. A value that takes more
// to work out is written as one that waits.
func (c *changeSet) settled(node any, depth int) any {
	const waits = "{{changeSet:KNOWN_AFTER_APPLY}}"
	if depth > maxDepth {
		return waits
	}
	node = c.chosen(node)
	switch v := node.(type) {
	case []any:
		list := make([]any, 0, len(v))
		for _, item := range v {
			// An item that is AWS::NoValue is not there.
			if value := c.settled(item, depth+1); value != nil {
				list = append(list, value)
			}
		}
		return list
	case map[string]any:
		if !isFunction(v) {
			object := make(map[string]any, len(v))
			for key, inner := range v {
				object[key] = c.settled(inner, depth+1)
			}
			return object
		}
		if at, isMapped := v["Fn::FindInMap"]; isMapped {
			if value := c.mapped(at, depth); value != nil {
				return value
			}
			return waits
		}
		switch name, _ := v["Ref"].(string); name {
		case "AWS::Region":
			return c.region
		case "AWS::AccountId":
			return c.account()
		case "AWS::Partition":
			return c.partition()
		case "AWS::StackName":
			return c.StackName
		case "AWS::NoValue":
			return nil
		default:
			n := slices.IndexFunc(c.Parameters, func(p stackParameter) bool { return p.Key == name })
			if n < 0 || name == "" {
				return waits
			}
			kind, _ := member(member(c.template["Parameters"], name), "Type").(string)
			stated := cmp.Or(c.Parameters[n].Resolved, c.Parameters[n].Value)
			if stated == nil || c.Parameters[n].Resolved == nil && strings.HasPrefix(kind, "AWS::SSM::Parameter::Value<") {
				return waits
			}
			value := *stated
			if !strings.Contains(kind, "List<") && kind != "CommaDelimitedList" {
				return value
			}
			var list []any
			for item := range strings.SplitSeq(value, ",") {
				list = append(list, strings.TrimSpace(item))
			}
			return list
		}
	}
	return node
}

// finder collects the resources a part of a template names.
type finder struct {
	stacks    *stacks
	resources []*Resource
	// maybe are those that stay as they are and that a condition chooses, and
	// chosen says the part being read is one that a condition chooses.
	maybe  []*Resource
	chosen bool
	// attributes are those the part takes of the resources, one for each time.
	attributes []string
	// seen are the parameters, outputs and resources followed already.
	seen map[string]bool
}

// at follows the steps of a path, as Properties and BlockDeviceMappings[0].
// A function on the way may give any of its parts, so all of it is read.
func (f *finder) at(c *changeSet, node any, steps []string) {
	for _, name := range steps {
		if node = c.chosen(node); isFunction(node) {
			break
		}
		name, index, isItem := strings.Cut(strings.TrimSuffix(name, "]"), "[")
		node = member(node, name)
		list, isList := node.([]any)
		if !isItem || !isList {
			continue
		}
		var n int
		_, _ = fmt.Sscan(index, &n)
		if n >= len(list) || slices.ContainsFunc(list, func(item any) bool { return member(item, ifFunction) != nil }) {
			// An item with a condition may not be there.
			break
		}
		node = list[n]
	}
	f.collect(c, node, 0)
}

// isFunction says a part of a template is a function, as Ref or Fn::If.
func isFunction(node any) bool {
	m, _ := node.(map[string]any)
	if len(m) != 1 {
		return false
	}
	for key := range m {
		return key == "Ref" || strings.HasPrefix(key, "Fn::")
	}
	return false
}

// variable is a name in the text of an Fn::Sub, as ${Database.Arn}.
var variable = regexp.MustCompile(`\$\{([A-Za-z0-9:.]+)\}`)

// collect finds every resource a part of a template names.
func (f *finder) collect(c *changeSet, node any, depth int) {
	if depth > maxDepth {
		return
	}
	node = c.chosen(node)
	switch v := node.(type) {
	case []any:
		for _, item := range v {
			f.collect(c, item, depth+1)
		}
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			switch inner := v[key]; key {
			case "Ref":
				name, _ := inner.(string)
				f.name(c, name, "", depth)
			case "Fn::GetAtt":
				name, _ := inner.(string)
				if parts, isList := inner.([]any); isList && len(parts) == 2 {
					name = fmt.Sprint(parts[0]) + "." + fmt.Sprint(parts[1])
				}
				logical, attribute, _ := strings.Cut(name, ".")
				f.name(c, logical, attribute, depth)
			case "Fn::Sub":
				text, _ := inner.(string)
				if parts, isList := inner.([]any); isList && len(parts) == 2 {
					text, _ = parts[0].(string)
					f.collect(c, parts[1], depth+1)
				}
				for _, match := range variable.FindAllStringSubmatch(text, -1) {
					logical, attribute, _ := strings.Cut(match[1], ".")
					f.name(c, logical, attribute, depth)
				}
			case ifFunction:
				before := f.chosen
				f.chosen = true
				f.collect(c, inner, depth+1)
				f.chosen = before
			default:
				f.collect(c, inner, depth+1)
			}
		}
	}
}

// name follows a name in a template: a resource, a parameter that the stack
// around it gives, or an output of a nested stack.
func (f *finder) name(c *changeSet, name, attribute string, depth int) {
	key := c.ChangeSetID + " " + name + "." + attribute
	if name == "" || f.seen[key] {
		return
	}
	f.seen[key] = true
	if output, isOutput := strings.CutPrefix(attribute, "Outputs."); isOutput {
		if child := c.nested[name]; child != nil {
			f.collect(child, member(member(child.template["Outputs"], output), "Value"), depth+1)
		}
		return
	}
	if member(c.template["Resources"], name) != nil {
		f.attributes = append(f.attributes, attribute)
	}
	if r := c.listed[name]; r != nil {
		f.resources = append(f.resources, r)
		return
	}
	if _, listed := c.listed[name]; !listed && member(c.template["Resources"], name) != nil {
		if c.leavesOut(member(c.template["Resources"], name)) {
			return
		}
		switch r := f.stacks.staying(c, name); {
		case r == nil:
		case f.chosen:
			f.maybe = append(f.maybe, r)
		default:
			f.resources = append(f.resources, r)
		}
		return
	}
	if c.in != nil && attribute == "" && member(c.template["Parameters"], name) != nil {
		of := member(c.in.template["Resources"], c.as)
		f.collect(c.in, member(member(member(of, "Properties"), "Parameters"), name), depth+1)
	}
}
