// Package plan reads the JSON that `terraform show -json` and `tofu show
// -json` write of a saved plan, that `az deployment group what-if
// --no-pretty-print` writes for a Bicep file or an ARM template, that
// `aws cloudformation describe-change-set` writes, and that `pulumi preview
// --json` writes: the resources it changes,
// each with its attributes before and after, and which of them are not known
// until apply.
package plan

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MaxBytes bounds the plan a reader takes: 256 MiB, far past the plan of any
// workspace a pull request changes.
const MaxBytes = 256 << 20

// Plan is what a plan's JSON states that an estimate reads.
type Plan struct {
	// FormatVersion is the JSON's format_version, 1.x.
	FormatVersion string
	// Version is the terraform_version the plan states, which OpenTofu writes
	// as well; empty when it states none.
	Version string
	// Partial says the plan is not the whole change: it states that it is
	// incomplete or errored, that it defers some of its changes, or a state
	// that holds a resource it leaves out.
	Partial bool
	// Errored says Terraform stated that the plan ended in an error.
	Errored bool
	// WhatIf is set for the result of Azure's what-if, whose plan names no
	// version and no time.
	WhatIf *WhatIf
	// Stacks is set for the change sets of CloudFormation, whose plan names no
	// version.
	Stacks *Stacks
	// Preview is set for the previews of Pulumi, whose plan names no version and
	// no time.
	Preview *Preview
	// Standing is set for what states hold, which changes nothing.
	Standing *Standing
	// Timestamp is when the plan was made, zero when it states none or a
	// time that does not read.
	Timestamp time.Time
	// Resources are the managed resources the plan names, in its order.
	Resources []Resource

	// ofType and configuredAt hold those that stand after the change by type
	// and by configuration address, which a reference is followed through.
	// absent holds the others by configuration address.
	ofType, configuredAt, absent map[string][]Resource
	// number is that of the last resource taken, counted from 1.
	number int
	// stood is the plan of what stood before the change, nil for a plan of what
	// stands, and was the place in it of each resource, by its number.
	stood *Plan
	was   map[int]int
	// links are what the resources refer to where the configuration does not
	// tell, by their numbers.
	links map[int]*linked
	// answers keeps what refers to what, found once for all the resources of
	// a type, so that a plan of thousands of them is not read once for each.
	answering sync.Mutex
	answers   map[question]*answer
	// gone are the ids that no resource has after the change, read when first
	// asked for.
	gone map[string]bool
	// held are the texts that the resources of a type hold at a path, read when
	// first asked for.
	held map[question]map[string]bool

	providers map[string]provider
	variables map[string]any
	// configured maps a resource's configuration address to the key of the
	// provider configuration it uses.
	configured map[string]string
	// references maps a resource's configuration address to what each of
	// its attributes refers to, by the attribute's name, or a block's name
	// and the attribute's, as subnet_mapping.subnet_id.
	references map[string]map[string][]string
	// blocks maps a resource's configuration address to what each instance
	// of a block's attribute refers to, by the block's name and the
	// attribute's, one list for each instance of the block, so that two
	// frontends of one load balancer count as two.
	blocks map[string]map[string][][]string
	// set maps a resource's configuration address to the attributes its
	// configuration sets, by name.
	set map[string]map[string]bool
	// expressions holds what the configuration states of each resource, by its
	// address there.
	expressions map[string]map[string]json.RawMessage
	// directory is where the .tf files of the plan are, empty where that is not
	// told, and written the configuration in them, read once it is asked.
	// within bounds which of those files are read, empty where nothing does.
	directory, within string
	written           *Plan
	// listed counts the blocks its configuration lists by their path, and
	// unlisted holds, by a resource's number, the blocks that stand though its
	// configuration does not list them.
	listed   map[string]map[string]int
	unlisted map[int]map[string]bool
	// inputs maps a module call's prefix, as module.net., to what each of
	// its input variables refers to, in the calling module.
	inputs map[string]map[string][]string
	// arguments holds what the configuration gives each argument of a
	// resource, by the resource's configuration address, and each input of a
	// module call, by the call's prefix; outputs what it gives each output,
	// defaults each variable's default and forEach the for_each of a resource
	// or a module call, by the same.
	arguments, outputs map[string]map[string]stated
	defaults           map[string]map[string]any
	forEach            map[string]stated
	// read are the data resources the plan's prior state holds.
	read []readResource
	// told are the regions of the provider configurations, by their keys, that
	// what the plan read and made through them tells.
	told map[string]string
	// past is set for a plan of what stood before a change.
	past bool
	// gaps is set for a redacted plan, which leaves out what others state, and
	// for one of what stood before a change.
	gaps *gaps
}

// readResource is a data resource of the prior state: its address and
// values, all known.
type readResource struct {
	address, kind string
	values        map[string]any
}

// Resource is one managed resource instance and the change the plan makes to
// it.
type Resource struct {
	Address string
	Type    string
	// Provider is the provider's source without its registry host, as
	// hashicorp/aws, so a plan of Terraform's and one of OpenTofu's name it
	// alike.
	Provider string
	// Actions are the plan's actions, as ["create"] or ["delete", "create"].
	Actions []string
	// Before and After are the attributes before and after the change.
	// Before is empty of a resource the change creates, and After of one it
	// deletes.
	Before, After Object
	// Azure is set for a resource of the azapi provider whose Azure type the
	// plan states.
	Azure *Azure
	// Untold, when set, says why the plan does not tell what the resource is
	// after the change, or was before it.
	Untold string
	// CloudFormation is set for a resource of a change set.
	CloudFormation *CloudFormation
	// Pulumi is set for a resource of a preview. One whose provider calls the
	// cloud itself has Azure or CloudFormation set too.
	Pulumi *Pulumi
	// Kubernetes is set for a resource that a cluster makes from a manifest.
	Kubernetes *Kubernetes

	// Notes are facts about the change that no attribute states.
	Notes []Part

	// LeftBehind says the change takes the resource out of what it manages and
	// leaves it in the cloud as it was, with what it was made from.
	LeftBehind bool

	// Again are the parts the resource had before the change of which only the
	// apply tells whether it has them again, each by the start of its name.
	Again []Part

	// old is set for a resource of a type that newer versions of its provider
	// do not have, whose Type is the one they make in its place.
	old *old
	// n is the number of the resource in its plan.
	n int
	// region is the Region of a resource whose plan states it beside it.
	region        string
	configAddress string
	// features are those of the provider of a resource of Azure in a preview, as
	// Pulumi names them.
	features any
	// stays says the resource is one that a change set leaves out, because it
	// stays as it is, and that is known from the template beside it. The plan
	// does not list what else refers to it.
	stays bool
	// steps are the modules and the resource its address goes through.
	steps []addressStep
}

// Deletes says the change leaves the resource gone. One the plan forgets goes on
// running outside its configuration, and is a no-op here.
func (r Resource) Deletes() bool {
	return len(r.Actions) == 1 && r.Actions[0] == "delete"
}

// Body is what the body of a resource written in another provider's form or in
// CloudFormation's states beside its attributes, nil for any other.
func (r Resource) Body() *Body {
	switch {
	case r.CloudFormation != nil:
		return &r.CloudFormation.Body
	case r.Azure != nil:
		return &r.Azure.Body
	case r.Pulumi != nil:
		return &r.Pulumi.Body
	case r.Kubernetes != nil:
		return &r.Kubernetes.Body
	}
	return nil
}

// WrittenAs is the type the resource is written as where that is another
// than Type, as Microsoft.Network/publicIPAddresses, AWS::EC2::EIP or
// azurerm_app_service_plan, and empty for any other.
func (r Resource) WrittenAs() string {
	switch {
	case r.old != nil:
		return r.old.name
	case r.Pulumi != nil:
		return r.Pulumi.Type
	case r.CloudFormation != nil:
		return r.CloudFormation.Type
	case r.Azure != nil:
		return r.Azure.Type
	case r.Kubernetes != nil:
		return r.Kubernetes.Kind
	}
	return ""
}

// IsStack says the resource is a CloudFormation stack in another, whose cost
// is that of the resources in it.
func (r Resource) IsStack() bool { return r.CloudFormation != nil && r.Type == nestedStack }

// Creates says the resource did not exist before the change.
func (r Resource) Creates() bool {
	return len(r.Actions) == 1 && r.Actions[0] == "create"
}

type provider struct {
	fullName string
	// module is the address of the module the configuration is of, empty for the
	// root's.
	module string
	// silent is set for one that a module below the root asks for and that
	// states nothing.
	silent bool
	// region is nil when the configuration states none.
	region *expression
	// features are those of a block of azurerm, as the plan writes them.
	features json.RawMessage
}

type expression struct {
	ConstantValue any      `json:"constant_value"`
	References    []string `json:"references"`
}

// document is the part of the plan's JSON this package reads. Every other
// key is ignored: both programs add keys from one release to the next.
type document struct {
	FormatVersion    string `json:"format_version"`
	RedactedVersion  string `json:"plan_format_version"`
	TerraformVersion string `json:"terraform_version"`
	Timestamp        string `json:"timestamp"`
	Complete         *bool  `json:"complete"`
	Errored          bool   `json:"errored"`
	// Values is what a state holds in place of the changes of a plan.
	Values          json.RawMessage  `json:"values"`
	ResourceChanges []resourceChange `json:"resource_changes"`
	DeferredChanges []any            `json:"deferred_changes"`
	Variables       map[string]struct {
		Value any `json:"value"`
	} `json:"variables"`
	Configuration configuration `json:"configuration"`
	PriorState    struct {
		Values struct {
			RootModule stateModule `json:"root_module"`
		} `json:"values"`
	} `json:"prior_state"`
}

type configuration struct {
	ProviderConfig map[string]struct {
		FullName      string `json:"full_name"`
		ModuleAddress string `json:"module_address"`
		Expressions   *struct {
			Region   *expression     `json:"region"`
			Features json.RawMessage `json:"features"`
		} `json:"expressions"`
	} `json:"provider_config"`
	RootModule module `json:"root_module"`
}

type module struct {
	Resources []struct {
		Address           string                     `json:"address"`
		ProviderConfigKey string                     `json:"provider_config_key"`
		Expressions       map[string]json.RawMessage `json:"expressions"`
		ForEach           json.RawMessage            `json:"for_each_expression"`
	} `json:"resources"`
	ModuleCalls map[string]struct {
		Expressions map[string]json.RawMessage `json:"expressions"`
		ForEach     json.RawMessage            `json:"for_each_expression"`
		Module      module                     `json:"module"`
	} `json:"module_calls"`
	Outputs map[string]struct {
		Expression json.RawMessage `json:"expression"`
	} `json:"outputs"`
	Variables map[string]map[string]json.RawMessage `json:"variables"`
}

// partial says the plan itself states that it leaves resources out. Terraform
// writes complete since 1.8, false for a plan made with -target, one that
// errored and one that defers a change. OpenTofu writes no such field, and
// neither did Terraform before. The plan of either has an action for every
// resource of its state, no-op for one that stays as it is, so one with no
// action was left out by a -target or an -exclude. A new resource that such a
// plan leaves out is told by nothing in the file, and so is not told here.
func (d *document) partial() bool {
	if d.Errored || len(d.DeferredChanges) > 0 {
		return true
	}
	if d.Complete != nil {
		return !*d.Complete
	}
	planned := make(map[string]bool, len(d.ResourceChanges))
	for _, change := range d.ResourceChanges {
		planned[change.Address] = true
	}
	return d.PriorState.Values.RootModule.holdsOther(planned, 0)
}

