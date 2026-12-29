package plan

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// planOf answers a plan of the resources at the addresses, each new, with
// what is known and not known of it, and of the configuration.
func planOf(t *testing.T, variables, configuration string, resources ...[3]string) *Plan {
	t.Helper()
	var changes []string
	for _, r := range resources {
		steps := stepsOf(r[0])
		kind, _, _ := strings.Cut(steps[len(steps)-1].name, ".")
		changes = append(changes, fmt.Sprintf(`{"address": %q, "mode": "managed", "type": %q, "provider_name": "registry.terraform.io/hashicorp/aws", "change": {"actions": ["create"], "after": %s, "after_unknown": %s}}`, r[0], kind, r[1], r[2]))
	}
	p, err := Parse([]byte(`{"format_version": "1.2", "variables": {` + variables + `}, "resource_changes": [` + strings.Join(changes, ",") + `], "configuration": {"root_module": ` + configuration + `}}`))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func resourceAt(t *testing.T, p *Plan, address string) Resource {
	t.Helper()
	i := slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })
	if i < 0 {
		t.Fatalf("%s is not in the plan", address)
	}
	return p.Resources[i]
}

// TestAnArgumentIsUnsetOnlyWhenAllItIsMadeOfIsStated: a module hands an
// argument its caller leaves out to the provider as null, and the plan then
// says the attribute is not known. Every other reason for it to be not known
// must leave it so, or a default would stand in for a value nobody read.
func TestAnArgumentIsUnsetOnlyWhenAllItIsMadeOfIsStated(t *testing.T) {
	const module = `{"resources": [{"address": "aws_cloudwatch_log_group.g", "expressions": {"log_group_class": %s}, "for_each_expression": {"references": ["var.groups"]}}],
"variables": {"class": {"default": null}, "named": {"default": "x"}, "group": {"default": {"kept": "x"}}, "groups": {"default": {}}, "needed": {}},
"module_calls": {"inner": {"expressions": {"class": {"references": ["var.class"]}, "stamp": {}}, "module": {
"variables": {"class": {"default": null}, "stamp": {}}, "outputs": {"class": {"expression": {"references": ["var.class"]}}, "made": {"expression": {"references": ["terraform_data.t.output", "terraform_data.t"]}}, "stamp": {"expression": {"references": ["var.stamp"]}}}}}}}`
	for name, tc := range map[string]struct {
		argument, given string
		set             bool
	}{
		"a variable the call leaves out":           {`{"references": ["var.class"]}`, `{}`, false},
		"null written out":                         {`{"constant_value": null}`, `{}`, false},
		"a call that passes null":                  {`{"references": ["var.class"]}`, `{"class": {"constant_value": null}}`, false},
		"a root variable that is null":             {`{"references": ["var.class"]}`, `{"class": {"references": ["var.none"]}}`, false},
		"a part an object does not have":           {`{"references": ["var.group.class", "var.group"]}`, `{}`, false},
		"an object a function may read":            {`{"references": ["var.group"]}`, `{}`, false},
		"each.value of stated groups":              {`{"references": ["each.value.class", "each.value"]}`, `{"groups": {"constant_value": {"a": {"days": 1}}}}`, false},
		"an output that hands on what is left out": {`{"references": ["module.inner.class", "module.inner"]}`, `{}`, false},
		"beside the key and a default":             {`{"references": ["each.key", "var.named", "var.class"]}`, `{}`, false},

		"a resource the call passes":                {`{"references": ["var.class"]}`, `{"class": {"references": ["terraform_data.t.output", "terraform_data.t"]}}`, true},
		"a resource beside null":                    {`{"references": ["var.class", "terraform_data.t.output", "terraform_data.t"]}`, `{}`, true},
		"a local value":                             {`{"references": ["local.class"]}`, `{}`, true},
		"a local value the call passes":             {`{"references": ["var.class"]}`, `{"class": {"references": ["local.class"]}}`, true},
		"a data source":                             {`{"references": ["data.aws_ssm_parameter.p.value", "data.aws_ssm_parameter.p"]}`, `{}`, true},
		"a function that waits for the apply":       {`{}`, `{}`, true},
		"such a function the call passes":           {`{"references": ["var.class"]}`, `{"class": {}}`, true},
		"such a function beside a value":            {`{"references": ["var.named"]}`, `{}`, true},
		"such a function through an output":         {`{"references": ["module.inner.stamp", "module.inner"]}`, `{}`, true},
		"each.value of groups a resource makes":     {`{"references": ["each.value.class", "each.value"]}`, `{"groups": {"references": ["terraform_data.t.output", "terraform_data.t"]}}`, true},
		"each.value of groups that all state one":   {`{"references": ["each.value.class", "each.value"]}`, `{"groups": {"constant_value": {"a": {"class": "x"}}}}`, true},
		"an output a resource makes":                {`{"references": ["module.inner.made", "module.inner"]}`, `{}`, true},
		"an output the configuration does not hold": {`{"references": ["module.inner.other", "module.inner"]}`, `{}`, true},
		"a whole module":                            {`{"references": ["module.inner"]}`, `{}`, true},
		"a variable with no value":                  {`{"references": ["var.needed"]}`, `{}`, true},
	} {
		p := planOf(t, `"none": {}`, `{"module_calls": {"logs": {"expressions": `+tc.given+`, "module": `+fmt.Sprintf(module, tc.argument)+`}}}`,
			[3]string{`module.logs.aws_cloudwatch_log_group.g["a"]`, `{}`, `{"log_group_class": true}`})
		if got := p.Configured(p.Resources[0], "log_group_class"); got != tc.set {
			t.Errorf("%s: set is %t, want %t", name, got, tc.set)
		}
	}
	// A value the plan states is set whatever it is made of, and one it
	// states as null is not.
	for after, want := range map[string]bool{`{"log_group_class": "STANDARD"}`: true, `{"log_group_class": null}`: false} {
		p := planOf(t, "", `{"resources": [{"address": "aws_cloudwatch_log_group.g", "expressions": {"log_group_class": {"references": ["local.class"]}}}]}`,
			[3]string{"aws_cloudwatch_log_group.g", after, `{}`})
		if got := p.Configured(p.Resources[0], "log_group_class"); got != want {
			t.Errorf("%s: set is %t, want %t", after, got, want)
		}
	}
}

