package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/docstest"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/prices"
)

// goldenPlan is a plan scripts/infra-goldens.sh wrote, by its directory's
// name.
func goldenPlan(t *testing.T, name string) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "internal", "infra", "estimate", "testdata", "plans", name, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// TestTheTablesTotalSaysWhatTheChangeMoves reads the clause in each direction.
func TestTheTablesTotalSaysWhatTheChangeMoves(t *testing.T) {
	const difference = " The difference, USD 74.40, is of parts with a price on one side of the change only."
	const more = " The rest of the difference, USD 74.40, is of parts with a price on one side of the change only, so what the change does to their cost is not known."
	for _, c := range []struct {
		before, after, apart string
		unpriced             bool
		moves, rest          string
	}{
		{"712.296", "788.48", "0", false, "the change adds USD 76.18 to the USD 712.30 before it", ""},
		{"788.48", "712.296", "0", false, "the change takes USD 76.18 off the USD 788.48 before it", ""},
		{"712.296", "712.296", "0", false, "the change does not move the month", ""},
		// It adds a part with no price, and nothing else.
		{"712.296", "712.296", "0", true, "what the change does to the USD 712.30 before it is not known", ""},
		// A machine of 74.40 moves to a type with no price.
		{"278.68", "204.28", "-74.40", true, "what the change does to the USD 278.68 before it is not known", difference},
		// The same beside a new disk of 10.00, and beside one of 30.00 that goes.
		{"278.68", "214.28", "-74.40", true, "the change adds USD 10.00 to the USD 278.68 before it", more},
		{"278.68", "174.28", "-74.40", true, "the change takes USD 30.00 off the USD 278.68 before it", more},
		// One that had no price before the change has one now.
		{"204.28", "278.68", "74.40", true, "what the change does to the USD 204.28 before it is not known", difference},
	} {
		amount, less := strings.CutPrefix(c.apart, "-")
		apart := dec(t, amount)
		if less {
			apart = decimal.Decimal{}.Sub(apart)
		}
		if moves, rest := monthMoves(dec(t, c.before), dec(t, c.after), apart, c.unpriced); moves != c.moves || rest != c.rest {
			t.Errorf("from %s to %s, %s apart: %q and %q, want %q and %q", c.before, c.after, c.apart, moves, rest, c.moves, c.rest)
		}
	}
}

// runningPlan is a golden's plan for what runs already, where the change moves
// the one resource named to a machine type that no price list sells.
func runningPlan(t *testing.T, name, moved string) string {
	t.Helper()
	var plan map[string]any
	if err := json.Unmarshal([]byte(readFile(t, goldenPlan(t, name))), &plan); err != nil {
		t.Fatal(err)
	}
	for _, each := range plan["resource_changes"].([]any) {
		resource := each.(map[string]any)
		change := resource["change"].(map[string]any)
		change["actions"], change["after_unknown"] = []string{"no-op"}, map[string]any{}
		change["before"] = maps.Clone(change["after"].(map[string]any))
		if resource["address"] == moved {
			change["actions"] = []string{"update"}
			change["after"].(map[string]any)["instance_type"] = "m9z.large"
		}
	}
	data, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "plan.json")
	writeFile(t, path, string(data))
	return path
}

// TestWhatLosesItsPriceIsNoSaving prices a server that moves to a type with no
// price and keeps its disks, and a group of servers that does, of which nothing
// has a price after the change. The table and the comment state one sum.
func TestWhatLosesItsPriceIsNoSaving(t *testing.T) {
	bundle := estimatetest.Bundle(t)
	for name, c := range map[string]struct{ plan, before, lost string }{
		"a server's hours":      {runningPlan(t, "typical", "aws_instance.web"), "383.52", "74.40"},
		"all of a server group": {runningPlan(t, "asg-typical", "aws_launch_template.web"), "572.05", "223.20"},
	} {
		t.Run(name, func(t *testing.T) {
			at := []string{"infra", "estimate", "--plan", c.plan, "--prices", bundle, "--at", "2026-12-15T12:00:00Z"}
			code, table, stderr := execute(t, at...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			for _, want := range []string{
				": what the change does to the USD " + c.before + " before it is not known, from price bundle ",
				" The difference, USD " + c.lost + ", is of parts with a price on one side of the change only.\n",
			} {
				if !strings.Contains(table, want) {
					t.Errorf("the table does not say %q:\n%s", want, table)
				}
			}
			shown := docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/infrastructure.md", Heading: "What a change adds", Language: "text"})
			if name == "a server's hours" && (len(shown) != 1 || !strings.Contains(table, "\n"+strings.TrimSpace(shown[0])+"\n")) {
				t.Errorf("the guide shows %q, and the table says otherwise:\n%s", shown, table)
			}
			rows := filepath.Join(t.TempDir(), "rows.jsonl")
			done(t, append(at, "--out", rows)...)
			comment, _ := previewed(t, rows)
			for _, want := range []string{
				"**Infrastructure, estimated: what the change does to the month is not known, USD ",
				"Before the change the estimate was USD " + c.before + " a month. The difference, USD " + c.lost + " a month, is of parts with a price on one side of the change only.",
			} {
				if !strings.Contains(comment, want) {
					t.Errorf("the comment does not say %q:\n%s", want, comment)
				}
			}
		})
	}
}

func TestInfraEstimatePrintsATableWithoutOut(t *testing.T) {
	bundle, plan, notPriced := estimatetest.Bundle(t), goldenPlan(t, "typical"), goldenPlan(t, "snapshot-unknowns")
	t.Chdir(t.TempDir())
	code, stdout, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--at", "2026-12-15T12:00:00Z")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{
		"aws_ebs_volume.data   io2 iops             4000 IOPS-Months  USD 0.065   USD 260.00  complete\n",
		"aws_eip.nat           address in use       744 Hours         USD 0.006   USD 4.464   complete\n",
		"aws_instance.web      public ipv4 address                                            left out\n",
		"USD 383.52 a month for 2026-12 (744 hours): the change adds USD 383.52 to the USD 0.00 before it, from price bundle ",
		"6 parts are left out, and no figure here holds their cost: stderr names each.",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("no %q in:\n%s", want, stdout)
		}
	}
	for _, want := range []string{
		"costroid: aws_instance.web, public ipv4 address, is left out: public_ipv4_addresses is not set in the usage file, so the quantity is not known; the price is USD 0.006 per unit Hours",
		"costroid: aws_nat_gateway.main, data processed, is left out: data_processed_gb is not set in the usage file, so the quantity is not known; the price is USD 0.04 per unit GB",
		"costroid: internet egress of 2 resources, left out: internet_egress_gb is not set in the usage file, so the quantity is not known; the price is USD 0.08 per unit GB. The resources are aws_instance.web and aws_nat_gateway.main\n",
		"costroid: note: the prices come from an unsigned bundle",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("no %q in:\n%s", want, stderr)
		}
	}
	// A resource with no priced part has one line, and the last line counts it
	// apart from the parts.
	code, stdout, stderr = execute(t, "infra", "estimate", "--plan", notPriced, "--prices", bundle, "--at", "2026-12-15T12:00:00Z")
	if code != 0 || !strings.Contains(stdout, "aws_ebs_snapshot.outpost") || !strings.Contains(stdout, "4 resources and 9 parts are left out, and") ||
		!strings.Contains(stderr, "costroid: aws_ebs_snapshot.outpost is not priced: snapshot on an outpost: ") ||
		!strings.Contains(stderr, "costroid: 1 resource is free by the provider's own pages: 1 terraform_data\n") {
		t.Errorf("exit %d, and a resource with no priced part is not named so:\n%s%s", code, stdout, stderr)
	}
}

func TestAPlanWithNoPricedResourceStatesNoMonthlyFigure(t *testing.T) {
	bundle, plan := estimatetest.Bundle(t), goldenPlan(t, "minimal")
	t.Chdir(t.TempDir())
	code, stdout, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--at", "2026-10-15T00:00:00Z")
	if code != 0 || !strings.Contains(stdout, "\nNo monthly figure for 2026-10: no resource of the plan is priced.\n") || strings.Contains(stdout, "USD") {
		t.Errorf("exit %d, and a plan with no priced resource reads:\n%s%s", code, stdout, stderr)
	}
}

