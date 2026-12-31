// Package mapping reads the files that say how a resource type of a plan is
// priced: for each part of its cost, the price list attributes that pick one
// price and the quantity a month, each a CEL expression over the resource's
// attributes and the usage file.
//
// A file is strict YAML, and every expression is compiled and type-checked
// when the files load: an attribute path the provider's schema does not
// define, or a usage key or table the file does not declare, fails the load.
// A program runs under a cost limit, sees no clock and never sees a price: it
// answers text and quantities, and the estimate multiplies in decimal.
//
// attr, usage and location take a literal path or key, and each becomes a
// function of the kind the provider's schema or the file declares: text, a
// whole number, true or false, or a list. A path may end in a map's key, as
// metadata[0].annotations["run.googleapis.com/minScale"], and reads a text. A mapping that uses a value as
// another kind fails the load, before any plan is read.
//
// Three helpers lower a priced part's quality, and nothing else does.
// attr(path, default) that falls back to its default because the plan does
// not know the value gives defaulted_attribute, as location_of_subnets does
// when the plan does not tell the subnets' zone, and usage(key) gives
// assumed_usage. usage(key, default, reason) gives the default, at
// defaulted_attribute with the reason, when the usage file states no value.
// usage_stated(key) says whether the file states one, and lowers nothing.
// values(path) lists what the blocks of a list hold at a path, as
// metric_query[].metric[].period, and fails when the plan does not know one.
// referred_by(type, path) counts the plan's resources of the type that refer
// to this one, as a load balancer's rules, and referred_by(type, path,
// default) gives the default, at defaulted_attribute, when the plan cannot
// tell the count; a path inside a block, as
// frontend_ip_configuration[].gateway_load_balancer_frontend_ip_configuration_id,
// counts each block that refers to it. referrer_attr(type, path, attribute,
// default) reads an attribute of the one resource of the type that refers
// to this one, as a scale set reads its autoscale setting's minimum: none,
// several, or a reference the plan does not resolve gives the default, at
// defaulted_attribute. any_referrer(type, path, attribute) says whether one of
// them holds true at the attribute, as an event hub with capture does for its
// namespace, and referrer_numbers(type, path, attribute) lists the number each
// of them states there. plan_values(type, attribute, {path: text}) lists what the
// attribute states in each of the plan's resources of the type that states
// each text at its path, whether or not they refer to this one, as the
// virtual machines of the kind a reservation holds: one whose path is not
// known until apply is left out, at defaulted_attribute.
// shared(from, type, path, through, other, other_path) says whether each
// resource of the type that refers to this one refers to what a resource of
// other refers to as well, as the load balancers of a web ACL that Shield
// protects; "a or b" at type, path and through asks it of two types together.
// in_plan(type) counts the plan's resources of a type. The path
// of a reference may go through other resources, as
// subnet_id > aws_subnet.vpc_id, and through several that all lead to one, as
// vpc_zone_identifier > aws_subnet.vpc_id.
// month_days() is the days of the month priced, for a
// price stated a day, as month_hours() is its hours. own_arn() is the ARN that a
// change set tells of a resource whose type in the provider states none, and
// empty otherwise. rank_in_region() is the
// resource's place among the plan's resources of its type in its region,
// counted from 1, those that stand before the change first and then in address
// order, for a price the first few share, or with a
// path, among those that state the same there, and
// numbers(text, separator) the whole numbers among a text's words, as the
// vCPUs and MiB of n2-custom-4-20480. sum(list) adds a list of whole numbers
// up, as the capacity of each of a table's indexes. quantities(path,
// default, unit) adds up what a list of containers asks for at a path, as
// Kubernetes writes it, in thousandths or in Ki, with the default for one
// that asks for nothing. region() is the resource's region, or the provider's
// at defaulted_attribute when the configuration sets the resource's to a value
// the plan does not know, location(path)
// the place a zone attribute is priced in, which reads the zone through
// attr, and
// location_of_subnets(path, ...) the place of the subnets the paths name.
// location_of_subnets_via(path, type, subnet path, ...) reads the subnets
// of the resource of that type the path refers to, as a database's subnet
// group, and ref_attr(path, type, attribute, default) an attribute of the
// resource the path refers to, as an instance reads its cluster's storage
// type: a reference the plan does not resolve gives the default, at
// defaulted_attribute. sku_attr(component, column) is a number the price an
// earlier component picked states, as the vCPUs of an instance class.
// table(name) is a map of texts the file states, and at() the moment the
// estimate prices, which the person names: no program reads the clock.
// tier_minimum, a decimal and no program, picks the price of a part the
// price list states in quantity tiers, and tiers splits one quantity over
// them. each prices a part once for every block of a list, and a path then
// writes [each] for the block's place, as
// ebs_block_device[each].volume_size. The tags are ordered: complete, assumed_usage, defaulted_attribute, then
// unsupported, and a resource takes the worst of its parts.
//
// The parts of a plan that pay one price in tiers fill its tiers together,
// whatever their resources and types, since a provider counts the use of a
// whole account: those of a resource that stands before the change first, then
// each in address order. tiers_alone says each resource has tiers of its own.
//
// let states an expression once, under a name every other expression of the
// file may read, as the launch template's instance type a group's parts all
// read. A name is read when an expression reaches it, once for each part, and
// what it lowers the part's quality by counts as if it were written out. A
// name that reads itself, or one no expression reads, fails the load.
//
// in_body names what Azure's own form of a resource states and the provider has
// no attribute for, as the instances a firewall is prescaled to, each with its
// kind. attr reads it like an attribute, and a plan of the provider has none.
//
// by_use, a CEL bool, says a resource has no fixed monthly charge, as a key
// vault that pays for its operations alone. One whose usage no one stated is
// then named with what its use adds, and is not counted as unsupported.
//
// rank_by, a CEL text, says which of the plan's resources of the type
// rank_in_region() and first_in_region() count together: those that answer the
// same text, as Google counts the forwarding rules of each kind of load
// balancer apart. It reads no rank itself. rank_with names other types whose
// resources are counted with them, as each kind of resource that runs a
// Dedicated Instance and so makes a Region pay one fee.
//
// remedies names, for a kind of waste, the one setting that ends it: the
// waste's pattern, the components that are its cost, the attribute to
// change and, as a CEL text, the value to give it. An empty text says no
// value ends the cost. A remedy with neither says that another resource's
// setting ends it, as the version of an Aurora instance is its cluster's. first_lasting(table, prefix, months) reads a table
// of moments: of the keys that start with the prefix it answers the rest of
// the one whose moment comes first among those at least the months after the
// day of at(), as the oldest major version with a year of standard support
// left. When none lasts so long it answers the one that lasts longest, and
// "" when every moment has passed. The remedy states the moment beside the
// value.
//
// bill_id is a CEL text over the resource's attributes before the change: the
// id the provider writes for the resource on the bill, FOCUS's ResourceId. A
// rule with off states why it answers nothing yet. Its parts name the ones the
// bill charges under other ids: value is one, and values a list of them.
package mapping

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math/big"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Costroid/costroid/internal/focusfile"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common"
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/operators"
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/common/types/traits"
	"cel.dev/cel-go/ext"
	"cel.dev/cel-go/parser"
	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// Schema is the format a mapping file states.
const Schema = "costroid.mapping/v1"

// CostLimit bounds what one program may compute. The costliest program of the
// mappings shipped costs under a tenth of it on every golden plan.
const CostLimit = 1_000

// costLimit is the bound the programs are made with, lowered by the test that
// holds the shipped programs under a tenth of CostLimit.
var costLimit uint64 = CostLimit

// Quality says how much of a priced part the plan stated.
type Quality int

// The quality tags, from best to worst.
const (
	Complete Quality = iota
	AssumedUsage
	DefaultedAttribute
	Unsupported
)

var qualityNames = []string{"complete", "assumed_usage", "defaulted_attribute", "unsupported"}

func (q Quality) String() string { return qualityNames[q] }

// Global is the location of a mapping whose type has one price in every
// region.
const Global = `"global"`

// SharesTiers says a part of the mapping fills the tiers of its price together
// with other parts of the plan.
func (m *Mapping) SharesTiers() bool {
	return slices.ContainsFunc(m.Components, func(c Component) bool { return len(c.Tiers) > 0 && !c.TiersAlone })
}

// OnePlace says the mapping's location is a text and no program, so a price
// of it holds in every region: Global, or AWS's aws-other.
func (m *Mapping) OnePlace() bool {
	return strings.HasPrefix(m.Location, `"`) && strings.Count(m.Location, `"`) == 2 && strings.HasSuffix(m.Location, `"`)
}

// Mapping is one file: how one resource type of one provider is priced.
type Mapping struct {
	Schema   string `yaml:"schema"`
	Provider string `yaml:"provider"`
	Type     string `yaml:"type"`
	// ProviderVersion and SchemaVersion are the provider release and the
	// type's schema version the paths were checked against.
	ProviderVersion string `yaml:"provider_version"`
	SchemaVersion   int    `yaml:"schema_version"`
	// Sources are the pages the file's rules come from.
	Sources []Source `yaml:"sources"`
	// Usage declares the usage keys the file reads.
	Usage map[string]UsageKey `yaml:"usage"`
	// Location, a CEL text, is where the resource's prices are: region(),
	// the default, or location(path) of its zone.
	Location string `yaml:"location"`
	// Tables are named maps of texts the file's expressions read through
	// table(name), such as the day each version's standard support ends.
	Tables map[string]Table `yaml:"tables"`
	// Let states expressions by name, for the file's other expressions to
	// read: what several parts of the file would each write out is stated
	// once.
	Let map[string]string `yaml:"let"`
	// Inherits names top-level attributes the resource takes from another
	// resource of the plan when its own value is not known until apply, as
	// a read replica runs its source's engine.
	Inherits map[string]Inherit `yaml:"inherits"`
	// InBody are attributes, each with its kind, that Azure's own form of the
	// resource states and the provider has none for, as the instances a
	// firewall is prescaled to. A plan of the provider states none of them.
	InBody map[string]string `yaml:"in_body"`
	// ByUse, a CEL bool, says a resource has no fixed monthly charge: what it
	// costs is what its use adds. Without it, a resource whose only parts
	// left wait for the usage file is not priced, as a fixed charge may be
	// among what the file does not price.
	ByUse string `yaml:"by_use"`
	// RankBy, a CEL text, says which resources of the type
	// rank_in_region() counts together: those that answer the same.
	RankBy string `yaml:"rank_by"`
	// RankWith names the other types whose resources rank_in_region() counts
	// among those of this one, where their own rank_by answers the same, as
	// all that make a Region pay a fee once.
	RankWith []string `yaml:"rank_with"`
	// NotPriced names the parts of the type's cost the file does not price.
	NotPriced  []NotPriced `yaml:"not_priced"`
	Components []Component `yaml:"components"`
	// Remedies are the settings that end a kind of waste, by name.
	Remedies map[string]Remedy `yaml:"remedies"`
	// BillID, when set, is the id the bill writes for the resource.
	BillID *BillID `yaml:"bill_id"`
	// Cheaper are the rules of CheaperRules for the type, in the file's order.
	Cheaper []Cheaper `yaml:"-"`

	file     string
	location cel.Program
	let      map[string]cel.Program
	byUse    cel.Program
	rankBy   cel.Program
	tables   map[string]ref.Val
}

// Remedy is one setting that ends one kind of waste.
type Remedy struct {
	// Pattern is the waste's name, as AWS RDS Extended Support.
	Pattern string `yaml:"pattern"`
	// Parts are the components the waste's cost is: a resource with none of
	// them has nothing to remedy.
	Parts []string `yaml:"parts"`
	// Setting is the top-level text attribute to change, empty when another
	// resource holds the setting that ends the cost.
	Setting string `yaml:"setting"`
	// Value, a CEL text, is the value to give it, and answers an empty text
	// when none ends the cost.
	Value string `yaml:"value"`

	value cel.Program
}

// BillID is how the bill names a resource.
type BillID struct {
	// Value, a CEL text, reads the resource's attributes. Empty, the bill
	// charges nothing under an id of the resource's own.
	Value string `yaml:"value"`
	// Off, when set, says why the rule answers nothing yet.
	Off string `yaml:"off"`
	// Parts are the parts of the cost the bill does not charge under the
	// resource's id. The first entry that names a part is the one it takes.
	Parts []BilledPart `yaml:"parts"`

	value cel.Program
}

// BilledPart is how the bill names what some parts of a resource's cost are
// charged under, as an instance's root volume, which has an id of its own.
type BilledPart struct {
	// Names are the names of components, or the words their names start with:
	// root volume stands for root volume gp3 iops too.
	Names []string `yaml:"names"`
	// Value, a CEL text, is the id. In a component with each, it reads the
	// block. Empty, no id the plan states is known to be the bill's.
	Value string `yaml:"value"`
	// Values, a CEL list of texts, stands in place of Value where the bill
	// divides the part between several ids, as those of a cache's nodes.
	Values string `yaml:"values"`

	value cel.Program
}

// names says the entry names the component.
func (p BilledPart) names(component string) bool {
	return slices.ContainsFunc(p.Names, func(name string) bool {
		return component == name || strings.HasPrefix(component, name+" ")
	})
}

// Inherit names the resource an attribute comes from: the one of Type that
// the text attribute From refers to.
type Inherit struct {
	From string `yaml:"from"`
	Type string `yaml:"type"`
}

// Source is a page or file a rule of the file comes from: its URL, the day
// it was read and what it is the source of, with the SHA-256 of the bytes
// read, or, for a page read through a reader that gives its text and not its
// bytes, the words the rule relies on.
type Source struct {
	URL       string `yaml:"url"`
	Retrieved string `yaml:"retrieved"`
	For       string `yaml:"for"`
	SHA256    string `yaml:"sha256"`
	Quote     string `yaml:"quote"`
}

// UsageKey is a usage key a file reads: a number with its unit, or a text
// from a closed list.
type UsageKey struct {
	Kind        string   `yaml:"kind"`
	Unit        string   `yaml:"unit"`
	Values      []string `yaml:"values"`
	Description string   `yaml:"description"`
}

// Table is a map of texts a file states, as a provider's page lists them:
// what it holds, and its values by key. A source of the file says where the
// values come from.
type Table struct {
	Description string            `yaml:"description"`
	Values      map[string]string `yaml:"values"`
}

// NotPriced is a part of the type's cost the file does not price. When, a
// CEL bool, says whether a resource has the part; without it, every
// resource of the type does.
type NotPriced struct {
	Name   string `yaml:"name"`
	Reason string `yaml:"reason"`
	When   string `yaml:"when"`
	// Elsewhere says the part is priced on another resource of the plan, as
	// the nodes made from a node template are priced on the node group, so
	// a resource whose every other part is left out is not unsupported: the
	// estimate names the part with its reason and no price.
	Elsewhere bool `yaml:"elsewhere"`
	// Note says the entry is not a part of the cost but a fact about the
	// price shown, as a discount the provider may give that the estimate
	// does not take off: the estimate names it beside the resource and does
	// not count it as left out.
	Note bool `yaml:"note"`
	// PricedOn, a CEL text, is the address of the resource that prices a
	// part priced elsewhere, as first_in_region() or
	// referrer("google_compute_instance", "network_interface[].access_config[].nat_ip"),
	// so the estimate names it. An empty text, or one the plan cannot
	// tell, leaves the reason to say it.
	PricedOn string `yaml:"priced_on"`
	// Charge says what brings the charge: use, as with data transfer, which
	// no plan states, or fixed, as with the volumes of a fleet's instances.
	// Without it, an entry every resource of the type has, or whose when
	// reads the usage file, is charged for its use, and any other is fixed.
	Charge string `yaml:"charge"`
	// InsteadOf names the components the entry takes the place of, as a
	// machine type with no price takes that of the vCPUs and the memory of
	// the type before it. One with a price before the change and none after
	// it has not ended: its cost goes on under the entry, untold.
	InsteadOf []string `yaml:"instead_of"`

	when, pricedOn cel.Program
	byUse          bool
}

// The values of a not_priced entry's charge.
const (
	chargeUse   = "use"
	chargeFixed = "fixed"
)

// usageCall is a call that reads the usage file in an expression.
var usageCall = regexp.MustCompile(`\busage(_stated)?\(`)

// Tier is one quantity tier of a component's price past its first.
type Tier struct {
	// From, a decimal in the price's unit, is where the tier starts.
	From string `yaml:"from"`
	// Name is the name of the part in the tier, in lower-case words.
	Name string `yaml:"name"`

	from decimal.Decimal
}

// Each is the blocks a component is priced once for.
type Each struct {
	// Blocks is a CEL int: how many there are.
	Blocks string `yaml:"blocks"`
	// Name is what one block is, the words the component's name starts with.
	// The second block's parts say its number after them, as "volume 2 gp3
	// iops" beside "volume gp3 iops".
	Name string `yaml:"name"`
	// Optional says that the blocks are of something the plan may not hold, as
	// the volumes of an image. Where it waits for the apply there are none, as
	// where the plan names one that it did not read.
	Optional bool `yaml:"optional"`

	blocks cel.Program
}

// numbered is the name of a component, or of one of its tiers, for a block
// past the first, which is 0.
func (e *Each) numbered(block int, component string) string {
	return fmt.Sprintf("%s %d%s", e.Name, block+1, strings.TrimPrefix(component, e.Name))
}

// Component is one part of a resource's cost: one price, picked by its
// attributes, times a quantity a month.
type Component struct {
	Name    string `yaml:"name"`
	Service string `yaml:"service"`
	Class   string `yaml:"class"`
	// Category is the FOCUS ServiceCategory of the part's rows.
	Category string `yaml:"category"`
	// Unit is the PricingUnit the price must state.
	Unit string `yaml:"unit"`
	// When, a CEL bool, says whether the resource has this part at all.
	When string `yaml:"when"`
	// Where maps a price list attribute to a CEL text its value must equal.
	Where map[string]string `yaml:"where"`
	// WhereEnds maps a price list attribute to a CEL text its value must be
	// after the location's prefix, as AWS writes EUC1-NatGateway-Hours in
	// eu-central-1 and NatGateway-Hours, with no prefix, in us-east-1: the
	// one value of the price list that is the text, after one word and a
	// hyphen or with none, is asked for.
	WhereEnds map[string]string `yaml:"where_ends"`
	// WhereStarts maps a price list attribute to a CEL text its value must
	// start with after the location's prefix, among the prices that state
	// every where and where_ends: AWS writes an RDS instance class in full in
	// some usage types and cut short in others, as InstanceUsage:db.m7i.12xl
	// for db.m7i.12xlarge, so the class is asked for by its Instance Type and
	// the usage type only by its start. One value must be left.
	WhereStarts map[string]string `yaml:"where_starts"`
	// WhereEnding and WhereNotEnding map a price list attribute to a CEL
	// text its value must end with, or must not, among the prices that state
	// every where: Azure names a Windows VM's product as the Linux one's
	// with " Windows" after it, as "Virtual Machines Dsv5 Series Windows".
	// An empty text asks nothing. One value must be left. On an attribute
	// where_starts also names, they narrow the values that start so, as
	// Google names a storage class's price and its early deletion's alike
	// but for " (Early Delete)" at the end.
	WhereEnding    map[string]string `yaml:"where_ending"`
	WhereNotEnding map[string]string `yaml:"where_not_ending"`
	// WhereWithout maps a price list attribute that where_starts names to a
	// CEL text its value must not hold anywhere: Google writes "Cloud
	// Firestore Storage Frankfurt (with free tier)" and "Cloud Firestore
	// Storage (with free tier) Iowa", each beside the price without a free
	// tier.
	WhereWithout map[string]string `yaml:"where_without"`
	// VMSystem is a CEL text, Linux or Windows, for a part that is the hours
	// of an Azure VM: among the products that sell the size, the price is
	// that of the VM with this system. azure.VMSystem reads the products'
	// names, for every mapping alike.
	VMSystem string `yaml:"vm_system"`
	// Quantity is a CEL int: how many units a month. A usage number with a
	// fraction can be a quantity on its own, as usage("data_gb"), or a factor
	// of one, as 2 * usage("data_gb"): CEL has no decimal, so the engine
	// multiplies by that value itself. Any other sum reads whole numbers.
	Quantity string `yaml:"quantity"`
	// Times, a decimal, multiplies the quantity, as 0.0009765625 turns MiBps
	// into the 1,024ths of a GiBps a price states.
	Times string `yaml:"times"`
	// Per, a decimal, divides the quantity, as 60 turns the minutes a
	// provider bills by the second into the hours a price states. The
	// quantity keeps its fraction: a CEL division drops it.
	Per string `yaml:"per"`
	// ThousandthBelow, a decimal, tells a price for a thousandth of the unit
	// from one for the unit: Google's price list names the price of an
	// Autopilot pod's CPU by the thousandth of a vCPU, and its price page
	// states it by the vCPU. The two are a thousand times apart, so a price
	// under this one is for the thousandth.
	ThousandthBelow string `yaml:"thousandth_below"`
	// TierMinimum, a decimal, picks the price whose quantity tier starts
	// there, when the price list states the part in tiers: Azure states a
	// Premium SSD v2 disk's IOPS free from 0 and priced from 3,000, and the
	// quantity already leaves out the free 3,000. Unset, a part whose
	// price list states two tiers is not priced, and the reason names the
	// tiers.
	TierMinimum string `yaml:"tier_minimum"`
	// Tiers, when set, splits the quantity over the price list's quantity
	// tiers, as S3 states one price for the first 51,200 GB a month and
	// another past them. What is past a tier's from, up to the next one's,
	// is a part of its own at that tier's price, and the component keeps
	// what is below the first. A quantity not known has the component's own
	// part alone.
	//
	// A provider counts the use of a whole account towards a tier, so the
	// resources of a plan that pay one price fill its tiers together.
	// TiersAlone says each resource has tiers of its own instead, as each
	// dashboard of S3 Storage Lens has.
	Tiers      []Tier `yaml:"tiers"`
	TiersAlone bool   `yaml:"tiers_alone"`
	// Each, when set, prices the part once for every block of a list.
	Each *Each `yaml:"each"`
	// LeftOut, when set, says why the part is left out of the total even
	// though its price is known: the estimate states the price and this
	// reason, and no quantity.
	LeftOut string `yaml:"left_out"`
	// Unsold, a CEL text, names what the part is, as "Multi-AZ RDS
	// instance of class db.m7i.large", for the sentence that says a
	// location's price list sells none.
	Unsold string `yaml:"unsold"`
	// Location, a CEL text, is where this part's price is, in place of the
	// mapping's: Azure states a SQL database's compute in its region and the
	// SQL Server licence on it under Global.
	Location string `yaml:"location"`

	when, quantity, unsold, location cel.Program
	where, whereEnds, whereStarts    map[string]cel.Program
	whereEnding, whereNotEnding      map[string]cel.Program
	whereWithout                     map[string]cel.Program
	vmSystem                         cel.Program
	// factors are the usage keys the quantity only multiplies by.
	factors                map[string]bool
	times, per, thousandth *decimal.Decimal
	// starts is TierMinimum, where the component's own tier starts.
	starts decimal.Decimal
}

// Set is the mappings, by provider and type.
type Set struct {
	files  fs.FS
	byType map[string]*Mapping
	// free are the types with no charge of their own, by the same key.
	free map[string]Free
	// logical are the providers of LogicalProviders.
	logical map[string]Free
	// named are the reasons of NamedTypes, by the keys of free.
	named map[string]string
	// Avoidable are the rules of AvoidableRules, in the file's order.
	Avoidable []Avoidable
	// waiting makes the mappings of a type ready to price, by the type, for
	// Ready. It is nil in a set that Load read.
	waiting map[string][]func() error
}

// Lookup answers the mapping of a provider's resource type. Google's beta
// provider, hashicorp/google-beta, takes the mappings of hashicorp/google:
// its types are the same types, with more attributes.
func (s *Set) Lookup(provider, resourceType string) (*Mapping, bool) {
	if provider == betaProvider {
		provider = "hashicorp/google"
	}
	m, ok := s.byType[provider+" "+resourceType]
	if ok && m.location == nil {
		// A caller that asks for a type it did not name to Load would
		// otherwise read a price of nothing.
		panic("mapping: " + m.file + " was not compiled: name its type to Load")
	}
	return m, ok
}

// betaProvider is Google's beta provider.
const betaProvider = "hashicorp/google-beta"

// KubernetesTypes is the directory, in a provider's, of what it bills for the
// pods of a cluster by themselves. No provider of Terraform has a type for them.
const KubernetesTypes = "kubernetes"

// SharedTables is the file of a provider's directory whose tables every
// mapping of the provider reads, as Google's machine types, which a VM, a
// GKE cluster's default pool and a GKE node pool all read.
const SharedTables = "tables.yaml"

// shared is the file SharedTables names.
type shared struct {
	Schema  string           `yaml:"schema"`
	Sources []Source         `yaml:"sources"`
	Tables  map[string]Table `yaml:"tables"`
}

// Declared says whether a mapping of resourceType exists and reads key.
func (s *Set) Declared(resourceType, key string) (known, mapped bool) {
	for _, m := range s.byType {
		if m.Type == resourceType {
			_, known = s.usage(m)[key]
			return known, true
		}
	}
	return false, false
}

// Reads says whether any mapping reads the usage key.
func (s *Set) Reads(key string) bool {
	for _, m := range s.byType {
		if _, ok := s.usage(m)[key]; ok {
			return true
		}
	}
	return false
}

// usage answers the usage keys of a mapping, and reads its file for them when
// Load did not. A plan with no usage file never needs them, and to read every
// file takes most of the time a small plan's estimate does.
func (s *Set) usage(m *Mapping) map[string]UsageKey {
	if m.location == nil && m.Schema == "" {
		read, err := read(s.files, m.file)
		if err != nil {
			// The mappings are part of the program, and its tests load every
			// one of them.
			panic("mapping: " + err.Error())
		}
		*m = *read
	}
	return m.Usage
}

