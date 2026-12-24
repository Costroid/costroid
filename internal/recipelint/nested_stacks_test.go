package recipelint

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// nestedStub stands in for aws with a stack that holds one that holds another.
// The change set that aws cloudformation deploy makes names the nested stack
// and nothing of what changes in it, and the second one names the change set
// of each. FAILS is the call that AWS refuses. With NEEDS a secret parameter has
// no default, so AWS refuses a set that leaves it out. RESOURCES are those of
// the second set, where the first has Jobs alone.
const nestedStub = `echo "$*" >>"$STUB_ROOT/calls"
[ "$2" != "$FAILS" ] || { echo "An error occurred (AccessDenied)" >&2; exit 254; }
id='' last='' parameters=/dev/null
for argument; do
  [ "$last" != --change-set-name ] || id=${argument##*/}
  [ "$last" != --parameters ] || parameters=${argument#file://}
  last=$argument
done
set=arn:aws:cloudformation:us-east-1:111122223333:changeSet/a
case "$2 $*" in
  "deploy "*) echo "aws cloudformation describe-change-set --change-set-name $set/first" ;;
  "create-change-set "*)
    [ -z "$NEEDS" ] || grep -q secret "$parameters" || { echo "Parameters: [Key] must have values" >&2; exit 254; }
    echo "$set/whole" ;;
  "describe-stacks "*) echo "$STATUS" ;;
  "describe-change-set "*"== '****'"*) echo '["stated", "secret"]' ;;
  "describe-change-set "*Parameters*) echo '["stated"]' ;;
  "describe-change-set "*LogicalResourceId*) [ "$id" = first ] && echo '["Jobs"]' || echo "${RESOURCES:-[\"Jobs\"]}" ;;
  "describe-change-set "*--query*) case $id in whole) echo "None	$set/child" ;; child) echo "$set/grandchild" ;; *) echo None ;; esac ;;
  "describe-change-set "*) printf '{\n    "Id": "%s",\n    "ResourceType": "AWS::CloudFormation::Stack"\n}\n' "$id" ;;
  "get-template "*) [ "$id" != grandchild ] || exit 254; echo '{"TemplateBody": {}}' ;;
esac`

// nestedAnswer is what the job keeps of the change sets.
func nestedAnswer(ids ...string) string {
	kept := ""
	for _, id := range ids {
		kept += "{\n    \"Id\": \"" + id + "\",\n    \"ResourceType\": \"AWS::CloudFormation::Stack\"\n}\n"
		if id != "grandchild" {
			kept += "{\"TemplateBody\": {}}\n"
		}
	}
	return kept
}

