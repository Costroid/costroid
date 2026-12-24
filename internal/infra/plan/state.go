package plan

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// StateFile is one state as a file holds it, and the name to tell it by where
// several are read together.
type StateFile struct {
	Name string
	Data []byte
}

// ParseStates reads what runs from the states of Terraform and OpenTofu, as one
// plan that changes nothing. Each is the output of terraform show -json for a
// state, or for a saved plan, whose prior state it then reads, or the state
// itself in version 4 of its format, as terraform state pull prints it.
//
// A state holds each resource's attributes as the cloud last answered them. It
// holds no configuration, so what one resource refers to is told by the ids,
// ARNs and names it holds of the others, in whichever of the states they stand.
//
// With several states each address starts with the name of its own, as
// StateOf cuts it.
//
// A state holds secrets. No error of this function states a value of one.
func ParseStates(states ...StateFile) (*Plan, error) {
	p := newPlan()
	p.Standing = &Standing{}
	s := &standing{plan: p}
	for _, state := range states {
		s.prefix = ""
		if len(states) > 1 {
			s.prefix = state.Name + stateMark
			p.Standing.States = append(p.Standing.States, state.Name)
		}
		s.group = fmt.Sprint(len(p.Standing.States))
		if err := s.read(state.Data); err != nil {
			if len(states) > 1 {
				return nil, fmt.Errorf("%s: %w", state.Name, err)
			}
			return nil, err
		}
	}
	if err := s.link(); err != nil {
		return nil, err
	}
	return p, nil
}

// Standing is what a plan read from states has beside its resources.
type Standing struct {
	// States are the names of the states where several were read.
	States []string
}

// stateMark stands between the name of a state and an address in it.
const stateMark = ": "

// StateOf cuts an address of p into the name of its state, empty where one
// state was read, and the address in it.
func (p *Plan) StateOf(address string) (state, inside string) {
	if p.Standing == nil {
		return "", address
	}
	for _, name := range p.Standing.States {
		if rest, ok := strings.CutPrefix(address, name+stateMark); ok && len(name) >= len(state) {
			state, inside = name, rest
		}
	}
	if inside == "" {
		return "", address
	}
	return state, inside
}

// matched says that what one resource of the plan refers to is told by the
// values they share, and not by references of a configuration. One value can
// then name resources of several types, of which the reader asks for one.
func (p *Plan) matched() bool { return p.Preview != nil || p.Standing != nil }

// stood is a managed resource of a state, before its links are found.
type stood struct {
	Resource
	// written is the type as the state has it, and values its attributes.
	written string
	values  map[string]any
	// ref is a reference to it.
	ref string
	// from tells the provider configuration the state says the resource uses.
	from string
}

// standing reads states into a plan.
type standing struct {
	plan   *Plan
	prefix string
	// group tells the state being read from the others.
	group string
	all   []*stood
}

// rawState is the state as Terraform and OpenTofu keep it.
type rawState struct {
	Version   int `json:"version"`
	Resources []struct {
		Module    string `json:"module"`
		Mode      string `json:"mode"`
		Type      string `json:"type"`
		Name      string `json:"name"`
		Provider  string `json:"provider"`
		Instances []struct {
			IndexKey   any            `json:"index_key"`
			Deposed    string         `json:"deposed"`
			Attributes map[string]any `json:"attributes"`
			// AttributesFlat is how Terraform before 0.12 wrote them.
			AttributesFlat map[string]any `json:"attributes_flat"`
			Sensitive      []any          `json:"sensitive_attributes"`
		} `json:"instances"`
	} `json:"resources"`
}

// howToState says what to give.
const howToState = "Give the output of terraform show -json, or of terraform state pull, or of the same command of OpenTofu"