// TestSubnetsAreReadThroughTheOutputsOfModules: every subnet an output
// lists, the one an index picks, and those of the module instance named.
func TestSubnetsAreReadThroughTheOutputsOfModules(t *testing.T) {
	const network = `{"resources": [{"address": "aws_subnet.s"}, {"address": "aws_subnet.other"}], "outputs": {
"subnets": {"expression": {"references": ["aws_subnet.s"]}}, "both": {"expression": {"references": ["aws_subnet.s", "aws_subnet.other"]}}, "hidden": {"expression": {"references": ["local.subnets"]}}, "called": {"expression": {}}}}`
	subnet := func(address, zone string) [3]string {
		return [3]string{address, fmt.Sprintf(`{"availability_zone": %q}`, zone), `{"id": true}`}
	}
	const endpoint = "module.ends.aws_vpc_endpoint.e"
	for name, tc := range map[string]struct {
		given string
		zones []string
		more  bool
	}{
		"the whole list":            {`{"references": ["module.net.subnets", "module.net"]}`, []string{"x-1a", "x-1b"}, false},
		"one of the list":           {`{"references": ["module.net.subnets[1]", "module.net.subnets", "module.net"]}`, []string{"x-1b"}, false},
		"one past the list":         {`{"references": ["module.net.subnets[7]", "module.net.subnets", "module.net"]}`, nil, false},
		"two lists":                 {`{"references": ["module.net.both", "module.net"]}`, []string{"x-1a", "x-1b", "x-1c"}, false},
		"one of two lists":          {`{"references": ["module.net.both[0]", "module.net.both", "module.net"]}`, nil, false},
		"one instance of a module":  {`{"references": ["module.many[\"b\"].subnets", "module.many[\"b\"]", "module.many"]}`, []string{"x-1e"}, false},
		"an output of a local":      {`{"references": ["module.net.hidden", "module.net"]}`, nil, false},
		"an output of a function":   {`{"references": ["module.net.called", "module.net"]}`, nil, false},
		"a whole module":            {`{"references": ["module.net"]}`, nil, false},
		"a module inside a module":  {`{"references": ["module.wrap.subnets", "module.wrap"]}`, []string{"x-1f"}, false},
		"no instance named of many": {`{"references": ["module.many", "each.key"]}`, nil, false},
	} {
		configuration := `{"module_calls": {"net": {"module": ` + network + `}, "many": {"module": ` + network + `, "for_each_expression": {"constant_value": ["a", "b"]}},
"wrap": {"module": {"module_calls": {"net": {"module": ` + network + `}}, "outputs": {"subnets": {"expression": {"references": ["module.net.subnets", "module.net"]}}}}},
"ends": {"expressions": {"subnets": ` + tc.given + `}, "module": {"resources": [{"address": "aws_vpc_endpoint.e", "expressions": {"subnet_ids": {"references": ["var.subnets"]}}}]}}}}`
		p := planOf(t, "", configuration, [3]string{endpoint, `{}`, `{"subnet_ids": true}`},
			subnet("module.net.aws_subnet.s[0]", "x-1a"), subnet("module.net.aws_subnet.s[1]", "x-1b"), subnet("module.net.aws_subnet.other", "x-1c"),
			subnet(`module.many["a"].aws_subnet.s[0]`, "x-1d"), subnet(`module.many["b"].aws_subnet.s[0]`, "x-1e"), subnet("module.wrap.module.net.aws_subnet.s[0]", "x-1f"))
		r := resourceAt(t, p, endpoint)
		zones, known := p.SubnetZones(r, r.After, "subnet_ids")
		if known != (tc.zones != nil) || !slices.Equal(zones, tc.zones) {
			t.Errorf("%s: %v, %t, want %v", name, zones, known, tc.zones)
		}
	}
	// each.value may hold more subnets than the list beside it.
	for forEach, want := range map[string]bool{`{"references": ["local.ends"]}`: true, `{"constant_value": {"a": {}}}`: false} {
		p := planOf(t, "", `{"resources": [{"address": "aws_subnet.s"}, {"address": "aws_vpc_endpoint.e", "for_each_expression": `+forEach+`, "expressions": {"subnet_ids": {"references": ["aws_subnet.s.id", "aws_subnet.s", "each.value.subnets", "each.value"]}}}]}`,
			[3]string{`aws_vpc_endpoint.e["a"]`, `{}`, `{"subnet_ids": true}`}, subnet("aws_subnet.s", "x-1a"))
		if got := p.NamesMore(p.Resources[0], "subnet_ids"); got != want {
			t.Errorf("for_each %s: names more is %t, want %t", forEach, got, want)
		}
	}
}

