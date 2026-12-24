package manifests

import (
	"errors"
	"fmt"
	"maps"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/focusfile"
)

// quantity is a number as Kubernetes writes one, such as 500m or 1Gi.
type quantity string

// UnmarshalYAML keeps the text, as a chart may write a number with quotes or
// without.
func (q *quantity) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode {
		return errForm
	}
	*q = quantity(node.Value)
	return nil
}

// count is a whole number, with quotes or without.
type count int64

// maxPods is the most pods a manifest is read to ask for.
const maxPods = 1_000_000

// UnmarshalYAML reads the number.
func (c *count) UnmarshalYAML(node *yaml.Node) error {
	n, err := strconv.ParseInt(node.Value, 10, 64)
	if err != nil || n < 0 || n > maxPods {
		return errForm
	}
	*c = count(n)
	return nil
}

func (c *count) or(fallback int64) int64 {
	if c == nil {
		return fallback
	}
	return int64(*c)
}

type resources struct {
	Requests map[string]quantity `yaml:"requests"`
	Limits   map[string]quantity `yaml:"limits"`
}

func (r resources) stated() bool { return len(r.Requests)+len(r.Limits) > 0 }

type container struct {
	Name          string    `yaml:"name"`
	RestartPolicy string    `yaml:"restartPolicy"`
	Resources     resources `yaml:"resources"`
}

type podSpec struct {
	Containers     []container         `yaml:"containers"`
	InitContainers []container         `yaml:"initContainers"`
	Resources      resources           `yaml:"resources"`
	Overhead       map[string]quantity `yaml:"overhead"`
	NodeSelector   map[string]string   `yaml:"nodeSelector"`
	Affinity       yaml.Node           `yaml:"affinity"`
	Tolerations    []toleration        `yaml:"tolerations"`
	Volumes        []podVolume         `yaml:"volumes"`
	// stays says that the pod asks the cluster not to move it.
	stays bool
}

type podVolume struct {
	Name      string           `yaml:"name"`
	Ephemeral *ephemeralVolume `yaml:"ephemeral"`
}

// ephemeralVolume has a claim that comes and goes with the pod.
type ephemeralVolume struct {
	Template struct {
		Spec claimSpec `yaml:"spec"`
	} `yaml:"volumeClaimTemplate"`
}

type toleration struct {
	Key string `yaml:"key"`
}

type podTemplate struct {
	Metadata struct {
		Annotations map[string]string `yaml:"annotations"`
	} `yaml:"metadata"`
	Spec podSpec `yaml:"spec"`
}

// notMoved is the annotation of a pod that an autoscaler of nodes leaves where
// it is.
const notMoved = "cluster-autoscaler.kubernetes.io/safe-to-evict"

func (t podTemplate) pod() podSpec {
	t.Spec.stays = t.Metadata.Annotations[notMoved] == "false"
	return t.Spec
}

type jobSpec struct {
	Parallelism *count      `yaml:"parallelism"`
	Completions *count      `yaml:"completions"`
	Suspend     bool        `yaml:"suspend"`
	Template    podTemplate `yaml:"template"`
}

// pods are the most that the job runs at once.
func (j jobSpec) pods() *count {
	pods := count(j.Parallelism.or(1))
	if j.Completions != nil {
		pods = min(pods, *j.Completions)
	}
	if j.Suspend {
		pods = 0
	}
	return &pods
}

const (
	cpu    = "cpu"
	memory = "memory"
)

// request is what the resources ask of one kind. Kubernetes takes a limit for
// the request where none is stated.
func (r resources) request(kind string) (quantity, bool) {
	if q, stated := r.Requests[kind]; stated {
		return q, true
	}
	q, stated := r.Limits[kind]
	return q, stated
}

// asks is what one pod asks for by Kubernetes' rule: the containers together,
// with the sidecars, or the most that the pod needs while an init container
// runs beside the sidecars that started before it, whichever is more. What the
// pod states for itself stands in place of that, and its overhead is added.
func (p podSpec) asks() (focusfile.Requests, []string, error) {
	kinds := map[string]bool{cpu: true, memory: true}
	every := slices.Concat([]container{{Resources: p.Resources}}, p.Containers, p.InitContainers)
	for _, c := range every {
		for kind := range maps.Keys(c.Resources.Requests) {
			kinds[kind] = true
		}
		for kind := range maps.Keys(c.Resources.Limits) {
			kinds[kind] = true
		}
	}
	var all focusfile.Requests
	var notes []string
	for _, kind := range slices.Sorted(maps.Keys(kinds)) {
		if kind != cpu && kind != memory && !focusfile.IsDevice(kind) {
			continue // ephemeral storage and huge pages move no node on their own
		}
		amount, missing, err := p.ask(kind)
		if err != nil {
			return all, nil, fmt.Errorf("its %s is no quantity: %w", kind, err)
		}
		switch kind {
		case cpu:
			all.CPU = amount
			if missing {
				notes = append(notes, focusfile.NoteNoCPURequest)
			}
		case memory:
			all.Memory = amount
			if missing {
				notes = append(notes, focusfile.NoteNoMemoryRequest)
			}
		default:
			if amount == 0 {
				continue
			}
			if all.Devices == nil {
				all.Devices = map[string]int64{}
			}
			if all.Devices[kind] = amount; len(all.Devices) > focusfile.MaxDevices {
				return all, nil, errors.New("it asks for too many kinds of devices")
			}
		}
	}
	return all, notes, nil
}