func (s *standing) read(data []byte) error {
	if len(data) > MaxBytes {
		return fmt.Errorf("the state is over %d bytes", MaxBytes)
	}
	var keys map[string]json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&keys); err != nil {
		// The decoder's own words can quote what it stopped at.
		if errors.Is(err, io.EOF) {
			return errors.New("the file is empty. The command that writes it failed, or wrote nothing")
		}
		return fmt.Errorf("the file does not read as the JSON of a state past byte %d. A state keeps its form as JSON alone. %s", decoder.InputOffset(), howToState)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("the file holds more than one JSON value. Give the output of one command")
	}
	switch {
	case keys["encrypted_data"] != nil:
		return errors.New("OpenTofu encrypted this state. Give the output of tofu show -json, which reads it")
	case ofCloudFormation(data) || ofPulumi(data) || keys["changes"] != nil && keys["format_version"] == nil:
		return fmt.Errorf("the file is no state of Terraform's or OpenTofu's, which are the ones this command reads. %s", howToState)
	case keys["version"] != nil && keys["format_version"] == nil:
		return s.raw(data)
	case keys["format_version"] == nil:
		return fmt.Errorf("the file states no format_version. %s", howToState)
	}
	var doc struct {
		FormatVersion    string `json:"format_version"`
		TerraformVersion string `json:"terraform_version"`
		Values           *struct {
			RootModule stateModule `json:"root_module"`
		} `json:"values"`
		PriorState struct {
			Values struct {
				RootModule stateModule `json:"root_module"`
			} `json:"values"`
		} `json:"prior_state"`
	}
	if !decode(data, &doc) {
		return fmt.Errorf("the state has a shape this release does not read. %s", howToState)
	}
	if major, _, _ := strings.Cut(doc.FormatVersion, "."); major != "1" {
		return errors.New("the state's format_version is not 1.x, which is what this release reads")
	}
	root := doc.PriorState.Values.RootModule
	if doc.Values != nil {
		root = doc.Values.RootModule
	}
	s.module(root, 0)
	return nil
}

// decode reads a document with its numbers as written.
func decode(data []byte, into any) bool {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	return decoder.Decode(into) == nil
}

// module takes the resources of a module as terraform show -json writes them.
func (s *standing) module(m stateModule, depth int) {
	if depth > maxModuleDepth {
		return
	}
	for _, r := range m.Resources {
		s.take(r.Mode, r.Address, r.DeposedKey, r.Type, r.ProviderName, r.Values, r.SensitiveValues)
	}
	for _, child := range m.ChildModules {
		s.module(child, depth+1)
	}
}

// providerName matches the provider of a raw state, with the module and the
// alias of its configuration around it.
var providerName = regexp.MustCompile(`provider\["([^"]+)"\]`)

// raw takes the resources of a state as Terraform keeps it.
func (s *standing) raw(data []byte) error {
	var doc rawState
	if !decode(data, &doc) {
		return fmt.Errorf("the state has a shape this release does not read. %s", howToState)
	}
	if doc.Version != 4 {
		return fmt.Errorf("the state is in version %d of its format, and this release reads version 4. Give the output of terraform show -json", doc.Version)
	}
	for _, r := range doc.Resources {
		block := r.Type + "." + r.Name
		if r.Mode == "data" {
			block = "data." + block
		}
		if r.Module != "" {
			block = r.Module + "." + block
		}
		name := providerName.FindStringSubmatch(r.Provider)
		if name == nil {
			return fmt.Errorf("the state does not say which provider made %s. Give the output of terraform show -json", block)
		}
		for _, instance := range r.Instances {
			address := block
			switch key := instance.IndexKey.(type) {
			case string:
				quoted, _ := json.Marshal(key)
				address += "[" + string(quoted) + "]"
			case json.Number:
				address += "[" + key.String() + "]"
			}
			if instance.Attributes == nil && instance.AttributesFlat != nil {
				return fmt.Errorf("the state holds %s as Terraform before 0.12 wrote it. Give the output of terraform show -json", address)
			}
			before := len(s.all)
			s.take(r.Mode, address, instance.Deposed, r.Type, name[1], instance.Attributes, sensitiveOf(instance.Sensitive))
			if len(s.all) > before {
				s.all[before].from = r.Provider
			}
		}
	}
	return nil
}

// sensitiveOf marks the attributes a raw state lists as sensitive, each as a
// whole.
func sensitiveOf(paths []any) map[string]any {
	marks := map[string]any{}
	for _, path := range paths {
		steps, _ := path.([]any)
		if len(steps) == 0 {
			continue
		}
		first, _ := steps[0].(map[string]any)
		if name, ok := first["value"].(string); ok {
			marks[name] = true
		}
	}
	return marks
}

