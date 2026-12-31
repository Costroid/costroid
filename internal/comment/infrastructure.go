package comment

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
)

// maxInfrastructureRows bounds the rows the folded table names, so a file of
// any size renders to a comment of a few kilobytes.
const maxInfrastructureRows = 20

// Infrastructure is what the rows that are not an agent's say: the figures,
// each the exact sum of ListCost over the rows that share a currency, a basis,
// a source and a charge period, and the first rows themselves. No figure spans
// two currencies or two periods, and none is added to an agent's figure.
type Infrastructure struct {
	Figures        []InfrastructureFigure
	FiguresOmitted int
	// Rows are the resources whose monthly cost the change moves most, first,
	// then the rest in the order of the file. RowsOmitted counts the others.
	Rows        []InfrastructureRow
	RowsOmitted int
	// Projects are the projects the rows name, the first maxProjects of them.
	Projects []string
}

// maxProjects bounds the names of projects a tally holds.
const maxProjects = 100

// InfrastructureFigure is one currency, basis, source and period's sum.
type InfrastructureFigure struct {
	Currency string
	Basis    string
	Source   Data
	Period   Period
	Cost     decimal.Decimal
	Rows     int
	// Stated is what the figure's rows state beside their amounts, as an
	// estimate such as HCP Terraform's states it.
	Stated StatedNotes
	// projects are what the figure is of each project, the ones the change
	// moves most first.
	projects []projectSum
}

// StatedNotes are the notes of a figure's rows, added up: the monthly cost
// before the change and the change, the resources no price matched, and
// whether the workflow stated the currency.
type StatedNotes struct {
	// Prior and Change are nil unless every row of the figure states both.
	// Prior holds what the resources that have no price after the change cost
	// before it. Change is over the parts with a price on both sides of the
	// change, and OneSided how much more the other parts differ by.
	Prior, Change *decimal.Decimal
	OneSided      decimal.Decimal
	// Resources and Unmatched add up the counts the rows state.
	Resources, Unmatched int
	// LeftOut adds up the components of priced resources the rows state
	// were left out of their figures.
	LeftOut int
	// Qualities counts the rows Costroid priced from a price bundle by the
	// quality their costroid/estimate_quality tag states, nil when no row
	// states one.
	Qualities map[string]int
	// CurrencyStated says a row's estimate named no currency, and the
	// workflow stated it.
	CurrencyStated bool
	// Covers is what the rows' estimate holds when that is not every
	// resource: a Covers word of focusfile, and empty otherwise.
	Covers string
	// Unpriced adds up the parts the rows state that the change adds or
	// changes with no price, or a price on one side of it only.
	Unpriced int
	// PricesAge is the most days by which a row's prices are older than its
	// plan, when a row states it.
	PricesAge int
	// AssumedImage says a row's plan did not hold an image that ran before the
	// change, and that the estimate took it to be like the one after it.
	AssumedImage bool
	// unstated says a row of the figure states no prior cost or no change.
	unstated bool
}

// add adds one row's notes, and its quality when it states one.
func (s *StatedNotes) add(notes focusfile.Notes, quality string) {
	s.Resources += notes.Resources
	s.Unmatched += notes.Unmatched
	s.LeftOut += notes.LeftOut
	s.Unpriced += notes.UnpricedChanges
	if quality != "" {
		if s.Qualities == nil {
			s.Qualities = map[string]int{}
		}
		s.Qualities[quality]++
	}
	s.CurrencyStated = s.CurrencyStated || notes.CurrencyStated
	s.Covers = focusfile.Narrower(s.Covers, notes.Covers)
	s.PricesAge = max(s.PricesAge, notes.PricesAge)
	s.AssumedImage = s.AssumedImage || notes.AssumedImage
	s.OneSided = s.OneSided.Add(notes.OneSided).Sub(notes.LostPrior)
	switch added := notes.Increase(); {
	case added == nil:
		s.unstated, s.Prior, s.Change = true, nil, nil
	case s.unstated:
	case s.Prior == nil:
		prior, change := notes.Prior.Add(notes.LostPrior), *added
		s.Prior, s.Change = &prior, &change
	default:
		prior, change := s.Prior.Add(*notes.Prior).Add(notes.LostPrior), s.Change.Add(*added)
		s.Prior, s.Change = &prior, &change
	}
}

// InfrastructureRow is one row: what the figure is for, the period it covers
// and its amount.
type InfrastructureRow struct {
	// Project is the project whose plan holds the resource, empty when the row
	// names none.
	Project  Data
	Resource Data
	// Part is the part of the resource the row prices, as a volume or its IOPS,
	// empty when the row names none.
	Part     Data
	Service  Data
	Currency string
	// Basis is the row's cost basis, which stands beside its amount.
	Basis  string
	Period Period
	Cost   decimal.Decimal
	// SpotRead, when set, is the day the row's Spot price was read: a price
	// the provider may change on any day.
	SpotRead string
	// Change is what the change adds to the resource's monthly cost, on the
	// first of its rows, and nil on the others and when no row states it.
	Change *decimal.Decimal
}

