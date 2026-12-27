package export

import (
	"slices"
	"testing"
)

// TestATagIsSharedOnlyWhereNoRowLacksIt keeps a tag only where all three rows carry
// a value of it, whichever row lacks one, and lists every other tag once, in
// order.
func TestATagIsSharedOnlyWhereNoRowLacksIt(t *testing.T) {
	order := [][]string{{"team", "zone", "agent", "task"}, {"team", "zone", "agent", "repo"}, {"team", "zone", "agent", "task", "repo"}}
	tags := []map[string]string{
		{"team": "core", "zone": "", "agent": "a", "task": "t"},
		{"team": "core", "zone": "z", "agent": "", "repo": "r"},
		{"team": "shop", "zone": "z", "agent": "a", "task": "t", "repo": "r"},
	}
	kept, omitted := sharedTags(order, tags)
	if !slices.Equal(kept, []string{"team"}) || !slices.Equal(omitted, []string{"agent", "repo", "task", "zone"}) {
		t.Errorf("kept %q, omitted %q", kept, omitted)
	}
}
