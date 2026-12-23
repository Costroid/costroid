package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

const acceptedBatch = `{"batch_id":"903114-16873409921-1","status":"accepted"}`

// earlierRelease is the line export prints for a rows file an earlier release
// wrote.
func earlierRelease(path string) string {
	return "costroid: " + path + " holds rows an earlier release wrote, which name no request, so export sends them by integration/v0.7 or earlier\n"
}

// TestVersion16IsTheContractThatTakesRowsAsWritten holds the version export
// sends by first to the contract's own copy, and to the row contract and the
// tag set this binary's rows are held to.
func TestVersion16IsTheContractThatTakesRowsAsWritten(t *testing.T) {
	if contractV16.FocusRow != writtenRowContract || contractV16.TagSet != writtenTagSet {
		t.Errorf("version 0.16 takes %s with %s, and this binary writes %s with %s", contractV16.FocusRow, contractV16.TagSet, writtenRowContract, writtenTagSet)
	}
	schema := contractSchema(t, contractV16, "Contract")
	for _, stated := range []struct {
		contract contract
		holds    bool
	}{{contractV16, true}, {contractV13, false}} {
		body := `{"version":"` + stated.contract.Version + `","tag_set":"` + stated.contract.TagSet + `","focus_row":"` + stated.contract.FocusRow + `"}`
		if err := breaks(t, schema, body); (err == nil) != stated.holds {
			t.Errorf("%s: %v", body, err)
		}
	}
}

