package server

import (
	"bytes"
	"context"
	"encoding/pem"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/oidc"
	"github.com/Costroid/costroid/internal/oidc/oidctest"
	"github.com/Costroid/costroid/internal/store"
	"github.com/Costroid/costroid/internal/store/storetest"
)

const ghesHost = "github.example.com"

func TestServeRefusesAGitHubHostNoTokenCouldName(t *testing.T) {
	for _, hosts := range [][]string{
		{"https://github.example.com"},
		{"github.example.com:8443"},
		{"github.example.com."},
		{"github.example.com/acme"},
		{"gïthub.example.com"},
		{""},
		{"gitlab.com"},
		{"github.com."},
		{"github.com=https://token.actions.githubusercontent.com/"},
		{"github.com=https://token.actions.githubusercontent.com/octo/more"},
		{"github.com=https://token.actions.githubusercontent.com/octo?a=b"},
		{"github.com=http://token.actions.githubusercontent.com/octo"},
		{"github.com=https://token.actions.githubusercontent.com:8443/octo"},
		{"github.com=https://token.actions.githubusercontent.com.example.com/octo"},
		{"github.com=https://github.example.com/_services/token"},
		{"api.github.com"},
		{"token.actions.githubusercontent.com"},
		{"github.example.com="},
		{"github.example.com=github.example.com:8443"},
		{"github.example.com=http://github.example.com/_services/token"},
		{"github.example.com=https://user@github.example.com"},
		{"github.example.com=https://token.actions.githubusercontent.com"},
		{"github.example.com=https://TOKEN.actions.githubusercontent.com:443"},
		{"github.example.com=https://token.actions.githubusercontent.com./acme"},
		{"github.example.com=https://gitlab.com"},
		{"one.example.com=https://keys.example.com", "two.example.com=https://keys.example.com"},
	} {
		var args []string
		for _, host := range hosts {
			args = append(args, "--github-host", host)
		}
		var stderr bytes.Buffer
		if code := Main(context.Background(), args, new(bytes.Buffer), &stderr); code != cli.ExitUsage || !strings.Contains(stderr.String(), "--github-host ") {
			t.Errorf("%v: exit %d: %s", hosts, code, stderr.String())
		}
	}
	var stderr bytes.Buffer
	args := []string{"--github-host", "scm.example.com", "--gitlab-host", "scm.example.com"}
	if code := Main(context.Background(), args, new(bytes.Buffer), &stderr); code != cli.ExitUsage || !strings.Contains(stderr.String(), "a server of another kind") {
		t.Errorf("one host as both: exit %d: %s", code, stderr.String())
	}
}