// infrastructureResource is the rows of one resource, which follow each other
// in the file. cost adds up their amounts, and change what they state the change
// moves, nil when none states it.
type infrastructureResource struct {
	key     infrastructureKey
	project Data
	name    string
	rows    []InfrastructureRow
	cost    decimal.Decimal
	change  *decimal.Decimal
}

// Period is a row's charge period, as the row states it. The end is
// exclusive.
type Period struct {
	Start, End time.Time
}

// String names the period as briefly as it can be named exactly: a whole UTC
// month as 2026-12, whole UTC days by their first and last day, and any other
// span by its two instants.
func (p Period) String() string {
	const day = 24 * time.Hour
	switch {
	case p.Start.Day() == 1 && p.Start.Truncate(day).Equal(p.Start) && p.End.Equal(p.Start.AddDate(0, 1, 0)):
		return p.Start.Format("2006-01")
	case !p.Start.Truncate(day).Equal(p.Start) || !p.End.Truncate(day).Equal(p.End):
		return instant(p.Start) + " to " + instant(p.End)
	case p.End.Equal(p.Start.Add(day)):
		return p.Start.Format(time.DateOnly)
	}
	return p.Start.Format(time.DateOnly) + " to " + p.End.Add(-day).Format(time.DateOnly)
}

// instant names an instant as a person reads one, in UTC, to the minute. An
// instant off the minute keeps its seconds, so the period stays exact.
func instant(at time.Time) string {
	if at.Second() != 0 {
		return at.UTC().Format("2006-01-02 15:04:05 UTC")
	}
	return at.UTC().Format(instantLayout)
}

func (p Period) compare(other Period) int {
	return cmp.Or(p.Start.Compare(other.Start), p.End.Compare(other.End))
}

type infrastructureKey struct {
	currency, basis string
	source          Data
	period          Period
}

// infrastructureTally gathers the rows that are not an agent's.
type infrastructureTally struct {
	figures map[infrastructureKey]*InfrastructureFigure
	// resources are the ones the change moves most so far, and the one read
	// last. count is every row, the ones no longer held included.
	resources []infrastructureResource
	count     int
	projects  []string
	projectSums
}

// add reads one row that is not an agent's. A row whose basis, amount or
// charge period does not read refuses the file, as an agent's row does.
func (t *infrastructureTally) add(parsed row) error {
	basis, err := parsed.closedTag(focus.TagCostBasis, costBases)
	if err != nil {
		return err
	}
	source, err := parsed.Tags.Text(focus.TagCostSource)
	if err != nil {
		return err
	}
	cost, err := parseAmount("ListCost", parsed.ListCost)
	if err != nil {
		return err
	}
	period, err := readPeriod(parsed.ChargePeriodStart, parsed.ChargePeriodEnd)
	if err != nil {
		return err
	}
	quality := ""
	if _, stated := parsed.Tags[focus.TagEstimateQuality]; stated {
		if quality, err = parsed.closedTag(focus.TagEstimateQuality, qualities); err != nil {
			return err
		}
	}
	key := infrastructureKey{parsed.BillingCurrency, basis, Clean(source), period}
	figure, found := t.figures[key]
	if !found {
		figure = &InfrastructureFigure{Currency: key.currency, Basis: basis, Source: key.source, Period: period}
		t.figures[key] = figure
	}
	figure.Cost = figure.Cost.Add(cost)
	figure.Rows++
	notes := focusfile.ReadNotes(parsed.ChargeDescription)
	name := focusfile.Resource(parsed.ChargeDescription)
	if increase := notes.Increase(); focusfile.IsLeftMeter(parsed.SkuMeter) && cost.Sign() == 0 && increase != nil && increase.Sign() == 0 && t.isLast(key, name, Data(notes.Project)) {
		// The row says that the resource leaves a SKU, which is no part of what
		// the resource costs after the change.
		return nil
	}
	figure.Stated.add(notes, quality)
	t.projectSums.add(key, Data(notes.Project), cost, notes.Increase())
	t.count++
	if notes.Project != "" && len(t.projects) < maxProjects && !slices.Contains(t.projects, notes.Project) {
		t.projects = append(t.projects, notes.Project)
	}
	row := InfrastructureRow{
		Project:  Data(notes.Project),
		Resource: cleanAddress(name),
		Part:     partOf(parsed.SkuMeter),
		Service:  cleanWords(parsed.ServiceName),
		Currency: parsed.BillingCurrency,
		Basis:    basis,
		Period:   period,
		Cost:     cost,
		SpotRead: notes.SpotRead,
	}
	t.hold(key, name, row, notes.Increase())
	return nil
}

// isLast says that the row read last is one of the resource named.
func (t *infrastructureTally) isLast(key infrastructureKey, name string, project Data) bool {
	last := len(t.resources) - 1
	return last >= 0 && name != "" && t.resources[last].name == name && t.resources[last].project == project && t.resources[last].key == key
}

