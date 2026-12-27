package estimate

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// changed is a golden plan with other settings, and what its resources then use.
type changed struct {
	golden string
	// set holds values by the address of a resource and the path of the setting,
	// as aws_x.a|disk.0.size. A null takes the setting out.
	set map[string]string
	// usage is the usage file's resources, and the golden's own when empty.
	usage string
	// at is the month, as 2027-03, and the goldens' own when empty.
	at string
	// want holds the parts of each address that the case is of, and their
	// quantities: "vcpus 1488, memory 5952". A part that is not there has "-".
	want map[string]string
}

// setAt writes a value at a path, and makes the objects and the lists that lead
// to it.
func setAt(value any, path []string, to any) any {
	if len(path) == 0 {
		return to
	}
	if n, err := strconv.Atoi(path[0]); err == nil {
		list, _ := value.([]any)
		for len(list) <= n {
			list = append(list, map[string]any{})
		}
		list[n] = setAt(list[n], path[1:], to)
		return list
	}
	object, ok := value.(map[string]any)
	if !ok {
		object = map[string]any{}
	}
	if to == nil && len(path) == 1 {
		delete(object, path[0])
	} else {
		object[path[0]] = setAt(object[path[0]], path[1:], to)
	}
	return object
}

// checkChanged prices each plan and holds the parts it names to their
// quantities.
func checkChanged(t *testing.T, cases map[string]changed) {
	t.Helper()
	f := newFixture(t)
	for name, c := range cases {
		dir := filepath.Join("testdata", "plans", c.golden)
		doc := readDocument(t, dir)
		for at, text := range c.set {
			address, path, _ := strings.Cut(at, "|")
			decoder := json.NewDecoder(strings.NewReader(text))
			decoder.UseNumber()
			var to any
			if err := decoder.Decode(&to); err != nil {
				t.Fatalf("%s: %s: %v", name, at, err)
			}
			change, steps := changeAt(t, doc, address), strings.Split(path, ".")
			change["after"] = setAt(change["after"], steps, to)
			if unknown, ok := change["after_unknown"].(map[string]any); ok {
				delete(unknown, steps[0])
			}
		}
		data, err := json.Marshal(map[string]any(doc))
		if err != nil {
			t.Fatal(err)
		}
		o := Options{Mappings: f.mappings, Usage: usageOf(t, dir), Bundle: f.bundle, At: estimatetest.At}
		if c.usage != "" {
			if o.Usage, err = usage.Parse([]byte("version: 1\nresources:\n  " + c.usage + "\n")); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		if c.at != "" {
			if o.At, err = time.Parse("2006-01", c.at); err != nil {
				t.Fatal(err)
			}
		}
		result := estimateWith(t, o, data)
		for address, want := range c.want {
			resource, got := resourceOf(t, result, address), map[string]string{}
			for _, part := range resource.After {
				got[part.Component] = part.Quantity.String()
			}
			for text := range strings.SplitSeq(want, ", ") {
				space := strings.LastIndex(text, " ")
				part, quantity := text[:space], strings.TrimPrefix(text[space+1:], "-")
				if got[part] != quantity {
					t.Errorf("%s: %s uses %q of %s, want %q; it has %v and leaves out %v", name, address, got[part], part, quantity, got, leftOutOf(resource))
				}
			}
		}
	}
}
