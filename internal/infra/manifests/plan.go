package manifests

import (
	"cmp"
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
	before, after, _ = level(before, after)
	was := before.makes(c, in, nil)
	is := after.makes(c, in, before)
	if max(len(was), len(is)) > MaxBilled {
		return plan.Manifests{}, fmt.Errorf("the manifests make more than %d volumes, load balancers and workloads that are billed by themselves", MaxBilled)
	}
	return plan.Manifests{Before: was, After: is}, nil
}

// NotPriced says how much has no price of the volumes and the load balancers that
// the change moves, and whether all of that is for want of the cluster's default
// storage class. The load balancer of a Service has none where its class is not
// the cloud's own. The estimate prices a volume that stands on both sides only
// where it is told on both.
func NotPriced(billed plan.Manifests) focusfile.NotPriced {
	had := map[string]plan.Made{}
	for _, one := range billed.Before {
		had[one.Address] = one
	}
	var moved []plan.Made
	for _, is := range billed.After {
		if was, stood := had[is.Address]; !stood || was.Size != is.Size {
			is.Untold = cmp.Or(is.Untold, was.Untold)
			moved = append(moved, is)
		}
		delete(had, is.Address)
	}
	for _, was := range had {
		moved = append(moved, was)
	}
	var left focusfile.NotPriced
	priced := false
	for _, one := range moved {
		switch volume := one.Kind == "PersistentVolumeClaim"; {
		case !volume && !slices.Contains([]string{"Service", "Ingress", "IngressGroup", "Gateway"}, one.Kind):
		case !volume && one.Untold != "" && one.Kind != "Service":
			// The change's count of load balancers does not hold it.
		case one.Untold != "":
			left.NoDefaultClass = one.Untold == noDefaultClass && (left.NoDefaultClass || left.Of == "")
			left.Of = focusfile.NotPricedAll
		default:
			priced = true
		}
	}
	if priced && left.Of != "" {
		left.Of = focusfile.NotPricedPart
	}
	return left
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
	if before != nil {
		for _, claim := range before.billed.claims {
			before.behind(c, in, claim, s, add)
		}
	}
	for _, claim := range s.billed.claims {
		if !claim.filled {
			s.claimed(c, in, claim, before, add)
		}
	}
	for _, one := range s.fronted(c, in, before) {
		add(one.of, one.rest, one.Made)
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

// named is the claim itself, or the one that the pod of the number makes from
// it. Kubernetes gives the pods of a Deployment other names.
func (c volumeClaim) named(pod int64) focusfile.WorkloadName {
	name := focusfile.WorkloadName{Kind: "PersistentVolumeClaim", Namespace: c.of.Namespace}
	switch {
	case c.template == "":
		return c.of
	case c.names != claimNames{}:
		name.Name = c.names.of(pod)
	case !c.podOwn:
		name.Name = fmt.Sprintf("%s-%s-%d", c.template, c.of.Name, pod)
	case c.of.Kind == "Pod":
		name.Name = c.of.Name + "-" + c.template
	default:
		name.Name = fmt.Sprintf("%s-%d-%s", c.of.Name, pod, c.template)
	}
	return name
}

// stands says whether the other is the same claim on another side of the change.
func (c volumeClaim) stands(other volumeClaim) bool {
	return other.of == c.of && other.template == c.template
}

// volumes are how many volumes a claim makes, by the least number of pods.
func (s *Set) volumes(claim volumeClaim) int64 {
	switch w := s.workloads[claim.of]; {
	case claim.template == "":
		return 1
	case claim.podOwn && w.runs != focusfile.RunsAlways:
		return 0
	default:
		return w.pods.Least
	}
}

// left are the volumes of a claim that the change leaves behind, by the numbers
// of their pods: from one to the one before the other. They are billed until
// someone deletes them.
func (s *Set) left(claim volumeClaim, after *Set) (from, to int64) {
	to = s.volumes(claim)
	taken := after.taken(claim, to)
	if taken == to {
		return to, to
	}
	if s.stuck(claim, after) {
		if pods := after.workloads[claim.of].pods.Least; claim.shrunk && pods > 0 {
			to = min(to, pods)
		}
		return min(taken, to), to
	}
	gone, same := after.workloads[claim.of].runs == "", false
	if n := slices.IndexFunc(after.billed.claims, claim.stands); n >= 0 {
		now := after.billed.claims[n]
		from, same = min(after.volumes(now), to), now.bytes == claim.bytes && now.class == claim.class
		if claim.inSet() {
			claim.shrunk = now.shrunk
		}
	}
	stays := false
	switch {
	case s.billed.classes[s.billed.classOf(claim)].retains, claim.kept && gone:
		stays = true
	case claim.podOwn:
	case !claim.inSet():
		// The operator takes pods away one by one, whatever else changes. The
		// claims of those that go still say what they said before the change.
		_, stands := after.operated[claim.by]
		stays = stands && !claim.shrunk && !(gone && claim.ended) || !stands && !claim.dropped
	case claim.template == "":
	case gone || !same:
		// A StatefulSet has to be made again to change its claims.
		stays = !claim.dropped
	default:
		stays = !claim.shrunk
	}
	if !stays {
		return to, to
	}
	return max(from, taken), to
}

// inSet says that a StatefulSet keeps the claim or lets it go: one of the
// manifests, or one that its operator makes again for claims of another size.
func (c volumeClaim) inSet() bool {
	return c.by == focusfile.WorkloadName{} || c.resizes == bySet
}

// taken counts the volumes of a claim, from the first of so many, that another
// claim of an operator goes on with under the same names.
func (s *Set) taken(claim volumeClaim, volumes int64) int64 {
	if claim.names == (claimNames{}) {
		return 0
	}
	upTo := claim.names.first
	for _, other := range s.billed.claims {
		names := other.names
		first := names.first
		names.first = claim.names.first
		if names == claim.names && other.of.Namespace == claim.of.Namespace && !claim.stands(other) && first <= upTo {
			upTo = max(upTo, first+s.volumes(other))
		}
	}
	return min(upTo-claim.names.first, volumes)
}

// stuck says that the change takes away a part of a resource that its operator
// does not let go, or a volume beside another whose change it refuses.
func (s *Set) stuck(claim volumeClaim, after *Set) bool {
	_, stands := after.operated[claim.by]
	if claim.part == "" || !stands || claim.template != "" && after.workloads[claim.of].runs == "" {
		return false
	}
	return !after.has(claim) || claim.together && !slices.ContainsFunc(after.billed.claims, claim.stands) && s.refuses(claim.of, after)
}

// has says whether a claim of the resource holds the same part of it.
func (s *Set) has(claim volumeClaim) bool {
	return slices.ContainsFunc(s.billed.claims, func(other volumeClaim) bool { return other.by == claim.by && other.part == claim.part })
}

// refuses says that the change makes a volume of the pods smaller or gives it
// another class, where their operator then ignores the rest of the change to
// their volumes.
func (s *Set) refuses(of focusfile.WorkloadName, after *Set) bool {
	return slices.ContainsFunc(s.billed.claims, func(was volumeClaim) bool {
		n := slices.IndexFunc(after.billed.claims, was.stands)
		if was.of != of || !was.together || n < 0 {
			return false
		}
		now := after.billed.claims[n]
		return now.bytes < was.bytes || now.stated != was.stated || now.class != was.class
	})
}

// behind adds the volumes of a claim that the change to the other set leaves
// behind.
func (s *Set) behind(c Cluster, in cloud, claim volumeClaim, after *Set, add adding) {
	from, to := s.left(claim, after)
	if claim.filled || from == to {
		return
	}
	made := s.volume(c, in, claim)
	switch {
	case s.stuck(claim, after):
		made.Notes = []plan.Part{{Name: "claims of its pods", Reason: "The operator refuses a change that takes this volume away, so the volume stays and is billed."}}
	case claim.template == "" && claim.by == focusfile.WorkloadName{}:
		made.Notes = []plan.Part{{Name: "claim", Reason: "The change takes the claim out of the manifests, and its volume stays and is billed until someone deletes it."}}
	}
	for n := from; n < min(to, MaxBilled+1); n++ {
		if of := claim.named(n); !after.states(of) {
			add(of, "", made)
		}
	}
}

// states says whether the claim has a manifest of its own.
func (s *Set) states(of focusfile.WorkloadName) bool {
	return slices.ContainsFunc(s.billed.claims, func(other volumeClaim) bool { return other.template == "" && other.of == of })
}

// claimed adds the volumes of one claim. Kubernetes takes one of the name that
// is there already.
func (s *Set) claimed(c Cluster, in cloud, claim volumeClaim, before *Set, add adding) {
	made, w := s.volume(c, in, claim), s.workloads[claim.of]
	if untold := claim.uncounted(w); untold != "" {
		add(claim.named(0), "", plan.Made{Untold: untold, Size: claim.bytes})
		return
	}
	if made.Type != "" && c.ByRequests && in.name == aws.name {
		made.Notes = append(made.Notes, plan.Part{Name: "volume on fargate", Reason: "Fargate mounts no EBS volume, so a pod that uses the claim has to run on a node, and the estimate counts no node."})
	}
	if claim.fills {
		made.Notes = append(made.Notes, plan.Part{Name: "size", Reason: "The operator makes the volume larger as it fills. The estimate counts the size that the resource states."})
	}
	if before != nil {
		made.Notes = append(made.Notes, s.refused(c, in, claim, before)...)
	}
	for n := range min(s.volumes(claim), MaxBilled+1) {
		of, one := claim.named(n), made
		if n == 0 && claim.template != "" && w.pods.Most > w.pods.Least {
			one.Notes = append(slices.Clip(made.Notes), claim.scales(w))
		}
		if claim.template == "" || !s.states(of) {
			add(of, "", one)
		}
	}
}

// uncounted says why the manifests do not tell how many volumes the pods of a
// workload have, empty where they do.
func (c volumeClaim) uncounted(w workload) string {
	switch {
	case c.podOwn && w.runs == focusfile.RunsAtTimes:
		return "each of its pods has one for as long as it runs, and the manifests do not tell how long"
	case c.podOwn && w.runs == focusfile.RunsEachNode:
		return "each node has one, and the manifests do not tell how many nodes there are"
	case c.template != "" && w.pods.Least == 0 && w.pods.Most > 0:
		return fmt.Sprintf("it runs 0 to %d pods with a volume each, and the manifests do not tell how many", w.pods.Most)
	}
	return ""
}

// scales says how many volumes an autoscaler makes.
func (c volumeClaim) scales(w workload) plan.Part {
	reason := fmt.Sprintf("It runs %d to %d pods with a volume each. The estimate counts the least.", w.pods.Least, w.pods.Most)
	if !c.podOwn && !c.shrunk {
		reason += " Kubernetes keeps the volumes of the pods that it takes away."
	}
	return plan.Part{Name: "autoscaler", Reason: reason}
}

// refused says that Kubernetes does not take the change to a claim that is
// there.
func (s *Set) refused(c Cluster, in cloud, claim volumeClaim, before *Set) []plan.Part {
	n := slices.IndexFunc(before.billed.claims, claim.stands)
	if n < 0 && slices.ContainsFunc(before.billed.claims, func(was volumeClaim) bool { return was.of == claim.of && before.stuck(was, s) }) {
		return []plan.Part{{Name: "claims of its pods", Reason: "The same change takes a volume away, which the operator refuses, so this volume does not come either. The figure counts it."}}
	}
	ignored := []plan.Part{{Name: "claims of its pods", Reason: "The operator refuses what the same change does to another volume, and ignores this one with it. The figure counts it."}}
	switch _, stood := before.workloads[claim.of]; {
	case claim.podOwn:
		return nil
	case n < 0 && claim.together && before.refuses(claim.of, s):
		return ignored
	case n < 0 && claim.fixed && stood && !before.has(claim):
		return []plan.Part{{Name: "claims of its pods", Reason: "The operator gives no new volume to pods that are there, so this one does not come. The figure counts it."}}
	case n < 0:
		return nil
	}
	was := before.billed.claims[n]
	kind, parameters, _, untold := s.diskOf(c, in, claim)
	had, hadParameters, _, untoldBefore := before.diskOf(c, in, was)
	other := untold+untoldBefore == "" && (kind != had || !maps.Equal(parameters, hadParameters))
	// A class that the manifests leave out can let its volumes grow.
	class, known := s.billed.classes[s.billed.classOf(claim)]
	still := known && !class.grows && claim.bytes > was.bytes
	const holds = "The storage class does not let its volumes grow, for it states no allowVolumeExpansion: true. The figure holds once each claim is made again."
	switch {
	case claim.by != focusfile.WorkloadName{}:
		if before.volumes(was) == 0 || claim.bytes == was.bytes && claim.class == was.class && !other || claim.resizes == bySet && was.dropped {
			return nil
		}
		reason := "The operator can make a volume larger. It cannot make one smaller or change its class, so the figure holds once each claim is made again."
		switch same := claim.class == was.class && !other; {
		case claim.resizes == notInUse && claim.bytes > was.bytes:
			reason = "resizeInUseVolumes is false, so the operator leaves the volumes that are there at their size. The figure holds once each of them is made again."
		case claim.resizes == neverResized, claim.resizes == bySet, (claim.resizes == unstated) != (was.resizes == unstated):
			reason = "The operator does not change the claims that are there. The figure holds once each claim is resized or made again."
		case same && claim.together && claim.bytes > was.bytes && before.refuses(claim.of, s):
			return ignored
		case same && still:
			reason = holds
		case same && (claim.resizes == anySize || claim.bytes >= was.bytes):
			return nil
		case claim.resizes == anySize:
			reason = "The operator does not change the class of a claim that is there. The figure holds once each claim is made again."
		}
		return []plan.Part{{Name: "claims of its pods", Reason: reason}}
	case claim.template == "" && (claim.bytes < was.bytes || other):
		return []plan.Part{{Name: "claim", Reason: "Kubernetes does not let a claim that is there ask for less or take another kind of disk. The figure holds once the claim is made again."}}
	case claim.template == "" && still:
		return []plan.Part{{Name: "claim", Reason: holds}}
	case claim.template != "" && before.volumes(was) > 0 && (claim.bytes != was.bytes || claim.class != was.class || other):
		return []plan.Part{{Name: "claims of its pods", Reason: "Kubernetes does not let a change to a StatefulSet that runs move the size or the class of its claims. The figure holds once each claim is resized or made again."}}
	}
	return nil
}

func (s *Set) volume(c Cluster, in cloud, claim volumeClaim) plan.Made {
	kind, parameters, assumed, untold := s.diskOf(c, in, claim)
	if untold == "" && claim.bytes == 0 {
		untold = "it states no size"
	}
	if untold != "" {
		return plan.Made{Untold: untold, Size: claim.bytes}
	}
	disk, untold := in.attributes(kind, up(claim.bytes, gib), parameters)
	if untold != "" {
		return plan.Made{Untold: untold, Size: claim.bytes}
	}
	made := plan.Made{Type: in.disk, Values: disk.values, Assumed: disk.assumed, Size: claim.bytes}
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
