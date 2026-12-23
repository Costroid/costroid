package plan

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// secret stands in every state of these tests where a state holds secrets.
const secret = "hunter2-hunter2"

// shownState is a state as terraform show -json writes it, and rawStateText
// the same state as terraform state pull prints it.
const shownState = `{"format_version":"1.0","terraform_version":"1.14.0","values":{"outputs":{"password":{"value":"` + secret + `","sensitive":true}},"root_module":{
 "resources":[
  {"address":"aws_db_subnet_group.main","mode":"managed","type":"aws_db_subnet_group","name":"main","provider_name":"registry.terraform.io/hashicorp/aws","values":{"id":"main","name":"main","arn":"arn:aws:rds:eu-west-1:123456789012:subgrp:main"},"sensitive_values":{}},
  {"address":"data.aws_subnet.a","mode":"data","type":"aws_subnet","name":"a","provider_name":"registry.terraform.io/hashicorp/aws","values":{"id":"subnet-1","availability_zone":"eu-west-1a"}}],
 "child_modules":[{"address":"module.db[\"a.b\"]","resources":[
  {"address":"module.db[\"a.b\"].aws_db_instance.this[0]","mode":"managed","type":"aws_db_instance","name":"this","index":0,"provider_name":"registry.terraform.io/hashicorp/aws","values":{"id":"db-1","identifier":"app","arn":"arn:aws:rds:eu-west-1:123456789012:db:app","password":"` + secret + `","iops":3000,"db_subnet_group_name":"main","kms_key_id":""},"sensitive_values":{"password":true}}]}]}}}`

const rawStateText = `{"version":4,"terraform_version":"1.14.0","serial":7,"lineage":"x","outputs":{"password":{"value":"` + secret + `","type":"string","sensitive":true}},"resources":[
 {"mode":"managed","type":"aws_db_subnet_group","name":"main","provider":"provider[\"registry.terraform.io/hashicorp/aws\"]","instances":[{"schema_version":0,"attributes":{"id":"main","name":"main","arn":"arn:aws:rds:eu-west-1:123456789012:subgrp:main"}}]},
 {"mode":"data","type":"aws_subnet","name":"a","provider":"provider[\"registry.terraform.io/hashicorp/aws\"]","instances":[{"schema_version":0,"attributes":{"id":"subnet-1","availability_zone":"eu-west-1a"}}]},
 {"module":"module.db[\"a.b\"]","mode":"managed","type":"aws_db_instance","name":"this","provider":"module.db.provider[\"registry.opentofu.org/hashicorp/aws\"].west","instances":[{"index_key":0,"schema_version":2,"attributes":{"id":"db-1","identifier":"app","arn":"arn:aws:rds:eu-west-1:123456789012:db:app","password":"` + secret + `","iops":3000,"db_subnet_group_name":"main","kms_key_id":""},"sensitive_attributes":[[{"type":"get_attr","value":"password"}]]}]}],"check_results":null}`

