package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/adminapi"
	"github.com/Costroid/costroid/internal/bill"
	"github.com/Costroid/costroid/internal/cli"
)

// contractV20 is the first version of the integration contract that takes a
// provider's bill.
var contractV20 = contract{Version: "0.20", TagSet: "tags/v0.9", FocusRow: "focus-row/v0.14"}

const (
	billsScope       = "bills:write"
	billFocusVersion = "1.5"
	// billMonths are how many months the first run brings, the running one
	// among them. Every later run brings two.
	billMonths      = 12
	billMonthsAfter = 2
	billFileMode    = 0o644
	// maxTeamsFile holds a line for each of some hundred thousand people.
	maxTeamsFile   = 8 << 20
	billFolderMode = 0o755
	// peopleFileMode keeps the list of people to whoever wrote it.
	peopleFileMode = 0o600
)

// billWaits are how long a run waits before it asks a provider again.
var billWaits = []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute}

// billSourcePattern is the contract's BillSource.
var billSourcePattern = regexp.MustCompile(`^(?:anthropic|openai)(?:-[a-z0-9]+)*$`)

type billFlags struct {
	provider *bill.Provider
	// source is the name the platform keeps the bill under.
	source  string
	account bill.Account
	// out is the folder the files are written to in place of being sent.
	out string
	// teams is the file of who is in which team, or a dash for standard
	// input, and teamTag the tag that carries the team.
	teams, teamTag string
	// people is the file of teams to add whoever it does not name to. Such a
	// run brings no bill.
	people string
}

// billWorld is what a run reads and reaches: the environment, the provider's
// client, the clock, and the platform's client and pace.
type billWorld struct {
	getenv   func(string) string
	client   adminapi.Doer
	waits    []time.Duration
	now      clock
	platform *http.Client
	pace     verdictPace
}

func billCommand(ctx context.Context, args []string, std stdio) int {
	return billThrough(ctx, args, billWorld{
		getenv: os.Getenv, client: asking(adminapi.NewClient(), std.stderr), waits: billWaits, now: time.Now,
		platform: jobClient(std.stderr), pace: ingestPace,
	}, std)
}

func parseBill(args []string, stdout, stderr io.Writer) (billFlags, error) {
	names := slices.Sorted(maps.Keys(bill.Providers))
	var flags billFlags
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		if flags.provider = bill.Providers[args[0]]; flags.provider == nil {
			return billFlags{}, fmt.Errorf("%q is no provider whose bill can be read: name %s", args[0], strings.Join(names, " or "))
		}
		args = args[1:]
	}
	set := flag.NewFlagSet("bill", flag.ContinueOnError)
	set.StringVar(&flags.account.ID, "account-id", "", "the billing account's id, which every row names")
	set.StringVar(&flags.account.Name, "account-name", "", "the billing account's name, which every row names")
	set.StringVar(&flags.source, "source", "", "the name Costroid Platform keeps the bill under, when it is not the provider's")
	set.StringVar(&flags.out, "out", "", "a folder to write the files to, in place of sending them")
	set.StringVar(&flags.teams, "teams", "", "the file of who is in which team, or - for standard input")
	set.StringVar(&flags.teamTag, "team-tag", bill.DefaultTeamTag, "the tag that carries the team")
	set.StringVar(&flags.people, "list-people", "", "the file to add everyone to who has no line in it, in place of bringing a bill")
	if err := parseFlags(set, args, billHelp, stdout, stderr); err != nil {
		return billFlags{}, err
	}
	if flags.provider == nil || set.NArg() != 0 {
		return billFlags{}, fmt.Errorf("bill needs a provider before its flags: %s", strings.Join(names, " or "))
	}
	if listing, err := flags.checkPeople(set); listing || err != nil {
		return flags, err
	}
	if err := flags.account.Check(); err != nil {
		return billFlags{}, err
	}
	if err := flags.checkTeams(set); err != nil {
		return billFlags{}, err
	}
	if flags.source == "" {
		flags.source = flags.provider.Name
	}
	if word, _, _ := strings.Cut(flags.source, "-"); word != flags.provider.Name || len(flags.source) > 40 || !billSourcePattern.MatchString(flags.source) {
		return billFlags{}, fmt.Errorf("--source must be %s, or %s-<name> for a second organization, in lower case", flags.provider.Name, flags.provider.Name)
	}
	return flags, nil
}

