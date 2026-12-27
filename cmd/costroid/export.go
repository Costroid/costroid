package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/adapter/ghaw"
	"github.com/Costroid/costroid/internal/cli"
	exportformat "github.com/Costroid/costroid/internal/export"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/gateway"
	"github.com/Costroid/costroid/internal/policy"
)

const (
	platformTokenVariable = "COSTROID_PLATFORM_TOKEN"
	// integrationPath is where connect and doctor reach Costroid Platform:
	// integration/v0.2, whose installations and identity version 0.3 keeps.
	integrationPath = "/api/integration/v0.2"
	// rowsAudience opens a run token's audience, and the tenant's id and
	// /rows close it.
	rowsAudience      = "https://app.costroid.com/tenants/"
	maxPlatformAnswer = 64 << 10
	platformTimeout   = 2 * time.Minute
	// installationNotBound is the refusal of a batch whose installation the
	// tenant holds no binding of, which costroid connect makes.
	installationNotBound = "INSTALLATION_NOT_BOUND"
	tokenVerified        = "token_verified"
	unverified           = "unverified"
	unattributed         = "unattributed"
	windowed             = "windowed"
	// exportBatchRunBound is the refusal of a restatement of a batch whose
	// token_verified rows bind it to the run that sent them.
	exportBatchRunBound = "EXPORT_BATCH_RUN_BOUND"
	// exportBatchHeldElsewhere is the refusal of a batch whose bytes another
	// batch of the tenant holds already.
	exportBatchHeldElsewhere = "EXPORT_BATCH_HELD_ELSEWHERE"
)

// verdictPace is how often export asks for a batch's verdict, and for how long.
type verdictPace struct {
	interval, limit time.Duration
	// every is how often a command says it still waits, and never when zero.
	every time.Duration
}

// ingestPace waits at most 60 s, so a CI job learns a batch's verdict and a
// slow ingest still ends the job in about a minute.
var ingestPace = verdictPace{interval: 2 * time.Second, limit: 60 * time.Second, every: saidEvery}

// contract is one version of the integration contract, as GET /identity
// states it under that version's path.
type contract struct {
	Version  string `json:"version"`
	TagSet   string `json:"tag_set"`
	FocusRow string `json:"focus_row"`
}

// path is where a platform that speaks the version serves it.
func (c contract) path() string {
	return "/api/integration/v" + c.Version
}

// Version 0.16 carries rows of focus-row/v0.14 and tags of tags/v0.9, the ones
// this binary writes, so it is the one version that takes a row as it stands.
// It adds the statement of an estimate that priced nothing. Version 0.13
// carries rows of focus-row/v0.13 and tags of tags/v0.8: the same columns,
// without a web search's row, the change at a row's own SKU and the rows of the
// SKUs that a resource leaves. It added POST /usage-readings. Version 0.12
// carries rows of focus-row/v0.12: the same without ResourceId. Version 0.11
// changed no row. Version 0.10 carries rows of focus-row/v0.11 and tags of
// tags/v0.7: the same columns, without the resource, the project and the change
// of an estimate's row.
// Versions 0.8 and 0.9 carry rows of focus-row/v0.8, whose request key means
// less than these rows' does, so export sends by neither.
// Version 0.7 is 0.6 with rows of focus-row/v0.6 and tags of tags/v0.5, a
// pull request named by a pull_request run's token, a batch bound to its
// run's attempt, and the two credential writes the gateway commands make.
// Version 0.6 sends a batch as 0.4 does. Version 0.4 is 0.3 with a batch of
// token_verified rows bound to the run that sent it, and the refusal
// EXPORT_BATCH_RUN_BOUND of a restatement from any other. Version 0.3 is 0.2
// with rows of focus-row/v0.5 and tags of tags/v0.4, which carry the tags a
// caller names and the repository's visibility. Version 0.2 is what export
// sent before it read the platform's contract, so it is also what export
// sends when the token may not read GET /identity.
var (
	contractV16 = contract{Version: "0.16", TagSet: "tags/v0.9", FocusRow: "focus-row/v0.14"}
	contractV13 = contract{Version: "0.13", TagSet: "tags/v0.8", FocusRow: "focus-row/v0.13"}
	contractV12 = contract{Version: "0.12", TagSet: "tags/v0.8", FocusRow: "focus-row/v0.12"}
	contractV10 = contract{Version: "0.10", TagSet: "tags/v0.7", FocusRow: "focus-row/v0.11"}
	contractV07 = contract{Version: "0.7", TagSet: "tags/v0.5", FocusRow: "focus-row/v0.6"}
	contractV04 = contract{Version: "0.4", TagSet: "tags/v0.4", FocusRow: "focus-row/v0.5"}
	contractV03 = contract{Version: "0.3", TagSet: "tags/v0.4", FocusRow: "focus-row/v0.5"}
	contractV02 = contract{Version: "0.2", TagSet: "tags/v0.2", FocusRow: "focus-row/v0.3"}
	// exportContracts are the versions export sends by, newest first.
	exportContracts = []contract{contractV16, contractV13, contractV12, contractV10, contractV07, contractV06, contractV04, contractV03, contractV02}
)

// bindsAttemptAndPull reports a version that binds a batch to its run's
// attempt, and a pull_request run's token_verified rows to the pull request
// its token names.
func (c contract) bindsAttemptAndPull() bool {
	return c.takesFocus15() || c == contractV07
}

// takesFocus15 reports a version whose rows are in the columns of FOCUS 1.5
// and the request key, with an estimate's PricingCategory Dynamic.
func (c contract) takesFocus15() bool {
	return c.statesResourceIDs() || c == contractV12 || c == contractV10
}

// takesRowsAsWritten reports a version whose rows are the ones this binary
// writes.
func (c contract) takesRowsAsWritten() bool { return c == contractV16 }

// statesResourceIDs reports a version whose rows hold ResourceId. Export sends
// by 0.15 only what comes from a tenant's own GitLab, which no version before
// it takes.
func (c contract) statesResourceIDs() bool {
	return c.takesRowsAsWritten() || c == contractV15 || c == contractV13
}

// writeCSV writes rows in the columns of the version's row contract.
func (c contract) writeCSV(out io.Writer, lines io.Reader) (int, error) {
	switch {
	case c.statesResourceIDs():
		return focus.WriteCSV(out, lines)
	case c.takesFocus15():
		return focus.WriteV12CSV(out, lines)
	default:
		return focus.WriteFocus14CSV(out, lines)
	}
}

// focusVersion is the FOCUS version the rows of the version follow, which
// Costroid-Focus-Version states.
func (c contract) focusVersion() string {
	if c.takesFocus15() {
		return "1.5"
	}
	return "1.4"
}

// The patterns are integration/v0.2's, and versions 0.3 and 0.4 keep them.
var (
	integrationTokenPattern = regexp.MustCompile(`^costroid_it_[A-Za-z0-9_-]{43}$`)
	installationIDPattern   = regexp.MustCompile(`^(github|github-owner|gitlab-namespace):[1-9][0-9]{0,19}$`)
	installationNumber      = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)
	batchIDPattern          = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
	tenantIDPattern         = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	refusalCodePattern      = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)
	runNumberPattern        = regexp.MustCompile(`^[0-9]{1,20}$`)
	// pullRepositoryPattern and pullNumberPattern hold the costroid/repo and
	// costroid/pr tags a pull request link is built from. The agent's job
	// wrote them, so a value outside either gets no link.
	pullRepositoryPattern = regexp.MustCompile(`^[a-z0-9.-]+(/[a-z0-9._~-]+){1,8}$`)
	pullNumberPattern     = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)
)

// integrationTokenPrefix starts every integration token.
const integrationTokenPrefix = "costroid_it_"

// checkIntegrationToken refuses a token that is not of the integration
// token's form. A token cut short, or one with a space or a line break around
// it, starts as an integration token does, so its refusal says to copy it
// again and not to create one.
func checkIntegrationToken(token string) error {
	switch {
	case integrationTokenPattern.MatchString(token):
		return nil
	case strings.HasPrefix(strings.TrimSpace(token), integrationTokenPrefix):
		return errors.New("COSTROID_PLATFORM_TOKEN starts costroid_it_ but is not a whole integration token: copy it again from Costroid Platform, with no space or line break around it")
	default:
		return errors.New("COSTROID_PLATFORM_TOKEN is not an integration token, which starts costroid_it_: create one on Costroid Platform")
	}
}

