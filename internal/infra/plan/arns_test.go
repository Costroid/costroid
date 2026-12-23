package plan

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/mappings"
)

// aHome is the ARN of a stack up to its account.
const aHome = "arn:aws:cloudformation:eu-central-1:123456789012"

// arnTable is the shipped table.
func arnTable(t *testing.T) map[string]arnForm {
	t.Helper()
	forms, err := arnForms()
	if err != nil {
		t.Fatal(err)
	}
	return forms
}

// TestEachFormOfAnARNIsTheOneItsSourceShows holds every form to the ARN that
// the page beside it writes. A type whose id is its ARN has a page that says so.
func TestEachFormOfAnARNIsTheOneItsSourceShows(t *testing.T) {
	forms := arnTable(t)
	if len(forms) < 30 {
		t.Fatalf("the table has %d types", len(forms))
	}
	for name, form := range forms {
		if !strings.Contains(form.Sources[0].URL, "AWSCloudFormation/latest/TemplateReference/") {
			t.Errorf("%s: the first source does not say what identifies one in a stack", name)
		}
		if form.ARN == arnItself {
			if !regexp.MustCompile(`(?i)\bARN\b`).MatchString(form.Sources[0].Quote) {
				t.Errorf("%s: %q does not say that the id is an ARN", name, form.Sources[0].Quote)
			}
			continue
		}
		var pattern strings.Builder
		last := 0
		for _, at := range arnPart.FindAllStringIndex(form.ARN, -1) {
			pattern.WriteString(regexp.QuoteMeta(form.ARN[last:at[0]]) + `(\$\{[A-Za-z]+\}|[A-Za-z0-9-]+)`)
			last = at[1]
		}
		shown := regexp.MustCompile("^" + pattern.String() + "$")
		if !slices.ContainsFunc(form.Sources[1:], func(source arnSource) bool { return shown.MatchString(source.Quote) }) {
			t.Errorf("%s: no source shows an ARN of the form %s", name, form.ARN)
		}
	}
}

// TestTheARNOfAnID makes ARNs of the ids that stacks know resources by, and
// makes none of an id that is not in the form of its type.
func TestTheARNOfAnID(t *testing.T) {
	forms := arnTable(t)
	for _, c := range []struct{ kind, id, home, want string }{
		{"AWS::RDS::DBInstance", "shop", aHome, "arn:aws:rds:eu-central-1:123456789012:db:shop"},
		{"AWS::RDS::DBInstance", "shop", "arn:aws-cn:cloudformation:cn-north-1:123456789012", "arn:aws-cn:rds:cn-north-1:123456789012:db:shop"},
		{"AWS::RDS::DBInstance", "arn:aws:rds:eu-central-1:123456789012:db:shop", aHome, ""},
		{"AWS::RDS::DBInstance", "shop", "", ""},
		{"AWS::RDS::DBInstance", "", aHome, ""},
		{"AWS::Route53::HostedZone", "Z23ABC4XYZL05B", aHome, "arn:aws:route53:::hostedzone/Z23ABC4XYZL05B"},
		{"AWS::CloudFront::Distribution", "EDFDVBD632BHDS5", aHome, "arn:aws:cloudfront::123456789012:distribution/EDFDVBD632BHDS5"},
		{"AWS::Logs::LogGroup", "/aws/lambda/shop", aHome, "arn:aws:logs:eu-central-1:123456789012:log-group:/aws/lambda/shop"},
		{"AWS::SNS::Topic", "arn:aws:sns:eu-central-1:123456789012:orders", aHome, "arn:aws:sns:eu-central-1:123456789012:orders"},
		{"AWS::SNS::Topic", "arn:aws:sns:eu-central-1:123456789012:orders", "", "arn:aws:sns:eu-central-1:123456789012:orders"},
		{"AWS::SNS::Topic", "orders", aHome, ""},
		{"AWS::SQS::Queue", "https://sqs.eu-central-1.amazonaws.com/123456789012/orders.fifo", aHome, "arn:aws:sqs:eu-central-1:123456789012:orders.fifo"},
		{"AWS::SQS::Queue", "orders", aHome, ""},
		{"AWS::WAFv2::WebACL", "shop|0a1b2c3d-0000-4000-8000-000000000001|REGIONAL", aHome, "arn:aws:wafv2:eu-central-1:123456789012:regional/webacl/shop/0a1b2c3d-0000-4000-8000-000000000001"},
		{"AWS::WAFv2::WebACL", "shop|0a1b2c3d-0000-4000-8000-000000000001|CLOUDFRONT", aHome, ""},
		{"AWS::RDS::DBCluster", "shop", aHome, ""},
		{"AWS::EC2::EIP", "192.0.2.1", aHome, ""},
	} {
		if got := forms[strings.ToLower(c.kind)].of(c.id, c.home); got != c.want {
			t.Errorf("%s %q in %q has the ARN %q, want %q", c.kind, c.id, c.home, got, c.want)
		}
	}
}