// schemaFile is what scripts/infra-schema writes of a provider's schema.
type schemaFile struct {
	Provider string `json:"provider"`
	Version  string `json:"version"`
	Types    map[string]struct {
		SchemaVersion int               `json:"schema_version"`
		Paths         map[string]string `json:"paths"`
	} `json:"types"`
}

var (
	nameText = regexp.MustCompile(`^[a-z][a-z0-9 ]{0,39}$`)
	// patternText is the characters a report may state a pattern in.
	patternText = regexp.MustCompile(`^[A-Za-z0-9 .,:;()'=_/+?-]{1,128}$`)
	usageName   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	indexes     = regexp.MustCompile(`\[(?:[0-9]+|each)\]`)
	numbered    = regexp.MustCompile(`\[[0-9]+\]`)
	classNames  = []string{"ondemand"}
	unitKinds   = []string{"number", "text"}
)

// Open reads the mappings and makes none of them ready to price: Ready does,
// for the types of one plan after another. To read a schema of thousands of
// types for each plan of a directory takes longer than to price a small one.
func Open(files fs.FS) (*Set, error) {
	return readSet(files, []string{})
}

// Ready makes the mappings of the types named ready to price, where they are
// not yet. It is for a set that Open answered.
func (s *Set) Ready(types []string) error {
	for _, resourceType := range types {
		for _, compile := range s.waiting[resourceType] {
			if err := compile(); err != nil {
				return err
			}
		}
		delete(s.waiting, resourceType)
	}
	return nil
}

// Load reads the mappings of the resource types named, each provider's shared
// tables first, and makes them ready to price, or every mapping of files where
// types is nil. The set knows every type and usage key either way, and Lookup
// answers only for a type made ready: to read hundreds of mappings and compile
// their expressions takes longer than to price a plan that uses ten of them. A
// mapping's file is named after its type.
func Load(files fs.FS, types []string) (*Set, error) {
	set, err := readSet(files, types)
	if err != nil {
		return nil, err
	}
	// What waits holds the schemas, which nothing asks for again.
	set.waiting = nil
	return set, nil
}

func readSet(files fs.FS, types []string) (*Set, error) {
	set := &Set{files: files, byType: map[string]*Mapping{}, free: map[string]Free{}, logical: map[string]Free{}, named: map[string]string{}, waiting: map[string][]func() error{}}
	if err := set.readLogical(files); err != nil {
		return nil, err
	}
	cheaper, err := cheaperByType(files)
	if err != nil {
		return nil, err
	}
	if set.Avoidable, err = ReadAvoidable(files); err != nil {
		return nil, err
	}
	providers, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, err
	}
	for _, dir := range providers {
		if !dir.IsDir() {
			continue
		}
		common, err := readShared(files, dir.Name())
		if err != nil {
			return nil, err
		}
		schema, err := set.readMappings(files, directory{path: dir.Name(), names: "*.yaml", tables: common, cheaper: cheaper}, types)
		if err != nil {
			return nil, err
		}
		for _, resourceType := range slices.Sorted(maps.Keys(cheaper)) {
			if _, here := schema.Types[resourceType]; !here {
				continue
			}
			for _, rule := range cheaper[resourceType] {
				if err := set.checkPayers(rule, schema, types == nil); err != nil {
					return nil, fmt.Errorf("%s: rule %s %w", CheaperRules, rule.Name, err)
				}
			}
		}
		provider := strings.TrimPrefix(schema.Provider, "registry.terraform.io/")
		if err := set.readFree(files, freeTypes{
			file: path.Join(dir.Name(), FreeTypes), provider: provider, version: schema.Version, payer: provider, form: typeName,
		}); err != nil {
			return nil, err
		}
		for _, rule := range set.Avoidable {
			if _, here := schema.Types[rule.Type]; !here {
				continue
			}
			if err := set.checkAvoidable(rule, provider, schema); err != nil {
				return nil, fmt.Errorf("%s: rule %s %w", AvoidableRules, rule.Name, err)
			}
		}
		if _, err := set.readMappings(files, directory{path: path.Join(dir.Name(), KubernetesTypes), names: "*.yaml", provider: provider}, types); err != nil {
			return nil, err
		}
		// Azure's own types read the tables of azurerm's, and a plan's
		// resource of one is read as a resource of azurerm.
		if provider == azurerm {
			if _, err := set.readMappings(files, directory{path: path.Dir(AzapiFree), names: "*/*.yaml", provider: azurerm, tables: common, cheaper: cheaper}, types); err != nil {
				return nil, err
			}
		}
	}
	if err := set.readFree(files, freeTypes{file: AzapiFree, provider: plan.Azapi, payer: azurerm, form: azapiName}); err != nil {
		return nil, err
	}
	if err := set.readFree(files, freeTypes{file: CloudFormationFree, provider: plan.AWSCloudFormation, payer: "hashicorp/aws", form: cloudFormationName}); err != nil {
		return nil, err
	}
	if err := set.readFree(files, freeTypes{file: KubernetesFree, provider: "hashicorp/kubernetes", form: typeName}); err != nil {
		return nil, err
	}
	if err := set.readNamed(files); err != nil {
		return nil, err
	}
	for _, rule := range set.Avoidable {
		if !set.prices(rule.Type) {
			return nil, fmt.Errorf("%s: rule %s is for %s, which no mapping prices", AvoidableRules, rule.Name, rule.Type)
		}
	}
	for resourceType, rules := range cheaper {
		if !set.prices(resourceType) {
			return nil, fmt.Errorf("%s: rule %s is for %s, which no mapping prices", CheaperRules, rules[0].Name, resourceType)
		}
	}
	return set, nil
}

// prices says whether a mapping prices the type.
func (s *Set) prices(resourceType string) bool {
	for _, m := range s.byType {
		if m.Type == resourceType {
			return true
		}
	}
	return false
}

// azurerm is the provider whose types an Azure type is priced as.
const azurerm = "hashicorp/azurerm"

// directory holds mappings: its path, and the pattern of their files' names in
// it. provider is that of the plan's resources, when it is not the one of the
// directory's schema.json.
type directory struct {
	path, names, provider string
	tables                map[string]Table
	// cheaper are the rules of CheaperRules, by type.
	cheaper map[string][]Cheaper
}