var exportHelp = cli.Page{
	Command: "export",
	Summary: `export sends a rows file to Costroid Platform as one batch of CSV, under the
integration token in COSTROID_PLATFORM_TOKEN.`,
	Usage: []string{
		"costroid export --rows rows.jsonl --platform-url URL --installation-id ID",
		"                [--batch-id ID]",
		"costroid export --rows rows.jsonl --format FORMAT [--out PATH]",
		"                [--root-dir BUCKET]",
	},
	Examples: []string{
		"costroid export --rows rows.jsonl --platform-url https://app.costroid.com \\",
		"    --installation-id github-owner:7204411",
		"costroid export --rows rows.jsonl --format focus-csv --out rows.csv",
		"costroid export --rows rows.jsonl --format datadog --out costs.csv",
		"costroid export --rows month.jsonl --format cloudability --out drops \\",
		"    --root-dir example-focus-drops",
	},
	Flags: []cli.Row{
		{"--rows FILE", "the rows file costroid run wrote, or a directory of the rows files of several estimates"},
		{"--platform-url URL", "Costroid Platform's https origin"},
		{"--installation-id ID", "the installation the rows came through: github:<id>, github-owner:<id>, gitlab-namespace:<id> or gitlab-instance:<host>"},
		{"--batch-id ID", "the batch id; GitHub Actions derives one from the run"},
		{"--format FORMAT", "the file format to write instead of sending"},
		{"--out PATH", "the file --format writes, or the directory for cloudability, ternary and focus-1.5; standard output when absent"},
		{"--root-dir BUCKET", "the bucket or container a cloudability manifest names"},
	},
	Sections: []cli.Section{
		{Heading: "The rows", Body: []cli.Block{cli.Text(`With --rows -, export reads the rows from standard input. A line that says
the rows file is kept then says no such thing: there is no file.`)}},
		{Heading: "Sending a batch", Body: []cli.Block{cli.Text(`It reads GET /identity first and
sends by integration/v0.16, or by v0.13, v0.12, v0.10, v0.7, v0.6, v0.4, v0.3
or v0.2 to a platform that states no later version, and names the version on
standard error. By v0.16 the rows go in the columns of FOCUS 1.5, as the file
states them. By v0.13 they go without the rows of web searches, which a token
row's note then counts, and without an estimate's rows of SKUs left. By v0.12
and v0.10 they go without ResourceId as well, and by an earlier version in the
columns of FOCUS 1.4. They go without the tags that version does not define,
and export counts the rows that lost one. A rows file an earlier release wrote
names no request, so it goes by v0.7 or earlier. Outside GitHub
Actions a token without identity:read still sends, by v0.2, with a warning.
--platform-url is the platform's
https origin, or an http one on a loopback address such as
http://127.0.0.1:8787. --installation-id names the installation the rows came
through: github:<id>, github-owner:<id> or gitlab-namespace:<id>. A bare
number is a GitHub App installation and is sent as github:<id>, as report
reads it. For a GitLab you run it is gitlab-instance: and the host in
CI_SERVER_HOST, and export then sends by integration/v0.16 or v0.15 alone.

On GitHub Actions the batch id is the repository id, the run id and the run
attempt, joined by hyphens, so sending a run's rows again restates its batch.
The attempt is the one that wrote the rows, as the run's result object beside
the rows file states it, so the sending job run again alone restates the batch
too. An attempt that runs the agent again writes rows of its own and sends a
batch of its own. Rows beside no result object of this run, as on standard
input, are named for the job's own attempt. A rows file that does not begin
with the rows its result object states is refused, because export cannot tell
which attempts wrote it. gh-aw rows read in a run that workflow_run started
are the finished run's: the batch is named for the attempt the event names,
so a reading job run again restates the batch too.
The job's OIDC token rides with the batch and names the run. That needs
id-token: write on the job, and identity:read beside rows:write on the token.
A row that names this run in GITHUB_RUN_ID and this repository in
GITHUB_REPOSITORY goes as token_verified, and every other row as unverified.
On a pull_request run, from v0.7 on, the token names the pull request as
well, from GITHUB_REF, refs/pull/<n>/merge, and a row that names another pull
request goes as unverified. Elsewhere --batch-id names the batch, no run token
is sent, and every row goes as unverified.

Once the platform takes the batch, export asks for its verdict every 2 s for
up to 60 s, and prints ingested with a link to each pull request, or the code
the batch failed on. While it waits it says so every 10 s on standard error.`)}},
		{Heading: "When the platform takes nothing", Body: []cli.Block{cli.Text(`On 402 or 429 the platform took nothing for now and nothing in the rows is
wrong. On 409 INSTALLATION_NOT_BOUND the tenant holds no binding of the
installation, which costroid connect makes. In each case export warns, keeps
the rows file and exits 0, so it can be sent later.

On 409 EXPORT_BATCH_RUN_BOUND the batch holds token_verified rows, so it is
bound to the run that sent it, from v0.7 on to the run's attempt as well, and only
that run or attempt restates it. Export keeps the rows file and exits 1. On
GitHub Actions export names a batch for each attempt itself, so the line says
to drop --batch-id there. A batch of rows read from a finished run meets it
when another attempt read other rows from that run, and the line says the
platform keeps the rows that attempt sent. https://docs.costroid.com/export
lists every answer.`)}},
		{Heading: "Writing a file for another tool", Body: []cli.Block{
			cli.Text(`With --format, export sends nothing and writes the rows as a file another
tool imports, to --out or to standard output. Every amount is written as the
row states it: none is converted, rounded or added up.`),
			cli.Rows{
				{"focus-csv", "FOCUS 1.5 CSV: the row contract's 46 columns, the CSV the platform takes"},
				{"vantage", `a Vantage custom provider's CSV. Past 10,000 rows or
2,000,000 bytes the rows go to more than one file, so
costs.csv becomes costs-1.csv, costs-2.csv and on, and
standard output is refused`},
				{"datadog", `Datadog's Custom Costs CSV. It takes USD only, so a row in
another currency refuses the file, and the line names it.
Each tag that every row carries is a column`},
				{"harness", `Harness's custom cost CSV, in FOCUS 1.1 columns: one file
for each billing period, and another past 20,000,000
bytes, numbered as vantage numbers its files`},
				{"cloudability", `a Cloudability FOCUS 1.1 drop: under the directory --out
names, a gzip CSV and its manifest for each billing
period. --root-dir names the bucket the manifest names`},
				{"ternary", `Ternary's FOCUS 1.2 CSV: under the directory --out names,
one file for each UTC day a charge starts on`},
				{"focus-1.5", `FOCUS 1.5, with its token and credential columns and its
metadata, under the directory --out names. It leaves out
the informational rows, whose tokens other rows count,
and says how many. It alone takes strict rows, written
with --focus-profile strict, when every row is strict:
EffectiveCost is 0 and the figure is in
x_CostroidMeasuredCost. focus-1.5-cr, the name it had as
a candidate release, is refused`},
			},
			cli.Text(`In vantage and datadog, BilledCost is the row's EffectiveCost, because a row's
own BilledCost is 0: Costroid issues no invoice.

https://docs.costroid.com/export says which column each format takes from the row.`),
		}},
	},
	Environment: []cli.Block{cli.Rows{
		{platformTokenVariable, "the integration token"},
		{"GITHUB_*", "on GitHub Actions, the repository, the run and its attempt"},
	}},
	Exits: []cli.Row{
		{"0", `the batch ingested or its verdict did not come in 60 s, or
the platform answered 402, 409 INSTALLATION_NOT_BOUND or
429, or --format wrote its files`},
		{"1", `the platform refused or the batch failed, and the line
names its code, or the format refused rows, and the line
names them, or the rows file does not begin with the rows
its result object states`},
		cli.UsageExit,
		{"125", "costroid could not read the rows, reach the platform or write a file"},
	},
	Docs: "export",
}.String()

type exportFlags struct {
	rows                        rowsFile
	origin, installation, batch string
	// format and out are the file export writes instead of sending, and
	// rootDir the bucket a cloudability manifest names.
	format  exportformat.Format
	out     string
	rootDir string
}

// refusal is an answer of the platform that took nothing.
type refusal struct {
	what       string
	status     int
	code       string
	retryAfter string
}

func (r *refusal) Error() string {
	code := r.code
	if code == "" {
		code = "with no refusal code"
	}
	return fmt.Sprintf("Costroid Platform refused %s: %d %s", r.what, r.status, code)
}

