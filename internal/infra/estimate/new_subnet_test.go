package estimate

import (
	"fmt"
	"testing"

	"github.com/Costroid/costroid/internal/infra/usage"
)

// TestAnEndpointOfAProgramCountsTheZoneOfASubnetTheUpdateMakes holds an
// endpoint of Pulumi's own AWS provider that gets a subnet the update makes
// beside the one it has: the item that waits for the update is one more zone.
func TestAnEndpointOfAProgramCountsTheZoneOfASubnetTheUpdateMakes(t *testing.T) {
	const (
		urn   = "urn:pulumi:dev::shop::aws-native:ec2:"
		waits = "04da6b54-80e4-46f7-96ec-b56ff0331ba9"
	)
	state := func(kind, name, id, inputs, from string) string {
		if id != "" {
			id = fmt.Sprintf(`"id": %q, "outputs": %s, `, id, inputs)
		}
		return fmt.Sprintf(`{"urn": "%s%s::%s", "type": "aws-native:ec2:%s", "custom": true, %s"inputs": %s, "propertyDependencies": {%s}}`, urn, kind, name, kind, id, inputs, from)
	}
	subnet := func(zone string) string { return `{"vpcId": "vpc-1", "availabilityZone": "` + zone + `"}` }
	endpoint := func(subnets string) string {
		return `{"vpcEndpointType": "Interface", "serviceName": "com.amazonaws.eu-central-1.logs", "vpcId": "vpc-1", "subnetIds": [` + subnets + `]}`
	}
	first := state("Subnet", "a", "subnet-a", subnet("eu-central-1a"), "")
	data := fmt.Appendf(nil, `{"config": {"aws-native:region": "eu-central-1"}, "steps": [
		{"op": "same", "urn": "%[1]sSubnet::a", "oldState": %[2]s, "newState": %[2]s},
		{"op": "create", "urn": "%[1]sSubnet::b", "newState": %[3]s},
		{"op": "update", "urn": "%[1]sVpcEndpoint::logs", "oldState": %[4]s, "newState": %[5]s}], "changeSummary": {}}`,
		urn, first, state("Subnet", "b", "", subnet("eu-central-1b"), ""),
		state("VpcEndpoint", "logs", "vpce-1", endpoint(`"subnet-a"`), `"subnetIds": ["`+urn+`Subnet::a"]`),
		state("VpcEndpoint", "logs", "vpce-1", endpoint(`"`+waits+`", "subnet-a"`), `"subnetIds": ["`+urn+`Subnet::a", "`+urn+`Subnet::b"]`))
	before, after := estimateOf(t, newFixture(t), data, &usage.File{}).Totals()
	// 744 hours at USD 0.013 in each zone.
	if before.String() != "9.672" || after.String() != "19.344" {
		t.Errorf("USD %s before the change and %s after it, want 9.672 and 19.344", before, after)
	}
}