// TestAListMayTakeFewerSubnetsThanItNames: a plan writes a list of all of
// aws_subnet.s and a slice of it alike, so it tells which only where each subnet
// is named by itself, or where the ids are known.
func TestAListMayTakeFewerSubnetsThanItNames(t *testing.T) {
	subnet := func(address, id, zone string) [3]string {
		if id == "" {
			return [3]string{address, fmt.Sprintf(`{"availability_zone": %q}`, zone), `{"id": true}`}
		}
		return [3]string{address, fmt.Sprintf(`{"availability_zone": %q, "id": %q}`, zone, id), `{}`}
	}
	const whole = `{"references": ["aws_subnet.s"]}`
	for name, tc := range map[string]struct {
		given, after, unknown string
		ids                   [2]string
		second                string
		zones                 []string
		fewer                 string
	}{
		"all of them, or a part":  {whole, `{}`, `{"subnet_ids": true}`, [2]string{}, "x-1b", []string{"x-1a", "x-1b"}, "aws_subnet.s"},
		"all in one zone":         {whole, `{}`, `{"subnet_ids": true}`, [2]string{}, "x-1a", []string{"x-1a"}, ""},
		"each by itself":          {`{"references": ["aws_subnet.s[0].id", "aws_subnet.s[0]", "aws_subnet.s", "aws_subnet.s[1].id", "aws_subnet.s[1]", "aws_subnet.s"]}`, `{}`, `{"subnet_ids": true}`, [2]string{}, "x-1b", []string{"x-1a", "x-1b"}, ""},
		"a part, by the ids":      {whole, `{"subnet_ids": ["subnet-b"]}`, `{}`, [2]string{"subnet-a", "subnet-b"}, "x-1b", []string{"x-1b"}, ""},
		"all of them, by the ids": {whole, `{"subnet_ids": ["subnet-a", "subnet-b"]}`, `{}`, [2]string{"subnet-a", "subnet-b"}, "x-1b", []string{"x-1a", "x-1b"}, ""},
	} {
		p := planOf(t, "", `{"resources": [{"address": "aws_subnet.s"}, {"address": "aws_vpc_endpoint.e", "expressions": {"subnet_ids": `+tc.given+`}}]}`,
			[3]string{"aws_vpc_endpoint.e", tc.after, tc.unknown}, subnet("aws_subnet.s[0]", tc.ids[0], "x-1a"), subnet("aws_subnet.s[1]", tc.ids[1], tc.second))
		r := resourceAt(t, p, "aws_vpc_endpoint.e")
		if zones, known := p.SubnetZones(r, r.After, "subnet_ids"); !known || !slices.Equal(zones, tc.zones) {
			t.Errorf("%s: zones %v, %t, want %v", name, zones, known, tc.zones)
		}
		if _, subnets := p.MayTakeFewer(r, r.After, "subnet_ids"); subnets != tc.fewer {
			t.Errorf("%s: may take fewer of %q, want %q", name, subnets, tc.fewer)
		}
	}
}

