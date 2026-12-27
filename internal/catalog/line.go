package catalog

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
)

// lines are the shapes of the names whose line and version can be read, one
// for each developer whose sheet prices a model by its own name. The group
// "line" is what stays the same from one version to the next, and holds the
// name of a variant: gpt-6.3-astra-law is a later version of
// gpt-6.2-astra-law, never of gpt-6.2-astra. The version is at most two short
// numbers, so a snapshot's date is never read as one. A name of any other
// shape has no line.
var lines = []*regexp.Regexp{
	regexp.MustCompile(`^claude-(?P<line>[a-z]+)-(?P<major>\d{1,2})(?:[-.](?P<minor>\d{1,2}))?$`),
	regexp.MustCompile(`^gpt-(?P<major>\d{1,2})(?:\.(?P<minor>\d{1,2}))?(?P<line>(?:-[a-z]+)*)$`),
	regexp.MustCompile(`^gemini-(?P<major>\d{1,2})(?:\.(?P<minor>\d{1,2}))?-(?P<line>[a-z]+(?:-[a-z]+)*)$`),
}

// snapshot is the date a developer writes after a model's name to name one
// release of it, as in claude-haiku-4-5-20251001 and gpt-4o-2024-05-13.
var snapshot = regexp.MustCompile(`-(?:\d{8}|\d{4}-\d{2}-\d{2})$`)

// preview is what Google writes after a model's name before its general
// release. It names a stage of the model, not a variant.
const preview = "-preview"

// onAKey names the priced model that does a model's work for a caller on an
// API key, where the provider serves the model to subscribers alone and states
// no price for it. Codex 0.164.0 answers approval requests on
// codex-auto-review when it is signed in with ChatGPT, and on gpt-5.6-luna
// when it runs on a key. The sheet's highest price for input
// is 750 times that model's.
var onAKey = map[string]string{"codex-auto-review": "gpt-5.6-luna"}

type modelVersion struct {
	major, minor int
}

func (v modelVersion) compare(other modelVersion) int {
	return cmp.Or(cmp.Compare(v.major, other.major), cmp.Compare(v.minor, other.minor))
}

// lineOf reads a model's line and its version in that line from its name.
func lineOf(model string) (line string, version modelVersion, ok bool) {
	name := snapshot.ReplaceAllString(model, "")
	for index, shape := range lines {
		parts := shape.FindStringSubmatch(name)
		if parts == nil {
			continue
		}
		number := func(group string) int {
			value, _ := strconv.Atoi(parts[shape.SubexpIndex(group)])
			return value
		}
		line := strings.TrimSuffix(parts[shape.SubexpIndex("line")], preview)
		return strconv.Itoa(index) + line, modelVersion{number("major"), number("minor")}, true
	}
	return "", modelVersion{}, false
}

// standIn is the model whose price stands in for one no unit price of the
// sheet names: the one onAKey names for it, or the newest version of the same
// line that is no later than its own, which can be another snapshot of the
// same version. It is empty when the sheet names the model, when the model's
// name shows no line, and when the sheet names no earlier version of it. The
// second rule reads names alone, so it cannot tell what the provider charges
// for the new version. Over the catalog's releases its price was between half
// and four times the one that followed, and the sheet's highest up to 300
// times it (TestAnEarlierVersionsPriceIsNearerOverTheReleases).
func (s *sheet) standIn(model string) string {
	if priced := onAKey[model]; priced != "" && s.names(priced) && !s.names(model) {
		return priced
	}
	line, version, ok := lineOf(model)
	if !ok || s.names(model) {
		return ""
	}
	newest, found := modelVersion{}, ""
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.RowType != "unit_price" {
			continue
		}
		other, earlier, ok := lineOf(r.ModelID)
		if !ok || other != line || earlier.compare(version) > 0 {
			continue
		}
		if found == "" || earlier.compare(newest) > 0 {
			newest, found = earlier, r.ModelID
		}
	}
	return found
}

// Earlier reports whether some sheet prices an earlier version of a model that
// it does not name, so that version's price stands in for the model's own. A
// name of the form provider/model is read on that provider's sheet, as Unpriced
// reads it.
func (c *Catalog) Earlier(model string) bool {
	if provider, name, found := strings.Cut(model, "/"); found {
		s := c.sheets[provider]
		return s != nil && s.standIn(name) != ""
	}
	for _, s := range c.sheets {
		if s.standIn(model) != "" {
			return true
		}
	}
	return false
}
