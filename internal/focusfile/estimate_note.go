package focusfile

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxEstimateNoteBytes bounds the note a reader takes. A note that the
// estimate is not available is under 100 bytes, and one of parts left out
// at most about 2 KiB. A statement of MaxOutcomes projects can add 17 KiB, and
// what a change asks of MaxDeployments clusters about 25 KiB. With every name as
// long as Kubernetes lets it be, the clusters add 120 KiB.
const MaxEstimateNoteBytes = 262144

// The values the note's estimate field takes: the estimate is not
// available, or it left parts out for want of their quantities.
const (
	notAvailable = "not_available"
	partsLeftOut = "left_out"
)

// MaxMissing bounds the parts a note of parts left out names; More counts
// the rest.
const MaxMissing = 5

// MaxMissingProjects bounds the projects with no estimate that a note names.
const MaxMissingProjects = 100

// The reasons an estimate is not available. ReasonNoFile is the file's or
// the plan's absence; the others are the action's, for a plan it could not
// read or price.
const (
	ReasonNoFile         = "no_file"
	ReasonNotAPlanFile   = "not_a_plan_file"
	ReasonPlanFailed     = "plan_failed"
	ReasonPlanUnreadable = "plan_unreadable"
	ReasonNoTerraform    = "no_terraform"
	ReasonShowFailed     = "show_failed"
	ReasonNoPriceBundle  = "no_price_bundle"
	ReasonPricesNotBuilt = "prices_not_built"
	ReasonPriceKeyNotSet = "price_key_not_set"
	ReasonNothingPriced  = "nothing_priced"
	// ReasonPastMost is of a plan the change reaches and the run left out,
	// because it reaches more of them than one run makes.
	ReasonPastMost = "past_most"
	// ReasonNoTime is of a plan the run did not start, because the time it had
	// for its plans was over.
	ReasonNoTime = "no_time"
	// ReasonOtherCommit is of an estimate that nothing shows to be of the
	// commit under review, as one that a comment's run made of the default
	// branch.
	ReasonOtherCommit = "other_commit"
	// ReasonUnchanged is no fault: the change set holds no change.
	ReasonUnchanged = "infrastructure_unchanged"
	// ReasonNoProject is no fault either: the commit leaves no project to plan.
	ReasonNoProject = "no_project"
)

// forkNoSecret and forkNoKey end the reasons that a fork can be the cause of.
const (
	forkNoSecret = ", or a fork's pull request got no secret"
	forkNoKey    = ", as on a fork's pull request that gets no secret"
)

// WithoutFork is a reason's sentence for a change that comes from no fork.
func WithoutFork(sentence string) string {
	return strings.TrimSuffix(strings.TrimSuffix(sentence, forkNoSecret), forkNoKey)
}

// reasonSentences are the reasons a note can state, each with the words the
// comment and the job log print for it. The list is closed, so a note never
// carries text of its own to the comment.
var reasonSentences = map[string]string{
	ReasonNoFile:         "the step before it failed or did not run, as its log says" + forkNoSecret,
	ReasonNotAPlanFile:   "the plan the workflow names is neither terraform show -json output nor a saved plan file",
	ReasonPlanFailed:     "the plan ended in an error, so it holds nothing to price, as the job log says",
	ReasonPlanUnreadable: "Costroid could not read the plan or its usage file, as the job log says",
	ReasonNoTerraform:    "the plan is a saved plan, and neither terraform nor tofu is on the runner's PATH to read it",
	ReasonShowFailed:     "terraform show -json could not read the saved plan, as the job log says",
	ReasonNoPriceBundle:  "the prices the workflow names hold no price bundle",
	ReasonPricesNotBuilt: "the prices the plan needs could not be built, as the job log says, and the cache kept none",
	ReasonPriceKeyNotSet: "the plan's Google Cloud resources need an API key to be priced, and the step had none" + forkNoKey,
	ReasonNothingPriced:  "each resource of the plan is free, waits for a quantity that the plan does not hold or has no price yet, as the job log says",
	ReasonPastMost:       "the change reaches more plans than one run makes",
	ReasonNoTime:         "the run had no time left to plan it",
	ReasonOtherCommit:    "nothing shows that the plan is of the newest commit, as the job log says",
	ReasonUnchanged:      "the template changes nothing in the stack, so there is nothing to price",
	ReasonNoProject:      "no project of this change was planned at this commit, so there is nothing to price",
}

// Reason says whether a reason is on the closed list.
func Reason(reason string) bool {
	_, ok := reasonSentences[reason]
	return ok
}