// TestAPlansTextGivesTheHostOfAJobNoCommand prices plans whose names and values
// each hold a line that GitHub would obey, one that Azure Pipelines would, and
// one that steers a terminal. None of them leaves on either stream.
func TestAPlansTextGivesTheHostOfAJobNoCommand(t *testing.T) {
	const hostile = `a\n::error::forged\u001b[2J\r##vso[task.complete result=Failed]`
	bundle := estimatetest.Bundle(t)
	data, err := os.ReadFile(goldenPlan(t, "typical"))
	if err != nil {
		t.Fatal(err)
	}
	for _, held := range []string{`"address":`, `"type":`, `"provider_name":`, `"instance_type":`} {
		value := regexp.MustCompile(held + ` *"[^"]*"`)
		if !value.Match(data) {
			t.Fatalf("the plan holds no %s", held)
		}
		name := filepath.Join(t.TempDir(), "plan.json")
		if err := os.WriteFile(name, value.ReplaceAllLiteral(data, []byte(held+`"`+hostile+`"`)), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, command := range [][]string{{"infra", "estimate", "--prices", bundle}, {"infra", "usage", "--usage", filepath.Join(t.TempDir(), "usage.yml")}} {
			_, stdout, stderr := execute(t, append(command, "--plan", name)...)
			said := stdout + stderr
			if strings.ContainsAny(said, "\x1b\r") || strings.Contains(said, "\n::") || strings.Contains(said, "##vso[") {
				t.Errorf("%s in %s: a command leaves:\n%q", held, command[1], said)
			}
		}
	}
}

func TestAMomentBeforeTheBundlesPricesIsSaidOnce(t *testing.T) {
	bundle, plan := estimatetest.Bundle(t), goldenPlan(t, "minimal")
	t.Chdir(t.TempDir())
	code, _, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--at", "2026-10-15T00:00:00Z")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	want := "costroid: --at 2026-10-15T00:00:00Z is before 3 prices of price bundle "
	if strings.Count(stderr, want) != 1 || !strings.Contains(stderr, " start, the first on 2026-11-01: those parts are left out. Build the bundle from an older price list, or move --at\n") {
		t.Errorf("stderr does not say once that --at is before the prices:\n%s", stderr)
	}
	code, _, stderr = execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--at", "2026-12-15T12:00:00Z")
	if code != 0 || strings.Contains(stderr, "is before") {
		t.Errorf("exit %d, and a moment the prices hold at is said to be before them:\n%s", code, stderr)
	}
}

// unitPriceAndMonth are the two amounts of a priced line of the table.
var unitPriceAndMonth = regexp.MustCompile(`  +USD ([0-9.]+) +USD ([0-9.]+) +`)

// TestTheFirstFigureOfTheDocsIsWhatTheCommandsPrint holds the first figure of
// docs/infrastructure.md, and the lines of it the README shows, to the estimate
// of the page's own configuration. The page shows AWS's prices of a day and
// the tests price from an invented bundle, so the parts, the quantities and
// the qualities are compared, and the page's amounts are added up here.
func TestTheFirstFigureOfTheDocsIsWhatTheCommandsPrint(t *testing.T) {
	page := func(language string) []string {
		return docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/infrastructure.md", Heading: "A first figure", Language: language})
	}
	configurations, usages, texts := page("hcl"), page("yaml"), page("text")
	readme := docstest.At(t, repositoryRoot, docstest.Place{Page: "README.md", Heading: "Price a Terraform plan", Language: "text"})
	if len(configurations) != 1 || len(usages) != 1 || len(texts) != 3 || len(readme) != 1 {
		t.Fatalf("the first figure shows %d configurations, %d usage files and %d outputs, and the README %d", len(configurations), len(usages), len(texts), len(readme))
	}
	plan := goldenPlan(t, "first-figure")
	usage := filepath.Join(filepath.Dir(plan), "usage.yaml")
	if got := configurations[0]; got+"\n" != readFile(t, filepath.Join(filepath.Dir(plan), "main.tf")) {
		t.Errorf("the page's main.tf is not the configuration of the first-figure plan:\n%s", got)
	}
	if got := usages[0]; got+"\n" != readFile(t, usage) {
		t.Errorf("the page's usage file is not the one of the first-figure plan:\n%s", got)
	}
	if !strings.Contains(texts[0]+"\n", "\n"+readme[0]+"\n") {
		t.Errorf("the README's figure is not in the page's:\n%s", readme[0])
	}

	// The page's own command, with no --prices, reads the invented price list.
	keptUnder(t)
	server := httptest.NewServer(estimatetest.PriceList(t))
	t.Cleanup(server.Close)
	t.Setenv(priceListVariable, server.URL)
	// The page's own file name, which the table's last line repeats.
	t.Chdir(t.TempDir())
	if err := os.WriteFile("plan.json", []byte(readFile(t, plan)), 0o600); err != nil {
		t.Fatal(err)
	}
	_, before, stderr := execute(t, "infra", "estimate", "--plan", "plan.json", "--at", "2026-12-15T12:00:00Z")
	if got, want := unpriced(texts[0]), unpriced(strings.TrimSuffix(before, "\n")); got != want {
		t.Errorf("the page shows\n%s\nand the command prints\n%s", got, want)
	}
	if got, want := unpriced(texts[1]), unpriced(stderr); !strings.Contains(want, got) {
		t.Errorf("the page shows the line\n%s\nand stderr reads\n%s", got, want)
	}
	_, after, _ := execute(t, "infra", "estimate", "--plan", "plan.json", "--usage", usage, "--at", "2026-12-15T12:00:00Z")
	added, total, _ := strings.Cut(texts[2], "\n")
	for _, line := range []string{added, total} {
		if !strings.Contains(unpriced(after), unpriced(line)) {
			t.Errorf("the page shows the line\n%s\nand the command prints\n%s", line, after)
		}
	}

	sum := addUp(t, texts[0])
	if !strings.Contains(texts[0], "\n"+comment.Cents("USD", sum.String())+" a month for ") {
		t.Errorf("the page's lines add up to USD %s", sum)
	}
	if sum = sum.Add(addUp(t, added)); !strings.HasPrefix(total, comment.Cents("USD", sum.String())+" a month for ") {
		t.Errorf("with the usage file, the page's lines add up to USD %s", sum)
	}
}

// unpriced is text with every amount, the bundle's id and the width of the
// columns taken out.
func unpriced(text string) string {
	text = regexp.MustCompile(`USD [0-9.]+[0-9]`).ReplaceAllString(text, "USD")
	text = regexp.MustCompile(`price bundle [0-9a-f]{16}`).ReplaceAllString(text, "price bundle")
	return regexp.MustCompile(`  +`).ReplaceAllString(text, "  ")
}

// addUp adds up the month of each priced line of a table, and holds each to
// its quantity times its unit price.
func addUp(t *testing.T, table string) decimal.Decimal {
	t.Helper()
	var sum decimal.Decimal
	for line := range strings.SplitSeq(table, "\n") {
		amounts := unitPriceAndMonth.FindStringSubmatchIndex(line)
		if amounts == nil {
			continue
		}
		unit, month := decimal.MustParse(line[amounts[2]:amounts[3]]), decimal.MustParse(line[amounts[4]:amounts[5]])
		columns := regexp.MustCompile(`  +`).Split(line[:amounts[0]], -1)
		quantity, _, _ := strings.Cut(columns[len(columns)-1], " ")
		if decimal.MustParse(quantity).Mul(unit).Cmp(month) != 0 {
			t.Errorf("%s times USD %s is not USD %s: %s", quantity, unit, month, line)
		}
		sum = sum.Add(month)
	}
	return sum
}

// TestAPlanReachesTheCommentAndTheInfrastructureBudget is the whole path: a
// plan's rows join the agent's, the comment states their figure, the change
// and what was left out, and infrastructure_budget judges them.
func TestAPlanReachesTheCommentAndTheInfrastructureBudget(t *testing.T) {
	inPullRequest(t)
	bundle := estimatetest.Bundle(t)
	out := agentRows(t)
	usage := writeTemp(t, "costroid-usage.yaml", "version: 1\nresources:\n  aws_nat_gateway.main:\n    data_processed_gb: 100\n")
	code, _, stderr := execute(t, "infra", "estimate", "--plan", goldenPlan(t, "update"), "--prices", bundle, "--usage", usage, "--at", "2026-12-15T12:00:00Z", "--out", out)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, "USD 95.68 for 2026-12, estimated, from infrastructure, 6 rows") || !strings.Contains(stderr, "costroid: added 6 rows from ") {
		t.Errorf("the summary reads:\n%s", stderr)
	}
	rows := readRows(t, out)
	last := rows[len(rows)-1]
	tags, _ := last["Tags"].(map[string]any)
	if tags["costroid/cost_basis"] != "estimate" || tags["costroid/pr"] != "7" || last["PricingUnit"] != "GB" || last["PricingQuantity"] != "100" {
		t.Errorf("the last row reads %v", last)
	}
	code, comment, stderr := execute(t, "report", "--rows", out, "--preview")
	if code != 0 {
		t.Fatalf("report: exit %d: %s", code, stderr)
	}
	for _, want := range []string{
		"**Infrastructure, estimated: the change takes USD 18.88 a month off, to USD 95.68 for 2026-12. The agent's run cost ",
		"\nInfrastructure, estimated: USD 95.68 for 2026-12, from `infrastructure`.",
		"Before the change the estimate was USD 114.56 a month.",
		"Rows by quality: complete 2, assumed_usage 1, defaulted_attribute 2.",
	} {
		if !strings.Contains(comment, want) {
			t.Errorf("no %q in the comment:\n%s", want, comment)
		}
	}
	// Rows the job wrote fail a limit they pass and never satisfy one, until
	// a ledger checks them.
	for budget, want := range map[string]string{"\"100\"": policy.Unproven, "\"90\"": policy.Fail} {
		config := writeTemp(t, "costroid.yml", "policy:\n  infrastructure_budget:\n    amount: "+budget+"\n    currency: USD\n  enforce: true\n")
		code, stdout, stderr := execute(t, "policy", "--rows", out, "--config", config, "--at", "2026-12-15T12:00:00Z", "--json")
		if code != 0 && code != exitRejected {
			t.Fatalf("policy: exit %d: %s", code, stderr)
		}
		var verdict policy.Verdict
		if err := json.Unmarshal([]byte(stdout), &verdict); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, result := range verdict.Results {
			if result.Rule == policy.RuleInfrastructureBudget {
				found = true
				if result.Outcome != want {
					t.Errorf("a budget of USD %s reads %+v, want %s", budget, result, want)
				}
			}
		}
		if !found {
			t.Errorf("a budget of USD %s: no infrastructure_budget result in %s", budget, stdout)
		}
	}
}

