package comment

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/opportunity"
	"github.com/Costroid/costroid/internal/policy"
)

const widestAmount = "99999999999999999999999999.999999999999"

// widestInput is a failing report with every list as long as its reader lets it
// be, and every text of an entry too.
func widestInput(t *testing.T) Input {
	t.Helper()
	most := decimal.MustParse(widestAmount)
	name := func(letter string, n int) Data {
		return Data(strings.Repeat(letter, maxDataLength-3) + fmt.Sprintf("%03d", n))
	}
	names := func(letter string) []Data {
		var all []Data
		for n := range maxNames {
			all = append(all, name(letter, n))
		}
		return all
	}
	project := func(n int) string { return strings.Repeat("p", 62) + fmt.Sprintf("%02d", n) }
	address := func(n int) string { return strings.Repeat("a", maxAddressLength-3) + fmt.Sprintf("%03d", n) }
	currency := func(n int) string { return "A" + string(rune('A'+n/26)) + string(rune('A'+n%26)) }

	input := withReceipt(exampleInput(t), &Receipt{
		CommentID: receiptCommentID, CreatedAt: receiptCreated, SHA256: receiptDigest, Author: strings.Repeat("a", 39),
		Sessions: 999999, FirstDay: "2026-11-18", LastDay: "2026-11-20",
	})
	input.Reconciliations = nil
	input.Reverted = []Reverted{{PullRequest: 999999, AtLeast: true, Costs: []RevertedCost{{Currency: "USD", Cost: most}}}}
	input.AgentStated = &adapter.Stated{Unit: "usd", Quantity: widestAmount, Source: "opencode"}
	lifetime := &Lifetime{Capped: true, Unread: 9}
	ledger := Ledger{
		Rows: 999999999, FiguresOmitted: 999999, Agents: names("g"), Models: names("m"), ModelsOmitted: 999999, Catalogs: names("c"),
		FallbackModels: names("f"), FallbackModelsOmitted: 999999, FallbackPrices: names("i"), FallbackPricesOmitted: 999999, FallbackCatalogs: names("c"),
	}
	for _, rows := range []*FallbackRows{&ledger.NotNamed, &ledger.StoodIn, &ledger.Ended} {
		rows.ModelsOmitted, rows.Prices, rows.PricesOmitted = 999999, names("i"), 999999
	}
	tokens := map[focus.TokenClass]decimal.Decimal{}
	for _, class := range tokenClasses {
		tokens[class] = decimal.MustParse("99999999999999999999999999")
	}
	for n := range maxNames {
		ledger.NotNamed.Models = append(ledger.NotNamed.Models, FallbackModel{Name: name("f", n), Suggested: name("s", n)})
		ledger.StoodIn.Models = append(ledger.StoodIn.Models, FallbackModel{Name: name("f", n), StandIn: name("s", n)})
		ledger.Ended.Models = append(ledger.Ended.Models, FallbackModel{Name: name("f", n), EndedOn: fmt.Sprintf("2026-12-%02d", n+1)})
		input.Prices.Mapped = append(input.Prices.Mapped, MappedName{Name: name("n", n), Model: name("m", n), ServiceProvider: "Google Cloud Vertex AI"})
		input.Prices.Repriced = append(input.Prices.Repriced, RepricedName{Name: name("n", n), RowSaid: name("r", n), Stated: name("m", n)})
	}
	input.Prices.MappedOmitted, input.Prices.RepricedOmitted, input.Prices.Unpriced = 999999, 999999, 999999
	for n := range maxFigures {
		figure := Figure{
			Currency: currency(n), Basis: string(focus.ListEquivalent), Attribution: "unattributed", Enforcement: "none", Cost: most, Rows: 999999999, FallbackRows: 999999999,
			Tokens: tokens, Catalogs: names("c"), Subscription: true, TraceOmitted: 999999, Searched: Searches{Count: decimal.MustParse("999999999"), Cost: most}, SearchesLeft: Searches{Count: decimal.MustParse("999999999"), Cost: most},
		}
		for line := range maxTraceTotal / maxFigures {
			figure.Trace = append(figure.Trace, Trace{Catalog: name("c", line), Class: focus.CachedInputReported, PriceID: name("i", line), UnitPrice: most, Unit: "100000000000 Tokens", Tokens: most, Cost: most})
		}
		ledger.Figures = append(ledger.Figures, figure)
		input.Receipt.Figures = append(input.Receipt.Figures, ReceiptFigure{Currency: currency(n), Cost: most, Rows: 999999999})
		if n < maxLifetimeFigures {
			lifetime.Figures = append(lifetime.Figures, LifetimeFigure{Currency: currency(n), Basis: string(focus.ListEquivalent), Cost: most, Reports: 999999, Undigested: true})
		}
	}
	rate, classes := decimal.MustParse("0.9999"), map[focus.TokenClass]decimal.Decimal{}
	for _, class := range []focus.TokenClass{focus.InputUncached, focus.CacheRead, focus.CacheWrite5m, focus.CacheWrite30m, focus.CacheWrite1h, focus.CacheWrite12h} {
		classes[class] = tokens[class]
	}
	for n := range maxCacheFigures + 5 {
		ledger.Cache = append(ledger.Cache, CacheFigure{
			Agent: name("g", n), Model: name("m", n), Currency: currency(n), Basis: string(focus.ListEquivalent), State: CacheFigured, Catalogs: names("c"),
			Tokens: classes, PromptCost: most, UncachedEquivalent: most, HitRate: &rate, Efficiency: &rate, AssumedTTL: []string{"12h", "1h", "30m", "5m"}, FallbackRows: 999999999,
		})
	}

	month := Period{Start: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}
	infrastructure := &ledger.Infrastructure
	infrastructure.FiguresOmitted, infrastructure.RowsOmitted, infrastructure.Projects = 999999, 999999, []string{project(0), project(1)}
	for n := range maxFigures {
		infrastructure.Figures = append(infrastructure.Figures, InfrastructureFigure{
			Currency: currency(n), Basis: focusfile.Basis, Source: Data(strings.Repeat("s", 64)), Period: month, Cost: most, Rows: 999999999,
			Stated: StatedNotes{Prior: &most, Change: &most, OneSided: most, Resources: 999999, Unmatched: 999999, LeftOut: 999999, CurrencyStated: true, Unpriced: 999999, PricesAge: 999},
		})
	}
	for n := range maxInfrastructureRows {
		infrastructure.Rows = append(infrastructure.Rows, InfrastructureRow{
			Project: Data(project(n)), Resource: Data(address(n)), Service: name("s", n), Currency: currency(n), Basis: focusfile.Basis, Period: month, Cost: most, SpotRead: "2026-12-20", Change: &most,
		})
	}
	note := &focusfile.EstimateNote{More: 99999, ByUse: 999999, Free: 999999, PartOf: 999999, UnpricedChangesMore: 99999, NoPriceMore: 99999, HadPrice: 99999, NoPriceWhole: 99999,
		Unchanged: &focusfile.Unchanged{Plans: 999999, Kubernetes: true}}
	for n := range focusfile.MaxMissing {
		note.Missing = append(note.Missing, focusfile.MissingPart{Project: project(n), Resource: address(n), Part: strings.Repeat("w", 64), Key: strings.Repeat("k", 64), Currency: "USD", UnitPrice: "999999999999.999999999999", Unit: strings.Repeat("u", 64)})
	}
	for n := range focusfile.MaxUnpriced {
		note.UnpricedChanges = append(note.UnpricedChanges, focusfile.UnpricedPart{Project: project(n), Resource: address(n), Part: strings.Repeat("w", 64)})
		note.NoPrice = append(note.NoPrice, focusfile.NoPricePart{UnpricedPart: note.UnpricedChanges[n], HadPrice: n < 3})
	}
	note.UsageFilesMore = 99999
	for n := range 5 {
		note.UsageFiles = append(note.UsageFiles, strings.Repeat("u", 251)+strconv.Itoa(n)+".yml")
	}
	for n := range 12 {
		note.FromBill = append(note.FromBill, focusfile.BillQuantities{Month: fmt.Sprintf("2026-%02d", n+1), Own: 999999, Similar: 999999})
	}
	pods := &focusfile.Pods{Least: 999998, Most: 999999, Each: focusfile.Requests{CPU: 999999999, Memory: 1<<49 + 1<<20, Devices: map[string]int64{"nvidia.com/" + strings.Repeat("g", 52): 999999}}}
	asks := focusfile.RequestChange{Before: pods.Each}
	note.Kubernetes = &focusfile.Kubernetes{More: 99999}
	for n := range focusfile.MaxDeployments {
		d := focusfile.Deployment{Name: project(n), New: true, Least: asks, Most: asks, EachNode: asks, More: 99999, MoreCustom: 99999, Unchanged: 999999,
			Volumes: focusfile.CountChange{After: 1<<59 + 1}, LoadBalancers: focusfile.CountChange{Before: 99999999}, Priced: focusfile.PricedApart, NotPriced: focusfile.NotPriced{Of: focusfile.NotPricedPart, NoDefaultClass: true},
		}
		for w := range focusfile.MaxWorkloads {
			of := focusfile.WorkloadName{Kind: strings.Repeat("K", 63), Namespace: strings.Repeat("n", 63), Name: strings.Repeat("w", 251) + fmt.Sprintf("%02d", w)}
			d.Workloads = append(d.Workloads, focusfile.Workload{WorkloadName: of, Runs: focusfile.RunsAlways, Before: pods})
			d.Custom = append(d.Custom, focusfile.CustomResource{WorkloadName: of, Note: focusfile.NoteOperatorRefuses})
			if w < focusfile.MaxNotRead {
				d.ValuesNotRead = append(d.ValuesNotRead, focusfile.ValuesNotRead{WorkloadName: of, From: slices.Repeat([]focusfile.ValueSource{{Type: focusfile.SourceObject, Kind: of.Kind, Namespace: of.Namespace, Name: of.Name}}, focusfile.MaxNotRead), More: 99999})
			}
		}
		d.MoreNotRead, d.MoreSources = 99999, 99999
		for s := range focusfile.MaxNotRead {
			d.SourcesNotRead = append(d.SourcesNotRead, focusfile.ValueSource{Type: focusfile.SourceVariable, Name: strings.Repeat("V", 127) + strconv.Itoa(s)})
		}
		note.Kubernetes.Deployments = append(note.Kubernetes.Deployments, d)
	}
	use := &focusfile.UsePrices{Resources: 999999, More: 99999}
	for n := range focusfile.MaxUseMoves {
		use.Moves = append(use.Moves, focusfile.UseMove{Project: project(n), Resource: address(n), Type: strings.Repeat("t", 64), Count: 1, Key: strings.Repeat("k", 64), Price: focusfile.UsePriceMoves, Percent: "99999", Least: "1"})
	}
	note.Use = use
	for _, month := range []string{"2026-11", "2026-12", "2027-01"} {
		lost := focusfile.Lost{Month: month, Currency: "USD", Prior: "123456789.123456789", More: 99999}
		for n := range focusfile.MaxUnpriced {
			lost.Resources = append(lost.Resources, focusfile.LostResource{Project: project(n), Resource: address(n)})
		}
		note.Lost = append(note.Lost, lost)
	}
	input.EstimateNote = note
	input.Ledger, input.Lifetime = ledger, lifetime

	omitted, disagrees := 999999, 999999
	found := &opportunity.Found{ReadAt: "2026-12-21T20:40:11Z", EntriesOmitted: &omitted, PlanDisagrees: &disagrees, Resources: opportunity.Resources{Asked: 200, NoBillID: 999999, NoRule: 999999, PastBound: 999999, Unchanged: 999999}}
	bundle := "4f1c09d27ab3e865@sha256:" + strings.Repeat("c3a1f0e2", 8)
	var offers []opportunity.CheaperOffer
	var charges []opportunity.AvoidableCharge
	for n := range 20 {
		found.Entries = append(found.Entries, opportunity.Entry{
			Project: project(n), Address: address(n), OpportunityID: extended, Name: strings.Repeat("n", 256), Pattern: strings.Repeat("t", 128), State: opportunity.Offer,
			Setting: strings.Repeat("s", 63), Value: strings.Repeat("v", 128), ValueUntil: "2028-03-01T00:00:00Z", PricesFrom: "2026-12-15",
			Change: &opportunity.Change{Currency: "USD", ChargePeriodStart: "2026-12-01T00:00:00Z", ChargePeriodEnd: "2027-01-01T00:00:00Z", CostBasis: "estimate", ListCostDecrease: widestAmount, Quality: opportunity.AssumedUsage, PriceBundle: bundle},
		})
		offer := cheaperOffer(address(n), "ebs_gp2_to_gp3", strings.Repeat("p", 96), strings.Repeat("v", 48), strings.Repeat("w", 48), widestAmount)
		offer.Settings = slices.Repeat(offer.Settings[:1], 4)
		offers = append(offers, offer)
		charge := gatewayCharge(address(n), "s3")
		charge.Instances, charge.Runs, charge.UnitPrice = 999999, true, widestAmount
		charge.Unit = strings.Repeat("u", 128)
		charge.Add.Settings = slices.Repeat([]opportunity.AddedSetting{{Path: strings.Repeat("p", 64), To: strings.Repeat("v", 64)}}, 4)
		charges = append(charges, charge)
	}
	input = withCharges(t, input, project(0), &opportunity.CheaperNote{Offers: offers, Omitted: 999999, Unknown: 999999}, charges...)
	input.Opportunities = found

	verdict := *input.Verdict
	verdict.Conclusion = policy.Failure
	verdict.Pack = &policy.PackRun{Path: strings.Repeat("d", 251) + ".rego", SHA256: strings.Repeat("0", 64)}
	for n := range 32 {
		verdict.Pack.Results = append(verdict.Pack.Results, policy.PackResult{Rule: strings.Repeat("r", 61) + fmt.Sprintf("%02d", n), Outcome: policy.PackFail, Reason: strings.Repeat("e", 63), Message: strings.Repeat("m", 160)})
	}
	verdict.Results = append(slices.Clone(verdict.Results), policy.Result{Rule: policy.RuleMonthlyBudget, Outcome: policy.Fail, Reason: policy.ReasonOverLimit, LimitUSD: widestAmount, CostUSD: widestAmount, InPart: true})
	input.Verdict = &verdict
	input.Month = &BlockMonth{Period: "2026-12", ListCostUSD: widestAmount, Reports: 999999, ThroughCheckRunID: 1<<53 - 1, Through: "2026-12-31T23:59:59Z", OtherCurrency: true, InPart: true}
	return input
}

