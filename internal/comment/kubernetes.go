package comment

import (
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
// after it, without the worth of their room where amounts are withheld.
func (i Input) clusters() []focusfile.Deployment {
	if i.EstimateNote == nil || i.EstimateNote.Kubernetes == nil {
		return nil
	}
	all := i.EstimateNote.Kubernetes.Deployments
	if i.Amounts == AmountsShown {
		return all
	}
	withheld := make([]focusfile.Deployment, len(all))
	for n, d := range all {
		withheld[n] = d.WithoutAmounts()
	}
	return withheld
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
	if plainName.MatchString(moved[0].Name) {
		named = "Kubernetes, " + moved[0].Name + ": "
	}
	for _, claim := range []string{moved[0].Claim(), moved[0].Unpriced().Claim()} {
		if utf8.RuneCountInString(named+claim) <= StatusLimit {
			return named + claim
		}
	}
	return "Kubernetes: the change moves what the pods ask for."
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

// cutCluster takes the last workload off the longest table of a deployment, and
// counts it, until each names one.
func (i *Input) cutCluster() bool {
	longest, rows := -1, 1
	for n, d := range i.clusters() {
		if len(d.Workloads) > rows {
			longest, rows = n, len(d.Workloads)
		}
	}
	if longest < 0 {
		return false
	}
	note, held := *i.EstimateNote, *i.EstimateNote.Kubernetes
	held.Deployments = slices.Clone(held.Deployments)
	cutLast(&held.Deployments[longest].Workloads, &held.Deployments[longest].More)
	note.Kubernetes, i.EstimateNote = &held, &note
	return true
}
