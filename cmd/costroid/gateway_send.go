package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/gateway"
)

// statementPace is how often a statement of mint or close is sent again, and
// for how long unless --send-for says otherwise, to a ledger and to Costroid Platform alike. Costroid Platform
// answers INSTALLATION_PROOF_KEYS_UNAVAILABLE, and costroid serve
// ISSUER_KEYS_UNAVAILABLE, with a Retry-After of 60 s, and each asks for the
// same token again inside its window of 300 s. So the bound is 150 s: a
// statement goes three times at that pace, and half the window is left. The
// bound is the command's, not each destination's: both are sent in turns
// inside it.
var statementPace = verdictPace{interval: 2 * time.Second, limit: 150 * time.Second, every: saidEvery}

// retryAfterSecond is one second of a Retry-After.
var retryAfterSecond = time.Second

// statement is one write of mint or close on its way to one destination: a
// ledger of the team's own, or Costroid Platform.
type statement struct {
	// to names the destination, as a wait names it.
	to string
	// send sends the write once and answers how that ended.
	send func(context.Context) error
	// err is how the last send ended, due is when the next is made, and
	// done says none is.
	err  error
	due  time.Time
	done bool
	// waited says the statement has waited once, which said why.
	waited bool
}

// finalFailure is a failure of a statement that sending it again cannot
// cure, such as GitHub issuing no token for it.
type finalFailure struct{ error }

func (f finalFailure) Unwrap() error { return f.error }

// sendEach sends each statement in turn, on this goroutine, and sends one
// again when its destination answered a server error or could not be
// reached: after the Retry-After the answer named, in whole seconds, or the
// pace's interval, whichever is longer, while the send after the wait would
// start inside bound from the first send. One limit holds every
// statement, so a ledger and a platform that are both down take one bound
// between them. An answer that refuses the write is never sent again. The
// first wait of each statement says why, and every wait says what for.
func sendEach(ctx context.Context, bound time.Duration, what string, stderr io.Writer, statements ...*statement) {
	deadline := time.Now().Add(bound)
	waiting := stillWaiting{stderr: stderr, every: statementPace.every, limit: bound}
	for {
		var next *statement
		for _, s := range statements {
			if s == nil || s.done {
				continue
			}
			if !time.Now().Before(s.due) {
				s.err = s.send(ctx)
				wait, later := sendAgainAfter(s.err)
				if !later || time.Now().Add(wait).After(deadline) {
					s.done = true
					continue
				}
				if !s.waited {
					cli.Say(stderr, "costroid: %v, so it is sent again for up to %s\n", s.err, span(bound))
					s.waited = true
				}
				s.due = time.Now().Add(wait)
			}
			if next == nil || s.due.Before(next.due) {
				next = s
			}
		}
		if next == nil {
			return
		}
		waiting.what = waitedFor(what, statements)
		if !waiting.sleep(ctx, time.Until(next.due)) {
			return
		}
	}
}

// waitedFor names the destinations still to take what is stated.
func waitedFor(what string, statements []*statement) string {
	var to []string
	for _, s := range statements {
		if s != nil && !s.done {
			to = append(to, s.to)
		}
	}
	return strings.Join(to, " and ") + " to take " + what
}

// sendAgainAfter reads how a send ended. A destination that answered a
// server error, or could not be reached, asks for the send later, after the
// Retry-After it named in whole seconds or the pace's interval, whichever is
// longer. Any other answer, a 4xx with a Retry-After among them, and a
// final failure, are the end of the statement.
func sendAgainAfter(err error) (time.Duration, bool) {
	var platformRefusal *refusal
	var ledgerRefusal *gateway.Refusal
	retryAfter := ""
	switch {
	case err == nil, errors.As(err, new(finalFailure)):
		return 0, false
	case errors.As(err, &platformRefusal):
		if platformRefusal.status < http.StatusInternalServerError {
			return 0, false
		}
		retryAfter = platformRefusal.retryAfter
	case errors.As(err, &ledgerRefusal):
		if ledgerRefusal.Status < http.StatusInternalServerError {
			return 0, false
		}
		retryAfter = ledgerRefusal.RetryAfter
	case !unreachable(err):
		return 0, false
	}
	wait := statementPace.interval
	if seconds, parsed := strconv.Atoi(retryAfter); parsed == nil && time.Duration(seconds)*retryAfterSecond > wait {
		wait = time.Duration(seconds) * retryAfterSecond
	}
	return wait, true
}

// unreachable reports a send that got no answer: no address was found, the
// connection was refused or reset, it closed before an answer, or it timed
// out.
func unreachable(err error) bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err, new(*net.OpError)) || errors.As(err, new(*net.DNSError)) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNREFUSED) ||
		errors.As(err, &timeout) && timeout.Timeout()
}

// unanswered reports a statement whose destination still asked for it later,
// or could not be reached, when the bound passed. Sending it again later can
// still deliver it.
func (s *statement) unanswered() bool {
	if s == nil {
		return false
	}
	_, later := sendAgainAfter(s.err)
	return later
}
