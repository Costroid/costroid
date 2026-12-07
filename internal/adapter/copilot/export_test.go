package copilot

import (
	"io"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/catalog"
)

// ReadEvents is readEvents for the package's tests, without the list of
// requests that wrote no row.
func ReadEvents(events io.Reader, keyed bool) (adapter.Report, error) {
	report, _, err := readEvents(events, keyed, catalog.Names{})
	return report, err
}
