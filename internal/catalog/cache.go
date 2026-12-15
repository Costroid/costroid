package catalog

import (
	"fmt"
	"io/fs"
	"regexp"
	"sync"
	"time"

	catalogdata "github.com/Costroid/costroid/catalog"
	"github.com/Costroid/costroid/internal/focus"
)

// releaseName is the form of a release's version, so a version read from a
// row never names another path of the embedded files.
var releaseName = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}$`)

var (
	releasesOnce sync.Mutex
	releases     = map[string]*Catalog{}
)

// Release reads a release the binary carries by its version, once. A version
// it does not carry is an error: the caller then knows nothing of its prices.
func Release(version string) (*Catalog, error) {
	releasesOnce.Lock()
	defer releasesOnce.Unlock()
	if c, ok := releases[version]; ok {
		return c, nil
	}
	if !releaseName.MatchString(version) {
		return nil, fmt.Errorf("catalog: %q is not a release", version)
	}
	sub, err := fs.Sub(catalogdata.Sheets, version)
	if err != nil {
		return nil, fmt.Errorf("catalog: open release %s: %w", version, err)
	}
	c, err := Parse(version, sub)
	if err != nil {
		return nil, err
	}
	releases[version] = c
	return c, nil
}

// PricesCache reports whether the sheet prices a cache read or a cache write
// for the model on the day: a unit price of its own, or, for an empty model,
// the one priced at the sheet's fallback, a fallback cache price. A model the
// sheet prices no cache for has no prompt cache to measure, which is not a
// cache that read nothing.
func (c *Catalog) PricesCache(provider, model string, at time.Time) bool {
	s, ok := c.sheets[provider]
	if !ok {
		return false
	}
	for i := range s.Rows {
		r := &s.Rows[i]
		class := focus.TokenClass(r.TokenClass)
		if class != focus.CacheRead && class.Lifetime() == "" {
			continue
		}
		switch {
		case r.RowType == "unit_price" && r.ModelID == model && s.holdsOn(r, at):
			return true
		case r.RowType == "fallback" && model == "" && s.holdsOn(r, at):
			return true
		}
	}
	return false
}