// checkPeople reports whether the run lists people, and refuses the flags of a
// run that brings a bill beside it.
func (f billFlags) checkPeople(set *flag.FlagSet) (listing bool, err error) {
	other := ""
	set.Visit(func(one *flag.Flag) {
		switch one.Name {
		case "list-people":
			listing = true
		case "q", "quiet":
		default:
			other = one.Name
		}
	})
	switch {
	case !listing:
		return false, nil
	case !f.provider.NamesPeople:
		return true, fmt.Errorf("--list-people is for costroid bill anthropic: %s's costs name no person", f.provider.Title)
	case f.people == "" || f.people == standardInput:
		return true, errors.New("--list-people names the file that the list is kept in, such as teams.csv")
	case other != "":
		return true, fmt.Errorf("--list-people brings no bill, so it takes no --%s", other)
	}
	return true, nil
}

// checkTeams refuses teams where no answer names a person, and a tag that
// carries nothing.
func (f billFlags) checkTeams(set *flag.FlagSet) error {
	given := map[string]bool{}
	set.Visit(func(one *flag.Flag) { given[one.Name] = true })
	switch {
	case !given["teams"] && given["team-tag"]:
		return errors.New("--team-tag names the tag for the teams of --teams, which is not given")
	case !given["teams"]:
		return nil
	case !f.provider.NamesPeople:
		return fmt.Errorf("--teams is for costroid bill anthropic: %s's costs name no person", f.provider.Title)
	case f.teams == "":
		return errors.New("--teams names the file of who is in which team, or - for standard input, and it is empty")
	}
	return bill.CheckTeamTag(f.teamTag)
}

func billThrough(ctx context.Context, args []string, world billWorld, std stdio) int {
	flags, err := parseBill(args, std.stdout, std.stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return cli.Fail(std.stderr, cli.Mistaken("bill", err))
	}
	run := &billRun{flags: flags, world: world, stdin: std.stdin, stderr: std.stderr}
	run.reader = &bill.Reader{
		Provider: flags.provider, Account: flags.account, Client: world.client, Waits: world.waits,
		// A secret pasted with its line end is the same key.
		Key: strings.TrimSpace(world.getenv(flags.provider.Variable)),
	}
	switch {
	case flags.people != "":
		return run.list(ctx)
	case flags.out != "":
		return run.write(ctx)
	}
	return run.send(ctx)
}

// billRun is one run of the command.
type billRun struct {
	flags  billFlags
	world  billWorld
	reader *bill.Reader
	target platform
	stdin  io.Reader
	stderr io.Writer

	// failure is the first thing that went wrong.
	failure error
	// took reports a file the platform had not held before.
	took bool
	// through is the last day the provider's figures reach.
	through time.Time
	// saidIDs reports that the log says why workspaces are named by id.
	saidIDs bool
}

// failed names what went wrong. The first failure is the run's, but one that
// only has to wait gives way to one that somebody has to cure.
func (r *billRun) failed(err error) {
	line := "costroid: %v\n"
	if waits(err) {
		line = "costroid: warning: %v\n"
	}
	fmt.Fprintf(r.stderr, line, err)
	if r.failure == nil || waits(r.failure) && !waits(err) {
		r.failure = err
	}
}

// waits reports a bill that the organization's plan or one of its limits
// refused. Nothing in it is wrong, and the next run brings the same days.
func waits(err error) bool {
	var refused *refusal
	return errors.As(err, &refused) && refused.later()
}

// keyMissing is the failure of a run that was given no key.
func (r *billRun) keyMissing() error {
	provider := r.flags.provider
	return &bill.Failure{Reason: bill.KeyMissing, Say: fmt.Sprintf("%s is not set, and %s answers its costs to an admin key alone", provider.Variable, provider.Title)}
}

