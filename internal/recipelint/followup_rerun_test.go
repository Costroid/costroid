package recipelint

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	osexec "os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The gh-aw runs the follow-up reads: two runs of the gh-aw workflow, each
// ended before the follow-up that reads it started.
const (
	endedRun      = "16873400517"
	otherEndedRun = "16873400733"
)

// The usage a gh-aw run uploads, as the follow-up's read job downloads it:
// the recorded Claude run, and the recorded Codex run as other usage.
const (
	claudeRun = "../adapter/ghaw/testdata/0.29.0/claude"
	codexRun  = "../adapter/ghaw/testdata/0.29.0/codex"
)

// ghAwFollowUp is one run of the gh-aw follow-up: a completed attempt of a
// gh-aw run sends a workflow_run event, and the event starts a run of the
// follow-up with a run id of its own. GitHub hands every attempt of that run
// the same event, so each attempt reads the same ended run and attempt.
type ghAwFollowUp struct {
	run   string
	event string
}

func newGhAwFollowUp(t *testing.T, run, ended string, attempt int) ghAwFollowUp {
	t.Helper()
	event := filepath.Join(t.TempDir(), "event.json")
	write(t, event, fmt.Sprintf(`{"action":"completed","workflow_run":{"id":%s,"run_attempt":%d,"event":"pull_request","status":"completed","conclusion":"success","head_repository":{"full_name":%q}}}`,
		ended, attempt, rerunRepository))
	return ghAwFollowUp{run: run, event: event}
}

// env is the environment GitHub gives a job of attempt of the follow-up run.
func (f ghAwFollowUp) env(attempt string) []string {
	return []string{
		"GITHUB_ACTIONS=true", "GITHUB_REPOSITORY=" + rerunRepository, "GITHUB_REPOSITORY_ID=" + rerunRepositoryID,
		"GITHUB_RUN_ID=" + f.run, "GITHUB_RUN_ATTEMPT=" + attempt, "GITHUB_REF=refs/heads/main",
		"GITHUB_EVENT_NAME=workflow_run", "GITHUB_EVENT_PATH=" + f.event,
	}
}

// followUpAttempt is what one attempt of the follow-up wrote and sent: the
// rows and the result object its read job kept, the rows file its ingest job
// sent, and the ingest stage's exit and lines.
type followUpAttempt struct {
	rows, object, sent string
	code               int
	said               string
}

// attempt runs attempt of the follow-up run. Its read job runs the recipe's
// own read step on a runner of its own, which downloaded the usage and info
// artifacts of the gh-aw run recorded in usage. Its ingest job fetches the
// files the read job kept, as GitHub gives the artifact, and runs the ingest
// stage with the built binary to the platform.
func (f ghAwFollowUp) attempt(t *testing.T, s *shell, platform *rerunPlatform, attempt, usage string) followUpAttempt {
	t.Helper()
	temp := t.TempDir()
	onTheRunner(t, s, temp)
	for artifact, into := range map[string]string{"usage": "gh-aw-usage", "info": "info"} {
		if err := os.CopyFS(filepath.Join(temp, into), os.DirFS(filepath.Join(usage, artifact))); err != nil {
			t.Fatal(err)
		}
	}
	command := osexec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", ghAwIngestRun)
	command.Env = append(f.env(attempt), "PATH="+s.bin+":/usr/bin:/bin", "HOME="+t.TempDir(), "RUNNER_TEMP="+temp)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("attempt %s: the read step: %v: %s", attempt, err, output)
	}
	fetched := filepath.Join(temp, "costroid-rows-in")
	if err := os.Mkdir(fetched, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, kept := range followUpKept(t, temp) {
		write(t, filepath.Join(fetched, filepath.Base(kept)), read(t, kept))
	}
	sent := onRunner(scalarField(field(actionSteps(t)["Send the rows to the ledger"].node, "env"), "COSTROID_ROWS"), temp)
	code, said := platform.stage(s, temp, sent, attempt, f.env(attempt))
	return followUpAttempt{
		rows: read(t, filepath.Join(temp, "costroid-rows.jsonl")), object: read(t, filepath.Join(temp, "costroid-rows.run.json")),
		sent: sent, code: code, said: said,
	}
}

