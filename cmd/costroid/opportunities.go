package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/opportunity"
	"github.com/Costroid/costroid/internal/scm"
)

const (
	// opportunitiesTimeout bounds the one request a report makes of Costroid
	// Platform, so a platform that does not answer costs the report no more.
	opportunitiesTimeout = 5 * time.Second
	// maxOpportunityAnswer bounds the answer a report reads.
	maxOpportunityAnswer = 1 << 20
	// tokenScope is the refusal of a token without the scope a path needs.
	tokenScope = "AUTH_TOKEN_SCOPE"
)

// contractV11 is version 0.10 with POST /opportunity-matches and a merge
// document's opportunities.
var contractV11 = contract{Version: "0.11", TagSet: "tags/v0.7", FocusRow: "focus-row/v0.11"}

// contractV18 is version 0.16 whose POST /opportunity-matches also answers the
// entries of a list of cheaper settings, each with the settings to write.
var contractV18 = contract{Version: "0.18", TagSet: "tags/v0.9", FocusRow: "focus-row/v0.14"}

// opportunityNotePath is where infra estimate leaves, for the report, what
// the plan does to the resources an opportunity can name.
func opportunityNotePath(rows string) string {
	return strings.TrimSuffix(rows, filepath.Ext(rows)) + opportunityEnding
}

// namesOpportunities says whether the note can name resources by the ids the
// bill writes, which can hold an account number. The job keeps the note in an
// artifact, and anyone can read a public repository's artifacts, so there it
// names them only when costroid.yml in the working directory turns
// opportunities on. Outside CI the note stays on the person's own machine.
func namesOpportunities(ci cicontext.Context, stderr io.Writer) bool {
	private := ci.Visibility == focus.VisibilityPrivate || ci.Visibility == focus.VisibilityInternal ||
		cicontext.Detect(os.Getenv) == cicontext.NoSystem
	data, err := os.ReadFile(configFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
		return false
	}
	// The report prints what the file holds that the comment does not read.
	config, _, err := comment.ParseConfig(data)
	return err == nil && config.OpportunitiesOn(private)
}

