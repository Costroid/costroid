package server

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/otlpemit"
)

// TestTelemetryReadsTheFocusKeys sends the recorded run's events under an
// ingest key with each form of focus.workload.id and focus.task.id a sender
// can state, and holds the stored rows' tags and the edge's counters to what
// each form means.
func TestTelemetryReadsTheFocusKeys(t *testing.T) {
	for name, test := range map[string]struct {
		resource map[string]string
		tags     map[string]string
		absent   []string
		drop     string
	}{
		"a task id in Costroid's form": {
			resource: map[string]string{focus.AttributeTask: "github.com/acme/widgets#1423"},
			tags:     map[string]string{focus.TagRepo: "github.com/acme/widgets", focus.TagPR: "1423"},
		},
		"a task id that agrees with vcs": {
			resource: map[string]string{focus.AttributeTask: "github.com/acme/widgets#1423", "vcs.repository.url.full": "https://github.com/Acme/Widgets.git"},
			tags:     map[string]string{focus.TagRepo: "github.com/acme/widgets", focus.TagPR: "1423"},
		},
		"a task id that disagrees with vcs": {
			resource: map[string]string{focus.AttributeTask: "github.com/acme/widgets#1423", "vcs.change.id": "77"},
			tags:     map[string]string{focus.TagPR: "77"},
			absent:   []string{focus.TagRepo},
			drop:     dropTaskDisagrees,
		},
		"a task id that is an issue key": {
			resource: map[string]string{focus.AttributeTask: "ENG-142"},
			tags:     map[string]string{focus.TagWorkItem: "ENG-142"},
			absent:   []string{focus.TagRepo, focus.TagPR},
		},
		"a task id in no form serve reads": {
			resource: map[string]string{focus.AttributeTask: "task_102"},
			absent:   []string{focus.TagRepo, focus.TagPR, focus.TagWorkItem},
			drop:     dropTaskUnread,
		},
		"a task id with a number alone": {
			resource: map[string]string{focus.AttributeTask: "1423"},
			absent:   []string{focus.TagRepo, focus.TagPR, focus.TagWorkItem},
			drop:     dropTaskUnread,
		},
		"a named workload": {
			resource: map[string]string{focus.AttributeWorkload: "payments-assist"},
			tags:     map[string]string{focus.TagWorkload: "payments-assist"},
		},
		"the agent as the workload": {
			resource: map[string]string{focus.AttributeWorkload: "claude-code"},
			absent:   []string{focus.TagWorkload},
		},
		"a workload that reads like a key": {
			resource: map[string]string{focus.AttributeWorkload: "sk-ant-example"},
			absent:   []string{focus.TagWorkload},
			drop:     dropInvalidTag,
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, ledger := memoryWorld(t)
			test.resource["service.name"] = "claude-code"
			w.send(http.MethodPost, "/otlp/v1/logs", acmeKey, "application/json", goldenLogs(t, test.resource)).want(t, http.StatusOK)
			stored := ledger.stored(t, tenantA)
			if len(stored) == 0 {
				t.Fatal("no rows")
			}
			for _, record := range stored {
				for tag, want := range test.tags {
					if got := record.Row.Tags[tag]; got != want {
						t.Errorf("%s is %q, want %q", tag, got, want)
					}
				}
				for _, tag := range test.absent {
					if got, found := record.Row.Tags[tag]; found {
						t.Errorf("%s is %q, want none", tag, got)
					}
				}
			}
			drops := ledger.drops[tenantID(t, tenantA)]
			for _, label := range []string{dropTaskDisagrees, dropTaskUnread, dropInvalidTag} {
				want := int64(0)
				if label == test.drop {
					want = 4
				}
				if drops[label] != want {
					t.Errorf("%s counted %d times, want %d, once for each of the run's four requests", label, drops[label], want)
				}
			}
		})
	}
}

// TestATaskIDIsCheckedAgainstTheToken sends the run under its token with a
// task id that names another pull request than the token's. The join it
// states is held to the token as vcs.change.id is.
func TestATaskIDIsCheckedAgainstTheToken(t *testing.T) {
	w, ledger := memoryWorld(t)
	body := goldenLogs(t, map[string]string{"service.name": "claude-code", focus.AttributeTask: acmeRepo + "#999"})
	w.send(http.MethodPost, "/otlp/v1/logs", w.token(), "application/json", body).want(t, http.StatusForbidden)
	if len(ledger.stored(t, tenantA)) != 0 {
		t.Fatal("rows stored")
	}
}

// TestEmittedSpansKeepTheirRowsJoinTags sends the rows of a run that named a
// workload through costroid emit-otlp's emitter to serve, and holds each
// stored row to the tags its rows were written with: the repository, the pull
// request, the agent and the workload, which travels only as
// focus.workload.id. The same rows with no workload come back with none.
func TestEmittedSpansKeepTheirRowsJoinTags(t *testing.T) {
	rows, err := os.ReadFile(filepath.Join("..", "otlpemit", "testdata", "run-rows.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	named := bytes.ReplaceAll(rows, []byte(`"Tags":{`), []byte(`"Tags":{"costroid/workload":"payments-assist",`))
	for name, test := range map[string]struct {
		rows     []byte
		workload string
	}{
		"a named workload": {rows: named, workload: "payments-assist"},
		"no workload":      {rows: rows},
	} {
		t.Run(name, func(t *testing.T) {
			if test.workload != "" && bytes.Count(test.rows, []byte(focus.TagWorkload)) != bytes.Count(test.rows, []byte("\n")) {
				t.Fatal("the fixture's rows are not each edited once")
			}
			w, ledger := memoryWorld(t)
			endpoint, err := url.Parse(w.http.URL + "/otlp/v1/traces")
			if err != nil {
				t.Fatal(err)
			}
			emitter := otlpemit.Emitter{Version: "test", Config: otlpemit.Config{
				Endpoint: endpoint, Protocol: otlpemit.JSON, Timeout: 10 * time.Second,
				Headers: [][2]string{{"Authorization", "Bearer " + acmeKey}},
			}}
			if _, err := emitter.Emit(context.Background(), test.rows); err != nil {
				t.Fatal(err)
			}
			stored := ledger.stored(t, tenantA)
			if len(stored) == 0 {
				t.Fatal("no rows")
			}
			for _, record := range stored {
				tags := record.Row.Tags
				if tags[focus.TagRepo] != "github.com/example/widgets" || tags[focus.TagPR] != "1423" || tags[focus.TagAgent] == "" {
					t.Errorf("a row came back with %v", tags)
				}
				if got := tags[focus.TagWorkload]; got != test.workload {
					t.Errorf("a row of %s came back with the workload %q, want %q", tags[focus.TagAgent], got, test.workload)
				}
			}
		})
	}
}
