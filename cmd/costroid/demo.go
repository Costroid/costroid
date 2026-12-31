package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	catalogdata "github.com/Costroid/costroid/catalog"
	"github.com/Costroid/costroid/internal/accuracy"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/policy"
)

// demoRows are the rows ingest-run writes from a recorded claude-code-action
// run. demo/README.md names the recording.
//
//go:embed demo/rows.jsonl
var demoRows string

// demoCappedRows are the rows of a recorded Codex run that costroid stopped at
// a USD 0.001 cap. demo/README.md names the recording.
//
//go:embed demo/capped.jsonl
var demoCappedRows string

// The pull request the demo's comment is posted on. Its commit, check run,
// installation and CI run are the examples docs/comment-example.md shows; its
// figures are the recorded run's.
const (
	demoHead         = "9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d"
	demoBase         = "1111111111111111111111111111111111111111"
	demoCheckRun     = int64(16873409921)
	demoInstallation = "58120394"
	demoRunURL       = "https://github.com/example/widgets/actions/runs/19203384756"
	// demoRunBudget is the run budget the demo's comment holds its run to. The
	// costroid.yml init writes shows it, commented out.
	demoRunBudget = "5"
	demoConfig    = "policy:\n  run_budget_usd: \"" + demoRunBudget + "\"\n"
	// demoFailingConfig sets a run budget under the recorded run's cost.
	demoFailingConfig = "policy:\n  run_budget_usd: \"0.01\"\n"
	// demoCappedConfig sets no budget and no limit, as the costroid.yml that
	// init writes does. A cap and a budget are two amounts: the workflow gives
	// the run its cap, and costroid.yml gives the check its budget. The capped
	// state shows the first alone, so its first line is the run past its cap
	// and never a budget the run was within.
	demoCappedConfig = ""
	// demoCap is the cap the recorded Codex run was stopped at.
	demoCap = "0.001"
)

var (
	demoWorkflowAdded = time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	demoCheckedAt     = time.Date(2026, 11, 7, 11, 40, 0, 0, time.UTC)
	// demoEnforcedAt is after the seven days in which a rule that fails only
	// warns, so a broken budget fails the check.
	demoEnforcedAt = time.Date(2026, 11, 10, 11, 40, 0, 0, time.UTC)
)

// The states demo shows with --state.
const (
	demoNeutral = "neutral"
	demoCapped  = "capped"
	demoFailure = "failure"
	demoSkipped = "skipped"
)

var demoStates = []string{demoNeutral, demoCapped, demoFailure, demoSkipped}

// demoCommand prints the comment report posts for a recorded run on a pull
// request, for a terminal or, under --markdown, as the Markdown it posts. On a
// terminal it ends on the verdict sentence, the line the check's title
// carries. With --out it prints no comment and writes the recorded run's
// rows. It needs no CI system, no host and no key.
func demoCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	set := flag.NewFlagSet("demo", flag.ContinueOnError)
	markdown := set.Bool("markdown", false, "print the comment as the Markdown report posts")
	state := set.String("state", demoNeutral, "the comment to show: "+strings.Join(demoStates, ", "))
	out := set.String("out", "", "the file the recorded run's rows go to, in place of the comment")
	force := set.Bool("force", false, "replace a file that exists")
	err := parseFlags(set, args, demoHelp, stdout, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err == nil && set.NArg() > 0 {
		err = errors.New("demo takes no argument")
	}
	if err == nil && !slices.Contains(demoStates, *state) {
		err = fmt.Errorf("--state takes %s, not %q", strings.Join(demoStates, ", "), *state)
	}
	if err == nil {
		err = demoOutMistake(*out, *state, *markdown, *force)
	}
	if err != nil {
		return cli.Fail(stderr, cli.Mistaken("demo", err))
	}
	if *out != "" {
		return writeDemoRows(*state, *out, *force, stderr)
	}
	if err := printDemo(ctx, *state, *markdown, stdout, stderr); err != nil {
		return cli.Fail(stderr, err)
	}
	return 0
}

// demoOutMistake is what is wrong with a command line that names --out or
// --force, nil when nothing is. --out names a file, since demo's standard
// output is the comment's, and the skipped state shows a pull request on
// which no agent ran, so it has no rows.
func demoOutMistake(out, state string, markdown, force bool) error {
	switch {
	case out == "" && force:
		return errors.New("--force replaces the file --out names, and no --out names one")
	case out == "":
		return nil
	case out == standardInput:
		return errors.New("--out names a file, and - names none: demo writes its rows to no stream")
	case markdown:
		return errors.New("--out writes the rows and prints no comment, so --markdown does not apply")
	case state == demoSkipped:
		return errors.New("--out writes a recorded run's rows, and the skipped state has none: no agent ran in it")
	}
	return nil
}

