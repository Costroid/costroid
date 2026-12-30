package mapping

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/types"
	"go.yaml.in/yaml/v3"
)

// CheaperRules is the file, beside the providers' directories, that lists the
// settings a provider gives at least the same for at a lower list price.
const CheaperRules = "cheaper.yaml"

// cheaperSchema is the format CheaperRules states.
const cheaperSchema = "costroid.cheaper/v1"

// What a rule offers a resource that runs before the change.
const (
	// RunsSame is the same offer: the provider makes the change in place.
	RunsSame = "same"
	// RunsRestart is the same offer, for a change that takes the resource down.
	RunsRestart = "restart"
	// RunsUpgrade is an upgrade to plan and test.
	RunsUpgrade = "upgrade"
	// RunsNone is no offer: the change would replace the resource.
	RunsNone = "none"
)

// When a change reaches a resource that runs.
const (
	// ApplyAtOnce is with the next apply.
	ApplyAtOnce = "at_once"
	// ApplyInWindow is in the next maintenance window, and at once where the
	// resource sets ApplyImmediately.
	ApplyInWindow = "maintenance_window"
	// ApplyToNew is never: the instances made after it have the change.
	ApplyToNew = "new_instances"
)

// ApplyImmediately is the attribute that makes AWS wait for no window.
const ApplyImmediately = "apply_immediately"

// CheckDrivers is the check that the image has the drivers a newer instance
// type needs.
const CheckDrivers = "image_drivers"

// cheaperChecks are the kinds of thing a rule can leave to a person. The list
// is result/v0.21's.
var cheaperChecks = []string{"client_library", "engine_upgrade", CheckDrivers}

// Cheaper is one rule: which resources of a type it is for, the settings it
// offers them, and the words a report says it in.
type Cheaper struct {
	// Name is the rule's own among all of them, and keeps its meaning.
	Name string `yaml:"name"`
	// Type is the resource type of Terraform's the rule is for.
	Type string `yaml:"type"`
	// When, a CEL bool over the resource after the change, says whether the
	// rule applies. A value it reads that the plan does not state leaves the
	// resource without an offer.
	When string `yaml:"when"`
	// Parts, when set, are the components of the type's mapping that the
	// offer ends: a resource that has none of them has nothing to gain, and an
	// offer that leaves one is none.
	Parts []string `yaml:"parts"`
	// Becomes says which component takes the place of which under the new
	// settings, where the mapping has one for each. One that no usage prices
	// is then on both sides alike.
	Becomes map[string]string `yaml:"becomes"`
	// Without are the components a resource must not have for the offer, as the
	// Spot instances whose price no list holds. PaidBy is who pays, when it is
	// not the resource whose settings change: the figure is then of the
	// resources of these types that name it, and Parts, Becomes and Without
	// are of theirs.
	Without []string `yaml:"without"`
	PaidBy  []Payer  `yaml:"paid_by"`
	// Apart are the components the settings do not reach. One with no price,
	// for the same reason on both sides, is no part of the difference, as the
	// root volume the plan does not know of an instance whose type changes.
	Apart []string `yaml:"apart"`
	// MadeFrom says that the ones who pay are instances made from the resource,
	// which costs nothing itself, so a report names them.
	MadeFrom bool `yaml:"made_from"`
	// Set are the settings to change, all together. The first is the one the
	// offer is about, which the plan must state, or may leave to the provider
	// where Unset is true.
	Set   []CheaperSetting `yaml:"set"`
	Unset bool             `yaml:"unset"`
	// Keeps is a sentence that says what stays the same, true by the page.
	Keeps string `yaml:"keeps"`
	// Page is the provider's page the rule comes from, and Read the day it was
	// read.
	Page string `yaml:"page"`
	Read string `yaml:"read"`
	// Running is what a resource that runs before the change is offered:
	// RunsSame, RunsRestart, RunsUpgrade or RunsNone.
	Running string `yaml:"running"`
	// StackReplaces says that CloudFormation replaces a resource that runs for
	// the change, so one that a stack holds gets no offer.
	StackReplaces bool `yaml:"stack_replaces"`
	// Apply is what the next apply does to a resource that runs, and Look is
	// there in its place where such a resource gets no figure.
	Apply Apply `yaml:"apply"`
	Look  Look  `yaml:"look"`
	// Now and Product are the words of an upgrade: what the resource does now,
	// as "pays for Extended Support", and what its new version is a version of.
	Now     string `yaml:"now"`
	Product string `yaml:"product"`
	// Down is the sentence that says when a restart takes a resource that runs
	// down.
	Down string `yaml:"down"`
	// Support says that the value offered is a version whose standard support
	// ends on the day its table states.
	Support bool `yaml:"support"`
	// Check is what a person looks at first, by its kind, as the end of the
	// sentence "Check first: ...".
	Check map[string]string `yaml:"check"`
	// Suggest says that a report can offer the settings as a suggestion on the
	// line of the pull request that holds them. Who accepts one looks at nothing
	// else, so the rule leaves nothing to check and takes nothing down. The value
	// of its first setting is a text it writes itself.
	Suggest bool `yaml:"suggest"`

	when cel.Program
}

