package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/gateway"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm"
)

// gatewayGroup is what costroid gateway prints with no subcommand.
var gatewayGroup = cli.Group{
	Command: "gateway",
	Summary: "gateway gives one CI run its own key on a LiteLLM proxy.",
	Subcommands: []cli.Row{
		{"keygen", "draw a sealing key pair"},
		{"public-key", "print the sealing key's public half"},
		{"request", "draw the run's key and seal it"},
		{"mint", "register the run's key on the gateway"},
		{"close", "delete the run's key"},
	},
	Example: []string{"costroid gateway keygen --out sealing-key"},
}

var gatewayUsage = cli.Page{
	Command: "gateway",
	Summary: gatewayGroup.Summary,
	Usage: []string{
		"costroid gateway keygen --out FILE",
		"costroid gateway public-key",
		"costroid gateway request --out DIR",
		"costroid gateway mint --url URL --budget-usd N --lifetime-minutes N",
		"                      --max-request-tokens N [--max-parallel-requests N]",
		"                      [--repository-daily-cap-usd N]",
		"                      [--author-daily-cap-usd N] [--request FILE]",
		"                      [--for-triggering-run] [--send-for DURATION]",
		"costroid gateway close --url URL [--retry-after DURATION]",
		"                       [--for-triggering-run] [--send-for DURATION]",
	},
	Examples: []string{
		"costroid gateway keygen --out sealing-key",
		"costroid gateway public-key",
		"costroid gateway request --out gateway",
		"costroid gateway mint --url https://gateway.example --budget-usd 5 \\",
		"    --lifetime-minutes 30 --max-request-tokens 200000",
		"costroid gateway mint --for-triggering-run --url https://gateway.example \\",
		"    --budget-usd 5 --lifetime-minutes 30 --max-request-tokens 200000",
		"costroid gateway close --for-triggering-run --url https://gateway.example",
	},
	Flags: []cli.Row{
		{"--out FILE", "with keygen, the file the private half goes to; it must not exist"},
		{"--out DIR", "with request, the directory the key and the sealed request go to"},
		{"--url URL", "the gateway's URL"},
		{"--budget-usd N", "the run's budget in USD, the key's max_budget"},
		{"--lifetime-minutes N", "the key's lifetime: the agent job's timeout"},
		{"--max-request-tokens N", "the most tokens one request may hold, input and output together"},
		{"--max-parallel-requests N", "the requests the key may have in flight at once"},
		{"--repository-daily-cap-usd N", "the repository's budget per day, as a team's"},
		{"--author-daily-cap-usd N", "the author's budget per day, as a user's"},
		{"--request FILE", "a sealed request file, in place of this run's artifact"},
		{"--retry-after DURATION", "when no key is found, how long to wait for a mint that may still be running before deleting once more; the recipe runs close after mint, so it needs none"},
		{"--for-triggering-run", "mint or close the key of the run a workflow_run event follows, in place of this run's"},
		{"--send-for DURATION", "how long, from the first send, a statement a ledger or Costroid Platform answers later is sent again: 2m30s by default, at most 4m0s"},
	},
	Sections: []cli.Section{
		{Heading: "keygen and public-key", Body: []cli.Block{cli.Text(`keygen draws a sealing key pair at random. It writes the private half to FILE,
which must not exist, for this user alone, and prints the public half. Store
FILE's content as the secret COSTROID_GATEWAY_SEALING_KEY of the environment
the mint job names, store the public half as the repository variable
COSTROID_GATEWAY_PUBLIC_KEY, then delete FILE. Nothing about the pair comes
from the admin key.

public-key prints the public half of the sealing key in
COSTROID_GATEWAY_SEALING_KEY, to check the repository variable against it.`)}},
		{Heading: "request", Body: []cli.Block{cli.Text(`request runs in the agent's job. It draws the run's key and writes it to
DIR/key for this user alone. It writes DIR/costroid-gateway-request.json, the
key sealed to COSTROID_GATEWAY_PUBLIC_KEY for this repository, run and
attempt. It prints the key's id, never the key.`)}},
		{Heading: "mint", Body: []cli.Block{cli.Text(`mint runs in a job that holds COSTROID_GATEWAY_SEALING_KEY and
COSTROID_GATEWAY_ADMIN_KEY and never runs the agent. It opens the request, from
--request or from this run's artifact costroid-gateway-request-<attempt> with
GITHUB_TOKEN, and registers the key with the budget, an expiry, the
parallel-request limit, and the repository, pull request, head commit, run and
largest request in its metadata. It prints the key's id. When
COSTROID_INGEST_URL is set, it then attests the key to that ledger under the
job's OIDC token, for COSTROID_INGEST_AUDIENCE, which needs id-token: write.
Only an attested key lets the run's rows read exact. A ledger that takes an attestation only from a run of a protected default branch refuses mint's own run: mint then warns, and the key still holds the run to its budget.
--repository-daily-cap-usd puts the key in a team for the repository with that
budget per day, and --author-daily-cap-usd in a user for the pull request's
author with that budget per day. The pull request, its head commit and its
author come from the event file GITHUB_EVENT_PATH names. When mint cannot read
it, it warns and names the file: the key then names none of the three, and no
author's budget applies. When the event names no pull request's author and
--author-daily-cap-usd is given, mint warns that no author's budget applies.
When the gateway holds the request's key under the
run's alias with the budget and limits mint sets, mint registers nothing,
says so, and states the key again, so a mint whose statement failed can be
run again. mint refuses any other key the gateway holds, and a second key
under the run's alias.`)}},
		{Heading: "mint and close for the triggering run", Body: []cli.Block{cli.Text(`With --for-triggering-run, mint and close run in a workflow that workflow_run
starts, which runs the default branch's workflow file, so a pull request
cannot edit them. Only a key such a run attests, from a protected branch, lets
the rows read exact. The key is the one the run the event follows sealed: the
run, its attempt and its head commit come from the event file, never from
GITHUB_RUN_ID. mint refuses a run that pull_request did not start and a run
on a fork's head, reads the request from that run's artifact, and ends with no
key when the run ends without one. Once it has the request, it reads the run
through GITHUB_TOKEN and registers nothing for an attempt that has
completed, so a mint job run again after the run's close cannot register its
key anew. With GITHUB_TOKEN it also reads the pull request's author, and
policy.run_budget_usd from costroid.yml at the pull request's base, which then
sets the key's budget in place of --budget-usd. An event that names more than
one pull request names none: mint warns, and the key carries the repository's
cap alone. The attestation to the ledger names every pull request the event
lists, and a ledger that does not read them takes it without them, with a
warning. close runs once that run has completed, and attests the gateway's
count only once it has settled. A key the gateway holds under the run's alias
after it deleted one there was registered after the run's close: close
deletes it and attests no count for it. On a default branch that GitHub's
token states is not protected, the ledger refuses both attestations: mint and
close warn and go on, and the rows read windowed.

When COSTROID_PLATFORM_URL is set as well, mint and close state the key and
its count to Costroid Platform by integration/v0.7, beside any ledger, under
the integration token in COSTROID_PLATFORM_TOKEN and the installation in
COSTROID_PLATFORM_INSTALLATION_ID. The token needs identity:read and
credentials:write. Each statement goes under the job's own OIDC token, for an
audience that names the tenant, the key, the run the key is for and its
attempt. A platform that answers 404 NOT_FOUND does not offer the statement,
and a platform that refuses the run because its branch is not protected
gives the ledger's warning: mint and close warn and go on. Any other refusal
names its code and the contract's sentence, and the step exits 1, as a
ledger's refusal does; a platform or a ledger that could not be reached exits
125. 409 INSTALLATION_NOT_BOUND warns and goes on: the rows read windowed
there until costroid connect binds the installation. Without
--for-triggering-run, mint and close state nothing to Costroid Platform, and
warn when it is named.`)}},
		{Heading: "When a ledger or the platform answers later", Body: []cli.Block{cli.Text(`A statement that a ledger or Costroid Platform answers with a server error,
such as a 503 while it cannot read GitHub's signing keys, or that could not
reach it, is sent again under the same token: after the Retry-After it named,
or 2 s, whichever is longer, while the send would start within 150 s of the
first, or the --send-for given, at most 4 minutes. That is three sends under
a Retry-After of 60 s. The ledger and the platform are sent to in turns
within the one bound, so the two take no longer than one. A 4xx is never sent again. The first wait says why, and
every 10 s the command says on standard error what it still waits for.`)}},
		{Heading: "close", Body: []cli.Block{cli.Text(`close deletes the run's key by its alias, and prints deleted, or absent when no
key was left. Run it when the job ends, also on failure. When it finds no key,
mint may still be waiting for the request, so close waits --retry-after, no
time by default, and deletes once more. The recipe runs close after mint, so
it waits none. When COSTROID_INGEST_URL is set,
close first blocks the key, so nothing spends on it, then reads what the
gateway counted on it, waiting up to 60 seconds for the figure to settle,
and attests it to that ledger under the job's OIDC token, for
COSTROID_INGEST_AUDIENCE, which needs id-token: write, before it deletes the
key. When the gateway does not block the key, as when the admin key may not
call /key/block, close warns once, naming the route to add, and reads the
count, deletes the key and then sends the figure, as releases before the
block did. Only an attested count lets a budget on the run's rows pass.
A ledger that takes a count only from a run of a protected default branch refuses close's own run, and close warns. A figure that has
not settled by then is not attested, and close warns: the ledger keeps the
first figure it takes for a key. When the ledger or the platform could not
be reached, or still answered a server error when the bound passed, close
keeps the key blocked, prints kept, names the key, the run, the attempt and
the figure, and fails the step: the close job run again reads the same
figure from the key and states it. Nothing can spend on the kept key, and
the gateway holds it until a close deletes it. A refusal deletes the key.`)}},
		{Heading: "The gateway's URL", Body: []cli.Block{cli.Text("The gateway's URL must be https, except on localhost and 127.0.0.1.")}},
	},
	Environment: []cli.Block{cli.Rows{
		{sealingKeyVariable, "the private half of the sealing key, for public-key and mint"},
		{publicKeyVariable, "the public half, which request seals the key to"},
		{adminKeyVariable, "the gateway's admin key, for mint and close"},
		{gatewayURLVar, "the gateway's URL, when --url is not given"},
		{ingestURLVariable, "the ledger mint and close attest to"},
		{ingestAudienceVariable, "the audience of the OIDC token they attest under"},
		{platformVariable, "the Costroid Platform mint and close state the key to, with --for-triggering-run"},
		{platformTokenVariable, "its integration token"},
		{platformInstallationVariable, "the installation the statements come through, such as github-owner:7204411"},
		{"GITHUB_TOKEN", "the token mint reads this run's artifact with"},
		{"GITHUB_EVENT_PATH", "the event file mint reads the pull request from"},
		{"GITHUB_EVENT_NAME", "workflow_run, with --for-triggering-run"},
		{"GITHUB_*", "what GitHub Actions sets about the run"},
	}},
	Exits: []cli.Row{
		{"0", "done"},
		{"1", "a ledger or Costroid Platform refused a statement, and the line names its code"},
		cli.UsageExit,
		{"125", "not done, and the line on stderr says why"},
	},
	Docs: "gateway",
}.String()

