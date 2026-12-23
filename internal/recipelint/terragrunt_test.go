package recipelint

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// terragruntStub answers as a run over units does: with the plan of each in
// the directory it is given and the report beside them, both holding
// planSecret, as what it prints does.
const terragruntStub = `printf '%s ' "$@" > "$STUB_ROOT/calls"
echo "$TG_TF_PATH" > "$STUB_ROOT/tool"
echo "password = ` + planSecret + `"
[ -z "${STUB_NONE:-}" ] || { echo "Error: no such block" >&2; exit 2; }
for argument; do
  case $last in
    --json-out-dir) mkdir -p "$argument/@HEAD/dev"; echo '{"password": "` + planSecret + `"}' > "$argument/@HEAD/dev/tfplan.json" ;;
    --report-file) echo '[{"Name": "dev"}]' > "$argument" ;;
  esac
  last=$argument
done
exit "${STUB_PLAN:-0}"`

// mergedCheckout is a checkout as a build of a pull request may have: the
// branch leaves the target at base, the target goes on, and HEAD joins the two.
type mergedCheckout struct{ base, target, source string }

func (s *planShell) merged() mergedCheckout {
	s.t.Helper()
	git := func(arguments ...string) string {
		command := exec.Command("git", append([]string{"-C", s.checkout, "-c", "user.name=t", "-c", "user.email=t@example.com"}, arguments...)...)
		answer, err := command.CombinedOutput()
		if err != nil {
			s.t.Fatalf("git %q: %v: %s", arguments, err, answer)
		}
		return strings.TrimSpace(string(answer))
	}
	commit := func(message string) string {
		git("commit", "--quiet", "--allow-empty", "-m", message)
		return git("rev-parse", "HEAD")
	}
	var at mergedCheckout
	git("init", "--quiet", "--initial-branch", "main")
	at.base = commit("base")
	git("switch", "--quiet", "--create", "branch")
	at.source = commit("change")
	git("switch", "--quiet", "main")
	at.target = commit("later")
	git("update-ref", "refs/remotes/origin/main", at.target)
	git("merge", "--quiet", "--no-ff", "-m", "result", "branch")
	return at
}

// terragruntRuns are what each build system's plan with Terragrunt is tried on.
var terragruntRuns = map[string]struct {
	env    []string
	code   int
	priced bool
	say    string
}{
	"the units that change": {nil, 0, true, ""},
	"a unit that fails":     {[]string{"STUB_PLAN=1"}, 1, true, ""},
	"no unit that is read":  {[]string{"STUB_NONE=1"}, 2, false, "Error: no such block"},
}

// ranFrom checks that terragrunt planned what differs from a commit, with the
// terraform of the machine.
func (s *planShell) ranFrom(from string) {
	s.t.Helper()
	calls := s.recorded("calls")
	if !strings.Contains(calls, " --filter ["+from+"...HEAD] --filter-allow-destroy ") || !strings.HasSuffix(calls, " -- plan -input=false -lock=false ") {
		s.t.Errorf("terragrunt ran with %s, not from %s", calls, from)
	}
	if tool := s.recorded("tool"); tool != filepath.Join(s.bin, "terraform")+"\n" {
		s.t.Errorf("terragrunt runs %s", tool)
	}
}

// pricedPlans checks what costroid was asked: to price the directory of the
// plans, or to note that there is none.
func (s *planShell) pricedPlans(priced bool) {
	s.t.Helper()
	want := "infra estimate --unavailable plan_failed "
	if priced {
		want = "infra estimate --plan PLANS "
	}
	argv := regexp.MustCompile(regexp.QuoteMeta(filepath.Join(s.root, "tmp"))+`/\S+/plans `).ReplaceAllString(s.recorded("argv"), "PLANS ")
	if !strings.HasPrefix(argv, want) || strings.Count(argv, "\n") != 1 {
		s.t.Errorf("costroid ran with\n%swant %q", argv, want)
	}
}