// open adds the paths inside the attributes that hold JSON as a text, which the
// file at name lists, if there is one.
func (s *schemaFile) open(files fs.FS, name string) error {
	text, err := fs.ReadFile(files, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	inside, err := plan.JSONPaths(text)
	if err != nil {
		return err
	}
	for of, paths := range inside {
		if s.Types[of].Paths == nil {
			return fmt.Errorf("%s: schema.json holds no type %s", name, of)
		}
		maps.Copy(s.Types[of].Paths, paths)
	}
	return nil
}

// readMappings adds the mappings of a directory to the set, with those of the
// types named ready to price, and answers the directory's schema. The name of
// a file is its type's.
func (s *Set) readMappings(files fs.FS, of directory, types []string) (schemaFile, error) {
	var schema schemaFile
	text, err := fs.ReadFile(files, path.Join(of.path, "schema.json"))
	if errors.Is(err, fs.ErrNotExist) && of.provider != "" {
		return schema, nil
	}
	if err != nil {
		return schema, err
	}
	if err := json.Unmarshal(text, &schema); err != nil {
		return schema, fmt.Errorf("%s/schema.json: %w", of.path, err)
	}
	if err := schema.open(files, path.Join(of.path, plan.JSONTexts)); err != nil {
		return schema, err
	}
	names, err := fs.Glob(files, path.Join(of.path, of.names))
	if err != nil {
		return schema, err
	}
	for _, name := range names {
		if base := path.Base(name); base == SharedTables || base == FreeTypes {
			continue
		}
		m := &Mapping{
			file: name, Provider: strings.TrimPrefix(schema.Provider, "registry.terraform.io/"),
			Type: strings.TrimSuffix(strings.TrimPrefix(name, of.path+"/"), ".yaml"),
		}
		s.byType[cmp.Or(of.provider, m.Provider)+" "+m.Type] = m
		compile := func() error {
			ready, err := parse(files, name, schema, of.tables, of.cheaper[m.Type])
			if err == nil {
				*m = *ready
			}
			return err
		}
		if types != nil && !slices.Contains(types, m.Type) {
			s.waiting[m.Type] = append(s.waiting[m.Type], compile)
			continue
		}
		if err := compile(); err != nil {
			return schema, err
		}
	}
	return schema, nil
}

// readShared reads the tables a provider's directory shares among its
// mappings, when it has a SharedTables file.
func readShared(files fs.FS, dir string) (map[string]Table, error) {
	name := path.Join(dir, SharedTables)
	text, err := fs.ReadFile(files, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	var file shared
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	switch {
	case file.Schema != Schema:
		return nil, fmt.Errorf("%s: schema is %q, and this release reads %s", name, file.Schema, Schema)
	case len(file.Sources) == 0 || len(file.Tables) == 0:
		return nil, fmt.Errorf("%s: needs its sources and at least one table", name)
	}
	for _, source := range file.Sources {
		if !validSource(source) {
			return nil, fmt.Errorf("%s: source %s needs an https url, the day it was retrieved, what it is for, and either the sha256 of what was read or the words relied on", name, source.URL)
		}
	}
	for table, values := range file.Tables {
		if !validTable(table, values) {
			return nil, fmt.Errorf("%s: table %s needs a name in lower-case words joined by _, a description, and values that are not empty", name, table)
		}
	}
	return file.Tables, nil
}

// validSource says a source states an https URL, its day, what it is for,
// and either the SHA-256 of what was read or the words relied on.
func validSource(source Source) bool {
	return strings.HasPrefix(source.URL, "https://") && dated(source.Retrieved) && source.For != "" && sha256Hex(source.SHA256) != (source.Quote != "")
}

// validTable says a table has a name, a description and values.
func validTable(name string, table Table) bool {
	return usageName.MatchString(name) && table.Description != "" && len(table.Values) > 0 && !slices.Contains(slices.Collect(maps.Values(table.Values)), "")
}

// read reads one mapping's file, and checks no more than that its keys are a
// mapping's and that it is named after its type.
func read(files fs.FS, file string) (*Mapping, error) {
	text, err := fs.ReadFile(files, file)
	if err != nil {
		return nil, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	m := &Mapping{file: file}
	if err := decoder.Decode(m); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if !strings.HasSuffix(file, "/"+m.Type+".yaml") {
		return nil, fmt.Errorf("%s: is the mapping of %q, and is not named after it", file, m.Type)
	}
	return m, nil
}

// parse reads one mapping, checks it and compiles it, with the rules of
// CheaperRules for its type.
func parse(files fs.FS, file string, schema schemaFile, common map[string]Table, cheaper []Cheaper) (*Mapping, error) {
	m, err := read(files, file)
	if err != nil {
		return nil, err
	}
	fail := func(format string, args ...any) error {
		return fmt.Errorf("%s: %s", file, fmt.Sprintf(format, args...))
	}
	resource, known := schema.Types[m.Type]
	switch {
	case m.Schema != Schema:
		return nil, fail("schema is %q, and this release reads %s", m.Schema, Schema)
	case "registry.terraform.io/"+m.Provider != schema.Provider:
		return nil, fail("provider %s is not the provider of schema.json, %s", m.Provider, schema.Provider)
	case !known:
		return nil, fail("schema.json holds no type %s", m.Type)
	case m.ProviderVersion != schema.Version || m.SchemaVersion != resource.SchemaVersion:
		return nil, fail("the paths were checked against %s %s, schema version %d, and schema.json is %s, schema version %d: check them again", m.Provider, m.ProviderVersion, m.SchemaVersion, schema.Version, resource.SchemaVersion)
	case len(m.Sources) == 0:
		return nil, fail("names no source")
	case len(m.Components) == 0 && !slices.ContainsFunc(m.NotPriced, func(n NotPriced) bool { return !n.Note }):
		return nil, fail("prices no component, and names no part that is not priced")
	}
	for _, source := range m.Sources {
		if !validSource(source) {
			return nil, fail("source %s needs an https url, the day it was retrieved, what it is for, and either the sha256 of what was read or the words relied on", source.URL)
		}
	}
	if len(m.InBody) > 0 {
		resource.Paths, schema.Types = maps.Clone(resource.Paths), maps.Clone(schema.Types)
		schema.Types[m.Type] = resource
	}
	for name, kind := range m.InBody {
		if _, readable := attrKinds[kind]; !usageName.MatchString(name) || !readable || resource.Paths[name] != "" || m.Provider != azurerm {
			return nil, fail("in_body: %s needs a name of its own in lower-case words joined by _, that no attribute of the provider's schema has, and the kind of an attribute", name)
		}
		resource.Paths[name] = kind
	}
	for name, key := range m.Usage {
		if !usageName.MatchString(name) || !slices.Contains(unitKinds, key.Kind) || key.Description == "" || (key.Kind == "number") == (key.Unit == "") || key.Kind == "number" && len(key.Values) > 0 {
			return nil, fail("usage key %s needs a kind, number with a unit or text, and a description", name)
		}
	}
	for name, table := range m.Tables {
		if !validTable(name, table) {
			return nil, fail("table %s needs a name in lower-case words joined by _, a description, and values that are not empty", name)
		}
	}
	for name, table := range common {
		if _, twice := m.Tables[name]; twice {
			return nil, fail("table %s is also a table of %s, which every mapping of the provider reads: name it otherwise", name, SharedTables)
		}
		if m.Tables == nil {
			m.Tables = map[string]Table{}
		}
		m.Tables[name] = table
	}
	for name, inherit := range m.Inherits {
		other, ok := schema.Types[inherit.Type]
		switch {
		case resource.Paths[name] == "" || strings.ContainsAny(name, ".["):
			return nil, fail("inherits %s, which is no top-level attribute of %s", name, m.Type)
		case resource.Paths[inherit.From] != "string":
			return nil, fail("inherits %s from %s, which is no text attribute of %s that refers to a resource", name, inherit.From, m.Type)
		case !ok:
			return nil, fail("inherits %s from %s: schema.json holds no type %s: add it to scripts/infra-schema.sh", name, inherit.Type, inherit.Type)
		case other.Paths[name] != resource.Paths[name]:
			return nil, fail("inherits %s from %s, which has no attribute %s of the same kind", name, inherit.Type, name)
		}
	}
	m.tables = map[string]ref.Val{}
	for name, table := range m.Tables {
		m.tables[name] = types.NewStringStringMap(types.DefaultTypeAdapter, table.Values)
	}
	var declared []string
	env, err := environment(schema, m.Type, m.Usage, m.Tables, &declared)
	if err != nil {
		return nil, fail("%v", err)
	}
	programs, err := newCompiler(env, m.Let)
	if err != nil {
		return nil, fail("%v", err)
	}
	m.let = programs.let
	if m.Location == "" {
		m.Location = regionFunction + "()"
	}
	if m.location, err = programs.compile(m.Location, cel.StringType); err != nil {
		return nil, fail("location: %v", err)
	}
	if m.ByUse != "" {
		if m.byUse, err = programs.compile(m.ByUse, cel.BoolType); err != nil {
			return nil, fail("by_use: %v", err)
		}
	}
	if m.RankBy != "" {
		if m.rankBy, err = programs.compile(m.RankBy, cel.StringType); err != nil {
			return nil, fail("rank_by: %v", err)
		}
	}
	if len(m.RankWith) > 0 && (m.RankBy == "" || slices.Contains(m.RankWith, m.Type)) {
		return nil, fail("rank_with needs a rank_by, and names the types beside the file's own")
	}
	notPriced := map[string]bool{}
	for n := range m.NotPriced {
		entry := &m.NotPriced[n]
		if !nameText.MatchString(entry.Name) || notPriced[entry.Name] || entry.Reason == "" {
			return nil, fail("not_priced %q needs a name of its own, in lower-case words, and a reason", entry.Name)
		}
		notPriced[entry.Name] = true
		switch entry.Charge {
		case "":
			entry.byUse = !entry.Note && !entry.Elsewhere && (entry.When == "" || usageCall.MatchString(entry.When))
		case chargeUse, chargeFixed:
			if entry.Note || entry.Elsewhere {
				return nil, fail("not_priced %s states a charge, which a note and a part priced elsewhere do not have", entry.Name)
			}
			entry.byUse = entry.Charge == chargeUse
		default:
			return nil, fail("not_priced %s: charge %q is not use or fixed", entry.Name, entry.Charge)
		}
		if entry.Note && entry.Elsewhere {
			return nil, fail("not_priced %s is a note, and a note is not priced elsewhere", entry.Name)
		}
		if entry.PricedOn != "" {
			if !entry.Elsewhere {
				return nil, fail("not_priced %s names the resource it is priced on, and is not priced elsewhere", entry.Name)
			}
			if entry.pricedOn, err = programs.compile(entry.PricedOn, cel.StringType); err != nil {
				return nil, fail("not_priced %s, priced_on: %v", entry.Name, err)
			}
		}
		if entry.When != "" {
			if entry.when, err = programs.compile(entry.When, cel.BoolType); err != nil {
				return nil, fail("not_priced %s, when: %v", entry.Name, err)
			}
		}
	}
	names := map[string]bool{}
	for n := range m.Components {
		c := &m.Components[n]
		switch {
		case !nameText.MatchString(c.Name) || names[c.Name]:
			return nil, fail("component %q needs a name of its own, in lower-case words", c.Name)
		case c.Service == "" || c.Unit == "" || (c.Quantity == "") == (c.LeftOut == "") || len(c.Where)+len(c.WhereEnds)+len(c.WhereStarts)+len(c.WhereEnding)+len(c.WhereNotEnding) == 0:
			return nil, fail("component %s needs a service, a unit, where, and either a quantity or the reason it is left out", c.Name)
		case !slices.Contains(classNames, c.Class):
			return nil, fail("component %s: class %q is not one of %s", c.Name, c.Class, strings.Join(classNames, ", "))
		case !focusfile.IsServiceCategory(c.Category):
			return nil, fail("component %s: category %q is not a ServiceCategory FOCUS defines, such as Compute, Storage or Networking", c.Name, c.Category)
		}
		names[c.Name] = true
		what := func(field string) string { return fmt.Sprintf("component %s, %s", c.Name, field) }
		if c.Each != nil {
			if c.Each.blocks, err = programs.compile(c.Each.Blocks, cel.IntType); err != nil {
				return nil, fail("%s: %v", what("each"), err)
			}
			if c.Each.Name == "" || !strings.HasPrefix(c.Name+" ", c.Each.Name+" ") {
				return nil, fail("%s: the component's name does not start with %q", what("each"), c.Each.Name)
			}
		}
		programs.each, programs.placed = c.Each != nil, false
		if c.LeftOut != "" {
			c.Quantity = "0"
		}
		if c.quantity, c.factors, err = programs.quantity(c.Quantity); err != nil {
			return nil, fail("%s: %v", what("quantity"), err)
		}
		if c.Times != "" {
			times, err := decimal.Parse(c.Times)
			if err != nil || times.Sign() <= 0 {
				return nil, fail("%s: %q is not a decimal above 0", what("times"), c.Times)
			}
			c.times = &times
		}
		if c.Per != "" {
			per, err := decimal.Parse(c.Per)
			if err != nil || per.Sign() <= 0 {
				return nil, fail("%s: %q is not a decimal above 0", what("per"), c.Per)
			}
			c.per = &per
		}
		if c.ThousandthBelow != "" {
			below, err := decimal.Parse(c.ThousandthBelow)
			if err != nil || below.Sign() <= 0 {
				return nil, fail("%s: %q is not a decimal above 0", what("thousandth_below"), c.ThousandthBelow)
			}
			c.thousandth = &below
		}
		if c.TierMinimum != "" {
			if _, err := decimal.Parse(c.TierMinimum); err != nil {
				return nil, fail("%s: %q is not a decimal of 0 or above", what("tier_minimum"), c.TierMinimum)
			}
		}
		if len(c.Tiers) > 0 {
			if c.TierMinimum == "" {
				return nil, fail("%s: tier_minimum says where the component's own tier starts, and it is not set", what("tiers"))
			}
			c.starts = decimal.MustParse(c.TierMinimum)
		}
		if c.TiersAlone && len(c.Tiers) == 0 {
			return nil, fail("%s: the component has no tiers", what("tiers_alone"))
		}
		least := c.starts
		for i := range c.Tiers {
			tier := &c.Tiers[i]
			if !nameText.MatchString(tier.Name) || names[tier.Name] {
				return nil, fail("%s: %q is not a name of its own, in lower-case words", what("tiers"), tier.Name)
			}
			names[tier.Name] = true
			if c.Each != nil && !strings.HasPrefix(tier.Name, c.Each.Name+" ") {
				return nil, fail("%s: %q does not start with %q, which each names", what("tiers"), tier.Name, c.Each.Name)
			}
			if tier.from, err = decimal.Parse(tier.From); err != nil || tier.from.Cmp(least) <= 0 {
				return nil, fail("%s: %q is not a decimal above the tier before it", what("tiers"), tier.From)
			}
			least = tier.from
		}
		if c.When != "" {
			if c.when, err = programs.compile(c.When, cel.BoolType); err != nil {
				return nil, fail("%s: %v", what("when"), err)
			}
		}
		if c.Location != "" {
			if c.location, err = programs.compile(c.Location, cel.StringType); err != nil {
				return nil, fail("%s: %v", what("location"), err)
			}
		}
		c.where, c.whereEnds, c.whereStarts = map[string]cel.Program{}, map[string]cel.Program{}, map[string]cel.Program{}
		for attribute, expression := range c.Where {
			if c.where[attribute], err = programs.compile(expression, cel.StringType); err != nil {
				return nil, fail("%s: %v", what("where "+attribute), err)
			}
		}
		for attribute, expression := range c.WhereEnds {
			if c.whereEnds[attribute], err = programs.compile(expression, cel.StringType); err != nil {
				return nil, fail("%s: %v", what("where_ends "+attribute), err)
			}
		}
		for attribute, expression := range c.WhereStarts {
			if c.whereStarts[attribute], err = programs.compile(expression, cel.StringType); err != nil {
				return nil, fail("%s: %v", what("where_starts "+attribute), err)
			}
		}
		c.whereEnding, c.whereNotEnding = map[string]cel.Program{}, map[string]cel.Program{}
		for attribute, expression := range c.WhereEnding {
			if c.whereEnding[attribute], err = programs.compile(expression, cel.StringType); err != nil {
				return nil, fail("%s: %v", what("where_ending "+attribute), err)
			}
		}
		for attribute, expression := range c.WhereNotEnding {
			if c.whereNotEnding[attribute], err = programs.compile(expression, cel.StringType); err != nil {
				return nil, fail("%s: %v", what("where_not_ending "+attribute), err)
			}
		}
		c.whereWithout = map[string]cel.Program{}
		for attribute, expression := range c.WhereWithout {
			if c.WhereStarts[attribute] == "" {
				return nil, fail("%s: where_starts does not name the attribute", what("where_without "+attribute))
			}
			if c.whereWithout[attribute], err = programs.compile(expression, cel.StringType); err != nil {
				return nil, fail("%s: %v", what("where_without "+attribute), err)
			}
		}
		if c.VMSystem != "" {
			if c.Service != "Virtual Machines" {
				return nil, fail("%s: %s sells no VM, whose service is Virtual Machines", what("vm_system"), c.Service)
			}
			if c.vmSystem, err = programs.compile(c.VMSystem, cel.StringType); err != nil {
				return nil, fail("%s: %v", what("vm_system"), err)
			}
		}
		if c.Unsold != "" {
			if c.unsold, err = programs.compile(c.Unsold, cel.StringType); err != nil {
				return nil, fail("%s: %v", what("unsold"), err)
			}
		}
		if c.Each != nil {
			if !programs.placed {
				return nil, fail("%s: no expression reads a path with %s", what("each"), eachPlace)
			}
			continue
		}
		// A later component's sku_attr may read this one's price.
		declared = append(declared, c.Name)
	}
	programs.each = false
	for _, entry := range m.NotPriced {
		if len(entry.InsteadOf) > 0 && (entry.Note || entry.Elsewhere) {
			return nil, fail("not_priced %s takes the place of a component, which a note and a part priced elsewhere do not", entry.Name)
		}
		for _, name := range entry.InsteadOf {
			if !names[name] {
				return nil, fail("not_priced %s takes the place of %q, and no component has that name", entry.Name, name)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(m.Remedies)) {
		remedy := m.Remedies[name]
		switch {
		case !usageName.MatchString(name) || !patternText.MatchString(remedy.Pattern) || len(remedy.Parts) == 0:
			return nil, fail("remedy %q needs a name in lower-case words joined by _, the pattern it remedies and the parts that are its cost", name)
		case (remedy.Setting == "") != (remedy.Value == ""):
			return nil, fail("remedy %s names a setting and its value together, or neither", name)
		case remedy.Setting != "" && (resource.Paths[remedy.Setting] != "string" || strings.ContainsAny(remedy.Setting, ".[")):
			return nil, fail("remedy %s changes %q, which is no top-level text attribute of %s", name, remedy.Setting, m.Type)
		}
		for _, part := range remedy.Parts {
			if !names[part] {
				return nil, fail("remedy %s ends the part %q, and no component has that name", name, part)
			}
		}
		if remedy.Setting == "" {
			continue
		}
		if remedy.value, err = programs.compile(remedy.Value, cel.StringType); err != nil {
			return nil, fail("remedy %s, value: %v", name, err)
		}
		m.Remedies[name] = remedy
	}
	if m.BillID != nil {
		if m.BillID.Value != "" || len(m.BillID.Parts) == 0 {
			if m.BillID.value, err = programs.compile(m.BillID.Value, cel.StringType); err != nil {
				return nil, fail("bill_id: %v", err)
			}
		}
		for n := range m.BillID.Parts {
			part := &m.BillID.Parts[n]
			if len(part.Names) == 0 {
				return nil, fail("bill_id, part %d names no component", n+1)
			}
			for _, name := range part.Names {
				if !slices.ContainsFunc(m.Components, func(c Component) bool { return BilledPart{Names: []string{name}}.names(c.Name) }) {
					return nil, fail("bill_id names the part %q, and no component's name starts so", name)
				}
			}
			expression, form := part.Value, cel.StringType
			switch {
			case part.Values != "" && part.Value != "":
				return nil, fail("bill_id, part %s has both a value and values", part.Names[0])
			case part.Values != "":
				expression, form = part.Values, cel.ListType(cel.StringType)
			case part.Value == "":
				continue
			}
			// Only a component priced once for each block has a block to read.
			programs.each = !slices.ContainsFunc(m.Components, func(c Component) bool { return part.names(c.Name) && c.Each == nil })
			part.value, err = programs.compile(expression, form)
			programs.each = false
			if err != nil {
				return nil, fail("bill_id, part %s: %v", part.Names[0], err)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(m.Let)) {
		if !programs.read[name] {
			return nil, fail("let %s: no expression reads it", name)
		}
	}
	for _, rule := range cheaper {
		if err := m.addCheaper(rule, programs, resource.Paths); err != nil {
			return nil, fmt.Errorf("%s: rule %s: %w", CheaperRules, rule.Name, err)
		}
	}
	return m, nil
}

func dated(text string) bool {
	return regexp.MustCompile(`^20[0-9]{2}-[01][0-9]-[0-3][0-9]$`).MatchString(text)
}

func sha256Hex(text string) bool {
	return regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(text)
}

// The helpers' names. attr, usage and location are macros: each checks its
// literal path or key against the schema or the file when the mapping loads,
// and becomes the function of that attribute's or key's kind, so the type
// checker sees a text where the plan holds a text and an int where it holds
// a number.
const (
	attrFunction       = "attr"
	usageFunction      = "usage"
	locationFunction   = "location"
	regionFunction     = "region"
	monthHoursFunction = "month_hours"
	// own_arn() is the ARN of a resource whose type in the provider states
	// none, where a change set tells it, and empty otherwise.
	ownARNFunction = "own_arn"
	// month_days() is the days of the month priced, for a price stated by
	// the day.
	monthDaysFunction = "month_days"
	// rank_in_region() is the place of the resource among the plan's
	// resources of its type in its region, counted from 1, those that stand
	// before the change first and then in address order, for a price the first few of a project share, as Google prices up to
	// five forwarding rules of a region as one. A mapping's rank_by says which
	// of them count together. rank_in_region(path) counts
	// only the resources whose attribute at the path holds the text this
	// one's does, as the Standard namespaces of a Service Bus. An Azure
	// resource is counted among the whole plan's, and so is one whose
	// mapping's location is one text, as Global.
	rankFunction = "rank_in_region"
	rankAmong    = "rank_in_region_among"
	// first_in_region() is the address of the first of those resources, the
	// one rank_in_region() answers 1 for, for the reason of a part the first
	// prices for the others, and takes the same path.
	firstFunction = "first_in_region"
	firstAmong    = "first_in_region_among"
	// numbers(text, separator) is the words of the text, split at the
	// separator, that are whole numbers, as ints in order: numbers of
	// "n2-custom-4-20480-ext" and "-" is [4, 20480]. A program reads the
	// vCPUs and memory a name states with it, at a fraction of the cost of
	// splitting and testing the words itself.
	numbersFunction = "numbers"
	// quantities(path, default, unit) adds up the Kubernetes quantities that
	// containers[].resources[0].limits.cpu holds, a key of a map or an
	// attribute, as the 1000m and 0.5 of two containers, in whole units of
	// "m", a thousandth, or "Ki", 1,024 bytes.
	quantitiesFunction = "quantities"
	quantitiesSum      = "quantities_sum"
	// thousandths(path) is a number of the plan in thousandths, 500 for the
	// 0.5 vCores a serverless database runs at least. CEL has no decimal, so
	// attr() refuses a number with a fraction. One finer than a thousandth
	// is refused too, never rounded.
	thousandthsFunction = "thousandths"
	thousandthsNumber   = "thousandths_number"
	// decimal(n, per) is the decimal n / per as a text, to six digits after
	// the point, for the default of a usage number that is no whole one.
	decimalFunction = "decimal"
	// sum(list) is the sum of a list of whole numbers, as of the capacity
	// each index of a table has, which values() lists: 0 of an empty one.
	sumFunction = "sum"
	// month_hours_from(t) is the hours of the month priced at or after t:
	// all of them for a t before the month, none for one after it, and a
	// partial hour as a whole one, as AWS bills it.
	monthHoursFrom = "month_hours_from"
	// table(name) is a table the file states, as a map of texts, and at()
	// the moment the estimate prices, as a timestamp.
	tableFunction = "table"
	tableOf       = "table_of"
	atFunction    = "at"
	// first_lasting(table, prefix, months) is, of the table's keys that start
	// with the prefix, the rest of the one whose moment comes first at least
	// the months after the day of at(), or the one that lasts longest.
	firstLastingFunction = "first_lasting"
	firstLastingOf       = "first_lasting_of"
	usageNumber          = "usage_number"
	usageText            = "usage_text"
	// usage_stated(key) says whether the usage file states the key, for a
	// part a resource has only when its owner says so, as a bucket's
	// storage in a class past Standard. It lowers no quality: the part's
	// quantity reads the value.
	usageStatedFunction = "usage_stated"
	usageStated         = "usage_stated_key"
	// location's own steps: whether the plan knows the zone, whether the
	// prices hold a Local Zone of the region, and the place a zone is
	// priced in.
	zoneKnown    = "location_zone_known"
	laterPath    = "known_later_path"
	localZones   = "location_local_zones"
	zoneLocation = "location_of_zone"
	// location_of_subnets and its steps: whether the plan knows the zone of
	// the subnets, and that zone.
	subnetsFunction = "location_of_subnets"
	subnetsKnown    = "location_subnets_known"
	subnetsZone     = "location_subnets_zone"
	// zones_of_subnets(path, ...) counts the zones of the subnets the paths
	// name, 0 when the plan does not tell each one's zone.
	zonesFunction = "zones_of_subnets"
	zonesCount    = "subnets_zone_count"
	// location_of_subnets_via(path, type, subnet path, ...) is
	// location_of_subnets of the resource the path refers to.
	subnetsViaFunction = "location_of_subnets_via"
	// ref_attr(path, type, attribute, default) reads an attribute of the
	// resource the path refers to: a text, a whole number, a bool or a list,
	// by the attribute's kind.
	refAttrFunction = "ref_attr"
	// alternative parts the paths of a ref_attr or a ref_state whose resource
	// may name the other in one of several attributes.
	alternative = plan.Alternative
	refText     = "ref_attr_text"
	refNumber   = "ref_attr_number"
	refBool     = "ref_attr_bool"
	refList     = "ref_attr_list"
	// ref_count(path, type) counts the plan's resources of the type that the
	// attribute's references name, as a NAT gateway's addresses in nat_ips.
	refCountFunction = "ref_count"
	refCountNumber   = "ref_count_number"
	// ref_numbers(path, type, attribute) lists the attribute of each resource
	// ref_count counts, as the sizes of the disks a replica's blocks name.
	refNumbersFunction = "ref_numbers"
	refNumbersList     = "ref_numbers_list"
	// values(path) lists what an attribute of the blocks of a list holds, as
	// the periods of an alarm's metrics at metric_query[].metric[].period.
	valuesFunction = "values"
	valuesList     = "values_list"
	// known(path) says whether the plan knows an attribute.
	knownFunction = "known"
	// known_later(path) says whether the configuration gives an attribute a
	// value that only the apply tells.
	knownLaterFunction = "known_later"
	// usual(path, default, why) is attr(path, default, why) of a number whose
	// default its provider calls usual and not certain. The default lowers the
	// quality also where the configuration sets no value.
	usualFunction = "usual"
	usualNumber   = "usual_number"
	// configured(path) says whether the configuration sets an attribute.
	configuredFunction = "configured"
	configuredSet      = "configured_set"
	// stands(name, beside...) says whether the resource has a value of its
	// own at an attribute: the configuration sets it, or the provider kept the
	// one it had, which holds while the attributes beside it stay as they are.
	standsFunction = "stands"
	standsKept     = "stands_kept"
	// unlinked(type, path) says a resource of the type referred to this one
	// at path before the change, and none does after it.
	unlinkedFunction = "unlinked"
	unlinkedFrom     = "unlinked_from"
	// named_in(type, path) says a resource of the type holds this one's id at
	// path, which its configuration need not say.
	namedInFunction = "named_in"
	namedInOne      = "named_in_one"
	// ref_state(path, type, attribute) says what the plan tells of an
	// attribute of the resource the path refers to.
	refStateFunction = "ref_state"
	refStateText     = "ref_state_text"
	// ref_known_later(path, type, attribute) is known_later of an attribute of
	// the resource that the attribute at path refers to.
	refKnownLaterFunction = "ref_known_later"
	refLaterPath          = "ref_known_later_path"
	// ref_moves(path, type, attribute) says the change gives the resource the
	// path refers to another value there. A setting this one takes over from it
	// then shows its old value until the apply.
	refMovesFunction = "ref_moves"
	refMovesTo       = "ref_moves_to"
	// referred_by(type, path) counts the plan's resources of the type whose
	// attribute at path refers to this one, as a load balancer's rules.
	referredByFunction = "referred_by"
	referredByCount    = "referred_by_count"
	// referrer(type, path) is the address of the first, in address order, of
	// the plan's resources of the type whose attribute at path refers to
	// this one, or "" when there is none or the plan does not tell.
	referrerFunction = "referrer"
	referrerAddress  = "referrer_address"
	// referrer_attr(type, path, attribute, default) reads an attribute of the
	// one resource of the type whose attribute at path refers to this one,
	// as a scale set reads the minimum count of the autoscale setting that
	// targets it: a text or a whole number, by the attribute's kind.
	referrerAttrFunction = "referrer_attr"
	referrerText         = "referrer_attr_text"
	referrerNumber       = "referrer_attr_number"
	// any_referrer(type, path, attribute) says whether a resource of the
	// type that refers to this one holds true at the attribute, as an event
	// hub of a namespace that has its capture enabled.
	anyReferrerFunction = "any_referrer"
	anyReferrerTrue     = "any_referrer_true"
	// referrer_numbers(type, path, attribute) lists the number that each of
	// them states at the attribute, as the instances every app of an Elastic
	// Premium plan keeps ready.
	referrerNumbersFunction = "referrer_numbers"
	referrerNumbersList     = "referrer_numbers_list"
	// plan_values(type, attribute, {path: text}) lists the attribute of the
	// plan's resources of the type that state each text at its path.
	planValuesFunction = "plan_values"
	planValuesList     = "plan_values_list"
	// shared(from, type, path, through, other, other_path) says whether each
	// resource of the type that refers to this one at path refers, at through,
	// to what a resource of other refers to at other_path, and there is one: as
	// each load balancer a web ACL is associated with is one that Shield
	// protects. An empty through is the referring resource itself. from is ""
	// for this resource, or leads to another, as "web_acl_arn > aws_wafv2_web_acl".
	// Several types, each with its path and through, stand apart by " or ", and
	// all that refers to this one must then be shared.
	sharedFunction = "shared"
	sharedTrue     = "shared_true"
	// in_plan(type) counts the resources of the type that the plan holds, on
	// the side priced, as a subscription that changes what others cost.
	inPlanFunction = "in_plan"
	inPlanCount    = "in_plan_count"
	refReferrers   = "ref_referrers"
	// machine_image(id) is the AWS machine image with the id, as the plan read
	// it: operation, what AWS bills its instances as; sold, whether it is sold
	// on AWS Marketplace; root_device, root_type, root_gb, root_iops and
	// root_throughput, its root volume; and volumes, a list of the ones beside
	// it, each with its device, type, gb, iops and throughput. It is empty where
	// the plan did not read the image.
	machineImageFunction = "machine_image"
	// place("[each]") is the place, from 0, of the block a component with each
	// is priced for, to pick one of a list that is no path.
	placeFunction     = "place"
	refReferrersTexts = "ref_referrers_texts"
	// sku_attr(component, column) is a number the price an earlier
	// component picked states.
	skuAttrFunction = "sku_attr"
	skuNumber       = "sku_attr_number"
)

// via marks the first item of the list of subnet paths
// location_of_subnets_via gives: each path that refers to the next resource
// on the way to the one that names the subnets, and its type, as
// @db_subnet_group_name@aws_db_subnet_group, or
// @cluster_identifier@aws_rds_cluster@db_subnet_group_name@aws_db_subnet_group
// for a reference through two resources.
const via = "@"

// Via splits the first item of a list of subnet paths into the steps to the
// resource that names the subnets, when the list reads through one.
func Via(paths []string) (hops []plan.Hop, rest []string, ok bool) {
	if len(paths) == 0 || !strings.HasPrefix(paths[0], via) {
		return nil, paths, false
	}
	steps := strings.Split(strings.TrimPrefix(paths[0], via), via)
	if len(steps)%2 != 0 {
		return nil, paths, false
	}
	for n := 0; n < len(steps); n += 2 {
		hops = append(hops, plan.Hop{Path: steps[n], Type: steps[n+1]})
	}
	return hops, paths[1:], true
}

// attrKinds are the function attr becomes for each kind of attribute the
// provider's schema states, and the CEL type it answers.
var attrKinds = map[string]struct {
	function string
	answers  *cel.Type
}{
	"string": {"attr_string", cel.StringType},
	"number": {"attr_number", cel.IntType},
	"bool":   {"attr_bool", cel.BoolType},
	"list":   {"attr_list", cel.ListType(cel.DynType)},
}

// environment declares the helpers. attr, usage, region and location are
// bound late, for each resource, and month_hours with them.
func environment(schema schemaFile, resourceType string, usage map[string]UsageKey, tables map[string]Table, declared *[]string) (*cel.Env, error) {
	paths := schema.Types[resourceType].Paths
	options := []cel.EnvOption{
		ext.Strings(ext.StringsVersion(4)),
		ext.Math(),
		ext.Bindings(),
		cel.Macros(
			cel.GlobalMacro(attrFunction, 1, attrMacro(paths)),
			cel.GlobalMacro(attrFunction, 2, attrMacro(paths)),
			cel.GlobalMacro(attrFunction, 3, attrMacro(paths)),
			cel.GlobalMacro(usualFunction, 3, usualMacro(paths)),
			cel.GlobalMacro(usageFunction, 1, usageMacro(usage)),
			cel.GlobalMacro(usageFunction, 2, usageMacro(usage)),
			cel.GlobalMacro(usageFunction, 3, usageMacro(usage)),
			cel.GlobalMacro(usageStatedFunction, 1, usageStatedMacro(usage)),
			cel.GlobalMacro(locationFunction, 1, locationMacro(paths)),
			cel.GlobalVarArgMacro(subnetsFunction, subnetsMacro(paths)),
			cel.GlobalVarArgMacro(zonesFunction, zonesMacro(paths)),
			cel.GlobalVarArgMacro(subnetsViaFunction, subnetsViaMacro(schema, paths)),
			cel.GlobalMacro(refAttrFunction, 3, refAttrMacro(schema, paths)),
			cel.GlobalMacro(refAttrFunction, 4, refAttrMacro(schema, paths)),
			cel.GlobalMacro(valuesFunction, 1, valuesMacro(paths)),
			cel.GlobalMacro(quantitiesFunction, 3, quantitiesMacro(paths)),
			cel.GlobalMacro(thousandthsFunction, 1, thousandthsMacro(paths)),
			cel.GlobalMacro(knownFunction, 1, knownMacro(paths, knownFunction, zoneKnown)),
			cel.GlobalMacro(knownLaterFunction, 1, knownMacro(paths, knownLaterFunction, laterPath)),
			cel.GlobalMacro(configuredFunction, 1, topLevelMacro(paths, configuredFunction, configuredSet)),
			cel.GlobalVarArgMacro(standsFunction, standsMacro(paths)),
			cel.GlobalMacro(unlinkedFunction, 2, referredByMacro(schema, unlinkedFunction, unlinkedFrom)),
			cel.GlobalMacro(namedInFunction, 2, referredByMacro(schema, namedInFunction, namedInOne)),
			cel.GlobalMacro(rankFunction, 1, topLevelMacro(paths, rankFunction, rankAmong)),
			cel.GlobalMacro(firstFunction, 1, topLevelMacro(paths, firstFunction, firstAmong)),
			cel.GlobalMacro(refStateFunction, 3, refAttributeMacro(schema, paths, refStateFunction, refStateText)),
			cel.GlobalMacro(refKnownLaterFunction, 3, refAttributeMacro(schema, paths, refKnownLaterFunction, refLaterPath)),
			cel.GlobalMacro(refMovesFunction, 3, refAttributeMacro(schema, paths, refMovesFunction, refMovesTo)),
			cel.GlobalMacro(refCountFunction, 2, refCountMacro(schema, paths)),
			cel.GlobalMacro(refNumbersFunction, 3, refNumbersMacro(schema, paths)),
			cel.GlobalMacro(referredByFunction, 2, referredByMacro(schema, referredByFunction, referredByCount)),
			cel.GlobalMacro(referredByFunction, 3, referredByMacro(schema, referredByFunction, referredByCount)),
			cel.GlobalMacro(referrerFunction, 2, referredByMacro(schema, referrerFunction, referrerAddress)),
			cel.GlobalMacro(referrerAttrFunction, 4, referrerAttrMacro(schema)),
			cel.GlobalMacro(anyReferrerFunction, 3, anyReferrerMacro(schema)),
			cel.GlobalMacro(refReferrers, 5, refReferrersMacro(schema, paths)),
			cel.GlobalMacro(referrerNumbersFunction, 3, referrerNumbersMacro(schema)),
			cel.GlobalMacro(planValuesFunction, 3, planValuesMacro(schema)),
			cel.GlobalMacro(sharedFunction, 6, sharedMacro(schema, paths)),
			cel.GlobalMacro(inPlanFunction, 1, inPlanMacro(schema)),
			cel.GlobalMacro(skuAttrFunction, 2, skuAttrMacro(declared)),
			cel.GlobalMacro(tableFunction, 1, tableMacro(tables)),
			cel.GlobalMacro(firstLastingFunction, 3, firstLastingMacro(tables)),
		),
		cel.Function(refText,
			cel.Overload("ref_attr_text_path_type_attribute", []*cel.Type{cel.StringType, cel.StringType, cel.StringType}, cel.StringType, cel.LateFunctionBinding()),
			cel.Overload("ref_attr_text_path_type_attribute_default", []*cel.Type{cel.StringType, cel.StringType, cel.StringType, cel.StringType}, cel.StringType, cel.LateFunctionBinding())),
		cel.Function(refNumber,
			cel.Overload("ref_attr_number_path_type_attribute", []*cel.Type{cel.StringType, cel.StringType, cel.StringType}, cel.IntType, cel.LateFunctionBinding()),
			cel.Overload("ref_attr_number_path_type_attribute_default", []*cel.Type{cel.StringType, cel.StringType, cel.StringType, cel.IntType}, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(refBool,
			cel.Overload("ref_attr_bool_path_type_attribute", []*cel.Type{cel.StringType, cel.StringType, cel.StringType}, cel.BoolType, cel.LateFunctionBinding()),
			cel.Overload("ref_attr_bool_path_type_attribute_default", []*cel.Type{cel.StringType, cel.StringType, cel.StringType, cel.BoolType}, cel.BoolType, cel.LateFunctionBinding())),
		cel.Function(refList,
			cel.Overload("ref_attr_list_path_type_attribute", []*cel.Type{cel.StringType, cel.StringType, cel.StringType}, cel.ListType(cel.DynType), cel.LateFunctionBinding()),
			cel.Overload("ref_attr_list_path_type_attribute_default", []*cel.Type{cel.StringType, cel.StringType, cel.StringType, cel.ListType(cel.DynType)}, cel.ListType(cel.DynType), cel.LateFunctionBinding())),
		cel.Function(refCountNumber,
			cel.Overload("ref_count_number_path_type", []*cel.Type{cel.StringType, cel.StringType}, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(refNumbersList,
			cel.Overload("ref_numbers_list_path_type_attribute", []*cel.Type{cel.StringType, cel.StringType, cel.StringType}, cel.ListType(cel.IntType), cel.LateFunctionBinding())),
		cel.Function(configuredSet,
			cel.Overload("configured_set_name", []*cel.Type{cel.StringType}, cel.BoolType, cel.LateFunctionBinding())),
		cel.Function(refMovesTo,
			cel.Overload("ref_moves_to_path_type_attribute", []*cel.Type{cel.StringType, cel.StringType, cel.StringType}, cel.BoolType, cel.LateFunctionBinding())),
		cel.Function(usualNumber,
			cel.Overload("usual_number_path_default_why", []*cel.Type{cel.StringType, cel.IntType, cel.StringType}, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(standsKept,
			cel.Overload("stands_kept_names", []*cel.Type{cel.ListType(cel.StringType)}, cel.BoolType, cel.LateFunctionBinding())),
		cel.Function(unlinkedFrom,
			cel.Overload("unlinked_from_type_path", []*cel.Type{cel.StringType, cel.StringType}, cel.BoolType, cel.LateFunctionBinding())),
		cel.Function(namedInOne,
			cel.Overload("named_in_one_type_path", []*cel.Type{cel.StringType, cel.StringType}, cel.BoolType, cel.LateFunctionBinding())),
		cel.Function(referrerAddress,
			cel.Overload("referrer_address_type_path", []*cel.Type{cel.StringType, cel.StringType}, cel.StringType, cel.LateFunctionBinding())),
		cel.Function(firstFunction,
			cel.Overload("first_in_region", nil, cel.StringType, cel.LateFunctionBinding())),
		cel.Function(firstAmong,
			cel.Overload("first_in_region_among_name", []*cel.Type{cel.StringType}, cel.StringType, cel.LateFunctionBinding())),
		cel.Function(referredByCount,
			cel.Overload("referred_by_count_type_path", []*cel.Type{cel.StringType, cel.StringType}, cel.IntType, cel.LateFunctionBinding()),
			cel.Overload("referred_by_count_type_path_default", []*cel.Type{cel.StringType, cel.StringType, cel.IntType}, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(refStateText,
			cel.Overload("ref_state_text_path_type_attribute", []*cel.Type{cel.StringType, cel.StringType, cel.StringType}, cel.StringType, cel.LateFunctionBinding())),
		cel.Function(refLaterPath,
			cel.Overload("ref_known_later_path_type_attribute", []*cel.Type{cel.StringType, cel.StringType, cel.StringType}, cel.BoolType, cel.LateFunctionBinding())),
		cel.Function(skuNumber,
			cel.Overload("sku_attr_number_component_column", []*cel.Type{cel.StringType, cel.StringType}, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(tableOf,
			cel.Overload("table_of_name", []*cel.Type{cel.StringType}, cel.MapType(cel.StringType, cel.StringType), cel.LateFunctionBinding())),
		cel.Function(firstLastingOf,
			cel.Overload("first_lasting_of_table_prefix_months", []*cel.Type{cel.StringType, cel.StringType, cel.IntType}, cel.StringType, cel.LateFunctionBinding())),
		cel.Function(atFunction,
			cel.Overload("at", nil, cel.TimestampType, cel.LateFunctionBinding())),
		cel.Function(subnetsKnown,
			cel.Overload("location_subnets_known_paths", []*cel.Type{cel.ListType(cel.StringType)}, cel.BoolType, cel.LateFunctionBinding())),
		cel.Function(zonesCount,
			cel.Overload("subnets_zone_count_paths", []*cel.Type{cel.ListType(cel.StringType)}, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(subnetsZone,
			cel.Overload("location_subnets_zone_paths", []*cel.Type{cel.ListType(cel.StringType)}, cel.StringType, cel.LateFunctionBinding()),
			cel.Overload("location_subnets_zone_paths_default", []*cel.Type{cel.ListType(cel.StringType), cel.StringType}, cel.StringType, cel.LateFunctionBinding())),
		cel.Function(valuesList,
			cel.Overload("values_list_path", []*cel.Type{cel.StringType}, cel.ListType(cel.DynType), cel.LateFunctionBinding())),
		cel.Function(usageStated,
			cel.Overload("usage_stated_bound", []*cel.Type{cel.StringType}, cel.BoolType, cel.LateFunctionBinding())),
		cel.Function(usageNumber,
			cel.Overload("usage_number_key", []*cel.Type{cel.StringType}, cel.IntType, cel.LateFunctionBinding()),
			cel.Overload("usage_number_key_fallback", []*cel.Type{cel.StringType, cel.IntType}, cel.IntType, cel.LateFunctionBinding()),
			cel.Overload("usage_number_key_fallback_reason", []*cel.Type{cel.StringType, cel.IntType, cel.StringType}, cel.IntType, cel.LateFunctionBinding()),
			cel.Overload("usage_number_key_decimal_reason", []*cel.Type{cel.StringType, cel.StringType, cel.StringType}, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(usageText,
			cel.Overload("usage_text_key", []*cel.Type{cel.StringType}, cel.StringType, cel.LateFunctionBinding()),
			cel.Overload("usage_text_key_fallback", []*cel.Type{cel.StringType, cel.StringType}, cel.StringType, cel.LateFunctionBinding()),
			cel.Overload("usage_text_key_fallback_reason", []*cel.Type{cel.StringType, cel.StringType, cel.StringType}, cel.StringType, cel.LateFunctionBinding())),
		cel.Function(zoneKnown,
			cel.Overload("location_zone_known_path", []*cel.Type{cel.StringType}, cel.BoolType, cel.LateFunctionBinding())),
		cel.Function(laterPath,
			cel.Overload("known_later_text_path", []*cel.Type{cel.StringType}, cel.BoolType, cel.LateFunctionBinding())),
		cel.Function(localZones,
			cel.Overload("location_local_zones", nil, cel.BoolType, cel.LateFunctionBinding())),
		cel.Function(zoneLocation,
			cel.Overload("location_of_zone_zone", []*cel.Type{cel.StringType}, cel.StringType, cel.LateFunctionBinding())),
		cel.Function(regionFunction,
			cel.Overload("region", nil, cel.StringType, cel.LateFunctionBinding())),
		cel.Function(ownARNFunction,
			cel.Overload("own_arn", nil, cel.StringType, cel.LateFunctionBinding())),
		cel.Function(monthHoursFunction,
			cel.Overload("month_hours", nil, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(monthDaysFunction,
			cel.Overload("month_days", nil, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(rankFunction,
			cel.Overload("rank_in_region", nil, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(rankAmong,
			cel.Overload("rank_in_region_among_name", []*cel.Type{cel.StringType}, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(quantitiesSum,
			cel.Overload("quantities_sum_path_default_unit", []*cel.Type{cel.StringType, cel.StringType, cel.StringType}, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(thousandthsNumber,
			cel.Overload("thousandths_number_path", []*cel.Type{cel.StringType}, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(numbersFunction,
			cel.Overload("numbers_text_separator", []*cel.Type{cel.StringType, cel.StringType}, cel.ListType(cel.IntType), cel.BinaryBinding(numbers))),
		cel.Function(sumFunction,
			cel.Overload("sum_list", []*cel.Type{cel.ListType(cel.DynType)}, cel.IntType, cel.UnaryBinding(sum))),
		cel.Function(refReferrersTexts,
			cel.Overload("ref_referrers_texts_path_type_other_path_attribute", []*cel.Type{cel.StringType, cel.StringType, cel.StringType, cel.StringType, cel.StringType}, cel.ListType(cel.StringType), cel.LateFunctionBinding())),
		cel.Function(planValuesList,
			cel.Overload("plan_values_list_type_attribute_texts", []*cel.Type{cel.StringType, cel.StringType, cel.MapType(cel.StringType, cel.StringType)}, cel.ListType(cel.DynType), cel.LateFunctionBinding())),
		cel.Function(inPlanCount,
			cel.Overload("in_plan_count_type", []*cel.Type{cel.StringType}, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(sharedTrue,
			cel.Overload("shared_true_from_type_path_through_other_path", []*cel.Type{cel.StringType, cel.StringType, cel.StringType, cel.StringType, cel.StringType, cel.StringType}, cel.BoolType, cel.LateFunctionBinding())),
		cel.Function(machineImageFunction,
			cel.Overload("machine_image_id", []*cel.Type{cel.StringType}, cel.MapType(cel.StringType, cel.DynType), cel.LateFunctionBinding())),
		cel.Function(placeFunction,
			cel.Overload("place_each", []*cel.Type{cel.StringType}, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(anyReferrerTrue,
			cel.Overload("any_referrer_true_type_path_attribute", []*cel.Type{cel.StringType, cel.StringType, cel.StringType}, cel.BoolType, cel.LateFunctionBinding())),
		cel.Function(referrerNumbersList,
			cel.Overload("referrer_numbers_list_type_path_attribute", []*cel.Type{cel.StringType, cel.StringType, cel.StringType}, cel.ListType(cel.IntType), cel.LateFunctionBinding())),
		cel.Function(decimalFunction,
			cel.Overload("decimal_number_per", []*cel.Type{cel.IntType, cel.IntType}, cel.StringType, cel.BinaryBinding(decimalText))),
		cel.Function(referrerText,
			cel.Overload("referrer_attr_text_type_path_attribute_default", []*cel.Type{cel.StringType, cel.StringType, cel.StringType, cel.StringType}, cel.StringType, cel.LateFunctionBinding())),
		cel.Function(referrerNumber,
			cel.Overload("referrer_attr_number_type_path_attribute_default", []*cel.Type{cel.StringType, cel.StringType, cel.StringType, cel.IntType}, cel.IntType, cel.LateFunctionBinding())),
		cel.Function(monthHoursFrom,
			cel.Overload("month_hours_from_timestamp", []*cel.Type{cel.TimestampType}, cel.IntType, cel.LateFunctionBinding())),
	}
	for _, kind := range slices.Sorted(maps.Keys(attrKinds)) {
		f := attrKinds[kind]
		options = append(options, cel.Function(f.function,
			cel.Overload(f.function+"_path", []*cel.Type{cel.StringType}, f.answers, cel.LateFunctionBinding()),
			cel.Overload(f.function+"_path_default", []*cel.Type{cel.StringType, f.answers}, f.answers, cel.LateFunctionBinding()),
			cel.Overload(f.function+"_path_default_why", []*cel.Type{cel.StringType, f.answers, cel.StringType}, f.answers, cel.LateFunctionBinding())))
	}
	return cel.NewEnv(options...)
}

// literal answers a macro's first argument, which must be a literal text.
func literal(eh parser.ExprHelper, name string, args []ast.Expr) (string, *common.Error) {
	if args[0].Kind() != ast.LiteralKind {
		return "", eh.NewError(args[0].ID(), name+" takes a literal as its first argument")
	}
	text, ok := args[0].AsLiteral().(types.String)
	if !ok {
		return "", eh.NewError(args[0].ID(), name+" takes a text as its first argument")
	}
	return string(text), nil
}

// attrMacro turns attr(path) into the function of the path's kind.
func attrMacro(paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		path, err := literal(eh, attrFunction, args)
		if err != nil {
			return nil, err
		}
		whole, _, inMap := strings.Cut(path, `["`)
		kind, ok := paths[indexes.ReplaceAllString(whole, "[]")]
		if !ok || inMap && kind != "map" {
			return nil, eh.NewError(args[0].ID(), "the provider's schema defines no attribute "+path)
		}
		if inMap {
			// The value of a map's key reads as a text.
			kind = "string"
		}
		f, readable := attrKinds[kind]
		if !readable {
			return nil, eh.NewError(args[0].ID(), fmt.Sprintf("%s is a %s: read one of its attributes", path, kind))
		}
		if len(args) == 3 {
			// attr(path, default, why) says why the default stands in, as
			// for a value the provider's own documentation does not state.
			if _, err := literal(eh, attrFunction, args[2:]); err != nil {
				return nil, err
			}
		}
		return eh.NewCall(f.function, args...), nil
	}
}

// usualMacro checks that usual(path, default, why) reads a number and gives its
// reason.
func usualMacro(paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		path, err := literal(eh, usualFunction, args)
		if err != nil {
			return nil, err
		}
		if kind := paths[indexes.ReplaceAllString(path, "[]")]; kind != "number" {
			return nil, eh.NewError(args[0].ID(), "the provider's schema defines no number "+path)
		}
		if _, err := literal(eh, usualFunction, args[2:]); err != nil {
			return nil, err
		}
		return eh.NewCall(usualNumber, args...), nil
	}
}

// usageMacro turns usage(key) into the function of the key's kind.
func usageMacro(usage map[string]UsageKey) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		key, err := literal(eh, usageFunction, args)
		if err != nil {
			return nil, err
		}
		declared, ok := usage[key]
		if !ok {
			return nil, eh.NewError(args[0].ID(), "the file declares no usage key "+key)
		}
		if declared.Kind == "number" {
			return eh.NewCall(usageNumber, args...), nil
		}
		return eh.NewCall(usageText, args...), nil
	}
}

// usageStatedMacro checks that the file declares the key of
// usage_stated(key).
func usageStatedMacro(usage map[string]UsageKey) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		key, err := literal(eh, usageStatedFunction, args)
		if err != nil {
			return nil, err
		}
		if _, ok := usage[key]; !ok {
			return nil, eh.NewError(args[0].ID(), "the file declares no usage key "+key)
		}
		return eh.NewCall(usageStated, args...), nil
	}
}

// locationMacro turns location(path) into reads of the zone through attr,
// so only attr lowers the quality:
//
//	location_zone_known(path) ? location_of_zone(attr(path))
//	: location_local_zones() ? location_of_zone(attr(path, region()))
//	: region()
//
// A zone the plan knows is priced where it is: its Local Zone, or else its
// region. A zone the plan does not know until apply is priced in the region.
// That lowers the quality only when the prices hold a Local Zone of the
// region, where the zone could change the price.
func locationMacro(paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		path, err := literal(eh, locationFunction, args)
		if err != nil {
			return nil, err
		}
		if kind := paths[indexes.ReplaceAllString(path, "[]")]; kind != "string" {
			return nil, eh.NewError(args[0].ID(), fmt.Sprintf("location reads a zone, a text attribute, and the schema states %s as %q", path, kind))
		}
		attr := attrKinds["string"].function
		at := func() ast.Expr { return eh.NewLiteral(types.String(path)) }
		return eh.NewCall(operators.Conditional,
			eh.NewCall(zoneKnown, at()),
			eh.NewCall(zoneLocation, eh.NewCall(attr, at())),
			eh.NewCall(operators.Conditional,
				eh.NewCall(localZones),
				eh.NewCall(zoneLocation, eh.NewCall(attr, at(), eh.NewCall(regionFunction))),
				eh.NewCall(regionFunction))), nil
	}
}

// tableMacro checks that the file states the table table(name) names, and
// turns it into table_of(name), which answers the table as a map of texts,
// built once when the file loads.
func tableMacro(tables map[string]Table) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		name, err := literal(eh, tableFunction, args)
		if err != nil {
			return nil, err
		}
		if _, ok := tables[name]; !ok {
			return nil, eh.NewError(args[0].ID(), "the file states no table "+name)
		}
		return eh.NewCall(tableOf, args...), nil
	}
}

// firstLastingMacro checks that the file states the table
// first_lasting(table, prefix, months) names and that every value of it is a
// moment, so a reading never meets one that is not.
func firstLastingMacro(tables map[string]Table) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		name, err := literal(eh, firstLastingFunction, args)
		if err != nil {
			return nil, err
		}
		table, ok := tables[name]
		if !ok {
			return nil, eh.NewError(args[0].ID(), "the file states no table "+name)
		}
		for _, key := range slices.Sorted(maps.Keys(table.Values)) {
			if _, err := time.Parse(time.RFC3339, table.Values[key]); err != nil {
				return nil, eh.NewError(args[0].ID(), fmt.Sprintf("%s of the table %s is no moment: write it as 2026-03-01T00:00:00Z", key, name))
			}
		}
		return eh.NewCall(firstLastingOf, args...), nil
	}
}

// firstLasting answers, of the keys that start with the prefix, the one whose
// moment comes first among those at least the months after the start of at's
// day in UTC, without the prefix, and that moment. When none lasts so long it
// answers the one that lasts longest after at, and with none after at, "".
// Two keys of one moment answer the lesser, so the answer never depends on
// the map's order.
func firstLasting(table Table, prefix string, months int, at time.Time) (string, time.Time) {
	enough := time.Date(at.UTC().Year(), at.UTC().Month(), at.UTC().Day(), 0, 0, 0, 0, time.UTC).AddDate(0, months, 0)
	var first, longest string
	var firstEnds, longestEnds time.Time
	for _, key := range slices.Sorted(maps.Keys(table.Values)) {
		rest, ok := strings.CutPrefix(key, prefix)
		moment, err := time.Parse(time.RFC3339, table.Values[key])
		if !ok || err != nil || !moment.After(at) {
			continue
		}
		if !moment.Before(enough) && (first == "" || moment.Before(firstEnds)) {
			first, firstEnds = rest, moment
		}
		if longest == "" || moment.After(longestEnds) {
			longest, longestEnds = rest, moment
		}
	}
	if first == "" {
		return longest, longestEnds
	}
	return first, firstEnds
}

// subnetsMacro turns location_of_subnets(path, ...) into reads of the zone
// of the subnets the paths name, each an attribute or a block's attribute,
// as subnet_mapping[].subnet_id:
//
//	location_subnets_known(paths) ? location_of_zone(location_subnets_zone(paths))
//	: location_local_zones() ? location_of_zone(location_subnets_zone(paths, region()))
//	: region()
//
// It reads as location does: subnets in one Local Zone are priced there, and
// subnets in the region's zones in the region. A zone the plan does not tell
// is priced in the region, at defaulted_attribute when the prices hold a
// Local Zone of the region.
func subnetsMacro(paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		list, err := subnetPaths(eh, paths, subnetsFunction, args)
		if err != nil {
			return nil, err
		}
		all := func() ast.Expr {
			copied := make([]ast.Expr, len(list))
			for n, item := range list {
				copied[n] = eh.Copy(item)
			}
			return eh.NewList(copied...)
		}
		return eh.NewCall(operators.Conditional,
			eh.NewCall(subnetsKnown, all()),
			eh.NewCall(zoneLocation, eh.NewCall(subnetsZone, all())),
			eh.NewCall(operators.Conditional,
				eh.NewCall(localZones),
				eh.NewCall(zoneLocation, eh.NewCall(subnetsZone, all(), eh.NewCall(regionFunction))),
				eh.NewCall(regionFunction))), nil
	}
}

// zonesMacro turns zones_of_subnets(path, ...) into subnets_zone_count of
// the paths, each checked as location_of_subnets checks its own. A
// quantity billed for each zone counts them, and falls back to a usage key
// when the count is 0:
//
//	zones_of_subnets("subnets") > 0 ? month_hours() * zones_of_subnets("subnets")
//	: month_hours() * usage("availability_zones")
func zonesMacro(paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		list, err := subnetPaths(eh, paths, zonesFunction, args)
		if err != nil {
			return nil, err
		}
		return eh.NewCall(zonesCount, eh.NewList(list...)), nil
	}
}

// subnetsViaMacro turns location_of_subnets_via(path, type, subnet path,
// ...) into location_of_subnets of the resource of that type the path refers
// to, as an RDS instance's db_subnet_group_name refers to an
// aws_db_subnet_group whose subnet_ids name the subnets. A path and a type
// may follow the first pair, as an Aurora instance's cluster_identifier
// refers to an aws_rds_cluster whose db_subnet_group_name refers to the
// subnet group: an argument that is a type schema.json holds makes the
// argument before it a path to it. Each path is checked against the schema
// of the type before it and the subnet paths against the last type's, so
// the list the steps read starts with the paths and the types.
func subnetsViaMacro(schema schemaFile, paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, target ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		if len(args) < 3 {
			return nil, eh.NewError(0, subnetsViaFunction+" takes a path, the type it refers to, and the paths of that type that name subnets")
		}
		path, other, err := referenceOf(eh, schema, paths, subnetsViaFunction, args)
		if err != nil {
			return nil, err
		}
		steps := via + path + via + other
		args = args[2:]
		for len(args) >= 3 {
			next, err := literal(eh, subnetsViaFunction, args[1:])
			if err != nil {
				return nil, err
			}
			if _, isType := schema.Types[next]; !isType {
				break
			}
			path, next, err := referenceOf(eh, schema, schema.Types[other].Paths, subnetsViaFunction, args)
			if err != nil {
				return nil, err
			}
			steps += via + path + via + next
			other, args = next, args[2:]
		}
		list, err := subnetPaths(eh, schema.Types[other].Paths, subnetsViaFunction, args)
		if err != nil {
			return nil, err
		}
		list = append([]ast.Expr{eh.NewLiteral(types.String(steps))}, list...)
		all := func() ast.Expr {
			copied := make([]ast.Expr, len(list))
			for n, item := range list {
				copied[n] = eh.Copy(item)
			}
			return eh.NewList(copied...)
		}
		return eh.NewCall(operators.Conditional,
			eh.NewCall(subnetsKnown, all()),
			eh.NewCall(zoneLocation, eh.NewCall(subnetsZone, all())),
			eh.NewCall(operators.Conditional,
				eh.NewCall(localZones),
				eh.NewCall(zoneLocation, eh.NewCall(subnetsZone, all(), eh.NewCall(regionFunction))),
				eh.NewCall(regionFunction))), nil
	}
}

// referenceOf checks a reference's first two arguments: a literal path the
// resource's schema defines as a text, and a literal type schema.json holds.
func referenceOf(eh parser.ExprHelper, schema schemaFile, paths map[string]string, name string, args []ast.Expr) (string, string, *common.Error) {
	path, err := literal(eh, name, args)
	if err != nil {
		return "", "", err
	}
	if first, rest, further := strings.Cut(path, plan.Through); further {
		// The steps of a path that goes through other resources are each one of
		// the resource the step before leads to.
		kind, attribute, _ := strings.Cut(rest, ".")
		// The first can name several, in a list of texts, that all lead to one.
		if !listOfTexts(paths, first) {
			if _, _, err := referenceOf(eh, schema, paths, name, []ast.Expr{eh.NewLiteral(types.String(first)), eh.NewLiteral(types.String(kind))}); err != nil {
				return "", "", err
			}
		} else if _, ok := schema.Types[kind]; !ok {
			return "", "", eh.NewError(args[0].ID(), fmt.Sprintf("schema.json holds no type %s: add it to scripts/infra-schema.sh", kind))
		}
		_, other, err := referenceOf(eh, schema, schema.Types[kind].Paths, name, append([]ast.Expr{eh.NewLiteral(types.String(attribute))}, args[1:]...))
		return path, other, err
	}
	if paths[indexes.ReplaceAllString(path, "[]")] != "string" {
		return "", "", eh.NewError(args[0].ID(), fmt.Sprintf("the provider's schema defines no text attribute %s that refers to a resource", path))
	}
	// A plan ties what a block refers to to the block, whichever instance.
	if numbered.MatchString(path) {
		return "", "", eh.NewError(args[0].ID(), fmt.Sprintf("%s names one instance of a block, and a reference is found with [] in its place", path))
	}
	other, err := literal(eh, name, args[1:])
	if err != nil {
		return "", "", err
	}
	if _, ok := schema.Types[other]; !ok {
		return "", "", eh.NewError(args[1].ID(), fmt.Sprintf("schema.json holds no type %s: add it to scripts/infra-schema.sh", other))
	}
	return path, other, nil
}

// listOfTexts says whether the schema defines path as a list whose items have
// no attributes of their own, as vpc_zone_identifier is, and a block is not.
func listOfTexts(paths map[string]string, path string) bool {
	if paths[path] != "list" {
		return false
	}
	for other := range paths {
		if strings.HasPrefix(other, path+"[]") {
			return false
		}
	}
	return true
}

// alternativesOf checks the first two arguments of ref_attr, ref_state and ref_moves as
// referenceOf does, where the path may be several, as the resource may name
// the other in more than one attribute: "launch_template[].id or
// launch_template[].name".
func alternativesOf(eh parser.ExprHelper, schema schemaFile, paths map[string]string, name string, args []ast.Expr) (string, *common.Error) {
	path, err := literal(eh, name, args)
	if err != nil {
		return "", err
	}
	var other string
	for _, each := range strings.Split(path, alternative) {
		one := append([]ast.Expr{eh.NewLiteral(types.String(each))}, args[1:]...)
		if _, other, err = referenceOf(eh, schema, paths, name, one); err != nil {
			return "", err
		}
	}
	return other, nil
}

// refAttrMacro turns ref_attr(path, type, attribute, default) into the
// function for the attribute's kind in the other type's schema: a text, a
// whole number, true or false, or a list.
func refAttrMacro(schema schemaFile, paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		other, err := alternativesOf(eh, schema, paths, refAttrFunction, args)
		if err != nil {
			return nil, err
		}
		attribute, err := literal(eh, refAttrFunction, args[2:])
		if err != nil {
			return nil, err
		}
		switch schema.Types[other].Paths[indexes.ReplaceAllString(attribute, "[]")] {
		case "string":
			return eh.NewCall(refText, args...), nil
		case "number":
			return eh.NewCall(refNumber, args...), nil
		case "bool":
			return eh.NewCall(refBool, args...), nil
		case "list":
			return eh.NewCall(refList, args...), nil
		}
		return nil, eh.NewError(args[2].ID(), fmt.Sprintf("the provider's schema defines no text, number, bool or list attribute %s of %s", attribute, other))
	}
}

// referencesOf checks the first two arguments of ref_count and ref_numbers:
// the attribute is a text or a list the resource's schema defines, and
// schema.json holds the type.
func referencesOf(eh parser.ExprHelper, schema schemaFile, paths map[string]string, function string, args []ast.Expr) (other string, err *common.Error) {
	path, err := literal(eh, function, args)
	if err != nil {
		return "", err
	}
	if kind := paths[indexes.ReplaceAllString(path, "[]")]; kind != "string" && kind != "list" {
		return "", eh.NewError(args[0].ID(), fmt.Sprintf("the provider's schema defines no text or list attribute %s that refers to resources", path))
	}
	other, err = literal(eh, function, args[1:])
	if err != nil {
		return "", err
	}
	if _, ok := schema.Types[other]; !ok {
		return "", eh.NewError(args[1].ID(), fmt.Sprintf("schema.json holds no type %s: add it to scripts/infra-schema.sh", other))
	}
	return other, nil
}

// refCountMacro turns ref_count(path, type) into the count of the plan's
// resources of the type the attribute's references name.
func refCountMacro(schema schemaFile, paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		if _, err := referencesOf(eh, schema, paths, refCountFunction, args); err != nil {
			return nil, err
		}
		return eh.NewCall(refCountNumber, args...), nil
	}
}

// refNumbersMacro turns ref_numbers(path, type, attribute) into the list of
// what a number of each of those resources is.
func refNumbersMacro(schema schemaFile, paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		other, err := referencesOf(eh, schema, paths, refNumbersFunction, args)
		if err != nil {
			return nil, err
		}
		attribute, err := literal(eh, refNumbersFunction, args[2:])
		if err != nil {
			return nil, err
		}
		if schema.Types[other].Paths[indexes.ReplaceAllString(attribute, "[]")] != "number" {
			return nil, eh.NewError(args[2].ID(), fmt.Sprintf("the provider's schema defines no number attribute %s of %s", attribute, other))
		}
		return eh.NewCall(refNumbersList, args...), nil
	}
}

// topLevelMacro turns a function of one attribute's name into its call,
// checking that the schema holds the attribute at its top level. None of
// them lowers the quality. configured(name) says whether the resource's
// configuration sets the attribute, which tells an attribute the
// configuration sets to a value not known until apply from one it leaves to
// the provider. rank_in_region(name) and first_in_region(name) count the
// resources that state the same in it.
func topLevelMacro(paths map[string]string, function, call string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		name, err := literal(eh, function, args)
		if err != nil {
			return nil, err
		}
		if _, ok := paths[name]; !ok || strings.ContainsAny(name, ".[") {
			return nil, eh.NewError(args[0].ID(), "the provider's schema defines no top-level attribute "+name)
		}
		return eh.NewCall(call, args...), nil
	}
}

// standsMacro turns stands(name, beside...) into the function that answers it,
// checking that each is a top-level attribute.
func standsMacro(paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		if len(args) == 0 {
			return nil, eh.NewError(0, standsFunction+" takes the attribute it asks for")
		}
		top := topLevelMacro(paths, standsFunction, "")
		for n := range args {
			if _, err := top(eh, nil, args[n:]); err != nil {
				return nil, err
			}
		}
		return eh.NewCall(standsKept, eh.NewList(args...)), nil
	}
}

// referredByMacro turns referred_by(type, path) into the count of the
// plan's resources of the type that refer to this one, and referrer(type,
// path) into the address of the first, checking that the type's schema
// holds a text attribute at the path.
func referredByMacro(schema schemaFile, function, call string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		other, err := literal(eh, function, args)
		if err != nil {
			return nil, err
		}
		resource, ok := schema.Types[other]
		if !ok {
			return nil, eh.NewError(args[0].ID(), fmt.Sprintf("schema.json holds no type %s: add it to scripts/infra-schema.sh", other))
		}
		path, err := literal(eh, function, args[1:])
		if err != nil {
			return nil, err
		}
		// A path that ends in [] is a list of texts, each of which may refer
		// to a resource, as a NAT gateway's nat_ips, or a list inside a
		// block, as availability_zone_address[].allocation_ids[].
		list, isList := strings.CutSuffix(path, "[]")
		if !(resource.Paths[path] == "string" || isList && resource.Paths[list] == "list") {
			return nil, eh.NewError(args[1].ID(), fmt.Sprintf("the provider's schema defines no text attribute %s of %s that refers to a resource", path, other))
		}
		return eh.NewCall(call, args...), nil
	}
}

// referrerAttrMacro turns referrer_attr(type, path, attribute, default) into
// referrer_attr_text or referrer_attr_number, by the kind the other type's
// schema gives the attribute.
func referrerAttrMacro(schema schemaFile) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		other, attribute, kind, err := ofReferrer(eh, schema, referrerAttrFunction, args)
		if err != nil {
			return nil, err
		}
		switch kind {
		case "string":
			return eh.NewCall(referrerText, args...), nil
		case "number":
			return eh.NewCall(referrerNumber, args...), nil
		}
		return nil, eh.NewError(args[2].ID(), fmt.Sprintf("the provider's schema defines no text or number attribute %s of %s", attribute, other))
	}
}

// anyReferrerMacro checks that the attribute any_referrer(type, path,
// attribute) reads is true or false.
func anyReferrerMacro(schema schemaFile) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		other, attribute, kind, err := ofReferrer(eh, schema, anyReferrerFunction, args)
		if err != nil {
			return nil, err
		}
		if kind != "bool" {
			return nil, eh.NewError(args[2].ID(), fmt.Sprintf("the provider's schema defines no true or false attribute %s of %s", attribute, other))
		}
		return eh.NewCall(anyReferrerTrue, args...), nil
	}
}

// referrerNumbersMacro checks that the attribute referrer_numbers(type, path,
// attribute) reads is a number.
func referrerNumbersMacro(schema schemaFile) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		other, attribute, kind, err := ofReferrer(eh, schema, referrerNumbersFunction, args)
		if err != nil {
			return nil, err
		}
		if kind != "number" {
			return nil, eh.NewError(args[2].ID(), fmt.Sprintf("the provider's schema defines no number attribute %s of %s", attribute, other))
		}
		return eh.NewCall(referrerNumbersList, args...), nil
	}
}

// planValuesMacro checks that plan_values(type, attribute, {path: text})
// reads a text or a number of a type schema.json holds, and that each path it
// chooses the resources by is a text, or true or false, of the type.
func planValuesMacro(schema schemaFile) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		other, err := literal(eh, planValuesFunction, args)
		if err != nil {
			return nil, err
		}
		resource, ok := schema.Types[other]
		if !ok {
			return nil, eh.NewError(args[0].ID(), fmt.Sprintf("schema.json holds no type %s: add it to scripts/infra-schema.sh", other))
		}
		attribute, err := literal(eh, planValuesFunction, args[1:])
		if err != nil {
			return nil, err
		}
		if kind := resource.Paths[indexes.ReplaceAllString(attribute, "[]")]; kind != "string" && kind != "number" {
			return nil, eh.NewError(args[1].ID(), fmt.Sprintf("the provider's schema defines no text or number attribute %s of %s", attribute, other))
		}
		if args[2].Kind() != ast.MapKind || args[2].AsMap().Size() == 0 {
			return nil, eh.NewError(args[2].ID(), planValuesFunction+" takes a map of paths and texts as its third argument")
		}
		for _, entry := range args[2].AsMap().Entries() {
			path, err := literal(eh, planValuesFunction, []ast.Expr{entry.AsMapEntry().Key()})
			if err != nil {
				return nil, err
			}
			// A path that ends in a place is one of a list of texts, as the first
			// of a reservation affinity's values.
			whole := indexes.ReplaceAllString(path, "[]")
			list, isList := strings.CutSuffix(whole, "[]")
			if kind := resource.Paths[whole]; kind != "string" && kind != "bool" && !(isList && resource.Paths[list] == "list") {
				return nil, eh.NewError(args[2].ID(), fmt.Sprintf("the provider's schema defines no text, true or false attribute %s of %s", path, other))
			}
		}
		return eh.NewCall(planValuesList, args...), nil
	}
}

// inPlanMacro checks that schema.json holds the type in_plan(type) counts.
func inPlanMacro(schema schemaFile) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		other, err := literal(eh, inPlanFunction, args)
		if err != nil {
			return nil, err
		}
		if _, ok := schema.Types[other]; !ok {
			return nil, eh.NewError(args[0].ID(), fmt.Sprintf("schema.json holds no type %s: add it to scripts/infra-schema.sh", other))
		}
		return eh.NewCall(inPlanCount, args...), nil
	}
}

// sharedMacro checks the types and the paths of shared(from, type, path,
// through, other, other_path).
func sharedMacro(schema schemaFile, paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		from, err := literal(eh, sharedFunction, args)
		if err != nil {
			return nil, err
		}
		if from != "" {
			at := strings.LastIndex(from, plan.Through)
			if at < 0 {
				return nil, eh.NewError(args[0].ID(), sharedFunction+" takes a path and the type it leads to, as web_acl_arn"+plan.Through+"aws_wafv2_web_acl")
			}
			if _, _, err := referenceOf(eh, schema, paths, sharedFunction, []ast.Expr{eh.NewLiteral(types.String(from[:at])), eh.NewLiteral(types.String(from[at+len(plan.Through):]))}); err != nil {
				return nil, err
			}
		}
		var several [3][]string
		for i := range several {
			text, err := literal(eh, sharedFunction, args[1+i:])
			if err != nil {
				return nil, err
			}
			if several[i] = strings.Split(text, plan.Alternative); len(several[i]) != len(several[0]) {
				return nil, eh.NewError(args[1+i].ID(), sharedFunction+" takes a path and a through for each of its types")
			}
		}
		for i, resourceType := range several[0] {
			asked := []string{several[1][i]}
			if through := several[2][i]; through != "" {
				asked = append(asked, through)
			}
			for _, path := range asked {
				at := eh.NewLiteral(types.String(path))
				if _, _, _, err := ofReferrer(eh, schema, sharedFunction, []ast.Expr{eh.NewLiteral(types.String(resourceType)), at, at}); err != nil {
					return nil, err
				}
			}
		}
		if _, _, _, err := ofReferrer(eh, schema, sharedFunction, []ast.Expr{args[4], args[5], args[5]}); err != nil {
			return nil, err
		}
		return eh.NewCall(sharedTrue, args...), nil
	}
}

// refReferrersMacro turns ref_referrers(path, type, other, other_path,
// attribute) into the texts the attribute holds, empty for a resource that
// does not set it, checking that path and other_path are text attributes that
// refer to a resource and the attribute is a text.
func refReferrersMacro(schema schemaFile, paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		if _, _, err := referenceOf(eh, schema, paths, refReferrers, args); err != nil {
			return nil, err
		}
		other, attribute, kind, err := ofReferrer(eh, schema, refReferrers, args[2:])
		if err != nil {
			return nil, err
		}
		if kind != "string" {
			return nil, eh.NewError(args[4].ID(), fmt.Sprintf("the provider's schema defines no text attribute %s of %s", attribute, other))
		}
		return eh.NewCall(refReferrersTexts, args...), nil
	}
}

// ofReferrer reads the type, path and attribute a function of a resource
// that refers to this one names, checking that the path is a text attribute
// of that type that refers to a resource. It answers the type, the attribute
// and the kind the schema gives it.
func ofReferrer(eh parser.ExprHelper, schema schemaFile, function string, args []ast.Expr) (other, attribute, kind string, failed *common.Error) {
	other, failed = literal(eh, function, args)
	if failed != nil {
		return "", "", "", failed
	}
	resource, ok := schema.Types[other]
	if !ok {
		return "", "", "", eh.NewError(args[0].ID(), fmt.Sprintf("schema.json holds no type %s: add it to scripts/infra-schema.sh", other))
	}
	path, failed := literal(eh, function, args[1:])
	if failed != nil {
		return "", "", "", failed
	}
	if resource.Paths[path] != "string" {
		return "", "", "", eh.NewError(args[1].ID(), fmt.Sprintf("the provider's schema defines no text attribute %s of %s that refers to a resource", path, other))
	}
	attribute, failed = literal(eh, function, args[2:])
	if failed != nil {
		return "", "", "", failed
	}
	return other, attribute, resource.Paths[indexes.ReplaceAllString(attribute, "[]")], nil
}

// refAttributeMacro turns ref_state(path, type, attribute) and ref_moves(path,
// type, attribute) into the calls that answer them, checking that the schemas
// define the paths. ref_state answers what the plan tells of the attribute of
// the resource the path refers to: "unresolved" when the plan does not resolve
// the reference to one resource, "known" when it knows the value, "unknown" when the other resource's
// configuration sets the attribute to a value not known until apply, and
// "unset" when it leaves the attribute to the provider. It lowers no
// quality.
func refAttributeMacro(schema schemaFile, paths map[string]string, function, call string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		other, err := alternativesOf(eh, schema, paths, function, args)
		if err != nil {
			return nil, err
		}
		attribute, err := literal(eh, function, args[2:])
		if err != nil {
			return nil, err
		}
		if _, ok := schema.Types[other].Paths[indexes.ReplaceAllString(attribute, "[]")]; !ok {
			return nil, eh.NewError(args[2].ID(), fmt.Sprintf("the provider's schema defines no attribute %s of %s", attribute, other))
		}
		return eh.NewCall(call, args...), nil
	}
}

// valuesMacro checks that the path of values(path) reads a text, a number or
// a bool in a list of blocks.
func valuesMacro(paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		path, err := literal(eh, valuesFunction, args)
		if err != nil {
			return nil, err
		}
		if kind := paths[path]; !strings.Contains(path, "[].") || kind != "string" && kind != "number" && kind != "bool" {
			return nil, eh.NewError(args[0].ID(), "the provider's schema defines no text, number or bool in a list of blocks at "+path)
		}
		return eh.NewCall(valuesList, args...), nil
	}
}

// quantitiesMacro checks that the path of quantities(path, default, unit)
// reads a text, a number or a key of a map in a list of blocks, that the
// default is a quantity and that the unit is m or Ki.
func quantitiesMacro(paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		var texts [3]string
		for i := range args {
			text, err := literal(eh, quantitiesFunction, args[i:])
			if err != nil {
				return nil, err
			}
			texts[i] = text
		}
		path, fallback, unit := texts[0], texts[1], texts[2]
		in, _, _ := cutLast(path, ".")
		list, _, inList := strings.Cut(path, "[].")
		kind := paths[indexes.ReplaceAllString(path, "[]")]
		if !inList || strings.Contains(list, "[]") || kind != "string" && kind != "number" && paths[indexes.ReplaceAllString(in, "[]")] != "map" {
			return nil, eh.NewError(args[0].ID(), "the provider's schema defines no text, number or map in one list of blocks at "+path)
		}
		if !containerQuantity.MatchString(fallback) {
			return nil, eh.NewError(args[1].ID(), fallback+" is not a quantity such as 500m or 512Mi")
		}
		if unit != "m" && unit != "Ki" {
			return nil, eh.NewError(args[2].ID(), quantitiesFunction+" adds up in m or Ki, not "+unit)
		}
		return eh.NewCall(quantitiesSum, args...), nil
	}
}

// thousandthsMacro checks that the path of thousandths(path) reads a number.
func thousandthsMacro(paths map[string]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		path, err := literal(eh, thousandthsFunction, args)
		if err != nil {
			return nil, err
		}
		if paths[indexes.ReplaceAllString(path, "[]")] != "number" {
			return nil, eh.NewError(args[0].ID(), "the provider's schema defines no number at "+path)
		}
		return eh.NewCall(thousandthsNumber, args...), nil
	}
}

// knownMacro turns known(path) and known_later(path) into the function that
// answers it, which lowers no quality.
func knownMacro(paths map[string]string, function, answers string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		path, err := literal(eh, function, args)
		if err != nil {
			return nil, err
		}
		whole, _, inMap := strings.Cut(path, `["`)
		if kind, ok := paths[indexes.ReplaceAllString(whole, "[]")]; !ok || inMap && kind != "map" {
			return nil, eh.NewError(args[0].ID(), "the provider's schema defines no attribute "+path)
		}
		return eh.NewCall(answers, args...), nil
	}
}

