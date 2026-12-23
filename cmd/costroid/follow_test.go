package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// stateWith is a state that holds these resources of the AWS provider, each an
// address and its values.
func stateWith(t *testing.T, resources ...[2]string) string {
	t.Helper()
	var held []string
	for _, one := range resources {
		kind, _, _ := strings.Cut(one[0], ".")
		held = append(held, fmt.Sprintf(`{"address":%s,"mode":"managed","type":%q,"provider_name":"registry.terraform.io/hashicorp/aws","values":%s}`, jsonOf(t, one[0]), kind, one[1]))
	}
	return `{"format_version":"1.0","values":{"root_module":{"resources":[` + strings.Join(held, ",") + `]}}}`
}

// listOf is what infra savings lists to follow of these states.
func listOf(t *testing.T, savings func(...string) []string, states ...string) (list toFollow, printed string) {
	t.Helper()
	code, printed, stderr := execute(t, savings(append([]string{"--json"}, states...)...)...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if err := validObject(objectSchema(t, "savings"), printed); err != nil {
		t.Errorf("the schema rejects what the command prints: %v\n%s", err, printed)
	}
	var object struct {
		List json.RawMessage `json:"to_follow"`
	}
	if err := json.Unmarshal([]byte(printed), &object); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(object.List, &list); err != nil {
		t.Fatal(err)
	}
	return list, string(object.List)
}

// lines are the entries as "ids or the reason: amount: address*instances rule, …".
func (l toFollow) lines() []string {
	var out []string
	for _, entry := range l.Entries {
		on, less := strings.Join(entry.BillIDs, " "), "no amount"
		if entry.NoBillID != nil {
			on += *entry.NoBillID
		}
		if entry.Decrease != nil {
			less = *entry.Decrease
		}
		var changes []string
		for _, change := range entry.Changes {
			changes = append(changes, fmt.Sprintf("%s*%d %s", change.Address, change.Instances, change.Rule))
		}
		out = append(out, on+": "+less+": "+strings.Join(changes, ", "))
	}
	return out
}

func TestAListToFollowNamesEachChangeByItsIDsOnTheBill(t *testing.T) {
	savings := inStates(t)
	list, printed := listOf(t, savings, "shop.json", "network.json")
	want := []string{
		"arn:aws:rds:eu-central-1:123456789012:db:orders: 148.8: aws_db_instance.orders*1 rds_postgres_extended_support",
		"vol-a vol-b: 32.234375: aws_ebs_volume.data*2 ebs_gp2_to_gp3",
		"i-1: 3.72: aws_instance.web*1 ec2_previous_generation",
		"arn:aws:ec2:eu-central-1:123456789012:natgateway/nat-1: no amount: aws_nat_gateway.main*1 nat_gateway_data_to_s3",
	}
	if got := list.lines(); !slices.Equal(got, want) || list.AsOf != "2026-12-15T12:00:00Z" {
		t.Errorf("as of %s the list is\n%s\nwant\n%s", list.AsOf, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// A state's name can be a path on the machine, and the list leaves it.
	for _, kept := range []string{"shop.json", "network.json", stateSecret} {
		if strings.Contains(printed, kept) {
			t.Errorf("the list holds %s: %s", kept, printed)
		}
	}
}

// A bill shows one fall for all that it charges under one id.
func TestChangesUnderOneIDAreOneEntry(t *testing.T) {
	savings := inStates(t)
	instance := func(name, class string) [2]string {
		return [2]string{"aws_rds_cluster_instance." + name, `{"id":"` + name + `","cluster_identifier":"orders","arn":"arn:aws:rds:eu-central-1:1:db:` + name + `","engine":"aurora-postgresql","engine_version":"13.9","instance_class":"` + class + `","region":"eu-central-1"}`}
	}
	cluster := [2]string{"aws_rds_cluster.orders", `{"id":"orders","cluster_identifier":"orders","cluster_resource_id":"cluster-A","arn":"arn:aws:rds:eu-central-1:1:cluster:orders","engine":"aurora-postgresql","engine_version":"13.9","engine_mode":"provisioned","region":"eu-central-1"}`}
	writeFile(t, "aurora.json", stateWith(t, instance("a", "db.r5.large"), instance("b", "db.r5.large"), instance("c", "db.r6g.large"), cluster))
	list, _ := listOf(t, savings, "aurora.json")
	got := list.lines()
	if len(got) != 1 || !strings.HasPrefix(got[0], "arn:aws:rds:eu-central-1:1:db:a arn:aws:rds:eu-central-1:1:db:b arn:aws:rds:eu-central-1:1:db:c: ") {
		t.Fatalf("one cluster and its instances are\n%s", strings.Join(got, "\n"))
	}
	for _, change := range []string{"aws_rds_cluster.orders*1 aurora_postgres_extended_support", "aws_rds_cluster_instance.a*1 aurora_to_graviton", "aws_rds_cluster_instance.b*1 aurora_to_graviton"} {
		if strings.Count(got[0], change) != 1 {
			t.Errorf("%s does not hold %s", got[0], change)
		}
	}
	// The amount is the one the object states for them together.
	_, printed, _ := execute(t, savings("--json", "aurora.json")...)
	var object savingsRead
	if err := json.Unmarshal([]byte(printed), &object); err != nil || *list.Entries[0].Decrease != object.Less {
		t.Errorf("the entry takes USD %s off, and the state USD %s, %v", *list.Entries[0].Decrease, object.Less, err)
	}

	// Volumes of one block that take other settings are entries of their own.
	volume := func(key, size string) [2]string {
		return [2]string{`aws_ebs_volume.data["` + key + `"]`, `{"id":"vol-` + key + `","availability_zone":"eu-central-1a","type":"gp2","size":` + size + `}`}
	}
	writeFile(t, "volumes.json", stateWith(t, volume("a", "1200"), volume("b", "1200"), volume("c", "2000")))
	list, _ = listOf(t, savings, "volumes.json")
	if got := list.lines(); len(got) != 2 || !strings.HasPrefix(got[0], "vol-a vol-b: ") || !strings.Contains(got[0], "aws_ebs_volume.data*2") || !strings.HasPrefix(got[1], "vol-c: ") || !strings.Contains(got[1], `aws_ebs_volume.data["c"]*1`) {
		t.Errorf("three volumes of one block are\n%s", strings.Join(got, "\n"))
	}
}

func TestAnEntryWithNoIDSaysWhy(t *testing.T) {
	savings := inStates(t)
	writeFile(t, "cache.json", stateWith(t, [2]string{"aws_elasticache_replication_group.a", `{"id":"a","replication_group_id":"a","arn":"arn:aws:elasticache:eu-central-1:1:replicationgroup:a","engine":"redis","engine_version":"5.0.6","node_type":"cache.m5.large","num_cache_clusters":2,"num_node_groups":1,"replicas_per_node_group":1,"region":"eu-central-1"}`}))
	list, printed := listOf(t, savings, "cache.json")
	if got := list.lines(); len(got) != 1 || !strings.HasPrefix(got[0], "not_in_state: ") || !strings.Contains(printed, `"bill_ids":[]`) {
		t.Errorf("a cache whose nodes the state leaves out is %q", got)
	}
	writeFile(t, "none.json", stateWith(t, [2]string{"aws_vpc.a", `{"id":"vpc-9","region":"eu-central-1"}`}))
	if _, printed := listOf(t, savings, "none.json"); !strings.Contains(printed, `"entries":[]`) {
		t.Errorf("with nothing to follow the list is %s", printed)
	}
}
