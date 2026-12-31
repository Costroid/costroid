package comment

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/docstest"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
)

// The FOCUS cost files the tests ingest, as a customer's estimator step would
// write them. Every name and figure is synthetic.
const (
	focusHeader     = "BillingCurrency,ChargePeriodStart,ChargePeriodEnd,ListCost,ResourceName,ServiceName,SubAccountId\n"
	twoCurrencies   = focusHeader + "EUR,2026-12-01T00:00:00Z,2027-01-01T00:00:00Z,25.488,aws_instance.web,Amazon EC2,example-account-a\n" + "USD,2026-12-01T00:00:00Z,2027-01-01T00:00:00Z,1000,google_compute_instance.batch,Compute Engine,example-project-b\n"
	twoSubAccounts  = focusHeader + "EUR,2026-12-01T00:00:00Z,2027-01-01T00:00:00Z,25.488,aws_instance.web,Amazon EC2,example-account-a\n" + "EUR,2026-12-01T00:00:00Z,2027-01-01T00:00:00Z,9.52,aws_ebs_volume.data,Amazon EBS,example-account-b\n"
	twoPeriods      = focusHeader + "EUR,2026-12-01T00:00:00Z,2027-01-01T00:00:00Z,25.488,aws_instance.web,Amazon EC2,example-account-a\n" + "EUR,2027-01-01T00:00:00Z,2027-02-01T00:00:00Z,25.488,aws_instance.web,Amazon EC2,example-account-a\n"
	estimateSource  = "infrastructure"
	estimatedLineEU = "Infrastructure, estimated: EUR 25.49 for 2026-12, from `infrastructure`."
)

// estimateLines are the rows costroid ingest-run writes for a FOCUS cost file.
func estimateLines(t testing.TB, file string) string {
	t.Helper()
	read, err := focusfile.Read(strings.NewReader(file), focusfile.Options{Tags: map[string]string{focus.TagPR: "7", focus.TagCommitSHA: sampleHead}})
	if err != nil {
		t.Fatal(err)
	}
	var rows bytes.Buffer
	writer := focus.NewWriter(&rows)
	for _, row := range read.Rows {
		if err := writer.Write(row); err != nil {
			t.Fatal(err)
		}
	}
	return rows.String()
}

// withEstimate is the report on the golden rows with a FOCUS cost file's rows
// added after them, as ingest-run --from focus adds them.
func withEstimate(t testing.TB, input Input, file string) Input {
	t.Helper()
	agent, err := os.ReadFile(goldenRowsFile)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := ReadRows(strings.NewReader(string(agent) + estimateLines(t, file)))
	if err != nil {
		t.Fatal(err)
	}
	input.Ledger = withoutCache(ledger)
	return input
}

func TestInfrastructureFiguresStandByCurrency(t *testing.T) {
	input := withEstimate(t, realInput(t), twoCurrencies)
	figures := input.Ledger.Infrastructure.Figures
	if len(figures) != 2 || figures[0].Currency != "EUR" || figures[0].Cost.String() != "25.488" || figures[1].Currency != "USD" || figures[1].Cost.String() != "1000" {
		t.Fatalf("the figures read %+v", figures)
	}
	if !reflect.DeepEqual(input.Ledger.Figures, realLedger(t).Figures) {
		t.Errorf("the agent's figures moved: %+v", input.Ledger.Figures)
	}
	body, err := Comment(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		estimatedLineEU,
		"Infrastructure, estimated: USD 1000.00 for 2026-12, from `infrastructure`.",
		"The agent figure and these infrastructure figures are not added together, and no currency is added to another.",
	} {
		if strings.Count(body, want) != 1 {
			t.Errorf("the comment states %q %d times:\n%s", want, strings.Count(body, want), body)
		}
	}
	for _, sum := range []string{"1025.4", "1004.9", "1005.00", "30.4"} {
		if strings.Contains(body, sum) {
			t.Errorf("the comment adds figures into %s", sum)
		}
	}
}

func TestEveryProjectInTheFileIsCounted(t *testing.T) {
	input := withEstimate(t, realInput(t), twoSubAccounts)
	figures := input.Ledger.Infrastructure.Figures
	if len(figures) != 1 || figures[0].Rows != 2 || figures[0].Cost.String() != "35.008" {
		t.Fatalf("two sub-accounts in one currency and period read %+v", figures)
	}
	rows := input.Ledger.Infrastructure.Rows
	if len(rows) != 2 || rows[0].Resource != "aws_instance.web" || rows[1].Resource != "aws_ebs_volume.data" {
		t.Errorf("the rows read %+v", rows)
	}
	body, err := Comment(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Infrastructure, estimated: EUR 35.01 for 2026-12, from `infrastructure`.",
		"| `aws_instance.web` | `Amazon EC2` | 2026-12 | EUR 25.488 |",
		"| `aws_ebs_volume.data` | `Amazon EBS` | 2026-12 | EUR 9.52 |",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the comment lacks %q:\n%s", want, body)
		}
	}
	periods := withEstimate(t, realInput(t), twoPeriods).Ledger.Infrastructure.Figures
	if len(periods) != 2 || periods[0].Cost.String() != "25.488" || periods[1].Cost.String() != "25.488" {
		t.Errorf("two months read %+v: a figure is never restated to another period", periods)
	}
}

