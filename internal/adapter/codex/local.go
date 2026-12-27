package codex

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/focus"
)

// ReadLastLocal reads, of the sessions Codex wrote under home, the one used
// last of those started in a working directory under roots, with its
// subagents' threads and its reviewer's. unread counts the sessions a line
// of which cannot be read, and that may have been used later.
func ReadLastLocal(home string, roots []string) (last adapter.LocalSession, found bool, unread int, err error) {
	names, err := fs.Glob(os.DirFS(home), rolloutPattern)
	if err != nil {
		return adapter.LocalSession{}, false, 0, err
	}
	var files []adapter.LocalFile
	for _, name := range names {
		path := filepath.Join(home, filepath.FromSlash(name))
		// A file that went away since it was listed holds nothing to read.
		if info, err := os.Stat(path); err == nil {
			files = append(files, adapter.LocalFile{Path: path, Written: info.ModTime()})
		}
	}
	config := filepath.Join(home, "config.toml")
	asked := asked{modelFrom(nil, config), tierFrom(nil, config)}
	last, found, unread = adapter.ReadLastUsed(files, func(file adapter.LocalFile) (adapter.LocalSession, bool, error) {
		meta, whole := firstMeta(file.Path, time.Time{})
		if !whole || startedByAnother(meta.ThreadSource, meta.Source) || !adapter.Inside(meta.CWD, roots) {
			return adapter.LocalSession{}, false, nil
		}
		return readThread(home, file, meta, asked)
	})
	return last, found, unread, nil
}

// readThread is the session of one thread and of the threads it started. A
// line Codex has not finished writing is left for a later reading.
func readThread(home string, file adapter.LocalFile, meta sessionMeta, asked asked) (adapter.LocalSession, bool, error) {
	opened, err := os.Open(file.Path)
	if err != nil {
		return adapter.LocalSession{}, false, err
	}
	main := subagentFile{file: rolloutFile{file: opened}, log: rolloutLog{thread: meta.ID, opened: true}}
	defer main.file.close()
	lines, err := main.file.lines()
	if err != nil {
		return adapter.LocalSession{}, false, err
	}
	var first rolloutEntry
	if err := json.Unmarshal(lines[0], &first); err != nil {
		return adapter.LocalSession{}, false, err
	}
	var started subagents
	defer started.close()
	reads := append([]subagentRead{{sub: &main, lines: lines}}, started.read(home, meta.ID, first.Timestamp)...)

	report := adapter.Report{SessionID: meta.ID, AgentVersion: meta.CLIVersion, CostBasis: focus.ListEquivalent, CostSource: costSourceRollout}
	written := file.Written
	logs := make([]*rolloutLog, 0, len(reads))
	for _, read := range reads {
		if read.err != nil {
			return adapter.LocalSession{}, false, read.err
		}
		log := &read.sub.log
		for _, line := range read.lines {
			log.apply(line, asked)
		}
		if log.problem != "" {
			return adapter.LocalSession{}, false, errors.New(log.problem)
		}
		logs = append(logs, log)
		report.Requests = append(report.Requests, log.requests...)
		if info, err := read.sub.file.file.Stat(); err == nil && info.ModTime().After(written) {
			written = info.ModTime()
		}
	}
	report.Requests = withReviews(report.Requests, logs)
	if reviewsUnseen(logs) {
		report.Warnings = append(report.Warnings, reviewsUnseenWarning)
	}
	session, found := adapter.NewLocalSession(Agent{}.Name(), report, written)
	return session, found, nil
}
