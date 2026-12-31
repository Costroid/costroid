package focusfile

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// TestAnEstimatesRowHoldsEachColumn writes a row whose every column has a value
// of its own, and one that states no more than its figure.
func TestAnEstimatesRowHoldsEachColumn(t *testing.T) {
	start, end := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	figure, text := decimal.MustParse("12.34"), func(s string) *string { return &s }
	got := Estimate{
		Figure: figure, Currency: "EUR", Start: start, End: end, Description: "about", BillingAccount: "payer", BillingAccountName: "Payer",
		SubAccount: "account", SubAccountName: "Account", Provider: "seller", Host: "host", InvoiceIssuer: "issuer",
		ServiceName: "name", ServiceCategory: "Compute", ServiceSubcategory: "Virtual Machines", SkuID: "sku", SkuMeter: "meter", SkuPriceID: "price",
		Region: "eu-west-1", RegionName: "Ireland", Tags: map[string]string{"a": "b"}, RowID: "row",
	}.Row()
	want := focus.Row{
		BillingAccountID: "payer", BillingAccountName: text("Payer"), BillingCurrency: "EUR", BillingPeriodStart: "2026-12-01T00:00:00Z", BillingPeriodEnd: "2027-01-01T00:00:00Z",
		ChargeCategory: "Usage", ChargeDescription: "about", ChargeFrequency: "Usage-Based", ChargePeriodStart: "2026-12-05T00:00:00Z", ChargePeriodEnd: "2026-12-06T00:00:00Z",
		ConsumedQuantity: decimal.FromInt(1), ConsumedUnit: "Estimate", ContractedCost: figure, ContractedUnitPrice: figure, ListCost: figure, ListUnitPrice: figure,
		HostProviderName: text("host"), InvoiceIssuerName: "issuer", PricingCategory: "Standard", PricingQuantity: decimal.FromInt(1), PricingUnit: "Estimate",
		RegionID: text("eu-west-1"), RegionName: text("Ireland"), ServiceCategory: "Compute", ServiceName: "name", ServiceProviderName: "seller", ServiceSubcategory: "Virtual Machines",
		SkuID: "sku", SkuMeter: "meter", SkuPriceID: "price", SubAccountID: text("account"), SubAccountName: text("Account"), Tags: map[string]string{"a": "b"}, RowID: "row",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the row is\n%+v, want\n%+v", got, want)
	}
	bare := Estimate{Figure: figure, Currency: "USD", Start: start, End: end, Region: "global", ServiceCategory: "no such category"}.Row()
	if bare.HostProviderName == nil || *bare.HostProviderName != notStated || bare.InvoiceIssuerName != notStated || bare.ServiceProviderName != notStated || bare.ServiceName != notStated ||
		bare.ServiceCategory != "Other" || !strings.HasPrefix(bare.ServiceSubcategory, otherCategory) || bare.SkuID != notStated || bare.SkuMeter != notStated || bare.SkuPriceID != notStated ||
		bare.BillingAccountID != notStated || bare.RegionID != nil || bare.RegionName != nil {
		t.Errorf("a row of a figure alone is %+v", bare)
	}
}

