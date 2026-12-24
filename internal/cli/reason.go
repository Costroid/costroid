package cli

import (
	"regexp"
	"strings"
	"unicode"
)

// maxSaid bounds what an error repeats of another program.
const maxSaid = 1000

// jobCommand is the start of a command that the hosts of jobs read in the middle
// of a line too: ##[group] of GitHub and Azure Pipelines, ##vso[ of the second.
var jobCommand = regexp.MustCompile(`#(#[A-Za-z]*\[)`)

// OneLine takes out of a text of the repository what ends a line, steers a
// terminal or gives the host of a job a command. GitHub and Azure Pipelines read
// commands in what a job prints.
func OneLine(text string) string {
	return jobCommand.ReplaceAllString(strings.Map(func(char rune) rune {
		if unicode.IsControl(char) || char == '\u2028' || char == '\u2029' {
			return '?'
		}
		return char
	}, text), "# $1")
}

// Reason is what another program printed as it failed, for an error to repeat. That
// can hold text of the repository, so each line after the first starts with a
// mark, and none starts with a command to the host of the job.
func Reason(text string) string {
	text = strings.TrimSpace(strings.ToValidUTF8(text, ""))
	if len(text) > maxSaid {
		text = strings.ToValidUTF8(text[:maxSaid], "") + "..."
	}
	var lines []string
	for line := range strings.Lines(text) {
		lines = append(lines, OneLine(strings.ReplaceAll(strings.TrimRight(line, "\r\n"), "\t", " ")))
	}
	return strings.Join(lines, "\n  | ")
}