// TestALaunchTemplateIsReadAsTheOnlyOneOfItsModule: a group names it through
// a local value or in a dynamic block, neither of which the plan holds.
func TestALaunchTemplateIsReadAsTheOnlyOneOfItsModule(t *testing.T) {
	const group, path = "module.web.aws_autoscaling_group.g", "launch_template[].id"
	const byLocal = `"launch_template": [{"id": {"references": ["local.template"]}}]`
	unknown := [2]string{`{"launch_template": [{}]}`, `{"launch_template": [{"id": true, "name": true}]}`}
	made := func(address string) [3]string { return [3]string{address, `{}`, `{"id": true}`} }
	kept := func(address, id string) [3]string {
		return [3]string{address, fmt.Sprintf(`{"id": %q}`, id), `{}`}
	}
	for name, tc := range map[string]struct {
		expressions string
		group       [2]string
		templates   [][3]string
		want        string
		byModule    bool
	}{
		"through a local value":     {byLocal, unknown, [][3]string{made("module.web.aws_launch_template.t")}, "module.web.aws_launch_template.t", true},
		"in a dynamic block":        {"", unknown, [][3]string{made("module.web.aws_launch_template.t[0]"), made("aws_launch_template.t")}, "module.web.aws_launch_template.t[0]", true},
		"two of one block":          {byLocal, unknown, [][3]string{made("module.web.aws_launch_template.t[0]"), made("module.web.aws_launch_template.t[1]")}, "", false},
		"two of the module":         {"", unknown, [][3]string{made("module.web.aws_launch_template.t"), made("module.web.aws_launch_template.u")}, "", false},
		"none of the module":        {byLocal, unknown, [][3]string{made("aws_launch_template.t"), made("module.other.aws_launch_template.t")}, "", false},
		"one the plan keeps":        {"", unknown, [][3]string{kept("module.web.aws_launch_template.t", "lt-1")}, "", false},
		"from a data source":        {`"launch_template": [{"id": {"references": ["data.aws_launch_template.d.id", "data.aws_launch_template.d"]}}]`, unknown, [][3]string{made("module.web.aws_launch_template.t")}, "", false},
		"by a name written out":     {`"launch_template": [{"name": {"constant_value": "x"}}]`, [2]string{`{"launch_template": [{"name": "x"}]}`, `{"launch_template": [{"id": true}]}`}, [][3]string{made("module.web.aws_launch_template.t")}, "", false},
		"by a name, dynamically":    {"", [2]string{`{"launch_template": [{"name": "x"}]}`, `{"launch_template": [{"id": true}]}`}, [][3]string{made("module.web.aws_launch_template.t")}, "", false},
		"by the id of one":          {"", [2]string{`{"launch_template": [{"id": "lt-2"}]}`, `{}`}, [][3]string{kept("module.web.aws_launch_template.t", "lt-1"), kept("aws_launch_template.t", "lt-2")}, "aws_launch_template.t", false},
		"by an id the plan has not": {"", [2]string{`{"launch_template": [{"id": "lt-3"}]}`, `{}`}, [][3]string{kept("module.web.aws_launch_template.t", "lt-1"), made("module.web.aws_launch_template.u")}, "", false},
		"with no block":             {"", [2]string{`{}`, `{"launch_template": true}`}, [][3]string{made("module.web.aws_launch_template.t")}, "", false},
	} {
		configuration := `{"module_calls": {"web": {"module": {"resources": [{"address": "aws_autoscaling_group.g", "expressions": {` + tc.expressions + `}}, {"address": "aws_launch_template.t"}, {"address": "aws_launch_template.u"}]}}}}`
		p := planOf(t, "", configuration, append([][3]string{{group, tc.group[0], tc.group[1]}}, tc.templates...)...)
		r := resourceAt(t, p, group)
		if got := p.ReferencedAddress(r, path, "aws_launch_template"); got != tc.want {
			t.Errorf("%s: read as %q, want %q", name, got, tc.want)
		}
		if got := p.ReadByModule(r, path, "aws_launch_template"); (got != "") != tc.byModule {
			t.Errorf("%s: read by its module as %q, want one: %t", name, got, tc.byModule)
		}
	}
}

