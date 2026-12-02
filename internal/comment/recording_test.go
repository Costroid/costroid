package comment

import (
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/policy"
)

// recordedLine is a run's row as costroid demo --out marks it.
func recordedLine() string {
	return strings.Replace(sampleFields().line(), `"team":7}`, `"team":7,"costroid/origin":"recording"}`, 1)
}

// TestARecordingIsReadByAPreviewAndRefusedInAJob reads the same two rows as
// a run's own and as the demo's recorded run. ReadRows, which a preview and
// costroid policy read through, gives both the same figure, and says of the
// recording alone that it is one. ReadJobRows, which a report in a job reads
// through, refuses the recording on its first row and reads none of it, and
// reads the run's rows as ReadRows does. A recorded row beside a run's row
// refuses the file in both: where the kinds meet for a preview, and at the
// recorded row for a job.
func TestARecordingIsReadByAPreviewAndRefusedInAJob(t *testing.T) {
	run, recorded := sampleFields().line()+"\n", recordedLine()+"\n"
	own, err := ReadRows(strings.NewReader(run + run))
	if err != nil || own.Recording || own.Rows != 2 {
		t.Fatalf("a run's rows: %+v, %v", own, err)
	}
	demo, err := ReadRows(strings.NewReader(recorded + recorded))
	if err != nil || !demo.Recording || demo.Rows != 2 || len(demo.Figures) != 1 || demo.Figures[0].Cost.String() != own.Figures[0].Cost.String() || demo.Figures[0].Cost.String() != "0.2" {
		t.Errorf("a recording: %+v, %v", demo, err)
	}
	if job, err := ReadJobRows(strings.NewReader(run + run)); err != nil || job.Recording || job.Rows != 2 {
		t.Errorf("a run's rows in a job: %+v, %v", job, err)
	}
	var fault *RowError
	for name, file := range map[string]struct {
		read func() (Ledger, error)
		want error
		line int
	}{
		"a recording in a job":                    {func() (Ledger, error) { return ReadJobRows(strings.NewReader(recorded + recorded)) }, policy.ErrRecordedRow, 1},
		"a recorded row after a run's, in a job":  {func() (Ledger, error) { return ReadJobRows(strings.NewReader(run + run + recorded)) }, policy.ErrRecordedRow, 3},
		"a run's row after a recorded, in a job":  {func() (Ledger, error) { return ReadJobRows(strings.NewReader(recorded + run)) }, policy.ErrRecordedRow, 1},
		"a recorded row after a run's, previewed": {func() (Ledger, error) { return ReadRows(strings.NewReader(run + run + recorded)) }, policy.ErrMixedRecording, 3},
		"a run's row after a recorded, previewed": {func() (Ledger, error) { return ReadRows(strings.NewReader(recorded + run)) }, policy.ErrMixedRecording, 2},
	} {
		ledger, err := file.read()
		if !errors.As(err, &fault) || fault.Line != file.line || !errors.Is(err, file.want) || ledger.Rows != 0 || ledger.Recording {
			t.Errorf("%s: %+v, %v", name, ledger, err)
		}
	}
}

// withoutItsWord is a text that holds a recording's object, with the two
// things that object states of a recording taken out: its version, set to
// the one a run's own rows give, and rows_origin.
func withoutItsWord(text string) string {
	text = strings.Replace(text, `"`+schemaV015+`"`, `"`+schemaV09+`"`, 1)
	return strings.Replace(text, "\n  \"rows_origin\": \"recording\",", "", 1)
}

// TestAPreviewOfARecordingSaysWhoseFiguresItShows holds the preview of the
// demo's recorded run to the same preview of a run's own rows. Its verdict
// sentence names the recorded run where the other names this run, in the
// comment, the check and the job summary alike, and a paragraph under the
// sentence says the figures are the demo's and no spend of the reader's.
// Nothing else a person reads differs. The object differs by its version
// and by rows_origin, its word for a recording, and by nothing else, and
// costroid policy's last line, which is the sentence, names the recorded run
// too.
func TestAPreviewOfARecordingSaysWhoseFiguresItShows(t *testing.T) {
	states := goldenStates(t)
	demo, own := states["preview-recording"], states["preview-no-cap-held"]
	const said = "These figures are from the demo's recorded run, and are no spend of yours."
	sentence, ownSentence := VerdictSentence(demo), VerdictSentence(own)
	if sentence != strings.Replace(ownSentence, "this run cost", "the recorded run cost", 1) || sentence == ownSentence {
		t.Errorf("the sentence of a recording is %q, and a run's own is %q", sentence, ownSentence)
	}
	for name, render := range map[string]func(Input) (string, error){
		"the comment": Comment,
		"the check": func(input Input) (string, error) {
			check, err := Check(input)
			return check.Summary, err
		},
		"the job summary": Summary,
	} {
		body, err := render(demo)
		if err != nil {
			t.Fatal(err)
		}
		plain, err := render(own)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(body, "**"+sentence+"**\n\n"+said+"\n\n") {
			t.Errorf("%s: the line does not stand under the verdict sentence:\n%s", name, body)
		}
		if strings.ReplaceAll(strings.Replace(withoutItsWord(body), said+"\n\n", "", 1), sentence, ownSentence) != plain {
			t.Errorf("%s: the preview of a recording differs from a run's by more than its subject, the line and its object's word:\n%s", name, body)
		}
	}
	if check, err := Check(demo); err != nil || check.Title != sentence {
		t.Errorf("the check's title is %q, and the sentence is %q: %v", check.Title, sentence, err)
	}
	mine, theirs := copies(t, demo), copies(t, own)
	for copied, object := range mine {
		if !strings.Contains(object, "\n  \"rows_origin\": \"recording\",") || withoutItsWord(object) != theirs[copied] {
			t.Errorf("%s: the recording's object differs from a run's by more than its version and rows_origin:\n%s\n%s", copied, object, theirs[copied])
		}
	}
}

// TestAJobsReportSaysTheRowItRefusedIsARecording holds the report a job posts
// on a rows file that holds a recorded row: the sentence and the object are
// those of any invalid row, and the paragraph under the sentence says the row
// is of the demo's recorded run, in the host's noun, never that it comes from
// a developer's machine.
func TestAJobsReportSaysTheRowItRefusedIsARecording(t *testing.T) {
	states := goldenStates(t)
	recording, plain := states["no-figures-invalid_row-recording"], states["no-figures-invalid_row"]
	const said = "That row states `costroid/origin` `recording`, which marks the demo's recorded run. A recording is no spend of this pull request, so this report read none of the file."
	body, err := Comment(recording)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "\n"+said+"\n") || strings.Contains(body, "developer's machine") || VerdictSentence(recording) != VerdictSentence(plain) {
		t.Errorf("the refusal's comment:\n%s", body)
	}
	if mine, theirs := copies(t, recording), copies(t, plain); !maps.Equal(mine, theirs) {
		t.Errorf("the refusal's object differs from any invalid row's:\n%v\n%v", mine, theirs)
	}
	recording.AccountHost = AccountGitLab
	if note, err := Comment(recording); err != nil || !strings.Contains(note, "no spend of this merge request") {
		t.Errorf("on GitLab the line keeps GitHub's noun: %v\n%s", err, note)
	}
}
