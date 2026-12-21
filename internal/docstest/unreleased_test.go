package docstest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// unreleasedMark is the sentence that marks a part of the docs main has and
// no release does yet. It names the latest release, so the pin that moves the
// docs to the next one refuses each mark, and the release removes them.
var unreleasedMark = regexp.MustCompile("In no release yet: this is on `main`, after ([0-9A-Za-z.-]+)\\.")

// unreleased are the parts of the docs main has and the latest release does
// not: a page, and the first line of it that names the part, a heading or a
// table row. Each must stand under a heading whose section opens with the
// mark, or carry the mark on its own line. A release removes the marks and
// empties this list.
var unreleased = []struct{ page, line string }{
	{"agents.md", "## Prompt cache"},
	{"configuration.md", "| `policy.infrastructure_budget` |"},
	{"configuration.md", "| `workload` |"},
	{"configuration.md", "`workload` takes 1 to 128"},
	{"export.md", "### The FOCUS 1.5 columns and the request key"},
	{"export.md", "#### The opportunities a pull request names"},
	{"export.md", "#### Closures and sweeps"},
	{"infrastructure.md", "## Estimate a Terraform plan"},
	{"infrastructure.md", "## An HCP Terraform cost estimate"},
	{"infrastructure.md", "| `infrastructure-format` "},
	{"infrastructure.md", "| `infrastructure-currency` "},
	{"infrastructure.md", "## Price a plan in the action"},
	{"otlp.md", "| `focus.workload.id` |"},
	{"otlp.md", "| `focus.task.id` |"},
	{"otlp.md", "## The FOCUS keys"},
	{"policy.md", "## The infrastructure budget"},
	{"prices.md", "# Build cloud price shards"},
	{"prompt-cache.md", "# Read the prompt-cache figures"},
	{"serve.md", "### The FOCUS keys"},
	{"tags.md", "## Name a workload for every run"},
	{"tags.md", "| `workload` "},
	{"terms.md", "# Read Costroid's figures"},
	{"troubleshooting.md", "## A low prompt-cache hit rate"},
	{"troubleshooting.md", "| `costroid: merge <id> names <count>"},
	{"troubleshooting.md", "| `costroid: warning: merge <id> names the first"},
	{"troubleshooting.md", "| `costroid: warning: merge <id> leaves out"},
	{"troubleshooting.md", "| `costroid: merge <id> went without"},
	{"troubleshooting.md", "| `costroid: a Costroid-Opportunity: line"},
	{"troubleshooting.md", "## Sending closures to Costroid Platform"},
	{"troubleshooting.md", "## Building price shards"},
	{"troubleshooting.md", "## Estimating a Terraform plan"},
	{"README.md", "- [`prices.md`]"},
	{"README.md", "- [`prompt-cache.md`]"},
	{"README.md", "- [`terms.md`]"},
}

// latestRelease is the version of the first release CHANGELOG.md describes.
func latestRelease(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`(?m)^## ([0-9][0-9A-Za-z.-]*) \(`).FindSubmatch(data)
	if found == nil {
		t.Fatal("CHANGELOG.md describes no release")
	}
	return string(found[1])
}

// level is the heading level of a line, 0 when it is no heading.
func level(line string) int {
	marks := len(line) - len(strings.TrimLeft(line, "#"))
	if marks == 0 || marks > 6 || !strings.HasPrefix(line[marks:], " ") {
		return 0
	}
	return marks
}

// marked says whether the line at index of lines carries the mark, or stands
// under a heading, its own or any above it, whose section opens with it.
func marked(lines []string, index int) bool {
	if unreleasedMark.MatchString(lines[index]) {
		return true
	}
	opens := func(heading int) bool {
		for _, line := range lines[heading+1:] {
			if strings.TrimSpace(line) == "" {
				continue
			}
			return strings.HasPrefix(line, "> ") && unreleasedMark.MatchString(line)
		}
		return false
	}
	below := 7
	for i := index; i >= 0; i-- {
		if depth := level(lines[i]); depth > 0 && depth < below {
			if opens(i) {
				return true
			}
			below = depth
		}
	}
	return false
}

// TestTheDocsMarkWhatNoReleaseHasYet holds each part of the docs that main
// has and the latest release does not to the mark, so a reader who installs
// the release the recipes pin is not sent to a command, a flag, a key, an
// input or an attribute that release refuses. Every mark names the latest
// release CHANGELOG.md describes.
func TestTheDocsMarkWhatNoReleaseHasYet(t *testing.T) {
	release := latestRelease(t)
	pages := map[string][]string{}
	read := func(page string) []string {
		if lines, ok := pages[page]; ok {
			return lines
		}
		data, err := os.ReadFile(filepath.Join("../../docs", page))
		if err != nil {
			t.Fatal(err)
		}
		pages[page] = strings.Split(string(data), "\n")
		return pages[page]
	}
	for _, part := range unreleased {
		lines := read(part.page)
		index := -1
		for i, line := range lines {
			if strings.HasPrefix(line, part.line) {
				index = i
				break
			}
		}
		if index < 0 {
			t.Errorf("docs/%s has no line that opens with %q", part.page, part.line)
			continue
		}
		if !marked(lines, index) {
			t.Errorf("docs/%s:%d is in no release yet and is not marked: %s", part.page, index+1, part.line)
		}
	}
	all, err := filepath.Glob("../../docs/*.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range append(all, "../../README.md") {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			for _, mark := range unreleasedMark.FindAllStringSubmatch(line, -1) {
				if mark[1] != release {
					t.Errorf("%s:%d marks a part as after %s, and the latest release is %s", filepath.Base(path), i+1, mark[1], release)
				}
			}
			if strings.Contains(line, "In no release yet") && !unreleasedMark.MatchString(line) {
				t.Errorf("%s:%d writes the mark otherwise: %s", filepath.Base(path), i+1, line)
			}
		}
	}
}
