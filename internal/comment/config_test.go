package comment

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
)

func parseWarnings(t *testing.T, document string) (Config, string) {
	t.Helper()
	var output bytes.Buffer
	config, warnings, err := ParseConfig([]byte(document))
	if err != nil {
		t.Fatalf("%q: %v", document, err)
	}
	for _, warning := range warnings {
		output.WriteString(warning + "\n")
	}
	return config, output.String()
}

func TestConfigWarnsOnAReservedKeyAndStillReadsTheFile(t *testing.T) {
	config, output := parseWarnings(t, "catalog: 0.1.0\nbudget_owner: finance\ncomment:\n  show_cost: false\n")
	want := "costroid: warning: costroid.yml: catalog is reserved and not read yet, so it has no effect\n" +
		"costroid: warning: costroid.yml: budget_owner is reserved and not read yet, so it has no effect\n"
	if output != want {
		t.Fatalf("output:\n%s\nwant:\n%s", output, want)
	}
	if config.ShowCost {
		t.Fatal("a reserved key stopped show_cost from being read")
	}
}

func TestConfigNamesAnUnknownKeyAtAnyDepth(t *testing.T) {
	config, output := parseWarnings(t, "colour: blue\ncomment:\n  show_costs: false\n")
	want := "costroid: warning: costroid.yml: colour is not a key Costroid reads, so it has no effect\n" +
		"costroid: warning: costroid.yml: comment.show_costs is not a key Costroid reads, so it has no effect\n"
	if output != want {
		t.Fatalf("output:\n%s\nwant:\n%s", output, want)
	}
	if !config.ShowCost {
		t.Fatal("a misspelled key changed the setting")
	}
}

func TestConfigNeverPrintsAKeyThatCouldCarryAWorkflowCommand(t *testing.T) {
	_, output := parseWarnings(t, "\"x\\n::warning::forged\": 1\n")
	if strings.Contains(output, "::warning::") || strings.Count(output, "\n") != 1 {
		t.Fatalf("output:\n%s", output)
	}
	if !strings.Contains(output, "a key with characters outside") {
		t.Fatalf("output:\n%s", output)
	}
}

func TestConfigWithOnlyKnownKeysPrintsNothing(t *testing.T) {
	for _, document := range []string{"", "comment:\n  show_cost: true\n", "comment: {}\n", "# nothing\n"} {
		if _, output := parseWarnings(t, document); output != "" {
			t.Errorf("%q printed:\n%s", document, output)
		}
	}
}

