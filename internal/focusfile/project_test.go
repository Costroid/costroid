package focusfile

import (
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
)

// TestAnyNameOfAProjectIsWritten gives names a person can choose: each is
// written in a form the comment can show, and reads back from a row.
func TestAnyNameOfAProjectIsWritten(t *testing.T) {
	long := strings.Repeat("live/eu/", 9)
	for given, want := range map[string]string{
		"network":                            "network",
		" live/eu-central-1/shop default ":   "live/eu-central-1/shop default",
		"a`b|c<d>;monthly change 9":          "a?b?c?d??monthly change 9",
		"två\nrader":                         "tv??rader",
		"  ":                                 "",
		long:                                 long[:48] + "...#",
		strings.Repeat("n", 64):              strings.Repeat("n", 64),
		"module.shop[\"eu\"] of (live), v1.": "module.shop[\"eu\"] of (live), v1.",
	} {
		name := ProjectName(given)
		if given == long {
			if len(name) != 64 || !strings.HasPrefix(name, want) || name == ProjectName(long+"x") {
				t.Errorf("a long name is written %q", name)
			}
		} else if name != want {
			t.Errorf("%q is written %q, want %q", given, name, want)
		}
		if name == "" {
			continue
		}
		prior, change := decimal.MustParse("1"), decimal.MustParse("2")
		text := Notes{Project: name, Prior: &prior, Change: &change}.DescribeName("a.b")
		if read := ReadNotes(text); !IsProjectName(name) || read.Project != name || read.Change.String() != "2" || Resource(text) != "a.b" {
			t.Errorf("%q reads back as %+v", text, read)
		}
	}
	for _, other := range []string{"project ", "project a`b", "project  a", "project " + strings.Repeat("n", 65), "Project a"} {
		if read := ReadNotes("resource name a.b; " + other); read.Project != "" {
			t.Errorf("%q read as the project %q", other, read.Project)
		}
	}
}

func TestAPlanWithNoResourceNamesNone(t *testing.T) {
	prior := decimal.Decimal{}
	if text := (Notes{Project: "shop", Prior: &prior, Change: &prior}).DescribeName(""); text != "project shop; prior monthly cost 0; monthly change 0" || Resource(text) != "" {
		t.Errorf("the description is %q", text)
	}
}
