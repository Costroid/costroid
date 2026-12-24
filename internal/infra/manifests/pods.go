package manifests

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/plan"
)

const (
	mib = 1 << 20
	gib = 1 << 30

	ephemeral = "ephemeral-storage"
)

// fargateSizes are the sizes of a pod on Fargate, as AWS's page on its pods
// states them: thousandths of a vCPU, and the MiB from the least to the most by
// steps. The first one's memory has no step of its own.
var fargateSizes = []struct{ millis, least, most, step int64 }{
	{250, 512, 512, 512},
	{250, 1024, 2048, 1024},
	{500, 1024, 4096, 1024},
	{1000, 2048, 8192, 1024},
	{2000, 4096, 16384, 1024},
	{4000, 8192, 30720, 1024},
	{8000, 16384, 61440, 4096},
	{16000, 32768, 122880, 8192},
}

const (
	// fargateOwn is the memory that Fargate adds to a pod for its own parts.
	fargateOwn = 256
	// fargateDisk is the storage of a pod that costs nothing.
	fargateDisk = 20 * gib
)

// onFargate is the size that Fargate rounds a pod up to.
func onFargate(_ focusfile.WorkloadName, spec podSpec, w workload) (podMade, string) {
	asks := w.pods.Each
	if len(asks.Devices) > 0 {
		return podMade{}, "it asks for a device, and Fargate has none"
	}
	needs := up(asks.Memory, mib) + fargateOwn
	for _, size := range fargateSizes {
		if asks.CPU > size.millis || needs > size.most {
			continue
		}
		made := podMade{millis: size.millis, mib: max(size.least, up(needs, size.step)*size.step)}
		disk, _, err := spec.ask(ephemeral)
		if err == nil && disk > fargateDisk {
			made.unread = []plan.Part{{Name: "pod storage past 20 gb", Reason: "Fargate gives a pod more storage than it asks for, by an amount AWS does not state, and bills what is past 20 GB."}}
		}
		return made, ""
	}
	return podMade{}, "it asks for more than the largest pod of Fargate, 16 vCPU and 120 GB with the 256 MB that Fargate adds"
}

// What Google's page on the requests of Autopilot states for its
// general-purpose pods.
const (
	autopilotMillis, autopilotMiB = 50, 52
	// The least of a pod that has nodes to itself, or that is not to be moved.
	autopilotApartMillis, autopilotApartMiB = 500, 512
	autopilotMostMillis, autopilotMostMiB   = 30_000, 110 << 10
	// The memory is from 1 to 6.5 GiB for each vCPU.
	autopilotMostMiBPerVCPU = 6656
	// What a container is given that states nothing, and one of a DaemonSet.
	autopilotOwnMillis, autopilotOwnMiB       = 500, 2048
	autopilotDaemonMillis, autopilotDaemonMiB = 50, 100
	// The ephemeral storage of such containers, and the least of a pod.
	autopilotOwnDisk, autopilotDaemonDisk, autopilotDisk = 1024, 100, 10
)

