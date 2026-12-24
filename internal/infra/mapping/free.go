package mapping

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/infra/plan"
)

// FreeTypes is the file of a provider's directory that lists the resource
// types with no charge of their own: those the provider charges nothing for,
// such as an Azure virtual network, and those billed as part of another
// resource, such as a Cloud SQL database on its instance.
const FreeTypes = "free.yaml"

// LogicalProviders is the file, beside the providers' directories, that lists
// the providers whose resources exist in Terraform's state or on the machine
// that runs it and in no cloud, such as hashicorp/random. Every type of theirs
// is free.
const LogicalProviders = "logical.yaml"

// logicalFile is the file LogicalProviders names.
type logicalFile struct {
	Schema    string `yaml:"schema"`
	Providers []struct {
		Provider string `yaml:"provider"`
		Source   Source `yaml:"source"`
	} `yaml:"providers"`
}

var providerName = regexp.MustCompile(`^[a-z0-9-]+/[a-z0-9-]+$`)

// freeFile is the file FreeTypes names.
type freeFile struct {
	Schema          string      `yaml:"schema"`
	Provider        string      `yaml:"provider"`
	ProviderVersion string      `yaml:"provider_version"`
	Groups          []freeGroup `yaml:"groups"`
}

// freeGroup is the types one page says are free, or, with PartOf, are billed
// on a resource of the type it names, which a mapping prices. Unless names
// the attributes that turn a charge on: one alone does at any value that is
// not empty, one written as path=value only at that value, and one written as
// path~text at a value that holds the text. A mapping may price a type of the
// group as well: it then prices the resources with such a charge, which are
// named as not priced otherwise. Beta says that only the provider's beta has
// the types, so the schema check looks for them in no schema.
type freeGroup struct {
	Source Source   `yaml:"source"`
	Beta   bool     `yaml:"beta"`
	PartOf string   `yaml:"part_of"`
	Unless []string `yaml:"unless"`
	Types  []string `yaml:"types"`
}

// Free is why a resource type has no charge of its own.
type Free struct {
	Source Source
	// PartOf, when set, is the type of the resource that pays for it.
	PartOf string
	unless []string
}

// Always says no attribute turns a charge on for the type.
func (f Free) Always() bool { return len(f.unless) == 0 }

// Charged says which attribute turns a charge on for a resource with these
// attributes, as "log_config is set", "tier is Advanced" when only one value
// does, or "arn holds :event-bus/". It answers "" when none does. One known only after apply is one
// the provider fills in, and turns nothing on.
func (f Free) Charged(object plan.Object) string {
	for _, name := range f.unless {
		path, only, oneValue := strings.Cut(name, "=")
		path, part, holds := strings.Cut(path, "~")
		value, err := object.Get(path)
		if err != nil || value.State != plan.Known {
			continue
		}
		if oneValue {
			if value.Raw == only {
				return path + " is " + only
			}
			continue
		}
		if holds {
			if text, _ := value.Raw.(string); strings.Contains(text, part) {
				return path + " holds " + part
			}
			continue
		}
		switch raw := value.Raw.(type) {
		case bool:
			if !raw {
				continue
			}
		case string:
			if raw == "" || raw == "None" {
				continue
			}
		case []any:
			if len(raw) == 0 {
				continue
			}
		case map[string]any:
			if len(raw) == 0 {
				continue
			}
		}
		return path + " is set"
	}
	return ""
}

// Waits says which attribute that turns a charge on is not known until apply
// though the configuration gives it a value, as refers tells of a path. It
// answers "" when none is. A value that turns a charge on only by a text it
// holds does not wait: most of those are the ARN of a resource in the same
// plan, and few of them hold the text.
func (f Free) Waits(object plan.Object, refers func(path string) bool) string {
	for _, name := range f.unless {
		path, _, _ := strings.Cut(name, "=")
		if strings.Contains(path, "~") {
			continue
		}
		if value, err := object.Get(path); err == nil && value.State == plan.Unknown && refers(path) {
			return path
		}
	}
	return ""
}

// TakenOut says which attribute that turns a charge on the change takes out,
// where the cloud does not say whether its value stays. It answers "" when
// none is.
func (f Free) TakenOut(object plan.Object) string {
	for _, name := range f.unless {
		path, _, _ := strings.Cut(name, "=")
		path, _, _ = strings.Cut(path, "~")
		if value, err := object.Get(path); err == nil && value.TakenOut {
			return path
		}
	}
	return ""
}

