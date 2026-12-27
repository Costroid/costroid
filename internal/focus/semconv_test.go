package focus

import (
	"strings"
	"testing"
)

// TestATaskIDSplitsIntoTheTagsItWasMadeOf makes a task id of each pair of
// tags and reads it back. A pair that misses either tag's rule makes none, and
// no value in another form splits.
func TestATaskIDSplitsIntoTheTagsItWasMadeOf(t *testing.T) {
	for _, pair := range [][2]string{
		{"github.com/example/widgets", "1423"},
		{"gitlab.example.com/group/sub/project", "7"},
		{"github.com/example/widgets.go", "99999999999999999999"},
		{"github.com/example/" + strings.Repeat("w", 237), "7"},
	} {
		id := TaskID(map[string]string{TagRepo: pair[0], TagPR: pair[1]})
		repo, pull, ok := SplitTaskID(id)
		if !ok || repo != pair[0] || pull != pair[1] {
			t.Errorf("%v makes %q, which splits into %q %q %v", pair, id, repo, pull, ok)
		}
	}
	for _, pair := range [][2]string{
		{"github.com/example/widgets", ""},
		{"", "1423"},
		{"github.com/Example/widgets", "1423"},
		{"github.com/example/widgets", "01423"},
		{"widgets", "1423"},
		{"github.com/example/" + strings.Repeat("w", 238), "7"},
	} {
		if id := TaskID(map[string]string{TagRepo: pair[0], TagPR: pair[1]}); id != "" {
			t.Errorf("%v makes the task id %q", pair, id)
		}
	}
	for _, id := range []string{"", "1423", "UNLINKED", "ENG-142", "github.com/example/widgets", "github.com/example/widgets#", "#1423", "github.com/example/widgets#14#23", "github.com/example/widgets#0"} {
		if repo, pull, ok := SplitTaskID(id); ok {
			t.Errorf("%q splits into %q %q", id, repo, pull)
		}
	}
}

// TestTheWorkloadIsTheAgentUnlessNamed reads a row's workload.
func TestTheWorkloadIsTheAgentUnlessNamed(t *testing.T) {
	for _, test := range []struct {
		tags map[string]string
		want string
	}{
		{map[string]string{TagAgent: "codex"}, "codex"},
		{map[string]string{TagAgent: "codex", TagWorkload: "payments-assist"}, "payments-assist"},
		{map[string]string{TagWorkload: "payments-assist"}, "payments-assist"},
		{map[string]string{}, ""},
	} {
		if got := Workload(test.tags); got != test.want {
			t.Errorf("%v reads as %q, want %q", test.tags, got, test.want)
		}
	}
}
