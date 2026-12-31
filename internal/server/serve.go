package server

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/egress"
	"github.com/Costroid/costroid/internal/oidc"
	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/store"
)

const (
	envDatabase   = "COSTROID_DATABASE_URL"
	envMigration  = "COSTROID_MIGRATION_DATABASE_URL"
	envAudience   = "COSTROID_OIDC_AUDIENCE"
	envPseudonym  = "COSTROID_PSEUDONYM_KEY"
	envEgress     = "COSTROID_EGRESS_ALLOW"
	envGatewayEnv = "COSTROID_GATEWAY_ENVIRONMENT"
	envWebhook    = "COSTROID_GITHUB_WEBHOOK_SECRET"

	defaultGatewayEnvironment = "costroid-gateway"

	minPseudonymKeyBytes = 32
	minWebhookSecretLen  = 32
	keySetTimeout        = 10 * time.Second
	egressFlushInterval  = 5 * time.Second
	shutdownTimeout      = 20 * time.Second
)

// ServeUsage is serve's help page, which goes to stdout wherever it is asked
// for: costroid help serve, serve --help, and --help after other flags.
var ServeUsage = cli.Page{
	Command: "serve",
	Summary: "serve runs the ingest service.",
	Usage: []string{
		"costroid serve [--addr :8080] [--github-host HOST[=ISSUER]]...",
		"               [--gitlab-host HOST[=ISSUER]]... [--bind KIND:ID]...",
		"               [--egress-allow HOST]...",
	},
	Examples: []string{
		"costroid serve",
		"costroid serve --addr :8080 --bind github-owner:7204411",
		"costroid serve --gitlab-host gitlab.example.com \\",
		"    --egress-allow gitlab.example.com",
	},
	Flags: []cli.Row{
		{"--addr ADDRESS", "the address to listen on"},
		{"--github-host HOST[=ISSUER]", `a GitHub Enterprise Server whose Actions tokens
are trusted, and the issuer they state when it is
not https://HOST/_services/token`},
		{"--gitlab-host HOST[=ISSUER]", `a GitLab host whose CI tokens are trusted, and
the issuer they state when it is not https://HOST`},
		{"--bind KIND:ID", `an SCM owner for this instance's tenant,
github-owner:ID or gitlab-namespace:ID, with
@HOST after the ID on a server of your own`},
		{"--egress-allow HOST", "an exact host the service may call"},
	},
	Sections: []cli.Section{
		{Heading: "The address, the hosts and the tenant", Body: []cli.Block{cli.Text(`--addr is the address it listens on, :8080 by
default.

--github-host trusts the Actions tokens of a GitHub Enterprise Server of your
own. GitHub Actions and gitlab.com are trusted by default. HOST is the name in
the server's address, with no port and no path. The service reads the address of
its keys at https://HOST/_services/token/.well-known/openid-configuration.

An enterprise on github.com can have an issuer of its own, with its name behind
the common one. The service trusts it only where it is stated, and then trusts
the common one no longer unless that is stated too:

  --github-host github.com=https://token.actions.githubusercontent.com/octo

--gitlab-host trusts the CI tokens of one more GitLab instance. HOST is what
CI_SERVER_HOST holds in that instance's jobs, with no port and no path.

Its tokens state https://HOST as their issuer, unless GitLab answers on another
port, under a path or on http, or was given an issuer of its own. Then state the
issuer after the host, as the tokens write it:

  --gitlab-host gitlab.example.com=https://gitlab.example.com:8443

The keys are read at the issuer's /oauth/discovery/keys, and its host belongs on
the egress allowlist. With an http:// issuer they cross the network unprotected:
whoever can change that traffic can put a key of their own in, and then sign
tokens for any project on that GitLab.

--bind gives an SCM owner to this instance's tenant, and needs the owner role.
It names the owner by the number its CI tokens state, which stays with the
account when its login changes hands: github-owner:ID for repository_owner_id,
and gitlab-namespace:ID for namespace_id. On a --github-host or a --gitlab-host
the host follows, as in github-owner:ID@HOST, because each server counts its
owners from one. A binding added on a later start joins the same tenant.

A binding by login, HOST:LOGIN, that the ledger already holds is carried over
to its owner's id by the next token of that login, while the command line
states it. A new one is refused. The first release on or after 2027-01-15 ends
the bindings by login that no token carried over.`)}},
		{Heading: "Outbound calls", Body: []cli.Block{cli.Text(`--egress-allow adds one exact host to the egress allowlist, and adds to
COSTROID_EGRESS_ALLOW. The list starts empty, and an empty list refuses every
outbound call. OIDC ingest needs each issuer's host on it, the default issuers
included. Without one, a token from that issuer answers EGRESS_REFUSED. costroid
egress report prints what was attempted.`)}},
		{Heading: "Exact rows", Body: []cli.Block{cli.Text(`A row reads exact only when its SubAccountId is a gateway key that a job in
that environment attested as minted for the run the row's CI token names.
docs/serve.md says why.`)}},
	},
	Environment: []cli.Block{cli.Rows{
		{envDatabase, "the application role's connection"},
		{envMigration, `the owner role's connection; when set,
migrations run before the service starts`},
		{envAudience, `the audience CI tokens must name, never
GitHub's default, https://github.com/<owner>, or
that of a --github-host`},
		{envPseudonym, `at least 32 bytes in base64, the master key
for per-tenant address pseudonyms`},
		{envEgress, `hosts for the egress allowlist,
comma-separated`},
		{envGatewayEnv, `the GitHub environment whose jobs may attest
a minted gateway key, costroid-gateway by
default`},
		{envWebhook, `at least 32 bytes, the secret the
GitHub App signs its webhook deliveries
with; unset, POST /webhooks/github is not
served`},
		{envAppID, "the GitHub App's id"},
		{envAppKey, `the AWS KMS key that holds the App's
private key; set with the App's id, the
approve button posts as the App, and unset,
a press posts nothing`},
		{"AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, AWS_SESSION_TOKEN, AWS_REGION", `the credentials and region KMS is called
with; a key ARN names its own region`},
	}},
	Exits: []cli.Row{
		{"0", "the service stopped on a signal"},
		cli.UsageExit,
		{"125", "the service could not start, or stopped on an error"},
	},
	Docs: "serve",
}.String()

