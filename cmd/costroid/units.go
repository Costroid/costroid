package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/units"
)

// contractV21 is the first version of the integration contract that takes the
// counts of a day.
var contractV21 = contract{Version: "0.21", TagSet: "tags/v0.9", FocusRow: "focus-row/v0.14"}

const (
	unitCountsScope = "unit_counts:write"
	// maxCountsFile holds 400 days of 200 names.
	maxCountsFile = 16 << 20
	// namesSaid is how many names a warning lists.
	namesSaid = 3
)

// metricPattern is the contract's ResourceId.
var metricPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// unitsGroup is what costroid units prints with no subcommand.
var unitsGroup = cli.Group{
	Command: "units",
	Summary: `units sends what a query counted, such as the orders of each product, to
Costroid Platform, which divides the bill by it.`,
	Subcommands: []cli.Row{
		{"send", "send the counts of a day, or of each day of a file"},
	},
	Example: []string{"costroid units send --metric 1f0c --counts orders.csv"},
}

var unitsHelp = cli.Page{
	Command: "units",
	Summary: unitsGroup.Summary,
	Usage: []string{
		"costroid units send --counts FILE [--metric ID] [--day DAY]",
		"                    [--names NAME[,NAME]] [--dry-run]",
	},
	Examples: []string{
		"costroid units send --metric 1f0c --counts orders.csv",
		"costroid units send --counts orders.csv --dry-run",
		"costroid units send --metric 1f0c --counts orders.csv \\",
		"    --names checkout,search,returns",
	},
	Flags: []cli.Row{
		{"--metric ID", "the unit metric the counts are of: the address of its page on Costroid Platform holds the id; needed unless --dry-run is given"},
		{"--counts FILE", "the file of counts, or - for standard input"},
		{"--day DAY", "the UTC day the counts are of, as 2027-01-04; yesterday unless given"},
		{"--names NAME", "the names that had none where a day leaves them out, comma-separated: each is sent as 0"},
		{"--dry-run", "print the counts as they would be sent, and send nothing"},
	},
	Sections: []cli.Section{
		{Heading: "The file", Body: []cli.Block{cli.Text(`Each line holds a name and a count, such as checkout,1840, as a query that
groups by the name writes them. Write the name as the bill writes it. A line
of three columns holds its own day first, so one file can hold a month. A
comma, a semicolon, a tab or a bar stands between the columns, and a first
line of headings is left out.`)}},
		{Heading: "A day is sent whole", Body: []cli.Block{cli.Text(`A day takes the place of what was sent for it before, so a wrong day is sent
again. A name it leaves out has no count that day, and a month that lacks a
day of a name has no unit cost of it. A query leaves out a name that had
none: list the names in --names. Only a day that has ended in UTC is sent.
The file is read whole before anything is sent.`)}},
		{Heading: "Where it runs", Body: []cli.Block{cli.Text(`Run it once a day beside the database, never in a job that a pull request
starts: the counts change what a unit cost says.`)}},
	},
	Environment: []cli.Block{cli.Rows{
		{platformVariable, "Costroid Platform's origin, such as https://app.costroid.com"},
		{platformTokenVariable, "an integration token that holds unit_counts:write"},
	}},
	Exits: []cli.Row{
		{"0", "every day was sent, or printed, or held these counts already"},
		{"1", "Costroid Platform refused the token or a day"},
		cli.UsageExit,
		{"125", "the file could not be read as counts, a variable is not set, or Costroid Platform did not answer"},
	},
	Docs: "unit-counts",
}.String()

type unitsFlags struct {
	// counts is the file, or a dash for standard input.
	counts string
	metric string
	// day is the day the counts are of, zero where nobody named one.
	day    time.Time
	names  []string
	dryRun bool
}

// unitsWorld is what a run reads and reaches.
type unitsWorld struct {
	getenv   func(string) string
	now      clock
	platform *http.Client
	pace     verdictPace
}

func unitsCommand(ctx context.Context, args []string, std stdio) int {
	return unitsThrough(ctx, args, unitsWorld{getenv: os.Getenv, now: time.Now, platform: jobClient(std.stderr), pace: ingestPace}, std)
}

