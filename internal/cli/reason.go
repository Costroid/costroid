package cli

import (
	"io"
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

// lineCommand is a line that GitHub reads as a command, which space may come before.
var lineCommand = regexp.MustCompile(`(?m)^([\s\p{Z}]*):(:)`)

// Harmless is text for a person at a terminal or for the log of a job, with
// nothing in it that steers the one or gives the host of the other a command. A
// plan, a manifest or a price list can hold any text, and a message repeats some
// of it. Its lines stay: a message can have more than one. A character with no
// width goes, because a host that skips it reads what stands on its two sides
// together.
func Harmless(text string) string {
	text = strings.Map(func(char rune) rune {
		switch {
		case char == '\n' || char == '\t':
			return char
		case unicode.Is(unicode.Cf, char):
			return -1
		case unicode.IsControl(char) || char == '\u2028' || char == '\u2029':
			return '?'
		}
		return char
	}, text)
	return lineCommand.ReplaceAllString(jobCommand.ReplaceAllString(text, "# $1"), "$1: $2")
}

// Log is a writer that sends to the text that Harmless makes of what it is given.
// It is for text that a person reads, never for an object that a program reads.
func Log(to io.Writer) io.Writer { return logWriter{to} }

type logWriter struct{ to io.Writer }

func (l logWriter) Write(p []byte) (int, error) {
	if _, err := l.to.Write([]byte(Harmless(string(p)))); err != nil {
		return 0, err
	}
	return len(p), nil
}
