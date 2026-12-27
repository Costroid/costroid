package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/opportunity"
	"github.com/Costroid/costroid/internal/prices"
)

// savingsSchema names the object infra savings --json prints.
const savingsSchema = "costroid.savings/0.1"

// savings is that object: what the resources of one state or more cost a month
// at list price, and what would cost less. Amounts are exact.
type savings struct {
	Schema            string `json:"schema"`
	Currency          string `json:"currency"`
	CostBasis         string `json:"cost_basis"`
	ChargePeriodStart string `json:"charge_period_start"`
	ChargePeriodEnd   string `json:"charge_period_end"`
	// PriceBundle is null where nothing needed a price.
	PriceBundle *string `json:"price_bundle"`
	savingsSum
	// States has one entry for each state, in the order they were named.
	States          []savingsState `json:"states"`
	CheaperSettings []stateCheaper `json:"cheaper_settings"`
	// LookAt are the changes that would cost less and can lose data, or need
	// what a state does not say. No figure is stated of one.
	LookAt           []stateLook       `json:"look_at"`
	AvoidableCharges []stateAvoidable  `json:"avoidable_charges"`
	Unpriced         []unpricedInState `json:"unpriced"`
	// ConditionUnknown counts the resources a rule has no answer for because
	// the state leaves out a value it reads.
	ConditionUnknown int `json:"condition_unknown"`
	// ToFollow is all that a tool that reads the bill needs of the object.
	ToFollow toFollow `json:"to_follow"`
}

// savingsSum is what the resources of one state, or of all of them, come to.
type savingsSum struct {
	Resources resourceCounts `json:"resources"`
	ListCost  string         `json:"list_cost"`
	// Decrease is what the cheaper settings take off when all that go together
	// are taken.
	Decrease string `json:"list_cost_decrease"`

	cost, less decimal.Decimal
}

type resourceCounts struct {
	Total int `json:"total"`
	// Priced are the ones the cost holds, and ByUse those whose every part is
	// billed by a use no one stated.
	Priced   int `json:"priced"`
	ByUse    int `json:"billed_by_use"`
	Free     int `json:"without_charge"`
	Unpriced int `json:"unpriced"`
	Cheaper  int `json:"with_cheaper_setting"`
}

type savingsState struct {
	Name string `json:"name"`
	savingsSum
}

type stateCheaper struct {
	State string `json:"state"`
	opportunity.CheaperEntry
	// InSum says that the decrease of the sum holds the setting. One it does
	// not is another way to a saving of the same resource.
	InSum bool `json:"in_sum"`
	// Keeps says what stays the same.
	Keeps string       `json:"keeps"`
	Apply appliedLater `json:"apply"`

	less decimal.Decimal
}

// appliedLater is what the next terraform apply does with a setting.
type appliedLater struct {
	// When is at_once, maintenance_window or new_instances.
	When string `json:"when"`
	// Does says what happens to the resource, Steps that its provider moves
	// one version at a time, and Before what has to be done first.
	Does   string `json:"does"`
	Steps  string `json:"steps,omitempty"`
	Before string `json:"before,omitempty"`
	// Also are the settings the provider refuses the change without.
	Also []opportunity.CheaperSetting `json:"also"`
	Page string                       `json:"page"`
}

type stateLook struct {
	State     string                       `json:"state"`
	Address   string                       `json:"address"`
	Instances int                          `json:"instances"`
	Rule      string                       `json:"rule"`
	Settings  []opportunity.CheaperSetting `json:"settings"`
	Why       string                       `json:"why"`
	Page      string                       `json:"page"`
}

type stateAvoidable struct {
	State string `json:"state"`
	opportunity.AvoidableEntry
}

type unpricedInState struct {
	State   string `json:"state"`
	Address string `json:"address"`
	Type    string `json:"type"`
	Reason  string `json:"reason"`
}

