package comment

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/opportunity"
	"github.com/Costroid/costroid/internal/policy"
)

// ofProject is the sample estimate's row of a resource of a project, and of no
// project when the name is empty.
func ofProject(t *testing.T, project, change string) string {
	t.Helper()
	notes := "resource name aws_instance.web"
	if project != "" {
		notes += "; project " + project
	}
	line := hcpEstimateLines(t, "USD")
	from := strings.Index(line, `"ChargeDescription":"`) + len(`"ChargeDescription":"`)
	return line[:from] + notes + "; prior monthly cost 10; monthly change " + change + line[from+strings.Index(line[from:], `"`):]
}

// projectStates are reports of a workflow that prices projects: of two that
// hold the same addresses, with parts left out, parts with no price, cheaper
// settings in each, of the same two with opportunities, and of a commit that
// leaves none to plan.
func projectStates(t *testing.T) map[string]Input {
	t.Helper()
	const held = "policy:\n  infrastructure_increase:\n    amount: \"200\"\n    currency: USD\n"
	several := noAgentInput(t, ofProject(t, "network", "2")+strings.Replace(ofProject(t, "live/shop staging", "5"), "monthly change 5", "monthly change 5; changed parts with no price 2", 1), held, insidePeriod)
	left := func(project string) []focusfile.MissingPart {
		return []focusfile.MissingPart{{Project: project, Resource: "aws_nat_gateway.main", Part: "data processed", Key: "data_processed_gb", Currency: "USD", UnitPrice: "0.052", Unit: "GB"}}
	}
	unpriced := func(project, part string) focusfile.UnpricedPart {
		return focusfile.UnpricedPart{Project: project, Resource: "aws_instance.web", Part: part}
	}
	note := focusfile.LeftOut(focusfile.DefaultSource, left("network"), 0).With(
		focusfile.LeftOut(focusfile.DefaultSource, left("live/shop staging"), 0).WithUnpriced([]focusfile.UnpricedPart{unpriced("network", "root volume"), unpriced("live/shop staging", "")}))
	several.EstimateNote = &note

	var notes opportunity.Notes
	for _, project := range []string{"network", "live/shop staging"} {
		of := noteOf(map[string]opportunity.Waste{ordersDB: {Change: opportunity.Ended}, billingDB: {Change: opportunity.Kept}})
		of.Project = project
		of.Cheaper = &opportunity.CheaperNote{Offers: []opportunity.CheaperOffer{
			cheaperOffer("aws_launch_template.web", "launch_template_previous_generation", "instance_type", "m4.large", "m5.large", "12.4"),
		}}
		notes = append(notes, of)
	}
	several.CheaperSettings = notes.CheaperSettings(carriedRules(t), func(string) bool { return false })
	named := noAgentInput(t, ofProject(t, "network", "2")+ofProject(t, "live/shop staging", "5"), held, insidePeriod)
	named.Opportunities = notes.Read(opportunity.List{ReadAt: "2026-12-21T20:40:11Z", Matches: []opportunity.Match{
		answerOf(extended, supported+" (USD)", supported, ordersDB), answerOf(idle, "Idle databases (USD)", "Idle databases", billingDB),
	}})
	if several.CheaperSettings == nil || len(several.CheaperSettings.Entries) != 2 || len(named.Opportunities.Entries) != 4 {
		t.Fatalf("the notes give %+v and %+v", several.CheaperSettings, named.Opportunities)
	}

	none := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonNoProject)
	nothing := noAgentInput(t, "", held, insidePeriod)
	nothing.EstimateNote = &none
	beside := realInput(t)
	beside.EstimateNote = &none
	return map[string]Input{
		"projects-several": several, "projects-several-withheld": withheld(several), "projects-several-opportunities": named,
		"projects-none": nothing.WithNothingPlanned(true), "projects-none-with-an-agent": beside,
	}
}