// blockOf is the object of a text that holds it in a fence.
func blockOf(t *testing.T, text string) Block {
	t.Helper()
	_, object, _ := strings.Cut(text, "```json\n")
	object, _, closed := strings.Cut(object, "\n```")
	var block Block
	if err := json.Unmarshal([]byte(object), &block); err != nil || !closed {
		t.Fatalf("no object: %v", err)
	}
	return block
}

// TestTheLongestReportFitsOnEveryHost holds each text a host stores to GitHub's
// limit, which is the lowest, with every list of the report at its longest.
// What is cut is counted. The verdict and the money are what they would be with
// room for all of it.
func TestTheLongestReportFitsOnEveryHost(t *testing.T) {
	schema := compileSchemaFile(t, resultV033SchemaPath)
	widest := widestInput(t)
	for _, host := range []string{AccountGitHub, AccountGitLab, AccountAzure} {
		for _, amounts := range []Amounts{AmountsShown, AmountsOff} {
			input := widest
			input.AccountHost, input.Amounts = host, amounts
			if host != AccountGitHub {
				input.CheckRunID = nil
			}
			whole, err := input.check()
			if err != nil {
				t.Fatal(err)
			}
			check, err := Check(input)
			if err != nil {
				t.Fatal(err)
			}
			body := commentWithLifetimeOf(t, input)
			for name, text := range map[string]string{"comment": body, "check's summary": check.Summary, "check's text": check.Text} {
				if len(text) > githubLimit {
					t.Errorf("%s, amounts %v: the %s is %d bytes", host, amounts, name, len(text))
				}
			}
			if len(whole.Text) <= githubLimit {
				t.Fatalf("the report without a cut is %d bytes, so nothing is proved", len(whole.Text))
			}
			before, after := blockOf(t, whole.Text), blockOf(t, check.Text)
			if check.Title != whole.Title || !strings.Contains(body, whole.Title) ||
				!reflect.DeepEqual(before.Figures, after.Figures) || !reflect.DeepEqual(before.Estimates, after.Estimates) || !reflect.DeepEqual(before.Lifetime, after.Lifetime) || !reflect.DeepEqual(before.Month, after.Month) ||
				!reflect.DeepEqual(before.Policy, after.Policy) || !reflect.DeepEqual(before.Receipts, after.Receipts) || !reflect.DeepEqual(before.Cap, after.Cap) {
				t.Errorf("%s, amounts %v: a cut changes the verdict or an amount", host, amounts)
			}
			for name, count := range map[string]func(Block) (int, int){
				"deployments":       func(b Block) (int, int) { return len(b.Kubernetes.Deployments), b.Kubernetes.More },
				"avoidable charges": func(b Block) (int, int) { return len(b.AvoidableCharges.Entries), b.AvoidableCharges.EntriesOmitted },
				"cheaper settings":  func(b Block) (int, int) { return len(b.CheaperSettings.Entries), b.CheaperSettings.EntriesOmitted },
				"opportunities":     func(b Block) (int, int) { return len(b.Opportunities.Entries), *b.Opportunities.EntriesOmitted },
				"parts left out":    func(b Block) (int, int) { return len(b.LeftOut.Parts), b.LeftOut.PartsOmitted },
				"moves of the use":  func(b Block) (int, int) { return len(b.PriceOfUse.Moves), b.PriceOfUse.More },
				"cache":             func(b Block) (int, int) { return len(b.Cache), *b.CacheOmitted },
			} {
				all, omitted := count(before)
				kept, left := count(after)
				if kept < 1 || kept >= all || kept+left != all+omitted {
					t.Errorf("%s, amounts %v: of %d %s %d are kept, and %d counted", host, amounts, all+omitted, name, kept, left)
				}
			}
			// The last of these goes too, and its count stands alone.
			for name, count := range map[string]func(Block) (int, int){
				"unpriced changes":         func(b Block) (int, int) { return len(b.LeftOut.UnpricedChanges), b.LeftOut.UnpricedChangesOmitted },
				"resources of other kinds": func(b Block) (int, int) { d := b.Kubernetes.Deployments[0]; return len(d.Custom), d.MoreCustom },
				"releases without values":  func(b Block) (int, int) { d := b.Kubernetes.Deployments[0]; return len(d.ValuesNotRead), d.MoreNotRead },
				"sources no release shows": func(b Block) (int, int) {
					d := b.Kubernetes.Deployments[0]
					return len(d.SourcesNotRead), d.MoreSources
				},
			} {
				all, omitted := count(before)
				if kept, left := count(after); kept != 0 || left != all+omitted {
					t.Errorf("%s, amounts %v: of %d %s %d are kept, and %d counted", host, amounts, all+omitted, name, kept, left)
				}
			}
			if err := resultSchemaErrors(schema, strings.TrimSuffix(strings.TrimPrefix(check.Text, "```json\n"), "\n```")); err != nil {
				t.Errorf("%s, amounts %v: the object breaks result/v0.33: %v", host, amounts, err)
			}
			apart := "has no room in this comment. `costroid report --json` prints it."
			if host == AccountGitHub {
				apart = fmt.Sprintf("has no room in this comment. Check run %d carries it.", *input.CheckRunID)
			}
			if !strings.Contains(body, apart) && !strings.Contains(body, "```json") {
				t.Errorf("%s, amounts %v: the comment has no machine block and does not say so", host, amounts)
			}
		}
	}
}