func (s *standing) take(mode, address, deposed, kind, provider string, values map[string]any, sensitive any) {
	if values == nil {
		values = map[string]any{}
	}
	if mode == "data" {
		s.plan.read = append(s.plan.read, readResource{address: s.prefix + address, kind: kind, values: values})
		return
	}
	if mode != "managed" {
		return
	}
	if deposed != "" {
		address += " (deposed object " + deposed + ")"
	}
	emptied(values)
	object := Object{value: values, sensitive: sensitive}
	at := fmt.Sprintf("%s.r%d", kind, len(s.all))
	s.all = append(s.all, &stood{
		Resource: Resource{
			Address: s.prefix + address, Type: kind, Provider: source(provider), Actions: []string{"no-op"},
			Before: object, After: object,
			configAddress: at, steps: []addressStep{{name: at}},
		},
		written: kind, values: values, ref: at + ".id", from: provider,
	})
	s.all[len(s.all)-1].from = s.group + provider
}

// namedBy are the attributes that others name a resource by, in the states of
// AWS's, Azure's and Google's providers. A reader asks for a resource of one
// type, so a name that resources of two types share names one of them.
var namedBy = []string{
	"id", "arn", "self_link", "self_link_unique", "name", "identifier", "unique_id",
	"address", "dataset_id", "dns_name", "domain_name", "ip_address", "key_id", "project_id", "public_dns", "public_ip", "url", "workspace_id",
	"custom_model_arn", "db_cluster_snapshot_arn", "db_cluster_snapshot_identifier", "db_snapshot_arn", "db_snapshot_identifier",
	"qualified_arn", "replication_instance_arn", "root_volume_id", "transit_gateway_attachment_id", "workstation_cluster_id",
}

// ownOnly are the attributes that hold a person's words, or the resource's own
// name, and name no other resource.
var ownOnly = []string{"id", "arn", "self_link", "name", "tags", "tags_all", "labels", "effective_labels", "terraform_labels", "description", "timeouts"}

// googleHost is the start of a link to a resource of Google Cloud, in whose
// place an id has nothing.
var googleHost = regexp.MustCompile(`^https://[a-z0-9.-]+\.googleapis\.com/(?:[a-z]+/)?(?:v[0-9][a-z0-9]*|beta|alpha)/`)

// plainID writes an id the one way, however a resource writes it.
func plainID(id string) string {
	if strings.HasPrefix(id, "https://") {
		return googleHost.ReplaceAllString(id, "")
	}
	if len(id) > 15 && strings.EqualFold(id[:15], "/subscriptions/") {
		return strings.ToLower(id)
	}
	return id
}

// link finds what the resources refer to and where they are, and hands them to
// the plan.
func (s *standing) link() error {
	p := s.plan
	named := map[string][]*stood{}
	for _, r := range s.all {
		for _, id := range r.ids() {
			if of := named[id]; len(of) == 0 || of[len(of)-1] != r {
				named[id] = append(of, r)
			}
		}
	}
	ofType := map[string][]*stood{}
	for _, r := range s.all {
		ofType[r.Type] = append(ofType[r.Type], r)
	}
	for _, r := range s.all {
		r.leaveOut(ofType)
	}
	azapi := false
	for _, r := range s.all {
		if r.ofAzapi() {
			if err := r.fromAzapi(); err != nil {
				return fmt.Errorf("%s: its body does not read", r.Address)
			}
			azapi = true
		}
		l := linking{of: r, named: named, set: map[string]bool{}, references: map[string][]string{}, blocks: map[string][][]string{}}
		for name, value := range r.values {
			if l.set[name] = holdsValue(value); !l.set[name] || slices.Contains(ownOnly, name) {
				continue
			}
			l.attribute(name, value)
		}
		p.set[r.configAddress], p.references[r.configAddress], p.blocks[r.configAddress] = l.set, l.references, l.blocks
	}
	s.place(named)
	for _, r := range s.all {
		p.add(r.Resource)
	}
	if azapi {
		return p.linkAzapi()
	}
	return nil
}

// beside is a block in which a provider lists, beside what the block of the
// configuration makes, what another resource makes. To read both would price a
// volume or a pool of nodes twice.
type beside struct {
	// block is the block, and names the attribute of it that holds what is of a
	// resource of type of.
	block, names, of, is string
	// within, when set, is the attribute of the other resource that names the
	// one with the block, whose item alone does not tell it.
	within string
	// own is the item the resource makes itself and states beside the block.
	own string
	// planned says the block is read so in a plan alone. What an attachment
	// names is no price of its own: a plan leaves the volume to who made it, and
	// a state, which holds what runs, counts it with its instance.
	planned bool
}

