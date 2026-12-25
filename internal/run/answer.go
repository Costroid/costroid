package run

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"github.com/Costroid/costroid/internal/adapter/claudecode"
	"github.com/Costroid/costroid/internal/adapter/codex"
	"github.com/Costroid/costroid/internal/adapter/copilot"
	"github.com/Costroid/costroid/internal/adapter/opencode"
)

// streamLine is what the four agents' streams hold of an answer or an error.
// Each agent fills some of the fields, as its reader in readers says.
type streamLine struct {
	Type   string `json:"type"`
	Result string `json:"result"`
	// Errors say why Claude Code ended with no result, as at its cap.
	Errors []string `json:"errors"`
	Item   struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"item"`
	Part struct {
		Text string `json:"text"`
	} `json:"part"`
	Data struct {
		Content string `json:"content"`
		Message string `json:"message"`
	} `json:"data"`
	Message json.RawMessage `json:"message"`
	Error   json.RawMessage `json:"error"`
	// AgentID names the subagent whose event a line of Copilot CLI is.
	AgentID string `json:"agentId"`
}

// said is what one line says to a person: text to show at once, or text that
// a later line can take the place of.
type said struct {
	now, last string
}

// readers read a line of the stream costroid asked an agent for.
var readers = map[string]func(streamLine) said{
	claudecode.Name: func(line streamLine) said {
		if line.Type == "result" {
			return said{last: cmp.Or(line.Result, strings.Join(line.Errors, "\n"))}
		}
		return said{}
	},
	codex.Agent{}.Name(): func(line streamLine) said {
		switch {
		case line.Type == "item.completed" && line.Item.Type == "agent_message":
			return said{last: line.Item.Text}
		case line.Type == "turn.failed":
			return said{now: errorText(line.Error)}
		case line.Type == "error":
			return said{now: errorText(line.Message)}
		}
		return said{}
	},
	opencode.Name: func(line streamLine) said {
		switch line.Type {
		case "text":
			return said{now: line.Part.Text}
		case "error":
			return said{now: errorText(line.Error)}
		}
		return said{}
	},
	copilot.Name: func(line streamLine) said {
		switch {
		case line.AgentID != "":
		case line.Type == "assistant.message":
			return said{now: line.Data.Content}
		case line.Type == "session.error":
			return said{now: line.Data.Message}
		}
		return said{}
	},
}

// errorText is an error's message: the error itself where it is a string, its
// message, the message in its data, or its name.
func errorText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var stated struct {
		Name    string `json:"name"`
		Message string `json:"message"`
		Data    struct {
			Message string `json:"message"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &stated) != nil {
		return ""
	}
	for _, text := range []string{stated.Message, stated.Data.Message, stated.Name} {
		if text != "" {
			return text
		}
	}
	return ""
}

// streamFlags ask an agent for its stream. A command that holds one asked for
// the stream itself.
var streamFlags = []string{"--output-format", "--json", "--format"}

func asksForStream(argv []string) bool {
	return slices.ContainsFunc(argv, func(arg string) bool {
		flag, _, _ := strings.Cut(arg, "=")
		return slices.Contains(streamFlags, flag)
	})
}

// answerWriter shows a person what the agent says in place of the stream
// costroid had it write. Each write is one line of the stream. A line that is
// no JSON object is shown as it is.
type answerWriter struct {
	to    io.Writer
	read  func(streamLine) said
	last  string
	shown bool
}

// answersOnly is the writer that shows the agent's answer on stdout, or nil
// where the command asked for the stream or no reader knows the agent's.
func answersOnly(agent string, argv []string, stdout io.Writer) *answerWriter {
	read, known := readers[agent]
	if !known || asksForStream(argv) {
		return nil
	}
	return &answerWriter{to: stdout, read: read}
}

func (a *answerWriter) Write(line []byte) (int, error) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return len(line), nil
	}
	if trimmed[0] != '{' {
		return len(line), a.show(string(trimmed))
	}
	// A field of another kind than its reader takes leaves the rest read.
	var parsed streamLine
	var kind *json.UnmarshalTypeError
	if err := json.Unmarshal(trimmed, &parsed); err != nil && !errors.As(err, &kind) {
		return len(line), nil
	}
	heard := a.read(parsed)
	if heard.last != "" {
		a.last = heard.last
	}
	return len(line), a.show(heard.now)
}

func (a *answerWriter) show(text string) error {
	text = strings.TrimSpace(printable(text))
	if text == "" {
		return nil
	}
	a.shown = true
	if _, err := fmt.Fprintln(a.to, text); err != nil {
		return fmt.Errorf("run: print the agent's answer: %w", err)
	}
	return nil
}

// end shows the answer the stream ended with. It says on stderr where the
// stream itself can be read when it held none.
func (a *answerWriter) end(stderr io.Writer) error {
	if err := a.show(a.last); err != nil || a.shown {
		return err
	}
	_, err := fmt.Fprintln(stderr, "costroid: warning: the agent gave no answer. Send standard output to a file to read what it wrote")
	return err
}

// printable drops the control characters a terminal acts on. The agent's words
// can repeat what a file or a page told it.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, text)
}