// skuAttrMacro turns sku_attr(component, column) into sku_attr_number,
// checking that a component before this one has the name.
func skuAttrMacro(declared *[]string) cel.MacroFactory {
	return func(eh parser.ExprHelper, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
		name, err := literal(eh, skuAttrFunction, args)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(*declared, name) {
			return nil, eh.NewError(args[0].ID(), fmt.Sprintf("%s reads the price of %s, and no component before it has that name", skuAttrFunction, name))
		}
		if _, err := literal(eh, skuAttrFunction, args[1:]); err != nil {
			return nil, err
		}
		return eh.NewCall(skuNumber, args...), nil
	}
}

// subnetPaths checks that each argument is a literal path the provider's
// schema defines as a text or a list, and answers them as literals.
func subnetPaths(eh parser.ExprHelper, paths map[string]string, name string, args []ast.Expr) ([]ast.Expr, *common.Error) {
	if len(args) == 0 {
		return nil, eh.NewError(0, name+" takes the paths that name subnets")
	}
	var list []ast.Expr
	for n := range args {
		path, err := literal(eh, name, args[n:])
		if err != nil {
			return nil, err
		}
		kind, ok := paths[path]
		if !ok || kind != "string" && kind != "list" {
			return nil, eh.NewError(args[n].ID(), fmt.Sprintf("the provider's schema defines no text or list attribute %s that names subnets", path))
		}
		list = append(list, eh.NewLiteral(types.String(path)))
	}
	return list, nil
}