type serveOptions struct {
	addr        string
	issuers     []oidc.Issuer
	bindings    []store.Binding
	egressAllow []string
}

type repeated []string

func (r *repeated) String() string { return strings.Join(*r, ",") }

// Set appends one value.
func (r *repeated) Set(value string) error {
	*r = append(*r, value)
	return nil
}

func parseServe(args []string, stderr io.Writer) (serveOptions, error) {
	set := flag.NewFlagSet("serve", flag.ContinueOnError)
	options := serveOptions{}
	var github, gitlab, binds, allow repeated
	set.StringVar(&options.addr, "addr", ":8080", "the address to listen on")
	set.Var(&github, "github-host", "a GitHub Enterprise Server whose Actions tokens are trusted, HOST or HOST=ISSUER")
	set.Var(&gitlab, "gitlab-host", "a GitLab host whose CI tokens are trusted, HOST or HOST=ISSUER")
	set.Var(&binds, "bind", "an SCM owner for this instance's tenant, github-owner:ID or gitlab-namespace:ID")
	set.Var(&allow, "egress-allow", "an exact host the service may call")
	if err := cli.Parse(set, args, stderr); err != nil {
		return serveOptions{}, err
	}
	if err := cli.NoArgument(set); err != nil {
		return serveOptions{}, err
	}
	var err error
	options.issuers, err = trustedIssuers(github, gitlab)
	if err != nil {
		return serveOptions{}, cli.Mistaken("serve", err)
	}
	for _, text := range binds {
		binding, err := parseBinding("--bind", text)
		if err != nil {
			return serveOptions{}, cli.Mistaken("serve", err)
		}
		if err := trustedHost(text, binding, options.issuers); err != nil {
			return serveOptions{}, cli.Mistaken("serve", err)
		}
		options.bindings = append(options.bindings, binding)
	}
	options.egressAllow, err = egress.ParseList(allow, os.Getenv(envEgress))
	if err != nil {
		return serveOptions{}, err
	}
	return options, nil
}

// The two kinds of owner id, the integration contract's names for them.
const (
	kindGitHubOwner     = "github-owner"
	kindGitLabNamespace = "gitlab-namespace"
	gitlabHost          = "gitlab.com"
	githubHostFlag      = "--github-host"
	gitlabHostFlag      = "--gitlab-host"
	// loginsEnd is the release that stops reading bindings by login.
	loginsEnd = "the first release on or after 2027-01-15"
)