// hold puts a row with the others of its resource. A resource keeps no more
// rows than the table shows, and the tally no more than twice the resources
// it shows, so a file of any size is read in little memory.
func (t *infrastructureTally) hold(key infrastructureKey, name string, row InfrastructureRow, change *decimal.Decimal) {
	last := len(t.resources) - 1
	if !t.isLast(key, name, row.Project) {
		if len(t.resources) == 2*maxInfrastructureRows {
			t.resources = byChange(t.resources)[:maxInfrastructureRows]
		}
		t.resources = append(t.resources, infrastructureResource{key: key, project: row.Project, name: name})
		last = len(t.resources) - 1
	}
	resource := &t.resources[last]
	resource.cost = resource.cost.Add(row.Cost)
	if change != nil {
		sum := *change
		if resource.change != nil {
			sum = sum.Add(*resource.change)
		}
		resource.change = &sum
	}
	if len(resource.rows) < maxInfrastructureRows {
		resource.rows = append(resource.rows, row)
	}
}

// byChange orders the resources by how far the change moves each one's
// monthly cost, up or down, and those it moves alike by what they cost, one
// currency after another. One that states no change comes after those that do.
func byChange(resources []infrastructureResource) []infrastructureResource {
	size := func(resource infrastructureResource) decimal.Decimal {
		if resource.change == nil {
			return decimal.Decimal{}
		}
		if resource.change.Sign() < 0 {
			return decimal.Decimal{}.Sub(*resource.change)
		}
		return *resource.change
	}
	slices.SortStableFunc(resources, func(a, b infrastructureResource) int {
		return cmp.Or(size(b).Cmp(size(a)), stated(b)-stated(a), cmp.Compare(a.key.currency, b.key.currency), b.cost.Cmp(a.cost))
	})
	return resources
}

// stated is 1 for a resource whose rows state what the change moves.
func stated(resource infrastructureResource) int {
	if resource.change == nil {
		return 0
	}
	return 1
}

func readPeriod(start, end string) (Period, error) {
	from, err := time.Parse(focus.InstantLayout, start)
	if err != nil {
		return Period{}, fmt.Errorf("ChargePeriodStart %q is not a UTC instant", string(Clean(start)))
	}
	to, err := time.Parse(focus.InstantLayout, end)
	if err != nil {
		return Period{}, fmt.Errorf("ChargePeriodEnd %q is not a UTC instant", string(Clean(end)))
	}
	if !to.After(from) {
		return Period{}, fmt.Errorf("ChargePeriodEnd %s is not after ChargePeriodStart %s", end, start)
	}
	return Period{Start: from, End: to}, nil
}

// infrastructure orders the figures by currency, then period, basis and
// source, and keeps the first maxFigures of them.
func (t *infrastructureTally) infrastructure() Infrastructure {
	figures := make([]InfrastructureFigure, 0, len(t.figures))
	for _, figure := range t.figures {
		figures = append(figures, *figure)
	}
	slices.SortFunc(figures, func(a, b InfrastructureFigure) int {
		return cmp.Or(
			cmp.Compare(a.Currency, b.Currency),
			a.Period.compare(b.Period),
			cmp.Compare(a.Basis, b.Basis),
			cmp.Compare(a.Source, b.Source),
		)
	})
	var rows []InfrastructureRow
	for _, resource := range byChange(t.resources) {
		resource.rows[0].Change = resource.change
		rows = append(rows, resource.rows...)
	}
	rows = rows[:min(len(rows), maxInfrastructureRows)]
	shown := min(len(figures), maxFigures)
	for n, figure := range figures[:shown] {
		figures[n].projects = t.ofFigure(infrastructureKey{figure.Currency, figure.Basis, figure.Source, figure.Period})
	}
	return Infrastructure{
		Figures:        figures[:shown],
		FiguresOmitted: len(figures) - shown,
		Rows:           rows,
		RowsOmitted:    t.count - len(rows),
		Projects:       t.projects,
	}
}

// partOf is the part of a resource that a row's SkuMeter names, and empty where
// a file of FOCUS states no meter. The row of a SKU that a part leaves has a
// comma in its meter, which the allowlist does not hold: its part is held to
// the allowlist, and the words after the comma are Costroid's own.
func partOf(meter string) Data {
	if meter == focusfile.NotStated {
		return ""
	}
	if component, left := focusfile.CutLeftMeter(meter); left {
		if part := cleanWords(component); part != "" && part != notShown {
			return Data(focusfile.LeftMeter(string(part)))
		}
		return notShown
	}
	return cleanWords(meter)
}

// cleanWords is text from the pull request whose words, apart by single
// spaces, each pass the allowlist, as a service such as Amazon EC2 is named.
// A space cannot close a code span, open a tag or start a mention. Empty text
// stays empty.
func cleanWords(text string) Data {
	if text == "" {
		return ""
	}
	if len(text) > maxDataLength {
		return notShown
	}
	for _, word := range strings.Split(text, " ") {
		if Clean(word) == notShown {
			return notShown
		}
	}
	return Data(text)
}

// The words the comment names each basis by, inside a sentence.
var basisWords = map[string]string{
	"measured":        "measured",
	"list_equivalent": "list-equivalent, not billed",
	"estimate":        "estimated",
	"billed":          "billed",
	"derived":         "derived",
}