// compiler makes the programs of one file: its expressions read the file's
// let names, and it notes each name one reads.
type compiler struct {
	env *cel.Env
	// let is the program of each name, and usage how each name reads the
	// usage keys.
	let   map[string]cel.Program
	usage map[string]usageRead
	read  map[string]bool
	// places are the let names that read a path with [each], by themselves
	// or through another name. each says the expression compiled is of a
	// component that states each, and placed that one of its expressions
	// read such a path.
	places       map[string]bool
	each, placed bool
}

// eachPlace stands in a path for the place of the block a component with
// each is priced for.
const eachPlace = "[each]"

// newCompiler makes the program of each let name, a name after those it
// reads, and declares each to the environment as the kind its expression
// answers.
func newCompiler(env *cel.Env, let map[string]string) (*compiler, error) {
	c := &compiler{env: env, let: map[string]cel.Program{}, usage: map[string]usageRead{}, read: map[string]bool{}, places: map[string]bool{}}
	reads := map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(let)) {
		if !usageName.MatchString(name) {
			return nil, fmt.Errorf("let %q needs a name in lower-case words joined by _", name)
		}
		if _, issues := env.Parse(name); issues.Err() != nil {
			return nil, fmt.Errorf("let %s: CEL keeps the word for itself", name)
		}
		if _, issues := env.Compile(name); issues.Err() == nil {
			return nil, fmt.Errorf("let %s: CEL has a type of that name", name)
		}
		parsed, issues := env.Parse(let[name])
		if issues.Err() != nil {
			return nil, fmt.Errorf("let %s: %w", name, issues.Err())
		}
		found, err := namesIn(parsed, let)
		if err != nil {
			return nil, fmt.Errorf("let %s: %w", name, err)
		}
		reads[name] = found
	}
	var add func(name string, from []string) error
	add = func(name string, from []string) error {
		if c.let[name] != nil {
			return nil
		}
		if n := slices.Index(from, name); n >= 0 {
			return fmt.Errorf("let %s reads itself: %s", name, strings.Join(append(from[n:], name), ", "))
		}
		for _, other := range reads[name] {
			if err := add(other, append(from, name)); err != nil {
				return err
			}
		}
		checked, issues := c.env.Compile(let[name])
		if issues.Err() != nil {
			return fmt.Errorf("let %s: %w", name, issues.Err())
		}
		program, err := c.program(checked)
		if err != nil {
			return fmt.Errorf("let %s: %w", name, err)
		}
		if c.env, err = c.env.Extend(cel.Variable(name, checked.OutputType())); err != nil {
			return fmt.Errorf("let %s: %w", name, err)
		}
		c.let[name], c.usage[name] = program, c.usageRead(checked.NativeRep().Expr())
		c.places[name] = strings.Contains(let[name], eachPlace)
		for _, other := range reads[name] {
			c.read[other] = true
			c.places[name] = c.places[name] || c.places[other]
		}
		return nil
	}
	for _, name := range slices.Sorted(maps.Keys(let)) {
		if err := add(name, nil); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// namesIn answers the let names an expression reads, in order, and refuses a
// name cel.bind or a list macro gives a value of its own, which would hide
// the let's.
func namesIn[V any](parsed *cel.Ast, let map[string]V) ([]string, error) {
	found := map[string]bool{}
	var hidden error
	ast.PostOrderVisit(parsed.NativeRep().Expr(), ast.NewExprVisitor(func(e ast.Expr) {
		switch e.Kind() {
		case ast.IdentKind:
			if _, ok := let[e.AsIdent()]; ok {
				found[e.AsIdent()] = true
			}
		case ast.ComprehensionKind:
			loop := e.AsComprehension()
			for _, name := range []string{loop.IterVar(), loop.IterVar2(), loop.AccuVar()} {
				if _, ok := let[name]; ok {
					hidden = fmt.Errorf("it gives %s a value of its own, and %s is a name let states", name, name)
				}
			}
		}
	}))
	return slices.Sorted(maps.Keys(found)), hidden
}

// compile checks an expression and makes its program. Its type must be want,
// or dyn.
func (c *compiler) compile(expression string, want *cel.Type) (cel.Program, error) {
	checked, err := c.check(expression, want)
	if err != nil {
		return nil, err
	}
	return c.program(checked)
}

func (c *compiler) program(checked *cel.Ast) (cel.Program, error) {
	return c.env.Program(checked, cel.CostLimit(costLimit), cel.InterruptCheckFrequency(100))
}

func (c *compiler) check(expression string, want *cel.Type) (*cel.Ast, error) {
	checked, issues := c.env.Compile(expression)
	if issues.Err() != nil {
		return nil, issues.Err()
	}
	if got := checked.OutputType(); !got.IsExactType(want) {
		return nil, fmt.Errorf("%q is a %s, and it must be a %s", expression, got, want)
	}
	names, err := namesIn(checked, c.let)
	if err != nil {
		return nil, err
	}
	placed := strings.Contains(expression, eachPlace)
	for _, name := range names {
		c.read[name] = true
		placed = placed || c.places[name]
	}
	if placed && !c.each {
		return nil, fmt.Errorf("%q reads a path with %s, and only a component that states each has a block to read", expression, eachPlace)
	}
	c.placed = c.placed || placed
	return checked, nil
}

// quantity compiles a quantity, an int, and answers the usage keys it only
// multiplies by.
func (c *compiler) quantity(expression string) (cel.Program, map[string]bool, error) {
	checked, err := c.check(expression, cel.IntType)
	if err != nil {
		return nil, nil, err
	}
	read := c.usageRead(checked.NativeRep().Expr())
	maps.DeleteFunc(read.factors, func(key string, _ bool) bool { return read.counted[key] })
	program, err := c.program(checked)
	return program, read.factors, err
}

// usageRead is how an expression reads the usage keys. A key among factors
// multiplies its answer once wherever it is read, as x does in 2 * x and in
// a ? x : 0, so twice the key is twice the answer. A key among counted is
// read in some other way. A key can be in both.
type usageRead struct {
	factors, counted map[string]bool
}

// usageRead says how an expression reads the usage keys, itself and through
// the let names it reads.
func (c *compiler) usageRead(e ast.Expr) usageRead {
	read := usageRead{factors: map[string]bool{}, counted: map[string]bool{}}
	take := func(other usageRead) {
		maps.Copy(read.factors, other.factors)
		maps.Copy(read.counted, other.counted)
	}
	switch {
	case e.Kind() == ast.IdentKind:
		take(c.usage[e.AsIdent()])
		return read
	case e.Kind() == ast.CallKind && e.AsCall().FunctionName() == operators.Multiply:
		one, other := c.usageRead(e.AsCall().Args()[0]), c.usageRead(e.AsCall().Args()[1])
		take(one)
		take(other)
		for key := range one.factors {
			if other.factors[key] {
				read.counted[key] = true
			}
		}
		return read
	case e.Kind() == ast.CallKind && e.AsCall().FunctionName() == operators.Conditional:
		args := e.AsCall().Args()
		take(c.usageRead(args[1]))
		take(c.usageRead(args[2]))
		c.count(args[0], read.counted)
		return read
	case e.Kind() == ast.CallKind && e.AsCall().FunctionName() == usageNumber:
		args := e.AsCall().Args()
		key, _ := args[0].AsLiteral().(types.String)
		read.factors[string(key)] = true
		for _, fallback := range args[1:] {
			c.count(fallback, read.counted)
		}
		return read
	}
	c.count(e, read.counted)
	return read
}

// count adds every usage number an expression reads to counted.
func (c *compiler) count(e ast.Expr, counted map[string]bool) {
	ast.PostOrderVisit(e, ast.NewExprVisitor(func(e ast.Expr) {
		switch {
		case e.Kind() == ast.IdentKind:
			maps.Copy(counted, c.usage[e.AsIdent()].factors)
			maps.Copy(counted, c.usage[e.AsIdent()].counted)
		case e.Kind() == ast.CallKind && e.AsCall().FunctionName() == usageNumber:
			key, _ := e.AsCall().Args()[0].AsLiteral().(types.String)
			counted[string(key)] = true
		}
	}))
}

// Other is another resource of the plan.
type Other struct {
	// Object is the resource on the side priced.
	Object plan.Object
	// Configured says whether its configuration sets an attribute.
	Configured func(name string) bool
}

// Ask is one question of a mapping for a usage key.
type Ask struct {
	Key string
	// Needed says the part has no quantity without the key, and Default is
	// what the mapping takes in its place otherwise, for the Reason it
	// gives. Default is empty when the plan marks a value the part read as
	// sensitive.
	Needed          bool
	Default, Reason string
	// Stated says the mapping only asked whether the file states the key, or
	// takes an empty text without it.
	Stated bool
}

// Input is what one resource's evaluation reads.
type Input struct {
	Address, Type string
	After         plan.Object
	// Missed, when set, runs a function of a program and answers what the plan
	// left out of what it read, though another plan of the same change states
	// it: the part is then not priced. It is empty when nothing was.
	Missed func(read func()) string
	// Usage answers a usage key's value for the resource.
	Usage func(key string) (Value, bool)
	// Asked, when set, hears of each usage key the mapping asks for, whether
	// or not Usage answers it.
	Asked func(Ask)
	// MonthHours is the hours of the month priced.
	MonthHours int
	// Region is the resource's region, which region() answers. NoRegion, when
	// set, is why the plan tells none: a part that needs the region is then not
	// priced, and one with a price for the whole world is.
	Region, NoRegion string
	// Rank is the place of the resource among the plan's resources of its
	// type in its region on the side priced, counted from 1, those that
	// stand before the change first and then in address order, which
	// rank_in_region() answers.
	Rank int
	// First is the address of the resource whose rank is 1, which
	// first_in_region() answers.
	First string
	// RankMissed, when set, is what the plan left out of what Rank and First
	// were read from, though another plan of the same change states it.
	RankMissed string
	// RankAmong is Rank and First among those of the resources whose
	// attribute of the name holds the text this one's does.
	RankAmong func(name string) (int, string)
	// HasLocalZone says the prices hold a Local Zone of a region, so a zone
	// the plan does not know could change the price.
	HasLocalZone func(region string) bool
	// Subnets answers the zones of the subnets the paths name, and whether
	// the plan tells every one.
	Subnets func(paths ...string) ([]string, bool)
	// At is the moment the estimate prices, which at() answers.
	At time.Time
	// MachineImage answers the AWS machine image with the id, and whether the
	// plan read it.
	MachineImage func(id string) (plan.MachineImage, bool)
	// Referenced answers the resource of the type that the attribute at
	// path refers to, and whether the plan resolves the reference to one.
	Referenced func(path, resourceType string) (plan.Object, bool)
	// ReadByKey answers the address of the resource Referenced answers when
	// the reference picks one of several with each.key or count.index, and
	// the plan reads it as the one with the resource's own key; empty when
	// it did not.
	ReadByKey func(path, resourceType string) string
	// ReadByModule answers the address of the resource Referenced answers
	// when the plan does not say which is meant, and it was read as the only
	// one of its type in the resource's own module; empty when it was not.
	ReadByModule func(path, resourceType string) string
	// NotStated says why Referenced answers none where the resource uses a
	// version of the one it refers to that the plan does not state; empty where
	// that is not why.
	NotStated func(path, resourceType string) string
	// NamesMore says the attributes at the paths may name more resources
	// than the plan tells, through each.value.
	NamesMore func(paths ...string) bool
	// MayTakeFewer names the one of the paths whose attribute refers to subnets
	// as a whole, and the subnets, when the plan does not tell whether it takes
	// each of them. Both are empty when the plan tells.
	MayTakeFewer func(paths ...string) (path, subnets string)
	// SkuAttr answers a column of the price a part picks, as a text.
	SkuAttr func(part Part, column string) (string, error)
	// Configured says whether the resource's configuration sets a top-level
	// attribute, which configured() answers.
	Configured func(name string) bool
	// Stands says whether the resource has a value of its own at a top-level
	// attribute, which stands() answers.
	Stands func(name string, beside ...string) bool
	// HandsOnNothing says the configuration gives a top-level attribute a value
	// that is not known until apply, and the plan shows nothing it waits for.
	// stands() then reads it as null, at defaulted_attribute.
	HandsOnNothing func(name string) bool
	// Unlinked says whether the last reference of a resource of a type at a
	// path goes with the change, which unlinked() answers.
	Unlinked func(resourceType, path string) bool
	// ReferencedMoves says whether the change moves an attribute of the resource
	// a path refers to, which ref_moves() answers.
	ReferencedMoves func(path, resourceType, name string) bool
	// NamedIn says whether a resource of a type holds this one's id at a path,
	// which named_in() answers.
	NamedIn func(resourceType, path string) bool
	// Refers says whether the configuration gives the attribute at path a
	// value that may wait for the apply, as another resource's, rather than
	// write it out, pass in one the plan knows or leave it to the provider.
	Refers func(path string) bool
	// RefConfigured says whether the configuration of the resource of the
	// type that the attribute at path refers to sets a top-level attribute.
	RefConfigured func(path, resourceType, name string) bool
	// RefRefers is Refers for the attribute at attribute of the resource of
	// the type that the attribute at path refers to.
	RefRefers func(path, resourceType, attribute string) bool
	// Referring counts the resources of a type whose attribute at path
	// refers to this one, on the side priced, and says whether the plan
	// tells each reference.
	Referring func(resourceType, path string) (int, bool)
	// Referrers answers the resources of a type whose attribute at path
	// refers to this one, on the side priced, and whether the plan tells
	// each reference.
	Referrers func(resourceType, path string) ([]plan.Object, bool)
	// ReferrerByKey answers the address of a resource that Referring and
	// Referrers read by its own key, where its reference picks one of several
	// with each.key or count.index, and that of the resource it was read as;
	// both are empty when none was.
	ReferrerByKey func(resourceType, path string) (from, to string)
	// ReferrerRefers says the configuration of one of those resources gives an
	// attribute a value that only the apply tells.
	ReferrerRefers func(resourceType, path, attribute string) bool
	// OfType answers the plan's resources of a type of the same provider, on
	// the side priced.
	OfType func(resourceType string) []Other
	// RefReferrers answers the resources of the type other whose attribute
	// at otherPath refers to the resource of resourceType that the attribute
	// at path refers to, as Referrers does for this one.
	RefReferrers func(path, resourceType, other, otherPath string) ([]plan.Object, bool)
	// RefReferrerByKey is ReferrerByKey for what RefReferrers answers.
	RefReferrerByKey func(path, resourceType, other, otherPath string) (from, to string)
	// Shared says whether what the resources that refer to this one refer to
	// is each what one of another type refers to, which shared() asks.
	Shared func(from, resourceType, path, through, other, otherPath string) bool
	// ReferrerAddresses answers the addresses of those resources, which
	// referrer() reads.
	ReferrerAddresses func(resourceType, path string) ([]string, bool)
	// readDone, when set, is called where a component reads a part before it.
	readDone func()
	// RefCount counts the plan's resources of a type that the references of
	// the attribute at path name, which ref_count() answers: 0 when the plan
	// does not resolve them.
	RefCount func(path, resourceType string) int
	// ReferencedAll answers those resources, which ref_numbers() reads.
	ReferencedAll func(path, resourceType string) []plan.Object
}

// Value is a usage value: a number or a text, and where it was stated.
type Value struct {
	Number *decimal.Decimal
	Text   string
	From   string
	// Month is the billed month a quantity is of, as 2026-11, empty for a
	// value a person wrote, and Similar how many resources it is the middle
	// of, 0 for the resource's own.
	Month   string
	Similar int
}

// Part is one component, evaluated for one resource.
type Part struct {
	Component string
	// Location is where the part's price is: the resource's region, or the
	// Local Zone its zone names.
	Location             string
	Service, Class, Unit string
	Category             string
	Where, WhereEnds     map[string]string
	WhereStarts          map[string]string
	// WhereEnding and WhereNotEnding are texts an attribute's value must end
	// with, or must not; an empty text asks nothing.
	WhereEnding, WhereNotEnding map[string]string
	// WhereWithout is a text the value where_starts finds must not hold.
	WhereWithout map[string]string
	// VMSystem is the system of the Azure VM the part is the hours of, Linux
	// or Windows, and empty for any other part.
	VMSystem string
	Quantity decimal.Decimal
	// Divided says the quantity is a quotient, rounded, which may be rounded
	// further so that its cost holds no more digits than a row does.
	Divided bool
	// ThousandthBelow is the component's: a price under it is for a thousandth
	// of the unit. Nil asks nothing.
	ThousandthBelow *decimal.Decimal
	// TierMinimum, when set, is where the quantity tier of the part's price
	// starts.
	TierMinimum string
	// TiersUnder are where the component's tiers under this one start, the
	// nearest first. The last tier a price list states goes on without an end,
	// so a part past it pays the price of that one.
	TiersUnder []string
	// Shares, when set, names the component whose tiers the part is in, once
	// for each block, when other resources of the plan fill them too.
	Shares string
	// whole is the part before its quantity was split over the tiers, set
	// when Shares is.
	whole   *whole
	Quality Quality
	// Reasons say why the quality is not complete, each as one clause.
	Reasons []string
	// AssumedImage, when set, is the one of Reasons that says that the machine
	// image was taken to be like another, because the plan did not read it.
	AssumedImage string
	// Sensitive says a value the plan marks sensitive picked the price, so
	// no attribute's value is named.
	Sensitive bool
	// NotSet, when set, is the usage key whose value no one gave: the part
	// has no quantity and is left out of the total.
	NotSet string
	// PickedBy is, of an unsupported part, the usage key that no one gave and
	// that decides its price.
	PickedBy string
	// Unsupported, when set, says why the part cannot be priced.
	Unsupported string
	// Undecided says the reason is a value that only the apply tells, which
	// decides whether the resource has the part.
	Undecided bool
	// Unsold names what the part is, for the sentence that says a
	// location's price list sells none; empty when the mapping names none.
	Unsold string
	// BillIDs are the ids the bill charges the part under, none when the plan
	// does not state them all or no rule tells them.
	BillIDs []string
	// Withheld, when set, says why the part is left out of the total though
	// its price is known.
	Withheld string
	// TakenOut names the attributes the change takes out that the part reads,
	// where the cloud does not say whether their values stay. Reasons have a
	// clause for each.
	TakenOut []string
	// Gone says the resource does not have the part with the defaults of
	// TakenOut in place of the values.
	Gone bool
}

// evaluation is the state of one component's programs for one resource.
type evaluation struct {
	in        Input
	m         *Mapping
	quality   Quality
	reasons   []string
	sensitive bool
	notSet    string
	failed    string
	// factors are the usage keys the quantity only multiplies by, and exact
	// the values with a fraction it read of them. The program reads 1 in
	// the place of each.
	factors map[string]bool
	exact   map[string]decimal.Decimal
	// until is the moment first_lasting read for the key it answered.
	until time.Time
	// done are the resource's parts evaluated before this one, which
	// sku_attr reads.
	done []Part
	// block is the place of the block the part is priced for, which a path
	// writes as [each].
	block int
	// toCome names the values a program read a default for, though the
	// configuration gives each one that only the apply tells. With strict,
	// such a read stops the program, so that it answers only what holds
	// whatever the value turns out to be.
	toCome []string
	strict bool
	// takenOut names the attributes a program read a default for because the
	// change takes them out, where the cloud does not say what they become.
	takenOut []string
	// optional says the programs are of a part not priced, or of blocks that
	// may not be there, whose condition asks known() for the sake of the answer
	// false.
	optional bool
	// assumedImage is a part's AssumedImage.
	assumedImage string
}

// at writes the block's place into a path.
func (e *evaluation) at(path ref.Val) string {
	return strings.ReplaceAll(string(path.(types.String)), eachPlace, "["+strconv.Itoa(e.block)+"]")
}

// out notes that the attribute at path is one the change takes out, when it
// is. It counts for the quality of a priced part alone, in finish.
func (e *evaluation) out(path string, value plan.Value) {
	if value.TakenOut && !slices.Contains(e.takenOut, path) {
		e.takenOut = append(e.takenOut, path)
	}
}

func (e *evaluation) degrade(q Quality, reason string) {
	e.quality = max(e.quality, q)
	if !slices.Contains(e.reasons, reason) {
		e.reasons = append(e.reasons, reason)
	}
}

// has answers whether the resource has a value of its own at the attribute
// name, and notes one the change takes out.
func (e *evaluation) has(name string, asked func(name string) bool) ref.Val {
	if asked(name) {
		return types.True
	}
	if value, err := e.in.After.Get(name); err == nil {
		e.out(name, value)
	}
	return types.False
}

// waits notes a value that only the apply tells, which a program reads a
// default for, and says whether the program stops at it.
func (e *evaluation) waits(value string) bool {
	if !slices.Contains(e.toCome, value) {
		e.toCome = append(e.toCome, value)
	}
	return e.strict
}

// refWaits is waits for an attribute of the resource that the attribute at
// path refers to, when its configuration gives it one the apply tells. The
// condition of a part not priced may ask for a value for its own sake, to
// say that it is not known.
func (e *evaluation) refWaits(path, other, attribute string) bool {
	return !e.optional && e.in.RefRefers != nil && e.in.RefRefers(path, other, attributeOf(attribute)) &&
		e.waits(fmt.Sprintf("%s of the %s that %s refers to", attribute, other, path))
}

// undecided answers why it cannot be told whether the condition of a part
// holds, which it does not with the defaults it read: a value that only the
// apply tells decides it. It is empty when the condition fails whatever that
// value is, as && and || answer without the side that stopped where the
// other side is enough.
func (e *evaluation) undecided(when cel.Program) (string, error) {
	if len(e.toCome) == 0 {
		return "", nil
	}
	again := &evaluation{in: e.in, m: e.m, done: e.done, block: e.block, strict: true, optional: e.optional}
	vars := again.variables()
	if _, _, err := when.Eval(vars); err == nil {
		return "", nil
	}
	if len(again.toCome) == 1 {
		return again.toCome[0] + " decides, and is not known until apply", nil
	}
	return strings.Join(again.toCome, " and ") + " decide, and are not known until apply", nil
}

// errStop ends a program whose part cannot be priced; the evaluation holds
// why. It names a node because CEL writes the node that failed into an error
// that names none, and evaluations at the same time share this one.
var errStop = types.NewErrWithNodeID(-1, "stop")

// helper is a function of the programs, for the part they are evaluated for.
type helper func(e *evaluation, overload string, args ...ref.Val) ref.Val

// variables is what the programs of one part read: the helpers, and the file's
// let names, each read when a program first reaches it and kept for the part's
// other programs.
type variables struct {
	e    *evaluation
	read map[string]ref.Val
}

func (e *evaluation) variables() *variables { return &variables{e: e} }

// Parent implements cel.Activation.
func (v *variables) Parent() cel.Activation { return nil }

// ResolveName implements cel.Activation with the let names.
func (v *variables) ResolveName(name string) (any, bool) {
	if value, ok := v.read[name]; ok {
		return value, true
	}
	program, ok := v.e.m.let[name]
	if !ok {
		return nil, false
	}
	value, _, err := program.Eval(v)
	if err != nil {
		value = types.WrapErr(err)
	}
	if v.read == nil {
		v.read = map[string]ref.Val{}
	}
	v.read[name] = value
	return value, true
}

// ResolveFunction implements cel.FunctionActivation with the helpers. Where the
// plan left out what one reads, the program stops.
func (v *variables) ResolveFunction(name string) (cel.LateBoundFunction, bool) {
	call, ok := helpers()[name]
	if !ok {
		return nil, false
	}
	e := v.e
	if e.in.Missed == nil {
		return func(overload string, args ...ref.Val) ref.Val { return call(e, overload, args...) }, true
	}
	return func(overload string, args ...ref.Val) (out ref.Val) {
		if missed := e.in.Missed(func() { out = call(e, overload, args...) }); missed != "" {
			e.failed = missed
			return errStop
		}
		return out
	}, true
}

var helpers = sync.OnceValue(func() map[string]helper {
	helpers := map[string]helper{
		usageNumber:   (*evaluation).usage,
		usageText:     (*evaluation).usage,
		valuesList:    (*evaluation).values,
		quantitiesSum: (*evaluation).quantities,
		thousandthsNumber: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			return e.attrAs(thousandths, args)
		},
		usualNumber: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			answer := e.attrAs(native, args)
			path := e.at(args[0])
			if value, err := e.get(path); err == nil && value.State == plan.Null {
				e.degrade(DefaultedAttribute, fmt.Sprintf("%s defaulted to %s: %s", path, written(args[1]), args[2].(types.String)))
			}
			return answer
		},
		usageStated: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			key := string(args[0].(types.String))
			e.ask(Ask{Key: key, Stated: true})
			_, stated := e.in.Usage(key)
			return types.Bool(stated)
		},
		regionFunction: func(e *evaluation, _ string, _ ...ref.Val) ref.Val {
			if e.in.NoRegion != "" {
				e.failed = e.in.NoRegion
				return errStop
			}
			if place := e.placeToCome(); place != "" {
				e.degrade(DefaultedAttribute, fmt.Sprintf("%s is not known until apply, so the region defaulted to %s, the provider's", place, e.in.Region))
			}
			return types.String(e.in.Region)
		},
		zoneKnown: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			path := e.at(args[0])
			value, err := e.get(path)
			if err == nil && value.State == plan.Unknown && !e.optional && e.refers(attributeOf(path)) && e.waits(path) {
				return errStop
			}
			e.out(path, value)
			return types.Bool(err == nil && value.State == plan.Known && value.Raw != nil)
		},
		laterPath: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			path := e.at(args[0])
			value, err := e.get(path)
			return types.Bool(err == nil && value.State == plan.Unknown && e.refers(attributeOf(path)))
		},
		localZones: func(e *evaluation, _ string, _ ...ref.Val) ref.Val {
			return types.Bool(e.in.HasLocalZone != nil && e.in.HasLocalZone(e.in.Region))
		},
		zoneLocation: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			if e.in.NoRegion != "" {
				e.failed = e.in.NoRegion
				return errStop
			}
			zone := string(args[0].(types.String))
			if match := localZone.FindStringSubmatch(zone); match != nil && match[1] == e.in.Region {
				return types.String(e.in.Region + "-" + match[2])
			}
			return types.String(e.in.Region)
		},
		ownARNFunction: func(e *evaluation, _ string, _ ...ref.Val) ref.Val {
			value, err := e.in.After.Get("arn")
			text, told := value.Raw.(string)
			if err != nil || !told || value.State != plan.Known {
				return types.String("")
			}
			e.sensitive = e.sensitive || value.Sensitive
			return types.String(text)
		},
		monthHoursFunction: func(e *evaluation, _ string, _ ...ref.Val) ref.Val {
			return types.Int(e.in.MonthHours)
		},
		monthDaysFunction: func(e *evaluation, _ string, _ ...ref.Val) ref.Val {
			return types.Int(e.in.MonthHours / 24)
		},
		rankFunction: func(e *evaluation, _ string, _ ...ref.Val) ref.Val {
			if e.in.RankMissed != "" {
				e.failed = e.in.RankMissed
				return errStop
			}
			return types.Int(max(e.in.Rank, 1))
		},
		firstFunction: func(e *evaluation, _ string, _ ...ref.Val) ref.Val {
			if e.in.RankMissed != "" {
				e.failed = e.in.RankMissed
				return errStop
			}
			return types.String(e.in.First)
		},
		rankAmong: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			if e.in.RankAmong == nil {
				return types.Int(1)
			}
			rank, _ := e.in.RankAmong(string(args[0].(types.String)))
			return types.Int(max(rank, 1))
		},
		firstAmong: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			if e.in.RankAmong == nil {
				return types.String("")
			}
			_, first := e.in.RankAmong(string(args[0].(types.String)))
			return types.String(first)
		},
		referrerAddress: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			if e.in.ReferrerAddresses == nil {
				return types.String("")
			}
			other, path := string(args[0].(types.String)), string(args[1].(types.String))
			found, known := e.in.ReferrerAddresses(other, path)
			if known {
				e.referrerByKey(other, path)
			}
			if !known || len(found) == 0 {
				return types.String("")
			}
			return types.String(slices.Min(found))
		},
		referrerText:      (*evaluation).referrerAttr,
		referrerNumber:    (*evaluation).referrerAttr,
		anyReferrerTrue:   (*evaluation).anyReferrer,
		refReferrersTexts: (*evaluation).refReferrers,
		planValuesList:    (*evaluation).planValues,
		inPlanCount: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			if e.in.OfType == nil {
				return types.Int(0)
			}
			return types.Int(len(e.in.OfType(string(args[0].(types.String)))))
		},
		sharedTrue: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			texts := make([]string, len(args))
			for i, arg := range args {
				texts[i] = string(arg.(types.String))
			}
			return types.Bool(e.in.Shared != nil && e.in.Shared(texts[0], texts[1], texts[2], texts[3], texts[4], texts[5]))
		},
		referrerNumbersList:  (*evaluation).referrerNumbers,
		machineImageFunction: (*evaluation).machineImage,
		placeFunction: func(e *evaluation, _ string, _ ...ref.Val) ref.Val {
			return types.Int(e.block)
		},
		atFunction: func(e *evaluation, _ string, _ ...ref.Val) ref.Val {
			return types.Timestamp{Time: e.in.At}
		},
		monthHoursFrom: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			return types.Int(MonthHoursFrom(e.in.At, args[0].(types.Timestamp).Time))
		},
		tableOf: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			return e.m.tables[string(args[0].(types.String))]
		},
		firstLastingOf: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			key, until := firstLasting(e.m.Tables[string(args[0].(types.String))], string(args[1].(types.String)), int(args[2].(types.Int)), e.in.At)
			e.until = until
			return types.String(key)
		},
		zonesCount: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			if e.in.Subnets == nil {
				return types.Int(0)
			}
			zones, known := e.in.Subnets(listTexts(args[0])...)
			if !known {
				return types.Int(0)
			}
			if paths := listTexts(args[0]); e.in.NamesMore != nil && e.in.NamesMore(paths...) {
				e.degrade(DefaultedAttribute, fmt.Sprintf("%s counts the subnets the plan tells, and each.value may name more", strings.Join(paths, " and ")))
			}
			if e.in.MayTakeFewer != nil {
				if path, subnets := e.in.MayTakeFewer(listTexts(args[0])...); subnets != "" {
					e.degrade(DefaultedAttribute, fmt.Sprintf("%s counts every subnet of %s, and the plan does not tell whether it takes fewer", path, subnets))
				}
			}
			return types.Int(len(slices.Compact(slices.Sorted(slices.Values(zones)))))
		},
		refText:   (*evaluation).refAttr,
		refNumber: (*evaluation).refAttr,
		refBool:   (*evaluation).refAttr,
		refList:   (*evaluation).refAttr,
		refCountNumber: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			if e.in.RefCount == nil {
				return types.Int(0)
			}
			return types.Int(e.in.RefCount(string(args[0].(types.String)), string(args[1].(types.String))))
		},
		refNumbersList: (*evaluation).refNumbers,
		configuredSet: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			return e.has(string(args[0].(types.String)), func(name string) bool {
				return e.in.Configured != nil && e.in.Configured(name)
			})
		},
		standsKept: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			names, err := args[0].ConvertToNative(reflect.TypeFor[[]string]())
			if err != nil {
				return types.WrapErr(err)
			}
			asked := names.([]string)
			return e.has(asked[0], func(name string) bool {
				if e.in.Stands == nil || !e.in.Stands(name, asked[1:]...) {
					return false
				}
				if e.in.HandsOnNothing == nil || !e.in.HandsOnNothing(name) {
					return true
				}
				e.degrade(DefaultedAttribute, name+" is taken to be unset, as the plan shows nothing it waits for")
				return false
			})
		},
		unlinkedFrom: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			return types.Bool(e.in.Unlinked != nil && e.in.Unlinked(string(args[0].(types.String)), string(args[1].(types.String))))
		},
		refMovesTo: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			return types.Bool(e.in.ReferencedMoves != nil && e.in.ReferencedMoves(string(args[0].(types.String)), string(args[1].(types.String)), string(args[2].(types.String))))
		},
		namedInOne: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			return types.Bool(e.in.NamedIn != nil && e.in.NamedIn(string(args[0].(types.String)), string(args[1].(types.String))))
		},
		referredByCount: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			other, path := string(args[0].(types.String)), string(args[1].(types.String))
			var why string
			count, known := 0, false
			if e.in.Referring == nil {
				why = fmt.Sprintf("the plan does not tell which resources of %s refer to it through %s", other, path)
			} else if count, known = e.in.Referring(other, path); !known {
				why = fmt.Sprintf("the plan does not tell whether each %s refers to it through %s", other, path)
			}
			switch {
			case why == "":
				e.referrerByKey(other, path)
				return types.Int(count)
			case len(args) == 3:
				// The default stands in for the count, as a scale set's own
				// count does for an autoscale setting the plan does not tie
				// to it.
				e.degrade(DefaultedAttribute, fmt.Sprintf("%s, so the count defaulted to %s", why, written(args[2])))
				return args[2]
			}
			e.failed = why
			return errStop
		},
		refStateText: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			other, attribute := string(args[1].(types.String)), e.at(args[2])
			path := e.refersTo(e.at(args[0]), other)
			object, ok := e.referenced(path, other)
			if !ok {
				return types.String("unresolved")
			}
			value, err := object.Get(attribute)
			switch {
			case err == nil && value.State == plan.Known && value.Raw != nil:
				return types.String("known")
			case err == nil && value.State == plan.Unknown && e.refWaits(path, other, attribute):
				return errStop
			case err == nil && value.State == plan.Unknown && strings.ContainsAny(attribute, ".["):
				// A configuration states no nested attribute apart from its
				// block, so one not known until apply is unknown.
				return types.String("unknown")
			case err == nil && value.State == plan.Unknown && e.in.RefConfigured != nil && e.in.RefConfigured(path, other, attribute):
				return types.String("unknown")
			case err == nil:
				e.out(fmt.Sprintf("%s of the %s that %s refers to", attribute, other, path), value)
			}
			return types.String("unset")
		},
		refLaterPath: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			other, attribute := string(args[1].(types.String)), e.at(args[2])
			path := e.refersTo(e.at(args[0]), other)
			object, ok := e.referenced(path, other)
			if !ok {
				return types.False
			}
			value, err := object.Get(attribute)
			return types.Bool(err == nil && value.State == plan.Unknown && e.in.RefRefers != nil && e.in.RefRefers(path, other, attributeOf(attribute)))
		},
		skuNumber: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			return e.skuAttr(string(args[0].(types.String)), string(args[1].(types.String)))
		},
		subnetsKnown: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			_, ok := e.subnetZone(args[0])
			return types.Bool(ok)
		},
		subnetsZone: func(e *evaluation, _ string, args ...ref.Val) ref.Val {
			if zone, ok := e.subnetZone(args[0]); ok {
				return types.String(zone)
			}
			if len(args) == 1 {
				e.failed = "the plan does not tell the zone of the subnets, and the mapping gives no default"
				return errStop
			}
			e.degrade(DefaultedAttribute, fmt.Sprintf("the zone of the subnets defaulted to %s", written(args[1])))
			return args[1]
		},
	}
	for _, f := range attrKinds {
		helpers[f.function] = (*evaluation).attr
	}
	return helpers
})