const (
	adminKeyVariable   = "COSTROID_GATEWAY_ADMIN_KEY"
	sealingKeyVariable = "COSTROID_GATEWAY_SEALING_KEY"
	publicKeyVariable  = "COSTROID_GATEWAY_PUBLIC_KEY"
	gatewayURLVar      = "COSTROID_GATEWAY_URL"
	gatewayKeyFileVar  = "COSTROID_GATEWAY_KEY_FILE"
	// The ingest job's variables. mint attests to the same ledger.
	ingestURLVariable      = "COSTROID_INGEST_URL"
	ingestAudienceVariable = "COSTROID_INGEST_AUDIENCE"
	keyFileName            = "key"
	requestArtifact        = "costroid-gateway-request-"
	artifactWait           = 10 * time.Minute
	artifactEvery          = 5 * time.Second
	defaultParallel        = 1
	gatewayKeyWait         = 10 * time.Minute
	gatewayProbeEvery      = 2 * time.Second
	gatewayPoll            = 2 * time.Second
	// LiteLLM writes spend to its store every 10 to 15 seconds by default:
	// PROXY_BATCH_WRITE_AT, 10, in litellm/constants.py, plus a random 0 to 5
	// drawn at startup in initialize_scheduled_background_jobs in
	// litellm/proxy/proxy_server.py, at v1.108.1. The settle bound covers two
	// writes.
	gatewaySpendSettle = 30 * time.Second
	gatewaySpendStable = 12 * time.Second
	// Close states the figure to a ledger and Costroid Platform, which keep
	// the first figure they take for a key, so it waits longer than run,
	// which only compares. Each LiteLLM worker queues spend and writes its
	// queue on a schedule of its own, so after one worker's write moves the
	// figure another can write up to 15 seconds later: the figure must hold
	// longer than that. With use_redis_transaction_buffer set, a worker writes
	// its queue to Redis and the worker that holds the lock writes Redis to
	// the store, each on its own schedule, so a figure can reach the store up
	// to 30 seconds after the block and the store's own time
	// (_commit_spend_updates_to_db_with_redis in
	// litellm/proxy/db/db_spend_update_writer.py, v1.108.1). A figure that
	// has not moved counts as settled only after closeSpendSettle.
	closeSpendSettle = 60 * time.Second
	closeSpendStable = 20 * time.Second
)

func gatewayCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stdout, gatewayGroup)
		return exitUsage
	}
	var err error
	switch args[0] {
	case "keygen":
		err = gatewayKeygen(args[1:], stdout, stderr)
	case "public-key":
		err = gatewayPublicKey(args[1:], stdout, stderr)
	case "request":
		err = gatewayRequest(args[1:], stdout, stderr)
	case "mint":
		err = gatewayMint(ctx, args[1:], stdout, stderr)
	case "close":
		err = gatewayClose(ctx, args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, gatewayUsage)
		return 0
	default:
		err = gatewayGroup.Unknown(args[0])
	}
	switch {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case errors.Is(err, errStatementRefused):
		return exitRejected
	case refusedByLedger(err):
		cli.Explain(stderr, err)
		return exitRejected
	case err != nil:
		return cli.Fail(stderr, err)
	}
	return 0
}

func adminKey() (string, error) {
	key := os.Getenv(adminKeyVariable)
	if key == "" {
		return "", fmt.Errorf("%s is not set", adminKeyVariable)
	}
	return key, nil
}

// sealingKey reads the sealing key's private half. A job set up before keygen
// has none, and is told to run it.
func sealingKey() (string, error) {
	key := os.Getenv(sealingKeyVariable)
	if key == "" {
		return "", fmt.Errorf("%s is not set: run costroid gateway keygen, store the private half as that environment secret and the public half as the variable %s", sealingKeyVariable, publicKeyVariable)
	}
	return key, nil
}

func gatewayKeygen(args []string, stdout, stderr io.Writer) error {
	set := flag.NewFlagSet("gateway keygen", flag.ContinueOnError)
	out := set.String("out", "", "the file the private half goes to; it must not exist")
	if err := parseFlags(set, args, gatewayUsage, stdout, stderr); err != nil {
		return err
	}
	if err := cli.NoArgument(set); err != nil {
		return err
	}
	if *out == "" {
		return cli.Mistaken("gateway", errors.New("gateway keygen needs --out: the private half goes to a file, never to the terminal"))
	}
	private, public, err := gateway.NewSealingKey()
	if err != nil {
		return err
	}
	file, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("write the sealing key: %w", err)
	}
	if _, err := file.WriteString(private + "\n"); err != nil {
		file.Close()
		return fmt.Errorf("write the sealing key: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("write the sealing key: %w", err)
	}
	fmt.Fprintln(stdout, public)
	return nil
}

func gatewayPublicKey(args []string, stdout, stderr io.Writer) error {
	set := flag.NewFlagSet("gateway public-key", flag.ContinueOnError)
	if err := parseFlags(set, args, gatewayUsage, stdout, stderr); err != nil {
		return err
	}
	if err := cli.NoArgument(set); err != nil {
		return err
	}
	private, err := sealingKey()
	if err != nil {
		return err
	}
	public, err := gateway.PublicKey(strings.TrimSpace(private))
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, public)
	return nil
}