// TestAReportThatKeepsAnEarlierOneFits holds a report that says again what an
// earlier one said its estimates leave out to the limit, with every list of both
// at its longest. What the earlier one names gives way to its count.
func TestAReportThatKeepsAnEarlierOneFits(t *testing.T) {
	schema := compileSchemaFile(t, resultV033SchemaPath)
	note := widestInput(t).EstimateNote
	for _, amounts := range []Amounts{AmountsShown, AmountsOff} {
		planned := noAgentStates(t)["no-agent-no-estimate"]
		planned.Ledger.Infrastructure, planned.EstimateNote = widestInput(t).Ledger.Infrastructure, note
		earlier := saidBefore(t, planned)
		earlier.Use = note.Use
		earlier.LeftOut = &BlockLeftOut{ByUse: note.ByUse, Parts: note.Missing, PartsOmitted: note.More, UnpricedChanges: note.UnpricedChanges, UnpricedChangesOmitted: note.UnpricedChangesMore, Unchanged: note.Unchanged,
			NoPrice: &BlockNoPrice{Parts: len(note.NoPrice) + note.NoPriceMore, Resources: note.NoPriceWhole, HadPrice: note.HadPrice, Named: note.NoPrice}}
		input := widestInput(t)
		input.Amounts, input.EstimateNote = amounts, nil
		input.Ledger.Infrastructure = Infrastructure{}
		input = input.WithEarlier(earlier)
		check, err := Check(input)
		if err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{"comment": commentWithLifetimeOf(t, input), "check's summary": check.Summary, "check's text": check.Text} {
			if len(text) > githubLimit {
				t.Errorf("amounts %v: the %s is %d bytes", amounts, name, len(text))
			}
		}
		block := blockOf(t, check.Text)
		left := block.LeftOut
		if left == nil || len(left.Parts) == 0 || len(left.Parts)+left.PartsOmitted != len(note.Missing)+note.More || len(left.UnpricedChanges)+left.UnpricedChangesOmitted != len(note.UnpricedChanges)+note.UnpricedChangesMore {
			t.Errorf("amounts %v: the object leaves out %+v", amounts, left)
		}
		if left != nil && (left.NoPrice == nil || left.NoPrice.Parts != len(note.NoPrice)+note.NoPriceMore || left.NoPrice.HadPrice != note.HadPrice) {
			t.Errorf("amounts %v: the object counts %+v with no price", amounts, left.NoPrice)
		}
		if use := block.PriceOfUse; use == nil || len(use.Moves) == 0 || len(use.Moves)+use.More != len(note.Use.Moves)+note.Use.More {
			t.Errorf("amounts %v: the object reads of the price of use %+v", amounts, use)
		}
		if err := resultSchemaErrors(schema, strings.TrimSuffix(strings.TrimPrefix(check.Text, "```json\n"), "\n```")); err != nil {
			t.Errorf("amounts %v: the object breaks result/v0.33: %v", amounts, err)
		}
		if len(earlier.LeftOut.Parts) != focusfile.MaxMissing || len(earlier.LeftOut.NoPrice.Named) != focusfile.MaxUnpriced || len(earlier.Use.Moves) != focusfile.MaxUseMoves {
			t.Error("the cut wrote to the input it was given")
		}
	}
}

