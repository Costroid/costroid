package comment

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/Costroid/costroid/internal/focusfile"
)

// clusterView is one deployment in the folded section on what the pods ask for.
type clusterView struct {
	// Name is empty where the report reads one deployment.
	Name  string
	Rows  []clusterRow
	Lines []string
}

// clusterRow is one workload that the change moves.
type clusterRow struct {
	Name  string
	Cells [5]string
}

// clusters are the deployments whose manifests a job read before the change and
// after it, without the worth of their room where amounts are withheld. Each
// says whether the report holds the estimate of what its cloud bills.
func (i Input) clusters() []focusfile.Deployment {
	if i.EstimateNote == nil || i.EstimateNote.Kubernetes == nil {
		return nil
	}
	held := i.EstimateNote.Kubernetes
	if i.Amounts != AmountsShown {
		held = held.WithoutAmounts()
	}
	all := slices.Clone(held.Deployments)
	for n, d := range all {
		if i.notEstimated(d.Name) {
			all[n] = d.NotEstimated()
		}
	}
	return all
}

// plainName is the name of a deployment that a title, which renders no code
// span, shows as it is.
var plainName = regexp.MustCompile(`^[A-Za-z0-9]+([ ./_-][A-Za-z0-9]+)*$`)

// clusterTitle is what the change asks of a cluster as a verdict sentence. One
// deployment that the change moves speaks for itself, and several are counted.
func (i Input) clusterTitle() string {
	all := i.clusters()
	if len(all) == 0 {
		return ""
	}
	var moved []focusfile.Deployment
	unread := 0
	for _, d := range all {
		if d.Moves() {
			moved = append(moved, d)
		}
		if d.Unread {
			unread++
		}
	}
	more := i.EstimateNote.Kubernetes.More
	if len(moved) > 1 || more > 0 {
		read := len(moved) + more - unread
		if read == 0 {
			return "Kubernetes: the manifests of this commit could not be read, as the job log says."
		}
		text := fmt.Sprintf("Kubernetes: the change moves what the pods of %d %s ask for.", read, plural(read, "deployment", "deployments"))
		if unread > 0 {
			text += fmt.Sprintf(" The manifests of %d more could not be read.", unread)
		}
		return text
	}
	if len(moved) == 0 {
		return "Kubernetes: " + all[0].Claim()
	}
	named := "Kubernetes: "
	if plainName.MatchString(moved[0].Name) && !titleMark.MatchString(moved[0].Name) {
		named = "Kubernetes, " + moved[0].Name + ": "
	}
	for _, claim := range []string{moved[0].Claim(), moved[0].Unpriced().Claim()} {
		if utf8.RuneCountInString(named+claim) <= StatusLimit {
			return named + claim
		}
	}
	return "Kubernetes: the change moves what the pods ask for."
}

// lacksUnreadAlone says that every project the note calls missing is a
// deployment whose manifests could not be read.
func (i Input) lacksUnreadAlone() bool {
	if i.EstimateNote == nil || len(i.EstimateNote.Projects) == 0 || i.EstimateNote.ProjectsMore > 0 {
		return false
	}
	return !slices.ContainsFunc(i.EstimateNote.Projects, func(missing focusfile.MissingProject) bool {
		return !slices.ContainsFunc(i.clusters(), func(d focusfile.Deployment) bool {
			return d.Unread && cmp.Or(d.Name, focusfile.UnnamedDeployment) == missing.Project
		})
	})
}

// clusterLines are what a reviewer reads of each deployment without opening the
// section, less what the title says already.
func (i Input) clusterLines(title string) []string {
	var lines, alone []string
	all := i.clusters()
	for _, d := range all {
		if !d.Moves() {
			alone = append(alone, span(d.Name))
			continue
		}
		if said := d.Sentence(); title != "Kubernetes: "+said && title != "Kubernetes, "+d.Name+": "+said {
			lines = append(lines, "Kubernetes"+ofCluster(d.Name)+": "+said)
		}
	}
	switch {
	case len(all) == 1 && len(alone) == 1:
		if said := "Kubernetes: " + all[0].Claim(); said != title {
			lines = append(lines, said)
		}
	case len(alone) > 0:
		lines = append(lines, "Kubernetes: the change does not move what the pods of "+listed(alone, 0)+" ask for.")
	}
	if len(all) > 0 && i.EstimateNote.Kubernetes.More > 0 {
		lines = append(lines, fmt.Sprintf("The job log says what the change asks of %d more.", i.EstimateNote.Kubernetes.More))
	}
	if i.earlier.Asked != 0 {
		lines = append(lines, "That is what "+i.checkLink("an earlier report", i.earlier.Asked)+" on the same commit says of Kubernetes.")
	}
	return lines
}

func ofCluster(name string) string {
	if name == "" {
		return ""
	}
	return ", " + span(name)
}

