package estimate

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// avoidable are the charges of a plan that the rules end, a line each.
func avoidable(t *testing.T, o Options) []string {
	t.Helper()
	result, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, charge := range result.Avoidable(o) {
		line := fmt.Sprintf("%s %s: %s %s a %s, %s", charge.Address, charge.Rule, charge.Currency, charge.UnitPrice, charge.Unit, charge.Add)
		for _, setting := range charge.Settings {
			line += fmt.Sprintf(" %s=%s", setting.Path, setting.To)
		}
		if charge.Runs {
			line += ", already runs"
		}
		lines = append(lines, line)
	}
	return lines
}

const (
	toS3 = "USD 0.04 a GB, aws_vpc_endpoint service_name=com.amazonaws.eu-central-1.s3 vpc_endpoint_type=Gateway"
	toDB = "USD 0.04 a GB, aws_vpc_endpoint service_name=com.amazonaws.eu-central-1.dynamodb vpc_endpoint_type=Gateway"
)

// avoided are the golden plans with a charge that a rule ends.
var avoided = map[string][]string{
	"nat-gateways": {
		"aws_nat_gateway.main[0] nat_gateway_data_to_dynamodb: " + toDB,
		"aws_nat_gateway.main[0] nat_gateway_data_to_s3: " + toS3,
		"aws_nat_gateway.main[1] nat_gateway_data_to_dynamodb: " + toDB,
		"aws_nat_gateway.main[1] nat_gateway_data_to_s3: " + toS3,
	},
	"nat-gateways-running": {"aws_nat_gateway.main nat_gateway_data_to_s3: " + toS3 + ", already runs"},
	"cfn-shop": {
		"shop/Nat nat_gateway_data_to_dynamodb: USD 0.04 a GB, AWS::EC2::VPCEndpoint Properties.ServiceName=com.amazonaws.eu-central-1.dynamodb Properties.VpcEndpointType=Gateway",
		"shop/Nat nat_gateway_data_to_s3: USD 0.04 a GB, AWS::EC2::VPCEndpoint Properties.ServiceName=com.amazonaws.eu-central-1.s3 Properties.VpcEndpointType=Gateway",
	},
}

func TestTheGoldenPlansNameTheChargesOfTheRules(t *testing.T) {
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		if lines, want := avoidable(t, optionsOf(t, f, readDocument(t, dir), estimatetest.At)), avoided[filepath.Base(dir)]; !slices.Equal(lines, want) {
			t.Errorf("charges\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
		}
	})
}

func TestEveryAvoidableRuleHasAGoldenPlan(t *testing.T) {
	rules, err := mapping.ReadAvoidable(mappings.Files)
	if err != nil || len(rules) == 0 {
		t.Fatalf("%d rules: %v", len(rules), err)
	}
	for _, rule := range rules {
		if !slices.ContainsFunc(avoided["nat-gateways"], func(line string) bool { return strings.Contains(line, " "+rule.Name+": ") }) {
			t.Errorf("no golden plan has a charge of %s", rule.Name)
		}
	}
}

// changeAt is the change of one resource of a plan.
func changeAt(t *testing.T, doc document, address string) map[string]any {
	t.Helper()
	for _, resource := range doc.changes() {
		if resource["address"] == address {
			return resource["change"].(map[string]any)
		}
	}
	t.Fatalf("the plan has no %s", address)
	return nil
}