// EstimateNote is the note left beside the rows for the report: that an
// estimate the workflow named is not available, and why, or the parts
// infra estimate left out for want of a quantity, each with its unit price,
// and how many resources have no charge of their own.
// The agent's job writes it, so a reader takes a reason from the closed list,
// a source that passes CheckSource, parts whose every field reads in its one
// form, and nothing else.
type EstimateNote struct {
	Estimate string `json:"estimate"`
	Reason   string `json:"reason,omitempty"`
	Source   string `json:"source"`
	// Projects names the first MaxMissingProjects projects whose estimate is not
	// available, and ProjectsMore counts the rest. An estimate that names no
	// project leaves both out, for a list with one name missing would read as
	// the whole. An earlier release passes over both.
	Projects     []MissingProject `json:"projects,omitempty"`
	ProjectsMore int              `json:"projects_more,omitempty"`
	NoteParts
	// Statement names the projects whose plan was read and priced no part, for
	// the job that sends the rows. An earlier release passes over it.
	Statement *Statement `json:"statement,omitempty"`
	// UsageFiles names the first maxUsageFiles usage files the estimate read,
	// and UsageFilesMore counts the rest and those whose name the comment
	// could not show.
	UsageFiles     []string `json:"usage_files,omitempty"`
	UsageFilesMore int      `json:"usage_files_more,omitempty"`
	// Directory says that the plans came as a directory of projects. One plan
	// of it is one of many, so the comment names its project though it stands
	// alone. An earlier release passes over it.
	Directory bool `json:"directory,omitempty"`
	// Plan is the kind of file the estimate was made from, empty for a plan of
	// Terraform and for plans of several kinds. The comment then says which file
	// costroid infra usage takes. An earlier release passes over it.
	Plan string `json:"plan,omitempty"`
	// Kubernetes is what the change asks of the clusters its manifests are
	// deployed to. It stands beside an estimate, or alone. An earlier release
	// passes over it.
	Kubernetes *Kubernetes `json:"kubernetes,omitempty"`
	// Unchanged is what the workflow could have read and did not, because the
	// change does not reach it. An earlier release passes over it.
	Unchanged *Unchanged `json:"unchanged,omitempty"`
	// Lost is what stood before a change that leaves nothing with a price, an
	// entry for each month and currency. It stands beside an estimate that is
	// missing. An earlier release passes over it.
	Lost []Lost `json:"lost,omitempty"`
}

// Unchanged is what the month leaves out because the change does not reach it:
// so many plans of the workflow's list, and the deployments of its clusters.
type Unchanged struct {
	Plans      int  `json:"plans,omitempty"`
	Kubernetes bool `json:"kubernetes,omitempty"`
}

// Check holds what is left out to its form. One that names nothing is none.
func (u Unchanged) Check() error {
	if !counted(u.Plans) || u == (Unchanged{}) {
		return errors.New("what the change does not reach is not in its one form")
	}
	return nil
}

// Sentence says what the month leaves out, in the words of the host for the
// change, such as pull request.
func (u Unchanged) Sentence(change string) string {
	return u.leftOut("the ") + " that the " + change + " does not change."
}

// Claim is Sentence for a title that has said of the change what the month is
// of, and has no room to say it twice.
func (u Unchanged) Claim() string { return u.leftOut("") + "." }

// leftOut names what is left out. article stands before a number of plans.
func (u Unchanged) leftOut(article string) string {
	var left []string
	switch {
	case u.Plans == 1:
		left = append(left, "1 Terraform plan")
	case u.Plans > 1:
		left = append(left, fmt.Sprintf("%s%d Terraform plans", article, u.Plans))
	}
	if u.Kubernetes {
		left = append(left, "the Kubernetes deployments")
	}
	return "This month leaves out " + strings.Join(left, " and ")
}

// OfOthers is what the note says beside a reason that the figures of other
// projects answer: of clusters, and of what the change does not reach. It is nil
// when the note says nothing of either.
func (u *EstimateNote) OfOthers() *EstimateNote {
	if u == nil || u.Kubernetes == nil && u.Unchanged == nil {
		return nil
	}
	return &EstimateNote{Estimate: partsLeftOut, Source: u.Source, Kubernetes: u.Kubernetes, Unchanged: u.Unchanged}
}

