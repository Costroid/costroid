package mapping

import (
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
)

// memoryMapping is a disk whose kind and hours a usage file states, its
// support, which reads the price of the disk, and its copies, which read
// neither.
const memoryMapping = `
  - name: support
    service: ExampleDisk
    class: ondemand
    category: Storage
    unit: vCPU-Hours
    where: {Kind: '"support"'}
    quantity: sku_attr("disk", "vCPU") * month_hours()
  - name: copies
    service: ExampleDisk
    class: ondemand
    category: Storage
    unit: GB-Months
    where: {Kind: '"copy"'}
    quantity: attr("size")
`

// TestOnlyWhatReadsAUsageThatMovedRunsAgain evaluates one disk at one usage
// after another. The hours run the disk again and leave its copies, and the
// support follows the price of the disk, though it reads no usage itself.
func TestOnlyWhatReadsAUsageThatMovedRunsAgain(t *testing.T) {
	set, err := load(t, strings.TrimSuffix(testMapping(`where: {Kind: 'usage("system")'}`, `quantity: usage("hours")`), "\n")+memoryMapping)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	var memory Memory
	at := func(hours int64, system string) (answers []*Answered, asked string) {
		stated := decimal.FromInt(hours)
		in := Input{
			Address: "example_disk.a", Type: "example_disk", After: object(t, `{"size": 10}`, `{}`), MonthHours: 744,
			SkuAttr: func(p Part, _ string) (string, error) {
				return map[string]string{"Linux": "2", "Windows": "4"}[p.Where["Kind"]], nil
			},
			Usage: func(key string) (Value, bool) {
				if key == "hours" {
					return Value{Number: &stated}, true
				}
				return Value{Text: system}, true
			},
			Asked: func(ask Ask) { asked += ask.Key + " " },
		}
		answers, err := m.EvaluateAgain(in, &memory)
		if err != nil {
			t.Fatal(err)
		}
		return answers, asked
	}
	first, asked := at(1, "Linux")
	for _, tc := range []struct {
		hours           int64
		system          string
		same            bool
		disk, supported string
	}{
		{1, "Linux", true, "1", "1488"},
		{5, "Linux", false, "5", "1488"},
		{1, "Windows", false, "1", "2976"},
		{1, "Linux", true, "1", "1488"},
	} {
		got, again := at(tc.hours, tc.system)
		if disk := got[0].Parts[0]; disk.Quantity.String() != tc.disk || disk.Where["Kind"] != tc.system || (got[0] == first[0]) != tc.same {
			t.Errorf("%d hours of %s: %s of %s, the first answer %t", tc.hours, tc.system, disk.Quantity, disk.Where["Kind"], got[0] == first[0])
		}
		if support := got[1].Parts[0].Quantity.String(); support != tc.supported {
			t.Errorf("%d hours of %s: support of %s, want %s", tc.hours, tc.system, support, tc.supported)
		}
		if got[2] != first[2] {
			t.Errorf("%d hours of %s: the copies ran again", tc.hours, tc.system)
		}
		if again != asked {
			t.Errorf("%d hours of %s: asks for %q, and for %q at first", tc.hours, tc.system, again, asked)
		}
	}
}