// writeNewKey writes the key to a directory that holds no key and no sealed
// request. A key written over another would no longer match a request
// already sealed with the first and uploaded, so a key or a request in the
// way refuses the write, and the line names the file.
func writeNewKey(dir, key string) error {
	for _, name := range []string{keyFileName, gateway.RequestFile} {
		path := filepath.Join(dir, name)
		if _, err := os.Lstat(path); err == nil {
			return fmt.Errorf("%s is there already, and gateway request writes a new key and its sealed request only where neither is: name another --out, or remove %s", path, path)
		}
	}
	file, err := os.OpenFile(filepath.Join(dir, keyFileName), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("write the key: %w", err)
	}
	if _, err := file.WriteString(key); err != nil {
		file.Close()
		return fmt.Errorf("write the key: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("write the key: %w", err)
	}
	return nil
}

func gatewayRequest(args []string, stdout, stderr io.Writer) error {
	set := flag.NewFlagSet("gateway request", flag.ContinueOnError)
	out := set.String("out", "", "the directory the key and the sealed request go to")
	if err := parseFlags(set, args, gatewayUsage, stdout, stderr); err != nil {
		return err
	}
	if err := cli.NoArgument(set); err != nil {
		return err
	}
	public := os.Getenv(publicKeyVariable)
	if *out == "" || public == "" {
		needs := fmt.Errorf("gateway request needs --out and %s, the public half costroid gateway keygen printed", publicKeyVariable)
		if *out == "" {
			return cli.Mistaken("gateway", needs)
		}
		return needs
	}
	binding, err := gateway.ReadBinding(os.Getenv)
	if err != nil {
		return err
	}
	request, key, err := gateway.NewRequest(strings.TrimSpace(public), binding)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", *out, err)
	}
	if err := writeNewKey(*out, key); err != nil {
		return err
	}
	data, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("encode the request: %w", err)
	}
	if err := os.WriteFile(filepath.Join(*out, gateway.RequestFile), append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write the request: %w", err)
	}
	fmt.Fprintln(stdout, request.KeyID)
	return nil
}

type mintFlags struct {
	url, request  string
	budget        decimal.Decimal
	lifetime      time.Duration
	parallel      int
	requestTokens int64
	caps          gateway.DailyCaps
	triggering    bool
	sendFor       time.Duration
}

func parseMint(args []string, stdout, stderr io.Writer) (mintFlags, error) {
	set := flag.NewFlagSet("gateway mint", flag.ContinueOnError)
	address := set.String("url", os.Getenv(gatewayURLVar), "the gateway's URL")
	budget := set.String("budget-usd", "", "the run's budget in USD, the key's max_budget")
	minutes := set.Int("lifetime-minutes", 0, "the key's lifetime: the agent job's timeout")
	parallel := set.Int("max-parallel-requests", defaultParallel, "the requests the key may have in flight at once")
	tokens := set.Int64("max-request-tokens", 0, "the most tokens one request may hold, input and output together")
	repository := set.String("repository-daily-cap-usd", "", "the repository's budget per day, as a team's")
	author := set.String("author-daily-cap-usd", "", "the author's budget per day, as a user's")
	request := set.String("request", "", "a sealed request file, in place of this run's artifact")
	triggering := set.Bool("for-triggering-run", false, "mint the key of the run a workflow_run event follows")
	sendFor := set.Duration("send-for", statementPace.limit, "how long a statement a ledger or Costroid Platform answers later is sent again")
	if err := parseFlags(set, args, gatewayUsage, stdout, stderr); err != nil {
		return mintFlags{}, err
	}
	if err := checkSendFor(*sendFor); err != nil {
		return mintFlags{}, err
	}
	if err := cli.NoArgument(set); err != nil {
		return mintFlags{}, err
	}
	if *address == "" || *budget == "" || *minutes <= 0 || *tokens <= 0 {
		return mintFlags{}, cli.Mistaken("gateway", errors.New("gateway mint needs --url, --budget-usd, --lifetime-minutes and --max-request-tokens"))
	}
	if err := gateway.CheckURL(*address); err != nil {
		return mintFlags{}, err
	}
	amount, err := decimal.Parse(*budget)
	if err != nil {
		return mintFlags{}, cli.Mistaken("gateway", fmt.Errorf("--budget-usd: %w", err))
	}
	if amount.Sign() <= 0 {
		return mintFlags{}, cli.Mistaken("gateway", errors.New("--budget-usd must be a decimal above 0"))
	}
	if *parallel < 1 {
		return mintFlags{}, cli.Mistaken("gateway", errors.New("--max-parallel-requests must be at least 1"))
	}
	flags := mintFlags{
		url: *address, request: *request, budget: amount,
		lifetime: time.Duration(*minutes) * time.Minute, parallel: *parallel, requestTokens: *tokens, triggering: *triggering, sendFor: *sendFor,
	}
	if flags.caps.Repository, err = dailyCap("repository-daily-cap-usd", *repository); err != nil {
		return mintFlags{}, cli.Mistaken("gateway", err)
	}
	if flags.caps.Author, err = dailyCap("author-daily-cap-usd", *author); err != nil {
		return mintFlags{}, cli.Mistaken("gateway", err)
	}
	return flags, nil
}

// dailyCap reads one cap. Empty sets none.
func dailyCap(name, text string) (*decimal.Decimal, error) {
	if text == "" {
		return nil, nil
	}
	amount, err := decimal.Parse(text)
	if err != nil || amount.Sign() <= 0 {
		return nil, fmt.Errorf("--%s must be a decimal above 0", name)
	}
	return &amount, nil
}

func gatewayMint(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags, err := parseMint(args, stdout, stderr)
	if err != nil {
		return err
	}
	admin, err := adminKey()
	if err != nil {
		return err
	}
	sealing, err := sealingKey()
	if err != nil {
		return err
	}
	github := asking(&http.Client{Timeout: 30 * time.Second}, stderr)
	target, err := readMintTarget(ctx, flags, github, stderr)
	if errors.Is(err, gateway.ErrNoRequest) {
		cli.Say(stderr, "run %s ended with no sealed request, so no key is minted\n", target.run.Run)
		return nil
	}
	if err != nil {
		return err
	}
	if flags.triggering {
		if err := refuseCompleted(ctx, target.run, github); err != nil {
			return err
		}
	}
	mint := gateway.Mint{
		Client: gateway.NewClient(flags.url), AdminKey: admin, SealingKey: strings.TrimSpace(sealing), Run: target.run, Request: target.request,
		Budget: target.budget, Lifetime: flags.lifetime, MaxParallel: flags.parallel, MaxRequestTokens: flags.requestTokens,
		PullRequest: target.pullRequest, Head: target.head, Author: target.author, Caps: flags.caps,
	}
	registered, err := mint.Register(ctx)
	if err != nil {
		return err
	}
	id := registered.KeyID
	fmt.Fprintln(stdout, id)
	if registered.Held {
		cli.Say(stderr, "the gateway holds this run's key already, as this mint registers it, so mint registers nothing and states the key again\n")
	}
	client := asking(statingClient(), stderr)
	attestation := gateway.AttestationFor(id, target.run, target.head)
	attestation.PullRequests = target.pullRequests
	return stateKey(ctx, client, attestation, target.run, flags.triggering, flags.sendFor, stderr)
}

// mintTarget is the run a key is minted for, its sealed request, and what the
// key's budget and metadata read from it. pullRequests is every pull request
// a workflow_run event lists for the run, which the attestation names.
type mintTarget struct {
	run                       gateway.Binding
	request                   gateway.Request
	head, pullRequest, author string
	pullRequests              []string
	budget                    decimal.Decimal
}

// readMintTarget reads the run a key is for: this run, or with
// --for-triggering-run the run a workflow_run event follows. github is the
// client GitHub's API is read through.
func readMintTarget(ctx context.Context, flags mintFlags, github *http.Client, stderr io.Writer) (mintTarget, error) {
	if flags.triggering {
		return readTriggeringTarget(ctx, flags, github, stderr)
	}
	binding, err := gateway.ReadBinding(os.Getenv)
	if err != nil {
		return mintTarget{}, err
	}
	request, err := readMintRequest(ctx, flags.request, binding, github)
	if err != nil {
		return mintTarget{run: binding}, err
	}
	ci, author := mintEvent(os.Getenv, flags.caps.Author != nil, stderr)
	return mintTarget{run: binding, request: request, head: ci.Head, pullRequest: ci.PullRequest, author: author, budget: flags.budget}, nil
}