var (
	bindingID   = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)
	bindingHost = regexp.MustCompile(`^[a-z0-9.-]+$`)
	// serverHost is a host's one spelling: lower case, no port and no dot at
	// its end.
	serverHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)
)

// parseBinding reads an owner by the number its CI tokens state,
// github-owner:ID or gitlab-namespace:ID, with @HOST after the ID on a server
// of its own, or a binding by login, host:login, as a ledger that bound owners
// by login holds.
func parseBinding(flagName, text string) (store.Binding, error) {
	kind, value, found := strings.Cut(text, ":")
	switch {
	case kind == kindGitHubOwner:
		return hostBinding(flagName, text, value, githubHost, gitlabHost)
	case kind == kindGitLabNamespace:
		return hostBinding(flagName, text, value, gitlabHost, githubHost)
	case !found || kind == "" || value == "":
		return store.Binding{}, fmt.Errorf("%s %q is not github-owner:ID or gitlab-namespace:ID", flagName, text)
	}
	return store.Binding{Host: strings.ToLower(kind), Owner: value}, nil
}

// hostBinding reads ID or ID@HOST. An id with no host is of the kind's public
// host, usual, and never of the other kind's.
func hostBinding(flagName, text, value, usual, other string) (store.Binding, error) {
	id, host, named := strings.Cut(value, "@")
	if !named {
		host = usual
	}
	if !bindingHost.MatchString(host) || host == other {
		return store.Binding{}, fmt.Errorf("%s %q names %q, which is not a host of that kind", flagName, text, host)
	}
	return idBinding(flagName, text, host, id)
}

func idBinding(flagName, text, host, id string) (store.Binding, error) {
	if !bindingID.MatchString(id) {
		return store.Binding{}, fmt.Errorf("%s %q: the id is not a number of 1 to 20 digits", flagName, text)
	}
	return store.Binding{Host: host, ID: id}, nil
}

// trustedHost refuses a binding of an owner on a host whose tokens of that
// kind the service does not trust, since no token could ever reach it. A
// binding by login names no kind, and the ledger holds it already.
func trustedHost(text string, binding store.Binding, issuers []oidc.Issuer) error {
	if binding.ID == "" {
		return nil
	}
	kind, flagName := oidc.GitHubActions, githubHostFlag
	if strings.HasPrefix(text, kindGitLabNamespace) {
		kind, flagName = oidc.GitLabCI, gitlabHostFlag
	}
	if !slices.ContainsFunc(issuers, func(issuer oidc.Issuer) bool { return issuer.Host == binding.Host && issuer.Kind == kind }) {
		return fmt.Errorf("--bind %s names %s, which no %s trusts", text, binding.Host, flagName)
	}
	return nil
}

// kindOf is the kind of tokens a trusted host's jobs carry. A host the command
// line does not name is a GitLab's: an earlier start bound its owner.
func kindOf(issuers []oidc.Issuer, host string) oidc.Kind {
	for _, issuer := range issuers {
		if issuer.Host == host {
			return issuer.Kind
		}
	}
	return oidc.GitLabCI
}

// trustedIssuers answers github.com's and gitlab.com's issuers, and one for
// each --github-host and --gitlab-host. A --github-host that names github.com
// states what is trusted there, in place of the common issuer, so an enterprise
// with an issuer of its own can end its trust in the one all others share. One
// issuer answers for one host, and
// one host is one kind of server: a second host under an issuer is refused,
// because a token states its issuer and never its host.
func trustedIssuers(githubs, gitlabs []string) ([]oidc.Issuer, error) {
	issuers := []oidc.Issuer{oidc.GitHub(), oidc.GitLab(gitlabHost)}
	if slices.ContainsFunc(githubs, func(text string) bool {
		host, _, _ := strings.Cut(text, "=")
		return strings.EqualFold(host, githubHost)
	}) {
		issuers = issuers[1:]
	}
	add := func(flagName, text string, issuer oidc.Issuer) error {
		for _, held := range issuers {
			switch {
			case held.URL == issuer.URL && held.Host != issuer.Host:
				return fmt.Errorf("%s %q states the issuer of %s, and one issuer answers for one host", flagName, text, held.Host)
			case held.Host == issuer.Host && held.Kind != issuer.Kind:
				return fmt.Errorf("%s %q names %s, which another flag names as a server of another kind", flagName, text, held.Host)
			case held == issuer:
				return nil
			}
		}
		issuers = append(issuers, issuer)
		return nil
	}
	for _, text := range githubs {
		issuer, err := githubIssuer(text)
		if err == nil {
			err = add(githubHostFlag, text, issuer)
		}
		if err != nil {
			return nil, err
		}
	}
	for _, text := range gitlabs {
		issuer, err := gitlabIssuer(text)
		if err == nil {
			err = add(gitlabHostFlag, text, issuer)
		}
		if err != nil {
			return nil, err
		}
	}
	return issuers, nil
}

