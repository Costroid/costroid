package estimate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/usage"
)

// costs are the months before and after of each resource with a figure, a line
// each, in the order of the estimate.
func costs(result *Result) string {
	var lines []string
	for _, r := range result.Resources {
		before, after := (&Result{Resources: []Resource{r}}).Totals()
		if before.Sign() != 0 || after.Sign() != 0 {
			lines = append(lines, fmt.Sprintf("%s: %s, %s", r.Address, before, after))
		}
	}
	return strings.Join(lines, "\n")
}

// TestAVolumeOutlastsItsServer prices plans that Terraform 1.17.3 and its AWS
// provider 6.75.0 wrote of the main.tf and the state beside each, with no
// account. A server of 744 hours at USD 0.10 with 8 GB at 0.08 is 75.04 a month,
// 1,000 GB are 80 and 500 GB are 40.
func TestAVolumeOutlastsItsServer(t *testing.T) {
	f := newFixture(t)
	for name, want := range map[string]string{
		"removed": `aws_ebs_volume.data: 40, 40
aws_instance.shop: 75.04, 0
aws_instance.web: 75.04, 0
aws_instance.web volume /dev/sdf (kept): 80, 80`,
		"replaced": `aws_instance.shop: 75.04, 115.04
aws_instance.shop volume /dev/sdf (kept): 40, 40
aws_instance.web: 155.04, 75.04`,
	} {
		data, err := os.ReadFile(filepath.Join("testdata", "volumes-that-stay", name, "plan.json"))
		if err != nil {
			t.Fatal(err)
		}
		result := estimateOf(t, f, data, &usage.File{})
		if got := costs(result); got != want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, want)
		}
		if text := summary(result); !strings.Contains(text, "It is set to stay when its server goes") {
			t.Errorf("%s does not say why the volume stays:\n%s", name, text)
		}
	}
}

// TestVolumesOfAServerThatGoes prices the other shapes in which a server leaves
// a volume, takes it along, or had one that the plan does not tell of again.
func TestVolumesOfAServerThatGoes(t *testing.T) {
	const (
		block = `{"ami": {}, "instance_type": {}, "root_block_device": [{"volume_type": {}, "volume_size": {}}]}`
		made  = `{"ami": "ami-2", "instance_type": "m7i.large", "associate_public_ip_address": false, "launch_template": [], "root_block_device": [{"volume_type": "gp3", "volume_size": 8}]}`
		later = `{"id": true, "root_block_device": [{"volume_id": true}], "ebs_block_device": true}`
	)
	// ran is a server with 8 GB at the root, and disk 1,000 GB beside it.
	ran := func(rootGoes bool, disks ...string) string {
		return fmt.Sprintf(`{"id": "i-1", "ami": "ami-1", "instance_type": "m7i.large", "associate_public_ip_address": false, "availability_zone": "eu-central-1a",
			"root_block_device": [{"device_name": "/dev/xvda", "volume_id": "vol-root", "volume_type": "gp3", "volume_size": 8, "iops": 3000, "throughput": 125, "delete_on_termination": %t}], "ebs_block_device": [%s]}`,
			rootGoes, strings.Join(disks, ","))
	}
	disk := func(name string, goes bool, more string) string {
		return fmt.Sprintf(`{"device_name": "/dev/%s", "volume_id": "vol-%[1]s", "volume_type": "gp3", "volume_size": 1000, "iops": 3000, "throughput": 125, "delete_on_termination": %t%s}`, name, goes, more)
	}
	f := newFixture(t)
	for _, c := range []struct {
		name, want, named string
		plan              []byte
	}{
		{"a root volume stays", "aws_instance.web: 74.4, 0\naws_instance.web volume /dev/xvda (kept): 0.64, 0.64", "",
			planText(planning{"aws_instance.web", "delete", ran(false), "", "", block})},
		{"it stays when the server is replaced", "aws_instance.web: 74.4, 75.04\naws_instance.web volume /dev/xvda (kept): 0.64, 0.64", "",
			planText(planning{"aws_instance.web", "delete create", ran(false), made, `{"id": true, "root_block_device": [{"volume_id": true}], "ebs_block_device": []}`, block})},
		{"one of two volumes stays", "aws_instance.web: 155.04, 0\naws_instance.web volume /dev/sdg (kept): 80, 80", "",
			planText(planning{"aws_instance.web", "delete", ran(true, disk("sdf", true, ""), disk("sdg", false, "")), "", "", ""})},
		// 3,000 IOPS past the free ones at 0.005.
		{"its IOPS stay with it", "aws_instance.web: 75.04, 0\naws_instance.web volume /dev/sdf (kept): 95, 95", "",
			planText(planning{"aws_instance.web", "delete", ran(true, strings.Replace(disk("sdf", false, ""), `"iops": 3000`, `"iops": 6000`, 1)), "", "", ""})},
		{"nothing stays", "aws_instance.web: 155.04, 0", "",
			planText(planning{"aws_instance.web", "delete", ran(true, disk("sdf", true, "")), "", "", ""})},
		{"a server that is updated keeps its volumes", "aws_instance.web: 155.04, 155.04", "",
			planText(planning{"aws_instance.web", "update", ran(true, disk("sdf", false, "")), ran(true, disk("sdf", false, "")), "", block})},
		{"the image may map the volume again", "aws_instance.web: 155.04, 75.04", "volume",
			planText(planning{"aws_instance.web", "delete create", ran(true, disk("sdf", true, `, "snapshot_id": "snap-1"`)), made, later, block})},
		{"a Spot instance", "aws_spot_instance_request.web: 75.04, 0\naws_spot_instance_request.web volume /dev/sdf (kept): 80, 80", "",
			planText(planning{"aws_spot_instance_request.web", "delete", ran(true, disk("sdf", false, "")), "", "", ""})},
	} {
		result := estimateOf(t, f, c.plan, &usage.File{})
		if got := costs(result); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", c.name, got, c.want)
		}
		var named []string
		for _, r := range result.Resources {
			named = append(named, r.Unpriced...)
		}
		if got := strings.Join(named, ", "); got != c.named {
			t.Errorf("%s: %q has a figure on one side alone, want %q", c.name, got, c.named)
		}
	}
}