// writeOpportunityNote leaves the note beside the rows, with those of the
// other plans whose rows are in the file.
func writeOpportunityNote(flags ingestRunFlags, options estimate.Options, result *estimate.Result, of estimated, named bool) error {
	touches, err := result.Touched(options, opportunity.MaxAsked)
	if err != nil {
		return err
	}
	offers, err := result.Cheaper(options)
	if err != nil {
		return err
	}
	note := opportunityNote(result, touches, named)
	note.Plan, note.Project = planDigest(of.plan), flags.estimate.project
	note.Cheaper, note.Avoidable = cheaperNote(offers), avoidableNote(result.Avoidable(options))
	if of.alone && asksSuggestions() {
		placeOffers(&note, options.Plan, of.path)
	}
	path := opportunityNotePath(flags.out)
	earlier, err := parseOpportunityNotes(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	text, err := earlier.With(note).Encode()
	if err != nil {
		return fmt.Errorf("the note of the resources the plan changes: %w", err)
	}
	return replaceNote(path, text)
}

// planDigest names a plan by the SHA-256 of its bytes.
func planDigest(plan []byte) string {
	digest := sha256.Sum256(plan)
	return hex.EncodeToString(digest[:])
}

// dropOpportunityNote removes, before an estimate, the note beside its rows
// that says nothing of the rows the report will read: where the estimate
// stands alone in the file, where the file is not there, and where no report
// can read the note.
func dropOpportunityNote(flags ingestRunFlags) error {
	path := opportunityNotePath(flags.out)
	if !flags.estimate.alone {
		_, err := os.Lstat(flags.out)
		if err == nil {
			_, err = parseOpportunityNotes(path)
		}
		if err == nil {
			return nil
		}
	}
	if err := os.Remove(path); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func opportunityNote(result *estimate.Result, touches estimate.Touches, named bool) opportunity.Note {
	note := opportunity.Note{
		PriceBundle: result.BundleID + "@sha256:" + result.ManifestSHA256, Currency: "USD",
		Start: opportunity.Instant(result.Start), End: opportunity.Instant(result.End), Withheld: !named,
		Resources: opportunity.Resources{
			Asked: len(touches.Resources), NoBillID: touches.NoBillID, NoRule: touches.NoRule,
			PastBound: touches.PastBound, Unchanged: touches.Unchanged,
		},
	}
	if !result.PricesFrom.IsZero() {
		note.PricesFrom = result.PricesFrom.Format(time.DateOnly)
	}
	if !named {
		return note
	}
	for _, resource := range touches.Resources {
		changed := opportunity.Changed{Address: estimate.RowAddress(resource.Address), Construct: estimate.RowAddress(resource.Construct), BillID: resource.BillIDs[0], MoreBillIDs: resource.BillIDs[1:]}
		for _, waste := range resource.Wastes {
			changed.Wastes = append(changed.Wastes, notedWaste(waste))
		}
		changed.NameSettings(settingsOf(resource), resource.Billed)
		note.Changed = append(note.Changed, changed)
	}
	return note
}

func settingsOf(resource estimate.Touched) []opportunity.Set {
	var set []opportunity.Set
	for _, one := range resource.Set {
		set = append(set, opportunity.Set{Path: one.Path, To: opportunity.SettingValue(one.To), Changed: one.Changed})
	}
	return set
}

// maxLessPlaces are the decimal places the result's figure can hold.
const maxLessPlaces = 12

func notedWaste(waste estimate.Waste) opportunity.Waste {
	noted := opportunity.Waste{Pattern: waste.Pattern, Change: opportunity.Absent}
	switch waste.Change {
	case estimate.WasteEnded:
		noted.Change = opportunity.Ended
	case estimate.WasteKept:
		noted.Change = opportunity.Kept
	}
	again := waste.Repriced
	if noted.Change != opportunity.Kept || again.Refused == estimate.NoValue {
		return noted
	}
	noted.Setting, noted.Value = again.Setting, again.Value
	if !again.Until.IsZero() {
		noted.ValueUntil = opportunity.Instant(again.Until)
	}
	if again.Less == nil {
		noted.Reason = string(again.Refused)
		return noted
	}
	less := statedLess(*again.Less)
	if less.Sign() <= 0 {
		noted.Reason = string(estimate.RefusedNotLower)
		return noted
	}
	noted.Less, noted.Quality = less.String(), again.Quality.String()
	return noted
}

// statedLess is a figure at the places a result can hold.
func statedLess(less decimal.Decimal) decimal.Decimal {
	if less.Scale() > maxLessPlaces {
		return less.Quo(decimal.FromInt(1), maxLessPlaces)
	}
	return less
}

// readOpportunityNotes reads the notes beside the rows, none when no plan was
// priced. The agent's job wrote them, so a link, a large file or a note off
// its form is ignored with a warning.
func readOpportunityNotes(rows rowsFile, stderr io.Writer) opportunity.Notes {
	var paths []string
	switch {
	case rows.otherCommit:
	case rows.directory != nil:
		paths = rows.directory.opportunities
	case !rows.onStandardInput():
		paths = []string{opportunityNotePath(rows.path)}
	}
	var notes opportunity.Notes
	for _, path := range paths {
		read, err := parseOpportunityNotes(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(stderr, "costroid: warning: the note %s is ignored, so no savings opportunity is read: %v\n", path, err)
		}
		// Two files are two projects, even where two workspaces planned in the
		// same second gave the same plan.
		notes = append(notes, read...)
	}
	return notes.Asked()
}

func parseOpportunityNotes(path string) (opportunity.Notes, error) {
	data, err := readNoteFile(path, opportunity.MaxNotesBytes)
	if err != nil {
		return nil, err
	}
	return opportunity.ParseNotes(data)
}

// readNoteFile reads a plain file of at most limit bytes that the agent's job
// left beside the rows.
func readNoteFile(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	switch {
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, errors.New("not a regular file")
	case info.Size() > limit:
		return nil, fmt.Errorf("larger than %d bytes", limit)
	}
	return os.ReadFile(path)
}

// askOpportunities starts the report's one query to Costroid Platform and
// returns a function that waits for what it found. The request runs beside
// the report's own, and nothing it answers changes the check's conclusion.
// It finds nil when no plan was priced.
func askOpportunities(ctx context.Context, target reportTarget, pull pullContext, settings *comment.Config, notes opportunity.Notes, stderr io.Writer) func() *opportunity.Found {
	if len(notes) == 0 {
		return func() *opportunity.Found { return nil }
	}
	asked := platform{origin: target.platform, token: target.platformToken}
	configured := asked.origin != "" || asked.token != ""
	reason, why := cannotAsk(ctx, target, pull, settings, notes, &asked)
	if reason != "" {
		if configured {
			cli.Say(stderr, "costroid: no savings opportunity was read: %s\n", why)
		}
		return func() *opportunity.Found { return opportunity.NotReadFor(reason, notes.Resources()) }
	}
	type answer struct {
		found *opportunity.Found
		err   error
	}
	answered := make(chan answer, 1)
	go func() {
		found, err := asked.opportunities(ctx, notes)
		answered <- answer{found, err}
	}()
	return func() *opportunity.Found {
		got := <-answered
		if got.err != nil {
			cli.Say(stderr, "costroid: no savings opportunity was read: %s\n", cli.Plain(got.err))
		}
		return got.found
	}
}

// cannotAsk says why a report asks nothing, in the result's word and in the
// log's, both empty when it asks. It readies the platform it is given.
func cannotAsk(ctx context.Context, target reportTarget, pull pullContext, settings *comment.Config, notes opportunity.Notes, asked *platform) (reason, why string) {
	switch {
	case pull.fork:
		return opportunity.Fork, "the pull request comes from a fork, whose author could ask about any resource"
	case notes.Resources().Asked == 0:
		return opportunity.NoResource, "the plan changes no resource whose id on the bill is known"
	case asked.token == "":
		return opportunity.NoToken, platformTokenVariable + " is not set"
	}
	if err := checkIntegrationToken(asked.token); err != nil {
		return opportunity.NoToken, err.Error()
	}
	if notes.Withheld() || !opportunitiesShown(ctx, target.host, settings) {
		return opportunity.Withheld, "comment.opportunities is off, as it is on a repository not known to be private unless costroid.yml turns it on"
	}
	if asked.origin == "" {
		return opportunity.Unreachable, platformVariable + " is not set"
	}
	origin, err := platformOrigin(asked.origin)
	if err != nil {
		return opportunity.Unreachable, platformVariable + " is not an https origin"
	}
	asked.origin = origin
	asked.under(contractV18)
	// The client follows no redirect, so the token reaches the origin alone.
	asked.client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return "", ""
}

// opportunitiesShown applies comment.opportunities. The host is asked for the
// repository's visibility only when the file does not set the key. A file or
// a visibility that cannot be read shows none.
func opportunitiesShown(ctx context.Context, host scm.Reporter, settings *comment.Config) bool {
	switch {
	case settings == nil:
		return false
	case settings.Opportunities != nil:
		return *settings.Opportunities
	}
	ctx, cancel := context.WithTimeout(ctx, baseHeadTimeout)
	defer cancel()
	visibility, err := host.Visibility(ctx)
	return err == nil && settings.OpportunitiesOn(visibility == scm.Private)
}

// opportunities asks which open opportunities name the notes' resources. The
// answer is never nil: with an error, it says why nothing was read.
func (p platform) opportunities(ctx context.Context, notes opportunity.Notes) (*opportunity.Found, error) {
	ctx, cancel := context.WithTimeout(ctx, opportunitiesTimeout)
	defer cancel()
	unread := func(reason string, err error) (*opportunity.Found, error) {
		return opportunity.NotReadFor(reason, notes.Resources()), err
	}
	query := notes.Query()
	data, err := p.askMatches(ctx, query)
	if refused := new(refusal); errors.As(err, &refused) && refused.status == http.StatusNotFound {
		p.under(contractV11)
		data, err = p.askMatches(ctx, query)
	}
	var refused *refusal
	switch {
	case errors.As(err, &refused) && refused.status == http.StatusNotFound:
		return unread(opportunity.Version, fmt.Errorf("the platform does not speak integration/v%s", p.version.Version))
	case errors.As(err, &refused) && refused.code == tokenScope:
		return unread(opportunity.Scope, errors.New("the integration token does not hold opportunities:read, so an administrator issues one that does"))
	case errors.As(err, &refused) && refused.unauthorized():
		return unread(opportunity.Scope, err)
	case err != nil:
		return unread(opportunity.Unreachable, err)
	}
	list, err := opportunity.ParseList(data, query)
	if err != nil {
		return unread(opportunity.Unreachable, fmt.Errorf("the platform's answer cannot be read: %w", err))
	}
	return notes.Read(list), nil
}

func (p platform) askMatches(ctx context.Context, query opportunity.Query) ([]byte, error) {
	body, err := json.Marshal(query)
	if err != nil {
		return nil, err
	}
	request, err := p.request(ctx, http.MethodPost, "/opportunity-matches", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	_, data, err := p.doUpTo(request, "the opportunity query", maxOpportunityAnswer)
	return data, err
}

// statedOpportunities says which of the opportunities found the pull request's
// description already names on a line of its own.
func statedOpportunities(found *opportunity.Found, body string) []string {
	if found == nil {
		return nil
	}
	lines, _ := opportunity.Lines(body)
	return slices.DeleteFunc(lines, func(id string) bool {
		return !slices.ContainsFunc(found.Entries, func(entry opportunity.Entry) bool { return entry.OpportunityID == id })
	})
}
