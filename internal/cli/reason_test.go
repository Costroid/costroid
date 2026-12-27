package cli

import (
	"io"
	"strings"
	"testing"
)

// TestATextOfARepositoryGivesTheHostOfAJobNoCommand holds that no line of an
// error starts with a command of GitHub, and that none holds one of the form
// that Azure Pipelines and GitHub read anywhere in a line.
func TestATextOfARepositoryGivesTheHostOfAJobNoCommand(t *testing.T) {
	for _, c := range []struct{ text, oneLine, said string }{
		{"shop/web", "shop/web", "shop/web"},
		{"a\n::warning::b", "a?::warning::b", "a\n  | ::warning::b"},
		{"a\r\n\t::add-mask::b\n", "a???::add-mask::b?", "a\n  |  ::add-mask::b"},
		{"a\r::warning::b\u2028::c", "a?::warning::b?::c", "a?::warning::b?::c"},
		{"a ##vso[task.setvariable variable=x]b", "a # #vso[task.setvariable variable=x]b", "a # #vso[task.setvariable variable=x]b"},
		{"###[error]b", "## #[error]b", "## #[error]b"},
		{"## a heading", "## a heading", "## a heading"},
		{"\x1b[2Ja", "?[2Ja", "?[2Ja"},
	} {
		if got := OneLine(c.text); got != c.oneLine {
			t.Errorf("OneLine(%q) = %q, want %q", c.text, got, c.oneLine)
		}
		if got := Reason(c.text); got != c.said {
			t.Errorf("Reason(%q) = %q, want %q", c.text, got, c.said)
		}
	}
	if got := Reason(strings.Repeat("a", 1001)); got != strings.Repeat("a", 1000)+"..." {
		t.Errorf("a long text is cut to %d bytes", len(got))
	}
}

// TestAMessageGivesTheHostOfAJobNoCommand holds that a command's standard error
// carries none, wherever a text of the repository stands in a message, and that
// the lines of a message stay.
func TestAMessageGivesTheHostOfAJobNoCommand(t *testing.T) {
	for text, want := range map[string]string{
		"costroid: a\n  b\tc\n":            "costroid: a\n  b\tc\n",
		"costroid: a::b\n":                 "costroid: a::b\n",
		"costroid: ## a heading\n":         "costroid: ## a heading\n",
		"costroid: a\n::error::b\n":        "costroid: a\n: :error::b\n",
		"costroid: a\n \t\u00a0::error::b": "costroid: a\n \t\u00a0: :error::b",
		"a\n\u200b:\u200b:error::b":        "a\n: :error::b",
		"a #\u200b#vso[task.complete]b":    "a # #vso[task.complete]b",
		"a ##[add-mask]b":                  "a # #[add-mask]b",
		"\x1b[2Ja\r\u0085\u2028::c":        "?[2Ja???::c",
	} {
		var out strings.Builder
		if n, err := NewMessages(&out).Write([]byte(text)); err != nil || n != len(text) || out.String() != want {
			t.Errorf("%q is written as %q, %d, %v, want %q", text, out.String(), n, err, want)
		}
	}
	if _, err := Log(failing{}).Write([]byte("a")); err != io.ErrClosedPipe {
		t.Errorf("a failed write answers %v", err)
	}
}

type failing struct{}

func (failing) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
