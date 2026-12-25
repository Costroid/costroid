package estimate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

var (
	// conditionPath is an attribute a condition reads, and conditionText a
	// text it compares one with.
	conditionPath = regexp.MustCompile(`\b(?:attr|known)\("((?:[^"\\]|\\.)*)"`)
	conditionText = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)
	indexed       = regexp.MustCompile(`\[[0-9]+\]`)
	numbered      = regexp.MustCompile(` [0-9]+\b`)
	mappedType    = regexp.MustCompile(`(?m)^type: (\S+)$`)
	pathPart      = regexp.MustCompile(`([a-zA-Z_][a-zA-Z0-9_]*)|\[([0-9]+)\]|\["([^"]*)"\]`)
)

// changeOf is a resource's change as the plan's JSON writes it.
type changeOf struct {
	Address string `json:"address"`
	Change  struct {
		After   map[string]any `json:"after"`
		Unknown map[string]any `json:"after_unknown"`
	} `json:"change"`
}

// TestNoPartGoesWithoutALineWhenAValueWaitsForTheApply takes each resource of
// the golden plans, of every provider, and each attribute the conditions of
// its mapping read. It makes the value one that only the apply tells, then
// gives it each value the conditions compare with. A part the resource has
// with one of these must have a line, a price or a reason, while the value is
// not known: a part that depends on it is never left out in silence. The blocks
// of something the plan may not hold are the exception, as the volumes of an
// image: a plan that names one it did not read says nothing of them either.
func TestNoPartGoesWithoutALineWhenAValueWaitsForTheApply(t *testing.T) {
	// It reads every golden on one processor, so others take theirs meanwhile.
	t.Parallel()
	set, err := shipped()
	if err != nil {
		t.Fatal(err)
	}
	kinds := kindsOfAttributes(t)
	dirs, err := filepath.Glob(filepath.Join("testdata", "plans", "*", "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	tried := map[string]bool{}
	silent := map[string]string{}
	times := map[string]int{}
	for _, file := range dirs {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		p, err := plan.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		var raw struct {
			Changes []changeOf `json:"resource_changes"`
		}
		// A file of change sets holds more than one value, and no such key.
		if err := json.NewDecoder(bytes.NewReader(data)).Decode(&raw); err != nil {
			t.Fatal(err)
		}
		var stated *usage.File
		if text, err := os.ReadFile(filepath.Join(filepath.Dir(file), "usage.yaml")); err == nil {
			if stated, err = usage.Parse(text); err != nil {
				t.Fatal(err)
			}
		}
		for _, resource := range p.Resources {
			m, ok := set.Lookup(resource.Provider, resource.Type)
			n := slices.IndexFunc(raw.Changes, func(c changeOf) bool { return c.Address == resource.Address && c.Change.After != nil })
			if !ok || n < 0 || resource.Deletes() {
				continue
			}
			region, err := regionOf(p, resource, resource.After)
			if err != nil {
				continue
			}
			tried[m.Type] = true
			change := raw.Changes[n].Change
			paths, texts := conditionsOf(m)
			for _, path := range paths {
				if times[m.Type+" "+path]++; times[m.Type+" "+path] > 4/raceSlowdown {
					continue
				}
				names := func(object plan.Object, later bool) []string {
					in := input(p, stated, resource, object, region, 744, time.Date(2026, time.December, 15, 12, 0, 0, 0, time.UTC))
					in.HasLocalZone = func(string) bool { return true }
					top, _, _ := strings.Cut(strings.ReplaceAll(path, "[", "."), ".")
					configured, refers := in.Configured, in.Refers
					in.Configured = func(name string) bool { return name == top || configured(name) }
					stands := in.Stands
					in.Stands = func(name string, beside ...string) bool { return name == top || stands(name, beside...) }
					attribute := strings.SplitN(path, `["`, 2)[0]
					in.Refers = func(asked string) bool {
						if asked == attribute || later && strings.HasPrefix(asked, attribute) {
							return later
						}
						return refers(asked)
					}
					// Any of the values can follow, so what waits is no resource of
					// the plan.
					counts := in.RefCount
					in.RefCount = func(asked, resourceType string) int {
						if later && asked == attribute {
							return 0
						}
						return counts(asked, resourceType)
					}
					return linesOf(t, m, in)
				}
				lines := names(objectWith(t, change.After, change.Unknown, path, nil, true), true)
				for _, value := range valuesFor(change.After, path, kinds[m.Type][indexed.ReplaceAllString(path, "[]")], texts) {
					for _, part := range names(objectWith(t, change.After, change.Unknown, path, value, false), false) {
						if key := m.Type + " " + path + " " + part; !slices.Contains(lines, part) && silent[key] == "" {
							silent[key] = fmt.Sprintf("%s of %s, with %v", resource.Address, filepath.Base(filepath.Dir(file)), value)
						}
					}
				}
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(silent)) {
		t.Errorf("%s has no line when the value is not known: %s", key, silent[key])
	}
	files, err := fs.Glob(mappings.Files, "*/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	own, err := fs.Glob(mappings.Files, "azure/azapi/*/*.yaml")
	if err != nil || len(own) == 0 {
		t.Fatalf("no mapping of a type of Azure's own: %v", err)
	}
	files = append(files, own...)
	for _, file := range files {
		data, err := mappings.Files.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if name := mappedType.FindSubmatch(data); name != nil && !tried[string(name[1])] {
			t.Errorf("no golden plan holds a resource of %s", name[1])
		}
	}
}

// conditionsOf are the attributes the conditions of a mapping read, and the
// texts they compare them with.
func conditionsOf(m *mapping.Mapping) (paths, texts []string) {
	conditions := slices.Collect(maps.Values(m.Let))
	for _, c := range m.Components {
		conditions = append(conditions, c.When)
	}
	for _, entry := range m.NotPriced {
		conditions = append(conditions, entry.When)
	}
	for _, condition := range conditions {
		for _, match := range conditionPath.FindAllStringSubmatch(condition, -1) {
			paths = append(paths, strings.ReplaceAll(strings.ReplaceAll(match[1], `\"`, `"`), "[each]", "[0]"))
		}
		for _, match := range conditionText.FindAllStringSubmatch(condition, -1) {
			texts = append(texts, match[1])
		}
	}
	slices.Sort(paths)
	slices.Sort(texts)
	return slices.Compact(paths), slices.Compact(texts)
}

// linesOf names the components with a line: a price, or a reason for none. Those
// of blocks the plan may not hold are left aside.
func linesOf(t *testing.T, m *mapping.Mapping, in mapping.Input) []string {
	parts, err := m.Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, part := range parts {
		name, optional := part.Component, false
		for _, c := range m.Components {
			if c.Each != nil && c.Each.Optional && strings.HasPrefix(name, c.Each.Name) {
				optional = true
			}
			// The parts of the second block and on carry its number.
			if c.Each != nil && numbered.ReplaceAllString(name, "") == c.Name {
				name = c.Name
			}
			if slices.ContainsFunc(c.Tiers, func(tier mapping.Tier) bool { return tier.Name == name }) {
				name = c.Name
			}
		}
		if !optional {
			names = append(names, name)
		}
	}
	return names
}

// kindsOfAttributes are the kinds of each type's attributes, by path, as the
// providers' schemas state them.
func kindsOfAttributes(t *testing.T) map[string]map[string]string {
	kinds := map[string]map[string]string{}
	for _, provider := range []string{"aws", "azure", "azure/azapi", "google"} {
		data, err := mappings.Files.ReadFile(provider + "/schema.json")
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Types map[string]struct {
				Paths map[string]string `json:"paths"`
			} `json:"types"`
		}
		if err := json.Unmarshal(data, &schema); err != nil {
			t.Fatal(err)
		}
		for name, stated := range schema.Types {
			kinds[name] = stated.Paths
		}
	}
	return kinds
}

// valuesFor are the values to try for an attribute: the plan's own, and for
// a text, a number or a bool those the conditions tell apart.
func valuesFor(after map[string]any, path, kind string, texts []string) []any {
	var values []any
	if own := at(after, path); own != nil {
		values = append(values, own)
	}
	switch kind {
	case "bool":
		values = append(values, true, false)
	case "number":
		values = append(values, 0, 1, 100000)
	case "list", "map":
	default:
		for _, text := range texts {
			values = append(values, text)
		}
	}
	return values
}

func stepsOf(path string) []any {
	var steps []any
	for _, match := range pathPart.FindAllStringSubmatch(path, -1) {
		switch {
		case match[1] != "":
			steps = append(steps, match[1])
		case match[2] != "":
			n, _ := strconv.Atoi(match[2])
			steps = append(steps, n)
		default:
			steps = append(steps, match[3])
		}
	}
	return steps
}

func at(value any, path string) any {
	for _, step := range stepsOf(path) {
		switch key := step.(type) {
		case string:
			object, _ := value.(map[string]any)
			value = object[key]
		case int:
			list, _ := value.([]any)
			if key >= len(list) {
				return nil
			}
			value = list[key]
		}
	}
	return value
}

// with answers a copy of the value with what stands at the steps replaced,
// and the lists and objects on the way there made.
func with(value any, steps []any, to any) any {
	if len(steps) == 0 {
		return to
	}
	switch key := steps[0].(type) {
	case string:
		object, _ := value.(map[string]any)
		copied := maps.Clone(object)
		if copied == nil {
			copied = map[string]any{}
		}
		copied[key] = with(object[key], steps[1:], to)
		return copied
	case int:
		list, _ := value.([]any)
		copied := slices.Clone(list)
		for len(copied) <= key {
			copied = append(copied, nil)
		}
		copied[key] = with(copied[key], steps[1:], to)
		return copied
	}
	return value
}

func objectWith(t *testing.T, after, unknown map[string]any, path string, value any, later bool) plan.Object {
	steps := stepsOf(path)
	var mark any
	if later {
		mark = true
	}
	text, err := json.Marshal(map[string]any{"format_version": "1.2", "resource_changes": []any{map[string]any{
		"address": "aws_instance.a", "mode": "managed", "type": "aws_instance", "provider_name": "registry.terraform.io/hashicorp/aws",
		"change": map[string]any{"actions": []string{"create"}, "after": with(after, steps, value), "after_unknown": with(unknown, steps, mark)},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return p.Resources[0].After
}