// Apply is what a change of settings does to a resource that runs.
type Apply struct {
	// When is ApplyAtOnce, ApplyInWindow or ApplyToNew.
	When string `yaml:"when"`
	// Does says what happens to the resource meanwhile, Steps that the
	// provider takes a new version one at a time, and Before what has to be
	// done first, each as a sentence true by Page.
	Does   string `yaml:"does"`
	Steps  string `yaml:"steps"`
	Before string `yaml:"before"`
	Page   string `yaml:"page"`
	// Also are the settings the provider refuses the change without, which
	// cost nothing and change nothing else.
	Also []CheaperSetting `yaml:"also"`
}

// Look is why a person looks at a change of a resource that runs before it
// has a figure: what it can lose, or what a state does not say.
type Look struct {
	Why  string `yaml:"why"`
	Page string `yaml:"page"`
}

// Payer is a type whose resources pay for the settings of the one they name,
// as the instances of a database cluster do for the cluster's version.
type Payer struct {
	Type string `yaml:"type"`
	// Through are the attributes that name the other resource, one or more
	// parted by " or ".
	Through string `yaml:"through"`
	// Repeats, when set, is the payer's attribute that holds the first of the
	// rule's settings too, where the plan states it.
	Repeats string `yaml:"repeats"`
	// Unlike are the payer's attributes that must be stated and must not match
	// the expression, as the instance classes a newer version does not run on.
	Unlike map[string]string `yaml:"unlike"`
	// KeepsItsOwn says that one that runs holds the settings itself, so a
	// change of the other resource does not reach it.
	KeepsItsOwn bool `yaml:"keeps_its_own"`
}

// Paths are the attributes of Through, each on its own.
func (p Payer) Paths() []string { return strings.Split(p.Through, alternative) }

// CheaperSetting is one attribute, by its path, and a CEL value to give it.
type CheaperSetting struct {
	Path string `yaml:"path"`
	To   string `yaml:"to"`

	to cel.Program
}

// Checks are the kinds of thing the rule leaves to a person, sorted.
func (c Cheaper) Checks() []string {
	return slices.Sorted(maps.Keys(c.Check))
}

type cheaperFile struct {
	Schema string    `yaml:"schema"`
	Rules  []Cheaper `yaml:"rules"`
}

var (
	// cheaperSentence is the characters a rule's words can hold: none starts a
	// mention, a tag or a link of Markdown's.
	cheaperSentence = regexp.MustCompile("^[A-Za-z][A-Za-z0-9 .,:;'%/`_-]{0,239}$")
	cheaperPage     = regexp.MustCompile(`^https://[A-Za-z0-9._~/#%=?&-]{1,240}$`)
	cheaperText     = regexp.MustCompile(`^"[A-Za-z0-9._-]{1,48}"$`)
	cheaperPath     = regexp.MustCompile(`^[a-z][a-z0-9_]*(?:\[0\]\.[a-z][a-z0-9_]*)*$`)
)

// ReadCheaper reads the rules of files and compiles none, for a report that
// needs their words alone. It answers none when files has no such file.
func ReadCheaper(files fs.FS) ([]Cheaper, error) {
	text, err := fs.ReadFile(files, CheaperRules)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	var file cheaperFile
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("%s: %w", CheaperRules, err)
	}
	if file.Schema != cheaperSchema {
		return nil, fmt.Errorf("%s: schema is %q, and this release reads %s", CheaperRules, file.Schema, cheaperSchema)
	}
	named := map[string]bool{}
	for _, rule := range file.Rules {
		if why := rule.unsound(); why != "" || named[rule.Name] {
			return nil, fmt.Errorf("%s: rule %q %s", CheaperRules, rule.Name, cmp.Or(why, "is there twice"))
		}
		named[rule.Name] = true
	}
	return file.Rules, nil
}

