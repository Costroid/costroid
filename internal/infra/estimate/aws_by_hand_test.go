package estimate

import (
	"path/filepath"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// TestAWSsChargesByHand holds the month of each resource to a figure worked
// out by hand, from AWS's pages and the prices of the test bundle. The month
// is December, of 744 hours.
func TestAWSsChargesByHand(t *testing.T) {
	const golden = "aws-other-prices"
	f, dir := newFixture(t), filepath.Join("testdata", "plans", golden)
	result := estimateWith(t, Options{Mappings: f.mappings, Usage: usageOf(t, dir), Bundle: f.bundle, At: estimatetest.At}, readPlan(t, dir))
	for address, month := range map[string]string{
		// Shield Advanced includes the web ACL, its rule and its requests, and
		// the policy of Firewall Manager.
		"aws_wafv2_web_acl.shop": "0",
		"aws_fms_policy.web":     "0",
		// One web ACL and one rule, and a million requests: 4.1 + 0.9 + 0.51.
		"aws_wafv2_web_acl.blog": "5.51",
		// A dedicated m7i.large x 744 x 0.15, and two and three of them.
		"aws_instance.alone":              "111.6",
		"aws_spot_instance_request.alone": "111.6",
		"aws_spot_fleet_request.alone":    "223.2",
		"aws_spot_fleet_request.stated":   "334.8",
		// The first in the plan holds the fee of the Region: 223.2 + 744 x 1.5.
		"aws_ec2_fleet.dedicated": "1339.2",
		// 10 hours of a dedicated m7i.large x 0.15 + 20 GB x 0.04.
		"aws_imagebuilder_image_pipeline.app": "2.3",
		// An m7i.large of the Local Zone x 744 x 0.13.
		"aws_instance.istanbul":              "96.72",
		"aws_spot_instance_request.istanbul": "96.72",
		// 744 x 0.08 + 100 GB written x 0.09 + 100 GB read x 0.11.
		"aws_rds_cluster_activity_stream.ledger": "79.52",
		// 744 x 0.13, and 744 x 0.7 for each endpoint.
		"aws_vpc_encryption_control.main": "96.72",
		"aws_vpc_route_server_endpoint.a": "520.8",
		"aws_vpc_route_server_endpoint.b": "520.8",
		// One policy record.
		"aws_route53_traffic_policy_instance.site": "40",
		// One fee for both associations: 744 x 0.6.
		"aws_route53profiles_association.alone": "446.4",
		"aws_route53profiles_association.main":  "0",
	} {
		var got decimal.Decimal
		for _, part := range resourceOf(t, result, address).After {
			got = got.Add(part.Cost)
		}
		if got.String() != month {
			t.Errorf("%s costs %s a month, want %s", address, got, month)
		}
	}
	// The index costs again in the Region of the replica, and neither price is
	// there: each of the two says so.
	for address, name := range map[string]string{
		"aws_dynamodb_global_secondary_index.orders_by_day": "replicas",
		"aws_dynamodb_table_replica.orders":                 "index capacity",
		"aws_imagebuilder_image_pipeline.app":               "dedicated region fee",
	} {
		if reason := leftOutOf(resourceOf(t, result, address))[name]; reason == "" {
			t.Errorf("%s does not say that it leaves out %s", address, name)
		}
	}
}

// TestAWSsChargesFollowTheirSettings changes the setting that decides each
// charge, and counts what is then charged.
func TestAWSsChargesFollowTheirSettings(t *testing.T) {
	const golden = "aws-other-prices"
	checkChanged(t, map[string]changed{
		"a web ACL that the usage file says is protected": {
			golden: golden,
			usage:  "aws_wafv2_web_acl.blog:\n    shield_protected: \"yes\"\n    requests: 1000000",
			want:   map[string]string{"aws_wafv2_web_acl.blog": "web acl -, rules -, requests -"},
		},
		"a web ACL that the usage file says is not": {
			golden: golden,
			usage:  "aws_wafv2_web_acl.shop:\n    shield_protected: \"no\"\n    requests: 1000000",
			want:   map[string]string{"aws_wafv2_web_acl.shop": "web acl 1, rules 1, requests 1000000"},
		},
		"a policy of an organization without Shield Advanced": {
			golden: golden,
			usage:  "aws_fms_policy.web:\n    shield_advanced: \"no\"",
			want:   map[string]string{"aws_fms_policy.web": "policy fee 1"},
		},
		"instances of a shared VPC": {
			golden: golden,
			set:    map[string]string{"aws_vpc.alone|instance_tenancy": `"default"`},
			want: map[string]string{
				"aws_instance.alone":           "compute 744, dedicated region fee -",
				"aws_spot_fleet_request.alone": "spot compute 1488, dedicated region fee -",
			},
		},
		"a fleet of several tenancies": {
			golden: golden,
			set: map[string]string{"aws_spot_fleet_request.stated|launch_specification": `[
				{"ami": "ami-0123456789abcdef0", "instance_type": "m7i.large", "placement_tenancy": "dedicated"},
				{"ami": "ami-0123456789abcdef1", "instance_type": "m7i.large", "placement_tenancy": null}]`},
			want: map[string]string{"aws_spot_fleet_request.stated": "spot compute 2232, dedicated region fee -"},
		},
		"a template of the usual tenancy": {
			golden: golden,
			set:    map[string]string{"aws_launch_template.dedicated|placement.0.tenancy": `"default"`},
			want: map[string]string{
				"aws_ec2_fleet.dedicated": "compute 1488, dedicated region fee -",
				// The next in the plan holds the fee.
				"aws_instance.alone": "compute 744, dedicated region fee 744",
			},
		},
	})
}

// TestShieldCoversAWebACLWhoseEveryResourceItProtects prices a web ACL of a
// distribution and of an Amplify app, its rule and its rule group, with a
// protection of the one, of the other and of both.
func TestShieldCoversAWebACLWhoseEveryResourceItProtects(t *testing.T) {
	f := newFixture(t)
	arnOf := func(address string) string { return `{"references": ["` + address + `.arn", "` + address + `"]}` }
	const acl, site, app = "aws_wafv2_web_acl.main", "aws_cloudfront_distribution.site", "aws_amplify_app.app"
	protection := func(name, of string) planning {
		return planning{"aws_shield_protection." + name, "create", "", `{"name": "main"}`, `{"resource_arn": true}`, `{"resource_arn": ` + arnOf(of) + `}`}
	}
	for name, c := range map[string]struct {
		protections []planning
		included    bool
	}{
		"the distribution alone": {[]planning{protection("site", site)}, false},
		"the app alone":          {[]planning{protection("app", app)}, false},
		"both":                   {[]planning{protection("site", site), protection("app", app)}, true},
	} {
		result := estimateOf(t, f, planText(append(c.protections,
			planning{acl, "create", "", `{"name": "main", "scope": "CLOUDFRONT"}`, `{"arn": true}`, `{"name": {}}`},
			planning{"aws_wafv2_web_acl_rule.main", "create", "", `{"name": "main", "priority": 1}`, `{"web_acl_arn": true}`, `{"web_acl_arn": ` + arnOf(acl) + `}`},
			planning{"aws_wafv2_web_acl_rule_group_association.main", "create", "", `{"rule_name": "main", "priority": 2}`, `{"web_acl_arn": true}`, `{"web_acl_arn": ` + arnOf(acl) + `}`},
			planning{site, "create", "", `{"enabled": true}`, `{"arn": true, "web_acl_id": true}`, `{"web_acl_id": ` + arnOf(acl) + `}`},
			planning{app, "create", "", `{"name": "main"}`, `{"arn": true}`, `{"name": {}}`},
			planning{"aws_wafv2_web_acl_association.main", "create", "", `{}`, `{"web_acl_arn": true, "resource_arn": true}`,
				`{"web_acl_arn": ` + arnOf(acl) + `, "resource_arn": ` + arnOf(app) + `}`},
		)...), &usage.File{})
		for _, address := range []string{acl, "aws_wafv2_web_acl_rule.main", "aws_wafv2_web_acl_rule_group_association.main"} {
			if reason := leftOutOf(resourceOf(t, result, address))["included in shield advanced"]; (reason != "") != c.included {
				t.Errorf("a protection of %s: %s is included: %v, want %v", name, address, reason != "", c.included)
			}
		}
	}
}
