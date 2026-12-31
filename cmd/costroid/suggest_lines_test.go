package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/docstest"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const (
	suggestionsOn = "comment:\n  suggestions: true\n"
	nextCommit    = "3333333333333333333333333333333333333333"
)

// suggestionJob is a repository whose directory infra holds one volume, with
// its plan beside it, and the host its pull request is on.
type suggestionJob struct {
	t          *testing.T
	root, rows string
	bundle     string
	stub       *scmtest.Stub
}

// theVolume is the golden plan cheaper-settings-running's own block.
const theVolume = `resource "aws_ebs_volume" "data" {
  availability_zone = "eu-central-1a"
  type              = "gp2"
  size              = 1200
}
`

func newSuggestionJob(t *testing.T) *suggestionJob {
	t.Helper()
	root := t.TempDir()
	job := &suggestionJob{t: t, root: root, rows: filepath.Join(t.TempDir(), "rows.jsonl"), bundle: estimatetest.Bundle(t)}
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	job.write("costroid.yml", suggestionsOn)
	job.write("infra/main.tf", theVolume)
	plan, err := os.ReadFile(goldenPlan(t, "cheaper-settings-running"))
	if err != nil {
		t.Fatal(err)
	}
	job.write("infra/plan.json", string(plan))
	t.Chdir(root)
	job.stub = reportEnvironment(t, describedEvent(t, nil, 1))
	job.stub.HeadRepository, job.stub.BaseBranch, job.stub.Head = scmtest.Repository, "main", headCommit
	return job
}

func (j *suggestionJob) write(name, text string) {
	j.t.Helper()
	path := filepath.Join(j.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		j.t.Fatal(err)
	}
	writeFile(j.t, path, text)
}

// estimate prices the plan as the job that plans does.
func (j *suggestionJob) estimate(more ...string) {
	j.t.Helper()
	done(j.t, append([]string{"infra", "estimate", "--plan", "infra/plan.json", "--prices", j.bundle, "--at", "2026-12-15T12:00:00Z", "--out", j.rows, "--replace"}, more...)...)
}

// push gives the host the repository's files at a commit, of which the pull
// request changes the whole of infra/main.tf.
func (j *suggestionJob) push(commit string) {
	j.t.Helper()
	text, err := os.ReadFile(filepath.Join(j.root, "infra", "main.tf"))
	if err != nil {
		j.t.Fatal(err)
	}
	j.stub.Between(func() {
		j.stub.Files[configFile] = suggestionsOn
		j.stub.Files["infra/main.tf"] = string(text)
		j.stub.Head = commit
		j.stub.Changed = []scmtest.ChangedFile{{Name: "README.md", Patch: "@@ -1 +1 @@\n-a\n+b"}, {Name: "infra/main.tf", Patch: fmt.Sprintf("@@ -0,0 +1,%d @@\n", bytes.Count(text, []byte("\n")))}}
	})
	event := strings.ReplaceAll(describedEvent(j.t, nil, 1), headCommit, commit)
	writeFile(j.t, os.Getenv("GITHUB_EVENT_PATH"), event)
}

func (j *suggestionJob) report() string {
	j.t.Helper()
	code, _, stderr := execute(j.t, "report", "--rows", j.rows)
	if code != 0 {
		j.t.Fatalf("exit %d: %s", code, stderr)
	}
	return stderr
}

// stands holds the host to so many reviews, and to the one comment it has.
func (j *suggestionJob) stands(reviews int, holds string) scmtest.LineComment {
	j.t.Helper()
	if len(j.stub.Reviews) != reviews || len(j.stub.LineComments) != 1 || !strings.Contains(j.stub.LineComments[0].Body, holds) {
		j.t.Fatalf("%d reviews, not %d, and the comments on lines are %+v, not one with %q", len(j.stub.Reviews), reviews, j.stub.LineComments, holds)
	}
	return j.stub.LineComments[0]
}

const (
	offersGP3 = "```suggestion\n  type              = \"gp3\"\n  iops              = 3600\n  throughput        = 250\n```"
	takenBack = "Costroid took this suggestion back."
)

