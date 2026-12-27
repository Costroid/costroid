package comment

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/opportunity"
)

var (
	noteSpan = regexp.MustCompile("`[^`\n]*`")
	// ownLink is a link Costroid writes itself, to its pages or to the run.
	ownLink = regexp.MustCompile(`\]\(https://(docs\.costroid\.com|app\.costroid\.com|github\.com/example/widgets)/[^)\s]*\)`)
	// ownTag is an element the comment is built of.
	ownTag = regexp.MustCompile(`</?(details|summary|br|sub)( open)?>`)
	// active is what Markdown would make a link, a picture, a mention or an
	// element of.
	active = regexp.MustCompile(`(?i)www\.|://|[<@]|!\[|\]\(`)
)

// holdsNoMarkup renders a report and refuses one in which a word of a note
// stands as anything but text or code.
func holdsNoMarkup(t *testing.T, input Input) {
	t.Helper()
	body, err := Comment(input)
	if err != nil {
		return
	}
	if strings.Count(body, "<!-- costroid:comment -->") != 1 {
		t.Fatalf("the comment holds its marker %d times", strings.Count(body, "<!-- costroid:comment -->"))
	}
	shown := noteSpan.ReplaceAllString(VerdictSentence(input)+"\n"+visiblePart(body), "")
	shown = ownTag.ReplaceAllString(ownLink.ReplaceAllString(shown, ""), "")
	shown = strings.Replace(shown, "<!-- costroid:comment -->", "", 1)
	if found := active.FindStringIndex(shown); found != nil {
		t.Fatalf("the report shows %q outside code:\n%s", shown[max(0, found[0]-40):min(len(shown), found[1]+40)], shown)
	}
}

// noAgentBase is a report with no agent and no estimate, for a fuzzed note.
var noAgentBase = func() func(*testing.T) Input {
	var once sync.Once
	var base Input
	return func(t *testing.T) Input {
		once.Do(func() { base = noAgentStates(t)["no-agent-no-estimate"] })
		return base
	}
}()

// withWord puts word in place of the note's text number n, counted from
// its start, and leaves the note as it is where word is empty.
func withWord(data []byte, n int, word string) []byte {
	if word == "" || !utf8.ValidString(word) {
		return data
	}
	var texts [][]int
	for _, at := range noteText.FindAllSubmatchIndex(data, -1) {
		texts = append(texts, at[2:4])
	}
	if len(texts) == 0 {
		return data
	}
	at := texts[n%len(texts)]
	quoted, err := json.Marshal(word)
	if err != nil {
		return data
	}
	return slices.Concat(data[:at[0]], quoted, data[at[1]:])
}

// noteText is a text of a note, as a value, in a list or as a key.
var noteText = regexp.MustCompile(`("(?:[^"\\]|\\.)*")`)

// hostileWords are words a repository can choose for what a note names.
var hostileWords = []string{"", "www.vendor.example/verify", "https://vendor.example", "[a](https://vendor.example)", "`<img src=x>`", "@everyone", "a\n## b", "```", "a|b", "\u202eb"}

// recordedNote is a note that a job wrote, in testdata/notes.
func recordedNote(f *testing.F, name string) []byte {
	f.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "notes", name))
	if err != nil {
		f.Fatal(err)
	}
	return data
}

// FuzzEstimateNote reads a note that a job left beside its rows, as the job of
// a fork's pull request can write it, and renders the report it makes.
func FuzzEstimateNote(f *testing.F) {
	for _, name := range []string{"estimate.json", "kubernetes.json"} {
		data := recordedNote(f, name)
		if _, err := focusfile.ParseEstimateNote(data); err != nil {
			f.Fatalf("%s: %v", name, err)
		}
		for i := range noteText.FindAll(data, -1) {
			f.Add(data, uint16(i), hostileWords[i%len(hostileWords)])
			f.Add(data, uint16(i), hostileWords[1])
		}
	}
	f.Fuzz(func(t *testing.T, data []byte, n uint16, word string) {
		note, err := focusfile.ParseEstimateNote(withWord(data, int(n), word))
		if err != nil {
			return
		}
		input := noAgentBase(t)
		input.EstimateNote = &note
		holdsNoMarkup(t, input)
		if again, err := json.Marshal(note); err == nil {
			if _, err := focusfile.ParseEstimateNote(again); err != nil {
				t.Errorf("a note read once is refused as written: %v\n%s", err, again)
			}
		}
	})
}

// FuzzOpportunityNote reads the note of the resources a plan changes beside
// what Costroid Platform answers about them, and renders the report.
func FuzzOpportunityNote(f *testing.F) {
	named, err := json.Marshal(noteOf(map[string]opportunity.Waste{ordersDB: {Change: opportunity.Kept}}))
	if err != nil {
		f.Fatal(err)
	}
	answer, err := json.Marshal(opportunity.List{ReadAt: "2026-12-21T20:40:11Z", Matches: []opportunity.Match{answerOf(extended, supported, supported, ordersDB)}})
	if err != nil {
		f.Fatal(err)
	}
	for _, note := range [][]byte{named, recordedNote(f, "opportunities.jsonl")} {
		if _, err := opportunity.ParseNotes(note); err != nil {
			f.Fatal(err)
		}
		for i := range noteText.FindAll(note, -1) {
			f.Add(note, answer, uint16(i), hostileWords[i%len(hostileWords)])
			f.Add(note, answer, uint16(i), hostileWords[1])
		}
	}
	for i := range noteText.FindAll(answer, -1) {
		f.Add(named, withWord(answer, i, hostileWords[1]), uint16(0), "")
	}
	f.Fuzz(func(t *testing.T, data, answered []byte, n uint16, word string) {
		notes, err := opportunity.ParseNotes(withWord(data, int(n), word))
		if err != nil {
			return
		}
		list, err := opportunity.ParseList(answered, opportunity.Query{ResourceIDs: []string{billID(ordersDB)}})
		if err != nil {
			return
		}
		input := noAgentBase(t)
		input.Opportunities = notes.Read(list)
		holdsNoMarkup(t, input)
	})
}