// TestTheLogKeepsWhatHasNoRoom reads what the longest report says of what it
// has no room to name.
func TestTheLogKeepsWhatHasNoRoom(t *testing.T) {
	body := commentWithLifetimeOf(t, widestInput(t))
	for _, want := range []string{
		"The estimate read 100004 usage files that its log names.",
		"11999988 quantities come from your bills of 12 months from January 2026 to December 2026 and 11999988 from similar resources.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the comment does not say %q", want)
		}
	}
	input := goldenStates(t)["infrastructure"]
	for want, omitted := range map[string]int{"\n1 row is left out for want of room.\n": 1, "\n7 rows are left out for want of room.\n": 7} {
		input.Ledger.Infrastructure.Rows, input.Ledger.Infrastructure.RowsOmitted = nil, omitted
		if body := commentWithLifetimeOf(t, input); !strings.Contains(body, want) || strings.Contains(body, "| Resource |") {
			t.Errorf("a report with no room for a row does not say %q:\n%s", want, body)
		}
	}
	for want, omitted := range map[string]int{"\n1 more row is left out of this table.\n": 1, "\n7 more rows are left out of this table.\n": 7} {
		input := goldenStates(t)["infrastructure"]
		input.Ledger.Infrastructure.RowsOmitted = omitted
		if body := commentWithLifetimeOf(t, input); !strings.Contains(body, want) {
			t.Errorf("a table without %d rows does not say %q:\n%s", omitted, want, body)
		}
	}
}

