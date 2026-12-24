package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// A scheduled job speaks to Costroid Platform under one version of the
// integration contract, with a token of one scope, and nobody watches it. So
// it asks again where asking again can help, and says in one sentence why it
// was refused where it cannot.

// tokenEndsSoon is when a job starts to say that its token ends.
const tokenEndsSoon = 14 * 24 * time.Hour

// jobClient follows no redirect, so the token reaches the origin named alone.
func jobClient(stderr io.Writer) *http.Client {
	return asking(&http.Client{
		Timeout:       platformTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, stderr)
}

// jobPlatform is the platform the environment names, spoken to by version.
// unset is the sentence that says it names none.
func jobPlatform(getenv func(string) string, client *http.Client, version contract, unset string) (platform, error) {
	address := getenv(platformVariable)
	if address == "" {
		return platform{}, errors.New(unset)
	}
	origin, err := platformOrigin(address)
	if err != nil {
		return platform{}, errors.New("COSTROID_PLATFORM_URL must be an https origin, such as https://app.costroid.com, or http on a loopback address")
	}
	// A secret pasted with its line end is the same token.
	token := strings.TrimSpace(getenv(platformTokenVariable))
	if err := checkIntegrationToken(token); err != nil {
		return platform{}, err
	}
	target := platform{client: client, origin: origin, token: token}
	target.under(version)
	return target, nil
}

// jobRequest is a request that a job can send twice.
type jobRequest struct {
	method, path string
	// what names the request in a line of the log.
	what    string
	headers map[string]string
	body    []byte
	// busy is the refusal that ends by itself, where the path has one.
	busy string
}

// insist sends a request, and sends it again on a lost connection, a server
// error or a busy platform, every pace.interval for at most pace.limit.
func (p platform) insist(ctx context.Context, pace verdictPace, ask jobRequest) (int, []byte, error) {
	deadline := time.Now().Add(pace.limit)
	for {
		request, err := p.request(ctx, ask.method, ask.path, bytes.NewReader(ask.body))
		if err != nil {
			return 0, nil, err
		}
		for name, value := range ask.headers {
			request.Header.Set(name, value)
		}
		response, data, err := p.do(request, ask.what)
		if err == nil {
			return response.StatusCode, data, nil
		}
		var refused *refusal
		again := !errors.As(err, &refused) || refused.status >= http.StatusInternalServerError || ask.busy != "" && refused.code == ask.busy
		if !again || ctx.Err() != nil || time.Now().Add(pace.interval).After(deadline) {
			return 0, nil, err
		}
		select {
		case <-ctx.Done():
			return 0, nil, ctx.Err()
		case <-time.After(pace.interval):
		}
	}
}

// ofToken says why the platform refused the token of a job that needs scope.
func (r *refusal) ofToken(scope string) string {
	refused := "Costroid Platform refused the token in " + platformTokenVariable
	if r.status == http.StatusForbidden {
		return refused + ", because it does not hold " + scope
	}
	return refused + ", because it ended, was revoked or was never issued: issue a new one there and put it in its place"
}

// readJobToken reads what the platform says of a job's token: its scopes, and
// when it ends.
func readJobToken(data []byte) (tokenAnswer, error) {
	var token tokenAnswer
	err := json.Unmarshal(data, &token)
	if err == nil {
		token.expires, err = time.Parse(time.RFC3339, token.ExpiresAt)
	}
	if err != nil {
		return tokenAnswer{}, errors.New("the answer of Costroid Platform about the token does not say when it ends")
	}
	return token, nil
}

// warnOfEnd says that a token ends soon, and what stops with it.
func warnOfEnd(stderr io.Writer, ends, now time.Time, stops string) {
	if ends.Sub(now) < tokenEndsSoon {
		fmt.Fprintf(stderr, "costroid: warning: the token in %s ends on %s. Issue a new one before then, or %s\n", platformTokenVariable, ends.UTC().Format(time.DateOnly), stops)
	}
}
