package comment

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
)

// resultV030SchemaPath is result/v0.30 of Costroid/costroid-schemas, copied.
var resultV030SchemaPath = filepath.Join("testdata", "result-v0.30.schema.json")

// resultV030SchemaSHA256 is the SHA-256 of result/v0.30/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.30/result.schema.json | sha256sum
const resultV030SchemaSHA256 = "66ff70567e6c8af0e70819740dbd7925346581c94ad2749aeee773bed0d07709"

// TestResultV030SchemaCopyMatchesItsDigest holds the copied result/v0.30 schema
// to the published file byte for byte, and the keys of a deployment and of a
// release without its values to the ones it states.
func TestResultV030SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV030SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV030SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.30 is %s", got, resultV030SchemaSHA256)
	}
	var document struct {
		ID string `json:"$id"`
		schemaKeys
		Defs map[string]schemaKeys `json:"$defs"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.30/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV030+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV030)
	}
	release := append(jsonKeys(reflect.TypeFor[focusfile.ValuesNotRead]()), jsonKeys(reflect.TypeFor[focusfile.WorkloadName]())...)
	release = slices.DeleteFunc(release, func(key string) bool { return key == "" || key == "WorkloadName" })
	slices.Sort(release)
	for name, c := range map[string]struct {
		code   []string
		schema schemaKeys
	}{
		"the object":                   {jsonKeys(reflect.TypeFor[Block]()), document.schemaKeys},
		"what the estimates leave":     {jsonKeys(reflect.TypeFor[BlockLeftOut]()), document.Defs["leftOut"]},
		"a deployment":                 {jsonKeys(reflect.TypeFor[focusfile.Deployment]()), document.Defs["deployment"]},
		"a release without its values": {release, document.Defs["valuesNotRead"]},
		"where its values come from":   {jsonKeys(reflect.TypeFor[focusfile.ValueSource]()), document.Defs["valueSource"]},
	} {
		// result/v0.31 added unchanged, and 0.32 no_price.
		c.code = slices.DeleteFunc(c.code, func(key string) bool { return key == "unchanged" || key == "no_price" })
		if fromSchema := c.schema.keys(); !slices.Equal(c.code, fromSchema) {
			t.Errorf("%s: the code writes %v, result/v0.30 states %v", name, c.code, fromSchema)
		}
	}
}

// waitingStates are a report whose estimate waits for its values, alone and
// beside the figure of another project, and one on clusters with releases that
// were rendered without some of theirs.
func waitingStates(t *testing.T) map[string]Input {
	t.Helper()
	parts := []focusfile.MissingPart{
		{Project: "edge", Resource: "azurerm_backup_protected_vm.main", Part: "protected instance", Key: "protected_gb", Currency: "USD", UnitPrice: "11.7", Unit: "Months"},
		{Project: "edge", Resource: "azurerm_backup_protected_vm.main", Part: "backup storage", Key: "backup_gb", Currency: "USD", UnitPrice: "0.0224", Unit: "GB-Months"},
	}
	waits := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonNothingPriced).WithoutCharge(1, 0).WithMissing(slices.Concat(parts, parts, parts))
	alone := noAgentStates(t)["no-agent-no-estimate"]
	alone.EstimateNote = &waits
	beside := noAgentStates(t)["no-agent"]
	another := focusfile.LeftOut(focusfile.DefaultSource, nil, 0).With(waits.WithMissing(parts).OfProject("edge"))
	beside.EstimateNote = &another

	object := func(kind, name string) focusfile.WorkloadName {
		return focusfile.WorkloadName{Kind: kind, Namespace: "shop", Name: name}
	}
	source := func(kind, name string) focusfile.ValueSource {
		return focusfile.ValueSource{Type: focusfile.SourceObject, Kind: kind, Namespace: "shop", Name: name}
	}
	pods := func(cpu int64) *focusfile.Pods {
		return &focusfile.Pods{Least: 2, Most: 2, Each: focusfile.Requests{CPU: cpu}}
	}
	asks := focusfile.RequestChange{Before: focusfile.Requests{CPU: 500}, After: focusfile.Requests{CPU: 1000}}
	clusters := focusfile.ForDeployments(focusfile.DefaultSource, []focusfile.Deployment{
		{Name: "production", Least: asks, Most: asks, Workloads: []focusfile.Workload{{WorkloadName: object("Deployment", "billing"), Runs: focusfile.RunsAlways, Before: pods(250), After: pods(500)}},
			ValuesNotRead: []focusfile.ValuesNotRead{
				{WorkloadName: object("HelmRelease", "billing"), From: []focusfile.ValueSource{source("Secret", "billing-values"), source("ConfigMap", "cluster-settings")}},
				{WorkloadName: object("HelmRelease", "queue"), From: []focusfile.ValueSource{source("Secret", "queue-values")}, More: 3},
			}, MoreNotRead: 2},
		{Name: "staging", MoreNotRead: 1},
		{Name: "helmfile", ValuesNotRead: []focusfile.ValuesNotRead{{WorkloadName: object("HelmfileRelease", "web"), From: []focusfile.ValueSource{
			{Type: focusfile.SourceEncryptedFile}, {Type: focusfile.SourceSecretStore, Name: "vault"}, {Type: focusfile.SourceVariable, Name: "SHOP_REGION"},
		}}}},
	})
	rendered := noAgentStates(t)["no-agent-no-estimate"]
	rendered.EstimateNote = &clusters

	variable := func(name string) focusfile.ValueSource {
		return focusfile.ValueSource{Type: focusfile.SourceVariable, Name: name}
	}
	numbers := focusfile.ForDeployments(focusfile.DefaultSource, []focusfile.Deployment{
		{Name: "production", Least: asks, Most: asks, Workloads: []focusfile.Workload{{WorkloadName: object("Deployment", "billing"), Runs: focusfile.RunsAlways, Before: pods(250), After: pods(500)}},
			SourcesNotRead: []focusfile.ValueSource{variable("PODS")}},
		{Name: "staging", SourcesNotRead: []focusfile.ValueSource{{Type: focusfile.SourceEncryptedFile}, {Type: focusfile.SourceSecretStore, Name: "vault"}}, MoreSources: 4},
		{Name: "review", MoreSources: 1},
	})
	turned := noAgentStates(t)["no-agent-no-estimate"]
	turned.EstimateNote = &numbers
	return map[string]Input{
		"estimate-waits": alone, "estimate-waits-withheld": withheld(alone), "another-estimate-waits": beside,
		"values-not-read": rendered, "sources-not-read": turned,
	}
}

// TestWhatAPersonCanStateHasItsField reads each sentence of the comment on what
// a person can state or look up beside the field that says it to a program.
func TestWhatAPersonCanStateHasItsField(t *testing.T) {
	states := goldenStates(t)
	for name, all := range map[string][][2]string{
		"estimate-waits": {
			{"Costroid can price these parts once the usage file states their values:\n\n- `azurerm_backup_protected_vm.main`, protected instance: `protected_gb`, at USD 11.70 per `Months`.\n- `azurerm_backup_protected_vm.main`, backup storage: `backup_gb`, at USD 0.0224 per `GB-Months`.\n",
				`"left_out":{"parts":[{"project":"edge","resource":"azurerm_backup_protected_vm.main","part":"protected instance","usage_key":"protected_gb","currency":"USD","unit_price":"11.7","unit":"Months"},`},
			{"1 more part is left out the same way, and the estimate's log names it.\n\n`costroid infra usage --plan plan.json` writes a usage file with a line for each value the plan does not hold.", `"parts_omitted":1}`},
			{"Infrastructure estimate: not available (each resource of the plan is free, waits for a quantity", `"estimates":[{"source":"infrastructure","reason":"nothing_priced"}]`},
		},
		"estimate-waits-withheld": {
			{"- `azurerm_backup_protected_vm.main`, backup storage: `backup_gb`.\n", `{"project":"edge","resource":"azurerm_backup_protected_vm.main","part":"backup storage","usage_key":"backup_gb"},`},
		},
		"another-estimate-waits": {
			{"Another infrastructure estimate: not available for `edge` (each resource of the plan is free, waits for a quantity", `"reason":"nothing_priced","projects":[{"project":"edge","reason":"nothing_priced"}]`},
			{"Left out until the usage file states their quantities:\n\n- `azurerm_backup_protected_vm.main`, protected instance: `protected_gb`, at USD 11.70 per `Months`.\n", `"left_out":{"parts":[{"project":"edge",`},
		},
		"kubernetes-gone": {
			{"Its command prints nothing after the change. If it only moved to another file, correct its line in DEPLOYMENTS and this figure goes away.", `{"name":"production","gone":true,"least":{"before":`},
		},
		"values-not-read": {
			{"HelmRelease `shop/billing` was rendered without the values of Secret `shop/billing-values` and ConfigMap `shop/cluster-settings`, which this check did not read. What they set, such as a number of pods, is not in this count.",
				`"values_not_read":[{"kind":"HelmRelease","namespace":"shop","name":"billing","values_from":[{"type":"object","kind":"Secret","namespace":"shop","name":"billing-values"},{"type":"object","kind":"ConfigMap","namespace":"shop","name":"cluster-settings"}]},`},
			{"the values of Secret `shop/queue-values` and 3 more, which", `"values_from":[{"type":"object","kind":"Secret","namespace":"shop","name":"queue-values"}],"values_from_omitted":3}]`},
			{"2 more releases were rendered without values that this check did not read. The log of the job that rendered them names each.", `"values_not_read_omitted":2}`},
			{"**`staging`**\n\n1 release was rendered without values that this check did not read. The log of the job that rendered it names them.", `{"name":"staging","values_not_read_omitted":1}`},
			{"HelmfileRelease `shop/web` was rendered without the values of an encrypted file, the secret store `vault` and the variable `SHOP_REGION`, which", `"values_from":[{"type":"encrypted_file"},{"type":"secret_store","name":"vault"},{"type":"variable","name":"SHOP_REGION"}]`},
		},
		"sources-not-read": {
			{"`production` was read without the value of the variable `PODS`, and nothing here shows what it changes. A number of pods can rest on it.\n", `"sources_not_read":[{"type":"variable","name":"PODS"}]}`},
			{"`staging` was read without the values of an encrypted file, the secret store `vault` and 4 more, and nothing here shows what they change. A number of pods can rest on them.\n",
				`{"name":"staging","sources_not_read":[{"type":"encrypted_file"},{"type":"secret_store","name":"vault"}],"sources_not_read_omitted":4}`},
			{"`review` was read without the value of 1 source, and nothing here shows what it changes. A number of pods can rest on it. The log of the job that rendered the manifests names it.\n", `{"name":"review","sources_not_read_omitted":1}`},
			{"Kubernetes, `staging`: the change does not move what the pods ask for, as far as this check could read.", ""},
		},
	} {
		input := states[name]
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		people, _, _ := strings.Cut(body, "<summary>Machine")
		object, err := input.block()
		if err != nil {
			t.Fatal(err)
		}
		for _, one := range all {
			if !strings.Contains(people, one[0]) {
				t.Errorf("%s: the comment does not say %q:\n%s", name, one[0], people)
			}
			if !strings.Contains(compact(t, object), one[1]) {
				t.Errorf("%s: the object does not say %s:\n%s", name, one[1], object)
			}
		}
	}
}

// TestAnotherReportKeepsThatADeploymentIsGone has a comment's run report on a
// commit whose clusters an earlier report read.
func TestAnotherReportKeepsThatADeploymentIsGone(t *testing.T) {
	states := goldenStates(t)
	body, err := Comment(withVerdict(t, goldenVerdict(t, underBudget, policy.Unverified, afterPeriod)).WithEarlier(saidBefore(t, states["kubernetes-gone"])))
	if err != nil {
		t.Fatal(err)
	}
	people, object, _ := strings.Cut(body, "<summary>Machine")
	if !strings.Contains(people, "Its command prints nothing after the change.") || !strings.Contains(object, `"gone": true`) {
		t.Errorf("the comment reads\n%s", body)
	}
}

// TestWhatWaitsIsWrittenAsV030 holds each object to the copied schema, reads it
// and writes it again byte for byte. An object that says it is older is refused,
// and so is a 0.30 object that holds nothing 0.30 adds. The parts beside a figure
// are of 0.29.
func TestWhatWaitsIsWrittenAsV030(t *testing.T) {
	states := waitingStates(t)
	states["kubernetes-gone"] = clusterStates(t)["kubernetes-gone"]
	schemas := map[string]string{schemaV029: resultV029SchemaPath, schemaV030: resultV030SchemaPath}
	for name, input := range states {
		version := schemaV030
		if name == "another-estimate-waits" {
			version = schemaV029
		}
		for copied, object := range copies(t, input) {
			if err := resultSchemaErrors(compileSchemaFile(t, schemas[version]), object); err != nil {
				t.Errorf("%s, %s breaks %s: %v\n%s", name, copied, version, err, object)
			}
		}
		object, err := Result(input)
		if err != nil {
			t.Fatal(err)
		}
		block, err := ParseResult(fenced(object))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if again, err := block.encode(); err != nil || again != object {
			t.Errorf("%s: written again as\n%s\nwant\n%s (%v)", name, again, object, err)
		}
		if version == schemaV030 {
			older := strings.Replace(object, `"`+schemaV030+`"`, `"`+schemaV029+`"`, 1)
			if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.30 defines") {
				t.Errorf("%s, stated as 0.29: %v", name, err)
			}
			continue
		}
		newer := strings.Replace(object, `"`+schemaV029+`"`, `"`+schemaV030+`"`, 1)
		if _, err := ParseResult(fenced(newer)); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.30 defines") {
			t.Errorf("%s, stated as 0.30: %v", name, err)
		}
	}
}

// TestAZeroFigureIsNotSaidToLeaveOutAnotherProject reads the line on an estimate
// of zero beside one that waits for its values: those are not the figure's.
func TestAZeroFigureIsNotSaidToLeaveOutAnotherProject(t *testing.T) {
	input := waitingStates(t)["another-estimate-waits"]
	input.Ledger.Infrastructure.Figures = slices.Clone(input.Ledger.Infrastructure.Figures[:1])
	input.Ledger.Infrastructure.Figures[0].Cost = input.Ledger.Infrastructure.Figures[0].Stated.OneSided
	if input.Ledger.Infrastructure.Figures[0].Cost.Sign() != 0 {
		t.Fatal("the figure is not zero")
	}
	if use := input.unstatedUse(); use.resources != 0 {
		t.Errorf("the figure leaves out the use of %d resources", use.resources)
	}
	note := *input.EstimateNote
	note.Missing = append(slices.Clone(note.Missing), focusfile.MissingPart{Project: "shop", Resource: "aws_lambda_function.a"})
	input.EstimateNote = &note
	if use := input.unstatedUse(); use.resources != 1 {
		t.Errorf("the figure leaves out the use of %d resources, and one is its own", use.resources)
	}
}