// NoteParts is what a note says of the figures that stand: what they leave out,
// and what they count that nothing charges for. Missing also names the parts of
// a plan whose reason is ReasonNothingPriced: stating their keys is what gives
// that plan an estimate.
type NoteParts struct {
	// Missing names the first MaxMissing parts left out for want of a
	// usage key's value, and More counts the rest.
	Missing []MissingPart `json:"left_out,omitempty"`
	More    int           `json:"more,omitempty"`
	// ByUse counts the resources with no fixed monthly charge whose use no
	// one stated, when there are several: the comment counts them in one
	// line, and Missing leaves their parts out.
	ByUse int `json:"by_use,omitempty"`
	// Use is what the change does to the price of the use left out, nil when a
	// unit of it costs what it did. An earlier release passes over it.
	Use *UsePrices `json:"use,omitempty"`
	// Free and PartOf count the resources with no charge of their own:
	// those the provider charges nothing for, and those another resource
	// is charged for.
	Free   int `json:"free,omitempty"`
	PartOf int `json:"part_of,omitempty"`
	// UnpricedChanges names the first MaxUnpriced parts the change adds or
	// changes that have no price, or a price on one side of it only, and
	// UnpricedChangesMore counts the rest.
	UnpricedChanges     []UnpricedPart `json:"unpriced_changes,omitempty"`
	UnpricedChangesMore int            `json:"unpriced_changes_more,omitempty"`
	// NoPrice names the first MaxUnpriced parts of the plan after the change
	// that have no price, whether the change reaches them or not: those that
	// had one before it first, and then whole resources. NoPriceMore counts
	// the rest. Of them all, HadPrice counts those that had one, and
	// NoPriceWhole the whole resources. An earlier release passes over the
	// four.
	NoPrice      []NoPricePart `json:"no_price,omitempty"`
	NoPriceMore  int           `json:"no_price_more,omitempty"`
	HadPrice     int           `json:"had_price,omitempty"`
	NoPriceWhole int           `json:"no_price_whole,omitempty"`
	// FromBill counts the quantities the usage file has from a bill, an entry
	// for each month.
	FromBill []BillQuantities `json:"from_bill,omitempty"`
	// BillsTogether says the months of FromBill in one sentence, for a report
	// that has no room for one each. No note states it.
	BillsTogether bool `json:"-"`
}

// Check holds the parts to their forms.
func (p NoteParts) Check() error {
	if !counted(p.More) || !counted(p.ByUse) || !counted(p.Free) || !counted(p.PartOf) || !counted(p.UnpricedChangesMore) || !counted(p.NoPriceMore) || !counted(len(p.NoPrice)+p.NoPriceMore) || !counted(p.HadPrice) || !counted(p.NoPriceWhole) {
		return errors.New("a count of parts is out of its bounds")
	}
	if len(p.Missing) > MaxMissing || len(p.UnpricedChanges) > MaxUnpriced || len(p.NoPrice) > MaxUnpriced || len(p.FromBill) > maxBillMonths {
		return errors.New("the parts left out are not in their one form")
	}
	for _, part := range p.Missing {
		if err := part.check(); err != nil {
			return fmt.Errorf("the parts left out: %w", err)
		}
	}
	if p.Use != nil {
		if err := p.Use.Check(); err != nil {
			return fmt.Errorf("the parts left out: %w", err)
		}
	}
	for _, part := range p.UnpricedChanges {
		if err := part.check(); err != nil {
			return fmt.Errorf("the parts with no price: %w", err)
		}
	}
	if most := len(p.NoPrice) + p.NoPriceMore; p.HadPrice > most || p.NoPriceWhole > most {
		return errors.New("more parts had a price before the change, or are whole resources, than have no price")
	}
	had, whole := 0, 0
	for _, part := range p.NoPrice {
		if err := part.check(); err != nil {
			return fmt.Errorf("the parts of the plan with no price: %w", err)
		}
		if part.Key != "" && (len(part.Key) > maxMissingName || !missingName.MatchString(part.Key)) {
			return errors.New("the parts of the plan with no price: a part's usage key is not one a mapping declares")
		}
		if part.HadPrice {
			had++
		}
		if part.Part == "" {
			whole++
		}
	}
	if had > p.HadPrice || whole > p.NoPriceWhole {
		return errors.New("more parts of the plan with no price are named than counted")
	}
	for _, quantities := range p.FromBill {
		if err := quantities.check(); err != nil {
			return err
		}
	}
	return nil
}

func (p NoteParts) empty() bool { return reflect.DeepEqual(p, NoteParts{}) }

// notePlain is the note without its methods, as encoding/json writes it.
type notePlain EstimateNote

// noteFile is the note as its file holds it. Beside an estimate that is missing,
// the parts of the figures that stand are under a key of their own. An earlier
// release passes over that key, and refuses such a note that holds them where
// they are otherwise.
type noteFile struct {
	notePlain
	Beside *NoteParts `json:"beside,omitempty"`
}

// MarshalJSON writes the note as its file holds it.
func (u EstimateNote) MarshalJSON() ([]byte, error) {
	file := noteFile{notePlain: notePlain(u)}
	if u.Reason != "" {
		beside := u.NoteParts
		file.NoteParts = NoteParts{}
		if u.Reason == ReasonNothingPriced {
			file.Free, file.PartOf, beside.Free, beside.PartOf = u.Free, u.PartOf, 0, 0
		}
		if !beside.empty() {
			file.Beside = &beside
		}
	}
	return json.Marshal(file)
}