// infrastructureView is the section of the comment that states the figures
// that are not an agent's.
type infrastructureView struct {
	Lines []string
	// Missing lists the parts left out until the usage file states their
	// quantities, after MissingLead, and MissingMore says how many more the
	// estimate's log names.
	MissingLead, MissingMore string
	// Use lists what the change does to the price of the use left out, after
	// UseLead, and UseMore says how many more the estimate's log names.
	UseLead, UseMore string
	Use              []string
	// UsageFile names the command that writes the usage file, when a part
	// waits for a value.
	UsageFile string
	// ByUse says how many resources cost only what their use adds.
	ByUse string
	// NoCharge says how many resources are free or billed as part of
	// another, so that they are not taken for unmatched ones.
	NoCharge string
	// UsageRead names the usage files the estimate read.
	UsageRead string
	// Billed says how many quantities come from the customer's own bill.
	Billed      string
	Missing     []string
	Apart       string
	ShowAmounts bool
	// ShowChanges says a row states what the change moves, so the table has
	// a column for it.
	ShowChanges bool
	// ShowProjects says the report names its projects, so the table has a
	// column that names each row's.
	ShowProjects bool
	// ShowParts says a row names the part of its resource that it prices, so
	// the table has a column that tells one row of a resource from the next.
	ShowParts    bool
	Rows         []infrastructureRowView
	RowsOmitted  int
	LinesOmitted int
}

type infrastructureRowView struct {
	// Project is empty where the table has no column for it.
	Project, Resource, Part, Service, Period, Amount, Change, Basis string
}

// apart says, once, that the section's figures are not added to the agent's,
// nor one currency to another.
const (
	apartLine           = "The agent figure and these infrastructure figures are not added together."
	apartCurrenciesLine = "The agent figure and these infrastructure figures are not added together, and no currency is added to another."
	notStatedCell       = "Not stated"
	// withheldLine says where withheld infrastructure amounts are kept, as the
	// withheld trace says it of token counts: in the rows, and on GitHub in
	// the check run's machine block. The comment's copy of the block states
	// each estimate without its amount.
	withheldLine          = "The rows carry their amounts."
	withheldLineCheckRuns = "The rows carry their amounts, and so does the check run's machine block."
)

// view lays out the section, nil when no row is outside an agent's. Withheld,
// it names each figure's basis, currency, period and source without its
// amount, and says where the amounts are: checkRuns is false off GitHub, which
// alone has a check run. agent is false where the workflow runs none, so there
// is no agent's figure to keep these apart from, and projects is true of a
// report of several.
func (i Infrastructure) view(shown, checkRuns, agent, projects bool, limits limitsBy) *infrastructureView {
	if len(i.Figures) == 0 {
		return nil
	}
	// The figures openLines states are not said twice: the section holds what
	// it leaves unsaid of them.
	open := func(n int) bool { return shown && n < maxOpenInfrastructure }
	section := &infrastructureView{ShowAmounts: shown, Apart: apartLine, ShowProjects: projects, RowsOmitted: i.RowsOmitted, LinesOmitted: i.FiguresOmitted}
	currencies := map[string]bool{}
	for n, figure := range i.Figures {
		currencies[figure.Currency] = true
		stated := figure.statedLine(shown, limits)
		if !open(n) {
			stated = strings.TrimSpace(stated + " " + figure.Stated.assumedImageSentence())
		}
		switch {
		case !open(n):
			section.Lines = append(section.Lines, figure.line(shown, limits))
		case stated != "" && len(i.Figures) > 1:
			stated = fmt.Sprintf("The %s figure for %s, from %s: %s", figure.Currency, figure.Period, figure.Source.Code(), stated)
		}
		if stated != "" {
			section.Lines = append(section.Lines, stated)
		}
	}
	several := len(currencies) > 1 || i.FiguresOmitted > 0
	switch {
	case agent && several:
		section.Apart = apartCurrenciesLine
	case !agent && several:
		section.Apart = "No currency is added to another."
	case !agent:
		section.Apart = ""
	}
	if !shown {
		withheld := withheldLine
		if checkRuns {
			withheld = withheldLineCheckRuns
		}
		section.Apart = strings.TrimSpace(section.Apart + " " + withheld)
	}
	section.ShowParts = slices.ContainsFunc(i.Rows, func(row InfrastructureRow) bool { return row.Part != "" })
	for _, row := range i.Rows {
		cells := infrastructureRowView{Resource: notStatedCell, Service: notStatedCell, Period: row.Period.String()}
		if projects {
			cells.Project = notStatedCell
			if row.Project != "" {
				cells.Project = row.Project.Code()
			}
		}
		if row.Resource != "" {
			cells.Resource = row.Resource.Code()
		}
		if section.ShowParts {
			cells.Part = notStatedCell
			if row.Part != "" {
				cells.Part = row.Part.Code()
			}
		}
		if row.Service != "" {
			cells.Service = row.Service.Code()
		}
		if row.SpotRead != "" {
			// A Spot price changes as often as daily, so its line says so
			// and names the day it was read.
			cells.Service += ", a Spot price read on " + row.SpotRead + ", which the provider may change any day"
		}
		if shown {
			cells.Amount, cells.Basis = Money(row.Currency, row.Cost.String()), capital(basisWords[row.Basis])
			if row.Change != nil {
				cells.Change, section.ShowChanges = signedMoney(row.Currency, *row.Change), true
			}
		}
		section.Rows = append(section.Rows, cells)
	}
	return section
}