// readTeams reads who is in which team. A file that cannot be read ends the
// run: a bill without the teams would take the place of the one with them.
func (r *billRun) readTeams() error {
	path, name := r.flags.teams, r.flags.teams
	if path == "" {
		return nil
	}
	if path == standardInput {
		name = standardInputName
	}
	data, err := readNamed(path, io.LimitReader(r.stdin, maxTeamsFile+1))
	if err == nil && len(data) > maxTeamsFile {
		err = fmt.Errorf("it is larger than %d MiB", maxTeamsFile>>20)
	}
	if err == nil {
		r.reader.Teams, err = bill.ReadTeams(data, r.flags.teamTag)
	}
	if err != nil {
		return &bill.Failure{Reason: bill.Refused, Say: fmt.Sprintf("the teams in %s could not be read, so no bill is brought without them: %v", name, err)}
	}
	if ones := r.reader.Teams.OfOne(); ones > 0 {
		cli.Say(r.stderr, "costroid: %d %s in %s %s one person: whoever sees such a team's cost sees what one person cost\n", ones, plural("team", ones), name, has(ones))
	}
	return nil
}

// list adds everyone whom the provider's costs name to a file of teams, and
// says how many they are and not who. A line that stands is never written
// again, so every team in the file stays as somebody typed it.
func (r *billRun) list(ctx context.Context) int {
	path := r.flags.people
	if r.reader.Key == "" {
		r.failed(r.keyMissing())
		return r.exit()
	}
	list := bill.NewList()
	data, err := os.ReadFile(path)
	isNew := errors.Is(err, fs.ErrNotExist)
	if len(data) > 0 {
		list, err = bill.ReadList(data)
	}
	if err != nil && !isNew {
		r.failed(&bill.Failure{Reason: bill.Refused, Say: fmt.Sprintf("the list in %s could not be read, so nobody was added to it: %v", path, err)})
		return r.exit()
	}
	people := bill.People{}
	for _, month := range r.months(billMonths) {
		if err := r.reader.AddPeople(ctx, people, month, r.world.now()); err != nil {
			r.failed(err)
			return r.exit()
		}
	}
	lines, added, err := list.Missing(people)
	if err != nil {
		r.failed(err)
		return r.exit()
	}
	all, without := list.Count()
	if all == 0 {
		cli.Say(r.stderr, "costroid: %s names nobody who cost something, so %s is not written\n", r.flags.provider.Title, path)
		return 0
	}
	if added > 0 {
		if err := appendTo(path, "the list of people", string(lines), peopleFileMode); err != nil {
			return cli.Fail(r.stderr, err)
		}
	}
	cli.Say(r.stderr, "costroid: %s: %d added, %d in all, %d with no team\n", path, added, all, without)
	return 0
}

// months are the count months up to the running one that the provider still
// answers for, oldest first. Oldest first, a run that was cut short is known
// by the newest month, which it did not reach.
func (r *billRun) months(count int) []bill.Month {
	now := r.world.now()
	var months []bill.Month
	for back := count - 1; back >= 0; back-- {
		if month := bill.MonthOf(now).Before(back); r.flags.provider.Reaches(month, now) {
			months = append(months, month)
		}
	}
	return months
}

// each reads the months' bills and hands on each that holds a charge. A
// provider that refuses the key or does not answer ends the run. An answer
// that is no bill leaves out its own month.
func (r *billRun) each(ctx context.Context, months []bill.Month, use func(bill.Bill) error) {
	if r.reader.Key == "" {
		r.failed(r.keyMissing())
		return
	}
	if err := r.readTeams(); err != nil {
		r.failed(err)
		return
	}
	for _, month := range months {
		read, err := r.reader.Read(ctx, month, r.world.now())
		if err != nil {
			r.failed(err)
			var failure *bill.Failure
			if !errors.As(err, &failure) || failure.Reason != bill.AnswerNotRead {
				return
			}
			continue
		}
		if read.Through.After(r.through) {
			r.through = read.Through
		}
		if read.File == nil {
			cli.Say(r.stderr, "costroid: %s holds no cost\n", month)
			continue
		}
		if read.NamedByID && !r.saidIDs {
			r.saidIDs = true
			cli.Say(r.stderr, "costroid: the key in %s may not list the workspaces, so the bill names each by its id\n", r.flags.provider.Variable)
		}
		r.sayTags(read)
		if err := use(read); err != nil {
			r.failed(err)
			return
		}
	}
}