// unsound says what a rule lacks before its expressions are read.
func (c Cheaper) unsound() string {
	switch {
	case !usageName.MatchString(c.Name) || !typeName.MatchString(c.Type):
		return "needs a name in lower-case words joined by _, and a resource type"
	case len(c.Set) == 0 || c.When == "" && len(c.Parts) == 0:
		return "needs settings to change, and when or parts to say which resources it is for"
	case !cheaperPage.MatchString(c.Page) || !dated(c.Read):
		return "needs the https url of the provider's page and the day it was read"
	case !cheaperSentence.MatchString(c.Keeps) || !strings.HasSuffix(c.Keeps, "."):
		return "needs a sentence that says what stays the same"
	case !slices.Contains([]string{RunsSame, RunsRestart, RunsUpgrade, RunsNone}, c.Running):
		return "needs running: same, restart, upgrade or none"
	case (c.Running == RunsUpgrade) != (c.Now != "") || (c.Now != "") != (c.Product != ""):
		return "needs now and product where running is upgrade, and nowhere else"
	case (c.Running == RunsRestart) != (c.Down != "") || c.Down != "" && !(cheaperSentence.MatchString(c.Down) && strings.HasSuffix(c.Down, ".")):
		return "needs down, a sentence, where running is restart, and nowhere else"
	}
	if c.Suggest && (!cheaperText.MatchString(c.Set[0].To) || len(c.Check) > 0 || len(c.PaidBy) > 0 || c.Running != RunsSame || c.Apply.When != ApplyAtOnce || c.Apply.Before != "" || c.Apply.Steps != "" || len(c.Apply.Also) > 0) {
		return "needs suggest only where its first setting gets a plain text, nothing is to check or to do first, and a resource that runs stays up"
	}
	if c.MadeFrom && (len(c.PaidBy) == 0 || c.Running != RunsNone) {
		return "needs paid_by and running: none where made_from is set"
	}
	if why := c.unsoundApply(); why != "" {
		return why
	}
	for _, payer := range c.PaidBy {
		if !typeName.MatchString(payer.Type) || payer.Through == "" {
			return "needs a type and through of each it is paid by"
		}
		for _, pattern := range payer.Unlike {
			if _, err := regexp.Compile(pattern); err != nil {
				return "needs unlike to hold regular expressions"
			}
		}
	}
	for _, words := range []string{c.Now, c.Product} {
		if words != "" && !cheaperSentence.MatchString(words) {
			return "has a character in its words that a report does not write"
		}
	}
	for kind, words := range c.Check {
		if !slices.Contains(cheaperChecks, kind) || !cheaperSentence.MatchString(words) || !strings.HasSuffix(words, ".") {
			return "needs each check to be one a report knows, and the end of a sentence"
		}
	}
	return ""
}

// unsoundApply says what a rule lacks of what it says on a resource that runs.
func (c Cheaper) unsoundApply() string {
	sentence := func(words string) bool {
		return cheaperSentence.MatchString(words) && strings.HasSuffix(words, ".")
	}
	if c.Look != (Look{}) {
		if c.Running != RunsNone || c.Apply.When != "" || !sentence(c.Look.Why) || !cheaperPage.MatchString(c.Look.Page) {
			return "needs why, a sentence, and page under look, running: none and no apply"
		}
		return ""
	}
	if !slices.Contains([]string{ApplyAtOnce, ApplyInWindow, ApplyToNew}, c.Apply.When) || (c.Apply.When == ApplyToNew) != c.MadeFrom {
		return "needs apply with when: at_once, maintenance_window, or new_instances where made_from is set, or look in its place"
	}
	if !sentence(c.Apply.Does) || c.Apply.Before != "" && !sentence(c.Apply.Before) || c.Apply.Steps != "" && !sentence(c.Apply.Steps) || !cheaperPage.MatchString(c.Apply.Page) {
		return "needs does, a sentence, and page under apply"
	}
	return ""
}

// cheaperByType reads the rules of files, by the type each is for.
func cheaperByType(files fs.FS) (map[string][]Cheaper, error) {
	rules, err := ReadCheaper(files)
	byType := map[string][]Cheaper{}
	for _, rule := range rules {
		byType[rule.Type] = append(byType[rule.Type], rule)
	}
	return byType, err
}

// celTypes are the types a setting's value has, by its attribute's kind.
var celTypes = map[string]*cel.Type{"string": cel.StringType, "number": cel.IntType, "bool": cel.BoolType}

