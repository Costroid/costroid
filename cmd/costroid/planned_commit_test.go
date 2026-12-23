package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
)

// checkout is a job's working directory: a repository whose default branch is
// checked out, as a comment's job begins, with a pull request's branch beside
// it.
type checkout struct {
	root, trunk, head, merge string
}

// commentJob makes the checkout and the environment of the event.
func commentJob(t *testing.T, event string) checkout {
	t.Helper()
	inPullRequest(t)
	c := checkout{root: gitRepository(t)}
	c.trunk = runGit(t, c.root, "rev-parse", "HEAD")
	runGit(t, c.root, "checkout", "--quiet", "-b", "queue")
	runGit(t, c.root, "commit", "--quiet", "--allow-empty", "--message", "Add a queue")
	c.head = runGit(t, c.root, "rev-parse", "HEAD")
	runGit(t, c.root, "checkout", "--quiet", "main")
	c.merge = runGit(t, c.root, "commit-tree", "HEAD^{tree}", "-p", c.trunk, "-p", c.head, "-m", "Merge")
	setEvent(t, event, strings.ReplaceAll(writtenEvent(t, event, "dana"), headCommit, c.head))
	t.Setenv("GITHUB_EVENT_NAME", event)
	t.Setenv("GITHUB_SHA", c.trunk)
	t.Chdir(c.root)
	return c
}

// writtenPlan is a file as old as the moment it is named, which a second
// parts from a checkout before it.
func writtenPlan(t *testing.T, at time.Time) string {
	t.Helper()
	plan := writeTemp(t, "plan.json", "{}")
	if err := os.Chtimes(plan, at, at); err != nil {
		t.Fatal(err)
	}
	return plan
}

// TestAPlanIsOfTheCommitCheckedOutWhenItWasMade reads the commit from the
// checkout, on each event of a person.
func TestAPlanIsOfTheCommitCheckedOutWhenItWasMade(t *testing.T) {
	const comments, review = "issue_comment", "pull_request_review"
	later, before := time.Second, -time.Hour
	for name, c := range map[string]struct {
		event string
		after time.Duration
		// checksOut is what the agent's step leaves in the working directory.
		checksOut func(t *testing.T, c checkout)
		of        func(c checkout) string
		refused   string
	}{
		"the default branch":                   {comments, later, nil, nil, "the default branch's, because the job has not checked out the pull request: make the plan after the agent's step"},
		"an issue's run on the default branch": {"issues", later, nil, nil, "the default branch's"},
		"the pull request's head":              {comments, later, func(t *testing.T, c checkout) { runGit(t, c.root, "checkout", "--quiet", "queue") }, func(c checkout) string { return c.head }, ""},
		"the plan before the agent's checkout": {comments, before, func(t *testing.T, c checkout) { runGit(t, c.root, "checkout", "--quiet", "queue") }, nil, "was written before commit "},
		"GitHub's merge of the head": {comments, later, func(t *testing.T, c checkout) {
			runGit(t, c.root, "update-ref", "refs/remotes/pull/7/merge", c.merge)
			runGit(t, c.root, "checkout", "--quiet", "--detach", "refs/remotes/pull/7/merge")
		}, func(c checkout) string { return c.head }, ""},
		"another pull request's merge": {comments, later, func(t *testing.T, c checkout) {
			runGit(t, c.root, "update-ref", "refs/remotes/pull/8/merge", c.merge)
			runGit(t, c.root, "checkout", "--quiet", "--detach", "refs/remotes/pull/8/merge")
		}, func(c checkout) string { return c.merge }, ""},
		"a review's own checkout":        {review, later, nil, func(c checkout) string { return c.head }, ""},
		"a review whose agent committed": {review, later, func(t *testing.T, c checkout) { runGit(t, c.root, "checkout", "--quiet", "queue") }, func(c checkout) string { return c.head }, ""},
		"no repository":                  {comments, later, func(t *testing.T, _ checkout) { t.Chdir(t.TempDir()) }, nil, "is not known: the working directory is no Git repository with a commit checked out"},
		"a push":                         {"pull_request", before, nil, func(checkout) string { return "" }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			job := commentJob(t, c.event)
			if c.checksOut != nil {
				c.checksOut(t, job)
			}
			got, err := plannedCommit(os.Getenv, writtenPlan(t, time.Now().Add(c.after)))
			switch {
			case c.refused != "":
				if err == nil || !strings.Contains(err.Error(), c.refused) {
					t.Errorf("read %q: %v", got, err)
				}
			case err != nil || got != c.of(job):
				t.Errorf("read %q (%v), and the head is %s", got, err, job.head)
			}
		})
	}
}