// TestASuggestionStandsOnItsLineOnce estimates a plan and reports it: the
// setting is on the line that writes it, the same run and a newer push add no
// second one, and neither does a comment a person deleted.
func TestASuggestionStandsOnItsLineOnce(t *testing.T) {
	page := docstest.Place{Page: "docs/suggestions.md", Heading: "Accept a cheaper setting on its line", Language: "markdown"}
	says := docstest.At(t, repositoryRoot, page)[0]
	page.Language = "hcl"
	writes := docstest.At(t, repositoryRoot, page)[0]
	job := newSuggestionJob(t)
	job.estimate()
	job.push(headCommit)
	job.report()
	posted := job.stands(1, offersGP3)
	if posted.Path != "infra/main.tf" || posted.Line != 3 || posted.StartLine != 0 {
		t.Errorf("it stands on %s, lines %d to %d", posted.Path, posted.StartLine, posted.Line)
	}
	if _, shown, _ := strings.Cut(posted.Body, "\n"); shown != says+"\n\n```suggestion\n"+writes+"\n```\n" {
		t.Errorf("the page does not show it:\n%s", shown)
	}
	if review := job.stub.Reviews[0]; review.State != "COMMENTED" || !strings.Contains(review.Body, "Costroid has a suggestion for a setting that costs less. It is optional, and") {
		t.Errorf("the review reads %+v", review)
	}
	if !strings.Contains(job.stub.Comments[0].Body, "`aws_ebs_volume.data` would cost USD 16.12 a month less") {
		t.Errorf("the comment says nothing of it:\n%s", job.stub.Comments[0].Body)
	}

	edits := func() int {
		n := 0
		for _, line := range job.stub.Writes() {
			if strings.Contains(line, "/pulls/comments/") {
				n++
			}
		}
		return n
	}
	job.report()
	if again := job.stands(1, offersGP3); again != posted || edits() != 0 {
		t.Errorf("the same run wrote the suggestion again: %+v", again)
	}

	// A push that moves the block: GitHub moves the comment with it.
	job.write("infra/main.tf", "# The disks.\n"+theVolume)
	job.estimate()
	job.push(nextCommit)
	job.stub.LineComments[0].Line = 4
	job.report()
	job.stands(1, offersGP3)

	// A person deletes the comment. The review that posted it stands.
	job.stub.LineComments = nil
	job.report()
	if len(job.stub.LineComments) != 0 || len(job.stub.Reviews) != 1 {
		t.Errorf("a suggestion that was deleted is back: %+v", job.stub.LineComments)
	}
}

// TestASuggestionThatNoLongerFitsIsTakenBack pushes a change that a standing
// suggestion was not made for.
func TestASuggestionThatNoLongerFitsIsTakenBack(t *testing.T) {
	for name, next := range map[string]struct {
		file     string
		line     int
		estimate func(job *suggestionJob)
	}{
		"it was accepted":                       {strings.Replace(theVolume, "\"gp2\"", "\"gp3\"", 1), 0, func(job *suggestionJob) { job.estimate() }},
		"a variable took its place":             {strings.Replace(theVolume, "\"gp2\"", "var.kind", 1), 3, func(job *suggestionJob) { job.estimate() }},
		"the comment stands on another line":    {"# The disks.\n" + theVolume, 3, func(job *suggestionJob) { job.estimate() }},
		"the file changed and no plan was made": {theVolume + "# More.\n", 3, func(job *suggestionJob) { done(job.t, missingPlan(job.rows)...) }},
	} {
		t.Run(name, func(t *testing.T) {
			job := newSuggestionJob(t)
			job.estimate()
			job.push(headCommit)
			job.report()
			job.stands(1, offersGP3)
			job.write("infra/main.tf", next.file)
			job.stub.LineComments[0].Line = next.line
			next.estimate(job)
			job.push(nextCommit)
			job.report()
			if back := job.stands(1, takenBack); strings.Contains(back.Body, "```") {
				t.Errorf("it can still be accepted:\n%s", back.Body)
			}
			// The setting is as it was, and the comment is on its line again.
			job.write("infra/main.tf", theVolume)
			job.stub.LineComments[0].Line = 3
			job.estimate()
			job.push(headCommit)
			job.report()
			job.stands(1, offersGP3)
		})
	}

	t.Run("no plan was made and the file is the same", func(t *testing.T) {
		job := newSuggestionJob(t)
		job.estimate()
		job.push(headCommit)
		job.report()
		done(t, missingPlan(job.rows)...)
		job.push(nextCommit)
		job.report()
		job.stands(1, offersGP3)
	})
}