func infraSavings(ctx context.Context, args []string, now func() time.Time, stdin io.Reader, stdout, stderr io.Writer) error {
	set := flag.NewFlagSet("infra savings", flag.ContinueOnError)
	pricesDir := set.String("prices", "", "")
	usagePath := set.String("usage", "", "")
	at := set.String("at", "", "")
	trustKey := set.String("trust-key", "", "")
	all := set.Bool("all", false, "")
	asJSON := set.Bool("json", false, "")
	if err := parseFlags(set, args, infraUsage, stdout, stderr); err != nil {
		return err
	}
	mistaken := func(err error) error { return cli.Mistaken("infra", err) }
	names := set.Args()
	switch {
	case len(names) == 0:
		return mistaken(errors.New("infra savings needs a state: terraform show -json | costroid infra savings -"))
	case *trustKey != "" && *pricesDir == "":
		return mistaken(errors.New("--trust-key checks a bundle someone signed, so it needs --prices, which names the bundle"))
	}
	for n, name := range names {
		if slices.Contains(names[:n], name) {
			return mistaken(fmt.Errorf("infra savings was given %s twice, and would count its resources twice", name))
		}
	}
	moment := now().UTC()
	if *at != "" {
		var err error
		if moment, err = prices.ParseTime(*at); err != nil {
			return mistaken(fmt.Errorf("--at %q: %w", *at, err))
		}
	}
	files, err := readStates(names, stdin)
	if err != nil {
		return err
	}
	p, err := plan.ParseStates(files...)
	if err != nil {
		if len(files) == 1 {
			return fmt.Errorf("%s: %w", files[0].Name, err)
		}
		return err
	}
	if len(p.Resources) == 0 {
		var read []string
		for _, file := range files {
			read = append(read, file.Name)
		}
		return fmt.Errorf("%s holds no resource, so there is nothing to price. Run terraform show -json in the directory of the configuration, after terraform init", strings.Join(read, " and "))
	}
	mappingSet, err := mapping.Load(mappings.Files, p.Types())
	if err != nil {
		return err
	}
	usageName := usageFile(*usagePath, names[0])
	file, err := readUsage(usageName, mappingSet)
	if err != nil {
		return err
	}
	if usageName != "" {
		cli.Say(stderr, "costroid: read the usage file %s\n", usageName)
	}
	trust, err := readTrustKey(*trustKey)
	if err != nil {
		return err
	}
	bundle := prices.Empty()
	if *pricesDir != "" {
		if bundle, err = prices.Open(*pricesDir, trust); err != nil {
			return fmt.Errorf("prices %s: %w", *pricesDir, err)
		}
	} else if needs, _, err := estimate.Needs(p, mappingSet, file, moment); err != nil {
		return err
	} else if len(needs) > 0 {
		if bundle, err = pricesForPlan(ctx, needs, now, stderr); err != nil {
			return err
		}
	}
	options := estimate.Options{Plan: p, Mappings: mappingSet, Usage: file, Bundle: bundle, At: moment}
	result, err := estimate.Run(options)
	if err != nil {
		return err
	}
	if result.Unsigned != "" && *pricesDir != "" {
		cli.Say(stderr, "costroid: note: %s\n", result.Unsigned)
	}
	found, err := savingsIn(options, result, names)
	if err != nil {
		return err
	}
	if *asJSON {
		return printObject(stdout, found)
	}
	return found.screen(cli.Log(stdout), result, *all)
}

func readStates(names []string, stdin io.Reader) ([]plan.StateFile, error) {
	var files []plan.StateFile
	for _, name := range names {
		if name == standardInput {
			data, err := io.ReadAll(io.LimitReader(stdin, plan.MaxBytes+1))
			if err != nil {
				return nil, fmt.Errorf("read the state on stdin: %w", err)
			}
			files = append(files, plan.StateFile{Name: "stdin", Data: data})
			continue
		}
		data, err := os.ReadFile(name)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("state %s does not exist: pipe one in with terraform show -json | costroid infra savings -", name)
		}
		if err != nil {
			return nil, err
		}
		files = append(files, plan.StateFile{Name: name, Data: data})
	}
	return files, nil
}

