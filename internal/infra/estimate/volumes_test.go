package estimate

import (
	"cmp"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
)

// volumePart is the name of a part that a volume's own settings make: the
// volume, its type and what of it is billed.
var volumePart = regexp.MustCompile(`^(.*volume(?: \d+)?) (gp3|io1|io2) (iops tier [23]|iops|throughput)$`)

// setVolumes writes one type, size and speed over every volume below value: of
// a server, a template, a fleet and an image.
func setVolumes(value any, kind, iops, throughput string) {
	switch value := value.(type) {
	case []any:
		for _, one := range value {
			setVolumes(one, kind, iops, throughput)
		}
	case map[string]any:
		for _, name := range []string{"volume_type", "volume_size", "iops", "throughput"} {
			// What the plan does not tell: it tells now.
			if _, unknown := value[name].(bool); unknown {
				delete(value, name)
			}
		}
		if value["volume_size"] != nil {
			for name, set := range map[string]string{"volume_type": kind, "volume_size": "100", "iops": iops, "throughput": throughput} {
				// An image states its numbers as texts.
				if _, text := value["volume_size"].(string); text || name == "volume_type" {
					value[name] = set
				} else {
					value[name] = json.Number(set)
				}
			}
		}
		for _, one := range value {
			setVolumes(one, kind, iops, throughput)
		}
	}
}

// TestEachVolumePaysForItsOwnSpeed gives every volume of the goldens that
// launch servers the same 100 GB and the same speed, and works out what one
// volume pays by hand: gp3 for what is past 3,000 IOPS and 125 MiB/s, io1 for
// each of its IOPS, and io2 for the first 32,000, the next 32,000 and the rest
// at three prices. As many volumes run as there are hundreds of GB.
func TestEachVolumePaysForItsOwnSpeed(t *testing.T) {
	f := newFixture(t)
	seen := map[string]bool{}
	for _, c := range []struct {
		kind, iops, throughput string
		want                   map[string]string
	}{
		{"gp3", "5000", "500", map[string]string{"gp3 iops": "2000", "gp3 throughput": "0.3662109375"}},
		{"gp3", "3000", "125", nil},
		{"io1", "500", "0", map[string]string{"io1 iops": "500"}},
		{"io2", "70000", "0", map[string]string{"io2 iops": "32000", "io2 iops tier 2": "32000", "io2 iops tier 3": "6000"}},
		{"io2", "64000", "0", map[string]string{"io2 iops": "32000", "io2 iops tier 2": "32000"}},
		{"io2", "40000", "0", map[string]string{"io2 iops": "32000", "io2 iops tier 2": "8000"}},
		{"io2", "32000", "0", map[string]string{"io2 iops": "32000"}},
	} {
		for _, golden := range []string{"image-volumes", "fleet-images", "compute-variants", "instance-templates", "instance-templates-over-image", "asg-volumes", "nodes-volumes", "disks-typical"} {
			dir := filepath.Join("testdata", "plans", golden)
			doc := readDocument(t, dir)
			setVolumes(map[string]any(doc), c.kind, c.iops, c.throughput)
			data, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			for _, resource := range estimateOf(t, f, data, usageOf(t, dir)).Resources {
				kind, _, _ := strings.Cut(resource.Address, ".")
				stored := map[string]decimal.Decimal{}
				for _, part := range resource.After {
					stored[part.Component] = part.Quantity
				}
				paid := map[string][]string{}
				for _, part := range resource.After {
					names := volumePart.FindStringSubmatch(part.Component)
					if names == nil {
						continue
					}
					what := names[2] + " " + names[3]
					paid[names[1]] = append(paid[names[1]], what)
					seen[kind+" "+strings.TrimRight(names[1], " 0123456789")+" "+what] = true
					want := decimal.MustParse(cmp.Or(c.want[what], "0")).Mul(stored[names[1]]).DivPow10(2)
					if apart := decimal.MustParse("0.001"); part.Quantity.Cmp(want.Add(apart)) > 0 || want.Cmp(part.Quantity.Add(apart)) > 0 {
						t.Errorf("%s, %s at %s IOPS and %s MiB/s: %s %s is %s, want %s", golden, c.kind, c.iops, c.throughput, resource.Address, part.Component, part.Quantity, want)
					}
				}
				for volume, got := range paid {
					if len(got) != len(c.want) {
						t.Errorf("%s, %s at %s IOPS: %s %s pays for %q", golden, c.kind, c.iops, resource.Address, volume, got)
					}
				}
			}
		}
	}
	for _, server := range []struct{ kind, volumes string }{
		{"aws_instance", "root volume, volume, template volume, image volume"},
		{"aws_spot_instance_request", "root volume, volume, image volume"},
		{"aws_autoscaling_group", "root volume, volume, image volume"},
		{"aws_eks_node_group", "root volume, volume, image volume"},
		{"aws_ec2_fleet", "root volume, volume, image volume"},
		{"aws_spot_fleet_request", "root volume, volume, image volume"},
		{"aws_batch_compute_environment", "root volume, volume, image volume"},
	} {
		for volume := range strings.SplitSeq(server.volumes, ", ") {
			for _, what := range []string{"gp3 iops", "gp3 throughput", "io1 iops", "io2 iops", "io2 iops tier 2", "io2 iops tier 3"} {
				if name := server.kind + " " + volume + " " + what; !seen[name] {
					t.Errorf("no golden prices the part %s", name)
				}
			}
		}
	}
}
