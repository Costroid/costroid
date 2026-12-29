package estimate

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// TestAWSsChargesByHand holds the month of each resource to a figure worked
// out by hand, from AWS's pages and the prices of the test bundle. The month
// is December, of 744 hours.
func TestAWSsChargesByHand(t *testing.T) {
	f := newFixture(t)
	results := map[string]*Result{}
	for golden, want := range map[string]map[string]string{
		"aws-other-prices": {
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
		},
		"dedicated-vpc": {
			// The fee of the Region stands on the first of the plan that needs
			// it: 2 x 744 x 0.15 + 744 x 1.5.
			"aws_autoscaling_group.alone": "1339.2",
			// One dedicated m7i.large x 744 x 0.15, and two and three of them.
			"aws_autoscaling_group.configured": "111.6",
			"aws_ec2_fleet.alone":              "223.2",
			"aws_spot_fleet_request.alone":     "334.8",
			// The same for those that ask for shared hardware.
			"aws_instance.shared":              "111.6",
			"aws_spot_instance_request.shared": "111.6",
			"aws_ec2_fleet.shared":             "223.2",
			"aws_spot_fleet_request.shared":    "223.2",
		},
	} {
		dir := filepath.Join("testdata", "plans", golden)
		results[golden] = estimateWith(t, Options{Mappings: f.mappings, Usage: usageOf(t, dir), Bundle: f.bundle, At: estimatetest.At}, readPlan(t, dir))
		for address, month := range want {
			var got decimal.Decimal
			for _, part := range resourceOf(t, results[golden], address).After {
				got = got.Add(part.Cost)
			}
			if got.String() != month {
				t.Errorf("%s: %s costs %s a month, want %s", golden, address, got, month)
			}
		}
	}
	// The index costs again in the Region of the replica, and neither price is
	// there: each of the two says so.
	for address, name := range map[string]string{
		"aws_dynamodb_global_secondary_index.orders_by_day": "replicas",
		"aws_dynamodb_table_replica.orders":                 "index capacity",
		"aws_imagebuilder_image_pipeline.app":               "dedicated region fee",
	} {
		if reason := leftOutOf(resourceOf(t, results["aws-other-prices"], address))[name]; reason == "" {
			t.Errorf("%s does not say that it leaves out %s", address, name)
		}
	}
}

// TestWhatRunsInADedicatedVPCSaysSo names the tenancy of the instances that a
// service starts in a VPC of dedicated tenancy, and of none elsewhere.
func TestWhatRunsInADedicatedVPCSaysSo(t *testing.T) {
	const golden = "dedicated-vpc"
	f, dir := newFixture(t), filepath.Join("testdata", "plans", golden)
	result := estimateWith(t, Options{Mappings: f.mappings, Usage: usageOf(t, dir), Bundle: f.bundle, At: estimatetest.At}, readPlan(t, dir))
	for address, named := range map[string]bool{
		"aws_batch_compute_environment.alone":     true,
		"aws_eks_cluster.alone":                   true,
		"aws_eks_node_group.alone":                true,
		"aws_eks_node_group.main":                 false,
		"aws_elastic_beanstalk_environment.alone": true,
		"aws_emr_cluster.alone":                   true,
		"aws_emr_cluster.fleets":                  true,
		"aws_emr_instance_fleet.alone":            true,
		"aws_emr_instance_group.alone":            true,
		"aws_lambda_capacity_provider.alone":      true,
	} {
		if reason := leftOutOf(resourceOf(t, result, address))["dedicated tenancy"]; (reason != "") != named {
			t.Errorf("%s names its tenancy: %q, want %v", address, reason, named)
		}
	}
	for _, part := range resourceOf(t, result, "aws_autoscaling_group.main").After {
		if part.Component == "dedicated region fee" {
			t.Error("a group in a VPC of the usual kind pays the fee of Dedicated Instances")
		}
	}
}