// The kinds of file an estimate is made from beside a plan of Terraform.
const (
	PlanChangeSet = "change_set"
	PlanWhatIf    = "what_if"
	PlanPreview   = "preview"
)

// PlanFile is the name the guides give the file of a kind of plan, for a line
// that cannot name the file itself.
func PlanFile(kind string) string {
	switch kind {
	case PlanChangeSet:
		return "change-set.json"
	case PlanWhatIf:
		return "what-if.json"
	case PlanPreview:
		return "preview.json"
	}
	return "plan.json"
}

// MissingProject is a project whose estimate is not available, and why.
type MissingProject struct {
	Project string `json:"project"`
	Reason  string `json:"reason"`
}

// Sentence is the words for the reason.
func (p MissingProject) Sentence() string { return reasonSentences[p.Reason] }

// Check holds the project to what a note writes.
func (p MissingProject) Check() error {
	switch {
	case !IsProjectName(p.Project):
		return errors.New("a project is not a name an estimate writes")
	case !(EstimateNote{Reason: p.Reason}).Failed():
		return errors.New("a project's reason is none this release knows")
	}
	return nil
}

// OfProject is the note with the project it is of, when it says that the
// project's estimate is not available.
func (u EstimateNote) OfProject(project string) EstimateNote {
	if project != "" && u.Failed() {
		u.Projects, u.ProjectsMore = []MissingProject{{Project: project, Reason: u.Reason}}, 0
	}
	return u
}

// Failed says that the note is of an estimate that is missing. A template that
// changes nothing and a commit with no project to plan are no fault.
func (u EstimateNote) Failed() bool {
	return u.Sentence() != "" && u.Reason != ReasonUnchanged && u.Reason != ReasonNoProject
}

// BillQuantities counts the quantities of an estimate that are of one month's
// bill.
type BillQuantities struct {
	// Month is the billed month, as 2026-11.
	Month string `json:"month"`
	// Own are those the bill holds of the resource itself, and Similar those
	// that are the middle value of others of its kind.
	Own     int `json:"own"`
	Similar int `json:"similar"`
}

// maxBillMonths bounds the months a note names. Each project's usage file
// is of one.
const maxBillMonths = 12

func (q BillQuantities) check() error {
	if _, err := time.Parse(billMonth, q.Month); err != nil || !counted(q.Own) || !counted(q.Similar) || q.Own+q.Similar == 0 {
		return errors.New("the note's count of quantities from a bill is not in its one form")
	}
	return nil
}

// billMonth is how a note and a usage file write a month.
const billMonth = "2006-01"

// Sentence says how many quantities are of the bill.
func (q BillQuantities) Sentence() string {
	at, err := time.Parse(billMonth, q.Month)
	if err != nil {
		return ""
	}
	return q.comeFrom("your bill of " + at.Format("January 2006"))
}

// comeFrom says how many quantities are of the bills named.
func (q BillQuantities) comeFrom(bills string) string {
	come := func(n int) string {
		if n == 1 {
			return "1 quantity comes from "
		}
		return fmt.Sprintf("%d quantities come from ", n)
	}
	switch {
	case q.Own+q.Similar == 0:
		return ""
	case q.Similar == 0:
		return come(q.Own) + bills + "."
	case q.Own == 0:
		return come(q.Similar) + "similar resources on " + bills + "."
	}
	return fmt.Sprintf("%s%s and %d from similar resources.", come(q.Own), bills, q.Similar)
}

// WithBill is the note with the counts of the quantities from a bill.
func (u EstimateNote) WithBill(counts []BillQuantities) EstimateNote {
	u.FromBill = nil
	for _, more := range counts {
		if more.Own+more.Similar == 0 {
			continue
		}
		n := slices.IndexFunc(u.FromBill, func(q BillQuantities) bool { return q.Month == more.Month })
		switch {
		case n >= 0:
			u.FromBill[n].Own, u.FromBill[n].Similar = bounded(u.FromBill[n].Own+more.Own), bounded(u.FromBill[n].Similar+more.Similar)
		case len(u.FromBill) < maxBillMonths:
			u.FromBill = append(u.FromBill, more)
		}
	}
	slices.SortFunc(u.FromBill, func(a, b BillQuantities) int { return strings.Compare(a.Month, b.Month) })
	return u
}

// Billed says how many of the estimate's quantities are of a bill, empty when
// none is.
func (u EstimateNote) Billed() string {
	if u.BillsTogether && len(u.FromBill) > 1 {
		return billedTogether(u.FromBill)
	}
	var said []string
	for _, quantities := range u.FromBill {
		said = append(said, quantities.Sentence())
	}
	return strings.Join(said, " ")
}

