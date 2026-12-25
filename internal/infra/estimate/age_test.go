package estimate

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/prices"
)

// TestTheAgeOfThePricesIsFromTheDayTheirListsWereRead prices one server,
// which reads three lists. The bundle holds many more, whose age says nothing
// of the plan's prices, and a list AWS has not changed since
// September states today's prices when it is read today.
func TestTheAgeOfThePricesIsFromTheDayTheirListsWereRead(t *testing.T) {
	planned := estimatetest.At
	day := func(ago int) string { return planned.AddDate(0, 0, -ago).Format(prices.TimeLayout) }
	type dates struct{ published, read string }
	for name, c := range map[string]struct {
		used, unused dates
		age          int
	}{
		"an old list read today":              {dates{day(95), day(0)}, dates{day(14), day(0)}, 0},
		"a list read 40 days ago":             {dates{day(95), day(40)}, dates{day(14), day(0)}, 40},
		"another list read 40 days ago":       {dates{day(14), day(0)}, dates{day(95), day(40)}, 0},
		"a list with no day of reading":       {dates{day(95), ""}, dates{day(14), day(0)}, 95},
		"another list with no day of reading": {dates{day(14), day(0)}, dates{day(95), ""}, 0},
		"every list read 40 days ago":         {dates{day(95), day(40)}, dates{day(95), day(40)}, 40},
	} {
		f := ownFixture(t)
		used := 0
		for i := range f.bundle.Manifest.Sources {
			source := &f.bundle.Manifest.Sources[i]
			from := c.unused
			if slices.Contains([]string{"AmazonEC2", "AmazonVPC", "AWSDataTransfer"}, source.Service) && source.Region == "eu-central-1" {
				from = c.used
				used++
			}
			source.PublicationDate, source.RetrievedAt = from.published, from.read
		}
		if used != 3 {
			t.Fatalf("the bundle holds %d of the 3 lists the plan is priced from", used)
		}
		result, _ := f.run(t, filepath.Join("testdata", "plans", "minimal"))
		if result.PricesAge != c.age || !result.PricesFrom.Equal(planned.AddDate(0, 0, -c.age)) {
			t.Errorf("%s: the prices are of %s, %d days old, want %d", name, result.PricesFrom.Format(prices.TimeLayout), result.PricesAge, c.age)
		}
	}
}
