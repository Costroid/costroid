package main

import (
	"io"
	"strings"
	"unicode"
)

// azureLog is what a report writes to in a build of Azure Pipelines. The agent
// there reads a job's log and obeys a line that holds ##vso[ or ##[
// (https://learn.microsoft.com/en-us/azure/devops/pipelines/scripts/logging-commands,
// read 2026-12-22). A warning can quote text from the rows, which another job
// wrote from the change, so no two number signs leave here side by side.
type azureLog struct {
	to io.Writer
	// json says the text is JSON, which keeps its value: a number sign stands
	// only within a string there, where its escape reads the same.
	json bool
}

func (l azureLog) Write(p []byte) (int, error) {
	text := string(p)
	if l.json {
		text = strings.ReplaceAll(text, "#", `\u0023`)
	} else {
		text = apart(text)
	}
	if _, err := io.WriteString(l.to, text); err != nil {
		return 0, err
	}
	return len(p), nil
}

// apart sets a space between number signs that stand side by side. A character
// with no width between two of them goes, because a reader that skips it would
// see the two together.
func apart(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, text)
	for strings.Contains(text, "##") {
		text = strings.ReplaceAll(text, "##", "# #")
	}
	return text
}
