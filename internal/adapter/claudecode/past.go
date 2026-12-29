package claudecode

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/focus"
)

// ReadPast reads the requests of every session Claude Code wrote under
// configDir and changed at since or later, each as ReadLastLocal reads it. A
// file last written before since holds no later request, and is not opened.
//
// A session begun as a fork of another starts with copies of its lines, so one
// request can stand in two sessions' files. It is the session's that made it
// where the copy says that it is one, else the one's that was first left.
func ReadPast(configDir string, since time.Time) (adapter.Past, error) {
	paths, err := localFiles(configDir, func(string) bool { return true })
	if err != nil {
		return adapter.Past{}, err
	}
	sessions := make([]pastSession, len(paths))
	adapter.Parallel(len(paths), func(index int) { sessions[index] = readPastSession(paths[index], since) })
	slices.SortStableFunc(sessions, func(a, b pastSession) int {
		return cmp.Or(a.written.Compare(b.written), strings.Compare(a.id, b.id))
	})
	var past adapter.Past
	at := map[string]int{}
	copied, unnamed := map[string]bool{}, map[string]bool{}
	for _, session := range sessions {
		if session.err != nil {
			return adapter.Past{}, session.err
		}
		if session.unread != "" {
			past.Unread = append(past.Unread, session.unread)
			continue
		}
		for _, id := range session.unnamed {
			unnamed[id] = true
		}
		for _, request := range session.requests {
			held, seen := at[request.ID]
			switch {
			case !seen:
				at[request.ID], copied[request.ID] = len(past.Requests), request.copied
				past.Requests = append(past.Requests, request.PastRequest)
			case copied[request.ID] && !request.copied:
				past.Requests[held], copied[request.ID] = request.PastRequest, false
			}
		}
	}
	past.Unnamed = len(unnamed)
	return past, nil
}

// pastSession is what the files of one session hold.
type pastSession struct {
	id       string
	written  time.Time
	requests []pastRequest
	// unnamed are the messages since the time asked for that name no request.
	unnamed []string
	// unread is the first file with a line that cannot be read, and err says
	// that the files could not be listed.
	unread string
	err    error
}

type pastRequest struct {
	adapter.PastRequest
	copied bool
}

func readPastSession(file string, since time.Time) pastSession {
	session := pastSession{id: sessionOf(file)}
	files, err := changedSince(file, since)
	if err != nil {
		return pastSession{err: err}
	}
	builder := newRequestBuilder(focus.CacheWrite1h)
	var first, last time.Time
	for _, written := range files {
		facts, err := builder.read(written.Path)
		// A line that cannot be read can hold a request, and so its cost.
		if err != nil || facts.skipped > 0 {
			return pastSession{id: session.id, written: written.At, unread: written.Path}
		}
		if first.IsZero() {
			first = facts.first
		}
		last = latest(last, facts.last)
		session.written = latest(session.written, written.At)
	}
	for id, at := range builder.unnamed {
		if !at.Before(since) {
			session.unnamed = append(session.unnamed, id)
		}
	}
	for _, request := range builder.requests(first, last) {
		if request.Model == syntheticModel {
			continue
		}
		where := builder.places[request.ID]
		session.requests = append(session.requests, pastRequest{
			PastRequest: adapter.PastRequest{Request: request, Session: session.id, Dir: where.dir, Branch: where.branch},
			copied:      where.copied,
		})
	}
	return session
}

// changedSince are a session's main file and its subagents', those of them
// last written at since or later.
func changedSince(file string, since time.Time) ([]adapter.Written, error) {
	subagents, err := globUnder(strings.TrimSuffix(file, ".jsonl"), "subagents", "*.jsonl")
	if err != nil {
		return nil, err
	}
	return adapter.WrittenSince(append([]string{file}, subagents...), since), nil
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