// clusterViews lay out the deployments that the change moves, and the line on
// when that moves the bill.
func (i Input) clusterViews() ([]clusterView, string) {
	var views []clusterView
	all := i.clusters()
	for _, d := range all {
		view := clusterView{Lines: d.Lines(span)}
		for _, w := range d.Workloads {
			view.Rows = append(view.Rows, clusterRow{Name: w.Kind + " " + span(w.Path()), Cells: w.Cells()})
		}
		if len(view.Rows)+len(view.Lines) == 0 {
			continue
		}
		if len(all) > 1 {
			view.Name = "**" + span(d.Name) + "**"
		}
		views = append(views, view)
	}
	return views, focusfile.NodesLine(all, span)
}

// notEstimated says that no figure of the report is of what the cloud bills of
// the deployment: it has none, the note says that this one is missing, or an
// estimate failed and no row is of the deployment. What an earlier report said
// of the clusters has its estimate in that report's figures alone, and not in
// those of a plan that another run made.
func (i Input) notEstimated(deployment string) bool {
	if i.earlier.Asked != 0 {
		return i.earlier.Estimated != i.earlier.Asked
	}
	infrastructure := i.Ledger.Infrastructure
	if len(infrastructure.Figures) == 0 {
		return true
	}
	deployment = cmp.Or(deployment, focusfile.UnnamedDeployment)
	if slices.ContainsFunc(i.EstimateNote.Projects, func(missing focusfile.MissingProject) bool { return missing.Project == deployment }) {
		return true
	}
	return i.EstimateNote.Failed() && len(infrastructure.Projects) < maxProjects && !slices.Contains(infrastructure.Projects, deployment)
}

// cutDeployment takes the last deployment off, and counts it, until one is left.
func (i *Input) cutDeployment() bool {
	if len(i.clusters()) < 2 {
		return false
	}
	note, held := *i.EstimateNote, *i.EstimateNote.Kubernetes
	cutLast(&held.Deployments, &held.More)
	note.Kubernetes, i.EstimateNote = &held, &note
	return true
}

// cutCustom counts the last resources of other kinds that a deployment names,
// so that the report says how many there are and names none. The releases whose
// values nobody read give way after those of every deployment, then the sources
// that no release shows, and its last workload after them all.
func (i *Input) cutCustom() bool {
	n := -1
	for _, named := range []func(focusfile.Deployment) int{
		func(d focusfile.Deployment) int { return len(d.Custom) },
		func(d focusfile.Deployment) int { return len(d.ValuesNotRead) },
		func(d focusfile.Deployment) int { return len(d.SourcesNotRead) },
		func(d focusfile.Deployment) int { return len(d.Workloads) },
	} {
		if n < 0 {
			n = slices.IndexFunc(i.clusters(), func(d focusfile.Deployment) bool { return named(d) > 0 })
		}
	}
	if n < 0 {
		return false
	}
	note, held := *i.EstimateNote, *i.EstimateNote.Kubernetes
	held.Deployments = slices.Clone(held.Deployments)
	d := &held.Deployments[n]
	switch {
	case len(d.Custom) > 0:
		d.MoreCustom, d.Custom = d.MoreCustom+len(d.Custom), nil
	case len(d.ValuesNotRead) > 0:
		d.MoreNotRead, d.ValuesNotRead = d.MoreNotRead+len(d.ValuesNotRead), nil
	case len(d.SourcesNotRead) > 0:
		d.MoreSources, d.SourcesNotRead = d.MoreSources+len(d.SourcesNotRead), nil
	default:
		d.More, d.Workloads = d.More+len(d.Workloads), nil
	}
	note.Kubernetes, i.EstimateNote = &held, &note
	return true
}

// cutCluster takes the last workload off the longest table of a deployment, and
// counts it, until each names one. Then the resources of other kinds give way the
// same, then the releases whose values nobody read, and then the sources that no
// release shows.
func (i *Input) cutCluster() bool {
	longest, rows := -1, 1
	for n, d := range i.clusters() {
		if len(d.Workloads) > rows {
			longest, rows = n, len(d.Workloads)
		}
	}
	if longest < 0 {
		longest = slices.IndexFunc(i.clusters(), func(d focusfile.Deployment) bool {
			return len(d.Custom) > 1 || len(d.ValuesNotRead) > 1 || len(d.SourcesNotRead) > 1
		})
	}
	if longest < 0 {
		return false
	}
	note, held := *i.EstimateNote, *i.EstimateNote.Kubernetes
	held.Deployments = slices.Clone(held.Deployments)
	d := &held.Deployments[longest]
	_ = cutLast(&d.Workloads, &d.More) || cutLast(&d.Custom, &d.MoreCustom) || cutLast(&d.ValuesNotRead, &d.MoreNotRead) || cutLast(&d.SourcesNotRead, &d.MoreSources)
	note.Kubernetes, i.EstimateNote = &held, &note
	return true
}
