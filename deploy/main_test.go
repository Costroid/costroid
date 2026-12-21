package deploy

import (
	"os"
	"testing"

	"github.com/Costroid/costroid/internal/agenttest"
)

// TestMain puts the agents' stubs first on PATH, since these tests start
// processes and name node, so no test can start the machine's own.
func TestMain(m *testing.M) {
	os.Exit(agenttest.Main(m.Run))
}
