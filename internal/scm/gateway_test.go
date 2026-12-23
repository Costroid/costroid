package scm_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Costroid/costroid/internal/scm"
)

// TestARequestAGatewayDroppedIsSentOnceMore holds that one 502 on a read or on
// the check run does not decide a report, that a second one does, that no
// other write is sent twice, and that the host's own refusal is final.
func TestARequestAGatewayDroppedIsSentOnceMore(t *testing.T) {
	read := func(g *scm.GitHub) error { _, err := g.PullRequest(context.Background(), 7); return err }
	check := func(g *scm.GitHub) error {
		_, err := g.PostCheck(context.Background(), scm.CheckRun{Name: "costroid"})
		return err
	}
	comment := func(g *scm.GitHub) error { return g.UpsertComment(context.Background(), 7, "marker", "body") }
	for name, tc := range map[string]struct {
		status, failures int
		call             func(*scm.GitHub) error
		asked            int
		fails            bool
	}{
		"a read, dropped once":      {http.StatusBadGateway, 1, read, 2, false},
		"a read, dropped twice":     {http.StatusServiceUnavailable, 2, read, 2, true},
		"a read the host refuses":   {http.StatusInternalServerError, 1, read, 1, true},
		"a check run, dropped once": {http.StatusGatewayTimeout, 1, check, 2, false},
		"a comment, dropped once":   {http.StatusBadGateway, 1, comment, 1, true},
	} {
		t.Run(name, func(t *testing.T) {
			asked := 0
			host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if name == "a comment, dropped once" && r.Method == http.MethodGet {
					_, _ = w.Write([]byte("[]"))
					return
				}
				asked++
				if asked <= tc.failures {
					w.WriteHeader(tc.status)
					return
				}
				_, _ = w.Write([]byte(`{"id": 7}`))
			}))
			defer host.Close()
			github, err := scm.NewGitHub(scm.GitHubOptions{API: host.URL, Repository: "example/widgets", Tokens: scm.StaticToken("t"), Client: http.DefaultClient})
			if err != nil {
				t.Fatal(err)
			}
			err = tc.call(github)
			if (err != nil) != tc.fails || asked != tc.asked {
				t.Errorf("asked %d times and answered %v, want %d", asked, err, tc.asked)
			}
		})
	}
}