func standingOf(t *testing.T, texts ...string) *Plan {
	t.Helper()
	files := make([]StateFile, len(texts))
	for n, text := range texts {
		files[n] = StateFile{Name: fmt.Sprintf("state %d", n), Data: []byte(text)}
	}
	p, err := ParseStates(files...)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAStateReadsAlikeInEachFormItComesIn(t *testing.T) {
	planned := strings.Replace(shownState, `"values":{"outputs"`, `"resource_changes":[],"prior_state":{"values":{"outputs"`, 1) + "}"
	for form, text := range map[string]string{"show": shownState, "pull": rawStateText, "plan": planned} {
		t.Run(form, func(t *testing.T) {
			p := standingOf(t, text)
			var addresses []string
			for _, r := range p.Resources {
				addresses = append(addresses, r.Address)
				if r.Provider != "hashicorp/aws" || !slices.Equal(r.Actions, []string{"no-op"}) || r.Deletes() || r.Creates() {
					t.Errorf("%s is of %s, with actions %q", r.Address, r.Provider, r.Actions)
				}
				if region, err := p.Region(r); region != "eu-west-1" || err != nil {
					t.Errorf("%s is in %q, %v", r.Address, region, err)
				}
			}
			if want := []string{"aws_db_subnet_group.main", `module.db["a.b"].aws_db_instance.this[0]`}; !slices.Equal(addresses, want) {
				t.Fatalf("the resources are %q, want %q", addresses, want)
			}
			db := p.Resources[1]
			if got := p.ReferencedAddress(db, "db_subnet_group_name", "aws_db_subnet_group"); got != "aws_db_subnet_group.main" {
				t.Errorf("the database names subnet group %q", got)
			}
			password, _ := db.After.Get("password")
			key, _ := db.After.Get("kms_key_id")
			if !password.Sensitive || key.State != Null {
				t.Errorf("password %+v is to be sensitive, and the empty key %+v null", password.Sensitive, key.State)
			}
			if !p.Configured(db, "iops") || p.Configured(db, "kms_key_id") || p.Configured(db, "license_model") {
				t.Error("a state sets the attributes it has a value for, and no other")
			}
			if zone, ok := p.subnetByID("subnet-1"); zone != "eu-west-1a" || !ok {
				t.Errorf("the data source says zone %q", zone)
			}
		})
	}
}

// One value can name resources of two types, and none is guessed among several
// of the type asked for.
func TestAStateLinksResourcesByWhatTheyHold(t *testing.T) {
	resource := func(kind, name, values string) string {
		return fmt.Sprintf(`{"address":"%s.%s","mode":"managed","type":%q,"name":%q,"provider_name":"registry.terraform.io/hashicorp/x","values":%s}`, kind, name, kind, name, values)
	}
	state := func(resources ...string) string {
		return `{"format_version":"1.0","values":{"root_module":{"resources":[` + strings.Join(resources, ",") + `]}}}`
	}
	lb := "/subscriptions/S/resourceGroups/G/providers/Microsoft.Network/loadBalancers/edge"
	p := standingOf(t, state(
		resource("aws_lambda_function", "a", `{"id":"app","arn":"arn:aws:lambda:eu-west-1:1:function:app"}`),
		resource("aws_s3_bucket", "a", `{"id":"app"}`),
		resource("aws_lambda_alias", "live", `{"id":"x","name":"live","function_name":"app","tags":{"of":"app"}}`),
		resource("aws_ecs_task_definition", "t", `{"id":"web","family":"web","revision":7}`),
		resource("aws_ecs_service", "s", `{"id":"s","task_definition":"web:7"}`),
		resource("azurerm_lb", "edge", `{"id":"`+lb+`"}`),
		resource("azurerm_network_interface", "n", `{"id":"n","ip_configuration":[{"name":"a"},{"gateway_id":"`+strings.ToLower(lb)+`/frontendIPConfigurations/f"}]}`),
		resource("google_compute_network", "main", `{"id":"projects/p/global/networks/main","self_link":"https://www.googleapis.com/compute/v1/projects/p/global/networks/main"}`),
		resource("google_compute_address", "a", `{"id":"a","network":"https://www.googleapis.com/compute/v1/projects/p/global/networks/main"}`),
		resource("aws_vpc", "one", `{"id":"shared"}`), resource("aws_vpc", "two", `{"id":"shared"}`),
		resource("aws_subnet", "s", `{"id":"subnet","vpc_id":"shared"}`),
	))
	of := func(address string) Resource {
		return p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })]
	}
	for _, want := range []struct{ from, path, kind, to string }{
		{"aws_lambda_alias.live", "function_name", "aws_lambda_function", "aws_lambda_function.a"},
		{"aws_lambda_alias.live", "function_name", "aws_kms_key", ""},
		{"aws_ecs_service.s", "task_definition", "aws_ecs_task_definition", "aws_ecs_task_definition.t"},
		{"azurerm_network_interface.n", "ip_configuration[].gateway_id", "azurerm_lb", "azurerm_lb.edge"},
		{"google_compute_address.a", "network", "google_compute_network", "google_compute_network.main"},
		{"aws_subnet.s", "vpc_id", "aws_vpc", ""},
	} {
		if got := p.ReferencedAddress(of(want.from), want.path, want.kind); got != want.to {
			t.Errorf("%s of %s names %q as a %s, want %q", want.path, want.from, got, want.kind, want.to)
		}
	}
	if n, known := p.Referring(of("azurerm_lb.edge"), "azurerm_network_interface", "ip_configuration[].gateway_id", true); n != 1 || !known {
		t.Errorf("%d interfaces name the load balancer, known %t", n, known)
	}
	if _, known := p.Referring(of("aws_vpc.one"), "aws_subnet", "vpc_id", true); known {
		t.Error("a subnet names one of two networks of one id, and the count is said to be known")
	}
}

