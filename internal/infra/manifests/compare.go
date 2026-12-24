package manifests

import (
	"cmp"
	"slices"

	"github.com/Costroid/costroid/internal/focusfile"
)

// Compare says what the change from one set of manifests to another asks of the
// cluster. before is nil where there were none.
func Compare(name string, before, after *Set) focusfile.Deployment {
	d := focusfile.Deployment{Name: name, New: before == nil}
	if before == nil {
		before = &Set{}
	}
	d.Least.Before, d.Most.Before, d.EachNode.Before = before.totals()
	d.Least.After, d.Most.After, d.EachNode.After = after.totals()
	d.Volumes, d.LoadBalancers = volumes(before, after), focusfile.CountChange{Before: before.balancers(), After: after.balancers()}
	var moved []focusfile.Workload
	for _, of := range names(before.workloads, after.workloads) {
		w := focusfile.Workload{WorkloadName: of}
		was, stood := before.workloads[of]
		is, stands := after.workloads[of]
		if stood {
			w.Runs, w.Before = was.runs, &was.pods
		}
		if stands {
			w.Runs, w.After = is.runs, &is.pods
		}
		if stood && stands && same(was, is) {
			d.Unchanged++
			continue
		}
		w.Notes = notes(was, is, stood && stands)
		if was.leaves(is) {
			w.Notes = append(w.Notes, focusfile.NoteKeepsVolumes)
		}
		moved = append(moved, w)
	}
	slices.SortStableFunc(moved, func(a, b focusfile.Workload) int { return cmp.Compare(weight(b), weight(a)) })
	kept := min(len(moved), focusfile.MaxWorkloads)
	d.Workloads, d.More = moved[:kept], len(moved)-kept
	for _, of := range names(before.custom, after.custom) {
		switch {
		case before.custom[of] == after.custom[of]:
		case len(d.Custom) < focusfile.MaxWorkloads:
			d.Custom = append(d.Custom, of)
		default:
			d.MoreCustom++
		}
	}
	return d
}

func names[V any](before, after map[focusfile.WorkloadName]V) []focusfile.WorkloadName {
	both := map[focusfile.WorkloadName]bool{}
	for of := range before {
		both[of] = true
	}
	for of := range after {
		both[of] = true
	}
	return sorted(both)
}

func same(a, b workload) bool {
	return a.runs == b.runs && a.pods.Least == b.pods.Least && a.pods.Most == b.pods.Most && a.pods.Each.Equal(b.pods.Each)
}

// notes are those of the workload as it is after the change, or as it was where
// the change takes it out. That an autoscaler counts in shares of a request
// matters only where the change moves the request.
func notes(was, is workload, both bool) []string {
	kept := slices.Clone(is.notes)
	if is.runs == "" {
		return nil
	}
	moot := map[string]bool{
		focusfile.NoteScalesOnCPU:    !both || was.pods.Each.CPU == is.pods.Each.CPU,
		focusfile.NoteScalesOnMemory: !both || was.pods.Each.Memory == is.pods.Each.Memory,
	}
	return slices.DeleteFunc(kept, func(note string) bool { return moot[note] })
}

// leaves says that pods the change takes from a StatefulSet leave their volumes
// behind.
func (was workload) leaves(is workload) bool {
	switch {
	case was.claim == 0 || is.pods.Least >= was.pods.Least:
		return false
	case is.runs == "":
		return !was.dropped
	}
	return is.claim == was.claim && !is.shrunk
}

// volumes are the bytes that the manifests claim, with those that a StatefulSet
// leaves behind.
func volumes(before, after *Set) focusfile.CountChange {
	var change focusfile.CountChange
	add := func(to *int64, bytes int64) { *to = min(*to+bytes, 1<<60) }
	for _, bytes := range before.volumes {
		add(&change.Before, bytes)
	}
	for _, bytes := range after.volumes {
		add(&change.After, bytes)
	}
	for _, of := range names(before.workloads, after.workloads) {
		was, is := before.workloads[of], after.workloads[of]
		held := focusfile.Requests{Memory: was.claim}.Times(was.pods.Least).Memory
		add(&change.Before, held)
		if was.leaves(is) {
			add(&change.After, held)
		} else {
			add(&change.After, focusfile.Requests{Memory: is.claim}.Times(is.pods.Least).Memory)
		}
	}
	return change
}

// weight orders the workloads by how far the change moves them, with a vCPU
// for 4 GiB and a device before both.
func weight(w focusfile.Workload) int64 {
	side := func(p *focusfile.Pods) (int64, int64) {
		if p == nil {
			return 0, 0
		}
		all := p.Each.Times(p.Most)
		var devices int64
		for _, count := range all.Devices {
			devices = min(devices+count, 1<<20)
		}
		return min(all.CPU, 1<<39) + min(all.Memory>>22, 1<<39), devices
	}
	size, devices := side(w.After)
	sizeBefore, devicesBefore := side(w.Before)
	return max(devices-devicesBefore, devicesBefore-devices)<<41 + max(size-sizeBefore, sizeBefore-size)
}