// later reports whether the same rows can be sent again: the tenant's plan or
// a quota refused them, not anything in them.
func (r *refusal) later() bool {
	return r.status == http.StatusPaymentRequired || r.tooMany()
}

// spentDay reports a statement refused because the tenant stored as many of
// its kind today as it may. The count starts again at midnight UTC.
func (r *refusal) spentDay() bool {
	return r.tooMany() && strings.HasPrefix(r.code, "QUOTA_") && strings.HasSuffix(r.code, "_PER_DAY")
}

// tooMany reports an answer that asks for fewer requests, from the platform or
// from a proxy in front of it. Nothing in what was sent is wrong.
func (r *refusal) tooMany() bool {
	return r.status == http.StatusTooManyRequests
}

// wait is the time the answer asks for, as the end of a refusal's line. It is
// empty where the answer names none in whole seconds.
func (r *refusal) wait() string {
	if !runNumberPattern.MatchString(r.retryAfter) {
		return ""
	}
	return ", retry after " + r.retryAfter + " s"
}

// unauthorized reports a request refused for the token: 401 or 403.
func (r *refusal) unauthorized() bool {
	return r.status == http.StatusUnauthorized || r.status == http.StatusForbidden
}

// unbound reports a batch refused because the tenant holds no binding of its
// installation. Nothing in the rows is wrong there either.
func (r *refusal) unbound() bool {
	return r.status == http.StatusConflict && r.code == installationNotBound
}

// runBound reports a restatement refused because the batch is bound to the
// run that sent it. Sending the rows again under the same batch id meets the
// same refusal.
func (r *refusal) runBound() bool {
	return r.status == http.StatusConflict && r.code == exportBatchRunBound
}

// heldElsewhere reports a batch refused because the platform holds the same
// rows already, as another batch.
func (r *refusal) heldElsewhere() bool {
	return r.status == http.StatusConflict && r.code == exportBatchHeldElsewhere
}

// platform is Costroid Platform's integration API under one token. origin
// is set where the version is still to be read, and base and version once it
// is.
type platform struct {
	client  *http.Client
	origin  string
	base    string
	version contract
	token   string
}

// under sets the version the platform is spoken to by.
func (p *platform) under(version contract) {
	p.base, p.version = p.origin+version.path(), version
}

// exportCommand sends with a client that follows no redirect, so the token
// and the rows reach only the origin named.
func exportCommand(ctx context.Context, args []string, std stdio) int {
	client := &http.Client{
		Timeout:       platformTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return export(ctx, args, asking(client, std.stderr), os.Getenv, ingestPace, std)
}

func export(ctx context.Context, args []string, client *http.Client, getenv func(string) string, pace verdictPace, std stdio) int {
	stdout, stderr := std.stdout, std.stderr
	flags, err := parseExport(args, stdout, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return cli.Fail(stderr, cli.Mistaken("export", err))
	}
	if err := flags.rows.hold(std.stdin); err != nil {
		return cli.Fail(stderr, err)
	}
	if err := flags.rows.gather(true); err != nil {
		return cli.Fail(stderr, err)
	}
	if flags.format != "" {
		cli.About(stderr, "writing-rows-for-another-tool")
		return writeFormat(flags, stdout, stderr)
	}
	target := platform{client: client, origin: flags.origin, token: getenv(platformTokenVariable)}
	note := readEstimateNote(flags.rows, stderr)
	sent, err := sendBatch(ctx, flags, &target, note, getenv, stderr)
	var refused *refusal
	var notTheRuns *notTheRunsRows
	var readAgain *readOtherwise
	switch {
	case err == nil:
	case errors.As(err, &notTheRuns):
		fmt.Fprintf(stderr, "costroid: %s does not begin with the rows attempt %s of run %s wrote, as the run's result object %s states them, so export cannot tell which attempts wrote its rows, and sends them as no batch. Nothing was sent\n", flags.rows, notTheRuns.attempt, notTheRuns.run, notTheRuns.object)
		return exitRejected
	case errors.As(err, &readAgain):
		fmt.Fprintf(stderr, "costroid: %v. Another attempt of this run sent the rows it read from attempt %s of run %s as this batch, and these rows are not those, as when that run's artifacts changed between the two reads. The platform keeps the rows that attempt sent, so the run counts once. Nothing was stored%s\n", err, readAgain.read.attempt, readAgain.read.run, flags.rows.kept(", and %s is kept"))
		return exitRejected
	case errors.As(err, &refused) && refused.later():
		fmt.Fprintf(stderr, "costroid: warning: %v%s. Nothing in the rows is wrong%s\n", err, refused.wait(), flags.rows.kept(", and %s is kept to send again"))
		return 0
	case errors.As(err, &refused) && refused.unbound():
		fmt.Fprintf(stderr, "costroid: warning: %v. %s, as https://docs.costroid.com/connect shows%s\n", err, bindingCure(flags.installation), flags.rows.kept(", and %s is kept to send again"))
		return 0
	case errors.As(err, &refused) && refused.runBound() && target.version.bindsAttemptAndPull():
		fmt.Fprintf(stderr, "costroid: %v. The batch holds token_verified rows, so it belongs to the run and the attempt that sent it, and only that attempt restates it. Nothing was stored%s. On GitHub Actions export names a batch for each attempt itself, so drop --batch-id there\n", err, flags.rows.kept(", and %s is kept"))
		return exitRejected
	case errors.As(err, &refused) && refused.runBound():
		fmt.Fprintf(stderr, "costroid: %v. The batch holds token_verified rows, so it is bound to the run that sent it, and only that run restates it. Nothing was stored%s\n", err, flags.rows.kept(", and %s is kept"))
		return exitRejected
	case errors.As(err, &refused) && refused.heldElsewhere():
		fmt.Fprintf(stderr, "costroid: %v. The platform holds these rows already, as another batch, so they count once and sending them again needs that batch's id. Nothing was stored%s\n", err, flags.rows.kept(", and %s is kept"))
		return exitRejected
	case errors.Is(err, errOwnGitLabNotServed):
		fmt.Fprintf(stderr, "costroid: %v, so nothing was sent%s\n", err, flags.rows.kept(", and %s is kept"))
		return exitRejected
	case errors.As(err, &refused):
		fmt.Fprintf(stderr, "costroid: %v\n", err)
		return exitRejected
	default:
		return cli.Fail(stderr, err)
	}
	sent.print(flags.rows.String(), stderr)
	if sent.statement != nil {
		target.sendStatement(ctx, sent, flags.installation, getenv, pace, stderr)
	}
	if sent.rows == 0 {
		return 0
	}
	verdict, err := target.awaitVerdict(ctx, sent, pace, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v. The platform took batch %s, and states its verdict at GET /exports/%s\n", err, sent.batch, sent.batch)
		return 0
	}
	return verdict.print(sent, flags.origin, stderr)
}

func parseExport(args []string, stdout, stderr io.Writer) (exportFlags, error) {
	set := flag.NewFlagSet("export", flag.ContinueOnError)
	rows := set.String("rows", "", "the rows file costroid run wrote")
	address := set.String("platform-url", "", "Costroid Platform's https origin")
	installation := set.String("installation-id", "", "the installation the rows came through")
	batch := set.String("batch-id", "", "the batch id; GitHub Actions derives one from the run")
	format := set.String("format", "", "the file format to write instead of sending")
	out := set.String("out", "", "the file --format writes; standard output when absent")
	rootDir := set.String("root-dir", "", "the bucket or container a cloudability manifest names")
	if err := parseFlags(set, args, exportHelp, stdout, stderr); err != nil {
		return exportFlags{}, err
	}
	if set.NArg() > 0 {
		return exportFlags{}, errors.New("export takes no argument")
	}
	if *format != "" {
		return parseFormatFlags(exportFlags{rows: rowsFile{path: *rows}, out: *out, rootDir: *rootDir}, *format, *address != "" || *installation != "" || *batch != "")
	}
	if *out != "" || *rootDir != "" {
		return exportFlags{}, errors.New("--out and --root-dir name what --format writes, and export without --format sends to Costroid Platform")
	}
	if *rows == "" || *address == "" || *installation == "" {
		return exportFlags{}, errors.New("export needs --rows, --platform-url and --installation-id")
	}
	installationID, err := senderInstallation(*installation)
	if err != nil {
		return exportFlags{}, err
	}
	if *batch != "" && !batchIDPattern.MatchString(*batch) {
		return exportFlags{}, errors.New("--batch-id must be 1 to 128 letters, digits, dots, hyphens or underscores")
	}
	origin, err := platformOrigin(*address)
	if err != nil {
		return exportFlags{}, err
	}
	return exportFlags{rows: rowsFile{path: *rows}, origin: origin, installation: installationID, batch: *batch}, nil
}

// parseFormatFlags reads the flags of a file export, which refuses any flag
// that names the platform: sends reports one.
func parseFormatFlags(flags exportFlags, format string, sends bool) (exportFlags, error) {
	if flags.rows.path == "" {
		return exportFlags{}, errors.New("export --format needs --rows")
	}
	if sends {
		return exportFlags{}, errors.New("export --format writes a file and sends nothing, so it takes no --platform-url, --installation-id or --batch-id")
	}
	parsed, err := exportformat.ParseFormat(format)
	if err != nil {
		return exportFlags{}, err
	}
	switch {
	case parsed.Layout() && flags.out == "":
		return exportFlags{}, fmt.Errorf("export --format %s writes a directory of files, so it needs --out to name the directory", parsed)
	case parsed == exportformat.Cloudability && flags.rootDir == "":
		return exportFlags{}, exportformat.ErrNoRootDir
	case parsed != exportformat.Cloudability && flags.rootDir != "":
		return exportFlags{}, errors.New("--root-dir names the bucket a cloudability manifest names, and only --format cloudability writes one")
	}
	flags.format = parsed
	return flags, nil
}

// writeFormat writes the rows file in its format. Nothing is written until
// every row is taken, so a refused export leaves no file.
func writeFormat(flags exportFlags, stdout, stderr io.Writer) int {
	rows, err := flags.rows.read()
	if err == nil {
		err = policy.RefuseOriginRows(rows)
	}
	if err != nil {
		return cli.Fail(stderr, err)
	}
	written, err := exportformat.Write(flags.format, bytes.NewReader(rows), exportformat.Options{Now: time.Now().UTC(), RootDir: flags.rootDir})
	var refused *exportformat.RowsError
	switch {
	case errors.Is(err, exportformat.ErrNoRows):
		cli.Say(stderr, "costroid: %s holds no rows, so nothing was written\n", flags.rows)
		return 0
	case errors.As(err, &refused):
		fmt.Fprintf(stderr, "costroid: %v. Nothing was written\n", err)
		return exitRejected
	case err != nil:
		fmt.Fprintf(stderr, "costroid: %s: %v\n", flags.rows, err)
		return exitFailure
	}
	if len(written.OmittedTags) > 0 {
		fmt.Fprintf(stderr, "costroid: warning: some rows lack the tags %s, so the %s file has no column for them\n", strings.Join(written.OmittedTags, ", "), flags.format)
	}
	if flags.out == "" {
		return writeStdout(flags.format, written.Files, stdout, stderr)
	}
	paths := partPaths(flags.out, len(written.Files))
	if flags.format.Layout() {
		paths = layoutPaths(flags.out, written.Files)
	}
	for i, part := range written.Files {
		if err := writeExportFile(paths[i], part.Body); err != nil {
			return cli.Fail(stderr, err)
		}
		printWritten(stderr, flags.format, part, paths[i])
	}
	printOmitted(stderr, flags.format, written.OmittedInformational)
	return 0
}

// printOmitted counts the informational rows a format left out, as
// printWritten counts the rows it wrote.
func printOmitted(stderr io.Writer, format exportformat.Format, rows int) {
	if rows > 0 {
		cli.Say(stderr, "costroid: the %s file leaves out %d informational rows, because each repeats tokens another row counts\n", format, rows)
	}
}

// layoutPaths are the paths of a layout format's files under the directory
// --out names.
func layoutPaths(directory string, files []exportformat.File) []string {
	paths := make([]string, len(files))
	for i, file := range files {
		paths[i] = filepath.Join(directory, filepath.FromSlash(file.Name))
	}
	return paths
}

// writeExportFile writes a file of an export, making the directories its path
// names.
func writeExportFile(path string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, body, 0o644)
}