// readTriggeringTarget reads the run a workflow_run event follows. The run,
// its attempt and its head come from the event; the request from that run's
// artifact. With one pull request and GITHUB_TOKEN, the author is the pull
// request's, and the budget is policy.run_budget_usd at its base when
// costroid.yml sets one there. Anything it cannot read leaves the author
// out, or the budget at --budget-usd, with a warning.
func readTriggeringTarget(ctx context.Context, flags mintFlags, github *http.Client, stderr io.Writer) (mintTarget, error) {
	run, err := gateway.ReadTriggeringRun(os.Getenv)
	if err != nil {
		return mintTarget{}, err
	}
	target := mintTarget{run: run.Binding, head: run.Head, pullRequest: run.PullRequest, pullRequests: run.PullRequests, budget: flags.budget}
	target.request, err = readMintRequest(ctx, flags.request, run.Binding, github)
	if err != nil {
		return target, err
	}
	if run.PullRequest == "" {
		fmt.Fprintf(stderr, "costroid: warning: the event names %d pull requests, so the key names none, no author's budget applies, and the key's budget is --budget-usd\n", len(run.PullRequests))
		return target, nil
	}
	host, err := triggeringHost()
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v, so no author's budget applies and the key's budget is --budget-usd\n", err)
		return target, nil
	}
	number, _ := strconv.Atoi(run.PullRequest)
	if pull, err := host.PullRequest(ctx, number); err != nil {
		fmt.Fprintf(stderr, "costroid: warning: pull request %s could not be read, so no author's budget applies: %v\n", run.PullRequest, err)
	} else {
		target.author = pull.Author
	}
	target.budget = baseBudget(ctx, host, run.Base, flags.budget, stderr)
	return target, nil
}

// triggeringHost reads the repository through GITHUB_TOKEN, outside any
// service's egress allowlist, so its client is a plain one.
func triggeringHost() (*scm.GitHub, error) {
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		return nil, errors.New("GITHUB_TOKEN is not set")
	}
	return scm.NewGitHub(scm.GitHubOptions{
		API:        os.Getenv("GITHUB_API_URL"),
		Repository: os.Getenv("GITHUB_REPOSITORY"),
		Tokens:     scm.StaticToken(token),
		Client:     &http.Client{Timeout: 30 * time.Second},
	})
}

// runBudgetKey is the policy key whose amount a run is held to.
const runBudgetKey = "run_budget_usd"

// baseBudget is policy.run_budget_usd in costroid.yml at the pull request's
// base, the file a pull request cannot change, or fallback when the base sets
// none or cannot be read.
func baseBudget(ctx context.Context, host *scm.GitHub, base string, fallback decimal.Decimal, stderr io.Writer) decimal.Decimal {
	config := policy.ReadConfig(ctx, host, policy.Commits{Base: base, PullRequest: true})
	if config.Unread != nil {
		fmt.Fprintf(stderr, "costroid: warning: the key's budget is --budget-usd, because costroid.yml at the base could not be read: %v\n", config.Unread)
		return fallback
	}
	if !config.Found {
		return fallback
	}
	settings, err := policy.ParseSettings(config.Data)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: the key's budget is --budget-usd, because costroid.yml at the base does not parse: %v\n", err)
		return fallback
	}
	if budget, set := settings.Amounts[runBudgetKey]; set {
		return budget
	}
	return fallback
}

// unprotectedKey and unprotectedCount say what a ledger's refusal of a job
// that is not a protected run's means, and what to do, for a job of the
// agent's own workflow. unprotectedBranchKey and unprotectedBranchCount say
// it for a run of the gateway recipe on a default branch that GitHub's token
// states is not protected, as on a private repository on GitHub Free. The key
// is registered, holds the run to its budget and is deleted either way.
const (
	unprotectedKey         = "costroid: warning: the ledger takes an attestation only from a run of a protected default branch, so this run's rows read windowed: mint and close the run's key with recipes/github-gateway.yml, as https://docs.costroid.com/gateway shows\n"
	unprotectedCount       = "costroid: warning: the ledger takes a gateway count only from a run of a protected default branch, so no budget on this run's rows passes on it: mint and close the run's key with recipes/github-gateway.yml, as https://docs.costroid.com/gateway shows\n"
	unprotectedBranchKey   = "costroid: warning: this run is on the default branch and GitHub's token says the branch is not protected, so the rows of the run it serves read windowed: protect the default branch, which a private repository can on GitHub Pro or Team and not on GitHub Free, as https://docs.costroid.com/gateway says\n"
	unprotectedBranchCount = "costroid: warning: this run is on the default branch and GitHub's token says the branch is not protected, so no budget on the rows of the run it serves passes on the gateway's count: protect the default branch, which a private repository can on GitHub Pro or Team and not on GitHub Free, as https://docs.costroid.com/gateway says\n"
)

// warnUnprotected prints the warning for a ledger's refusal of a run no
// protected branch holds, the one for a run of the gateway recipe or the one
// for a job of the agent's own workflow.
func warnUnprotected(stderr io.Writer, triggering bool, branch, own string) {
	if triggering {
		fmt.Fprint(stderr, branch)
		return
	}
	fmt.Fprint(stderr, own)
}

// stateKey tells the ledger and Costroid Platform, each when one is named,
// that the key was minted for the run, through client, and sends each again
// by sendEach's rule. A failure fails the step, and the key stays registered
// for the agent: a refusal exits 1, and a destination that could not be
// reached 125. A ledger that takes only a protected run's word refuses a job
// of the agent's own workflow, and a run of a default branch no rule
// protects: that refusal alone warns and goes on, so the run completes at
// the windowed grade, the true reading.
func stateKey(ctx context.Context, client *http.Client, attestation gateway.Attestation, run gateway.Binding, triggering bool, bound time.Duration, stderr io.Writer) error {
	ledger, ledgerErr := ledgerAttestationFor(ctx, client, attestation)
	stating, platformErr := platformFor(triggering, client, keyWrite, stderr)
	var platform *platformStatement
	if stating != nil {
		platform = stating.keyStatement(attestation.KeyID, run, attestation.HeadSHA)
	}
	sendEach(ctx, bound, keyWrite.what, stderr, ledger.statement(), platform.statement())
	warned := false
	if ledger != nil {
		warned, ledgerErr = ledger.attested(triggering, stderr)
	}
	if platform != nil {
		stating.warned = warned
		platformErr = platform.finish()
	}
	return both(stderr, ledgerErr, platformErr)
}

// olderLedger warns of a ledger that took the attestation only without the
// pull requests it names.
const olderLedger = "costroid: warning: the ledger took the attestation only without the pull requests it names, so it is a costroid serve from before it kept them, and a budget in its verdict can pass while a run's rows are missing: upgrade costroid serve, as https://docs.costroid.com/serve says\n"

// ledgerWrite is a statement on its way to the ledger COSTROID_INGEST_URL
// names, under the job's OIDC token for COSTROID_INGEST_AUDIENCE.
type ledgerWrite struct {
	client        *http.Client
	target, token string
	sending       statement
}

// ledgerFor reads the ledger COSTROID_INGEST_URL names, at the URL where
// reads from it, and asks GitHub for the job's token. It answers nil when no
// ledger is named.
func ledgerFor(ctx context.Context, client *http.Client, where func(ingest string) (string, error)) (*ledgerWrite, error) {
	ingest := os.Getenv(ingestURLVariable)
	if ingest == "" {
		return nil, nil
	}
	target, err := where(ingest)
	if err != nil {
		return nil, err
	}
	token, err := gateway.ActionsToken(ctx, client, os.Getenv, os.Getenv(ingestAudienceVariable))
	if err != nil {
		return nil, err
	}
	return &ledgerWrite{client: client, target: target, token: token, sending: statement{to: "the ledger"}}, nil
}

// ledgerAttestation is mint's attestation on its way to the ledger.
type ledgerAttestation struct {
	*ledgerWrite
	body gateway.Attestation
	// older says the ledger refused the pull requests the body named, so the
	// body goes without them.
	older bool
}

// ledgerAttestationFor is the attestation on its way to the ledger, or nil when no
// ledger is named.
func ledgerAttestationFor(ctx context.Context, client *http.Client, attestation gateway.Attestation) (*ledgerAttestation, error) {
	write, err := ledgerFor(ctx, client, gateway.CredentialsURL)
	if write == nil {
		return nil, err
	}
	key := &ledgerAttestation{ledgerWrite: write, body: attestation}
	key.sending.send = key.send
	return key, nil
}

// statement is the attestation as sendEach sends it, or nil.
func (k *ledgerAttestation) statement() *statement {
	if k == nil {
		return nil
	}
	return &k.sending
}

