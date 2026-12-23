package estimate

import (
	"maps"
	"testing"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

const (
	ec2ARN = "arn:aws:ec2:eu-central-1:111122223333:"
	runs   = `{"id": "i-0abc", "arn": "` + ec2ARN + `instance/i-0abc", "instance_type": "m7i.large", "tenancy": "default", "monitoring": true, "associate_public_ip_address": true, "availability_zone": "eu-central-1a",
		"root_block_device": [{"volume_id": "vol-0root", "volume_type": "gp3", "volume_size": 20, "iops": 4000, "throughput": 125}],
		"ebs_block_device": [{"device_name": "/dev/sdf", "volume_id": "vol-0one", "volume_type": "gp3", "volume_size": 50, "iops": 3000, "throughput": 125},
			{"device_name": "/dev/sdg", "volume_id": "vol-0two", "volume_type": "gp3", "volume_size": 60, "iops": 3000, "throughput": 125}]}`
	billing = `version: 1
resources:
  aws_instance.web:
    operating_system: Linux
    detailed_monitoring_metrics: 7
`
)

// instanceChange is a plan of one instance and the change its actions make to it.
func instanceChange(t *testing.T, actions, before, after, unknown string) *plan.Plan {
	t.Helper()
	p, err := plan.Parse([]byte(`{"format_version": "1.2", "resource_changes": [{"address": "aws_instance.web", "mode": "managed", "type": "aws_instance", "name": "web",
		"provider_name": "registry.terraform.io/hashicorp/aws", "change": {"actions": ` + actions + `, "before": ` + before + `, "after": ` + after + `, "after_unknown": ` + unknown + `}}],
		"configuration": {"provider_config": {"aws": {"name": "aws", "full_name": "registry.terraform.io/hashicorp/aws", "expressions": {"region": {"constant_value": "eu-central-1"}}}},
		"root_module": {"resources": [{"address": "aws_instance.web", "mode": "managed", "type": "aws_instance", "name": "web", "provider_config_key": "aws",
			"expressions": {"ebs_block_device": [{"volume_size": {"constant_value": 50}}, {"volume_size": {"constant_value": 60}}]}}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestEachRowNamesWhatItsBillCharges reads the id each row of an instance
// states, whose volumes the bill charges under ids of their own. A resource
// the change creates has no id yet, one it replaces gets another, and one it
// deletes keeps the one it has.
func TestEachRowNamesWhatItsBillCharges(t *testing.T) {
	f := newFixture(t)
	words, err := usage.Parse([]byte(billing))
	if err != nil {
		t.Fatal(err)
	}
	const later = `{"id": true, "arn": true, "root_block_device": [{"volume_id": true}], "ebs_block_device": [{"volume_id": true}, {"volume_id": true}]}`
	stated := map[string]string{
		"compute": "i-0abc", "detailed monitoring": ec2ARN + "instance/i-0abc", "public ipv4 address": "",
		"root volume": "vol-0root", "root volume gp3 iops": "vol-0root", "volume": "vol-0one", "volume 2": "vol-0two",
	}
	none, left := map[string]string{}, map[string]string{}
	for part, id := range stated {
		none[part], left[focusfile.LeftMeter(part)] = "", id
	}
	for name, c := range map[string]struct {
		plan *plan.Plan
		want map[string]string
	}{
		"left as it is": {instanceChange(t, `["no-op"]`, runs, runs, `{}`), stated},
		"updated":       {instanceChange(t, `["update"]`, runs, runs, `{}`), stated},
		"created":       {instanceChange(t, `["create"]`, "null", runs, later), none},
		"replaced":      {instanceChange(t, `["delete", "create"]`, runs, runs, later), none},
		"deleted":       {instanceChange(t, `["delete"]`, runs, "null", `{}`), left},
	} {
		result, err := Run(Options{Plan: c.plan, Mappings: f.mappings, Usage: words, Bundle: f.bundle, At: estimatetest.At})
		if err != nil {
			t.Fatal(err)
		}
		for visibility, keeps := range map[string]bool{focus.VisibilityPrivate: true, focus.VisibilityInternal: true, focus.VisibilityPublic: false, "": false} {
			got := map[string]string{}
			for _, row := range result.Rows(RowOptions{Source: "infrastructure", Tags: map[string]string{focus.TagRepoVisibility: visibility}}) {
				got[string(row.SkuMeter)] = ""
				if row.ResourceID != nil {
					got[string(row.SkuMeter)] = *row.ResourceID
				}
			}
			want := maps.Clone(c.want)
			for part := range want {
				if !keeps {
					want[part] = ""
				}
			}
			if !maps.Equal(got, want) {
				t.Errorf("%s, repository %q: %v, want %v", name, visibility, got, want)
			}
		}
	}
}
