package comment

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
)

// resultV027SchemaPath is result/v0.27 of Costroid/costroid-schemas, copied.
var resultV027SchemaPath = filepath.Join("testdata", "result-v0.27.schema.json")

// resultV027SchemaSHA256 is the SHA-256 of result/v0.27/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.27/result.schema.json | sha256sum
const resultV027SchemaSHA256 = "ac7612ecf5bc49201718ac5aa38d5a163b3b107c499d663de4d76cfcc6060afd"

// TestResultV027SchemaCopyMatchesItsDigest holds the copied result/v0.27
// schema to the published file byte for byte, and the keys of the object to the
// ones it states.
func TestResultV027SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV027SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV027SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.27 is %s", got, resultV027SchemaSHA256)
	}
	var document struct {
		ID         string                     `json:"$id"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.27/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV027+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV027)
	}
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), keysBeforeV029(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
}

// useAndClusterStates are a plan that moves the price of use, and the report of a
// comment's run on a commit whose own report has that and a change to manifests.
func useAndClusterStates(t *testing.T) map[string]Input {
	t.Helper()
	planned := noAgentStates(t)["no-agent"]
	note := focusfile.LeftOut(estimateSource, nil, 9).WithUse([]focusfile.UseMove{
		{Type: "aws_lambda_function", Count: 8, Key: "average_duration_ms", Price: focusfile.UsePriceMoves, Percent: "100", Least: "33.33"},
		{Resource: `aws_dynamodb_table.orders["eu"]`, Type: "aws_dynamodb_table", Count: 1, Key: "read_request_units", Price: focusfile.UsePriceStarts},
	}, 9)
	planned.EstimateNote = &note
	pushed := planned
	both := note.With(*clusterStates(t)["kubernetes-on-a-node"].EstimateNote)
	pushed.EstimateNote = &both
	run := withVerdict(t, goldenVerdict(t, underBudget, policy.Unverified, afterPeriod))
	states := map[string]Input{"price-of-use": planned, "keeps-use-and-clusters": run.WithEarlier(saidBefore(t, pushed))}
	states["keeps-use-and-clusters-withheld"] = withheld(states["keeps-use-and-clusters"])

	// Of two clusters, the estimate of one is there.
	priced, not := chart(t, "production", "before.yaml", "after.yaml"), chart(t, "staging", "before.yaml", "after.yaml")
	priced.Priced, not.Priced = focusfile.PricedApart, focusfile.PricedPods
	several := focusfile.ForDeployments(focusfile.DefaultSource, []focusfile.Deployment{priced, not})
	several.Projects = []focusfile.MissingProject{{Project: "staging", Reason: focusfile.ReasonPriceKeyNotSet}}
	pushed.EstimateNote = &several
	states["keeps-a-cluster-with-no-price"] = run.WithEarlier(saidBefore(t, pushed))
	return states
}

// TestUseAndClustersAreWrittenAsV027 holds each object to the copied schema,
// reads it and writes it again byte for byte. An object that says it is older is
// refused, and so is a 0.27 object that holds nothing new in it.
func TestUseAndClustersAreWrittenAsV027(t *testing.T) {
	schema := compileSchemaFile(t, resultV027SchemaPath)
	states := useAndClusterStates(t)
	maps.Copy(states, clusterStates(t))
	// result/v0.30 added the field of that one.
	delete(states, "kubernetes-gone")
	for name, input := range states {
		input = whole(input)
		for copied, object := range copies(t, input) {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatal(err)
			}
			if name == "price-of-use" && copied == "withheld comment copy" {
				if block.PriceOfUse != nil || block.Schema == schemaV027 {
					t.Errorf("a copy that withholds amounts says what use costs:\n%s", object)
				}
				continue
			}
			if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV027 {
				t.Errorf("%s, %s: written as %s, which breaks result/v0.27: %v\n%s", name, copied, block.Schema, err, object)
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
		older := strings.Replace(object, `"`+schemaV027+`"`, `"`+schemaV026+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.27 defines") {
			t.Errorf("%s, stated as 0.26: %v", name, err)
		}
	}
	object, err := Result(lastEstimateStates(t)["fails-on-an-earlier-commit"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(strings.Replace(object, `"`+schemaV026+`"`, `"`+schemaV027+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.27 defines") {
		t.Errorf("an object with neither, stated as 0.27: %v", err)
	}
}

// TestASecondReportKeepsUseAndClusters reads what a comment's run says on a
// commit that a push reported, and what a third run then reads: the check run
// that said it first.
func TestASecondReportKeepsUseAndClusters(t *testing.T) {
	states := useAndClusterStates(t)
	const (
		use      = "That report says of the change that the use of 9 resources costs up to 100% more."
		clusters = "Kubernetes: the change asks the cluster for 4.5 vCPU and 9.75 GiB more"
		room     = ", room worth USD 90.68 to USD 167.40 a month."
		from     = "That is what [an earlier report](https://github.com/example/widgets/runs/88001) on the same commit says of Kubernetes."
	)
	for name, says := range map[string][]string{
		"keeps-use-and-clusters":          {clusters + room, from, "| Deployment `shop` |"},
		"keeps-a-cluster-with-no-price":   {"200 GiB more of volumes. The estimate prices them.", "200 GiB more of volumes. There is no price for them this time.", "what they ask for. There is no price for them this time."},
		"keeps-use-and-clusters-withheld": {clusters, from, "| Deployment `shop` |", "The worth of the room is withheld with the amounts."},
	} {
		body, err := Comment(states[name])
		if err != nil {
			t.Fatal(err)
		}
		people, _, _ := strings.Cut(body, "<summary>Machine")
		for _, want := range says {
			if !strings.Contains(people, want) {
				t.Errorf("%s: the comment does not say %q:\n%s", name, want, people)
			}
		}
		if strings.HasSuffix(name, "-withheld") && (strings.Contains(people, "room worth") || strings.Contains(people, "costs up to")) {
			t.Errorf("%s: the comment states what it withholds:\n%s", name, people)
		}
	}
	third := saidBefore(t, states["keeps-use-and-clusters"])
	if third.Asked != earlierCheck || third.Estimated != earlierCheck || third.Use == nil || third.Clusters == nil {
		t.Errorf("a third run reads %+v", third)
	}

	// A run that rendered the manifests itself says what it read.
	own := clusterStates(t)["kubernetes-room-apart"].WithEarlier(Earlier{Asked: third.Asked, Clusters: third.Clusters})
	if own.earlier.Asked != 0 || VerdictSentence(own) != VerdictSentence(clusterStates(t)["kubernetes-room-apart"]) {
		t.Errorf("a run with manifests of its own says %q", VerdictSentence(own))
	}
	// What is kept of the clusters does not stand in the way of a failure on an
	// earlier commit.
	run := withVerdict(t, goldenVerdict(t, bothLimits, policy.Unverified, afterPeriod)).WithEarlier(Earlier{Asked: third.Asked, Clusters: third.Clusters})
	if got := run.WithLastEstimate(overBefore(t), true); got.Conclusion() != policy.Failure || got.earlier.FailedCommit == "" || got.earlier.Asked == 0 {
		t.Errorf("beside the clusters, a limit that failed before concludes %s", got.Conclusion())
	}
}

// TestUseAndClustersOutOfFormAreNotTaken changes one word of an earlier object,
// as TestAnEstimateOutOfFormIsNotTaken does.
func TestUseAndClustersOutOfFormAreNotTaken(t *testing.T) {
	object, err := Result(useAndClusterStates(t)["keeps-use-and-clusters"])
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{`"percent": "100"`, `"percent": "[1](https://example.com)"`}, {`"usage_key": "average_duration_ms"`, `"usage_key": "<b>"`},
		{`"name": "shop"`, `"name": "[x](https://example.com)"`}, {`"cost": "148.80"`, `"cost": "a lot"`}, {`"runs": "always"`, `"runs": "never"`},
	} {
		changed := strings.Replace(object, change[0], change[1], 1)
		var block Block
		if err := json.Unmarshal([]byte(changed), &block); err != nil || changed == object {
			t.Fatalf("%s is not there: %v", change[0], err)
		}
		_, taken := block.Estimated(earlierCheck)
		clusters, _ := block.Asked(earlierCheck)
		if taken && clusters != nil {
			t.Errorf("an object that holds %s is taken", change[1])
		}
	}
}
