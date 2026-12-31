package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/hcpterraform"
)

// estimateFlags are what ingest-run takes beside an estimate's file.
type estimateFlags struct {
	// source is costroid/cost_source on every row.
	source string
	// project is the project a plan is of, as focusfile.ProjectName writes it.
	project string
	// currency is the code of the amounts of an estimate that states none.
	currency string
	// optional says a file that is not there adds no rows and ends the
	// command with exit 0, as on a fork's pull request whose estimator step
	// had no secret to run with.
	optional bool
	// alone says the rows file holds this estimate and no other, so what an
	// earlier one left there goes.
	alone bool
	// directory says the plan is one of a directory of them, so the comment
	// names its project.
	directory bool
	// commit is the commit the estimate is of, where the event does not name
	// it, and empty where it does.
	commit string
	// began is when the command began, before it read a plan.
	began time.Time
}

// ingestEstimate adds the rows of an infrastructure estimate's file to the
// rows file, after any rows it holds, and leaves the run's result object as it
// is: the rows are not a run's. Every row is checked before one is written, so
// a refused file adds nothing.
func ingestEstimate(flags ingestRunFlags, stderr io.Writer) error {
	kind, path := flags.source.kind.name, flags.source.path
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist) && flags.estimate.optional:
		cli.Say(stderr, "costroid: the infrastructure estimate is not available: there is no file at %s. The step before it failed or did not run, as its log says, or a fork's pull request got no secret. No rows were added to %s\n", path, flags.out)
		writeEstimateNote(flags, focusfile.NotAvailable(flags.estimate.source), stderr)
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s %s does not exist: the step that writes it did not run or wrote nothing. Pass --optional where that step can be skipped", kind, path)
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return fmt.Errorf("%s %s is not a regular file: write the estimate to a file of its own", kind, path)
	}
	flags, taken, err := holdToCommit(flags, path, stderr)
	if err != nil || !taken {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	read := readFocusEstimate
	if kind == hcpTerraformKind {
		read = readHCPTerraformEstimate
	}
	estimate, err := read(file, flags, stderr)
	if err != nil {
		return fmt.Errorf("%s %s: %w", kind, path, err)
	}
	if estimate.missing != nil {
		cli.Say(stderr, "costroid: the infrastructure estimate is not available: %s. No rows were added to %s\n", estimate.missing.Sentence(), flags.out)
		writeEstimateNote(flags, *estimate.missing, stderr)
		return nil
	}
	var rows bytes.Buffer
	writer := focus.NewWriter(focus.Shaped(&rows, flags.shape))
	for _, row := range estimate.rows {
		if err := writer.Write(row); err != nil {
			return fmt.Errorf("%s %s: %w", kind, path, err)
		}
	}
	if err := appendRows(flags.out, rows.Bytes()); err != nil {
		return err
	}
	summarizeEstimate(stderr, path, flags.out, estimate, rows.Bytes())
	sayEarlierMissing(flags.out, stderr)
	return nil
}

// readEstimate is what a reader of one kind of estimate made of its file:
// the rows, and the line that says where their figures came from.
type readEstimate struct {
	rows []focus.Row
	// from says where each figure was read from, after "each figure read
	// from".
	from string
	// taggedRows counts the rows whose Tags the reader dropped.
	taggedRows int
	// missing is why the file gives no row, nil where it gives some.
	missing *focusfile.EstimateNote
}

func readFocusEstimate(file io.Reader, flags ingestRunFlags, stderr io.Writer) (readEstimate, error) {
	read, err := focusfile.Read(file, focusfile.Options{
		Source:         flags.estimate.source,
		Tags:           flags.estimate.ci(stderr).Tags(),
		BillingAccount: *flags.account.billing,
	})
	if err != nil {
		return readEstimate{}, err
	}
	return readEstimate{rows: read.Rows, from: read.CostColumn, taggedRows: read.TaggedRows}, nil
}

