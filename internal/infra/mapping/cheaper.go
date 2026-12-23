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
	// RunsUpgrade is an upgrade to plan and test.
	RunsUpgrade = "upgrade"
	// RunsNone is no offer: the change would replace the resource.
	RunsNone = "none"
)

// cheaperChecks are the kinds of thing a rule can leave to a person. The list
// is result/v0.21's.
var cheaperChecks = []string{"client_library", "engine_upgrade", "image_drivers"}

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
	// Set are the settings to change, all together. The first is the one the
	// offer is about, which the plan must state.
	Set []CheaperSetting `yaml:"set"`
	// Keeps is a sentence that says what stays the same, true by the page.
	Keeps string `yaml:"keeps"`
	// Page is the provider's page the rule comes from, and Read the day it was
	// read.
	Page string `yaml:"page"`
	Read string `yaml:"read"`
	// Running is what a resource that runs before the change is offered:
	// RunsSame, RunsUpgrade or RunsNone.
	Running string `yaml:"running"`
	// StackReplaces says that CloudFormation replaces a resource that runs for
	// the change, so one that a stack holds gets no offer.
	StackReplaces bool `yaml:"stack_replaces"`
	// Now and Product are the words of an upgrade: what the resource does now,
	// as "pays for Extended Support", and what its new version is a version of.
	Now     string `yaml:"now"`
	Product string `yaml:"product"`
	// Support says that the value offered is a version whose standard support
	// ends on the day its table states.
	Support bool `yaml:"support"`
	// Check is what a person looks at first, by its kind, as the end of the
	// sentence "Check first: ...".
	Check map[string]string `yaml:"check"`

	when cel.Program
}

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
	case !slices.Contains([]string{RunsSame, RunsUpgrade, RunsNone}, c.Running):
		return "needs running: same, upgrade or none"
	case (c.Running == RunsUpgrade) != (c.Now != "") || (c.Now != "") != (c.Product != ""):
		return "needs now and product where running is upgrade, and nowhere else"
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
	for _, part := range slices.Concat(rule.Parts, slices.Sorted(maps.Keys(rule.Becomes)), slices.Sorted(maps.Values(rule.Becomes))) {
		if !slices.ContainsFunc(m.Components, func(c Component) bool { return c.Name == part }) {
			return fmt.Errorf("names the part %q, and no component of %s has that name", part, m.Type)
		}
	}
	var err error
	if rule.When != "" {
		if rule.when, err = programs.compile(rule.When, cel.BoolType); err != nil {
			return fmt.Errorf("when: %w", err)
		}
	}
	rule.Set = slices.Clone(rule.Set)
	for n := range rule.Set {
		set := &rule.Set[n]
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
	Until  time.Time
}

// OfferOf answers what the rule offers one resource after the change, nil
// when it does not apply. known is false when the plan does not state a value
// the rule reads, states only what the mapping takes by default, or marks one
// sensitive.
func (m *Mapping) OfferOf(rule Cheaper, in Input) (offer *CheaperOffer, known bool, err error) {
	e := &evaluation{in: in, m: m}
	vars, err := e.variables()
	if err != nil {
		return nil, false, err
	}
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
	offer.Until = e.until
	return offer, true, nil
}
