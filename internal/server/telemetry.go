package server

import (
	"encoding/binary"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/otlp"
)

const protobufType = "application/x-protobuf"

// The partial-success messages share a shape across signals.
const (
	fieldPartialSuccess = 1
	fieldRejected       = 1
	wireVarint          = 0
	wireBytes           = 2
)

// invalidUsage counts a request whose model or agent misses the tag pattern.
const invalidUsage = "invalid_usage"

func (s *Server) handleTraces(w http.ResponseWriter, r *http.Request) {
	s.handleTelemetry(w, r, otlp.Traces)
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	s.handleTelemetry(w, r, otlp.Logs)
}

// handleMetrics accepts an export and stores nothing. Rows come from logs and
// spans, and an exporter that sends all three signals must not see an error.
func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	who, err := s.authenticate(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if _, err := readBody(w, r); err != nil {
		s.fail(w, r, err)
		return
	}
	drops := map[string]int64{otlp.DropMetrics: 1}
	if _, err := s.write(r, who, nil, drops); err != nil {
		s.fail(w, r, err)
		return
	}
	s.answerTelemetry(w, r, 0)
}

func (s *Server) handleTelemetry(w http.ResponseWriter, r *http.Request, signal otlp.Signal) {
	who, err := s.authenticate(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body, err := readBody(w, r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	batch, err := otlp.Parse(body, encodingOf(r), signal)
	if errors.Is(err, otlp.ErrMalformed) {
		s.fail(w, r, refuse(http.StatusBadRequest, codeMalformed, "The body is not a valid OTLP request."))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.settleWrites(batch.Usage)
	charges, rejected := chargesOf(batch, s.Now)
	if rejected > 0 {
		batch.Drops[invalidUsage] += int64(rejected)
	}
	if _, err := s.write(r, who, charges, batch.Drops); err != nil {
		s.fail(w, r, err)
		return
	}
	s.warnDisagreeingTotals(batch.Usage)
	s.answerTelemetry(w, r, batch.Rejected+rejected)
}

// settleWrites counts the cache writes of a request as uncached input where
// its provider's sheet states no price of a write for the model, as costroid
// run does.
func (s *Server) settleWrites(usages []otlp.Usage) {
	for i := range usages {
		usage := &usages[i]
		if s.Catalog.PricesWrites(usage.Provider, usage.Model) {
			continue
		}
		usage.WritesAsInput(catalog.WritesAsInputNote)
	}
}

// warnDisagreeingTotals logs each stored request whose agent states a total
// that is not the sum of its counts. The request's rows carry the same note.
func (s *Server) warnDisagreeingTotals(usages []otlp.Usage) {
	for i := range usages {
		usage := &usages[i]
		if validUsage(usage) && slices.Contains(usage.Notes, otlp.NoteTotalDisagrees) {
			s.Logger.Warn("telemetry total is not the sum of its counts", "request", usage.ID, "agent", usage.Agent)
		}
	}
}

// validUsage reports whether a request's model and agent fit their tags.
func validUsage(usage *otlp.Usage) bool {
	return modelTag.MatchString(usage.Model) && agentTag.MatchString(usage.Agent)
}

func encodingOf(r *http.Request) otlp.Encoding {
	if strings.HasPrefix(r.Header.Get(contentTypeHeader), jsonType) {
		return otlp.JSON
	}
	return otlp.Protobuf
}

var schemePrefix = regexp.MustCompile(`^[a-z][a-z0-9+.-]*://`)

// repoOf turns vcs.repository.url.full into the tag's form: no scheme, no
// credentials, no .git, lower case.
func repoOf(url string) string {
	repo := schemePrefix.ReplaceAllString(strings.ToLower(url), "")
	if _, after, found := strings.Cut(repo, "@"); found {
		repo = after
	}
	return strings.TrimSuffix(strings.TrimSuffix(repo, "/"), ".git")
}

func chargesOf(batch otlp.Batch, now func() time.Time) ([]charge, int) {
	var charges []charge
	rejected := 0
	for i := range batch.Usage {
		usage := &batch.Usage[i]
		if !validUsage(usage) {
			rejected++
			continue
		}
		keys := focusKeysOf(usage, batch.Drops)
		for _, count := range usage.Counts {
			c := chargeOf(usage, count, batch.Drops, now)
			keys.join(&c)
			charges = append(charges, c)
		}
	}
	return charges, rejected
}

// Counter labels for a focus.* key the edge read and did not keep. A key that
// misses its rule is invalid_tag_value, as any other optional tag is.
const (
	// dropTaskDisagrees counts a task id in Costroid's form that names
	// another repository or pull request than the span's vcs.* attributes.
	dropTaskDisagrees = "focus_task_disagrees"
	// dropTaskUnread counts a task id in neither form serve reads.
	dropTaskUnread = "focus_task_unread"
)

// focusKeys is what a request's focus.workload.id and focus.task.id add to
// its rows: tags under the prefix, each held to the tag set's rule.
type focusKeys struct {
	repo, pull, workItem, workload string
}

// focusKeysOf reads the two keys of the FOCUS semantic conventions a sender
// stated, once for the request. A workload other than the request's agent is
// kept as costroid/workload; the agent's own name is the default and adds no
// tag. A task id in the form Costroid writes, a repository, # and a pull
// request, joins the rows to that pull request where the span's vcs.*
// attributes agree or say nothing; where they disagree, they stand. A task id
// that is an issue key is kept as costroid/work_item. Any other task id is
// dropped and counted, and its rows are joined to no pull request by it.
func focusKeysOf(usage *otlp.Usage, drops map[string]int64) focusKeys {
	var keys focusKeys
	switch workload := usage.Workload; {
	case workload == "" || workload == usage.Agent:
	case focus.CheckNamedTag(focus.TagWorkload, workload) != nil:
		drops[dropInvalidTag]++
	default:
		keys.workload = workload
	}
	if usage.Task == "" {
		return keys
	}
	if repo, pull, ours := focus.SplitTaskID(usage.Task); ours {
		statedRepo, statedPull := repoOf(usage.Repo), usage.PullRequest
		if (statedRepo != "" && statedRepo != repo) || (statedPull != "" && statedPull != pull) {
			drops[dropTaskDisagrees]++
			return keys
		}
		keys.repo, keys.pull = repo, pull
		return keys
	}
	if focus.IsWorkItem(usage.Task) {
		keys.workItem = usage.Task
		return keys
	}
	drops[dropTaskUnread]++
	return keys
}

// join adds the keys to one of the request's rows.
func (k focusKeys) join(c *charge) {
	if c.repo == "" {
		c.repo = k.repo
	}
	if c.pr == "" {
		c.pr = k.pull
	}
	for tag, value := range map[string]string{focus.TagWorkload: k.workload, focus.TagWorkItem: k.workItem} {
		if value == "" {
			continue
		}
		if c.named == nil {
			c.named = map[string]string{}
		}
		c.named[tag] = value
	}
}

func chargeOf(usage *otlp.Usage, count otlp.Count, batchDrops map[string]int64, now func() time.Time) charge {
	start, end := usage.Start, usage.End
	if start.IsZero() {
		start = now()
	}
	if end.Before(start) {
		end = start
	}
	var assumedTTL string
	if count.Class == usage.AssumedWrite {
		assumedTTL = count.Class.Lifetime()
	}
	return charge{
		rowID:        focus.RowIdentity(usage.ID, count.Class),
		requestKey:   focus.RequestKey(usage.ID),
		requestID:    usage.RequestID,
		provider:     usage.Provider,
		model:        usage.Model,
		serviceTier:  usage.ServiceTier,
		context:      usage.ContextInputTokens,
		class:        count.Class,
		tokens:       count.Tokens,
		start:        start,
		end:          end,
		session:      optionalTag(usage.Session, sessionTag, batchDrops),
		agent:        usage.Agent,
		agentVersion: optionalTag(usage.AgentVersion, versionTag, batchDrops),
		basis:        usage.CostBasis,
		enforcement:  usage.EnforcementGrade,
		source:       sourceTelemetry,
		notes:        usage.Notes,
		assumedTTL:   assumedTTL,
		repo:         repoOf(usage.Repo),
		pr:           usage.PullRequest,
		sha:          strings.ToLower(usage.CommitSHA),
		run:          usage.RunID,
		email:        usage.Email,
	}
}

// answerTelemetry answers in the request's encoding. Rejected records go in
// the partial-success field OTLP gives them, because the exporter must not
// retry a record that will never be accepted.
func (s *Server) answerTelemetry(w http.ResponseWriter, r *http.Request, rejected int) {
	if encodingOf(r) == otlp.JSON {
		answer := map[string]any{}
		if rejected > 0 {
			answer["partialSuccess"] = map[string]any{"rejected": rejected}
		}
		writeJSON(w, http.StatusOK, answer)
		return
	}
	w.Header().Set(contentTypeHeader, protobufType)
	w.WriteHeader(http.StatusOK)
	if rejected > 0 {
		_, _ = w.Write(partialSuccess(rejected))
	}
}

func partialSuccess(rejected int) []byte {
	inner := binary.AppendUvarint(nil, fieldRejected<<3|wireVarint)
	inner = binary.AppendUvarint(inner, uint64(rejected))
	out := binary.AppendUvarint(nil, fieldPartialSuccess<<3|wireBytes)
	out = binary.AppendUvarint(out, uint64(len(inner)))
	return append(out, inner...)
}