// sayTags says which rows carry no team, and names nobody.
func (r *billRun) sayTags(read bill.Bill) {
	if read.WithoutTeam > 0 {
		people := "people have"
		if read.WithoutTeam == 1 {
			people = "person has"
		}
		cli.Say(r.stderr, "costroid: %s: %d %s no team in the file, so that part of the bill names none\n", read.Month, read.WithoutTeam, people)
	}
	if read.Apart > 0 {
		cli.Say(r.stderr, "costroid: %s: %d %s no tag, because Anthropic's two answers do not agree on what was spent there\n", read.Month, read.Apart, plural("row", read.Apart)+" "+has(read.Apart))
	}
}

// billed names what a file holds.
func billed(read bill.Bill) string {
	return fmt.Sprintf("%s through %s, %d %s", read.Month, read.Through.Format(time.DateOnly), read.Rows, plural("row", read.Rows))
}

// write keeps the files in a folder and sends nothing.
func (r *billRun) write(ctx context.Context) int {
	if err := os.MkdirAll(r.flags.out, billFolderMode); err != nil {
		return cli.Fail(r.stderr, err)
	}
	r.each(ctx, r.months(billMonths), func(read bill.Bill) error {
		path := filepath.Join(r.flags.out, fmt.Sprintf("%s-%s-focus-%s.csv", r.flags.source, read.Month, billFocusVersion))
		if err := os.WriteFile(path, read.File, billFileMode); err != nil {
			return err
		}
		cli.Say(r.stderr, "costroid: wrote %s to %s\n", billed(read), path)
		return nil
	})
	return r.exit()
}

// exit is 1 where the provider or the platform refused, 125 where one of them
// could not be asked, and 0 where the bill only has to wait.
func (r *billRun) exit() int {
	if r.failure == nil || waits(r.failure) {
		return 0
	}
	var failure *bill.Failure
	if errors.As(r.failure, &failure) && failure.Reason != bill.KeyMissing && failure.Reason != bill.ProviderUnavailable {
		return exitRejected
	}
	return exitFailure
}

// send brings the bill to Costroid Platform, and says there how the run ended.
func (r *billRun) send(ctx context.Context) int {
	target, err := jobPlatform(r.world.getenv, r.world.platform, contractV20, "COSTROID_PLATFORM_URL is not set: it names the Costroid Platform the bill is sent to, or write the files to a folder with --out")
	if err != nil {
		return cli.Fail(r.stderr, err)
	}
	r.target = target
	// The token is asked about first: one that ended costs no question to the
	// provider, and it cannot say on the platform that it ended.
	ends, err := r.token(ctx)
	if err != nil {
		return r.stopped(ctx, err)
	}
	months, err := r.owed(ctx)
	if err != nil {
		return r.stopped(ctx, err)
	}
	r.each(ctx, months, func(read bill.Bill) error { return r.put(ctx, read) })
	if err := r.report(ctx); err != nil {
		r.failed(err)
	}
	warnOfEnd(r.stderr, ends, r.world.now(), "the bill stops coming")
	return r.exit()
}

// stopped ends a run that the platform refused before any bill was read. A
// refusal that only has to wait leaves the job green, so the platform is told
// of it: nobody else would be.
func (r *billRun) stopped(ctx context.Context, err error) int {
	r.failed(err)
	if waits(err) {
		if err := r.report(ctx); err != nil {
			r.failed(err)
		}
	}
	return r.exit()
}