// githubIssuer reads one --github-host, HOST or HOST=ISSUER. A host in capitals
// is the same host, and a port, a dot at the end or a letter outside ASCII
// makes it none. An issuer of github.com's is refused for any other host,
// because its tokens would then stand for that host's repositories.
func githubIssuer(text string) (oidc.Issuer, error) {
	name, stated, found := strings.Cut(text, "=")
	host := strings.ToLower(name)
	switch {
	case host == githubHost:
		return enterpriseIssuer(text, stated, found)
	case !serverHost.MatchString(host) || host == gitlabHost || ofGitHub(host):
		return oidc.Issuer{}, fmt.Errorf("--github-host %q names %q, which is not the host of a GitHub Enterprise Server. Name the host alone: --github-host github.example.com", text, name)
	case !found:
		return oidc.GitHubAt(host, "https://"+host+oidc.ServerIssuerPath), nil
	}
	issuer, err := statedIssuer(stated)
	if err != nil || issuer.Scheme != "https" {
		return oidc.Issuer{}, fmt.Errorf("%s %q states an issuer that is not an https:// address of a host, a port and a path", githubHostFlag, text)
	}
	if ofGitHub(strings.ToLower(strings.TrimSuffix(issuer.Hostname(), "."))) {
		return oidc.Issuer{}, fmt.Errorf("%s %q states an issuer of github.com, whose tokens are not the server's", githubHostFlag, text)
	}
	return oidc.GitHubAt(host, stated), nil
}

// enterpriseIssuer reads --github-host github.com=ISSUER: the common issuer, or
// the one an enterprise there has of its own.
func enterpriseIssuer(text, stated string, found bool) (oidc.Issuer, error) {
	switch {
	case !found || stated == oidc.GitHub().URL:
		return oidc.GitHub(), nil
	case oidc.EnterpriseIssuer.MatchString(stated):
		return oidc.GitHubAt(githubHost, stated), nil
	}
	return oidc.Issuer{}, fmt.Errorf("--github-host %q states an issuer that github.com does not use: it is https://token.actions.githubusercontent.com, and behind it a slash and your enterprise's name where the enterprise has an issuer of its own", text)
}

// ofGitHub reports whether a host is github.com's own or a name below one.
func ofGitHub(host string) bool {
	return slices.ContainsFunc([]string{githubHost, "githubusercontent.com"}, func(own string) bool {
		return host == own || strings.HasSuffix(host, "."+own)
	})
}

// gitlabIssuer reads one --gitlab-host, HOST or HOST=ISSUER. The issuer is kept
// as written, because a token's is compared with it character for character.
func gitlabIssuer(text string) (oidc.Issuer, error) {
	name, stated, found := strings.Cut(text, "=")
	host := strings.ToLower(name)
	if !bindingHost.MatchString(host) || host == githubHost {
		return oidc.Issuer{}, fmt.Errorf("--gitlab-host %q names %q, which is not a GitLab host. Name the host alone, and state an issuer with a port or a path after it: --gitlab-host gitlab.example.com=https://gitlab.example.com:8443", text, name)
	}
	if !found {
		return oidc.GitLabAt(host, "https://"+name), nil
	}
	if host == gitlabHost {
		return oidc.Issuer{}, fmt.Errorf("--gitlab-host %q states an issuer for gitlab.com, which has its own and is trusted without the flag", text)
	}
	if _, err := statedIssuer(stated); err != nil {
		return oidc.Issuer{}, fmt.Errorf("--gitlab-host %q states an issuer that is not an https:// or http:// address of a host, a port and a path", text)
	}
	return oidc.GitLabAt(host, stated), nil
}