var listedBeside = map[string][]beside{
	"aws_instance":              volumesBeside,
	"aws_spot_instance_request": volumesBeside,
	"aws_dynamodb_table": {
		{block: "replica", names: "region_name", of: "aws_dynamodb_table_replica", is: "region", within: "global_table_arn"},
		{block: "global_secondary_index", names: "name", of: "aws_dynamodb_global_secondary_index", is: "index_name", within: "table_name"},
	},
	"aws_wafv2_web_acl": {
		{block: "rule", names: "name", of: "aws_wafv2_web_acl_rule", is: "name", within: "web_acl_arn"},
		{block: "rule", names: "name", of: "aws_wafv2_web_acl_rule_group_association", is: "rule_name", within: "web_acl_arn"},
	},
	"azurerm_virtual_machine":  {{block: "storage_data_disk", names: "managed_disk_id", of: "azurerm_managed_disk", is: "id"}},
	"google_container_cluster": {{block: "node_pool", names: "name", of: "google_container_node_pool", is: "name", within: "cluster", own: "default-pool"}},
}

var volumesBeside = []beside{
	{block: "ebs_block_device", names: "volume_id", of: "aws_ebs_volume", is: "id"},
	{block: "ebs_block_device", names: "volume_id", of: "aws_ebs_volume_copy", is: "id"},
	{block: "ebs_block_device", names: "volume_id", of: "aws_volume_attachment", is: "volume_id", planned: true},
}

// leaveOut takes out of r's blocks what another resource of the state makes.
func (r *stood) leaveOut(ofType map[string][]*stood) {
	for _, b := range listedBeside[r.Type] {
		items, _ := r.values[b.block].([]any)
		if len(items) == 0 || b.planned {
			continue
		}
		r.values[b.block] = slices.DeleteFunc(items, func(item any) bool {
			return b.own != "" && descend(item, step{key: b.names}) == b.own || r.isBeside(b, item, ofType)
		})
	}
}

// isBeside says another resource makes an item of r's block.
func (r *stood) isBeside(b beside, item any, ofType map[string][]*stood) bool {
	name, _ := descend(item, step{key: b.names}).(string)
	return name != "" && slices.ContainsFunc(ofType[b.of], func(other *stood) bool {
		is, _ := other.values[b.is].(string)
		if b.is == "region" {
			is = other.ownRegion()
		}
		of, _ := other.values[b.within].(string)
		return plainID(is) == plainID(name) && (b.within == "" || slices.Contains(r.ids(), plainID(of)))
	})
}

// ids are the values another resource can name r by.
func (r *stood) ids() []string {
	var ids []string
	for _, name := range namedBy {
		if text, _ := r.values[name].(string); text != "" {
			ids = append(ids, plainID(text))
		}
	}
	// A service states its task definition by family and revision where its
	// configuration does.
	if family, _ := r.values["family"].(string); family != "" {
		if revision, ok := r.values["revision"].(json.Number); ok {
			ids = append(ids, family+":"+revision.String())
		}
	}
	return ids
}

// emptied writes null for each empty text in a value, however deep. Most
// providers keep a text nobody set as an empty one, where a plan has null.
func emptied(value any) any {
	switch v := value.(type) {
	case string:
		if v == "" {
			return nil
		}
	case []any:
		for n := range v {
			v[n] = emptied(v[n])
		}
	case map[string]any:
		for name := range v {
			v[name] = emptied(v[name])
		}
	}
	return value
}

// holdsValue says an attribute has a value.
func holdsValue(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	}
	return true
}

// linking finds what the attributes of one resource refer to.
type linking struct {
	of    *stood
	named map[string][]*stood
	// parents says an id of Azure's names each resource it is a part of too.
	parents bool
	// doubts, when set, notes the paths at which one text names several
	// resources of a type that may each be the one meant.
	doubts     *doubts
	set        map[string]bool
	references map[string][]string
	blocks     map[string][][]string
}

// attribute adds what the value at path names, and what each attribute of the
// blocks in it does, as addReferences does for a configuration.
func (l linking) attribute(path string, value any) {
	switch v := value.(type) {
	case string:
		l.add(path, l.refs(v))
	case map[string]any:
		// The body of an azapi resource is one expression.
		l.add(path, l.within(v))
	case []any:
		for _, item := range v {
			block, isBlock := item.(map[string]any)
			if !isBlock {
				l.add(path, l.within(item))
				continue
			}
			for name, inner := range block {
				l.block(path+"."+name, inner)
			}
		}
	}
}

// block is attribute for an attribute of one instance of a block.
func (l linking) block(path string, value any) {
	if list, ok := value.([]any); ok && slices.ContainsFunc(list, func(item any) bool { _, is := item.(map[string]any); return is }) {
		l.attribute(path, value)
		return
	}
	refs := l.within(value)
	l.add(path, refs)
	if len(refs) > 0 {
		l.blocks[path] = append(l.blocks[path], refs)
	}
}