// TestTwoNotesCountsAreAdded joins two notes that each left something out, and
// adds up what neither had room to name.
func TestTwoNotesCountsAreAdded(t *testing.T) {
	one := EstimateNote{Estimate: partsLeftOut, Source: "a", NoteParts: NoteParts{
		ByUse: 1, Free: 20, PartOf: 300, More: 4, UnpricedChangesMore: 50, NoPriceMore: 60, HadPrice: 7, NoPriceWhole: 8,
		FromBill: []BillQuantities{{Month: "2026-11", Own: 0, Similar: 2}, {Month: "2026-10", Own: 5, Similar: 1}},
	}, Kubernetes: &Kubernetes{Deployments: []Deployment{{Name: "x"}}, More: 3}}
	two := EstimateNote{Estimate: partsLeftOut, Source: "a", NoteParts: NoteParts{
		ByUse: 2, Free: 30, PartOf: 400, More: 5, UnpricedChangesMore: 60, NoPriceMore: 70, HadPrice: 9, NoPriceWhole: 1,
		FromBill: []BillQuantities{{Month: "2026-11", Own: 4, Similar: 0}, {Month: "2026-12"}},
	}, Kubernetes: &Kubernetes{Deployments: []Deployment{{Name: "y"}}, More: 4}}
	both := one.With(two)
	want := NoteParts{
		ByUse: 3, Free: 50, PartOf: 700, More: 9, UnpricedChangesMore: 110, NoPriceMore: 130, HadPrice: 16, NoPriceWhole: 9,
		FromBill: []BillQuantities{{Month: "2026-10", Own: 5, Similar: 1}, {Month: "2026-11", Own: 4, Similar: 2}},
	}
	both.Missing, both.UnpricedChanges, both.NoPrice = nil, nil, nil
	if !reflect.DeepEqual(both.NoteParts, want) {
		t.Errorf("together the notes count %+v, want %+v", both.NoteParts, want)
	}
	if both.Kubernetes.More != 7 || len(both.Kubernetes.Deployments) != 2 {
		t.Errorf("together they name %+v", both.Kubernetes)
	}
	failed := func(more int, projects ...string) EstimateNote {
		note := NotAvailable("a")
		note.ProjectsMore = more
		for _, project := range projects {
			note.Projects = append(note.Projects, MissingProject{Project: project, Reason: ReasonNoFile})
		}
		return note
	}
	if all := failed(3, "a", "b", "c", "d").With(failed(4, "d", "e", "f")); len(all.Projects) != 6 || all.ProjectsMore != 7 {
		t.Errorf("of a to f with seven more, %d are named and %d counted", len(all.Projects), all.ProjectsMore)
	}
	names := make([]string, MaxMissingProjects+2)
	for n := range names {
		names[n] = fmt.Sprintf("of %d", n)
	}
	past := PastMost("a", names)
	if last := len(past.Projects) - 1; last != MaxMissingProjects-1 || past.ProjectsMore != 2 || past.Projects[last] != (MissingProject{Project: names[last], Reason: ReasonPastMost}) {
		t.Errorf("two projects more than a note names, past the most: %+v", past)
	}
	late := NotAvailableFor("a", ReasonNoTime).OfProject("late")
	broken := NotAvailableFor("a", ReasonPlanFailed).OfProject("broken")
	for name, all := range map[string]EstimateNote{"in order": broken.With(late).With(past), "in the other order": past.With(late).With(broken)} {
		if all.Reason != ReasonPlanFailed || all.Projects[0] != broken.Projects[0] || all.Projects[1] != late.Projects[0] || all.Projects[2] != past.Projects[0] || all.ProjectsMore != 4 {
			t.Errorf("%s: of a plan that failed, one with no time left and those past the most, the note says %s of %v and counts %d", name, all.Reason, all.Projects[:3], all.ProjectsMore)
		}
	}
}

// TestAWorkloadsCellsMultiplyWhatOnePodAsks fills a table's cells for three
// pods that become four to ten: half a vCPU and 512 MiB each, and a GPU after
// the change.
func TestAWorkloadsCellsMultiplyWhatOnePodAsks(t *testing.T) {
	const mib = 1 << 20
	gpu := map[string]int64{"nvidia.com/gpu": 2}
	before := &Pods{Least: 3, Most: 3, Each: Requests{CPU: 500, Memory: 512 * mib}}
	after := &Pods{Least: 4, Most: 10, Each: Requests{CPU: 250, Memory: 1024 * mib, Devices: gpu}}
	for _, c := range []struct {
		workload Workload
		want     [5]string
	}{
		{Workload{Before: before, After: after}, [5]string{"3, then 4 to 10", "0.5 vCPU, 512 MiB", "0.25 vCPU, 1 GiB, 2 nvidia.com/gpu",
			"1.5 vCPU, 1.5 GiB", "1 vCPU, 4 GiB, 8 nvidia.com/gpu to 2.5 vCPU, 10 GiB, 20 nvidia.com/gpu"}},
		{Workload{Before: before, After: before}, [5]string{"3", "0.5 vCPU, 512 MiB", "0.5 vCPU, 512 MiB", "1.5 vCPU, 1.5 GiB", "1.5 vCPU, 1.5 GiB"}},
		{Workload{After: before}, [5]string{"none, then 3", "none", "0.5 vCPU, 512 MiB", "none", "1.5 vCPU, 1.5 GiB"}},
		{Workload{Runs: RunsEachNode, Before: before}, [5]string{"1 on each node, then none", "0.5 vCPU, 512 MiB", "none", "0.5 vCPU, 512 MiB on each node", "none"}},
		{Workload{Runs: RunsAtTimes, Before: after, After: after}, [5]string{"4 to 10", "0.25 vCPU, 1 GiB, 2 nvidia.com/gpu", "0.25 vCPU, 1 GiB, 2 nvidia.com/gpu",
			"2.5 vCPU, 10 GiB, 20 nvidia.com/gpu while it runs", "2.5 vCPU, 10 GiB, 20 nvidia.com/gpu while it runs"}},
	} {
		if got := c.workload.Cells(); got != c.want {
			t.Errorf("the cells are\n%q, want\n%q", got, c.want)
		}
	}
	one, two := Requests{CPU: 100, Memory: 7}, Requests{CPU: 20, Memory: 3, Devices: gpu}
	if sum, want := one.Plus(two).Plus(two), (Requests{CPU: 140, Memory: 13, Devices: map[string]int64{"nvidia.com/gpu": 4}}); !reflect.DeepEqual(sum, want) {
		t.Errorf("the sum is %+v, want %+v", sum, want)
	}
	if !reflect.DeepEqual(gpu, map[string]int64{"nvidia.com/gpu": 2}) {
		t.Errorf("the sum wrote into what it added: %v", gpu)
	}
	if said, want := (RequestChange{Before: two, After: one}).Said(), "0.08 vCPU and under 0.001 MiB more and 2 nvidia.com/gpu less"; said != want {
		t.Errorf("the change is %q, want %q", said, want)
	}
	most := Requests{CPU: maxRequest / 2, Memory: maxRequest/2 + 1, Devices: map[string]int64{"nvidia.com/gpu": maxRequest}}
	if got, want := most.Times(2), (Requests{CPU: maxRequest, Memory: maxRequest, Devices: map[string]int64{"nvidia.com/gpu": maxRequest}}); !reflect.DeepEqual(got, want) {
		t.Errorf("at the bound two pods ask %+v, want %+v", got, want)
	}
}