// savingsIn makes the object of a result, whose plan the states of these names
// made.
func savingsIn(o estimate.Options, result *estimate.Result, names []string) (*savings, error) {
	offers, err := result.Cheaper(o)
	if err != nil {
		return nil, err
	}
	together, err := result.Together(o, offers.Offers)
	if err != nil {
		return nil, err
	}
	out := &savings{
		Schema: savingsSchema, Currency: "USD", CostBasis: "estimate",
		ChargePeriodStart: opportunity.Instant(result.Start), ChargePeriodEnd: opportunity.Instant(result.End),
		CheaperSettings: []stateCheaper{}, LookAt: []stateLook{}, AvoidableCharges: []stateAvoidable{}, Unpriced: []unpricedInState{},
		ConditionUnknown: offers.Unknown,
	}
	bundle := ""
	if result.BundleID != "" {
		bundle = result.BundleID + "@sha256:" + result.ManifestSHA256
		out.PriceBundle = &bundle
	}
	at := map[string]int{}
	for n, name := range names {
		if name == standardInput {
			name = "stdin"
		}
		at[name] = n
		out.States = append(out.States, savingsState{Name: name})
	}
	// Where one state was read its addresses do not name it.
	of := func(address string) (int, string) {
		state, inside := o.Plan.StateOf(address)
		return at[state], inside
	}
	for _, resource := range result.Sorted() {
		n, address := of(resource.Address)
		less, cheaper := together.Of[resource.Address]
		for _, sum := range []*savingsSum{&out.savingsSum, &out.States[n].savingsSum} {
			sum.add(resource)
			if cheaper {
				sum.Resources.Cheaper, sum.less = sum.Resources.Cheaper+1, sum.less.Add(less)
			}
		}
		if resource.Unsupported != "" {
			out.Unpriced = append(out.Unpriced, unpricedInState{State: out.States[n].Name, Address: address, Type: resource.Type, Reason: resource.Unsupported})
		}
	}
	out.settle()
	for n := range out.States {
		out.States[n].settle()
	}
	cheaper, err := cheaperRules()
	if err != nil {
		return nil, err
	}
	avoidable, err := avoidableRules()
	if err != nil {
		return nil, err
	}
	// Each state has a note of its own, so that the blocks of one name in two
	// of them stay apart.
	offered, looked := make([][2][]estimate.CheaperOffer, len(names)), make([][]estimate.CheaperOffer, len(names))
	for _, offer := range offers.Look {
		state, address := of(offer.Address)
		offer.Address = address
		looked[state] = append(looked[state], offer)
	}
	for n, offer := range offers.Offers {
		state, address := of(offer.Address)
		offer.Address = address
		counted := 0
		if slices.Contains(together.Beside, n) {
			counted = 1
		}
		offered[state][counted] = append(offered[state][counted], offer)
	}
	charged, charges := make([][]estimate.AvoidableCharge, len(names)), result.Avoidable(o)
	if out.ToFollow, err = following(o, offers.Offers, together, charges); err != nil {
		return nil, err
	}
	for _, charge := range charges {
		state, address := of(charge.Address)
		charge.Address = address
		charged[state] = append(charged[state], charge)
	}
	every := func(string) bool { return false }
	for n, state := range out.States {
		note := opportunity.Note{PriceBundle: bundle, Currency: out.Currency, Start: out.ChargePeriodStart, End: out.ChargePeriodEnd}
		for beside, group := range offered[n] {
			note.Cheaper = &opportunity.CheaperNote{Offers: groupedOffers(group)}
			if entries := (opportunity.Notes{note}).EveryCheaperSetting(cheaper, every); entries != nil {
				for _, entry := range entries.Entries {
					less, err := decimal.Parse(entry.Change.ListCostDecrease)
					if err != nil {
						return nil, err
					}
					out.CheaperSettings = append(out.CheaperSettings, stateCheaper{
						State: state.Name, CheaperEntry: entry, InSum: beside == 0,
						Keeps: plain(entry.Words.Keeps), Apply: applying(entry, group), less: less,
					})
				}
			}
		}
		note.Cheaper = &opportunity.CheaperNote{Offers: groupedOffers(looked[n])}
		if entries := (opportunity.Notes{note}).EveryCheaperSetting(cheaper, every); entries != nil {
			for _, entry := range entries.Entries {
				out.LookAt = append(out.LookAt, stateLook{
					State: state.Name, Address: entry.Address, Instances: entry.Instances, Rule: entry.Rule,
					Settings: entry.Settings, Why: plain(entry.Words.Look), Page: entry.Words.ApplyPage,
				})
			}
		}
		note.Cheaper, note.Avoidable = nil, &opportunity.AvoidableNote{Charges: groupedCharges(charged[n])}
		if entries := (opportunity.Notes{note}).EveryAvoidableCharge(avoidable, every); entries != nil {
			for _, entry := range entries.Entries {
				out.AvoidableCharges = append(out.AvoidableCharges, stateAvoidable{State: state.Name, AvoidableEntry: entry})
			}
		}
	}
	slices.SortStableFunc(out.CheaperSettings, func(a, b stateCheaper) int {
		return cmp.Or(b.less.Cmp(a.less), cmp.Compare(a.State, b.State), cmp.Compare(a.Address, b.Address), cmp.Compare(a.Rule, b.Rule))
	})
	return out, nil
}

