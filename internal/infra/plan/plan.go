// Package plan reads the JSON that `terraform show -json` and `tofu show
// -json` write of a saved plan: the resources it changes, each with its
// attributes before and after, and which of them are not known until apply.
package plan

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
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
	// Partial says the plan is not the whole change: Terraform stated it
	// incomplete or errored, or deferred some of its changes.
	Partial bool
	// Timestamp is when the plan was made, zero when it states none or a
	// time that does not read.
	Timestamp time.Time
	// Resources are the managed resources the plan names, in its order.
	Resources []Resource

	providers map[string]provider
	variables map[string]any
	// configured maps a resource's configuration address to the key of the
	// provider configuration it uses.
	configured map[string]string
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

	configAddress string
}

// Deletes says the change leaves the resource gone: deleted, or forgotten,
// which leaves it running outside this configuration.
func (r Resource) Deletes() bool {
	return len(r.Actions) == 1 && (r.Actions[0] == "delete" || r.Actions[0] == "forget")
}

// Creates says the resource did not exist before the change.
func (r Resource) Creates() bool {
	return len(r.Actions) == 1 && r.Actions[0] == "create"
}

type provider struct {
	fullName string
	region   expression
}

type expression struct {
	ConstantValue any      `json:"constant_value"`
	References    []string `json:"references"`
}

// document is the part of the plan's JSON this package reads. Every other
// key is ignored: both programs add keys from one release to the next.
type document struct {
	FormatVersion    string           `json:"format_version"`
	TerraformVersion string           `json:"terraform_version"`
	Timestamp        string           `json:"timestamp"`
	Complete         *bool            `json:"complete"`
	Errored          bool             `json:"errored"`
	ResourceChanges  []resourceChange `json:"resource_changes"`
	DeferredChanges  []any            `json:"deferred_changes"`
	Variables        map[string]struct {
		Value any `json:"value"`
	} `json:"variables"`
	Configuration struct {
		ProviderConfig map[string]struct {
			FullName    string `json:"full_name"`
			Expressions struct {
				Region expression `json:"region"`
			} `json:"expressions"`
		} `json:"provider_config"`
		RootModule module `json:"root_module"`
	} `json:"configuration"`
}

