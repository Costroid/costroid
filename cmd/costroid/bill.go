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
	billFolderMode  = 0o755
	// tokenEndsSoon is when a run starts to say that its token ends.
	tokenEndsSoon = 14 * 24 * time.Hour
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
	platformClient := &http.Client{
		Timeout:       platformTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return billThrough(ctx, args, billWorld{
		getenv: os.Getenv, client: asking(adminapi.NewClient(), std.stderr), waits: billWaits, now: time.Now,
		platform: asking(platformClient, std.stderr), pace: ingestPace,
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
	if err := parseFlags(set, args, billHelp, stdout, stderr); err != nil {
		return billFlags{}, err
	}
	if flags.provider == nil || set.NArg() != 0 {
		return billFlags{}, fmt.Errorf("bill needs a provider before its flags: %s", strings.Join(names, " or "))
	}
	if err := flags.account.Check(); err != nil {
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

func billThrough(ctx context.Context, args []string, world billWorld, std stdio) int {
	flags, err := parseBill(args, std.stdout, std.stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return cli.Fail(std.stderr, cli.Mistaken("bill", err))
	}
	run := &billRun{flags: flags, world: world, stderr: std.stderr}
	run.reader = &bill.Reader{
		Provider: flags.provider, Account: flags.account, Client: world.client, Waits: world.waits,
		// A secret pasted with its line end is the same key.
		Key: strings.TrimSpace(world.getenv(flags.provider.Variable)),
	}
	if flags.out != "" {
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
	stderr io.Writer

	// failure is the first thing that went wrong.
	failure error
	// took reports a file the platform had not held before.
	took bool
	// through is the last day the provider's figures reach.
	through time.Time
}

func (r *billRun) failed(err error) {
	fmt.Fprintf(r.stderr, "costroid: %v\n", err)
	if r.failure == nil {
		r.failure = err
	}
}

// keyMissing is the failure of a run that was given no key.
func (r *billRun) keyMissing() error {
	provider := r.flags.provider
	return &bill.Failure{Reason: bill.KeyMissing, Say: fmt.Sprintf("%s is not set, and %s answers its costs to an admin key alone", provider.Variable, provider.Title)}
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
		if err := use(read); err != nil {
			r.failed(err)
			return
		}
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

// exit is 1 where the provider or the platform refused, and 125 where one of
// them could not be asked.
func (r *billRun) exit() int {
	if r.failure == nil {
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
	address := r.world.getenv(platformVariable)
	origin, err := platformOrigin(address)
	switch {
	case address == "":
		return cli.Fail(r.stderr, errors.New("COSTROID_PLATFORM_URL is not set: it names the Costroid Platform the bill is sent to, or write the files to a folder with --out"))
	case err != nil:
		return cli.Fail(r.stderr, errors.New("COSTROID_PLATFORM_URL must be an https origin, such as https://app.costroid.com, or http on a loopback address"))
	}
	token := strings.TrimSpace(r.world.getenv(platformTokenVariable))
	if err := checkIntegrationToken(token); err != nil {
		return cli.Fail(r.stderr, err)
	}
	r.target = platform{client: r.world.platform, origin: origin, token: token}
	r.target.under(contractV20)
	// The token is asked about first: one that ended costs no question to the
	// provider, and it cannot say on the platform that it ended.
	ends, err := r.token(ctx)
	if err != nil {
		r.failed(err)
		return r.exit()
	}
	months, err := r.owed(ctx)
	if err != nil {
		r.failed(err)
		return r.exit()
	}
	r.each(ctx, months, func(read bill.Bill) error { return r.put(ctx, read) })
	if err := r.report(ctx); err != nil {
		r.failed(err)
	}
	if left := ends.Sub(r.world.now()); left < tokenEndsSoon {
		fmt.Fprintf(r.stderr, "costroid: warning: the token in %s ends on %s. Issue a new one before then, or the bill stops coming\n", platformTokenVariable, ends.UTC().Format(time.DateOnly))
	}
	return r.exit()
}

// answered sends a request, and sends it again on a lost connection, a server
// error or a file still being read, every pace.interval for at most
// pace.limit. Every request of a run can be sent twice.
func (r *billRun) answered(ctx context.Context, method, path, what string, headers map[string]string, body []byte) (int, []byte, error) {
	deadline := time.Now().Add(r.world.pace.limit)
	for {
		request, err := r.target.request(ctx, method, path, bytes.NewReader(body))
		if err != nil {
			return 0, nil, err
		}
		for name, value := range headers {
			request.Header.Set(name, value)
		}
		response, data, err := r.target.do(request, what)
		if err == nil {
			return response.StatusCode, data, nil
		}
		var refused *refusal
		again := !errors.As(err, &refused) || refused.status >= http.StatusInternalServerError || refused.code == billBusy
		if !again || ctx.Err() != nil || time.Now().Add(r.world.pace.interval).After(deadline) {
			return 0, nil, r.refused(err)
		}
		select {
		case <-ctx.Done():
			return 0, nil, ctx.Err()
		case <-time.After(r.world.pace.interval):
		}
	}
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
	case refused.status == http.StatusUnauthorized:
		why = "Costroid Platform refused the token in " + platformTokenVariable + ", because it ended, was revoked or was never issued: issue a new one there and put it in its place"
	case refused.status == http.StatusForbidden:
		why = "Costroid Platform refused the token in " + platformTokenVariable + ", because it does not hold bills:write"
	case refused.status == http.StatusNotFound:
		why = "Costroid Platform takes no bill at " + r.target.origin + ": it does not speak integration/v" + contractV20.Version + ", or its integration is not open"
	case refused.later():
		why = fmt.Sprintf("Costroid Platform took no more files, because a limit of the organization is reached (%s): the next run sends them", refused.code)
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
	var token struct {
		Scopes    []string  `json:"scopes"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if json.Unmarshal(data, &token) != nil || token.ExpiresAt.IsZero() {
		return time.Time{}, errors.New("the answer of Costroid Platform about the token does not say when it ends")
	}
	if !slices.Contains(token.Scopes, billsScope) {
		return time.Time{}, &bill.Failure{Reason: bill.Refused, Say: "the token in " + platformTokenVariable + " does not hold bills:write, so it can send no bill"}
	}
	return token.ExpiresAt, nil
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