// plain is a rule's sentence without the marks of code in it.
func plain(words string) string { return strings.ReplaceAll(words, "`", "") }

// applying is what the next apply does with an entry's setting. Of the offers
// the entry stands for, one that waits for a window or lacks a setting speaks
// for all.
func applying(entry opportunity.CheaperEntry, offers []estimate.CheaperOffer) appliedLater {
	words := entry.Words
	later := appliedLater{Does: words.Does, Steps: words.Steps, Before: words.Before, Page: words.ApplyPage, Also: []opportunity.CheaperSetting{}}
	for _, offer := range offers {
		if offer.Rule != entry.Rule || entry.Address != estimate.RowAddress(offer.Address) && entry.Address != estimate.RowAddress(plan.BlockAddress(offer.Address)) {
			continue
		}
		if later.When == "" || offer.Applies == mapping.ApplyInWindow {
			later.When = offer.Applies
		}
		for _, also := range offer.Also {
			if !slices.ContainsFunc(later.Also, func(same opportunity.CheaperSetting) bool { return same.Path == also.Path }) {
				later.Also = append(later.Also, opportunity.CheaperSetting{Path: also.Path, From: opportunity.SettingValue(also.From), To: opportunity.SettingValue(also.To)})
			}
		}
	}
	return later
}

// add counts a resource in and adds its cost.
func (s *savingsSum) add(resource estimate.Resource) {
	s.Resources.Total++
	switch {
	case resource.Free != "":
		s.Resources.Free++
	case resource.Unsupported != "":
		s.Resources.Unpriced++
	case resource.ByUse:
		s.Resources.ByUse++
	default:
		s.Resources.Priced++
	}
	for _, part := range resource.After {
		s.cost = s.cost.Add(part.Cost)
	}
}

// settle writes the amounts.
func (s *savingsSum) settle() {
	s.ListCost, s.Decrease = statedLess(s.cost).String(), statedLess(s.less).String()
}

// shownSavings are the settings the screen names without --all.
const shownSavings = 5

// toTheCent is an amount to the cent, as the screen writes it. --json has it whole.
func toTheCent(amount decimal.Decimal) string {
	whole, cents, _ := strings.Cut(amount.Round(2).Fixed(2), ".")
	for n := len(whole) - 3; n > 0; n -= 3 {
		whole = whole[:n] + "," + whole[n:]
	}
	return "USD " + whole + "." + cents
}