// TestWhatCostsLessGivesWayFirst cuts a report whose cheaper settings and
// avoidable charges alone pass the limit. Nothing else gives way, the entries
// that stay are the first ones, and the comment and the check hold the same.
func TestWhatCostsLessGivesWayFirst(t *testing.T) {
	widest := widestInput(t)
	input := goldenStates(t)["infrastructure"]
	input.CheaperSettings, input.AvoidableCharges = widest.CheaperSettings, widest.AvoidableCharges
	read := *widest.Opportunities
	read.Entries = read.Entries[:3]
	input.Opportunities = &read
	body := commentWithLifetimeOf(t, input)
	check, err := Check(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(body) > githubLimit || len(body) < githubLimit-4096 {
		t.Errorf("the comment is %d bytes, and has room for %d", len(body), githubLimit)
	}
	told, checked := blockOf(t, body), blockOf(t, check.Text)
	charges, settings := told.AvoidableCharges, told.CheaperSettings
	if len(charges.Entries) != 1 || charges.EntriesOmitted != 19 || len(settings.Entries) < 2 || len(settings.Entries) >= 20 || len(settings.Entries)+settings.EntriesOmitted != 20+999999 || len(told.Opportunities.Entries) != 3 {
		t.Errorf("%d charges, %d settings and %d opportunities are kept", len(charges.Entries), len(settings.Entries), len(told.Opportunities.Entries))
	}
	if settings.Entries[0].Address != widest.CheaperSettings.Entries[0].Address {
		t.Errorf("the first setting is %s", settings.Entries[0].Address)
	}
	if !reflect.DeepEqual(told.AvoidableCharges, checked.AvoidableCharges) || !reflect.DeepEqual(told.CheaperSettings, checked.CheaperSettings) {
		t.Error("the comment and the check hold other entries")
	}
	for _, says := range []string{"The machine block counts 19 more like this.", fmt.Sprintf("The machine block counts %d more like these.", 20+999999-3)} {
		if !strings.Contains(body, says) {
			t.Errorf("the comment does not say %q", says)
		}
	}
	if len(widest.CheaperSettings.Entries) != 20 || len(widest.AvoidableCharges.Entries) != 20 {
		t.Error("the cut wrote to the input it was given")
	}
}

func commentWithLifetimeOf(t *testing.T, input Input) string {
	t.Helper()
	body, err := CommentWithLifetime(input, input.Lifetime)
	if err != nil {
		t.Fatal(err)
	}
	return body
}