// maxOpenInfrastructure is how many infrastructure figures the comment states
// in the open. The section folded under them states every one.
const maxOpenInfrastructure = 3

// openLines are what a reviewer reads of the infrastructure without opening
// the section: a line for each figure, with what the change moves first and how
// much is left out of it. A comment that withholds amounts has none to state,
// and its section names each figure. titled says the verdict sentence above
// states the one figure and what the change moves, so only what is left out of
// it is said here. sentence is that verdict sentence, and what it says of the
// change under a limit is not said twice. use is what the note says of the use
// left out.
func (i Infrastructure) openLines(shown, titled bool, sentence string, use unstatedUse, limits limitsBy) []string {
	switch {
	case !shown:
		return nil
	case titled:
		first := i.Figures[0].Stated
		if beside := strings.TrimSpace(first.leftOutSentence("the estimate") + " " + first.assumedImageSentence()); beside != "" {
			return []string{beside}
		}
		return nil
	}
	var lines []string
	for _, figure := range i.Figures[:min(len(i.Figures), maxOpenInfrastructure)] {
		line := figure.line(true, limits)
		if len(i.Figures) == 1 {
			if change := figure.change(limits); change != "" && strings.Contains(sentence, change) {
				line = strings.Replace(line, figure.lead(limits), "", 1)
			}
			if of := figure.use(use); of != "" {
				line += " " + of
			}
		}
		if left := figure.Stated.leftOutSentence("it"); left != "" {
			line += " " + left
		}
		if assumed := figure.Stated.assumedImageSentence(); assumed != "" {
			line += " " + assumed
		}
		lines = append(lines, line)
	}
	if more := len(i.Figures) + i.FiguresOmitted - len(lines); more > 0 {
		lines = append(lines, fmt.Sprintf("%d more infrastructure %s in the section below.", more, plural(more, "figure is", "figures are")))
	}
	return lines
}

// line names the figure's basis, what the change moves in it, its amount, period
// and source, what it holds when that is not every resource, and the currency in
// place of the amounts when amounts are withheld.
func (f InfrastructureFigure) line(shown bool, limits limitsBy) string {
	if !shown {
		return fmt.Sprintf("Infrastructure, %s, in %s for %s%s, from %s.", basisWords[f.Basis], f.Currency, f.Period, aside(f.Stated.Covers), f.Source.Code())
	}
	return fmt.Sprintf("Infrastructure, %s: %s%s for %s%s, from %s.", basisWords[f.Basis], f.lead(limits), limits.cents(f.Currency, f.Cost.String()), f.Period, aside(f.Stated.Covers), f.Source.Code())
}

// Covered says of which resources an estimate is that does not hold them all,
// and nothing of one that does.
func Covered(covers string) string {
	switch covers {
	case focusfile.CoversChanges:
		return "for the resources that change"
	case focusfile.CoversPart:
		return "for part of the resources"
	}
	return ""
}

// aside is Covered after a figure's month.
func aside(covers string) string {
	if of := Covered(covers); of != "" {
		return ", " + of
	}
	return ""
}

// unknown says that the parts with a price on both sides of the change cost the
// same after it, and that it adds or changes others too, so nobody knows
// whether the month moves.
func (s StatedNotes) unknown() bool {
	return s.Change != nil && s.Change.Sign() == 0 && (s.Unpriced > 0 || s.OneSided.Sign() != 0)
}

// notKnown is said of a change that unknown finds.
const notKnown = "what the change does to the month is not known"

// change says what the change does to the cost of a month, after the words "the
// change", or notKnown. It is empty when the rows do not say.
func (f InfrastructureFigure) change(limits limitsBy) string {
	if f.Stated.Prior == nil || f.Stated.Change == nil {
		return ""
	}
	change := *f.Stated.Change
	switch change.Sign() {
	case 1:
		return "adds " + limits.cents(f.Currency, change.String()) + " a month"
	case -1:
		return "takes " + limits.cents(f.Currency, unsigned(change).String()) + " a month off"
	}
	if f.Stated.unknown() {
		return notKnown
	}
	return "does not move the month"
}

// lead is change before the amount of the month, because what a pull request
// costs is what its reviewer asks first. It is empty when the rows do not say.
func (f InfrastructureFigure) lead(limits limitsBy) string {
	switch change := f.change(limits); {
	case change == "":
		return ""
	case change == notKnown:
		return change + ", "
	case f.Stated.Change.Sign() == 0:
		return "the change " + change + ", "
	default:
		return "the change " + change + ", to "
	}
}

// use says what the change does to the use that is not in the figure: more
// memory for a function moves no monthly charge and still costs more with each
// run. Where the estimate does not know that, it says of a change that moves
// nothing that the use is left out.
func (f InfrastructureFigure) use(use unstatedUse) string {
	switch {
	case f.Stated.Prior == nil || f.Stated.Change == nil:
		return ""
	case use.prices != nil:
		return capital(use.prices.Said()) + "."
	case use.resources > 0 && f.Stated.Change.Sign() == 0:
		return fmt.Sprintf("The estimate leaves out what the use of %d %s costs.", use.resources, plural(use.resources, "resource", "resources"))
	}
	return ""
}