func (l linking) add(path string, refs []string) {
	if l.doubts != nil && l.doubts.met {
		l.doubts.at[path], l.doubts.met = true, false
	}
	for _, ref := range refs {
		if !slices.Contains(l.references[path], ref) {
			l.references[path] = append(l.references[path], ref)
		}
	}
}

// within answers what every text in a value names.
func (l linking) within(value any) []string {
	var refs []string
	switch v := value.(type) {
	case string:
		return l.refs(v)
	case []any:
		for _, item := range v {
			refs = append(refs, l.within(item)...)
		}
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(v)) {
			refs = append(refs, l.within(v[name])...)
		}
	}
	return refs
}

func (l linking) refs(text string) []string {
	var refs []string
	id := plainID(text)
	found := l.named[id]
	// A part of a resource of Azure's, as a frontend of a load balancer, has
	// the id of the resource with its own behind it.
	for (len(found) == 0 || l.parents) && strings.HasPrefix(id, "/subscriptions/") && strings.Count(id, "/") > 9 {
		id = id[:strings.LastIndex(id[:strings.LastIndex(id, "/")], "/")]
		found = append(slices.Clip(found), l.named[id]...)
	}
	if l.doubts != nil {
		found = l.doubts.nearest(l.of, found)
	}
	for _, other := range found {
		if other != l.of {
			refs = append(refs, other.ref)
		}
	}
	return refs
}

// awsZone matches an Availability Zone, whose Region is all but its letter.
var awsZone = regexp.MustCompile(`^([a-z]{2}(?:-[a-z]+)+-[0-9]+)[a-z]$`)

// googlePlace matches the region in a link to a resource of Google Cloud, or
// that of its zone.
var googlePlace = regexp.MustCompile(`/(?:regions|zones|locations)/([a-z]+-[a-z]+[0-9]+)`)

// ownRegion is the Region the resource's own attributes tell.
func (r *stood) ownRegion() string {
	if region, _ := r.values["region"].(string); region != "" {
		return region
	}
	for _, name := range []string{"arn", "id"} {
		if arn, _ := r.values[name].(string); strings.HasPrefix(arn, "arn:") {
			if parts := strings.SplitN(arn, ":", 6); len(parts) == 6 && parts[3] != "" {
				return parts[3]
			}
		}
	}
	if link, _ := r.values["self_link"].(string); link != "" {
		if match := googlePlace.FindStringSubmatch(link); match != nil {
			return match[1]
		}
	}
	if zone, _ := r.values["availability_zone"].(string); zone != "" {
		if match := awsZone.FindStringSubmatch(zone); match != nil {
			return match[1]
		}
	}
	return ""
}

// place finds the Region of each resource of AWS that states none: that of a
// resource it names, or the one Region of all the others of its state that use
// the same provider configuration. An older provider writes a Region nowhere
// but in the ARN, which not every resource has.
func (s *standing) place(named map[string][]*stood) {
	const aws = "hashicorp/aws"
	at := map[string]*stood{}
	used := map[string][]string{}
	var left []*stood
	for _, r := range s.all {
		at[r.configAddress] = r
		r.region = r.ownRegion()
		if r.Provider != aws {
			continue
		}
		if r.region == "" {
			left = append(left, r)
		} else if !slices.Contains(used[r.from], r.region) {
			used[r.from] = append(used[r.from], r.region)
		}
	}
	for range maxInputDepth {
		found := map[*stood]string{}
		for _, r := range left {
			if r.region != "" {
				continue
			}
			var regions []string
			for _, name := range slices.Sorted(maps.Keys(s.plan.references[r.configAddress])) {
				for _, ref := range s.plan.references[r.configAddress][name] {
					other := at[strings.TrimSuffix(ref, ".id")]
					// A name can be that of a resource in another Region.
					if other.Provider == aws && other.region != "" && !slices.Contains(regions, other.region) {
						regions = append(regions, other.region)
					}
				}
			}
			if len(regions) == 1 {
				found[r] = regions[0]
			}
		}
		if len(found) == 0 {
			break
		}
		for r, region := range found {
			r.region = region
		}
	}
	for _, r := range left {
		if regions := used[r.from]; r.region == "" && len(regions) == 1 {
			r.region = regions[0]
		}
	}
}
