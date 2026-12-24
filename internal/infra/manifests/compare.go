package manifests

import (
	"cmp"
	"slices"

	"github.com/Costroid/costroid/internal/focusfile"
)

// Compare says what the change from one set of manifests to another asks of the
// cluster. Either is nil where there are none.
func Compare(name string, before, after *Set) focusfile.Deployment {
	d := focusfile.Deployment{Name: name, New: before == nil, Gone: !before.Blank() && after.Blank()}
	if before == nil {
		before = &Set{}
	}
	if after == nil {
		after = &Set{}
	}
	d.ValuesNotRead, d.MoreNotRead = valuesNotRead(before, after)
	before, after, refused := level(before, after)
	d.Least.Before, d.Most.Before, d.EachNode.Before = before.totals()
	d.Least.After, d.Most.After, d.EachNode.After = after.totals()
	d.Volumes, d.LoadBalancers = volumes(before, after), focusfile.CountChange{Before: before.balancers(nil), After: after.balancers(before)}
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
		if is.pods.Least < was.pods.Least && slices.ContainsFunc(before.billed.claims, func(claim volumeClaim) bool {
			from, to := before.left(claim, after)
			lost := claim.shrunk && before.stuck(claim, after) // its pods stay
			return claim.of == of && !claim.podOwn && !lost && from < to
		}) {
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
			custom := focusfile.CustomResource{WorkloadName: of}
			if refused[of] {
				custom.Note = focusfile.NoteOperatorRefuses
			}
			d.Custom = append(d.Custom, custom)
		default:
			d.MoreCustom++
		}
	}
	d.SourcesNotRead, d.MoreSources = sourcesNotRead(before, after, d)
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

// volumes are the bytes that the manifests claim, with those that the change
// leaves behind.
func volumes(before, after *Set) focusfile.CountChange {
	var change focusfile.CountChange
	add := func(to *int64, bytes, times int64) {
		*to = min(*to+focusfile.Requests{Memory: bytes}.Times(times).Memory, 1<<60)
	}
	for _, claim := range before.billed.claims {
		from, to := before.left(claim, after)
		add(&change.Before, claim.bytes, before.volumes(claim))
		add(&change.After, claim.bytes, to-from)
	}
	for _, claim := range after.billed.claims {
		add(&change.After, claim.bytes, after.volumes(claim))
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