// TestAReportOfProjectsIsWrittenAsV021 writes each state's object: it holds to
// the copied schema, is read and written again byte for byte, and each entry
// names its project.
func TestAReportOfProjectsIsWrittenAsV021(t *testing.T) {
	schema := compileSchemaFile(t, resultV021SchemaPath)
	for name, input := range projectStates(t) {
		input = whole(input)
		for copied, object := range copies(t, input) {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatal(err)
			}
			if name == "projects-several" && copied == "withheld comment copy" || name == "projects-several-withheld" && strings.HasSuffix(copied, "comment copy") {
				// A cheaper setting is an amount, so what is left names no resource.
				if block.Schema != schemaV020 || strings.Contains(object, "network") {
					t.Errorf("%s, %s: written as %s:\n%s", name, copied, block.Schema, object)
				}
				continue
			}
			if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV021 {
				t.Errorf("%s, %s: written as %s, which breaks result/v0.21: %v\n%s", name, copied, block.Schema, err, object)
			}
			if strings.HasPrefix(name, "projects-several") && strings.Count(object, `"project":"network"`)+strings.Count(object, `"project": "network"`) == 0 {
				t.Errorf("%s, %s: the entries name no project:\n%s", name, copied, object)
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
	}
}

// TestTheCommentNamesTheProjectBesideAResource reads what the comment says of
// two projects that hold the same addresses. One project, or none named, reads
// as it did before.
func TestTheCommentNamesTheProjectBesideAResource(t *testing.T) {
	states := projectStates(t)
	text := func(input Input) string {
		t.Helper()
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		people, _, _ := strings.Cut(body, "<summary>Machine")
		return people
	}
	body := text(states["projects-several"]) + text(states["projects-several-opportunities"])
	for _, line := range []string{
		"\n| Project | Resource | Service | Period | Amount | Monthly change | Basis |\n| --- | --- | --- | --- | --- | --- | --- |\n| `live/shop staging` | `aws_instance.web` |",
		"\n| `network` | `aws_instance.web` |",
		"\n- In `network`, `aws_nat_gateway.main`, data processed: `data_processed_gb`, at USD 0.052 per `GB`.\n- In `live/shop staging`, `aws_nat_gateway.main`, data processed:",
		"so the increase leaves them out: in `network`, `aws_instance.web`, root volume; and in `live/shop staging`, `aws_instance.web`.",
		"\nIn `network`, the instances made from `aws_launch_template.web` would together cost USD 12.40 a month less",
		"\nIn `live/shop staging`, the instances made from `aws_launch_template.web` would",
		"This change ends Extended Support on `" + ordersDB + "` in `live/shop staging` and `" + ordersDB + "` in `network`, which",
		"\nIn `network`, `" + billingDB + "` is named by the opportunity",
	} {
		if !strings.Contains(body, line) {
			t.Errorf("the comment does not say %q:\n%s", line, body)
		}
	}
	for name, projects := range map[string][2]string{"one project": {"network", "network"}, "one named": {"network", ""}, "none named": {}} {
		input := noAgentInput(t, ofProject(t, projects[0], "2")+ofProject(t, projects[1], "5"), "version: 1\n", insidePeriod)
		if body := text(input); strings.Contains(body, "network") || !strings.Contains(body, "\n| Resource | Service |") {
			t.Errorf("%s: the comment reads\n%s", name, body)
		}
	}
	mixed := noAgentInput(t, ofProject(t, "network", "2")+ofProject(t, "", "9")+ofProject(t, "shop", "5"), "version: 1\n", insidePeriod)
	if body := text(mixed); !strings.Contains(body, "\n| Not stated | `aws_instance.web` |") {
		t.Errorf("a row of no project beside two that are named:\n%s", body)
	}
}

// TestACommitWithNoProjectToPlanPasses holds who says that there is none: a
// check passes by the build system's own status of the plans, and never by the
// word of the job alone.
func TestACommitWithNoProjectToPlanPasses(t *testing.T) {
	none := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonNoProject)
	const budget, agents = "policy:\n  infrastructure_budget:\n    amount: 200\n    currency: USD\n  enforce: true\n", "policy:\n  run_budget_usd: 5\n  enforce: true\n"
	input := func(config string) Input {
		input := noAgentInput(t, "", config, afterPeriod)
		input.EstimateNote = &none
		return input
	}
	for name, c := range map[string]struct {
		input Input
		ended bool
		want  string
	}{
		"the status says so":             {input(budget), true, policy.Success},
		"the job says so":                {input(budget), false, policy.Neutral},
		"no limit is set":                {input("version: 1\n"), true, policy.Success},
		"an agent's rule":                {input(agents), true, policy.Success},
		"a costroid.yml that is invalid": {input("policy: 7\n"), true, policy.Neutral},
	} {
		got := c.input.WithNothingPlanned(c.ended)
		if !got.NothingPlanned() || got.Conclusion() != c.want {
			t.Errorf("%s: %s, want %s", name, got.Conclusion(), c.want)
		}
		const want = "No infrastructure estimate: no project of this change was planned at this commit, so there is nothing to price."
		if said := VerdictSentence(got); said != want {
			t.Errorf("%s: %s", name, said)
		}
	}
	failed := input(budget)
	why := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonPlanFailed)
	joined := none.With(why)
	failed.EstimateNote = &joined
	priced := input(budget)
	priced.Ledger.Infrastructure = noAgentInput(t, ofProject(t, "network", "2"), budget, afterPeriod).Ledger.Infrastructure
	for name, input := range map[string]Input{"a plan that failed": failed, "a project that was priced": priced} {
		if got := input.WithNothingPlanned(true); got.NothingPlanned() || got.Conclusion() != policy.Neutral || !slices.EqualFunc(got.Verdict.Results, input.Verdict.Results, func(a, b policy.Result) bool { return a.Rule == b.Rule }) {
			t.Errorf("%s: %s, %+v", name, got.Conclusion(), got.Verdict.Results)
		}
	}
}