// printWritten names a file the export wrote: the rows it holds and, where it
// says, what they are, or what a file of no rows is.
func printWritten(stderr io.Writer, format exportformat.Format, file exportformat.File, path string) {
	switch {
	case file.Rows == 0:
		cli.Say(stderr, "costroid: wrote the %s to %s\n", file.Note, path)
	case file.Note != "":
		cli.Say(stderr, "costroid: wrote %d rows as %s to %s, %s\n", file.Rows, format, path, file.Note)
	default:
		cli.Say(stderr, "costroid: wrote %d rows as %s to %s\n", file.Rows, format, path)
	}
}

// writeStdout writes a format of one file to standard output, and refuses one
// that needs more, which a stream cannot keep apart.
func writeStdout(format exportformat.Format, files []exportformat.File, stdout, stderr io.Writer) int {
	if len(files) > 1 {
		fmt.Fprintf(stderr, "costroid: the rows need %d %s files, so name them with --out. Nothing was written\n", len(files), format)
		return exitRejected
	}
	if _, err := stdout.Write(files[0].Body); err != nil {
		return cli.Fail(stderr, fmt.Errorf("write the %s file: %w", format, err))
	}
	return 0
}

// partPaths names the files of an export: the path itself for one file, and
// for more, the path with -1, -2 and on before its extension.
func partPaths(path string, count int) []string {
	if count == 1 {
		return []string{path}
	}
	extension := filepath.Ext(path)
	stem := strings.TrimSuffix(path, extension)
	paths := make([]string, count)
	for i := range paths {
		paths[i] = fmt.Sprintf("%s-%d%s", stem, i+1, extension)
	}
	return paths
}

// githubInstallation is the prefix of a GitHub App installation id.
const githubInstallation = "github:"

// exportInstallation reads --installation-id in the form the platform binds.
// A bare number is a GitHub App installation, as report reads it, and is sent
// as github:<id>.
func exportInstallation(value string) (string, error) {
	if installationNumber.MatchString(value) {
		value = githubInstallation + value
	}
	if !installationIDPattern.MatchString(value) {
		return "", errors.New("--installation-id must be github:<id>, a bare GitHub App installation number, github-owner:<id> or gitlab-namespace:<id>, with the number the platform bound")
	}
	return value, nil
}

// appInstallation reads --installation-id as report's account link names it:
// a GitHub App installation, github:<id> or the bare number. It returns the
// number, and false for any other form.
func appInstallation(value string) (string, bool) {
	number := strings.TrimPrefix(value, githubInstallation)
	return number, installationNumber.MatchString(number)
}

// platformOrigin reads --platform-url as an https origin, and an origin only,
// so the contract's version in the path is this binary's to choose. Plain http
// is taken only on a loopback address, where nothing crosses a network, so a
// test harness on 127.0.0.1 can be reached.
func platformOrigin(address string) (string, error) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || parsed.User != nil ||
		strings.Trim(parsed.Path, "/") != "" || parsed.RawQuery != "" || parsed.Fragment != "" ||
		(parsed.Scheme != "https" && (parsed.Scheme != "http" || !loopback(parsed.Hostname()))) {
		return "", errors.New("--platform-url must be an https origin, such as https://app.costroid.com, or http on a loopback address")
	}
	return parsed.Scheme + "://" + parsed.Host, nil
}

