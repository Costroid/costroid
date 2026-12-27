package focusfile

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/decimal"
)

// Kubernetes is what a change asks of the clusters it is deployed to, read from
// its manifests. It is no estimate, and nothing of it is in a figure. A note
// carries it to the report, and the result object to the next report on the
// commit.
type Kubernetes struct {
	// Deployments names the first MaxDeployments, one for each cluster or
	// environment the workflow renders, and More counts the rest.
	Deployments []Deployment `json:"deployments"`
	More        int          `json:"deployments_omitted,omitempty"`
}

// What the estimate prices of a deployment: its volumes and load balancers, or
// its pods too, where the cloud bills them by what they request. NotAsked and
// NotAskedPods are the same two where nobody asked for the plan it would price,
// Unavailable and UnavailablePods where the report holds no estimate of it, and
// PricedByNobody is a data centre of the team's own.
const (
	PricedApart     = "volumes_and_load_balancers"
	PricedPods      = "pods_too"
	NotAsked        = "not_asked"
	NotAskedPods    = "not_asked_pods_too"
	Unavailable     = "not_available"
	UnavailablePods = "not_available_pods_too"
	PricedByNobody  = "no_region"
)

var priced = []string{"", PricedApart, PricedPods, NotAsked, NotAskedPods, Unavailable, UnavailablePods, PricedByNobody}

// paysPods says that the cloud bills the pods by what they request, so no node
// holds them.
func (d Deployment) paysPods() bool {
	return d.Priced == PricedPods || d.Priced == NotAskedPods || d.Priced == UnavailablePods
}

// MaxDeployments and MaxWorkloads bound what a note names: the deployments, and
// the workloads of each.
const (
	MaxDeployments = 5
	MaxWorkloads   = 10
)

// UnnamedDeployment is the project of the one deployment that has no name.
const UnnamedDeployment = "kubernetes"

// Deployment is what the manifests of one deployment ask for before the change
// and after it.
type Deployment struct {
	// Name is what the workflow calls it, such as production, and empty where
	// it reads one alone.
	Name string `json:"name,omitempty"`
	// Unread says that the manifests of this commit could not be read, and
	// then nothing else is stated.
	Unread bool `json:"unread,omitempty"`
	// New says that there were no manifests before the change to compare with.
	New bool `json:"new,omitempty"`
	// Gone says that there were manifests before the change and none after it.
	Gone bool `json:"gone,omitempty"`
	// Least and Most are the requests of the pods that run all the time, with
	// every autoscaler at its least and at its most.
	Least RequestChange `json:"least,omitzero"`
	Most  RequestChange `json:"most,omitzero"`
	// EachNode is what DaemonSets ask of every node they run on.
	EachNode RequestChange `json:"each_node,omitzero"`
	// Workloads are the first MaxWorkloads that the change moves, More counts
	// the rest, and Unchanged those it leaves alone.
	Workloads []Workload `json:"workloads,omitempty"`
	More      int        `json:"workloads_omitted,omitempty"`
	Unchanged int        `json:"workloads_unchanged,omitempty"`
	// Priced says what of it the estimate beside it prices: a value of priced,
	// empty where costroid.yml states no cluster for it.
	Priced string `json:"priced,omitempty"`
	// Volumes is the storage of the volumes the manifests claim, in bytes, and
	// LoadBalancers counts what a cloud makes for their Services, Ingresses and
	// Gateways.
	Volumes       CountChange `json:"volume_bytes,omitzero"`
	LoadBalancers CountChange `json:"load_balancers,omitzero"`
	// Custom names resources of other kinds that the change moves and that hold
	// containers or requests: an operator makes their pods. MoreCustom counts
	// those past MaxWorkloads.
	Custom     []CustomResource `json:"custom_resources,omitempty"`
	MoreCustom int              `json:"custom_resources_omitted,omitempty"`
	// ValuesNotRead names the first MaxNotRead releases that the change moves and
	// that were rendered without some of their values, and MoreNotRead counts the
	// rest. What they ask for is in the numbers, as far as it could be read.
	ValuesNotRead []ValuesNotRead `json:"values_not_read,omitempty"`
	MoreNotRead   int             `json:"values_not_read_omitted,omitempty"`
	// SourcesNotRead names the first MaxNotRead sources of values that nobody read
	// and that no release shows, and MoreSources counts the rest: a number of pods
	// can rest on one, and nothing says which.
	SourcesNotRead []ValueSource `json:"sources_not_read,omitempty"`
	MoreSources    int           `json:"sources_not_read_omitted,omitempty"`
	// Node is the machine the room is priced on, nil where the team names none.
	Node *Node `json:"node,omitempty"`
	// NotPriced says what the estimate does not price of the volumes and the load
	// balancers that the change moves.
	NotPriced NotPriced `json:"not_priced,omitzero"`
}

