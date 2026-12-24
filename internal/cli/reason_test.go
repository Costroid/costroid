package cli

import (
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