// unstatedUse is what an estimate's note says of the use the estimate leaves
// out: how many resources cost only what their use adds, and what the change
// does to its price.
type unstatedUse struct {
	resources int
	prices    *focusfile.UsePrices
}

// unstatedUse reads the note. It counts several such resources, and names the
// parts of one, which are all there is to a figure of zero.
func (i Input) unstatedUse() unstatedUse {
	note := i.EstimateNote
	if note == nil || len(i.Ledger.Infrastructure.Figures) != 1 {
		return unstatedUse{}
	}
	use := unstatedUse{note.ByUse, note.Use}
	if use.resources == 0 && i.Ledger.Infrastructure.Figures[0].Cost.Sign() == 0 {
		resources := map[string]bool{}
		for _, part := range note.Missing {
			// A part of a project with no estimate is not what this figure leaves out.
			if !slices.ContainsFunc(note.Projects, func(missing focusfile.MissingProject) bool { return missing.Project == part.Project }) {
				resources[part.Project+"\n"+part.Resource] = true
			}
		}
		use.resources = len(resources)
	}
	return use
}

// leftOutSentence counts the resources and parts the figure, named as
// estimate, does not hold. It is empty when there is none.
func (s StatedNotes) leftOutSentence(estimate string) string {
	var counts []string
	if s.Unmatched > 0 {
		counts = append(counts, fmt.Sprintf("%d %s", s.Unmatched, plural(s.Unmatched, "resource", "resources")))
	}
	if s.LeftOut > 0 {
		counts = append(counts, fmt.Sprintf("%d %s", s.LeftOut, plural(s.LeftOut, "part", "parts")))
	}
	if len(counts) == 0 {
		return ""
	}
	return strings.Join(counts, " and ") + " " + plural(s.Unmatched+s.LeftOut, "is", "are") + " left out of " + estimate + "."
}

// assumedImageSentence says what the figure cannot hold where the image that
// ran before the change was assumed, empty where none was.
func (s StatedNotes) assumedImageSentence() string {
	if !s.AssumedImage {
		return ""
	}
	return "The plan does not hold the image that ran before, so a change of operating system is not in this figure."
}

// signedMoney draws what a change moves with every digit, its sign before the
// currency.
func signedMoney(currency string, change decimal.Decimal) string {
	return signOf(change) + Money(currency, unsigned(change).String())
}

// statedLine says what the figure's rows state beside their amounts, empty
// when they state nothing more: that the workflow stated the currency, what
// the change moves, and how many resources no price matched. Withheld, it
// names no amount. What the change moves stands in the figure's own line.
func (f InfrastructureFigure) statedLine(shown bool, limits limitsBy) string {
	var sentences []string
	if f.Stated.CurrencyStated {
		sentences = append(sentences, fmt.Sprintf("The estimate states no currency, so %s is the currency the workflow stated.", f.Currency))
	}
	if shown && f.Stated.Prior != nil && f.Stated.Change != nil {
		sentences = append(sentences, "Before the change the estimate was "+limits.cents(f.Currency, f.Stated.Prior.String())+" a month.")
		if apart := f.Stated.OneSided; apart.Sign() != 0 {
			if apart.Sign() < 0 {
				apart = decimal.Decimal{}.Sub(apart)
			}
			amount := limits.cents(f.Currency, apart.String())
			if f.Stated.unknown() {
				// The figure's own line says that what the change does is not known.
				sentences = append(sentences, "The difference, "+amount+" a month, is of parts with a price on one side of the change only.")
			} else {
				sentences = append(sentences, "The rest of the difference, "+amount+" a month, is of parts with a price on one side of the change only, so what the change does to their cost is not known.")
			}
		}
	}
	switch {
	case f.Stated.Unmatched == 1 && f.Stated.Resources == 1:
		sentences = append(sentences, "Its one resource is unmatched, and no figure here holds its cost.")
	case f.Stated.Unmatched == 1:
		sentences = append(sentences, fmt.Sprintf("1 of %d resources is unmatched, and no figure here holds its cost.", f.Stated.Resources))
	case f.Stated.Unmatched > 1:
		sentences = append(sentences, fmt.Sprintf("%d of %d resources are unmatched, and no figure here holds their cost.", f.Stated.Unmatched, f.Stated.Resources))
	}
	switch {
	case f.Stated.LeftOut == 1:
		sentences = append(sentences, "1 cost component of a priced resource is left out, and no figure here holds its cost. The estimate's log names it.")
	case f.Stated.LeftOut > 1:
		sentences = append(sentences, fmt.Sprintf("%d cost components of priced resources are left out, and no figure here holds their cost. The estimate's log names each.", f.Stated.LeftOut))
	}
	if counts := f.Stated.qualityCounts(); counts != "" {
		sentences = append(sentences, "Rows by quality: "+counts+".")
	}
	switch {
	case f.Stated.PricesAge > focusfile.Stale:
		sentences = append(sentences, fmt.Sprintf("The prices are stale: they are %d days older than the plan.", f.Stated.PricesAge))
	case f.Stated.PricesAge > focusfile.StaleWarning:
		sentences = append(sentences, fmt.Sprintf("The prices are %d days older than the plan.", f.Stated.PricesAge))
	}
	return strings.Join(sentences, " ")
}

