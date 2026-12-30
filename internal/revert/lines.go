// Package revert reads which merged pull requests a merged pull request says
// it reverted, from the words that git, GitHub and GitLab write by
// themselves. It compares no code: what it finds is the pull request's own
// word.
package revert

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// signs are what a text names as reverted: pull requests by number, and
// commits. Each stands once, in the order written.
type signs struct {
	numbers []int
	commits []string
}

func (s signs) empty() bool { return len(s.numbers) == 0 && len(s.commits) == 0 }

func (s *signs) add(other signs) {
	for _, number := range other.numbers {
		if !slices.Contains(s.numbers, number) {
			s.numbers = append(s.numbers, number)
		}
	}
	for _, commit := range other.commits {
		if !slices.Contains(s.commits, commit) {
			s.commits = append(s.commits, commit)
		}
	}
}

var (
	// gitHubLine is what GitHub's Revert button writes in the description.
	gitHubLine = regexp.MustCompile(`(?m)^ {0,3}Reverts ([\w.-]+/[\w.-]+)?#([1-9][0-9]{0,9})\.?[ \t\r]*$`)
	// gitLabLine is what GitLab's writes, in the commit and the description.
	gitLabLine = regexp.MustCompile(`(?m)^ {0,3}This reverts merge request ([\w./-]+)?!([1-9][0-9]{0,9})\.?[ \t\r]*$`)
	// commitLine is what git revert writes. git breaks the line of a merge
	// after "reversing", and with --reference it writes the commit's title
	// and day in brackets.
	commitLine = regexp.MustCompile(`(?m)^ {0,3}This reverts commit ([0-9a-f]{64}|[0-9a-f]{40})(?:,\s+reversing\s+changes\s+made\s+to\s+[0-9a-f]{7,64})?(?: \([^\n]*\))?\.?[ \t\r]*$`)
	// inPart opens the line after one that is taken back in part.
	inPart = regexp.MustCompile(`^\n?[ \t]*(?i:except|but)\b`)

	titlePattern   = regexp.MustCompile(`^(?:Revert|Reapply)\b`)
	commentPattern = regexp.MustCompile(`(?s)<!--.*?(?:-->|$)`)
	fencePattern   = regexp.MustCompile("^ {0,3}(```+|~~~+)")
)

// titled reports a title that opens with one of git's two words.
func titled(title string) bool { return titlePattern.MatchString(title) }

// described are the signs of a description. What a reader of the page does
// not see, a comment, and a block of code, name nothing.
func described(body, repository string, gitLab bool) signs {
	line := gitHubLine
	if gitLab {
		line = gitLabLine
	}
	return found(prose(body), repository, line)
}

// written are the signs of a commit's message.
func written(message, repository string, gitLab bool) signs {
	if gitLab {
		return found(message, repository, gitLabLine)
	}
	return found(message, repository, nil)
}

// found reads the lines of a text. A number of another repository than
// repository, which is the host's path of it, is not one of its pull
// requests.
func found(text, repository string, numbered *regexp.Regexp) signs {
	var read signs
	if numbered != nil {
		for _, at := range numbered.FindAllStringSubmatchIndex(text, -1) {
			if inPart.MatchString(text[at[1]:]) || at[2] >= 0 && !strings.EqualFold(text[at[2]:at[3]], repository) {
				continue
			}
			number, _ := strconv.Atoi(text[at[4]:at[5]])
			read.add(signs{numbers: []int{number}})
		}
	}
	for _, at := range commitLine.FindAllStringSubmatchIndex(text, -1) {
		if !inPart.MatchString(text[at[1]:]) {
			read.add(signs{commits: []string{text[at[2]:at[3]]}})
		}
	}
	return read
}

// prose is a description without its comments and its blocks of code.
func prose(body string) string {
	body = commentPattern.ReplaceAllString(strings.ReplaceAll(body, "\r\n", "\n"), "")
	var kept strings.Builder
	fence := ""
	for line := range strings.Lines(body) {
		mark := fencePattern.FindStringSubmatch(line)
		switch {
		case mark != nil && fence == "":
			fence = mark[1]
		case mark != nil && strings.HasPrefix(mark[1], fence):
			fence = ""
		case fence == "":
			kept.WriteString(line)
		}
	}
	return kept.String()
}