// billedTogether counts the quantities of several months, which are in order.
func billedTogether(months []BillQuantities) string {
	var all BillQuantities
	for _, quantities := range months {
		all.Own, all.Similar = all.Own+quantities.Own, all.Similar+quantities.Similar
	}
	first, err := time.Parse(billMonth, months[0].Month)
	last, lastErr := time.Parse(billMonth, months[len(months)-1].Month)
	if err != nil || lastErr != nil {
		return ""
	}
	return all.comeFrom(fmt.Sprintf("your bills of %d months from %s to %s", len(months), first.Format("January 2006"), last.Format("January 2006")))
}

// maxUsageFiles is how many usage files a note names. Each project can have one
// of its own.
const maxUsageFiles = 5

// usageFileName is a path the comment can show inside a code span.
var usageFileName = regexp.MustCompile(`^[A-Za-z0-9._/][A-Za-z0-9._/@+ -]*$`)

func isUsageFile(name string) bool {
	return len(name) <= maxMissingResource && usageFileName.MatchString(name)
}

// WithUsageFile is the note with the usage file the estimate read, and the
// same note when it read none.
func (u EstimateNote) WithUsageFile(name string) EstimateNote {
	switch {
	case name == "":
	case isUsageFile(name):
		u.UsageFiles = []string{name}
	default:
		u.UsageFilesMore = 1
	}
	return u
}

// usageFilesWith names the usage files of two notes together, one that both
// read once.
func (u EstimateNote) usageFilesWith(later EstimateNote) ([]string, int) {
	more := slices.DeleteFunc(slices.Clone(later.UsageFiles), func(name string) bool { return slices.Contains(u.UsageFiles, name) })
	return first(maxUsageFiles, u.UsageFiles, more, u.UsageFilesMore+later.UsageFilesMore)
}

// MaxUnpriced is how many of the unpriced parts of a change a note names.
const MaxUnpriced = 5

// UnpricedPart is a part of a resource the change adds or changes that has no
// price. No part is the whole resource.
type UnpricedPart struct {
	// Project is the project whose plan holds the resource, when the estimate
	// names one.
	Project  string `json:"project,omitempty"`
	Resource string `json:"resource"`
	Part     string `json:"part,omitempty"`
}

// NoPricePart is a part of the plan after the change that has no price.
type NoPricePart struct {
	UnpricedPart
	// HadPrice says that it had one before the change.
	HadPrice bool `json:"had_price,omitempty"`
	// Key is the usage key that nobody stated and that decides its price, empty
	// where no key does.
	Key string `json:"usage_key,omitempty"`
}

// rank orders the parts by what a reader looks at first.
func (p NoPricePart) rank() int {
	switch {
	case p.HadPrice:
		return 0
	case p.Part == "":
		return 1
	}
	return 2
}

// check holds the part's fields to their forms.
func (p UnpricedPart) check() error {
	switch {
	case !address(p.Resource):
		return errors.New("a part's resource is not an address")
	case p.Project != "" && !IsProjectName(p.Project):
		return errors.New("a part's project is not a name an estimate writes")
	case p.Part != "" && (len(p.Part) > maxMissingName || !partName.MatchString(p.Part)):
		return errors.New("a part's name is not one a mapping gives")
	}
	return nil
}

// address says whether a text can be a resource's address, as a row names it.
func address(text string) bool {
	return text != "" && utf8.RuneCountInString(text) <= maxMissingResource && !strings.ContainsAny(text, "\x00\n\r`")
}

// WithUnpriced is the note with the parts the change adds or changes that
// have no price.
func (u EstimateNote) WithUnpriced(parts []UnpricedPart) EstimateNote {
	kept := min(len(parts), MaxUnpriced)
	u.UnpricedChanges, u.UnpricedChangesMore = parts[:kept], len(parts)-kept
	return u
}

// WithNoPrice is the note with the parts of the plan that have no price.
func (u EstimateNote) WithNoPrice(parts []NoPricePart) EstimateNote {
	u.NoPrice, u.NoPriceMore = noPrice(parts, nil, 0)
	u.HadPrice, u.NoPriceWhole = 0, 0
	for _, part := range parts {
		if part.HadPrice {
			u.HadPrice++
		}
		if part.Part == "" {
			u.NoPriceWhole++
		}
	}
	return u
}

// noPrice is first for parts with no price: those that had one before the
// change are the first to be named, and whole resources come before parts.
func noPrice(a, b []NoPricePart, more int) ([]NoPricePart, int) {
	all := slices.Concat(a, b)
	slices.SortStableFunc(all, func(a, b NoPricePart) int {
		return cmp.Compare(a.rank(), b.rank())
	})
	return first(MaxUnpriced, all, nil, more)
}