// holdsOther reports whether the state holds a managed resource of an address
// that is none of planned.
func (m stateModule) holdsOther(planned map[string]bool, depth int) bool {
	if depth > maxModuleDepth {
		return false
	}
	return slices.ContainsFunc(m.Resources, func(r stateResource) bool { return r.Mode == "managed" && !planned[r.Address] }) ||
		slices.ContainsFunc(m.ChildModules, func(child stateModule) bool { return child.holdsOther(planned, depth+1) })
}

// stateModule is a module of the prior state, which holds the data
// resources the plan read.
type stateModule struct {
	Resources    []stateResource `json:"resources"`
	ChildModules []stateModule   `json:"child_modules"`
}

type stateResource struct {
	Address         string         `json:"address"`
	Mode            string         `json:"mode"`
	Type            string         `json:"type"`
	ProviderName    string         `json:"provider_name"`
	DeposedKey      string         `json:"deposed_key"`
	Values          map[string]any `json:"values"`
	SensitiveValues any            `json:"sensitive_values"`
}

type resourceChange struct {
	Address      string `json:"address"`
	Mode         string `json:"mode"`
	Type         string `json:"type"`
	ProviderName string `json:"provider_name"`
	Change       struct {
		Actions         []string `json:"actions"`
		Before          any      `json:"before"`
		After           any      `json:"after"`
		AfterUnknown    any      `json:"after_unknown"`
		BeforeSensitive any      `json:"before_sensitive"`
		AfterSensitive  any      `json:"after_sensitive"`
	} `json:"change"`
}

// Parse reads a plan's JSON. It takes format_version 1.x, and refuses 2.x and
// any other, naming the version. The redacted plan of HCP Terraform is for
// ParseBeside.
func Parse(data []byte) (*Plan, error) { return ParseBeside(data, "") }

// ParseBeside is Parse for a plan whose .tf files are in directory, which are
// read for a plan that leaves the configuration out.
func ParseBeside(data []byte, directory string) (*Plan, error) {
	return ParseWithin(data, directory, "")
}

// ParseWithin is ParseBeside for a caller that may read nothing outside within:
// a module's files that lie elsewhere are not read. An empty within bounds
// nothing.
func ParseWithin(data []byte, directory, within string) (*Plan, error) {
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("the plan is over %d bytes", MaxBytes)
	}
	if ofManifests(data) {
		return parseManifests(data)
	}
	if ofCloudFormation(data) {
		return parseChangeSets(data)
	}
	if ofPulumi(data) {
		return parsePreviews(data)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var doc document
	if err := decoder.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("the file is empty: the command that writes it failed, or wrote nothing")
		}
		return nil, fmt.Errorf("the plan is not the JSON of terraform show -json: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("the plan holds more than one JSON value: give the output of one terraform show -json")
	}
	p := newPlan()
	p.directory, p.within = directory, within
	if doc.FormatVersion == "" && doc.RedactedVersion != "" {
		doc.FormatVersion = doc.RedactedVersion
		p.gaps = &gaps{redacted: true, answers: map[question]string{}}
	}
	major, _, _ := strings.Cut(doc.FormatVersion, ".")
	if major != "1" {
		if doc.FormatVersion == "" {
			if p, err := whatIfOf(data); p != nil || err != nil {
				return p, err
			}
			return nil, errors.New("the plan states no format_version: give the output of terraform show -json for a saved plan, of az deployment group what-if --no-pretty-print for a Bicep file or an ARM template, of aws cloudformation describe-change-set --include-property-values for a CloudFormation, SAM or CDK stack, or of pulumi preview --json --show-sames for a Pulumi one")
		}
		return nil, fmt.Errorf("the plan's format_version is %q, and this release reads 1.x", doc.FormatVersion)
	}
	if doc.Values != nil {
		return nil, errors.New("the file is a state, which holds what runs and no change. This command takes a plan, and costroid infra savings reads a state")
	}
	if p.gaps != nil {
		if err := p.gaps.read(directory, within, &doc.Configuration); err != nil {
			return nil, err
		}
	}
	p.FormatVersion, p.Version, p.Errored = doc.FormatVersion, doc.TerraformVersion, doc.Errored
	p.Partial = doc.partial()
	for key, config := range doc.Configuration.ProviderConfig {
		stated := provider{fullName: config.FullName, module: config.ModuleAddress, silent: config.ModuleAddress != ""}
		if config.Expressions != nil {
			stated.region, stated.features = config.Expressions.Region, config.Expressions.Features
			stated.silent = false
		}
		p.providers[key] = stated
	}
	for name, variable := range doc.Variables {
		p.variables[name] = variable.Value
	}
	if stamp, err := time.Parse(time.RFC3339, doc.Timestamp); err == nil {
		p.Timestamp = stamp.UTC()
	}
	p.configure("", doc.Configuration.RootModule, 0)
	for address, key := range p.configured {
		p.configured[address] = p.inherited(key)
	}
	p.state(doc.PriorState.Values.RootModule, 0)
	for n := range doc.ResourceChanges {
		p.dropUnset(&doc.ResourceChanges[n])
	}
	if err := p.take(doc.ResourceChanges); err != nil {
		return nil, err
	}
	p.tell()
	return p, nil
}

func newPlan() *Plan {
	return &Plan{
		providers:    map[string]provider{},
		variables:    map[string]any{},
		configured:   map[string]string{},
		references:   map[string]map[string][]string{},
		blocks:       map[string]map[string][][]string{},
		set:          map[string]map[string]bool{},
		expressions:  map[string]map[string]json.RawMessage{},
		listed:       map[string]map[string]int{},
		unlisted:     map[int]map[string]bool{},
		inputs:       map[string]map[string][]string{},
		arguments:    map[string]map[string]stated{},
		outputs:      map[string]map[string]stated{},
		defaults:     map[string]map[string]any{},
		forEach:      map[string]stated{},
		ofType:       map[string][]Resource{},
		configuredAt: map[string][]Resource{},
		absent:       map[string][]Resource{},
		links:        map[int]*linked{},
		answers:      map[question]*answer{},
		held:         map[question]map[string]bool{},
		told:         map[string]string{},
	}
}

// add takes a resource into the plan.
func (p *Plan) add(r Resource) {
	p.number++
	r.n = p.number
	r.openJSON()
	r.fromOld()
	p.Resources = append(p.Resources, r)
	if r.Deletes() {
		p.absent[r.configAddress] = append(p.absent[r.configAddress], r)
		return
	}
	p.ofType[r.Type] = append(p.ofType[r.Type], r)
	p.configuredAt[r.configAddress] = append(p.configuredAt[r.configAddress], r)
}

// maxModuleDepth bounds the module calls configure follows.
const maxModuleDepth = 64

// Types answers the resource types the plan names, each once, in no order. For
// a resource of the azapi provider that changes one something else makes, the
// other's azurerm type is among them.
func (p *Plan) Types() []string {
	named := maps.Clone(p.ofType)
	for _, r := range p.Resources {
		named[r.Type] = nil
		if r.Azure != nil {
			named[r.Azure.As] = nil
		}
	}
	return slices.AppendSeq(make([]string, 0, len(named)), maps.Keys(named))
}

// configure records, for each resource the configuration declares, the
// provider configuration it uses.
func (p *Plan) configure(prefix string, m module, depth int) {
	if depth > maxModuleDepth {
		return
	}
	p.outputs[prefix], p.defaults[prefix] = map[string]stated{}, map[string]any{}
	for name, output := range m.Outputs {
		if s, ok := statedOf(output.Expression); ok {
			p.outputs[prefix][name] = s
		}
	}
	for name, variable := range m.Variables {
		if raw, ok := variable["default"]; ok {
			p.defaults[prefix][name] = decoded(raw)
		}
	}
	each := func(address string, raw json.RawMessage) {
		if s, ok := statedOf(raw); ok {
			p.forEach[address] = s
		}
	}
	for _, r := range m.Resources {
		each(prefix+r.Address, r.ForEach)
		p.arguments[prefix+r.Address] = statedIn(r.Expressions)
		p.expressions[prefix+r.Address] = r.Expressions
		p.configured[prefix+r.Address] = r.ProviderConfigKey
		p.references[prefix+r.Address] = referencesOf(r.Expressions)
		p.blocks[prefix+r.Address] = blockReferencesOf(r.Expressions)
		set := map[string]bool{}
		for name := range r.Expressions {
			set[name] = true
		}
		p.set[prefix+r.Address], p.listed[prefix+r.Address] = set, map[string]int{}
		listBlocks(r.Expressions, "", p.listed[prefix+r.Address])
	}
	for name, call := range m.ModuleCalls {
		inner := prefix + "module." + name + "."
		p.inputs[inner] = referencesOf(call.Expressions)
		each(inner, call.ForEach)
		p.arguments[inner] = statedIn(call.Expressions)
		p.configure(inner, call.Module, depth+1)
	}
}

// state records the data resources of the prior state.
func (p *Plan) state(m stateModule, depth int) {
	if depth > maxModuleDepth {
		return
	}
	for _, r := range m.Resources {
		if r.Mode == "data" {
			p.read = append(p.read, readResource{address: r.Address, kind: r.Type, values: r.Values})
		}
	}
	for _, child := range m.ChildModules {
		p.state(child, depth+1)
	}
}

// referencesOf reads what each expression refers to: an attribute's, by
// its name, and each attribute of a block's, by the names of the blocks
// around it and its own, from every instance of the block.
func referencesOf(expressions map[string]json.RawMessage) map[string][]string {
	out := map[string][]string{}
	for name, raw := range expressions {
		addReferences(out, name, raw)
	}
	return out
}

// addReferences adds what the attribute at path refers to, or each attribute
// of the blocks at path and of the blocks inside them, as a delivery stream's
// opensearch_configuration.vpc_config.subnet_ids.
func addReferences(out map[string][]string, path string, raw json.RawMessage) {
	var e expression
	if json.Unmarshal(raw, &e) == nil && len(e.References) > 0 {
		out[path] = append(out[path], e.References...)
		return
	}
	var blocks []map[string]json.RawMessage
	if json.Unmarshal(raw, &blocks) != nil {
		return
	}
	for _, block := range blocks {
		for inner, rawInner := range block {
			addReferences(out, path+"."+inner, rawInner)
		}
	}
}

// blockReferencesOf reads what each attribute of each instance of a block
// refers to, by the block's name and the attribute's, one list for each
// instance of the block that sets the attribute.
func blockReferencesOf(expressions map[string]json.RawMessage) map[string][][]string {
	out := map[string][][]string{}
	for name, raw := range expressions {
		blockReferences(out, name, raw)
	}
	return out
}

