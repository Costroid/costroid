package claudecode

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
)

// The members of a session file's line that can name a request.
var (
	requestIDMember  = regexp.MustCompile(`"requestId":"[^"]*",?`)
	requestRefMember = regexp.MustCompile(`"requestRef":"[^"]*",?`)
	messageIDMember  = regexp.MustCompile(`"id":"msg_[^"]*"`)
	costStateLines   = regexp.MustCompile(`(?m)^.*"type":"cost-state".*\n`)
)

// stopSession is the id of the recording that stopped at its cap.
const stopSession = "00000000-0000-4000-8000-000000000003"

// noRequestID is a session file as Claude Code 2.1.358 writes it behind a
// gateway that passes no request-id header on: the same lines, and no
// requestId.
func noRequestID(text string) string { return requestIDMember.ReplaceAllString(text, "") }

// messageIDAlone is such a file of a version that names no requestRef either.
func messageIDAlone(text string) string {
	return requestRefMember.ReplaceAllString(noRequestID(text), "")
}

// oneMessageID is such a file where the gateway gives every message one id.
func oneMessageID(text string) string {
	return messageIDMember.ReplaceAllString(noRequestID(text), `"id":"msg_same"`)
}

// TestARequestWithNoRequestIDCounts: the figures are the recording's own,
// from the session files, whatever is left to name a request by.
func TestARequestWithNoRequestIDCounts(t *testing.T) {
	outsideCI(t)
	for name, keep := range map[string]func(string) bool{"ended": everyLine, "stopped": noResult} {
		want, err := replayWith(t, "budget-stop", stopSession, func(text string) string { return text }, keep)
		if err != nil {
			t.Fatal(err)
		}
		for form, edit := range map[string]func(string) string{"request ref": noRequestID, "message id": messageIDAlone, "one message id": oneMessageID} {
			got, err := replayWith(t, "budget-stop", stopSession, edit, keep)
			if err != nil {
				t.Errorf("%s, %s: %v", name, form, err)
				continue
			}
			if got.CostSource != SourceSessionFile || len(got.Requests) != len(want.Requests) || sum(got.Requests) != sum(want.Requests) || !slices.Equal(got.Warnings, want.Warnings) {
				t.Errorf("%s, %s: %d requests from %s, %+v, warnings %q; want %d, %+v, %q", name, form,
					len(got.Requests), got.CostSource, sum(got.Requests), got.Warnings, len(want.Requests), sum(want.Requests), want.Warnings)
			}
		}
	}
}

// noID is such a file where the gateway gives a message no id either.
func noID(text string) string {
	return messageIDMember.ReplaceAllString(messageIDAlone(text), `"id":null`)
}

// TestAnAnswerThatNothingNamesIsSaid: a run falls to its result's totals. With
// no result, and in a nested session, nothing states the cost.
func TestAnAnswerThatNothingNamesIsSaid(t *testing.T) {
	outsideCI(t)
	report, err := replayWith(t, "budget-stop", stopSession, noID, everyLine)
	if err != nil || report.CostSource != SourceStream || sum(report.Requests).Output != resultTotals(t, "budget-stop").OutputTokens || !holdsWarning(report.Warnings, "the session files name no request") {
		t.Errorf("%d requests from %s, %q, err %v", len(report.Requests), report.CostSource, report.Warnings, err)
	}
	const said = "nothing that tells the answer from another, so"
	if _, err := replayWith(t, "budget-stop", stopSession, noID, noResult); err == nil || !strings.Contains(err.Error(), said) {
		t.Errorf("stopped: %v", err)
	}

	config, project := agentTree(t)
	nestedAt(inside, inside.Add(time.Second)).writeIn(t, project)
	rewrite(t, filepath.Join(project, nestedSession+".jsonl"), messageIDAlone)
	if report := finishTree(t, config); len(report.Nested) != 0 || !warned(report, said) {
		t.Errorf("nested: %q", report.Warnings)
	}

	config = installFrom(t, sdkTS, sdkSession)
	rewrite(t, filepath.Join(config, "projects", "-work", sdkSession+".jsonl"), func(text string) string { return noID(costStateLines.ReplaceAllString(text, "")) })
	if report := readSDK(t, SDKAgent{ConfigDir: config, Dir: "/work"}); len(report.Requests) != 0 || !holdsWarning(report.Warnings, said) {
		t.Errorf("SDK: %q", report.Warnings)
	}
}

