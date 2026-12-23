package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/gateway"
)

const (
	// proofVariable names the GitLab job's ID token, which the job's id_tokens
	// keyword sets with the tenant's audience.
	proofVariable = "COSTROID_PLATFORM_PROOF"
	// renewAfter is the age of a binding's last proof at which connect sends a
	// new one. A daily schedule then renews it once a day, and a push on the
	// same day sends nothing.
	renewAfter = 20 * time.Hour
	// proofAudience and the tenant's id are the audience of a proof, which
	// nothing else in either product uses.
	proofAudience       = "https://app.costroid.com/tenants/"
	githubOwnerKind     = "github-owner:"
	gitlabNamespaceKind = "gitlab-namespace:"
	// keysUnavailable is the platform's refusal when it cannot read the CI
	// system's keys. The same proof can be sent again inside its window.
	keysUnavailable = "INSTALLATION_PROOF_KEYS_UNAVAILABLE"
	// maxKeysWait is the longest Retry-After connect waits before its one
	// retry, so the proof is still inside its window when it is sent again.
	// The platform asks for 60 seconds.
	maxKeysWait = 120 * time.Second
	// defaultKeysWait is the wait before the retry when Retry-After names no
	// whole seconds, the platform's own figure.
	defaultKeysWait = 60 * time.Second
)

var (
	// proofInstallationPattern is the ids a CI job proves: a GitHub owner that
	// runs only the action, and a GitLab.com namespace. connect takes beside
	// them the id of a GitLab the tenant runs, which it only looks up.
	proofInstallationPattern = regexp.MustCompile(`^(github-owner|gitlab-namespace):[1-9][0-9]{0,19}$`)
	// delaySeconds is a Retry-After in whole seconds, as RFC 9110 writes it.
	delaySeconds = regexp.MustCompile(`^[0-9]+$`)
	// compactJWSPattern is integration/v0.2's CompactJws.
	compactJWSPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`)
)

var connectHelp = cli.Page{
	Command: "connect",
	Summary: `connect binds the job's owner to the Costroid Platform tenant of the
integration token in COSTROID_PLATFORM_TOKEN, so that costroid export can send
rows under it.`,
	Usage: []string{"costroid connect --platform-url URL [--installation-id ID]"},
	Examples: []string{
		"costroid connect --platform-url https://app.costroid.com",
		"costroid connect --platform-url https://app.costroid.com \\",
		"    --installation-id github-owner:7204411",
	},
	Flags: []cli.Row{
		{"--platform-url URL", "Costroid Platform's https origin"},
		{"--installation-id ID", "the installation to bind: github-owner:<id> or gitlab-namespace:<id>, or gitlab-instance:<host> to look one up"},
	},
	Sections: []cli.Section{
		{Heading: "The token and the address", Body: []cli.Block{cli.Text(`The token needs identity:read and installations:write.
--platform-url is the platform's https origin. An http origin on a loopback
address, such as http://127.0.0.1:8787, is taken too, as export takes it.`)}},
		{Heading: "The installation and its proof", Body: []cli.Block{cli.Text(`On GitHub Actions the installation is github-owner: and
GITHUB_REPOSITORY_OWNER_ID. connect reads the tenant from GET /identity, and
asks GitHub for the job's OIDC token with the tenant's audience, which needs
id-token: write. On GitLab CI it is gitlab-namespace: and
CI_PROJECT_NAMESPACE_ID, and the proof is the job's ID token in
COSTROID_PLATFORM_PROOF, which id_tokens sets with the tenant's audience.
connect binds a GitLab namespace only when CI_SERVER_HOST is gitlab.com. On a
GitLab you run the installation is gitlab-instance: and that host. No proof
binds one: an administrator adds the host on Costroid Platform's CI
integration page, and connect reads by integration/v0.15 whether the tenant
holds it, with identity:read alone.
--installation-id states the same id, and connect refuses any other. Outside
both, --installation-id is needed, and connect only reads whether it is bound.`)}},
		{Heading: "When a proof is sent", Body: []cli.Block{cli.Text(`The platform takes a proof from a scheduled run or a push to a protected
branch. A binding stays current for 7 days after its last proof, so a daily
schedule keeps it. When the installation was proven in the last 20 hours,
connect sends nothing. A binding made through the GitHub App does not stop
it: the recipes export under github-owner:, so connect proves that binding
beside the App's. When the platform cannot read the CI system's keys,
connect sends the proof once more after the Retry-After the platform names,
when that is 120 seconds or less, or after 60 seconds when it names no whole
seconds. The token and the proof are never printed.
https://docs.costroid.com/connect gives the job.`)}},
	},
	Environment: []cli.Block{cli.Rows{
		{platformTokenVariable, "the integration token"},
		{proofVariable, "on GitLab CI, the job's ID token"},
		{"GITHUB_REPOSITORY_OWNER_ID", "on GitHub Actions, the owner's id"},
		{"CI_PROJECT_NAMESPACE_ID", "on GitLab CI, the namespace's id"},
		{"CI_SERVER_HOST", "on GitLab CI, the GitLab host, which names a GitLab you run"},
	}},
	Exits: []cli.Row{
		{"0", "the installation is bound to the token's tenant, or the tenant holds the GitLab you run"},
		{"1", "the platform refused, and the line names its code"},
		cli.UsageExit,
		{"125", "costroid could not read its input, get a proof or reach the platform"},
	},
	Docs: "connect",
}.String()