// ask is what the pod asks of one kind, and whether a container states nothing
// of it.
func (p podSpec) ask(kind string) (int64, bool, error) {
	unit := int64(1)
	if kind == cpu {
		unit = 1000
	}
	var sidecars, starting, running int64
	missing, requested := false, false
	read := func(c container) (int64, error) {
		q, stated := c.Resources.request(kind)
		_, asked := c.Resources.Requests[kind]
		requested = requested || asked
		if !stated {
			return 0, nil
		}
		return q.whole(unit)
	}
	for _, c := range p.InitContainers {
		amount, err := read(c)
		if err != nil {
			return 0, false, err
		}
		if c.RestartPolicy == "Always" {
			sidecars += amount
			continue
		}
		starting = max(starting, sidecars+amount)
	}
	for _, c := range p.Containers {
		amount, err := read(c)
		if err != nil {
			return 0, false, err
		}
		if _, stated := c.Resources.request(kind); !stated {
			missing = true
		}
		running += amount
	}
	total := max(starting, sidecars+running)
	if kind == cpu || kind == memory {
		own, stated := p.Resources.Requests[kind]
		if limit, limited := p.Resources.Limits[kind]; !stated && limited && !requested {
			own, stated = limit, true
		}
		if stated {
			amount, err := own.whole(unit)
			if err != nil {
				return 0, false, err
			}
			total, missing = amount, false
		}
	}
	overhead, err := p.Overhead[kind].whole(unit)
	return total + overhead, missing, err
}

var quantityForm = regexp.MustCompile(`^\+?([0-9]{1,18}(?:\.[0-9]{0,18})?|\.[0-9]{1,18})(?:([numkMGTPE]|[KMGTPE]i)|[eE]([+-]?[0-9]{1,2}))?$`)

var suffixes = map[string]*big.Rat{
	"": big.NewRat(1, 1), "n": big.NewRat(1, 1e9), "u": big.NewRat(1, 1e6), "m": big.NewRat(1, 1000),
	"k": big.NewRat(1e3, 1), "M": big.NewRat(1e6, 1), "G": big.NewRat(1e9, 1), "T": big.NewRat(1e12, 1), "P": big.NewRat(1e15, 1), "E": big.NewRat(1e18, 1),
	"Ki": big.NewRat(1<<10, 1), "Mi": big.NewRat(1<<20, 1), "Gi": big.NewRat(1<<30, 1), "Ti": big.NewRat(1<<40, 1), "Pi": big.NewRat(1<<50, 1), "Ei": big.NewRat(1<<60, 1),
}

// maxAmount bounds what one container asks for, in thousandths of a vCPU or in
// bytes. No node comes near it, and no sum of a pod's containers runs over.
const maxAmount = 1 << 50

// whole is the quantity in so many parts of one, rounded up as Kubernetes
// rounds it. An empty one is zero.
func (q quantity) whole(parts int64) (int64, error) {
	if q == "" {
		return 0, nil
	}
	read := quantityForm.FindStringSubmatch(string(q))
	if read == nil {
		return 0, errors.New("want one such as 500m or 1Gi")
	}
	exact, ok := new(big.Rat).SetString(strings.TrimSuffix(read[1], "."))
	if !ok {
		return 0, errors.New("want one such as 500m or 1Gi")
	}
	exact.Mul(exact, suffixes[read[2]])
	if read[3] != "" {
		power, _ := new(big.Rat).SetString("1e" + read[3])
		exact.Mul(exact, power)
	}
	exact.Mul(exact, big.NewRat(parts, 1))
	up := new(big.Int).Add(exact.Num(), new(big.Int).Sub(exact.Denom(), big.NewInt(1)))
	up.Quo(up, exact.Denom())
	if !up.IsInt64() || up.Int64() > maxAmount {
		return 0, errors.New("it is more than any node has")
	}
	return up.Int64(), nil
}