// statedIssuer reads an issuer an operator stated after a host.
func statedIssuer(stated string) (*url.URL, error) {
	issuer, err := url.Parse(stated)
	if err != nil {
		return nil, err
	}
	if (issuer.Scheme != "https" && issuer.Scheme != "http") || issuer.Hostname() == "" || issuer.User != nil || strings.ContainsAny(stated, "?#") {
		return nil, errors.New("not an address of a host, a port and a path")
	}
	return issuer, nil
}

// Main runs costroid serve until ctx ends and returns an exit code. An
// interrupt stops the service as SIGTERM does: it drains its requests, and
// exits with its own code. The service's log goes to stderr, and stdout holds
// the help page alone, when the command line asks for it.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	options, err := parseServe(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, ServeUsage)
		return 0
	}
	if err == nil {
		forget := cli.OnInterrupt(cli.Interrupt{Own: true})
		defer forget()
		err = run(ctx, options, stderr)
	}
	if err != nil {
		return cli.Fail(stderr, err)
	}
	return 0
}

func required(name string) (string, error) {
	value := os.Getenv(name)
	if value == "" {
		return "", fmt.Errorf("%s is not set", name)
	}
	return value, nil
}

func pseudonymKey() ([]byte, error) {
	text, err := required(envPseudonym)
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return nil, fmt.Errorf("%s is not base64", envPseudonym)
	}
	if len(key) < minPseudonymKeyBytes {
		return nil, fmt.Errorf("%s holds %d bytes, under %d", envPseudonym, len(key), minPseudonymKeyBytes)
	}
	return key, nil
}

// webhookSecret reads the GitHub App's webhook secret. Unset, the route is
// not served and the secret is nil.
func webhookSecret() ([]byte, error) {
	secret := os.Getenv(envWebhook)
	if secret == "" {
		return nil, nil
	}
	if len(secret) < minWebhookSecretLen {
		return nil, fmt.Errorf("%s holds %d bytes, under %d", envWebhook, len(secret), minWebhookSecretLen)
	}
	return []byte(secret), nil
}

// githubApp configures the webhook route, or answers nil when no secret is
// set. Without hosts the service holds no App key, so an approve press posts
// nothing.
func githubApp(secret []byte, hosts RepositoryHosts, ledger *store.Store, logger *slog.Logger) *GitHubApp {
	if secret == nil {
		logger.Info("webhook route not served", "path", webhookPath, "reason", envWebhook+" is not set")
		return nil
	}
	if hosts == nil {
		logger.Info("webhook route served", "path", webhookPath)
	} else {
		logger.Info("webhook route served", "path", webhookPath, "approve_button", "posts as the GitHub App, signed by its KMS key")
	}
	return &GitHubApp{Secret: secret, Installations: ledger, Deliveries: ledger.Deliveries(scm.DeliveryRetention), Hosts: hosts}
}

func run(ctx context.Context, options serveOptions, stderr io.Writer) error {
	databaseURL, err := required(envDatabase)
	if err != nil {
		return err
	}
	secret, err := webhookSecret()
	if err != nil {
		return err
	}
	audience, err := required(envAudience)
	if err != nil {
		return err
	}
	if err := ownAudience(audience, options.issuers); err != nil {
		return err
	}
	key, err := pseudonymKey()
	if err != nil {
		return err
	}
	pinned, err := catalog.Load()
	if err != nil {
		return err
	}
	// Under --quiet the log keeps its warnings and errors.
	level := slog.LevelInfo
	if cli.Quiet(stderr) {
		level = slog.LevelWarn
	}
	logger := slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: level}))
	wait := newDatabaseWait(logger)
	ownerURL := os.Getenv(envMigration)
	if ownerURL != "" {
		if err := wait.until(ctx, ownerURL, func() error { return store.Migrate(ctx, ownerURL) }); err != nil {
			return err
		}
	}
	var ledger *store.Store
	err = wait.until(ctx, databaseURL, func() (err error) {
		ledger, err = store.Open(ctx, databaseURL)
		return err
	})
	if err != nil {
		return err
	}
	defer ledger.Close()
	carried, err := bindOwners(ctx, ledger, ownerURL, options, logger)
	if err != nil {
		return err
	}
	counters := egress.NewCounters(ledger, time.Now, logger)
	gate := egress.New(options.egressAllow, counters)
	logAllowlist(logger, gate, options.issuers)
	hosts, err := appKeyHosts(os.Getenv, scm.DefaultAPI, gate, logger)
	if err != nil {
		return err
	}
	config := Config{
		Ledger:             ledger,
		Verifier:           oidc.NewVerifier(audience, gate.Client(keySetTimeout), nil, options.issuers...),
		Catalog:            pinned,
		PseudonymKey:       key,
		GatewayEnvironment: cmp.Or(os.Getenv(envGatewayEnv), defaultGatewayEnvironment),
		Spend:              ledger,
		App:                githubApp(secret, hosts, ledger, logger),
		CarriedLogins:      carried,
		Logger:             logger,
	}
	service := New(config)
	background, stop := context.WithCancel(ctx)
	flushed, processed := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(flushed)
		counters.Run(background, egressFlushInterval)
	}()
	go func() {
		defer close(processed)
		service.ProcessWebhooks(background)
	}()
	err = listen(ctx, options.addr, service.Handler(), logger)
	stop()
	<-flushed
	<-processed
	return err
}