// TestTheRecipesPriceWhatChangesInANestedStack runs the change set of the
// three recipes against nestedStub. The estimate reads the change sets of the
// whole hierarchy, a nested one with no template among them, and both of the
// stack's own are deleted. Where AWS refuses the second one, the job passes
// with the first and says so. A new stack takes the default of a secret
// parameter, whose value AWS does not show, and the mask where it has none.
func TestTheRecipesPriceWhatChangesInANestedStack(t *testing.T) {
	const set = "--change-set-name arn:aws:cloudformation:us-east-1:111122223333:changeSet/a/"
	hosts := map[string]func(t *testing.T, env []string) (code int, output, calls, kept string){
		"GitHub": func(t *testing.T, env []string) (int, string, string, string) {
			s := newShell(t)
			s.stub("aws", nestedStub)
			command := exec.Command("bash", "-e", "-c", planScript(t, stackRecipe, "Change set"))
			command.Env = append([]string{
				"PATH=" + s.bin + ":" + os.Getenv("PATH"), "STUB_ROOT=" + s.root, "RUNNER_TEMP=" + s.root,
				"STACK_NAME=my-stack", "TEMPLATE_FILE=template.yaml", "TEMPLATE_BUCKET=", "AWS_REGION=us-east-1",
			}, env...)
			printed, _ := command.CombinedOutput()
			kept, _ := os.ReadFile(filepath.Join(s.root, "change-set"))
			return command.ProcessState.ExitCode(), string(printed), read(t, filepath.Join(s.root, "calls")), string(kept)
		},
		"GitLab": func(t *testing.T, env []string) (int, string, string, string) {
			s := newPlanShell(t)
			s.stub("aws", nestedStub)
			code, output := s.job("costroid:cloudformation", env...)
			return code, output, s.recorded("calls"), s.recorded("read.json")
		},
		"Azure Pipelines": func(t *testing.T, env []string) (int, string, string, string) {
			s := newAzureShell(t, "cloudformation", env...)
			s.stub("aws", nestedStub)
			code, output := s.step("plan", planStep, "AWS_ACCESS_KEY_ID=key", "AWS_SECRET_ACCESS_KEY=secret")
			return code, output, s.recorded("calls"), s.recorded(filepath.Join("tmp", "costroid", "plan.json"))
		},
	}
	whole, first := nestedAnswer("whole", "child", "grandchild"), nestedAnswer("first")
	for name, c := range map[string]struct {
		env  []string
		asks []string
		kept string
		sets []string
	}{
		"a stack that runs": {[]string{"STATUS=UPDATE_COMPLETE", "TEMPLATE_BUCKET="},
			[]string{" --include-nested-stacks ", " --change-set-type UPDATE ", " --template-body file://template.yaml ", "UsePreviousValue: `true`"}, whole, []string{"first", "whole"}},
		"a new stack": {[]string{"STATUS=REVIEW_IN_PROGRESS", "TEMPLATE_BUCKET="},
			[]string{" --change-set-type CREATE ", "'****'].{ParameterKey: ParameterKey, ParameterValue: ParameterValue}][]"}, whole, []string{"first", "whole"}},
		"a new stack with a secret of no default": {[]string{"STATUS=REVIEW_IN_PROGRESS", "NEEDS=1", "TEMPLATE_BUCKET="},
			[]string{" --change-set-type CREATE ", "== '****'].{ParameterKey: ParameterKey, ParameterValue: ParameterValue}][]"}, whole, []string{"first", "whole"}},
		"a new stack that a secret changes": {[]string{"STATUS=REVIEW_IN_PROGRESS", `RESOURCES=["Jobs", "Queue"]`, "TEMPLATE_BUCKET="}, nil, first, []string{"first", "whole"}},
		"with a bucket": {[]string{"STATUS=UPDATE_COMPLETE", "TEMPLATE_BUCKET=shop-builds"},
			[]string{" s3://shop-builds/costroid/first.template\n", " --template-url https://s3.us-east-1.amazonaws.com/shop-builds/costroid/first.template "}, whole, []string{"first", "whole"}},
		"a key that cannot read the stack": {[]string{"STATUS=", "FAILS=describe-stacks"}, nil, first, []string{"first"}},
		"a key that cannot make it":        {[]string{"STATUS=UPDATE_COMPLETE", "FAILS=create-change-set"}, nil, first, []string{"first"}},
		"a change set that fails":          {[]string{"STATUS=UPDATE_COMPLETE", "FAILS=wait"}, nil, first, []string{"first", "whole"}},
	} {
		for _, host := range slices.Sorted(maps.Keys(hosts)) {
			t.Run(name+"/"+host, func(t *testing.T) {
				code, output, calls, kept := hosts[host](t, c.env)
				if code != 0 || kept != c.kept {
					t.Errorf("exit %d, and the estimate reads\n%swant\n%s%s", code, kept, c.kept, output)
				}
				if says := strings.Contains(output, "What changes in the nested stacks of my-stack has no price, as the lines above say."); says != (c.kept == first) {
					t.Errorf("the log says\n%s", output)
				}
				if asked := strings.Contains(calls, "== '****'].{ParameterKey: ParameterKey, ParameterValue"); asked != slices.Contains(c.env, "NEEDS=1") {
					t.Errorf("the mask stands in for a secret parameter %t:\n%s", asked, calls)
				}
				for _, want := range c.asks {
					if !strings.Contains(calls, want) {
						t.Errorf("aws was not asked with %q:\n%s", want, calls)
					}
				}
				var deleted []string
				for line := range strings.Lines(calls) {
					if id, of := strings.CutPrefix(strings.TrimSpace(line), "cloudformation delete-change-set "+set); of {
						deleted = append(deleted, id)
					}
				}
				if !slices.Equal(deleted, c.sets) || strings.Contains(calls, "execute-change-set") {
					t.Errorf("deleted %v, want %v:\n%s", deleted, c.sets, calls)
				}
			})
		}
	}
}