// TestTheInfrastructureBudgetHoldsARunWithNoAgentRows reports a plan's rows on
// their own, as when the agent stopped before it wrote one: the budget judges
// them as it does beside an agent's rows, and a rows file with no estimate in
// it says that the rule did not run.
func TestTheInfrastructureBudgetHoldsARunWithNoAgentRows(t *testing.T) {
	inPullRequest(t)
	bundle, plan := estimatetest.Bundle(t), goldenPlan(t, "typical")
	dir := t.TempDir()
	t.Chdir(dir)
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--out", "rows.jsonl"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if err := os.WriteFile("empty.jsonl", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ rows, budget, want string }{
		{"rows.jsonl", "300", "an estimate of USD 383.52 for 2026-12, over the USD 300.00 infrastructure budget"},
		{"rows.jsonl", "400", "\nInfrastructure budget: every estimate is within the USD 400.00 budget, by the job's own figures, so this rule stays neutral.\n"},
		{"empty.jsonl", "300", "\nInfrastructure budget: the rows hold no infrastructure estimate, so the rule did not run.\n"},
	} {
		config := "policy:\n  infrastructure_budget:\n    amount: " + tc.budget + "\n    currency: USD\n  enforce: true\n"
		if err := os.WriteFile("costroid.yml", []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
		if code, body, stderr := execute(t, "report", "--rows", tc.rows, "--preview", "--agent-result", "failure"); code != 0 || !strings.Contains(body, tc.want) {
			t.Errorf("%s under a budget of USD %s: exit %d, no %q in:\n%s%s", tc.rows, tc.budget, code, tc.want, body, stderr)
		}
	}
}