// get reads an attribute of the resource. One not known until apply that
// the mapping inherits is read from the resource the reference names, when
// the plan resolves it to one that knows the value: the plan does not state
// it, so the quality is defaulted_attribute, and the reason says where the
// value came from.
func (e *evaluation) get(path string) (plan.Value, error) {
	value, err := e.in.After.Get(path)
	if err != nil || value.State != plan.Unknown || e.in.Referenced == nil {
		return value, err
	}
	top, _, _ := strings.Cut(path, ".")
	inherit, ok := e.m.Inherits[top]
	if !ok {
		return value, nil
	}
	if object, resolved := e.in.Referenced(inherit.From, inherit.Type); resolved {
		if from, err := object.Get(path); err == nil && from.State == plan.Known && from.Raw != nil {
			e.degrade(DefaultedAttribute, fmt.Sprintf("%s taken from the resource %s refers to", path, inherit.From))
			return from, nil
		}
	}
	return value, nil
}

// placeToCome names the attribute that states where the resource is, when the
// configuration sets it to a value the plan does not know: the region is then
// the provider's, which may not be the resource's. A place the configuration
// leaves out is the provider's own.
func (e *evaluation) placeToCome() string {
	for _, name := range []string{"region", "zone", "location"} {
		value, err := e.in.After.Get(name)
		switch {
		case err != nil:
		case value.State == plan.Known && value.Raw != nil:
			return ""
		case value.State == plan.Unknown && e.refers(name):
			return name
		}
	}
	return ""
}

// attr answers an attribute of the plan, or its default when the plan does
// not know it, which lowers the quality to defaulted_attribute. An attribute
// the plan does not know, or does not set, with no default leaves the part
// unpriced, and the reason names it.
// values lists what each block of a list holds at a path, in the plan's
// order, and leaves out the blocks that do not set it. A block or a value
// the plan does not know fails the part, as the list would be short of it.
func (e *evaluation) values(_ string, args ...ref.Val) ref.Val {
	var list []ref.Val
	var walk func(at, rest string) bool
	walk = func(at, rest string) bool {
		block, after, inList := strings.Cut(rest, "[].")
		value, err := e.get(at + block)
		switch {
		case err != nil:
			e.failed = err.Error()
			return false
		case value.State == plan.Unknown:
			e.failed = at + block + " is not known until apply, and the mapping gives no default"
			return false
		case value.State != plan.Known:
			return true
		}
		e.sensitive = e.sensitive || value.Sensitive
		if !inList {
			list = append(list, native(value.Raw))
			return true
		}
		blocks, _ := value.Raw.([]any)
		for n := range blocks {
			if !walk(fmt.Sprintf("%s%s[%d].", at, block, n), after) {
				return false
			}
		}
		return true
	}
	if !walk("", string(args[0].(types.String))) {
		return errStop
	}
	return types.NewRefValList(types.DefaultTypeAdapter, list)
}

// quantities adds up the quantities the blocks of a list hold at a path, an
// attribute or a key of a map. A block without one, or whose map the
// provider fills in, counts at the default. A list the plan does not know
// fails the part, and so does a value it does not know that the
// configuration gives.
func (e *evaluation) quantities(_ string, args ...ref.Val) ref.Val {
	path, fallback, unit := string(args[0].(types.String)), string(args[1].(types.String)), string(args[2].(types.String))
	list, inner, _ := strings.Cut(path, "[].")
	blocks, err := e.get(list)
	if err != nil {
		e.failed = err.Error()
		return errStop
	}
	if blocks.State == plan.Unknown {
		e.failed = list + " is not known until apply, and the mapping gives no default"
		return errStop
	}
	e.sensitive = e.sensitive || blocks.Sensitive
	all, _ := blocks.Raw.([]any)
	texts := make([]string, len(all))
	for n := range all {
		at := fmt.Sprintf("%s[%d].%s", list, n, inner)
		value, err := e.get(at)
		if err != nil {
			e.failed = err.Error()
			return errStop
		}
		texts[n] = fallback
		if value.State == plan.Known {
			texts[n] = fmt.Sprint(value.Raw)
			continue
		}
		// Terraform marks a map the provider fills in and one with a value
		// not known yet alike: the configuration tells them apart.
		if in, _, _ := cutLast(at, "."); value.State == plan.Unknown && (e.refers(in) || e.refers(at)) {
			e.failed = at + " is not known until apply, and the mapping gives no default"
			return errStop
		}
	}
	sum, err := addQuantities(texts, unit)
	if err != nil {
		e.failed = err.Error()
		return errStop
	}
	return types.Int(sum)
}

