package plan

import "testing"

// TestAClusterIsReadByTheNameWrittenOut: a plan that makes a cluster and an
// instance of it holds the cluster's name on both, whether or not the
// configuration refers from one to the other.
func TestAClusterIsReadByTheNameWrittenOut(t *testing.T) {
	const later = `{"id": true}`
	cluster := func(name, region string) string {
		return `{"cluster_identifier": "` + name + `", "region": "` + region + `", "storage_type": "aurora-iopt1"}`
	}
	for name, tc := range map[string]struct {
		// of is the expression of the instance's cluster_identifier, and
		// named its value.
		of, named string
		provider  string
		other     [3]string
		want      bool
	}{
		"a constant":                         {of: `{"constant_value": "orders"}`, named: "orders", want: true},
		"a local value":                      {of: `{"references": ["local.cluster"]}`, named: "orders", want: true},
		"a cluster of another name":          {of: `{"constant_value": "billing"}`, named: "billing"},
		"the same name in another Region":    {of: `{"constant_value": "orders"}`, named: "orders", other: [3]string{"aws_rds_cluster.b", cluster("orders", "us-east-1"), later}, want: true},
		"two of the name":                    {of: `{"constant_value": "orders"}`, named: "orders", other: [3]string{"aws_rds_cluster.b", cluster("orders", "eu-central-1"), later}},
		"a cluster of DocumentDB beside it":  {of: `{"constant_value": "orders"}`, named: "orders", other: [3]string{"aws_docdb_cluster.b", cluster("orders", "eu-central-1"), later}, want: true},
		"another configuration of its cloud": {of: `{"constant_value": "orders"}`, named: "orders", provider: "aws.other"},
	} {
		if tc.provider == "" {
			tc.provider = "aws"
		}
		resources := [][3]string{
			{"aws_rds_cluster.a", cluster("orders", "eu-central-1"), later},
			{"aws_rds_cluster_instance.i", `{"cluster_identifier": "` + tc.named + `", "region": "eu-central-1"}`, later},
		}
		if tc.other[0] != "" {
			resources = append(resources, tc.other)
		}
		p := planOf(t, "", `{"resources": [
{"address": "aws_rds_cluster.a", "provider_config_key": "aws", "expressions": {}},
{"address": "aws_rds_cluster.b", "provider_config_key": "aws", "expressions": {}},
{"address": "aws_docdb_cluster.b", "provider_config_key": "aws", "expressions": {}},
{"address": "aws_rds_cluster_instance.i", "provider_config_key": "`+tc.provider+`", "expressions": {"cluster_identifier": `+tc.of+`}}]}`, resources...)
		got := p.ReferencedAddress(resourceAt(t, p, "aws_rds_cluster_instance.i"), "cluster_identifier", "aws_rds_cluster")
		if (got == "aws_rds_cluster.a") != tc.want || !tc.want && got != "" {
			t.Errorf("%s: read as %q", name, got)
		}
		count, known := p.Referring(resourceAt(t, p, "aws_rds_cluster.a"), "aws_rds_cluster_instance", "cluster_identifier")
		if known && (count == 1) != tc.want {
			t.Errorf("%s: the cluster has %d instances", name, count)
		}
	}
}
