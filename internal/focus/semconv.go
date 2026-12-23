package focus

import (
	"regexp"
	"strings"
)

// The two keys of the FOCUS semantic conventions for OpenTelemetry that a
// span of Costroid's carries, as version 0.3 of 2026-12-10 names them
// (https://www.tokeneconomics.com/projects/focus-otel-semconv/, a draft whose
// registry is github.com/FinOps-Open-Cost-and-Usage-Spec/focus-otel-semconv
// under the Community Specification License 1.0). Both are marked "Define,
// pending SIG review" there, so a later version may rename them.
const (
	AttributeWorkload = "focus.workload.id"
	AttributeTask     = "focus.task.id"
)

// AttributeWebSearches counts the web searches a request ran, on a span of
// Costroid's. The GenAI conventions name no key for them.
const AttributeWebSearches = "costroid.web_searches"

// taskSeparator joins a task id's repository and pull request. Neither tag
// can hold it, so a task id splits at its one separator into both, as written.
const taskSeparator = "#"

// The patterns of costroid/repo and costroid/pr in the tag set.
var (
	repoPattern = regexp.MustCompile(`^[a-z0-9.-]+(/[a-z0-9._~%-]+){1,8}$`)
	pullPattern = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)
)

// maxRepo is the tag set's limit on costroid/repo.
const maxRepo = 256

// Workload is the workload a row is counted to: the one someone named, else
// its agent. It is empty when the tags state neither.
func Workload(tags map[string]string) string {
	if named := tags[TagWorkload]; named != "" {
		return named
	}
	return tags[TagAgent]
}

// TaskID is the pull request a row belongs to, as focus.task.id carries it:
// the repository, the separator and the number, as in
// github.com/example/widgets#1423. It is empty unless the tags state both, each
// as the tag set writes it. A number alone repeats across repositories, so it
// is never a task id, and Costroid never writes the reserved UNLINKED.
func TaskID(tags map[string]string) string {
	repo, pull := tags[TagRepo], tags[TagPR]
	if !validRepo(repo) || !pullPattern.MatchString(pull) {
		return ""
	}
	return repo + taskSeparator + pull
}

// SplitTaskID reads a task id TaskID wrote back into its repository and pull
// request. It reports false for any other value.
func SplitTaskID(id string) (repo, pull string, ok bool) {
	repo, pull, found := strings.Cut(id, taskSeparator)
	if !found || !validRepo(repo) || !pullPattern.MatchString(pull) {
		return "", "", false
	}
	return repo, pull, true
}

// IsWorkItem reports whether a value is an issue key, the one form
// costroid/work_item takes.
func IsWorkItem(value string) bool {
	return CheckNamedTag(TagWorkItem, value) == nil
}

func validRepo(repo string) bool {
	return len(repo) <= maxRepo && repoPattern.MatchString(repo)
}