// TestAVolumeOutlastsTheServerOfAStack does the same with a change set and with
// previews of both of Pulumi's providers of AWS.
func TestAVolumeOutlastsTheServerOfAStack(t *testing.T) {
	quoted := func(properties string) string {
		text, err := json.Marshal(`{"Properties": ` + properties + `}`)
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	const native = `{"InstanceType": "m7i.large", "ImageId": "ami-1", "AvailabilityZone": "eu-central-1a", "NetworkInterfaces": [{"DeviceIndex": "0", "AssociatePublicIpAddress": "false"}], "BlockDeviceMappings": [
		{"DeviceName": "/dev/xvda", "Ebs": {"VolumeType": "gp3", "VolumeSize": "8"}}, {"DeviceName": "/dev/sdf", "Ebs": {"VolumeType": "gp3", "VolumeSize": "1000", "DeleteOnTermination": %s}}]}`
	set := func(goes string) []byte {
		return []byte(`{"ChangeSetId": "arn:aws:cloudformation:eu-central-1:111122223333:changeSet/x/1", "ChangeSetName": "x", "StackId": "arn:aws:cloudformation:eu-central-1:111122223333:stack/web/1", "StackName": "web", "Status": "CREATE_COMPLETE", "CreationTime": "2026-12-01T00:00:00+00:00", "Changes": [
			{"Type": "Resource", "ResourceChange": {"Action": "Remove", "LogicalResourceId": "Server", "PhysicalResourceId": "i-1", "ResourceType": "AWS::EC2::Instance", "Scope": [], "Details": [], "BeforeContext": ` + quoted(fmt.Sprintf(native, goes)) + `}}]}
			{"TemplateBody": {"Resources": {}}}`)
	}
	preview := func(kind, before string) []byte {
		return fmt.Appendf(nil, `{"config": {"aws:region": "eu-central-1", "aws-native:region": "eu-central-1"}, "steps": [{"op": "delete", "urn": "urn:pulumi:prod::web::%s::web",
			"oldState": {"custom": true, "type": "%[1]s", "id": "i-1", "inputs": %[2]s, "outputs": %[2]s}}], "changeSummary": {"delete": 1}}`, kind, before)
	}
	const classic = `{"instanceType": "m7i.large", "ami": "ami-1", "availabilityZone": "eu-central-1a", "associatePublicIpAddress": false, "rootBlockDevice": {"deviceName": "/dev/xvda", "volumeId": "vol-1", "volumeType": "gp3", "volumeSize": 8, "deleteOnTermination": true},
		"ebsBlockDevices": [{"deviceName": "/dev/sdf", "volumeId": "vol-2", "volumeType": "gp3", "volumeSize": 1000, "deleteOnTermination": false}]}`
	f := newFixture(t)
	for _, c := range []struct {
		name, want string
		plan       []byte
	}{
		{"a change set", "web/Server: 75.04, 0\nweb/Server volume /dev/sdf (kept): 80, 80", set(`"false"`)},
		{"a change set, with a value of its own type", "web/Server: 75.04, 0\nweb/Server volume /dev/sdf (kept): 80, 80", set(`false`)},
		{"a change set whose volume goes", "web/Server: 155.04, 0", set(`"true"`)},
		{"aws", "aws:ec2:Instance::web: 75.04, 0\naws:ec2:Instance::web volume /dev/sdf (kept): 80, 80", preview("aws:ec2/instance:Instance", classic)},
		{"aws-native", "aws-native:ec2:Instance::web: 75.04, 0\naws-native:ec2:Instance::web volume /dev/sdf (kept): 80, 80", preview("aws-native:ec2:Instance",
			`{"instanceType": "m7i.large", "imageId": "ami-1", "availabilityZone": "eu-central-1a", "networkInterfaces": [{"deviceIndex": "0", "associatePublicIpAddress": false}], "blockDeviceMappings": [
				{"deviceName": "/dev/xvda", "ebs": {"volumeType": "gp3", "volumeSize": 8}}, {"deviceName": "/dev/sdf", "ebs": {"volumeType": "gp3", "volumeSize": 1000, "deleteOnTermination": false}}]}`)},
	} {
		result := estimateOf(t, f, c.plan, &usage.File{})
		if got := costs(result); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", c.name, got, c.want)
		}
	}
}

