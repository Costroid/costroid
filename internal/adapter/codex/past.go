package codex

import (
	"bytes"
	"cmp"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
)

// archivedPattern matches the rollout files of the sessions that codex archive
// put away.
var archivedPattern = path.Join("archived_sessions", "rollout-*.jsonl")

// ReadPast reads the requests of every thread Codex wrote under home and
// changed at since or later, archived ones too, each as ReadLastLocal reads
// it. A file last written before since holds no later request, and is not
// opened. A session with a thread that cannot be read is left out whole.
//
// A thread forked from another can start with copies of its lines, written
// anew with the time of the fork. Such a request is the other thread's, and
// where that thread's file is gone it counts once, at the time its turn began.
func ReadPast(home string, since time.Time) (adapter.Past, error) {
	var paths []string
	for _, pattern := range []string{rolloutPattern, archivedPattern} {
		names, err := fs.Glob(os.DirFS(home), pattern)
		if err != nil {
			return adapter.Past{}, err
		}
		for _, name := range names {
			paths = append(paths, filepath.Join(home, filepath.FromSlash(name)))
		}
	}
	config := filepath.Join(home, "config.toml")
	asked := asked{modelFrom(nil, config), tierFrom(nil, config)}
	files := adapter.WrittenSince(paths, since)
	read := make([]*pastThread, len(files))
	adapter.Parallel(len(files), func(index int) { read[index] = readPastThread(files[index].Path, asked) })
	return pastOf(read), nil
}

// pastThread is what one thread's file says.
type pastThread struct {
	path   string
	id     string
	branch string
	// parent is the thread that started this one, empty when a person did.
	parent string
	began  time.Time
	log    rolloutLog
	// marks and reviewed are where each of the log's requests and reviews
	// was made.
	marks, reviewed []pastMark
	unread          bool
}

// pastMark is where a thread stood when a request settled.
type pastMark struct {
	dir string
	// turn is the turn's id, and total the thread's running total after the
	// request. A copy of the request states the same two.
	turn  string
	total usage
	// copied is when the turn began, for a turn older than the thread: a copy
	// of another's. Zero for the thread's own.
	copied time.Time
}

// readPastThread reads one file up to its last whole line. It is nil for a file
// whose first line is not written yet.
func readPastThread(path string, asked asked) *pastThread {
	thread := &pastThread{path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		thread.unread = true
		return thread
	}
	data = data[:bytes.LastIndexByte(data, '\n')+1]
	if len(data) == 0 {
		return nil
	}
	first, _, _ := bytes.Cut(data, []byte("\n"))
	if !thread.open(first) {
		thread.unread = true
		return thread
	}
	var here pastMark
	for line := range bytes.Lines(data) {
		here.move(line, thread.began)
		thread.log.apply(line, asked)
		here.total = thread.log.settled
		for len(thread.marks) < len(thread.log.requests) {
			thread.marks = append(thread.marks, here)
		}
		for len(thread.reviewed) < len(thread.log.reviews) {
			thread.reviewed = append(thread.reviewed, here)
		}
	}
	thread.unread = thread.log.problem != ""
	return thread
}

// open reads the file's first line, which says whose thread it is.
func (t *pastThread) open(line []byte) bool {
	var entry rolloutEntry
	var meta sessionMeta
	if json.Unmarshal(line, &entry) != nil || entry.Type != "session_meta" || json.Unmarshal(entry.Payload, &meta) != nil || meta.ID == "" {
		return false
	}
	// The branch decides no figure, so a shape no version is known to write
	// reads as none.
	var recorded struct {
		Git struct {
			Branch string `json:"branch"`
		} `json:"git"`
	}
	if json.Unmarshal(entry.Payload, &recorded) == nil {
		t.branch = recorded.Git.Branch
	}
	// The first line can be written after the thread's first turn began, and
	// the thread's id is made before.
	t.began = entry.Timestamp
	if made, stated := timeOfID(meta.ID); stated {
		t.began = made
	}
	if startedByAnother(meta.ThreadSource, meta.Source) && meta.SessionID != meta.ID {
		t.parent = meta.SessionID
	}
	t.id = meta.ID
	t.log = rolloutLog{thread: meta.ID, opened: true}
	return true
}

