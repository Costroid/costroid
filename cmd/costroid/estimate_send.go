package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
)

// takesStatements reports a version that takes the statement of an estimate
// that priced nothing. By one that does not, the estimate's row at zero goes in
// its place.
func (c contract) takesStatements() bool { return c == contractV16 }

// estimateRow is what the statement needs of a row.
type estimateRow struct {
	Meter string            `json:"SkuMeter"`
	SkuID string            `json:"SkuId"`
	Tags  map[string]string `json:"Tags"`
}

// isZero says that the row stands for an estimate that prices no part.
func (r estimateRow) isZero() bool {
	_, nothing := focusfile.PricesNothing(r.Meter, r.SkuID)
	return nothing && r.Tags[focus.TagCostBasis] == focusfile.Basis
}

// withoutZeros are the rows but for those that stand for an estimate that
// prices no part, which a statement says in words.
func withoutZeros(data []byte) []byte {
	lines := bytes.Split(data, []byte("\n"))
	kept := make([][]byte, 0, len(lines))
	for _, line := range lines {
		var row estimateRow
		if json.Unmarshal(line, &row) == nil && row.isZero() {
			continue
		}
		kept = append(kept, line)
	}
	return bytes.Join(kept, []byte("\n"))
}

// statement is what the note says of the plans that priced no part, but for a
// project of which the file holds priced rows, and nil when nothing is left.
func (h heldRows) statement(note *focusfile.EstimateNote) *focusfile.Statement {
	if note == nil {
		return nil
	}
	priced := map[string]bool{}
	for line := range bytes.Lines(h.data) {
		var row estimateRow
		if json.Unmarshal(line, &row) == nil && row.Tags[focus.TagCostBasis] == focusfile.Basis && !row.isZero() {
			priced[row.Tags[focus.TagProject]] = true
		}
	}
	return note.Statement.Without(priced)
}

// estimateID names the statement for the run and its attempt, or for the
// pipeline and its job, as a sweep's id does, and is empty outside both.
func estimateID(getenv func(string) string) string {
	var parts []string
	id := ""
	switch cicontext.Detect(getenv) {
	case cicontext.GitHubActions:
		parts = []string{getenv("GITHUB_REPOSITORY_ID"), getenv("GITHUB_RUN_ID"), getenv("GITHUB_RUN_ATTEMPT")}
	case cicontext.GitLabCI:
		id = "gitlab-"
		if host := gitLabHost(getenv); host != gitLabDotCom {
			id += hostDigits(host) + "-"
		}
		parts = []string{getenv("CI_PROJECT_ID"), getenv("CI_PIPELINE_ID"), getenv("CI_JOB_ID")}
	default:
		return ""
	}
	for n, part := range parts {
		if !runNumberPattern.MatchString(part) {
			return ""
		}
		if n > 0 {
			id += "-"
		}
		id += part
	}
	return id
}

// sendStatement tells the platform which plans of the commit priced no part.
// The rows went without it, so whatever refuses it is a warning and never
// fails the job.
func (p platform) sendStatement(ctx context.Context, sent sentBatch, installation string, getenv func(string) string, pace verdictPace, stderr io.Writer) {
	stated, id := *sent.statement, estimateID(getenv)
	if id == "" {
		fmt.Fprintf(stderr, "costroid: warning: this job has no ids of GitHub Actions or GitLab CI, so Costroid Platform is not told that %s\n", saidOf(stated))
		return
	}
	grade, err := p.putStatement(ctx, id, sent, installation, getenv, pace)
	var refused *refusal
	switch {
	case errors.As(err, &refused) && refused.unbound():
		fmt.Fprintf(stderr, "costroid: warning: %v. %s, as https://docs.costroid.com/connect shows. The platform is not told that %s\n", err, bindingCure(installation), saidOf(stated))
	case errors.As(err, &refused) && refused.spentDay():
		fmt.Fprintf(stderr, "costroid: warning: %v. The tenant stored as many estimate statements today as it may, so the platform is not told that %s: run this job again after midnight UTC\n", err, saidOf(stated))
	case err != nil:
		fmt.Fprintf(stderr, "costroid: warning: %v. The platform is not told that %s\n", err, saidOf(stated))
	default:
		cli.Say(stderr, "costroid: estimate %s: Costroid Platform is told that %s, stored as %s\n", id, saidOf(stated), grade)
	}
}

// saidOf is the statement in words, for the job's log.
func saidOf(stated focusfile.Statement) string {
	counts := map[string]int{}
	for _, plan := range stated.Outcomes {
		counts[plan.Outcome]++
	}
	pull := " of pull request " + strconv.FormatInt(stated.PullRequest, 10)
	unpriced, unchanged := counts[focusfile.NoPrice], counts[focusfile.NoCostChange]
	switch {
	case unchanged == 0:
		return fmt.Sprintf("%d %s%s %s no known price", unpriced, plural("plan", unpriced), pull, has(unpriced))
	case unpriced == 0:
		return fmt.Sprintf("%d %s%s %s no cost", unchanged, plural("plan", unchanged), pull, changes(unchanged))
	}
	return fmt.Sprintf("%d %s%s %s no known price and %d %s no cost", unpriced, plural("plan", unpriced), pull, has(unpriced), unchanged, changes(unchanged))
}

func has(count int) string {
	if count == 1 {
		return "has"
	}
	return "have"
}

func changes(count int) string {
	if count == 1 {
		return "changes"
	}
	return "change"
}

// putStatement sends the statement and returns the grade it was stored under.
// It asks again on a server error or a lost connection, for as long as pace
// lets it, because the same statement sent twice is stored once.
func (p platform) putStatement(ctx context.Context, id string, sent sentBatch, installation string, getenv func(string) string, pace verdictPace) (string, error) {
	stated, runToken := *sent.statement, ""
	if ci, _ := cicontext.Read(getenv); ci.Repository == stated.Repository && ci.PullRequest == strconv.FormatInt(stated.PullRequest, 10) && ci.Head == stated.Commit {
		// The job's own token vouches for a statement of its own pull request
		// alone. One of a finished run, as a fork's is, goes without it.
		var err error
		if runToken, err = p.runToken(ctx, getenv, sent.tenant); err != nil {
			return "", err
		}
	}
	body, err := json.Marshal(stated)
	if err != nil {
		return "", err
	}
	wait, cancel := context.WithTimeout(ctx, pace.limit)
	defer cancel()
	var last error
	for {
		grade, err := p.putStatementOnce(wait, id, body, installation, runToken)
		var refused *refusal
		switch {
		case err == nil || errors.As(err, &refused) && refused.status < http.StatusInternalServerError:
			return grade, err
		case wait.Err() != nil && last != nil:
			return "", last
		}
		last = err
		select {
		case <-wait.Done():
			return "", last
		case <-time.After(pace.interval):
		}
	}
}

func (p platform) putStatementOnce(ctx context.Context, id string, body []byte, installation, runToken string) (string, error) {
	request, err := p.request(ctx, http.MethodPut, "/estimates/"+id, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Costroid-Installation-Id", installation)
	if runToken != "" {
		request.Header.Set("Costroid-Run-Token", runToken)
	}
	_, data, err := p.do(request, "estimate "+id)
	if err != nil {
		return "", err
	}
	var stored storedFact
	if json.Unmarshal(data, &stored) != nil || stored.RunIdentity != tokenVerified && stored.RunIdentity != unverified {
		return "a grade the integration contract does not define", nil
	}
	return stored.RunIdentity, nil
}