// WithoutCharge is the note with the counts of the resources that have no
// charge of their own.
func (u EstimateNote) WithoutCharge(free, partOf int) EstimateNote {
	u.Free, u.PartOf = free, partOf
	return u
}

// NoCharge says how many resources have no charge of their own, so that no
// reader takes them for resources Costroid does not know. It is empty when
// there is none.
func (u EstimateNote) NoCharge() string {
	free, partOf := fmt.Sprintf("%d are", u.Free), fmt.Sprintf("%d are", u.PartOf)
	if u.Free == 1 {
		free = "1 is"
	}
	if u.PartOf == 1 {
		partOf = "1 is"
	}
	switch {
	case u.Free+u.PartOf == 0:
		return ""
	case u.Free == 1 && u.PartOf == 0:
		return "1 resource is known and has no charge of its own: it is free."
	case u.Free == 0 && u.PartOf == 1:
		return "1 resource is known and has no charge of its own: it is billed as part of another resource."
	case u.PartOf == 0:
		return fmt.Sprintf("%d resources are known and have no charge of their own: they are free.", u.Free)
	case u.Free == 0:
		return fmt.Sprintf("%d resources are known and have no charge of their own: they are billed as part of another resource.", u.PartOf)
	}
	return fmt.Sprintf("%d resources are known and have no charge of their own: %s free, and %s billed as part of another resource.", u.Free+u.PartOf, free, partOf)
}

// MissingPart is a part an estimate left out because no one gave its
// quantity: the resource, the part, the usage key that gives it, and the
// unit price it would be priced at.
type MissingPart struct {
	// Project is the project whose plan holds the resource, when the estimate
	// names one.
	Project  string `json:"project,omitempty"`
	Resource string `json:"resource"`
	Part     string `json:"part"`
	Key      string `json:"usage_key"`
	// Currency, UnitPrice and Unit are empty in the copy of a report's object that
	// withholds amounts, and a note states all three.
	Currency  string `json:"currency,omitempty"`
	UnitPrice string `json:"unit_price,omitempty"`
	Unit      string `json:"unit,omitempty"`
}

// maxCounted bounds a count a note states.
const maxCounted = 1_000_000

func counted(n int) bool { return n >= 0 && n <= maxCounted }

// Bounds of a missing part's texts: a resource address as an estimate's
// row names it, and the names of a mapping's parts, keys and units.
const (
	maxMissingResource = 256
	maxMissingName     = 64
	// MaxPartName is the most bytes the name of a part takes. A reader refuses a
	// note that holds a longer one.
	MaxPartName = maxMissingName
)

var (
	currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
	unitPrice    = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,12})?$`)
	missingName  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._/-]*$`)
	// partName is a mapping's name for a part: lower-case words, which the
	// comment shows as words.
	partName = regexp.MustCompile(`^[a-z0-9]+( [a-z0-9]+)*$`)
)

// LeftOut is the note of parts an estimate left out for want of their
// quantities, the first MaxMissing of them named, and of the count of
// resources whose use alone costs.
func LeftOut(source string, parts []MissingPart, byUse int) EstimateNote {
	return EstimateNote{Estimate: partsLeftOut, Source: source, NoteParts: NoteParts{ByUse: byUse}}.WithMissing(parts)
}

// WithMissing is the note with the parts that wait for a usage key's value, the
// first MaxMissing of them named.
func (u EstimateNote) WithMissing(parts []MissingPart) EstimateNote {
	kept := min(len(parts), MaxMissing)
	u.Missing, u.More = parts[:kept], bounded(len(parts)-kept)
	return u
}

// NotAvailable is the note for a source whose file was not there.
func NotAvailable(source string) EstimateNote {
	return NotAvailableFor(source, ReasonNoFile)
}

// NotAvailableFor is the note for a source whose estimate was not made, for
// a reason on the closed list.
func NotAvailableFor(source, reason string) EstimateNote {
	return EstimateNote{Estimate: notAvailable, Reason: reason, Source: source}
}

// PastMost is the note for the projects a run left out because the change
// reaches more of them than it plans, the first MaxMissingProjects of them named.
func PastMost(source string, projects []string) EstimateNote {
	note := NotAvailableFor(source, ReasonPastMost)
	named := projects[:min(len(projects), MaxMissingProjects)]
	for _, project := range named {
		note.Projects = append(note.Projects, MissingProject{Project: project, Reason: ReasonPastMost})
	}
	note.ProjectsMore = bounded(len(projects) - len(named))
	return note
}

