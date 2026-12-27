package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/docstest"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// stateSecret stands in shop.json as an output, a password and the user data
// of an instance.
const stateSecret = "hunter2-hunter2"

// inStates moves to a directory that holds the states of testdata/savings, and
// answers the arguments of infra savings on the fixture's prices.
func inStates(t *testing.T) func(args ...string) []string {
	t.Helper()
	bundle, dir := estimatetest.Bundle(t), t.TempDir()
	for _, name := range []string{"shop.json", "network.json"} {
		writeFile(t, filepath.Join(dir, name), readFile(t, filepath.Join(sourceDir, "testdata", "savings", name)))
	}
	t.Chdir(dir)
	return func(args ...string) []string {
		return append([]string{"infra", "savings", "--prices", bundle, "--at", "2026-12-15T12:00:00Z"}, args...)
	}
}

func TestInfraSavingsSaysOnOneScreenWhatCostsLess(t *testing.T) {
	shown := docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/savings.md", Heading: "Several states at once", Language: "text"})
	savings := inStates(t)
	code, stdout, stderr := execute(t, savings("shop.json", "network.json")...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if len(shown) != 1 || shown[0]+"\n" != stdout {
		t.Errorf("docs/savings.md does not show what the command prints:\n%s", stdout)
	}
	for line := range strings.Lines(stdout) {
		if len(line) > screenWidth+1 && !strings.Contains(line, "https://") {
			t.Errorf("a line is wider than %d columns: %s", screenWidth, line)
		}
	}
	// The sums of the states make the sum of all.
	var object savingsRead
	_, printed, _ := execute(t, savings("--json", "shop.json", "network.json")...)
	if err := json.Unmarshal([]byte(printed), &object); err != nil {
		t.Fatal(err)
	}
	if object.ListCost != "688.384" || object.States[0].ListCost != "654.16" || object.States[1].ListCost != "34.224" || object.Less != "184.754375" {
		t.Errorf("the object's sums are %+v", object)
	}
}

// savingsRead is what the tests read of the object.
type savingsRead struct {
	ListCost string `json:"list_cost"`
	Less     string `json:"list_cost_decrease"`
	States   []struct {
		Name     string `json:"name"`
		ListCost string `json:"list_cost"`
	} `json:"states"`
	Cheaper []struct {
		State, Address, Rule string
	} `json:"cheaper_settings"`
	LookAt []struct {
		Address, Why string
	} `json:"look_at"`
}

func TestInfraSavingsNamesTheFiveLargestUnlessAskedForAll(t *testing.T) {
	savings := inStates(t)
	var disks []string
	for n, size := range []int{100, 200, 300, 1000, 1100, 1200, 1300, 1400} {
		disks = append(disks, `{"address":"aws_ebs_volume.disk`+string(rune('a'+n))+`","mode":"managed","type":"aws_ebs_volume","provider_name":"registry.terraform.io/hashicorp/aws","values":{"id":"vol-`+string(rune('a'+n))+`","availability_zone":"eu-central-1a","type":"gp2","size":`+jsonOf(t, size)+`}}`)
	}
	writeFile(t, "disks.json", `{"format_version":"1.0","values":{"root_module":{"resources":[`+strings.Join(disks, ",")+`]}}}`)
	_, some, _ := execute(t, savings("disks.json")...)
	_, all, _ := execute(t, savings("--all", "disks.json")...)
	numbered := regexp.MustCompile(`(?m)^[0-9]+\. `)
	left := regexp.MustCompile(`(?m)^([0-9]+) more settings?, USD [0-9.,]+ a month together: --all names each\.$`).FindStringSubmatch(some)
	if n := len(numbered.FindAllString(all, -1)); len(numbered.FindAllString(some, -1)) != shownSavings || n <= shownSavings || left == nil || left[1] != jsonOf(t, n-shownSavings) || strings.Contains(all, "--all") {
		t.Errorf("without --all the screen names\n%s\nand with it\n%s", some, all)
	}
	if !strings.Contains(some, "\n1. aws_ebs_volume.diskh\n") {
		t.Errorf("the largest is not the first:\n%s", some)
	}
	if strings.Contains(some, " states") || strings.Contains(some, "disks.json") {
		t.Errorf("one state is named as one of several:\n%s", some)
	}
}

func jsonOf(t *testing.T, value any) string {
	t.Helper()
	text, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// piped runs a command with a state on its stdin.
func piped(state string, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := dispatch(context.Background(), args, strings.NewReader(state), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestInfraSavingsReadsAStateFromAPipe(t *testing.T) {
	savings := inStates(t)
	_, fromFile, _ := execute(t, savings("shop.json")...)
	code, stdout, stderr := piped(readFile(t, "shop.json"), savings("-")...)
	if code != 0 || stdout != fromFile {
		t.Errorf("exit %d, %s, and the pipe gives\n%s", code, stderr, stdout)
	}
	if code, stdout, _ := piped(readFile(t, "network.json"), savings("--json", "shop.json", "-")...); code != 0 || !strings.Contains(stdout, `"name":"stdin"`) {
		t.Errorf("exit %d, and beside a file the pipe is not named stdin:\n%s", code, stdout)
	}
}

// A state holds secrets. None is printed, in no form of the answer and in no
// error, and none is in a request: with a bundle there is none.
func TestInfraSavingsRepeatsNoSecretOfAState(t *testing.T) {
	savings := inStates(t)
	whole := readFile(t, "shop.json")
	at := strings.LastIndex(whole, stateSecret)
	for name, text := range map[string]string{
		"cut.json":   whole[:at+4],
		"text.json":  stateSecret,
		"list.json":  strings.Replace(whole, `"mode": "managed"`, `"mode": ["`+stateSecret+`"]`, 1),
		"vault.json": `{"serial":1,"encrypted_data":"` + stateSecret + `"}`,
		"plain.json": whole,
	} {
		writeFile(t, name, text)
		for _, args := range [][]string{{name}, {"--json", name}, {"--all", name, "network.json"}} {
			code, stdout, stderr := execute(t, savings(args...)...)
			if refused := name != "plain.json"; (code != 0) != refused || refused && !strings.HasPrefix(stderr, "costroid: ") {
				t.Errorf("%s: exit %d, %s", name, code, stderr)
			}
			if strings.Contains(stdout+stderr, stateSecret[:4]) {
				t.Errorf("%s: a secret of the state is printed:\n%s%s", name, stdout, stderr)
			}
		}
	}
	entries, err := os.ReadDir(".")
	if err != nil || len(entries) != 7 {
		t.Errorf("infra savings left a file: %v, %v", entries, err)
	}
}

func TestInfraSavingsSaysWhatItCannotRead(t *testing.T) {
	savings := inStates(t)
	writeFile(t, "empty.json", `{"format_version":"1.0"}`)
	writeFile(t, "raw.tfstate", `{"version":4,"resources":[]}`)
	for _, tc := range []struct {
		args []string
		code int
		says string
	}{
		{nil, exitUsage, "infra savings needs a state: terraform show -json | costroid infra savings -"},
		{[]string{"shop.json", "shop.json"}, exitUsage, "infra savings was given shop.json twice, and would count its resources twice"},
		{[]string{"absent.json"}, exitFailure, "state absent.json does not exist"},
		{[]string{"empty.json"}, exitFailure, "holds no resource, so there is nothing to price"},
		{[]string{"raw.tfstate"}, exitFailure, "holds no resource, so there is nothing to price"},
	} {
		if code, stdout, stderr := execute(t, savings(tc.args...)...); code != tc.code || !strings.Contains(stderr, tc.says) || stdout != "" {
			t.Errorf("%q: exit %d, want %d and %q:\n%s%s", tc.args, code, tc.code, tc.says, stdout, stderr)
		}
	}
	var stderr strings.Builder
	if code := dispatch(context.Background(), savings("-"), strings.NewReader(`{"format_version":"1.0"}`), io.Discard, &stderr); code != exitFailure || !strings.HasPrefix(stderr.String(), "costroid: stdin holds no resource, ") {
		t.Errorf("an empty state on standard input: exit %d, %s", code, stderr.String())
	}
	// The other commands of the group read a plan, and a state has no change.
	for _, command := range []string{"estimate", "usage"} {
		if code, _, stderr := execute(t, "infra", command, "--plan", "shop.json"); code == 0 || !strings.Contains(stderr, "costroid infra savings reads a state") {
			t.Errorf("infra %s on a state: exit %d, %s", command, code, stderr)
		}
	}
}

// The object holds what the screen shows, and more: every setting with exact
// amounts.
func TestInfraSavingsJSONMatchesItsSchema(t *testing.T) {
	shown := docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/savings.md", Heading: "For an agent or a script", Language: "json"})
	savings := inStates(t)
	schema := objectSchema(t, "savings")
	template := `{"address":"aws_instance.old","mode":"managed","type":"aws_instance","provider_name":"registry.terraform.io/hashicorp/aws","values":{"id":"i-2","availability_zone":"eu-central-1a","instance_type":"i2.xlarge","tenancy":"default","ami":"ami-1"}}`
	writeFile(t, "old.json", `{"format_version":"1.0","values":{"root_module":{"resources":[`+template+`]}}}`)
	writeFile(t, "free.json", `{"format_version":"1.0","values":{"root_module":{"resources":[{"address":"aws_vpc.a","mode":"managed","type":"aws_vpc","provider_name":"registry.terraform.io/hashicorp/aws","values":{"id":"vpc-9","region":"eu-central-1"}}]}}}`)
	for _, files := range [][]string{{"shop.json", "network.json"}, {"old.json"}, {"free.json"}} {
		code, printed, stderr := execute(t, savings(append([]string{"--json"}, files...)...)...)
		if code != 0 {
			t.Fatalf("%q: exit %d: %s", files, code, stderr)
		}
		oneObject(t, printed, savingsSchema)
		if err := validObject(schema, printed); err != nil {
			t.Errorf("%q: the schema rejects what the command prints: %v\n%s", files, err, printed)
		}
		var object savingsRead
		if err := json.Unmarshal([]byte(printed), &object); err != nil {
			t.Fatal(err)
		}
		if files[0] == "old.json" && (len(object.LookAt) != 1 || len(object.Cheaper) != 0 || object.Less != "0") {
			t.Errorf("an i2 instance is to be looked at with no figure: %s", printed)
		}
	}
	_, screen, _ := execute(t, savings("old.json")...)
	if !strings.Contains(screen, "To look at, because the change can lose data") || !strings.Contains(screen, "aws_instance.old\n   Write   instance_type = \"i3.xlarge\" (now \"i2.xlarge\")\n   Why ") {
		t.Errorf("the screen does not name it:\n%s", screen)
	}
	_, screen, _ = execute(t, savings("free.json")...)
	if want := "1 resource. None of them has a cost that a state tells.\nCostroid knows no cheaper setting for any of them that does the same.\n"; !strings.HasPrefix(screen, want) || strings.Contains(screen, "savings plan") {
		t.Errorf("a state with no cost reads:\n%s", screen)
	}

	examples, err := filepath.Glob(filepath.Join(objectsDir, "savings", "*.json"))
	if err != nil || len(examples) < 5 {
		t.Fatalf("%d examples, %v", len(examples), err)
	}
	for _, path := range examples {
		rejected := strings.HasPrefix(filepath.Base(path), "rejected-")
		if err := validObject(schema, readFile(t, path)); (err != nil) != rejected {
			t.Errorf("%s: %v", path, err)
		}
	}
	// The page shows the object of the database alone, which keeps it short.
	_, printed, _ := piped(onlyResource(t, "shop.json", "aws_db_instance.orders"), savings("--json", "-")...)
	var page bytes.Buffer
	if len(shown) != 1 || json.Compact(&page, []byte(shown[0])) != nil || page.String()+"\n" != printed {
		t.Errorf("docs/savings.md does not show the object the command prints:\n%s", printed)
	}
	if !strings.Contains(readFile(t, outputPage), "`"+savingsSchema+"`") {
		t.Errorf("docs/output.md does not name %s", savingsSchema)
	}
}

// onlyResource is a state of testdata/savings with one of its resources.
func onlyResource(t *testing.T, path, address string) string {
	t.Helper()
	var state map[string]any
	if err := json.Unmarshal([]byte(readFile(t, path)), &state); err != nil {
		t.Fatal(err)
	}
	root := state["values"].(map[string]any)["root_module"].(map[string]any)
	root["resources"] = slices.DeleteFunc(root["resources"].([]any), func(resource any) bool {
		return resource.(map[string]any)["address"] != address
	})
	return jsonOf(t, state)
}

// savingsPage describes the command.
var savingsPage = filepath.Join(filepath.Dir(troubleshootingPage), "savings.md")

// TestTheSavingsPageListsWhatIsOnlyLookedAt holds the page's table to the
// rules that give a resource that runs no figure.
func TestTheSavingsPageListsWhatIsOnlyLookedAt(t *testing.T) {
	rules, err := cheaperRules()
	if err != nil {
		t.Fatal(err)
	}
	page := readFile(t, savingsPage)
	var pages []string
	for _, rule := range rules {
		if rule.Look != "" && !slices.Contains(pages, rule.ApplyPage) {
			pages = append(pages, rule.ApplyPage)
			if !strings.Contains(page, "]("+rule.ApplyPage+")") {
				t.Errorf("docs/savings.md does not link %s, which says why %s has no figure", rule.ApplyPage, rule.Name)
			}
		}
	}
	if len(pages) == 0 {
		t.Error("no rule is only looked at")
	}
}