// The three build systems plan the units that differ from where the pull
// request starts, and price the directory of their plans. Where one unit fails
// they price the others, and the step fails. The plans stay out of the checkout
// and out of the log.
func TestTerragruntPlansWhatThePullRequestChanges(t *testing.T) {
	for name, c := range terragruntRuns {
		t.Run("GitLab/"+name, func(t *testing.T) {
			s := newPlanShell(t)
			s.stub("terraform", terraformStub)
			s.stub("terragrunt", terragruntStub)
			at := s.merged()
			code, output := s.job(terragruntJob, append([]string{"AWS_ACCESS_KEY_ID=key", "COSTROID_PLAN=terragrunt", "CI_MERGE_REQUEST_DIFF_BASE_SHA=" + at.base}, c.env...)...)
			if code != c.code || !strings.Contains(output, c.say) {
				t.Fatalf("exit %d, want %d: %s", code, c.code, output)
			}
			s.ranFrom(at.base)
			s.pricedPlans(c.priced)
			s.clean(output)
		})
		t.Run("Azure DevOps/"+name, func(t *testing.T) {
			s := newAzureShell(t, "terragrunt", c.env...)
			s.stub("terraform", terraformStub)
			s.stub("terragrunt", terragruntStub)
			at := s.merged()
			code, output := s.step("plan", planStep, "SYSTEM_PULLREQUEST_SOURCECOMMITID="+at.source, "AWS_ACCESS_KEY_ID=key")
			if code != c.code || !strings.Contains(output, c.say) {
				t.Fatalf("exit %d, want %d: %s", code, c.code, output)
			}
			s.ranFrom(at.target)
			priced, said := s.step("plan", priceStep)
			if priced != 0 {
				t.Fatalf("the price step ends with %d: %s", priced, said)
			}
			s.pricedPlans(c.priced)
			s.left(output + said)
		})
		t.Run("Jenkins/"+name, func(t *testing.T) {
			s := newJenkinsShell(t, "terragrunt", c.env...)
			s.stub("terraform", terraformStub)
			s.stub("terragrunt", terragruntStub)
			at := s.merged()
			code, output := s.plan()
			if code != c.code || !strings.Contains(output, c.say) {
				t.Fatalf("exit %d, want %d: %s", code, c.code, output)
			}
			s.ranFrom(at.target)
			if priced, said := s.price(); priced != 0 {
				t.Fatalf("the price step ends with %d: %s", priced, said)
			}
			s.pricedPlans(c.priced)
			if strings.Contains(output, planSecret) {
				t.Errorf("the log shows the plan:\n%s", output)
			}
		})
	}
}

// A checkout that does not say where the pull request starts ends the step with
// what to change, and no unit is planned.
func TestTerragruntNeedsWhereThePullRequestStarts(t *testing.T) {
	missing := strings.Repeat("a", 40)
	for name, c := range map[string]struct {
		run func(t *testing.T) (*planShell, int, string)
		say string
	}{
		"GitLab": {func(t *testing.T) (*planShell, int, string) {
			s := newPlanShell(t)
			s.stub("terraform", terraformStub)
			s.stub("terragrunt", terragruntStub)
			s.merged()
			code, output := s.job(terragruntJob, "COSTROID_PLAN=terragrunt", "CI_MERGE_REQUEST_DIFF_BASE_SHA="+missing)
			return s, code, output
		}, "costroid: the clone does not hold " + missing + ", where the merge request starts: set GIT_DEPTH to 0"},
		"Azure DevOps": {func(t *testing.T) (*planShell, int, string) {
			s := newAzureShell(t, "terragrunt")
			s.stub("terraform", terraformStub)
			s.stub("terragrunt", terragruntStub)
			at := s.merged()
			if answer, err := exec.Command("git", "-C", s.checkout, "reset", "--quiet", "--hard", at.source).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, answer)
			}
			code, output := s.step("plan", planStep, "SYSTEM_PULLREQUEST_SOURCECOMMITID="+at.source)
			return s.planShell, code, output
		}, "costroid: the checkout is not the merge of the pull request, so nothing tells which units it changes"},
		"Jenkins": {func(t *testing.T) (*planShell, int, string) {
			s := newJenkinsShell(t, "terragrunt", "CHANGE_TARGET=next")
			s.stub("terraform", terraformStub)
			s.stub("terragrunt", terragruntStub)
			s.merged()
			code, output := s.plan()
			return s.planShell, code, output
		}, "costroid: the checkout does not hold next, so nothing tells which units change"},
	} {
		s, code, output := c.run(t)
		if code != 1 || !strings.Contains(output, c.say) || s.recorded("calls") != "" {
			t.Errorf("%s: exit %d, terragrunt ran with %q: %s", name, code, s.recorded("calls"), output)
		}
	}
}