// loopback reports a loopback IP address. A name such as localhost is not
// taken, because a resolver can answer it with another address.
func loopback(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// sentBatch is what the platform took.
type sentBatch struct {
	batch  string
	rows   int
	digest [sha256.Size]byte
	status int
	quota  string
	// claim is the run the run token named, and verified counts the rows
	// that went as token_verified under it.
	claim    runClaim
	verified int
	pulls    []pullRequest
	// answer is the batch as the answer to the send stated it.
	answer batchAnswer
	// statement is what the platform is still to be told of the plans that
	// priced no part, nil for nothing, and tenant the token's own.
	statement *focusfile.Statement
	tenant    string
	// zeros says that the file holds rows and none of a cost.
	zeros bool
}

func (s sentBatch) print(path string, stderr io.Writer) {
	switch {
	case s.rows == 0 && (s.zeros || s.statement != nil):
		cli.Say(stderr, "costroid: %s holds no rows of a cost, so no batch was sent\n", path)
		return
	case s.rows == 0:
		cli.Say(stderr, "costroid: %s holds no rows, so nothing was sent\n", path)
		return
	}
	outcome := "accepted for ingest"
	if s.status == http.StatusOK {
		outcome = "already held, so nothing changed"
	}
	cli.Say(stderr, "costroid: batch %s, %d rows, sha256 %x: %s\n", s.batch, s.rows, s.digest, outcome)
	switch {
	case s.claim.pull != "":
		cli.Say(stderr, "costroid: %d of %d rows name run %s of %s and pull request %s, so they went as token_verified and the rest as unverified\n", s.verified, s.rows, s.claim.runID, s.claim.repository, s.claim.pull)
	case s.claim.runID != "":
		cli.Say(stderr, "costroid: %d of %d rows name run %s of %s, so they went as token_verified and the rest as unverified\n", s.verified, s.rows, s.claim.runID, s.claim.repository)
	}
	if s.quota == "approaching" || s.quota == "exhausted" {
		fmt.Fprintf(stderr, "costroid: warning: Costroid Platform's export quota is %s\n", s.quota)
	}
}

// sendBatch sends the rows by the newest contract version the platform
// states, and says which on stderr. target keeps that version's path, where
// export then asks for the verdict. note is what the estimates left beside the
// rows, nil for nothing. Where it says that a plan priced no part, the batch it
// returns holds the statement still to send.
func sendBatch(ctx context.Context, flags exportFlags, target *platform, note *focusfile.EstimateNote, getenv func(string) string, stderr io.Writer) (sentBatch, error) {
	if err := checkIntegrationToken(target.token); err != nil {
		return sentBatch{}, err
	}
	claim := runClaimOf(getenv)
	held, err := readHeld(flags.rows, note != nil)
	if err != nil {
		return sentBatch{}, err
	}
	stated := held.statement(note)
	if held.count == 0 && stated == nil {
		return sentBatch{}, nil
	}
	batch, read := "", (*endedRead)(nil)
	if held.count > 0 {
		batch, read, err = batchID(flags.batch, flags.rows, held.data, getenv, stderr)
	}
	if err != nil {
		return sentBatch{}, err
	}
	versions, err := held.versions(flags.installation, stderr)
	if err != nil {
		return sentBatch{}, err
	}
	tenant, err := target.contractFor(ctx, versions, getenv, stderr)
	if ownGitLab(flags.installation) != "" {
		err = ownGitLabNotServed(err)
	}
	if err != nil {
		return sentBatch{}, err
	}
	if pull := tokenPull(getenv); pull != "" && claim.runID != "" && target.version.bindsAttemptAndPull() {
		claim.pull = pull
	}
	if !target.version.takesStatements() {
		stated = nil
	}
	stamped, err := held.stamped(claim, target.version)
	if err != nil {
		return sentBatch{}, err
	}
	if stamped.count == 0 {
		return sentBatch{statement: stated, tenant: tenant, zeros: held.count > 0}, nil
	}
	runToken, err := target.runToken(ctx, getenv, tenant)
	if err != nil {
		return sentBatch{}, err
	}
	stamped.earlier.say(target.version, stderr)
	for _, key := range append(slices.Clone(target.version.unsentTags()), focus.ColumnResourceID) {
		if count := stamped.unsent[key]; count > 0 {
			cli.Say(stderr, "costroid: the batch leaves %s out of %d %s: integration %s does not define it\n", key, count, plural("row", count), target.version.Version)
		}
	}
	if count := stamped.unsent[restatedDynamic]; count > 0 {
		cli.Say(stderr, "costroid: the batch states PricingCategory Standard for %d %s that read Dynamic: integration %s does not define Dynamic\n", count, plural("row", count), target.version.Version)
	}
	sent := sentBatch{batch: batch, rows: stamped.count, digest: sha256.Sum256(stamped.body), claim: claim, verified: stamped.verified, pulls: stamped.pulls, statement: stated, tenant: tenant}
	request, err := target.request(ctx, http.MethodPut, "/exports/"+batch, bytes.NewReader(stamped.body))
	if err != nil {
		return sentBatch{}, err
	}
	request.Header.Set("Content-Type", "text/csv")
	request.Header.Set("Costroid-Installation-Id", flags.installation)
	request.Header.Set("Costroid-Content-SHA256", hex.EncodeToString(sent.digest[:]))
	request.Header.Set("Costroid-Focus-Version", target.version.focusVersion())
	if runToken != "" {
		request.Header.Set("Costroid-Run-Token", runToken)
	}
	response, data, err := target.do(request, "batch "+batch)
	var refused *refusal
	if read != nil && errors.As(err, &refused) && refused.runBound() && target.version.bindsAttemptAndPull() {
		return sentBatch{}, &readOtherwise{refusal: refused, read: *read}
	}
	if err != nil {
		return sentBatch{}, err
	}
	sent.status, sent.quota = response.StatusCode, response.Header.Get("Costroid-Quota-State")
	sent.answer = readBatchAnswer(data)
	return sent, nil
}

// heldRows is a rows file as it was read, once every line of it reads as a
// row that may go to the platform.
type heldRows struct {
	from  rowsFile
	data  []byte
	count int
	// focus15 reports that every row holds the columns of row version 0.11.
	// A row an earlier release wrote holds none of them.
	focus15 bool
}

// readHeld reads the rows. A file that is not there holds none when an estimate
// left its note in the rows' place.
func readHeld(from rowsFile, noted bool) (heldRows, error) {
	data, err := from.read()
	if noted && errors.Is(err, fs.ErrNotExist) {
		data, err = nil, nil
	}
	if err == nil {
		err = policy.RefuseOriginRows(data)
	}
	if err != nil {
		return heldRows{}, err
	}
	count, err := focus.WriteCSV(io.Discard, bytes.NewReader(data))
	if err != nil {
		return heldRows{}, fmt.Errorf("%s: %w", from, err)
	}
	return heldRows{from: from, data: data, count: count, focus15: everyRowStatesFocus15(data)}, nil
}

func everyRowStatesFocus15(data []byte) bool {
	for line := range bytes.Lines(data) {
		var fields map[string]json.RawMessage
		if json.Unmarshal(line, &fields) == nil && !focus.StatesFocus15(fields) {
			return false
		}
	}
	return true
}

// versions are the contract versions the rows can go by, newest first. A
// version whose rows are in the columns of FOCUS 1.5 requires the key of the
// request on every model request's row, and a row an earlier release wrote
// names no request. So such a file goes by the version its rows were written
// for, and export says so. Rows from a tenant's own GitLab go by the
// versions that take them.
func (h heldRows) versions(installation string, stderr io.Writer) ([]contract, error) {
	own := ownGitLab(installation) != ""
	switch {
	case own && h.focus15:
		return []contract{contractV16, contractV15}, nil
	case own:
		return nil, fmt.Errorf("%s holds rows an earlier release wrote, and integration/v0.15, the first version that takes a GitLab you run, does not take them", h.from)
	case h.focus15:
		return exportContracts, nil
	}
	earlier := slices.DeleteFunc(slices.Clone(exportContracts), contract.takesFocus15)
	cli.Say(stderr, "costroid: %s holds rows an earlier release wrote, which name no request, so export sends them by integration/v%s or earlier\n", h.from, earlier[0].Version)
	return earlier, nil
}

// stampedRows is a rows file as the batch's CSV, each row's run identity
// stamped.
type stampedRows struct {
	body     []byte
	count    int
	verified int
	pulls    []pullRequest
	// unsent counts, by key, the rows that lost one of the version's
	// unsentTags, or their ResourceId.
	unsent map[string]int
	// earlier is what else a version before 0.16 leaves out.
	earlier rowsBefore16
}

// stamped is the rows as a batch of the version holds them.
func (h heldRows) stamped(claim runClaim, version contract) (stampedRows, error) {
	earlier := rowsBefore16{lines: h.data}
	if version.takesStatements() {
		earlier.lines = withoutZeros(h.data)
	} else {
		earlier = asBefore16(h.data)
	}
	lines, verified, pulls, unsent := stampRows(earlier.lines, claim, version)
	var body bytes.Buffer
	count, err := version.writeCSV(&body, bytes.NewReader(lines))
	if err != nil {
		return stampedRows{}, fmt.Errorf("%s: %w", h.from, err)
	}
	return stampedRows{body: body.Bytes(), count: count, verified: verified, pulls: pulls, unsent: unsent, earlier: earlier}, nil
}

// batchID is the flag's, or on GitHub Actions the repository id, the run id
// and the attempt that wrote the rows. The run's result object beside the rows
// file states that attempt, so a retry of the send, or the sending job run
// again alone, names the same batch, and an attempt that runs the agent again
// writes rows and an object of its own, and names a batch of its own. Rows
// beside no object of this run, as on standard input, are named for the
// job's own attempt.
//
// Rows this run read from a run that had ended are that run's, and every
// attempt of this run reads the same ended run and attempt, so the batch is
// named for that attempt, and every attempt of this run names the same batch.
// The ended run is returned beside the id, and nil for every other batch.
func batchID(given string, rows rowsFile, file []byte, getenv func(string) string, stderr io.Writer) (string, *endedRead, error) {
	if given != "" {
		return given, nil, nil
	}
	if getenv("GITHUB_ACTIONS") != "true" {
		return "", nil, errors.New("outside GitHub Actions, export needs --batch-id")
	}
	names := []string{"GITHUB_REPOSITORY_ID", "GITHUB_RUN_ID", "GITHUB_RUN_ATTEMPT"}
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = getenv(name)
		if !runNumberPattern.MatchString(parts[i]) {
			return "", nil, fmt.Errorf("%s is %q, not a number, so no batch id can be derived: pass --batch-id", name, parts[i])
		}
	}
	wrote, err := recordedAttempt(rows, file, parts[1])
	if err != nil {
		return "", nil, err
	}
	if wrote == "" {
		return strings.Join(parts, "-"), nil, nil
	}
	if read := readFromEndedRun(file, getenv); read != nil {
		cli.Say(stderr, "costroid: the rows were read from attempt %s of run %s, which had ended, so the batch is named for that attempt, whichever attempt of this run sends it\n", read.attempt, read.run)
		parts[2] = read.attempt
		return strings.Join(parts, "-"), read, nil
	}
	if wrote != parts[2] {
		cli.Say(stderr, "costroid: attempt %s of run %s wrote the rows, so the batch is named for that attempt, not for this job's attempt %s\n", wrote, parts[1], parts[2])
		parts[2] = wrote
	}
	return strings.Join(parts, "-"), nil, nil
}