// ownAudience refuses GitHub's default audience, the URL of the repository's
// owner on github.com or on a trusted server. A workflow that asks for a token without naming an
// audience gets that one, whatever service it meant the token for, so a token
// minted for any other service would pass here too.
func ownAudience(audience string, issuers []oidc.Issuer) error {
	text := strings.ToLower(strings.TrimSpace(audience))
	if !strings.Contains(text, "://") {
		text = "https://" + text
	}
	parsed, err := url.Parse(text)
	if err == nil && slices.ContainsFunc(issuers, func(issuer oidc.Issuer) bool {
		return issuer.Kind == oidc.GitHubActions && strings.TrimPrefix(parsed.Hostname(), "www.") == issuer.Host
	}) {
		return fmt.Errorf("%s is GitHub's default audience, which a token for any other service also carries. Set an audience of this service's own, such as https://costroid.example", envAudience)
	}
	return nil
}

// logAllowlist states the list once, and names each trusted issuer whose keys
// it cannot reach, so a refusal at the first token is no surprise.
func logAllowlist(logger *slog.Logger, gate *egress.Gate, issuers []oidc.Issuer) {
	logger.Info("egress allowlist", "hosts", gate.Hosts())
	seen := make([]string, 0, len(issuers))
	for _, issuer := range issuers {
		host := issuer.KeySetHost()
		if gate.Allows(host) || slices.Contains(seen, host) {
			continue
		}
		seen = append(seen, host)
		logger.Warn("egress allowlist does not cover this issuer", "issuer", issuer.URL, "host", host, "add", egress.Flag)
	}
}

// bindOwners resolves each binding the command line states. A login the
// ledger does not hold is refused, since a new owner is bound by its id. Each
// id no binding holds joins the instance's tenant. Every binding of that
// tenant is then logged. It answers the bindings by login the command line
// states, which alone a token may carry over to its owner's id.
func bindOwners(ctx context.Context, ledger *store.Store, ownerURL string, options serveOptions, logger *slog.Logger) (map[string]bool, error) {
	named := map[store.TenantID]bool{}
	var missing []store.Binding
	for _, binding := range options.bindings {
		tenant, err := boundTenant(ctx, ledger, binding)
		switch {
		case errors.Is(err, store.ErrNotFound) && binding.ID == "":
			return nil, cli.Mistaken("serve", loginRefused(binding, options.issuers))
		case errors.Is(err, store.ErrNotFound):
			missing = append(missing, binding)
		case err != nil:
			return nil, err
		default:
			named[tenant] = true
		}
	}
	if len(missing) > 0 {
		tenant, err := joinTenant(ctx, ownerURL, named, missing, options.issuers)
		if err != nil {
			return nil, err
		}
		named[tenant] = true
	}
	return statedLogins(options.bindings), logBindings(ctx, ledger, named, options, logger)
}

func boundTenant(ctx context.Context, ledger *store.Store, binding store.Binding) (store.TenantID, error) {
	if binding.ID == "" {
		return ledger.TenantForLogin(ctx, binding.Host, binding.Owner)
	}
	admission, err := ledger.TenantForOwnerID(ctx, store.Owner{Host: binding.Host, ID: binding.ID})
	return admission.Tenant, err
}

