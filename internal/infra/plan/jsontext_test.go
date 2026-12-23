package plan

import (
	"fmt"
	"strings"
	"testing"
)

// TestATextOfJSONReadsAsBlocks reads the size of a Batch job out of the text a
// plan holds it in, in the forms people write it, and keeps nothing else.
func TestATextOfJSONReadsAsBlocks(t *testing.T) {
	const size = `"resourceRequirements": [{"type": "MEMORY", "value": "2048"}, {"type": "VCPU", "value": "0.5"}, {"type": "GPU", "value": "1"}]`
	for name, c := range map[string]struct{ text, unknown, vcpu, storage string }{
		"a size":             {`{"image": "a", "environment": [{"name": "PASSWORD", "value": "never-shown"}], ` + size + `, "ephemeralStorage": {"sizeInGiB": 30}}`, `{}`, "0.5", "30"},
		"a number as a text": {`{` + size + `, "ephemeralStorage": {"sizeInGiB": "30"}}`, `{}`, "0.5", "30"},
		"names in any case":  {strings.ReplaceAll(`{`+size+`}`, "resourceRequirements", "ResourceRequirements"), `{}`, "0.5", "not set"},
		"no size":            {`{"image": "a"}`, `{}`, "not set", "not set"},
		"null":               {`null`, `{}`, "not set", "not set"},
		"no JSON":            {`{"image": `, `{}`, "not known", "not known"},
		"a list":             {`[1, 2]`, `{}`, "not set", "not set"},
		"known after apply":  {"", `{"container_properties": true}`, "not known", "not known"},
	} {
		value := fmt.Sprintf("%q", c.text)
		if c.text == "" {
			value = "null"
		}
		p, err := Parse(fmt.Appendf(nil, `{"format_version": "1.2", "resource_changes": [{"address": "aws_batch_job_definition.a", "mode": "managed", "type": "aws_batch_job_definition", "name": "a",
			"provider_name": "registry.terraform.io/hashicorp/aws", "change": {"actions": ["create"], "before": null, "after": {"name": "a", "container_properties": %s}, "after_unknown": %s}}]}`, value, c.unknown))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		after := p.Resources[0].After
		for path, want := range map[string]string{
			"container_properties[0].vcpu[0].value":                    c.vcpu,
			"container_properties[0].ephemeral_storage[0].size_in_gib": c.storage,
		} {
			v, err := after.Get(path)
			got := fmt.Sprint(v.Raw)
			switch {
			case err != nil:
				t.Fatal(err)
			case v.State == Unknown:
				got = "not known"
			case v.State == Null:
				got = "not set"
			}
			if got != want {
				t.Errorf("%s: %s is %s, want %s", name, path, got, want)
			}
		}
		if kept := fmt.Sprint(after.value); strings.Contains(kept, "never-shown") || strings.Contains(kept, "PASSWORD") {
			t.Errorf("%s: the plan keeps the environment of the container: %s", name, kept)
		}
	}
}
