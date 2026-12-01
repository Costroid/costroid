//go:build race

package policy

import (
	"os"
	"runtime"
	"syscall"
)

// exitChild ends a child of this test binary with code. At a clean exit the
// race detector sleeps for a second, for reports still being written, and
// the parent waits out that second on every child, inside the child's bound.
// A child that has answered has no work left to race, so one that found no
// race exits at once. One that found a race exits through os.Exit, which
// makes its exit code 66, so the parent reads no answer and the test fails.
func exitChild(code int) {
	if code == 0 && runtime.RaceErrors() == 0 {
		syscall.Exit(0)
	}
	os.Exit(code)
}