// screen writes what a person reads. all names every setting and not the five
// that save the most.
func (s *savings) screen(w io.Writer, result *estimate.Result, all bool) error {
	in := ""
	if len(s.States) > 1 {
		in = fmt.Sprintf(" in %d states", len(s.States))
	}
	cost := "None of them has a cost that a state tells."
	if s.Resources.Priced > 0 {
		cost = fmt.Sprintf("Those with a price cost %s a month at list price.", toTheCent(s.cost))
	}
	hanging(w, "", fmt.Sprintf("%s%s. %s", count(s.Resources.Total, "resource", "resources"), in, cost))
	switch n := s.Resources.Cheaper; {
	case n == 0:
		hanging(w, "", "Costroid knows no cheaper setting for any of them that does the same.")
	case n == 1:
		hanging(w, "", fmt.Sprintf("One of them has a setting that does the same for less: %s a month.", toTheCent(s.less)))
	default:
		hanging(w, "", fmt.Sprintf("%d of them have a setting that does the same for less: %s a month together.", n, toTheCent(s.less)))
	}
	if s.Resources.Priced > 0 {
		hanging(w, "", "A savings plan, a reservation or a discount of your own can already cover a resource. The saving is then smaller, or none until it ends.")
	}
	if len(s.States) > 1 {
		fmt.Fprintln(w)
		for _, state := range s.States {
			fmt.Fprintf(w, "  %s: %s, %s a month, %s less\n", state.Name, count(state.Resources.Total, "resource", "resources"), toTheCent(state.cost), toTheCent(state.less))
		}
	}
	shown := s.CheaperSettings
	if !all {
		shown = shown[:min(len(shown), shownSavings)]
	}
	for n, entry := range shown {
		fmt.Fprintf(w, "\n%d. %s\n", n+1, s.where(entry.State, entry.Address, entry.Instances))
		printCheaper(w, entry)
	}
	if left := s.CheaperSettings[len(shown):]; len(left) > 0 {
		var less decimal.Decimal
		for _, entry := range left {
			if entry.InSum {
				less = less.Add(entry.less)
			}
		}
		fmt.Fprintf(w, "\n%s, %s a month together: --all names each.\n", count(len(left), "more setting", "more settings"), toTheCent(less))
	}
	for n, entry := range s.LookAt {
		if n == 0 {
			fmt.Fprint(w, "\nTo look at, because the change can lose data or needs what no state says:\n")
		}
		fmt.Fprintf(w, "\n%s\n", s.where(entry.State, entry.Address, entry.Instances))
		printSettings(w, entry.Settings)
		labelled(w, "Why", entry.Why)
		fmt.Fprintf(w, "   %-8s%s\n", "Page", entry.Page)
	}
	for n, entry := range s.AvoidableCharges {
		if n == 0 {
			fmt.Fprint(w, "\nBilled by use, so with no sum:\n")
		}
		fmt.Fprintf(w, "\n%s\n", s.where(entry.State, entry.Address, entry.Instances))
		s.printAvoidable(w, entry)
	}
	fmt.Fprintln(w)
	for _, line := range s.footnotes(result) {
		hanging(w, "", line)
	}
	return nil
}

func (s *savings) where(state, address string, instances int) string {
	if instances > 1 {
		address = fmt.Sprintf("%s, %d of them", address, instances)
	}
	if len(s.States) > 1 {
		address += " in " + state
	}
	return address
}

// screenWidth is what the lines of the screen keep to where their words allow.
const screenWidth = 80

// labelled writes what a label says of an entry, its lines under each other.
func labelled(w io.Writer, label, text string) {
	hanging(w, fmt.Sprintf("   %-8s", label), text)
}

func hanging(w io.Writer, first, text string) {
	text = strings.ReplaceAll(text, "`", "")
	for n, line := range strings.Split(strings.TrimSuffix(wrap(text, screenWidth-len(first)), "\n"), "\n") {
		if n > 0 {
			first = strings.Repeat(" ", len(first))
		}
		fmt.Fprintf(w, "%s%s\n", first, line)
	}
}

// applyWhen says when the next apply reaches a resource, by its name in --json.
var applyWhen = map[string]string{
	mapping.ApplyAtOnce:   "At the next apply, in place.",
	mapping.ApplyInWindow: "In the next maintenance window, or at the next apply with apply_immediately = true.",
	mapping.ApplyToNew:    "The next apply changes the template alone.",
}