// With is the one note of two estimates whose rows are in the same file, this
// one and a later one. An estimate that is missing stays missing when another
// one is there, so its reason stands. Of two reasons the note keeps the one
// that says the least is known, and the later of two alike. The parts two
// estimates left out are named together, and what they count is added up, also
// beside one that is missing: they are of the figures that stand.
func (u EstimateNote) With(later EstimateNote) EstimateNote {
	both := later
	if u.weight() > later.weight() {
		both.Estimate, both.Reason, both.Source = u.Estimate, u.Reason, u.Source
		both.Projects, both.ProjectsMore = u.Projects, u.ProjectsMore
	} else if u.weight() == later.weight() {
		both.Projects, both.ProjectsMore = u.projectsWith(later)
		if leftOut(u.Reason) < leftOut(later.Reason) {
			both.Reason = u.Reason
		}
	}
	both.Statement = u.statementWith(later)
	both.Directory = u.Directory || later.Directory
	switch {
	case later.manifestsAlone() || later.tellsNoFigure():
		both.Plan = u.Plan
	case u.tellsNoFigure():
	case u.Plan != later.Plan && !u.manifestsAlone():
		both.Plan = ""
	}
	both.Kubernetes = u.kubernetesWith(later)
	if both.Unchanged == nil {
		// One job of a run finds it, so two notes do not both state it.
		both.Unchanged = u.Unchanged
	}
	both.UsageFiles, both.UsageFilesMore = u.usageFilesWith(later)
	both.NoteParts = u.partsWith(later.NoteParts)
	both.Lost = u.lostWith(later)
	return both
}

// tellsNoFigure says that the note is of an estimate that is missing and says
// nothing of another.
func (u EstimateNote) tellsNoFigure() bool { return u.Reason != "" && u.NoteParts.empty() }

// partsWith is what two notes say of the figures that stand.
func (u EstimateNote) partsWith(later NoteParts) NoteParts {
	both := NoteParts{ByUse: bounded(u.ByUse + later.ByUse), Use: u.useWith(later.Use), Free: bounded(u.Free + later.Free), PartOf: bounded(u.PartOf + later.PartOf)}
	both.FromBill = u.WithBill(slices.Concat(u.FromBill, later.FromBill)).FromBill
	both.Missing, both.More = first(MaxMissing, u.Missing, later.Missing, u.More+later.More)
	both.UnpricedChanges, both.UnpricedChangesMore = first(MaxUnpriced, u.UnpricedChanges, later.UnpricedChanges, u.UnpricedChangesMore+later.UnpricedChangesMore)
	both.NoPrice, both.NoPriceMore = noPrice(u.NoPrice, later.NoPrice, u.NoPriceMore+later.NoPriceMore)
	most := len(both.NoPrice) + both.NoPriceMore
	both.HadPrice, both.NoPriceWhole = min(u.HadPrice+later.HadPrice, most), min(u.NoPriceWhole+later.NoPriceWhole, most)
	return both
}

// projectsWith names the projects of two notes together, and none when one of
// them names none. A project that both name keeps the later reason.
func (u EstimateNote) projectsWith(later EstimateNote) ([]MissingProject, int) {
	if len(u.Projects) == 0 || len(later.Projects) == 0 {
		return nil, 0
	}
	earlier := slices.DeleteFunc(slices.Clone(u.Projects), func(p MissingProject) bool {
		return slices.ContainsFunc(later.Projects, func(q MissingProject) bool { return q.Project == p.Project })
	})
	all := slices.Concat(earlier, later.Projects)
	slices.SortStableFunc(all, func(a, b MissingProject) int { return cmp.Compare(leftOut(a.Reason), leftOut(b.Reason)) })
	return first(MaxMissingProjects, all, nil, u.ProjectsMore+later.ProjectsMore)
}

// leftOut orders the reasons of projects with no estimate: one whose plan was
// tried comes before one the run had no time for, and before one past the most
// it makes.
func leftOut(reason string) int {
	switch reason {
	case ReasonNoTime:
		return 1
	case ReasonPastMost:
		return 2
	}
	return 0
}

// weight orders the notes by how little they leave known: no project, parts
// left out, no change, nothing priced, and an estimate that was not made.
func (u EstimateNote) weight() int {
	switch u.Reason {
	case ReasonNoProject:
		return -1
	case "":
		return 0
	case ReasonUnchanged:
		return 1
	case ReasonNothingPriced:
		return 2
	}
	return 3
}

// first is the first limit entries of two lists, and how many are left with
// those the lists did not name.
func first[T any](limit int, a, b []T, more int) ([]T, int) {
	all := slices.Concat(a, b)
	kept := min(len(all), limit)
	return all[:kept], bounded(more + len(all) - kept)
}

// bounded holds a sum of counts to what a note can state.
func bounded(n int) int { return min(n, maxCounted) }

// Sentence is the words for the note's reason.
func (u EstimateNote) Sentence() string {
	return reasonSentences[u.Reason]
}

