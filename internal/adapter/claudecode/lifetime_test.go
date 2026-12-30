package claudecode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/focus"
)

// clearLifetimeVariables starts a test from an environment that chooses no
// cache lifetime.
func clearLifetimeVariables(t *testing.T) {
	t.Helper()
	for _, name := range []string{fiveMinuteCacheVariable, conversationLifetimeVariable, outsideLifetimeVariable, oneHourCacheVariable} {
		t.Setenv(name, "")
	}
}

// TestCacheLifetimesAreChosenInClaudeCodesOrder holds the lifetimes read from
// the environment, the settings files and the command to the ones Claude Code
// 2.1.358 asked for in the same setup. Each case ran on 2026-12-29 against a
// local server that kept the ttl of every request's cache_control.
func TestCacheLifetimesAreChosenInClaudeCodesOrder(t *testing.T) {
	const (
		five, hour = focus.CacheWrite5m, focus.CacheWrite1h
		oneHour    = `{"promptCacheTtl":"1h"}`
		fiveMinute = `{"promptCacheTtl":"5m"}`
		bothHours  = `{"promptCacheTtl":"1h","subagentPromptCacheTtl":"1h"}`
	)
	cases := []struct {
		name string
		// env is what the process starts with, and the three files hold the
		// user's, the project's and the project's local settings.
		env                   string
		user, project, local  string
		args                  []string
		conversation, outside focus.TokenClass
	}{
		{name: "nothing is set", conversation: five, outside: five},
		{name: "the hour's variable", env: "ENABLE_PROMPT_CACHING_1H=1", conversation: hour, outside: hour},
		{name: "the hour's variable as yes", env: "ENABLE_PROMPT_CACHING_1H=yes", conversation: hour, outside: hour},
		{name: "the hour's variable as ON", env: "ENABLE_PROMPT_CACHING_1H=ON", conversation: hour, outside: hour},
		{name: "the hour's variable as 0", env: "ENABLE_PROMPT_CACHING_1H=0", conversation: five, outside: five},
		{name: "the hour's variable as false", env: "ENABLE_PROMPT_CACHING_1H=false", conversation: five, outside: five},
		{name: "the hour's variable as 2", env: "ENABLE_PROMPT_CACHING_1H=2", conversation: five, outside: five},
		{name: "five minutes forced over the hour", env: "ENABLE_PROMPT_CACHING_1H=1 FORCE_PROMPT_CACHING_5M=1", conversation: five, outside: five},
		{name: "five minutes forced with 0", env: "ENABLE_PROMPT_CACHING_1H=1 FORCE_PROMPT_CACHING_5M=0", conversation: hour, outside: hour},
		{name: "five minutes forced over all", env: "FORCE_PROMPT_CACHING_5M=1 CLAUDE_CODE_PROMPT_CACHE_TTL=1h CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL=1h", user: bothHours, conversation: five, outside: five},
		{name: "the conversation's variable", env: "CLAUDE_CODE_PROMPT_CACHE_TTL=1h", conversation: hour, outside: five},
		{name: "the conversation's variable in capitals", env: "CLAUDE_CODE_PROMPT_CACHE_TTL=1H", conversation: five, outside: five},
		{name: "the conversation's variable in seconds", env: "CLAUDE_CODE_PROMPT_CACHE_TTL=3600", conversation: five, outside: five},
		{name: "the subagents' variable", env: "CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL=1h", conversation: five, outside: hour},
		{name: "the conversation's variable over the hour's", env: "CLAUDE_CODE_PROMPT_CACHE_TTL=5m ENABLE_PROMPT_CACHING_1H=1", conversation: five, outside: hour},
		{name: "the subagents' variable over the hour's", env: "CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL=5m ENABLE_PROMPT_CACHING_1H=1", conversation: hour, outside: five},
		{name: "a variable over its setting", env: "CLAUDE_CODE_PROMPT_CACHE_TTL=5m", user: bothHours, conversation: five, outside: hour},
		{name: "an unknown value leaves the setting", env: "CLAUDE_CODE_PROMPT_CACHE_TTL=abc", user: oneHour, conversation: hour, outside: five},
		{name: "an unknown value leaves the hour's variable", env: "CLAUDE_CODE_PROMPT_CACHE_TTL=abc ENABLE_PROMPT_CACHING_1H=1", conversation: hour, outside: hour},
		{name: "a setting over the hour's variable", env: "ENABLE_PROMPT_CACHING_1H=1", user: fiveMinute, conversation: five, outside: hour},
		{name: "an unknown setting leaves the hour's variable", env: "ENABLE_PROMPT_CACHING_1H=1", user: `{"promptCacheTtl":"2h"}`, conversation: hour, outside: hour},
		{name: "an unknown setting beside a known one", user: `{"promptCacheTtl":"2h","subagentPromptCacheTtl":"1h"}`, conversation: five, outside: hour},
		{name: "the project over the user", user: oneHour, project: fiveMinute, conversation: five, outside: five},
		{name: "an unknown project setting leaves the user's", user: oneHour, project: `{"promptCacheTtl":"2h"}`, conversation: hour, outside: five},
		{name: "the local file over the project's", project: oneHour, local: fiveMinute, conversation: five, outside: five},
		{name: "--settings over the local file", local: fiveMinute, args: []string{"--settings", oneHour}, conversation: hour, outside: five},
		{name: "the last --settings alone", args: []string{"--settings", oneHour, "--settings", "{}"}, conversation: five, outside: five},
		{name: "a user's env over the shell", env: "CLAUDE_CODE_PROMPT_CACHE_TTL=5m", user: `{"env":{"CLAUDE_CODE_PROMPT_CACHE_TTL":"1h"}}`, conversation: hour, outside: five},
		{name: "a project's env over the shell", env: "CLAUDE_CODE_PROMPT_CACHE_TTL=5m", project: `{"env":{"CLAUDE_CODE_PROMPT_CACHE_TTL":"1h"}}`, conversation: hour, outside: five},
		{name: "the env of --settings over the local file's", local: `{"env":{"CLAUDE_CODE_PROMPT_CACHE_TTL":"5m"}}`, args: []string{"--settings", `{"env":{"CLAUDE_CODE_PROMPT_CACHE_TTL":"1h"}}`}, conversation: hour, outside: five},
		{name: "an empty env value takes the shell's away", env: "ENABLE_PROMPT_CACHING_1H=1", user: `{"env":{"ENABLE_PROMPT_CACHING_1H":""}}`, conversation: five, outside: five},
		{name: "an env value as a number", user: `{"env":{"ENABLE_PROMPT_CACHING_1H":1}}`, conversation: hour, outside: hour},
		{name: "an env value as a boolean", user: `{"env":{"ENABLE_PROMPT_CACHING_1H":true}}`, conversation: hour, outside: hour},
		{name: "an env value of null", user: `{"promptCacheTtl":"1h","env":{"CLAUDE_CODE_PROMPT_CACHE_TTL":null}}`, conversation: hour, outside: five},
		{name: "five minutes forced in a file's env", env: "CLAUDE_CODE_PROMPT_CACHE_TTL=1h", user: `{"env":{"FORCE_PROMPT_CACHING_5M":"1"}}`, conversation: five, outside: five},
		{name: "a setting that is a number beside a good env", user: `{"promptCacheTtl":5,"env":{"CLAUDE_CODE_PROMPT_CACHE_TTL":"1h"}}`, conversation: hour, outside: five},
		{name: "an env that is a list drops the file", user: `{"promptCacheTtl":"1h","env":[1]}`, conversation: five, outside: five},
		{name: "a setting in other casing", user: `{"PromptCacheTtl":"1h"}`, conversation: five, outside: five},
		{name: "a file that is not JSON leaves the others", user: `{oops`, project: oneHour, conversation: hour, outside: five},
		{name: "--setting-sources leaves the project out", project: oneHour, args: []string{"--setting-sources", "user"}, conversation: five, outside: five},
		{name: "--setting-sources= leaves the project out", project: oneHour, args: []string{"--setting-sources=user"}, conversation: five, outside: five},
		{name: "--setting-sources with a space", project: oneHour, args: []string{"--setting-sources", "user, project"}, conversation: hour, outside: five},
		{name: "--setting-sources with none", user: oneHour, args: []string{"--setting-sources", ""}, conversation: five, outside: five},
		{name: "the last --setting-sources alone", project: oneHour, args: []string{"--setting-sources", "project", "--setting-sources", "user"}, conversation: five, outside: five},
		{name: "--setting-sources leaves out a file's env", project: `{"env":{"ENABLE_PROMPT_CACHING_1H":"1"}}`, args: []string{"--setting-sources", "user"}, conversation: five, outside: five},
		{name: "--restricted reads no file", user: oneHour, args: []string{"--restricted"}, conversation: five, outside: five},
		{name: "--restricted reads --settings", args: []string{"--restricted", "--settings", oneHour}, conversation: hour, outside: five},
		{name: "--bare reads the user's file", user: oneHour, args: []string{"--bare"}, conversation: hour, outside: five},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			clearLifetimeVariables(t)
			for _, pair := range strings.Fields(c.env) {
				name, value, _ := strings.Cut(pair, "=")
				t.Setenv(name, value)
			}
			dir, config := t.TempDir(), t.TempDir()
			writeSettings(t, filepath.Join(config, "settings.json"), c.user)
			writeSettings(t, filepath.Join(dir, ".claude", "settings.json"), c.project)
			writeSettings(t, filepath.Join(dir, ".claude", "settings.local.json"), c.local)
			t.Chdir(dir)
			argv := append([]string{"claude", "-p"}, append(c.args, "work")...)
			session := Agent{ConfigDir: config}.NewSession(adapter.Plan{Argv: argv}).(*Session)
			session.apiKeySource = apiKeyVariable
			if got := session.unstatedWrites(); got != (cacheLifetimes{c.conversation, c.outside}) {
				t.Errorf("read %+v, Claude Code asked for %s and %s", got, c.conversation, c.outside)
			}
		})
	}
}