func unitsThrough(ctx context.Context, args []string, world unitsWorld, std stdio) int {
	if len(args) == 0 {
		fmt.Fprint(std.stdout, unitsGroup)
		return exitUsage
	}
	var err error
	switch args[0] {
	case "send":
		err = unitsSend(ctx, args[1:], world, std)
	case "help", "-h", "-help", "--help":
		fmt.Fprint(std.stdout, unitsHelp)
		return 0
	default:
		err = unitsGroup.Unknown(args[0])
	}
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	var refused *countsRefused
	if errors.As(err, &refused) {
		fmt.Fprintf(std.stderr, "costroid: %v\n", err)
		return exitRejected
	}
	if err != nil {
		return cli.Fail(std.stderr, err)
	}
	return 0
}

func parseUnitsSend(args []string, stdout, stderr io.Writer) (unitsFlags, error) {
	set := flag.NewFlagSet("units send", flag.ContinueOnError)
	var flags unitsFlags
	var day, names string
	set.StringVar(&flags.counts, "counts", "", "the file of counts, or - for standard input")
	set.StringVar(&flags.metric, "metric", "", "the id of the unit metric")
	set.StringVar(&day, "day", "", "the UTC day the counts are of, yesterday unless given")
	set.StringVar(&names, "names", "", "the names that count 0 on a day that leaves them out")
	set.BoolVar(&flags.dryRun, "dry-run", false, "print the counts as they would be sent, and send nothing")
	if err := parseFlags(set, args, unitsHelp, stdout, stderr); err != nil {
		return unitsFlags{}, err
	}
	if set.NArg() != 0 {
		return unitsFlags{}, errors.New("units send takes no arguments: name the file with --counts")
	}
	if flags.counts == "" {
		return unitsFlags{}, errors.New("--counts is needed: the file of counts, or - for standard input")
	}
	if flags.metric == "" && !flags.dryRun {
		return unitsFlags{}, errors.New("--metric is needed: the id of the unit metric, which the address of its page holds. --dry-run needs none")
	}
	if flags.metric != "" && !metricPattern.MatchString(flags.metric) {
		return unitsFlags{}, errors.New("--metric is not the id of a unit metric: copy it from the address of the metric's page")
	}
	if day != "" {
		var err error
		if flags.day, err = time.Parse(time.DateOnly, day); err != nil {
			return unitsFlags{}, fmt.Errorf("--day %q is no day: write it as 2027-01-04", day)
		}
	}
	var err error
	if flags.names, err = units.Names(names); err != nil {
		return unitsFlags{}, fmt.Errorf("--names: %w", err)
	}
	return flags, nil
}

func unitsSend(ctx context.Context, args []string, world unitsWorld, std stdio) error {
	flags, err := parseUnitsSend(args, std.stdout, std.stderr)
	if err != nil {
		return cli.Mistaken("units", err)
	}
	// The file is read whole before a day of it is sent.
	file, err := flags.read(std.stdin, world.now())
	if err != nil {
		return err
	}
	flags.warn(file, std.stderr)
	if flags.dryRun {
		return printCounts(file, std)
	}
	target, err := jobPlatform(world.getenv, world.platform, contractV21, "COSTROID_PLATFORM_URL is not set: it names the Costroid Platform the counts are sent to, or print them with --dry-run")
	if err != nil {
		return err
	}
	run := unitsRun{metric: flags.metric, target: target, pace: world.pace, stderr: std.stderr}
	ends, err := run.token(ctx)
	if err != nil {
		return err
	}
	if err := run.days(ctx, file.Days); err != nil {
		return err
	}
	warnOfEnd(std.stderr, ends, world.now(), "the counts stop coming")
	return nil
}

