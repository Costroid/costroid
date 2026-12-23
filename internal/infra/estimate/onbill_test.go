package estimate

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// auroraOld are a cluster on an old version and its two instances, which pay
// for its Extended Support.
var auroraOld = []string{
	inState("aws_rds_cluster.orders", `{"id":"orders","cluster_identifier":"orders","cluster_resource_id":"cluster-A","arn":"arn:aws:rds:eu-central-1:1:cluster:orders","engine":"aurora-postgresql","engine_version":"13.9","engine_mode":"provisioned"}`),
	inState("aws_rds_cluster_instance.a", `{"id":"a","cluster_identifier":"orders","arn":"arn:aws:rds:eu-central-1:1:db:a","engine":"aurora-postgresql","engine_version":"13.9","instance_class":"db.r6g.large"}`),
	inState("aws_rds_cluster_instance.b", `{"id":"b","cluster_identifier":"orders","arn":"arn:aws:rds:eu-central-1:1:db:b","engine":"aurora-postgresql","engine_version":"13.9","instance_class":"db.r6g.large"}`),
}

// An offer names every id under which a bill charges what its settings change,
// or none and the reason.
func TestAnOfferNamesWhatTheBillChargesItUnder(t *testing.T) {
	f := newFixture(t)
	group := `{"id":"sessions","replication_group_id":"sessions","arn":"arn:aws:elasticache:eu-central-1:1:replicationgroup:sessions","engine":"redis","engine_version":"5.0.6","node_type":"cache.m5.large","num_cache_clusters":2,"num_node_groups":1,"replicas_per_node_group":1%s}`
	for name, tc := range map[string]struct {
		state []string
		ids   []string
		why   string
	}{
		"an instance": {[]string{inState("aws_instance.a", fmt.Sprintf(oldInstance, ""))}, []string{"i-1"}, ""},
		// The volume has an id of its own, and the instance's stays the same.
		"a root volume":                   {[]string{inState("aws_instance.a", fmt.Sprintf(strings.Replace(oldInstance, "m4", "m5", 1), `,"root_block_device":[{"volume_id":"vol-1","volume_type":"gp2","volume_size":1200}]`))}, []string{"vol-1"}, ""},
		"a root volume with no id":        {[]string{inState("aws_instance.a", fmt.Sprintf(strings.Replace(oldInstance, "m4", "m5", 1), `,"root_block_device":[{"volume_type":"gp2","volume_size":1200}]`))}, nil, NoIDStated},
		"a cluster its instances pay for": {auroraOld, []string{"arn:aws:rds:eu-central-1:1:db:a", "arn:aws:rds:eu-central-1:1:db:b"}, ""},
		"a cache of two nodes": {[]string{inState("aws_elasticache_replication_group.a", fmt.Sprintf(group, `,"member_clusters":["sessions-002","sessions-001"]`))},
			[]string{"arn:aws:elasticache:eu-central-1:1:cluster:sessions-001", "arn:aws:elasticache:eu-central-1:1:cluster:sessions-002"}, ""},
		"a cache with no nodes in the state": {[]string{inState("aws_elasticache_replication_group.a", fmt.Sprintf(group, ""))}, nil, NoIDStated},
		"a template": {[]string{
			inState("aws_launch_template.web", oldTemplate),
			inState("aws_autoscaling_group.web", `{"id":"web","name":"web","arn":"arn:aws:autoscaling:eu-central-1:1:autoScalingGroup:1:autoScalingGroupName/web","desired_capacity":2,"min_size":2,"max_size":2,"availability_zones":["eu-central-1a"],"launch_template":[{"id":"lt-1","name":"web","version":"$Latest"}]}`),
		}, nil, NewResources},
		"a kind no bill has shown": {[]string{
			inState("aws_neptune_cluster.a", `{"id":"a","cluster_identifier":"a","arn":"arn:aws:rds:eu-central-1:1:cluster:a","engine":"neptune","engine_version":"1.4.1.0"}`),
			inState("aws_neptune_cluster_instance.a", `{"id":"a-1","cluster_identifier":"a","arn":"arn:aws:rds:eu-central-1:1:db:a-1","engine":"neptune","engine_version":"1.4.1.0","instance_class":"db.t3.medium"}`),
		}, nil, NoRuleForID},
	} {
		t.Run(name, func(t *testing.T) {
			found, lines := cheaper(t, statesOf(t, f, tc.state))
			if len(found.Offers) == 0 {
				t.Fatal("nothing is offered")
			}
			for n, offer := range found.Offers {
				if !slices.Equal(offer.Billed.IDs, tc.ids) || offer.Billed.Unknown != tc.why {
					t.Errorf("%s: %+v, want %q %s", lines[n], offer.Billed, tc.ids, tc.why)
				}
			}
		})
	}
}

// Several settings are on the bill under the ids of all, and under none known
// where one has none.
func TestTheIDsOfSeveralChangesAreThoseOfAll(t *testing.T) {
	one, two, none := onBill([]string{"b", "a"}), onBill([]string{"c", "a"}), OnBill{Unknown: NoIDStated}
	if both := one.And(two); !slices.Equal(both.IDs, []string{"a", "b", "c"}) || both.Unknown != "" || !slices.Equal(one.IDs, []string{"a", "b"}) {
		t.Errorf("%+v", both)
	}
	for _, both := range []OnBill{one.And(none), none.And(one)} {
		if both.IDs != nil || both.Unknown != NoIDStated {
			t.Errorf("%+v", both)
		}
	}
}