// endedRead is the run, and its attempt, that a job read its rows from once
// the run had ended.
type endedRead struct {
	run, attempt string
}

// attemptPattern is a run attempt as GitHub numbers it, from 1.
var attemptPattern = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)

// readFromEndedRun is the run the rows were read from after it ended, or nil.
// Two statements give it, and it needs both. Every row is gh-aw's, and
// costroid reads gh-aw only from the usage artifact a gh-aw run uploads, so
// no agent ran in this run to write them. This run was started by
// workflow_run when a run completed, and GitHub's event names that run and
// its attempt: the run the follow-up recipe downloads the artifact from.
// GitHub hands every attempt of a run the same event: the close job of a
// recorded GitHub Actions run, 46667362937, run again on 2026-12-02, read the
// run and the attempt its first attempt had read. The event's name alone
// is not enough, because a run that workflow_run starts can run an agent of
// its own, and its rows name their batch as any agent's do.
func readFromEndedRun(file []byte, getenv func(string) string) *endedRead {
	if getenv("GITHUB_EVENT_NAME") != "workflow_run" || !onlyGhAwRows(file) {
		return nil
	}
	var event struct {
		Action      string `json:"action"`
		WorkflowRun *struct {
			ID      json.Number `json:"id"`
			Attempt json.Number `json:"run_attempt"`
		} `json:"workflow_run"`
	}
	if readJSON(getenv("GITHUB_EVENT_PATH"), &event) != nil || event.Action != "completed" || event.WorkflowRun == nil {
		return nil
	}
	read := endedRead{run: event.WorkflowRun.ID.String(), attempt: event.WorkflowRun.Attempt.String()}
	if !runNumberPattern.MatchString(read.run) || !attemptPattern.MatchString(read.attempt) {
		return nil
	}
	return &read
}

// onlyGhAwRows reports a file whose every line is a row that names gh-aw as
// its agent, and that holds one at least.
func onlyGhAwRows(file []byte) bool {
	rows := 0
	for line := range bytes.Lines(file) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(line, &fields) != nil {
			return false
		}
		tags, err := readTags(fields["Tags"])
		if err != nil || tags.values()[focus.TagAgent] != ghaw.Name {
			return false
		}
		rows++
	}
	return rows > 0
}

// readOtherwise is a batch named for an ended run's attempt that the platform
// refused, because another attempt of this run sent other rows read from that
// run under the same name.
type readOtherwise struct {
	refusal *refusal
	read    endedRead
}

func (r *readOtherwise) Error() string { return r.refusal.Error() }

func (r *readOtherwise) Unwrap() error { return r.refusal }

// statedRun is what export reads of the result object costroid run and
// ingest-run write beside the rows file: the CI run that wrote it and the
// digest of every byte the run wrote.
type statedRun struct {
	CIRun *struct {
		ID      int64 `json:"id"`
		Attempt int   `json:"attempt"`
	} `json:"ci_run"`
	RowsFileSHA256 *string `json:"rows_file_sha256"`
}

// notTheRunsRows refuses a rows file that does not begin with the bytes the
// run its result object names wrote. Rows the run's own job adds after them,
// as an infrastructure estimate, keep the run's bytes first. A file that does
// not hold them first holds rows that run did not write, so export cannot tell
// which attempts wrote its rows.
type notTheRunsRows struct {
	object, run, attempt string
}

func (n *notTheRunsRows) Error() string {
	return fmt.Sprintf("the rows file does not begin with the rows attempt %s of run %s wrote", n.attempt, n.run)
}

// recordedAttempt is the attempt of run that wrote the rows, as the result
// object beside the rows file states it, or empty where no object of this run
// stands beside them: rows on standard input, a file an earlier release or a
// person wrote, an object of another run or of a run outside GitHub Actions.
// The agent's job wrote the object, so it names an attempt of this run alone,
// never another run, and a file that does not begin with the bytes it states
// is refused rather than named for it. An object of a release before
// rows_file_sha256 states no bytes, so its attempt is taken as it stands.
func recordedAttempt(rows rowsFile, file []byte, run string) (string, error) {
	if rows.onStandardInput() {
		return "", nil
	}
	path := rows.runResult()
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	var stated statedRun
	switch {
	case err != nil:
	case !info.Mode().IsRegular():
		err = errors.New("not a regular file")
	case info.Size() > maxRunResult:
		err = fmt.Errorf("larger than %d bytes", maxRunResult)
	default:
		err = readJSON(path, &stated)
	}
	if err == nil && stated.CIRun != nil && stated.CIRun.Attempt < 1 {
		err = fmt.Errorf("its attempt is %d", stated.CIRun.Attempt)
	}
	if err != nil {
		return "", fmt.Errorf("the run's result object %s cannot be read: %v, so no batch id can be derived: pass --batch-id", path, err)
	}
	if stated.CIRun == nil || strconv.FormatInt(stated.CIRun.ID, 10) != run {
		return "", nil
	}
	attempt := strconv.Itoa(stated.CIRun.Attempt)
	if stated.RowsFileSHA256 != nil && !beginsWith(file, *stated.RowsFileSHA256) {
		return "", &notTheRunsRows{object: path, run: run, attempt: attempt}
	}
	return attempt, nil
}

// beginsWith reports whether the bytes up to the end of one of file's lines,
// or none of them, have the SHA-256 digest, in lower-case hex.
func beginsWith(file []byte, digest string) bool {
	sum := sha256.New()
	for line := range bytes.Lines(file) {
		if hex.EncodeToString(sum.Sum(nil)) == digest {
			return true
		}
		sum.Write(line)
	}
	return hex.EncodeToString(sum.Sum(nil)) == digest
}

// runToken is the job's OIDC token for the tenant's rows audience, on GitHub
// Actions, and empty elsewhere.
func (p platform) runToken(ctx context.Context, getenv func(string) string, tenant string) (string, error) {
	if getenv("GITHUB_ACTIONS") != "true" {
		return "", nil
	}
	if getenv("ACTIONS_ID_TOKEN_REQUEST_URL") == "" || getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN") == "" {
		return "", errors.New("this job has no id-token permission, so no run token can name the run: give the job id-token: write")
	}
	token, err := gateway.ActionsToken(ctx, p.client, getenv, rowsAudience+tenant+"/rows")
	if err != nil {
		return "", fmt.Errorf("no run token: %w", err)
	}
	return token, nil
}