// TestTheInfrastructureIncreaseHoldsWhatAPlanAdds reports the rows of a plan,
// and of one that moves an instance to a type the prices do not hold: the
// title holds what the change adds to policy.infrastructure_increase, and the
// line under it names the part with a price before the change and none after.
func TestTheInfrastructureIncreaseHoldsWhatAPlanAdds(t *testing.T) {
	inPullRequest(t)
	bundle := estimatetest.Bundle(t)
	usage := writeTemp(t, "costroid-usage.yaml", "version: 1\nresources:\n  aws_nat_gateway.main:\n    data_processed_gb: 100\n")
	data, err := os.ReadFile(goldenPlan(t, "update"))
	if err != nil {
		t.Fatal(err)
	}
	unpriced := writeTemp(t, "plan.json", strings.ReplaceAll(string(data), "c7i.large", "m7zz.large"))
	for _, tc := range []struct{ out, plan, limit, title, under string }{
		{agentRows(t), goldenPlan(t, "update"), "0", "takes USD 18.88 a month off for 2026-12, within the USD 0.00 infrastructure increase limit.", ""},
		{agentRows(t), unpriced, "10", "takes USD 4.00 a month off for 2026-12, within the USD 10.00 infrastructure increase limit.", "\n\nThe change adds or changes 1 part that has no price, so the increase leaves it out: `aws_instance.app`, compute.\n\n"},
	} {
		t.Chdir(t.TempDir())
		code, _, stderr := execute(t, "infra", "estimate", "--plan", tc.plan, "--prices", bundle, "--usage", usage, "--at", "2026-12-15T12:00:00Z", "--out", tc.out)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		config := "policy:\n  infrastructure_increase:\n    amount: " + tc.limit + "\n    currency: USD\n  enforce: true\n"
		if err := os.WriteFile("costroid.yml", []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := execute(t, "report", "--rows", tc.out, "--preview")
		if code != 0 || !strings.Contains(stdout, tc.title) || !strings.Contains(stdout, tc.under) || tc.under == "" && strings.Contains(stdout, "no price, so the increase") {
			t.Errorf("a limit of USD %s: exit %d, no %q or %q in\n%s%s", tc.limit, code, tc.title, tc.under, stdout, stderr)
		}
	}
}

// TestTheInfrastructureBudgetSaysWhatHasNoPrice reports the rows of a plan that
// moves an instance to a type the prices do not hold, under a budget the rest is
// within. The title no longer says that the budget is kept, the line under it
// names the part, costroid policy prints both, and the result object holds the part.
func TestTheInfrastructureBudgetSaysWhatHasNoPrice(t *testing.T) {
	inPullRequest(t)
	bundle := estimatetest.Bundle(t)
	usage := writeTemp(t, "costroid-usage.yaml", "version: 1\nresources:\n  aws_nat_gateway.main:\n    data_processed_gb: 100\n")
	data, err := os.ReadFile(goldenPlan(t, "update"))
	if err != nil {
		t.Fatal(err)
	}
	plan := writeTemp(t, "plan.json", strings.ReplaceAll(string(data), "c7i.large", "m7zz.large"))
	rows := agentRows(t)
	t.Chdir(t.TempDir())
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--usage", usage, "--at", "2026-12-15T12:00:00Z", "--out", rows); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if err := os.WriteFile("costroid.yml", []byte("policy:\n  infrastructure_budget:\n    amount: 100\n    currency: USD\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const (
		line  = "The infrastructure budget is judged without 1 part of the plan that had a price before the change and has none after it: "
		title = "Not over budget in what has a price, by the job's own figures: an infrastructure estimate is USD 36.16 for 2026-12, against the USD 100.00 infrastructure budget. 1 part of the plan had a price before the change and has none after it."
	)
	code, stdout, stderr := execute(t, "policy", "--rows", rows)
	if want := line + "aws_instance.app, compute.\n"; code != 0 || !strings.Contains(stdout, want) || !strings.HasSuffix(stdout, title+"\n") {
		t.Errorf("policy: exit %d, no %q or no %q in\n%s%s", code, want, title, stdout, stderr)
	}
	code, stdout, stderr = execute(t, "report", "--rows", rows, "--preview")
	if want := "**" + title + "**\n\n" + line + "`aws_instance.app`, compute.\n"; code != 0 || !strings.Contains(stdout, want) {
		t.Errorf("report: exit %d, no %q in\n%s%s", code, want, stdout, stderr)
	}
	object := strings.Join(strings.Fields(stdout), "")
	if want := `"no_price":{"parts":1,"had_price":1,"named":[{"resource":"aws_instance.app","part":"compute","had_price":true}]}`; !strings.Contains(object, want) {
		t.Errorf("report: the result object holds no %s in\n%s", want, stdout)
	}
}

// TestAPlanThatEndedInAnErrorIsRefused gives estimate and build the JSON
// Terraform writes for a plan that failed before it read a resource.
func TestAPlanThatEndedInAnErrorIsRefused(t *testing.T) {
	failed := writeTemp(t, "plan.json", `{"format_version":"1.2","terraform_version":"1.17.3","errored":true,"resource_changes":[]}`)
	want := "costroid: plan " + failed + " ended in an error and names no resource, so it has nothing to price: run terraform plan again until it ends without one, and write its JSON from that plan\n"
	for _, args := range [][]string{
		{"infra", "estimate", "--plan", failed, "--prices", t.TempDir()},
		{"prices", "build", "--for-plan", failed, "--out", filepath.Join(t.TempDir(), "prices")},
		{"prices", "build", "--for-plan", failed, "--cache-key"},
	} {
		if code, stdout, stderr := execute(t, args...); code != 125 || stdout != "" || !strings.HasPrefix(stderr, want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", args[:2], code, stdout, stderr)
		}
	}
}

// TestResourcesThatSayTheSameShareALine gives the lines the instances of a
// block and resources of several blocks: each says the same as before, once,
// and names every resource, but for a note, which names three. A part priced on another resource keeps apart the
// blocks that price it, so no line mixes up which prices which.
func TestResourcesThatSayTheSameShareALine(t *testing.T) {
	left := func(address string, parts ...estimate.LeftOut) estimate.Resource {
		return estimate.Resource{Address: address, LeftOut: parts}
	}
	egress := estimate.LeftOut{Component: "internet egress", Reason: "internet_egress_gb is not set"}
	free := estimate.LeftOut{Component: "free tier", Reason: "AWS gives 5 GB.", Note: true}
	support := estimate.LeftOut{Component: "a and b", Parts: []string{"a", "b"}, Reason: "engine_version decides"}
	on := func(address string) estimate.LeftOut {
		return estimate.LeftOut{Component: "instances", Reason: "Priced there.", Elsewhere: true, On: address}
	}
	for name, c := range map[string]struct {
		resources []estimate.Resource
		want      []string
	}{
		"one resource": {
			[]estimate.Resource{left("aws_nat_gateway.a", egress, free)},
			[]string{"aws_nat_gateway.a, internet egress, is left out: internet_egress_gb is not set", "aws_nat_gateway.a, note on free tier: AWS gives 5 GB."},
		},
		"one instance of a block": {
			[]estimate.Resource{left(`aws_nat_gateway.a["x"]`, egress)},
			[]string{`aws_nat_gateway.a["x"], internet egress, is left out: internet_egress_gb is not set`},
		},
		"the instances of a block": {
			[]estimate.Resource{left("module.m[0].aws_nat_gateway.a[0]", egress), left("module.m[1].aws_nat_gateway.a[0]", egress)},
			[]string{"module.m[*].aws_nat_gateway.a[*] (2), internet egress, is left out: internet_egress_gb is not set"},
		},
		"several blocks": {
			[]estimate.Resource{left("aws_a.x[0]", egress, free, support), left("aws_a.x[1]", egress), left("aws_b.y", egress, free, support), left("aws_c.z", egress)},
			[]string{
				"internet egress of 4 resources, left out: internet_egress_gb is not set. The resources are aws_a.x[*] (2), aws_b.y and aws_c.z",
				"note on free tier of 2 resources: AWS gives 5 GB. The resources are aws_a.x[0] and aws_b.y",
				"a and b of 2 resources, left out: engine_version decides. The resources are aws_a.x[0] and aws_b.y",
			},
		},
		"a note on more than three blocks": {
			[]estimate.Resource{left("aws_a.x[0]", free, egress), left("aws_a.x[1]", free), left("aws_b.y", free, egress), left("aws_c.z", free, egress), left("aws_d.w", free, egress)},
			[]string{
				"note on free tier of 5 resources: AWS gives 5 GB. The first are aws_a.x[*] (2), aws_b.y and aws_c.z",
				"internet egress of 4 resources, left out: internet_egress_gb is not set. The resources are aws_a.x[0], aws_b.y, aws_c.z and aws_d.w",
			},
		},
		"another reason": {
			[]estimate.Resource{left("aws_a.x", egress), left("aws_b.y", estimate.LeftOut{Component: "internet egress", Reason: "no price"})},
			[]string{"aws_a.x, internet egress, is left out: internet_egress_gb is not set", "aws_b.y, internet egress, is left out: no price"},
		},
		"parts priced on other resources": {
			[]estimate.Resource{left("aws_t.a[0]", on("aws_g.a[0]")), left("aws_t.a[1]", on("aws_g.a[1]")), left("aws_t.b", on("aws_g.b"))},
			[]string{"aws_t.a[*] (2), instances, is priced on aws_g.a[*] (2): Priced there.", "aws_t.b, instances, is priced on aws_g.b: Priced there."},
		},
		"no price at all": {
			[]estimate.Resource{{Address: "aws_q.a", Unsupported: "no mapping prices aws_q yet"}, {Address: "aws_q.b", Unsupported: "no mapping prices aws_q yet"}},
			[]string{"2 resources are not priced: no mapping prices aws_q yet. The resources are aws_q.a and aws_q.b"},
		},
	} {
		var stderr bytes.Buffer
		sayLeftOut(&stderr, &estimate.Result{Resources: c.resources})
		if want := "costroid: " + strings.Join(c.want, "\ncostroid: ") + "\n"; stderr.String() != want {
			t.Errorf("%s:\n%swant\n%s", name, stderr.String(), want)
		}
	}
}

// TestTheTableExplainsTheQualitiesItHolds reads the line under the figure.
func TestTheTableExplainsTheQualitiesItHolds(t *testing.T) {
	table := func(qualities ...mapping.Quality) string {
		var resource estimate.Resource
		for _, quality := range qualities {
			resource.After = append(resource.After, estimate.Priced{Quality: quality})
		}
		var out bytes.Buffer
		sayQualities(&out, &estimate.Result{Resources: []estimate.Resource{resource}})
		return out.String()
	}
	const complete, assumed, defaulted = "complete: the plan states every value", "assumed_usage: a quantity comes from the usage file or from a stated assumption", "defaulted_attribute: the plan does not know a value until apply, or the change takes it out, so a stated default stands in"
	for name, c := range map[string]struct{ got, want string }{
		"nothing priced": {table(), ""},
		"all complete":   {table(mapping.Complete, mapping.Complete), ""},
		"one word":       {table(mapping.AssumedUsage), "QUALITY " + assumed + ".\n"},
		"all three":      {table(mapping.DefaultedAttribute, mapping.Complete, mapping.AssumedUsage), "QUALITY " + complete + "; " + assumed + "; " + defaulted + ".\n"},
	} {
		if c.got != c.want {
			t.Errorf("%s: %q, want %q", name, c.got, c.want)
		}
	}
}

// TestAPartPricedElsewhereIsSaidAndNotCountedAsLeftOut estimates the
// sole-tenant golden: the VM's vCPUs and memory, priced on its node group,
// and the node template's nodes are said to be priced elsewhere, in the table
// and on stderr, and the count of parts left out holds only the VM's data
// transfer and the nodes a group adds as it scales.
func TestAPartPricedElsewhereIsSaidAndNotCountedAsLeftOut(t *testing.T) {
	bundle, plan := estimatetest.Bundle(t), goldenPlan(t, "gce-sole-tenant")
	t.Chdir(t.TempDir())
	code, stdout, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--at", "2026-12-15T12:00:00Z")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{
		"google_compute_node_template.dedicated  nodes",
		"priced elsewhere\n",
		"3 parts are left out, and no figure here holds their cost: stderr names each.",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("no %q in:\n%s", want, stdout)
		}
	}
	for _, want := range []string{
		"costroid: google_compute_instance.tenant, sole tenant node, is priced on another resource: An instance on a sole-tenant node is billed through the node",
		"costroid: nodes of 3 resources, priced on another resource: A node template costs nothing by itself. The nodes made from it are priced on the google_compute_node_group that names it. The resources are google_compute_node_template.dedicated, google_compute_node_template.israel and google_compute_node_template.israel_n1\n",
		"costroid: google_compute_instance.tenant, other data transfer, is left out: ",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("no %q in:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, " not priced: ") {
		t.Errorf("a resource is named as not priced:\n%s", stderr)
	}
}