// TestNoSuggestionIsMade holds each case the page on suggestions names.
func TestNoSuggestionIsMade(t *testing.T) {
	for name, change := range map[string]func(job *suggestionJob){
		"off at the base branch": func(job *suggestionJob) { job.stub.Files[configFile] = "comment:\n  show_cost: true\n" },
		"no word at the base":    func(job *suggestionJob) { job.stub.Files[configFile] = "comment:\n  suggestions: sometimes\n" },
		"amounts are withheld": func(job *suggestionJob) {
			job.stub.Files[configFile] = "comment:\n  suggestions: true\n  show_cost: false\n"
		},
		"the address is left out": func(job *suggestionJob) {
			job.stub.Files[configFile] = "comment:\n  suggestions: true\n  cheaper_settings:\n    except: [aws_ebs_volume.data]\n"
		},
		"the head's file is another": func(job *suggestionJob) { job.stub.Files["infra/main.tf"] += "\n" },
		"the head has no such file":  func(job *suggestionJob) { delete(job.stub.Files, "infra/main.tf") },
		"the line is not in the change": func(job *suggestionJob) {
			job.stub.Changed[1].Patch = "@@ -4,2 +4,2 @@\n"
		},
		"a newer commit is there": func(job *suggestionJob) { job.stub.Head = nextCommit },
		"it is closed":            func(job *suggestionJob) { job.stub.Closed = true },
		"another plan is missing": func(job *suggestionJob) {
			done(job.t, "infra", "estimate", "--unavailable", "plan_failed", "--project", "other", "--out", job.rows)
		},
		"another workspace offers none": func(job *suggestionJob) {
			job.note(func(note map[string]any) { note["project"] = "other"; delete(note, "cheaper_settings") })
		},
		"the job that estimates wrote another setting": func(job *suggestionJob) {
			job.offer(func(offer map[string]any) {
				offer["settings"].([]any)[1].(map[string]any)["path"] = "size"
			})
		},
		"the job that estimates wrote another value": func(job *suggestionJob) {
			job.offer(func(offer map[string]any) {
				offer["settings"].([]any)[0].(map[string]any)["to"] = "io2"
			})
		},
		"the job that estimates wrote a text for a number": func(job *suggestionJob) {
			job.offer(func(offer map[string]any) {
				offer["settings"].([]any)[1].(map[string]any)["to"] = "example.com/press"
			})
		},
		"the job that estimates wrote another file": func(job *suggestionJob) {
			job.offer(func(offer map[string]any) {
				offer["place"].(map[string]any)["file"] = "other/main.tf"
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			job := newSuggestionJob(t)
			job.estimate()
			job.push(headCommit)
			change(job)
			said := job.report()
			if len(job.stub.Reviews)+len(job.stub.LineComments) != 0 || len(job.stub.Comments) != 1 {
				t.Errorf("the reviews are %+v and the comments on lines %+v. It said:\n%s", job.stub.Reviews, job.stub.LineComments, said)
			}
		})
	}

	t.Run("a host that fails costs the report nothing", func(t *testing.T) {
		job := newSuggestionJob(t)
		job.estimate()
		job.push(headCommit)
		job.stub.Fail["POST /repos/example/widgets/pulls/7/reviews"] = 422
		if said := job.report(); len(job.stub.Comments) != 1 || len(job.stub.Checks) != 1 || !strings.Contains(said, "costroid: warning: no suggestion was made or changed: ") {
			t.Errorf("%d comments, %d checks, and it said:\n%s", len(job.stub.Comments), len(job.stub.Checks), said)
		}
	})
	t.Run("the most a pull request gets", func(t *testing.T) {
		job := newSuggestionJob(t)
		job.estimate()
		job.push(headCommit)
		job.stub.Reviews = []scmtest.Review{{Login: "github-actions[bot]", Body: "<!-- costroid:suggested 0000000000000001 0000000000000002 0000000000000003 -->\n"}}
		job.report()
		if len(job.stub.LineComments) != 0 {
			t.Errorf("a fourth was made: %+v", job.stub.LineComments)
		}
	})
	t.Run("an agent's run takes none back", func(t *testing.T) {
		agent := agentRows(t)
		job := newSuggestionJob(t)
		job.estimate()
		job.push(headCommit)
		job.report()
		job.rows = agent
		job.write("infra/main.tf", "")
		job.push(nextCommit)
		job.report()
		job.stands(1, offersGP3)
	})
}

// TestTheCommentSaysThatSuggestionsCanBeOn reports a setting that could stand
// on its line. The comment says so where costroid.yml does not speak of
// suggestions, and only there.
func TestTheCommentSaysThatSuggestionsCanBeOn(t *testing.T) {
	says := docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/suggestions.md", Heading: "Accept a cheaper setting on its line", Language: "markdown"})[1]
	unsaid := func(job *suggestionJob) {
		if err := os.Remove(filepath.Join(job.root, configFile)); err != nil {
			t.Fatal(err)
		}
		job.estimate()
		job.push(headCommit)
		delete(job.stub.Files, configFile)
	}
	for name, tc := range map[string]struct {
		change func(job *suggestionJob)
		want   bool
	}{
		"no costroid.yml": {unsaid, true},
		"a costroid.yml that says nothing of them": {func(job *suggestionJob) {
			job.write(configFile, "comment:\n  show_cost: true\n")
			job.estimate()
			job.push(headCommit)
			job.stub.Files[configFile] = "comment:\n  show_cost: true\n"
		}, true},
		"they are off": {func(job *suggestionJob) {
			job.write(configFile, "comment:\n  suggestions: false\n")
			job.estimate()
			job.push(headCommit)
			job.stub.Files[configFile] = "comment:\n  suggestions: false\n"
		}, false},
		"they are on": {func(job *suggestionJob) { job.estimate(); job.push(headCommit) }, false},
		"the line is not in the change": {func(job *suggestionJob) {
			unsaid(job)
			job.stub.Changed[1].Patch = "@@ -4,2 +4,2 @@\n"
		}, false},
		"the head's file is another": {func(job *suggestionJob) {
			unsaid(job)
			job.stub.Files["infra/main.tf"] += "\n"
		}, false},
		"another plan is missing": {func(job *suggestionJob) {
			unsaid(job)
			done(job.t, "infra", "estimate", "--unavailable", "plan_failed", "--project", "other", "--out", job.rows)
		}, false},
		"the host does not answer": {func(job *suggestionJob) {
			unsaid(job)
			job.stub.Fail["GET /repos/example/widgets/pulls/7/files"] = 500
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			job := newSuggestionJob(t)
			tc.change(job)
			said := job.report()
			body := job.stub.Comments[0].Body
			if !strings.Contains(body, "`aws_ebs_volume.data` would cost USD 16.12 a month less") {
				t.Fatalf("the comment does not name the setting:\n%s", body)
			}
			if strings.Contains(body, "\n"+says+"\n\n</details>") != tc.want || strings.Contains(body, "comment.suggestions") != tc.want {
				t.Errorf("the line stands: %t, want %t:\n%s\nIt said:\n%s", !tc.want, tc.want, body, said)
			}
			if made := len(job.stub.LineComments); (made != 0) != (name == "they are on") {
				t.Errorf("%d suggestions were made", made)
			}
		})
	}
}

// note adds a copy of the note beside the rows, changed.
func (j *suggestionJob) note(change func(note map[string]any)) {
	j.t.Helper()
	j.rewrite(func(line []byte, note map[string]any) string {
		change(note)
		return string(line) + "\n" + jsonText(j.t, note) + "\n"
	})
}

// offer changes the one offer of the note that has a place.
func (j *suggestionJob) offer(change func(offer map[string]any)) {
	j.t.Helper()
	j.rewrite(func(_ []byte, note map[string]any) string {
		changed := 0
		for _, offer := range note["cheaper_settings"].(map[string]any)["offers"].([]any) {
			if one := offer.(map[string]any); one["place"] != nil {
				change(one)
				changed++
			}
		}
		if changed != 1 {
			j.t.Fatalf("%d offers have a place", changed)
		}
		return jsonText(j.t, note) + "\n"
	})
}

func (j *suggestionJob) rewrite(as func(line []byte, note map[string]any) string) {
	j.t.Helper()
	path := opportunityNotePath(j.rows)
	line, err := os.ReadFile(path)
	if err != nil {
		j.t.Fatal(err)
	}
	line = bytes.TrimSpace(line)
	var note map[string]any
	if err := json.Unmarshal(line, &note); err != nil {
		j.t.Fatal(err)
	}
	writeFile(j.t, path, as(line, note))
}

func jsonText(t *testing.T, value any) string {
	t.Helper()
	text, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// TestASuggestionHoldsNoTextOfTheFileButItsLines writes names, a comment and a
// tag that would end a fence or hide what follows. The suggestion holds the lines
// it puts in the place of others and nothing else of the file, and a line that
// cannot stand in one ends it.
func TestASuggestionHoldsNoTextOfTheFileButItsLines(t *testing.T) {
	t.Run("around the lines", func(t *testing.T) {
		const hostile = "# ``` <!-- hidden -->\n# [press](https://example.com) @someone\n"
		job := newSuggestionJob(t)
		job.write("infra/main.tf", hostile+strings.Replace(theVolume, "}\n", "  tags = {\n    Name = \"```\\n<!-- hidden --> @someone\"\n  }\n}\n", 1))
		job.estimate()
		job.push(headCommit)
		job.report()
		posted := job.stands(1, offersGP3)
		if posted.Line != 5 || strings.Count(posted.Body, "```") != 2 || strings.Count(posted.Body, "<!--") != 1 {
			t.Errorf("line %d:\n%s", posted.Line, posted.Body)
		}
		for _, text := range []string{"hidden", "press", "someone", "aws_ebs_volume", "infra"} {
			if strings.Contains(posted.Body, text) || strings.Contains(job.stub.Reviews[0].Body, text) {
				t.Errorf("%q is in\n%s\n%s", text, posted.Body, job.stub.Reviews[0].Body)
			}
		}

	})
	t.Run("in a line", func(t *testing.T) {
		job := newSuggestionJob(t)
		job.write("infra/main.tf", strings.Replace(theVolume, "\"gp2\"", "\"gp2\" # ``` <!-- hidden", 1))
		job.estimate()
		job.push(headCommit)
		job.report()
		if len(job.stub.LineComments) != 0 {
			t.Errorf("a line with a fence is in\n%s", job.stub.LineComments[0].Body)
		}
	})
}