// TestAnEarlierPlatformGetsTheRowsItAlwaysDid sends the rows this binary
// writes to a platform that states integration/v0.7. The batch is the earlier
// version's CSV, byte for byte, under FOCUS 1.4.
func TestAnEarlierPlatformGetsTheRowsItAlwaysDid(t *testing.T) {
	stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
	stub.states = speaksBefore10()
	code, stderr := exportBy(t, stub, stub.githubEnv(), "--rows", exampleRows)
	if code != 0 || len(stub.exports) != 1 || !strings.HasPrefix(stderr, versionLine(contractV07)) {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
	if want := withWindowedUnverified(t, earlierCSV); !bytes.Equal(stub.bodies[0], want) {
		t.Errorf("the batch is not the earlier version's CSV:\n%s", stub.bodies[0])
	}
	if got := stub.exports[0].Header.Get("Costroid-Focus-Version"); got != "1.4" {
		t.Errorf("Costroid-Focus-Version: %q", got)
	}
}

// TestRowsOfAnEarlierReleaseGoByTheVersionTheyWereWrittenFor sends a rows file
// an earlier release wrote to a platform that states integration/v0.16. That
// version requires each request's key, as v0.10 does, and no such row states
// one, so export says so, asks for neither, and sends the file by v0.7 as the earlier
// release did. A file that holds one such row among newer ones goes the same
// way.
func TestRowsOfAnEarlierReleaseGoByTheVersionTheyWereWrittenFor(t *testing.T) {
	first, _, _ := strings.Cut(readFile(t, earlierRows), "\n")
	_, rest, _ := strings.Cut(readFile(t, exampleRows), "\n")
	mixed := filepath.Join(t.TempDir(), "rows.jsonl")
	if err := os.WriteFile(mixed, []byte(first+"\n\n"+rest), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, rows := range []string{earlierRows, mixed} {
		stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
		code, stderr := exportBy(t, stub, stub.githubEnv(), "--rows", rows)
		if code != 0 || len(stub.exports) != 1 || !strings.HasPrefix(stderr, earlierRelease(rows)+versionLine(contractV07)) {
			t.Fatalf("%s: exit %d, %d exports: %s", rows, code, len(stub.exports), stderr)
		}
		if want := withWindowedUnverified(t, earlierCSV); !bytes.Equal(stub.bodies[0], want) {
			t.Errorf("%s: the batch is not the earlier version's CSV:\n%s", rows, stub.bodies[0])
		}
		if len(stub.identity) != 1 {
			t.Errorf("%s: GET /identity answered %d times, want once", rows, len(stub.identity))
		}
	}
}

// TestVersion16CarriesARowAsItStands sends a project's estimate with a Spot
// price, beside the agent's rows, some of which name a workload. By
// integration/v0.16
// nothing is taken out: the batch is the rows file as focus-csv's contract
// writes it, but for the run identity each row goes with, and export names no
// tag it left out and no category it restated.
func TestVersion16CarriesARowAsItStands(t *testing.T) {
	out := agentRows(t)
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", goldenPlan(t, "gce-typical"), "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z", "--project", "batch", "--out", out); code != 0 {
		t.Fatalf("infra estimate: exit %d: %s", code, stderr)
	}
	stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
	code, stderr := exportBy(t, stub, pullRequestRun(stub), "--rows", out)
	if code != 0 || len(stub.exports) != 1 || !strings.HasPrefix(stderr, versionLine(contractV16)) {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
	for _, said := range []string{"leaves", "Dynamic"} {
		if strings.Contains(stderr, said) {
			t.Errorf("export says %q:\n%s", said, stderr)
		}
	}
	var stated bytes.Buffer
	if _, err := focus.WriteCSV(&stated, strings.NewReader(readFile(t, out))); err != nil {
		t.Fatal(err)
	}
	want, err := csv.NewReader(&stated).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	got, err := csv.NewReader(bytes.NewReader(stub.bodies[0])).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	tags := slices.Index(want[0], "Tags")
	if len(got) != len(want) || !slices.Equal(got[0], want[0]) {
		t.Fatalf("%d rows under %v, want %d under %v", len(got), got[0], len(want), want[0])
	}
	dynamic, quality, named := 0, 0, 0
	for i := range want[1:] {
		sent, wrote := slices.Clone(got[i+1]), slices.Clone(want[i+1])
		if slices.Contains(sent, focus.PricingDynamic) {
			dynamic++
		}
		if strings.Contains(sent[tags], focus.TagEstimateQuality) {
			quality++
		}
		if strings.Contains(sent[tags], `"costroid/project":"batch"`) && strings.Contains(sent[tags], `"costroid/resource":"google_`) {
			named++
		}
		sent[tags], wrote[tags] = "", ""
		if !slices.Equal(sent, wrote) {
			t.Errorf("row %d went as %v, want %v", i+1, sent, wrote)
		}
	}
	if dynamic == 0 || quality == 0 || named != quality {
		t.Errorf("%d rows went as Dynamic, %d with their quality and %d with their resource and project", dynamic, quality, named)
	}
}

// TestVersion12LosesTheIDOnTheBill sends an estimate that names a resource by
// the id its bill writes to a platform that states integration/v0.12. The row
// contract of that version has no such column, so the batch goes in the columns
// it has, every other cell as the file states it, and export says how many rows
// lost an id.
func TestVersion12LosesTheIDOnTheBill(t *testing.T) {
	out := billedRows(t, `{"private":true}`)
	stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
	stub.states = speaksBefore13()
	code, stderr := exportBy(t, stub, pullRequestRun(stub), "--rows", out)
	want := versionLine(contractV12) + "costroid: the batch leaves out 1 row of SKUs the change stops using: integration 0.12 does not define them\n" +
		"costroid: the batch leaves costroid/sku_monthly_change out of 2 rows: integration 0.12 does not define it\n" +
		"costroid: the batch leaves ResourceId out of 2 rows: integration 0.12 does not define it\n"
	if code != 0 || len(stub.exports) != 1 || !strings.HasPrefix(stderr, want) {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
	var stated bytes.Buffer
	if _, err := focus.WriteV12CSV(&stated, strings.NewReader(readFile(t, out))); err != nil {
		t.Fatal(err)
	}
	got, _, _ := strings.Cut(string(stub.bodies[0]), "\n")
	if header, _, _ := strings.Cut(stated.String(), "\n"); got != header || strings.Contains(got, "ResourceId") {
		t.Errorf("the batch's columns are %s", got)
	}
	if strings.Contains(string(stub.bodies[0]), "i-0abc12345def67890") {
		t.Errorf("the batch holds the id:\n%s", stub.bodies[0])
	}

	stub = newPlatformStub(t, http.StatusAccepted, acceptedBatch)
	if code, stderr = exportBy(t, stub, pullRequestRun(stub), "--rows", out); code != 0 || strings.Contains(stderr, "leaves") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if ids := strings.Count(string(stub.bodies[0]), ",i-0abc12345def67890,"); ids != 2 || !strings.Contains(string(stub.bodies[0]), ",vol-0abc12345def67890,") {
		t.Errorf("by 0.16 the batch holds the instance's id on %d rows:\n%s", ids, stub.bodies[0])
	}
}

// TestTheReportShowsNoIDOnTheBill reports the rows of a private repository,
// which name what they price by the ids of its bill. A comment and a check are
// read by more people than a bill is.
func TestTheReportShowsNoIDOnTheBill(t *testing.T) {
	rows := billedRows(t, `{"private":true}`)
	clearCI(t)
	code, stdout, stderr := execute(t, "report", "--preview", "--rows", rows)
	if code != 0 || !strings.Contains(stdout, "aws_instance.web") {
		t.Fatalf("report: exit %d: %s%s", code, stdout, stderr)
	}
	if strings.Contains(stdout+stderr, "0abc12345def67890") {
		t.Errorf("the report shows an id of the bill:\n%s%s", stdout, stderr)
	}
}

// TestAPublicRepositorysRowsNameNoIDOnTheBill reads the rows the same estimate
// writes in a public repository, and where no one says who can read it.
func TestAPublicRepositorysRowsNameNoIDOnTheBill(t *testing.T) {
	for _, repository := range []string{`{"private":false}`, `{"visibility":"public","private":true}`, `{}`} {
		if text := readFile(t, billedRows(t, repository)); strings.Contains(text, "0abc12345def67890") || strings.Count(text, `"ResourceId":null`) != 3 {
			t.Errorf("%s: %s", repository, text)
		}
	}
}

// billedRows is a rows file of an estimate, made in a pull request's job of the
// repository, of an instance that runs, with its root volume.
func billedRows(t *testing.T, repository string) string {
	t.Helper()
	clearCI(t)
	gitHubRun(t, repository)
	dir := t.TempDir()
	state := `{"id": "i-0abc12345def67890", "arn": "arn:aws:ec2:eu-central-1:111122223333:instance/i-0abc12345def67890", "ami": "ami-0abc", "instance_type": "%s", "tenancy": "default",
		"availability_zone": "eu-central-1a", "root_block_device": [{"volume_id": "vol-0abc12345def67890", "volume_type": "gp3", "volume_size": 20, "iops": 3000, "throughput": 125}]}`
	plan, usage, out := filepath.Join(dir, "plan.json"), filepath.Join(dir, "usage.yml"), filepath.Join(dir, "rows.jsonl")
	for path, text := range map[string]string{
		plan: `{"format_version": "1.2", "terraform_version": "1.13.4", "resource_changes": [{"address": "aws_instance.web", "mode": "managed", "type": "aws_instance", "name": "web",
			"provider_name": "registry.terraform.io/hashicorp/aws", "change": {"actions": ["update"], "before": ` + fmt.Sprintf(state, "m7i.large") + `, "after": ` + fmt.Sprintf(state, "m7i.xlarge") + `, "after_unknown": {}}}],
			"configuration": {"provider_config": {"aws": {"name": "aws", "full_name": "registry.terraform.io/hashicorp/aws", "expressions": {"region": {"constant_value": "eu-central-1"}}}},
			"root_module": {"resources": [{"address": "aws_instance.web", "mode": "managed", "type": "aws_instance", "name": "web", "provider_config_key": "aws", "expressions": {}}]}}}`,
		usage: "version: 1\nresources:\n  aws_instance.web:\n    operating_system: Linux\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", plan, "--usage", usage, "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z", "--out", out); code != 0 {
		t.Fatalf("infra estimate: exit %d: %s", code, stderr)
	}
	return out
}

// TestVersion10LosesTheTagsItDoesNotDefine sends a project's estimate to a
// platform that states integration/v0.10. That version names tags/v0.7, which
// refuses the resource, its change, the change at a SKU and the project, so the
// batch leaves the four out and export counts the rows of each. Every other column and tag goes
// as the file states it, a Spot row's Dynamic with them.
func TestVersion10LosesTheTagsItDoesNotDefine(t *testing.T) {
	out := agentRows(t)
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", goldenPlan(t, "gce-typical"), "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z", "--project", "batch", "--out", out); code != 0 {
		t.Fatalf("infra estimate: exit %d: %s", code, stderr)
	}
	stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
	stub.states = speaksBefore12()
	code, stderr := exportBy(t, stub, pullRequestRun(stub), "--rows", out)
	if code != 0 || len(stub.exports) != 1 || !strings.HasPrefix(stderr, versionLine(contractV10)) {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
	if got := stub.exports[0].Header.Get("Costroid-Focus-Version"); got != "1.5" {
		t.Errorf("Costroid-Focus-Version: %q", got)
	}
	lost := map[string]int{}
	sent, wrote := sentTags(t, stub.bodies[0]), readRows(t, out)
	if len(sent) != len(wrote) {
		t.Fatalf("%d rows went, of %d", len(sent), len(wrote))
	}
	schema := recordingTags(t)
	for index, row := range wrote {
		tags, _ := row["Tags"].(map[string]any)
		for key, value := range tags {
			switch key {
			case focus.TagResource, focus.TagMonthlyChange, focus.TagSkuMonthlyChange, focus.TagProject:
				lost[key]++
				if _, went := sent[index][key]; went {
					t.Errorf("row %d went with %s", index+1, key)
				}
			case focus.TagRunIdentity, focus.TagAttributionGrade:
			default:
				if sent[index][key] != value {
					t.Errorf("row %d went with %s %q, and the file states %q", index+1, key, sent[index][key], value)
				}
			}
		}
		text, err := json.Marshal(sent[index])
		if err != nil {
			t.Fatal(err)
		}
		if err := breaks(t, schema, string(text)); err != nil {
			t.Errorf("row %d breaks tags/v0.7: %v", index+1, err)
		}
	}
	for _, key := range []string{focus.TagResource, focus.TagMonthlyChange, focus.TagSkuMonthlyChange, focus.TagProject} {
		line := fmt.Sprintf("costroid: the batch leaves %s out of %d rows: integration 0.10 does not define it\n", key, lost[key])
		if lost[key] == 0 || !strings.Contains(stderr, line) {
			t.Errorf("stderr lacks %q:\n%s", line, stderr)
		}
	}
	if strings.Contains(stderr, "Dynamic") || !strings.Contains(string(stub.bodies[0]), ","+focus.PricingDynamic+",") {
		t.Errorf("a Spot row did not go as Dynamic: %s", stderr)
	}
}

// TestVersion16BindsABatchToItsAttempt sends one attempt's rows, then another
// attempt's under the same batch id, to a platform of integration/v0.16. The
// second is refused, as by v0.7, and the line says the attempt it belongs to
// is the one that restates it.
func TestVersion16BindsABatchToItsAttempt(t *testing.T) {
	p := newAttemptPlatform(t)
	p.version = contractV16
	rows := []byte(readFile(t, exampleRows))
	if code, said := p.send(t, "1", "--rows", rowsOfAttempt(t, rows, 1), "--batch-id", "nightly"); code != 0 || !strings.Contains(said, versionLine(contractV16)) {
		t.Fatalf("exit %d: %s", code, said)
	}
	other := rows[:bytes.LastIndexByte(bytes.TrimSpace(rows), '\n')+1]
	code, said := p.send(t, "2", "--rows", rowsOfAttempt(t, other, 2), "--batch-id", "nightly")
	if code != exitRejected || !strings.Contains(said, "409 EXPORT_BATCH_RUN_BOUND. The batch holds token_verified rows, so it belongs to the run and the attempt that sent it") {
		t.Errorf("exit %d: %s", code, said)
	}
	if stored := p.stored(); stored != 11 {
		t.Errorf("the platform holds %d rows, want the first attempt's 11", stored)
	}
}

// TestExportSaysTheRowsAreHeldAsAnotherBatch reads the refusal version 0.8
// adds, of bytes the platform holds already under another batch id. Nothing
// was stored and the rows count once, so the line says which id to use and
// export exits 1.
func TestExportSaysTheRowsAreHeldAsAnotherBatch(t *testing.T) {
	stub := newPlatformStub(t, http.StatusConflict, `{"error":{"code":"EXPORT_BATCH_HELD_ELSEWHERE","message":"These rows are held already, as batch 903114-16873409921-1. Send them again under that batch id."}}`)
	code, stdout, stderr := stub.export(t, stub.githubEnv())
	want := "costroid: Costroid Platform refused batch 903114-16873409921-1: 409 EXPORT_BATCH_HELD_ELSEWHERE. The platform holds these rows already, as another batch, so they count once and sending them again needs that batch's id. Nothing was stored, and " + exampleRows + " is kept\n"
	if code != exitRejected || stdout != "" || stderr != want {
		t.Errorf("exit %d, stdout %q, stderr %q, want %q", code, stdout, stderr, want)
	}
}
