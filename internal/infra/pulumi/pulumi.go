// Package pulumi holds the tables that say which resource type of Terraform,
// Azure or CloudFormation each type of a Pulumi provider makes, and what Pulumi
// calls its attributes. scripts/infra-pulumi writes them from what Pulumi
// publishes with each provider.
package pulumi

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Schema is the version of the format of a table.
const Schema = "costroid.pulumi/v1"

// Table is what one Pulumi provider makes.
type Table struct {
	Schema string `json:"schema"`
	// Package and Version are Pulumi's name of the provider and its version,
	// as aws 7.58.0.
	Package string `json:"package"`
	Version string `json:"version"`
	// Of is the provider whose types it makes, as hashicorp/aws.
	Of string `json:"of"`
	// Upstream is the version of that provider Pulumi made its own from, empty
	// for one that calls the cloud itself.
	Upstream string `json:"upstream,omitempty"`
	// Missing are the types a mapping reads or a list of free types names that
	// Pulumi's provider does not have.
	Missing []string `json:"missing"`
	// Types are by Pulumi's names, as aws:ec2/instance:Instance.
	Types map[string]Type `json:"types"`
	// Before are the names some types had once, which a state may still hold.
	Before map[string]string `json:"before,omitempty"`
}

// Type is one resource type of Pulumi.
type Type struct {
	// As is the type that makes the same thing, as aws_instance. The end of
	// one of Azure's in braces is a property of Pulumi's that names it, as
	// Microsoft.Network/dnsZones/{recordType}.
	As string `json:"as"`
	// Kinds are the attributes that turn a charge on for a free type, which
	// the schema of the mappings leaves out, and what each holds.
	Kinds map[string]string `json:"kinds,omitempty"`
	// Names are what Pulumi calls the attributes that Name does not answer
	// for, by their paths, as ebs_block_device[].kms_key_id.
	Names map[string]string `json:"names,omitempty"`
	// One are the lists of which Pulumi takes the only item by itself.
	One []string `json:"one,omitempty"`
	// Computed are the attributes the provider fills in where a program leaves
	// them out.
	Computed []string `json:"computed,omitempty"`
	// Absent are the attributes Pulumi's type does not have.
	Absent []string `json:"absent,omitempty"`
}

//go:embed tables
var tables embed.FS

// Read reads the table of a provider, by Pulumi's name of it.
func Read(name string) (*Table, error) {
	name = "tables/" + name + ".json"
	text, err := tables.ReadFile(name)
	if err != nil {
		return nil, err
	}
	table := &Table{}
	if err := json.Unmarshal(text, table); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if table.Schema != Schema {
		return nil, fmt.Errorf("%s: schema is %q, and this release reads %s", name, table.Schema, Schema)
	}
	return table, nil
}

// Name is what Pulumi calls an attribute of Terraform by its rule: the words
// run together, each after the first with a capital, and a list in the plural.
func Name(attribute string, many bool) string {
	start := len(attribute) - len(strings.TrimLeft(attribute, "_"))
	words := strings.Split(attribute[start:], "_")
	for n, word := range words {
		if n > 0 && word != "" {
			words[n] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	name := attribute[:start] + strings.Join(words, "")
	if many {
		return plural(name)
	}
	return name
}

var (
	// isPlural is the end of a name that is the plural already.
	isPlural = regexp.MustCompile(`(?:[^su]s|data)$`)
	// hisses is the end of a name whose plural has a syllable more.
	hisses = regexp.MustCompile(`(?:s|x|z|ch|sh)$`)
	// changesY is the end of a name whose y becomes ie.
	changesY = regexp.MustCompile(`[^aeiou]y$`)
)

func plural(name string) string {
	switch {
	case isPlural.MatchString(name):
		return name
	case hisses.MatchString(name):
		return name + "es"
	case changesY.MatchString(name):
		return strings.TrimSuffix(name, "y") + "ies"
	}
	return name + "s"
}

// module is a type's module with the file of Pulumi's code it is in.
var module = regexp.MustCompile(`^([a-z][A-Za-z0-9_-]*:[A-Za-z0-9_.-]+)/[A-Za-z0-9_./-]+(:[A-Za-z0-9_]+)`)

// Short is a type as Pulumi's command prints it, aws:ec2:Instance of
// aws:ec2/instance:Instance. What follows the type stays.
func Short(token string) string { return module.ReplaceAllString(token, "$1$2") }

var run = regexp.MustCompile(`[A-Z0-9]{2,}(?:s(?:[A-Z0-9]|$))?`)

// NativeName is what Pulumi calls a property of CloudFormation: its first
// letter small, and of a run of capitals only the first left, as dbInstanceClass
// of DBInstanceClass.
func NativeName(property string) string {
	var out strings.Builder
	for rest := property; rest != ""; {
		at := run.FindStringIndex(rest)
		if at == nil {
			out.WriteString(rest)
			break
		}
		word := strings.TrimRight(rest[at[0]:at[1]], "s")
		end := at[0] + len(word)
		switch {
		case strings.HasSuffix(rest[at[0]:at[1]], "s"):
		case strings.Contains(rest[at[0]:at[1]], "s"):
			// The capital after an s of a plural starts the next word.
			end = at[0] + strings.Index(rest[at[0]:at[1]], "s")
		case end < len(rest):
			// The last capital of the run starts the next word.
			end--
		}
		out.WriteString(rest[:at[0]+1] + strings.ToLower(rest[at[0]+1:end]))
		rest = rest[end:]
	}
	name := out.String()
	if name == "" {
		return name
	}
	return strings.ToLower(name[:1]) + name[1:]
}