// TestPricesOlderThanThePlanAreSaidOnStderrAndInTheComment holds the
// warning at 35 days and the stale line at 90, counted from the day the
// fixture bundle's price lists were read, 2026-12-15, and not from the day AWS
// published them, 2026-12-01.
func TestPricesOlderThanThePlanAreSaidOnStderrAndInTheComment(t *testing.T) {
	inPullRequest(t)
	bundle := estimatetest.Bundle(t)
	plan := readFile(t, goldenPlan(t, "minimal"))
	for _, tc := range []struct {
		stamp, stderr, comment string
	}{
		{"2026-12-15T12:00:00Z", "", ""},
		{"2027-01-19T12:00:00Z", "", ""},
		{"2027-01-20T12:00:00Z", "costroid: warning: the plan is priced from prices of 2026-12-15, 36 days before it. Build bundle ", "The prices are 36 days older than the plan."},
		{"2027-03-16T12:00:00Z", "costroid: warning: the prices are stale: the plan is priced from prices of 2026-12-15, 91 days before it. Build bundle ", "The prices are stale: they are 91 days older than the plan."},
	} {
		stamped := writeTemp(t, "plan.json", strings.Replace(plan, `"timestamp":"2026-12-15T12:00:00Z"`, `"timestamp":"`+tc.stamp+`"`, 1))
		out := agentRows(t)
		code, _, stderr := execute(t, "infra", "estimate", "--plan", stamped, "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--out", out)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", tc.stamp, code, stderr)
		}
		if said := strings.Contains(stderr, "days before it"); said != (tc.stderr != "") || tc.stderr != "" && !strings.Contains(stderr, tc.stderr) {
			t.Errorf("a plan of %s: stderr reads\n%s", tc.stamp, stderr)
		}
		code, comment, stderr := execute(t, "report", "--rows", out, "--preview")
		if code != 0 {
			t.Fatalf("report: exit %d: %s", code, stderr)
		}
		if said := strings.Contains(comment, "days older than the plan."); said != (tc.comment != "") || tc.comment != "" && !strings.Contains(comment, tc.comment) {
			t.Errorf("a plan of %s: the comment reads\n%s", tc.stamp, comment)
		}
	}
}

// TestGooglePricesOlderThanAWeekAreSaidWithTheCommandThatBuildsThem holds
// the warning at 7 days past the day the fixture bundle's Google prices were
// read, 2026-12-15: it names that day and the build that reads them again.
// A plan priced from none of the bundle's Google prices gets no warning.
func TestGooglePricesOlderThanAWeekAreSaidWithTheCommandThatBuildsThem(t *testing.T) {
	// A bundle of Google's prices alone is built again with Google's
	// command; one of several providers', as --for-plan writes for a plan
	// of several, with the plan's, so it keeps the others' prices.
	alone := estimatetest.BundleOf(t, estimatetest.GoogleServices, estimatetest.GoogleRegions, nil, nil)
	mixed := estimatetest.Bundle(t)
	regions := slices.DeleteFunc(slices.Clone(estimatetest.GoogleRegions), func(region string) bool { return region == "global" })
	googleBuild := ", and Google may change a price any day. Build them again with COSTROID_GCP_API_KEY set: costroid prices build --provider google --region " +
		strings.Join(regions, ",") + " --service '" + strings.Join(estimatetest.GoogleServices, ",") + "' --out DIR\n"
	const planBuild = ", and Google may change a price any day. Build the bundle again with COSTROID_GCP_API_KEY set: costroid prices build --for-plan PLAN --out DIR\n"
	for stamp, late := range map[string]bool{"2026-12-15T12:00:00Z": false, "2026-12-22T12:00:00Z": false, "2026-12-23T12:00:00Z": true} {
		for _, c := range []struct{ golden, bundle, build string }{
			{"gce-minimal", alone, googleBuild}, {"gce-minimal", mixed, planBuild}, {"minimal", mixed, ""},
		} {
			want := ""
			if late && c.build != "" {
				want = "were read on 2026-12-15, 8 days before the plan" + c.build
			}
			plan := readFile(t, goldenPlan(t, c.golden))
			stamped := writeTemp(t, "plan.json", strings.Replace(plan, `"timestamp":"2026-12-15T12:00:00Z"`, `"timestamp":"`+stamp+`"`, 1))
			code, _, stderr := execute(t, "infra", "estimate", "--plan", stamped, "--prices", c.bundle, "--at", "2026-12-15T12:00:00Z")
			if code != 0 {
				t.Fatalf("%s %s: exit %d: %s", c.golden, stamp, code, stderr)
			}
			if said := strings.Contains(stderr, "costroid: warning: the Google prices of bundle "); said != (want != "") || !strings.Contains(stderr, want) {
				t.Errorf("%s of %s from %s: stderr reads\n%s", c.golden, stamp, c.bundle, stderr)
			}
		}
	}
}

func TestInfraEstimateWithOptionalAndNoPlanAddsNoRowsAndLeavesTheNote(t *testing.T) {
	bundle := estimatetest.Bundle(t)
	out := filepath.Join(t.TempDir(), "rows.jsonl")
	code, _, stderr := execute(t, "infra", "estimate", "--plan", filepath.Join(t.TempDir(), "plan.json"), "--prices", bundle, "--out", out, "--optional")
	if code != 0 || !strings.Contains(stderr, "the infrastructure estimate is not available: there is no plan at ") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("rows were written: %v", err)
	}
	if _, err := os.Stat(estimateNotePath(out)); err != nil {
		t.Errorf("no note: %v", err)
	}
}

// TestInfraEstimateNotesThePartsLeftOutForWantOfUsage estimates the
// lb-gateway golden, whose one gateway in subnets the plan does not make
// has no availability_zones, and finds its hours in the note with their
// unit price. A plan whose every resource is one no mapping prices leaves
// the note that none is priced, and so does one whose every part waits.
// --unavailable leaves the reason it names and reads no plan.
func TestInfraEstimateNotesThePartsLeftOutForWantOfUsage(t *testing.T) {
	bundle := estimatetest.Bundle(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "rows.jsonl")
	usage := filepath.Join(filepath.Dir(goldenPlan(t, "lb-gateway")), "usage.yaml")
	code, _, stderr := execute(t, "infra", "estimate", "--plan", goldenPlan(t, "lb-gateway"), "--prices", bundle, "--usage", usage, "--out", out)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	note, err := focusfile.ParseEstimateNote([]byte(readFile(t, estimateNotePath(out))))
	want := focusfile.MissingPart{Resource: "aws_lb.unstated", Part: "hours", Key: "availability_zones", Currency: "USD", UnitPrice: "0.015", Unit: "Hours"}
	if err != nil || len(note.Missing) != 1 || note.Missing[0] != want {
		t.Errorf("the note is %+v, %v", note, err)
	}

	unmapped := writeTemp(t, "plan.json", `{"format_version":"1.2","terraform_version":"1.17.3","resource_changes":[{"address":"aws_workspaces_workspace.logs","mode":"managed","type":"aws_workspaces_workspace","provider_name":"registry.terraform.io/hashicorp/aws","change":{"actions":["create"],"before":null,"after":{"bucket":"logs"},"after_unknown":{}}}],"configuration":{"provider_config":{"aws":{"name":"aws","expressions":{"region":{"constant_value":"eu-central-1"}}}}}}`)
	out = filepath.Join(t.TempDir(), "rows.jsonl")
	code, _, stderr = execute(t, "infra", "estimate", "--plan", unmapped, "--prices", bundle, "--out", out)
	if note, err := focusfile.ParseEstimateNote([]byte(readFile(t, estimateNotePath(out)))); code != 0 || err != nil || note.Reason != focusfile.ReasonNothingPriced {
		t.Errorf("a plan with nothing priced: exit %d, note %+v, %v: %s", code, note, err, stderr)
	}

	// Every resource of this one waits for a quantity, and the log names its key.
	out = filepath.Join(t.TempDir(), "rows.jsonl")
	code, _, stderr = execute(t, "infra", "estimate", "--plan", goldenPlan(t, "az-backup-minimal"), "--prices", bundle, "--out", out)
	if note, err := focusfile.ParseEstimateNote([]byte(readFile(t, estimateNotePath(out)))); code != 0 || err != nil || note.Reason != focusfile.ReasonNothingPriced ||
		!strings.Contains(note.Sentence(), "waits for a quantity that the plan does not hold") || !strings.Contains(stderr, "protected_gb is not set in the usage file") {
		t.Errorf("a plan that waits for a quantity: exit %d, note %+v, %v: %s", code, note, err, stderr)
	} else if keys := missingKeys(note); !slices.Equal(keys, []string{"protected_gb", "protected_gb", "backup_gb", "snapshot_gb"}) {
		t.Errorf("the note names the keys %q", keys)
	}

	out = filepath.Join(t.TempDir(), "rows.jsonl")
	code, _, stderr = execute(t, "infra", "estimate", "--unavailable", focusfile.ReasonShowFailed, "--out", out)
	note, err = focusfile.ParseEstimateNote([]byte(readFile(t, estimateNotePath(out))))
	if code != 0 || err != nil || note.Reason != focusfile.ReasonShowFailed ||
		!strings.Contains(stderr, "costroid: the infrastructure estimate is not available: "+note.Sentence()+". No rows were added to "+out) {
		t.Errorf("--unavailable: exit %d, note %+v, %v: %s", code, note, err, stderr)
	}
	for _, args := range [][]string{
		{"--unavailable", "because", "--out", out},
		{"--unavailable", focusfile.ReasonShowFailed},
		{"--unavailable", focusfile.ReasonShowFailed, "--out", out, "--plan", unmapped},
	} {
		if code, _, stderr := execute(t, append([]string{"infra", "estimate"}, args...)...); code != 2 {
			t.Errorf("%q: exit %d: %s", args, code, stderr)
		}
	}
}

