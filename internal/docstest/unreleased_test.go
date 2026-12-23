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
	{"savings.md", "# Find the savings in what already runs"},
	{"README.md", "- [`savings.md`](savings.md)"},
	{"output.md", "| `costroid infra savings` | What"},
	{"output.md", "| `costroid infra savings` | `costroid.savings/0.1`"},
	{"infrastructure.md", "- [Find the savings in what already runs]"},
	{"infrastructure.md", "The third column is what a pull request says"},
	{"troubleshooting.md", "### Savings from a state"},
	{"agents.md", "### The web searches of a figure"},
	{"agents.md", "## Avoidable charges"},
	{"agents.md", "## When a report is too long"},
	{"troubleshooting.md", "| `The machine block has no room in this comment.` |"},
	{"infrastructure.md", "### Data that a free endpoint carries"},
	{"bases.md", "### Web searches"},
	{"export.md", "### An estimate that priced nothing"},
	{"export.md", "### What the newest rows add"},
	{"infrastructure.md", "#### The change at each SKU"},
	{"otlp.md", "| `costroid.web_searches` |"},
	{"reconcile.md", "Web searches are no tokens,"},
	{"infrastructure.md", "| `aws_opensearch_domain`, `aws_elasticsearch_domain` | The domain's ARN"},
	{"infrastructure.md", "| `aws_elasticache_replication_group` | The ARN of each node"},
	{"infrastructure.md", "| `aws_rds_cluster` that is a Multi-AZ cluster | The ARN"},
	{"infrastructure.md", "| `azurerm_postgresql_flexible_server` | The server's id"},
	{"infrastructure.md", "| `aws_ebs_volume` that states no `type` |"},
	{"infrastructure.md", "| `aws_db_instance` with PostgreSQL, MySQL or MariaDB, and"},
	{"infrastructure.md", "| `aws_docdb_cluster_instance` of a cluster on version 4.0"},
	{"infrastructure.md", "| `aws_neptune_cluster_instance` of a cluster on engine 1.1.0.0"},
	{"infrastructure.md", "| `azurerm_managed_disk` of `Premium_LRS` that states its zone"},
	{"infrastructure.md", "| `azurerm_service_plan` of size `S1` to `S3`"},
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