// demoRowsOf are the rows of the run a state's comment is built from.
func demoRowsOf(state string) string {
	if state == demoCapped {
		return demoCappedRows
	}
	return demoRows
}

// writeDemoRows writes a state's recorded rows to path, each as the run wrote
// it with costroid/origin recording added and nothing else changed. The tag
// is what lets costroid policy and a preview say whose rows they read, and
// what every command that sends rows refuses. A file that exists is kept
// unless force is set.
func writeDemoRows(state, path string, force bool, stderr io.Writer) int {
	rows := demoRowsOf(state)
	var marked bytes.Buffer
	mark := focus.Shape{Tags: map[string]string{policy.TagOrigin: policy.OriginRecording}}
	if _, err := io.WriteString(focus.Shaped(&marked, mark), rows); err != nil {
		return cli.Fail(stderr, fmt.Errorf("mark the recorded rows: %w", err))
	}
	recorded, err := recordingOf(rows)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	switch err := createFile(path, marked.Bytes(), force); {
	case errors.Is(err, fs.ErrExist):
		return cli.Fail(stderr, fmt.Errorf("%s exists: pass --force to replace it", path))
	case err != nil:
		return cli.Fail(stderr, err)
	}
	cli.Say(stderr, "costroid: wrote %s, the %d rows of the demo's recorded run of %s\n", path, recorded.rows, recorded.day)
	cli.Say(stderr, "costroid: the rows are priced with catalog %s, %s\n", recorded.catalog, recorded.carried())
	_, err = os.Stat(configFile)
	cli.Say(stderr, "%s\n", nextAfterDemoOut(path, !errors.Is(err, fs.ErrNotExist)))
	return 0
}

// recording is what demo --out says of the recorded run it writes: how many
// rows, the UTC day the run was recorded on, and the catalog that priced
// them. The rows of the default state are written again from the recording
// at each release of the catalog, and the capped state's keep the catalog
// they were priced with, so the catalog is read from the rows and never
// taken for the binary's.
type recording struct {
	rows         int
	day, catalog string
}

