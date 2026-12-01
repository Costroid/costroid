//go:build !race

package policy

import "os"

// exitChild ends a child of this test binary with code.
func exitChild(code int) {
	os.Exit(code)
}
