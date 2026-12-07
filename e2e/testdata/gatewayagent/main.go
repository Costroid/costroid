// Command gatewayagent stands in for claude -p in the gateway journey. It sends
// Messages API requests for the model --model names, claude-haiku-5-5 when it
// names none, to ANTHROPIC_BASE_URL on ANTHROPIC_AUTH_TOKEN until the gateway
// refuses one, then prints a result line in Claude Code's stream shape with
// the usage the accepted requests reported, under the model the gateway's
// answers named. It reads both variables as Claude Code does: from its
// environment, with the env of the working directory's .claude/settings.json,
// then .claude/settings.local.json, then the last --settings set over it. It
// exits 3 when a provider key reached it. With GATEWAY_AGENT_HOLD set, it
// writes its report once the gateway has refused it, and ends only once the
// file that variable names exists.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	defaultModel = "claude-haiku-5-5"
	maxRequests  = 20
	session      = "00000000-0000-4000-8000-0000000000aa"
)

type outcome struct {
	Accepted      int    `json:"accepted"`
	RefusedStatus int    `json:"refused_status"`
	Refusal       string `json:"refusal"`
	AfterPause    int    `json:"after_pause_status"`
	AfterAnswer   string `json:"after_pause_answer"`
	Settings      string `json:"settings"`
	SettingsMode  string `json:"settings_mode"`
	// Answered is the model the gateway's first accepted answer named.
	Answered string `json:"answered_model"`
	// LastAccepted is when the gateway's last accepted answer arrived.
	LastAccepted time.Time `json:"last_accepted"`
}

func main() {
	var result outcome
	env := readEnv(&result)
	if env["ANTHROPIC_API_KEY"] != "" {
		fmt.Fprintln(os.Stderr, "gatewayagent: a provider key reached the agent")
		os.Exit(3)
	}
	base, token := env["ANTHROPIC_BASE_URL"], env["ANTHROPIC_AUTH_TOKEN"]
	model := modelFlag()
	var input, output int64
	accept := func(answer answer) {
		result.Accepted++
		input += answer.Usage.Input
		output += answer.Usage.Output
		if result.Answered == "" {
			result.Answered = answer.Model
		}
		result.LastAccepted = time.Now()
	}
	for range maxRequests {
		status, body, answer := send(base, token, model)
		if status != http.StatusOK {
			result.RefusedStatus, result.Refusal = status, string(body)
			break
		}
		accept(answer)
		if pause := os.Getenv("GATEWAY_AGENT_PAUSE"); pause != "" && result.Accepted == 1 {
			await(pause, 3*time.Minute)
			status, body, answer := send(base, token, model)
			result.AfterPause = status
			if status == http.StatusOK {
				accept(answer)
			} else {
				result.AfterAnswer = string(body)
			}
			break
		}
	}
	report(result)
	if hold := os.Getenv("GATEWAY_AGENT_HOLD"); hold != "" {
		await(hold, 6*time.Minute)
	}
	reported := model
	if result.Answered != "" {
		reported = result.Answered
	}
	fmt.Printf(`{"type":"system","subtype":"init","session_id":%q,"model":%q,"apiKeySource":"none","claude_code_version":"2.1.316"}`+"\n", session, model)
	fmt.Printf(`{"type":"result","subtype":"success","is_error":false,"session_id":%q,"total_cost_usd":0,"usage":{"input_tokens":%d,"output_tokens":%d},"modelUsage":{%q:{"inputTokens":%d,"outputTokens":%d,"cacheReadInputTokens":0,"cacheCreationInputTokens":0,"cacheCreationEphemeral5mInputTokens":0,"cacheCreationEphemeral1hInputTokens":0,"thinkingTokens":0}}}`+"\n",
		session, input, output, reported, input, output)
}

// modelFlag is the model the last --model before -- names, or the default.
func modelFlag() string {
	model := defaultModel
	for i := 1; i+1 < len(os.Args); i++ {
		if os.Args[i] == "--" {
			break
		}
		if os.Args[i] == "--model" {
			i++
			model = os.Args[i]
		}
	}
	return model
}

// readEnv is the environment the agent runs on, with each settings file's env
// set over it in Claude Code's order, the last --settings on top. It notes the
// path and the mode of that --settings file.
func readEnv(result *outcome) map[string]string {
	env := map[string]string{}
	for _, entry := range os.Environ() {
		name, value, _ := strings.Cut(entry, "=")
		env[name] = value
	}
	maps.Copy(env, settingsEnv(".claude/settings.json", true))
	maps.Copy(env, settingsEnv(".claude/settings.local.json", true))
	var flag string
	for i := 1; i < len(os.Args); i++ {
		if os.Args[i] == "--" {
			break
		}
		if os.Args[i] == "--settings" && i+1 < len(os.Args) {
			i++
			flag = os.Args[i]
		}
	}
	if flag == "" {
		return env
	}
	if !strings.HasPrefix(flag, "{") {
		info, err := os.Stat(flag)
		if err != nil {
			fail(err)
		}
		result.Settings, result.SettingsMode = flag, fmt.Sprintf("%o", info.Mode().Perm())
	}
	maps.Copy(env, settingsEnv(flag, false))
	return env
}

// settingsEnv is the env of a settings file, or of inline JSON. A project file
// may be missing.
func settingsEnv(value string, optional bool) map[string]string {
	data := []byte(value)
	if !strings.HasPrefix(value, "{") {
		read, err := os.ReadFile(value)
		if optional && os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			fail(err)
		}
		data = read
	}
	var settings struct {
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		fail(fmt.Errorf("%s: %w", value, err))
	}
	return settings.Env
}

// answer is what the agent reads of an accepted answer: the model it names
// and the tokens it counted.
type answer struct {
	Model string `json:"model"`
	Usage struct {
		Input  int64 `json:"input_tokens"`
		Output int64 `json:"output_tokens"`
	} `json:"usage"`
}

func send(base, token, model string) (int, []byte, answer) {
	body, err := json.Marshal(map[string]any{"model": model, "max_tokens": 4096, "messages": []map[string]string{{"role": "user", "content": "Say ok."}}})
	if err != nil {
		fail(err)
	}
	request, err := http.NewRequest(http.MethodPost, base+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		fail(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("anthropic-version", "2023-06-01")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0, []byte(err.Error()), answer{}
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	var read answer
	_ = json.Unmarshal(data, &read)
	return response.StatusCode, data, read
}

func await(path string, wait time.Duration) {
	for deadline := time.Now().Add(wait); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil {
			return
		}
	}
	fail(fmt.Errorf("no %s within %s", path, wait))
}

// report writes the outcome whole under a name of its own, then renames it,
// so a reader that finds the report finds all of it.
func report(result outcome) {
	data, _ := json.Marshal(result)
	path := os.Getenv("GATEWAY_AGENT_REPORT")
	if err := os.WriteFile(path+".partial", data, 0o600); err != nil {
		fail(err)
	}
	if err := os.Rename(path+".partial", path); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gatewayagent:", err)
	os.Exit(2)
}