// loginRefused names a binding by login the ledger does not hold. Pinning it
// would trust whoever sends first, and a ledger with no jobs loses none.
func loginRefused(binding store.Binding, issuers []oidc.Issuer) error {
	return fmt.Errorf("--bind %s:%s names an owner by login, and a login can change hands. Name it by its id: --bind %s. %s says where to find the id",
		binding.Host, binding.Owner, bindingFlag(kindOf(issuers, binding.Host), binding.Host, "<id>"), cli.Documentation+"/serve#bind-an-owner-by-its-id")
}

// joinTenant gives the bindings no tenant holds to the instance's one tenant:
// the tenant the other bindings stated are in, or the ledger's only tenant, or
// a new one in a ledger that holds none.
func joinTenant(ctx context.Context, ownerURL string, named map[store.TenantID]bool, missing []store.Binding, issuers []oidc.Issuer) (store.TenantID, error) {
	if ownerURL == "" {
		return store.TenantID{}, fmt.Errorf("--bind needs %s", envMigration)
	}
	first := bindingFlag(kindOf(issuers, missing[0].Host), missing[0].Host, missing[0].ID)
	if len(named) > 1 {
		return store.TenantID{}, fmt.Errorf("--bind %s cannot join this instance's tenant: the other bindings stated are in %d tenants. State the bindings of one tenant", first, len(named))
	}
	if len(named) == 1 {
		tenant := slices.Collect(maps.Keys(named))[0]
		return tenant, store.Bind(ctx, ownerURL, tenant, missing)
	}
	held, err := store.Tenants(ctx, ownerURL)
	if err != nil {
		return store.TenantID{}, err
	}
	switch len(held) {
	case 0:
		tenant, err := store.NewTenantID()
		if err != nil {
			return store.TenantID{}, err
		}
		return tenant, store.Provision(ctx, ownerURL, store.Tenant{ID: tenant, Name: "self-hosted", Bindings: missing})
	case 1:
		return held[0], store.Bind(ctx, ownerURL, held[0], missing)
	}
	return store.TenantID{}, fmt.Errorf("--bind %s cannot join this instance's tenant: the ledger holds %d tenants, and no binding stated is in one. State a binding the tenant holds beside it", first, len(held))
}

// statedLogins are the bindings by login the command line states, which start
// found in the ledger, by store.LoginKey.
func statedLogins(bindings []store.Binding) map[string]bool {
	stated := map[string]bool{}
	for _, binding := range bindings {
		if binding.ID == "" {
			stated[store.LoginKey(binding.Host, binding.Owner)] = true
		}
	}
	return stated
}

// logBindings states at start each binding by login of the instance's tenants:
// one the command line does not state, which no token carries over, or one it
// states, not yet carried over, and each name carried over to an id. Then each
// id the command line states.
func logBindings(ctx context.Context, ledger *store.Store, tenants map[store.TenantID]bool, options serveOptions, logger *slog.Logger) error {
	carried := statedLogins(options.bindings)
	for _, tenant := range slices.SortedFunc(maps.Keys(tenants), func(a, b store.TenantID) int { return strings.Compare(a.String(), b.String()) }) {
		logins, err := ledger.LoginBindings(ctx, tenant)
		if err != nil {
			return err
		}
		for _, login := range logins {
			if !carried[login.Key] {
				logger.Warn("binding by login, not stated", "binding", login.Key,
					"note", "the command line does not state it, so its tokens are not carried over; the ids it carried over stay bound")
			} else if len(login.Pins) == 0 {
				logger.Warn("binding by login, not yet carried", "binding", login.Key, "ends", loginsEnd,
					"next", "the next verified token of this login pins its owner id")
			}
			host, _, _ := strings.Cut(login.Key, ":")
			for _, pin := range login.Pins {
				logger.Warn("binding by login, carried by its owner id", "binding", login.Key, "name", pin.Name,
					"owner_id", pin.ID, "pinned_at", pin.At, "replace_with", bindingFlag(kindOf(options.issuers, host), host, pin.ID))
			}
		}
	}
	for _, binding := range options.bindings {
		if binding.ID != "" {
			logger.Info("binding by owner id", "binding", bindingFlag(kindOf(options.issuers, binding.Host), binding.Host, binding.ID), "first_token", "none since start")
		}
	}
	return nil
}

func listen(ctx context.Context, addr string, handler http.Handler, logger *slog.Logger) error {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	done := make(chan error, 1)
	go func() {
		<-ctx.Done()
		stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		done <- server.Shutdown(stop)
	}()
	logger.Info("listening", "addr", listener.Addr().String())
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return <-done
}
