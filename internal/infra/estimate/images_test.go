package estimate

import (
	"bytes"
	"encoding/json"
	"testing"
)

// withoutImages is the plan without the machine images it read. A redacted
// plan, a change set and a preview hold none, so a test that prices one of them
// beside the whole plan compares it with this. The plan is answered as it is
// where it read no image.
func withoutImages(t testing.TB, data []byte) []byte {
	t.Helper()
	if !bytes.Contains(data, []byte(`"aws_ami"`)) {
		return data
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var doc map[string]any
	if err := decoder.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	state, _ := doc["prior_state"].(map[string]any)
	doc["prior_state"] = letGoOfImages(state)
	text, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// letGoOfImages is the value without the images in any list of it.
func letGoOfImages(value any) any {
	switch value := value.(type) {
	case map[string]any:
		for key, inner := range value {
			value[key] = letGoOfImages(inner)
		}
	case []any:
		kept := []any{}
		for _, inner := range value {
			if one, _ := inner.(map[string]any); one["type"] != "aws_ami" {
				kept = append(kept, letGoOfImages(inner))
			}
		}
		return kept
	}
	return value
}