// addCheaper compiles a rule beside the mapping's own expressions, whose names
// and tables it reads. paths are the attributes of the type.
func (m *Mapping) addCheaper(rule Cheaper, programs *compiler, paths map[string]string) error {
	if len(rule.PaidBy) == 0 {
		if err := rule.partsOf(m); err != nil {
			return err
		}
	}
	var err error
	if rule.When != "" {
		if rule.when, err = programs.compile(rule.When, cel.BoolType); err != nil {
			return fmt.Errorf("when: %w", err)
		}
	}
	if rule.Apply.When == ApplyInWindow && paths[ApplyImmediately] != "bool" {
		return fmt.Errorf("waits for a maintenance window, and %s has no %s", m.Type, ApplyImmediately)
	}
	rule.Set, rule.Apply.Also = slices.Clone(rule.Set), slices.Clone(rule.Apply.Also)
	for _, set := range slices.Concat(pointers(rule.Set), pointers(rule.Apply.Also)) {
		kind, known := celTypes[paths[indexes.ReplaceAllString(set.Path, "[]")]]
		if !cheaperPath.MatchString(set.Path) || !known {
			return fmt.Errorf("sets %q, which is no text, number or bool attribute of %s", set.Path, m.Type)
		}
		if set.to, err = programs.compile(set.To, kind); err != nil {
			return fmt.Errorf("%s: %w", set.Path, err)
		}
	}
	m.Cheaper = append(m.Cheaper, rule)
	return nil
}

func pointers(settings []CheaperSetting) []*CheaperSetting {
	all := make([]*CheaperSetting, len(settings))
	for n := range settings {
		all[n] = &settings[n]
	}
	return all
}

// partsOf refuses a part the rule names that none of the mappings has.
func (c Cheaper) partsOf(of ...*Mapping) error {
	for _, part := range slices.Concat(c.Parts, c.Without, c.Apart, slices.Sorted(maps.Keys(c.Becomes)), slices.Sorted(maps.Values(c.Becomes))) {
		if !slices.ContainsFunc(of, func(m *Mapping) bool {
			return slices.ContainsFunc(m.Components, func(c Component) bool { return c.Name == part })
		}) {
			return fmt.Errorf("names the part %q, and no component of %s has that name", part, of[0].Type)
		}
	}
	return nil
}

// checkPayers refuses a rule whose payers the schema or the mappings do not
// know. Their components are only read where the set holds them all.
func (s *Set) checkPayers(rule Cheaper, schema schemaFile, whole bool) error {
	var payers []*Mapping
	for _, payer := range rule.PaidBy {
		if !s.prices(payer.Type) {
			return fmt.Errorf("is paid by %s, which no mapping prices", payer.Type)
		}
		paths := schema.Types[payer.Type].Paths
		for _, path := range slices.Concat(payer.Paths(), slices.Collect(maps.Keys(payer.Unlike)), []string{payer.Repeats}) {
			if path != "" && paths[path] != "string" {
				return fmt.Errorf("reads %q, which is no text attribute of %s", path, payer.Type)
			}
		}
		for _, m := range s.byType {
			if m.Type == payer.Type {
				payers = append(payers, m)
			}
		}
	}
	if !whole || len(payers) == 0 {
		return nil
	}
	return rule.partsOf(payers...)
}

// CheaperValue is an attribute, by its path, and the text, int64 or bool to
// give it.
type CheaperValue struct {
	Path string
	To   any
}

// CheaperOffer is what a rule offers one resource. Until, when set, is the
// moment from which the values keep the cost away no longer.
type CheaperOffer struct {
	Values []CheaperValue
	// Also are the values the provider refuses the change without.
	Also  []CheaperValue
	Until time.Time
}

// OfferOf answers what the rule offers one resource after the change, nil
// when it does not apply. known is false when the plan does not state a value
// the rule reads, states only what the mapping takes by default, or marks one
// sensitive.
func (m *Mapping) OfferOf(rule Cheaper, in Input) (offer *CheaperOffer, known bool, err error) {
	e := &evaluation{in: in, m: m}
	vars := e.variables()
	stated := func() bool {
		return e.failed == "" && e.notSet == "" && !e.sensitive && len(e.toCome) == 0 && e.quality < DefaultedAttribute
	}
	if rule.when != nil {
		holds, _, err := rule.when.Eval(vars)
		if !stated() {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, fmt.Errorf("%s: rule %s, when: %w", CheaperRules, rule.Name, err)
		}
		if holds != types.True {
			return nil, true, nil
		}
	}
	offer = &CheaperOffer{}
	for _, set := range rule.Set {
		to, _, err := set.to.Eval(vars)
		if !stated() {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, fmt.Errorf("%s: rule %s, %s: %w", CheaperRules, rule.Name, set.Path, err)
		}
		// No value ends the cost, as when the table holds no later version.
		if to.Value() == "" {
			return nil, true, nil
		}
		offer.Values = append(offer.Values, CheaperValue{Path: set.Path, To: to.Value()})
	}
	for _, set := range rule.Apply.Also {
		to, _, err := set.to.Eval(vars)
		if err != nil {
			return nil, false, fmt.Errorf("%s: rule %s, %s: %w", CheaperRules, rule.Name, set.Path, err)
		}
		offer.Also = append(offer.Also, CheaperValue{Path: set.Path, To: to.Value()})
	}
	offer.Until = e.until
	return offer, true, nil
}