// TestAFigureIsReadToItsBounds reads the longest figures the row contract holds
// and refuses one digit more on either side of the point.
func TestAFigureIsReadToItsBounds(t *testing.T) {
	for text, want := range map[string]error{
		"0": nil, "0.000000000001": nil, "12345678901234567890123456": nil, "12345678901234567890123456.123456789012": nil,
		"": ErrNoAmount, "-1": ErrNegative, "-x": ErrNotDecimal, "01": ErrNotDecimal, "1.": ErrNotDecimal, "1e3": ErrNotDecimal, "1,000": ErrNotDecimal,
		"123456789012345678901234567": ErrNotDecimal, "0.0000000000001": ErrScale,
	} {
		got, err := ReadFigure(text)
		if err != want || err == nil && got.String() != text {
			t.Errorf("%q reads %s (%v), want %v", text, got, err, want)
		}
	}
}

// TestTwoStatementsOfOneCommitAreJoined joins what two jobs state of the plans
// that priced nothing: the first instant, each project once with its later
// outcome, and of two plans that no one named the one that says less.
func TestTwoStatementsOfOneCommitAreJoined(t *testing.T) {
	web, jobs := "web", "jobs"
	early := &Statement{Repository: "github.com/example/shop", PullRequest: 7, Commit: "a", PlannedAt: "2026-12-24T09:00:00Z",
		Outcomes: []PlanOutcome{{Outcome: NoPrice}, {Project: &web, Outcome: NoPrice}}}
	late := &Statement{Repository: "github.com/example/shop", PullRequest: 7, Commit: "a", PlannedAt: "2026-12-24T09:05:00Z",
		Outcomes: []PlanOutcome{{Outcome: NoCostChange}, {Project: &web, Outcome: NoCostChange}, {Project: &jobs, Outcome: NoPrice}}}
	want := &Statement{Repository: early.Repository, PullRequest: 7, Commit: "a", PlannedAt: "2026-12-24T09:00:00Z",
		Outcomes: []PlanOutcome{{Outcome: NoPrice}, {Project: &jobs, Outcome: NoPrice}, {Project: &web, Outcome: NoCostChange}}}
	if got := (EstimateNote{Statement: early}).statementWith(EstimateNote{Statement: late}); !reflect.DeepEqual(got, want) {
		t.Errorf("joined to %+v, want %+v", got, want)
	}
	if got := (EstimateNote{Statement: late}).statementWith(EstimateNote{Statement: early}); got.PlannedAt != early.PlannedAt || *got.Outcomes[2].Project != "web" || got.Outcomes[2].Outcome != NoPrice {
		t.Errorf("the other way round: %+v", got)
	}
	for name, change := range map[string]func(*Statement){
		"another repository":   func(s *Statement) { s.Repository = "github.com/example/other" },
		"another pull request": func(s *Statement) { s.PullRequest = 8 },
		"another commit":       func(s *Statement) { s.Commit = "b" },
	} {
		other := *late
		change(&other)
		if got := (EstimateNote{Statement: early}).statementWith(EstimateNote{Statement: &other}); got != &other {
			t.Errorf("%s: a statement is joined to %+v", name, got)
		}
	}
}