// TestConfigKeysMatchTheSchema holds the parser to the published schema: every
// property it names is read or reserved, and the schema calls a key reserved
// exactly when the parser does.
func TestConfigKeysMatchTheSchema(t *testing.T) {
	var schema struct {
		Properties map[string]struct {
			Description string `json:"description"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(costroid.ConfigSchema, &schema); err != nil {
		t.Fatal(err)
	}
	if len(schema.Properties) != len(reservedKeys)+len(knownKeys[""]) {
		t.Fatalf("the schema names %d keys, the parser %d", len(schema.Properties), len(reservedKeys)+len(knownKeys[""]))
	}
	for key, property := range schema.Properties {
		reserved := strings.Contains(property.Description, "Reserved:")
		if reserved != reservedKeys[key] || (!reserved && !knownKeys[""][key]) {
			t.Errorf("%s: the schema says reserved %v, the parser %v", key, reserved, reservedKeys[key])
		}
	}
}

// TestOpportunitiesFollowTheRepositoryUntilTheFileSaysOtherwise reads
// comment.opportunities unset, set each way, and set to no switch.
func TestOpportunitiesFollowTheRepositoryUntilTheFileSaysOtherwise(t *testing.T) {
	for document, want := range map[string]struct {
		private, public bool
		warnings        int
	}{
		"":                                    {true, false, 0},
		"comment:\n":                          {true, false, 0},
		"comment:\n  show_cost: false\n":      {true, false, 0},
		"comment:\n  opportunities: true\n":   {true, true, 0},
		"comment:\n  opportunities: false\n":  {false, false, 0},
		"comment:\n  opportunities: yes\n":    {true, true, 1},
		"comment:\n  opportunities: maybe\n":  {false, false, 1},
		"comment:\n  opportunities: [true]\n": {false, false, 1},
	} {
		config, warnings, err := ParseConfig([]byte(document))
		if err != nil {
			t.Fatalf("%q: %v", document, err)
		}
		if private, public := config.OpportunitiesOn(true), config.OpportunitiesOn(false); private != want.private || public != want.public || len(warnings) != want.warnings {
			t.Errorf("%q: private %t, public %t, warnings %q; want %+v", document, private, public, warnings, want)
		}
	}
}

// TestCheaperSettingsAreOnUntilTheFileSaysOtherwise reads
// comment.cheaper_settings unset, set each way, with addresses to leave out,
// and off its form, which turns them all off with a warning.
func TestCheaperSettingsAreOnUntilTheFileSaysOtherwise(t *testing.T) {
	const data, search = "aws_ebs_volume.data", "module.search.aws_opensearch_domain.logs"
	on := "comment:\n  cheaper_settings: "
	for document, want := range map[string]struct {
		data, search bool
		warnings     int
	}{
		"":                                       {true, true, 0},
		"comment:\n":                             {true, true, 0},
		"comment:\n  show_cost: false\n":         {true, true, 0},
		on + "true\n":                            {true, true, 0},
		on + "false\n":                           {false, false, 0},
		on + "no\n":                              {false, false, 1},
		on + "maybe\n":                           {false, false, 1},
		on + "\n":                                {false, false, 1},
		on + "[aws_ebs_volume.data]\n":           {false, false, 1},
		on + "{}\n":                              {false, false, 1},
		on + "{except: []}\n":                    {true, true, 0},
		on + "{except: [aws_ebs_volume.data]}\n": {false, true, 0},
		on + "{except: [aws_ebs_volume]}\n":      {true, true, 0},
		on + "{except: [module.search.*]}\n":     {true, false, 0},
		on + "{except: [\"*\"]}\n":               {false, false, 0},
		on + "{except: [module.*.aws_opensearch_domain.logs]}\n":       {false, false, 1},
		on + "{except: aws_ebs_volume.data}\n":                         {false, false, 1},
		on + "{except: [3]}\n":                                         {false, false, 1},
		on + "{except: [\"\"]}\n":                                      {false, false, 1},
		on + "{except: [], more: 1}\n":                                 {false, false, 1},
		on + "{except: [" + strings.Repeat("a, ", maxExcept) + "a]}\n": {false, false, 1},
	} {
		config, warnings, err := ParseConfig([]byte(document))
		if err != nil {
			t.Fatalf("%q: %v", document, err)
		}
		if got := !config.CheaperLeftOut(data); got != want.data || !config.CheaperLeftOut(search) != want.search || len(warnings) != want.warnings || !config.ShowCost && !strings.Contains(document, "show_cost") {
			t.Errorf("%.80q: data %t, search %t, warnings %q; want %+v", document, got, !config.CheaperLeftOut(search), warnings, want)
		}
	}
}

// TestSuggestionsAreOffUntilTheFileAsksForThem reads comment.suggestions unset,
// set each way, and off its form, which leaves them off with a warning.
func TestSuggestionsAreOffUntilTheFileAsksForThem(t *testing.T) {
	for document, want := range map[string]struct {
		on       bool
		warnings int
	}{
		"":                                     {false, 0},
		"comment:\n":                           {false, 0},
		"comment:\n  cheaper_settings: true\n": {false, 0},
		"comment:\n  suggestions: true\n":      {true, 0},
		"comment:\n  suggestions: false\n":     {false, 0},
		"comment:\n  suggestions: yes\n":       {true, 1},
		"comment:\n  suggestions: 1\n":         {false, 1},
		"comment:\n  suggestions:\n":           {false, 1},
	} {
		config, warnings, err := ParseConfig([]byte(document))
		if err != nil || config.Suggestions != want.on || len(warnings) != want.warnings || !config.ShowCost {
			t.Errorf("%q: %+v, %q, %v; want %+v", document, config, warnings, err, want)
		}
	}
}
