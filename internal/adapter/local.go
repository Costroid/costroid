package adapter

import (
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// LocalSession is one session an agent wrote to files on a developer's
// machine, with its subagents' requests.
type LocalSession struct {
	// Agent is the adapter's name.
	Agent  string
	Report Report
	// Began is when the first request started, and Last when the last one
	// ended.
	Began, Last time.Time
	// Written is when the session's files were last written.
	Written time.Time
}

// NewLocalSession states a session's times from the requests of its report. It
// is false for a session that holds none, or states no time for one.
func NewLocalSession(agent string, report Report, written time.Time) (LocalSession, bool) {
	session := LocalSession{Agent: agent, Report: report, Written: written}
	for _, request := range report.Requests {
		if request.Start.IsZero() {
			return LocalSession{}, false
		}
		if session.Began.IsZero() || request.Start.Before(session.Began) {
			session.Began = request.Start
		}
		if request.End.After(session.Last) {
			session.Last = request.End
		}
	}
	return session, len(report.Requests) > 0
}

// LocalFile is a session's main file, and when the session was last written.
type LocalFile struct {
	Path    string
	Written time.Time
}

// ReadLastUsed reads sessions from the one last written on, until no file left
// can hold one used later than those read, and answers the one used last. It
// counts the files read answers an error for.
func ReadLastUsed(files []LocalFile, read func(LocalFile) (session LocalSession, found bool, err error)) (last LocalSession, found bool, unread int) {
	files = slices.Clone(files)
	slices.SortStableFunc(files, func(a, b LocalFile) int { return b.Written.Compare(a.Written) })
	for _, file := range files {
		if file.Written.Before(last.Last) {
			break
		}
		session, held, err := read(file)
		if err != nil {
			unread++
			continue
		}
		if held && session.Last.After(last.Last) {
			last, found = session, true
		}
	}
	return last, found, unread
}

// Inside reports a working directory that is one of roots or under one.
func Inside(dir string, roots []string) bool {
	if dir == "" || !filepath.IsAbs(dir) {
		return false
	}
	dir = filepath.Clean(dir)
	return slices.ContainsFunc(roots, func(root string) bool {
		root = filepath.Clean(root)
		return dir == root || strings.HasPrefix(dir, root+string(filepath.Separator))
	})
}