func printCheaper(w io.Writer, entry stateCheaper) {
	words := entry.Words
	saves := toTheCent(entry.less) + " a month"
	if !entry.InSum {
		saves += ", in place of a larger one above"
	}
	switch entry.Change.Quality {
	case opportunity.AssumedUsage:
		saves += ". It rests on assumed usage"
	case opportunity.Defaulted:
		saves += ". It takes a default for a value the state does not hold"
	}
	labelled(w, "Saves", saves)
	printSettings(w, slices.Concat(entry.Settings, entry.Apply.Also))
	labelled(w, "Keeps", words.Keeps)
	if words.Now != "" {
		text := comment.Capital(words.Now) + "."
		if words.Support && entry.Until != nil {
			if end, err := time.Parse(focus.InstantLayout, *entry.Until); err == nil {
				text += fmt.Sprintf(" Standard support for %s ends on %s.", strings.Trim(string(entry.Settings[len(entry.Settings)-1].To), `"`), end.Add(-time.Second).Format(time.DateOnly))
			}
		}
		labelled(w, "Now", text)
	}
	labelled(w, "Apply", strings.TrimSpace(applyWhen[entry.Apply.When]+" "+entry.Apply.Does+" "+entry.Apply.Steps))
	if entry.Apply.Before != "" {
		labelled(w, "First", entry.Apply.Before)
	}
	for _, kind := range entry.Check {
		// What has to be done first says it of the instance that runs.
		if kind != mapping.CheckDrivers || entry.Apply.Before == "" {
			labelled(w, "Check", comment.Capital(words.Check[kind]))
		}
	}
	fmt.Fprintf(w, "   %-8s%s\n", "Page", entry.Page)
}

// printSettings writes the settings to change, under each other. One the state
// has already stands too: the provider may have chosen it, as the IOPS of a gp2
// volume, and another type would then take a default of its own.
func printSettings(w io.Writer, settings []opportunity.CheaperSetting) {
	label := "Write"
	for _, setting := range settings {
		now := ""
		if from := string(setting.From); from != "null" && from != string(setting.To) {
			now = fmt.Sprintf(" (now %s)", setting.From)
		}
		fmt.Fprintf(w, "   %-8s%s = %s%s\n", label, setting.Path, setting.To, now)
		label = ""
	}
}

func (s *savings) printAvoidable(w io.Writer, entry stateAvoidable) {
	words, charge := entry.Words, entry.Charge
	labelled(w, "Pays", fmt.Sprintf("%s it costs %s a %s.", words.Pays, comment.Money(charge.Currency, charge.ListUnitPrice), charge.PricingUnit))
	lacks := strings.Replace(words.Lacks, "This plan has", "The state has", 1)
	if len(s.States) > 1 {
		lacks = strings.Replace(words.Lacks, "This plan has no", "No state here has a", 1)
	}
	labelled(w, "Add", fmt.Sprintf("%s with", entry.Add.Type))
	for _, setting := range entry.Add.Settings {
		fmt.Fprintf(w, "           %s = %q\n", setting.Path, setting.To)
	}
	labelled(w, "Why", lacks+" "+words.Ends)
	for _, kind := range entry.Check {
		labelled(w, "Check", comment.Capital(words.Check[kind]))
	}
	fmt.Fprintf(w, "   %-8s%s\n", "Page", entry.Page)
}

// footnotes say what the sums hold and what they do not.
func (s *savings) footnotes(result *estimate.Result) []string {
	var lines []string
	counts, states := s.Resources, "The state"
	if len(s.States) > 1 {
		states = "The states"
	}
	if counts.Unpriced > 0 {
		lines = append(lines, count(counts.Unpriced, "resource has no price here, and no figure holds it: --json names it and says why.", "resources have no price here, and no figure holds them: --json names each and says why."))
	}
	if counts.ByUse > 0 {
		lines = append(lines, count(counts.ByUse, "resource is billed by use alone. A state does not hold the use, so no figure holds its cost. A usage file can state it.", "resources are billed by use alone. A state does not hold the use, so no figure holds their cost. A usage file can state it."))
	}
	if s.ConditionUnknown > 0 {
		lines = append(lines, fmt.Sprintf("For %s the state leaves out a value that tells whether a cheaper setting fits.", count(s.ConditionUnknown, "resource", "resources")))
	}
	if result.BundleID == "" {
		return append(lines, "Nothing here needs a price. The state stayed on this machine.")
	}
	return append(lines, fmt.Sprintf("Priced for %s from price bundle %s. %s stayed on this machine.", result.Start.Format("2006-01"), result.BundleID, states))
}