// blockReferences adds what each attribute of the blocks in raw refers to,
// under the block's path, and walks the blocks inside them, as a VM's
// network_interface.access_config.nat_ip.
func blockReferences(out map[string][][]string, path string, raw json.RawMessage) {
	var blocks []map[string]json.RawMessage
	if json.Unmarshal(raw, &blocks) != nil {
		return
	}
	for _, block := range blocks {
		for inner, rawInner := range block {
			var e expression
			if json.Unmarshal(rawInner, &e) == nil && len(e.References) > 0 {
				out[path+"."+inner] = append(out[path+"."+inner], e.References)
				continue
			}
			blockReferences(out, path+"."+inner, rawInner)
		}
	}
}

// instanceKey matches the instance key of each step of an address, as [0] or
// ["a"], which the configuration's addresses do not carry.
var instanceKey = regexp.MustCompile(`\[(?:[0-9]+|"(?:[^"\\]|\\.)*")\]`)

// BlockAddress is the address of the block of the configuration a resource is
// an instance of: the resource's own without its instance keys.
func BlockAddress(address string) string {
	return instanceKey.ReplaceAllString(address, "")
}

// source drops the registry host from a provider's address, so that
// registry.terraform.io/hashicorp/aws and registry.opentofu.org/hashicorp/aws
// are both hashicorp/aws.
func source(name string) string {
	parts := strings.Split(name, "/")
	if len(parts) == 3 {
		return parts[1] + "/" + parts[2]
	}
	return name
}

// inherited answers the key of the provider configuration that a module uses
// where the one at key states nothing. A plan names the one a module takes from
// the module that calls it, but not through a module between them that asks for
// no such provider itself. The only one of the root and of the modules around
// it is meant then: where they have several, the plan does not say which. One
// that a module beside it states is never meant.
func (p *Plan) inherited(key string) string {
	own := p.providers[key]
	if !own.silent {
		return key
	}
	var others []string
	for other, config := range p.providers {
		around := config.module == "" || strings.HasPrefix(own.module, config.module+".")
		if !config.silent && around && config.fullName == own.fullName {
			others = append(others, other)
		}
	}
	if len(others) != 1 {
		return key
	}
	return others[0]
}

// Region is the region the provider configuration of r states: a constant, a
// variable the plan states the value of, or the one that what the plan read or
// made through the configuration is in. An error says why it is not known.
func (p *Plan) Region(r Resource) (string, error) {
	if r.region != "" {
		return r.region, nil
	}
	if p.Standing != nil {
		return "", fmt.Errorf("the state does not say which region %s is in", r.Address)
	}
	if p.Preview != nil {
		return "", fmt.Errorf("the preview does not say which region %s is in: run pulumi preview with --show-sames, so that it lists the provider, or set the region in the stack's configuration", r.Address)
	}
	var candidates []string
	if key, ok := p.configured[r.configAddress]; ok {
		if _, ok := p.providers[key]; ok {
			candidates = append(candidates, key)
		}
	}
	if len(candidates) == 0 {
		for key, config := range p.providers {
			if source(config.fullName) == r.Provider {
				candidates = append(candidates, key)
			}
		}
	}
	if why := p.unreadFor(r); why != "" {
		return "", errors.New(why)
	}
	if len(candidates) != 1 {
		return "", fmt.Errorf("the plan names %d configurations of provider %s, and does not say which one %s uses", len(candidates), r.Provider, r.Address)
	}
	config, told := p.providers[candidates[0]], p.told[candidates[0]]
	region := config.region
	if region == nil {
		if told != "" {
			return told, nil
		}
		return "", fmt.Errorf("no region is stated for %s or for its provider, and a plan file does not hold one that an environment variable or the provider's own settings give: set region in the provider block", r.Address)
	}
	if text, ok := region.ConstantValue.(string); ok && text != "" {
		return text, nil
	}
	if text, why := p.regionOfInputs(config); text != "" {
		return text, nil
	} else if why != "" {
		p.gaps.meet(why)
		return "", errors.New(why)
	}
	if told != "" {
		return told, nil
	}
	return "", fmt.Errorf("the provider configuration of %s states its region in a way the plan does not resolve: set region to a constant or a variable", r.Address)
}

// regionOfInputs is the one text that the variables come to which a provider
// configuration reads its region from. A variable is that of the
// configuration's own module, so it is what the module's caller gives it.
// Where they come to several texts, as in a condition, the plan does not say
// which is the region. why is why a redacted plan does not tell.
func (p *Plan) regionOfInputs(config provider) (region, why string) {
	prefix := ""
	if config.module != "" {
		prefix = config.module + "."
	}
	for _, reference := range config.region.References {
		name, rest, found := inputOf(reference)
		if !found {
			continue
		}
		value := p.variables[name]
		read := p.at(traced{told: true, exact: true, value: value}, rest)
		if prefix != "" {
			read = p.traceRef(reference, prefix, "", 0)
		} else if value == nil && p.gaps.isRedacted() {
			return "", "its provider reads the region from variable " + name + ", " + leftOut
		}
		if read.untold != "" {
			return "", "its provider reads the region from an input of " + config.module + ": " + read.untold
		}
		text, _ := read.value.(string)
		if text == "" || !read.exact || text == region {
			continue
		}
		if region != "" {
			return "", ""
		}
		region = text
	}
	return region, ""
}

// Object is a resource's attributes on one side of the change.
type Object struct {
	value, unknown, sensitive any
	// ofStack says the object is of a change set, which leaves out a property
	// that has no value. An unknown one of it has one all the same, where one of
	// a Terraform plan may turn out to be null.
	ofStack bool
	// made says it is the whole of what the change makes new.
	made bool
	// flat says it is of a body of Azure's as Pulumi writes it: the names in the
	// body's properties, or in the typeProperties of one of its objects, stand
	// beside those around them.
	flat bool
	// given are the attributes With has set, a line each.
	given string
	// gaps is that of a redacted plan, which holds no sensitive value.
	gaps *gaps
	// out are the attributes the change takes out of a resource that stays,
	// with the values they had, where the cloud does not say what they become.
	out any
}

// State says what a plan knows of an attribute.
type State int

const (
	// Known is a value the plan states.
	Known State = iota
	// Null is an attribute with no value: not set, and not computed.
	Null
	// Unknown is a value known only after apply.
	Unknown
)

// Value is an attribute's value, or why there is none.
type Value struct {
	State State
	// Raw is a known value: a string, bool, json.Number, []any or
	// map[string]any.
	Raw any
	// Sensitive says the plan marks the value sensitive. It may pick a price,
	// and it is never printed.
	Sensitive bool
	// TakenOut says the change takes the attribute out, and the cloud does not
	// say whether the value it had then stays. A value that is Known is then a
	// default in its place.
	TakenOut bool
}

// maxPathSteps bounds a path's steps.
const maxPathSteps = 32

// Get reads the attribute at path, written as root_block_device[0].volume_size.
// A path may end in the key of a map, as metadata[0].annotations["a.b/c"].
// A path the attributes do not hold reads as Null, a value under one known
// only after apply as Unknown, and a malformed path as an error.
func (o Object) Get(path string) (Value, error) {
	steps, err := parsePath(path)
	if err != nil {
		return Value{}, err
	}
	found := o.at(path, steps)
	found.TakenOut = o.takesOut(steps, found.Raw)
	return found, nil
}

// Names says whether the attributes have one at path, with or without a value.
// A plan names every attribute of a resource that its provider's release knows.
func (o Object) Names(path string) bool {
	steps, err := parsePath(path)
	if err != nil || len(steps) == 0 || steps[len(steps)-1].key == "" {
		return false
	}
	last := len(steps) - 1
	for _, side := range []any{o.value, o.unknown} {
		for _, step := range steps[:last] {
			side = descend(side, step)
		}
		attributes, _ := side.(map[string]any)
		if _, named := attributes[steps[last].key]; named {
			return true
		}
	}
	return false
}

// at is Get for the steps of a path, but for what the change takes out.
func (o Object) at(path string, steps []step) Value {
	value, unknown, sensitive := o.value, o.unknown, o.sensitive
	for _, step := range steps {
		if unknown == true {
			return Value{State: Unknown, Sensitive: sensitive == true}
		}
		if o.gaps != nil && sensitive == true {
			break
		}
		value, unknown, sensitive = descend(value, step), descend(unknown, step), descend(sensitive, step)
	}
	switch {
	case unknown == true:
		return Value{State: Unknown, Sensitive: sensitive == true}
	case o.gaps != nil && sensitive == true:
		o.gaps.meet(path + " is sensitive, " + leftOut)
		return Value{State: Unknown, Sensitive: true}
	case value == nil:
		return Value{State: Null}
	}
	return Value{State: Known, Raw: value, Sensitive: marked(sensitive)}
}

// takesOut says the change takes out the attribute the steps lead to, whose
// value is now. A block that stays, and loses a part, is not taken out.
func (o Object) takesOut(steps []step, now any) bool {
	if o.out == nil {
		return false
	}
	had := o.out
	for _, step := range steps {
		had = descend(had, step)
	}
	switch had.(type) {
	case []any, map[string]any:
		return holdsValue(had) && !holdsValue(now)
	}
	return had != nil
}

// With answers the attributes with the one at path set to a text, an int64 or
// a bool the plan then knows and does not mark sensitive. A block the path goes
// through that is not there is made. The object itself is not changed.
func (o Object) With(path string, value any) (Object, error) {
	steps, err := parsePath(path)
	if err != nil {
		return Object{}, err
	}
	if whole, isNumber := value.(int64); isNumber {
		value = json.Number(strconv.FormatInt(whole, 10))
	}
	o.value = replaced(o.value, steps, value)
	o.unknown, o.sensitive, o.out = cleared(o.unknown, steps), cleared(o.sensitive, steps), cleared(o.out, steps)
	o.given += steps[0].key + "\n"
	return o, nil
}

// Given says whether With set the attribute name, or a part of it.
func (o Object) Given(name string) bool { return strings.Contains("\n"+o.given, "\n"+name+"\n") }

// replaced is a copy of the value with the one the steps lead to set.
func replaced(value any, steps []step, to any) any {
	if len(steps) == 0 {
		return to
	}
	next := replaced(descend(value, steps[0]), steps[1:], to)
	if key := steps[0].key; key != "" {
		of, _ := value.(map[string]any)
		copied := make(map[string]any, len(of)+1)
		maps.Copy(copied, of)
		copied[key] = next
		return copied
	}
	of, _ := value.([]any)
	copied := make([]any, max(len(of), steps[0].index+1))
	copy(copied, of)
	copied[steps[0].index] = next
	return copied
}

// cleared is a copy of a mark with the one the steps lead to taken out. One
// mark that covers more than that stays as it is.
func cleared(mark any, steps []step) any {
	under := descend(mark, steps[0])
	if under == nil {
		return mark
	}
	if len(steps) > 1 {
		return replaced(mark, steps[:1], cleared(under, steps[1:]))
	}
	return replaced(mark, steps, nil)
}

// marked says a sensitivity mark covers the value or any part of it.
func marked(mark any) bool {
	switch m := mark.(type) {
	case bool:
		return m
	case []any:
		for _, part := range m {
			if marked(part) {
				return true
			}
		}
	case map[string]any:
		for _, part := range m {
			if marked(part) {
				return true
			}
		}
	}
	return false
}