// TestADirectoryOfPlansIsAsOldAsItsOldest writes one of two plans before the
// checkout.
func TestADirectoryOfPlansIsAsOldAsItsOldest(t *testing.T) {
	job := commentJob(t, "issue_comment")
	runGit(t, job.root, "checkout", "--quiet", "queue")
	directory := t.TempDir()
	for _, unit := range []string{"network", "database"} {
		if err := os.Mkdir(filepath.Join(directory, unit), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(directory, unit, "plan.json"), "{}")
	}
	if got, err := plannedCommit(os.Getenv, directory); err != nil || got != job.head {
		t.Errorf("read %q: %v", got, err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(directory, "network", "plan.json"), old, old); err != nil {
		t.Fatal(err)
	}
	if got, err := plannedCommit(os.Getenv, directory); err == nil {
		t.Errorf("beside a plan made before the checkout, read %q", got)
	}
}

// TestAPlanOfTheDefaultBranchIsNotPriced runs the command on a comment's job:
// before the agent's checkout it adds no row and leaves the reason, and after it
// each row names the head commit.
func TestAPlanOfTheDefaultBranchIsNotPriced(t *testing.T) {
	estimate := projectPlan(t)
	job := commentJob(t, "issue_comment")
	estimated := func(rows string) string {
		t.Helper()
		writeFile(t, rows, "")
		args := estimate(rows)
		plan := writtenPlan(t, time.Now().Add(time.Second))
		for index, arg := range args {
			if arg == "--plan" {
				writeFile(t, plan, readFile(t, args[index+1]))
				if err := os.Chtimes(plan, time.Now().Add(time.Second), time.Now().Add(time.Second)); err != nil {
					t.Fatal(err)
				}
				args[index+1] = plan
			}
		}
		code, _, stderr := execute(t, args...)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		return stderr
	}
	rows := filepath.Join(t.TempDir(), defaultRowsFile)
	if stderr := estimated(rows); !strings.Contains(stderr, "costroid: the infrastructure estimate is not taken: ") || !strings.Contains(stderr, " is of commit "+job.trunk+", the default branch's") {
		t.Errorf("the job says %s", stderr)
	}
	note := readEstimateNote(rowsFile{path: rows}, os.Stderr)
	if _, err := os.Stat(rows); !os.IsNotExist(err) || note == nil || note.Reason != focusfile.ReasonOtherCommit {
		t.Errorf("the rows are there (%v), and the note is %+v", err, note)
	}

	runGit(t, job.root, "checkout", "--quiet", "queue")
	estimated(rows)
	written := readFile(t, rows)
	if lines := strings.Count(written, "\n"); lines == 0 || strings.Count(written, `"`+focus.TagCommitSHA+`":"`+job.head+`"`) != lines {
		t.Errorf("%d rows, and not each names %s:\n%.600s", lines, job.head, written)
	}
}

// TestAReportReadsNoEstimateOfAnotherCommit prices the plan on one commit, and
// reports a comment's run after the agent pushed the next. The report on the
// commit itself takes the estimate.
func TestAReportReadsNoEstimateOfAnotherCommit(t *testing.T) {
	inPullRequest(t)
	setEvent(t, "pull_request", pullEvent(headCommit))
	directory := agentAndPlan(t, projectPlan(t))
	for head, taken := range map[string]bool{headCommit: true, pushedCommit: false} {
		stub := writtenEnvironment(t, "issue_comment", "dana")
		stub.FilesAt[defaultCommit] = map[string]string{"costroid.yml": "policy:\n  enforce: true\n  infrastructure_budget:\n    amount: \"50\"\n    currency: USD\n"}
		stub.Head, stub.Branches["queue"] = head, head
		pushOver(&reviewedRepository{Stub: stub}, head)
		code, _, stderr := execute(t, "report", "--rows", directory, "--agent-result", "success", "--plan-result", "success")
		if code != 0 || len(stub.Checks) != 1 {
			t.Fatalf("exit %d, %d checks: %s", code, len(stub.Checks), stderr)
		}
		check, body := stub.Checks[0], stub.Comments[0].Body
		if warned := strings.Contains(stderr, "its rows are not of commit "+head+", the newest"); warned == taken || strings.Contains(body, "91.68") != taken || (check.Conclusion == "failure") != taken {
			t.Errorf("on %s the check concludes %s, %q: %s\n%s", head, check.Conclusion, check.Title, stderr, body)
		}
		if !taken && !strings.Contains(body, "Infrastructure estimate: not available (nothing shows that the plan is of the newest commit, as the job log says).") {
			t.Errorf("the comment gives no reason:\n%s", body)
		}
	}
}
