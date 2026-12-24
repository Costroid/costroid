package manifests

import (
	"fmt"
	"maps"
	"slices"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// MaxBilled is the most volumes, load balancers and workloads that the
// manifests of one side of a change are priced for.
const MaxBilled = 5000

// Billed is what the change from one set of manifests to another does to the
// things that the cluster's cloud bills by themselves: volumes, load balancers
// and, where it bills them by their requests, pods. What the pods of a cluster
// with nodes take of those is no part of it. before is nil where there were no
// manifests.
func Billed(c Cluster, before, after *Set) (plan.Manifests, error) {
	in, err := c.cloud()
	if err != nil {
		return plan.Manifests{}, err
	}
	if before == nil {
		before = &Set{}
	}
	was := before.makes(c, in, nil)
	is := after.makes(c, in, before)
	if max(len(was), len(is)) > MaxBilled {
		return plan.Manifests{}, fmt.Errorf("the manifests make more than %d volumes, load balancers and workloads that are billed by themselves", MaxBilled)
	}
	return plan.Manifests{Before: was, After: is}, nil
}

// makes are the things a set makes. before is the set that the change starts
// from, nil for that set itself: a StatefulSet leaves volumes behind.
func (s *Set) makes(c Cluster, in cloud, before *Set) []plan.Made {
	var all []plan.Made
	named := map[string]bool{}
	add := func(of focusfile.WorkloadName, rest string, made plan.Made) {
		made.Address, made.Kind, made.Region = of.Kind+" "+of.Path()+rest, of.Kind, c.Region
		if made.Type != "" {
			made.Provider = in.provider
			made.Values = maps.Clone(made.Values)
			if in.name == azure.name {
				made.Values["location"] = c.Region
			}
		}
		if !named[made.Address] && len(all) <= MaxBilled {
			named[made.Address] = true
			all = append(all, made)
		}
	}
	for _, claim := range s.billed.claims {
		s.claimed(c, in, claim, before, add)
	}
	if before != nil {
		// Those that a StatefulSet leaves behind when the change takes it out.
		for _, claim := range before.billed.claims {
			if _, stands := s.workloads[claim.of]; !stands && claim.template != "" && before.workloads[claim.of].leaves(workload{}) {
				before.each(c, in, claim, before.workloads[claim.of].pods.Least, nil, add)
			}
		}
	}
	for _, of := range sorted(s.billed.services) {
		made := in.balancer(s.billed.services[of])
		for n := range made.count {
			rest := ""
			if made.count > 1 {
				rest = [...]string{" ipv4", " ipv6"}[n]
			}
			add(of, rest, plan.Made{Type: made.kind, Values: made.values, Untold: made.untold, Assumed: made.assumed, Unread: made.unread, Notes: made.noting})
		}
	}
	for _, of := range sorted(s.billed.routes) {
		if in.balances(s.billed.routes[of]) {
			add(of, "", plan.Made{Untold: "it gets a load balancer of " + in.name + "'s, of its own or shared, which is not priced yet"})
		}
	}
	if c.ByRequests {
		for _, of := range sorted(s.billed.pods) {
			if w := s.workloads[of]; w.runs != focusfile.RunsEachNode || in.name != aws.name {
				add(of, "", s.pod(in, of, w))
			}
		}
	}
	return all
}

type adding func(of focusfile.WorkloadName, rest string, made plan.Made)

// claimed adds the volumes of one claim.
func (s *Set) claimed(c Cluster, in cloud, claim volumeClaim, before *Set, add adding) {
	if claim.template == "" {
		s.each(c, in, claim, 0, nil, add)
		return
	}
	is := s.workloads[claim.of]
	pods, notes := is.pods.Least, []plan.Part(nil)
	if before != nil {
		n := slices.IndexFunc(before.billed.claims, func(was volumeClaim) bool { return was.of == claim.of && was.template == claim.template })
		if was := before.workloads[claim.of]; n >= 0 {
			if was.leaves(is) {
				pods = was.pods.Least
			}
			if stood := before.billed.claims[n]; was.pods.Least > 0 && (stood.bytes != claim.bytes || stood.class != claim.class) {
				notes = append(notes, plan.Part{Name: "claims of its pods", Reason: "Kubernetes does not let a change to a StatefulSet that runs move the size or the class of its claims. The figure holds once each claim is resized or made again."})
			}
		}
	}
	s.each(c, in, claim, pods, notes, add)
}

// each adds the volume of a claim, or one for each pod of a StatefulSet.
func (s *Set) each(c Cluster, in cloud, claim volumeClaim, pods int64, notes []plan.Part, add adding) {
	made := s.volume(c, in, claim)
	made.Notes = notes
	if claim.template == "" {
		add(claim.of, "", made)
		return
	}
	// Kubernetes names the claim of a pod so, and takes one of that name that is
	// there already.
	for n := range min(pods, MaxBilled+1) {
		of := focusfile.WorkloadName{Kind: "PersistentVolumeClaim", Namespace: claim.of.Namespace, Name: fmt.Sprintf("%s-%s-%d", claim.template, claim.of.Name, n)}
		if !slices.ContainsFunc(s.billed.claims, func(other volumeClaim) bool { return other.of == of }) {
			add(of, "", made)
		}
	}
}

func (s *Set) volume(c Cluster, in cloud, claim volumeClaim) plan.Made {
	kind, parameters, assumed, untold := s.diskOf(c, in, claim)
	if untold == "" && claim.bytes == 0 {
		untold = "it states no size"
	}
	if untold != "" {
		return plan.Made{Untold: untold}
	}
	disk, untold := in.attributes(kind, up(claim.bytes, gib), parameters)
	if untold != "" {
		return plan.Made{Untold: untold}
	}
	made := plan.Made{Type: in.disk, Values: disk.values, Assumed: disk.assumed}
	if disk.kind != "" {
		made.Type = disk.kind
	}
	if assumed != "" {
		made.Assumed = append(made.Assumed, assumed)
	}
	return made
}

// pod is what the pods of a workload are billed as.
func (s *Set) pod(in cloud, of focusfile.WorkloadName, w workload) plan.Made {
	size, untold := in.size(of, s.billed.pods[of], w)
	if untold != "" {
		return plan.Made{Untold: untold}
	}
	made := plan.Made{Type: in.pods, Assumed: size.assumed, Unread: size.unread, Values: map[string]any{
		"vcpu_millis": size.millis, "memory_mib": size.mib, "pods": w.pods.Least, "runs": w.runs, "scales": w.pods.Most > w.pods.Least,
	}}
	if size.disk > 0 {
		made.Values["storage_mib"] = size.disk
	}
	if w.pods.Most > w.pods.Least {
		made.Notes = []plan.Part{{Name: "autoscaler", Reason: fmt.Sprintf(
			"It runs %d to %d pods. The estimate counts the least, unless the usage file's pods states how many run on average.", w.pods.Least, w.pods.Most)}}
	}
	return made
}