// step is a map key, or a list index when key is empty.
type step struct {
	key   string
	index int
}

var pathStep = regexp.MustCompile(`^([a-zA-Z_][a-zA-Z0-9_]*)((?:\[[0-9]{1,6}\])*)$`)

// mapKey is the key of a map at the end of a path, which may hold the
// characters a name does not, as the dots and the slash of an annotation.
var mapKey = regexp.MustCompile(`^(.+)\["([^"\\]{1,317})"\]$`)

// parsedPaths keeps the steps of each path read. The mappings name the paths,
// a few thousand of them, and read each one for every resource. Nothing
// changes the steps of a path once they are here.
var parsedPaths sync.Map

func parsePath(path string) ([]step, error) {
	if steps, ok := parsedPaths.Load(path); ok {
		return steps.([]step), nil
	}
	steps, err := readPath(path)
	if err == nil {
		parsedPaths.Store(path, steps)
	}
	return steps, err
}

func readPath(path string) ([]step, error) {
	if match := mapKey.FindStringSubmatch(path); match != nil {
		steps, err := readPath(match[1])
		return append(steps, step{key: match[2]}), err
	}
	parts := strings.Split(path, ".")
	if path == "" || len(parts) > maxPathSteps {
		return nil, fmt.Errorf("the attribute path %q is not one this release reads", path)
	}
	var steps []step
	for _, part := range parts {
		match := pathStep.FindStringSubmatch(part)
		if match == nil {
			return nil, fmt.Errorf("the attribute path %q is not one this release reads: write names as root_block_device[0].volume_size", path)
		}
		steps = append(steps, step{key: match[1]})
		for _, index := range strings.Split(strings.Trim(match[2], "[]"), "][") {
			if index == "" {
				continue
			}
			n, _ := strconv.Atoi(index)
			steps = append(steps, step{index: n})
		}
	}
	return steps, nil
}

func descend(value any, s step) any {
	if s.key != "" {
		m, _ := value.(map[string]any)
		return m[s.key]
	}
	list, _ := value.([]any)
	if s.index < len(list) {
		return list[s.index]
	}
	return nil
}

// maxInputDepth bounds the module inputs SubnetZones follows a reference
// through.
const maxInputDepth = 8

// resourceOf reads what an expression refers to that names a resource, as
// aws_subnet.a, aws_subnet.a[0].id or data.aws_subnet.b.id: the resource, and
// its instance key in its brackets when it names one. An estimate asks this of
// the same few references thousands of times, so it is no regular expression;
// its test holds it to the one it stands for.
func resourceOf(ref string) (address, key string, ok bool) {
	if rest, isData := strings.CutPrefix(ref, "data."); isData {
		if address, key, ok = namedAt(rest); ok {
			return "data." + address, key, true
		}
	}
	return namedAt(ref)
}

// namedAt reads type.name or type.name[key] at the start of ref, where a dot
// or nothing follows it.
func namedAt(ref string) (address, key string, ok bool) {
	lower := func(c byte) bool { return 'a' <= c && c <= 'z' }
	digit := func(c byte) bool { return '0' <= c && c <= '9' }
	end := 0
	skip := func(in func(c byte) bool) {
		for end < len(ref) && in(ref[end]) {
			end++
		}
	}
	if ref == "" || !lower(ref[0]) {
		return "", "", false
	}
	skip(func(c byte) bool { return lower(c) || digit(c) || c == '_' })
	if end == len(ref) || ref[end] != '.' {
		return "", "", false
	}
	end++
	letter := func(c byte) bool { return lower(c|0x20) || c == '_' }
	if end == len(ref) || !letter(ref[end]) {
		return "", "", false
	}
	skip(func(c byte) bool { return letter(c) || digit(c) || c == '-' })
	address = ref[:end]
	if end < len(ref) && ref[end] == '[' {
		from := end
		end++
		if end < len(ref) && ref[end] == '"' {
			end++
			for end < len(ref) && ref[end] != '"' {
				if ref[end] == '\\' {
					if end++; end == len(ref) || ref[end] == '\n' {
						return "", "", false
					}
				}
				end++
			}
			end++
		} else if skip(digit); end == from+1 {
			return "", "", false
		}
		if end >= len(ref) || ref[end] != ']' {
			return "", "", false
		}
		end++
		key = ref[from:end]
	}
	return address, key, end == len(ref) || ref[end] == '.'
}

// neutral are references that name no resource and pick an instance of one
// another reference names, as count.index does.
var neutral = []string{"count.", "each.", "path.", "terraform."}

// SubnetZones answers the zones of the subnets that attributes of r name,
// each path an attribute, as subnet_id, or a block's attribute, as
// subnet_mapping[].subnet_id. It follows the configuration's references to
// subnets the plan makes, through the inputs of module calls, and reads
// subnets the prior state holds; a subnet named by its id is found by it.
// known is false when a subnet is not found, or its zone is not known until
// apply.
func (p *Plan) SubnetZones(r Resource, object Object, paths ...string) (zones []string, known bool) {
	prefix := strings.TrimSuffix(r.configAddress, configName(r.configAddress))
	found := map[string]bool{}
	named := false
	for _, path := range paths {
		// A path that refers to nothing and states no id, as a block the
		// configuration leaves out, names no subnet.
		refs := p.refs(r, strings.ReplaceAll(path, "[].", "."))
		targets, ok := p.follow(prefix, "", refs, 0)
		if !ok {
			return nil, false
		}
		targets = p.among(targets, "aws_subnet")
		ids, known := subnetIDs(object, path)
		var held []string
		for _, target := range targets {
			named = true
			zone, ok := p.targetZones(r, target)
			if !ok {
				return nil, false
			}
			held = append(held, zone...)
		}
		// Of a list that waits for the apply the plan tells the references, and
		// not the ids written out beside them.
		if value, err := object.Get(path); err == nil && value.State == Unknown {
			for _, id := range p.literals(r, path) {
				zone, ok := p.subnetByID(id)
				if !ok {
					return nil, false
				}
				held = append(held, zone)
			}
		}
		// The references name the subnets the plan holds, and the list can hold
		// more, as one stated by its id, or one of a stack that the change set
		// leaves out. Then each id counts.
		gaps := 0
		if value, err := object.Get(path); err == nil && value.State != Unknown {
			list, _ := value.Raw.([]any)
			for _, item := range list {
				if item == nil {
					gaps++
				}
			}
		}
		if len(targets) == 0 || known && len(held) < len(ids)+gaps {
			if gaps > 0 {
				return nil, false
			}
			stated, ok := p.zonesOfIDs(ids)
			if !ok {
				return nil, false
			}
			named = named || len(ids) > 0
			held = stated
		}
		// A list that the plan states can also hold fewer than its references
		// name, as slice() takes a part of them. Each id then says which.
		if known && gaps == 0 && len(ids) > 0 && len(held) > len(ids) {
			if stated, ok := p.zonesOfIDs(ids); ok {
				held = stated
			}
		}
		for _, zone := range held {
			found[zone] = true
		}
	}
	if !named {
		return nil, false
	}
	return slices.Sorted(maps.Keys(found)), true
}

// MayTakeFewer answers the one of paths whose attribute refers to subnets in
// several zones as a whole, and those subnets, as aws_subnet.private, when the
// plan does not tell which of them the attribute takes. The plan writes
// aws_subnet.private[*].id and slice(aws_subnet.private[*].id, 0, 1) alike, and
// SubnetZones answers the zones of them all. Both are empty when each subnet is
// named by itself, or the plan states the ids.
func (p *Plan) MayTakeFewer(r Resource, object Object, paths ...string) (path, subnets string) {
	prefix := strings.TrimSuffix(r.configAddress, configName(r.configAddress))
	for _, path := range paths {
		if ids, known := subnetIDs(object, path); known && len(ids) > 0 {
			if _, ok := p.zonesOfIDs(ids); ok {
				continue
			}
		}
		targets, ok := p.follow(prefix, "", p.refs(r, strings.ReplaceAll(path, "[].", ".")), 0)
		if !ok {
			continue
		}
		for _, target := range p.among(targets, "aws_subnet") {
			if zones, ok := p.targetZones(r, target); ok && len(slices.Compact(slices.Sorted(slices.Values(zones)))) > 1 {
				return path, target.address
			}
		}
	}
	return "", ""
}

// zonesOfIDs answers the zone of each subnet named by its id. ok is false when
// the plan does not hold one of them.
func (p *Plan) zonesOfIDs(ids []string) (zones []string, ok bool) {
	for _, id := range ids {
		zone, ok := p.subnetByID(id)
		if !ok {
			return nil, false
		}
		zones = append(zones, zone)
	}
	return zones, true
}

// Referenced answers the resource of resourceType that the attribute at
// path of r refers to in the configuration, through the inputs of module
// calls: its attributes after the change. ok
// is false unless the reference names exactly one resource instance of the
// type that the plan holds: a literal identifier, a data source, a module's
// output or a list of several is not resolved, so the caller never guesses
// which one is meant.
//
// Where r stays with what the resource was before the change, as a group does
// that names an old version of its launch template, the attributes are those.
//
// A reference that picks one instance of several with each.key or
// count.index is read as the instance with r's own key. The plan states that
// the expression reads the key and not what it makes of it, so this is a
// reading: ReadByKey answers whether one was made.
func (p *Plan) Referenced(r Resource, path, resourceType string) (Object, bool) {
	_, other, _, ok := p.referenced(r, path, resourceType, true)
	if !ok {
		return Object{}, false
	}
	return other.After, true
}

// ReferencedAddress is the address of the resource Referenced answers, empty
// for none and for one that r uses as it was before the change.
func (p *Plan) ReferencedAddress(r Resource, path, resourceType string) string {
	in, other, _, ok := p.referenced(r, path, resourceType, true)
	if !ok || in != p {
		return ""
	}
	return other.Address
}

// NotStated says why Referenced answers none for a resource of the plan that r
// refers to: r uses a version of it that the plan does not state. It is empty
// otherwise.
func (p *Plan) NotStated(r Resource, path, resourceType string) string {
	if strings.Contains(path, Through) {
		return ""
	}
	found, _, ok := p.meant(r, path, resourceType, true)
	if !ok {
		return ""
	}
	_, _, of := p.used(r, path, found)
	return of.not
}

// ReferrerResources is Referrers with the resources themselves, those the
// change leaves, each once.
func (p *Plan) ReferrerResources(r Resource, resourceType, path string) ([]Resource, bool) {
	found, known := p.referrers(r, resourceType, path)
	named := map[string]bool{}
	var out []Resource
	for _, other := range found {
		if !named[other.Address] {
			named[other.Address] = true
			out = append(out, other)
		}
	}
	return out, known
}

// ReadByKey answers the address of the resource Referenced answers when it
// was picked by r's own key among several, and is empty otherwise.
func (p *Plan) ReadByKey(r Resource, path, resourceType string) string {
	_, other, byKey, ok := p.referenced(r, path, resourceType, true)
	if !ok || !byKey {
		return ""
	}
	return other.Address
}