// move reads the lines that say which turn the next request is of, and in what
// working directory it runs.
func (m *pastMark) move(line []byte, began time.Time) {
	if !bytes.Contains(line, []byte(`"turn_context"`)) && !bytes.Contains(line, []byte(`"task_started"`)) && !bytes.Contains(line, []byte(`"session_meta"`)) {
		return
	}
	var entry struct {
		Type    string `json:"type"`
		Payload struct {
			Type string `json:"type"`
			CWD  string `json:"cwd"`
			Turn string `json:"turn_id"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &entry) != nil {
		return
	}
	if entry.Type != "session_meta" && entry.Type != "turn_context" && entry.Payload.Type != "task_started" {
		return
	}
	m.dir = cmp.Or(entry.Payload.CWD, m.dir)
	if entry.Payload.Turn == "" {
		return
	}
	m.turn, m.copied = entry.Payload.Turn, time.Time{}
	if at, stated := timeOfID(m.turn); stated && at.Before(began) {
		m.copied = at
	}
}

// timeOfID is when a UUID of version 7 was made, which its first 48 bits state
// in milliseconds. It is false for any other id.
func timeOfID(id string) (time.Time, bool) {
	digits, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	if err != nil || len(digits) != 16 || digits[6]>>4 != 7 {
		return time.Time{}, false
	}
	var millis int64
	for _, digit := range digits[:6] {
		millis = millis<<8 | int64(digit)
	}
	return time.UnixMilli(millis).UTC(), true
}

// pastOf puts the threads together: each request once, under the session a
// person started.
func pastOf(read []*pastThread) adapter.Past {
	threads := slices.DeleteFunc(read, func(thread *pastThread) bool { return thread == nil })
	// A thread is older than its forks and than the threads it started.
	slices.SortStableFunc(threads, func(a, b *pastThread) int {
		return cmp.Or(a.began.Compare(b.began), strings.Compare(a.path, b.path))
	})
	parents, broken := map[string]string{}, map[string]bool{}
	for _, thread := range threads {
		if thread.parent != "" {
			parents[thread.id] = thread.parent
		}
	}
	root := func(id string) string {
		// No chain of parents is longer than the threads there are.
		for range len(threads) {
			parent, started := parents[id]
			if !started {
				break
			}
			id = parent
		}
		return id
	}
	var past adapter.Past
	for _, thread := range threads {
		if thread.unread {
			past.Unread = append(past.Unread, thread.path)
			broken[root(thread.id)] = true
		}
	}
	threads = slices.DeleteFunc(threads, func(thread *pastThread) bool { return thread.unread || broken[root(thread.id)] })
	settled := settledPast{responses: map[pastResponse]bool{}, turns: map[pastTurn]bool{}}
	for _, copies := range []bool{false, true} {
		for _, thread := range threads {
			past.Requests = append(past.Requests, thread.requests(root(thread.id), copies, settled)...)
		}
	}
	for _, thread := range threads {
		past.Requests = append(past.Requests, thread.reviews(root(thread.id), settled)...)
	}
	logs := map[string][]*rolloutLog{}
	for _, thread := range threads {
		session := root(thread.id)
		logs[session] = append(logs[session], &thread.log)
	}
	for _, session := range logs {
		if reviewsUnseen(session) {
			past.ReviewsUnseen++
		}
	}
	return past
}

// settledPast are the requests counted so far, by the response's id with its
// tokens, as withReviews tells one from another, and by the turn with the
// running total, which a file that states no response ids repeats alike.
type settledPast struct {
	responses map[pastResponse]bool
	turns     map[pastTurn]bool
}

type pastResponse struct {
	id     string
	tokens adapter.Tokens
}

type pastTurn struct {
	turn  string
	total usage
}

// requests are the thread's own requests, or with copies the ones its file
// repeats from another thread, that no thread before it settled. Within one
// file the running total moved by each, so none of its own is a repeat.
func (t *pastThread) requests(session string, copies bool, settled settledPast) []adapter.PastRequest {
	var requests []adapter.PastRequest
	var responses []pastResponse
	var turns []pastTurn
	for index, request := range t.log.requests {
		mark := t.marks[index]
		if copies == mark.copied.IsZero() {
			continue
		}
		response, turn := pastResponse{request.ID, request.Tokens}, pastTurn{mark.turn, mark.total}
		if settled.responses[response] || mark.turn != "" && settled.turns[turn] {
			continue
		}
		responses, turns = append(responses, response), append(turns, turn)
		if copies {
			request.Start, request.End = mark.copied, mark.copied
		}
		requests = append(requests, t.place(session, request, mark))
	}
	for index := range responses {
		settled.responses[responses[index]], settled.turns[turns[index]] = true, true
	}
	return requests
}

// reviews are the approval reviews the thread's file names and no reviewer's
// own file holds.
func (t *pastThread) reviews(session string, settled settledPast) []adapter.PastRequest {
	var reviews []adapter.PastRequest
	for index, review := range t.log.reviews {
		response := pastResponse{review.ID, review.Tokens}
		if settled.responses[response] {
			continue
		}
		settled.responses[response] = true
		reviews = append(reviews, t.place(session, review, t.reviewed[index]))
	}
	return reviews
}

func (t *pastThread) place(session string, request adapter.Request, mark pastMark) adapter.PastRequest {
	return adapter.PastRequest{Request: request, Session: session, Dir: mark.dir, Branch: t.branch}
}