// send sends the attestation once. A ledger from before attestations named
// pull requests refuses the field as it refuses any body it cannot read, 400
// BODY_MALFORMED, and says nothing more. So an attestation that names pull
// requests and is refused so is sent again at once without them, as is every
// later send, and the ledger's taking that body shows the field alone was
// refused. A refusal of the second body is the answer.
func (k *ledgerAttestation) send(ctx context.Context) error {
	err := gateway.Attest(ctx, k.client, k.target, k.token, k.body)
	if len(k.body.PullRequests) == 0 || !gateway.Malformed(err) {
		return err
	}
	k.body.PullRequests, k.older = nil, true
	return gateway.Attest(ctx, k.client, k.target, k.token, k.body)
}

// attested prints what came of the attestation and answers the error the step
// ends on, and whether it warned of a run no protected branch holds.
func (k *ledgerAttestation) attested(triggering bool, stderr io.Writer) (bool, error) {
	err := k.sending.err
	switch {
	case gateway.Unprotected(err):
		warnUnprotected(stderr, triggering, unprotectedBranchKey, unprotectedKey)
		return true, nil
	case err != nil:
		return false, ledgerFailure(fmt.Errorf("the key is registered and not attested, so the run's rows cannot read exact: %w", err))
	}
	if k.older {
		fmt.Fprint(stderr, olderLedger)
	}
	cli.Say(stderr, "attested to the ledger\n")
	return false, nil
}

// ledgerCount is close's count on its way to the ledger.
type ledgerCount struct {
	*ledgerWrite
	body gateway.SpendAttestation
}

// ledgerCountFor is the count on its way to the ledger, or nil when no ledger
// is named.
func ledgerCountFor(ctx context.Context, client *http.Client, count gateway.Count, run gateway.Binding) (*ledgerCount, error) {
	write, err := ledgerFor(ctx, client, func(ingest string) (string, error) { return gateway.SpendURL(ingest, count.KeyID) })
	if write == nil {
		return nil, err
	}
	spend := &ledgerCount{ledgerWrite: write, body: gateway.SpendFor(count, run)}
	spend.sending.send = func(ctx context.Context) error {
		return gateway.AttestSpend(ctx, spend.client, spend.target, spend.token, spend.body)
	}
	return spend, nil
}

// statement is the count as sendEach sends it, or nil.
func (s *ledgerCount) statement() *statement {
	if s == nil {
		return nil
	}
	return &s.sending
}

// attested prints what came of the count and answers the error the step ends
// on, and whether it warned of a run no protected branch holds, as a key's
// attestation does.
func (s *ledgerCount) attested(triggering bool, stderr io.Writer) (bool, error) {
	err := s.sending.err
	switch {
	case gateway.Unprotected(err):
		warnUnprotected(stderr, triggering, unprotectedBranchCount, unprotectedCount)
		return true, nil
	case err != nil:
		return false, ledgerFailure(fmt.Errorf("the gateway's count is not attested, so no budget on the run's rows can pass on it: %w", err))
	}
	cli.Say(stderr, "attested the gateway's count of USD %s to the ledger\n", s.body.Spend)
	return false, nil
}

// handForm is the count as the ledger takes it: the method, the path and the
// body, which a person can read and a closing run's token alone can send.
func (s *ledgerCount) handForm() string {
	body, _ := json.Marshal(s.body)
	path := s.target
	if parsed, err := url.Parse(s.target); err == nil {
		path = parsed.Path
	}
	return fmt.Sprintf("POST %s %s", path, body)
}

// ledgerRefusal is a statement the ledger took and refused. The step names
// it and exits 1, as for Costroid Platform's refusal.
type ledgerRefusal struct{ error }

func (r ledgerRefusal) Unwrap() error { return r.error }

// ledgerFailure marks err a ledgerRefusal when the ledger answered it, and
// leaves it as it is when the ledger could not be reached.
func ledgerFailure(err error) error {
	var refused *gateway.Refusal
	if errors.As(err, &refused) {
		return ledgerRefusal{err}
	}
	return err
}

func readMintRequest(ctx context.Context, path string, binding gateway.Binding, github *http.Client) (gateway.Request, error) {
	if path != "" {
		file, err := os.Open(path)
		if err != nil {
			return gateway.Request{}, err
		}
		defer file.Close()
		return gateway.ReadRequest(file)
	}
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		return gateway.Request{}, errors.New("gateway mint reads this run's artifact with GITHUB_TOKEN, and it is not set; or pass --request")
	}
	waitCtx, cancel := context.WithTimeout(ctx, artifactWait)
	defer cancel()
	return runArtifacts(binding, token, github).Wait(waitCtx, requestArtifact+binding.Attempt)
}

// runArtifacts reads the artifacts and the status of the run and attempt
// given, through GitHub's API under token.
func runArtifacts(binding gateway.Binding, token string, github *http.Client) gateway.Artifacts {
	return gateway.Artifacts{
		API:        cmp.Or(os.Getenv("GITHUB_API_URL"), "https://api.github.com"),
		Repository: os.Getenv("GITHUB_REPOSITORY"),
		Run:        binding.Run,
		Attempt:    binding.Attempt,
		Token:      token,
		HTTP:       github,
		Every:      artifactEvery,
	}
}

// refuseCompleted refuses to mint a key for a run whose attempt has
// completed, as GitHub states it when mint has its request and before it asks
// the gateway anything. No job of that attempt can use a key now, and its
// close may have deleted the key already: a key registered again would count
// from 0, and a close run again would state that figure as the run's spend.
// The status is read through GITHUB_TOKEN, which the minting job holds, and a
// run it cannot read is refused too.
func refuseCompleted(ctx context.Context, run gateway.Binding, github *http.Client) error {
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		return fmt.Errorf("gateway: mint reads whether run %s, attempt %s, has completed through GITHUB_TOKEN, and it is not set", run.Run, run.Attempt)
	}
	completed, err := gateway.AttemptCompleted(ctx, runArtifacts(run, token, github))
	if err != nil {
		return err
	}
	if completed {
		return fmt.Errorf("gateway: run %s, attempt %s, has completed, so mint registers no key for it: a key registered after the run's close would count none of its spend", run.Run, run.Attempt)
	}
	return nil
}

// mintEvent reads the pull request, its head and its author from the run's
// event file. A file that cannot be read leaves all three out of the key and
// lets no author's budget apply, so mint warns, naming the file, and goes on:
// the key still holds the run to its own budget. capped says the command gave
// --author-daily-cap-usd: an event that names no author, a push's for one,
// leaves that cap unset, so mint warns of that too.
func mintEvent(getenv func(string) string, capped bool, stderr io.Writer) (cicontext.Context, string) {
	path := getenv("GITHUB_EVENT_PATH")
	ci, err := cicontext.Read(getenv)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: the event file %q could not be read, so the key names no pull request, head commit or author, and no author's budget applies: %v\n", path, err)
		return ci, ""
	}
	author := eventAuthor(path)
	if author == "" && capped {
		fmt.Fprintf(stderr, "costroid: warning: the event file %q names no pull request's author, so no author's budget applies\n", path)
	}
	return ci, author
}

// eventAuthor reads the pull request's author from the event file, or nothing.
func eventAuthor(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var event struct {
		PullRequest struct {
			User struct {
				Login string `json:"login"`
			} `json:"user"`
		} `json:"pull_request"`
	}
	if json.Unmarshal(data, &event) != nil {
		return ""
	}
	return event.PullRequest.User.Login
}

func gatewayClose(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	set := flag.NewFlagSet("gateway close", flag.ContinueOnError)
	address := set.String("url", os.Getenv(gatewayURLVar), "the gateway's URL")
	retry := set.Duration("retry-after", 0, "when no key is found, how long to wait for a mint that may still be running before deleting once more; the recipe runs close after mint, so it needs none")
	triggering := set.Bool("for-triggering-run", false, "close the key of the run a workflow_run event follows")
	sendFor := set.Duration("send-for", statementPace.limit, "how long a statement a ledger or Costroid Platform answers later is sent again")
	if err := parseFlags(set, args, gatewayUsage, stdout, stderr); err != nil {
		return err
	}
	if err := checkSendFor(*sendFor); err != nil {
		return err
	}
	if err := cli.NoArgument(set); err != nil {
		return err
	}
	if *address == "" {
		return cli.Mistaken("gateway", errors.New("gateway close needs --url"))
	}
	if err := gateway.CheckURL(*address); err != nil {
		return err
	}
	admin, err := adminKey()
	if err != nil {
		return err
	}
	binding, err := closingRun(*triggering)
	if err != nil {
		return err
	}
	counter := gateway.Counter{
		Client: gateway.NewClient(*address), AdminKey: admin, Run: binding,
		Poll: gatewayPoll, Stable: closeSpendStable, Settle: closeSpendSettle,
	}
	return closeKey(ctx, counter, *retry, statingClient(), *triggering, *sendFor, stdout, stderr)
}