// answered asks the platform until it answers, and says why it refused.
func (r *billRun) answered(ctx context.Context, method, path, what string, headers map[string]string, body []byte) (int, []byte, error) {
	status, data, err := r.target.insist(ctx, r.world.pace, jobRequest{method: method, path: path, what: what, headers: headers, body: body, busy: billBusy})
	if err != nil && ctx.Err() == nil {
		err = r.refused(err)
	}
	return status, data, err
}

// The refusals a run says in words of its own.
const (
	billBusy     = "BILL_BUSY"
	billNotFound = "BILL_NOT_FOUND"
	fileTooLarge = "FILE_TOO_LARGE"
)

// refused says in one sentence why Costroid Platform did not take a request.
// An error that is no refusal is a platform that could not be reached.
func (r *billRun) refused(err error) error {
	var refused *refusal
	if !errors.As(err, &refused) || refused.status >= http.StatusInternalServerError {
		return err
	}
	why := refused.Error()
	switch {
	case refused.unauthorized():
		why = refused.ofToken(billsScope)
	case refused.status == http.StatusNotFound:
		why = "Costroid Platform takes no bill at " + r.target.origin + ": it does not speak integration/v" + contractV20.Version + ", or its integration is not open"
	case refused.later():
		why = fmt.Sprintf("Costroid Platform took no more files, because a limit of the organization is reached (%s): the next run tries again", refused.code)
	case refused.code == fileTooLarge:
		why = fmt.Sprintf("Costroid Platform refused %s, because the file is larger than it takes (%s)", refused.what, refused.code)
	}
	return &bill.Failure{Reason: bill.Refused, Say: why, Cause: refused}
}

// token asks about the token itself, and answers when it ends.
func (r *billRun) token(ctx context.Context) (time.Time, error) {
	_, data, err := r.answered(ctx, http.MethodGet, "/tokens/current", "the question about its token", nil, nil)
	if err != nil {
		return time.Time{}, err
	}
	token, err := readJobToken(data)
	if err != nil {
		return time.Time{}, err
	}
	if !slices.Contains(token.Scopes, billsScope) {
		return time.Time{}, &bill.Failure{Reason: bill.Refused, Say: "the token in " + platformTokenVariable + " does not hold bills:write, so it can send no bill"}
	}
	return token.expires, nil
}

// owed are the months this run brings. A provider restates the month before
// for days, so a run brings two. One that finds neither at the platform is
// the first, or the first in a long time, and brings twelve.
func (r *billRun) owed(ctx context.Context) ([]bill.Month, error) {
	recent := r.months(billMonthsAfter)
	for _, month := range recent {
		_, err := r.held(ctx, month)
		var refused *refusal
		switch {
		case err == nil:
			return recent, nil
		case !errors.As(err, &refused) || refused.code != billNotFound:
			return nil, err
		}
	}
	cli.Say(r.stderr, "costroid: Costroid Platform holds no recent bill under %s, so this run brings up to %d months\n", r.flags.source, billMonths)
	return r.months(billMonths), nil
}

// heldBill is the platform's answer about one month's newest file.
type heldBill struct {
	Status  string `json:"status"`
	Because string `json:"waits_because"`
	Failure struct {
		Code string `json:"code"`
	} `json:"failure"`
}

func (b heldBill) pending() bool { return b.Status == "accepted" || b.Status == "ingesting" }

func readHeldBill(data []byte) (heldBill, error) {
	var held heldBill
	if json.Unmarshal(data, &held) != nil || held.Status == "" {
		return heldBill{}, errors.New("the answer of Costroid Platform about a bill names no status")
	}
	return held, nil
}

func (r *billRun) path(month bill.Month) string {
	return "/bills/" + r.flags.source + "/" + month.String()
}

func (r *billRun) held(ctx context.Context, month bill.Month) (heldBill, error) {
	_, data, err := r.answered(ctx, http.MethodGet, r.path(month), "the question about the bill of "+month.String(), nil, nil)
	if err != nil {
		return heldBill{}, err
	}
	return readHeldBill(data)
}