// TestATemplateOfSharedHardwareGetsNoneInADedicatedVPC prices an instance whose
// launch template states the tenancy, in a VPC of the usual kind and in one of
// dedicated tenancy: 744 hours of an m7i.large at 0.1 and at 0.15.
func TestATemplateOfSharedHardwareGetsNoneInADedicatedVPC(t *testing.T) {
	f := newFixture(t)
	for tenancy, want := range map[string]string{"default": "74.4", "dedicated": "111.6"} {
		result := estimateOf(t, f, planText(
			planning{"aws_vpc.main", "create", "", `{"instance_tenancy": "` + tenancy + `"}`, `{"id": true}`, `{"instance_tenancy": {}}`},
			planning{"aws_subnet.main", "create", "", `{"availability_zone": "eu-central-1a"}`, `{"id": true, "vpc_id": true}`, `{"vpc_id": {"references": ["aws_vpc.main.id", "aws_vpc.main"]}}`},
			planning{"aws_launch_template.main", "create", "", `{"instance_type": "m7i.large", "placement": [{"tenancy": "default"}]}`, `{"id": true, "latest_version": true}`, `{"instance_type": {}}`},
			planning{"aws_instance.main", "create", "", `{"launch_template": [{"version": "$Latest"}]}`, `{"id": true, "subnet_id": true, "tenancy": true, "launch_template": [{"id": true}]}`,
				`{"subnet_id": {"references": ["aws_subnet.main.id", "aws_subnet.main"]}, "launch_template": [{"id": {"references": ["aws_launch_template.main.id", "aws_launch_template.main"]}, "version": {}}]}`},
		), &usage.File{})
		found := false
		for _, part := range resourceOf(t, result, "aws_instance.main").After {
			if part.Component == "compute" {
				if found = true; part.Cost.String() != want {
					t.Errorf("in a VPC of tenancy %s the instance costs %s a month, want %s", tenancy, part.Cost, want)
				}
			}
		}
		if !found {
			t.Errorf("in a VPC of tenancy %s the instance has no price: %v", tenancy, leftOutOf(resourceOf(t, result, "aws_instance.main")))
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

// TestAVPCThatThePlanDoesNotTellIsNamed prices what runs in a subnet that names
// its VPC through a local value, as a module does, which a plan does not follow.
// The price stays that of shared hardware, and a note says what that leaves open
// where the plan holds a VPC of dedicated tenancy.
func TestAVPCThatThePlanDoesNotTellIsNamed(t *testing.T) {
	f := newFixture(t)
	const (
		subnet   = `{"references": ["aws_subnet.main.id", "aws_subnet.main"]}`
		template = `"launch_template": [{"id": {"references": ["aws_launch_template.main.id", "aws_launch_template.main"]}, "version": {}}]`
		spec     = `{"ami": "ami-0123456789abcdef0", "instance_type": "m7i.large"}`
	)
	for _, tc := range []struct {
		tenancy, vpc string
		named        bool
	}{
		{"dedicated", `{"references": ["local.vpc_id"]}`, true},
		{"default", `{"references": ["local.vpc_id"]}`, false},
		{"dedicated", `{"references": ["aws_vpc.main.id", "aws_vpc.main"]}`, false}, // Priced as dedicated.
	} {
		result := estimateOf(t, f, planText(
			planning{"aws_vpc.main", "create", "", `{"instance_tenancy": "` + tc.tenancy + `"}`, `{"id": true}`, `{"instance_tenancy": {}}`},
			planning{"aws_subnet.main", "create", "", `{"availability_zone": "eu-central-1a"}`, `{"id": true, "vpc_id": true}`, `{"vpc_id": ` + tc.vpc + `}`},
			planning{"aws_launch_template.main", "create", "", `{"instance_type": "m7i.large"}`, `{"id": true, "latest_version": true}`, `{"instance_type": {}}`},
			planning{"aws_instance.main", "create", "", `{"instance_type": "m7i.large"}`, `{"id": true, "subnet_id": true, "tenancy": true}`, `{"subnet_id": ` + subnet + `}`},
			planning{"aws_spot_instance_request.main", "create", "", `{"instance_type": "m7i.large"}`, `{"id": true, "subnet_id": true, "tenancy": true}`, `{"subnet_id": ` + subnet + `}`},
			planning{"aws_autoscaling_group.main", "create", "", `{"min_size": 1, "max_size": 1, "launch_template": [{"version": "$Latest"}]}`,
				`{"id": true, "vpc_zone_identifier": true, "launch_template": [{"id": true}]}`, `{"vpc_zone_identifier": ` + subnet + `, ` + template + `}`},
			planning{"aws_ec2_fleet.main", "create", "", `{"launch_template_config": [{"launch_template_specification": [{"version": "1"}], "override": [{}]}], "target_capacity_specification": [{"default_target_capacity_type": "on-demand", "total_target_capacity": 1}]}`,
				`{"id": true, "launch_template_config": [{"launch_template_specification": [{"launch_template_id": true}], "override": [{"subnet_id": true}]}]}`,
				`{"launch_template_config": [{"launch_template_specification": [{"launch_template_id": {"references": ["aws_launch_template.main.id", "aws_launch_template.main"]}}], "override": [{"subnet_id": ` + subnet + `}]}]}`},
			planning{"aws_spot_fleet_request.main", "create", "", `{"target_capacity": 1, "launch_specification": [` + spec + `]}`, `{"id": true, "launch_specification": [{"subnet_id": true}]}`,
				`{"launch_specification": [{"subnet_id": ` + subnet + `}]}`},
		), &usage.File{})
		for _, address := range []string{"aws_instance.main", "aws_spot_instance_request.main", "aws_autoscaling_group.main", "aws_ec2_fleet.main", "aws_spot_fleet_request.main"} {
			if reason := leftOutOf(resourceOf(t, result, address))["tenancy of the vpc"]; (reason != "") != tc.named {
				t.Errorf("a VPC of tenancy %s, named by %s: %s says %q, want a note: %v", tc.tenancy, tc.vpc, address, reason, tc.named)
			}
		}
	}
}

// TestASpotFleetOfSeveralTenanciesSaysSo prices fleets on shared hardware whose
// specifications differ, also where one of them states no tenancy.
func TestASpotFleetOfSeveralTenanciesSaysSo(t *testing.T) {
	f := newFixture(t)
	for tenancies, named := range map[string]bool{
		`"dedicated" "default"`: true, `"dedicated" null`: true, `null "dedicated"`: true,
		`"default" null`: false, `null null`: false, `"dedicated" "dedicated"`: false,
	} {
		one, other, _ := strings.Cut(tenancies, " ")
		spec := func(tenancy string) string {
			return `{"ami": "ami-0123456789abcdef0", "instance_type": "m7i.large", "placement_tenancy": ` + tenancy + `}`
		}
		result := estimateOf(t, f, planText(planning{"aws_spot_fleet_request.main", "create", "", `{"target_capacity": 1, "launch_specification": [` + spec(one) + `, ` + spec(other) + `]}`, "", ""}), &usage.File{})
		if reason := leftOutOf(resourceOf(t, result, "aws_spot_fleet_request.main"))["tenancies of the fleet"]; (reason != "") != named {
			t.Errorf("%s: the fleet says %q, want a note: %v", tenancies, reason, named)
		}
	}
}
