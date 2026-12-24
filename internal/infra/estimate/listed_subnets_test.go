package estimate

import (
	"encoding/json"
	"testing"

	"github.com/Costroid/costroid/internal/infra/usage"
)

// TestAnEndpointCountsEverySubnetItLists holds that an endpoint of a stack is
// billed for each subnet its list holds, those the change set leaves out
// because they do not change among them.
func TestAnEndpointCountsEverySubnetItLists(t *testing.T) {
	const waits = "{{changeSet:KNOWN_AFTER_APPLY}}"
	type object = map[string]any
	ref := func(name string) object { return object{"Ref": name} }
	text := func(v any) string {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	subnet := func(zone string) object { return object{"AvailabilityZone": zone, "VpcId": "vpc-1"} }
	endpoint := func(ids ...any) object {
		return object{"VpcEndpointType": "Interface", "ServiceName": "com.amazonaws.eu-central-1.logs", "VpcId": "vpc-1", "SubnetIds": ids}
	}
	change := func(action, name, kind, id string, before, after object) object {
		one := object{"Action": action, "LogicalResourceId": name, "ResourceType": kind, "PhysicalResourceId": id, "Scope": []any{}, "Details": []any{}}
		if action == "Modify" {
			one["Replacement"] = map[bool]string{true: "True", false: "False"}[kind == "AWS::EC2::Subnet"]
		}
		if before != nil {
			one["BeforeContext"] = text(object{"Properties": before})
		}
		if after != nil {
			one["AfterContext"] = text(object{"Properties": after})
		}
		return object{"Type": "Resource", "ResourceChange": one}
	}
	moved := change("Modify", "a", "AWS::EC2::Subnet", "subnet-a", subnet("eu-central-1b"), subnet("eu-central-1c"))
	logs := func(before, after object) object {
		return change("Modify", "logs", "AWS::EC2::VPCEndpoint", "vpce-1", before, after)
	}
	f := newFixture(t)
	for _, c := range []struct {
		name          string
		changes       []object
		subnets       object
		listed        []any
		before, after string
	}{
		{"one of two moves to another zone", []object{moved, logs(endpoint("subnet-a", "subnet-b"), endpoint(waits, "subnet-b"))},
			object{"a": subnet("eu-central-1c"), "b": subnet("eu-central-1a")}, []any{ref("a"), ref("b")}, "19.344", "19.344"},
		{"one of two is taken away", []object{
			change("Remove", "a", "AWS::EC2::Subnet", "subnet-a", subnet("eu-central-1b"), nil), logs(endpoint("subnet-a", "subnet-b"), endpoint("subnet-b"))},
			object{"b": subnet("eu-central-1a")}, []any{ref("b")}, "19.344", "9.672"},
		{"one is of another stack", []object{moved, logs(endpoint("subnet-a", "subnet-9"), endpoint(waits, "subnet-9"))},
			object{"a": subnet("eu-central-1c")}, []any{ref("a"), "subnet-9"}, "19.344", "19.344"},
	} {
		resources := object{"logs": object{"Type": "AWS::EC2::VPCEndpoint", "Properties": endpoint(c.listed...)}}
		for name, properties := range c.subnets {
			resources[name] = object{"Type": "AWS::EC2::Subnet", "Properties": properties}
		}
		data := text(object{"ChangeSetName": "x", "ChangeSetId": "arn:aws:cloudformation:eu-central-1:111122223333:changeSet/x/1",
			"StackId": "arn:aws:cloudformation:eu-central-1:111122223333:stack/shop/1", "StackName": "shop",
			"Status": "CREATE_COMPLETE", "Changes": c.changes}) + "\n" + text(object{"TemplateBody": object{"Resources": resources}})
		before, after := estimateOf(t, f, []byte(data), &usage.File{}).Totals()
		// 744 hours at USD 0.013 in each zone.
		if before.String() != c.before || after.String() != c.after {
			t.Errorf("%s: USD %s before the change and %s after it, want %s and %s", c.name, before, after, c.before, c.after)
		}
	}
}
