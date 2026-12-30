package claudecode

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/focus"
)

// LocalRequest is one model request a session file on a developer's machine
// recorded, with the session it belongs to and where it was made: the
// working directory and the git branch its line recorded, each empty when
// the line recorded none.
type LocalRequest struct {
	adapter.Request
	Session string
	Version string
	Dir     string
	Branch  string
	// copied says that another session made the request.
	copied bool
}

// LocalSessions is what ReadLocalSessions found.
type LocalSessions struct {
	Requests []LocalRequest
	// Read counts the session files read, and Unread the sessions whose
	// files could not be read whole, so none of their requests is counted.
	Read, Unread int
	// Above counts the read sessions that began above the roots by the
	// directory each began in.
	Above map[string]int
}

// projectName is what Claude Code replaces in a working directory to name
// its project directory.
var projectName = regexp.MustCompile(`[^A-Za-z0-9]`)

// ReadLocalSessions reads the sessions Claude Code wrote under configDir for
// the working directories under roots: each session's main file and its
// subagents' files. A project directory is read when its name is a root's,
// or a directory's under it, as Claude Code names it; the working directory
// each line recorded decides the rest. One named for a directory above a root
// is read too, and a session there counts with the requests it made under
// a root, or not at all. Of each line it reads what a run's
// reader reads, and the line's working directory and git branch: never a
// prompt, a response, a tool's input or output, or a file's contents. A
// session whose files hold a line it cannot read is left out whole, and
// counted.
//
// A session begun as a fork of another starts with copies of its lines under
// the fork's branch. A request that two sessions hold counts once, as ReadPast
// counts it.
//
// A request the files hold no time for takes the first or last time its
// session states. Writes whose lifetime a line does not state take the one
// their request asked for, and where the line states neither, the default of a
// session that states no API key.
func ReadLocalSessions(configDir string, roots []string) (LocalSessions, error) {
	files, err := localFiles(configDir, func(name string) bool { return projectOf(name, roots) || projectAbove(name, roots) })
	if err != nil {
		return LocalSessions{}, err
	}
	written := map[string]time.Time{}
	for _, file := range files {
		if written[file], err = lastWritten(file); err != nil {
			return LocalSessions{}, err
		}
	}
	slices.SortStableFunc(files, func(a, b string) int { return written[a].Compare(written[b]) })
	found := LocalSessions{Above: map[string]int{}}
	fromAbove := map[string]bool{}
	var requests []LocalRequest
	for _, file := range files {
		above := beganAbove(file, roots)
		if above && !cameTo(file, roots) {
			continue
		}
		session, err := readLocalSession(file)
		if err != nil {
			found.Unread++
			continue
		}
		found.Read++
		if above {
			fromAbove[sessionOf(file)] = true
			found.Above[beganIn(file)]++
		}
		requests = append(requests, session...)
	}
	requests = once(requests, func(r LocalRequest) (string, bool) { return r.ID, r.copied })
	// What a session from above did before it came is no work of this repository's.
	found.Requests = slices.DeleteFunc(requests, func(r LocalRequest) bool { return fromAbove[r.Session] && !adapter.Inside(r.Dir, roots) })
	return found, nil
}

// ReadLastLocal reads, of the sessions Claude Code wrote under configDir, the
// one used last of those that made a request in a working directory under
// roots. It is read whole, on whatever branch it ran and wherever it began or
// went. unread counts the sessions a line of which cannot be read, and that may have
// been used later.
func ReadLastLocal(configDir string, roots []string) (last adapter.LocalSession, found bool, unread int, err error) {
	paths, err := localFiles(configDir, func(name string) bool { return projectOf(name, roots) || projectAbove(name, roots) })
	if err != nil {
		return adapter.LocalSession{}, false, 0, err
	}
	var files []adapter.LocalFile
	for _, path := range paths {
		written, err := lastWritten(path)
		if err != nil {
			return adapter.LocalSession{}, false, 0, err
		}
		files = append(files, adapter.LocalFile{Path: path, Written: written})
	}
	last, found, unread = adapter.ReadLastUsed(files, func(file adapter.LocalFile) (adapter.LocalSession, bool, error) {
		return readWhole(file, roots)
	})
	return last, found, unread, nil
}

// readWhole is one session with all the requests it made: one it copied from
// the session it is a fork of is that session's. It is not found when none of
// them was made under roots.
func readWhole(file adapter.LocalFile, roots []string) (adapter.LocalSession, bool, error) {
	local, err := readLocalSession(file.Path)
	if err != nil {
		if beganAbove(file.Path, roots) && !cameTo(file.Path, roots) {
			err = nil
		}
		return adapter.LocalSession{}, false, err
	}
	local = slices.DeleteFunc(local, func(request LocalRequest) bool { return request.copied })
	if !slices.ContainsFunc(local, func(request LocalRequest) bool { return adapter.Inside(request.Dir, roots) }) {
		return adapter.LocalSession{}, false, nil
	}
	report := adapter.Report{
		SessionID: sessionOf(file.Path), AgentVersion: local[0].Version,
		CostBasis: focus.ListEquivalent, CostSource: SourceSessionFile,
	}
	for _, request := range local {
		report.Requests = append(report.Requests, request.Request)
	}
	session, timed := adapter.NewLocalSession(Name, report, file.Written)
	return session, timed, nil
}