// statingClient is the client a statement to the ledger or the platform goes
// through. A redirect comes back as the answer, so no statement and no token
// follows one to another host.
func statingClient() *http.Client {
	return &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// maxSendFor bounds --send-for. A ledger and Costroid Platform take a
// statement under a token that lives 300 s from when GitHub issues it, which
// mint and close ask for before the first send, so a send that starts 4
// minutes after the first, with up to 30 s before it, is still inside it.
const maxSendFor = 4 * time.Minute

// checkSendFor refuses a bound of no time or past maxSendFor.
func checkSendFor(bound time.Duration) error {
	if bound <= 0 || bound > maxSendFor {
		return cli.Mistaken("gateway", fmt.Errorf("--send-for must be above 0 and at most %s, inside the 300 s a statement's token lives", maxSendFor))
	}
	return nil
}

// closingRun is the run whose key close deletes: this run, or the run a
// workflow_run event follows.
func closingRun(triggering bool) (gateway.Binding, error) {
	if !triggering {
		return gateway.ReadBinding(os.Getenv)
	}
	run, err := gateway.ReadTriggeringRun(os.Getenv)
	return run.Binding, err
}

// closeKey deletes the run's key. When a ledger or Costroid Platform is
// named, it reads the key's settled spend first, and states it to each before
// the delete, through client, as stateCount says. triggering says the key is
// the run's a workflow_run event follows, the one run whose count Costroid
// Platform takes.
func closeKey(ctx context.Context, counter gateway.Counter, retry time.Duration, client *http.Client, triggering bool, bound time.Duration, stdout, stderr io.Writer) error {
	ledger := os.Getenv(ingestURLVariable) != ""
	counted := ledger || triggering && os.Getenv(platformVariable) != ""
	count, blocked, unread := readCount(ctx, counter, counted, stderr)
	if count != nil {
		return stateCount(ctx, counter, *count, client, triggering, blocked, bound, stdout, stderr)
	}
	deleted, err := gateway.Close(ctx, counter.Client, counter.AdminKey, counter.Run)
	if err == nil && !deleted {
		cli.Say(stderr, "no key yet: waiting %s for a late mint, then deleting once more\n", retry)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retry):
		}
		if count, blocked, unread = readCount(ctx, counter, counted, stderr); count != nil {
			return stateCount(ctx, counter, *count, client, triggering, blocked, bound, stdout, stderr)
		}
		deleted, err = gateway.Close(ctx, counter.Client, counter.AdminKey, counter.Run)
	}
	if err != nil {
		return err
	}
	printClosed(stdout, deleted)
	var afterClose *gateway.RegisteredAfterClose
	switch {
	case errors.As(unread, &afterClose) && deleted:
		return fmt.Errorf("%w: close deleted it and states no count for it, because that count is not the run's spend", unread)
	case errors.As(unread, &afterClose):
	case unread != nil:
		return fmt.Errorf("the key's spend was not read before the delete, so the ledger holds no gateway count for this run: %w", unread)
	}
	_, err = platformFor(triggering, client, countWrite, stderr)
	return err
}

// printClosed prints what became of the key: deleted, or absent when no key
// was left.
func printClosed(stdout io.Writer, deleted bool) {
	if deleted {
		fmt.Fprintln(stdout, "deleted")
		return
	}
	fmt.Fprintln(stdout, "absent")
}

// stateCount states the key's settled count to the ledger and to Costroid
// Platform, each when one is named, and sends each again by sendEach's rule.
// When close blocked the key, it states the figure before it deletes the key.
// A destination that took the figure, or refused it, has answered, and then
// close deletes the key. When one could not be reached, or still asked for
// the figure later when the bound passed, close keeps the key and prints
// kept: the close job run again reads the same settled figure from it and
// states it, which a ledger and the platform take as a repeat where they hold
// it. Nothing can spend on the kept key. When the gateway did not block the
// key, close deletes it first, as releases before the block did, so the key's
// use ends at once, and a figure no destination took cannot be read again.
// Either way close then names the key, the run, the attempt and the figure,
// and the write each destination takes, so the figure is in the job's log.
func stateCount(ctx context.Context, counter gateway.Counter, count gateway.Count, client *http.Client, triggering, blocked bool, bound time.Duration, stdout, stderr io.Writer) error {
	ledger, ledgerErr := ledgerCountFor(ctx, client, count, counter.Run)
	stating, platformErr := platformFor(triggering, client, countWrite, stderr)
	var platform *platformStatement
	if stating != nil {
		platform = stating.spendStatement(count, counter.Run)
	}
	if !blocked {
		deleted, err := gateway.Close(ctx, counter.Client, counter.AdminKey, counter.Run)
		if err != nil {
			return err
		}
		printClosed(stdout, deleted)
	}
	sendEach(ctx, bound, countWrite.what, stderr, ledger.statement(), platform.statement())
	warned := false
	if ledger != nil {
		warned, ledgerErr = ledger.attested(triggering, stderr)
	}
	if platform != nil {
		stating.warned = warned
		platformErr = platform.finish()
	}
	unanswered := ledger.statement().unanswered() || platform.statement().unanswered() || ctx.Err() != nil
	spend := gateway.SpendFor(count, counter.Run).Spend
	switch {
	case unanswered && !blocked:
		fmt.Fprintf(stderr, "costroid: close deleted the key %s of run %s, attempt %s, at the gateway's settled count of USD %s, so no close can read the figure again: the lines below are its record\n",
			count.KeyID, counter.Run.Run, counter.Run.Attempt, spend)
		printForms(stderr, ledger, platform)
		return both(stderr, ledgerErr, platformErr)
	case unanswered:
		fmt.Fprintln(stdout, "kept")
		fmt.Fprintf(stderr, "costroid: close keeps the key %s of run %s, attempt %s, blocked at the gateway's settled count of USD %s, so the close job run again can state it: nothing can spend on the key, and the gateway holds it until a close deletes it\n",
			count.KeyID, counter.Run.Run, counter.Run.Attempt, spend)
		printForms(stderr, ledger, platform)
		return both(stderr, ledgerErr, platformErr)
	case !blocked:
		return both(stderr, ledgerErr, platformErr)
	}
	deleted, err := gateway.Close(ctx, counter.Client, counter.AdminKey, counter.Run)
	if err != nil {
		if stated := both(stderr, ledgerErr, platformErr); stated != nil && !errors.Is(stated, errStatementRefused) {
			cli.Explain(stderr, stated)
		}
		return err
	}
	printClosed(stdout, deleted)
	return both(stderr, ledgerErr, platformErr)
}

// printForms prints the write each destination that did not answer takes,
// as a person reads it.
func printForms(stderr io.Writer, ledger *ledgerCount, platform *platformStatement) {
	if ledger.statement().unanswered() {
		fmt.Fprintf(stderr, "costroid: the ledger takes it as %s\n", ledger.handForm())
	}
	if platform.statement().unanswered() {
		fmt.Fprintf(stderr, "costroid: Costroid Platform takes it as %s\n", platform.handForm())
	}
}

// Close blocks the key before it reads the count. A gateway that does not
// let the admin key block it, and one whose block fails otherwise, gets the
// order of the releases before the block: close reads the settled count,
// deletes the key, then sends the figure. Each warns once.
const (
	unofferedBlock = "costroid: warning: %v. Close read the count of a key that could still spend, then deleted the key and sent the figure, as releases before this one did: add /key/block to the admin key's allowed_routes, so that close blocks the key before it reads the figure it states, as https://docs.costroid.com/gateway says\n"
	failedBlock    = "costroid: warning: %v. Close read the count all the same, then deleted the key and sent the figure, as releases before this one did\n"
)

// readCount reads what the gateway counted on the run's key, when a ledger or
// Costroid Platform is named to attest it to, and reports whether the
// gateway blocked the key first. It answers nil when neither is named or no
// key is there. A ledger keeps the first figure it takes for a key and never
// a later one, and so does the platform, so a figure that may not have
// settled is not attested: close warns and sends none.
func readCount(ctx context.Context, counter gateway.Counter, counted bool, stderr io.Writer) (*gateway.Count, bool, error) {
	if !counted {
		return nil, true, nil
	}
	count, found, err := counter.Settled(ctx)
	var notBlocked *gateway.NotBlocked
	switch {
	case errors.Is(err, gateway.ErrUnsettled):
		fmt.Fprintf(stderr, "costroid: warning: %v. A ledger keeps the first figure it takes for a key, so close attests none, and no budget on the run's rows can pass on the gateway's count\n", err)
		return nil, true, nil
	case errors.As(err, &notBlocked) && notBlocked.Unoffered():
		fmt.Fprintf(stderr, unofferedBlock, notBlocked)
		return &count, false, nil
	case errors.As(err, &notBlocked):
		fmt.Fprintf(stderr, failedBlock, notBlocked)
		return &count, false, nil
	case err != nil || !found:
		return nil, true, err
	}
	return &count, true, nil
}