// refers says whether the configuration gives the attribute at path a value
// that refers to something else.
func (e *evaluation) refers(path string) bool {
	return e.in.Refers != nil && e.in.Refers(path)
}

// attributeOf is the attribute of a path that may end in a key of a map.
func attributeOf(path string) string {
	attribute, _, _ := strings.Cut(path, `["`)
	return attribute
}

// cutLast cuts a text around the last separator in it.
func cutLast(text, separator string) (before, after string, found bool) {
	at := strings.LastIndex(text, separator)
	if at < 0 {
		return text, "", false
	}
	return text[:at], text[at+len(separator):], true
}

func (e *evaluation) attr(_ string, args ...ref.Val) ref.Val {
	return e.attrAs(native, args)
}

// attrAs answers an attribute as attr does, with its value read by as.
func (e *evaluation) attrAs(as func(any) ref.Val, args []ref.Val) ref.Val {
	path := e.at(args[0])
	value, err := e.get(path)
	if err != nil {
		e.failed = err.Error()
		return errStop
	}
	e.sensitive = e.sensitive || value.Sensitive
	e.out(path, value)
	switch {
	case value.State == plan.Known && strings.HasSuffix(path, `"]`):
		return types.String(fmt.Sprint(value.Raw))
	case value.State == plan.Known:
		return as(value.Raw)
	case len(args) == 1 && value.State == plan.Unknown:
		e.failed = path + " is not known until apply, and the mapping gives no default"
		return errStop
	case len(args) == 1:
		e.failed = path + " is not set in the plan, and the mapping gives no default"
		return errStop
	case value.State == plan.Unknown && e.refers(attributeOf(path)) && e.waits(path):
		return errStop
	case value.State == plan.Unknown && len(args) == 3:
		e.degrade(DefaultedAttribute, fmt.Sprintf("%s defaulted to %s: %s", path, written(args[1]), args[2].(types.String)))
	case value.State == plan.Unknown:
		e.degrade(DefaultedAttribute, fmt.Sprintf("%s defaulted to %s", path, written(args[1])))
	}
	return args[1]
}

// refersTo answers which of the paths of a reference to read: the first the
// plan resolves to a resource of the type, one in an attribute the
// configuration sets before any other, else the first the configuration
// gives a reference, else the first in an attribute it sets, else the first
// of them, so that a reason names the attribute that is in the way. A group
// that moves from a launch template to a mixed policy states the template it
// leaves too.
func (e *evaluation) refersTo(paths, other string) string {
	choices := strings.Split(paths, alternative)
	if len(choices) == 1 {
		return paths
	}
	resolved := func(path string) bool {
		if e.in.Referenced == nil {
			return false
		}
		_, ok := e.in.Referenced(path, other)
		// One of a version that the plan does not state is resolved too.
		return ok || e.in.NotStated != nil && e.in.NotStated(path, other) != ""
	}
	set := func(path string) bool {
		name, _, _ := strings.Cut(path, "[")
		return e.in.Configured != nil && e.in.Configured(name)
	}
	both := func(path string) bool { return set(path) && resolved(path) }
	for _, chosen := range []func(string) bool{both, resolved, e.refers, set} {
		if n := slices.IndexFunc(choices, chosen); n >= 0 {
			return choices[n]
		}
	}
	return choices[0]
}

// referenced answers the resource a path refers to. One read by the
// resource's own key lowers the quality, and the reason names it.
func (e *evaluation) referenced(path, other string) (plan.Object, bool) {
	if e.in.Referenced == nil {
		return plan.Object{}, false
	}
	object, ok := e.in.Referenced(path, other)
	if ok {
		e.readByKey(path, other)
		if e.in.ReadByModule != nil {
			if address := e.in.ReadByModule(path, other); address != "" {
				e.degrade(DefaultedAttribute, fmt.Sprintf("the plan does not tell the %s that %s refers to, so it is read as %s, the only one its module makes", other, path, address))
			}
		}
	}
	return object, ok
}

// readByKey lowers the quality, and names the resource in the reason, when
// the resource a path refers to was read by the resource's own key.
func (e *evaluation) readByKey(path, other string) {
	if e.in.ReadByKey == nil {
		return
	}
	if address := e.in.ReadByKey(path, other); address != "" {
		e.degrade(DefaultedAttribute, fmt.Sprintf("%s is read as %s, which has the same key", path, address))
	}
}

// referrerByKey does the same when what refers to the resource was read by
// the key of the one that refers.
func (e *evaluation) referrerByKey(other, path string) {
	if e.in.ReferrerByKey != nil {
		from, to := e.in.ReferrerByKey(other, path)
		e.pairedByKey(path, from, to)
	}
}

// pairedByKey gives the reason for a reference at path of the resource at
// from that was read as the resource at to, and none when from is empty.
func (e *evaluation) pairedByKey(path, from, to string) {
	if from != "" {
		e.degrade(DefaultedAttribute, fmt.Sprintf("%s of %s is read as %s, which has the same key", path, from, to))
	}
}

// refAttr answers an attribute of the resource a path refers to. A
// reference the plan does not resolve to one resource of the type, or an
// attribute that resource does not know, gives the default, at
// defaulted_attribute, and with no default leaves the part unpriced: never a
// guess.
func (e *evaluation) refAttr(function string, args ...ref.Val) ref.Val {
	other, attribute := string(args[1].(types.String)), e.at(args[2])
	path := e.refersTo(e.at(args[0]), other)
	var why string
	if object, ok := e.referenced(path, other); !ok {
		why = fmt.Sprintf("the plan does not tell the %s that %s refers to", other, path)
		if e.in.NotStated != nil {
			why = cmp.Or(e.in.NotStated(path, other), why)
		}
	} else {
		value, err := object.Get(attribute)
		e.out(fmt.Sprintf("%s of the %s that %s refers to", attribute, other, path), value)
		switch {
		case err != nil:
			e.failed = err.Error()
			return errStop
		case value.State == plan.Known && value.Raw != nil:
			e.sensitive = e.sensitive || value.Sensitive
			got, kind := native(value.Raw), refKind(function)
			if types.IsError(got) {
				e.failed = fmt.Sprintf("%s of the %s that %s refers to: %v", attribute, other, path, got)
				return errStop
			}
			if _, isList := got.(traits.Lister); got.Type() == kind.is || kind.is == types.ListType && isList {
				return got
			}
			e.failed = fmt.Sprintf("%s of the %s that %s refers to is not %s", attribute, other, path, kind.name)
			return errStop
		case value.State == plan.Unknown:
			why = fmt.Sprintf("%s of the %s that %s refers to is not known until apply", attribute, other, path)
			if len(args) == 4 && e.refWaits(path, other, attribute) {
				return errStop
			}
		default:
			why = fmt.Sprintf("%s of the %s that %s refers to is not set", attribute, other, path)
		}
	}
	if len(args) == 3 {
		e.failed = why + ", and the mapping gives no default"
		return errStop
	}
	e.degrade(DefaultedAttribute, fmt.Sprintf("%s, so %s defaulted to %s", why, attribute, written(args[3])))
	return args[3]
}

// refNumbers answers a number of each resource of a type that the references
// at a path name. One that is not known leaves the part unpriced.
func (e *evaluation) refNumbers(_ string, args ...ref.Val) ref.Val {
	path, other, attribute := string(args[0].(types.String)), string(args[1].(types.String)), string(args[2].(types.String))
	numbers := []ref.Val{}
	if e.in.ReferencedAll == nil {
		return types.NewRefValList(types.DefaultTypeAdapter, numbers)
	}
	for _, object := range e.in.ReferencedAll(path, other) {
		value, err := object.Get(attribute)
		e.out(fmt.Sprintf("%s of one %s that %s refers to", attribute, other, path), value)
		if err != nil {
			e.failed = err.Error()
			return errStop
		}
		if value.State != plan.Known || value.Raw == nil {
			state := "is not set"
			if value.State == plan.Unknown {
				state = "is not known until apply"
			}
			e.failed = fmt.Sprintf("%s of one %s that %s refers to %s, and the mapping gives no default", attribute, other, path, state)
			return errStop
		}
		e.sensitive = e.sensitive || value.Sensitive
		number := native(value.Raw)
		if number.Type() != types.IntType {
			e.failed = fmt.Sprintf("%s of one %s that %s refers to is not a whole number", attribute, other, path)
			return errStop
		}
		numbers = append(numbers, number)
	}
	return types.NewRefValList(types.DefaultTypeAdapter, numbers)
}

// refKinds are the kinds ref_attr reads, by the function the macro turns it
// into: the CEL type of the value and its name in a reason.
var refKinds = map[string]struct {
	is   ref.Type
	name string
}{
	refText:   {types.StringType, "a text"},
	refNumber: {types.IntType, "a whole number"},
	refBool:   {types.BoolType, "true or false"},
	refList:   {types.ListType, "a list"},
}

// refKind is the kind of the ref_attr function an overload of it names.
func refKind(overload string) struct {
	is   ref.Type
	name string
} {
	for _, function := range []string{refNumber, refBool, refList} {
		if strings.HasPrefix(overload, function) {
			return refKinds[function]
		}
	}
	return refKinds[refText]
}

// referrerAttr answers an attribute of the one resource of a type whose
// attribute at path refers to this one, on the side priced. No such
// resource, several, a reference the plan does not resolve, or an attribute
// the resource does not know, gives the default at defaulted_attribute, and
// the reason says which.
func (e *evaluation) referrerAttr(_ string, args ...ref.Val) ref.Val {
	other, path, attribute := string(args[0].(types.String)), string(args[1].(types.String)), string(args[2].(types.String))
	var why string
	if e.in.Referrers == nil {
		why = fmt.Sprintf("the plan does not tell which %s refers to it through %s", other, path)
	} else if found, known := e.in.Referrers(other, path); !known {
		why = fmt.Sprintf("the plan does not tell whether each %s refers to it through %s", other, path)
	} else if e.referrerByKey(other, path); len(found) != 1 {
		why = fmt.Sprintf("%d resources of %s refer to it through %s", len(found), other, path)
	} else {
		value, err := found[0].Get(attribute)
		e.out(fmt.Sprintf("%s of the %s that refers to it", attribute, other), value)
		switch {
		case err != nil:
			e.failed = err.Error()
			return errStop
		case value.State == plan.Known && value.Raw != nil:
			e.sensitive = e.sensitive || value.Sensitive
			got := native(value.Raw)
			if got.Type() == args[3].Type() {
				return got
			}
			e.failed = fmt.Sprintf("%s of the %s that refers to it is not a %s", attribute, other, map[bool]string{true: "text", false: "whole number"}[args[3].Type() == types.StringType])
			return errStop
		case value.State == plan.Unknown:
			why = fmt.Sprintf("%s of the %s that refers to it is not known until apply", attribute, other)
		default:
			why = fmt.Sprintf("%s of the %s that refers to it is not set", attribute, other)
		}
	}
	e.degrade(DefaultedAttribute, fmt.Sprintf("%s, so %s defaulted to %s", why, attribute, written(args[3])))
	return args[3]
}

// anyReferrer says whether a resource of a type whose attribute at path
// refers to this one, on the side priced, holds true at an attribute. When
// none is known to and one may, the part is not priced, and the reason says
// what the plan does not tell.
func (e *evaluation) anyReferrer(_ string, args ...ref.Val) ref.Val {
	other, path, attribute := string(args[0].(types.String)), string(args[1].(types.String)), string(args[2].(types.String))
	var found []plan.Object
	known := false
	if e.in.Referrers != nil {
		found, known = e.in.Referrers(other, path)
	}
	if !known {
		e.failed = fmt.Sprintf("the plan does not tell whether each %s refers to it through %s", other, path)
		return errStop
	}
	e.referrerByKey(other, path)
	later := false
	for _, object := range found {
		value, err := object.Get(attribute)
		if err != nil {
			e.failed = err.Error()
			return errStop
		}
		if value.State == plan.Known && value.Raw == true {
			e.sensitive = e.sensitive || value.Sensitive
			return types.True
		}
		e.out(fmt.Sprintf("%s of one %s that refers to it", attribute, other), value)
		later = later || value.State == plan.Unknown
	}
	if later {
		e.failed = fmt.Sprintf("%s of one %s that refers to it is not known until apply", attribute, other)
		return errStop
	}
	return types.False
}

// referrerNumbers answers the number an attribute states in each resource of a
// type whose attribute at path refers to this one, on the side priced. What
// the plan does not tell of them lowers the part's quality, with the reason,
// and leaves the numbers it does. A number that the provider fills in is none.
func (e *evaluation) referrerNumbers(_ string, args ...ref.Val) ref.Val {
	other, path, attribute := string(args[0].(types.String)), string(args[1].(types.String)), string(args[2].(types.String))
	numbers := []ref.Val{}
	var found []plan.Object
	known := false
	if e.in.Referrers != nil {
		found, known = e.in.Referrers(other, path)
	}
	if !known {
		e.degrade(DefaultedAttribute, fmt.Sprintf("the plan does not tell whether each %s refers to it through %s, so its %s is not counted", other, path, attribute))
		return types.NewRefValList(types.DefaultTypeAdapter, numbers)
	}
	e.referrerByKey(other, path)
	for _, object := range found {
		value, err := object.Get(attribute)
		if err != nil {
			e.failed = err.Error()
			return errStop
		}
		e.out(fmt.Sprintf("%s of one %s that refers to it", attribute, other), value)
		if value.State != plan.Known || value.Raw == nil {
			continue
		}
		e.sensitive = e.sensitive || value.Sensitive
		number, ok := native(value.Raw).(types.Int)
		if !ok {
			e.failed = fmt.Sprintf("%s of one %s that refers to it is not a whole number", attribute, other)
			return errStop
		}
		numbers = append(numbers, number)
	}
	if e.in.ReferrerRefers != nil && e.in.ReferrerRefers(other, path, attribute) {
		e.degrade(DefaultedAttribute, fmt.Sprintf("%s of one %s that refers to it is not known until apply, so it is not counted", attribute, other))
	}
	return types.NewRefValList(types.DefaultTypeAdapter, numbers)
}

// refReferrers answers the texts an attribute holds in each resource of a
// type that refers to the resource that path refers to, on the side priced:
// the classes of the instances of the cluster a proxy serves. When the plan
// does not tell one of the references or of the texts, the part is not
// priced, and the reason says which.
func (e *evaluation) refReferrers(_ string, args ...ref.Val) ref.Val {
	path, resourceType, other, otherPath, attribute := string(args[0].(types.String)), string(args[1].(types.String)), string(args[2].(types.String)), string(args[3].(types.String)), string(args[4].(types.String))
	var found []plan.Object
	known := false
	if e.in.RefReferrers != nil {
		found, known = e.in.RefReferrers(path, resourceType, other, otherPath)
	}
	if !known {
		e.failed = fmt.Sprintf("the plan does not tell each %s that refers through %s to the %s of %s", other, otherPath, resourceType, path)
		return errStop
	}
	e.readByKey(path, resourceType)
	if e.in.RefReferrerByKey != nil {
		from, to := e.in.RefReferrerByKey(path, resourceType, other, otherPath)
		e.pairedByKey(otherPath, from, to)
	}
	texts := make([]string, len(found))
	for i, object := range found {
		value, err := object.Get(attribute)
		if err != nil {
			e.failed = err.Error()
			return errStop
		}
		text, ok := value.Raw.(string)
		if value.State != plan.Null && (value.State != plan.Known || !ok) {
			e.failed = fmt.Sprintf("%s of one %s that refers to the %s of %s is not known until apply", attribute, other, resourceType, path)
			return errStop
		}
		e.sensitive = e.sensitive || value.Sensitive
		texts[i] = text
	}
	return types.NewStringList(types.DefaultTypeAdapter, texts)
}

// planValues answers what an attribute states in each of the plan's resources
// of a type that states the texts at their paths. A resource with a path the
// plan does not know until apply is left out, and lowers the part's quality,
// because it may be one of them. One that leaves a path out states no text there.
func (e *evaluation) planValues(_ string, args ...ref.Val) ref.Val {
	other, attribute := string(args[0].(types.String)), string(args[1].(types.String))
	texts := map[string]string{}
	for it := args[2].(traits.Mapper).Iterator(); it.HasNext() == types.True; {
		key := it.Next()
		texts[string(key.(types.String))] = string(args[2].(traits.Mapper).Get(key).(types.String))
	}
	list := []ref.Val{}
	if e.in.OfType == nil {
		return types.NewRefValList(types.DefaultTypeAdapter, list)
	}
	paths := slices.Sorted(maps.Keys(texts))
next:
	for _, of := range e.in.OfType(other) {
		// A value the provider picks, which the configuration leaves out, is
		// not one the plan withholds.
		withheld := func(path string, value plan.Value) bool {
			name, _, _ := strings.Cut(path, "[")
			return value.State == plan.Unknown && of.Configured(name)
		}
		later := ""
		for _, path := range paths {
			value, err := of.Object.Get(path)
			if err != nil {
				e.failed = err.Error()
				return errStop
			}
			if withheld(path, value) {
				later = path
				continue
			}
			text, _ := value.Raw.(string)
			if holds, ok := value.Raw.(bool); ok {
				text = strconv.FormatBool(holds)
			}
			if !strings.EqualFold(text, texts[path]) {
				continue next
			}
			e.sensitive = e.sensitive || value.Sensitive
		}
		value, err := of.Object.Get(attribute)
		if err != nil {
			e.failed = err.Error()
			return errStop
		}
		if later == "" && withheld(attribute, value) {
			later = attribute
		}
		if later != "" {
			e.degrade(DefaultedAttribute, fmt.Sprintf("%s of one %s is not known until apply, so it is not counted", later, other))
			continue
		}
		if value.State == plan.Known {
			e.sensitive = e.sensitive || value.Sensitive
			list = append(list, native(value.Raw))
		}
	}
	return types.NewRefValList(types.DefaultTypeAdapter, list)
}

// machineImage answers a machine image that the plan read, or an empty map. One
// taken for granted lowers the part's quality.
func (e *evaluation) machineImage(_ string, args ...ref.Val) ref.Val {
	held := map[string]any{}
	if e.in.MachineImage != nil {
		if image, ok := e.in.MachineImage(string(args[0].(types.String))); ok {
			if image.Assumed != "" {
				e.degrade(DefaultedAttribute, image.Assumed)
				e.assumedImage = image.Assumed
			}
			volumes := make([]any, len(image.Volumes))
			for i, v := range image.Volumes {
				volumes[i] = map[string]any{"device": v.Device, "type": v.Type, "gb": v.Size, "iops": v.IOPS, "throughput": v.Throughput}
			}
			held = map[string]any{
				"operation": image.Operation, "sold": image.Sold,
				"root_device": image.RootDevice, "root_type": image.RootType, "root_gb": image.RootSize,
				"root_iops": image.RootIOPS, "root_throughput": image.RootThroughput,
				"volumes": volumes,
			}
		}
	}
	return types.NewStringInterfaceMap(types.DefaultTypeAdapter, held)
}