// TestCommentWithoutInfrastructureRowsIsUnchanged renders every golden state
// with no row outside an agent's, no note of a missing estimate and no limit on
// one, and holds its comment to the golden's bytes, with no word of the section, so the section appears only beside its rows.
func TestCommentWithoutInfrastructureRowsIsUnchanged(t *testing.T) {
	compared := 0
	for name, input := range goldenStates(t) {
		if len(input.Ledger.Infrastructure.Figures) > 0 || input.EstimateNote != nil || input.earlier.Estimated != 0 || holdsInfrastructureIncrease(input) {
			continue
		}
		body, err := CommentWithLifetime(input, input.Lifetime)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := os.ReadFile(filepath.Join(goldenDir, name, goldenComment))
		if err != nil {
			t.Fatal(err)
		}
		if body != string(saved) {
			t.Errorf("%s: the comment is not its golden", name)
		}
		if strings.Contains(body, "Infrastructure") || strings.Contains(body, "not added together") {
			t.Errorf("%s: a comment with no such rows names the section", name)
		}
		compared++
	}
	if compared < 50 {
		t.Errorf("compared %d goldens, fewer than the 50 the states held before the section", compared)
	}
	if ledger := realLedger(t); len(ledger.Infrastructure.Figures) != 0 || ledger.Infrastructure.view(true, true, true, false, nil) != nil {
		t.Error("the agent's rows read as infrastructure")
	}
}

func TestWithheldTheSectionNamesNoAmount(t *testing.T) {
	input := withEstimate(t, realInput(t), twoCurrencies)
	input.Amounts = AmountsOff
	body, err := Comment(input)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "Infrastructure, estimated, in EUR for 2026-12, from `infrastructure`.") || strings.Contains(body, "25.4") || strings.Contains(body, "1000") {
		t.Errorf("the withheld section reads:\n%s", readable(body))
	}
}

func TestEstimatesAloneSayTheReportShowsNoAgentFigures(t *testing.T) {
	ledger, err := ReadRows(strings.NewReader(estimateLines(t, twoCurrencies)))
	if err != nil {
		t.Fatal(err)
	}
	if ledger.Rows != 0 || len(ledger.Figures) != 0 || len(ledger.Infrastructure.Figures) != 2 {
		t.Fatalf("estimates alone read %d agent rows and %d figures", ledger.Rows, len(ledger.Figures))
	}
	input := noFigures(NoRows, EmptyRowsFile)
	input.Ledger = ledger
	body, err := Comment(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"**No figure (empty_rows_file): the rows file holds no agent rows. ", estimatedLineEU} {
		if !strings.Contains(body, want) {
			t.Errorf("the comment lacks %q:\n%s", want, readable(body))
		}
	}
}

