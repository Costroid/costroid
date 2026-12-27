package estimate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

// withoutImages is the plan without the machine images it read. A redacted
// plan, a change set and a preview hold none, so a test that prices one of them
// beside the whole plan compares it with this. The plan is answered as it is
// where it read no image.
func withoutImages(t testing.TB, data []byte) []byte {
	return withoutRead(t, data, "aws_ami")
}

// withoutWhatItRead is the plan without the images and the Regions it read.
// A redacted plan holds none of what its data sources answered.
func withoutWhatItRead(t testing.TB, data []byte) []byte {
	return withoutRead(t, data, "aws_ami", "aws_region")
}

// withoutRead is the plan without what the data sources of these types answered.
func withoutRead(t testing.TB, data []byte, types ...string) []byte {
	t.Helper()
	if !slices.ContainsFunc(types, func(kind string) bool { return bytes.Contains(data, []byte(`"`+kind+`"`)) }) {
		return data
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var doc map[string]any
	if err := decoder.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	state, _ := doc["prior_state"].(map[string]any)
	doc["prior_state"] = dropRead(state, types)
	text, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// dropRead is the value without the resources of these types in any list of it.
func dropRead(value any, types []string) any {
	switch value := value.(type) {
	case map[string]any:
		for key, inner := range value {
			value[key] = dropRead(inner, types)
		}
	case []any:
		kept := []any{}
		for _, inner := range value {
			if one, _ := inner.(map[string]any); !slices.Contains(types, fmt.Sprint(one["type"])) {
				kept = append(kept, dropRead(inner, types))
			}
		}
		return kept
	}
	return value
}