// missingKeys are the usage keys that a note's parts wait for.
func missingKeys(note focusfile.EstimateNote) []string {
	keys := make([]string, len(note.Missing))
	for n, part := range note.Missing {
		keys[n] = part.Key
	}
	return keys
}

// TestAPlanOfFreeAndPayPerUseResourcesSaysSoInFewLines estimates a plan of
// two buckets no one stated the use of, beside free resources and one billed
// as part of another. The log counts the free ones by type and names each
// bucket's usage keys on one line, the rows hold one row at zero, and the
// note counts the two buckets. With one bucket alone the note names its
// parts, and with none the note says nothing is priced. The lines are the
// ones docs/infrastructure.md shows.
func TestAPlanOfFreeAndPayPerUseResourcesSaysSoInFewLines(t *testing.T) {
	bundle := estimatetest.Bundle(t)
	resource := func(kind, name, after string) string {
		return `{"address":"` + kind + "." + name + `","mode":"managed","type":"` + kind + `","provider_name":"registry.terraform.io/hashicorp/google","change":{"actions":["create"],"before":null,"after":` + after + `,"after_unknown":{}}}`
	}
	run := func(resources ...string) (table, stderr, rows string, note focusfile.EstimateNote) {
		t.Helper()
		p := writeTemp(t, "plan.json", `{"format_version":"1.2","terraform_version":"1.17.3","resource_changes":[`+strings.Join(resources, ",")+`]}`)
		out := filepath.Join(t.TempDir(), "rows.jsonl")
		code, table, _ := execute(t, "infra", "estimate", "--plan", p, "--prices", bundle)
		if code != 0 {
			t.Fatalf("exit %d", code)
		}
		if code, _, stderr = execute(t, "infra", "estimate", "--plan", p, "--prices", bundle, "--out", out); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		note, err := focusfile.ParseEstimateNote([]byte(readFile(t, estimateNotePath(out))))
		if err != nil {
			t.Fatal(err)
		}
		written, err := os.ReadFile(out)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return table, stderr, string(written), note
	}
	bucket := `{"location":"EUROPE-WEST3","storage_class":"STANDARD"}`
	free := []string{
		resource("google_service_account", "a", `{}`), resource("google_service_account", "b", `{}`),
		resource("google_project_service", "run", `{}`), resource("google_storage_bucket_iam_member", "a", `{}`),
	}

	table, stderr, rows, note := run(append(free, resource("google_storage_bucket", "a", bucket), resource("google_storage_bucket", "b", bucket))...)
	var lines []string
	for _, block := range docstest.Blocks(t, repositoryRoot) {
		if block.Page == "docs/priced-resources.md" && block.Heading == "What the estimate prices" && block.Language == "text" {
			lines = append(lines, strings.Split(strings.TrimSpace(block.Body), "\n")...)
		}
	}
	if len(lines) != 3 {
		t.Errorf("docs/priced-resources.md shows %d lines of such a plan, want 3", len(lines))
	}
	for _, line := range lines {
		if strings.Count(stderr, line+"\n") != 1 {
			t.Errorf("docs/priced-resources.md shows %q, and stderr reads:\n%s", line, stderr)
		}
	}
	if strings.Contains(stderr, "is not priced") || strings.Contains(stderr, "storage_gb is not set") {
		t.Errorf("stderr says a part twice, or that a free resource has no price:\n%s", stderr)
	}
	if n := strings.Count(table, "fixed monthly charge"); n != 2 {
		t.Errorf("the table states %d fixed monthly charges, want 2:\n%s", n, table)
	}
	if strings.Count(rows, "\n") != 1 || !strings.Contains(rows, `"SkuMeter":"fixed monthly charge"`) || !strings.Contains(rows, "unmatched resources 0 of 6") {
		t.Errorf("the rows are:\n%s", rows)
	}
	if note.Reason != "" || note.ByUse != 2 || len(note.Missing) != 0 {
		t.Errorf("the note of two buckets is %+v", note)
	}

	if _, _, _, note = run(append(free, resource("google_storage_bucket", "a", bucket))...); note.ByUse != 0 || len(note.Missing) != 3 || note.Missing[0].Key != "storage_gb" {
		t.Errorf("the note of one bucket is %+v", note)
	}
	if note.Free != 3 || note.PartOf != 1 || !strings.Contains(table, "\n"+note.NoCharge()+"\n") {
		t.Errorf("the note counts %d free and %d of another, and the table reads:\n%s", note.Free, note.PartOf, table)
	}
	if _, _, rows, note = run(free...); strings.Count(rows, "\n") != 1 || !strings.Contains(rows, `; prior monthly cost 0; monthly change 0; unmatched resources 0 of 4"`) || note.Reason != "" || note.Free != 3 || note.PartOf != 1 {
		t.Errorf("a plan of free resources: note %+v, rows:\n%s", note, rows)
	}
	if _, _, rows, note = run(append(free, resource("google_unknown_thing", "a", "{}"))...); rows != "" || note.Reason != focusfile.ReasonNothingPriced || note.Free != 3 || note.PartOf != 1 {
		t.Errorf("a plan of free resources and one nobody knows: note %+v, rows:\n%s", note, rows)
	}
}

// TestAPlanThatCostsNothingIsAnEstimateOfZero prices plans whose every resource
// is known to cost nothing, and one with no resource at all, with a bundle and
// without: each adds one row at zero, and a row that needed no bundle names
// none. The comment then holds a whole plan to its limits.
func TestAPlanThatCostsNothingIsAnEstimateOfZero(t *testing.T) {
	free := writeTemp(t, "free.json", `{"format_version":"1.2","terraform_version":"1.17.3","resource_changes":[{"address":"aws_iam_role.one","mode":"managed","type":"aws_iam_role","provider_name":"registry.terraform.io/hashicorp/aws","change":{"actions":["create"],"before":null,"after":{},"after_unknown":{}}}]}`)
	empty := writeTemp(t, "empty.json", `{"format_version":"1.2","terraform_version":"1.17.3","planned_values":{"root_module":{}}}`)
	for name, c := range map[string]struct {
		plan, prices, describes string
		bundle                  bool
	}{
		"with a bundle": {free, estimatetest.Bundle(t), "resource name aws_iam_role.one; project iam; Estimated from price bundle ", true},
		"with none":     {free, filepath.Join(t.TempDir(), "none"), "resource name aws_iam_role.one; project iam; prior monthly cost 0; monthly change 0; unmatched resources 0 of 1", false},
		"no resource":   {empty, filepath.Join(t.TempDir(), "none"), "project iam; prior monthly cost 0; monthly change 0", false},
	} {
		rows := filepath.Join(t.TempDir(), "rows.jsonl")
		code, _, stderr := execute(t, "infra", "estimate", "--plan", c.plan, "--prices", c.prices, "--project", "iam", "--out", rows)
		if code != 0 || !strings.Contains(stderr, "costroid: no resource of "+c.plan+" has a charge of its own, so the estimate is zero. Its one row was added to "+rows+"\n") {
			t.Errorf("%s: exit %d: %s", name, code, stderr)
		}
		if code, stdout, stderr := execute(t, "infra", "estimate", "--plan", c.plan, "--prices", c.prices); !c.bundle && (code != 0 || !strings.HasPrefix(stdout, "No resource of plan "+c.plan+" has a charge of its own, so the estimate is zero.\n")) {
			t.Errorf("%s: the table: exit %d, %s%s", name, code, stdout, stderr)
		}
		row := readFile(t, rows)
		if strings.Count(row, "\n") != 1 || !strings.Contains(row, `"ChargeDescription":"`+c.describes) || !strings.Contains(row, `"ListCost":"0"`) ||
			strings.Contains(row, "costroid/price_bundle") != c.bundle || strings.Contains(row, "costroid/estimate_quality") != c.bundle {
			t.Errorf("%s: the rows are %s", name, row)
		}
		if comment, _ := previewed(t, rows); !strings.Contains(comment, "Infrastructure, estimated: the change does not move the month, USD 0.00 for ") {
			t.Errorf("%s: the comment reads\n%s", name, comment)
		}
	}
}