// TestOneMessageIDForTwoAnswers: a line of 2.1.358 states the requestRef that
// tells them apart. An older line states the message's id alone: a message's
// own lines state one input and count once, with the last line's output, and an
// answer to another input is left out and said.
func TestOneMessageIDForTwoAnswers(t *testing.T) {
	line := func(ref string, input, output int) string {
		if ref != "" {
			ref = `"requestRef":"` + ref + `",`
		}
		return fmt.Sprintf(`{"type":"assistant",%s"timestamp":"2026-12-01T10:00:0%dZ","message":{"id":"m","model":"claude-opus-5-6","usage":{"input_tokens":%d,"output_tokens":%d}}}`+"\n", ref, output, input, output)
	}
	for name, c := range map[string]struct {
		file    string
		outputs []int64
		unnamed int
	}{
		"two requests":                   {line("a", 10, 1) + line("a", 10, 2) + line("b", 10, 3), []int64{2, 3}, 0},
		"one message on two lines":       {line("", 10, 1) + line("", 10, 2), []int64{2}, 0},
		"its input stated at its end":    {line("", 0, 1) + line("", 10, 2), []int64{2}, 0},
		"another answer under one id":    {line("", 10, 1) + line("", 10, 2) + line("", 20, 3), []int64{2}, 1},
		"the same answer, copied before": {line("", 10, 1) + line("", 10, 1), []int64{1}, 0},
	} {
		requests, facts, err := readSessionData([]byte(c.file))
		var outputs []int64
		for _, request := range requests {
			outputs = append(outputs, request.Tokens.Output)
		}
		if err != nil || !slices.Equal(outputs, c.outputs) || facts.unnamed != c.unnamed {
			t.Errorf("%s: outputs %v, %d left out, err %v", name, outputs, facts.unnamed, err)
		}
	}
}

// TestANestedSessionWithNoRequestIDIsCounted: no result states what it cost,
// so a session read as empty would be lost without a word.
func TestANestedSessionWithNoRequestIDIsCounted(t *testing.T) {
	config, project := agentTree(t)
	nestedAt(inside, inside.Add(time.Second)).writeIn(t, project)
	rewrite(t, filepath.Join(project, nestedSession+".jsonl"), noRequestID)
	report := finishTree(t, config)
	if len(report.Nested) != 1 || sum(report.Nested[0].Requests) != (adapter.Tokens{InputUncached: 1000, Output: 200}) {
		t.Errorf("%+v", report.Nested)
	}
}

// TestAnSDKSessionWithNoRequestIDIsCounted: with the totals of its cost-state
// line, and with none, as a program that was killed leaves it.
func TestAnSDKSessionWithNoRequestIDIsCounted(t *testing.T) {
	outsideCI(t)
	for name, edit := range map[string]func(string) string{
		"ended":  func(text string) string { return text },
		"killed": func(text string) string { return costStateLines.ReplaceAllString(text, "") },
	} {
		read := func(edits ...func(string) string) adapter.Report {
			config := installFrom(t, sdkTS, sdkSession)
			for _, edit := range edits {
				rewrite(t, filepath.Join(config, "projects", "-work", sdkSession+".jsonl"), edit)
			}
			return readSDK(t, SDKAgent{ConfigDir: config, Dir: "/work"})
		}
		got, want := read(edit, noRequestID), read(edit)
		if len(want.Requests) == 0 || len(got.Requests) != len(want.Requests) || sum(got.Requests) != sum(want.Requests) || !slices.Equal(got.Warnings, want.Warnings) {
			t.Errorf("%s: %d requests, %+v, %q; want %d, %+v, %q", name, len(got.Requests), sum(got.Requests), got.Warnings, len(want.Requests), sum(want.Requests), want.Warnings)
		}
	}
}

// TestReadPastCountsAnswersThatNameNoRequest: a fork's copy keeps the request
// ref, so it is told as one that names its request is. What Claude Code writes
// itself is no request.
func TestReadPastCountsAnswersThatNameNoRequest(t *testing.T) {
	named := func(ref, branch, maker string) string {
		return strings.Replace(noRequestID(pastLine("", branch, maker)), `"type":"assistant",`, `"type":"assistant","requestRef":"`+ref+`",`, 1)
	}
	own := strings.Replace(named("r9", "main", ""), "claude-opus-5-6", syntheticModel, 1)
	config := pastFiles(t, [2]string{"b.jsonl", named("r1", "fork", "a") + named("r2", "fork", "") + own}, [2]string{"a.jsonl", named("r1", "main", "") + named("r1", "main", "")})
	if got, want := pastFacts(t, config, time.Time{}), "a/main/r1 b/fork/r2"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
	older := requestRefMember.ReplaceAllString(named("r1", "main", ""), "")
	if got, want := pastFacts(t, pastFiles(t, [2]string{"a.jsonl", older + older}), time.Time{}), "a/main/m@2026-12-01T10:00:00Z"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
	nameless := strings.Replace(older, `"id":"m",`, "", 1)
	if got, want := pastFacts(t, pastFiles(t, [2]string{"a.jsonl", nameless}), time.Time{}), "unread:a.jsonl"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
}

func rewrite(t *testing.T, path string, edit func(string) string) {
	t.Helper()
	before := string(mustReadFile(t, path))
	after := edit(before)
	if err := os.WriteFile(path, []byte(after), 0o644); err != nil {
		t.Fatal(err)
	}
}