// TestAKnownValueThatNamesNoResourceOfThePlanRefersToNone reads the id of a
// load balancer that a variable or a local value holds. One made elsewhere is
// told apart from the plan's own by what it says, and where the two could be
// one, or its text is not to be read, the plan does not tell.
func TestAKnownValueThatNamesNoResourceOfThePlanRefersToNone(t *testing.T) {
	const web = "/subscriptions/s/resourceGroups/web/providers/Microsoft.Network/loadBalancers/shop"
	for name, tc := range map[string]struct {
		balancer, rule, unknown string
		want                    int
		told                    bool
	}{
		"of another load balancer":            {`{"name": "shop"}`, `{"id": "` + strings.Replace(web, "/shop", "/other", 1) + `"}`, `{}`, 0, true},
		"of one whose name holds the name":    {`{"name": "shop"}`, `{"id": "` + web + `-old"}`, `{}`, 0, true},
		"in the group of the plan's":          {`{"name": "shop", "resource_group_name": "web"}`, `{"id": "` + strings.Replace(web, "/shop", "/other", 1) + `"}`, `{}`, 0, true},
		"of the name of the plan's":           {`{"name": "shop"}`, `{"id": "` + web + `"}`, `{}`, 0, false},
		"of the name in capitals":             {`{"name": "shop"}`, `{"id": "` + strings.ToUpper(web) + `"}`, `{}`, 0, false},
		"the id the plan knows":               {`{"name": "shop", "id": "` + web + `"}`, `{"id": "` + web + `"}`, `{}`, 1, true},
		"another id, of a name that is alike": {`{"name": "shop", "id": "` + web + `"}`, `{"id": "` + strings.Replace(web, "/web/", "/old/", 1) + `"}`, `{}`, 0, false},
		"not known":                           {`{"name": "shop"}`, `{}`, `{"id": true}`, 0, false},
	} {
		for _, expression := range []string{"local.shared", "var.shared"} {
			p := planOf(t, "", `{"resources": [{"address": "azurerm_lb.web", "expressions": {}}, {"address": "azurerm_lb_rule.r", "expressions": {"loadbalancer_id": {"references": ["`+expression+`"]}}}]}`,
				[3]string{"azurerm_lb.web", tc.balancer, `{}`},
				[3]string{"azurerm_lb_rule.r", strings.Replace(tc.rule, `"id"`, `"loadbalancer_id"`, 1), strings.Replace(tc.unknown, `"id"`, `"loadbalancer_id"`, 1)})
			got, told := p.Referring(resourceAt(t, p, "azurerm_lb.web"), "azurerm_lb_rule", "loadbalancer_id")
			if got != tc.want || told != tc.told {
				t.Errorf("%s, by %s: %d, %v, want %d, %v", name, expression, got, told, tc.want, tc.told)
			}
		}
	}
}