// TestAGroupOnALaunchConfigurationThatRuns prices a group whose launch
// configuration is replaced without its volume. The state of one that asks for no
// Spot price and no tenancy holds an empty text for each. Two instances of 744
// hours at USD 0.10 with 8 GB at 0.08 are 150.08, and 1,000 GB of each are 160.
func TestAGroupOnALaunchConfigurationThatRuns(t *testing.T) {
	const (
		group = `{"id": "web", "name": "web", "min_size": 2, "max_size": 2, "desired_capacity": 2, "availability_zones": ["eu-central-1a"], "launch_template": [], "mixed_instances_policy": []`
		size  = `"instance_type": "m7i.large", "enable_monitoring": false, "associate_public_ip_address": false, "root_block_device": [{"volume_type": "gp3", "volume_size": 8}]`
	)
	const ran = `{"id": "web-1", "name": "web-1", "name_prefix": "web-", "spot_price": "", "placement_tenancy": "", ` + size + `, "ebs_block_device": [{"device_name": "/dev/sdf", "volume_type": "gp3", "volume_size": 1000, "delete_on_termination": true}]}`
	f := newFixture(t)
	result := estimateOf(t, f, planText(
		planning{"aws_launch_configuration.web", "create delete", ran, `{"name_prefix": "web-", ` + size + `}`, `{"id": true, "name": true, "ebs_block_device": true}`, `{"name_prefix": {}, "instance_type": {}, "enable_monitoring": {}, "root_block_device": [{"volume_type": {}, "volume_size": {}}]}`},
		planning{"aws_autoscaling_group.web", "update", group + `, "launch_configuration": "web-1"}`, group + `}`, `{"launch_configuration": true}`,
			`{"min_size": {}, "max_size": {}, "desired_capacity": {}, "launch_configuration": {"references": ["aws_launch_configuration.web.name", "aws_launch_configuration.web"]}}`},
	), &usage.File{})
	if before, after := result.Totals(); before.String() != "310.08" || after.String() != "150.08" {
		t.Errorf("USD %s before and %s after, want 310.08 and 150.08\n%s", before, after, summary(result))
	}
}
