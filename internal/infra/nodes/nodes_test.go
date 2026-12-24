package nodes

import (
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/prices"
)

var december = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

const gib = 1 << 30

// TestANodeIsPricedAsItsProviderDoes holds each node to the invented hourly
// price of its list for the 744 hours of December: USD 0.163, USD 0.29344, and
// of Google's the prices of a vCPU and of a GiB.
func TestANodeIsPricedAsItsProviderDoes(t *testing.T) {
	bundle, err := prices.Open(estimatetest.Bundle(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		of   Named
		want focusfile.Node
	}{
		{Named{Type: "m7g.xlarge", Region: "eu-central-1"}, focusfile.Node{CPU: 4000, Memory: 16 * gib, Cost: "121.272"}},
		{Named{Type: "Standard_D4s_v5", Region: "westeurope"}, focusfile.Node{CPU: 4000, Memory: 16 * gib, Cost: "218.31936"}},
		{Named{Type: "e2-standard-4", Region: "europe-west3"}, focusfile.Node{CPU: 4000, Memory: 16 * gib, Cost: "176.1792"}},
		// The bundle has a price for this size, and no page read states its size.
		{Named{Type: "Standard_B2s", Region: "westeurope"}, focusfile.Node{Unpriced: focusfile.NodeUnknown}},
		{Named{Type: "Standard_D8s_v5", Region: "westeurope"}, focusfile.Node{Unpriced: focusfile.NodeNoPrice}},
		{Named{Type: "m9z.large", Region: "eu-central-1"}, focusfile.Node{Unpriced: focusfile.NodeNoPrice}},
		{Named{Type: "m7g.xlarge", Region: "eu-north-1"}, focusfile.Node{Unpriced: focusfile.NodeNoPrice}},
		{Named{Type: "z9-standard-4", Region: "europe-west3"}, focusfile.Node{Unpriced: focusfile.NodeUnknown}},
		{Named{Type: "g5.xlarge", Region: "eu-central-1"}, focusfile.Node{Unpriced: focusfile.NodeDevices}},
		{Named{Type: "a2-highgpu-1g", Region: "europe-west3"}, focusfile.Node{Unpriced: focusfile.NodeDevices}},
		// A size or a price that the team states makes no such node one of CPU and
		// memory, and all three do.
		{Named{Type: "Standard_NC4as_T4_v3", Region: "westeurope", CPU: 4000, Memory: 28 * gib}, focusfile.Node{Unpriced: focusfile.NodeDevices}},
		{Named{Type: "g5.xlarge", Region: "eu-central-1", PricePerHour: "1", Currency: "USD"}, focusfile.Node{Unpriced: focusfile.NodeDevices}},
		{Named{Type: "g5.xlarge", Region: "eu-central-1", CPU: 4000, Memory: 16 * gib, PricePerHour: "1", Currency: "USD"}, focusfile.Node{CPU: 4000, Memory: 16 * gib, Cost: "744", Stated: true}},
		// The team's own size and price, in part and whole.
		{Named{Type: "Standard_D4s_v5", Region: "westeurope", CPU: 3860, Memory: 12 * gib}, focusfile.Node{CPU: 3860, Memory: 12 * gib, Cost: "218.31936"}},
		{Named{Type: "m7g.xlarge", Region: "eu-central-1", PricePerHour: "0.11", Currency: "EUR"}, focusfile.Node{CPU: 4000, Memory: 16 * gib, Cost: "81.84", Currency: "EUR", Stated: true}},
		{Named{Type: "e2-standard-4", Region: "europe-west3", PricePerHour: "0.11", Currency: "EUR"}, focusfile.Node{CPU: 4000, Memory: 16 * gib, Cost: "81.84", Currency: "EUR", Stated: true}},
		{Named{CPU: 64_000, Memory: 512 * gib, PricePerHour: "85", Currency: "TRY"}, focusfile.Node{CPU: 64_000, Memory: 512 * gib, Cost: "63240", Currency: "TRY", Stated: true}},
	} {
		if err := c.of.Check(); err != nil {
			t.Fatal(err)
		}
		o, err := c.of.Options(december)
		if err != nil {
			t.Fatal(err)
		}
		if o != nil {
			o.Bundle = bundle
			if needs, err := Needs(o); err != nil || len(needs) != 1 || needs[0].Location != c.of.Region {
				t.Errorf("%s in %s needs %v, %v", c.of.Type, c.of.Region, needs, err)
			}
		}
		got, err := c.of.Read(o, december)
		if err != nil {
			t.Fatal(err)
		}
		c.want.Type, c.want.Region = c.of.Type, c.of.Region
		if c.want.Unpriced == "" {
			c.want.Month = "2026-12"
			if c.want.Currency == "" {
				c.want.Currency = "USD"
			}
		}
		if *got != c.want {
			t.Errorf("%+v:\n got %+v\nwant %+v", c.of, *got, c.want)
		}
	}
}

// TestTheSizeOfANode holds the sizes that Azure's pages print, and Google's
// types with a size of their own, to what a name is read as.
func TestTheSizeOfANode(t *testing.T) {
	for name, want := range map[string]size{
		"Standard_D2s_v5":     {cpu: 2000, memory: 8 * gib},
		"Standard_D96s_v5":    {cpu: 96_000, memory: 384 * gib},
		"Standard_D4pds_v6":   {cpu: 4000, memory: 16 * gib},
		"Standard_D4_v3":      {cpu: 4000, memory: 16 * gib},
		"Standard_D8alds_v6":  {cpu: 8000, memory: 16 * gib},
		"Standard_D48ps_v5":   {cpu: 48_000, memory: 192 * gib},
		"Standard_D64ps_v5":   {cpu: 64_000, memory: 208 * gib},
		"Standard_E20as_v6":   {cpu: 20_000, memory: 160 * gib},
		"Standard_E64s_v5":    {cpu: 64_000, memory: 512 * gib},
		"Standard_E32ps_v5":   {cpu: 32_000, memory: 208 * gib},
		"Standard_F72s_v2":    {cpu: 72_000, memory: 144 * gib},
		"Standard_F16als_v6":  {cpu: 16_000, memory: 32 * gib},
		"Standard_F64as_v6":   {cpu: 64_000, memory: 256 * gib},
		"Standard_B2ts_v2":    {cpu: 2000, memory: gib},
		"Standard_B2ls_v2":    {cpu: 2000, memory: 4 * gib},
		"Standard_B32s_v2":    {cpu: 32_000, memory: 128 * gib},
		"n2-custom-6-20480":   {cpu: 6000, memory: 20 * gib},
		"custom-2-7680-ext":   {cpu: 2000, memory: 7680 << 20},
		"e2-micro":            {cpu: 940, memory: gib},
		"e2-medium":           {cpu: 940, memory: 4 * gib},
		"Standard_E96s_v5":    {},
		"Standard_E4-2s_v5":   {},
		"Standard_DS2_v2":     {},
		"Standard_NC4as_T4_3": {devices: true},
		"Standard_NV6ads_v5":  {devices: true},
		"n2-standard":         {},
	} {
		of := googleSize
		if strings.HasPrefix(name, azurePrefix) {
			of = azureSize
		}
		if got, err := of(name); err != nil || got != want {
			t.Errorf("%s: got %+v, %v, want %+v", name, got, err, want)
		}
	}
}

// AWS's list states no GPU for a machine with FPGAs, media accelerators or
// Gaudi, and names each in the family of the type.
func TestAMachineWithDevicesIsKnownByItsFamily(t *testing.T) {
	for _, c := range []struct {
		gpus, family string
		want         bool
	}{
		{"", "General purpose", false},
		{"NA", "Compute optimized", false},
		{"", "", false},
		{"0.125", "GPU instance", true},
		{"1", "", true},
		{"", "FPGA Instances", true},
		{"", "Machine Learning ASIC Instances", true},
		{"", "Media Accelerator Instances", true},
	} {
		if got := accelerated(c.gpus, c.family); got != c.want {
			t.Errorf("%q of the family %q: %t", c.gpus, c.family, got)
		}
	}
}

// A machine whose memory has no price is no cheaper machine.
func TestAMachineInPartHasNoCost(t *testing.T) {
	machine := estimate.Resource{After: []estimate.Priced{{Component: "vcpus", Cost: decimal.MustParse("70")}, {Component: "memory", Cost: decimal.MustParse("30")}, {Component: "boot disk", Cost: decimal.MustParse("5")}}}
	if cost, whole := machineCost(machine); !whole || cost.String() != "100" {
		t.Errorf("the machine costs %s, %t", cost, whole)
	}
	machine.After, machine.LeftOut = machine.After[:1], []estimate.LeftOut{{Component: "memory"}}
	if cost, whole := machineCost(machine); whole {
		t.Errorf("a machine without its memory costs %s", cost)
	}
}

func TestANodeThatIsNotWhole(t *testing.T) {
	for want, n := range map[string]Named{
		"a node needs its type":             {CPU: 1000, Memory: gib},
		"vcpu and memory_gib together":      {Type: "m7g.xlarge", Region: "eu-central-1", CPU: 1000},
		`"m7g xlarge" is not a node's type`: {Type: "m7g xlarge", Region: "eu-central-1"},
		`"M7g.xlarge" is not a node's type`: {Type: "M7g.xlarge", Region: "eu-central-1"},
		`"D4s_v5" is not a node's type`:     {Type: "D4s_v5", Region: "westeurope"},
		`"standard_d4s_v5" is not a node's`: {Type: "standard_d4s_v5", Region: "westeurope"},
		"m7g.xlarge is a type of AWS, and the cluster's region is one of Google Cloud": {Type: "m7g.xlarge", Region: "europe-west3"},
		"Standard_D4s_v5 is a type of Azure":                                           {Type: "Standard_D4s_v5", Region: "eu-central-1"},
		"needs the region of its cluster":                                              {Type: "m7g.xlarge"},
		"a node named by its type needs the region o":                                  {Type: "e2-medium", PricePerHour: "1"},
	} {
		if err := n.Check(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v, want %q", n, err, want)
		}
	}
}