// contractFor sets p.base to the one of versions export sends by, says which
// on stderr, and returns the token's tenant. Outside GitHub Actions a token
// without identity:read sent rows before export read the contract, so a
// 401 or 403 on GET /identity sends by integration/v0.2, as then, with a
// warning and no tenant. That version knows no GitLab of a tenant's own, so
// there the refusal fails the export. On GitHub Actions the run token needs the
// tenant, and any failure to read it, or a network failure anywhere, fails the
// export.
func (p *platform) contractFor(ctx context.Context, versions []contract, getenv func(string) string, stderr io.Writer) (string, error) {
	stated, tenant, err := p.statedContract(ctx, versions)
	var refused *refusal
	switch {
	case err == nil:
		cli.Say(stderr, "costroid: Costroid Platform states integration/v%s, so export sends the batch by it\n", stated.Version)
		return tenant, nil
	case getenv("GITHUB_ACTIONS") != "true" && slices.Contains(versions, contractV02) && errors.As(err, &refused) && refused.unauthorized():
		p.under(contractV02)
		fmt.Fprintf(stderr, "costroid: warning: %v, so export could not read the platform's contract and sends the batch by integration/v%s, as it did before. Give the token identity:read to send by the newest version\n", err, contractV02.Version)
		return "", nil
	default:
		return "", err
	}
}

// statedContract reads GET /identity under each of versions, newest first,
// and keeps the first whose answer states that version. A platform that does
// not speak a version serves no identity under its path, so the next version
// is asked, and the last one's error is returned. It sets p.base to the
// version's path and returns the token's tenant.
func (p *platform) statedContract(ctx context.Context, versions []contract) (contract, string, error) {
	var err error
	for _, version := range versions {
		var tenant string
		tenant, err = p.identityUnder(ctx, version)
		if err == nil {
			p.under(version)
			return version, tenant, nil
		}
	}
	return contract{}, "", err
}

// identityUnder reads GET /identity under one version's path, and returns the
// token's tenant when the answer states exactly that version.
func (p platform) identityUnder(ctx context.Context, version contract) (string, error) {
	p.under(version)
	request, err := p.request(ctx, http.MethodGet, "/identity", nil)
	if err != nil {
		return "", err
	}
	_, data, err := p.do(request, "the identity request")
	if err != nil {
		return "", err
	}
	var identity struct {
		Contract contract `json:"contract"`
		Tenant   struct {
			ID string `json:"id"`
		} `json:"tenant"`
	}
	if err := json.Unmarshal(data, &identity); err != nil || !tenantIDPattern.MatchString(identity.Tenant.ID) {
		return "", errors.New("the identity answer of Costroid Platform names no tenant id")
	}
	if identity.Contract != version {
		return "", fmt.Errorf("the identity answer of Costroid Platform under %s does not state integration/v%s", version.path(), version.Version)
	}
	return identity.Tenant.ID, nil
}

func (p platform) request(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, method, p.base+path, body)
	if err != nil {
		return nil, fmt.Errorf("build the request to Costroid Platform: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+p.token)
	request.Header.Set("User-Agent", "costroid/"+version)
	return request, nil
}

// do returns a 2xx answer and its body, and any other answer as a refusal
// carrying the code the platform sent. No other part of a refusal's body is
// read, so nothing the platform says reaches the log but its code.
func (p platform) do(request *http.Request, what string) (*http.Response, []byte, error) {
	return p.doUpTo(request, what, maxPlatformAnswer)
}

// doUpTo is do for an answer of at most limit bytes.
func (p platform) doUpTo(request *http.Request, what string, limit int64) (*http.Response, []byte, error) {
	response, err := p.client.Do(request)
	if err != nil {
		return nil, nil, fmt.Errorf("send %s to Costroid Platform: %w", what, err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, limit))
	if err != nil {
		return nil, nil, fmt.Errorf("read Costroid Platform's answer to %s: %w", what, err)
	}
	if response.StatusCode/100 == 2 {
		return response, data, nil
	}
	var answer struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	code := ""
	if json.Unmarshal(data, &answer) == nil && refusalCodePattern.MatchString(answer.Error.Code) {
		code = answer.Error.Code
	}
	return nil, nil, &refusal{what: what, status: response.StatusCode, code: code, retryAfter: response.Header.Get("Retry-After")}
}

// runClaim is the run a run token names, as the rows' tags write it: the run
// id and github.com/ with the repository, and the pull request where the
// version reads one from the token. Off GitHub Actions no run token is sent,
// and the zero claim names no row.
type runClaim struct {
	runID, repository, pull string
}

func runClaimOf(getenv func(string) string) runClaim {
	if getenv("GITHUB_ACTIONS") != "true" {
		return runClaim{}
	}
	run, repository := getenv("GITHUB_RUN_ID"), getenv("GITHUB_REPOSITORY")
	if !runNumberPattern.MatchString(run) || repository == "" || followsAnother(repository, getenv) {
		return runClaim{}
	}
	return runClaim{runID: run, repository: "github.com/" + repository}
}

// followsAnother reports a run that workflow_run started after a run whose
// head is not known to be in the repository, as a fork's is not. The fork's own
// workflow file wrote what such a run reads, so its token stands behind none of
// the counts.
func followsAnother(repository string, getenv func(string) string) bool {
	if getenv("GITHUB_EVENT_NAME") != "workflow_run" {
		return false
	}
	var event struct {
		WorkflowRun struct {
			HeadRepository struct {
				FullName string `json:"full_name"`
			} `json:"head_repository"`
		} `json:"workflow_run"`
	}
	return readJSON(getenv("GITHUB_EVENT_PATH"), &event) != nil || !strings.EqualFold(event.WorkflowRun.HeadRepository.FullName, repository)
}

// pullRef is the ref of a pull_request run, whose token names the pull
// request: refs/pull/<n>/merge.
var pullRef = regexp.MustCompile(`^refs/pull/([1-9][0-9]{0,9})/merge$`)

// tokenPull is the pull request a pull_request run's token names, from the
// event and the ref GitHub Actions sets as the token states them, or empty.
// Under any other event the token names none, and a row's pull request is
// its own statement.
func tokenPull(getenv func(string) string) string {
	match := pullRef.FindStringSubmatch(getenv("GITHUB_REF"))
	if getenv("GITHUB_EVENT_NAME") != "pull_request" || match == nil {
		return ""
	}
	return match[1]
}

// names reports a row the run token stands behind: its run and repository
// are the token's, its pull request is the token's where the token names
// one, and its join to the pull request is not a time window.
func (c runClaim) names(tags map[string]string) bool {
	return c.runID != "" && tags[focus.TagWorkflowRunID] == c.runID && tags[focus.TagRepo] == c.repository &&
		(c.pull == "" || tags[focus.TagPR] == c.pull) && tags[focus.TagAttributionGrade] != windowed
}

// pullRequest is a pull request the rows name, from their costroid/repo and
// costroid/pr tags.
type pullRequest struct {
	repository, number string
}

// The keys tags/v0.9, tags/v0.8 and tags/v0.7 added to the tag set before each.
var (
	tagsOfV09 = []string{focus.TagSkuMonthlyChange}
	tagsOfV08 = []string{focus.TagResource, focus.TagMonthlyChange, focus.TagProject}
	tagsOfV07 = []string{focus.TagWorkload, focus.TagUncachedUnitPrice, focus.TagEstimateQuality, focus.TagPriceBundle}
)

// unsentTags are the keys of the tag set the rows follow that the version does
// not define. Versions 0.12 to 0.15 name tags/v0.8, version 0.10 tags/v0.7, and
// each before it tags/v0.5 or an earlier set. A tag set rejects a key under
// costroid/ it does not define, so a batch leaves them out, and export says how
// many rows lost one.
func (c contract) unsentTags() []string {
	switch {
	case c.takesRowsAsWritten():
		return nil
	case c.statesResourceIDs() || c == contractV12:
		return tagsOfV09
	case c.takesFocus15():
		return slices.Concat(tagsOfV08, tagsOfV09)
	default:
		return slices.Concat(tagsOfV07, tagsOfV08, tagsOfV09)
	}
}

// restatedDynamic counts, among the unsent, the rows whose PricingCategory
// Dynamic went as Standard.
const restatedDynamic = "PricingCategory Dynamic"

// stampRows sets costroid/run_identity on each row: token_verified on a row
// the claim names, unverified on every other. An unverified row's
// attribution_grade reads unattributed, as tags/v0.2 requires. It leaves
// out the version's unsentTags, and by a version in the columns of FOCUS 1.4 a
// Dynamic row goes as Standard. A row it changes nothing in keeps its bytes.
// A line that is not a row is left as it is, so the CSV writer refuses it
// with its line number. It returns the rows, how many went as
// token_verified, the pull requests they name and, by key, how many rows
// lost an unsent tag or their ResourceId, with restatedDynamic for the rows
// restated.
func stampRows(data []byte, claim runClaim, version contract) ([]byte, int, []pullRequest, map[string]int) {
	lines := bytes.Split(data, []byte("\n"))
	verified, unsent := 0, map[string]int{}
	var pulls []pullRequest
	for i, line := range lines {
		var fields map[string]json.RawMessage
		if len(bytes.TrimSpace(line)) == 0 || json.Unmarshal(line, &fields) != nil {
			continue
		}
		tags, err := readTags(fields["Tags"])
		if err != nil {
			continue
		}
		values := tags.values()
		if pull := (pullRequest{values[focus.TagRepo], values[focus.TagPR]}); pull.linked() && !slices.Contains(pulls, pull) {
			pulls = append(pulls, pull)
		}
		identity := unverified
		if claim.names(values) {
			identity, verified = tokenVerified, verified+1
		}
		changed := tags.set(focus.TagRunIdentity, identity)
		if identity == unverified && values[focus.TagAttributionGrade] != "" {
			changed = tags.set(focus.TagAttributionGrade, unattributed) || changed
		}
		for _, key := range version.unsentTags() {
			if tags.drop(key) {
				unsent[key]++
				changed = true
			}
		}
		// The version's writer leaves the column out.
		if id := string(fields[focus.ColumnResourceID]); !version.statesResourceIDs() && id != "" && id != "null" {
			unsent[focus.ColumnResourceID]++
		}
		// Every row contract an integration version before 0.10 names fixes
		// PricingCategory as Standard. A Spot row keeps its
		// ChargeDescription, which says the day its price was read.
		if !version.takesFocus15() && string(fields["PricingCategory"]) == `"`+focus.PricingDynamic+`"` {
			fields["PricingCategory"] = json.RawMessage(`"` + focus.PricingStandard + `"`)
			unsent[restatedDynamic]++
			changed = true
		}
		if !changed {
			continue
		}
		fields["Tags"] = tags.encode()
		if stamped, err := json.Marshal(fields); err == nil {
			lines[i] = stamped
		}
	}
	return bytes.Join(lines, []byte("\n")), verified, pulls, unsent
}

func (p pullRequest) linked() bool {
	return pullRepositoryPattern.MatchString(p.repository) && pullNumberPattern.MatchString(p.number)
}

// link is the pull request's page on the platform.
func (p pullRequest) link(origin string) string {
	return origin + "/#/pulls?repo=" + p.repository + "&pr=" + p.number
}

// tagList is a Tags object in the order its row wrote it, which is the order
// its CSV cell keeps.
type tagList []tagEntry

type tagEntry struct {
	key, value string
}

// readTags reads a Tags object of strings, keeping its order.
func readTags(raw json.RawMessage) (tagList, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if open, err := decoder.Token(); err != nil || open != json.Delim('{') {
		return nil, errors.New("the column Tags is not an object")
	}
	var tags tagList
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		var value string
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		tags = append(tags, tagEntry{key: key.(string), value: value})
	}
	return tags, nil
}