// qualities are the values of costroid/estimate_quality, in the order the
// comment counts them.
var qualities = []string{"complete", "assumed_usage", "defaulted_attribute"}

// qualityCounts counts the priced rows by quality, as "complete 3,
// assumed_usage 1", empty when no row was priced.
func (s StatedNotes) qualityCounts() string {
	var counts []string
	for _, quality := range qualities {
		if n := s.Qualities[quality]; n > 0 {
			counts = append(counts, fmt.Sprintf("%s %d", quality, n))
		}
	}
	return strings.Join(counts, ", ")
}

// missingLead and the list after it name the parts an estimate left out
// for want of a usage key's value, each with the key and its unit price.
const missingLead = "Left out until the usage file states their quantities:"

// waitingLead stands over the same list where there is no figure.
const waitingLead = "Costroid can price these parts once the usage file states their values:"

// useLead stands over what the change does to the price of the use left out.
const useLead = "At the same use, the change moves what a unit of it costs, and no figure here holds that:"

// usageAdvice names the command that writes the usage file, with the file it
// takes. A plan of Terraform is one its reader makes every day. Any other kind
// is a file of the job's, so the sentence links to how one is made.
func usageAdvice(kind string) string {
	const advice = "`costroid infra usage --plan %s` writes a usage file with a line for each value %s does not hold."
	const making = " [How to make that file](https://docs.costroid.com/infrastructure#estimate-a-%s)."
	switch kind {
	case focusfile.PlanChangeSet:
		return fmt.Sprintf(advice+making, focusfile.PlanFile(kind), "the change set", "cloudformation-sam-or-cdk-stack")
	case focusfile.PlanWhatIf:
		return fmt.Sprintf(advice+making, focusfile.PlanFile(kind), "the what-if", "bicep-or-arm-deployment")
	case focusfile.PlanPreview:
		return fmt.Sprintf(advice+making, focusfile.PlanFile(kind), "the preview", "pulumi-stack")
	}
	return fmt.Sprintf(advice, focusfile.PlanFile(kind), "the plan")
}

// withMissing adds the note's parts left out to the section, the unit
// prices only when amounts are shown, and each part's project when the report
// is of several.
func (v *infrastructureView) withMissing(note *focusfile.EstimateNote, shown, projects bool) {
	if v == nil || note == nil {
		return
	}
	if note.ByUse > 0 {
		v.ByUse = fmt.Sprintf("%d %s no fixed monthly charge, and no figure here holds what %s use adds. The estimate's log names the usage-file keys that state it.",
			note.ByUse, plural(note.ByUse, "resource has", "resources have"), plural(note.ByUse, "its", "their"))
	}
	if note.ByUse > 0 || len(note.Missing) > 0 {
		v.UsageFile = usageAdvice(note.Plan)
	}
	if note.Use != nil && shown {
		v.UseLead = useLead
		for _, move := range note.Use.Moves {
			line := capital(inProject(move.Project, projects)) + move.Sentence(func(name string) string { return cleanAddress(name).Code() })
			v.Use = append(v.Use, line+".")
		}
		if note.Use.More > 0 {
			v.UseMore = fmt.Sprintf("The estimate's log names %d more.", note.Use.More)
		}
	}
	v.NoCharge, v.Billed = note.NoCharge(), note.Billed()
	v.UsageRead = usageRead(note)
	v.listMissing(missingLead, note, shown, projects)
}

// waiting lists the parts whose usage keys would give the plan an estimate, nil
// when there is a figure, whose section names them, or nothing waits.
func (i Input) waiting(shown, projects bool) *infrastructureView {
	if i.estimateUnavailable() == "" || len(i.EstimateNote.Missing) == 0 || len(i.Ledger.Infrastructure.Figures) > 0 {
		return nil
	}
	v := &infrastructureView{UsageFile: usageAdvice(i.EstimateNote.Plan)}
	v.listMissing(waitingLead, i.EstimateNote, shown, projects)
	return v
}

// listMissing names the note's parts that wait for a value under the lead.
func (v *infrastructureView) listMissing(lead string, note *focusfile.EstimateNote, shown, projects bool) {
	if len(note.Missing) == 0 {
		return
	}
	v.MissingLead = lead
	for _, part := range note.Missing {
		// The note's reader holds a part's name to lower-case words.
		line := fmt.Sprintf("%s, %s: %s", capital(inProject(part.Project, projects))+cleanAddress(part.Resource).Code(), part.Part, Clean(part.Key).Code())
		if shown {
			line += fmt.Sprintf(", at %s per %s", Money(part.Currency, part.UnitPrice), cleanWords(part.Unit).Code())
		}
		v.Missing = append(v.Missing, line+".")
	}
	if note.More > 0 {
		v.MissingMore = fmt.Sprintf("%d more %s left out the same way, and the estimate's log names %s.", note.More, plural(note.More, "part is", "parts are"), plural(note.More, "it", "each"))
	}
}