// NotPriced is what an estimate leaves out of the volumes and the load balancers
// that a change moves.
type NotPriced struct {
	// Of is NotPricedAll or NotPricedPart, and empty where nothing is left out.
	Of string `json:"of"`
	// NoDefaultClass says that each claim left out names no storage class, and
	// nothing says what disk the cluster's default one makes.
	NoDefaultClass bool `json:"no_default_class,omitempty"`
	// ConfigKey is the key of the deployment's entry in costroid.yml that cures
	// it: ConfigRegion, ConfigDefaultClass, or empty where none does. The report's
	// own object holds it, and a note does not.
	ConfigKey string `json:"config_key,omitempty"`
}

// The values of NotPriced. A note and an object hold the first two. The third is
// for what an earlier report asked, whose object is of a version that cannot say
// what its estimate left out.
const (
	NotPricedAll    = "all"
	NotPricedPart   = "part"
	NotPricedUntold = "untold"

	ConfigRegion       = "region"
	ConfigDefaultClass = "storage_classes.default"
)

// notHeld is NotPriced where an estimate was made of the deployment, or where
// the one that was asked for leaves all of it out. It is the zero one otherwise.
func (d Deployment) notHeld() NotPriced {
	switch {
	case d.NotPriced.Of == NotPricedUntold:
		return NotPriced{}
	case d.Priced == PricedApart || d.Priced == PricedPods:
		return d.NotPriced
	case d.Priced == Unavailable || d.Priced == UnavailablePods:
		if d.NotPriced.Of == NotPricedAll {
			return d.NotPriced
		}
	}
	return NotPriced{}
}

// ForReport is the deployment as the report's own object holds it: with
// NotPriced where the comment says that something has no price, and the key that
// the comment names for it.
func (d Deployment) ForReport() Deployment {
	d.NotPriced, d.Gone = d.notHeld(), d.Gone && d.Moves()
	if d.NotPriced.NoDefaultClass {
		d.NotPriced.ConfigKey = ConfigDefaultClass
	}
	if moved, _ := d.moved(); moved != "" && d.Priced == "" {
		d.NotPriced = NotPriced{Of: NotPricedAll, ConfigKey: ConfigRegion}
	}
	return d
}

// Requests is what pods ask a cluster for: CPU in thousandths of a vCPU, memory
// in bytes, and devices such as nvidia.com/gpu by their name.
type Requests struct {
	CPU     int64            `json:"cpu_millis,omitempty"`
	Memory  int64            `json:"memory_bytes,omitempty"`
	Devices map[string]int64 `json:"devices,omitempty"`
}

// RequestChange is a request before the change and after it.
type RequestChange struct {
	Before Requests `json:"before,omitzero"`
	After  Requests `json:"after,omitzero"`
}

// CountChange is a count before the change and after it.
type CountChange struct {
	Before int64 `json:"before,omitempty"`
	After  int64 `json:"after,omitempty"`
}

// WorkloadName names an object of the manifests.
type WorkloadName struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
}

// CustomResource is a resource of another kind that the change moves.
type CustomResource struct {
	WorkloadName
	// Note says why a resource of a kind that is counted elsewhere is not counted
	// here: empty, or NoteOperatorRefuses.
	Note string `json:"note,omitempty"`
}

// ValuesNotRead is a release and where the values come from that it was rendered
// without, as a HelmRelease of Flux and a Secret that only the cluster holds. A
// manifest holds it too, in the annotation manifests.NotReadAnnotation.
type ValuesNotRead struct {
	WorkloadName
	// From names the first MaxNotRead of the sources, and More counts the rest.
	From []ValueSource `json:"values_from"`
	More int           `json:"values_from_omitted,omitempty"`
}

// ValueSource is where a value comes from that nobody read. An object of a
// cluster has a Kind, a Namespace and a Name, a secret store the Name of its
// kind, a variable its Name, and an encrypted file none of them.
type ValueSource struct {
	Type      string `json:"type"`
	Kind      string `json:"kind,omitempty"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name,omitempty"`
}

// The types of a ValueSource: an object of a cluster, a secret store, a variable
// that the job does not hold, and a file that the repository holds encrypted.
const (
	SourceObject        = "object"
	SourceSecretStore   = "secret_store"
	SourceVariable      = "variable"
	SourceEncryptedFile = "encrypted_file"
)