// TestAPlanThatNeedsNoPriceIsEstimatedWithoutABundle runs the two commands
// docs/infrastructure.md pairs on a plan of a free resource and one no
// mapping prices: the build writes no bundle, and the estimate says so and
// exits 0, whether the directory is absent or empty. A plan that needs prices
// still ends with 125, and so does a directory whose CURRENT names a bundle
// that is not there.
func TestAPlanThatNeedsNoPriceIsEstimatedWithoutABundle(t *testing.T) {
	plan := writeTemp(t, "plan.json", `{"format_version":"1.2","terraform_version":"1.17.3","resource_changes":[`+
		`{"address":"azurerm_resource_group.main","mode":"managed","type":"azurerm_resource_group","provider_name":"registry.terraform.io/hashicorp/azurerm","change":{"actions":["create"],"before":null,"after":{"location":"westeurope"},"after_unknown":{}}},`+
		`{"address":"aws_workspaces_workspace.logs","mode":"managed","type":"aws_workspaces_workspace","provider_name":"registry.terraform.io/hashicorp/aws","change":{"actions":["create"],"before":null,"after":{},"after_unknown":{}}}]}`)
	dir := t.TempDir()
	built, empty, broken := filepath.Join(dir, "prices"), filepath.Join(dir, "empty"), filepath.Join(dir, "broken")
	for _, made := range []string{empty, broken} {
		if err := os.Mkdir(made, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(broken, prices.CurrentFile), []byte("0123456789abcdef\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := execute(t, "prices", "build", "--for-plan", plan, "--out", built); code != 0 {
		t.Fatalf("the build: exit %d: %s", code, stderr)
	}
	for _, bundle := range []string{built, empty} {
		code, stdout, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle)
		if code != 0 || stdout != "No resource of plan "+plan+" needs a price, so there is no monthly figure.\n1 resource is known and has no charge of its own: it is free.\n" ||
			!strings.Contains(stderr, "costroid: 1 resource is free by the provider's own pages: 1 azurerm_resource_group\n") ||
			!strings.Contains(stderr, "costroid: aws_workspaces_workspace.logs is not priced: no mapping prices aws_workspaces_workspace of hashicorp/aws yet\n") || strings.Contains(stderr, "unsigned") {
			t.Errorf("%s: exit %d, stdout %q, stderr:\n%s", bundle, code, stdout, stderr)
		}
		out := filepath.Join(t.TempDir(), "rows.jsonl")
		code, stdout, stderr = execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--out", out)
		note, err := focusfile.ParseEstimateNote([]byte(readFile(t, estimateNotePath(out))))
		if code != 0 || stdout != "" || err != nil || note.Reason != focusfile.ReasonNothingPriced || !strings.Contains(stderr, note.Sentence()+". No rows were added to "+out+"\n") {
			t.Errorf("%s with --out: exit %d, note %+v, %v, stderr:\n%s", bundle, code, note, err, stderr)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("%s: rows were written: %v", bundle, err)
		}
	}
	for _, c := range [][2]string{{plan, broken}, {goldenPlan(t, "minimal"), built}, {goldenPlan(t, "minimal"), empty}} {
		if code, stdout, stderr := execute(t, "infra", "estimate", "--plan", c[0], "--prices", c[1]); code != 125 || stdout != "" || !strings.Contains(stderr, "costroid: prices "+c[1]+": ") {
			t.Errorf("%s with %s: exit %d, stdout %q, stderr:\n%s", c[0], c[1], code, stdout, stderr)
		}
	}
}

func TestInfraEstimateRefusesAUsageKeyNoMappingReads(t *testing.T) {
	bundle := estimatetest.Bundle(t)
	usage := writeTemp(t, "costroid-usage.yaml", "version: 1\nresources:\n  aws_instance:\n    monthly_hours: 100\n")
	code, _, stderr := execute(t, "infra", "estimate", "--plan", goldenPlan(t, "minimal"), "--prices", bundle, "--usage", usage)
	if code == 0 || !strings.Contains(stderr, "the usage file's aws_instance states monthly_hours, which the mapping of aws_instance does not read") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	missing := filepath.Join(t.TempDir(), "costroid-usage.yaml")
	code, _, stderr = execute(t, "infra", "estimate", "--plan", goldenPlan(t, "minimal"), "--prices", bundle, "--usage", missing)
	if code == 0 || !strings.Contains(stderr, "usage file: ") {
		t.Errorf("a usage file --usage names and that is not there: exit %d: %s", code, stderr)
	}
}

// TestTheInfrastructurePageUsageFileAndCommandsHold holds the usage files of
// the infrastructure pages to the reader and the mappings, and its infra estimate line to the flags, so
// neither goes stale.
func TestTheInfrastructurePageUsageFileAndCommandsHold(t *testing.T) {
	var page string
	for _, name := range []string{"infrastructure.md", "priced-resources.md", "usage-file.md"} {
		page += readFile(t, filepath.Join(repositoryRoot, "docs", name))
	}
	var usages, lines int
	for _, block := range docsCodeBlock.FindAllStringSubmatch(page, -1) {
		text := block[1]
		if strings.HasPrefix(text, "version: 1\nresources:") {
			usages++
			path := writeTemp(t, "costroid-usage.yaml", text)
			code, _, stderr := execute(t, "infra", "estimate", "--plan", goldenPlan(t, "minimal"), "--prices", estimatetest.Bundle(t), "--usage", path)
			if code != 0 {
				t.Errorf("the page's usage file: exit %d: %s", code, stderr)
			}
		}
		for _, line := range strings.Split(text, "\n") {
			if !strings.HasPrefix(line, "costroid infra estimate ") {
				continue
			}
			lines++
			set := flag.NewFlagSet("infra estimate", flag.ContinueOnError)
			set.SetOutput(io.Discard)
			for _, name := range []string{"plan", "prices", "out", "usage", "at", "trust-key", "source", "project", "billing-account", "tag", "focus-profile", "unavailable"} {
				set.String(name, "", "")
			}
			set.Bool("optional", false, "")
			set.Bool("replace", false, "")
			if err := set.Parse(strings.Fields(line)[3:]); err != nil || set.NArg() > 0 {
				t.Errorf("%q: %v", line, err)
			}
		}
	}
	if usages != 10 || lines == 0 {
		t.Errorf("the pages show %d usage files and %d infra estimate lines", usages, lines)
	}
}

// TestTheInfraHelpKeepsItsTablesAndNamesOnlyWhatTheCommandReads holds the
// qualities and the usage file's example as the page lays them out, and
// leaves out a flag the command refuses and a usage key no mapping reads.
func TestTheInfraHelpKeepsItsTablesAndNamesOnlyWhatTheCommandReads(t *testing.T) {
	code, stdout, stderr := execute(t, "help", "infra")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{
		"\n  complete             every value came from the plan\n",
		"\n  defaulted_attribute  the plan does not know a value until apply, and the\n",
		"\n    version: 1\n    resources:\n      aws_nat_gateway:\n        data_processed_gb: 500\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("no %q in:\n%s", want, stdout)
		}
	}
	for _, refused := range []string{"--credential", "COSTROID_CREDENTIAL", "hours a month", "unsupported "} {
		if strings.Contains(stdout, refused) {
			t.Errorf("the help names %q:\n%s", refused, stdout)
		}
	}
}

