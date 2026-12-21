package opportunity

import (
	"regexp"
	"slices"
	"strings"
)

// LineKey opens the line of a pull request's description that names an
// opportunity the change acts on.
const LineKey = "Costroid-Opportunity: "

// MaxStated is the most ids one merge fact holds.
const MaxStated = 8

var idPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// Lines are the ids a pull request's description names, each on a line of
// its own, in the order written and each once. Bad counts the lines whose id
// has another form.
func Lines(body string) (ids []string, bad int) {
	for line := range strings.Lines(body) {
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		id, found := strings.CutPrefix(line, LineKey)
		switch {
		case !found:
		case !idPattern.MatchString(id):
			bad++
		case !slices.Contains(ids, id):
			ids = append(ids, id)
		}
	}
	return ids, bad
}
