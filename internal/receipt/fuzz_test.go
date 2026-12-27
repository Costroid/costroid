package receipt

import (
	"os"
	"path/filepath"
	"testing"
)

// FuzzParse reads a comment's body as a receipt.
func FuzzParse(f *testing.F) {
	files, err := filepath.Glob(filepath.Join("testdata", "receipt-v0.2", "*", "*.json"))
	if err != nil || len(files) == 0 {
		f.Fatalf("no recorded receipt: %v", err)
	}
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(Marker + "\n" + fenceOpen + string(data) + fenceClose + "\n")
	}
	f.Fuzz(func(t *testing.T, body string) { _, _ = Parse(body) })
}