// SubnetZonesVia answers SubnetZones of the resource the hops reach from r,
// each hop the attribute that refers to the next resource and its type, as
// an RDS instance's subnet group names its subnets, or an Aurora instance's
// cluster names its subnet group: known is false when a reference on the way
// is not resolved.
func (p *Plan) SubnetZonesVia(r Resource, hops []Hop, paths ...string) (zones []string, known bool) {
	if len(hops) == 0 {
		return nil, false
	}
	for _, hop := range hops {
		in, next, _, ok := p.referenced(r, hop.Path, hop.Type, false)
		if !ok {
			return nil, false
		}
		p, r = in, next
	}
	return p.SubnetZones(r, r.After, paths...)
}

// Referring counts the resources of resourceType whose attribute at path
// refers to r. A path inside a block, as
// frontend_ip_configuration[].gateway_load_balancer_frontend_ip_configuration_id,
// counts each instance of the block that refers to r. It is false when the
// plan does not resolve the reference of one of them that names a resource
// of r's type, so the count is not known.
//
// A reference that picks one of several with each.key or count.index is read
// as Referenced reads it, and ReferrerByKey answers whether one was.
func (p *Plan) Referring(r Resource, resourceType, path string) (int, bool) {
	found, known := p.referrers(r, resourceType, path)
	return len(found), known
}

// Referrers answers the attributes of the resources of resourceType whose
// attribute at path refers to r, as Referring
// counts them, each once for each reference.
func (p *Plan) Referrers(r Resource, resourceType, path string) ([]Object, bool) {
	found, known := p.referrers(r, resourceType, path)
	objects := make([]Object, len(found))
	for i, other := range found {
		objects[i] = other.After
	}
	return objects, known
}

// ReferrerRefers says the configuration of one of the resources Referrers
// answers gives its attribute at inner a value that only the apply tells.
func (p *Plan) ReferrerRefers(r Resource, resourceType, path, inner string) bool {
	found, _ := p.referrers(r, resourceType, path)
	return slices.ContainsFunc(found, func(other Resource) bool {
		value, err := other.After.Get(inner)
		return err == nil && value.State == Unknown && p.Refers(other, inner)
	})
}

// ReferencedReferrers is Referrers for the resource of resourceType that the
// attribute at path of r refers to, as the instances of the cluster a proxy
// serves. It is false when that reference is not resolved too.
func (p *Plan) ReferencedReferrers(r Resource, path, resourceType, other, otherPath string) ([]Object, bool) {
	in, found, _, ok := p.referenced(r, path, resourceType, true)
	if !ok {
		return nil, false
	}
	return in.Referrers(found, other, otherPath)
}

// Through parts the steps of a path that goes from one resource to the next.
const Through = " > "

// Alternative parts the attributes, or the types, of which any may be meant.
const Alternative = " or "

// Shared says whether what the resources of resourceType that refer to r at
// path refer to at through, in each of them, is also what a resource of other
// refers to at otherPath, as the load balancers a web ACL is associated with
// are each one that a protection names. An empty through is the referrer
// itself. Several types, each with a path and a through, stand apart by
// Alternative, and what any of them refers to counts: a web ACL that protects
// a distribution and, through an association, an app is not shared when a
// protection names the distribution alone. It is false when there is none, and
// when the plan does not tell.
//
// With from it asks for the resource that from leads to, as web_acl_arn >
// aws_wafv2_web_acl.
func (p *Plan) Shared(r Resource, from, resourceType, path, through, other, otherPath string) bool {
	if from != "" {
		at := strings.LastIndex(from, Through)
		in, found, _, ok := p.referenced(r, from[:at], from[at+len(Through):], true)
		return ok && in.Shared(found, "", resourceType, path, through, other, otherPath)
	}
	paths, throughs, some := strings.Split(path, Alternative), strings.Split(through, Alternative), false
	for i, resourceType := range strings.Split(resourceType, Alternative) {
		found, known := p.ReferrerResources(r, resourceType, paths[i])
		if !known || slices.ContainsFunc(found, func(between Resource) bool {
			target, ok := between, true
			if throughs[i] != "" {
				target, _, ok = p.meant(between, throughs[i], "", true)
			}
			if !ok {
				return true
			}
			count, known := p.Referring(target, other, otherPath)
			return !known || count == 0
		}) {
			return false
		}
		some = some || len(found) > 0
	}
	return some
}

// ReferrerAddresses answers the addresses of the resources Referrers
// answers, each once.
func (p *Plan) ReferrerAddresses(r Resource, resourceType, path string) ([]string, bool) {
	found, known := p.referrers(r, resourceType, path)
	addresses := make([]string, len(found))
	for i, other := range found {
		addresses[i] = other.Address
	}
	return slices.Compact(slices.Sorted(slices.Values(addresses))), known
}

// ReferrerByKey answers the address of a resource of resourceType whose
// attribute at path was read by its own key, and that of the resource it was
// read as: r where one was read so, else another copy of r's block, as then r
// was read not to be meant. Both are empty when what Referring answers for r
// took no such reading.
func (p *Plan) ReferrerByKey(r Resource, resourceType, path string) (from, to string) {
	found := p.ask(r, resourceType, path)
	if found == nil {
		return "", ""
	}
	read, ok := found.read[r.Address]
	if !ok {
		read = found.read[r.configAddress]
	}
	return read.from, read.to
}

// ReferencedReferrerByKey is ReferrerByKey for what ReferencedReferrers
// answers.
func (p *Plan) ReferencedReferrerByKey(r Resource, path, resourceType, other, otherPath string) (from, to string) {
	in, found, _, ok := p.referenced(r, path, resourceType, true)
	if !ok {
		return "", ""
	}
	return in.ReferrerByKey(found, other, otherPath)
}

// referrers answers the resources of resourceType whose attribute at path
// refers to r, each once for each reference, as Referring counts them.
func (p *Plan) referrers(r Resource, resourceType, path string) ([]Resource, bool) {
	found := p.ask(r, resourceType, path)
	if found == nil {
		return nil, false
	}
	return found.referrers[r.Address], true
}

// ask answers the question of what refers to the resources of r's type, and
// keeps the answer. It is nil for a resource whose referrers the plan does not
// list.
func (p *Plan) ask(r Resource, resourceType, path string) *answer {
	if r.stays {
		return nil
	}
	asked := question{from: resourceType, path: path, to: r.Type}
	p.answering.Lock()
	defer p.answering.Unlock()
	found, known := p.answers[asked]
	if !known {
		missed := p.Missed(func() { found = p.refer(asked) })
		p.answers[asked] = found
		if missed != "" {
			p.gaps.answers[asked] = missed
		}
	}
	if p.gaps != nil {
		p.gaps.meet(p.gaps.answers[asked])
	}
	return found
}

// question asks which resources of type from refer to those of type to,
// through the attribute at path.
type question struct {
	from, path, to string
}

// answer holds, by the address of each resource asked about, the resources
// that refer to it, and which reference was read by the key of the resource
// that makes it: by the address of the resource it was read as, and once by
// that of the block, which stands for the block's other copies. Of several,
// it holds the one whose resource has the least address, in whatever order
// the plan lists them.
type answer struct {
	referrers map[string][]Resource
	read      map[string]reading
}

// reading is a reference of the resource at from, read as the one at to
// because the two have the same key.
type reading struct {
	from, to string
}

// add records that from refers to the resource to.
func (a *answer) add(from, to Resource, byKey bool) {
	a.referrers[to.Address] = append(a.referrers[to.Address], from)
	if !byKey {
		return
	}
	for _, address := range []string{to.Address, to.configAddress} {
		if held, ok := a.read[address]; !ok || from.Address < held.from {
			a.read[address] = reading{from: from.Address, to: to.Address}
		}
	}
}

// refer answers a question for every resource asked about. It is nil when
// the plan does not resolve a reference of one of them, so that no count is
// known.
func (p *Plan) refer(asked question) *answer {
	found := &answer{referrers: map[string][]Resource{}, read: map[string]reading{}}
	key := strings.ReplaceAll(asked.path, "[].", ".")
	list, isList := strings.CutSuffix(asked.path, "[]")
	var names map[string]Resource
	for _, r := range p.ofType[asked.to] {
		// The body of a resource may hold what the type of a mapping makes
		// as resources of their own. It then stands for each of them.
		body := r.Body()
		if body == nil {
			continue
		}
		if body.after[asked.from].unknown {
			return nil
		}
		for range body.after[asked.from].count {
			found.add(r, r, false)
		}
	}
	for _, other := range p.ofType[asked.from] {
		p.gaps.meet(other.Untold)
		p.unproven(other, strings.TrimSuffix(key, "[]"), true)
		if isList {
			// Each item of a list of texts may name a resource, as a NAT
			// gateway's nat_ips names its addresses, in a block or not:
			// count each item that names one.
			named := strings.ReplaceAll(list, "[].", ".")
			targets, ok := p.targets(other, named)
			if !ok && p.namesOther(other, named, asked.to) {
				continue
			}
			if !ok {
				return nil
			}
			for _, t := range targets {
				// A deposed object has the address of the one that
				// replaces it, and is no second resource.
				named := map[string]bool{}
				for _, r := range p.configuredAt[t.address] {
					if t.names(r, other) && !named[r.Address] {
						named[r.Address] = true
						found.add(other, r, false)
					}
				}
			}
			continue
		}
		if strings.Contains(key, ".") {
			stated, later := p.unlistedAt(other, key)
			if later > 0 && !strings.HasSuffix(asked.to, "_template") {
				// It names a resource the change makes, of a type and an
				// address the plan does not hold. Of a template onlyOne tells
				// more.
				return nil
			}
			if len(stated) > 0 && names == nil {
				names = p.namesOf(asked.to)
			}
			for _, value := range stated {
				text, _ := value.(string)
				if r, there := names[plainID(text)]; there && !p.adds(found, other, asked.path, r, false) {
					return nil
				}
			}
			for _, refs := range p.blocksOf(other, key) {
				target, byKey, ok := p.resolve(other, refs, asked.to, true)
				switch {
				case ok && !p.adds(found, other, asked.path, target, byKey):
					return nil
				case ok:
				case !p.resolves(other, refs, asked.to) && !p.namesOther(other, key, asked.to):
					// The instance names a resource or a value the plan
					// passes in that it does not resolve to one resource.
					return nil
				}
			}
			continue
		}
		target, byKey, ok := p.meant(other, asked.path, asked.to, true)
		switch {
		case ok && !p.adds(found, other, asked.path, target, byKey):
			return nil
		case ok:
		case p.names(other, asked.path) && !p.resolves(other, p.refs(other, key), asked.to):
			if p.namesOther(other, key, asked.to) {
				continue
			}
			r, there := p.stating(other, asked.path, asked.to)
			if !there || !p.adds(found, other, asked.path, r, false) {
				return nil
			}
		}
	}
	return found
}

