package plan

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// aStep is a step of a preview, with the keys given.
type aStep map[string]any

// urnOf is the name of a resource in the stack shop/dev.
func urnOf(token, name string) string { return "urn:pulumi:dev::shop::" + token + "::" + name }

// stateOf is a resource of a preview, from its inputs as JSON. more has keys
// beside them.
func stateOf(t *testing.T, inputs string, more ...map[string]any) map[string]any {
	t.Helper()
	state := map[string]any{"custom": true}
	if inputs != "" {
		var values map[string]any
		if err := json.Unmarshal([]byte(inputs), &values); err != nil {
			t.Fatal(err)
		}
		state["inputs"] = values
	}
	for _, keys := range more {
		maps.Copy(state, keys)
	}
	return state
}

// aStepOf is a step with the states given, nil for one it does not have.
func aStepOf(op, token, name string, old, now map[string]any) aStep {
	step := aStep{"op": op, "urn": urnOf(token, name)}
	if old != nil {
		step["oldState"] = old
	}
	if now != nil {
		step["newState"] = now
	}
	return step
}

// made is a step that creates a resource.
func made(t *testing.T, token, name, inputs string, more ...map[string]any) aStep {
	t.Helper()
	return aStepOf("create", token, name, nil, stateOf(t, inputs, more...))
}

// needs are the resources a property's value comes from.
func needs(property string, urns ...string) map[string]any {
	return map[string]any{"propertyDependencies": map[string]any{property: urns}}
}

