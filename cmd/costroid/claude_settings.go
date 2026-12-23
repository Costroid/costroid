package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

// member is one member of a JSON object, its value as it was written.
type member struct {
	name  string
	value json.RawMessage
}

// members reads an object's members in their order.
func members(object []byte) ([]member, error) {
	decoder := json.NewDecoder(bytes.NewReader(object))
	if opening, err := decoder.Token(); err != nil || opening != json.Delim('{') {
		return nil, errors.New("it does not hold one JSON object")
	}
	var read []member
	for decoder.More() {
		name, err := decoder.Token()
		if err != nil {
			return nil, errors.New("it is not valid JSON")
		}
		next := member{name: name.(string)}
		if err := decoder.Decode(&next.value); err != nil {
			return nil, errors.New("it is not valid JSON")
		}
		if slices.ContainsFunc(read, func(m member) bool { return m.name == next.name }) {
			return nil, fmt.Errorf("it names the key %q twice", next.name)
		}
		read = append(read, next)
	}
	if _, err := decoder.Token(); err != nil {
		return nil, errors.New("it is not valid JSON")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("it does not hold one JSON object")
	}
	return read, nil
}

// object writes members back in their order.
func object(members []member) json.RawMessage {
	var text bytes.Buffer
	text.WriteByte('{')
	for index, member := range members {
		if index > 0 {
			text.WriteByte(',')
		}
		text.Write(encoded(member.name))
		text.WriteByte(':')
		text.Write(member.value)
	}
	text.WriteByte('}')
	return text.Bytes()
}

// encoded is value as JSON, with no character escaped for HTML.
func encoded(value any) json.RawMessage {
	var text bytes.Buffer
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	// A string, a list of raw messages and a struct of both always encode.
	_ = encoder.Encode(value)
	return bytes.TrimSpace(text.Bytes())
}

// changeMember replaces the value of name by what change makes of it, adds it where
// it is not there, and drops it where change answers nothing.
func changeMember(held []member, name string, change func(json.RawMessage) (json.RawMessage, error)) ([]member, error) {
	at := slices.IndexFunc(held, func(m member) bool { return m.name == name })
	if at < 0 {
		value, err := change(nil)
		if err != nil || value == nil {
			return held, err
		}
		return append(held, member{name, value}), nil
	}
	value, err := change(held[at].value)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return slices.Delete(held, at, at+1), nil
	}
	held[at].value = value
	return held, nil
}

// claudeHookArgs mark the hook as receipt on's own.
var claudeHookArgs = []string{"receipt", "post", "--claude-code"}

// claudeHook runs post once Claude Code ran gh pr create. Without a shell,
// so the path needs no quoting.
func claudeHook(executable string) json.RawMessage {
	type handler struct {
		Type    string   `json:"type"`
		If      string   `json:"if"`
		Command string   `json:"command"`
		Args    []string `json:"args"`
		Timeout int      `json:"timeout"`
	}
	return encoded(struct {
		Matcher string    `json:"matcher"`
		Hooks   []handler `json:"hooks"`
	}{"Bash", []handler{{"command", "Bash(gh pr create *)", executable, claudeHookArgs, 10}}})
}

func addClaudeHook(settings []byte, executable string) ([]byte, error) {
	changed, _, err := changeClaudeHooks(settings, claudeHook(executable))
	return changed, err
}

// removeClaudeHook takes receipt on's hook out of settings. It answers nil
// when nothing else is left in them.
func removeClaudeHook(settings []byte) (left []byte, found bool, err error) {
	return changeClaudeHooks(settings, nil)
}

// changeClaudeHooks takes receipt on's own hook out of settings, adds next
// when it is one, and leaves every other value as it was written.
func changeClaudeHooks(settings []byte, next json.RawMessage) (changed []byte, found bool, err error) {
	var top []member
	if len(bytes.TrimSpace(settings)) > 0 {
		if top, err = members(settings); err != nil {
			return nil, false, err
		}
	}
	top, err = changeMember(top, "hooks", func(hooks json.RawMessage) (json.RawMessage, error) {
		var events []member
		if hooks != nil {
			if events, err = members(hooks); err != nil {
				return nil, errors.New("its hooks are not a JSON object")
			}
		}
		events, err = changeMember(events, "PostToolUse", func(groups json.RawMessage) (json.RawMessage, error) {
			var kept []json.RawMessage
			if groups != nil {
				if kept, found, err = withoutOwnHook(groups); err != nil {
					return nil, err
				}
			}
			if next != nil {
				kept = append(kept, next)
			}
			if len(kept) == 0 {
				return nil, nil
			}
			return encoded(kept), nil
		})
		if err != nil {
			return nil, err
		}
		if len(events) == 0 {
			return nil, nil
		}
		return object(events), nil
	})
	if err != nil || len(top) == 0 {
		return nil, found, err
	}
	var text bytes.Buffer
	if err := json.Indent(&text, object(top), "", "  "); err != nil {
		return nil, found, err
	}
	text.WriteByte('\n')
	return text.Bytes(), found, nil
}

// withoutOwnHook is the groups of PostToolUse but for receipt on's hook. A
// group a person added hooks of their own to keeps those.
func withoutOwnHook(groups json.RawMessage) (kept []json.RawMessage, found bool, err error) {
	var all []json.RawMessage
	if json.Unmarshal(groups, &all) != nil {
		return nil, false, errors.New("its PostToolUse hooks are not a JSON list")
	}
	for _, group := range all {
		var held struct {
			Hooks []json.RawMessage `json:"hooks"`
		}
		_ = json.Unmarshal(group, &held)
		others := slices.DeleteFunc(slices.Clone(held.Hooks), func(hook json.RawMessage) bool {
			var handler struct {
				Args []string `json:"args"`
			}
			return json.Unmarshal(hook, &handler) == nil && slices.Equal(handler.Args, claudeHookArgs)
		})
		if len(others) == len(held.Hooks) {
			kept = append(kept, group)
			continue
		}
		found = true
		if len(others) == 0 {
			continue
		}
		rest, err := members(group)
		if err != nil {
			return nil, found, err
		}
		rest, _ = changeMember(rest, "hooks", func(json.RawMessage) (json.RawMessage, error) { return encoded(others), nil })
		kept = append(kept, object(rest))
	}
	return kept, found, nil
}