// usageRead names the usage files the estimate read, so that a figure one of
// them moved says where it is from. It is empty when there was none.
func usageRead(note *focusfile.EstimateNote) string {
	var names []string
	for _, name := range note.UsageFiles {
		// The note's reader holds a name to characters that close no code span.
		names = append(names, span(name))
	}
	more := note.UsageFilesMore
	switch {
	case len(names) == 0 && more == 0:
		return ""
	case len(names) == 0:
		return fmt.Sprintf("The estimate read %s that its log names.", plural(more, "a usage file", fmt.Sprintf("%d usage files", more)))
	case more > 0:
		names = append(names, fmt.Sprintf("%d more that its log names", more))
	}
	said := "The estimate read the usage " + plural(len(names), "file ", "files ")
	if last := len(names) - 1; last > 0 {
		return said + strings.Join(names[:last], ", ") + " and " + names[last] + "."
	}
	return said + names[0] + "."
}

// severalProjects says that an address alone does not say which resource is
// meant: the report is of two projects or more by name, or of one out of a
// directory of them.
func (i Input) severalProjects() bool {
	if i.manyProjects || i.EstimateNote != nil && i.EstimateNote.Directory {
		return true
	}
	names := map[string]bool{"": true}
	for _, name := range i.Ledger.Infrastructure.Projects {
		names[name] = true
	}
	if i.EstimateNote != nil {
		for _, missing := range i.EstimateNote.Projects {
			names[missing.Project] = true
		}
		for _, part := range i.EstimateNote.Missing {
			names[part.Project] = true
		}
		for _, part := range i.EstimateNote.UnpricedChanges {
			names[part.Project] = true
		}
		for _, lost := range i.EstimateNote.Lost {
			for _, resource := range lost.Resources {
				names[resource.Project] = true
			}
		}
	}
	for _, part := range i.noPriceNamed() {
		names[part.Project] = true
	}
	if i.Opportunities != nil {
		for _, entry := range i.Opportunities.Entries {
			names[entry.Project] = true
		}
	}
	if i.CheaperSettings != nil {
		for _, entry := range i.CheaperSettings.Entries {
			names[entry.Project] = true
		}
	}
	if i.AvoidableCharges != nil {
		for _, entry := range i.AvoidableCharges.Entries {
			names[entry.Project] = true
		}
	}
	return len(names) > 2
}

// inProject names a resource's project before its address, where the report is
// of several and the estimate names this one.
func inProject(project string, several bool) string {
	if !several || project == "" {
		return ""
	}
	return "in " + span(project) + ", "
}

// missingEstimate is how the verdict sentence opens when a figure stands within
// its limit and another estimate is not there.
const missingEstimate = "Not decided, because another estimate is missing"

// estimateLacks says that the figures stand beside an estimate that failed and
// that the verdict sentence does not say so. A reader would take them for the
// whole, so the line that names the failure stands in the open.
func (i Input) estimateLacks(sentence string) bool {
	return i.EstimateNote != nil && i.EstimateNote.Reason != focusfile.ReasonUnchanged && len(i.Ledger.Infrastructure.Figures) > 0 &&
		!strings.HasPrefix(sentence, missingEstimate)
}

// missingProjects says why there is no estimate, and of which projects when the
// note names them. Projects with one reason stand together.
func missingProjects(note *focusfile.EstimateNote, ownBranch bool) string {
	if len(note.Projects) == 0 {
		return " (" + whyMissing(note.Reason, ownBranch) + ")"
	}
	var reasons []string
	named := map[string][]string{}
	for _, project := range note.Projects {
		if named[project.Reason] == nil {
			reasons = append(reasons, project.Reason)
		}
		named[project.Reason] = append(named[project.Reason], span(project.Project))
	}
	said := make([]string, len(reasons))
	for n, reason := range reasons {
		said[n] = " for " + listed(named[reason], 0) + " (" + whyMissing(reason, ownBranch) + ")"
	}
	text := strings.Join(said, ", or")
	if note.ProjectsMore > 0 {
		text += fmt.Sprintf(", nor for %d more", note.ProjectsMore)
	}
	return text
}

// estimateUnavailable is the line that says an estimate the workflow named was
// not there, and why, from the note's closed list. A note outside it is
// dropped.
func (i Input) estimateUnavailable() string {
	if i.EstimateNote == nil || i.EstimateNote.Sentence() == "" {
		return ""
	}
	lead := "Infrastructure estimate: "
	if len(i.Ledger.Infrastructure.Figures) > 0 {
		lead = "Another infrastructure estimate: "
	}
	line := lead + "not available" + missingProjects(i.EstimateNote, i.OwnBranch) + "."
	if i.EstimateNote.Reason == focusfile.ReasonUnchanged {
		// Nothing failed, so no word says that something is missing.
		line = lead + "none, because " + i.EstimateNote.Sentence() + "."
	}
	if known := i.EstimateNote.NoCharge(); known != "" && len(i.Ledger.Infrastructure.Figures) == 0 {
		// Beside a figure, the section counts them.
		line += " " + known
	}
	return line
}