var (
	storeName    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9.-]{0,62}$`)
	variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
)

// Check says whether its names are ones that a note can hold.
func (s ValueSource) Check() bool {
	switch s.Type {
	case SourceObject:
		return WorkloadName{s.Kind, s.Namespace, s.Name}.IsObject()
	case SourceSecretStore:
		return storeName.MatchString(s.Name) && s.Kind+s.Namespace == ""
	case SourceVariable:
		return variableName.MatchString(s.Name) && s.Kind+s.Namespace == ""
	}
	return s == ValueSource{Type: SourceEncryptedFile}
}

func (s ValueSource) said(code func(string) string) string {
	switch s.Type {
	case SourceObject:
		return s.Kind + " " + code(WorkloadName{s.Kind, s.Namespace, s.Name}.Path())
	case SourceSecretStore:
		return "the secret store " + code(s.Name)
	case SourceVariable:
		return "the variable " + code(s.Name)
	}
	return "an encrypted file"
}

// MaxNotRead bounds the releases that a deployment names for the values nobody
// read, the sources of each, and the sources that no release shows.
const MaxNotRead = 5

// Check says whether each name is one that a note can hold. How many sources a
// note names is the note's to check.
func (v ValuesNotRead) Check() bool {
	return v.IsObject() && len(v.From) > 0 && counted(v.More) && !slices.ContainsFunc(v.From, func(s ValueSource) bool { return !s.Check() })
}

// line says of the release what is not in the count.
func (v ValuesNotRead) line(code func(string) string) string {
	from := make([]string, len(v.From))
	for n, source := range v.From {
		from[n] = source.said(code)
	}
	if v.More > 0 {
		from = append(from, fmt.Sprintf("%d more", v.More))
	}
	return v.Kind + " " + code(v.Path()) + " was rendered without the values of " + series(from) + ", which this check did not read. What they set, such as a number of pods, is not in this count."
}

// notReadLines name the releases that were rendered without some of their
// values.
func (d Deployment) notReadLines(code func(string) string) []string {
	var lines []string
	for _, of := range d.ValuesNotRead {
		lines = append(lines, of.line(code))
	}
	switch more := "more "; {
	case d.MoreNotRead == 0:
	case d.MoreNotRead == 1:
		if len(lines) == 0 {
			more = ""
		}
		lines = append(lines, "1 "+more+"release was rendered without values that this check did not read. The log of the job that rendered it names them.")
	default:
		if len(lines) == 0 {
			more = ""
		}
		lines = append(lines, fmt.Sprintf("%d %sreleases were rendered without values that this check did not read. The log of the job that rendered them names each.", d.MoreNotRead, more))
	}
	return lines
}

// sourcesLine names the sources that nobody read and that no release shows, and
// is empty where there is none.
func (d Deployment) sourcesLine(code func(string) string) string {
	all := len(d.SourcesNotRead) + d.MoreSources
	if all == 0 {
		return ""
	}
	of, value, changes, them := "These manifests were", "the values of ", "they change", "them"
	if d.Name != "" {
		of = code(d.Name) + " was"
	}
	if all == 1 {
		value, changes, them = "the value of ", "it changes", "it"
	}
	var from []string
	for _, source := range d.SourcesNotRead {
		from = append(from, source.said(code))
	}
	log := ""
	switch {
	case d.MoreSources == 0:
	case len(from) > 0:
		from = append(from, fmt.Sprintf("%d more", d.MoreSources))
	default:
		sources := "sources"
		if all == 1 {
			sources = "source"
		}
		from, log = []string{fmt.Sprintf("%d %s", all, sources)}, " The log of the job that rendered the manifests names "+them+"."
	}
	return of + " read without " + value + series(from) + ", and nothing here shows what " + changes + ". A number of pods can rest on " + them + "." + log
}

// NoteOperatorRefuses is of a resource whose operator refuses to run fewer pods,
// so that they stay as they are.
const NoteOperatorRefuses = "operator_refuses"

// Workload is one that the change moves. A side it is not on is nil.
type Workload struct {
	WorkloadName
	// Runs is when its pods run: a value of runs.
	Runs   string `json:"runs"`
	Before *Pods  `json:"before,omitempty"`
	After  *Pods  `json:"after,omitempty"`
	// Notes are what a reader has to know of it, each a key of workloadNotes.
	Notes []string `json:"notes,omitempty"`
}

// Pods is how many pods a workload has, from its autoscaler's least to its
// most, and what one asks for.
type Pods struct {
	Least int64    `json:"least"`
	Most  int64    `json:"most"`
	Each  Requests `json:"each,omitzero"`
}

// When the pods of a workload run: all the time, on every node, or only while
// there is work.
const (
	RunsAlways   = "always"
	RunsEachNode = "each_node"
	RunsAtTimes  = "at_times"
)

var runs = []string{RunsAlways, RunsEachNode, RunsAtTimes}

// What a note says of a workload.
const (
	NoteScalesOnCPU     = "scales_on_cpu"
	NoteScalesOnMemory  = "scales_on_memory"
	NoteVertical        = "vertical_autoscaler"
	NoteNoCount         = "no_count"
	NoteNoCPURequest    = "no_cpu_request"
	NoteNoMemoryRequest = "no_memory_request"
	NoteKeepsVolumes    = "keeps_volumes"
)

// workloadNotes are the sentences of the notes, each for a workload's name. The
// list is closed, so a note carries no text of its own to the comment.
var workloadNotes = map[string]string{
	NoteScalesOnCPU:     "%s scales on CPU use as a share of the CPU it asks for. When a pod asks for more, the same load runs fewer pods, and when it asks for less, more pods.",
	NoteScalesOnMemory:  "%s scales on memory use as a share of the memory it asks for. When a pod asks for more, the same load runs fewer pods, and when it asks for less, more pods.",
	NoteVertical:        "A VerticalPodAutoscaler sets what the pods of %s ask for as they run. The manifests hold only where they start.",
	NoteNoCount:         "%s states no number of pods and is counted as one. Something outside these manifests may scale it.",
	NoteNoCPURequest:    "%s has a container that asks for no CPU, which counts as none.",
	NoteNoMemoryRequest: "%s has a container that asks for no memory, which counts as none.",
	NoteKeepsVolumes:    "%s loses pods and keeps their volumes, which are billed until someone deletes their claims.",
}

// maxRequest bounds each number of a request, so that no sum of them runs over.
const maxRequest = 1 << 60

func clamp(n int64) int64 { return max(-maxRequest, min(n, maxRequest)) }

func times(value, n int64) int64 {
	if n != 0 && value > maxRequest/n {
		return maxRequest
	}
	return value * n
}

// Plus adds a request to this one.
func (r Requests) Plus(more Requests) Requests {
	sum := Requests{CPU: clamp(r.CPU + more.CPU), Memory: clamp(r.Memory + more.Memory), Devices: maps.Clone(r.Devices)}
	for name, count := range more.Devices {
		if sum.Devices == nil {
			sum.Devices = map[string]int64{}
		}
		sum.Devices[name] = clamp(sum.Devices[name] + count)
	}
	return sum
}

// negative is the request with every number below zero, to take it off another.
func (r Requests) negative() Requests {
	devices := maps.Clone(r.Devices)
	for name := range devices {
		devices[name] = -devices[name]
	}
	return Requests{CPU: -r.CPU, Memory: -r.Memory, Devices: devices}
}

// Times is the request of so many pods.
func (r Requests) Times(pods int64) Requests {
	all := Requests{CPU: times(r.CPU, pods), Memory: times(r.Memory, pods)}
	for name, count := range r.Devices {
		if all.Devices == nil {
			all.Devices = map[string]int64{}
		}
		all.Devices[name] = times(count, pods)
	}
	return all
}

// Equal says that two requests ask for the same.
func (r Requests) Equal(other Requests) bool {
	return slices.Equal(r.amounts(), other.amounts())
}

// amount is one thing a request asks for.
type amount struct {
	unit  string
	count int64
}

// The units of an amount that is no device.
const (
	unitCPU    = "vCPU"
	unitMemory = "GiB"
)

// amounts are what the request asks for that is not zero, in the order a
// sentence names them.
func (r Requests) amounts() []amount {
	all := []amount{{unitCPU, r.CPU}, {unitMemory, r.Memory}}
	for _, name := range slices.Sorted(maps.Keys(r.Devices)) {
		all = append(all, amount{name, r.Devices[name]})
	}
	return slices.DeleteFunc(all, func(a amount) bool { return a.count == 0 })
}

func (a amount) String() string {
	size, below, unit := decimal.FromInt(a.count), "", a.unit
	switch a.unit {
	case unitCPU:
		size = size.DivPow10(3)
	case unitMemory:
		bytes := int64(1 << 30)
		if a.count < bytes {
			bytes, unit = 1<<20, "MiB"
		}
		size = size.Quo(decimal.FromInt(bytes), 3)
		if size.Sign() == 0 {
			size, below = decimal.MustParse("0.001"), "under "
		}
	default:
		// Markdown makes a link of a word that opens with www. The name is
		// the manifests' own, so it is shown without it.
		for strings.HasPrefix(unit, "www.") {
			unit = strings.TrimPrefix(unit, "www.")
		}
	}
	return below + size.String() + " " + unit
}

// String is the request in words, such as "0.5 vCPU, 1 GiB".
func (r Requests) String() string {
	var said []string
	for _, a := range r.amounts() {
		said = append(said, a.String())
	}
	if len(said) == 0 {
		return "nothing"
	}
	return strings.Join(said, ", ")
}

// IsZero says that nothing is asked for, so that a note leaves it out.
func (r Requests) IsZero() bool { return len(r.amounts()) == 0 }

// IsZero says that nothing is asked for on either side.
func (c RequestChange) IsZero() bool { return c.Before.IsZero() && c.After.IsZero() }

// Said is by how much the change moves the request, such as "2 vCPU more and
// 4 GiB less", and empty when it does not. What goes up and what goes down
// stand apart, for one does not pay for the other.
func (c RequestChange) Said() string {
	moved := c.After.Plus(c.Before.negative())
	var more, less []string
	for _, a := range moved.amounts() {
		if a.count > 0 {
			more = append(more, a.String())
			continue
		}
		a.count = -a.count
		less = append(less, a.String())
	}
	var said []string
	if len(more) > 0 {
		said = append(said, series(more)+" more")
	}
	if len(less) > 0 {
		said = append(said, series(less)+" less")
	}
	return strings.Join(said, " and ")
}

// series is a list in a sentence.
func series(items []string) string {
	if last := len(items) - 1; last > 0 {
		return strings.Join(items[:last], ", ") + " and " + items[last]
	}
	return strings.Join(items, "")
}

// asBefore stands for a request that the change does not move.
const asBefore = "as much as before"

// Claim says in one sentence what the change asks of the cluster, to follow the
// name of the deployment.
func (d Deployment) Claim() string {
	if d.Unread {
		return "the manifests of this commit could not be read, as the job log says."
	}
	least, most, each := d.Least.Said(), d.Most.Said(), d.EachNode.Said()
	if node := d.Node.priced(); node != nil && least+most != "" {
		return d.claimOn(node, least, most)
	}
	switch {
	case least != "" && least == most:
		return "the change asks the cluster for " + least + "."
	case least != "" || most != "":
		return "the change asks the cluster for " + cmp.Or(least, asBefore) + ", and for " + cmp.Or(most, asBefore) + " when it is scaled out."
	case each != "":
		return "the change asks each node for " + each + "."
	}
	billed, _ := d.moved()
	switch {
	case len(d.Workloads) > 0 && d.More == 0 && !slices.ContainsFunc(d.Workloads, func(w Workload) bool { return w.Runs != RunsAtTimes }):
		if billed != "" {
			return "the change moves only pods that do not run all the time, and asks for " + billed + "."
		}
		return "the change moves only pods that do not run all the time."
	case billed != "":
		return "the change asks for " + billed + ", and for as much CPU and memory as before."
	case len(d.Workloads) > 0:
		return "the change asks the cluster for " + asBefore + ", and moves the pods listed below."
	case d.Moves():
		if without := d.withoutSources(); !without.Moves() {
			return "the change does not move what the pods ask for, as far as this check could read."
		}
		return "the change does not move what the pods ask for, and moves what is listed below."
	}
	return "the change does not move what the pods ask for."
}

// claimOn is the claim with what the room is worth on a node.
func (d Deployment) claimOn(node *Node, least, most string) string {
	said := "the change asks the cluster for " + cmp.Or(least, asBefore) + node.said(d.Least) + "."
	if least != most {
		said += " When it is scaled out, it asks for " + cmp.Or(most, asBefore) + node.said(d.Most) + "."
	}
	return said
}

// NotEstimated is the deployment for a report whose estimate of what the cloud
// bills apart from the nodes is not there.
func (d Deployment) NotEstimated() Deployment {
	switch d.Priced {
	case PricedApart:
		d.Priced = Unavailable
	case PricedPods:
		d.Priced = UnavailablePods
	}
	return d
}

// Unpriced is the deployment without the price of the room it asks for.
func (d Deployment) Unpriced() Deployment {
	d.Node = nil
	return d
}

func (d Deployment) withoutAmounts() Deployment {
	if node := d.Node.priced(); node != nil {
		d.Node = &Node{Type: node.Type, Region: node.Region, Unpriced: nodeWithheld}
	}
	return d
}

// WithoutAmounts is the same for a comment that withholds amounts, nil for nil.
func (k *Kubernetes) WithoutAmounts() *Kubernetes {
	if k == nil {
		return nil
	}
	withheld := Kubernetes{Deployments: slices.Clone(k.Deployments), More: k.More}
	for n, d := range withheld.Deployments {
		withheld.Deployments[n] = d.withoutAmounts()
	}
	return &withheld
}

// Sentence is the claim, with what it leaves out.
func (d Deployment) Sentence() string {
	said := d.Claim()
	if each := d.EachNode.Said(); each != "" && d.AsksCluster() {
		said += " It asks each node for " + each + "."
	}
	if d.New && d.Moves() {
		said += " There were no manifests before it to compare with, so all of it counts as new."
	}
	if d.Gone && d.Moves() {
		said += " Its command prints nothing after the change. If it only moved to another file, correct its line in DEPLOYMENTS and this figure goes away."
	}
	if (d.NotPriced.Of == NotPricedAll || d.NotPriced.Of == NotPricedPart) && (d.Priced == PricedApart || d.Priced == PricedPods) {
		said += " The estimate leaves out " + d.apart() + " that the change moves."
	}
	return said
}

// AsksCluster says that the change moves what the pods that run all the time ask
// the cluster for.
func (d Deployment) AsksCluster() bool { return d.Least.Said()+d.Most.Said() != "" }

// Moves says that there is more to say of the deployment than that the change
// leaves it alone.
func (d Deployment) Moves() bool {
	return d.Unread || len(d.Workloads)+d.More+len(d.Custom)+d.MoreCustom+len(d.ValuesNotRead)+d.MoreNotRead+len(d.SourcesNotRead)+d.MoreSources > 0 || d.billed(noCode) != ""
}

func (d Deployment) withoutSources() Deployment {
	d.SourcesNotRead, d.MoreSources = nil, 0
	return d
}

// MovesNodes says that the change moves what the nodes have to hold.
func (d Deployment) MovesNodes() bool {
	return !d.paysPods() && (d.AsksCluster() || d.EachNode.Said() != "")
}

// NodesLine says when what the deployments ask for moves the bill, and is empty
// where none of it is for the nodes to hold. code writes a name as code.
func NodesLine(deployments []Deployment, code func(string) string) string {
	moved, named := false, true
	for _, d := range deployments {
		if d.MovesNodes() {
			moved, named = true, named && d.Node != nil
		}
	}
	if !moved {
		return ""
	}
	said := "Where a cluster has nodes of its own, the bill moves when a node is added or removed, and a change that fits in the free room adds nothing."
	if named {
		return said
	}
	return said + " To read what the room is worth, state a node of the cluster under " + code("kubernetes") + " in " + code("costroid.yml") + ". EKS Fargate and GKE Autopilot bill what each pod asks for: for that price, state " + code("billed_by: requests") + " there."
}

// Lines are what a reader has to know beside the table of a deployment. code
// writes a name as code.
func (d Deployment) Lines(code func(string) string) []string {
	if d.Unread {
		return nil
	}
	var lines []string
	switch {
	case d.More == 1 && len(d.Workloads) == 0:
		lines = append(lines, "The change moves 1 workload, more than this comment has room to name.")
	case d.More > 0 && len(d.Workloads) == 0:
		lines = append(lines, fmt.Sprintf("The change moves %d workloads, more than this comment has room to name.", d.More))
	case d.More > 0:
		lines = append(lines, fmt.Sprintf("The change moves %d more, which this table leaves out.", d.More))
	}
	for _, w := range d.Workloads {
		for _, note := range w.Notes {
			lines = append(lines, fmt.Sprintf(workloadNotes[note], code(w.Path())))
		}
	}
	lines = append(lines, d.customLines(code)...)
	lines = append(lines, d.notReadLines(code)...)
	if line := d.sourcesLine(code); line != "" {
		lines = append(lines, line)
	}
	billed := d.billed(code)
	if billed != "" {
		lines = append(lines, billed)
	}
	if d.paysPods() && d.AsksCluster() {
		line := "The cloud bills these pods by what they ask for"
		switch {
		case d.Priced == UnavailablePods:
			line += "." + d.wherePriced(code, false)
		case d.Priced == PricedPods:
			line += ", so the estimate holds them."
		case billed != "":
			line += ", so that plan holds them too."
		default:
			line += "." + d.wherePriced(code, false)
		}
		lines = append(lines, line)
	}
	if room := d.roomLine(code); room != "" {
		lines = append(lines, room)
	}
	return lines
}

// partKinds are the objects of Flux and the releases of helmfile. One stands
// among the custom resources for a part of what it deploys that was not read: the
// rest is counted.
var partKinds = []string{"HelmRelease", "HelmfileRelease", "Kustomization", "ResourceSet"}

// customLines name the resources whose pods an operator makes, those whose
// operator refuses the change and those of Flux and helmfile apart from the others.
func (d Deployment) customLines(code func(string) string) []string {
	var lines, named, unread []string
	for _, of := range d.Custom {
		name := of.Kind + " " + code(of.Path())
		if of.Note == NoteOperatorRefuses {
			lines = append(lines, "The operator of "+name+" refuses to run fewer pods, so they stay as they are and are not in this count.")
			continue
		}
		if slices.Contains(partKinds, of.Kind) {
			unread = append(unread, name)
			continue
		}
		named = append(named, name)
	}
	if len(unread) > 0 {
		lines = append(lines, "The change also moves a part of "+series(unread)+" that this check did not read, so what it asks for is not in this count.")
	}
	switch {
	case d.MoreCustom > 0 && len(named) == 0:
		named = []string{fmt.Sprintf("%d of other kinds", d.MoreCustom)}
	case d.MoreCustom > 0:
		named = append(named, fmt.Sprintf("%d more", d.MoreCustom))
	case len(named) == 0:
		return lines
	}
	return append([]string{"The change also moves " + series(named) + ". An operator makes the pods of such a resource, so what they ask for is not in this count."}, lines...)
}

// noCode writes a name as it stands.
func noCode(name string) string { return name }

// billed says what the change moves that is billed apart from the nodes, and
// where its price is. It is empty when there is nothing.
func (d Deployment) billed(code func(string) string) string {
	said, one := d.moved()
	if said == "" {
		return ""
	}
	if d.NotPriced.Of == NotPricedUntold && (d.Priced == PricedApart || d.Priced == PricedPods) {
		return "The change also asks for " + said + "."
	}
	return "The change also asks for " + said + "." + cmp.Or(d.leftOut(code, one), d.wherePriced(code, one))
}

// moved is by how much the change moves the volumes and the load balancers, and
// whether that is one thing. It is empty when it moves neither.
func (d Deployment) moved() (said string, one bool) {
	var all []string
	if moved := d.Volumes.After - d.Volumes.Before; moved != 0 {
		all = append(all, RequestChange{Before: Requests{Memory: d.Volumes.Before}, After: Requests{Memory: d.Volumes.After}}.Said()+" of volumes")
	}
	if moved := d.LoadBalancers.After - d.LoadBalancers.Before; moved != 0 {
		word := "more"
		if moved < 0 {
			moved, word = -moved, "fewer"
		}
		balancers := "load balancers"
		if moved == 1 {
			balancers, one = "load balancer", len(all) == 0
		}
		all = append(all, fmt.Sprintf("%d %s %s", moved, balancers, word))
	}
	return series(all), one
}

// wherePriced says where the price is of what is billed apart from the nodes,
// which may be one thing.
func (d Deployment) wherePriced(code func(string) string, one bool) string {
	their, them := "their", "them"
	if one {
		their, them = "its", "it"
	}
	switch d.Priced {
	case "":
		return " For " + their + " price, state the cluster's region under " + code("kubernetes") + " in " + code("costroid.yml") + "."
	case NotAsked, NotAskedPods:
		return " For " + their + " price, write " + their + " plan with " + code("--billed") + " and run " + code("costroid infra estimate") + " on it."
	case Unavailable, UnavailablePods:
		return " There is no price for " + them + " this time."
	case PricedByNobody:
		return ""
	}
	return " The estimate prices " + them + "."
}

// leftOut says what the estimate leaves out of what the change moves and, where
// the team can state it, what is missing. It is empty where the estimate holds
// all of it, or is not there for another reason.
func (d Deployment) leftOut(code func(string) string, one bool) string {
	them := "them"
	if one {
		them = "it"
	}
	left := d.notHeld()
	all := left.Of == NotPricedAll
	cure := " State the disk of the cluster's default class as " + code("default") + " under " + code("storage_classes") + " in " + code("costroid.yml") + "."
	switch {
	case left.Of == "":
		return ""
	case all && left.NoDefaultClass:
		return " The estimate leaves " + them + " out, because the volume claims name no storage class." + cure
	case all:
		return " The estimate leaves " + them + " out, and the job log says why."
	case left.NoDefaultClass:
		return " The estimate leaves out the volume claims that name no storage class." + cure
	}
	return " The estimate leaves out " + d.apart() + " that the change moves, and the job log says why."
}

// apart names what of the deployment is billed apart from the nodes. NotPriced
// does not say which of the two has no price.
func (d Deployment) apart() string {
	switch {
	case d.NotPriced.NoDefaultClass || d.LoadBalancers == CountChange{}:
		return "volumes"
	case d.Volumes == CountChange{}:
		return "load balancers"
	}
	return "volumes or load balancers"
}

// counted is how many pods a workload has, in words.
func (p Pods) counted(runs string) string {
	switch {
	case runs == RunsEachNode:
		return "1 on each node"
	case p.Least == p.Most:
		return fmt.Sprint(p.Least)
	}
	return fmt.Sprintf("%d to %d", p.Least, p.Most)
}

// all is what the pods of a workload ask for together, in words.
func (p Pods) all(runs string) string {
	least, most := p.Each.Times(p.Least), p.Each.Times(p.Most)
	switch {
	case runs == RunsEachNode:
		return p.Each.String() + " on each node"
	case runs == RunsAtTimes:
		return most.String() + " while it runs"
	case least.Equal(most):
		return least.String()
	}
	return least.String() + " to " + most.String()
}

// Path is the object's name, after its namespace when the manifests state one.
func (n WorkloadName) Path() string {
	if n.Namespace == "" {
		return n.Name
	}
	return n.Namespace + "/" + n.Name
}

// Cells are the workload's cells of a table: how many pods, and what one and
// what all of them ask for, before the change and after it.
func (w Workload) Cells() [5]string {
	cells := [5]string{"", "none", "none", "none", "none"}
	var counts []string
	for n, side := range []*Pods{w.Before, w.After} {
		if side == nil {
			counts = append(counts, "none")
			continue
		}
		counts = append(counts, side.counted(w.Runs))
		cells[1+n], cells[3+n] = side.Each.String(), side.all(w.Runs)
	}
	cells[0] = counts[0]
	if counts[0] != counts[1] {
		cells[0] += ", then " + counts[1]
	}
	return cells
}

// ForDeployments is the note that holds what a change asks of its clusters.
func ForDeployments(source string, deployments []Deployment) EstimateNote {
	kept := min(len(deployments), MaxDeployments)
	return EstimateNote{Estimate: partsLeftOut, Source: source, Kubernetes: &Kubernetes{Deployments: deployments[:kept], More: len(deployments) - kept}}
}

// AskedOf is the note with what the change asks of these clusters, and one of
// nothing else where there is none.
func (u *EstimateNote) AskedOf(clusters Kubernetes) *EstimateNote {
	note := EstimateNote{Estimate: partsLeftOut, Source: DefaultSource}
	if u != nil {
		note = *u
	}
	note.Kubernetes = &clusters
	return &note
}

// OfPlan says that the note tells of a plan, and not of manifests alone.
func (u *EstimateNote) OfPlan() bool { return u != nil && !u.manifestsAlone() }

// manifestsAlone says that the note is of Kubernetes manifests and of no plan.
func (u EstimateNote) manifestsAlone() bool {
	of := u.Kubernetes
	u.Kubernetes = nil
	return of != nil && reflect.DeepEqual(u, EstimateNote{Estimate: partsLeftOut, Source: u.Source})
}

// OfClusters is what the note says of clusters and nothing else of it, nil when
// it says nothing of them.
func (u *EstimateNote) OfClusters() *EstimateNote {
	if u == nil || u.Kubernetes == nil {
		return nil
	}
	return &EstimateNote{Estimate: partsLeftOut, Source: u.Source, Kubernetes: u.Kubernetes}
}

// kubernetesWith is what two notes say of clusters together. A deployment that
// both name is the later one's.
func (u EstimateNote) kubernetesWith(later EstimateNote) *Kubernetes {
	switch {
	case u.Kubernetes == nil:
		return later.Kubernetes
	case later.Kubernetes == nil:
		return u.Kubernetes
	}
	earlier := slices.DeleteFunc(slices.Clone(u.Kubernetes.Deployments), func(d Deployment) bool {
		return slices.ContainsFunc(later.Kubernetes.Deployments, func(o Deployment) bool { return o.Name == d.Name })
	})
	both := &Kubernetes{}
	both.Deployments, both.More = first(MaxDeployments, earlier, later.Kubernetes.Deployments, u.Kubernetes.More+later.Kubernetes.More)
	return both
}

var (
	// objectKind and objectName are the forms the API server takes for a kind
	// and for the name of an object or a namespace.
	objectKind = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,62}$`)
	objectName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._:-]{0,251}[A-Za-z0-9])?$`)
	// deviceName is a resource name with the domain of who makes it.
	deviceName = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,100}[a-z0-9])?/[A-Za-z0-9]([A-Za-z0-9._-]{0,61}[A-Za-z0-9])?$`)
)

