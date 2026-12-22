package mapping

import (
	"testing"

	"cel.dev/cel-go/common/types"
)

// TestAStopIsSharedUnchanged holds that CEL leaves the error every program
// stops with as it is, because estimates run at the same time.
func TestAStopIsSharedUnchanged(t *testing.T) {
	before := errStop.(*types.Err).NodeID()
	types.LabelErrNode(before+1, errStop)
	if after := errStop.(*types.Err).NodeID(); after != before {
		t.Errorf("the shared error named node %d, and now names %d", before, after)
	}
}