// TestAChargeIsNamedOnlyWhereThePlanShowsThatNothingEndsIt changes one thing of
// the plan whose gateway runs and whose network has an endpoint for DynamoDB,
// and counts the rules that then have something to say.
func TestAChargeIsNamedOnlyWhereThePlanShowsThatNothingEndsIt(t *testing.T) {
	f := newFixture(t)
	const gateway, endpoint, network, subnet = "aws_nat_gateway.main", "aws_vpc_endpoint.dynamodb", "aws_vpc.main", "aws_subnet.public"
	s3, database := avoided["nat-gateways-running"][0], "aws_nat_gateway.main nat_gateway_data_to_dynamodb: "+toDB+", already runs"
	for name, c := range map[string]struct {
		change func(t *testing.T, doc document)
		want   []string
	}{
		"nothing": {func(*testing.T, document) {}, []string{s3}},
		"an endpoint for S3": {func(t *testing.T, doc document) {
			afterOf(t, doc, endpoint)["service_name"] = "com.amazonaws.eu-central-1.s3"
		}, []string{database}},
		"an interface endpoint for S3": {func(t *testing.T, doc document) {
			afterOf(t, doc, endpoint)["service_name"], afterOf(t, doc, endpoint)["vpc_endpoint_type"] = "com.amazonaws.eu-central-1.s3", "Interface"
		}, []string{database}},
		"an endpoint for S3 Express": {func(t *testing.T, doc document) {
			afterOf(t, doc, endpoint)["service_name"] = "com.amazonaws.eu-central-1.s3express"
		}, []string{database, s3}},
		"an endpoint whose service is not known": {func(t *testing.T, doc document) { markAt(t, doc, endpoint, "service_name", "after_unknown") }, nil},
		"an endpoint the change deletes": {func(t *testing.T, doc document) {
			change := changeAt(t, doc, endpoint)
			change["actions"], change["after"], change["after_unknown"] = []any{"delete"}, nil, map[string]any{}
		}, []string{database, s3}},
		"an endpoint the change forgets": {func(t *testing.T, doc document) {
			change := changeAt(t, doc, endpoint)
			change["actions"], change["after"], change["after_unknown"] = []any{"forget"}, nil, map[string]any{}
		}, []string{s3}},
		"an endpoint of another provider": {func(t *testing.T, doc document) {
			for _, resource := range doc.changes() {
				if resource["address"] == endpoint {
					resource["type"], resource["provider_name"] = "awscc_ec2_vpc_endpoint", "registry.terraform.io/hashicorp/awscc"
				}
			}
		}, []string{s3}},
		"a private gateway": {func(t *testing.T, doc document) { afterOf(t, doc, gateway)["connectivity_type"] = "private" }, nil},
		"a gateway of a kind not known": {func(t *testing.T, doc document) {
			markAt(t, doc, gateway, "connectivity_type", "after_unknown")
		}, nil},
		"a gateway that stays as it is": {func(t *testing.T, doc document) { changeAt(t, doc, gateway)["actions"] = []any{"no-op"} }, nil},
		"a gateway replaced": {func(t *testing.T, doc document) {
			changeAt(t, doc, gateway)["actions"] = []any{"delete", "create"}
		}, []string{strings.TrimSuffix(s3, ", already runs")}},
		"a subnet outside the plan": {func(t *testing.T, doc document) {
			afterOf(t, doc, gateway)["subnet_id"] = "subnet-00000000000000009"
			configure(t, doc, gateway, "subnet_id", "subnet-00000000000000009")
		}, nil},
		"a network outside the plan": {func(t *testing.T, doc document) {
			afterOf(t, doc, subnet)["vpc_id"] = "vpc-00000000000000009"
			configure(t, doc, subnet, "vpc_id", "vpc-00000000000000009")
		}, nil},
		"a network the change deletes": {func(t *testing.T, doc document) {
			change := changeAt(t, doc, network)
			change["actions"], change["after"], change["after_unknown"] = []any{"delete"}, nil, map[string]any{}
		}, nil},
		"a gateway in a Local Zone": {func(t *testing.T, doc document) {
			afterOf(t, doc, subnet)["availability_zone"] = "eu-central-1-ist-1a"
			configure(t, doc, subnet, "availability_zone", "eu-central-1-ist-1a")
		}, nil},
		"a plan that is not the whole change": {func(_ *testing.T, doc document) { doc["complete"] = false }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			doc := readDocument(t, filepath.Join("testdata", "plans", "nat-gateways-running"))
			c.change(t, doc)
			if lines := avoidable(t, optionsOf(t, f, doc, estimatetest.At)); !slices.Equal(lines, c.want) {
				t.Errorf("charges\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

// TestAChargeHasOnePriceWhateverTheUsageFileStates: with the quantity in the
// usage file the part is priced, and the price of a GB is the same.
func TestAChargeHasOnePriceWhateverTheUsageFileStates(t *testing.T) {
	o := optionsOf(t, newFixture(t), readDocument(t, filepath.Join("testdata", "plans", "nat-gateways-running")), estimatetest.At)
	var err error
	if o.Usage, err = usage.Parse([]byte("version: 1\nresources:\n  aws_nat_gateway.main:\n    data_processed_gb: 5000\n")); err != nil {
		t.Fatal(err)
	}
	if lines := avoidable(t, o); !slices.Equal(lines, avoided["nat-gateways-running"]) {
		t.Errorf("charges %q", lines)
	}
}

// TestAPulumiPreviewNamesTheEndpointInItsOwnWords reads a gateway of each of
// Pulumi's two providers of AWS.
func TestAPulumiPreviewNamesTheEndpointInItsOwnWords(t *testing.T) {
	f := newFixture(t)
	for name, want := range map[string]string{
		"aws":        "aws:ec2:NatGateway::out nat_gateway_data_to_s3: USD 0.04 a GB, aws:ec2:VpcEndpoint serviceName=com.amazonaws.eu-central-1.s3 vpcEndpointType=Gateway",
		"aws-native": "aws-native:ec2:NatGateway::out nat_gateway_data_to_s3: USD 0.04 a GB, aws-native:ec2:VpcEndpoint serviceName=com.amazonaws.eu-central-1.s3 vpcEndpointType=Gateway",
	} {
		data, err := os.ReadFile(filepath.Join("testdata", "previews", "nat-gateway-"+name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		p, err := plan.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		lines := avoidable(t, Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
		if !slices.Equal(lines, []string{want}) {
			t.Errorf("%s: charges %q, want %q", name, lines, want)
		}
	}
}
