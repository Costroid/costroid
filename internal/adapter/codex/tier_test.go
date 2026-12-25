package codex

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/decimal"
)

// The lines Codex 0.180.0 writes, with the fields this reader takes. Codex
// 0.164.0 and 0.167.0 write the same settings line and the same notices, and
// name no model on the usage record.
const (
	currentMeta     = `{"timestamp":"2026-12-25T03:17:25.600Z","type":"session_meta","payload":{"id":"x","session_id":"x","cli_version":"0.180.0","thread_source":"user"}}`
	currentTurn     = `{"timestamp":"2026-12-25T03:17:25.640Z","type":"turn_context","payload":{"model":"gpt-6.1-sol"}}`
	priorityLine    = `{"timestamp":"2026-12-25T03:17:25.645Z","type":"event_msg","payload":{"type":"thread_settings_applied","thread_settings":{"model":"gpt-6.1-sol","service_tier":"priority"}}}`
	noTierLine      = `{"timestamp":"2026-12-25T03:17:25.645Z","type":"event_msg","payload":{"type":"thread_settings_applied","thread_settings":{"model":"gpt-6.1-sol"}}}`
	currentUsage    = `{"timestamp":"2026-12-25T03:17:26.000Z","type":"token_usage_record","payload":{"response_id":"response-1","model":"gpt-6.1-terra","usage":{"input_tokens":1252,"cached_input_tokens":1000,"cache_write_input_tokens":201,"output_tokens":101,"reasoning_output_tokens":41},"thread_token_usage":{"input_tokens":1252,"cached_input_tokens":1000,"cache_write_input_tokens":201,"output_tokens":101,"reasoning_output_tokens":41}}}`
	startedStream   = `{"type":"thread.started","thread_id":"` + thread + `"}`
	omittedNotice   = "{\"type\":\"item.completed\",\"item\":{\"id\":\"item_0\",\"type\":\"error\",\"message\":\"Configured service tier `priority` is not advertised as supported for model `gpt-6.1-terra` and will be omitted from requests.\",\"severity\":\"warning\"}}"
	reroutedNotice  = `{"type":"item.completed","item":{"id":"item_0","type":"error","message":"model rerouted: gpt-6.1-sol -> gpt-6-luna (HighRiskCyberActivity)"}}`
	completedStream = `{"type":"turn.completed","usage":{"input_tokens":1252,"cached_input_tokens":1000,"cache_write_input_tokens":201,"output_tokens":101,"reasoning_output_tokens":41}}`
)

func fed(t *testing.T, session *Session, lines ...string) *Session {
	t.Helper()
	for _, line := range lines {
		if err := session.Feed([]byte(line), recorded); err != nil {
			t.Fatal(err)
		}
	}
	return session
}

// onlyRequest is the one request of a finished session.
func onlyRequest(t *testing.T, session *Session) adapter.Request {
	t.Helper()
	requests := turns(t, session)
	if len(requests) != 1 {
		t.Fatalf("%d requests", len(requests))
	}
	return requests[0]
}

// TestTheThreadsSettingsNameTheServiceTier holds that a request reads at the
// tier its thread's settings ask for, over the command's and the config's, and
// on the model its own usage record names.
func TestTheThreadsSettingsNameTheServiceTier(t *testing.T) {
	for _, test := range []struct {
		name, setting, asked, want string
	}{
		{"priority is the sheet's fast", priorityLine, "", "fast"},
		{"the settings stand above the command", noTierLine, "flex", "standard"},
		{"a file with no settings line keeps the command's", "", "flex", "flex"},
		{"flex", strings.Replace(priorityLine, "priority", "flex", 1), "", "flex"},
		{"default", strings.Replace(priorityLine, "priority", "default", 1), "fast", "standard"},
		{"settings that do not decode stop nothing", strings.Replace(priorityLine, `"priority"`, `{}`, 1), "", "standard"},
		{"a tier in no known form", strings.Replace(priorityLine, "priority", "a b", 1), "", "standard"},
	} {
		t.Run(test.name, func(t *testing.T) {
			session := watchedSession("")
			session.tier = test.asked
			lines := slices.DeleteFunc([]string{currentMeta, currentTurn, test.setting, currentUsage}, func(line string) bool { return line == "" })
			request := onlyRequest(t, applied(session, lines...))
			if request.ServiceTier != test.want || !request.TierAsked || request.Model != "gpt-6.1-terra" {
				t.Errorf("%s in the %s tier, asked %v", request.Model, request.ServiceTier, request.TierAsked)
			}
		})
	}
}

// TestATierCodexLeavesOutIsStandard holds that the stream's notice of a tier
// left out of the requests on a model gives those requests the standard tier,
// while the run is watched and at its end.
func TestATierCodexLeavesOutIsStandard(t *testing.T) {
	session := applied(fed(t, watchedSession(""), startedStream, omittedNotice), currentMeta, currentTurn, priorityLine, currentUsage)
	if watched := session.requests(); watched[0].ServiceTier != "standard" {
		t.Errorf("watched in the %s tier", watched[0].ServiceTier)
	}
	if request := onlyRequest(t, session); request.ServiceTier != "standard" {
		t.Errorf("finished in the %s tier", request.ServiceTier)
	}
	other := strings.Replace(omittedNotice, "gpt-6.1-terra", "gpt-6.1-sol", 1)
	session = applied(fed(t, watchedSession(""), startedStream, other), currentMeta, currentTurn, priorityLine, currentUsage)
	if request := onlyRequest(t, session); request.ServiceTier != "fast" {
		t.Errorf("another model's notice gave the %s tier", request.ServiceTier)
	}
}

