package comment

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
)

// resultV029SchemaPath is result/v0.29 of Costroid/costroid-schemas, copied.
var resultV029SchemaPath = filepath.Join("testdata", "result-v0.29.schema.json")

// resultV029SchemaSHA256 is the SHA-256 of result/v0.29/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.29/result.schema.json | sha256sum
const resultV029SchemaSHA256 = "ecb87f5cd99ca67f3d78dbfd04bb7c6bfd54ff010beefc969f9e6a642bb9f91b"

// schemaKeys are the keys an object of a schema states.
type schemaKeys struct {
	Properties map[string]json.RawMessage `json:"properties"`
}

func (s schemaKeys) keys() []string { return slices.Sorted(maps.Keys(s.Properties)) }

// under is what the schema states of one of the keys.
func (s schemaKeys) under(t *testing.T, key string) schemaKeys {
	t.Helper()
	var of schemaKeys
	if err := json.Unmarshal(s.Properties[key], &of); err != nil {
		t.Fatalf("%s: %v", key, err)
	}
	return of
}

// TestResultV029SchemaCopyMatchesItsDigest holds the copied result/v0.29
// schema to the published file byte for byte, and the keys of the object and of
// each part that says what is left out to the ones it states.
func TestResultV029SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV029SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV029SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.29 is %s", got, resultV029SchemaSHA256)
	}
	var document struct {
		ID string `json:"$id"`
		schemaKeys
		Defs map[string]schemaKeys `json:"$defs"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.29/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV029+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV029)
	}
	estimate := schemaKeys{maps.Clone(document.Defs["estimateFigure"].Properties)}
	maps.Copy(estimate.Properties, document.Defs["estimateNotAvailable"].Properties)
	var custom struct {
		Items schemaKeys `json:"items"`
	}
	if err := json.Unmarshal(document.Defs["deployment"].Properties["custom_resources"], &custom); err != nil {
		t.Fatal(err)
	}
	for name, of := range map[string]struct {
		code   reflect.Type
		schema schemaKeys
	}{
		"the object":                 {reflect.TypeFor[Block](), document.schemaKeys},
		"a figure":                   {reflect.TypeFor[BlockFigure](), document.Defs["figure"]},
		"a figure's searches":        {reflect.TypeFor[BlockSearchesLeft](), document.Defs["figure"].under(t, "web_searches_left_out")},
		"an estimate":                {reflect.TypeFor[BlockEstimate](), estimate},
		"what an estimate leaves":    {reflect.TypeFor[BlockEstimateLeftOut](), estimate.under(t, "left_out")},
		"what the estimates leave":   {reflect.TypeFor[BlockLeftOut](), document.Defs["leftOut"]},
		"a part":                     {reflect.TypeFor[focusfile.MissingPart](), document.Defs["partLeftOut"]},
		"an unpriced change":         {reflect.TypeFor[focusfile.UnpricedPart](), document.Defs["unpricedChange"]},
		"a deployment":               {reflect.TypeFor[focusfile.Deployment](), document.Defs["deployment"]},
		"what a deployment leaves":   {reflect.TypeFor[focusfile.NotPriced](), document.Defs["deployment"].under(t, "not_priced")},
		"what a receipt leaves":      {reflect.TypeFor[BlockReceiptLeftOut](), document.Defs["receiptRead"].under(t, "left_out")},
		"a resource of another kind": {reflect.TypeFor[focusfile.CustomResource](), custom.Items},
	} {
		fromCode := jsonKeys(of.code)
		if name == "a resource of another kind" {
			fromCode = append(jsonKeys(reflect.TypeFor[focusfile.WorkloadName]()), "note")
			slices.Sort(fromCode)
		}
		// result/v0.30 added the releases without their values, and gone, and
		// 0.31 unchanged, 0.32 no_price, and 0.33 month.
		fromCode = slices.DeleteFunc(fromCode, func(key string) bool {
			return strings.HasPrefix(key, "values_not_read") || strings.HasPrefix(key, "sources_not_read") || key == "gone" || key == "unchanged" || key == "no_price" || key == "month"
		})
		if fromSchema := of.schema.keys(); !slices.Equal(fromCode, fromSchema) {
			t.Errorf("%s: the code writes %v, result/v0.29 states %v", name, fromCode, fromSchema)
		}
	}
}

// whole is the report with nothing left out, as a test of an earlier version
// needs it: that version has no field for it.
func whole(input Input) Input {
	input.Ledger.Figures = slices.Clone(input.Ledger.Figures)
	for n := range input.Ledger.Figures {
		input.Ledger.Figures[n].SearchesLeft = Searches{}
	}
	infrastructure := &input.Ledger.Infrastructure
	infrastructure.Figures = slices.Clone(infrastructure.Figures)
	for n := range infrastructure.Figures {
		stated := &infrastructure.Figures[n].Stated
		stated.Unmatched, stated.LeftOut, stated.OneSided = 0, 0, decimal.Decimal{}
	}
	input.earlier.Estimates, input.earlier.LeftOut = slices.Clone(input.earlier.Estimates), nil
	for n := range input.earlier.Estimates {
		input.earlier.Estimates[n].LeftOut = nil
	}
	if input.EstimateNote != nil {
		note := *input.EstimateNote
		note.Missing, note.More, note.ByUse, note.UnpricedChanges, note.UnpricedChangesMore = nil, 0, 0, nil, 0
		note.NoPrice, note.NoPriceMore, note.HadPrice, note.NoPriceWhole = nil, 0, 0, 0
		note.Unchanged = nil
		if note.Kubernetes != nil {
			clusters := *note.Kubernetes
			clusters.Deployments = slices.Clone(clusters.Deployments)
			for n := range clusters.Deployments {
				d := &clusters.Deployments[n]
				if d.NotPriced = (focusfile.NotPriced{}); d.Priced == "" && !d.Unread {
					d.Priced = focusfile.NotAsked
				}
				d.Custom = slices.Clone(d.Custom)
				for c := range d.Custom {
					d.Custom[c].Note = ""
				}
			}
			note.Kubernetes = &clusters
		}
		input.EstimateNote = &note
	}
	if input.Receipt != nil {
		receipt := *input.Receipt
		receipt.LeftOut, receipt.Held, receipt.Behind, receipt.Unlisted, receipt.Others = ReceiptLeftOut{}, 0, 0, false, 0
		input.Receipt = &receipt
	}
	return input
}

// leftOutStates are a report whose estimate leaves out what one can, the report
// of a comment's run on the same commit, and one on clusters whose volumes have
// no price for each of the reasons and of which an operator refuses a change.
func leftOutStates(t *testing.T) map[string]Input {
	t.Helper()
	const adds = "monthly change 45.85"
	lines := strings.Replace(hcpEstimateLines(t, "USD"), adds, adds+"; change priced on one side 5.85; changed parts with no price 7; components left out 4", 1)
	planned := noAgentInput(t, lines, "version: 1\npolicy:\n  infrastructure_increase:\n    amount: \"200\"\n    currency: USD\n", insidePeriod)
	note := focusfile.LeftOut(estimateSource, []focusfile.MissingPart{
		{Project: "edge", Resource: "aws_lb.web", Part: "capacity units", Key: "lcu_hours", Currency: "USD", UnitPrice: "0.0095", Unit: "LCU-Hrs"},
		{Project: "shop", Resource: `aws_nat_gateway.out["eu"]`, Part: "data processed", Key: "monthly_data_processed_gb", Currency: "USD", UnitPrice: "0.052", Unit: "GB"},
	}, 3).WithUnpriced([]focusfile.UnpricedPart{
		{Project: "shop", Resource: "aws_mq_broker.queue"}, {Project: "shop", Resource: "aws_db_instance.orders", Part: "storage"},
		{Project: "shop", Resource: "aws_a.a"}, {Project: "shop", Resource: "aws_a.b"}, {Project: "shop", Resource: "aws_a.c"}, {Project: "shop", Resource: "aws_a.d"}, {Project: "shop", Resource: "aws_a.e"},
	})
	planned.EstimateNote = &note

	claims := func(name, priced string, left focusfile.NotPriced) focusfile.Deployment {
		return focusfile.Deployment{Name: name, Priced: priced, NotPriced: left, Volumes: focusfile.CountChange{After: 20 << 30}}
	}
	refused := claims("production", focusfile.PricedApart, focusfile.NotPriced{Of: focusfile.NotPricedAll, NoDefaultClass: true})
	refused.Custom = []focusfile.CustomResource{
		{WorkloadName: focusfile.WorkloadName{Kind: "Database", Name: "orders"}},
		{WorkloadName: focusfile.WorkloadName{Kind: "RabbitmqCluster", Namespace: "shop", Name: "queue"}, Note: focusfile.NoteOperatorRefuses},
		{WorkloadName: focusfile.WorkloadName{Kind: "HelmRelease", Namespace: "shop", Name: "billing"}},
	}
	clusters := focusfile.ForDeployments(focusfile.DefaultSource, []focusfile.Deployment{refused,
		claims("staging", focusfile.PricedApart, focusfile.NotPriced{Of: focusfile.NotPricedPart}), claims("preview", "", focusfile.NotPriced{})})
	rendered := noAgentStates(t)["no-agent-no-estimate"]
	rendered.EstimateNote = &clusters
	// The estimate of the first two holds something else of them.
	rendered.Ledger.Infrastructure = planned.Ledger.Infrastructure

	run := withVerdict(t, goldenVerdict(t, underBudget, policy.Unverified, afterPeriod))
	return map[string]Input{
		"left-out": planned, "left-out-withheld": withheld(planned), "left-out-of-clusters": rendered,
		"keeps-what-is-left-out": run.WithEarlier(saidBefore(t, planned)), "keeps-what-is-left-out-withheld": withheld(run.WithEarlier(saidBefore(t, planned))),
	}
}

// TestWhatTheCommentLeavesOutHasItsField reads each sentence of the comment on
// something left out beside the field of the object that says it to a program.
// Every number is the one that leftOutStates states.
func TestWhatTheCommentLeavesOutHasItsField(t *testing.T) {
	states := goldenStates(t)
	unlisted := partReceipt()
	unlisted.Unlisted, unlisted.Held, unlisted.LeftOut.Sessions, unlisted.LeftOut.RequestsWithoutTime, unlisted.LeftOut.RequestsUnnamed = true, 3, 4, 5, 6
	states["a receipt of another commit"] = withReceipt(states["neutral-shown"], unlisted)
	type said struct{ sentence, field string }
	for name, all := range map[string][]said{
		"left-out": {
			{"1 of 9 resources is unmatched, and no figure here holds its cost.", `"resources":1,"resources_read":9,`},
			{"4 cost components of priced resources are left out, and no figure here holds their cost.", `"parts":4,`},
			{"The rest of the difference, USD 5.85 a month, is of parts with a price on one side of the change only", `"one_sided_change":"5.85"}`},
			{"3 resources have no fixed monthly charge, and no figure here holds what their use adds.", `"left_out":{"resources_by_use":3,`},
			{"In `edge`, `aws_lb.web`, capacity units: `lcu_hours`, at USD 0.0095 per `LCU-Hrs`.", `"parts":[{"project":"edge","resource":"aws_lb.web","part":"capacity units","usage_key":"lcu_hours","currency":"USD","unit_price":"0.0095","unit":"LCU-Hrs"},`},
			{"The change adds or changes 7 parts that have no price, so the increase leaves them out: in `shop`, `aws_mq_broker.queue`; in `shop`, `aws_db_instance.orders`, storage; ", `"unpriced_changes":[{"project":"shop","resource":"aws_mq_broker.queue"},{"project":"shop","resource":"aws_db_instance.orders","part":"storage"},`},
			{" and 2 more.", `"unpriced_changes_omitted":2}`},
		},
		"left-out-withheld": {
			{"1 of 9 resources is unmatched, and no figure here holds its cost.", `"left_out":{"resources":1,"resources_read":9,"parts":4}`},
			{"In `edge`, `aws_lb.web`, capacity units: `lcu_hours`.", `{"project":"edge","resource":"aws_lb.web","part":"capacity units","usage_key":"lcu_hours"},`},
		},
		"left-out-of-clusters": {
			{"The estimate leaves them out, because the volume claims name no storage class. State the disk of the cluster's default class as `default` under `storage_classes` in `costroid.yml`.", `"not_priced":{"of":"all","no_default_class":true,"config_key":"storage_classes.default"}`},
			{"The estimate leaves out volumes that the change moves, and the job log says why.", `"not_priced":{"of":"part"}`},
			{"For their price, state the cluster's region under `kubernetes` in `costroid.yml`.", `"not_priced":{"of":"all","config_key":"region"}`},
			{"The operator of RabbitmqCluster `shop/queue` refuses to run fewer pods, so they stay as they are and are not in this count.", `{"kind":"RabbitmqCluster","namespace":"shop","name":"queue","note":"operator_refuses"}`},
			{"The change also moves Database `orders`. An operator makes the pods of such a resource, so what they ask for is not in this count.", `"custom_resources":[{"kind":"Database","name":"orders"},`},
			{"The change also moves a part of HelmRelease `shop/billing` that this check did not read, so what it asks for is not in this count.", `{"kind":"HelmRelease","namespace":"shop","name":"billing"}`},
		},
		"web-searches-left-out": {{"3 web searches are left out of ", `"web_searches_left_out":{"count":"3","list_cost":"0.03"}`}},
		"web-searches-unpriced": {{"1 web search is left out of ", `"web_searches_left_out":{"count":"1","unpriced":"1"}`}},
		"receipt-part": {
			{"It leaves out 2 sessions it could not read, 14 requests with no branch recorded and 1 web search.", `"left_out":{"sessions_unread":2,"requests_without_branch":14,"web_searches":1,`},
			{"It was written 2 commits before this head. 1 other account has commits on this pull request, and no session of theirs is in it.", `"commits_since":2,"other_accounts":1}`},
		},
		"a receipt of another commit": {
			{"It leaves out 4 sessions past what one comment holds, 2 sessions it could not read, 14 requests with no branch recorded, 5 requests with no time recorded, 6 requests of sessions it could not name and 1 web search. It was written for a commit this pull request does not list.",
				`"left_out":{"sessions":4,"sessions_unread":2,"sessions_in_the_run":3,"requests_without_branch":14,"requests_without_time":5,"requests_unnamed":6,"web_searches":1,"commit_not_listed":true,"other_accounts":1}`},
			{"3 sessions the run's own rows also hold are left out of it.", `"sessions_in_the_run":3,`},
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
			if !strings.Contains(people, one.sentence) {
				t.Errorf("%s: the comment does not say %q:\n%s", name, one.sentence, people)
			}
			if !strings.Contains(compact(t, object), one.field) {
				t.Errorf("%s: the object does not say %s:\n%s", name, one.field, object)
			}
		}
	}
	// The number of a receipt's web searches times their public price is an amount.
	receipt := withheld(states["receipt-part"])
	body, err := Comment(receipt)
	if want := "It leaves out 2 sessions it could not read, 14 requests with no branch recorded and web searches."; err != nil || !strings.Contains(body, want) {
		t.Errorf("a receipt with no amounts does not say %q (%v):\n%s", want, err, body)
	}
	shown, err := states["receipt-part"].block()
	if err != nil {
		t.Fatal(err)
	}
	const counts = `"left_out":{"sessions_unread":2,"requests_without_branch":14,"commits_since":2,"other_accounts":1}`
	if object, err := receipt.block(); err != nil || !strings.Contains(compact(t, object), counts) || !strings.Contains(shown, `"web_searches": 1`) {
		t.Errorf("a receipt with no amounts reads (%v)\n%s", err, object)
	}
	alone := BlockReceiptLeftOut{WebSearches: 4}
	if left := alone.withoutAmounts(); left != nil {
		t.Errorf("web searches alone leave %+v", left)
	}
	searched := earlierSearchedInput(t)
	if object, err := withheld(searched).block(); err != nil || !strings.Contains(compact(t, object), `"web_searches_left_out":{}`) {
		t.Errorf("a copy that withholds amounts reads (%v)\n%s", err, object)
	}
}

func compact(t *testing.T, object string) string {
	t.Helper()
	var value strings.Builder
	decoder := json.NewDecoder(strings.NewReader(object))
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		t.Fatal(err)
	}
	inText := false
	for n := 0; n < len(raw); n++ {
		switch c := raw[n]; {
		case c == '\\':
			value.WriteByte(c)
			n++
			value.WriteByte(raw[n])
			continue
		case c == '"':
			inText = !inText
		case !inText && (c == ' ' || c == '\n'):
			continue
		}
		value.WriteByte(raw[n])
	}
	return value.String()
}

// TestWhatIsLeftOutIsWrittenAsV029 holds each object to the copied schema, reads
// it and writes it again byte for byte. An object that says it is older is
// refused, and so is a 0.29 object that leaves nothing out.
func TestWhatIsLeftOutIsWrittenAsV029(t *testing.T) {
	schema := compileSchemaFile(t, resultV029SchemaPath)
	states := leftOutStates(t)
	golden := goldenStates(t)
	for _, name := range []string{"web-searches-left-out", "web-searches-unpriced", "receipt-part"} {
		states[name] = golden[name]
	}
	for name, input := range states {
		for copied, object := range copies(t, input) {
			if err := resultSchemaErrors(schema, object); err != nil {
				t.Errorf("%s, %s breaks result/v0.29: %v\n%s", name, copied, err, object)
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
		older := strings.Replace(object, `"`+schemaV029+`"`, `"`+schemaV028+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.29 defines") {
			t.Errorf("%s, stated as 0.28: %v", name, err)
		}
	}
	object, err := Result(whole(missingProjectStates(t)["estimate-of-some-projects"]))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(strings.Replace(object, `"`+schemaV028+`"`, `"`+schemaV029+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.29 defines") {
		t.Errorf("an object that leaves nothing out, stated as 0.29: %v", err)
	}
}

// TestALaterReportKeepsWhatAnEstimateLeavesOut reads what a comment's run keeps
// of the commit's estimate, and what a third run then reads.
func TestALaterReportKeepsWhatAnEstimateLeavesOut(t *testing.T) {
	states := leftOutStates(t)
	of := func(input Input) Block {
		object, err := Result(input)
		if err != nil {
			t.Fatal(err)
		}
		block, err := ParseResult(fenced(object))
		if err != nil {
			t.Fatal(err)
		}
		return block
	}
	first, second := of(states["left-out"]), of(states["keeps-what-is-left-out"])
	if first.LeftOut == nil || !reflect.DeepEqual(second.LeftOut, first.LeftOut) || !reflect.DeepEqual(second.Estimates, first.Estimates) {
		t.Errorf("a second report says %+v of %+v, and the first said %+v of %+v", second.LeftOut, second.Estimates, first.LeftOut, first.Estimates)
	}
	third := saidBefore(t, states["keeps-what-is-left-out"])
	if !reflect.DeepEqual(third.LeftOut, first.LeftOut) || third.Estimated != earlierCheck {
		t.Errorf("a third run reads %+v", third.LeftOut)
	}
}

// TestALaterReportSaysWhatAnEarlierOneCouldSay repeats what an earlier report
// says of volumes. An object of result/v0.29 says whether its estimate leaves
// them out. An older one cannot, so nothing is said of their price.
func TestALaterReportSaysWhatAnEarlierOneCouldSay(t *testing.T) {
	const asks = "The change also asks for 20 GiB more of volumes."
	for name, c := range map[string]struct {
		schema string
		left   focusfile.NotPriced
		says   string
	}{
		"a price for each":        {schemaV029, focusfile.NotPriced{}, asks + " The estimate prices them.\n"},
		"a part with no price":    {schemaV029, focusfile.NotPriced{Of: focusfile.NotPricedPart}, asks + " The estimate leaves out volumes that the change moves, and the job log says why.\n"},
		"no word on what is left": {schemaV028, focusfile.NotPriced{}, asks + "\n"},
		"none at all":             {schemaV027, focusfile.NotPriced{}, asks + "\n"},
	} {
		block := Block{Schema: c.schema, Kubernetes: &focusfile.Kubernetes{Deployments: []focusfile.Deployment{
			{Name: "production", Priced: focusfile.PricedApart, Volumes: focusfile.CountChange{After: 20 << 30}, NotPriced: c.left},
		}}}
		var earlier Earlier
		earlier.Clusters, earlier.Asked = block.Asked(earlierCheck)
		earlier.Estimated, earlier.Estimates = earlierCheck, saidBefore(t, leftOutStates(t)["left-out"]).Estimates
		later := withVerdict(t, goldenVerdict(t, underBudget, policy.Unverified, afterPeriod)).WithEarlier(earlier)
		body, err := Comment(later)
		if err != nil {
			t.Fatal(err)
		}
		if text, _, _ := strings.Cut(body, "<summary>Machine"); !strings.Contains(text, c.says) {
			t.Errorf("%s: no %q in\n%s", name, c.says, text)
		}
		if strings.Contains(body, focusfile.NotPricedUntold) || block.Kubernetes.Deployments[0].NotPriced != c.left {
			t.Errorf("%s: the object holds a word of no version, or the earlier one is written to", name)
		}
	}
}

// TestWhatIsLeftOutOutOfFormIsNotTaken changes one word of an earlier object, as
// TestAnEstimateOutOfFormIsNotTaken does.
func TestWhatIsLeftOutOutOfFormIsNotTaken(t *testing.T) {
	object, err := Result(leftOutStates(t)["left-out"])
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{`"resources_read": 9`, `"resources_read": 0`}, {`"resources": 1`, `"resources": 10`}, {`"resources": 1`, `"resources": -1`}, {`"parts": 4`, `"parts": -4`},
		{`"one_sided_change": "5.85"`, `"one_sided_change": "[1](https://example.com)"`}, {`"one_sided_change": "5.85"`, `"one_sided_change": "0"`},
		{`"resources_by_use": 3`, `"resources_by_use": -3`}, {`"resource": "aws_lb.web"`, "\"resource\": \"`aws_lb`\""}, {`"part": "capacity units"`, `"part": "<b>"`},
		{`"usage_key": "lcu_hours"`, `"usage_key": "<b>"`}, {`"unit_price": "0.0095"`, `"unit_price": "a lot"`}, {`"unit": "LCU-Hrs"`, `"unit": "<b>"`}, {`"unit": "LCU-Hrs"`, `"unit": ""`},
		{`"resource": "aws_mq_broker.queue"`, `"resource": ""`}, {`"part": "storage"`, `"part": "<b>"`}, {`"unpriced_changes_omitted": 2`, `"unpriced_changes_omitted": -2`},
	} {
		changed := strings.Replace(object, change[0], change[1], 1)
		var block Block
		if err := json.Unmarshal([]byte(changed), &block); err != nil || changed == object {
			t.Fatalf("%s is not there: %v", change[0], err)
		}
		if _, taken := block.Estimated(earlierCheck); taken {
			t.Errorf("an object that holds %s is taken", change[1])
		}
	}
	for name, left := range map[string]BlockLeftOut{"nothing": {}, "parts that no one names": {ByUse: 2, PartsOmitted: 1}} {
		if left.check() == nil {
			t.Errorf("an object that leaves %s out is taken", name)
		}
	}
	if (&BlockEstimateLeftOut{}).wellFormed() {
		t.Error("an estimate that leaves nothing out in so many words is taken")
	}
}