// A resource whose own attributes tell no Region takes that of what it names,
// or the one Region of its provider configuration.
func TestAStateTellsTheRegionOfAnOlderProvider(t *testing.T) {
	state := func(west string) string {
		return `{"version":4,"resources":[
 {"mode":"managed","type":"aws_vpc","name":"v","provider":"provider[\"registry.terraform.io/hashicorp/aws\"]","instances":[{"attributes":{"id":"vpc-1","arn":"arn:aws:ec2:eu-west-1:1:vpc/vpc-1"}}]},
 {"mode":"managed","type":"aws_subnet","name":"s","provider":"provider[\"registry.terraform.io/hashicorp/aws\"]","instances":[{"attributes":{"id":"subnet-1","vpc_id":"vpc-1"}}]},
 {"mode":"managed","type":"aws_nat_gateway","name":"n","provider":"provider[\"registry.terraform.io/hashicorp/aws\"]","instances":[{"attributes":{"id":"nat-1","subnet_id":"subnet-1"}}]},
 {"mode":"managed","type":"aws_ebs_volume","name":"z","provider":"provider[\"registry.terraform.io/hashicorp/aws\"].west","instances":[{"attributes":{"id":"vol-1","availability_zone":"us-west-2b"}}]},
 ` + west + `
 {"mode":"managed","type":"aws_eip","name":"alone","provider":"provider[\"registry.terraform.io/hashicorp/aws\"].west","instances":[{"attributes":{"id":"eip-1"}}]}]}`
	}
	want := map[string]string{"aws_vpc.v": "eu-west-1", "aws_subnet.s": "eu-west-1", "aws_nat_gateway.n": "eu-west-1", "aws_ebs_volume.z": "us-west-2", "aws_eip.alone": "us-west-2"}
	p := standingOf(t, state(""))
	for _, r := range p.Resources {
		if region, err := p.Region(r); region != want[r.Address] || err != nil {
			t.Errorf("%s is in %q, %v, want %q", r.Address, region, err, want[r.Address])
		}
	}
	// With two Regions under one configuration, as with a region in each
	// resource, neither is the one.
	p = standingOf(t, state(`{"mode":"managed","type":"aws_ebs_volume","name":"y","provider":"provider[\"registry.terraform.io/hashicorp/aws\"].west","instances":[{"attributes":{"id":"vol-2","availability_zone":"us-east-1a"}}]},`))
	alone := p.Resources[len(p.Resources)-1]
	if region, err := p.Region(alone); err == nil || !strings.Contains(err.Error(), "aws_eip.alone") {
		t.Errorf("%s is in %q, %v", alone.Address, region, err)
	}
}

func TestSeveralStatesAreReadAsOne(t *testing.T) {
	network := `{"format_version":"1.0","values":{"root_module":{"resources":[{"address":"aws_vpc.main","mode":"managed","type":"aws_vpc","provider_name":"registry.terraform.io/hashicorp/aws","values":{"id":"vpc-1","region":"eu-west-1"}}]}}}`
	shop := `{"format_version":"1.0","values":{"root_module":{"resources":[{"address":"aws_subnet.main","mode":"managed","type":"aws_subnet","provider_name":"registry.terraform.io/hashicorp/aws","values":{"id":"subnet-1","vpc_id":"vpc-1"}}]}}}`
	p := standingOf(t, network, shop)
	subnet := p.Resources[1]
	if got := p.ReferencedAddress(subnet, "vpc_id", "aws_vpc"); got != "state 0: aws_vpc.main" {
		t.Errorf("the subnet of one state names %q in the other", got)
	}
	if state, inside := p.StateOf(subnet.Address); state != "state 1" || inside != "aws_subnet.main" {
		t.Errorf("%s is of %q, as %q", subnet.Address, state, inside)
	}
	if state, inside := standingOf(t, shop).StateOf("aws_subnet.main"); state != "" || inside != "aws_subnet.main" {
		t.Errorf("one state alone is named %q, with %q in it", state, inside)
	}
}