// skuAttr answers a whole number a column of the price an earlier part
// picked states, as the vCPUs of an instance class. A part that is not
// priced, or a column that states no whole number, leaves this part
// unpriced, and the reason names it.
func (e *evaluation) skuAttr(component, column string) ref.Val {
	if e.in.readDone != nil {
		e.in.readDone()
	}
	i := slices.IndexFunc(e.done, func(p Part) bool { return p.Component == component })
	switch {
	case i < 0:
		e.failed = fmt.Sprintf("it reads the %s of the price of %s, which this resource does not have", column, component)
		return errStop
	case e.done[i].Unsupported != "" || e.done[i].NotSet != "":
		e.failed = fmt.Sprintf("it reads the %s of the price of %s, which is not priced", column, component)
		return errStop
	case e.in.SkuAttr == nil:
		// A reading of what prices a plan needs looks up no price.
		return types.Int(1)
	}
	text, err := e.in.SkuAttr(e.done[i], column)
	if err != nil {
		e.failed = fmt.Sprintf("it reads the %s of the price of %s: %v", column, component, err)
		return errStop
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n < 0 {
		e.failed = fmt.Sprintf("the price of %s states %s %q, which is not a whole number", component, column, text)
		return errStop
	}
	return types.Int(n)
}

// subnetZone answers one zone of the subnets the paths name, when the plan
// tells each and they are all in one Local Zone or all in zones of the
// region: subnets in a Local Zone and in the region at once are not told.
func (e *evaluation) subnetZone(paths ref.Val) (string, bool) {
	if e.in.Subnets == nil {
		return "", false
	}
	zones, known := e.in.Subnets(listTexts(paths)...)
	if !known || len(zones) == 0 {
		return "", false
	}
	group := func(zone string) string {
		if match := localZone.FindStringSubmatch(zone); match != nil {
			return match[1] + "-" + match[2]
		}
		return ""
	}
	first := group(zones[0])
	for _, zone := range zones[1:] {
		if group(zone) != first {
			return "", false
		}
	}
	return zones[0], true
}

// listTexts answers the texts of a CEL list of texts.
func listTexts(v ref.Val) []string {
	native, err := v.ConvertToNative(reflect.TypeFor[[]string]())
	if err != nil {
		return nil
	}
	return native.([]string)
}

// localZone matches an Availability Zone of a Local Zone, as
// eu-central-1-ist-1a, whose prices AWS states as a location of their own.
var localZone = regexp.MustCompile(`^([a-z]+-[a-z]+-[0-9]+)-([a-z]+-[0-9]+)[a-z]$`)

// numbers answers the words of a text, split at a separator, that are whole
// numbers of at most 18 digits, in order.
func numbers(text, separator ref.Val) ref.Val {
	var found []int64
	for _, word := range strings.Split(string(text.(types.String)), string(separator.(types.String))) {
		if word == "" || len(word) > 18 || strings.Trim(word, "0123456789") != "" {
			continue
		}
		n, err := strconv.ParseInt(word, 10, 64)
		if err != nil {
			continue
		}
		found = append(found, n)
	}
	return types.DefaultTypeAdapter.NativeToValue(found)
}

// containerQuantity is a Kubernetes quantity as a container's limits write
// it.
var containerQuantity = regexp.MustCompile(`^([0-9]{1,12}(?:\.[0-9]{1,9})?)(m|k|M|G|T|Ki|Mi|Gi|Ti)?$`)

// quantityUnits are the units of a quantity, each as a fraction of one.
var quantityUnits = map[string]*big.Rat{
	"": big.NewRat(1, 1), "m": big.NewRat(1, 1000),
	"k": big.NewRat(1e3, 1), "M": big.NewRat(1e6, 1), "G": big.NewRat(1e9, 1), "T": big.NewRat(1e12, 1),
	"Ki": big.NewRat(1<<10, 1), "Mi": big.NewRat(1<<20, 1), "Gi": big.NewRat(1<<30, 1), "Ti": big.NewRat(1<<40, 1),
}

// addQuantities adds up Kubernetes quantities in whole units, a part of one
// counted as one. A text that is none is an error, so nothing is priced on
// it.
func addQuantities(texts []string, unit string) (int64, error) {
	sum := new(big.Rat)
	for _, text := range texts {
		parts := containerQuantity.FindStringSubmatch(text)
		if parts == nil {
			return 0, fmt.Errorf("%q is not a quantity such as 500m or 512Mi", text)
		}
		n, _ := new(big.Rat).SetString(parts[1])
		sum.Add(sum, n.Mul(n, quantityUnits[parts[2]]))
	}
	sum.Quo(sum, quantityUnits[unit])
	whole, rest := new(big.Int).QuoRem(sum.Num(), sum.Denom(), new(big.Int))
	if rest.Sign() > 0 {
		whole.Add(whole, big.NewInt(1))
	}
	if !whole.IsInt64() {
		return 0, errors.New("the quantities add up to more than the estimate counts")
	}
	return whole.Int64(), nil
}

// sum answers sum(list). It refuses a value that is not a whole number, and
// a sum past what one holds, as CEL's own addition does.
func sum(list ref.Val) ref.Val {
	total := ref.Val(types.Int(0))
	for it := list.(traits.Lister).Iterator(); it.HasNext() == types.True; {
		n, ok := it.Next().(types.Int)
		if !ok {
			return types.NewErr("sum reads whole numbers alone")
		}
		if total = n.Add(total); types.IsError(total) {
			return total
		}
	}
	return total
}

// MonthHoursFrom is the hours of the UTC month at holds that fall at or
// after from, a partial hour counted whole.
func MonthHoursFrom(at, from time.Time) int {
	at = at.UTC()
	start := time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	switch {
	case !from.After(start):
		return int(end.Sub(start) / time.Hour)
	case !from.Before(end):
		return 0
	}
	left := end.Sub(from)
	return int((left + time.Hour - 1) / time.Hour)
}

// LocalZone answers the location of a zone of a Local Zone, as
// eu-central-1-ist-1 of eu-central-1-ist-1a, and the region it belongs to.
func LocalZone(zone string) (location, region string, ok bool) {
	match := localZone.FindStringSubmatch(zone)
	if match == nil {
		return "", "", false
	}
	return match[1] + "-" + match[2], match[1], true
}

// usage answers a usage key's value, or the mapping's fallback, either of
// which lowers the quality to assumed_usage. A key with neither leaves the
// part's quantity unknown.
func (e *evaluation) usage(_ string, args ...ref.Val) ref.Val {
	key := string(args[0].(types.String))
	ask := Ask{Key: key, Needed: len(args) == 1}
	if len(args) > 1 && !e.sensitive {
		ask.Default = written(args[1])
		ask.Stated = ask.Default == ""
	}
	if len(args) == 3 {
		ask.Reason = string(args[2].(types.String))
	}
	e.ask(ask)
	if value, ok := e.in.Usage(key); ok {
		if reason := e.m.Usage[key].refuses(key, value); reason != "" {
			e.failed = reason
			return errStop
		}
		e.degrade(AssumedUsage, fmt.Sprintf("%s is %s, %s", key, statedValue(value), value.source()))
		if value.Number != nil {
			if n, whole := wholeNumber(*value.Number); whole {
				return n
			}
			if e.factors[key] {
				if e.exact == nil {
					e.exact = map[string]decimal.Decimal{}
				}
				e.exact[key] = *value.Number
				return types.Int(1)
			}
			e.failed = fmt.Sprintf("the usage file's %s states %s as %s, and the mapping counts it in whole %s", value.From, key, value.Number, e.m.Usage[key].Unit)
			return errStop
		}
		return types.String(value.Text)
	}
	switch len(args) {
	case 1:
		e.notSet = key
		return errStop
	case 3:
		fallback := args[1]
		if text, is := fallback.(types.String); is && e.m.Usage[key].Kind == "number" {
			// decimal() wrote it, and the quantity multiplies by it as by a
			// usage number with a fraction.
			value, err := decimal.Parse(string(text))
			if err != nil || !e.factors[key] {
				e.failed = fmt.Sprintf("the default %s of %s is not a number the quantity only multiplies by", text, key)
				return errStop
			}
			if e.exact == nil {
				e.exact = map[string]decimal.Decimal{}
			}
			e.exact[key], fallback = value, types.Int(1)
		}
		// The default is a value the plan states, as an autoscaled pool's
		// min_count, and the reason says why it stands in for the usage.
		e.degrade(DefaultedAttribute, fmt.Sprintf("%s defaulted to %s: %s", key, written(args[1]), args[2].(types.String)))
		return fallback
	}
	e.degrade(AssumedUsage, fmt.Sprintf("%s defaulted to %s", key, written(args[1])))
	return args[1]
}

func (e *evaluation) ask(ask Ask) {
	if e.in.Asked != nil {
		e.in.Asked(ask)
	}
}

// refuses says why a value the usage file states cannot be the key's, empty
// when it can.
func (k UsageKey) refuses(name string, v Value) string {
	switch {
	case k.Kind == "number" && v.Number == nil:
		return fmt.Sprintf("the usage file's %s states %s as text, and it is a number of %s", v.From, name, k.Unit)
	case k.Kind == "text" && v.Number != nil:
		return fmt.Sprintf("the usage file's %s states %s as a number, and it is one of %s", v.From, name, strings.Join(k.Values, ", "))
	case k.Kind == "text" && len(k.Values) > 0 && !slices.Contains(k.Values, v.Text):
		return fmt.Sprintf("the usage file's %s states %s %q, which is not one of %s", v.From, name, v.Text, strings.Join(k.Values, ", "))
	}
	return ""
}

// source says where a value comes from, as a reason ends.
func (v Value) source() string {
	switch {
	case v.Month == "":
		return "from the usage file's " + v.From
	case v.Similar > 0:
		return fmt.Sprintf("the middle value of %d similar resources on your bill of %s", v.Similar, v.Month)
	}
	return "from your bill of " + v.Month
}

func statedValue(v Value) string {
	if v.Number != nil {
		return v.Number.String()
	}
	return v.Text
}

// written is a mapping's own default as the reason names it.
func written(v ref.Val) string {
	if text, ok := v.(types.String); ok {
		return string(text)
	}
	return fmt.Sprint(v.Value())
}

// Evaluate prices the mapping's components for one resource: each part the
// resource has, with its attributes, quantity and quality. A part whose
// value is not known, or whose quantity no one gave, says so and is not
// priced. The parts that are gone come last.
func (m *Mapping) Evaluate(in Input) ([]Part, error) {
	var parts, gone []Part
	for _, c := range m.Components {
		of, err := m.component(c, in, parts)
		if err != nil {
			return nil, err
		}
		for _, part := range of {
			if part.Gone {
				gone = append(gone, part)
			} else {
				parts = append(parts, part)
			}
		}
	}
	return append(parts, gone...), nil
}

// component prices one component for a resource, whose parts before it are
// done.
func (m *Mapping) component(c Component, in Input, done []Part) ([]Part, error) {
	if c.Each == nil {
		return m.price(c, &evaluation{in: in, m: m, done: done})
	}
	counted := &evaluation{in: in, m: m, optional: c.Each.Optional}
	blocks, ok := counted.run(c.Each.blocks, counted.variables())
	if !ok {
		// How many there are is not known, so the part is named once.
		part := c.part()
		counted.unpicked(&part)
		return []Part{part}, nil
	}
	if !c.Each.Optional {
		if why, err := counted.undecided(c.Each.blocks); err != nil {
			return nil, err
		} else if why != "" {
			part := c.part()
			part.Quality, part.Unsupported, part.Undecided = Unsupported, why, true
			return []Part{part}, nil
		}
	}
	var parts []Part
	for block := range int(blocks.(types.Int)) {
		// What lowered the quality of the count lowers each part's.
		priced, err := m.price(c, &evaluation{in: in, m: m, done: done, block: block,
			quality: counted.quality, reasons: slices.Clone(counted.reasons), sensitive: counted.sensitive, takenOut: slices.Clone(counted.takenOut)})
		if err != nil {
			return nil, err
		}
		for _, part := range priced {
			if block > 0 {
				part.Component = c.Each.numbered(block, part.Component)
			}
			parts = append(parts, part)
			if !part.Gone {
				done = append(slices.Clip(done), part)
			}
		}
	}
	if blocks == types.IntZero && len(counted.takenOut) > 0 {
		parts = append(parts, counted.gone(c))
	}
	return parts, nil
}

// gone is a part the resource does not have with the defaults of what the
// change takes out.
func (e *evaluation) gone(c Component) Part {
	part := c.part()
	e.finish(&part)
	part.Gone = true
	return part
}

// run evaluates a program. It is false when the program stopped, and the
// evaluation then holds why.
func (e *evaluation) run(program cel.Program, vars *variables) (ref.Val, bool) {
	out, _, err := program.Eval(vars)
	switch {
	case e.failed != "" || e.notSet != "":
		return nil, false
	case err != nil:
		// The plan's values reached a case the mapping does not hold, or
		// the expression ran past its cost: the part is named, and the
		// rest of the plan is priced.
		e.failed = fmt.Sprintf("the mapping %s could not evaluate it: %v", e.m.file, err)
		return nil, false
	}
	return out, true
}

// IsTakenOut is the reason of a part that reads the default of an attribute the
// change takes out.
func IsTakenOut(path string) string {
	return fmt.Sprintf("the change takes out %s, so a default stands in for it", path)
}

// finish states the evaluation's quality in the part, and why it has no
// price when it stopped.
func (e *evaluation) finish(part *Part) {
	for _, path := range e.takenOut {
		// One clause for each attribute is enough.
		e.reasons = slices.DeleteFunc(e.reasons, func(reason string) bool {
			return strings.HasPrefix(reason, path+" defaulted to ") || strings.HasPrefix(reason, path+" is not ")
		})
		e.degrade(DefaultedAttribute, IsTakenOut(path))
	}
	part.Quality, part.Reasons, part.Sensitive, part.TakenOut = e.quality, e.reasons, e.sensitive, e.takenOut
	part.AssumedImage = e.assumedImage
	switch {
	case e.failed != "":
		part.Quality, part.Unsupported = Unsupported, e.failed
	case e.notSet != "":
		part.NotSet = e.notSet
	}
}

// unpicked is finish for a part that stopped before its price was picked: a
// usage key that no one gave is then why it is not priced, and not only why
// its quantity is not known.
func (e *evaluation) unpicked(part *Part) {
	if e.failed == "" && e.notSet != "" {
		e.failed = e.notSet + " is not set in the usage file, and the price depends on it"
		part.PickedBy = e.notSet
	}
	e.finish(part)
}

// part is the component's part before its programs ran.
func (c Component) part() Part {
	return Part{Component: c.Name, Service: c.Service, Class: c.Class, Category: c.Category, Unit: c.Unit, TierMinimum: c.TierMinimum, Where: map[string]string{}, WhereEnds: map[string]string{}, WhereStarts: map[string]string{}, WhereEnding: map[string]string{}, WhereNotEnding: map[string]string{}, WhereWithout: map[string]string{}, Withheld: c.LeftOut, ThousandthBelow: c.thousandth}
}

// price prices one component of a resource, for the block at the
// evaluation's place when it is priced once for each.
func (m *Mapping) price(c Component, e *evaluation) ([]Part, error) {
	vars := e.variables()
	part := c.part()
	if c.when != nil {
		out, ok := e.run(c.when, vars)
		if !ok {
			e.unpicked(&part)
			return []Part{part}, nil
		}
		if out != types.True {
			why, err := e.undecided(c.when)
			switch {
			case err == nil && why == "" && len(e.takenOut) > 0:
				return []Part{e.gone(c)}, nil
			case err != nil || why == "":
				return nil, err
			}
			part.Quality, part.Unsupported, part.Undecided = Unsupported, why, true
			return []Part{part}, nil
		}
	}
	location := m.location
	if c.location != nil {
		location = c.location
	}
	out, ok := e.run(location, vars)
	if !ok {
		e.unpicked(&part)
		return []Part{part}, nil
	}
	part.Location = string(out.(types.String))
	for _, field := range []struct {
		programs map[string]cel.Program
		into     map[string]string
	}{{c.where, part.Where}, {c.whereEnds, part.WhereEnds}, {c.whereStarts, part.WhereStarts}, {c.whereEnding, part.WhereEnding}, {c.whereNotEnding, part.WhereNotEnding}, {c.whereWithout, part.WhereWithout}} {
		for _, attribute := range slices.Sorted(keysOf(field.programs)) {
			out, ok := e.run(field.programs[attribute], vars)
			text, isText := out.(types.String)
			if ok && !isText {
				e.failed = fmt.Sprintf("where %s is not a text", attribute)
			}
			if !ok || !isText {
				e.unpicked(&part)
				return []Part{part}, nil
			}
			field.into[attribute] = string(text)
		}
	}
	if c.vmSystem != nil {
		out, ok := e.run(c.vmSystem, vars)
		if system, _ := out.(types.String); ok && system != "Linux" && system != "Windows" {
			e.failed = fmt.Sprintf("vm_system is %q, neither Linux nor Windows", string(system))
			ok = false
		}
		if !ok {
			e.unpicked(&part)
			return []Part{part}, nil
		}
		part.VMSystem = string(out.(types.String))
	}
	if c.unsold != nil {
		// The name of what the part is only words a sentence: it
		// changes no quality, and one that cannot be read is left out.
		// It reads the let names for itself: one it read first would
		// not count for the quantity.
		own := e.variables()
		saved := *e
		out, ok := e.run(c.unsold, own)
		*e = saved
		if text, isText := out.(types.String); ok && isText {
			part.Unsold = string(text)
		}
	}
	// Only the quantity reads a usage number with a fraction, and
	// only when it multiplies by that number.
	e.factors = c.factors
	if out, ok := e.run(c.quantity, vars); ok {
		var err error
		if part.Quantity, err = quantity(out); err != nil {
			e.failed = err.Error()
		}
		for _, value := range e.exact {
			part.Quantity = part.Quantity.Mul(value)
		}
		if c.times != nil {
			part.Quantity = part.Quantity.Mul(*c.times)
		}
		if c.per != nil {
			part.Quantity, part.Divided = part.Quantity.Quo(*c.per, dividedPlaces), true
		}
	}
	e.finish(&part)
	if e.failed == "" && e.notSet == "" {
		var err error
		if part.BillIDs, err = m.partBillIDs(c.Name, e); err != nil {
			return nil, err
		}
		if len(c.Tiers) == 0 {
			return []Part{part}, nil
		}
		if c.TiersAlone {
			return inTiers(part, c.starts, c.Tiers), nil
		}
		part.Shares = c.Name + eachPlace + strconv.Itoa(e.block)
		all := &whole{part: part, at: c.starts, tiers: c.Tiers}
		if c.Each != nil && e.block > 0 {
			all.part.Component, all.tiers = c.Each.numbered(e.block, part.Component), slices.Clone(c.Tiers)
			for n := range all.tiers {
				all.tiers[n].Name = c.Each.numbered(e.block, all.tiers[n].Name)
			}
		}
		part.whole = all
		return inTiers(part, c.starts, c.Tiers), nil
	}
	return []Part{part}, nil
}

// partBillIDs answers the ids the bill charges a component under, or none. It
// is evaluated for itself: an id that cannot be told changes nothing of the
// price.
func (m *Mapping) partBillIDs(component string, e *evaluation) ([]string, error) {
	if m.BillID == nil || m.BillID.Off != "" {
		return nil, nil
	}
	program := m.BillID.value
	if n := slices.IndexFunc(m.BillID.Parts, func(part BilledPart) bool { return part.names(component) }); n >= 0 {
		program = m.BillID.Parts[n].value
	}
	if program == nil {
		return nil, nil
	}
	own := &evaluation{in: e.in, m: m, block: e.block}
	vars := own.variables()
	out, ok := own.run(program, vars)
	if !ok || own.sensitive || own.quality != Complete {
		return nil, nil
	}
	texts := []ref.Val{out}
	if several, is := out.(traits.Lister); is {
		texts = nil
		for it := several.Iterator(); it.HasNext() == types.True; {
			texts = append(texts, it.Next())
		}
	}
	var ids []string
	for _, one := range texts {
		// A value of the plan that is no text makes no id.
		text, _ := one.(types.String)
		id := m.billed(string(text))
		if id == "" {
			return nil, nil
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// billed is the id when it can be one a bill writes for a resource, and
// empty when it cannot. Azure's bill names each resource by its id in Azure
// Resource Manager, and azurerm gives some resources a URL as their id.
func (m *Mapping) billed(id string) string {
	arm := strings.HasPrefix(strings.ToLower(id), "/subscriptions/")
	if id == "*" || len(id) > MaxBillID || m.Provider == "hashicorp/azurerm" && !arm {
		return ""
	}
	return id
}

// MaxBillID is the longest id of a resource on a bill, in bytes.
const MaxBillID = 2048

// dividedPlaces are the digits after the point a divided quantity keeps.
const dividedPlaces = 6

// inTiers splits a part's quantity over the tiers it reaches, from the place
// at, which is past those the quantity counted before it fills.
func inTiers(part Part, at decimal.Decimal, tiers []Tier) []Part {
	var parts []Part
	for _, tier := range tiers {
		// room is what the tier before this one still takes.
		if room := tier.from.Sub(at); room.Sign() > 0 {
			past := part.Quantity.Sub(room)
			if past.Sign() <= 0 {
				break
			}
			part.Quantity = room
			parts = append(parts, part)
			part.Quantity, at = past, tier.from
		}
		part.TiersUnder = slices.Insert(slices.Clone(part.TiersUnder), 0, part.TierMinimum)
		part.Component, part.TierMinimum = tier.Name, tier.from.String()
	}
	return append(parts, part)
}

// whole is a part whose quantity is not split over its tiers yet, and the
// place at which it starts to fill them alone.
type whole struct {
	part  Part
	at    decimal.Decimal
	tiers []Tier
}

// InTiers splits again each part whose tiers other resources of the plan fill
// too. Evaluate splits it as the plan's only one, and before answers how much
// the others fill ahead of the part of these Shares.
func InTiers(parts []Part, before func(shares string) decimal.Decimal) []Part {
	var out []Part
	for n, part := range parts {
		switch {
		case part.whole == nil:
			out = append(out, part)
		case n == 0 || parts[n-1].Shares != part.Shares:
			all := part.whole
			again := all.part
			again.whole = all
			out = append(out, inTiers(again, all.at.Add(before(part.Shares)), all.tiers)...)
		}
	}
	return out
}

// Uses is how much of its price's tiers the part fills over all of them.
func (p Part) Uses() decimal.Decimal {
	if p.whole == nil {
		return p.Quantity
	}
	return p.whole.part.Quantity
}

// Unpriced is a part of a resource's cost the mapping names and does not
// price.
type Unpriced struct {
	Name, Reason string
	// Elsewhere says another resource of the plan prices the part.
	Elsewhere bool
	// Note says the entry is a fact about the price, not a part of the cost.
	Note bool
	// Undecided says the reason is a value that only the apply tells, which
	// decides whether the resource has the part.
	Undecided bool
	// ByUse says the part is charged for its use, which no plan states.
	ByUse bool
	// On is the address of the resource that prices a part priced
	// elsewhere, when the mapping and the plan tell it.
	On string
	// InsteadOf names the components the part takes the place of.
	InsteadOf []string
}

// Unpriced answers the parts the mapping does not price that the resource
// has: each not_priced entry whose when holds, or that has no when. An
// entry whose when cannot be told, because the plan does not know a value
// it reads, is named too: the part may be there.
func (m *Mapping) Unpriced(in Input) ([]Unpriced, error) {
	var out []Unpriced
	for _, entry := range m.NotPriced {
		reason, undecided := entry.Reason, false
		if entry.when != nil {
			e := &evaluation{in: in, m: m, optional: true}
			vars := e.variables()
			if holds, _, err := entry.when.Eval(vars); err == nil && e.failed == "" && e.notSet == "" && holds != types.True {
				why, err := e.undecided(entry.when)
				if err != nil {
					return nil, err
				}
				// Another resource pays for a part priced elsewhere, and
				// a note is no part, so neither can go missing here.
				if why == "" || entry.Note || entry.Elsewhere {
					continue
				}
				reason, undecided = why, true
			}
		}
		u := Unpriced{Name: entry.Name, Reason: reason, Undecided: undecided, ByUse: entry.byUse, Elsewhere: entry.Elsewhere, Note: entry.Note, InsteadOf: entry.InsteadOf}
		if entry.pricedOn != nil {
			e := &evaluation{in: in, m: m}
			vars := e.variables()
			if on, _, err := entry.pricedOn.Eval(vars); err == nil && e.failed == "" && e.notSet == "" {
				u.On, _ = on.Value().(string)
			}
		}
		out = append(out, u)
	}
	return out, nil
}

// OnlyByUse says a resource has no fixed monthly charge, as its mapping's
// by_use states. It is false when the mapping states none, or the plan does
// not know a value it reads, though the expression gives a default for it: a
// fixed charge may wait behind the value.
func (m *Mapping) OnlyByUse(in Input) (bool, error) {
	if m.byUse == nil {
		return false, nil
	}
	e := &evaluation{in: in, m: m}
	vars := e.variables()
	holds, _, err := m.byUse.Eval(vars)
	return err == nil && e.failed == "" && e.notSet == "" && e.quality < DefaultedAttribute && holds == types.True, nil
}

// RankGroup is the text the mapping's rank_by answers for a resource:
// rank_in_region() counts those of one text together. It is empty when the
// mapping states no rank_by, or the plan does not tell what it reads.
func (m *Mapping) RankGroup(in Input) string {
	if m.rankBy == nil {
		return ""
	}
	e := &evaluation{in: in, m: m}
	vars := e.variables()
	group, _, err := m.rankBy.Eval(vars)
	text, ok := group.(types.String)
	if err != nil || !ok || e.failed != "" || e.notSet != "" {
		return ""
	}
	return string(text)
}

// Answer is the value a remedy gives its setting. Until, when set, is the
// moment from which the value ends the cost no longer, as the moment after a
// version's last day of standard support: the table's own entry for the value.
type Answer struct {
	Value string
	Until time.Time
}

// RemedyValue answers the value the named remedy gives its setting for one
// resource, or why it names none: a value the plan does not know or marks
// sensitive, which the answer would tell, or no value that ends the cost.
func (m *Mapping) RemedyValue(name string, in Input) (answer Answer, why string, err error) {
	remedy, ok := m.Remedies[name]
	switch {
	case !ok:
		return Answer{}, "", fmt.Errorf("%s names no remedy %s", m.file, name)
	case remedy.Setting == "":
		return Answer{}, "no setting of the resource itself ends the cost", nil
	}
	return m.text(remedy.value, in, "no value of "+remedy.Setting+" ends the cost")
}

// HasBillID says that a rule gives the id the bill writes for a resource
// itself, and not for its parts alone.
func (m *Mapping) HasBillID() bool {
	return m.BillID != nil && (m.BillID.value != nil || m.BillID.Off != "")
}

// HasBillIDFor says that a rule gives the ids the bill charges a component under.
func (m *Mapping) HasBillIDFor(component string) bool {
	if m.BillID == nil || m.BillID.Off != "" {
		return false
	}
	if n := slices.IndexFunc(m.BillID.Parts, func(part BilledPart) bool { return part.names(component) }); n >= 0 {
		return m.BillID.Parts[n].value != nil
	}
	return m.BillID.value != nil
}

// BillIDOf answers the id the bill writes for one resource, or why there is
// none. In holds the resource's attributes before the change.
func (m *Mapping) BillIDOf(in Input) (id, why string, err error) {
	switch {
	case !m.HasBillID():
		return "", "no rule gives the id the bill writes for " + m.Type, nil
	case m.BillID.Off != "":
		return "", m.BillID.Off, nil
	}
	const empty = "the plan states no id a bill writes"
	answer, why, err := m.text(m.BillID.value, in, empty)
	if id := m.billed(answer.Value); id != "" || why != "" || err != nil {
		return id, why, err
	}
	return "", empty, nil
}

// text runs a program that answers a text a report may state. It answers why
// there is none when the plan does not know a value the program reads or
// marks one sensitive, and empty when the text is.
func (m *Mapping) text(program cel.Program, in Input, empty string) (answer Answer, why string, err error) {
	e := &evaluation{in: in, m: m}
	vars := e.variables()
	out, _, err := program.Eval(vars)
	switch {
	case e.sensitive:
		return Answer{}, "the plan marks a value it depends on sensitive", nil
	case e.failed != "":
		return Answer{}, e.failed, nil
	case e.notSet != "":
		return Answer{}, e.notSet + " is not set in the usage file", nil
	case err != nil:
		return Answer{}, fmt.Sprintf("the mapping %s could not evaluate it: %v", m.file, err), nil
	}
	text, _ := out.(types.String)
	if text == "" {
		return Answer{}, empty, nil
	}
	return Answer{Value: string(text), Until: e.until}, "", nil
}

func keysOf(m map[string]cel.Program) func(func(string) bool) {
	return func(yield func(string) bool) {
		for key := range m {
			if !yield(key) {
				return
			}
		}
	}
}

// native turns a value of the plan's JSON into a CEL value. CEL has no
// decimal, so a number is an int when it is whole and fits one; any other
// number is an error the part names, never a double.
func native(raw any) ref.Val {
	switch v := raw.(type) {
	case json.Number:
		if n, err := strconv.ParseInt(string(v), 10, 64); err == nil {
			return types.Int(n)
		}
		d, err := decimal.ParseNumber(string(v))
		if err != nil {
			return types.NewErr("the plan's number %s does not read", v)
		}
		if n, whole := wholeNumber(d); whole {
			return n
		}
		if !strings.Contains(d.String(), ".") {
			return types.NewErr("the plan's number %s is too large to count", v)
		}
		return types.NewErr("the plan's number %s is not a whole number, and a mapping counts whole units", v)
	case []any:
		list := make([]ref.Val, len(v))
		for n, item := range v {
			list[n] = native(item)
		}
		return types.NewRefValList(types.DefaultTypeAdapter, list)
	case map[string]any:
		m := make(map[ref.Val]ref.Val, len(v))
		for key, item := range v {
			m[types.String(key)] = native(item)
		}
		return types.NewRefValMap(types.DefaultTypeAdapter, m)
	case nil:
		return types.NullValue
	}
	return types.DefaultTypeAdapter.NativeToValue(raw)
}

// thousandths turns a number of the plan's JSON into a CEL int of its
// thousandths. A finer one is an error the part names.
func thousandths(raw any) ref.Val {
	number, ok := raw.(json.Number)
	if !ok {
		return types.NewErr("%v is not a number", raw)
	}
	d, err := decimal.ParseNumber(string(number))
	if err != nil {
		return types.NewErr("the plan's number %s does not read", number)
	}
	n, whole := wholeNumber(d.Mul(decimal.FromInt(1000)))
	if !whole {
		return types.NewErr("the plan's number %s is not a whole number of thousandths", number)
	}
	return n
}

// wholeNumber answers a decimal as a CEL int when it is whole and fits one.
func wholeNumber(d decimal.Decimal) (ref.Val, bool) {
	text := d.String()
	if whole, fraction, cut := strings.Cut(text, "."); cut {
		if strings.Trim(fraction, "0") != "" {
			return nil, false
		}
		text = whole
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return nil, false
	}
	return types.Int(n), true
}

// decimalText is decimal(n, per).
func decimalText(n, per ref.Val) ref.Val {
	if per.(types.Int) <= 0 || n.(types.Int) < 0 {
		return types.NewErr("decimal takes a number of 0 or above and one above 0 to divide it by")
	}
	return types.String(decimal.FromInt(int64(n.(types.Int))).Quo(decimal.FromInt(int64(per.(types.Int))), dividedPlaces).String())
}

// quantity reads a program's answer, a whole number from 0, as a decimal.
func quantity(v ref.Val) (decimal.Decimal, error) {
	switch q := v.(type) {
	case types.Int:
		if q < 0 {
			return decimal.Decimal{}, fmt.Errorf("the quantity %d is negative", q)
		}
		return decimal.FromInt(int64(q)), nil
	case types.Uint:
		return decimal.Parse(strconv.FormatUint(uint64(q), 10))
	}
	return decimal.Decimal{}, fmt.Errorf("the quantity %s is not a whole number", written(v))
}