func TestARowOutsideAnAgentsIsCheckedAsEveryRowIs(t *testing.T) {
	good := strings.TrimSuffix(estimateLines(t, twoCurrencies), "\n")
	first, _, _ := strings.Cut(good, "\n")
	for name, edit := range map[string][2]string{
		"an open basis":          {`"costroid/cost_basis":"estimate"`, `"costroid/cost_basis":"guess"`},
		"a period backwards":     {`"ChargePeriodEnd":"2027-01-01T00:00:00Z"`, `"ChargePeriodEnd":"2026-11-01T00:00:00Z"`},
		"a period in a day":      {`"ChargePeriodStart":"2026-12-01T00:00:00Z"`, `"ChargePeriodStart":"2026-12-01"`},
		"a negative amount":      {`"ListCost":"25.488"`, `"ListCost":"-25.488"`},
		"a lower-case code":      {`"BillingCurrency":"EUR"`, `"BillingCurrency":"eur"`},
		"a source not a text":    {`"costroid/cost_source":"infrastructure"`, `"costroid/cost_source":7`},
		"a quality off its list": {`"costroid/cost_source":"infrastructure"`, `"costroid/cost_source":"infrastructure","costroid/estimate_quality":"unsupported"`},
	} {
		line := strings.Replace(first, edit[0], edit[1], 1)
		if line == first {
			t.Fatalf("%s: the edit changed nothing", name)
		}
		var invalid *RowError
		if _, err := ReadRows(strings.NewReader(line)); !errors.As(err, &invalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAPeriodIsNamedExactly(t *testing.T) {
	at := func(text string) time.Time {
		instant, err := time.Parse(focus.InstantLayout, text)
		if err != nil {
			t.Fatal(err)
		}
		return instant
	}
	for _, tc := range []struct{ start, end, want string }{
		{"2026-12-01T00:00:00Z", "2027-01-01T00:00:00Z", "2026-12"},
		{"2026-12-01T00:00:00Z", "2026-12-02T00:00:00Z", "2026-12-01"},
		{"2026-12-01T00:00:00Z", "2026-12-15T00:00:00Z", "2026-12-01 to 2026-12-14"},
		{"2026-12-01T00:00:00Z", "2027-01-02T00:00:00Z", "2026-12-01 to 2027-01-01"},
		{"2026-12-15T00:00:00Z", "2027-01-15T00:00:00Z", "2026-12-15 to 2027-01-14"},
		{"2026-12-01T06:00:00Z", "2026-12-01T07:00:00Z", "2026-12-01 06:00 UTC to 2026-12-01 07:00 UTC"},
		{"2026-12-01T06:00:30Z", "2026-12-02T00:00:00Z", "2026-12-01 06:00:30 UTC to 2026-12-02 00:00 UTC"},
	} {
		if got := (Period{Start: at(tc.start), End: at(tc.end)}).String(); got != tc.want {
			t.Errorf("%s to %s reads %q, want %q", tc.start, tc.end, got, tc.want)
		}
	}
}

func TestANameFromTheRowsIsShownOnlyWhenEachWordIsClean(t *testing.T) {
	for text, want := range map[string]Data{
		"Amazon EC2":                         "Amazon EC2",
		"aws_instance.web":                   "aws_instance.web",
		"":                                   "",
		"two  spaces":                        notShown,
		" leading":                           notShown,
		"a `tick`":                           notShown,
		"@mention here":                      notShown,
		"<b>bold</b>":                        notShown,
		strings.Repeat("a", maxDataLength+1): notShown,
	} {
		if got := cleanWords(text); got != want {
			t.Errorf("%q reads %q, want %q", text, got, want)
		}
	}
}

func TestAResourceIsShownByItsAddress(t *testing.T) {
	long := `module.region["` + strings.Repeat("a", 200) + `"].aws_lb.web`
	for text, want := range map[string]Data{
		"aws_instance.web":                              "aws_instance.web",
		"aws_nat_gateway.main[0]":                       "aws_nat_gateway.main[0]",
		`aws_lambda_function.fn["invoices"]`:            `aws_lambda_function.fn["invoices"]`,
		`module.edge["eu west"].module.a[2].aws_lb.web`: `module.edge["eu west"].module.a[2].aws_lb.web`,
		"aws_sqs_queue.long...#0123456789ab":            "aws_sqs_queue.long...#0123456789ab",
		long:                                            Data(long),
		long + strings.Repeat("a", maxAddressLength):    notShown,
		"Amazon EC2":                                    "Amazon EC2",
		"":                                              "",
		"PersistentVolumeClaim shop/" + strings.Repeat("a", 200): Data("PersistentVolumeClaim shop/" + strings.Repeat("a", 200)),
		"Service shop/web ipv6":                                  "Service shop/web ipv6",
		"Service web <b>":                                        notShown,
		`aws_lb.web["` + "`" + `"]`:                              notShown,
		`aws_lb.web["<b>"]`:                                      notShown,
		`aws_lb.web["@octocat"]`:                                 notShown,
		`aws_lb.web["a\"b"]`:                                     notShown,
		"aws_lb.web[0":                                           notShown,
		"aws_lb.web[]":                                           notShown,
		"aws_lb.web[-1]":                                         notShown,
		"[0]":                                                    notShown,
		"aws_lb.web[0]\n| a |":                                   notShown,
		"![a](https://example.com/a.png)":                        notShown,
	} {
		if got := cleanAddress(text); got != want {
			t.Errorf("%q reads %q, want %q", text, got, want)
		}
	}
}

func TestTheVerdictReadsTheSameWithOrWithoutEstimates(t *testing.T) {
	agent, err := os.ReadFile(goldenRowsFile)
	if err != nil {
		t.Fatal(err)
	}
	alone, err := policy.ReadUsage(bytes.NewReader(agent))
	if err != nil {
		t.Fatal(err)
	}
	both, err := policy.ReadUsage(strings.NewReader(string(agent) + estimateLines(t, twoCurrencies)))
	if err != nil {
		t.Fatal(err)
	}
	if alone.Rows != both.Rows || len(alone.Currencies) != len(both.Currencies) || alone.Currencies[0].ListCost.Cmp(both.Currencies[0].ListCost) != 0 {
		t.Errorf("the estimate reached the usage: %+v, against %+v", both, alone)
	}
}

// TestThePartsLeftOutForWantOfUsageAreListedWithTheirPrices lists, under the
// infrastructure figures, each part a note says was left out for want of a
// usage key, with the key and, when amounts are shown, its unit price, then
// how many more the log names. One part reads as docs/infrastructure.md
// shows it. Withheld, the list names no price.
func TestThePartsLeftOutForWantOfUsageAreListedWithTheirPrices(t *testing.T) {
	parts := make([]focusfile.MissingPart, 7)
	for n := range parts {
		parts[n] = focusfile.MissingPart{Resource: "aws_lb.web", Part: "capacity units", Key: "capacity_unit_hours", Currency: "USD", UnitPrice: "0.0101", Unit: "LCU-Hours"}
	}
	note := focusfile.LeftOut(estimateSource, parts, 0)
	input := withEstimate(t, realInput(t), twoCurrencies)
	input.EstimateNote = &note
	body, err := Comment(input)
	if err != nil {
		t.Fatal(err)
	}
	line := "- `aws_lb.web`, capacity units: `capacity_unit_hours`, at USD 0.0101 per `LCU-Hours`.\n"
	if !strings.Contains(body, missingLead+"\n\n") || strings.Count(body, line) != focusfile.MaxMissing ||
		!strings.Contains(body, "2 more parts are left out the same way, and the estimate's log names each.") {
		t.Errorf("the list reads:\n%s", readable(body))
	}
	// A price list counts some units by the thousand, and names them in two words.
	many := focusfile.LeftOut(estimateSource, []focusfile.MissingPart{{Resource: "azurerm_managed_disk.data", Part: "disk transactions", Key: "disk_transactions", Currency: "USD", UnitPrice: "0.00304", Unit: "10000 Units"}}, 0)
	input.EstimateNote = &many
	if body, err = Comment(input); err != nil {
		t.Fatal(err)
	}
	if want := "- `azurerm_managed_disk.data`, disk transactions: `disk_transactions`, at USD 0.00304 per `10000 Units`.\n"; !strings.Contains(body, want) {
		t.Errorf("the comment does not say\n%s\nand reads:\n%s", want, readable(body))
	}
	one := focusfile.LeftOut(estimateSource, parts[:1], 0)
	input.EstimateNote = &one
	if body, err = Comment(input); err != nil {
		t.Fatal(err)
	}
	place := docstest.Place{Page: "docs/infrastructure.md", Heading: "Price a plan in the action", Language: "markdown"}
	blocks := docstest.At(t, "../..", place)
	for _, shown := range []string{blocks[0], blocks[2]} {
		if strings.Count(body, "\n"+shown+"\n") != 1 {
			t.Errorf("docs/infrastructure.md shows\n%s\nand the comment reads:\n%s", shown, readable(body))
		}
	}
	input.Amounts = AmountsOff
	if body, err = Comment(input); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "- `aws_lb.web`, capacity units: `capacity_unit_hours`.\n") || strings.Contains(body, "0.0101") {
		t.Errorf("the withheld list reads:\n%s", readable(body))
	}
	if strings.Contains(body, "not available") {
		t.Errorf("a note of parts left out says the estimate is not available:\n%s", readable(body))
	}
}

// TestResourcesThatCostByUseAloneAreCountedOnOneLine shows eight of them as
// one line and no list, amounts shown or withheld, as
// docs/infrastructure.md shows it.
func TestResourcesThatCostByUseAloneAreCountedOnOneLine(t *testing.T) {
	note := focusfile.LeftOut(estimateSource, nil, 8)
	input := withEstimate(t, realInput(t), twoCurrencies)
	input.EstimateNote = &note
	place := docstest.Place{Page: "docs/infrastructure.md", Heading: "Price a plan in the action", Language: "markdown"}
	for _, amounts := range []Amounts{input.Amounts, AmountsOff} {
		input.Amounts = amounts
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		blocks := docstest.At(t, "../..", place)
		if strings.Count(body, "\n"+blocks[1]+"\n\n"+blocks[2]+"\n") != 1 || strings.Contains(body, missingLead) || strings.Contains(body, "not available") {
			t.Errorf("amounts %v: the comment reads:\n%s", amounts, readable(body))
		}
	}
}

// TestResourcesWithNoChargeAreSaidToBeKnown shows how many resources are
// free or billed as part of another as one line, amounts shown or withheld,
// as docs/infrastructure.md shows it, and after the reason of an estimate
// that priced nothing.
func TestResourcesWithNoChargeAreSaidToBeKnown(t *testing.T) {
	place := docstest.Place{Page: "docs/infrastructure.md", Heading: "Price a plan in the action", Language: "markdown"}
	blocks := docstest.At(t, "../..", place)
	usageFile, line := blocks[2], blocks[3]
	note := focusfile.LeftOut(estimateSource, nil, 0).WithoutCharge(12, 2)
	input := withEstimate(t, realInput(t), twoCurrencies)
	input.EstimateNote = &note
	for _, amounts := range []Amounts{input.Amounts, AmountsOff} {
		input.Amounts = amounts
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(body, "\n"+line+"\n") != 1 || strings.Contains(body, missingLead) || strings.Contains(body, usageFile) || strings.Contains(body, "not available") {
			t.Errorf("amounts %v: the comment reads:\n%s", amounts, readable(body))
		}
	}
	note = focusfile.NotAvailableFor(estimateSource, focusfile.ReasonNothingPriced).WithoutCharge(12, 2)
	input = realInput(t)
	input.EstimateNote = &note
	body, err := Comment(input)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "Infrastructure estimate: not available ("+note.Sentence()+"). "+strings.TrimSpace(line)) {
		t.Errorf("the comment reads:\n%s", readable(body))
	}
}

// TestTheCommentCountsTheQuantitiesOfTheBill shows the line that
// docs/infrastructure.md does, amounts shown or withheld.
func TestTheCommentCountsTheQuantitiesOfTheBill(t *testing.T) {
	line := strings.TrimSpace(docstest.At(t, "../..", docstest.Place{Page: "docs/infrastructure.md", Heading: "Fill it from your bill", Language: "markdown"})[0])
	note := focusfile.LeftOut(estimateSource, nil, 0).WithBill([]focusfile.BillQuantities{{Month: "2026-11", Own: 9, Similar: 1}})
	input := withEstimate(t, realInput(t), twoCurrencies)
	input.EstimateNote = &note
	for _, amounts := range []Amounts{input.Amounts, AmountsOff} {
		input.Amounts = amounts
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(body, "\n"+line+"\n") != 1 {
			t.Errorf("amounts %v: the comment reads:\n%s", amounts, readable(body))
		}
	}
}

// TestEachReasonAnEstimateIsNotAvailableHasItsOwnSentence renders the note of
// each reason on the closed list, and finds that reason's sentence. Only a
// missing file's and a missing key's name a fork, which gets no secret.
func TestEachReasonAnEstimateIsNotAvailableHasItsOwnSentence(t *testing.T) {
	seen := map[string]bool{}
	for _, reason := range []string{focusfile.ReasonNoFile, focusfile.ReasonNotAPlanFile, focusfile.ReasonPlanFailed, focusfile.ReasonPlanUnreadable, focusfile.ReasonNoTerraform,
		focusfile.ReasonShowFailed, focusfile.ReasonNoPriceBundle, focusfile.ReasonPricesNotBuilt, focusfile.ReasonPriceKeyNotSet, focusfile.ReasonNothingPriced} {
		note := focusfile.NotAvailableFor(estimateSource, reason)
		input := realInput(t)
		input.EstimateNote = &note
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		line := "Infrastructure estimate: not available (" + note.Sentence() + ")."
		if note.Sentence() == "" || seen[note.Sentence()] || !strings.Contains(body, line) {
			t.Errorf("%s: the comment reads:\n%s", reason, readable(body))
		}
		seen[note.Sentence()] = true
		if strings.Contains(note.Sentence(), "fork") != (reason == focusfile.ReasonNoFile || reason == focusfile.ReasonPriceKeyNotSet) {
			t.Errorf("%s: %q", reason, note.Sentence())
		}
		if strings.Contains(note.Sentence(), "AWS") {
			t.Errorf("%s: %q", reason, note.Sentence())
		}
	}
}

// TestASpotLineSaysTheDayItsPriceWasRead renders a row priced from a Spot
// price: the line itself names the day the price was read and says the
// provider may change it, and a row without the note says nothing of Spot.
func TestASpotLineSaysTheDayItsPriceWasRead(t *testing.T) {
	agent, err := os.ReadFile(goldenRowsFile)
	if err != nil {
		t.Fatal(err)
	}
	lines := estimateLines(t, twoCurrencies)
	const batch = `"ChargeDescription":"resource name google_compute_instance.batch`
	if !strings.Contains(lines, batch) {
		t.Fatalf("the rows name no batch VM:\n%s", lines)
	}
	spot := strings.Replace(lines, batch, batch+"; Spot price read on 2026-12-15, which the provider may change any day", 1)
	ledger, err := ReadRows(strings.NewReader(string(agent) + spot))
	if err != nil {
		t.Fatal(err)
	}
	input := realInput(t)
	input.Ledger = withoutCache(ledger)
	body, err := Comment(input)
	if err != nil {
		t.Fatal(err)
	}
	want := "| `google_compute_instance.batch` | `Compute Engine`, a Spot price read on 2026-12-15, which the provider may change any day | 2026-12 | USD 1000.00 |"
	if !strings.Contains(body, want) {
		t.Errorf("the comment lacks %q:\n%s", want, body)
	}
	if strings.Count(body, "Spot") != 1 {
		t.Errorf("the comment names Spot %d times, and only the batch VM's line is Spot:\n%s", strings.Count(body, "Spot"), body)
	}
}

// statedRow is one row of a plan's estimate, as infra estimate writes it: the
// part of a resource, and on the resource's first row its cost before the
// change and what the change moves.
func statedRow(address, cost, prior, change string) string {
	notes := "resource name " + address
	if prior != "" {
		notes += "; prior monthly cost " + prior + "; monthly change " + change
	}
	return strings.NewReplacer("RESOURCE", notes, "COST", cost).Replace(
		`{"BillingCurrency":"USD","ChargeDescription":"RESOURCE","ChargePeriodStart":"2026-12-01T00:00:00Z","ChargePeriodEnd":"2027-01-01T00:00:00Z","ListCost":"COST","ServiceName":"Amazon EC2",` +
			`"Tags":{"costroid/cost_basis":"estimate","costroid/cost_source":"infrastructure","costroid/estimate_quality":"complete"}}` + "\n")
}

func readStated(t *testing.T, rows ...string) Infrastructure {
	t.Helper()
	ledger, err := ReadRows(strings.NewReader(strings.Join(rows, "")))
	if err != nil {
		t.Fatal(err)
	}
	return ledger.Infrastructure
}

// TestAPartWithNoPriceLeavesTheChangeUnknown reads what the rows say of a change
// that moves no part with a price on both sides of it. Beside a part that lost
// its price, or never had one, nobody knows what it does to the month.
func TestAPartWithNoPriceLeavesTheChangeUnknown(t *testing.T) {
	const still, notKnown = "the change does not move the month, USD 60.00 for ", "what the change does to the month is not known, USD 60.00 for "
	for name, c := range map[string]struct{ prior, change, line, before string }{
		"nothing changes":                    {"60", "0", still, "Before the change the estimate was USD 60.00 a month."},
		"a new part has no price":            {"60", "0; changed parts with no price 1", notKnown, "Before the change the estimate was USD 60.00 a month."},
		"a part lost its price":              {"100", "-40; change priced on one side -40; changed parts with no price 1", notKnown, "Before the change the estimate was USD 100.00 a month. The difference, USD 40.00 a month, is of parts with a price on one side of the change only."},
		"a resource lost its price":          {"60", "0; cost before the change of resources with no price after it 40; changed parts with no price 1", notKnown, "Before the change the estimate was USD 100.00 a month. The difference, USD 40.00 a month, is of parts with a price on one side of the change only."},
		"another part moves beside the last": {"50", "10; cost before the change of resources with no price after it 40; changed parts with no price 1", "the change adds USD 10.00 a month, to USD 60.00 for ", "Before the change the estimate was USD 90.00 a month. The rest of the difference, USD 40.00 a month, is of parts with a price on one side of the change only, so what the change does to their cost is not known."},
	} {
		figure := readStated(t, statedRow("aws_instance.db", "60", c.prior, c.change)).Figures[0]
		if line := figure.line(true, nil); !strings.Contains(line, ": "+c.line) {
			t.Errorf("%s: the line reads %q", name, line)
		}
		if stated := figure.statedLine(true, nil); !strings.HasPrefix(stated, c.before+" ") {
			t.Errorf("%s: the figures' paragraph reads %q", name, stated)
		}
	}
}

// TestTheResourcesTheChangeMovesMostComeFirst reads a plan of a hundred
// resources, most of which the change leaves alone, and holds the table to
// the ones it moves: the largest first, up or down, each with all its rows.
func TestTheResourcesTheChangeMovesMostComeFirst(t *testing.T) {
	var rows []string
	for n := range 100 {
		address := fmt.Sprintf("aws_instance.kept[%d]", n)
		switch n {
		case 70:
			rows = append(rows, statedRow("aws_instance.new", "10", "0", "12.5"), statedRow("aws_instance.new", "2.5", "0", "0"))
		case 80:
			rows = append(rows, statedRow("aws_instance.gone", "0", "300", "-300"))
		case 90:
			rows = append(rows, statedRow("aws_db_instance.grown", "90", "40", "50"))
		}
		rows = append(rows, statedRow(address, "7", "7", "0"))
	}
	read := readStated(t, rows...)
	if len(read.Rows) != maxInfrastructureRows || read.RowsOmitted != 104-maxInfrastructureRows {
		t.Fatalf("the table holds %d rows and leaves out %d", len(read.Rows), read.RowsOmitted)
	}
	table := read.view(true, true, true, false, nil).Rows
	for n, want := range []infrastructureRowView{
		{Resource: "`aws_instance.gone`", Amount: "USD 0.00", Change: "-USD 300.00"},
		{Resource: "`aws_db_instance.grown`", Amount: "USD 90.00", Change: "+USD 50.00"},
		{Resource: "`aws_instance.new`", Amount: "USD 10.00", Change: "+USD 12.50"},
		{Resource: "`aws_instance.new`", Amount: "USD 2.50"},
		{Resource: "`aws_instance.kept[0]`", Amount: "USD 7.00", Change: "USD 0.00"},
		{Resource: "`aws_instance.kept[1]`", Amount: "USD 7.00", Change: "USD 0.00"},
	} {
		if got := table[n]; got.Resource != want.Resource || got.Amount != want.Amount || got.Change != want.Change {
			t.Errorf("row %d reads %s %s %q, want %s %s %q", n, got.Resource, got.Amount, got.Change, want.Resource, want.Amount, want.Change)
		}
	}
	want := "Infrastructure, estimated: the change takes USD 237.50 a month off, to USD 802.50 for 2026-12, from `infrastructure`."
	if open := read.openLines(true, false, "", unstatedUse{}, nil); len(open) != 1 || open[0] != want {
		t.Errorf("the open lines read %q, want %q", open, want)
	}
}

// TestARowOfASKULeftTakesNoLineOfTheTable reads an instance that moves to
// another size and a volume the change takes away with the speed it paid for.
// The rows of the SKUs they leave state no cost after the change, so the table
// holds one line for each, and the volume's states what goes.
func TestARowOfASKULeftTakesNoLineOfTheTable(t *testing.T) {
	at := func(meter, row string) string {
		return strings.Replace(row, `"ServiceName"`, `"SkuMeter":"`+meter+`","ServiceName"`, 1)
	}
	read := readStated(t,
		at("compute", statedRow("aws_instance.app", "60", "75", "-15")),
		at("compute, no longer used", statedRow("aws_instance.app", "0", "0", "0")),
		at("storage, no longer used", statedRow("aws_ebs_volume.old", "0", "9", "-9")),
		at("iops, no longer used", statedRow("aws_ebs_volume.old", "0", "0", "0")),
	)
	if len(read.Rows) != 2 || read.RowsOmitted != 0 {
		t.Fatalf("the table holds %d rows and leaves out %d", len(read.Rows), read.RowsOmitted)
	}
	for n, row := range read.view(true, true, true, false, nil).Rows {
		want := []string{"`aws_instance.app` USD 60.00 -USD 15.00", "`aws_ebs_volume.old` USD 0.00 -USD 9.00"}[n]
		if got := fmt.Sprintf("%s %s %s", row.Resource, row.Amount, row.Change); got != want {
			t.Errorf("row %d reads %s, want %s", n+1, got, want)
		}
	}
}

// TestTheTableNamesThePartOfEachRow reads a server whose volume and its IOPS are
// rows of their own, beside a row of a file that names no part. Rows that all
// name none give a table with no such column.
func TestTheTableNamesThePartOfEachRow(t *testing.T) {
	part := func(meter string) string {
		return strings.Replace(statedRow("aws_instance.db", "60", "", ""), `"ServiceName"`, `"SkuMeter":"`+meter+`","ServiceName"`, 1)
	}
	read := readStated(t, part("compute"), part("image volume io2 iops"), part(focusfile.NotStated), part("a|b"), part("provisioned iops, no longer used"), part("a|b, no longer used"), part(", no longer used"))
	view := read.view(true, true, true, false, nil)
	if !view.ShowParts || len(view.Rows) != 7 {
		t.Fatalf("the table holds %d rows and a column for the part: %v", len(view.Rows), view.ShowParts)
	}
	for n, want := range []string{"`compute`", "`image volume io2 iops`", notStatedCell, notShown.Code(), "`provisioned iops, no longer used`", notShown.Code(), notShown.Code()} {
		if got := view.Rows[n].Part; got != want {
			t.Errorf("row %d names the part %s, want %s", n+1, got, want)
		}
	}
	if view := readStated(t, part(focusfile.NotStated), statedRow("aws_instance.db", "1", "", "")).view(true, true, true, false, nil); view.ShowParts {
		t.Error("a table whose rows name no part has a column for it")
	}
}

// TestRowsThatStateNoChangeKeepTheirOrder holds a FOCUS file's rows, which
// state no change, to the order of the file and to a table with no column for
// the change, past the resources the tally holds at once.
func TestRowsThatStateNoChangeKeepTheirOrder(t *testing.T) {
	var rows []string
	for n := range 3 * maxInfrastructureRows {
		rows = append(rows, statedRow(fmt.Sprintf("vm-%d", n), "1", "", ""))
	}
	read := readStated(t, rows...)
	for n, row := range read.Rows {
		if want := Data(fmt.Sprintf("vm-%d", n)); row.Resource != want {
			t.Errorf("row %d is %s, want %s", n, row.Resource, want)
		}
	}
	if view := read.view(true, true, true, false, nil); view.ShowChanges || len(view.Rows) != maxInfrastructureRows {
		t.Errorf("the table holds %d rows and a column for the change: %v", len(view.Rows), view.ShowChanges)
	}
}

// TestAFigureInTheOpenIsNotSaidTwice holds the section to what the open lines
// leave unsaid, and each figure past the third to the section alone.
func TestAFigureInTheOpenIsNotSaidTwice(t *testing.T) {
	var rows []string
	for n := range 4 {
		row := statedRow(fmt.Sprintf("vm-%d", n), "1", "0.5", "0.5")
		rows = append(rows, strings.ReplaceAll(row, `"infrastructure"`, fmt.Sprintf(`"estimator-%d"`, n)))
	}
	read := readStated(t, rows...)
	open := read.openLines(true, false, "", unstatedUse{}, nil)
	if len(open) != 4 || open[3] != "1 more infrastructure figure is in the section below." {
		t.Fatalf("the open lines read %q", open)
	}
	section := strings.Join(read.view(true, true, true, false, nil).Lines, "\n")
	for _, want := range []string{
		"The USD figure for 2026-12, from `estimator-0`: Before the change the estimate was USD 0.50 a month. Rows by quality: complete 1.",
		"Infrastructure, estimated: the change adds USD 0.50 a month, to USD 1.00 for 2026-12, from `estimator-3`.\nBefore the change the estimate was USD 0.50 a month. Rows by quality: complete 1.",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("the section lacks %q:\n%s", want, section)
		}
	}
	if strings.Count(section, "the change adds") != 1 {
		t.Errorf("the section says again what stands in the open:\n%s", section)
	}
	if lines := read.openLines(false, false, "", unstatedUse{}, nil); lines != nil {
		t.Errorf("a comment that withholds amounts opens %q", lines)
	}
	if withheld := read.view(false, true, true, false, nil).Lines; len(withheld) != 8 || !strings.HasPrefix(withheld[0], "Infrastructure, estimated, in USD for 2026-12, from `estimator-0`.") {
		t.Errorf("the withheld section reads %q", withheld)
	}
}

