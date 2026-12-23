package mapping

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// AvoidableRules is the file, beside CheaperRules, that lists the charges by
// use that a free resource beside the one that pays them ends.
const AvoidableRules = "avoidable.yaml"

// avoidableSchema is the format AvoidableRules states.
const avoidableSchema = "costroid.avoidable/v1"

// OpenConnections is the kind of check that is for a resource that runs: one
// the change makes has no connection open yet.
const OpenConnections = "open_connections"

// avoidableChecks are the kinds of thing a rule can leave to a person. The list
// is result/v0.23's.
var avoidableChecks = []string{OpenConnections, "source_ip_policy"}

// Avoidable is one rule: what pays the charge, the free resource that ends it,
// and the words a report says it in.
type Avoidable struct {
	// Name is the rule's own among all of them, and keeps its meaning.
	Name string `yaml:"name"`
	// Type is the resource type of Terraform's that pays, and Parts the
	// components of its mapping whose price is the charge's.
	Type  string   `yaml:"type"`
	Parts []string `yaml:"parts"`
	// Unless are attributes of Type and the values that rule the charge out.
	// One the plan does not state rules it out too.
	Unless map[string]string `yaml:"unless"`
	// Within is the type of the network the resource is in, which the plan must
	// hold: one it only names may have the free resource already. Beside, when
	// set, is a type the plan must hold for the rule to concern it.
	Within string `yaml:"within"`
	Beside string `yaml:"beside"`
	// Add is the free resource.
	Add FreeResource `yaml:"add"`
	// Pays starts the sentence that names the resource and the price, Lacks
	// says what the plan does not have, and Ends what adding it does.
	Pays  string `yaml:"pays"`
	Lacks string `yaml:"lacks"`
	Ends  string `yaml:"ends"`
	// Page is the provider's page the rule comes from, and Read the day it was
	// read.
	Page string `yaml:"page"`
	Read string `yaml:"read"`
	// Check is what a person looks at first, by its kind, as the end of the
	// sentence "Check first: ...".
	Check map[string]string `yaml:"check"`
}

// FreeResource is a resource its provider makes no charge for.
type FreeResource struct {
	Type string `yaml:"type"`
	// Also are the types of other providers of Terraform that make the same
	// resource, and state Settings by the same names.
	Also []string `yaml:"also"`
	// Settings are what makes the resource this one.
	Settings []FreeSetting `yaml:"settings"`
}

// FreeSetting is an attribute and the text to give it, with {region} for the
// Region of the resource that pays.
type FreeSetting struct {
	Path string `yaml:"path"`
	To   string `yaml:"to"`
	// Names says that a resource of the type is this one by what this setting
	// holds. One rule has one such setting.
	Names bool `yaml:"names"`
}

// In is the text of the setting in a Region.
func (s FreeSetting) In(region string) string {
	return strings.ReplaceAll(s.To, "{region}", region)
}

// Naming is the setting that tells the resource from another of its type.
func (r FreeResource) Naming() FreeSetting {
	return r.Settings[slices.IndexFunc(r.Settings, func(s FreeSetting) bool { return s.Names })]
}

type avoidableFile struct {
	Schema string      `yaml:"schema"`
	Rules  []Avoidable `yaml:"rules"`
}

// freeText is the text a setting of a free resource can take, a Region's name
// in place of {region}.
var freeText = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/{}-]{0,55}$`)

// ReadAvoidable reads the rules of files. It answers none when files has no
// such file.
func ReadAvoidable(files fs.FS) ([]Avoidable, error) {
	text, err := fs.ReadFile(files, AvoidableRules)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	var file avoidableFile
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("%s: %w", AvoidableRules, err)
	}
	if file.Schema != avoidableSchema {
		return nil, fmt.Errorf("%s: schema is %q, and this release reads %s", AvoidableRules, file.Schema, avoidableSchema)
	}
	named := map[string]bool{}
	for _, rule := range file.Rules {
		if why := rule.unsound(); why != "" || named[rule.Name] {
			return nil, fmt.Errorf("%s: rule %q %s", AvoidableRules, rule.Name, cmp.Or(why, "is there twice"))
		}
		named[rule.Name] = true
	}
	return file.Rules, nil
}

// unsound says what a rule lacks by itself.
func (a Avoidable) unsound() string {
	naming := 0
	for _, setting := range a.Add.Settings {
		if !cheaperPath.MatchString(setting.Path) || !freeText.MatchString(setting.To) {
			return "needs each setting to be an attribute and a text to give it"
		}
		if setting.Names {
			naming++
		}
	}
	switch {
	case !usageName.MatchString(a.Name) || !typeName.MatchString(a.Type) || len(a.Parts) == 0:
		return "needs a name in lower-case words joined by _, a resource type and its parts"
	case !typeName.MatchString(a.Within) || !typeName.MatchString(a.Add.Type):
		return "needs the type of the network it is within, and that of the resource to add"
	case naming != 1:
		return "needs one setting that names the resource to add"
	case !cheaperPage.MatchString(a.Page) || !dated(a.Read):
		return "needs the https url of the provider's page and the day it was read"
	case !cheaperSentence.MatchString(a.Pays) || strings.HasSuffix(a.Pays, "."):
		return "needs pays, the start of a sentence"
	}
	for _, sentence := range []string{a.Lacks, a.Ends} {
		if !cheaperSentence.MatchString(sentence) || !strings.HasSuffix(sentence, ".") {
			return "needs lacks and ends, each a sentence"
		}
	}
	for kind, words := range a.Check {
		if !slices.Contains(avoidableChecks, kind) || !cheaperSentence.MatchString(words) || !strings.HasSuffix(words, ".") {
			return "needs each check to be one a report knows, and the end of a sentence"
		}
	}
	return ""
}

// checkAvoidable refuses a rule whose types, attributes or parts the schema or
// the mapping of the type that pays do not have. The parts are read only where
// the set holds that mapping.
func (s *Set) checkAvoidable(rule Avoidable, provider string, schema schemaFile) error {
	text := map[string]string{}
	for path := range rule.Unless {
		text[path] = rule.Type
	}
	for _, setting := range rule.Add.Settings {
		text[setting.Path] = rule.Add.Type
	}
	for path, of := range text {
		if schema.Types[of].Paths[path] != "string" {
			return fmt.Errorf("reads %q, which is no text attribute of %s", path, of)
		}
	}
	for _, of := range []string{rule.Within, cmp.Or(rule.Beside, rule.Within)} {
		if _, free := s.free[freeKey(provider, of)]; !free && !s.prices(of) {
			return fmt.Errorf("names %s, which no mapping knows", of)
		}
	}
	for _, m := range s.byType {
		if m.Type != rule.Type || len(m.Components) == 0 {
			continue
		}
		return Cheaper{Parts: rule.Parts}.partsOf(m)
	}
	return nil
}
