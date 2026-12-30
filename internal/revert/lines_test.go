package revert

import (
	"slices"
	"strings"
	"testing"
)

const (
	widgets = "example/widgets"
	one     = "9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d"
	two     = "3a7d0c4e91b25f68d0e3c7a1b9f4e2d6c8a05b13"
)

// TestADescriptionNamesWhatTheHostsWrite reads each form git, GitHub and
// GitLab write, and none that a person writes another way, that takes back a
// part, or that names another repository.
func TestADescriptionNamesWhatTheHostsWrite(t *testing.T) {
	for _, c := range []struct {
		name, body string
		gitLab     bool
		numbers    []int
		commits    []string
	}{
		{"GitHub's button", "Reverts example/widgets#1482", false, []int{1482}, nil},
		{"GitHub's button, with a reason below it", "Reverts Example/Widgets#1482\r\n\r\nIt broke the login.", false, []int{1482}, nil},
		{"the number alone", "Some words.\n\nReverts #1482.\n", false, []int{1482}, nil},
		{"two, and one twice", "Reverts #12\nReverts #1482\nReverts #12\n", false, []int{12, 1482}, nil},
		{"another repository", "Reverts example/gadgets#1482", false, nil, nil},
		{"the number of an issue on GitLab", "Reverts #1482", true, nil, nil},
		{"GitLab's button", "This reverts merge request !12", true, []int{12}, nil},
		{"GitLab's button, by the whole path", "This reverts merge request example/widgets!12.", true, []int{12}, nil},
		{"GitLab's button, for another project", "This reverts merge request example/gadgets!12", true, nil, nil},
		{"GitLab's words on GitHub", "This reverts merge request !12", false, nil, nil},
		{"git's line", "This reverts commit " + one + ".", false, nil, []string{one}},
		{"git's line on GitLab, with no full stop", "This reverts commit " + one, true, nil, []string{one}},
		{"git's line for a merge, broken where git breaks it", "This reverts commit " + one + ", reversing\nchanges made to " + two + ".", false, nil, []string{one}},
		{"git's line with a reference", "This reverts commit " + one + " (Add a table, 2026-12-01).", false, nil, []string{one}},
		{"a commit cut short", "This reverts commit " + one[:12] + ".", false, nil, nil},
		{"a part", "This partially reverts commit " + one + ".", false, nil, nil},
		{"all but a part", "This reverts commit " + one + " except the tests.", false, nil, nil},
		{"all but a part, on the next line", "This reverts commit " + one + "\nexcept the tests.", false, nil, nil},
		{"all but a part of a number", "Reverts #1482\nbut keeps the migration.", false, nil, nil},
		{"a sentence", "It reverts #1482 for now.", false, nil, nil},
		{"a list of a squashed branch", "* This reverts commit " + one + ".", false, nil, nil},
		{"a quote", "> Reverts #1482", false, nil, nil},
		{"a template's comment", "<!--\nReverts #1482\n-->\nAdd a table.", false, nil, nil},
		{"a block of code", "How to say it:\n\n```\nReverts #1482\n```\n", false, nil, nil},
		{"after a block of code", "````md\n```\nReverts #1\n```\n````\nReverts #1482", false, []int{1482}, nil},
		{"number zero", "Reverts #0", false, nil, nil},
		{"nothing", "", false, nil, nil},
	} {
		if got := described(c.body, widgets, c.gitLab); !slices.Equal(got.numbers, c.numbers) || !slices.Equal(got.commits, c.commits) {
			t.Errorf("%s: read %+v", c.name, got)
		}
	}
}

// TestAMessageNamesACommit reads git's line in a commit's message, and
// GitLab's on GitLab.
func TestAMessageNamesACommit(t *testing.T) {
	message := "Revert \"Add a table\"\n\nThis reverts commit " + one + ".\n"
	if got := written(message, widgets, false); !slices.Equal(got.commits, []string{one}) || got.numbers != nil {
		t.Errorf("read %+v", got)
	}
	button := "Revert \"Merge branch 'a' into 'main'\"\n\nThis reverts merge request !2"
	if got := written(button, widgets, true); !slices.Equal(got.numbers, []int{2}) {
		t.Errorf("read %+v", got)
	}
	if got := written("Reverts #2", widgets, false); !got.empty() {
		t.Errorf("read %+v", got)
	}
}

func TestATitleOpensWithGitsWord(t *testing.T) {
	for title, want := range map[string]bool{
		`Revert "Add a table"`: true, `Reapply "Add a table"`: true, "Revert": true,
		"Reverting is easier now": false, "Add a Revert button": false, "revert the table": false, "": false,
	} {
		if titled(title) != want {
			t.Errorf("%q: %v", title, !want)
		}
	}
}

func FuzzDescribed(f *testing.F) {
	f.Add("Reverts example/widgets#1482", false)
	f.Add("```\nThis reverts commit "+one+", reversing\nchanges made to "+two+".", true)
	f.Fuzz(func(t *testing.T, body string, gitLab bool) {
		read := described(body, widgets, gitLab)
		for _, commit := range read.commits {
			if !strings.Contains(body, commit) {
				t.Errorf("read %s", commit)
			}
		}
		if slices.Contains(read.numbers, 0) {
			t.Error("read number 0")
		}
	})
}