var typeName = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)+$`)

// Free answers why a resource type has no charge of its own, and whether it
// has none, as every type of a provider that makes nothing in a cloud.
func (s *Set) Free(provider, resourceType string) (Free, bool) {
	if free, ok := s.free[freeKey(provider, resourceType)]; ok {
		return free, true
	}
	free, ok := s.logical[provider]
	return free, ok
}

// readLogical adds the providers of LogicalProviders to the set, when files
// has it.
func (s *Set) readLogical(files fs.FS) error {
	text, err := fs.ReadFile(files, LogicalProviders)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	var file logicalFile
	if err := decoder.Decode(&file); err != nil {
		return fmt.Errorf("%s: %w", LogicalProviders, err)
	}
	if file.Schema != Schema {
		return fmt.Errorf("%s: schema is %q, and this release reads %s", LogicalProviders, file.Schema, Schema)
	}
	for _, p := range file.Providers {
		if !providerName.MatchString(p.Provider) {
			return fmt.Errorf("%s: %q is not a provider, as hashicorp/random is", LogicalProviders, p.Provider)
		}
		if _, twice := s.logical[p.Provider]; twice {
			return fmt.Errorf("%s: lists %s twice", LogicalProviders, p.Provider)
		}
		if !validSource(p.Source) || p.Source.Quote == "" {
			return fmt.Errorf("%s: %s needs an https url, the day it was retrieved, what it is for and the words that say what the provider does", LogicalProviders, p.Provider)
		}
		s.logical[p.Provider] = Free{Source: p.Source}
	}
	return nil
}

// freeTypes says whose types a list of free types holds.
type freeTypes struct {
	file, provider, version string
	// payer is the provider of the types that part_of names.
	payer string
	// form is how the provider writes a type.
	form *regexp.Regexp
}

// AzapiFree is the list of the free types of Azure's API that no type of
// azurerm makes, as the azapi provider writes them.
const AzapiFree = "azure/azapi/free.yaml"

// azapiName is a type of Azure's API, or one of the azapi provider's own.
var azapiName = regexp.MustCompile(`^(Microsoft\.[A-Za-z0-9.]+(/[A-Za-z0-9]+)+|azapi_[a-z_]+)$`)

// CloudFormationFree is the list of the free types of CloudFormation that no
// type of the aws provider makes.
const CloudFormationFree = "aws/cloudformation/free.yaml"

// cloudFormationName is a type of a CloudFormation template.
var cloudFormationName = regexp.MustCompile(`^[A-Za-z0-9]+(::[A-Za-z0-9]+){2}$`)

// readFree adds the types of a list of free types to the set, when files has
// it. A type is listed once, with a page and the words that say so.
func (s *Set) readFree(files fs.FS, of freeTypes) error {
	name := of.file
	text, err := fs.ReadFile(files, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	var file freeFile
	if err := decoder.Decode(&file); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	switch {
	case file.Schema != Schema:
		return fmt.Errorf("%s: schema is %q, and this release reads %s", name, file.Schema, Schema)
	case file.Provider != of.provider || of.version != "" && file.ProviderVersion != of.version:
		return fmt.Errorf("%s: %s %s is not the provider of schema.json, %s %s", name, file.Provider, file.ProviderVersion, of.provider, of.version)
	case len(file.Groups) == 0:
		return fmt.Errorf("%s: lists no type", name)
	}
	for _, group := range file.Groups {
		if !validSource(group.Source) || group.Source.Quote == "" {
			return fmt.Errorf("%s: source %s needs an https url, the day it was retrieved, what it is for and the words that say the types have no charge of their own", name, group.Source.URL)
		}
		if group.Beta && (len(group.Unless) > 0 || file.Provider+"-beta" != betaProvider) {
			return fmt.Errorf("%s: source %s lists types of a beta provider, which only Google has and whose attributes are not checked", name, group.Source.URL)
		}
		if len(group.Types) == 0 {
			return fmt.Errorf("%s: source %s lists no type", name, group.Source.URL)
		}
		if _, mapped := s.byType[of.payer+" "+group.PartOf]; group.PartOf != "" && !mapped {
			return fmt.Errorf("%s: no mapping prices %s, which types are part of", name, group.PartOf)
		}
		for _, resourceType := range group.Types {
			key := freeKey(file.Provider, resourceType)
			if !of.form.MatchString(resourceType) {
				return fmt.Errorf("%s: %q is not a resource type", name, resourceType)
			}
			if _, twice := s.free[key]; twice {
				return fmt.Errorf("%s: lists %s twice", name, resourceType)
			}
			if _, mapped := s.byType[key]; mapped && len(group.Unless) == 0 {
				return fmt.Errorf("%s: %s is free here with no attribute that turns a charge on, and a mapping prices it", name, resourceType)
			}
			s.free[key] = Free{Source: group.Source, PartOf: group.PartOf, unless: group.Unless}
		}
	}
	return nil
}

// freeKey is the key of a type in the set's free types. Google's beta provider
// reads as Google's, and Azure reads the name of a type in any case.
func freeKey(provider, resourceType string) string {
	switch provider {
	case betaProvider:
		provider = "hashicorp/google"
	case plan.Azapi:
		resourceType = strings.ToLower(resourceType)
	}
	return provider + " " + resourceType
}