// lastWritten is when a session's main file or one of its subagents' files was
// last written, zero when they went away since they were listed.
func lastWritten(file string) (time.Time, error) {
	subagents, err := globUnder(strings.TrimSuffix(file, ".jsonl"), "subagents", "*.jsonl")
	if err != nil {
		return time.Time{}, err
	}
	var last time.Time
	for _, path := range append(subagents, file) {
		if info, err := os.Stat(path); err == nil && info.ModTime().After(last) {
			last = info.ModTime()
		}
	}
	return last, nil
}

// beganAbove reports a session that Claude Code keeps under a directory above
// the roots. It may never have come under one.
func beganAbove(file string, roots []string) bool {
	return !projectOf(filepath.Base(filepath.Dir(file)), roots)
}

// cameTo reports whether a line of a session's main file records a working
// directory under roots. A file that cannot be read is taken to hold one.
func cameTo(file string, roots []string) bool {
	came, err := findDirectory(file, func(dir string) bool { return adapter.Inside(dir, roots) })
	return err != nil || came != ""
}

// beganIn is the first working directory a session's main file records.
func beganIn(file string) string {
	first, _ := findDirectory(file, func(dir string) bool { return dir != "" })
	return first
}

// findDirectory is the first working directory a session's main file records
// that is one wanted, empty for none.
func findDirectory(file string, wanted func(dir string) bool) (string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	for text := range bytes.Lines(data) {
		if line, ok := parseSessionLine(text); ok && wanted(line.cwd) {
			return line.cwd, nil
		}
	}
	return "", nil
}

// localFiles are the main files of the sessions under configDir whose project
// directory's name is one to read.
func localFiles(configDir string, wanted func(name string) bool) ([]string, error) {
	projects := filepath.Join(configDir, "projects")
	entries, err := os.ReadDir(projects)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() || !wanted(entry.Name()) {
			continue
		}
		found, err := globUnder(filepath.Join(projects, entry.Name()), "*.jsonl")
		if err != nil {
			return nil, err
		}
		for _, file := range found {
			if sessionIDPattern.MatchString(sessionOf(file)) {
				files = append(files, file)
			}
		}
	}
	return files, nil
}

// sessionOf is the id of the session a main file holds.
func sessionOf(file string) string {
	return strings.TrimSuffix(filepath.Base(file), ".jsonl")
}

// projectOf reports a project directory Claude Code named for a root or a
// directory under it.
func projectOf(name string, roots []string) bool {
	return slices.ContainsFunc(roots, func(root string) bool {
		prefix := projectName.ReplaceAllString(root, "-")
		return name == prefix || strings.HasPrefix(name, prefix+"-")
	})
}

// projectAbove reports a project directory Claude Code named for a directory
// above a root: a session begun there may have moved into the root.
func projectAbove(name string, roots []string) bool {
	return slices.ContainsFunc(roots, func(root string) bool {
		for dir := filepath.Dir(root); ; dir = filepath.Dir(dir) {
			if name == projectName.ReplaceAllString(dir, "-") {
				return true
			}
			if dir == filepath.Dir(dir) {
				return false
			}
		}
	})
}

// syntheticModel is the model Claude Code names on a message it wrote itself,
// such as an API error's. No model answered, so it is no request.
const syntheticModel = "<synthetic>"

var errLineUnread = errors.New("claude-code: a line of the session's files could not be read")

// readLocalSession reads one session's main file and its subagents' files.
func readLocalSession(file string) ([]LocalRequest, error) {
	builder := newRequestBuilder(noKeyLifetimes)
	facts, err := builder.read(file)
	if err != nil {
		return nil, err
	}
	last, passed, err := readSubagents(builder, file, facts.last)
	if err != nil {
		return nil, err
	}
	// A line that cannot be read can hold a request, and so its cost.
	passed.add(facts.fileCounts)
	if passed.skipped+passed.unnamed > 0 {
		return nil, errLineUnread
	}
	var requests []LocalRequest
	for _, request := range builder.requests(facts.first, last) {
		if request.Model == syntheticModel {
			continue
		}
		where := builder.places[request.ID]
		requests = append(requests, LocalRequest{Request: request, Session: sessionOf(file), Version: facts.version, Dir: where.dir, Branch: where.branch, copied: where.copied})
	}
	return requests, nil
}