// readHCPTerraformEstimate reads a saved answer of GET /cost-estimates/:id,
// and prints the estimate's prior cost, change and unmatched resources, which
// its row keeps as notes. An estimate that found no price for any resource
// states zero, and gives no row.
func readHCPTerraformEstimate(file io.Reader, flags ingestRunFlags, stderr io.Writer) (readEstimate, error) {
	estimate, row, err := hcpterraform.Read(file, hcpterraform.Options{
		Currency:       flags.estimate.currency,
		Source:         flags.estimate.source,
		Tags:           flags.estimate.ci(stderr).Tags(),
		BillingAccount: *flags.account.billing,
	})
	if err != nil {
		return readEstimate{}, err
	}
	currency := flags.estimate.currency
	cli.Say(stderr, "costroid: HCP Terraform estimate %s: %s a month before the change and %s after it, a change of %s, in the currency --currency states. %s\n",
		estimate.ID, comment.Cents(currency, estimate.Prior.String()), comment.Cents(currency, estimate.Proposed.String()),
		comment.Cents(currency, estimate.Change.String()), unmatchedSentence(estimate.Unmatched, estimate.Resources))
	if estimate.MatchesNothing() {
		note := focusfile.NotAvailableFor(flags.estimate.source, focusfile.ReasonNothingPriced)
		return readEstimate{missing: &note}, nil
	}
	return readEstimate{rows: []focus.Row{row}, from: "proposed-monthly-cost"}, nil
}

// estimateNotePath is where ingest-run --optional notes an estimate that was
// not there: beside the rows file, named after it, as the run's object is, so
// whatever carries the rows can carry the note.
func estimateNotePath(rows string) string {
	return strings.TrimSuffix(rows, filepath.Ext(rows)) + noteEnding
}

// writeEstimateNote leaves the note the report reads to say the estimate is
// not available. The rows file can hold several estimates, and has one note,
// so what an earlier one said stays in it. A note that cannot be written costs
// the comment its line and nothing else, so it is a warning.
func writeEstimateNote(flags ingestRunFlags, note focusfile.EstimateNote, stderr io.Writer) {
	if earlier := readEstimateNote(rowsFile{path: flags.out}, stderr); earlier != nil {
		note = earlier.With(note)
	}
	if err := putEstimateNote(flags.out, note); err != nil {
		fmt.Fprintf(stderr, "costroid: warning: the note that the estimate is not available was not written, so the comment will not say so: %v\n", err)
	}
}

// noteNotEstimated leaves the note of an estimate that was not made. Where the
// file holds this estimate alone, the rows of the one before go too, once the
// note is there: at no moment does the file read as an estimate of this plan.
func noteNotEstimated(flags ingestRunFlags, note focusfile.EstimateNote, stderr io.Writer) error {
	note = note.OfProject(flags.estimate.project)
	note.Directory = flags.estimate.directory
	if !flags.estimate.alone {
		writeEstimateNote(flags, note, stderr)
		return nil
	}
	if err := putEstimateNote(flags.out, note); err != nil {
		return fmt.Errorf("the note that the estimate is not available was not written: %w", err)
	}
	return removeRows(flags.out)
}

