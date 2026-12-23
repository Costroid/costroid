package opportunity

import (
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/vcs"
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

// A report's comment states on its last line, which the host does not show,
// the head it reports and the ids of the opportunities the change acts on.
const (
	reportOpens  = "<!-- costroid:opportunities "
	reportCloses = " -->"
)

// Report is the line a comment on head states ids on, each once, and empty
// where it has none to state.
func Report(head string, ids []string) string {
	var stated []string
	for _, id := range ids {
		if idPattern.MatchString(id) && !slices.Contains(stated, id) {
			stated = append(stated, id)
		}
	}
	if !vcs.IsCommit(head) || len(stated) == 0 {
		return ""
	}
	return reportOpens + head + " " + strings.Join(stated, " ") + reportCloses
}

// Reported are the ids a comment that opens with marker states for head. A
// comment on another commit of the pull request states none, and neither does
// a line in another place, which a text the comment quotes could hold.
func Reported(body, marker, head string) []string {
	if !strings.HasPrefix(body, marker) || !vcs.IsCommit(head) {
		return nil
	}
	body = strings.TrimRight(body, "\r\n")
	line, found := strings.CutPrefix(body[strings.LastIndex(body, "\n")+1:], reportOpens+head+" ")
	line, closed := strings.CutSuffix(line, reportCloses)
	if !found || !closed {
		return nil
	}
	ids := strings.Split(line, " ")
	if len(ids) > maxEntries || slices.ContainsFunc(ids, func(id string) bool { return !idPattern.MatchString(id) }) {
		return nil
	}
	return ids
}