// namesOther says the attribute at path of r, whose expression the plan does
// not follow to a resource, has a known value that names none of resourceType:
// the id of a load balancer made elsewhere, in a variable or a local value. A
// text made of what the apply tells is itself not known until then, so a known
// one can name a resource of the plan only by a value the plan knows.
func (p *Plan) namesOther(r Resource, path, resourceType string) bool {
	if r.Azure != nil || p.links[r.n].told(path) {
		return false
	}
	steps := strings.Split(path, ".")
	values, later := valuesAt(r.After.value, r.After.unknown, steps)
	if _, hidden := valuesAt(r.After.value, r.After.sensitive, steps); later || hidden {
		return false
	}
	return len(values) > 0 && !slices.ContainsFunc(values, func(value any) bool {
		text, isText := value.(string)
		return !isText || slices.ContainsFunc(p.ofType[resourceType], func(other Resource) bool { return other.nameIn(text) })
	})
}

// stating answers the one resource of resourceType whose id is the value the
// plan knows of the attribute at path of r.
func (p *Plan) stating(r Resource, path, resourceType string) (found Resource, ok bool) {
	value, err := r.After.Get(path)
	text, _ := value.Raw.(string)
	if err != nil || value.State != Known || value.Sensitive || text == "" || r.Azure != nil || p.links[r.n].told(path) {
		return Resource{}, false
	}
	for _, other := range p.ofType[resourceType] {
		id, err := other.After.Get("id")
		own, _ := id.Raw.(string)
		if err != nil || id.State != Known || plainID(own) != plainID(text) {
			continue
		}
		if ok {
			return Resource{}, false
		}
		found, ok = other, true
	}
	return found, ok
}

// places are the attributes that say where a resource is, which an id states of
// every resource there.
var places = []string{"account_id", "location", "project", "region", "resource_group_id", "resource_group_name", "zone"}

// nameIn says a text has, as a word of its own, a text that r states of itself:
// its name, its id or any other but its place.
func (r Resource) nameIn(text string) bool {
	attributes, _ := r.After.value.(map[string]any)
	text = strings.ToLower(text)
	for name, value := range attributes {
		if own, _ := value.(string); own != "" && !slices.Contains(places, name) && hasWord(text, strings.ToLower(own)) {
			return true
		}
	}
	return false
}

// hasWord says word stands in text with no letter, digit, dash or underscore
// beside it.
func hasWord(text, word string) bool {
	inWord := func(b byte) bool {
		return b == '-' || b == '_' || '0' <= b && b <= '9' || 'a' <= b && b <= 'z'
	}
	for at := 0; ; at++ {
		next := strings.Index(text[at:], word)
		if next < 0 {
			return false
		}
		at += next
		end := at + len(word)
		if (at == 0 || !inWord(text[at-1])) && (end == len(text) || !inWord(text[end])) {
			return true
		}
	}
}

// adds records that from refers to the resource to by the attribute at path,
// unless from uses another version of it. It is false when the plan does not
// tell.
func (p *Plan) adds(found *answer, from Resource, path string, to Resource, byKey bool) bool {
	in, _, of := p.used(from, path, to)
	if of.not == "" && in == p {
		found.add(from, to, byKey)
	}
	return !of.may
}

// blocksOf answers what the attribute at path of each instance of a block of r
// refers to.
func (p *Plan) blocksOf(r Resource, path string) [][]string {
	if l := p.links[r.n]; l.told(path) {
		return l.blocks[path]
	}
	if r.Azure != nil && r.Azure.As != "" {
		return r.Azure.blocks[path]
	}
	p.unreadFor(r)
	return p.blocks[r.configAddress][path]
}

// targets answers the distinct resources the references of r's attribute
// at path name, in the configuration of r's module. ok is false when a
// reference goes through a value the plan does not resolve.
func (p *Plan) targets(r Resource, path string) ([]target, bool) {
	return p.targetsOf(r, p.refs(r, path))
}

// targetsOf is targets for references of r that are read already.
func (p *Plan) targetsOf(r Resource, refs []string) ([]target, bool) {
	prefix := strings.TrimSuffix(r.configAddress, configName(r.configAddress))
	found, ok := p.follow(prefix, "", refs, 0)
	if !ok {
		return nil, false
	}
	slices.SortFunc(found, func(a, b target) int {
		return cmp.Or(cmp.Compare(a.address, b.address), cmp.Compare(a.key, b.key), cmp.Compare(a.inside, b.inside), cmp.Compare(a.is, b.is))
	})
	return slices.Compact(found), true
}

// names says the target, of a reference of from, is r: its resource, and its
// instance when the target picks one. r is then in the module instance from
// is in, or in one that calls it.
func (t target) names(r, from Resource) bool {
	if t.is != 0 {
		return r.n == t.is
	}
	if r.configAddress != t.address || t.key != "" && r.key() != t.key {
		return false
	}
	modules := r.steps[:len(r.steps)-1]
	keys := strings.SplitAfter(t.inside, "\n")
	keys = keys[:len(keys)-1]
	shared := len(modules) - len(keys)
	if shared < 0 || shared >= len(from.steps) || !slices.Equal(modules[:shared], from.steps[:shared]) {
		return false
	}
	for i, key := range keys {
		if modules[shared+i].key != strings.TrimSuffix(key, "\n") {
			return false
		}
	}
	return true
}

// RefCount counts the plan's resources of resourceType that the
// references of r's attribute at path name, as the addresses a NAT
// gateway's nat_ips lists, which the plan may not know until apply: 0 when
// the plan does not resolve them. The references of an attribute of a block
// are those of every instance of the block.
func (p *Plan) RefCount(r Resource, path, resourceType string) int {
	named, later := p.referencedAll(r, path, resourceType)
	return len(named) + later
}

// ReferencedAll answers the attributes of each resource that RefCount counts
// and the plan names.
func (p *Plan) ReferencedAll(r Resource, path, resourceType string) []Object {
	named, _ := p.referencedAll(r, path, resourceType)
	all := make([]Object, len(named))
	for n, other := range named {
		all[n] = other.After
	}
	return all
}

// referencedAll is what RefCount counts: the resources, and how many wait for
// the apply.
func (p *Plan) referencedAll(r Resource, path, resourceType string) (named []Resource, later int) {
	path = strings.ReplaceAll(indexes.ReplaceAllString(path, ""), "[].", ".")
	refs := p.refs(r, path)
	if len(refs) == 0 {
		refs = p.refsWithin(r, path)
	}
	found, ok := p.targetsOf(r, refs)
	if !ok {
		return nil, 0
	}
	// A block the configuration does not list tells of its references alone what
	// they come to: a value that waits for the apply is one of another resource.
	stated, later := p.unlistedAt(r, path)
	if len(stated) > 0 {
		names := p.namesOf(resourceType)
		for _, value := range stated {
			text, _ := value.(string)
			if other := names[plainID(text)]; other.n != 0 {
				named = append(named, other)
			}
		}
	}
	for _, t := range found {
		for _, other := range p.ofType[resourceType] {
			if t.names(other, r) {
				named = append(named, other)
			}
		}
	}
	return named, later
}

// refsWithin answers what the attributes of the blocks at path refer to. A plan
// of Terraform states the references of some blocks, as the managed_disk of a
// replicated VM, for all of them together. The files of a configuration and a
// preview state those of each attribute.
func (p *Plan) refsWithin(r Resource, path string) []string {
	stated := p.referencesFrom(r)
	if l := p.links[r.n]; l != nil && l.whole {
		stated = l.references
	}
	var refs []string
	for _, within := range slices.Sorted(maps.Keys(stated)) {
		if strings.HasPrefix(within, path+".") {
			refs = append(refs, p.refs(r, within)...)
		}
	}
	return refs
}

// resolves says refs, of an attribute of r, name one resource of the plan, of whatever type: an
// attribute that may refer to several types, as an autoscale setting's
// target_resource_id, refers to another resource than one of the type asked
// for, and the plan knows it. resourceType is the type asked for.
func (p *Plan) resolves(r Resource, refs []string, resourceType string) bool {
	byValue := len(refs) > 0 && strings.HasPrefix(refs[0], ofPlan)
	if targets, ok := p.follow("", "", refs, 0); (p.matched() || byValue) && ok && len(refs) > 0 && len(p.among(targets, resourceType)) == 0 {
		return true
	}
	if p.namesAbsent(r, refs) {
		return true
	}
	_, _, ok := p.resolve(r, refs, "", true)
	return ok
}

// namesAbsent says refs, of an attribute of r, name resources that do not stand
// on this side of the change, and no other.
func (p *Plan) namesAbsent(r Resource, refs []string) bool {
	if len(p.absent) == 0 {
		return false
	}
	targets, ok := p.follow(strings.TrimSuffix(r.configAddress, configName(r.configAddress)), "", refs, 0)
	return ok && len(targets) > 0 && !slices.ContainsFunc(targets, func(t target) bool {
		named := func(other Resource) bool { return t.names(other, r) }
		return !slices.ContainsFunc(p.absent[t.address], named) || slices.ContainsFunc(p.configuredAt[t.address], named)
	})
}

// among answers those of the targets that may be of a type. A name in a state
// can be that of resources of several types, and a preview of Pulumi
// says of a property which resources its value comes from, and so of the
// properties of a block all that the whole block names: the type a reader asks
// for tells which is meant. Every target of another plan is its reference's
// own.
func (p *Plan) among(targets []target, resourceType string) []target {
	if resourceType == "" || !p.matched() && !slices.ContainsFunc(targets, func(t target) bool { return t.is != 0 }) {
		return targets
	}
	return slices.DeleteFunc(slices.Clone(targets), func(t target) bool {
		of := p.configuredAt[t.address]
		return len(of) > 0 && !slices.ContainsFunc(of, func(r Resource) bool { return readAs(r.Type) == readAs(resourceType) })
	})
}

// Refers says whether the configuration of r gives the attribute at path a
// value that may wait for the apply: another resource's, a local value or a
// module's output. An attribute not known until apply that refers to nothing
// of the kind is one the provider fills in: a variable of the root module has
// its value in the plan, and is null when the attribute is unknown.
func (p *Plan) Refers(r Resource, path string) bool {
	if r.Azure != nil {
		if _, body := r.Azure.later[path]; body {
			return r.Azure.later[path]
		}
		if path == "body" || strings.HasPrefix(path, "body.") {
			return true
		}
	}
	path = indexes.ReplaceAllString(path, "")
	prefix := strings.TrimSuffix(r.configAddress, configName(r.configAddress))
	return p.waits(prefix, p.refs(r, strings.ReplaceAll(path, "[].", ".")), 0) ||
		slices.ContainsFunc(p.blocks[r.configAddress][path], func(refs []string) bool { return p.waits(prefix, refs, 0) })
}

// waits says whether one of refs, in the module at prefix, names a value
// that may wait for the apply, through the module's input variables.
func (p *Plan) waits(prefix string, refs []string, depth int) bool {
	return slices.ContainsFunc(refs, func(ref string) bool {
		name, isVar := strings.CutPrefix(ref, "var.")
		switch {
		case !isVar:
			// for_each may hold values that are not known, and never keys.
			return strings.HasPrefix(ref, "each.value") || !slices.ContainsFunc(neutral, func(n string) bool { return strings.HasPrefix(ref, n) })
		case prefix == "" || depth > maxInputDepth:
			return prefix != ""
		}
		name, _, _ = strings.Cut(name, ".")
		name, _, _ = strings.Cut(name, "[")
		return p.waits(callerOf(prefix), p.inputs[prefix][name], depth+1)
	})
}