// What a provider lists in a block and another resource makes is read there
// alone, or its price would count twice.
func TestAStateHoldsWhatIsMadeElsewhereOnce(t *testing.T) {
	text := `{"format_version":"1.0","values":{"root_module":{"resources":[
 {"address":"aws_instance.a","mode":"managed","type":"aws_instance","provider_name":"registry.terraform.io/hashicorp/aws","values":{"id":"i-1","ebs_block_device":[{"volume_id":"vol-own"},{"volume_id":"vol-1"}]}},
 {"address":"aws_ebs_volume.a","mode":"managed","type":"aws_ebs_volume","provider_name":"registry.terraform.io/hashicorp/aws","values":{"id":"vol-1"}},
 {"address":"google_container_cluster.a","mode":"managed","type":"google_container_cluster","provider_name":"registry.terraform.io/hashicorp/google","values":{"id":"projects/p/clusters/a","name":"a","node_pool":[{"name":"default-pool"},{"name":"apart"}]}},
 {"address":"google_container_cluster.b","mode":"managed","type":"google_container_cluster","provider_name":"registry.terraform.io/hashicorp/google","values":{"id":"projects/p/clusters/b","name":"b","node_pool":[{"name":"apart"}]}},
 {"address":"google_container_node_pool.a","mode":"managed","type":"google_container_node_pool","provider_name":"registry.terraform.io/hashicorp/google","values":{"id":"x","name":"apart","cluster":"a"}},
 {"address":"aws_dynamodb_table.t","mode":"managed","type":"aws_dynamodb_table","provider_name":"registry.terraform.io/hashicorp/aws","values":{"id":"t","arn":"arn:aws:dynamodb:eu-west-1:1:table/t","replica":[{"region_name":"us-east-1"},{"region_name":"us-west-2"}]}},
 {"address":"aws_dynamodb_table_replica.t","mode":"managed","type":"aws_dynamodb_table_replica","provider_name":"registry.terraform.io/hashicorp/aws","values":{"id":"t:eu-west-1","arn":"arn:aws:dynamodb:us-east-1:1:table/t","global_table_arn":"arn:aws:dynamodb:eu-west-1:1:table/t"}}]}}}`
	p := standingOf(t, text)
	for address, want := range map[string]struct{ block, left string }{
		"aws_instance.a":             {"ebs_block_device", `[{"volume_id":"vol-own"}]`},
		"google_container_cluster.a": {"node_pool", `[]`},
		"google_container_cluster.b": {"node_pool", `[{"name":"apart"}]`},
		"aws_dynamodb_table.t":       {"replica", `[{"region_name":"us-west-2"}]`},
	} {
		r := p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })]
		value, err := r.After.Get(want.block)
		if err != nil {
			t.Fatal(err)
		}
		if left, _ := json.Marshal(value.Raw); string(left) != want.left {
			t.Errorf("%s holds %s %s, want %s", address, want.block, left, want.left)
		}
	}
}

// A state holds secrets, and an error ends in the log of whoever runs the
// command.
func TestNoErrorOfAStateHoldsAValueOfIt(t *testing.T) {
	for name, one := range map[string]struct{ text, says string }{
		"empty":               {"", "the file is empty"},
		"cut":                 {shownState[:strings.Index(shownState, secret)+4], "as the JSON of a state past byte"},
		"no JSON":             {secret, "as the JSON of a state past byte"},
		"a text":              {`"` + secret + `"`, "as the JSON of a state past byte"},
		"two":                 {shownState + rawStateText, "more than one JSON value"},
		"a shape":             {strings.Replace(shownState, `"mode":"managed"`, `"mode":["`+secret+`"]`, 1), "a shape this release does not read"},
		"a raw shape":         {strings.Replace(rawStateText, `"name":"this"`, `"name":["`+secret+`"]`, 1), "a shape this release does not read"},
		"a number":            {strings.Replace(rawStateText, `"index_key":0`, `"deposed":123456789`, 1), "a shape this release does not read"},
		"another version":     {`{"version":3,"modules":[{"x":"` + secret + `"}]}`, "version 3"},
		"another format":      {`{"format_version":"2.0","values":{"x":"` + secret + `"}}`, "is not 1.x"},
		"encrypted":           {`{"serial":1,"encrypted_data":"` + secret + `","encryption_version":"v0"}`, "tofu show -json"},
		"no version":          {`{"password":"` + secret + `"}`, "states no format_version"},
		"a preview":           {`{"steps":[],"config":{"x":"` + secret + `"}}`, "is no state"},
		"no provider":         {strings.Replace(rawStateText, `"provider":"provider[\"registry.terraform.io/hashicorp/aws\"]"`, `"provider":"`+secret+`"`, 1), "does not say which provider"},
		"before version 0.12": {`{"version":4,"resources":[{"mode":"managed","type":"a_b","name":"c","provider":"provider[\"x/y/z\"]","instances":[{"attributes_flat":{"p":"` + secret + `"}}]}]}`, "before 0.12"},
	} {
		_, err := ParseStates(StateFile{Data: []byte(one.text)})
		switch {
		case err == nil || !strings.Contains(err.Error(), one.says):
			t.Errorf("%s: %v, want it to say %q", name, err, one.says)
		case strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "123456789") || strings.Contains(err.Error(), secret[:4]):
			t.Errorf("%s: the error holds a value of the state: %v", name, err)
		}
	}
}

// A state given where a plan is asked for used to read as a plan of nothing.
func TestAStateIsNoPlan(t *testing.T) {
	if _, err := Parse([]byte(shownState)); err == nil || !strings.Contains(err.Error(), "costroid infra savings") {
		t.Errorf("Parse answered %v of a state", err)
	}
}