// Costroid Platform takes a key's attestation and its count by
// integration/v0.7, from the run that workflow_run started, under the tenant's
// integration token, the installation and the run's own ID token.
const (
	platformInstallationVariable = "COSTROID_PLATFORM_INSTALLATION_ID"
	// notMounted is the code of the one answer a platform gives for a path
	// it does not mount: a version it does not speak, or a closed door.
	notMounted = "NOT_FOUND"
)

// errStatementRefused is a statement Costroid Platform took and refused. Its
// line is printed already, and the step exits 1.
var errStatementRefused = errors.New("the statement was refused by Costroid Platform")

// credentialWrite is one of the two writes mint and close make to Costroid
// Platform, with what each prints.
type credentialWrite struct {
	// what names the write in a refusal's line.
	what string
	// workflowRun warns that a run workflow_run did not start states none.
	workflowRun string
	// notOffered warns of a platform that does not mount the write.
	notOffered string
	// unprotected warns of the refusal of a run no protected branch holds,
	// in the words of the ledger's.
	unprotected string
	// unstated says what a write that could not be made leaves undone.
	unstated string
	// sentences are the contract's sentences for each refusal of the write.
	sentences map[string]string
	// afterwards are the command's own sentences after a refusal's line, by
	// its code, where the contract's sentence leaves out what is known.
	afterwards map[string]string
}

// statementSentences are the contract's sentences for the refusals both
// writes share, and keyWrite and countWrite add the two that differ.
var statementSentences = map[string]string{
	"AUTH_TOKEN_INVALID":                  "The token is absent, unknown, expired or revoked",
	"AUTH_TOKEN_SCOPE":                    "The token holds no scope of this version, or lacks credentials:write",
	"RUN_TOKEN_OWNER_MISMATCH":            "The installation is not a GitHub one, or the run token names another owner than the installation",
	"INSTALLATION_PROOF_KEYS_UNAVAILABLE": "GitHub's key set cannot be read. Retry inside the run token's window",
	"CREDENTIAL_ATTESTING_RUN_USED":       "This attesting repository, run and attempt holds another key, or this key with another run, attempt or head",
	"CREDENTIAL_ATTESTED_ELSEWHERE":       "The key is held by another attesting run. The first one stands",
	"CREDENTIAL_NOT_ATTESTED":             "The key holds no attestation for this run and attempt, so no figure is taken",
	"CREDENTIAL_SPEND_HELD":               "The key holds another decimal string",
}

var (
	keyWrite = credentialWrite{
		what:        "the key's attestation",
		workflowRun: "costroid: warning: Costroid Platform takes a key's attestation only from a run that workflow_run started, so mint stated none to it: mint and close the run's key with recipes/github-gateway.yml, as https://docs.costroid.com/gateway shows\n",
		notOffered:  "costroid: warning: Costroid Platform answered 404 NOT_FOUND to the key's attestation: it speaks no integration/v0.7, or its integration paths are shut, so the rows of the run the key serves read windowed there\n",
		unprotected: unprotectedBranchKey,
		unstated:    "the key is registered and not attested to Costroid Platform, so the run's rows cannot read exact there",
		sentences: withSentences(map[string]string{
			"TOOL_INPUT_INVALID": "The key id in the path is malformed, a header is missing or malformed, or the body is not an attestation of this version",
			"RUN_TOKEN_INVALID":  "The run token is not valid for this attestation's audience",
		}),
		// A mint job run again is a later attempt of the run that minted
		// first, and integration/v0.7 takes the same attestation again only
		// from the attempt that sent it. Mint cannot tell that attempt's
		// statement from another run's.
		afterwards: map[string]string{
			"CREDENTIAL_ATTESTED_ELSEWHERE": "If this job was run again after an attempt that attested the key, nothing is lost and the run's rows read as they did",
		},
	}
	countWrite = credentialWrite{
		what:        "the gateway's count",
		workflowRun: "costroid: warning: Costroid Platform takes a gateway count only from a run that workflow_run started, so close stated none to it: mint and close the run's key with recipes/github-gateway.yml, as https://docs.costroid.com/gateway shows\n",
		notOffered:  "costroid: warning: Costroid Platform answered 404 NOT_FOUND to the gateway's count: it speaks no integration/v0.7, or its integration paths are shut, so no budget on the rows of the run the key serves passes on the count there\n",
		unprotected: unprotectedBranchCount,
		unstated:    "the gateway's count is not stated to Costroid Platform, so no budget on the run's rows can pass on it there",
		sentences: withSentences(map[string]string{
			"TOOL_INPUT_INVALID": "The key id in the path is malformed, a header is missing or malformed, or the body is not a spend of this version",
			"RUN_TOKEN_INVALID":  "The run token is not valid for this spend's audience",
		}),
		// Close cannot see what mint's job printed.
		afterwards: map[string]string{
			"CREDENTIAL_NOT_ATTESTED": "If mint warned that the platform did not take the key's attestation, this follows from it, and there is nothing to do",
		},
	}
)

// withSentences is the sentences both writes share, with a write's own.
func withSentences(own map[string]string) map[string]string {
	sentences := maps.Clone(statementSentences)
	maps.Copy(sentences, own)
	return sentences
}

// keyPlatform is Costroid Platform as mint and close state a key to it.
type keyPlatform struct {
	target       platform
	installation string
	// warned says a ledger already gave the warning for a run no protected
	// branch holds, which the platform's same refusal does not repeat.
	warned bool
	stderr io.Writer
}

// platformFor reads the Costroid Platform COSTROID_PLATFORM_URL names, its
// integration token and the installation the statements come through. It
// answers nil when no platform is named, and when the run is not one
// workflow_run started, which warns: the platform takes no other run's
// statement. The client follows no redirect, so the tokens reach only the
// origin named.
func platformFor(triggering bool, client *http.Client, write credentialWrite, stderr io.Writer) (*keyPlatform, error) {
	address := os.Getenv(platformVariable)
	switch {
	case address == "":
		return nil, nil
	case !triggering:
		fmt.Fprint(stderr, write.workflowRun)
		return nil, nil
	}
	origin, err := platformOrigin(address)
	if err != nil {
		return nil, errors.New("COSTROID_PLATFORM_URL must be an https origin, such as https://app.costroid.com, or http on a loopback address")
	}
	token := os.Getenv(platformTokenVariable)
	if err := checkIntegrationToken(token); err != nil {
		return nil, err
	}
	installation, err := exportInstallation(os.Getenv(platformInstallationVariable))
	if err != nil {
		return nil, errors.New("COSTROID_PLATFORM_INSTALLATION_ID must name the installation Costroid Platform bound, such as github-owner:7204411, as recipes/github-gateway.yml sets it")
	}
	following := *client
	following.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &keyPlatform{
		target:       platform{client: &following, origin: origin, token: token},
		installation: installation,
		stderr:       stderr,
	}, nil
}

// platformStatement is one write of mint or close on its way to Costroid
// Platform.
type platformStatement struct {
	k        *keyPlatform
	write    credentialWrite
	path     string
	audience func(tenant string) string
	body     []byte
	// spend is the figure a count states, and empty for an attestation.
	spend string
	// token is the run token, asked of GitHub once the tenant is read, and
	// sent with every send of the write, as the contract asks.
	token string
	// status and answer are what the platform answered a write it took.
	status  int
	answer  []byte
	sending statement
}

// statement is the write of body to path, under a run token for the audience
// the tenant gives, on its way to the platform.
func (k *keyPlatform) statement(write credentialWrite, path string, audience func(string) string, body any, spend string) *platformStatement {
	s := &platformStatement{k: k, write: write, path: path, audience: audience, spend: spend}
	s.sending = statement{to: "Costroid Platform", send: s.send}
	data, err := json.Marshal(body)
	if err != nil {
		s.fail(err)
	}
	s.body = data
	return s
}

