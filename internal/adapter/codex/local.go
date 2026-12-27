package codex

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/focus"
)

// ReadLastLocal reads, of the sessions Codex wrote under home, the one used
// last of those that began or took a turn in a working directory under roots,
// with its subagents' threads and its reviewer's. It reads none last written
// before since. unread counts the sessions a line of which cannot be read, and
// that may have been used later.
func ReadLastLocal(home string, roots []string, since time.Time) (last adapter.LocalSession, found bool, unread int, err error) {
	names, err := fs.Glob(os.DirFS(home), rolloutPattern)
	if err != nil {
		return adapter.LocalSession{}, false, 0, err
	}
	threads := localThreads{}
	for _, name := range names {
		threads.add(filepath.Join(home, filepath.FromSlash(name)))
	}
	config := filepath.Join(home, "config.toml")
	asked := asked{modelFrom(nil, config), tierFrom(nil, config)}
	last, found, unread = adapter.ReadLastUsed(threads.sessions(since), func(file adapter.LocalFile) (adapter.LocalSession, bool, error) {
		meta := threads[file.Path].meta
		if !adapter.Inside(meta.CWD, roots) && !turnedTo(file.Path, roots) {
			return adapter.LocalSession{}, false, nil
		}
		return readThread(home, file, meta, asked)
	})
	return last, found, unread, nil
}

// localThreads are the threads of a developer's Codex home by their file.
type localThreads map[string]localThread

type localThread struct {
	meta    sessionMeta
	written time.Time
}

func (t localThreads) add(path string) {
	meta, whole := firstMeta(path, time.Time{})
	info, err := os.Stat(path)
	// A file that went away since it was listed holds nothing to read.
	if whole && meta.ID != "" && err == nil {
		t[path] = localThread{meta, info.ModTime()}
	}
}

// sessions are the files of the threads no other started. Each was last
// written when its own file was, or that of a thread it started: a session
// works on in its subagents' files alone.
func (t localThreads) sessions(since time.Time) []adapter.LocalFile {
	parents := map[string]string{}
	for _, thread := range t {
		if startedByAnother(thread.meta.ThreadSource, thread.meta.Source) && thread.meta.SessionID != thread.meta.ID {
			parents[thread.meta.ID] = thread.meta.SessionID
		}
	}
	written := map[string]time.Time{}
	for _, thread := range t {
		id := thread.meta.ID
		// No chain of parents is longer than the threads there are.
		for range len(t) {
			written[id] = later(written[id], thread.written)
			parent, started := parents[id]
			if !started {
				break
			}
			id = parent
		}
	}
	var files []adapter.LocalFile
	for path, thread := range t {
		if startedByAnother(thread.meta.ThreadSource, thread.meta.Source) || written[thread.meta.ID].Before(since) {
			continue
		}
		files = append(files, adapter.LocalFile{Path: path, Written: written[thread.meta.ID]})
	}
	slices.SortFunc(files, func(a, b adapter.LocalFile) int { return strings.Compare(a.Path, b.Path) })
	return files
}

// turnedTo reports whether a thread took a turn in a working directory under
// roots. A thread taken up again can go on in another directory than the one
// it began in, and each turn_context line records its own.
func turnedTo(path string, roots []string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for line := range bytes.Lines(data) {
		if !bytes.Contains(line, []byte(`"turn_context"`)) {
			continue
		}
		var entry struct {
			Type    string `json:"type"`
			Payload struct {
				CWD string `json:"cwd"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &entry) == nil && entry.Type == "turn_context" && adapter.Inside(entry.Payload.CWD, roots) {
			return true
		}
	}
	return false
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