// onAutopilot is what GKE bills for a pod once it has filled in and raised its
// requests.
func onAutopilot(of focusfile.WorkloadName, spec podSpec, w workload) (podMade, string) {
	switch {
	case spec.NodeSelector["cloud.google.com/compute-class"] != "autopilot" && spec.selects("cloud.google.com/compute-class"):
		return podMade{}, "it selects a compute class, which has prices of its own that are not priced yet"
	case spec.selects("cloud.google.com/gke-spot"):
		return podMade{}, "it runs on Spot, whose prices change and are not priced yet"
	case spec.selects("cloud.google.com/machine-family", "cloud.google.com/gke-accelerator"), len(w.pods.Each.Devices) > 0,
		spec.selects("kubernetes.io/arch") && spec.NodeSelector["kubernetes.io/arch"] != "amd64":
		return podMade{}, "it selects the hardware it runs on, which has prices of its own that are not priced yet"
	}
	daemon := w.runs == focusfile.RunsEachNode
	filled, assumed := spec, []string(nil)
	filled.Containers = make([]container, len(spec.Containers))
	for n, c := range spec.Containers {
		var given bool
		filled.Containers[n], given = c.filled(daemon)
		if given && assumed == nil && len(spec.Resources.Requests) == 0 {
			assumed = []string{"a container leaves out a request, and GKE fills it in"}
		}
	}
	asks, _, err := filled.asks()
	if err != nil {
		return podMade{}, "its requests do not read" // a workload is read before it is billed, so this does not happen
	}
	millis, memory := asks.CPU, up(asks.Memory, mib)
	switch {
	case daemon:
	case spec.apart() || spec.stays:
		millis, memory = max(millis, autopilotApartMillis), max(memory, autopilotApartMiB)
	default:
		millis, memory = max(millis, autopilotMillis), max(memory, autopilotMiB)
	}
	memory = max(memory, up(millis*1024, 1000))
	millis = max(millis, up(memory*1000, autopilotMostMiBPerVCPU))
	if millis > autopilotMostMillis || memory > autopilotMostMiB {
		return podMade{}, "it asks for more than a general-purpose pod of Autopilot takes, 30 vCPU and 110 GiB"
	}
	if millis != asks.CPU || memory != up(asks.Memory, mib) {
		assumed = append(assumed, "GKE raises the requests of a pod to its least size and to 1 to 6.5 GiB for each vCPU")
	}
	return podMade{millis: millis, mib: memory, disk: spec.storage(daemon), assumed: assumed}, ""
}

// apart says that the pod has nodes to itself: it tolerates a taint and selects
// the label of the same key, and GKE makes nodes that have both. The keys of
// Google and of Kubernetes itself stand for something else.
func (p podSpec) apart() bool {
	return slices.ContainsFunc(p.Tolerations, func(t toleration) bool {
		return t.Key != "" && p.selects(t.Key) && !strings.HasPrefix(t.Key, "cloud.google.com/") && !strings.Contains(t.Key, "kubernetes.io/")
	})
}

// storage is the MiB of ephemeral storage that Autopilot bills for a pod.
func (p podSpec) storage(daemon bool) int64 {
	var all int64
	for _, c := range p.Containers {
		each := int64(autopilotOwnDisk)
		if daemon {
			each = autopilotDaemonDisk
		}
		if q, stated := c.Resources.request(ephemeral); stated {
			if bytes, err := q.whole(1); err == nil {
				each = up(bytes, mib)
			}
		}
		all += each
	}
	return max(all, autopilotDisk)
}

// filled is the container with the requests that Autopilot gives one that
// leaves them out, and whether it leaves one out.
func (c container) filled(daemon bool) (container, bool) {
	processor, hasCPU := c.Resources.request(cpu)
	storage, hasMemory := c.Resources.request(memory)
	if hasCPU && hasMemory {
		return c, false
	}
	millis, ownMemory := int64(autopilotOwnMillis), int64(autopilotOwnMiB)
	if daemon {
		millis, ownMemory = autopilotDaemonMillis, autopilotDaemonMiB
	}
	switch {
	case hasCPU:
		stated, _ := processor.whole(1000)
		ownMemory = up(stated*1024, 1000)
	case hasMemory:
		stated, _ := storage.whole(1)
		millis = up(up(stated, mib)*1000, autopilotMostMiBPerVCPU)
	}
	requests := map[string]quantity{cpu: processor, memory: storage}
	if !hasCPU {
		requests[cpu] = quantity(fmt.Sprintf("%dm", millis))
	}
	if !hasMemory {
		requests[memory] = quantity(fmt.Sprintf("%dMi", ownMemory))
	}
	c.Resources = resources{Requests: requests}
	return c, true
}

// up is how many times of it hold the amount.
func up(amount, of int64) int64 { return (amount + of - 1) / of }