// TestATurnRowTakesTheTierToo holds that a run with no rollout file, as
// --ephemeral leaves it, reads its turns at the tier the command asked for.
func TestATurnRowTakesTheTierToo(t *testing.T) {
	session := replaySession("gpt-6.1-sol")
	session.tier = "fast"
	request := onlyRequest(t, fed(t, session, startedStream, `{"type":"turn.started"}`, completedStream))
	if request.Grain != adapter.PerTurn || request.ServiceTier != "fast" || !request.TierAsked {
		t.Errorf("%+v", request)
	}
}

// TestAReroutedModelIsNamedInAWarning holds that a run Codex says another
// model answered warns once, and prices the model asked for.
func TestAReroutedModelIsNamedInAWarning(t *testing.T) {
	report, err := applied(fed(t, watchedSession(""), startedStream, reroutedNotice, reroutedNotice), metaLine, contextLine, countLine).Finish()
	if err != nil {
		t.Fatal(err)
	}
	const want = "Codex said gpt-6-luna answered in place of gpt-6.1-sol: its session file names the model asked for alone, so the rows price gpt-6.1-sol"
	if count := strings.Count(strings.Join(report.Warnings, "\n"), want); count != 1 {
		t.Errorf("%d warnings of %q", count, report.Warnings)
	}
}

// TestAForkedThreadStartsAtItsOwnSpend holds that the first request of a
// thread that starts with another's history counts itself alone, though its
// running total holds the other thread's, and that a later skip still stops
// the reading.
func TestAForkedThreadStartsAtItsOwnSpend(t *testing.T) {
	forked := strings.Replace(currentMeta, `"id":"x",`, `"id":"x","forked_from_id":"y",`, 1)
	usage := strings.Replace(currentUsage, `"thread_token_usage":{"input_tokens":1252,"cached_input_tokens":1000,"cache_write_input_tokens":201,"output_tokens":101,"reasoning_output_tokens":41}`,
		`"thread_token_usage":{"input_tokens":4758,"cached_input_tokens":4000,"cache_write_input_tokens":604,"output_tokens":304,"reasoning_output_tokens":124}`, 1)
	home := homeWith(t, rollout{actionThread, strings.Join([]string{forked, usage}, "\n") + "\n", actionEnd})
	report, err := Agent{}.ReadHome(home, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	want := adapter.Tokens{InputUncached: 51, CacheRead: 1000, CacheWrite30m: 201, Output: 101, ReasoningOutput: 41, CachedInputReported: 1000}
	if len(report.Requests) != 1 || report.Requests[0].Tokens != want {
		t.Errorf("%+v", report.Requests)
	}
	home = homeWith(t, rollout{actionThread, strings.Join([]string{currentMeta, usage}, "\n") + "\n", actionEnd})
	if _, err := (Agent{}).ReadHome(home, time.Time{}); err == nil {
		t.Error("a running total that starts too high was accepted in a thread that is no fork")
	}
	home = homeWith(t, rollout{actionThread, strings.Join([]string{forked, currentUsage, usage}, "\n") + "\n", actionEnd})
	if _, err := (Agent{}).ReadHome(home, time.Time{}); err == nil {
		t.Error("a fork whose running total skipped a request was accepted")
	}
}

func TestPlanRefusesAForkWhateverFlagsStandBeforeIt(t *testing.T) {
	for _, argv := range [][]string{
		{"codex", "exec", "fork", "id", "hello"},
		{"codex", "exec", "--service-tier", "flex", "fork", "id", "hello"},
		{"codex", "exec", "--effort", "low", "--json", "resume", "id"},
	} {
		if _, err := (Agent{}).Plan(argv, decimal.MustParse("5")); err == nil || !strings.Contains(err.Error(), "start a new thread") {
			t.Errorf("%v: %v", argv, err)
		}
	}
	if _, err := (Agent{}).Plan([]string{"codex", "exec", "--service-tier", "flex", "fix the fork"}, decimal.MustParse("5")); err != nil {
		t.Error(err)
	}
}

// TestSettingsComeFromTheProfilesOwnFile holds the order Codex layers a model
// and a service tier in: a flag, an override, the profile's file, config.toml.
func TestSettingsComeFromTheProfilesOwnFile(t *testing.T) {
	home := t.TempDir()
	config := filepath.Join(home, "config.toml")
	for path, text := range map[string]string{
		config:                                   "model = \"gpt-5.6-sol\"\nservice_tier = \"flex\"\n",
		filepath.Join(home, "quick.config.toml"): "model = \"gpt-6-luna\"\nservice_tier = \"fast\"\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		args, model, tier string
	}{
		{"hi", "gpt-5.6-sol", "flex"},
		{"-p quick hi", "gpt-6-luna", "fast"},
		{"-p quick -c model=gpt-6.1-sol hi", "gpt-6.1-sol", "fast"},
		{"-p quick -c service_tier=default --model gpt-5.5 hi", "gpt-5.5", "default"},
		{"--service-tier=priority hi", "gpt-5.6-sol", "priority"},
		{"-p ../quick hi", "gpt-5.6-sol", "flex"},
	} {
		argv := append([]string{"codex", "exec"}, strings.Fields(test.args)...)
		if model, tier := modelFrom(argv, config), tierFrom(argv, config); model != test.model || tier != test.tier {
			t.Errorf("%s: %s in %s", test.args, model, tier)
		}
	}
}