func TestTheCommentNamesTheUsageFiles(t *testing.T) {
	for want, note := range map[string]focusfile.EstimateNote{
		"": {},
		"The estimate read the usage file `costroid-usage.yaml`.":                             {UsageFiles: []string{"costroid-usage.yaml"}},
		"The estimate read the usage files `a.yaml`, `b.yaml` and `c.yaml`.":                  {UsageFiles: []string{"a.yaml", "b.yaml", "c.yaml"}},
		"The estimate read the usage files `a.yaml`, `b.yaml` and 2 more that its log names.": {UsageFiles: []string{"a.yaml", "b.yaml"}, UsageFilesMore: 2},
		"The estimate read a usage file that its log names.":                                  {UsageFilesMore: 1},
		"The estimate read 3 usage files that its log names.":                                 {UsageFilesMore: 3},
	} {
		if got := usageRead(&note); got != want {
			t.Errorf("%+v reads %q, want %q", note, got, want)
		}
	}
}

// TestTheCommentSaysThatTheImageBeforeWasAssumed reads the rows of a plan that
// does not hold the image that ran before, and finds the sentence once: with the
// figure alone or beside an agent's, and with amounts shown or withheld.
func TestTheCommentSaysThatTheImageBeforeWasAssumed(t *testing.T) {
	const sentence = "The plan does not hold the image that ran before, so a change of operating system is not in this figure."
	row := func(notes focusfile.Notes) string {
		return strings.Replace(statedRow("RESOURCE", "7", "7", "0"), "resource name RESOURCE", notes.DescribeName("aws_instance.web"), 1)
	}
	for name, input := range map[string]Input{"alone": noAgentStates(t)["no-agent"], "beside an agent's": realInput(t)} {
		shown := input.Amounts
		for _, assumed := range []bool{true, false} {
			input.Ledger.Infrastructure = readStated(t, row(focusfile.Notes{AssumedImage: assumed}), row(focusfile.Notes{}))
			for _, amounts := range []Amounts{shown, AmountsOff} {
				input.Amounts = amounts
				body, err := Comment(input)
				if err != nil {
					t.Fatal(err)
				}
				want := 0
				if assumed {
					want = 1
				}
				if got := strings.Count(body, sentence); got != want {
					t.Errorf("%s, assumed %v, amounts %v: the comment says it %d times, want %d:\n%s", name, assumed, amounts, got, want, readable(body))
				}
			}
		}
	}
}

// TestTheCommentNamesTheFileTheUsageCommandTakes reads the sentence for each
// kind of plan. A kind that a later release writes reads as Terraform's.
func TestTheCommentNamesTheFileTheUsageCommandTakes(t *testing.T) {
	const command, writes, making = "`costroid infra usage --plan ", ".json` writes a usage file with a line for each value the ", " [How to make that file](https://docs.costroid.com/infrastructure#estimate-a-"
	for kind, want := range map[string]string{
		"":                      command + "plan" + writes + "plan does not hold.",
		"another":               command + "plan" + writes + "plan does not hold.",
		focusfile.PlanChangeSet: command + "change-set" + writes + "change set does not hold." + making + "cloudformation-sam-or-cdk-stack).",
		focusfile.PlanWhatIf:    command + "what-if" + writes + "what-if does not hold." + making + "bicep-or-arm-deployment).",
		focusfile.PlanPreview:   command + "preview" + writes + "preview does not hold." + making + "pulumi-stack).",
	} {
		if got := usageAdvice(kind); got != want {
			t.Errorf("%q reads %q, want %q", kind, got, want)
		}
	}
}
