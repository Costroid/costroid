package plan

import (
	"strings"
	"testing"
)

// TestWhatThePlanReadTellsARegionItsProviderDoesNotState gives a provider block
// that reads its region from a local value, or states none, beside what the plan
// read and made through it.
func TestWhatThePlanReadTellsARegionItsProviderDoesNotState(t *testing.T) {
	const (
		local  = `"expressions":{"region":{"references":["local.region"]}}`
		silent = `"module_address":""`
	)
	region := func(name string) string {
		return `{"address":"data.aws_region.a","mode":"data","type":"aws_region","values":` + name + `}`
	}
	for name, c := range map[string]struct{ block, set, read, after, want string }{
		"a region read":                        {local, `{}`, region(`{"name":"eu-west-1"}`), `{}`, "eu-west-1"},
		"a region read by the newest provider": {local, `{}`, region(`{"region":"eu-west-1","name":"eu-west-1"}`), `{}`, "eu-west-1"},
		"a region the environment gives":       {silent, `{}`, region(`{"name":"eu-west-1"}`), `{}`, "eu-west-1"},
		"another region asked for by name":     {local, `{"name":{"constant_value":"us-east-1"}}`, region(`{"name":"us-east-1"}`), `{}`, ""},
		"a zone":                               {local, `{}`, ``, `{"availability_zone":"eu-west-1a"}`, "eu-west-1"},
		"a Local Zone":                         {local, `{}`, ``, `{"availability_zone":"eu-central-1-ist-1a"}`, "eu-central-1"},
		"a zone that is no text of a zone":     {local, `{}`, ``, `{"availability_zone":"first"}`, ""},
		"an ARN":                               {local, `{}`, ``, `{"arn":"arn:aws:ec2:eu-west-1:000000000000:instance/i-0"}`, "eu-west-1"},
		"an ARN of no region":                  {local, `{}`, ``, `{"arn":"arn:aws:iam::000000000000:role/a"}`, ""},
		"two regions":                          {local, `{}`, region(`{"name":"eu-west-1"}`), `{"availability_zone":"us-east-1a"}`, ""},
		"nothing":                              {local, `{}`, ``, `{}`, ""},
	} {
		p, err := Parse([]byte(`{"format_version":"1.2",
"configuration":{"provider_config":{"aws":{"full_name":"registry.terraform.io/hashicorp/aws",` + c.block + `}},
"root_module":{"resources":[{"address":"aws_instance.a","provider_config_key":"aws"},{"address":"data.aws_region.a","provider_config_key":"aws","expressions":` + c.set + `}]}},
"prior_state":{"values":{"root_module":{"resources":[` + c.read + `]}}},
"resource_changes":[{"address":"aws_instance.a","mode":"managed","type":"aws_instance","provider_name":"registry.terraform.io/hashicorp/aws","change":{"actions":["create"],"after":` + c.after + `}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := p.Region(p.Resources[0]); got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%s: %q, %v, want %q", name, got, err, c.want)
		}
	}
}

// TestAModuleBelowAnotherHasTheRootsRegion gives the entry a plan writes for a
// module whose caller asks for no such provider: it names the module and states
// nothing.
func TestAModuleBelowAnotherHasTheRootsRegion(t *testing.T) {
	const root = `"aws":{"full_name":"registry.terraform.io/hashicorp/aws","expressions":{"region":{"constant_value":"eu-west-1"}}}`
	for name, c := range map[string]struct{ providers, want string }{
		"the root's one":      {root, "eu-west-1"},
		"one of the root's":   {root + `,"aws.other":{"full_name":"registry.terraform.io/hashicorp/aws","expressions":{"region":{"constant_value":"us-east-1"}}}`, ""},
		"another provider":    {`"awscc":{"full_name":"registry.terraform.io/hashicorp/awscc","expressions":{"region":{"constant_value":"us-east-1"}}}`, ""},
		"none beside itself":  {`"random":{"full_name":"registry.terraform.io/hashicorp/random"}`, ""},
		"a provider's fields": {strings.Replace(root, `"region"`, `"profile":{"constant_value":"a"},"region"`, 1), "eu-west-1"},
	} {
		p, err := Parse([]byte(`{"format_version":"1.2",
"configuration":{"provider_config":{` + c.providers + `,"module.a.module.b:aws":{"full_name":"registry.terraform.io/hashicorp/aws","module_address":"module.a.module.b"}},
"root_module":{"module_calls":{"a":{"module":{"module_calls":{"b":{"module":{"resources":[{"address":"aws_instance.a","provider_config_key":"module.a.module.b:aws"}]}}}}}}}},
"resource_changes":[{"address":"module.a.module.b.aws_instance.a","module_address":"module.a.module.b","mode":"managed","type":"aws_instance","provider_name":"registry.terraform.io/hashicorp/aws","change":{"actions":["create"],"after":{}}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := p.Region(p.Resources[0]); got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%s: %q, %v, want %q", name, got, err, c.want)
		}
	}
}

// TestASettingAModuleHandsOnAsNullIsToldFromOneThatWaits follows a value that is
// not known until apply through a module's input to what the plan shows of it.
func TestASettingAModuleHandsOnAsNullIsToldFromOneThatWaits(t *testing.T) {
	for name, c := range map[string]struct {
		gives, each, calls string
		nothing            bool
	}{
		"an entry of a map that a local filters": {`"each.value.kind","each.value"`, `"var.groups","local.create"`, `"constant_value":{"a":{}}`, true},
		"a local value":                          {`"local.kind"`, `"var.groups"`, `"constant_value":{"a":{}}`, true},
		"an input its caller gives a local":      {`"var.groups"`, `"var.groups"`, `"references":["local.groups"]`, true},
		"an input its caller gives a resource":   {`"var.groups"`, `"var.groups"`, `"references":["terraform_data.kind.output","terraform_data.kind"]`, false},
		"an entry of a resource's map":           {`"each.value.kind","each.value"`, `"var.groups"`, `"references":["terraform_data.kind.output","terraform_data.kind"]`, false},
		"a resource beside a local":              {`"local.kind","aws_instance.b.id"`, `"var.groups"`, `"constant_value":{"a":{}}`, false},
		"a data source":                          {`"data.aws_ami.a.id"`, `"var.groups"`, `"constant_value":{"a":{}}`, false},
	} {
		p, err := Parse([]byte(`{"format_version":"1.2",
"configuration":{"root_module":{"module_calls":{"m":{"expressions":{"groups":{` + c.calls + `}},"module":{"variables":{"groups":{}},
"resources":[{"address":"aws_instance.a","for_each_expression":{"references":[` + c.each + `]},"expressions":{"kind":{"references":[` + c.gives + `]}}}]}}}}},
"resource_changes":[{"address":"module.m.aws_instance.a[\"a\"]","module_address":"module.m","index":"a","mode":"managed","type":"aws_instance","provider_name":"registry.terraform.io/hashicorp/aws",
"change":{"actions":["create"],"after":{},"after_unknown":{"kind":true}}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		if got := p.HandsOnNothing(p.Resources[0], "kind"); got != c.nothing {
			t.Errorf("%s: %v, want %v", name, got, c.nothing)
		}
	}
}
