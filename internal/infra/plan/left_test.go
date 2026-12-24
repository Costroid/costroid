package plan

import (
	"encoding/json"
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/mappings"
)

// first is a place in the path of an attribute, which a schema writes as [].
var first = regexp.MustCompile(`\.0(\.|$)`)

// attributes are those of each type in the schemas of the providers, with their
// kinds.
func attributes(t *testing.T) map[string]map[string]string {
	t.Helper()
	paths := map[string]map[string]string{}
	for _, provider := range []string{"aws", "azure", "google"} {
		text, err := fs.ReadFile(mappings.Files, provider+"/schema.json")
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Types map[string]struct {
				Paths map[string]string `json:"paths"`
			} `json:"types"`
		}
		if err := json.Unmarshal(text, &schema); err != nil {
			t.Fatal(err)
		}
		for name, of := range schema.Types {
			paths[name] = of.Paths
		}
	}
	return paths
}

// TestLeftRulesNameWhatTheProvidersHave holds each rule to the attributes that
// the providers' schemas have, and to a source.
func TestLeftRulesNameWhatTheProvidersHave(t *testing.T) {
	rules, err := leftRules()
	if err != nil {
		t.Fatal(err)
	}
	paths := attributes(t)
	names := map[string]bool{}
	for _, rule := range rules {
		if rule.Name == "" || names[rule.Name] || !strings.HasSuffix(rule.Reason, ".") || len(rule.Types) == 0 || len(rule.Sources) == 0 {
			t.Errorf("rule %q needs a name of its own, a reason in whole sentences, a type and a source", rule.Name)
		}
		names[rule.Name] = true
		for _, source := range rule.Sources {
			if !strings.HasPrefix(source.URL, "https://") || source.Retrieved == "" || source.For == "" || source.Quote == "" {
				t.Errorf("rule %s: the source %s lacks its day, its use or its quote", rule.Name, source.URL)
			}
		}
		for _, of := range rule.Types {
			if paths[of.Type] == nil {
				t.Errorf("rule %s: no schema has the type %s", rule.Name, of.Type)
			}
			for _, conditions := range []map[string]string{of.When, of.Unless} {
				for path := range conditions {
					if paths[of.Type][first.ReplaceAllString(path, "[]$1")] == "" {
						t.Errorf("rule %s: %s has no attribute %s", rule.Name, of.Type, path)
					}
				}
			}
		}
	}
}

// TestSettingsThatKeepAVolumeAreOnesTheProvidersHave does it for the blocks of a
// server and the types that skip their destroy.
func TestSettingsThatKeepAVolumeAreOnesTheProvidersHave(t *testing.T) {
	paths := attributes(t)
	for server, blocks := range outlasting {
		for _, l := range blocks {
			for path, as := range l.of {
				if paths[server][l.block+"[]."+first.ReplaceAllString(path, "[]$1")] == "" || paths[l.as][as] == "" {
					t.Errorf("%s: %s of %s is no %s of %s", server, path, l.block, as, l.as)
				}
			}
		}
	}
	for _, kind := range skipsDestroy {
		if paths[kind]["skip_destroy"] == "" {
			t.Errorf("%s has no skip_destroy", kind)
		}
	}
}
