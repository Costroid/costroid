// Package sample holds the tests that testparts' own tests run.
package sample

import (
	"fmt"
	"os"
	"testing"
)

func TestPasses(t *testing.T) {
	t.Run("a part", func(*testing.T) {})
}

func TestSkips(t *testing.T) { t.Skip("nothing to do") }

func TestFails(t *testing.T) {
	if os.Getenv("SAMPLE") == "fail" {
		t.Error("asked to fail")
	}
}

func TestLeaves(*testing.T) {
	switch os.Getenv("SAMPLE") {
	case "leave":
		os.Exit(0)
	case "claim":
		fmt.Println("--- PASS: TestLast (0.00s)")
		os.Exit(3)
	}
}

func TestLast(*testing.T) {}

func FuzzSeeds(f *testing.F) {
	f.Add(1)
	f.Fuzz(func(*testing.T, int) {})
}

func Example() {
	fmt.Println("said")
	// Output: said
}