// ParseEstimateNote reads a note and holds it to the closed list.
func ParseEstimateNote(data []byte) (EstimateNote, error) {
	if len(data) > MaxEstimateNoteBytes {
		return EstimateNote{}, fmt.Errorf("focusfile: the note is over %d bytes", MaxEstimateNoteBytes)
	}
	var file noteFile
	if err := json.Unmarshal(data, &file); err != nil {
		return EstimateNote{}, fmt.Errorf("focusfile: the note: %w", err)
	}
	note := EstimateNote(file.notePlain)
	if err := note.NoteParts.Check(); err != nil {
		return EstimateNote{}, fmt.Errorf("focusfile: the note: %w", err)
	}
	if !counted(note.ProjectsMore) || !counted(note.UsageFilesMore) {
		return EstimateNote{}, errors.New("focusfile: the note states a count out of its bounds")
	}
	if len(note.UsageFiles) > maxUsageFiles || slices.ContainsFunc(note.UsageFiles, func(name string) bool { return !isUsageFile(name) }) {
		return EstimateNote{}, errors.New("focusfile: the note's usage files are not in their one form")
	}
	switch note.Estimate {
	case notAvailable:
		if note.Sentence() == "" {
			return EstimateNote{}, errors.New("focusfile: the note states a reason this release does not know")
		}
		own := note.NoteParts
		if note.Reason == ReasonNothingPriced {
			own.Free, own.PartOf = 0, 0
		}
		if !own.empty() {
			return EstimateNote{}, errors.New("focusfile: a note that the estimate is not available names parts left out of it")
		}
		if len(note.Projects) > MaxMissingProjects || len(note.Projects) == 0 && note.ProjectsMore != 0 || len(note.Projects) > 0 && !note.Failed() {
			return EstimateNote{}, errors.New("focusfile: the note's projects are not in their one form")
		}
		for _, project := range note.Projects {
			if err := project.Check(); err != nil {
				return EstimateNote{}, fmt.Errorf("focusfile: the note: %w", err)
			}
		}
		if file.Beside != nil {
			if err := file.Beside.Check(); err != nil {
				return EstimateNote{}, fmt.Errorf("focusfile: the note, beside the estimate that is missing: %w", err)
			}
			note.NoteParts = note.partsWith(*file.Beside)
		}
	case partsLeftOut:
		if note.Reason != "" || file.Beside != nil || len(note.Projects)+note.ProjectsMore+len(note.Lost) != 0 ||
			note.NoteParts.empty() && len(note.UsageFiles)+note.UsageFilesMore == 0 && note.Statement == nil && !note.Directory && note.Kubernetes == nil && note.Unchanged == nil {
			return EstimateNote{}, errors.New("focusfile: the note of parts left out is not in its one form")
		}
	default:
		return EstimateNote{}, errors.New("focusfile: the note states no estimate this release knows")
	}
	if note.Statement != nil {
		if err := note.Statement.check(); err != nil {
			return EstimateNote{}, fmt.Errorf("focusfile: the note: %w", err)
		}
	}
	if note.Kubernetes != nil {
		if err := note.Kubernetes.Check(); err != nil {
			return EstimateNote{}, fmt.Errorf("focusfile: the note: %w", err)
		}
	}
	if len(note.Lost) > maxLost {
		return EstimateNote{}, errors.New("focusfile: the note states a cost before the change for too many months")
	}
	for _, lost := range note.Lost {
		if err := lost.check(); err != nil {
			return EstimateNote{}, fmt.Errorf("focusfile: the note: %w", err)
		}
	}
	if note.Unchanged != nil {
		if err := note.Unchanged.Check(); err != nil {
			return EstimateNote{}, fmt.Errorf("focusfile: the note: %w", err)
		}
	}
	if err := CheckSource(note.Source); err != nil {
		return EstimateNote{}, fmt.Errorf("focusfile: the note's source %w", err)
	}
	return note, nil
}

// check holds a missing part's fields to their forms.
func (p MissingPart) check() error {
	switch {
	case !address(p.Resource):
		return errors.New("a part's resource is not an address")
	case p.Project != "" && !IsProjectName(p.Project):
		return errors.New("a part's project is not a name an estimate writes")
	case len(p.Part) > maxMissingName || !partName.MatchString(p.Part):
		return errors.New("a part's name is not one a mapping gives")
	case len(p.Key) > maxMissingName || !missingName.MatchString(p.Key):
		return errors.New("a part's usage key is not one a mapping declares")
	case len(p.Unit) > maxMissingName || !missingName.MatchString(p.Unit):
		return errors.New("a part's unit is not one a price states")
	case !currencyCode.MatchString(p.Currency):
		return errors.New("a part's currency is not an ISO 4217 code")
	case !unitPrice.MatchString(p.UnitPrice):
		return errors.New("a part's unit price is not a decimal")
	}
	return nil
}