// fail ends the write before anything is sent.
func (s *platformStatement) fail(err error) {
	s.sending.err = finalFailure{fmt.Errorf("%s: %w", s.write.unstated, err)}
	s.sending.done = true
}

// keyStatement attests to the platform that the key is for the run at the
// head.
func (k *keyPlatform) keyStatement(keyID string, run gateway.Binding, head string) *platformStatement {
	body, err := gateway.NewKeyStatement(keyID, run, head)
	audience := func(tenant string) string { return gateway.KeyAudience(tenant, keyID, run) }
	s := k.statement(keyWrite, "/credentials/"+keyID, audience, body, "")
	if err != nil {
		s.fail(err)
	}
	return s
}

// spendStatement states to the platform what the gateway counted on the
// run's key.
func (k *keyPlatform) spendStatement(count gateway.Count, run gateway.Binding) *platformStatement {
	body, err := gateway.NewSpendStatement(count, run)
	audience := func(tenant string) string { return gateway.SpendAudience(tenant, count.KeyID, run) }
	s := k.statement(countWrite, "/credentials/"+count.KeyID+"/spend", audience, body, body.Spend)
	if err != nil {
		s.fail(err)
	}
	return s
}

// statement is the write as sendEach sends it, or nil.
func (s *platformStatement) statement() *statement {
	if s == nil {
		return nil
	}
	return &s.sending
}

// send sends the write once. Before the first send it reads the tenant from
// GET /identity of integration/v0.7 and asks GitHub for the job's ID token
// under the write's audience, and a write sent again goes under the same
// token: it lives 300 s and the bound is 150 s, so it is inside its window,
// and the contract answers the same write the same way. A token GitHub does
// not issue ends the write.
func (s *platformStatement) send(ctx context.Context) error {
	if s.token == "" {
		tenant, err := s.k.target.identityUnder(ctx, contractV07)
		if err != nil {
			return err
		}
		s.k.target.under(contractV07)
		token, err := gateway.ActionsToken(ctx, s.k.target.client, os.Getenv, s.audience(tenant))
		if err != nil {
			return finalFailure{fmt.Errorf("%s: %w", s.write.unstated, err)}
		}
		s.token = token
	}
	var err error
	s.status, s.answer, err = s.k.put(ctx, s.write, s.path, s.body, s.token)
	return err
}

// finish prints what came of the write and answers the error the step ends
// on: nil when the platform took it, and when it does not mount the path or
// refused a run no protected branch holds, each of which warns and lets the
// step go on; errStatementRefused when it refused the write otherwise; and
// the error when the platform or GitHub could not be reached.
func (s *platformStatement) finish() error {
	var final finalFailure
	switch {
	case s.sending.err == nil:
		s.k.taken(s.status, s.answer, s.spend)
		return nil
	case errors.As(s.sending.err, &final):
		return final.error
	}
	return s.k.refused(s.write, s.sending.err)
}

// handForm is the write as the platform takes it: the method, the path and
// the body, which a person can read and a closing run's token alone can send.
func (s *platformStatement) handForm() string {
	return fmt.Sprintf("PUT %s%s %s", contractV07.path(), s.path, s.body)
}

// put sends the write once, under the run token.
func (k *keyPlatform) put(ctx context.Context, write credentialWrite, path string, body []byte, token string) (int, []byte, error) {
	request, err := k.target.request(ctx, http.MethodPut, path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, finalFailure{fmt.Errorf("%s: %w", write.unstated, err)}
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Costroid-Installation-Id", k.installation)
	request.Header.Set("Costroid-Run-Token", token)
	response, data, err := k.target.do(request, write.what)
	if err != nil {
		return 0, nil, err
	}
	return response.StatusCode, data, nil
}

// statedBy is the part of a stored attestation or spend that names the run
// that stated it.
type statedBy struct {
	AttestedBy struct {
		Ref string `json:"ref"`
	} `json:"attested_by"`
}

// branch is the branch of the run that stated a write, as the platform read
// it from that run's token, or empty when the answer names none git admits.
func (s statedBy) branch() string {
	name, found := strings.CutPrefix(s.AttestedBy.Ref, "refs/heads/")
	if !found || !branchName.MatchString(name) {
		return ""
	}
	return s.AttestedBy.Ref
}

// taken prints a write the platform took: 201 stored it, and 200 held it
// already. spend is the figure a count stated, and empty for an attestation.
func (k *keyPlatform) taken(status int, data []byte, spend string) {
	var stored statedBy
	by := ""
	if json.Unmarshal(data, &stored) == nil && stored.branch() != "" {
		by = stored.branch()
	}
	switch {
	case spend == "" && status == http.StatusCreated && by != "":
		cli.Say(k.stderr, "attested to Costroid Platform by a run of %s\n", by)
	case spend == "" && status == http.StatusCreated:
		cli.Say(k.stderr, "attested to Costroid Platform\n")
	case spend == "" && by != "":
		cli.Say(k.stderr, "Costroid Platform held this attestation already, from a run of %s, so nothing changed\n", by)
	case spend == "":
		cli.Say(k.stderr, "Costroid Platform held this attestation already, so nothing changed\n")
	case status == http.StatusCreated && by != "":
		cli.Say(k.stderr, "attested the gateway's count of USD %s to Costroid Platform by a run of %s\n", spend, by)
	case status == http.StatusCreated:
		cli.Say(k.stderr, "attested the gateway's count of USD %s to Costroid Platform\n", spend)
	case by != "":
		cli.Say(k.stderr, "Costroid Platform held the gateway's count of USD %s already, from a run of %s, so nothing changed\n", spend, by)
	default:
		cli.Say(k.stderr, "Costroid Platform held the gateway's count of USD %s already, so nothing changed\n", spend)
	}
}

// refused prints a write the platform did not take, and answers the error the
// step ends on. A platform that does not mount the path, a refusal of a run
// no protected branch holds, one of an installation the tenant has not
// bound, and one that asks for fewer requests warn and end on none. Every
// other refusal is printed with its code and the contract's sentence for it,
// and anything else is an error of the job's.
func (k *keyPlatform) refused(write credentialWrite, err error) error {
	var refused *refusal
	if !errors.As(err, &refused) {
		return fmt.Errorf("%s: %w", write.unstated, err)
	}
	sentence, known := write.sentences[refused.code]
	switch {
	case refused.status == http.StatusNotFound && refused.code == notMounted:
		fmt.Fprint(k.stderr, write.notOffered)
		return nil
	case refused.status == http.StatusForbidden && refused.code == gateway.CodeRunUnprotected:
		if !k.warned {
			fmt.Fprint(k.stderr, write.unprotected)
		}
		return nil
	case refused.unbound():
		fmt.Fprintf(k.stderr, "costroid: warning: %v. The tenant holds no binding of %s, so the rows of the run the key serves read windowed there until it is bound: run costroid connect, as https://docs.costroid.com/connect shows\n", err, k.installation)
		return nil
	case refused.spentDay():
		fmt.Fprintf(k.stderr, "costroid: warning: %v. The tenant stored as many attestations today as it may, so the rows of the run the key serves read windowed there. There is nothing to do: a run after midnight UTC is attested again\n", err)
		return nil
	case refused.tooMany():
		fmt.Fprintf(k.stderr, "costroid: warning: %v%s: %s\n", err, refused.wait(), write.unstated)
		return nil
	case known && refused.what == write.what && write.afterwards[refused.code] != "":
		fmt.Fprintf(k.stderr, "costroid: %v. %s. Nothing was stored. %s\n", err, sentence, write.afterwards[refused.code])
	case known && refused.what == write.what:
		fmt.Fprintf(k.stderr, "costroid: %v. %s. Nothing was stored\n", err, sentence)
	default:
		fmt.Fprintf(k.stderr, "costroid: %v\n", err)
	}
	return errStatementRefused
}

// both is the error a step ends on that told a ledger and Costroid Platform
// of a key: the worse of the two, with the other explained first. A service
// that could not be reached is worse than one that refused. A refusal the
// platform answered is printed already.
func both(stderr io.Writer, ledger, platform error) error {
	switch {
	case ledger == nil:
		return platform
	case platform == nil:
		return ledger
	case refusedByLedger(ledger) && !errors.Is(platform, errStatementRefused):
		cli.Explain(stderr, ledger)
		return platform
	case !errors.Is(platform, errStatementRefused):
		cli.Explain(stderr, platform)
	}
	return ledger
}

// refusedByLedger reports a statement a ledger took and refused.
func refusedByLedger(err error) bool {
	var refused ledgerRefusal
	return errors.As(err, &refused)
}
