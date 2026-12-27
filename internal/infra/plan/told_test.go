package plan

import (
	"fmt"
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
		"a region for each entry of a block":   {`"expressions":{"region":{"references":["each.value"]}}`, `{}`, region(`{"name":"eu-west-1"}`), `{"availability_zone":"eu-west-1a"}`, ""},
		"one region for every entry":           {`"expressions":{"region":{"references":["local.region"]},"profile":{"references":["each.key"]}}`, `{}`, region(`{"name":"eu-west-1"}`), `{}`, "eu-west-1"},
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
		"the root's one":                          {root, "eu-west-1"},
		"one of the root's":                       {root + `,"aws.other":{"full_name":"registry.terraform.io/hashicorp/aws","expressions":{"region":{"constant_value":"us-east-1"}}}`, ""},
		"another provider":                        {`"awscc":{"full_name":"registry.terraform.io/hashicorp/awscc","expressions":{"region":{"constant_value":"us-east-1"}}}`, ""},
		"none beside itself":                      {`"random":{"full_name":"registry.terraform.io/hashicorp/random"}`, ""},
		"one of a module beside it":               {`"module.own:aws":{"full_name":"registry.terraform.io/hashicorp/aws","module_address":"module.own","expressions":{"region":{"constant_value":"us-east-1"}}}`, ""},
		"one of a module whose name begins alike": {`"module.a.module.bb:aws":{"full_name":"registry.terraform.io/hashicorp/aws","module_address":"module.a.module.bb","expressions":{"region":{"constant_value":"us-east-1"}}}`, ""},
		"one of the module around it":             {`"module.a:aws":{"full_name":"registry.terraform.io/hashicorp/aws","module_address":"module.a","expressions":{"region":{"constant_value":"eu-west-1"}}}`, "eu-west-1"},
		"one around it and the root's":            {root + `,"module.a:aws":{"full_name":"registry.terraform.io/hashicorp/aws","module_address":"module.a","expressions":{"region":{"constant_value":"us-east-1"}}}`, ""},
		"a provider's fields":                     {strings.Replace(root, `"region"`, `"profile":{"constant_value":"a"},"region"`, 1), "eu-west-1"},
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

// TestAProviderInAModuleReadsTheRegionItsCallerGives has a root variable of the
// same name as the module's, with another region.
func TestAProviderInAModuleReadsTheRegionItsCallerGives(t *testing.T) {
	for name, c := range map[string]struct{ given, reads, want string }{
		"a constant":                    {`"region":{"constant_value":"us-east-1"}`, `"var.region"`, "us-east-1"},
		"the root's variable":           {`"region":{"references":["var.other"]}`, `"var.region"`, "eu-central-1"},
		"a field of an object":          {`"region":{"constant_value":{"main":"us-east-1"}}`, `"var.region.main","var.region"`, "us-east-1"},
		"nothing, and it has a default": {``, `"var.region"`, "ap-south-1"},
		"a local value":                 {`"region":{"references":["local.region"]}`, `"var.region"`, ""},
		"one of two":                    {`"region":{"constant_value":"us-east-1"},"spare":{"constant_value":"us-west-2"}`, `"var.region","var.spare"`, ""},
		"one text twice":                {`"region":{"constant_value":"us-east-1"},"spare":{"constant_value":"us-east-1"}`, `"var.region","var.spare"`, "us-east-1"},
	} {
		p, err := Parse([]byte(`{"format_version":"1.2","variables":{"region":{"value":"eu-west-1"},"other":{"value":"eu-central-1"}},
"configuration":{"provider_config":{"module.own:aws":{"full_name":"registry.terraform.io/hashicorp/aws","module_address":"module.own","expressions":{"region":{"references":[` + c.reads + `]}}}},
"root_module":{"module_calls":{"own":{"expressions":{` + c.given + `},"module":{"variables":{"region":{"default":"ap-south-1"},"spare":{}},"resources":[{"address":"aws_instance.a","provider_config_key":"module.own:aws"}]}}}}},
"resource_changes":[{"address":"module.own.aws_instance.a","module_address":"module.own","mode":"managed","type":"aws_instance","provider_name":"registry.terraform.io/hashicorp/aws","change":{"actions":["create"],"after":{}}}]}`))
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

// TestAnInputHandedThroughManyModulesIsFollowedOnce passes nine inputs, each of
// all nine, through eight modules. Followed anew each time, that is 9 to the
// power of 8 references.
func TestAnInputHandedThroughManyModulesIsFollowedOnce(t *testing.T) {
	const inputs, modules = 9, 8
	var refs, all []string
	for n := range inputs {
		refs = append(refs, fmt.Sprintf(`"var.v%d"`, n))
	}
	pass := func(references string) string {
		all = all[:0]
		for n := range inputs {
			all = append(all, fmt.Sprintf(`"v%d":{"references":[%s]}`, n, references))
		}
		return strings.Join(all, ",")
	}
	module := `{"resources":[{"address":"aws_instance.a","expressions":{"kind":{"references":["var.v0"]}}}]}`
	for n := range modules {
		given := strings.Join(refs, ",")
		if n == modules-1 {
			given = `"local.kind"`
		}
		module = `{"module_calls":{"m":{"expressions":{` + pass(given) + `},"module":` + module + `}}}`
	}
	address := strings.Repeat("module.m.", modules)
	p, err := Parse([]byte(`{"format_version":"1.2","configuration":{"root_module":` + module + `},
"resource_changes":[{"address":"` + address + `aws_instance.a","module_address":"` + strings.TrimSuffix(address, ".") + `","mode":"managed","type":"aws_instance","provider_name":"registry.terraform.io/hashicorp/aws","change":{"actions":["create"],"after":{},"after_unknown":{"kind":true}}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	followed := map[[3]string]bool{}
	s := p.arguments[address+"aws_instance.a"]["kind"]
	if p.shown(s, address, address+"aws_instance.a", 0, followed) || len(followed) > inputs*modules+1 {
		t.Errorf("%d references followed, want at most %d, and none that waits", len(followed), inputs*modules+1)
	}
}
