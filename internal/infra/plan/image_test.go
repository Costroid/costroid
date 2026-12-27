package plan

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// imageOf is an aws_ami data source as the provider reads it, which keeps the
// numbers of a volume as texts.
func imageOf(id, operation string, volumes ...string) string {
	return fmt.Sprintf(`{"address": "data.aws_ami.%s", "mode": "data", "type": "aws_ami", "name": %q, "values": {"id": %q, "usage_operation": %q,
		"root_device_name": "/dev/xvda", "block_device_mappings": [%s], "product_codes": []}}`, id, id, id, operation, strings.Join(volumes, ", "))
}

const (
	rootVolume   = `{"device_name": "/dev/xvda", "ebs": {"volume_size": "8", "volume_type": "gp3", "iops": "3000", "throughput": "125"}, "no_device": "", "virtual_name": ""}`
	largerRoot   = `{"device_name": "/dev/xvda", "ebs": {"volume_size": "30", "volume_type": "gp2", "iops": "0"}}`
	secondVolume = `{"device_name": "/dev/sdb", "ebs": {"volume_size": "100", "volume_type": "gp3", "iops": "3000", "throughput": "125"}}`
	// A device of the image that is no EBS volume.
	storeVolume = `{"device_name": "/dev/sdc", "ebs": {}, "virtual_name": "ephemeral0"}`
)

// TestAnImageIsTheOneThePlanRead reads an image by its id from the plan's data
// sources. Before the change, one that was not read is like the ones that
// were, where they are alike, and after it nothing is taken for granted.
func TestAnImageIsTheOneThePlanRead(t *testing.T) {
	small := MachineImage{Operation: "RunInstances", RootDevice: "/dev/xvda", RootType: "gp3", RootSize: 8, RootIOPS: 3000, RootThroughput: 125}
	like := func(image MachineImage, id string) MachineImage {
		image.Assumed = "the plan does not hold the image " + id + " that ran before the change, so it is taken to be like the image the plan read"
		return image
	}
	two := small
	two.Volumes = []ImageVolume{{"/dev/sdb", "gp3", 100, 3000, 125}}
	for _, c := range []struct {
		what   string
		images []string
		id     string
		past   bool
		want   MachineImage
		ok     bool
	}{
		{"read", []string{imageOf("ami-1", "RunInstances", rootVolume)}, "ami-1", false, small, true},
		{"with volumes beside its root", []string{imageOf("ami-1", "RunInstances", secondVolume, rootVolume, storeVolume)}, "ami-1", false, two, true},
		{"with no EBS root", []string{imageOf("ami-1", "RunInstances", storeVolume)}, "ami-1", false, MachineImage{Operation: "RunInstances"}, true},
		{"not read", []string{imageOf("ami-1", "RunInstances", rootVolume)}, "ami-0", false, MachineImage{}, false},
		{"not named", []string{imageOf("ami-1", "RunInstances", rootVolume)}, "", true, MachineImage{}, false},
		{"not read, before", []string{imageOf("ami-1", "RunInstances", rootVolume)}, "ami-0", true, like(small, "ami-0"), true},
		{"not read, before, beside two alike", []string{imageOf("ami-1", "RunInstances", rootVolume), imageOf("ami-2", "RunInstances", rootVolume)}, "ami-0", true, like(small, "ami-0"), true},
		{"not read, before, beside two that differ", []string{imageOf("ami-1", "RunInstances", rootVolume), imageOf("ami-2", "RunInstances", largerRoot)}, "ami-0", true, MachineImage{}, false},
		{"not read, before, beside two systems", []string{imageOf("ami-1", "RunInstances", rootVolume), imageOf("ami-2", "RunInstances:0002", rootVolume)}, "ami-0", true, MachineImage{}, false},
		{"none read", nil, "ami-0", true, MachineImage{}, false},
	} {
		p, err := Parse([]byte(fmt.Sprintf(`{"format_version": "1.2", "resource_changes": [], "prior_state": {"values": {"root_module": {"child_modules": [{"resources": [%s]}]}}}}`, strings.Join(c.images, ", "))))
		if err != nil {
			t.Fatal(err)
		}
		if c.past {
			p = p.standing()
		}
		if got, ok := p.MachineImage(c.id); !reflect.DeepEqual(got, c.want) || ok != c.ok {
			t.Errorf("an image %s: %+v, %v, want %+v, %v", c.what, got, ok, c.want, c.ok)
		}
	}
}

// TestAServerMadeAgainFromAnImageThatThePlanHolds says nothing of the volumes it
// ran with, as the image tells the new ones. Without the image, they are named.
func TestAServerMadeAgainFromAnImageThatThePlanHolds(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "estimate", "testdata", "plans", "image-volumes", "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	again := func(data []byte) []Part {
		p, err := Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		at := slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == "aws_instance.runs" })
		return p.Resources[at].Again
	}
	if got := again(data); len(got) != 0 {
		t.Errorf("with the image: %+v, want nothing", got)
	}
	unread := bytes.ReplaceAll(data, []byte(`"type":"aws_ami"`), []byte(`"type":"aws_ami_ids"`))
	if got := again(unread); len(got) != 1 || got[0].Reason != ofTheImage {
		t.Errorf("without the image: %+v, want the volume", got)
	}
}
