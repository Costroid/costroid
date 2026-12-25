package recipelint

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const showPart = ".costroid-show"

// TestGitLabShowsASavedPlanInTheJobThatMadeIt runs the line that ends the
// script of a team's own job, after that job's own lines and in the shells its
// image may have. The JSON goes where costroid:own looks for it, and a plan
// that cannot be shown does not fail the job.
func TestGitLabShowsASavedPlanInTheJobThatMadeIt(t *testing.T) {
	_, root := gitLabTemplate(t)
	lines := sequence(field(field(root, showPart), "script"))
	if len(lines) != 1 {
		t.Fatalf("%s has %d lines, want 1", showPart, len(lines))
	}
	for name, c := range map[string]struct {
		files, before, tool, fails, source string
		saved                              []string
		shown, ran                         []string
		said                               string
	}{
		"where the script stands":    {files: "infra/p", before: "cd infra", tool: "terraform", saved: []string{"infra/p"}, shown: []string{"infra/p.json"}, ran: []string{"infra"}, said: "costroid: infra/p is ready for costroid:own"},
		"where the plan lies":        {files: "infra/p", tool: "tofu", fails: "checkout", saved: []string{"infra/p"}, shown: []string{"infra/p.json"}, ran: []string{"checkout", "infra"}},
		"several, one of them here":  {files: "dev/p prod/p", before: "cd prod", tool: "terraform", saved: []string{"prod/p"}, shown: []string{"prod/p.json"}, ran: []string{"prod"}},
		"outside the checkout":       {files: "TMP/p", before: "cd infra", tool: "terraform", saved: []string{"TMP/p"}, shown: []string{"TMP/p.json"}, ran: []string{"infra"}},
		"one that cannot be shown":   {files: "p", tool: "terraform", fails: ".", saved: []string{"p"}, ran: []string{"checkout", "checkout", "checkout"}, said: "costroid: this job could not show p: no provider here"},
		"no terraform":               {files: "p", saved: []string{"p"}, said: "costroid: this job could not show p: it holds no terraform and no tofu"},
		"a pipeline of a branch":     {files: "p", tool: "terraform", source: "push", saved: []string{"p"}},
		"a plan that was not made":   {files: "p", tool: "terraform"},
		"a file of an earlier build": {files: "p", before: "mkdir -p .costroid-plans && echo old >.costroid-plans/p.json", tool: "terraform"},
	} {
		for _, shell := range []string{"bash", "sh"} {
			t.Run(name+" in "+shell, func(t *testing.T) {
				s := newPlanShell(t)
				if c.tool != "" {
					s.stub(c.tool, `[ "$1 $2 $3" = "show -no-color -json" ] && [ -e "$4" ] || exit 9
basename "$PWD" >> "$STUB_ROOT/ran"
if [[ -n "$STUB_FAILS" && "$PWD" == *"$STUB_FAILS" ]]; then echo "no provider here" >&2; exit 1; fi
echo '{"shown": true}'`)
				}
				place := func(name string) string {
					if rest, outside := strings.CutPrefix(name, "TMP/"); outside {
						return filepath.Join(s.root, "tmp", rest)
					}
					return filepath.Join(s.checkout, name)
				}
				for _, saved := range c.saved {
					if err := os.MkdirAll(filepath.Dir(place(saved)), 0o755); err != nil {
						t.Fatal(err)
					}
					write(t, place(saved), "PK\x03\x04"+planSecret)
				}
				source, fails := "merge_request_event", c.fails
				if c.source != "" {
					source = c.source
				}
				if fails == "." {
					fails = s.checkout
				}
				command := exec.Command(shell, "-ec", c.before+"\n"+lines[0].Value+"\necho the job goes on")
				command.Dir = s.checkout
				command.Env = []string{"PATH=" + s.path, "STUB_ROOT=" + s.root, "STUB_FAILS=" + fails, "CI_PROJECT_DIR=" + s.checkout, "CI_PIPELINE_SOURCE=" + source,
					"COSTROID_PLAN_FILES=" + strings.ReplaceAll(c.files, "TMP", filepath.Join(s.root, "tmp"))}
				output, err := command.CombinedOutput()
				if err != nil || !strings.Contains(string(output), "the job goes on") || !strings.Contains(string(output), c.said) || strings.Contains(string(output), planSecret) {
					t.Fatalf("%v, and the log is\n%s", err, output)
				}
				if ran := strings.Fields(s.recorded("ran")); strings.Join(ran, " ") != strings.Join(c.ran, " ") {
					t.Errorf("the tool ran in %q, want %q", ran, c.ran)
				}
				var left []string
				_ = filepath.WalkDir(filepath.Join(s.checkout, ".costroid-plans"), func(path string, entry os.DirEntry, err error) error {
					if err == nil && !entry.IsDir() {
						left = append(left, path)
					}
					return nil
				})
				if len(left) != len(c.shown) {
					t.Fatalf("the job keeps %q, want %q", left, c.shown)
				}
				for _, shown := range c.shown {
					name := shown
					if strings.HasPrefix(shown, "TMP/") {
						name = place(shown)
					}
					if data, err := os.ReadFile(filepath.Join(s.checkout, ".costroid-plans", name)); err != nil || string(data) != "{\"shown\": true}\n" {
						t.Errorf("%s holds %q (%v)", shown, data, err)
					}
				}
			})
		}
	}
}