// recordingOf reads those facts from a recording's rows: the day of its
// earliest request and the catalog its rows name.
func recordingOf(rows string) (recording, error) {
	var found recording
	var first time.Time
	for line := range strings.Lines(rows) {
		var row struct {
			Start   time.Time `json:"ChargePeriodStart"`
			Catalog string    `json:"x_CostroidCatalogVersion"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return recording{}, fmt.Errorf("read the recorded rows: %w", err)
		}
		if found.rows == 0 || row.Start.Before(first) {
			first = row.Start
		}
		found.rows, found.catalog = found.rows+1, row.Catalog
	}
	found.day = first.UTC().Format(time.DateOnly)
	return found, nil
}

// carried says whether the catalog that priced the rows is the one this
// binary carries, which costroid version names.
func (r recording) carried() string {
	if r.catalog == catalogdata.Version {
		return "which this binary carries"
	}
	return "and this binary carries " + catalogdata.Version
}

// printDemo prints the comment on stdout. For a terminal it then names the
// next command on stderr, and ends on the verdict sentence on stdout.
func printDemo(ctx context.Context, state string, markdown bool, stdout, stderr io.Writer) error {
	input, err := demoStateInput(ctx, state)
	var body string
	if err == nil {
		body, err = comment.Comment(input)
	}
	if err != nil {
		return fmt.Errorf("build the example comment: %w", err)
	}
	if markdown {
		return printComment(stdout, body)
	}
	if err := printComment(stdout, forTerminal(body)); err != nil {
		return err
	}
	cli.Say(stderr, "\n%s\n%s\n", nextAfterDemo, planAfterDemo)
	return printComment(stdout, "\n"+paragraph(comment.VerdictSentence(input))+"\n")
}

func printComment(stdout io.Writer, text string) error {
	if _, err := io.WriteString(stdout, text); err != nil {
		return fmt.Errorf("print the comment: %w", err)
	}
	return nil
}

// demoStateInput is what the comment for one state is rendered from. Each
// state's figures are a recorded run's; its pull request and costroid.yml are
// the example's.
func demoStateInput(ctx context.Context, state string) (comment.Input, error) {
	rows, config, at := demoRowsOf(state), demoConfig, demoCheckedAt
	switch state {
	case demoCapped:
		config = demoCappedConfig
	case demoFailure:
		config, at = demoFailingConfig, demoEnforcedAt
	case demoSkipped:
		rows = ""
	}
	ledger, err := comment.ReadRows(strings.NewReader(rows))
	if err != nil {
		return comment.Input{}, err
	}
	usage, err := policy.ReadUsage(strings.NewReader(rows))
	if err != nil {
		return comment.Input{}, err
	}
	verdict, err := policy.Evaluate(ctx, policy.Request{
		Usage:  usage,
		Trust:  policy.Unverified,
		Config: policy.ConfigFile{Data: []byte(config), Found: true, Ref: demoBase, FromBase: true},
		Start:  policy.Start{At: demoWorkflowAdded},
		At:     at,
	})
	if err != nil {
		return comment.Input{}, err
	}
	checkRun := demoCheckRun
	input := comment.Input{
		Ledger:       ledger,
		State:        comment.Reported,
		HeadSHA:      demoHead,
		Installation: demoInstallation,
		CheckRunID:   &checkRun,
		Amounts:      comment.AmountsShown,
		RunURL:       demoRunURL,
		Verdict:      &verdict,
		Accuracy:     &accuracy.Built,
	}
	switch state {
	case demoCapped:
		amount := decimal.MustParse(demoCap)
		input.Budget = &amount
	case demoSkipped:
		skipped := true
		input.State, input.Reason, input.AgentSkipped = comment.NoRows, comment.AgentSkipped, &skipped
	}
	return input, nil
}

// terminalWidth is the column prose wraps at. A table is as wide as its
// widest cells.
const terminalWidth = 80

var (
	markdownLink   = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	summaryElement = regexp.MustCompile(`^<summary>(.*)</summary>$`)
)

// forTerminal renders the comment as plain text: each paragraph wrapped, each
// table in aligned columns, links as their text and address. The machine
// block is for programs that read the check run, so it is left out, and so
// is the comment's marker. So is the prompt cache by model, whose table is
// wider than a terminal: the lines above it state the figures that count.
func forTerminal(markdown string) string {
	var blocks []string
	lines := strings.Split(markdown, "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		switch {
		case line == "" || strings.HasPrefix(line, "<!-- ") || line == "<details>" || line == "</details>":
		case strings.HasPrefix(line, "### "):
			blocks = append(blocks, strings.TrimPrefix(line, "### "))
		case summaryElement.MatchString(line):
			summary := summaryElement.FindStringSubmatch(line)[1]
			if strings.HasPrefix(summary, "Machine block") || summary == "Prompt cache by model" {
				for i < len(lines) && lines[i] != "</details>" {
					i++
				}
				continue
			}
			blocks = append(blocks, plainText(summary)+":")
		case strings.HasPrefix(line, "|"):
			end := i
			for end < len(lines) && strings.HasPrefix(lines[end], "|") {
				end++
			}
			blocks = append(blocks, alignedTable(lines[i:end]))
			i = end - 1
		default:
			blocks = append(blocks, paragraph(line))
		}
	}
	return strings.Join(blocks, "\n\n") + "\n"
}

// paragraph wraps one line of the comment. The links the comment lists on one
// line, apart by a middle dot, go on a line each.
func paragraph(line string) string {
	parts := strings.Split(plainText(line), " · ")
	for index, part := range parts {
		parts[index] = strings.TrimSuffix(wrap(part, terminalWidth), "\n")
	}
	return strings.Join(parts, "\n")
}

// plainText drops the comment's inline Markdown: emphasis, code spans and
// links. The comment's own text and Data hold no other markup.
func plainText(text string) string {
	text = markdownLink.ReplaceAllString(text, "$1 ($2)")
	return strings.NewReplacer("**", "", "`", "").Replace(text)
}

// alignedTable lays out a Markdown table's header and rows in columns two
// spaces apart, without its delimiter row. The comment never escapes a pipe
// in a cell.
func alignedTable(lines []string) string {
	var rows [][]string
	for _, line := range lines {
		cells := strings.Split(strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|"), "|")
		if strings.Trim(strings.Join(cells, ""), "-: ") == "" {
			continue
		}
		for column, cell := range cells {
			cells[column] = plainText(strings.TrimSpace(cell))
		}
		rows = append(rows, cells)
	}
	return alignedRows(rows)
}

// alignedRows lays out rows of cells in columns two spaces apart.
func alignedRows(rows [][]string) string {
	var widths []int
	for _, cells := range rows {
		for column, cell := range cells {
			if column == len(widths) {
				widths = append(widths, 0)
			}
			widths[column] = max(widths[column], utf8.RuneCountInString(cell))
		}
	}
	out := make([]string, len(rows))
	for index, cells := range rows {
		var row strings.Builder
		for column, cell := range cells {
			if column == len(cells)-1 {
				row.WriteString(cell)
				break
			}
			row.WriteString(cell + strings.Repeat(" ", widths[column]-utf8.RuneCountInString(cell)+2))
		}
		out[index] = row.String()
	}
	return strings.Join(out, "\n")
}