// addEstimate adds the rows of an estimate to the rows file, and the note of
// what it left out, nil when it left nothing out. Where the file holds this
// estimate alone, both take the place of what is there, the rows first: until
// the note is replaced, the one before still says that an estimate is missing.
func addEstimate(flags ingestRunFlags, rows []byte, partly *focusfile.EstimateNote, stderr io.Writer) error {
	if !flags.estimate.alone {
		if err := appendRows(flags.out, rows); err != nil {
			return err
		}
		if partly != nil {
			writeEstimateNote(flags, *partly, stderr)
		}
		return nil
	}
	if err := writeRowsAlone(flags.out, rows); err != nil {
		return err
	}
	if partly != nil {
		return putEstimateNote(flags.out, *partly)
	}
	if err := os.Remove(estimateNotePath(flags.out)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func putEstimateNote(rows string, note focusfile.EstimateNote) error {
	text, err := json.Marshal(note)
	if err != nil {
		return err
	}
	return replaceNote(estimateNotePath(rows), string(text)+"\n")
}

// replaceNote writes a note in one rename, so a stop midway leaves the note
// that was there, and a link in its place is replaced and never followed.
func replaceNote(path, text string) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	_, err = temporary.WriteString(text)
	if err := errors.Join(err, temporary.Chmod(0o644), temporary.Close()); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}

// sayEarlierMissing warns, once rows are added, that an earlier estimate of the
// same rows file is missing, because the report then judges no limit by the
// rows that are there.
func sayEarlierMissing(rows string, stderr io.Writer) {
	note := readEstimateNote(rowsFile{path: rows}, stderr)
	if note == nil || !note.Failed() {
		return
	}
	fmt.Fprintf(stderr, "costroid: warning: an earlier estimate for %s is not available: %s. The report will say so. To start again, remove that file and %s\n", rows, note.Sentence(), estimateNotePath(rows))
}

// appendRows adds whole lines to the end of the rows file, and creates it
// when it is not there. A link in its place is refused, and so is a file whose
// last line has no line feed, which a row would join.
func appendRows(path string, rows []byte) error {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return fmt.Errorf("the rows path %s is not a regular file, so no rows were added to it", path)
	case info.Size() > 0:
		if err := endsInLineFeed(path, info.Size()); err != nil {
			return err
		}
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	_, err = file.Write(rows)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("add rows to %s: %w", path, err)
	}
	return nil
}

func endsInLineFeed(path string, size int64) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	last := make([]byte, 1)
	if _, err := file.ReadAt(last, size-1); err != nil {
		return fmt.Errorf("read the end of %s: %w", path, err)
	}
	if last[0] != '\n' {
		return fmt.Errorf("the rows file %s does not end with a line feed, so a row added to it would join its last line. Write the estimate's rows after the run's rows file is complete", path)
	}
	return nil
}

// unmatchedSentence says how many of an estimate's resources no price
// matched, so no figure holds their cost.
func unmatchedSentence(unmatched, resources int) string {
	if unmatched == 1 {
		return fmt.Sprintf("1 of %d resources is unmatched, and no figure holds its cost", resources)
	}
	return fmt.Sprintf("%d of %d resources are unmatched, and no figure holds their cost", unmatched, resources)
}

// summarizeEstimate states what was added, one line per currency, basis,
// source and period, as the comment states it, and counts the rows whose tags
// were dropped.
func summarizeEstimate(stderr io.Writer, path, out string, read readEstimate, rows []byte) {
	if len(read.rows) == 0 {
		cli.Say(stderr, "costroid: %s holds no rows, so no rows were added to %s\n", path, out)
		return
	}
	cli.Say(stderr, "costroid: added %d %s from %s to %s, each figure read from %s, with the basis estimate\n", len(read.rows), plural("row", len(read.rows)), path, out, read.from)
	ledger, err := comment.ReadRows(bytes.NewReader(rows))
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
	}
	for _, figure := range ledger.Infrastructure.Figures {
		cli.Say(stderr, "costroid: %s for %s, estimated, from %s, %d %s\n", comment.Cents(figure.Currency, figure.Cost.String()), figure.Period, figure.Source, figure.Rows, plural("row", figure.Rows))
	}
	if more := ledger.Infrastructure.FiguresOmitted; more > 0 {
		cli.Say(stderr, "costroid: %d more %s\n", more, plural("figure", more))
	}
	if read.taggedRows > 0 {
		fmt.Fprintf(stderr, "costroid: warning: %d %s of %s carried Tags, which were dropped: a file can carry any tag, and the rows take the pull request's from the CI system\n", read.taggedRows, plural("row", read.taggedRows), path)
	}
}
