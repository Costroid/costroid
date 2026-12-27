package plan

import "testing"

// FuzzOtherPlans reads a CloudFormation change set, Azure's what-if and a
// state, the plans that are not Terraform's, and each attribute path that a
// price reads of them.
func FuzzOtherPlans(f *testing.F) {
	for _, data := range []string{
		`{"StackName":"shop","Status":"CREATE_COMPLETE","StackId":"arn:aws:cloudformation:eu-central-1:123456789012:stack/shop/1","ChangeSetId":"arn:aws:cloudformation:eu-central-1:123456789012:changeSet/a/1","Changes":[{"Type":"Resource","ResourceChange":{"Action":"Modify","LogicalResourceId":"Db","PhysicalResourceId":"db","ResourceType":"AWS::RDS::DBInstance","Replacement":"False","BeforeContext":"{\"Properties\":{\"DBInstanceClass\":\"db.m7g.large\"}}","AfterContext":"{\"Properties\":{\"DBInstanceClass\":\"db.m7g.xlarge\"}}"}}]}`,
		`{"status":"Succeeded","changes":[{"resourceId":"/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/a/providers/Microsoft.Compute/disks/d","changeType":"Modify","before":{"type":"Microsoft.Compute/disks","location":"westeurope","properties":{"diskSizeGB":64}},"after":{"type":"Microsoft.Compute/disks","location":"westeurope","properties":{"diskSizeGB":128}},"delta":[{"path":"properties.diskSizeGB","propertyChangeType":"Modify","before":64,"after":128}]}]}`,
		`{"version":4,"terraform_version":"1.17.3","resources":[{"mode":"managed","type":"aws_instance","name":"a","provider":"provider[\"registry.terraform.io/hashicorp/aws\"]","instances":[{"index_key":0,"attributes":{"id":"i-1","instance_type":"m7i.large"}}]}]}`,
		`{"format_version":"1.0","terraform_version":"1.17.3","values":{"root_module":{"resources":[{"address":"aws_instance.a","mode":"managed","type":"aws_instance","name":"a","provider_name":"registry.terraform.io/hashicorp/aws","values":{"id":"i-1"}}],"child_modules":[{"address":"module.b"}]}}}`,
	} {
		f.Add([]byte(data))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		one, _ := Parse(data)
		state, _ := ParseStates(StateFile{Name: "a", Data: data}, StateFile{Name: "b", Data: data})
		for _, p := range []*Plan{one, state} {
			if p == nil {
				continue
			}
			for _, r := range p.Resources {
				_, _ = p.Region(r)
				for _, path := range []string{"instance_type", "root_block_device[0].volume_size", "tags.name", "a[1][2].b"} {
					_, _ = r.Before.Get(path)
					_, _ = r.After.Get(path)
				}
			}
		}
	})
}