// followUpKept is every file the follow-up's read job keeps in its artifact,
// on a runner whose temp directory is temp.
func followUpKept(t *testing.T, temp string) []string {
	t.Helper()
	documents, err := parse([]byte(read(t, filepath.Join(recipesDir, ghAwFollowUpRecipe))))
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, step := range sequence(field(field(field(documents[0], "jobs"), "read"), "steps")) {
		if scalarField(step, "name") != "Keep the rows" {
			continue
		}
		for line := range strings.Lines(scalarField(field(step, "with"), "path")) {
			if line = strings.TrimSpace(line); line != "" {
				kept = append(kept, onRunner(line, temp))
			}
		}
	}
	if len(kept) != 2 {
		t.Fatalf("the read job keeps %v, not the rows and the result object", kept)
	}
	return kept
}

// rowCount counts the rows of a rows file.
func rowCount(rows string) int {
	count := 0
	for line := range strings.Lines(rows) {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}

// endedRunLine is what export says when it names a batch for the attempt of
// the run the rows were read from.
func endedRunLine(run string, attempt int) string {
	return fmt.Sprintf("costroid: the rows were read from attempt %d of run %s, which had ended, so the batch is named for that attempt, whichever attempt of this run sends it\n", attempt, run)
}

// TestAGhAwFollowUpReadJobRunAgainRestatesItsBatch runs the gh-aw follow-up
// that attempt 2 of a gh-aw run started, as attempt 1 and again as its read
// job run alone in attempt 2, on runners that downloaded the same finished
// run's usage. GitHub re-runs the jobs that need a job run again, so the
// ingest job runs in attempt 2 too, and sends the rows attempt 2 kept. They are
// byte for byte the first attempt's, and each result object states the
// attempt that wrote it, as before. Both attempts name the batch for attempt 2
// of the gh-aw run, the run the rows were read from, so the second send is a
// repeat and the platform holds the gh-aw run's rows once.
func TestAGhAwFollowUpReadJobRunAgainRestatesItsBatch(t *testing.T) {
	recipe := read(t, filepath.Join(recipesDir, ghAwFollowUpRecipe))
	if !strings.Contains(recipe, "        run: "+ghAwIngestRun+"\n") {
		t.Fatalf("the recipe's read step no longer runs %s", ghAwIngestRun)
	}
	s := newShell(t)
	costroidOnPath(t, s)
	platform := newRerunPlatform(t)
	followUp := newGhAwFollowUp(t, rerunRun, endedRun, 2)
	var attempts []followUpAttempt
	for _, attempt := range []string{"1", "2"} {
		sent := followUp.attempt(t, s, platform, attempt, claudeRun)
		if sent.code != 0 || strings.Contains(sent.said, "::warning::") {
			t.Fatalf("attempt %s: exit %d: %s", attempt, sent.code, sent.said)
		}
		if !strings.Contains(sent.said, endedRunLine(endedRun, 2)) {
			t.Errorf("attempt %s does not say which run the rows were read from:\n%s", attempt, sent.said)
		}
		attempts = append(attempts, sent)
	}
	if rows := attempts[0].rows; rows == "" || rows != attempts[1].rows {
		t.Errorf("the job run again wrote other rows:\n%s\nthe first:\n%s", attempts[1].rows, rows)
	}
	for i, sent := range attempts {
		var stated struct {
			CIRun struct {
				ID      int64 `json:"id"`
				Attempt int   `json:"attempt"`
			} `json:"ci_run"`
		}
		if err := json.Unmarshal([]byte(sent.object), &stated); err != nil || strconv.FormatInt(stated.CIRun.ID, 10) != rerunRun || stated.CIRun.Attempt != i+1 {
			t.Errorf("attempt %d's result object states run %d, attempt %d: %v", i+1, stated.CIRun.ID, stated.CIRun.Attempt, err)
		}
	}
	batch := rerunRepositoryID + "-" + rerunRun + "-2"
	if !slices.Equal(platform.sent, []string{batch, batch}) || !slices.Equal(platform.answered, []int{http.StatusAccepted, http.StatusOK}) {
		t.Errorf("the stage sent %q, answered %v; want %s twice, answered 202 then 200", platform.sent, platform.answered, batch)
	}
	if !strings.Contains(attempts[1].said, "already held, so nothing changed") {
		t.Errorf("the job run again: %s", attempts[1].said)
	}
	if stored, want := platform.stored(), rowCount(attempts[0].rows); len(platform.batches) != 1 || stored != want || want == 0 {
		t.Errorf("the platform holds %d batches of %d rows, want one of %d", len(platform.batches), stored, want)
	}
}

// TestTwoEndedRunsReadByTheFollowUpNameTwoBatches runs the follow-up for
// three completed attempts: the first attempt of a gh-aw run, the second
// attempt of the same run, whose agent ran again, and the first attempt of
// another gh-aw run. Each completion sends an event of its own, which starts
// a follow-up run of its own, so each batch id holds a run id no other
// follow-up run has. All three read the same usage here, so only their names
// keep them apart: three batches, each counted.
func TestTwoEndedRunsReadByTheFollowUpNameTwoBatches(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	platform := newRerunPlatform(t)
	var want []string
	rows := 0
	for _, run := range []struct {
		followUp, ended string
		attempt         int
	}{
		{rerunRun, endedRun, 1},
		{"16873412044", endedRun, 2},
		{"16873415580", otherEndedRun, 1},
	} {
		sent := newGhAwFollowUp(t, run.followUp, run.ended, run.attempt).attempt(t, s, platform, "1", claudeRun)
		if sent.code != 0 || strings.Contains(sent.said, "::warning::") || !strings.Contains(sent.said, endedRunLine(run.ended, run.attempt)) {
			t.Fatalf("the follow-up of attempt %d of run %s: exit %d: %s", run.attempt, run.ended, sent.code, sent.said)
		}
		want = append(want, rerunRepositoryID+"-"+run.followUp+"-"+strconv.Itoa(run.attempt))
		rows += rowCount(sent.rows)
	}
	if !slices.Equal(platform.sent, want) || !slices.Equal(platform.answered, []int{http.StatusAccepted, http.StatusAccepted, http.StatusAccepted}) {
		t.Errorf("the follow-ups sent %q, answered %v; want %q, each accepted", platform.sent, platform.answered, want)
	}
	if stored := platform.stored(); len(platform.batches) != 3 || stored != rows {
		t.Errorf("the platform holds %d batches of %d rows, want 3 of %d", len(platform.batches), stored, rows)
	}
}

// TestAFollowUpThatReadsOtherRowsAgainIsToldWhatTheLedgerAnswers runs the
// follow-up's read job as attempt 1, and again as attempt 2 after the ended
// run's usage changed, so attempt 2 reads other rows. Both name the batch for
// the ended run's attempt. The batch holds token_verified rows that attempt
// 1's run token sent, so integration/v0.7 answers attempt 2's other bytes 409
// EXPORT_BATCH_RUN_BOUND and stores nothing: the platform keeps attempt 1's
// rows, and the gh-aw run counts once. The job's log says so, and the stage
// warns and never fails the job.
func TestAFollowUpThatReadsOtherRowsAgainIsToldWhatTheLedgerAnswers(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	platform := newRerunPlatform(t)
	followUp := newGhAwFollowUp(t, rerunRun, endedRun, 1)
	first := followUp.attempt(t, s, platform, "1", claudeRun)
	if first.code != 0 || strings.Contains(first.said, "::warning::") {
		t.Fatalf("attempt 1: exit %d: %s", first.code, first.said)
	}
	again := followUp.attempt(t, s, platform, "2", codexRun)
	if again.rows == first.rows {
		t.Fatal("attempt 2 read the same rows, so this test proves nothing")
	}
	batch := rerunRepositoryID + "-" + rerunRun + "-1"
	if !slices.Equal(platform.sent, []string{batch, batch}) || !slices.Equal(platform.answered, []int{http.StatusAccepted, http.StatusConflict}) {
		t.Errorf("the stage sent %q, answered %v; want %s twice, answered 202 then 409", platform.sent, platform.answered, batch)
	}
	if held := platform.batches[batch]; len(platform.batches) != 1 || held.attempt != "1" || platform.stored() != rowCount(first.rows) {
		t.Errorf("the platform holds %d batches, %s's from attempt %q, %d rows; want attempt 1's %d rows alone", len(platform.batches), batch, held.attempt, platform.stored(), rowCount(first.rows))
	}
	for _, line := range []string{
		endedRunLine(endedRun, 1),
		"costroid: Costroid Platform refused batch " + batch + ": 409 EXPORT_BATCH_RUN_BOUND. Another attempt of this run sent the rows it read from attempt 1 of run " + endedRun +
			" as this batch, and these rows are not those, as when that run's artifacts changed between the two reads. The platform keeps the rows that attempt sent, so the run counts once. Nothing was stored, and " + again.sent + " is kept\n",
		"::warning::costroid: Costroid Platform did not take the rows\n",
	} {
		if !strings.Contains(again.said, line) {
			t.Errorf("attempt 2's log lacks %q:\n%s", line, again.said)
		}
	}
	if again.code != 0 {
		t.Errorf("the stage failed the job: exit %d", again.code)
	}
}

// recipeRows is how a recipe's jobs write and send rows, read from its steps.
type recipeRows struct {
	// events are the events the recipe runs on.
	events []string
	// byAgent says a job writes rows where its agent ran: costroid run starts
	// the agent, the action's run and all stages run it, and its read stage
	// reads the execution file or codex home of the agent's step before it.
	byAgent bool
	// ended says a job reads rows from a run that had ended.
	ended bool
	// sends says a job sends a batch to the platform.
	sends bool
}

// readRecipeRows classifies every step of every job of a GitHub recipe, and
// fails on a step that writes rows in a way it does not know.
func readRecipeRows(t *testing.T, name string) recipeRows {
	t.Helper()
	documents, err := parse([]byte(read(t, filepath.Join(recipesDir, name))))
	if err != nil {
		t.Fatal(err)
	}
	var found recipeRows
	on := field(documents[0], "on")
	for _, item := range entries(on) {
		found.events = append(found.events, item.key.Value)
	}
	for _, event := range sequence(on) {
		if event.Kind == yaml.ScalarNode {
			found.events = append(found.events, event.Value)
		}
	}
	for _, job := range entries(field(documents[0], "jobs")) {
		for _, step := range sequence(field(job.value, "steps")) {
			script := scalarField(step, "run")
			stage := ""
			if strings.HasPrefix(scalarField(step, "uses"), "Costroid/costroid/action@") {
				stage = scalarField(field(step, "with"), "stage")
			}
			switch {
			case stage == "run" || stage == "read" || stage == "all" || strings.Contains(script, "costroid run "):
				found.byAgent = true
			case strings.Contains(script, "costroid ingest-run --from gh-aw="):
				found.ended = true
			case strings.Contains(script, "ingest-run"):
				t.Errorf("%s: job %s reads rows with %q, which this test does not classify", name, job.key.Value, script)
			}
			if stage == "ingest" || strings.Contains(script, "costroid export") && !strings.Contains(script, "--format") {
				found.sends = true
			}
		}
	}
	return found
}

// TestARecipeWhoseAgentWritesItsRowsNamesItsBatchAsBefore reads every recipe.
// The gh-aw follow-up alone reads rows from a run that had ended, and only a
// workflow_run event starts it. Every other recipe that writes rows writes
// them where its agent ran. For each of those that sends a batch, the ingest
// stage sends the rows attempt 1 wrote from a job run again in attempt 2 as
// attempt 1's batch, and the rows of an attempt 2 that ran the agent again as
// attempt 2's, as before: under every event the recipe runs on, and under a
// completed workflow_run event too, whose name alone changes no batch. The
// GitLab template names its batch itself, for the rows it holds, as
// TestGitLabExportNamesTheBatchForItsRows shows.
func TestARecipeWhoseAgentWritesItsRowsNamesItsBatchAsBefore(t *testing.T) {
	names, err := os.ReadDir(recipesDir)
	if err != nil {
		t.Fatal(err)
	}
	if gitlab := read(t, filepath.Join(recipesDir, "gitlab-ci.yml")); !strings.Contains(gitlab, "costroid run ") || strings.Count(gitlab, "costroid export ") != strings.Count(gitlab, "--batch-id ") {
		t.Error("the GitLab template no longer writes its rows with costroid run, or sends a batch it does not name")
	}
	s := newShell(t)
	costroidOnPath(t, s)
	completed := newGhAwFollowUp(t, rerunRun, endedRun, 3).event
	example := read(t, "../comment/testdata/rows.jsonl")
	first, _, _ := strings.Cut(example, "\n")
	sending := 0
	for _, entry := range names {
		name := entry.Name()
		if !strings.HasPrefix(name, "github-") {
			continue
		}
		found := readRecipeRows(t, name)
		switch {
		case name == ghAwFollowUpRecipe:
			if !found.ended || found.byAgent || !slices.Equal(found.events, []string{"workflow_run"}) {
				t.Errorf("%s: %+v; want rows read from an ended run alone, on workflow_run alone", name, found)
			}
			continue
		case found.ended:
			t.Errorf("%s reads rows from an ended run, as only %s does", name, ghAwFollowUpRecipe)
		}
		if !found.byAgent || !found.sends {
			continue
		}
		sending++
		for _, event := range append(slices.Clone(found.events), "workflow_run") {
			path := completed
			if event != "workflow_run" {
				path = filepath.Join(t.TempDir(), "event.json")
				write(t, path, `{"action":"opened"}`)
			}
			for _, send := range []struct {
				rows    string
				wrote   int
				comment string
			}{
				{example, 1, "the ingest job run again alone"},
				{first + "\n", 2, "an attempt that ran the agent again"},
			} {
				platform := newRerunPlatform(t)
				rows := writeRowsOfAttempt(t, send.rows, send.wrote)
				env := []string{
					"GITHUB_ACTIONS=true", "GITHUB_REPOSITORY=" + rerunRepository, "GITHUB_REPOSITORY_ID=" + rerunRepositoryID,
					"GITHUB_RUN_ID=" + rerunRun, "GITHUB_RUN_ATTEMPT=2", "GITHUB_REF=refs/heads/main",
					"GITHUB_EVENT_NAME=" + event, "GITHUB_EVENT_PATH=" + path,
				}
				temp := t.TempDir()
				onTheRunner(t, s, temp)
				code, said := platform.stage(s, temp, rows, "2", env)
				want := rerunRepositoryID + "-" + rerunRun + "-" + strconv.Itoa(send.wrote)
				if code != 0 || strings.Contains(said, "::warning::") || !slices.Equal(platform.sent, []string{want}) || strings.Contains(said, "read from attempt") {
					t.Errorf("%s on %s, %s: sent %q, want %s: exit %d: %s", name, event, send.comment, platform.sent, want, code, said)
				}
			}
		}
	}
	if sending == 0 {
		t.Fatal("no recipe's agent writes rows a job sends, so this test proves nothing")
	}
}

// writeRowsOfAttempt writes rows as attempt of the example run wrote them: the
// rows file, and beside it the two fields export reads of the result object,
// the run and its attempt and the digest of the rows file.
func writeRowsOfAttempt(t *testing.T, rows string, attempt int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "costroid-rows.jsonl")
	write(t, path, rows)
	write(t, filepath.Join(filepath.Dir(path), "costroid-rows.run.json"),
		fmt.Sprintf(`{"ci_run":{"id":%s,"attempt":%d},"rows_file_sha256":"%x"}`+"\n", rerunRun, attempt, sha256.Sum256([]byte(rows))))
	return path
}