// previewOf writes what pulumi preview --json does of the steps.
func previewOf(t *testing.T, more map[string]any, steps ...aStep) string {
	t.Helper()
	doc := map[string]any{"steps": steps, "duration": 1, "changeSummary": map[string]int{}}
	maps.Copy(doc, more)
	text, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// readPreviews reads a preview and answers its resources by their addresses.
func readPreviews(t *testing.T, texts ...string) (*Plan, map[string]Resource) {
	t.Helper()
	p, err := Parse([]byte(strings.Join(texts, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Resource{}
	for _, r := range p.Resources {
		by[r.Address] = r
	}
	if len(by) != len(p.Resources) {
		t.Fatalf("two resources have one address: %v", slices.Sorted(maps.Keys(by)))
	}
	return p, by
}

const (
	server = "aws:ec2/instance:Instance"
	volume = "aws:ebs/volume:Volume"
)

// waitsFor is what Pulumi writes for a text only the update tells.
const waitsFor = "04da6b54-80e4-46f7-96ec-b56ff0331ba9"

// TestAFileThatIsNoPreviewIsRefused gives the other files Pulumi writes, and
// broken ones. No error quotes the file.
func TestAFileThatIsNoPreviewIsRefused(t *testing.T) {
	const secret = "Hunter2"
	whole := previewOf(t, nil, made(t, server, secret, `{"instanceType": "`+secret+`"}`))
	for name, c := range map[string]struct{ text, want string }{
		"a stack export":      {`{"version": 3, "deployment": {"secret": "` + secret + `"}}`, "pulumi stack export"},
		"a saved plan":        {`{"resourcePlans": {"` + secret + `": {}}, "manifest": {}}`, "--save-plan"},
		"a stream of events":  {`{"sequence": 1, "timestamp": 2, "preludeEvent": {"config": {"a": "` + secret + `"}}}`, "PULUMI_ENABLE_STREAMING_JSON_PREVIEW"},
		"half a file":         {whole[:len(whole)/2], "does not read past byte"},
		"another value after": {whole + ` ["` + secret + `"]`, "a JSON value that is no preview"},
		"another object":      {whole + ` {"` + secret + `": 1}`, "a JSON object that is no preview"},
		"steps of a text":     {`{"steps": "` + secret + `"}`, "a shape this release does not read"},
		"a step of no state":  {previewOf(t, nil, aStepOf("create", server, secret, nil, nil)), "a step with no resource"},
		"a name of another":   {`{"steps": [{"op": "create", "urn": "` + secret + `", "newState": {}}]}`, "a form Pulumi does not have"},
		"a stack twice":       {whole + whole, "one stack twice"},
	} {
		_, err := Parse([]byte(c.text))
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), secret) {
			t.Errorf("%s: %v, want an error with %q", name, err, c.want)
		}
	}
}

// TestAStepThatLacksASideIsNamed gives each operation the state of the other
// side: nothing is read of the resource, and it is named.
func TestAStepThatLacksASideIsNamed(t *testing.T) {
	const records = "azure-native:dns:RecordSet"
	state := stateOf(t, `{"recordType": "A", "relativeRecordSetName": "www"}`)
	for _, token := range []string{server, records} {
		for name, step := range map[string]aStep{
			"create": aStepOf("create", token, "a", state, nil),
			"delete": aStepOf("delete", token, "a", nil, state),
			"update": aStepOf("update", token, "a", nil, state),
		} {
			p, err := Parse([]byte(previewOf(t, nil, step)))
			if err != nil || len(p.Resources) != 1 {
				t.Fatalf("%s of %s: %v", name, token, err)
			}
			// The state would tell which type of Azure's a record is.
			if r := p.Resources[0]; r.Type != records && !strings.HasPrefix(r.Untold, "the preview does not state what it is ") {
				t.Errorf("%s of %s: %q", name, token, r.Untold)
			}
		}
	}
}

// TestTheOperationsOfAPreview reads one volume under each operation: its size
// before the update and after it.
func TestTheOperationsOfAPreview(t *testing.T) {
	const old, now = `{"size": 10}`, `{"size": 20}`
	kept := map[string]any{"retainOnDelete": true}
	for name, c := range map[string]struct {
		steps []aStep
		// want holds, by the address, the sizes before and after.
		want map[string][2]string
	}{
		"create": {[]aStep{aStepOf("create", volume, "v", nil, stateOf(t, now))}, map[string][2]string{"": {"", "20"}}},
		"update": {[]aStep{aStepOf("update", volume, "v", stateOf(t, old), stateOf(t, now))}, map[string][2]string{"": {"10", "20"}}},
		"delete": {[]aStep{aStepOf("delete", volume, "v", stateOf(t, old), nil)}, map[string][2]string{"": {"10", ""}}},
		"same":   {[]aStep{aStepOf("same", volume, "v", stateOf(t, old), stateOf(t, old))}, map[string][2]string{"": {"10", "10"}}},
		"import": {[]aStep{aStepOf("import", volume, "v", nil, stateOf(t, now))}, map[string][2]string{"": {"20", "20"}}},
		"a protected one": {[]aStep{aStepOf("same", volume, "v", stateOf(t, old, map[string]any{"protect": true}), nil)},
			map[string][2]string{"": {"10", "10"}}},
		"replace": {[]aStep{
			aStepOf("delete-replaced", volume, "v", stateOf(t, old), nil),
			aStepOf("replace", volume, "v", stateOf(t, old), stateOf(t, now)),
			aStepOf("create-replacement", volume, "v", stateOf(t, old), stateOf(t, now)),
		}, map[string][2]string{"": {"10", "20"}}},
		"replace and keep": {[]aStep{
			aStepOf("create-replacement", volume, "v", stateOf(t, old, kept), stateOf(t, now, kept)),
			aStepOf("replace", volume, "v", stateOf(t, old, kept), stateOf(t, now, kept)),
			aStepOf("delete-replaced", volume, "v", stateOf(t, old, kept), nil),
		}, map[string][2]string{"": {"", "20"}, " (kept)": {"10", "10"}}},
		"let go of": {[]aStep{aStepOf("delete", volume, "v", stateOf(t, old, kept), nil)}, map[string][2]string{"": {"10", "10"}}},
		// The rest of an update that ended half way.
		"a pending delete": {[]aStep{
			aStepOf("same", volume, "v", stateOf(t, now), stateOf(t, now)),
			aStepOf("delete", volume, "v", stateOf(t, old, map[string]any{"delete": true}), nil),
		}, map[string][2]string{"": {"20", "20"}, " (2)": {"10", ""}}},
		"a refresh first": {[]aStep{
			aStepOf("refresh", volume, "v", stateOf(t, old), stateOf(t, old)),
			aStepOf("update", volume, "v", stateOf(t, old), stateOf(t, now)),
		}, map[string][2]string{"": {"10", "20"}}},
		"read, and not the stack's":      {[]aStep{aStepOf("read", volume, "v", nil, stateOf(t, old))}, map[string][2]string{}},
		"what the stack only lets go of": {[]aStep{aStepOf("discard", volume, "v", stateOf(t, old), nil)}, map[string][2]string{}},
	} {
		_, by := readPreviews(t, previewOf(t, nil, c.steps...))
		got := map[string][2]string{}
		for address, r := range by {
			size := func(o Object) string {
				if o == (Object{}) {
					return ""
				}
				v, _ := o.Get("size")
				return fmt.Sprint(v.Raw)
			}
			got[strings.TrimPrefix(address, "aws:ebs:Volume::v")] = [2]string{size(r.Before), size(r.After)}
		}
		if !maps.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// TestAValueAPreviewDoesNotStateIsNotKnown reads each mark Pulumi writes in
// place of a value.
func TestAValueAPreviewDoesNotStateIsNotKnown(t *testing.T) {
	for _, value := range append([]string{"[secret]"}, unknownValues...) {
		_, by := readPreviews(t, previewOf(t, nil, made(t, server, "web", `{"instanceType": "`+value+`", "rootBlockDevice": {"volumeSize": "`+value+`", "volumeType": "gp3"}}`)))
		r := by["aws:ec2:Instance::web"]
		for path, want := range map[string]State{"instance_type": Unknown, "root_block_device[0].volume_size": Unknown, "root_block_device[0].volume_type": Known} {
			if v, err := r.After.Get(path); err != nil || v.State != want {
				t.Errorf("%s: %s is %v, %v", value, path, v, err)
			}
		}
	}
	// A file, an archive or a value of another kind is an object with a mark.
	_, by := readPreviews(t, previewOf(t, nil, made(t, server, "web", `{"instanceType": {"4dabf18193072939515e22adb298388d": "1b47061264138c4ac30d75fd1eb44270", "value": "x"}}`)))
	if v, err := by["aws:ec2:Instance::web"].After.Get("instance_type"); err != nil || v.State == Known {
		t.Errorf("an object with a signature is read as %v, %v", v, err)
	}
}

// TestAPropertyIsReadUnderTerraformsName reads properties whose names Pulumi
// gives otherwise than by its rule, or whose shape it changes.
func TestAPropertyIsReadUnderTerraformsName(t *testing.T) {
	for _, c := range []struct{ token, inputs, as, path, want string }{
		{server, `{"instanceType": "m7i.large"}`, "aws_instance", "instance_type", "m7i.large"},
		// A list of one is the object itself, and another a plural.
		{server, `{"creditSpecification": {"cpuCredits": "unlimited"}}`, "aws_instance", "credit_specification[0].cpu_credits", "unlimited"},
		{server, `{"ebsBlockDevices": [{"deviceName": "/dev/sdb", "volumeSize": 7}]}`, "aws_instance", "ebs_block_device[0].volume_size", "7"},
		{"aws:rds/instance:Instance", `{"instanceClass": "db.t4g.micro"}`, "aws_db_instance", "instance_class", "db.t4g.micro"},
		{"aws:lb/loadBalancer:LoadBalancer", `{"loadBalancerType": "network"}`, "aws_lb", "load_balancer_type", "network"},
		{"gcp:compute/instance:Instance", `{"bootDisk": {"initializeParams": {"size": 30}}}`, "google_compute_instance", "boot_disk[0].initialize_params[0].size", "30"},
		{"azure:compute/linuxVirtualMachine:LinuxVirtualMachine", `{"osDisk": {"storageAccountType": "Premium_LRS"}}`, "azurerm_linux_virtual_machine", "os_disk[0].storage_account_type", "Premium_LRS"},
		// The short form of a type, as YAML writes it.
		{"aws:ec2:Instance", `{"instanceType": "m7i.large"}`, "aws_instance", "instance_type", "m7i.large"},
	} {
		p, _ := readPreviews(t, previewOf(t, nil, made(t, c.token, "x", c.inputs)))
		r := p.Resources[0]
		if v, err := r.After.Get(c.path); r.Type != c.as || err != nil || v.State != Known || fmt.Sprint(v.Raw) != c.want {
			t.Errorf("%s: %s of %s is %v, %v, want %s of %s", c.token, c.path, r.Type, v, err, c.want, c.as)
		}
	}
}

// TestATypeOfTheCloudsOwnProviders reads a resource of azure-native and one of
// aws-native, whose types are the cloud's.
func TestATypeOfTheCloudsOwnProviders(t *testing.T) {
	_, by := readPreviews(t, previewOf(t, nil,
		made(t, "azure-native:web:AppServicePlan", "plan", `{"location": "West Europe", "sku": {"name": "P1v3", "capacity": 2}, "reserved": true}`),
		made(t, "azure-native:compute/v20240701:Disk", "disk", `{"sku": {"name": "Premium_LRS"}, "diskSizeGB": 64}`),
		made(t, "azure-native:datafactory:IntegrationRuntime", "ssis", `{"properties": {"type": "Managed", "computeProperties": {"nodeSize": "Standard_D4_v3"}, "ssisProperties": {}}}`),
		made(t, "azure-native:hdinsight:Cluster", "spark", `{"properties": {"clusterDefinition": {"kind": "Spark"}, "computeProfile": {"roles": [
			{"name": "workernode", "autoscaleConfiguration": {"capacity": {"minInstanceCount": 2}}}]}}}`),
		made(t, "azure-native:dns:RecordSet", "www", `{"recordType": "A"}`),
		made(t, "azure-native:dns:RecordSet", "later", `{"recordType": "`+waitsFor+`"}`),
		made(t, "aws-native:rds:DbInstance", "db", `{"dbInstanceClass": "db.t4g.micro", "allocatedStorage": "20"}`),
		made(t, "aws-native:dynamodb:GlobalTable", "carts", `{"billingMode": "PAY_PER_REQUEST", "replicas": [{"region": "eu-central-1"}]}`),
		made(t, "aws-native:cloudformation:Stack", "nested", `{"templateUrl": "https://example.com/t.yaml"}`),
	))
	for address, want := range map[string]struct{ as, path, value string }{
		"azure-native:web:AppServicePlan::plan":             {"azurerm_service_plan", "sku_name", "P1v3"},
		"azure-native:compute:Disk::disk":                   {"azurerm_managed_disk", "disk_size_gb", "64"},
		"azure-native:datafactory:IntegrationRuntime::ssis": {"azurerm_data_factory_integration_runtime_azure_ssis", "node_size", "Standard_D4_v3"},
		"azure-native:hdinsight:Cluster::spark":             {"azurerm_hdinsight_spark_cluster", "roles[0].worker_node[0].autoscale[0].capacity[0].min_instance_count", "2"},
		"azure-native:dns:RecordSet::www":                   {"azurerm_dns_a_record", "", ""},
		"aws-native:rds:DbInstance::db":                     {"aws_db_instance", "instance_class", "db.t4g.micro"},
		"aws-native:dynamodb:GlobalTable::carts":            {"aws_dynamodb_table", "billing_mode", "PAY_PER_REQUEST"},
	} {
		r := by[address]
		as := r.Type
		if r.Azure != nil {
			as = r.Azure.As
		}
		if as != want.as {
			t.Errorf("%s is %q, want %s", address, as, want.as)
			continue
		}
		if want.path == "" {
			continue
		}
		if v, err := r.After.Get(want.path); err != nil || v.State != Known || fmt.Sprint(v.Raw) != want.value {
			t.Errorf("%s: %s is %v, %v, want %s", address, want.path, v, err, want.value)
		}
	}
	// The type waits for the update, so nothing tells which it is.
	if r := by["azure-native:dns:RecordSet::later"]; r.Azure != nil || r.Type != "azure-native:dns:RecordSet" {
		t.Errorf("a record set of no type is %+v", r)
	}
	if r := by["aws-native:cloudformation:Stack::nested"]; r.CloudFormation == nil || !strings.Contains(r.CloudFormation.UntoldAfter, "in this CloudFormation stack") {
		t.Errorf("the stack in the program's does not say what is in it is not told: %+v", r.CloudFormation)
	}
}

// TestWhatACloudsOwnProviderFilledInStays reads an update that leaves a
// property as it is. What the provider filled in inside it stays, and is not
// taken out. A property that changes goes to the cloud whole.
func TestWhatACloudsOwnProviderFilledInStays(t *testing.T) {
	filled := map[string]any{"id": "fn", "outputs": map[string]any{"memorySize": 128, "ephemeralStorage": map[string]any{"size": 2048}, "architectures": []any{"arm64"}}}
	for name, c := range map[string]struct {
		before, after string
		size          string
		sizeOut, out  bool
	}{
		"left as it is": {`{"memorySize": 128, "ephemeralStorage": {}}`, `{"memorySize": 256, "ephemeralStorage": {}}`, "2048", false, false},
		"changed":       {`{"memorySize": 128, "ephemeralStorage": {}}`, `{"memorySize": 256, "ephemeralStorage": {"other": 1}}`, "<nil>", true, false},
		"taken out":     {`{"memorySize": 128, "ephemeralStorage": {}, "architectures": ["arm64"]}`, `{"memorySize": 256}`, "<nil>", true, true},
	} {
		_, by := readPreviews(t, previewOf(t, nil, aStepOf("update", "aws-native:lambda:Function", "f", stateOf(t, c.before, filled), stateOf(t, c.after))))
		after := by["aws-native:lambda:Function::f"].After
		size, _ := after.Get("ephemeral_storage[0].size")
		architectures, _ := after.Get("architectures")
		if fmt.Sprint(size.Raw) != c.size || size.TakenOut != c.sizeOut || architectures.TakenOut != c.out {
			t.Errorf("%s: the size is %+v and the architectures %+v", name, size, architectures)
		}
	}
}

// TestTheAddressOfAPulumiResource gives two resources one name under two
// components, two stacks one name, and a name no address can hold.
func TestTheAddressOfAPulumiResource(t *testing.T) {
	inComponent := aStep{"op": "create", "urn": "urn:pulumi:dev::shop::my:web:Service$aws:ec2/instance:Instance::web", "newState": stateOf(t, `{}`)}
	again := aStep{"op": "create", "urn": "urn:pulumi:prod::shop::aws:ec2/instance:Instance::web", "newState": stateOf(t, `{}`)}
	component := aStep{"op": "create", "urn": "urn:pulumi:dev::shop::my:web:Service::site", "newState": map[string]any{"custom": false, "type": "my:web:Service"}}
	one := []aStep{component, inComponent, made(t, server, "web", `{}`), made(t, server, "a\x1b[31mb", `{}`), made(t, "docker-build:index:Image", "app", `{}`)}
	_, by := readPreviews(t, previewOf(t, nil, one...))
	want := []string{"aws:ec2:Instance::(name not printed)", "aws:ec2:Instance::web", "docker-build:index:Image::app", "my:web:Service$aws:ec2:Instance::web"}
	if got := slices.Sorted(maps.Keys(by)); !slices.Equal(got, want) {
		t.Errorf("the addresses are %q, want %q", got, want)
	}
	_, by = readPreviews(t, previewOf(t, nil, one[2]), previewOf(t, nil, again))
	want = []string{"shop/dev/aws:ec2:Instance::web", "shop/prod/aws:ec2:Instance::web"}
	if got := slices.Sorted(maps.Keys(by)); !slices.Equal(got, want) {
		t.Errorf("the addresses of two stacks are %q, want %q", got, want)
	}
}

// TestTheRegionOfAPulumiResource takes it from the resource's own provider,
// from the stack's configuration, and for Google from the zone.
func TestTheRegionOfAPulumiResource(t *testing.T) {
	provider := func(name, kind, inputs string) aStep {
		return made(t, "pulumi:providers:"+kind, name, inputs)
	}
	of := func(kind, name string) map[string]any {
		return map[string]any{"provider": urnOf("pulumi:providers:"+kind, name) + "::" + waitsFor}
	}
	p, by := readPreviews(t, previewOf(t, map[string]any{"config": map[string]any{"aws:region": "eu-north-1", "gcp:project": "p"}},
		provider("far", "aws", `{"region": "eu-west-1"}`),
		provider("default", "aws", `{}`),
		provider("later", "aws", `{"region": "`+waitsFor+`"}`),
		made(t, server, "far", `{}`, of("aws", "far")),
		made(t, server, "near", `{}`, of("aws", "default")),
		made(t, server, "later", `{}`, of("aws", "later")),
		made(t, "gcp:compute/address:Address", "ip", `{}`, of("gcp", "google")),
		// One the update deletes stands after what it made.
		provider("google", "gcp", `{"zone": "europe-west3-a"}`),
	))
	for name, want := range map[string]string{
		"aws:ec2:Instance::far": "eu-west-1", "aws:ec2:Instance::near": "eu-north-1",
		"gcp:compute:Address::ip": "europe-west3",
	} {
		if got, err := p.Region(by[name]); got != want || err != nil {
			t.Errorf("%s is in %q, %v, want %s", name, got, err, want)
		}
	}
	if got, err := p.Region(by["aws:ec2:Instance::later"]); err == nil {
		t.Errorf("a region only the update tells is read as %q", got)
	}
}

// TestAPropertyNamesTheResourceItsValueComesFrom reads references: by the
// preview's own list, by an ID the state holds, and to one that is not there.
func TestAPropertyNamesTheResourceItsValueComesFrom(t *testing.T) {
	web, spare := urnOf(server, "web"), urnOf(server, "spare")
	existing := aStepOf("same", server, "old", stateOf(t, `{"instanceType": "m7i.large"}`, map[string]any{"id": "i-01"}), nil)
	p, by := readPreviews(t, previewOf(t, nil,
		existing,
		made(t, server, "web", `{"instanceType": "m7i.xlarge"}`),
		made(t, server, "spare", `{"instanceType": "m7i.2xlarge"}`),
		made(t, "aws:ec2/eip:Eip", "new", `{"instance": "`+waitsFor+`"}`, needs("instance", web)),
		made(t, "aws:ec2/eip:Eip", "byID", `{"instance": "i-01"}`, needs("instance", urnOf(server, "old"))),
		made(t, "aws:ec2/eip:Eip", "either", `{"instance": "`+waitsFor+`"}`, needs("instance", web, spare)),
		made(t, "aws:ec2/eip:Eip", "elsewhere", `{"instance": "`+waitsFor+`"}`, needs("instance", urnOf(server, "gone"))),
		made(t, "aws:ec2/eip:Eip", "written", `{"instance": "i-99"}`),
	))
	for name, want := range map[string]string{"new": "m7i.xlarge", "byID": "m7i.large", "either": "", "elsewhere": "", "written": ""} {
		found, ok := p.Referenced(by["aws:ec2:Eip::"+name], "instance", "aws_instance")
		got := ""
		if ok {
			v, _ := found.Get("instance_type")
			got = fmt.Sprint(v.Raw)
		}
		if got != want {
			t.Errorf("%s names an instance of type %q, want %q", name, got, want)
		}
	}
}

// TestAChangedResourceKeepsItsID reads the states Pulumi writes with
// no id: the one after an update, and an import's, which has it under another
// name. What refers to the resource by its id still finds it.
func TestAChangedResourceKeepsItsID(t *testing.T) {
	changed := aStepOf("update", server, "changed",
		stateOf(t, `{"instanceType": "m7i.large"}`, map[string]any{"id": "i-01"}), stateOf(t, `{"instanceType": "m7i.xlarge"}`))
	imported := aStepOf("import", server, "imported", nil,
		stateOf(t, `{"instanceType": "m7i.2xlarge"}`, map[string]any{"importID": "i-03"}))
	p, by := readPreviews(t, previewOf(t, nil, changed, imported,
		made(t, "aws:ec2/eip:Eip", "toChanged", `{"instance": "i-01"}`, needs("instance", urnOf(server, "changed"))),
		made(t, "aws:ec2/eip:Eip", "toImported", `{"instance": "i-03"}`, needs("instance", urnOf(server, "imported"))),
	))
	for name, want := range map[string]string{"toChanged": "m7i.xlarge", "toImported": "m7i.2xlarge"} {
		found, ok := p.Referenced(by["aws:ec2:Eip::"+name], "instance", "aws_instance")
		got := ""
		if ok {
			v, _ := found.Get("instance_type")
			got = fmt.Sprint(v.Raw)
		}
		if got != want {
			t.Errorf("%s names an instance of type %q, want %q", name, got, want)
		}
	}
}

// TestAPreviewSaysWhatItLeavesOut counts the resources of a preview written
// without --show-sames, and reads one that ended in an error.
func TestAPreviewSaysWhatItLeavesOut(t *testing.T) {
	p, _ := readPreviews(t, previewOf(t, map[string]any{"changeSummary": map[string]int{"same": 5, "create": 1}}, made(t, server, "web", `{}`)))
	if p.Preview == nil || p.Preview.Unlisted != 5 || p.Partial || p.Errored {
		t.Errorf("a preview with 5 resources unlisted reads as %+v, partial %v", p.Preview, p.Partial)
	}
	p, _ = readPreviews(t, previewOf(t, map[string]any{"diagnostics": []any{map[string]any{"message": "no credential", "severity": "error"}}}))
	if !p.Errored || !p.Partial || len(p.Resources) != 0 {
		t.Errorf("a preview that failed reads as errored %v, partial %v", p.Errored, p.Partial)
	}
	p, _ = readPreviews(t, previewOf(t, map[string]any{"diagnostics": []any{map[string]any{"message": "old", "severity": "warning"}}}, made(t, server, "web", `{}`)))
	if p.Errored || p.Partial {
		t.Error("a warning makes a preview partial")
	}
}

// TestASentenceNamesPulumisOwnNames gives the reasons of the mappings, which
// have Terraform's names, those of the provider the resource is of.
func TestASentenceNamesPulumisOwnNames(t *testing.T) {
	_, by := readPreviews(t, previewOf(t, nil,
		made(t, server, "web", `{"instanceType": "[secret]", "rootBlockDevice": {"volumeSize": "`+waitsFor+`"}}`),
		made(t, "aws-native:rds:DbInstance", "db", `{"dbInstanceClass": "[secret]"}`),
		made(t, "azure-native:web:AppServicePlan", "plan", `{"sku": {"name": "`+waitsFor+`"}}`),
	))
	for _, c := range []struct{ address, sentence, want string }{
		{"aws:ec2:Instance::web", "instance_type is not known until apply", "instanceType is a secret, which a preview does not state"},
		{"aws:ec2:Instance::web", "root_block_device[0].volume_size is not known until apply", "rootBlockDevice.volumeSize is not known until apply"},
		{"aws:ec2:Instance::web", "use an aws_nat_gateway or an aws_db_instance", "use an aws:ec2:NatGateway or an aws:rds:Instance"},
		{"aws-native:rds:DbInstance::db", "instance_class is not known until apply", "dbInstanceClass is a secret, which a preview does not state"},
		{"aws-native:rds:DbInstance::db", "its aws_rds_cluster", "its aws-native:rds:DbCluster"},
		{"azure-native:web:AppServicePlan::plan", "sku_name is not known until apply", "sku.name is not known until apply"},
		{"azure-native:web:AppServicePlan::plan", "its azurerm_mssql_database", "its azure-native:sql:Database"},
		// The keys of the usage file look like attributes.
		{"aws:ec2:Instance::web", "instance_type is not in the usage file", "instance_type is not in the usage file"},
	} {
		if got := by[c.address].Words(c.sentence); got != c.want {
			t.Errorf("%s: %q reads %q, want %q", c.address, c.sentence, got, c.want)
		}
	}
}

// TestAKeyOfTheUsageFileTellsItsPulumiType reads the short form of a type, its
// full one and an address.
func TestAKeyOfTheUsageFileTellsItsPulumiType(t *testing.T) {
	for key, want := range map[string]struct {
		name string
		as   []string
	}{
		"aws:ec2:NatGateway":                   {"aws:ec2:NatGateway", []string{"aws_nat_gateway"}},
		"aws:ec2/natGateway:NatGateway":        {"aws:ec2/natGateway:NatGateway", []string{"aws_nat_gateway"}},
		"aws:ec2:NatGateway::out":              {"aws:ec2:NatGateway", []string{"aws_nat_gateway"}},
		"shop/dev/aws:ec2:NatGateway::out":     {"aws:ec2:NatGateway", []string{"aws_nat_gateway"}},
		"azure-native:web:AppServicePlan":      {"azure-native:web:AppServicePlan", []string{"azurerm_service_plan"}},
		"aws-native:ec2:NatGateway":            {"aws-native:ec2:NatGateway", []string{"aws_nat_gateway"}},
		"gcp:compute:Disk":                     {"gcp:compute:Disk", []string{"google_compute_disk"}},
		"azure-native:trafficmanager:Endpoint": {"azure-native:trafficmanager:Endpoint", []string{"azurerm_traffic_manager_azure_endpoint", "azurerm_traffic_manager_external_endpoint", "azurerm_traffic_manager_nested_endpoint"}},
	} {
		if name, as := WrittenType(key); name != want.name || !slices.Equal(as, want.as) {
			t.Errorf("%q is of %q, priced as %q, want %q and %q", key, name, as, want.name, want.as)
		}
	}
}
