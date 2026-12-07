package run_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/run"
)

// tagSetModel is the pattern tags/v0.6 of Costroid/costroid-schemas states
// for costroid/model.
var tagSetModel = regexp.MustCompile(`^[A-Za-z0-9._:/@-]{1,128}$`)

// loadedOnce parses the embedded catalog once for the test binary.
var loadedOnce = sync.OnceValues(catalog.Load)

// modelRows writes the rows of one request that names the model, and gives
// the costroid/model tag of each row and the run's warnings.
func modelRows(t *testing.T, model string) ([]string, []string) {
	t.Helper()
	pinned, err := loadedOnce()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	report := adapter.Report{CostBasis: focus.Measured, Requests: []adapter.Request{{
		ID: "r", Provider: "anthropic", Model: model, Grain: adapter.PerRequest,
		ServiceTier: catalog.TierStandard, Region: catalog.RegionGlobal, Start: at, End: at.Add(time.Second),
		Tokens: adapter.Tokens{Output: 1},
	}}}
	var rows bytes.Buffer
	result, err := run.Record(run.Options{Rows: &rows, Catalog: pinned}, "claude-code", report)
	if err != nil {
		t.Fatalf("%q: %v", model, err)
	}
	var tags []string
	scanner := bufio.NewScanner(&rows)
	for scanner.Scan() {
		var row struct {
			Tags map[string]string
		}
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		tags = append(tags, row.Tags[focus.TagModel])
	}
	return tags, result.Report.Warnings
}

// TestAModelARowStatesMeetsTheTagSet holds the rows' model names to the tag
// set's own pattern, opened by a letter or a digit as a row's description is:
// a name that meets both stands, and every other reads unknown-model.
func TestAModelARowStatesMeetsTheTagSet(t *testing.T) {
	names := []string{
		"claude-haiku-5-5", "gpt-5.6-sol", "us.anthropic.claude-opus-5-5:0", "models/gemini+x_1", "0",
		strings.Repeat("m", 128), strings.Repeat("m", 129), "", "-x", ".x", "_x", "@x", "a b", "a`b", "a@b", "a\nb", "aé", "<a>", "=1+2",
	}
	opensWell := regexp.MustCompile(`^[A-Za-z0-9]`)
	for _, name := range names {
		want := "unknown-model"
		if tagSetModel.MatchString(name) && opensWell.MatchString(name) {
			want = name
		}
		tags, _ := modelRows(t, name)
		for _, got := range tags {
			if got != want {
				t.Errorf("%q reads %q, want %q", name, got, want)
			}
		}
	}
}

// TestAModelNameWithAnAtSignKeepsItsName holds that a cloud's id with an @
// version reaches the rows as the agent wrote it, so a prices.models entry
// can name it, with no warning.
func TestAModelNameWithAnAtSignKeepsItsName(t *testing.T) {
	for _, name := range []string{"claude-opus-5-5@20261101", "claude-3-5-sonnet-v2@20241022"} {
		tags, warnings := modelRows(t, name)
		if len(tags) == 0 || slices.ContainsFunc(tags, func(tag string) bool { return tag != name }) {
			t.Errorf("%s reads %v", name, tags)
		}
		if len(warnings) != 0 {
			t.Errorf("%s: warnings %q", name, warnings)
		}
	}
}

// TestAModelNameWithAnUnderscoreKeepsItsName holds that a gateway's alias
// with an underscore reaches the rows as the agent wrote it, as the tag set's
// pattern holds, with no warning.
func TestAModelNameWithAnUnderscoreKeepsItsName(t *testing.T) {
	for _, name := range []string{"corp_claude_opus", "team_a/gpt_deployment"} {
		tags, warnings := modelRows(t, name)
		if len(tags) == 0 || slices.ContainsFunc(tags, func(tag string) bool { return tag != name }) {
			t.Errorf("%s reads %v", name, tags)
		}
		if len(warnings) != 0 {
			t.Errorf("%s: warnings %q", name, warnings)
		}
	}
}

// TestAModelNameWithAPlusReadsUnknownModel holds that a name with a + reads
// unknown-model, which the tag set's pattern holds, and a warning says so.
func TestAModelNameWithAPlusReadsUnknownModel(t *testing.T) {
	tags, warnings := modelRows(t, "corp+opus")
	if len(tags) == 0 || slices.ContainsFunc(tags, func(tag string) bool { return tag != "unknown-model" }) {
		t.Errorf("corp+opus reads %v", tags)
	}
	const warning = "1 request named a model outside the allowed characters, so its rows read unknown-model"
	if !slices.Contains(warnings, warning) {
		t.Errorf("warnings %q", warnings)
	}
}