type connectFlags struct {
	origin, installation string
}

// ciJob is where connect runs: the installation its proof binds, and how it
// gets the proof.
type ciJob struct {
	installation string
	// proof returns the CI system's ID token for the audience. It is nil
	// outside CI, where no proof exists, and on a GitLab the tenant runs,
	// whose proof the platform takes none of.
	proof func(ctx context.Context, client *http.Client, audience string) (string, error)
}

// binding is an installation the platform lists as active for the tenant. On
// a refusal it holds the tenant once GET /identity named it.
type binding struct {
	installation, tenant string
	provenAt             time.Time
	// sent is false when the binding was current and no proof was sent.
	sent bool
}

func (b binding) print(stderr io.Writer) {
	proven := b.provenAt.UTC().Format(time.RFC3339)
	if b.sent {
		cli.Say(stderr, "costroid: %s is bound to tenant %s, proven at %s\n", b.installation, b.tenant, proven)
		return
	}
	cli.Say(stderr, "costroid: %s is bound to tenant %s, proven at %s, so no proof was sent\n", b.installation, b.tenant, proven)
}

// connectCommand sends with a client that follows no redirect, so the token
// and the proof reach only the origin named.
func connectCommand(ctx context.Context, args []string, std stdio) int {
	client := &http.Client{
		Timeout:       platformTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return connect(ctx, args, asking(client, std.stderr), os.Getenv, connectClock{now: time.Now, wait: waitFor}, std.stdout, std.stderr)
}

// connectClock is the time connect reads and how it waits before a retry.
type connectClock struct {
	now  func() time.Time
	wait func(context.Context, time.Duration) error
}

// waitFor returns after the duration, or with the context's error when it
// ends first.
func waitFor(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func connect(ctx context.Context, args []string, client *http.Client, getenv func(string) string, clock connectClock, stdout, stderr io.Writer) int {
	flags, err := parseConnect(args, stdout, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return cli.Fail(stderr, cli.Mistaken("connect", err))
	}
	job, err := connectJob(flags.installation, getenv)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	target := platform{client: client, base: flags.origin + integrationPath, token: getenv(platformTokenVariable)}
	if ownGitLab(job.installation) != "" {
		target.origin = flags.origin
		return connectOwnGitLab(ctx, target, job.installation, stderr)
	}
	bound, err := bind(ctx, target, job, clock, stderr)
	var refused *refusal
	switch {
	case err == nil:
		bound.print(stderr)
		return 0
	case errors.As(err, &refused):
		return connectRefused(refused, refusalSentence(refused.code, bound), stderr)
	default:
		return cli.Fail(stderr, err)
	}
}

// connectRefused states a refusal with what to do about it, and returns its
// exit code.
func connectRefused(r *refusal, cure string, stderr io.Writer) int {
	code := r.code
	if code == "" {
		code = "with no refusal code"
	}
	fmt.Fprintf(stderr, "costroid: Costroid Platform refused %s: %d %s. %s\n", r.what, r.status, code, cure)
	return exitRejected
}

// connectOwnGitLab says whether the tenant holds the GitLab server it runs.
// An administrator adds one on the platform, and no job of it can.
func connectOwnGitLab(ctx context.Context, target platform, installation string, stderr io.Writer) int {
	if err := checkIntegrationToken(target.token); err != nil {
		return cli.Fail(stderr, err)
	}
	target.under(contractV15)
	identity, err := target.identity(ctx)
	err = ownGitLabNotServed(err)
	var refused *refusal
	switch {
	case errors.Is(err, errOwnGitLabNotServed):
		fmt.Fprintf(stderr, "costroid: %v\n", err)
		return exitRejected
	case errors.As(err, &refused) && refused.code == "AUTH_TOKEN_SCOPE":
		return connectRefused(refused, "The integration token needs identity:read.", stderr)
	case errors.As(err, &refused):
		return connectRefused(refused, refusalSentence(refused.code, binding{}), stderr)
	case err != nil:
		return cli.Fail(stderr, err)
	case !identity.holds(installation):
		return cli.Fail(stderr, fmt.Errorf("tenant %s does not hold %s: an administrator adds it on Costroid Platform's CI integration page", identity.Tenant.ID, installation))
	}
	cli.Say(stderr, "costroid: tenant %s holds %s, as an administrator added it, so its jobs can send without a proof\n", identity.Tenant.ID, installation)
	return 0
}

// holds reports an active installation.
func (a identityAnswer) holds(installation string) bool {
	return slices.ContainsFunc(a.Installations, func(held installationAnswer) bool {
		return held.ID == installation && held.Status == "active"
	})
}

func parseConnect(args []string, stdout, stderr io.Writer) (connectFlags, error) {
	set := flag.NewFlagSet("connect", flag.ContinueOnError)
	address := set.String("platform-url", "", "Costroid Platform's https origin")
	given := set.String("installation-id", "", "the installation to bind: github-owner:<id> or gitlab-namespace:<id>, or gitlab-instance:<host> to look one up")
	if err := parseFlags(set, args, connectHelp, stdout, stderr); err != nil {
		return connectFlags{}, err
	}
	if set.NArg() > 0 {
		return connectFlags{}, errors.New("connect takes no argument")
	}
	if *address == "" {
		return connectFlags{}, errors.New("connect needs --platform-url")
	}
	installation := *given
	if ownGitLab(installation) != "" {
		var err error
		if installation, err = senderInstallation(installation); err != nil {
			return connectFlags{}, err
		}
	} else if installation != "" && !proofInstallationPattern.MatchString(installation) {
		return connectFlags{}, errors.New("--installation-id must be github-owner:<id> or gitlab-namespace:<id>, the ids a CI job proves, or gitlab-instance:<host>, a GitLab you run")
	}
	origin, err := platformOrigin(*address)
	if err != nil {
		return connectFlags{}, err
	}
	return connectFlags{origin: origin, installation: installation}, nil
}

// connectJob reads the installation from the CI system's own variables. A
// given id must be the job's own, because a proof binds only the owner it was
// issued under. A job of a GitLab other than gitlab.com is under its whole
// server, because the server's namespace ids are not unique.
func connectJob(given string, getenv func(string) string) (ciJob, error) {
	var job ciJob
	switch {
	case getenv("GITHUB_ACTIONS") == "true":
		owner := getenv("GITHUB_REPOSITORY_OWNER_ID")
		if !installationNumber.MatchString(owner) {
			return ciJob{}, fmt.Errorf("GITHUB_REPOSITORY_OWNER_ID is %q, not an owner's number", owner)
		}
		job = ciJob{installation: githubOwnerKind + owner, proof: githubProof(getenv)}
	case getenv("GITLAB_CI") == "true":
		if host := gitLabHost(getenv); host != gitLabDotCom {
			if !gitlabHostPattern.MatchString(host) {
				return ciJob{}, fmt.Errorf("CI_SERVER_HOST is %q, not the host of a GitLab", host)
			}
			job = ciJob{installation: gitlabInstanceKind + host}
			break
		}
		namespace := getenv("CI_PROJECT_NAMESPACE_ID")
		if !installationNumber.MatchString(namespace) {
			return ciJob{}, fmt.Errorf("CI_PROJECT_NAMESPACE_ID is %q, not a namespace's number", namespace)
		}
		job = ciJob{installation: gitlabNamespaceKind + namespace, proof: gitlabProof(getenv)}
	case given == "":
		return ciJob{}, errors.New("outside GitHub Actions and GitLab CI, connect needs --installation-id, and only reads whether it is bound")
	default:
		return ciJob{installation: given}, nil
	}
	if given != "" && given != job.installation {
		return ciJob{}, fmt.Errorf("--installation-id is %s, and this job runs under %s: a job proves only its own owner", given, job.installation)
	}
	return job, nil
}

// githubProof asks GitHub Actions for the job's OIDC token.
func githubProof(getenv func(string) string) func(context.Context, *http.Client, string) (string, error) {
	return func(ctx context.Context, client *http.Client, audience string) (string, error) {
		if getenv("ACTIONS_ID_TOKEN_REQUEST_URL") == "" || getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN") == "" {
			return "", errors.New("this job has no id-token permission, so it cannot prove its owner: give the job id-token: write")
		}
		token, err := gateway.ActionsToken(ctx, client, getenv, audience)
		if err != nil {
			return "", fmt.Errorf("no proof: %w", err)
		}
		return token, nil
	}
}

// gitlabProof reads the ID token the job's id_tokens keyword set. GitLab
// fixes its audience in the pipeline file, so connect cannot choose it.
func gitlabProof(getenv func(string) string) func(context.Context, *http.Client, string) (string, error) {
	return func(_ context.Context, _ *http.Client, audience string) (string, error) {
		token := getenv(proofVariable)
		if token == "" {
			return "", fmt.Errorf("COSTROID_PLATFORM_PROOF is empty, so this job has no proof: give the job an ID token of that name with aud %s", audience)
		}
		if !compactJWSPattern.MatchString(token) {
			return "", errors.New("COSTROID_PLATFORM_PROOF does not hold an ID token: set it only through the job's id_tokens")
		}
		return token, nil
	}
}

// bind leaves a binding proven in the last 20 hours as it is, and sends one
// proof otherwise.
func bind(ctx context.Context, target platform, job ciJob, clock connectClock, stderr io.Writer) (binding, error) {
	if err := checkIntegrationToken(target.token); err != nil {
		return binding{}, err
	}
	identity, err := target.identity(ctx)
	if err != nil {
		return binding{}, err
	}
	if held, ok := identity.current(job.installation, clock.now()); ok {
		return held, nil
	}
	named := binding{installation: job.installation, tenant: identity.Tenant.ID}
	if job.proof == nil {
		return named, fmt.Errorf("%s has no binding to tenant %s proven in the last 20 hours, and outside GitHub Actions and GitLab CI no proof exists: run connect in a scheduled job", job.installation, identity.Tenant.ID)
	}
	proof, err := job.proof(ctx, target.client, proofAudience+identity.Tenant.ID)
	if err != nil {
		return named, err
	}
	sent, err := target.sendProof(ctx, job.installation, identity.Tenant.ID, proof)
	if pause, ok := retryAfterKeys(err); ok {
		cli.Say(stderr, "costroid: Costroid Platform could not read the CI system's keys, so connect sends the proof again in %d s\n", int(pause.Seconds()))
		if pause > 0 {
			if err := clock.wait(ctx, pause); err != nil {
				return named, fmt.Errorf("wait to send the proof again: %w", err)
			}
		}
		sent, err = target.sendProof(ctx, job.installation, identity.Tenant.ID, proof)
	}
	if err != nil {
		return named, err
	}
	return sent, nil
}

// retryAfterKeys is the wait before the one retry when err is the refusal
// for unreadable keys, with a Retry-After connect honours.
func retryAfterKeys(err error) (time.Duration, bool) {
	var refused *refusal
	if !errors.As(err, &refused) || refused.code != keysUnavailable {
		return 0, false
	}
	return keysWait(refused.retryAfter)
}

// keysWait is the wait Retry-After asks for, in whole seconds, and
// defaultKeysWait when the value is absent or names no whole seconds, such as
// an HTTP date. 0 seconds is no wait, so the retry goes at once. It is not ok
// past maxKeysWait, and connect then stops with the refusal instead of
// waiting.
func keysWait(retryAfter string) (time.Duration, bool) {
	retryAfter = strings.TrimSpace(retryAfter)
	if !delaySeconds.MatchString(retryAfter) {
		return defaultKeysWait, true
	}
	seconds, err := strconv.Atoi(retryAfter)
	if err != nil || seconds > int(maxKeysWait/time.Second) {
		return 0, false
	}
	return time.Duration(seconds) * time.Second, true
}

// identityAnswer is the part of GET /identity that connect reads.
type identityAnswer struct {
	Tenant struct {
		ID string `json:"id"`
	} `json:"tenant"`
	Installations []installationAnswer `json:"installations"`
}

type installationAnswer struct {
	ID       string `json:"id"`
	OwnerID  string `json:"owner_id"`
	Status   string `json:"status"`
	ProvenAt string `json:"proven_at"`
}

func (p platform) identity(ctx context.Context) (identityAnswer, error) {
	request, err := p.request(ctx, http.MethodGet, "/identity", nil)
	if err != nil {
		return identityAnswer{}, err
	}
	_, data, err := p.do(request, "the identity request")
	if err != nil {
		return identityAnswer{}, err
	}
	var identity identityAnswer
	if err := json.Unmarshal(data, &identity); err != nil || !tenantIDPattern.MatchString(identity.Tenant.ID) {
		return identityAnswer{}, errors.New("the identity answer of Costroid Platform names no tenant id")
	}
	return identity, nil
}

// current finds the installation active and proven less than 20 hours ago.
func (a identityAnswer) current(installation string, now time.Time) (binding, bool) {
	for _, held := range a.Installations {
		if held.ID != installation || held.Status != "active" {
			continue
		}
		proven, err := time.Parse(time.RFC3339, held.ProvenAt)
		if err == nil && now.Sub(proven) < renewAfter {
			return binding{installation: installation, tenant: a.Tenant.ID, provenAt: proven}, true
		}
	}
	return binding{}, false
}

// appBinding is a binding of a GitHub owner made through the GitHub App. It
// never goes stale. Rows the recipes send name github-owner:, which only a
// job's proof binds, so it stands beside that binding and never for it.
type appBinding struct {
	id, owner string
	provenAt  time.Time
}

// app finds the tenant's active App binding of the GitHub owner that
// installation names, which GET /identity names by owner_id.
func (a identityAnswer) app(installation string) (appBinding, bool) {
	owner, ok := strings.CutPrefix(installation, githubOwnerKind)
	if !ok {
		return appBinding{}, false
	}
	for _, held := range a.Installations {
		if !strings.HasPrefix(held.ID, githubInstallation) || held.OwnerID != owner || held.Status != "active" || !installationIDPattern.MatchString(held.ID) {
			continue
		}
		proven, err := time.Parse(time.RFC3339, held.ProvenAt)
		if err == nil {
			return appBinding{id: held.ID, owner: owner, provenAt: proven}, true
		}
	}
	return appBinding{}, false
}

// sendProof puts the proof in the body, never in the path or a header the
// platform might log.
func (p platform) sendProof(ctx context.Context, installation, tenant, proof string) (binding, error) {
	body, err := json.Marshal(struct {
		Proof string `json:"proof"`
	}{proof})
	if err != nil {
		return binding{}, fmt.Errorf("encode the proof: %w", err)
	}
	request, err := p.request(ctx, http.MethodPut, "/installations/"+installation, bytes.NewReader(body))
	if err != nil {
		return binding{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	_, data, err := p.do(request, "the proof for "+installation)
	if err != nil {
		return binding{}, err
	}
	var answer installationAnswer
	if err := json.Unmarshal(data, &answer); err != nil || answer.ID != installation || answer.Status != "active" {
		return binding{}, fmt.Errorf("the answer of Costroid Platform to the proof for %s shows no active binding", installation)
	}
	proven, err := time.Parse(time.RFC3339, answer.ProvenAt)
	if err != nil {
		return binding{}, fmt.Errorf("the answer of Costroid Platform to the proof for %s names no time it was proven", installation)
	}
	return binding{installation: installation, tenant: tenant, provenAt: proven, sent: true}, nil
}

// refusalSentences says what to do about each refusal integration/v0.2 lists
// for connect's two requests, GET /identity and PUT /installations/{id}, by
// the contract's code.
var refusalSentences = map[string]func(named binding) string{
	"INSTALLATION_PROOF_UNPROTECTED_RUN": sentence("Run costroid connect from a scheduled job, or protect the default branch and run it on a push there."),
	"INSTALLATION_BOUND_ELSEWHERE":       sentence("Another tenant holds this owner, and this proof does not outrank its binding, as https://docs.costroid.com/connect explains."),
	"INSTALLATION_PROOF_AUDIENCE_MISMATCH": func(named binding) string {
		return fmt.Sprintf("The proof names another tenant than the integration token, so set the ID token's aud to %s%s.", proofAudience, named.tenant)
	},
	"INSTALLATION_PROOF_EXPIRED": sentence("The proof is past its window or older than the binding's last change, so run the job again for a new one."),
	"INSTALLATION_PROOF_SUBJECT_MISMATCH": func(named binding) string {
		return fmt.Sprintf("The proof names another owner than %s, so run costroid connect in a job of that owner.", named.installation)
	},
	"INSTALLATION_PROOF_CLAIMS_INVALID":    sentence(untouchedProof),
	"INSTALLATION_PROOF_SIGNATURE_INVALID": sentence(untouchedProof),
	"INSTALLATION_PROOF_MISSING":           sentence(untouchedProof),
	"INSTALLATION_PROOF_ISSUER_UNTRUSTED":  sentence("The platform trusts proofs from GitHub Actions and GitLab.com only, so GitHub Enterprise Server cannot bind."),
	keysUnavailable:                        sentence("The platform could not read the CI system's keys, so run the job again."),
	"AUTH_TOKEN_INVALID":                   sentence("The integration token is unknown, expired or revoked, so create one on Costroid Platform."),
	"AUTH_TOKEN_SCOPE":                     sentence("The integration token needs identity:read and installations:write."),
}

// untouchedProof is the sentence for a proof that is not the CI system's own
// token as it was issued.
const untouchedProof = "The proof is not the ID token the CI system issued, so pass the job's own token unchanged."

// sentence is a refusal's sentence that names nothing of the binding.
func sentence(text string) func(binding) string {
	return func(binding) string { return text }
}

// refusalSentence says what to do about a refusal of connect's two requests.
// A code the contract does not name gets the page that lists them.
func refusalSentence(code string, named binding) string {
	if says, ok := refusalSentences[code]; ok {
		return says(named)
	}
	return "The contract's refusals in https://docs.costroid.com/connect say what each code means."
}