func writeSettings(t *testing.T, path, text string) {
	t.Helper()
	if text == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestCacheLifetimesNobodyChoseFollowTheBilling holds Claude Code's defaults:
// an hour for the conversation on a subscription, and five minutes for a
// subagent there and for every request that a key or a gateway bills.
func TestCacheLifetimesNobodyChoseFollowTheBilling(t *testing.T) {
	five, hour := focus.CacheWrite5m, focus.CacheWrite1h
	for _, c := range []struct {
		name    string
		session Session
		want    cacheLifetimes
	}{
		{"a subscription", Session{apiKeySource: noKeySource}, cacheLifetimes{hour, five}},
		{"an API key", Session{apiKeySource: apiKeyVariable}, cacheLifetimes{five, five}},
		{"the run's gateway", Session{apiKeySource: noKeySource, billedThroughGateway: true}, cacheLifetimes{five, five}},
		{"the run's gateway with an hour chosen", Session{apiKeySource: noKeySource, billedThroughGateway: true, chosen: cacheLifetimes{conversation: hour}}, cacheLifetimes{hour, five}},
		{"a subscription with five minutes chosen", Session{apiKeySource: noKeySource, chosen: cacheLifetimes{conversation: five}}, cacheLifetimes{five, five}},
	} {
		if got := c.session.unstatedWrites(); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestSDKSessionsTakeTheLifetimeTheSettingsChoose reads the settings files an
// Agent SDK program's Claude Code reads.
func TestSDKSessionsTakeTheLifetimeTheSettingsChoose(t *testing.T) {
	clearLifetimeVariables(t)
	t.Setenv(apiKeyVariable, "a-key")
	dir, config := t.TempDir(), t.TempDir()
	writeSettings(t, filepath.Join(config, "settings.json"), `{"subagentPromptCacheTtl":"1h"}`)
	writeSettings(t, filepath.Join(dir, ".claude", "settings.json"), `{"promptCacheTtl":"1h"}`)
	program := SDKAgent{ConfigDir: config, Dir: dir}.NewSession(adapter.Plan{}).(*SDKSession)
	if got := program.session("one").unstatedWrites(); got != (cacheLifetimes{focus.CacheWrite1h, focus.CacheWrite1h}) {
		t.Errorf("%+v", got)
	}
}

// A response that does not state how long its writes last, on a line that says
// what its request asked for. @more is the line's further fields.
const unstatedWrite = `{"type":"assistant","sessionId":"s","requestId":"@id","timestamp":"2026-12-29T10:00:00.000Z"@more,"message":{"model":"claude-haiku-5-5","usage":{"input_tokens":2,"cache_creation_input_tokens":500,"cache_read_input_tokens":0,"output_tokens":3,"cache_creation":{"ephemeral_1h_input_tokens":@hour,"ephemeral_5m_input_tokens":0}}}}`

// TestTheLifetimeARequestAskedForOutranksTheChosenOne reads lines as Claude
// Code 2.1.318 and later writes them. What the response bills comes first,
// then what the request asked for, then the run's rule for the conversation or
// for a subagent.
func TestTheLifetimeARequestAskedForOutranksTheChosenOne(t *testing.T) {
	five, hour := focus.CacheWrite5m, focus.CacheWrite1h
	for _, c := range []struct {
		name, more, stated string
		class, assumed     focus.TokenClass
	}{
		{"it asked for an hour", `,"promptCacheRequested":"1h"`, "0", hour, hour},
		{"it asked for five minutes", `,"promptCacheRequested":"5m"`, "0", five, five},
		{"a subagent's asked for an hour", `,"isSidechain":true,"promptCacheRequested":"1h"`, "0", hour, hour},
		{"it asked for five minutes and was billed an hour", `,"promptCacheRequested":"5m"`, "500", hour, ""},
		{"it states no request", "", "0", hour, hour},
		{"a subagent's states no request", `,"isSidechain":true`, "0", five, five},
		{"it asked for no cache", `,"isSidechain":true,"promptCacheRequested":"off"`, "0", five, five},
		{"it asked for something unknown", `,"promptCacheRequested":7`, "0", hour, hour},
	} {
		builder := newRequestBuilder(cacheLifetimes{conversation: hour, outside: five})
		line := strings.NewReplacer("@id", "req_1", "@more", c.more, "@hour", c.stated).Replace(unstatedWrite)
		if _, err := builder.readData([]byte(line + "\n")); err != nil {
			t.Fatal(err)
		}
		want := adapter.Tokens{CacheWrite5m: 500}
		if c.class == hour {
			want = adapter.Tokens{CacheWrite1h: 500}
		}
		request := builder.byID["req_1"]
		if request.Tokens.CacheWrite5m != want.CacheWrite5m || request.Tokens.CacheWrite1h != want.CacheWrite1h || request.AssumedWrite != c.assumed {
			t.Errorf("%s: %+v, assumed %q", c.name, request.Tokens, request.AssumedWrite)
		}
	}
}
