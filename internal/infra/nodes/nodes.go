// Package nodes knows the machine a cluster runs on: its vCPUs, its memory and
// what it costs in a month. Its price is the estimate's own, of a plan that
// makes one such machine and nothing else.
package nodes

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/infra/manifests"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws"
	"github.com/Costroid/costroid/internal/prices/azure"
	"github.com/Costroid/costroid/internal/prices/google"
)

// Named is a node as the team names it: by its type, and by what no price list
// tells of it.
type Named struct {
	Type, Region string
	// CPU, in thousandths of a vCPU, and Memory, in bytes, are zero where the
	// team leaves them to its type.
	CPU, Memory int64
	// PricePerHour is empty where the price is the provider's, and Currency is
	// its currency.
	PricePerHour, Currency string
}

// Check says what keeps the node from being one, for the person who wrote it.
func (n Named) Check() error {
	switch {
	case n.Type == "" && (n.CPU == 0 || n.Memory == 0 || n.PricePerHour == ""):
		return errors.New("a node needs its type, or all of vcpu, memory_gib and price_per_hour")
	case (n.CPU == 0) != (n.Memory == 0):
		return errors.New("a node states vcpu and memory_gib together, or neither")
	case n.Type != "" && (!focusfile.IsNodeType(n.Type) || n.provider() != azure.Provider && !lowerType.MatchString(n.Type)):
		return fmt.Errorf("%q is not a node's type, such as m7g.xlarge, Standard_D4s_v5 or e2-standard-4", n.Type)
	case n.whole():
		return nil
	case n.Region == "":
		return errors.New("a node named by its type needs the region of its cluster")
	}
	if cloud := (manifests.Cluster{Region: n.Region}).Cloud(); cloud != clouds[n.provider()] {
		return fmt.Errorf("%s is a type of %s, and the cluster's region is one of %s", n.Type, clouds[n.provider()], cloud)
	}
	return nil
}

// whole says that the team states all of the node.
func (n Named) whole() bool { return n.CPU > 0 && n.Memory > 0 && n.PricePerHour != "" }

func (n Named) provider() string {
	switch {
	case strings.Contains(n.Type, "."):
		return aws.Provider
	case strings.HasPrefix(n.Type, azurePrefix):
		return azure.Provider
	}
	return google.Provider
}

// clouds are the providers as a cluster's region names them.
var clouds = map[string]string{aws.Provider: "AWS", azure.Provider: "Azure", google.Provider: "Google Cloud"}

const azurePrefix = "Standard_"

// lowerType is the form of the types of AWS and Google Cloud. An Azure size
// without its prefix, or with another case, is neither.
var lowerType = regexp.MustCompile(`^[a-z0-9.-]+$`)

// Options is the estimate of a plan that makes the node alone, to be priced
// from the bundle the caller gives it. It is nil where no price list is needed.
func (n Named) Options(at time.Time) (*estimate.Options, error) {
	if n.whole() || n.PricePerHour != "" && n.provider() != aws.Provider {
		return nil, nil
	}
	kind, source, sizeIn, placeIn, place := "aws_instance", "hashicorp/aws", "instance_type", "region", n.Region
	switch n.provider() {
	case azure.Provider:
		kind, source, sizeIn, placeIn = "azurerm_linux_virtual_machine", "hashicorp/azurerm", "size", "location"
	case google.Provider:
		// A price is of the region, whichever of its zones is named.
		kind, source, sizeIn, placeIn, place = "google_compute_instance", "hashicorp/google", "machine_type", "zone", n.Region+"-a"
	}
	text, err := json.Marshal(map[string]any{
		"format_version": "1.2",
		"resource_changes": []any{map[string]any{
			"address": kind + ".node", "mode": "managed", "type": kind, "name": "node", "provider_name": "registry.terraform.io/" + source,
			"change": map[string]any{"actions": []string{"create"}, "before": nil, "after": map[string]string{sizeIn: n.Type, placeIn: place}, "after_unknown": map[string]any{}},
		}},
	})
	if err != nil {
		return nil, err
	}
	of, err := plan.Parse(text)
	if err != nil {
		return nil, err
	}
	set, err := mapping.Load(mappings.Files, of.Types())
	if err != nil {
		return nil, err
	}
	return &estimate.Options{Plan: of, Mappings: set, At: at}, nil
}