func (t tagList) values() map[string]string {
	values := make(map[string]string, len(t))
	for _, tag := range t {
		values[tag.key] = tag.value
	}
	return values
}

// drop removes key, and reports whether the list held it.
func (t *tagList) drop(key string) bool {
	for i, tag := range *t {
		if tag.key == key {
			*t = slices.Delete(*t, i, i+1)
			return true
		}
	}
	return false
}

// set gives key the value, in its place or at the end, and reports whether
// anything changed.
func (t *tagList) set(key, value string) bool {
	for i, tag := range *t {
		if tag.key == key {
			(*t)[i].value = value
			return tag.value != value
		}
	}
	*t = append(*t, tagEntry{key: key, value: value})
	return true
}

func (t tagList) encode() json.RawMessage {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, tag := range t {
		if i > 0 {
			out.WriteByte(',')
		}
		key, _ := json.Marshal(tag.key)
		value, _ := json.Marshal(tag.value)
		out.Write(key)
		out.WriteByte(':')
		out.Write(value)
	}
	out.WriteByte('}')
	return out.Bytes()
}

// batchAnswer is the part of an ExportBatch that export reads.
type batchAnswer struct {
	Status         string `json:"status"`
	Rows           *int   `json:"rows"`
	DroppedTagKeys *int   `json:"dropped_tag_keys"`
	Failure        *struct {
		Code string `json:"code"`
	} `json:"failure"`
}

// readBatchAnswer reads an answer that states a batch. Anything else reads
// as a batch with no status, whose verdict is still to come.
func readBatchAnswer(data []byte) batchAnswer {
	var answer batchAnswer
	if json.Unmarshal(data, &answer) != nil {
		return batchAnswer{}
	}
	return answer
}

// settled reports a batch that ingested or failed.
func (a batchAnswer) settled() bool {
	return a.Status == "ingested" || a.Status == "failed"
}

// pending reports a batch the platform holds and has not yet judged.
func (a batchAnswer) pending() bool {
	return a.Status == "" || a.Status == "accepted" || a.Status == "ingesting"
}

// awaitVerdict returns the batch once it ingested or failed: from the answer
// to the send when that settled it, else from GET /exports/{batch_id}, asked
// every pace.interval for at most pace.limit. A refusal of the request ends
// the wait. A server error or a lost connection is asked again.
func (p platform) awaitVerdict(ctx context.Context, sent sentBatch, pace verdictPace, stderr io.Writer) (batchAnswer, error) {
	answer := sent.answer
	wait, cancel := context.WithTimeout(ctx, pace.limit)
	defer cancel()
	waiting := stillWaiting{stderr: stderr, what: "Costroid Platform's verdict on batch " + sent.batch, every: pace.every, limit: pace.limit}
	for answer.pending() {
		if !waiting.sleep(wait, pace.interval) {
			return batchAnswer{}, fmt.Errorf("batch %s has no verdict after %d s", sent.batch, int(pace.limit.Seconds()))
		}
		next, err := p.batch(wait, sent.batch)
		var refused *refusal
		switch {
		case errors.As(err, &refused) && refused.status < http.StatusInternalServerError:
			return batchAnswer{}, err
		case err == nil:
			answer = next
		}
	}
	if !answer.settled() {
		return batchAnswer{}, fmt.Errorf("the answer for batch %s names no status the integration contract defines", sent.batch)
	}
	return answer, nil
}

// batch reads GET /exports/{batch_id}.
func (p platform) batch(ctx context.Context, id string) (batchAnswer, error) {
	request, err := p.request(ctx, http.MethodGet, "/exports/"+id, nil)
	if err != nil {
		return batchAnswer{}, err
	}
	_, data, err := p.do(request, "the verdict request for batch "+id)
	if err != nil {
		return batchAnswer{}, err
	}
	return readBatchAnswer(data), nil
}

// print states the verdict and returns the exit code: 0 when the batch
// ingested, 1 when it failed. A failure code outside the contract's pattern
// is not printed, and the batch still failed.
func (a batchAnswer) print(sent sentBatch, origin string, stderr io.Writer) int {
	if a.Status == "failed" {
		code := "with no failure code"
		if a.Failure != nil && refusalCodePattern.MatchString(a.Failure.Code) {
			code = a.Failure.Code
		}
		fmt.Fprintf(stderr, "costroid: batch %s failed on ingest: %s. Costroid Platform stored none of its rows\n", sent.batch, code)
		return exitRejected
	}
	rows := sent.rows
	if a.Rows != nil {
		rows = *a.Rows
	}
	cli.Say(stderr, "costroid: batch %s ingested, %d rows\n", sent.batch, rows)
	if a.DroppedTagKeys != nil && *a.DroppedTagKeys > 0 {
		cli.Say(stderr, "costroid: Costroid Platform dropped %d Tags entries outside costroid/, and stored the rows without them\n", *a.DroppedTagKeys)
	}
	for _, pull := range sent.pulls {
		cli.Say(stderr, "costroid: pull request %s of %s: %s\n", pull.number, pull.repository, pull.link(origin))
	}
	return 0
}