// TestAGitHubHostInCapitalsIsTheSameHost states one server in two spellings,
// and binds an owner there and the same number with no host, which stays
// github.com's.
func TestAGitHubHostInCapitalsIsTheSameHost(t *testing.T) {
	options, err := parseServe([]string{
		"--github-host", "GitHub.Example.com", "--github-host", ghesHost,
		"--bind", "github-owner:42@" + ghesHost, "--bind", "github-owner:42",
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if len(options.issuers) != 3 || options.issuers[2] != oidc.GitHubAt(ghesHost, "https://"+ghesHost+"/_services/token") {
		t.Errorf("trusts %+v", options.issuers)
	}
	want := []store.Binding{{Host: ghesHost, ID: "42"}, {Host: "github.com", ID: "42"}}
	if len(options.bindings) != 2 || options.bindings[0] != want[0] || options.bindings[1] != want[1] {
		t.Errorf("binds %+v", options.bindings)
	}
	for i, says := range []string{"github-owner:42@" + ghesHost, "github-owner:42"} {
		binding := options.bindings[i]
		if got := bindingFlag(kindOf(options.issuers, binding.Host), binding.Host, binding.ID); got != says {
			t.Errorf("the log names %s, want %s", got, says)
		}
	}
}

// TestATokenOpensNoOwnerOfTheOtherGitHub binds one owner of github.com, then
// the owner of the same name and number on a server, and sends each one's rows
// under a token of the other: the same repository, owner and ids.
func TestATokenOpensNoOwnerOfTheOtherGitHub(t *testing.T) {
	for _, bound := range []string{"github.com", ghesHost} {
		w, ledger := memoryWorld(t)
		server := oidctest.NewServer(t)
		w.server.Verifier = oidc.NewVerifier(audience, server.Server.Client(), func() time.Time { return testNow },
			oidc.Issuer{Kind: oidc.GitHubActions, URL: w.issuer.URL(), JWKSURL: w.issuer.URL() + "/keys", Host: "github.com"},
			oidc.GitHubAt(ghesHost, server.ServerIssuer()))
		clear(ledger.owners)
		ledger.owners[store.BindingKey(bound, oidctest.ID("acme"))] = tenantID(t, tenantA)
		ofServer := w.claims()
		ofServer["iss"] = server.ServerIssuer()
		for host, token := range map[string]string{"github.com": w.token(), ghesHost: server.Token(ofServer)} {
			got := w.rows(token, lines(t, row("req-1", focus.Output, 100)))
			if host != bound {
				if got.want(t, http.StatusForbidden).code(t) != codeNoTenant || len(ledger.stored(t, tenantA)) > 1 {
					t.Errorf("%s bound, a token of %s: %s", bound, host, got.body)
				}
				continue
			}
			got.want(t, http.StatusOK)
			if repo := ledger.only(t, tenantA).Row.Tags[store.TagRepo]; repo != host+"/acme/widgets" {
				t.Errorf("the row is of %s", repo)
			}
		}
	}
}

// TestServeTakesTheTokensOfACompanysGitHub runs serve as its own process beside
// a server whose certificate no public authority signed. It takes the server's
// token once SSL_CERT_DIR holds the certificate. Before that it stores nothing,
// answers that it cannot read the keys, and its log says what to do.
func TestServeTakesTheTokensOfACompanysGitHub(t *testing.T) {
	db := storetest.New(t)
	serveEnv(t, db)
	server := oidctest.NewServer(t)
	certificates := t.TempDir()
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Server.Certificate().Raw})
	if err := os.WriteFile(filepath.Join(certificates, "company.crt"), certificate, 0o600); err != nil {
		t.Fatal(err)
	}
	claims := map[string]any{
		"iss": server.ServerIssuer(), "aud": audience, "exp": time.Now().Add(time.Hour).Unix(),
		"repository": "acme/widgets", "repository_owner": "acme", "repository_owner_id": "42", "run_id": acmeRun, "run_attempt": "1",
		"sha": acmeSHA, "actor": "octo-dev", "event_name": "pull_request", "ref": "refs/pull/7/merge",
	}
	token := server.Token(claims)
	for _, tc := range []struct {
		directory string
		status    int
		says      string
	}{
		{t.TempDir(), http.StatusServiceUnavailable, "put your company's certificate in a directory and name it in SSL_CERT_DIR"},
		{certificates, http.StatusOK, "github-owner:42@127.0.0.1"},
	} {
		address, log := serveProcess(t, []string{"SSL_CERT_DIR=" + tc.directory},
			"--github-host", "127.0.0.1="+server.ServerIssuer(), "--bind", "github-owner:42@127.0.0.1", "--egress-allow", "127.0.0.1")
		request, err := http.NewRequest(http.MethodGet, "http://"+address+"/v1/pulls/7?repo=127.0.0.1/acme/widgets", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != tc.status || !strings.Contains(log.String(), tc.says) {
			t.Errorf("status %d, want %d and a log that says %q\n%s", response.StatusCode, tc.status, tc.says, log)
		}
	}
}

// serveProcess runs serve as a process of its own, whose environment holds env
// too, and stops it with the test. Go reads the certificates a process trusts
// once, so a test of them needs a new process.
func serveProcess(t *testing.T, env []string, args ...string) (string, *lockedBuffer) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	log, done := &lockedBuffer{}, make(chan struct{})
	command := exec.Command(self, append([]string{"--addr", anyPort}, args...)...)
	command.Env = append(append(os.Environ(), servesMain+"=1"), env...)
	command.Stderr = log
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { defer close(done); _ = command.Wait() }()
	t.Cleanup(func() { _ = command.Process.Signal(syscall.SIGTERM); <-done })
	return listeningAddress(t, log, done), log
}

// TestAnEnterprisesOwnIssuerIsTrustedOnlyWhereItIsStated states the issuer of an
// enterprise on github.com. By default none with a name behind it is trusted.
// Stated, it stands in place of the common one, unless that is stated too.
func TestAnEnterprisesOwnIssuerIsTrustedOnlyWhereItIsStated(t *testing.T) {
	const common = "https://token.actions.githubusercontent.com"
	for _, tc := range []struct {
		flags []string
		want  []string
	}{
		{nil, []string{common}},
		{[]string{"github.com"}, []string{common}},
		{[]string{"GitHub.com=" + common + "/octo"}, []string{common + "/octo"}},
		{[]string{"github.com=" + common + "/octo", "github.com=" + common}, []string{common + "/octo", common}},
		{[]string{ghesHost}, []string{common, "https://" + ghesHost + "/_services/token"}},
	} {
		issuers, err := trustedIssuers(tc.flags, nil)
		if err != nil {
			t.Fatalf("%v: %v", tc.flags, err)
		}
		var got []string
		for _, issuer := range issuers {
			if issuer.Kind != oidc.GitHubActions {
				continue
			}
			got = append(got, issuer.URL)
			if want := issuer.URL != "https://"+ghesHost+"/_services/token"; (issuer.Host == "github.com") != want {
				t.Errorf("%s is of %s", issuer.URL, issuer.Host)
			}
			if own := issuer.URL != common; own != (issuer.DiscoveryURL == issuer.URL+"/.well-known/openid-configuration") {
				t.Errorf("%s: its keys are read at %q%q", issuer.URL, issuer.JWKSURL, issuer.DiscoveryURL)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%v trusts %v, want %v", tc.flags, got, tc.want)
		}
	}
}
