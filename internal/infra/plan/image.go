package plan

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// MachineImage is what an AWS machine image decides of an instance that is
// made from it and does not state it itself.
type MachineImage struct {
	// Operation is what AWS bills the hours of an instance as, by the operating
	// system and the software the image holds, as RunInstances:0002 for
	// Windows. Sold says the image is sold on AWS Marketplace.
	Operation string
	Sold      bool
	// RootDevice is the device of the root volume, as /dev/xvda, and RootType
	// the kind of volume, as gp3. RootSize is in GB, 0 where the image has no
	// root volume, and the IOPS and the throughput are 0 where it states none.
	RootDevice, RootType               string
	RootSize, RootIOPS, RootThroughput int
	// Volumes are the image's volumes beside the root volume, by their devices.
	Volumes []ImageVolume
	// Assumed is what was taken for granted where the plan did not read the
	// image itself; empty where it did.
	Assumed string
}

// ImageVolume is one volume that an instance gets from its image, on Device.
// Size is in GB, and the IOPS and the throughput are 0 where the image states
// none.
type ImageVolume struct {
	Device, Type           string
	Size, IOPS, Throughput int
}

// MachineImage answers the AWS machine image with the id, as an aws_ami data
// source of the plan read it. A plan reads the image of today and not the one
// that ran before a change. So before the change an image that was not read is
// taken to be like the ones that were, where they are all alike.
func (p *Plan) MachineImage(id string) (MachineImage, bool) {
	if id == "" {
		return MachineImage{}, false
	}
	var same MachineImage
	seen, differ := false, false
	for _, read := range p.read {
		if read.kind != "aws_ami" {
			continue
		}
		image := machineImage(read.values)
		if read.values["id"] == id {
			return image, true
		}
		differ = differ || seen && !reflect.DeepEqual(image, same)
		same, seen = image, true
	}
	if !p.past || !seen || differ {
		return MachineImage{}, false
	}
	same.Assumed = fmt.Sprintf("the plan does not hold the image %s that ran before the change, so it is taken to be like the image the plan read", id)
	return same, true
}

// machineImage reads an aws_ami data source.
func machineImage(values map[string]any) MachineImage {
	image := MachineImage{}
	image.Operation, _ = values["usage_operation"].(string)
	codes, _ := values["product_codes"].([]any)
	for _, one := range codes {
		code, _ := one.(map[string]any)
		image.Sold = image.Sold || code["product_code_type"] == "marketplace"
	}
	device, _ := values["root_device_name"].(string)
	mappings, _ := values["block_device_mappings"].([]any)
	for _, one := range mappings {
		mapping, _ := one.(map[string]any)
		ebs, _ := mapping["ebs"].(map[string]any)
		size, kind := wholeText(ebs, "volume_size"), text(ebs, "volume_type")
		switch {
		case size == 0 || kind == "":
		case mapping["device_name"] != device:
			image.Volumes = append(image.Volumes, ImageVolume{text(mapping, "device_name"), kind, size, wholeText(ebs, "iops"), wholeText(ebs, "throughput")})
		default:
			image.RootDevice, image.RootType, image.RootSize = device, kind, size
			image.RootIOPS, image.RootThroughput = wholeText(ebs, "iops"), wholeText(ebs, "throughput")
		}
	}
	slices.SortFunc(image.Volumes, func(a, b ImageVolume) int { return strings.Compare(a.Device, b.Device) })
	return image
}

// text reads a text; empty where there is none.
func text(values map[string]any, name string) string {
	held, _ := values[name].(string)
	return held
}

// wholeText reads a whole number that the provider keeps as a text; 0 where
// there is none.
func wholeText(values map[string]any, name string) int {
	n, err := strconv.Atoi(text(values, name))
	if err != nil || n < 0 {
		return 0
	}
	return n
}