// ReferencedRefers is Refers for the attribute at inner of the resource of
// resourceType that the attribute at path of r refers to. It is false when
// the reference is not resolved.
func (p *Plan) ReferencedRefers(r Resource, path, resourceType, inner string) bool {
	in, other, _, ok := p.referenced(r, path, resourceType, true)
	return ok && in.Refers(other, inner)
}

// indexes are the indexes of a path, which a configuration's paths leave out.
var indexes = regexp.MustCompile(`\[[0-9]+\]`)

// names says the attribute at path of r refers, in its configuration, to
// another resource or to a value the plan passes in: a literal, such as an
// id written out, names none of the plan's resources.
func (p *Plan) names(r Resource, path string) bool {
	if r.Azure != nil && r.Azure.later[path] {
		return true
	}
	return len(p.refs(r, strings.ReplaceAll(path, "[].", "."))) > 0
}

// Hop is one step of a reference: the attribute that refers to a resource,
// and that resource's type.
type Hop struct {
	Path, Type string
}

// Configured says whether the configuration of r sets the attribute name,
// as a constant or an expression. An attribute it leaves out may still be
// known, when the provider computes it, or unknown until apply. One it gives
// null, as a module does with a variable its caller leaves out, is not set. A
// block that a dynamic one makes is, though the configuration of a plan does not
// list it.
func (p *Plan) Configured(r Resource, name string) bool {
	if r.Azure != nil && r.Azure.As != "" {
		return r.Azure.given[name]
	}
	if l := p.links[r.n]; l != nil {
		if set, told := l.set[name]; told || l.whole {
			return set
		}
	}
	p.unreadFor(r)
	return p.unlisted[r.n][name] || p.set[r.configAddress][name] && !p.leftUnset(r, name)
}

// Stands says whether r has a value of its own at the attribute name: the
// configuration sets it, or the provider kept the one it had. A configuration
// that no longer states a setting the provider also computes, such as the
// architectures of a function, leaves the setting as it is.
//
// The value kept is not told where the change gives r another value at one of
// beside. A provider then shows the old value until the apply, though the new
// one of the other attribute decides it, as the size of a disk does its tier.
// Nor is one that names a resource the change deletes or replaces. A 0 and an empty text
// are what a provider writes for an attribute its cloud leaves out.
//
// values are the attributes of r, which may be those of an offered change.
func (p *Plan) Stands(r Resource, values Object, name string, beside ...string) bool {
	if values.Given(name) || p.Configured(r, name) {
		return true
	}
	kept, err := values.Get(name)
	if err != nil || kept.State != Known || !holdsValue(kept.Raw) || r.Azure != nil && r.Azure.As != "" {
		return false
	}
	switch value := kept.Raw.(type) {
	case string:
		if value == "" || p.goes(value) {
			return false
		}
	case json.Number:
		// It is 0 when no digit before the exponent is another.
		if digits, _, _ := strings.Cut(strings.ToLower(value.String()), "e"); !strings.ContainsAny(digits, "123456789") {
			return false
		}
	}
	return !slices.ContainsFunc(beside, func(other string) bool {
		was, wasErr := r.Before.Get(other)
		is, isErr := values.Get(other)
		return wasErr != nil || isErr != nil || was.State != is.State || !reflect.DeepEqual(was.Raw, is.Raw)
	})
}

// goes says id is that of a resource the change deletes or replaces.
func (p *Plan) goes(id string) bool {
	p.answering.Lock()
	defer p.answering.Unlock()
	if p.gone == nil {
		p.gone = map[string]bool{}
		for _, r := range p.Resources {
			was, err := r.Before.Get("id")
			own, isText := was.Raw.(string)
			if err != nil || !isText {
				continue
			}
			if is, err := r.After.Get("id"); err == nil && is.Raw != own {
				p.gone[own] = true
			}
		}
	}
	return p.gone[id]
}

// NamedIn says a resource of resourceType holds the id of r at path, whether or
// not its configuration names r there, as an address holds the instance that
// another resource attached it to.
func (p *Plan) NamedIn(r Resource, resourceType, path string) bool {
	id, err := r.After.Get("id")
	own, isText := id.Raw.(string)
	if err != nil || !isText || own == "" {
		return false
	}
	p.answering.Lock()
	defer p.answering.Unlock()
	at := question{from: resourceType, path: path}
	ids, read := p.held[at]
	if !read {
		ids = map[string]bool{}
		for _, other := range p.ofType[resourceType] {
			if value, err := other.After.Get(path); err == nil {
				if text, isText := value.Raw.(string); isText {
					ids[text] = true
				}
			}
		}
		p.held[at] = ids
	}
	return ids[own]
}

// Unlinked says a resource of resourceType referred to r at path before the
// change, and none does after it.
func (p *Plan) Unlinked(r Resource, resourceType, path string) bool {
	before, was := p.Stood(r)
	if before == p {
		return false
	}
	if found, _ := before.referrers(was, resourceType, path); len(found) == 0 {
		return false
	}
	found, _ := p.referrers(r, resourceType, path)
	return len(found) == 0
}

// ReferencedMoves says whether the change gives the resource of resourceType
// that the attribute at path of r refers to another value at the attribute name,
// or makes r refer to one that has another value. A resource that takes the
// setting over shows its old value until the apply, as the instances of a
// database cluster do.
func (p *Plan) ReferencedMoves(r Resource, path, resourceType, name string) bool {
	before, was := p.Stood(r)
	if before == p {
		return false
	}
	is, ok := p.Referenced(r, path, resourceType)
	had, stood := before.Referenced(was, path, resourceType)
	if !ok || !stood {
		return false
	}
	to, err := is.Get(name)
	from, wasErr := had.Get(name)
	return err == nil && wasErr == nil && (to.State != from.State || !reflect.DeepEqual(to.Raw, from.Raw))
}

// ReferencedConfigured says whether the configuration of the resource of
// resourceType that the attribute at path of r refers to sets the attribute
// name. It is false when the reference is not resolved.
func (p *Plan) ReferencedConfigured(r Resource, path, resourceType, name string) bool {
	in, other, _, ok := p.referenced(r, path, resourceType, true)
	return ok && in.Configured(other, name)
}

// referenced answers the one resource of resourceType the attribute at path
// of r refers to, as r uses it, and the plan it is in: p, or that of what stood
// before the change.
//
// A path with Through in it goes on from what its first part refers to, as
// subnet_id > aws_subnet.vpc_id is the VPC of the subnet of an instance. A first
// part that names several, as vpc_zone_identifier does, goes on from each, and
// has an answer where all of them lead to one.
func (p *Plan) referenced(r Resource, path, resourceType string, ownKey bool) (in *Plan, found Resource, byKey, ok bool) {
	if first, rest, further := strings.Cut(path, Through); further {
		kind, attribute, _ := strings.Cut(rest, ".")
		in, between, picked, ok := p.referenced(r, first, kind, ownKey)
		if !ok {
			found, byKey, ok = p.agreed(p.several(r, first, kind), attribute, resourceType, ownKey)
			return p, found, byKey, ok
		}
		in, found, byKey, ok = in.referenced(between, attribute, resourceType, ownKey)
		return in, found, byKey || picked, ok
	}
	found, byKey, ok = p.meant(r, path, resourceType, ownKey)
	if !ok {
		return p, Resource{}, false, false
	}
	in, found, of := p.used(r, path, found)
	return in, found, byKey, of.not == ""
}

// several answers the resources of resourceType that the attribute at path of r
// names, each instance of a block it names as a whole. Those that the plan does
// not hold are not among them.
func (p *Plan) several(r Resource, path, resourceType string) []Resource {
	prefix := strings.TrimSuffix(r.configAddress, configName(r.configAddress))
	targets, ok := p.follow(prefix, "", p.refs(r, strings.ReplaceAll(path, "[].", ".")), 0)
	if !ok {
		return nil
	}
	var found []Resource
	for _, t := range p.among(targets, resourceType) {
		for _, other := range p.configuredAt[t.address] {
			if readAs(other.Type) == readAs(resourceType) && t.names(other, r) {
				found = append(found, other)
			}
		}
	}
	return found
}

// agreed answers the one resource of resourceType that the attribute at path
// of each of from refers to. ok is false where one leads to another, or to none
// that the plan holds.
func (p *Plan) agreed(from []Resource, path, resourceType string, ownKey bool) (found Resource, byKey, ok bool) {
	for i, each := range from {
		_, other, picked, ok := p.referenced(each, path, resourceType, ownKey)
		if !ok || i > 0 && other.Address != found.Address {
			return Resource{}, false, false
		}
		found, byKey = other, byKey || picked
	}
	return found, byKey, len(from) > 0
}

// meant answers the one resource of resourceType the attribute at path of r
// refers to, as it stands in p. A reference to the same attribute of another resource is
// that resource's own: a function_name of aws_lambda_alias.live.function_name
// is the name of the function the alias is for. One that the configuration writes
// out is read as called says. With ownKey, an instance
// each.key or count.index picks is read as resolve says, and byKey tells of
// it.
func (p *Plan) meant(r Resource, path, resourceType string, ownKey bool) (found Resource, byKey, ok bool) {
	of := r
	name := strings.ReplaceAll(path, "[].", ".")
	for range maxInputDepth {
		refs := p.refs(r, name)
		if found, picked, ok := p.resolve(r, refs, resourceType, ownKey); ok {
			return found, byKey || picked, true
		}
		between, picked, ok := p.resolve(r, refs, "", ownKey)
		ofParent := r.Azure != nil && r.Azure.ofParent[name] ||
			p.Preview != nil && ok && len(p.references[between.configAddress][name]) > 0
		if !ok || !ofParent && !slices.ContainsFunc(refs, func(ref string) bool {
			return strings.HasPrefix(ref, configName(between.configAddress)) && strings.HasSuffix(ref, "."+name)
		}) {
			break
		}
		r, byKey = between, byKey || picked
	}
	if found, _, ok = p.onlyOne(of, path, resourceType); !ok && !p.links[of.n].told(name) {
		found, ok = p.called(of, path, resourceType)
	}
	if !ok {
		p.unproven(of, name, false)
	}
	return found, false, ok
}

// readAs answers the type a mapping refers to a resource of resourceType by.
// Google's regional instance template has the attributes of the global one,
// and a group of instances is made from either.
func readAs(resourceType string) string {
	if resourceType == "google_compute_region_instance_template" {
		return "google_compute_instance_template"
	}
	return resourceType
}