// TestExportLeavesTheEstimateTagsOut sends an infra estimate's rows, beside
// the agent's, by integration/v0.7. Its tag set
// defines neither costroid/estimate_quality nor costroid/price_bundle, so no
// row goes with either, every other tag goes as the row states it, and export
// says how many rows lost each.
func TestExportLeavesTheEstimateTagsOut(t *testing.T) {
	out := agentRows(t)
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", goldenPlan(t, "typical"), "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z", "--out", out); code != 0 {
		t.Fatalf("infra estimate: exit %d: %s", code, stderr)
	}
	estimated := 0
	for _, row := range readRows(t, out) {
		if tags, _ := row["Tags"].(map[string]any); tags[focus.TagEstimateQuality] != nil {
			estimated++
		}
	}
	if estimated == 0 {
		t.Fatal("the estimate wrote no row with its quality")
	}
	stub := newPlatformStub(t, http.StatusAccepted, `{"batch_id":"903114-16873409921-1","status":"accepted"}`)
	stub.states = speaksBefore10()
	code, stderr := exportBy(t, stub, pullRequestRun(stub), "--rows", out)
	if code != 0 || len(stub.exports) != 1 {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
	bases := 0
	for index, tags := range sentTags(t, stub.bodies[0]) {
		for _, key := range []string{focus.TagEstimateQuality, focus.TagPriceBundle} {
			if _, sent := tags[key]; sent {
				t.Errorf("row %d went with %s", index+1, key)
			}
		}
		if tags[focus.TagCostBasis] == "estimate" {
			bases++
		}
	}
	if bases != estimated {
		t.Errorf("%d estimate rows went, of %d", bases, estimated)
	}
	for _, key := range []string{focus.TagEstimateQuality, focus.TagPriceBundle} {
		line := fmt.Sprintf("costroid: the batch leaves %s out of %d rows: integration %s does not define it\n", key, estimated, contractV07.Version)
		if !strings.Contains(stderr, line) {
			t.Errorf("stderr lacks %q:\n%s", line, stderr)
		}
	}
}

// TestExportStatesStandardForASpotRow sends the rows of a plan whose worker
// runs on Spot by integration/v0.7. Its row
// contract fixes PricingCategory as Standard, so each Dynamic row goes as
// Standard, its ChargeDescription still says the day its price was read,
// and export says how many rows it restated.
func TestExportStatesStandardForASpotRow(t *testing.T) {
	out := agentRows(t)
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", goldenPlan(t, "gce-typical"), "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z", "--out", out); code != 0 {
		t.Fatalf("infra estimate: exit %d: %s", code, stderr)
	}
	dynamic := 0
	for _, row := range readRows(t, out) {
		if row["PricingCategory"] == focus.PricingDynamic {
			dynamic++
		}
	}
	if dynamic == 0 {
		t.Fatal("the estimate wrote no Dynamic row")
	}
	stub := newPlatformStub(t, http.StatusAccepted, `{"batch_id":"903114-16873409921-1","status":"accepted"}`)
	stub.states = speaksBefore10()
	code, stderr := exportBy(t, stub, pullRequestRun(stub), "--rows", out)
	if code != 0 || len(stub.exports) != 1 {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
	records, err := csv.NewReader(bytes.NewReader(stub.bodies[0])).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	category, description := slices.Index(records[0], "PricingCategory"), slices.Index(records[0], "ChargeDescription")
	spot := 0
	for n, record := range records[1:] {
		if record[category] != focus.PricingStandard {
			t.Errorf("row %d went as %s", n+1, record[category])
		}
		if strings.Contains(record[description], "Spot price read on 2026-12-15") {
			spot++
		}
	}
	if spot != dynamic {
		t.Errorf("%d rows went saying when their Spot price was read, of %d", spot, dynamic)
	}
	line := fmt.Sprintf("costroid: the batch states PricingCategory Standard for %d rows that read Dynamic: integration %s does not define Dynamic\n", dynamic, contractV07.Version)
	if !strings.Contains(stderr, line) {
		t.Errorf("stderr lacks %q:\n%s", line, stderr)
	}
}

// TestTheCommandForAMissingPlanEmptiesNoFile holds what a missing plan and a
// saved plan answer. The shell empties the file after > before it runs the
// command, so no command names one file on both sides, whatever the plan is
// called.
func TestTheCommandForAMissingPlanEmptiesNoFile(t *testing.T) {
	const skip = ", or pass --optional where that step can be skipped"
	t.Chdir(t.TempDir())
	writeFile(t, filepath.Join("infra", "main.tf"), onAWS)
	saved := "PK\x03\x04 a saved plan"
	for path, want := range map[string]string{
		"plan.json":        "save one with terraform plan -out=plan.bin, write its JSON with terraform show -json plan.bin > plan.json" + skip,
		"plan.bin":         "save one with terraform plan -out=plan.bin, write its JSON with terraform show -json plan.bin > plan.json, and name plan.json" + skip,
		"tfplan":           "save one with terraform plan -out=tfplan, write its JSON with terraform show -json tfplan > tfplan.json, and name tfplan.json" + skip,
		"infra/plan.JSON":  "save one with terraform -chdir=infra plan -out=plan.bin, write its JSON with terraform -chdir=infra show -json plan.bin > infra/plan.JSON" + skip,
		"infra/a plan.bin": "save one with terraform -chdir=infra plan '-out=a plan.bin', write its JSON with terraform -chdir=infra show -json 'a plan.bin' > 'infra/a plan.json', and name infra/a plan.json" + skip,
	} {
		code, _, stderr := execute(t, "infra", "estimate", "--plan", path)
		if code == 0 || !strings.Contains(stderr, "costroid: plan "+path+" does not exist: "+want+"\n") {
			t.Errorf("%s: exit %d, want %q:\n%s", path, code, want, stderr)
		}
		for line := range strings.Lines(stderr) {
			if command, rest, found := strings.Cut(line, " > "); found {
				if to := strings.TrimRight(strings.Fields(rest)[0], ",\n"); strings.HasSuffix(command, " "+to) {
					t.Errorf("%s: the command reads and empties %s: %s", path, to, line)
				}
			}
		}
	}
	for path, want := range map[string]string{
		"plan.bin":        "terraform show -json plan.bin > plan.json, then name plan.json\n",
		"named.json":      "terraform show -json named.json > show.json, then name show.json\n",
		"infra/plan.json": "terraform -chdir=infra show -json plan.json > infra/show.json, then name infra/show.json\n",
		"show.json":       "terraform show -json show.json > plan.json, then name plan.json\n",
	} {
		writeFile(t, path, saved)
		for _, command := range []string{"estimate", "usage"} {
			code, _, stderr := execute(t, "infra", command, "--plan", path)
			if want := "plan " + path + " is the saved plan itself, and this command reads its JSON: " + want; code == 0 || !strings.Contains(stderr, want) {
				t.Errorf("infra %s of a saved plan: exit %d, want %q:\n%s", command, code, want, stderr)
			}
		}
	}
	writeFile(t, "old.json", "{}")
	code, _, stderr := execute(t, "infra", "estimate", "--plan", "old.bin")
	if want := "plan old.bin does not exist, and old.json does: name that one" + skip + "\n"; code == 0 || !strings.Contains(stderr, want) {
		t.Errorf("the JSON alone: exit %d, want %q:\n%s", code, want, stderr)
	}
	if got := readFile(t, "plan.bin"); got != saved {
		t.Errorf("the saved plan holds %q", got)
	}
}

// TestAPlanThatLosesEveryPriceIsTold moves the one server group of a plan to a
// type with no price. The estimate writes no row, so no limit and no ledger
// reads a cost, and the comment and costroid policy say what stood before the
// change, as the guide shows it.
func TestAPlanThatLosesEveryPriceIsTold(t *testing.T) {
	directory := t.TempDir()
	rows := filepath.Join(directory, "rows.jsonl")
	code, _, stderr := execute(t, "infra", "estimate", "--plan", runningPlan(t, "asg-minimal", "aws_launch_template.web"), "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z", "--out", rows)
	if data, err := os.ReadFile(rows); err == nil && len(data) > 0 {
		t.Errorf("the rows file holds %s", data)
	}
	if code != 0 || !strings.Contains(stderr, "No rows were added to") {
		t.Errorf("exit %d, or the log does not say that no row was added:\n%s", code, stderr)
	}
	writeFile(t, rows, "")
	comment, _ := previewed(t, rows)
	shown := docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/policy.md", Heading: "Nothing has a price after the change", Language: "markdown"})
	for _, line := range strings.Split(strings.TrimSpace(shown[0]), "\n") {
		if !strings.Contains(comment, "\n"+line+"\n") {
			t.Errorf("the guide shows %q, and the comment does not:\n%s", line, comment)
		}
	}
	config := writeTemp(t, "costroid.yml", "policy:\n  infrastructure_increase:\n    amount: 1\n    currency: USD\n")
	code, verdict, stderr := execute(t, "policy", "--rows", rows, "--config", config)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"the rows hold no infrastructure estimate, so the rule did not run", "USD 148.80 a month for 2026-12 stood before the change"} {
		if !strings.Contains(verdict, want) {
			t.Errorf("costroid policy does not say %q:\n%s", want, verdict)
		}
	}
}