// TestTheTableOfARNsIsHeldToItsForm changes the shipped file and reads why it
// is refused.
func TestTheTableOfARNsIsHeldToItsForm(t *testing.T) {
	shipped, err := fs.ReadFile(mappings.Files, CloudFormationARNs)
	if err != nil {
		t.Fatal(err)
	}
	const zone = `arn: "arn:${Partition}:route53:::hostedzone/${Id}"`
	for _, c := range []struct{ old, with, says string }{
		{"schema: costroid.arns/v1", "schema: costroid.arns/v2", "this release reads costroid.arns/v1"},
		{"none:\n", "none:\n  AWS::RDS::DBInstance: \"x\"\n", "has a form and a reason"},
		{"none:\n", "nothing:\n", "nothing"},
		{zone, `arn: "hostedzone/${Id}"`, "needs a partition"},
		{zone, `arn: "arn:${Partition}:route53:::${Zone}/${Id}"`, "nothing gives ${Zone}"},
		{zone, zone + "\n    id: \"(\"", "id: "},
		{zone, zone + "\n    sources: []\n  AWS::X::Y:\n    " + zone, "a form needs a source"},
		{"list_route53.html\n        retrieved: 2026-12-15", "list_route53.html\n        retrieved: soon", "a source needs a page"},
	} {
		if strings.Count(string(shipped), c.old) != 1 {
			t.Fatalf("the file holds %q %d times", c.old, strings.Count(string(shipped), c.old))
		}
		if _, err := readARNs([]byte(strings.Replace(string(shipped), c.old, c.with, 1))); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("with %q the error is %v, want %q", c.with, err, c.says)
		}
	}
}

// TestAResourceOfAStackHasItsARN reads the ARN on each side of a change. What
// replaces a resource gets one of its own, which nothing tells yet.
func TestAResourceOfAStackHasItsARN(t *testing.T) {
	const ofShop = "arn:aws:rds:eu-central-1:123456789012:db:shop"
	database := func(action, replacement string) string {
		change := aChange{
			"Action": action, "LogicalResourceId": "Orders", "ResourceType": "AWS::RDS::DBInstance", "Replacement": replacement,
			"PhysicalResourceId": "shop", "BeforeContext": contextJSON(`{"AllocatedStorage":"100"}`), "AfterContext": contextJSON(`{"AllocatedStorage":"200"}`),
		}
		if action == "Remove" {
			delete(change, "AfterContext")
		}
		return changeSetOf(t, "shop", nil, change)
	}
	arn := func(o Object) any {
		value, err := o.Get("arn")
		if err != nil {
			t.Fatal(err)
		}
		if value.State != Known {
			return ""
		}
		return value.Raw
	}
	for _, c := range []struct{ action, replacement, before, after string }{
		{"Modify", "False", ofShop, ofShop},
		{"Modify", "True", ofShop, ""},
		{"Remove", "", ofShop, ""},
	} {
		r := parsed(t, database(c.action, c.replacement)).Resources[0]
		if before, after := arn(r.Before), arn(r.After); before != c.before || after != c.after {
			t.Errorf("%s %s: the ARN is %q before and %q after, want %q and %q", c.action, c.replacement, before, after, c.before, c.after)
		}
	}
	added := parsed(t, changeSetOf(t, "shop", nil, added("Orders", "AWS::RDS::DBInstance", `{"AllocatedStorage":"100"}`))).Resources[0]
	if got := arn(added.After); got != "" {
		t.Errorf("a database that the stack adds has the ARN %q", got)
	}
}
