package main

import (
	"testing"

	"github.com/Costroid/costroid/internal/contracttest"
)

// example is one of the contract's examples, held to the SHA-256 of the file
// the contract published.
func example(t *testing.T, name string) []byte {
	t.Helper()
	return contracttest.Example(t, name)
}

// contractExamples is contracttest's copy of the contract's examples, by the
// path each has in the version's examples directory, as this package's tests
// read it. TestTheSendersHoldTheContractsOwnExamples holds each to the SHA-256
// of the published file.
var contractExamples = heldExamples()

func heldExamples() map[string]struct{ body string } {
	held := make(map[string]struct{ body string }, len(contracttest.Examples))
	for name, published := range contracttest.Examples {
		held[name] = struct{ body string }{published.Body}
	}
	return held
}