// read reads the counts, and holds every day to one that has ended.
func (f unitsFlags) read(stdin io.Reader, now time.Time) (units.File, error) {
	name := f.counts
	if name == standardInput {
		name = standardInputName
	} else if info, err := os.Stat(name); err == nil && info.Size() > maxCountsFile {
		return units.File{}, fmt.Errorf("%s is larger than %d MiB", name, maxCountsFile>>20)
	}
	data, err := readNamed(f.counts, io.LimitReader(stdin, maxCountsFile+1))
	if err != nil {
		return units.File{}, err
	}
	if len(data) > maxCountsFile {
		return units.File{}, fmt.Errorf("%s is larger than %d MiB", name, maxCountsFile>>20)
	}
	today := now.UTC().Truncate(24 * time.Hour)
	day := f.day
	if day.IsZero() {
		day = today.AddDate(0, 0, -1)
	}
	file, err := units.Read(data, day, f.names)
	if err != nil {
		return units.File{}, fmt.Errorf("no count was sent from %s: %s", name, cli.OneLine(err.Error()))
	}
	if file.Dated && !f.day.IsZero() {
		return units.File{}, cli.Mistaken("units", fmt.Errorf("--day names a day, and each line of %s names its own: leave --day out", name))
	}
	if last := file.Days[len(file.Days)-1]; !last.Date.Before(today) {
		return units.File{}, fmt.Errorf("no count was sent from %s: %s has not ended in UTC, so leave out every day from %s on", name, last, today.Format(time.DateOnly))
	}
	return file, nil
}

// warn names what the counts leave out, because a month that lacks a day of a
// name has no unit cost of it.
func (f unitsFlags) warn(file units.File, stderr io.Writer) {
	if file.Headings != nil {
		cli.Say(stderr, "costroid: the first line is read as headings: %s\n", cli.OneLine(strings.Join(file.Headings, ", ")))
	}
	if len(f.names) != 0 {
		var others []string
		for _, day := range file.Days {
			for _, count := range day.Counts {
				if !slices.Contains(f.names, count.Name) && !slices.Contains(others, count.Name) {
					others = append(others, count.Name)
				}
			}
		}
		if len(others) != 0 {
			fmt.Fprintf(stderr, "costroid: warning: --names leaves out %s: add what it leaves out, or a day without a count of it has none and its month no unit cost\n", someNames(others))
		}
		return
	}
	gaps := file.Gaps()
	if len(gaps) == 0 {
		return
	}
	names := make([]string, len(gaps))
	for i, gap := range gaps {
		names[i] = gap.Name
	}
	fmt.Fprintf(stderr, "costroid: warning: from %s to %s some days have no count of %s, the first %s: a month that lacks a day has no unit cost. Pass the names in --names to send 0 for such a day\n",
		file.Days[0], file.Days[len(file.Days)-1], someNames(names), slices.MinFunc(gaps, func(a, b units.Gap) int { return strings.Compare(a.Days[0], b.Days[0]) }).Days[0])
}

// someNames lists the first names and counts the rest.
func someNames(names []string) string {
	said := make([]string, 0, namesSaid+1)
	for _, name := range names[:min(len(names), namesSaid)] {
		said = append(said, cli.OneLine(name))
	}
	if left := len(names) - len(said); left > 0 {
		said = append(said, fmt.Sprintf("%d more", left))
	}
	return joinNames(said)
}