// Needs are the prices of the node's own hours. The estimate's plan could ask
// for more, as for data its machine sends.
func Needs(o *estimate.Options) ([]estimate.Need, error) {
	all, _, err := estimate.Needs(o.Plan, o.Mappings, nil, o.At)
	var needs []estimate.Need
	for _, need := range all {
		if slices.Contains([]string{"AmazonEC2", "Virtual Machines", "Compute Engine"}, need.Service) {
			need.LocalZones = false
			needs = append(needs, need)
		}
	}
	return needs, err
}

// Read is the node with its size and its cost in the month of the moment. The
// options are those of Options with their bundle, and nil where there are none.
func (n Named) Read(o *estimate.Options, at time.Time) (*focusfile.Node, error) {
	at = at.UTC()
	node := &focusfile.Node{Type: n.Type, Region: n.Region, CPU: n.CPU, Memory: n.Memory, Month: at.Format("2006-01")}
	refused := func(why string) (*focusfile.Node, error) {
		return &focusfile.Node{Type: n.Type, Region: n.Region, Unpriced: why}, nil
	}
	if node.CPU == 0 || n.PricePerHour == "" {
		size, err := n.size(o)
		switch {
		case err != nil:
			return nil, err
		case size.unsold:
			return refused(focusfile.NodeNoPrice)
		case size.devices:
			return refused(focusfile.NodeDevices)
		case node.CPU == 0 && size.cpu == 0:
			return refused(focusfile.NodeUnknown)
		case node.CPU == 0:
			node.CPU, node.Memory = size.cpu, size.memory
		}
	}
	if n.PricePerHour != "" {
		price, err := decimal.Parse(n.PricePerHour)
		if err != nil {
			return nil, err
		}
		start := time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC)
		hours := int64(start.AddDate(0, 1, 0).Sub(start) / time.Hour)
		node.Cost, node.Currency, node.Stated = price.Mul(decimal.FromInt(hours)).String(), n.Currency, true
		return node, nil
	}
	result, err := estimate.Run(*o)
	if err != nil {
		return nil, err
	}
	cost, whole := machineCost(result.Resources[0])
	if !whole {
		return refused(focusfile.NodeNoPrice)
	}
	node.Cost, node.Currency = cost.String(), "USD"
	return node, nil
}

// machineParts are the parts of a machine's own price. Google prices its vCPUs
// and its memory apart.
var machineParts = []string{"compute", "vcpus", "memory", "shared core instance", "custom vcpus", "custom memory", "extended memory"}

// machineCost is what the machine costs in the month, and false where a part of
// that has no price: the rest alone would read as a cheaper machine.
func machineCost(of estimate.Resource) (decimal.Decimal, bool) {
	var cost decimal.Decimal
	for _, part := range of.After {
		if slices.Contains(machineParts, part.Component) {
			cost = cost.Add(part.Cost)
		}
	}
	missing := slices.ContainsFunc(of.LeftOut, func(part estimate.LeftOut) bool { return slices.Contains(machineParts, part.Component) })
	return cost, cost.Sign() > 0 && !missing
}

// size is what a machine holds, all zero where nobody states it.
type size struct {
	cpu, memory int64
	// devices says that it holds GPUs or other accelerators, and unsold that the
	// price list does not name it.
	devices, unsold bool
}

func (n Named) size(o *estimate.Options) (size, error) {
	switch n.provider() {
	case aws.Provider:
		return awsSize(o.Bundle, n)
	case azure.Provider:
		return azureSize(n.Type)
	}
	return googleSize(n.Type)
}

// awsSize reads the size beside the price, where AWS states both.
func awsSize(bundle *prices.Bundle, n Named) (size, error) {
	var found [4]string
	for i, key := range []string{"vCPU", "Memory", "GPU", "Instance Family"} {
		values, err := bundle.ValuesWhere(aws.Provider, "AmazonEC2", n.Region, key, map[string]string{"Instance Type": n.Type})
		var refusal *prices.Refusal
		if errors.As(err, &refusal) {
			return size{unsold: true}, nil
		}
		if err != nil {
			return size{}, err
		}
		if len(values) > 0 {
			found[i] = values[0]
		}
		if len(values) > 1 {
			return size{}, nil
		}
	}
	gib, inGiB := strings.CutSuffix(strings.ReplaceAll(found[1], ",", ""), " GiB")
	cpu, memory := scaled(found[0], 1000), scaled(gib, 1<<30)
	if !inGiB || cpu == 0 || memory == 0 {
		return size{}, nil
	}
	return size{cpu: cpu, memory: memory, devices: accelerated(found[2], found[3])}, nil
}