// MaxDevices bounds the devices one request names.
const MaxDevices = 20

// IsObject says that a kind, a namespace and a name are ones a note can hold.
func (n WorkloadName) IsObject() bool {
	return objectKind.MatchString(n.Kind) && objectName.MatchString(n.Name) && (n.Namespace == "" || objectName.MatchString(n.Namespace))
}

// IsDevice says that a resource's name is one of a device.
func IsDevice(name string) bool { return deviceName.MatchString(name) }

func (r Requests) check() bool {
	fits := func(n int64) bool { return n >= 0 && n <= maxRequest }
	for name, count := range r.Devices {
		if !IsDevice(name) || !fits(count) {
			return false
		}
	}
	return fits(r.CPU) && fits(r.Memory) && len(r.Devices) <= MaxDevices
}

func (p *Pods) check() bool {
	return p == nil || p.Least >= 0 && p.Least <= p.Most && p.Most <= maxCounted && p.Each.check()
}

// Check says what is wrong with it, nil when a note can hold it.
func (k Kubernetes) Check() error {
	malformed := errors.New("what the change asks of a cluster is not in its one form")
	if len(k.Deployments) == 0 || len(k.Deployments) > MaxDeployments || !counted(k.More) {
		return malformed
	}
	for _, d := range k.Deployments {
		if d.Name != "" && !IsProjectName(d.Name) || d.New && d.Gone || len(d.Workloads) > MaxWorkloads || len(d.Custom) > MaxWorkloads || !counted(d.More) || !counted(d.MoreCustom) || !counted(d.Unchanged) || !slices.Contains(priced, d.Priced) || !d.Node.check() ||
			!slices.Contains([]string{"", NotPricedAll, NotPricedPart}, d.NotPriced.Of) || !slices.Contains([]string{"", ConfigRegion, ConfigDefaultClass}, d.NotPriced.ConfigKey) {
			return malformed
		}
		for _, change := range []RequestChange{d.Least, d.Most, d.EachNode} {
			if !change.Before.check() || !change.After.check() {
				return malformed
			}
		}
		for _, change := range []CountChange{d.Volumes, d.LoadBalancers} {
			if min(change.Before, change.After) < 0 || max(change.Before, change.After) > maxRequest {
				return malformed
			}
		}
		if len(d.ValuesNotRead) > MaxNotRead || !counted(d.MoreNotRead) || slices.ContainsFunc(d.ValuesNotRead, func(v ValuesNotRead) bool { return !v.Check() || len(v.From) > MaxNotRead }) {
			return malformed
		}
		if len(d.SourcesNotRead) > MaxNotRead || !counted(d.MoreSources) || slices.ContainsFunc(d.SourcesNotRead, func(s ValueSource) bool { return !s.Check() }) {
			return malformed
		}
		if slices.ContainsFunc(d.Custom, func(n CustomResource) bool { return !n.IsObject() || n.Note != "" && n.Note != NoteOperatorRefuses }) {
			return malformed
		}
		for _, w := range d.Workloads {
			switch {
			case !w.IsObject(), !slices.Contains(runs, w.Runs), w.Before == nil && w.After == nil, !w.Before.check(), !w.After.check(),
				len(w.Notes) > len(workloadNotes), slices.ContainsFunc(w.Notes, func(note string) bool { return workloadNotes[note] == "" }):
				return malformed
			}
		}
	}
	return nil
}