// printCounts prints the days as lines that units send reads again.
func printCounts(file units.File, std stdio) error {
	out := csv.NewWriter(std.stdout)
	out.Write([]string{"day", "name", "count"})
	for _, day := range file.Days {
		for _, count := range day.Counts {
			out.Write([]string{day.String(), count.Name, count.Count})
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return err
	}
	cli.Say(std.stderr, "costroid: --dry-run printed %d %s and sent none\n", len(file.Days), plural("day", len(file.Days)))
	return nil
}

// countsRefused is a refusal of Costroid Platform that a run says in words of
// its own.
type countsRefused struct {
	say   string
	cause error
}

func (r *countsRefused) Error() string { return r.say }
func (r *countsRefused) Unwrap() error { return r.cause }

// unitsRun sends the days of one metric.
type unitsRun struct {
	metric string
	target platform
	pace   verdictPace
	stderr io.Writer
}

// The refusals of a day's counts that a run says in words of its own.
const (
	metricNotFound    = "UNIT_METRIC_NOT_FOUND"
	metricCountsWhole = "UNIT_METRIC_COUNTS_WHOLE"
	metricLimitValues = "UNIT_METRIC_LIMIT_COUNTED_VALUES"
)

// refused says in one sentence why Costroid Platform did not take a request.
// An error that is no refusal is a platform that could not be reached.
func (r unitsRun) refused(err error) error {
	var refused *refusal
	if !errors.As(err, &refused) || refused.status >= http.StatusInternalServerError {
		return err
	}
	why := refused.Error()
	switch {
	case refused.unauthorized():
		why = refused.ofToken(unitCountsScope)
	case refused.code == metricNotFound:
		why = "Costroid Platform holds no unit metric " + r.metric + ": copy the id from the address of the metric's page"
	case refused.code == metricCountsWhole:
		why = "the unit metric " + r.metric + " counts the whole organization, so it takes no count of one name: name one that counts by a dimension"
	case refused.code == metricLimitValues:
		why = fmt.Sprintf("Costroid Platform refused %s, because a unit metric counts at most %d names and all of an organization's together at most 1,000 (%s)", refused.what, units.MaxNames, refused.code)
	case refused.status == http.StatusNotFound:
		why = "Costroid Platform takes no counts at " + r.target.origin + ": it does not speak integration/v" + contractV21.Version + ", or its integration is not open"
	case refused.later():
		why = fmt.Sprintf("Costroid Platform took no more days, because a limit of the organization is reached (%s): send the same file again tomorrow", refused.code)
	}
	return &countsRefused{say: why, cause: refused}
}

// token asks about the token before a count is sent, and answers when it ends.
func (r unitsRun) token(ctx context.Context) (time.Time, error) {
	_, data, err := r.target.insist(ctx, r.pace, jobRequest{method: http.MethodGet, path: "/tokens/current", what: "the question about its token"})
	if err != nil {
		return time.Time{}, r.refused(err)
	}
	token, err := readJobToken(data)
	if err != nil {
		return time.Time{}, err
	}
	if !slices.Contains(token.Scopes, unitCountsScope) {
		return time.Time{}, &countsRefused{say: "the token in " + platformTokenVariable + " does not hold " + unitCountsScope + ", so it can send no count"}
	}
	return token.expires, nil
}

// days sends each day, oldest first, and stops at the first that is not taken:
// what stops one stops the rest.
func (r unitsRun) days(ctx context.Context, days []units.Day) error {
	for at, day := range days {
		if err := r.put(ctx, day); err != nil {
			if ctx.Err() == nil && len(days) > 1 {
				cli.Say(r.stderr, "costroid: %d of %d days were sent, and none from %s on\n", at, len(days), day)
			}
			return err
		}
	}
	return nil
}

func (r unitsRun) put(ctx context.Context, day units.Day) error {
	body, err := json.Marshal(struct {
		Counts []units.Count `json:"counts"`
	}{day.Counts})
	if err != nil {
		return err
	}
	_, data, err := r.target.insist(ctx, r.pace, jobRequest{
		method: http.MethodPut, path: "/unit-counts/" + r.metric + "/" + day.String(), what: "the counts of " + day.String(),
		headers: map[string]string{"Content-Type": "application/json"}, body: body,
	})
	if err != nil {
		return r.refused(err)
	}
	var answer struct {
		Changed *bool `json:"changed"`
	}
	if json.Unmarshal(data, &answer) != nil || answer.Changed == nil {
		return errors.New("the answer of Costroid Platform about " + day.String() + " does not say whether its counts changed")
	}
	held := fmt.Sprintf("%d %s", len(day.Counts), plural("name", len(day.Counts)))
	if day.Filled != 0 {
		held += fmt.Sprintf(", %d of them with 0 from --names", day.Filled)
	}
	if *answer.Changed {
		cli.Say(r.stderr, "costroid: %s: sent, %s\n", day, held)
	} else {
		cli.Say(r.stderr, "costroid: %s: nothing new, %s\n", day, held)
	}
	return nil
}