type module struct {
	Resources []struct {
		Address           string `json:"address"`
		ProviderConfigKey string `json:"provider_config_key"`
	} `json:"resources"`
	ModuleCalls map[string]struct {
		Module module `json:"module"`
	} `json:"module_calls"`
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
// any other, naming the version.
func Parse(data []byte) (*Plan, error) {
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("the plan is over %d bytes", MaxBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var doc document
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("the plan is not the JSON of terraform show -json: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("the plan holds more than one JSON value: give the output of one terraform show -json")
	}
	major, _, _ := strings.Cut(doc.FormatVersion, ".")
	if major != "1" {
		if doc.FormatVersion == "" {
			return nil, errors.New("the plan states no format_version: give the output of terraform show -json for a saved plan")
		}
		return nil, fmt.Errorf("the plan's format_version is %q, and this release reads 1.x", doc.FormatVersion)
	}
	p := &Plan{
		FormatVersion: doc.FormatVersion,
		Version:       doc.TerraformVersion,
		Partial:       doc.Complete != nil && !*doc.Complete || doc.Errored || len(doc.DeferredChanges) > 0,
		providers:     map[string]provider{},
		variables:     map[string]any{},
		configured:    map[string]string{},
	}
	for key, config := range doc.Configuration.ProviderConfig {
		p.providers[key] = provider{fullName: config.FullName, region: config.Expressions.Region}
	}
	for name, variable := range doc.Variables {
		p.variables[name] = variable.Value
	}
	if stamp, err := time.Parse(time.RFC3339, doc.Timestamp); err == nil {
		p.Timestamp = stamp.UTC()
	}
	p.configure("", doc.Configuration.RootModule, 0)
	for _, change := range doc.ResourceChanges {
		if change.Mode != "managed" {
			continue
		}
		p.Resources = append(p.Resources, Resource{
			Address:       change.Address,
			Type:          change.Type,
			Provider:      source(change.ProviderName),
			Actions:       change.Change.Actions,
			Before:        Object{value: change.Change.Before, sensitive: change.Change.BeforeSensitive},
			After:         Object{value: change.Change.After, unknown: change.Change.AfterUnknown, sensitive: change.Change.AfterSensitive},
			configAddress: configAddress(change.Address),
		})
	}
	return p, nil
}

// maxModuleDepth bounds the module calls configure follows.
const maxModuleDepth = 64

// configure records, for each resource the configuration declares, the
// provider configuration it uses.
func (p *Plan) configure(prefix string, m module, depth int) {
	if depth > maxModuleDepth {
		return
	}
	for _, r := range m.Resources {
		p.configured[prefix+r.Address] = r.ProviderConfigKey
	}
	for name, call := range m.ModuleCalls {
		p.configure(prefix+"module."+name+".", call.Module, depth+1)
	}
}

// instanceKey matches the instance key of each step of an address, as [0] or
// ["a"], which the configuration's addresses do not carry.
var instanceKey = regexp.MustCompile(`\[(?:[0-9]+|"(?:[^"\\]|\\.)*")\]`)

func configAddress(address string) string {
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

// Region is the region the provider configuration of r states: a constant, or
// a variable the plan states the value of. An error says why it is not known.
func (p *Plan) Region(r Resource) (string, error) {
	var candidates []provider
	if key, ok := p.configured[r.configAddress]; ok {
		if config, ok := p.providers[key]; ok {
			candidates = append(candidates, config)
		}
	}
	if len(candidates) == 0 {
		for _, config := range p.providers {
			if source(config.fullName) == r.Provider {
				candidates = append(candidates, config)
			}
		}
	}
	if len(candidates) != 1 {
		return "", fmt.Errorf("the plan names %d configurations of provider %s, and does not say which one %s uses", len(candidates), r.Provider, r.Address)
	}
	region := candidates[0].region
	if text, ok := region.ConstantValue.(string); ok && text != "" {
		return text, nil
	}
	for _, reference := range region.References {
		name, found := strings.CutPrefix(reference, "var.")
		if !found {
			continue
		}
		if text, ok := p.variables[name].(string); ok && text != "" {
			return text, nil
		}
	}
	return "", fmt.Errorf("the provider configuration of %s states its region in a way the plan does not resolve: set region to a constant or a variable", r.Address)
}

// Object is a resource's attributes on one side of the change.
type Object struct {
	value, unknown, sensitive any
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
}

// maxPathSteps bounds a path's steps.
const maxPathSteps = 32

// Get reads the attribute at path, written as root_block_device[0].volume_size.
// A path the attributes do not hold reads as Null, a value under one known
// only after apply as Unknown, and a malformed path as an error.
func (o Object) Get(path string) (Value, error) {
	steps, err := parsePath(path)
	if err != nil {
		return Value{}, err
	}
	value, unknown, sensitive := o.value, o.unknown, o.sensitive
	for _, step := range steps {
		if unknown == true {
			return Value{State: Unknown, Sensitive: sensitive == true}, nil
		}
		value, unknown, sensitive = descend(value, step), descend(unknown, step), descend(sensitive, step)
	}
	switch {
	case unknown == true:
		return Value{State: Unknown, Sensitive: sensitive == true}, nil
	case value == nil:
		return Value{State: Null}, nil
	}
	return Value{State: Known, Raw: value, Sensitive: marked(sensitive)}, nil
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

var pathStep = regexp.MustCompile(`^([a-z_][a-z0-9_]*)((?:\[[0-9]{1,6}\])*)$`)

func parsePath(path string) ([]step, error) {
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