// resolve answers the one resource instance of resourceType that refs, the
// references of one expression of r, name; of any type when resourceType is
// empty. An instance of a module refers to its own resources and to those of
// the modules that call it, never to another instance's. With ownKey, a
// reference that picks its instance with each.key or count.index is read as
// the one with the key of r, or of the module call the expression is in, and
// byKey says so; one with no such instance is not resolved.
func (p *Plan) resolve(r Resource, refs []string, resourceType string, ownKey bool) (one Resource, byKey, ok bool) {
	targets, ok := p.follow(strings.TrimSuffix(r.configAddress, configName(r.configAddress)), "", refs, 0)
	// Terraform lists a reference with and without its attribute, as
	// aws_rds_cluster.main[1].id and aws_rds_cluster.main[1]: one target.
	slices.SortFunc(targets, func(a, b target) int {
		return cmp.Or(cmp.Compare(a.address, b.address), cmp.Compare(a.key, b.key), cmp.Compare(a.inside, b.inside), cmp.Compare(a.is, b.is))
	})
	targets = p.among(slices.Compact(targets), resourceType)
	if !ok || len(targets) != 1 {
		return Resource{}, false, false
	}
	t := targets[0]
	var found []Resource
	for _, other := range p.configuredAt[t.address] {
		if (resourceType == "" || readAs(other.Type) == readAs(resourceType)) && t.names(other, r) {
			found = append(found, other)
		}
	}
	if len(found) > 1 && t.ownKey && ownKey {
		// The expression is of the step after the modules the target is
		// in: r itself, or the call of a module r is in.
		key := r.steps[len(found[0].steps)-1].key
		found = slices.DeleteFunc(found, func(other Resource) bool { return key == "" || other.key() != key })
		byKey = true
	}
	if len(found) != 1 {
		return Resource{}, false, false
	}
	return found[0], byKey, true
}

// addressStep is one step of an instance's address: a module call or the
// resource, as module.edge or aws_lb.web, and its instance key with its
// brackets, empty when it has none.
type addressStep struct {
	name, key string
}

// key is the instance key of the resource, with its brackets.
func (r Resource) key() string { return r.steps[len(r.steps)-1].key }

// Module is the address of the module the resource is in, or the name of its
// stack of CloudFormation, and empty for one at the root.
func (r Resource) Module() string {
	if r.CloudFormation != nil {
		return r.Address[:max(0, strings.LastIndex(r.Address, "/"))]
	}
	var module strings.Builder
	for _, step := range r.steps[:max(0, len(r.steps)-1)] {
		module.WriteString(step.name + step.key + ".")
	}
	return module.String()
}

var addressSteps = regexp.MustCompile(`(module\.[A-Za-z_][A-Za-z0-9_-]*|(?:data\.)?[a-z][a-z0-9_]*\.[A-Za-z_][A-Za-z0-9_-]*)(\[(?:[0-9]+|"(?:[^"\\]|\\.)*")\])?(?:\.|$)`)

// stepsOf answers the steps of a resource's address, the resource last.
func stepsOf(address string) []addressStep {
	var steps []addressStep
	for _, match := range addressSteps.FindAllStringSubmatch(address, -1) {
		steps = append(steps, addressStep{name: match[1], key: match[2]})
	}
	if len(steps) == 0 {
		return []addressStep{{name: address}}
	}
	return steps
}

// side is a resource's attributes after the change, or before one that
// deletes it.
func (r Resource) side() Object {
	if r.Deletes() {
		return r.Before
	}
	return r.After
}

// configName is the last step of a configuration address, as aws_lb.web of
// module.edge.aws_lb.web.
func configName(address string) string {
	parts := strings.Split(address, ".")
	if len(parts) < 2 {
		return address
	}
	if len(parts) >= 3 && parts[len(parts)-3] == "data" {
		return strings.Join(parts[len(parts)-3:], ".")
	}
	return strings.Join(parts[len(parts)-2:], ".")
}

// target is a resource a reference names: its address in the module, and
// the instance key when the reference picks one. ownKey says the reference
// picks it with each.key or count.index, and reads nothing else of either.
//
// inside are the instance keys of the module calls whose outputs the
// reference went into, each with its brackets and a line's end, so that a
// resource of module.net["b"] is not read for one of module.net["a"].
type target struct {
	address, key string
	ownKey       bool
	inside       string
	// is, when set, is the number of the one resource the reference names.
	is int
}

// follow answers the resources refs name, in the module at prefix, through
// the module's input variables and the outputs of the modules it calls. ok is
// false when a reference names something it cannot follow, such as a local
// value. inside is that of target, for the module at prefix.
func (p *Plan) follow(prefix, inside string, refs []string, depth int) ([]target, bool) {
	if depth > maxInputDepth {
		return nil, false
	}
	keyed, byKey := map[string][]string{}, map[string]bool{}
	var bases []string
	var through []target
	var picks []string
	for _, ref := range refs {
		if strings.HasPrefix(ref, "each.") || strings.HasPrefix(ref, "count.") {
			picks = append(picks, ref)
		}
	}
	ownKey := len(slices.Compact(picks)) == 1 && (picks[0] == "each.key" || picks[0] == "count.index")
	for i, ref := range refs {
		if slices.ContainsFunc(neutral, func(n string) bool { return strings.HasPrefix(ref, n) }) {
			continue
		}
		if t, one := targetOf(ref); one {
			through = append(through, t)
			continue
		}
		// Terraform lists var.subnets[0] and then var.subnets: one
		// reference, and what holds it.
		if (strings.HasPrefix(ref, "module.") || strings.HasPrefix(ref, "var.")) && i > 0 && within(refs[i-1], ref) {
			continue
		}
		if call, output, rest, isOutput := outputOf(ref); isOutput {
			inner := prefix + call.name + "."
			s, stated := p.output(inner, output)
			if !stated || !s.constant && len(s.refs) == 0 {
				return nil, false
			}
			more, ok := p.follow(inner, inside+call.key+"\n", s.refs, depth+1)
			if ok {
				more, ok = p.part(more, rest)
			}
			if !ok {
				return nil, false
			}
			for _, t := range more {
				// The output's list may be picked from by a key of the one
				// that refers, which the plan does not tie to an instance.
				t.ownKey = false
				through = append(through, t)
			}
			continue
		}
		if name, rest, isVar := inputOf(ref); isVar {
			inputs, called := p.inputs[prefix]
			if !called {
				return nil, false
			}
			outside := inside
			if inside != "" {
				last := strings.LastIndex(strings.TrimSuffix(inside, "\n"), "\n")
				outside = inside[:last+1]
			}
			more, ok := p.follow(callerOf(prefix), outside, inputs[name], depth+1)
			if ok {
				more, ok = p.part(more, rest)
			}
			if !ok {
				return nil, false
			}
			for _, t := range more {
				if inside != "" || t.inside != "" {
					through = append(through, t)
					continue
				}
				if !slices.Contains(bases, t.address) {
					bases = append(bases, t.address)
				}
				if t.key != "" {
					keyed[t.address] = append(keyed[t.address], t.key)
				}
				byKey[t.address] = t.ownKey
			}
			continue
		}
		address, key, named := resourceOf(ref)
		if !named || strings.HasPrefix(ref, "module.") || strings.HasPrefix(ref, "local.") {
			return nil, false
		}
		base := prefix + address
		if !slices.Contains(bases, base) {
			bases = append(bases, base)
			byKey[base] = ownKey
		}
		if key != "" {
			keyed[base] = append(keyed[base], key)
		}
	}
	out := through
	for _, base := range bases {
		if keys := keyed[base]; len(keys) > 0 {
			for _, key := range keys {
				out = append(out, target{address: base, key: key, inside: inside})
			}
			continue
		}
		out = append(out, target{address: base, ownKey: byKey[base], inside: inside})
	}
	return out, true
}

// targetZones answers the zones of the subnets a target names: every
// instance, or the one its key picks. ok is false when it names no subnet
// the plan holds, or a zone is not known until apply.
func (p *Plan) targetZones(from Resource, t target) ([]string, bool) {
	var zones []string
	if strings.Contains(t.address, "data.") {
		for _, read := range p.read {
			if read.kind != "aws_subnet" || BlockAddress(read.address) != t.address || t.key != "" && read.address != t.address+t.key {
				continue
			}
			zone, ok := read.values["availability_zone"].(string)
			if !ok || zone == "" {
				return nil, false
			}
			zones = append(zones, zone)
		}
		return zones, len(zones) > 0
	}
	for _, r := range p.configuredAt[t.address] {
		if r.Type != "aws_subnet" || !t.names(r, from) {
			continue
		}
		zone, ok := subnetZone(r)
		if !ok {
			return nil, false
		}
		zones = append(zones, zone)
	}
	return zones, len(zones) > 0
}

// subnetZone answers the zone of a subnet the plan makes, changes or keeps.
func subnetZone(r Resource) (string, bool) { return zoneIn(r.After) }

// zoneIn answers the zone that one side of a subnet states.
func zoneIn(side Object) (string, bool) {
	value, err := side.Get("availability_zone")
	if err != nil || value.State != Known {
		return "", false
	}
	zone, ok := value.Raw.(string)
	return zone, ok && zone != ""
}

// Zones answers the zones of every subnet the plan makes, changes, keeps or
// reads from its prior state, sorted, each once.
func (p *Plan) Zones() []string {
	found := map[string]bool{}
	for _, r := range p.Resources {
		if r.Type != "aws_subnet" {
			continue
		}
		for _, side := range []Object{r.Before, r.After} {
			if value, err := side.Get("availability_zone"); err == nil && value.State == Known {
				if zone, ok := value.Raw.(string); ok && zone != "" {
					found[zone] = true
				}
			}
		}
	}
	for _, read := range p.read {
		if zone, ok := read.values["availability_zone"].(string); read.kind == "aws_subnet" && ok && zone != "" {
			found[zone] = true
		}
	}
	return slices.Sorted(maps.Keys(found))
}

// subnetByID answers the zone of a subnet the plan or its prior state holds,
// found by its id.
func (p *Plan) subnetByID(id string) (string, bool) {
	for _, r := range p.ofType["aws_subnet"] {
		for _, side := range []Object{r.Before, r.After} {
			if value, err := side.Get("id"); err == nil && value.State == Known && value.Raw == id {
				return zoneIn(side)
			}
		}
	}
	for _, read := range p.read {
		if read.kind == "aws_subnet" && read.values["id"] == id {
			zone, ok := read.values["availability_zone"].(string)
			return zone, ok && zone != ""
		}
	}
	return "", false
}

// subnetIDs answers the subnet ids an attribute or a block's attribute
// states. known is false when any is not known until apply, and the ids
// answered are then those the plan knows.
func subnetIDs(object Object, path string) (ids []string, known bool) {
	block, inner, isBlock := strings.Cut(path, "[].")
	if !isBlock {
		value, err := object.Get(path)
		if err != nil || value.State == Unknown {
			return nil, false
		}
		return texts(value.Raw), true
	}
	value, err := object.Get(block)
	if err != nil || value.State == Unknown {
		return nil, false
	}
	list, _ := value.Raw.([]any)
	for n := range list {
		more, known := subnetIDs(object, fmt.Sprintf("%s[%d].%s", block, n, inner))
		if !known {
			return nil, false
		}
		ids = append(ids, more...)
	}
	return ids, true
}

// hasGap says an item of a list is not known until apply. The list then holds
// nothing in its place.
func hasGap(value Value) bool {
	list, _ := value.Raw.([]any)
	return slices.Contains(list, nil)
}

// texts answers a value's texts: the text itself, or each text of a list.
func texts(raw any) []string {
	switch v := raw.(type) {
	case string:
		if v != "" {
			return []string{v}
		}
	case []any:
		var out []string
		for _, item := range v {
			if text, ok := item.(string); ok && text != "" {
				out = append(out, text)
			}
		}
		return out
	}
	return nil
}