// put sends one month's file and waits until the platform has read it.
func (r *billRun) put(ctx context.Context, read bill.Bill) error {
	digest := sha256.Sum256(read.File)
	status, data, err := r.answered(ctx, http.MethodPut, r.path(read.Month), "the bill of "+read.Month.String(), map[string]string{
		"Content-Type":            "text/csv",
		"Costroid-Focus-Version":  billFocusVersion,
		"Costroid-Content-SHA256": hex.EncodeToString(digest[:]),
	}, read.File)
	var refused *refusal
	if errors.As(err, &refused) && refused.code == fileTooLarge {
		// The other months are smaller or larger files of their own.
		r.failed(err)
		return nil
	}
	if err != nil {
		return err
	}
	held, err := readHeldBill(data)
	if err != nil {
		return err
	}
	isNew := status == http.StatusAccepted
	r.took = r.took || isNew
	deadline := time.Now().Add(r.world.pace.limit)
	for held.pending() && time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(r.world.pace.interval):
		}
		if held, err = r.held(ctx, read.Month); err != nil {
			return err
		}
	}
	r.tell(read, held, isNew)
	return nil
}

// billQuestions are why a file waits, by the contract's names.
var billQuestions = map[string]string{
	"less_than_held":        "it holds fewer days or a smaller sum than the file that counts",
	"uploaded_by_a_person":  "it differs from the file a person uploaded for that month",
	"taken_out_by_a_person": "a person took an earlier file of that month out",
}

// tell says what became of a file.
func (r *billRun) tell(read bill.Bill, held heldBill, isNew bool) {
	what := billed(read)
	switch {
	case held.Status == "failed":
		code := held.Failure.Code
		if !refusalCodePattern.MatchString(code) {
			code = "no code"
		}
		r.failed(&bill.Failure{Reason: bill.Refused, Say: fmt.Sprintf("Costroid Platform could not read the bill of %s (%s)", read.Month, code)})
	case held.Status == "waiting":
		why := billQuestions[held.Because]
		if why == "" {
			why = "it asks a question"
		}
		fmt.Fprintf(r.stderr, "costroid: warning: %s: the file waits for an answer on Costroid Platform's Uploads page, because %s\n", what, why)
	case held.pending():
		cli.Say(r.stderr, "costroid: %s: sent, and Costroid Platform is still reading it\n", what)
	case held.Status == "not_counted":
		cli.Say(r.stderr, "costroid: %s: Costroid Platform holds this file and does not count it, because a person answered against it or took it out\n", what)
	case isNew:
		cli.Say(r.stderr, "costroid: %s: sent, and it counts\n", what)
	default:
		cli.Say(r.stderr, "costroid: %s: nothing new since the last run\n", what)
	}
}

// billRunDocument says how a run ended. No text of the provider travels in it.
type billRunDocument struct {
	EndedAt string  `json:"ended_at"`
	Outcome string  `json:"outcome"`
	Reason  *string `json:"reason"`
	Through *string `json:"through"`
}

// document is how this run ended, by the contract's words.
func (r *billRun) document() billRunDocument {
	document := billRunDocument{EndedAt: r.world.now().UTC().Format(time.RFC3339), Outcome: "nothing_new"}
	if r.failure != nil {
		// An error with no reason of its own is a platform that did not
		// answer as it should.
		reason := string(bill.Refused)
		var failure *bill.Failure
		if errors.As(r.failure, &failure) {
			reason = string(failure.Reason)
		}
		document.Outcome, document.Reason = "failed", &reason
		return document
	}
	if r.took {
		document.Outcome = "sent"
	}
	if !r.through.IsZero() {
		through := r.through.Format(time.DateOnly)
		document.Through = &through
	}
	return document
}

func (r *billRun) report(ctx context.Context) error {
	body, err := json.Marshal(r.document())
	if err != nil {
		return err
	}
	_, _, err = r.answered(ctx, http.MethodPut, "/bill-runs/"+r.flags.source, "how the run ended", map[string]string{"Content-Type": "application/json"}, body)
	return err
}
