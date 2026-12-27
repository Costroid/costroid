package codex

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/catalog"
)

// tailInterval is how often the rollout file is read during a run.
const tailInterval = 50 * time.Millisecond

// recordedVersion is the Codex version the recipes pin.
const recordedVersion = "0.164.0-alpha.11.1"

// recordedVersions lists the Codex versions with a recorded rollout fixture.
// The format is undocumented, so any version's file is read only while it
// keeps the shape the reader checks line by line: a session_meta that names a
// version before any usage, a running total that never falls and moves by
// each request, requests whose counts add up, and, at the end, a total that
// agrees with the stream's. Another version reads with a note.
var recordedVersions = []string{recordedVersion, "0.167.0"}

var threadPattern = regexp.MustCompile(`^[0-9A-Za-z-]+$`)

type rolloutEntry struct {
	Timestamp time.Time       `json:"timestamp"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type sessionMeta struct {
	ID         string `json:"id"`
	CLIVersion string `json:"cli_version"`
	// CWD is the working directory the thread started in.
	CWD string `json:"cwd"`
	// ThreadSource and Source mark a thread another started, and SessionID
	// names that thread. Both marks stay raw, so a shape no version is known
	// to write is no subagent rather than an error.
	ThreadSource json.RawMessage `json:"thread_source"`
	Source       json.RawMessage `json:"source"`
	SessionID    string          `json:"session_id"`
	// ForkedFrom names the thread whose history this one starts with.
	ForkedFrom string `json:"forked_from_id"`
}

type turnContext struct {
	Model string `json:"model"`
}

// threadSettings are the settings a thread runs with from this line on.
type threadSettings struct {
	// ServiceTier is absent when the thread asks for no tier.
	ServiceTier string `json:"service_tier"`
}

type usageRecord struct {
	// Model is the request's own model, which Codex 0.180.0 states and 0.167.0
	// did not.
	Model      string `json:"model"`
	ResponseID string `json:"response_id"`
	Usage      usage  `json:"usage"`
	Thread     usage  `json:"thread_token_usage"`
}

type eventMessage struct {
	Type string     `json:"type"`
	Info *tokenInfo `json:"info"`
	// Settings is on a thread_settings_applied event.
	Settings json.RawMessage `json:"thread_settings"`
	// Review and the two after it are on a raw_response_completed event, and
	// stay raw because any event can hold a field of the same name.
	Review     json.RawMessage `json:"guardian"`
	ResponseID json.RawMessage `json:"response_id"`
	Usage      json.RawMessage `json:"token_usage"`
}

type tokenInfo struct {
	Total usage `json:"total_token_usage"`
	Last  usage `json:"last_token_usage"`
}

// rolloutLog is what one thread's file has said so far. A problem stops the
// reading, and the run keeps what had settled before it.
type rolloutLog struct {
	// thread names the stand-in id of a request the file gives no id.
	thread  string
	opened  bool
	version string
	model   string
	// forked says the thread starts with another's history. Its running total
	// can then start at that thread's own.
	forked bool
	// tier is the service tier the thread's settings ask for, as Codex names
	// it. settings says the file held them: without them, the run's own do.
	tier     string
	settings bool
	start    time.Time
	// tasks counts the task_started events, one per turn.
	tasks    int
	settled  usage
	requests []adapter.Request
	// searches counts the web searches the file shows since the last request
	// settled. A response's items come before its usage, so they are the next
	// request's.
	searches int64
	// reviewer says the thread answers another's approval requests. reviews
	// are the requests of such reviewers that this thread's file names.
	reviewer bool
	reviews  []adapter.Request
	problem  string
	// sent is when the file last showed input leave for the model, at the
	// task's start or as a tool's output, with no request settled since. Zero
	// means no request is in flight.
	sent time.Time
}

// responseItem is what the reader wants of a response item: its type, and what
// a web search call did.
type responseItem struct {
	Type   string    `json:"type"`
	Action webAction `json:"action"`
}

// webAction is what one call of OpenAI's web search tool did. A call that
// opens a page or looks inside one is no search.
type webAction struct {
	Type string `json:"type"`
}

func (a webAction) searched() bool {
	return a.Type != "open_page" && a.Type != "find_in_page"
}

// toolOutputs are the response items that carry a tool's result back to the
// model, which Codex sends as the next request.
var toolOutputs = []string{"function_call_output", "custom_tool_call_output"}

func (l *rolloutLog) refuse(problem string) {
	if l.problem == "" {
		l.problem = problem
	}
}

// Tail follows the thread's rollout file until ctx ends, then reads it once
// more for the lines the agent wrote last.
func (s *Session) Tail(ctx context.Context, settled func([]adapter.Request)) {
	var file rolloutFile
	defer file.close()
	defer s.subagents.close()
	ticker := time.NewTicker(tailInterval)
	defer ticker.Stop()
	for {
		if requests, working := s.follow(&file); working {
			settled(requests)
		}
		select {
		case <-ctx.Done():
			s.follow(&file)
			return
		case <-ticker.C:
		}
	}
}

// follow reads what the thread's file and its subagents' files gained. It
// reports the run's requests so far, and true when a new one settled and the
// stream has not closed the turn.
func (s *Session) follow(file *rolloutFile) ([]adapter.Request, bool) {
	thread, since := s.threadStart()
	if file.file == nil && !file.open(s.home, thread) {
		return nil, false
	}
	lines, err := file.lines()
	gained := s.subagents.read(s.home, thread, since)
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.log.opened {
		s.rolloutModified = file.modified
	}
	s.log.opened = true
	if err != nil {
		s.log.refuse("the rollout file could not be read")
	}
	before := len(s.requests())
	for _, line := range lines {
		s.applyRollout(line)
	}
	for _, read := range gained {
		s.applySubagent(read)
	}
	all := s.requests()
	working := s.turnOpen || len(s.turns) == 0
	return all, working && len(all) > before
}

func (s *Session) threadStart() (string, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.threadID, s.threadStarted
}

// requests are the thread's own requests, then each subagent's, then the
// reviews no file of their own holds.
func (s *Session) requests() []adapter.Request {
	var all []adapter.Request
	logs := s.logs()
	for _, log := range logs {
		all = append(all, log.requests...)
	}
	return s.sent(withReviews(all, logs))
}

// logs are the thread's own file and each subagent's.
func (s *Session) logs() []*rolloutLog {
	logs := []*rolloutLog{&s.log}
	for _, sub := range s.subagents.files {
		logs = append(logs, &sub.log)
	}
	return logs
}

// sent gives the standard tier to each request whose model Codex said it left
// the service tier out for.
func (s *Session) sent(requests []adapter.Request) []adapter.Request {
	for i := range requests {
		if requests[i].ServiceTier == s.omitted[requests[i].Model] {
			requests[i].ServiceTier = catalog.TierStandard
		}
	}
	return requests
}

// applyRollout reads one line of the thread's own file.
func (s *Session) applyRollout(line []byte) {
	s.log.thread = s.threadID
	s.log.apply(line, asked{s.model, s.tier})
	if s.log.version != "" {
		s.version = s.log.version
	}
}

// applySubagent reads what one subagent's file gained. A subagent's file that
// cannot be read leaves its spend unknown, so the run's reading stops with it.
func (s *Session) applySubagent(read subagentRead) {
	log := &read.sub.log
	if read.err != nil {
		log.refuse("the rollout file could not be read")
	}
	for _, line := range read.lines {
		log.apply(line, asked{s.model, s.tier})
	}
	if log.problem != "" {
		s.log.refuse("subagent thread " + log.thread + ": " + log.problem)
	}
}

// apply reads one line. Only the lines named here are parsed past their
// envelope, and of a response item only its type and its action's, so nothing
// a prompt or a tool wrote is ever decoded.
func (l *rolloutLog) apply(line []byte, asked asked) {
	if l.problem != "" {
		return
	}
	var entry rolloutEntry
	err := json.Unmarshal(line, &entry)
	if err == nil {
		err = l.applyEntry(entry, asked)
	}
	if err != nil {
		l.refuse("a rollout line could not be parsed")
	}
}

func (l *rolloutLog) applyEntry(entry rolloutEntry, asked asked) error {
	switch entry.Type {
	case "session_meta":
		var meta sessionMeta
		if err := json.Unmarshal(entry.Payload, &meta); err != nil {
			return err
		}
		l.applyMeta(meta)
	case "turn_context":
		var turn turnContext
		if err := json.Unmarshal(entry.Payload, &turn); err != nil {
			return err
		}
		l.model = turn.Model
	case "token_usage_record":
		var record usageRecord
		if err := json.Unmarshal(entry.Payload, &record); err != nil {
			return err
		}
		l.settle(record, entry.Timestamp, asked)
	case "event_msg":
		var message eventMessage
		if err := json.Unmarshal(entry.Payload, &message); err != nil {
			return err
		}
		l.applyEvent(message, entry.Timestamp, asked)
	case "response_item":
		var item responseItem
		// An item is never usage, so one that does not decode stops nothing.
		if json.Unmarshal(entry.Payload, &item) != nil {
			return nil
		}
		switch {
		case slices.Contains(toolOutputs, item.Type):
			l.sent = entry.Timestamp
		case item.Type == "web_search_call" && item.Action.searched():
			l.searches++
		}
	}
	return nil
}

func (l *rolloutLog) applyMeta(meta sessionMeta) {
	l.version = meta.CLIVersion
	l.forked = l.forked || meta.ForkedFrom != ""
	l.reviewer = string(meta.ThreadSource) == reviewerSource
}

func (l *rolloutLog) applyEvent(message eventMessage, at time.Time, asked asked) {
	switch message.Type {
	case "task_started":
		l.tasks++
		l.start = at
		l.sent = at
	case "token_count":
		if message.Info != nil {
			l.settle(usageRecord{Usage: message.Info.Last, Thread: message.Info.Total}, at, asked)
		}
	case "thread_settings_applied":
		// Settings are never usage, so a line that does not decode stops nothing.
		var settings threadSettings
		if json.Unmarshal(message.Settings, &settings) == nil {
			l.tier, l.settings = settings.ServiceTier, true
		}
	case "raw_response_completed":
		l.applyReview(message, at, asked)
	}
}

// settle takes one request. A token_usage_record and its token_count state the
// same running total, and a token_count also repeats for rate-limit updates, so
// only a total that moved is new. Whichever line comes first settles it.
func (l *rolloutLog) settle(record usageRecord, at time.Time, asked asked) {
	total, last := record.Thread, record.Usage
	if l.version == "" {
		l.refuse("the rollout file names no Codex version")
		return
	}
	if total.negative() != nil {
		l.refuse("a rollout running total holds a count below zero")
		return
	}
	if last.negative() != nil {
		l.refuse("a rollout usage record holds a count below zero")
		return
	}
	if l.forked && len(l.requests) == 0 {
		if before := total.minus(last); before.negative() == nil {
			l.settled = before
		}
	}
	if total == l.settled {
		return
	}
	if total.minus(l.settled) != last {
		l.refuse("the rollout file's running total did not move by its last request")
		return
	}
	tokens, err := last.tokens()
	if err != nil {
		l.refuse("a rollout usage record does not add up")
		return
	}
	l.settled = total
	request := l.request(record, tokens, at, asked)
	request.WebSearches, l.searches = l.searches, 0
	l.requests = append(l.requests, request)
	l.start = at
	l.sent = time.Time{}
}

func (l *rolloutLog) request(record usageRecord, tokens adapter.Tokens, at time.Time, asked asked) adapter.Request {
	id := record.ResponseID
	if id == "" {
		id = l.thread + ":request:" + strconv.Itoa(len(l.requests)+1)
	}
	tier := asked.tier
	if l.settings {
		tier = l.tier
	}
	start := l.start
	if start.IsZero() {
		start = at
	}
	return adapter.Request{
		ID:                 id,
		Provider:           provider,
		Model:              cmp.Or(record.Model, l.model, asked.model),
		Start:              start,
		End:                at,
		ServiceTier:        tierOf(tier),
		TierAsked:          true,
		Region:             catalog.RegionGlobal,
		ContextInputTokens: record.Usage.InputTokens,
		Grain:              adapter.PerRequest,
		Tokens:             tokens,
		AssumedWrite:       assumedWrite(tokens),
	}
}

// rolloutFile reads a growing file by whole lines.
type rolloutFile struct {
	file    *os.File
	partial []byte
	// modified is when the file was last written, as it stood when opened.
	modified time.Time
}

// open finds sessions/<year>/<month>/<day>/rollout-<time>-<thread>.jsonl. The
// directories follow the local date, so the search covers every day.
func (f *rolloutFile) open(home, thread string) bool {
	if home == "" || !threadPattern.MatchString(thread) {
		return false
	}
	found, err := fs.Glob(os.DirFS(home), path.Join("sessions", "*", "*", "*", "rollout-*-"+thread+".jsonl"))
	if err != nil || len(found) == 0 {
		return false
	}
	file, err := os.Open(filepath.Join(home, filepath.FromSlash(found[0])))
	if err != nil {
		return false
	}
	if info, err := file.Stat(); err == nil {
		f.modified = info.ModTime()
	}
	f.file = file
	return true
}

func (f *rolloutFile) lines() ([][]byte, error) {
	data, err := io.ReadAll(f.file)
	f.partial = append(f.partial, data...)
	end := bytes.LastIndexByte(f.partial, '\n')
	if end < 0 {
		return nil, err
	}
	whole := bytes.Clone(f.partial[:end])
	f.partial = slices.Delete(f.partial, 0, end+1)
	return bytes.Split(whole, []byte("\n")), err
}

func (f *rolloutFile) close() {
	if f.file != nil {
		// A file opened for reading has nothing left to flush.
		_ = f.file.Close()
	}
}