// accelerated says whether a type of AWS holds devices. The price list counts
// some of them as GPUs, and tells the others by the family of the type alone.
func accelerated(gpus, family string) bool {
	return gpus != "" && gpus != "0" && gpus != "NA" ||
		slices.Contains([]string{"GPU instance", "Machine Learning ASIC Instances", "FPGA Instances", "Media Accelerator Instances"}, family)
}

// scaled is a decimal text as so many whole parts, zero where it is no number.
func scaled(text string, parts int64) int64 {
	number, err := decimal.Parse(text)
	if err != nil {
		return 0
	}
	whole, err := strconv.ParseInt(number.Mul(decimal.FromInt(parts)).Round(0).String(), 10, 64)
	if err != nil {
		return 0
	}
	return whole
}

type azureSizes struct {
	Families []struct {
		Name string `yaml:"name"`
		GiB  int64  `yaml:"gib_per_vcpu"`
		UpTo int64  `yaml:"up_to"`
	} `yaml:"families"`
	Sizes map[string]struct {
		CPU int64 `yaml:"vcpu"`
		GiB int64 `yaml:"gib"`
	} `yaml:"sizes"`
}

//go:embed azure.yaml
var azureText []byte

var azureTable = sync.OnceValues(func() (of azureSizes, err error) {
	err = yaml.Unmarshal(azureText, &of)
	return of, err
})

// azureDevices starts the name of each size that holds GPUs or FPGAs: the N
// family is Azure's sizes with accelerators.
const azureDevices = azurePrefix + "N"

func azureSize(name string) (size, error) {
	table, err := azureTable()
	if err != nil {
		return size{}, err
	}
	if strings.HasPrefix(name, azureDevices) {
		return size{devices: true}, nil
	}
	if of, stated := table.Sizes[name]; stated {
		return size{cpu: of.CPU * 1000, memory: of.GiB << 30}, nil
	}
	for _, family := range table.Families {
		form, err := regexp.Compile(family.Name)
		if err != nil {
			return size{}, err
		}
		if match := form.FindStringSubmatch(name); match != nil {
			if cpu, err := strconv.ParseInt(match[1], 10, 64); err == nil && cpu > 0 && cpu <= family.UpTo {
				return size{cpu: cpu * 1000, memory: cpu * family.GiB << 30}, nil
			}
			return size{}, nil
		}
	}
	return size{}, nil
}

// customType is one of Google's machine types with a size of its own: its vCPUs
// and its memory in MiB.
var customType = regexp.MustCompile(`^(?:[a-z0-9]+-)?custom-([0-9]{1,4})-([0-9]{1,8})(?:-ext)?$`)

// googleTables are those the estimate prices a VM from.
var googleTables = sync.OnceValues(func() (map[string]map[string]string, error) {
	text, err := mappings.Files.ReadFile("google/" + mapping.SharedTables)
	if err != nil {
		return nil, err
	}
	var file struct {
		Tables map[string]struct {
			Values map[string]string `yaml:"values"`
		} `yaml:"tables"`
	}
	if err := yaml.Unmarshal(text, &file); err != nil {
		return nil, err
	}
	tables := map[string]map[string]string{}
	for name, table := range file.Tables {
		tables[name] = table.Values
	}
	return tables, nil
})

// sharedCoreCPU is what an E2 shared-core type holds for pods, in thousandths
// of a vCPU. Its price is of a fraction of a vCPU, and a node of it shows two, of
// which GKE keeps 1.06: "For shared-core E2 machine types, GKE still reserves a
// total of 1060 millicores."
// https://docs.cloud.google.com/kubernetes-engine/docs/concepts/plan-node-sizes
const sharedCoreCPU = 2000 - 1060

func googleSize(name string) (size, error) {
	if match := customType.FindStringSubmatch(name); match != nil {
		return size{cpu: scaled(match[1], 1000), memory: scaled(match[2], 1<<20)}, nil
	}
	tables, err := googleTables()
	if err != nil {
		return size{}, err
	}
	// A shape is in hundredths of a vCPU and of a GiB.
	cpu, memory, _ := strings.Cut(tables["shapes"][name], " ")
	_, devices := tables["machine_gpus"][name]
	of := size{cpu: scaled(cpu, 10), memory: scaled(memory, 1<<30) / 100, devices: devices}
	if tables["shared_vcpus"][name] != "" && of.cpu > 0 {
		of.cpu = sharedCoreCPU
	}
	return of, nil
}