// GitLab tests the merged result where a project asks it to. The units then
// differ from the target branch, whose later commits are no change of the
// merge request's.
func TestGitLabTerragruntLeavesOutWhatTheTargetChanged(t *testing.T) {
	for _, event := range []string{"merged_result", "merge_train"} {
		s := newPlanShell(t)
		s.stub("terraform", terraformStub)
		s.stub("terragrunt", terragruntStub)
		at := s.merged()
		if code, output := s.job(terragruntJob, "COSTROID_PLAN=terragrunt", "CI_MERGE_REQUEST_DIFF_BASE_SHA="+at.base, "CI_MERGE_REQUEST_EVENT_TYPE="+event); code != 0 {
			t.Fatalf("%s: exit %d: %s", event, code, output)
		}
		s.ranFrom(at.target)
	}
}

// jenkinsShell runs the steps of the pipeline's first stage as an agent does,
// on planShell's stubs.
type jenkinsShell struct {
	*planShell
	scripts []string
	env     []string
}

// jenkinsSetting is a setting of the pipeline, and jenkinsScript a script.
var (
	jenkinsSetting = regexp.MustCompile(`(?m)^    ([A-Z][A-Z0-9_]*) = '([^']*)'$`)
	jenkinsScript  = regexp.MustCompile(`(?s)\bsh '''(.*?)'''`)
)

func newJenkinsShell(t *testing.T, plan string, env ...string) *jenkinsShell {
	t.Helper()
	source, _, stages := jenkinsParts(t)
	s := &jenkinsShell{planShell: newPlanShell(t)}
	for _, match := range jenkinsScript.FindAllStringSubmatch(stages["Price the change"], -1) {
		// Groovy reads these two in such a string.
		s.scripts = append(s.scripts, strings.NewReplacer("\\\n", "", `\n`, "\n").Replace(match[1]))
	}
	if len(s.scripts) != 3 {
		t.Fatalf("the first stage has %d scripts, want 3", len(s.scripts))
	}
	for _, match := range jenkinsSetting.FindAllStringSubmatch(source, -1) {
		s.env = append(s.env, match[1]+"="+match[2])
	}
	s.env = append(s.env, "PATH="+s.path, "STUB_ROOT="+s.root, "WORKSPACE_TMP="+filepath.Join(s.root, "tmp"), "BRANCH_NAME=main", "CHANGE_TARGET=main", "COSTROID_PLAN="+plan)
	s.env = append(s.env, env...)
	return s
}

// plan runs the step before the credential's and the one that has it.
func (s *jenkinsShell) plan() (int, string) {
	s.t.Helper()
	if code, output := s.runLines(s.checkout, s.scripts[:1], s.env...); code != 0 {
		return code, output
	}
	return s.runLines(s.checkout, s.scripts[1:2], s.env...)
}

func (s *jenkinsShell) price() (int, string) {
	s.t.Helper()
	return s.runLines(s.checkout, s.scripts[2:3], s.env...)
}
