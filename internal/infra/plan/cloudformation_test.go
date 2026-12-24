package plan

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const (
	aStackID     = "arn:aws:cloudformation:eu-central-1:123456789012:stack/%s/00000000-0000-4000-8000-000000000001"
	aChangeSetID = "arn:aws:cloudformation:eu-central-1:123456789012:changeSet/%s/00000000-0000-4000-9000-000000000001"
)

// aChange is one resource of a change set, with the keys given.
type aChange map[string]any

// contextJSON is a context of the properties given as JSON.
func contextJSON(properties string) string { return `{"Properties":` + properties + `}` }

// added is a resource a change set creates.
func added(id, kind, properties string) aChange {
	return aChange{"Action": "Add", "LogicalResourceId": id, "ResourceType": kind, "AfterContext": contextJSON(properties)}
}

// changeSetOf writes what describe-change-set answers for a stack. more has
// keys that take the place of those it would have.
func changeSetOf(t *testing.T, stack string, more map[string]any, changes ...aChange) string {
	t.Helper()
	list := make([]any, len(changes))
	for i, change := range changes {
		list[i] = map[string]any{"Type": "Resource", "ResourceChange": change}
	}
	doc := map[string]any{
		"StackName": stack, "StackId": fmt.Sprintf(aStackID, stack), "ChangeSetId": fmt.Sprintf(aChangeSetID, stack),
		"Status": "CREATE_COMPLETE", "CreationTime": "2026-12-15T12:00:00.000000+00:00", "Changes": list,
	}
	for key, value := range more {
		if doc[key] = value; value == nil {
			delete(doc, key)
		}
	}
	text, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// templateJSON is what get-template answers for a template.
func templateJSON(t *testing.T, template string) string {
	t.Helper()
	text, err := json.Marshal(map[string]any{"TemplateBody": template, "StagesAvailable": []string{"Original", "Processed"}})
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func parsed(t *testing.T, parts ...string) *Plan {
	t.Helper()
	p, err := Parse([]byte(strings.Join(parts, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const anInstance = `{"InstanceType":"m7i.large","ImageId":"ami-1"}`

// TestAFileThatIsNoWholeChangeSetIsRefused reads what a person may hand over
// in place of a change set, and change sets that do not say what the stack
// becomes. Each refusal says what to do, and none repeats a value of the file.
func TestAFileThatIsNoWholeChangeSetIsRefused(t *testing.T) {
	const secret = "Hunter2"
	server := added("Server", "AWS::EC2::Instance", anInstance)
	set := func(more map[string]any, changes ...aChange) string { return changeSetOf(t, "shop", more, changes...) }
	for _, c := range []struct{ name, file, want string }{
		{"a template in YAML", "Parameters:\n  Password: {Default: Hunter2}\nResources:\n  Server: {Type: AWS::EC2::Instance}\n", "is a CloudFormation template with no change set. Give the output of aws cloudformation describe-change-set --include-property-values"},
		{"a template in JSON", `{"Resources": {"Server": {"Type": "AWS::EC2::Instance", "Properties": {"UserData": "Hunter2"}}}}`, "is a CloudFormation template with no change set"},
		{"what get-template answers", templateJSON(t, "Resources: {}"), "is a CloudFormation template with no change set"},
		{"half a change set", set(nil, server)[:200], "it does not read past byte"},
		{"another object after it", set(nil, server) + `{"Password": "Hunter2"}`, "neither the output of aws cloudformation describe-change-set nor of get-template"},
		{"a text after it", set(nil, server) + `"Hunter2"`, "neither a change set nor a template"},
		{"two templates after it", set(nil, server) + templateJSON(t, "Resources: {}") + templateJSON(t, "Resources: {}"), "change set 1 of the file has two templates after it"},
		{"a number for a name", set(map[string]any{"StackName": 7}, server), "a key has a value of another kind"},
		{"no name", set(map[string]any{"StackName": "Hunter2 is it"}, server), "change set 1 of the file names no stack"},
		{"no Region", set(map[string]any{"StackId": "Hunter2"}, server), "states no StackId with a Region"},
		{"one that failed", set(map[string]any{"Status": "FAILED", "StatusReason": "Parameter Password: Hunter2 is too short"}, server), "failed, so it does not say what the stack becomes: its StatusReason says why"},
		{"one that is not ready", set(map[string]any{"Status": "CREATE_IN_PROGRESS"}, server), "is in status CREATE_IN_PROGRESS: describe it again"},
		{"a status of another form", set(map[string]any{"Status": "Hunter2"}, server), "states no status"},
		{"a page of it", set(map[string]any{"NextToken": "Hunter2"}, server), "is one page of several"},
		{"no change", set(nil), "the change set holds no change"},
		{"no change, as AWS says it", set(map[string]any{"Status": "FAILED", "StatusReason": "The submitted information didn't contain changes. Submit different information to create a change set."}), "the change set holds no change"},
		{"no change, as SAM reads it", set(map[string]any{"Status": "FAILED", "StatusReason": "No updates are to be performed."}), "the change set holds no change"},
		{"no property values", set(nil, aChange{"Action": "Add", "LogicalResourceId": "Server", "ResourceType": "AWS::EC2::Instance"}), "states no property of its resources: describe it with --include-property-values"},
		{"the same change set twice", set(nil, server) + set(nil, server), "is in the file twice"},
		{"a resource twice", set(nil, server, server), "lists Server twice"},
		{"a name of another form", set(nil, added("Hunter2!", "AWS::EC2::Instance", anInstance)), "names a resource or a type in a form CloudFormation does not have"},
		{"a type of another form", set(nil, added("Server", "Hunter2", anInstance)), "names a resource or a type in a form CloudFormation does not have"},
		{"properties that do not read", set(nil, aChange{"Action": "Add", "LogicalResourceId": "Server", "ResourceType": "AWS::EC2::Instance", "AfterContext": `{"Properties": {"UserData": "Hunter2`}), "the change set of stack shop: Server states properties that do not read as JSON"},
	} {
		_, err := Parse([]byte(c.file))
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), secret) {
			t.Errorf("%s: %v, want %q in it", c.name, err, c.want)
		}
	}
}

// TestAStackThatStaysBesideOneThatChangesIsLeftOut reads the change sets of an
// application of two stacks, one of which stays as it is.
func TestAStackThatStaysBesideOneThatChangesIsLeftOut(t *testing.T) {
	p := parsed(t,
		changeSetOf(t, "data", map[string]any{"Status": "FAILED", "StatusReason": "The submitted information didn't contain changes."}),
		changeSetOf(t, "shop", nil, added("Server", "AWS::EC2::Instance", anInstance)))
	if got := addressesOf(p); !slices.Equal(got, []string{"shop/Server"}) {
		t.Errorf("the plan holds %q", got)
	}
}

// TestTheActionsOfAChangeSet reads each action, with what becomes of the
// resource before it, as the actions a plan of Terraform states for the same.
func TestTheActionsOfAChangeSet(t *testing.T) {
	const small, large = `{"AllocationId":"a","SubnetId":"b"}`, `{"AllocationId":"a","SubnetId":"c"}`
	for _, c := range []struct {
		action, policy, replacement string
		before, after               string
		want, notes, untold         string
	}{
		{action: "Add", after: small, want: "shop/Nat create"},
		{action: "Remove", policy: "Delete", before: small, want: "shop/Nat delete"},
		{action: "Remove", before: small, want: "shop/Nat delete"},
		{action: "Remove", policy: "Snapshot", before: small, want: "shop/Nat delete", notes: "snapshot"},
		{action: "Remove", policy: "Retain", before: small, want: "shop/Nat no-op", notes: "what stays"},
		{action: "Modify", replacement: "False", before: small, after: large, want: "shop/Nat update"},
		{action: "Modify", replacement: "Conditional", before: small, after: large, want: "shop/Nat update"},
		{action: "Modify", replacement: "True", policy: "ReplaceAndDelete", before: small, after: large, want: "shop/Nat delete create"},
		{action: "Modify", replacement: "True", policy: "ReplaceAndSnapshot", before: small, after: large, want: "shop/Nat delete create", notes: "snapshot"},
		{action: "Modify", replacement: "True", policy: "ReplaceAndRetain", before: small, after: large, want: "shop/Nat create, shop/Nat (kept) no-op", notes: "what stays"},
		{action: "Dynamic", replacement: "Conditional", before: small, after: large, want: "shop/Nat update"},
		{action: "Import", after: small, want: "shop/Nat no-op"},
		{action: "SyncWithActual", after: small, want: "shop/Nat no-op"},
		{action: "Modify", after: small, want: "shop/Nat update", untold: "does not state what it is before the change"},
		{action: "Modify", before: small, want: "shop/Nat update", untold: "does not state what it is after the change"},
		{action: "Dynamic", want: "shop/Nat update", untold: "does not state what it is after the change"},
	} {
		change := aChange{"Action": c.action, "LogicalResourceId": "Nat", "ResourceType": "AWS::EC2::NatGateway", "PolicyAction": c.policy, "Replacement": c.replacement}
		if c.before != "" {
			change["BeforeContext"] = contextJSON(c.before)
		}
		if c.after != "" {
			change["AfterContext"] = contextJSON(c.after)
		}
		p := parsed(t, changeSetOf(t, "shop", nil, change, added("Other", "AWS::SNS::Topic", "{}")))
		var made, notes []string
		untold := ""
		for _, r := range p.Resources {
			if r.Address == "shop/Other" {
				continue
			}
			made = append(made, r.Address+" "+strings.Join(r.Actions, " "))
			for _, note := range r.Body().Notes {
				notes = append(notes, note.Name)
			}
			untold += r.Body().UntoldBefore + r.Body().UntoldAfter
		}
		if got := strings.Join(made, ", "); got != c.want || strings.Join(notes, ", ") != c.notes || (untold == "") != (c.untold == "") || !strings.Contains(untold, c.untold) {
			t.Errorf("%s %s with %s: %s, notes %q, untold %q; want %s, %q, %q", c.action, c.replacement, c.policy, got, notes, untold, c.want, c.notes, c.untold)
		}
	}
}

// TestAPropertyThatWaitsIsNotKnown reads each form in which a change set
// writes a value it does not tell. None of them is left out or zero.
func TestAPropertyThatWaitsIsNotKnown(t *testing.T) {
	for text, want := range map[string]State{
		"{{changeSet:KNOWN_AFTER_APPLY}}":             Unknown,
		"{{resolve:ssm:/shop/instance-type}}":         Unknown,
		"{{resolve:secretsmanager:shop:Secret:type}}": Unknown,
		"****":      Unknown,
		"m7i.large": Known,
	} {
		p := parsed(t, changeSetOf(t, "shop", nil, added("Server", "AWS::EC2::Instance", fmt.Sprintf(`{"InstanceType":%q}`, text))))
		if v, err := p.Resources[0].After.Get("instance_type"); err != nil || v.State != want {
			t.Errorf("%s is %v, %v; want %v", text, v, err, want)
		}
	}
}

// TestTheRegionIsTheStacks reads two stacks of two Regions, and a bucket that
// states none.
func TestTheRegionIsTheStacks(t *testing.T) {
	p := parsed(t,
		changeSetOf(t, "shop", nil, added("Images", "AWS::S3::Bucket", "{}")),
		changeSetOf(t, "edge", map[string]any{"StackId": "arn:aws-us-gov:cloudformation:us-gov-west-1:123456789012:stack/edge/1"}, added("Images", "AWS::S3::Bucket", "{}")))
	for address, want := range map[string]string{"shop/Images": "eu-central-1", "edge/Images": "us-gov-west-1"} {
		if got, err := p.Region(at(t, p, address)); err != nil || got != want {
			t.Errorf("%s is in %q, %v; want %s", address, got, err, want)
		}
	}
}

// namesOf answers the addresses of the resources of a type that an attribute
// of a resource names.
func namesOf(t *testing.T, p *Plan, address, attribute, kind string) []string {
	t.Helper()
	var out []string
	for _, r := range p.Resources {
		if r.Type != kind {
			continue
		}
		for _, ref := range p.references[at(t, p, address).configAddress][attribute] {
			if strings.HasPrefix(ref, r.configAddress+".") {
				out = append(out, r.Address)
			}
		}
	}
	slices.Sort(out)
	return out
}

// TestATemplateTellsWhatANewResourceNames writes a reference in each form a
// template has. The change set states the same for all: a value that only the
// deployment tells.
func TestATemplateTellsWhatANewResourceNames(t *testing.T) {
	set := changeSetOf(t, "shop", nil,
		added("Task", "AWS::ECS::TaskDefinition", `{"Cpu":"256","Memory":"512"}`),
		added("Other", "AWS::ECS::TaskDefinition", `{"Cpu":"512","Memory":"1024"}`),
		added("Web", "AWS::ECS::Service", `{"TaskDefinition":"{{changeSet:KNOWN_AFTER_APPLY}}"}`))
	for form, want := range map[string]string{
		"!Ref Task":                                    "shop/Task",
		"{Ref: Task}":                                  "shop/Task",
		"!GetAtt Task.TaskDefinitionArn":               "shop/Task",
		"!GetAtt [Task, TaskDefinitionArn]":            "shop/Task",
		"{'Fn::GetAtt': [Task, TaskDefinitionArn]}":    "shop/Task",
		"!Sub '${Task}'":                               "shop/Task",
		"!Sub ['${Arn}', {Arn: !Ref Task}]":            "shop/Task",
		"!If [Busy, !Ref Task, !Ref Other]":            "shop/Other shop/Task",
		"!Select [0, [!Ref Task]]":                     "shop/Task",
		"!Join ['', ['arn:', !Ref Task]]":              "shop/Task",
		"!Sub 'web-${AWS::Region}'":                    "",
		"!ImportValue shared-task":                     "",
		"!Ref Missing":                                 "",
		"arn:aws:ecs:eu-central-1:1:task-definition/x": "",
	} {
		template := "Resources:\n  Web:\n    Properties:\n      TaskDefinition: " + form + "\n"
		p := parsed(t, set, templateJSON(t, template))
		if got := strings.Join(namesOf(t, p, "shop/Web", "task_definition", "aws_ecs_task_definition"), " "); got != want {
			t.Errorf("%s names %q, want %q", form, got, want)
		}
		if len(p.Stacks.Untold) != 0 {
			t.Errorf("%s: the stacks %q are said to have no template", form, p.Stacks.Untold)
		}
	}
	p := parsed(t, set)
	if got := namesOf(t, p, "shop/Web", "task_definition", "aws_ecs_task_definition"); got != nil || !slices.Equal(p.Stacks.Untold, []string{"shop"}) {
		t.Errorf("with no template the service names %q, and the stacks said to have none are %q", got, p.Stacks.Untold)
	}
}

// TestAPhysicalIDTellsWhatAResourceNames changes a service whose task is there
// already, which a change set states by its ARN.
func TestAPhysicalIDTellsWhatAResourceNames(t *testing.T) {
	const arn = "arn:aws:ecs:eu-central-1:123456789012:task-definition/web:7"
	service := contextJSON(fmt.Sprintf(`{"TaskDefinition":%q}`, arn))
	p := parsed(t, changeSetOf(t, "shop", nil,
		aChange{"Action": "Modify", "LogicalResourceId": "Task", "PhysicalResourceId": arn, "ResourceType": "AWS::ECS::TaskDefinition", "BeforeContext": contextJSON("{}"), "AfterContext": contextJSON("{}")},
		aChange{"Action": "Modify", "LogicalResourceId": "Web", "PhysicalResourceId": "web", "ResourceType": "AWS::ECS::Service", "BeforeContext": service, "AfterContext": service}))
	if got := namesOf(t, p, "shop/Web", "task_definition", "aws_ecs_task_definition"); !slices.Equal(got, []string{"shop/Task"}) {
		t.Errorf("the service names %q", got)
	}
}

// TestAResourceThatStaysTellsThoseThatReferToIt reads a service, whose change
// alone the change set lists, with the task it runs, which only the template
// states. The task is in the plan for the service and is no resource of it.
func TestAResourceThatStaysTellsThoseThatReferToIt(t *testing.T) {
	service := contextJSON(`{"TaskDefinition":"arn:aws:ecs:eu-central-1:123456789012:task-definition/web:7"}`)
	web := aChange{"Action": "Modify", "LogicalResourceId": "Web", "PhysicalResourceId": "web", "ResourceType": "AWS::ECS::Service", "BeforeContext": service, "AfterContext": service}
	parameters := map[string]any{"Parameters": []any{
		map[string]any{"ParameterKey": "Cpu", "ParameterValue": "512"},
		map[string]any{"ParameterKey": "Stored", "ParameterValue": "/site/cpu", "ResolvedValue": "2048"},
		map[string]any{"ParameterKey": "Hidden", "ParameterValue": "****"},
	}}
	for name, c := range map[string]struct{ task, resources, cpu string }{
		"a number":                        {"{Cpu: 256}", "Task: %s", "256"},
		"a parameter":                     {"{Cpu: !Ref Cpu}", "Task: %s", "512"},
		"a parameter kept in a store":     {"{Cpu: !Ref Stored}", "Task: %s", "2048"},
		"a parameter that is not shown":   {"{Cpu: !Ref Hidden}", "Task: %s", "unknown"},
		"a parameter of no value":         {"{Cpu: !Ref Missing}", "Task: %s", "unknown"},
		"a value that takes working out":  {"{Cpu: !Select [0, [512, 256]]}", "Task: %s", "unknown"},
		"the choice of a condition":       {"{Cpu: !If [Large, 1024, 256]}", "Task: %s", "1024"},
		"a choice of nothing":             {"{Cpu: !If [Large, !Ref 'AWS::NoValue', 256]}", "Task: %s", "none"},
		"a condition nobody tells":        {"{Cpu: !If [Secret, 512, 256]}", "Task: %s", "unknown"},
		"a condition of no such name":     {"{Cpu: !If [Busy, 512, 256]}", "Task: %s", "unknown"},
		"a mapping":                       {"{Cpu: !FindInMap [Sizes, !Ref 'AWS::Region', Cpu]}", "Task: %s", "4096"},
		"a mapping by a hidden name":      {"{Cpu: !FindInMap [Sizes, !Ref Hidden, Cpu]}", "Task: %s", "unknown"},
		"a type that is not read":         {"{Cpu: 256}", "Task: {Type: 'Custom::Task', Properties: {Cpu: 256}}\n  Spare: %s", "none"},
		"a resource the template has not": {"{Cpu: 256}", "Spare: %s", "none"},
	} {
		t.Run(name, func(t *testing.T) {
			template := "Conditions: {Large: !Equals [!Ref Cpu, 512], Secret: !Equals [!Ref Hidden, yes]}\nMappings: {Sizes: {eu-central-1: {Cpu: 4096}}}\n" +
				"Resources:\n  Web: {Type: 'AWS::ECS::Service', Properties: {TaskDefinition: !Ref Task}}\n  " +
				fmt.Sprintf(c.resources, "{Type: 'AWS::ECS::TaskDefinition', Properties: "+c.task+"}") + "\n"
			p := parsed(t, changeSetOf(t, "shop", parameters, web), templateJSON(t, template))
			if len(p.Resources) != 1 || p.Stacks.Whole() {
				t.Errorf("the plan has %d resources, want the one that changes, and is whole %t", len(p.Resources), p.Stacks.Whole())
			}
			got := "none"
			if task, ok := p.Referenced(at(t, p, "shop/Web"), "task_definition", "aws_ecs_task_definition"); ok {
				switch v, _ := task.property("cpu"); v.State {
				case Known:
					got = fmt.Sprint(v.Raw)
				case Unknown:
					got = "unknown"
				}
			}
			if got != c.cpu {
				t.Errorf("the service's task has cpu %s, want %s", got, c.cpu)
			}
		})
	}
}

// TestAResourceBehindAConditionGivesWayToOneThatChanges has a service choose
// between two tasks. Of the one that the change set does not list nobody knows
// whether the stack has it.
func TestAResourceBehindAConditionGivesWayToOneThatChanges(t *testing.T) {
	const task = "{Type: 'AWS::ECS::TaskDefinition', Properties: {Cpu: 256}}"
	template := templateJSON(t, "Resources:\n  Web: {Type: 'AWS::ECS::Service', Properties: {TaskDefinition: !If [Busy, !Ref New, !Ref Old]}}\n  New: "+task+"\n  Old: "+task+"\n")
	web := added("Web", "AWS::ECS::Service", `{"TaskDefinition":"{{changeSet:KNOWN_AFTER_APPLY}}"}`)
	names := func(p *Plan) string {
		return p.ReferencedAddress(at(t, p, "shop/Web"), "task_definition", "aws_ecs_task_definition")
	}
	if got := names(parsed(t, changeSetOf(t, "shop", nil, web, added("New", "AWS::ECS::TaskDefinition", `{"Cpu":"512"}`)), template)); got != "shop/New" {
		t.Errorf("the service names %q, want the task that is new", got)
	}
	if got := names(parsed(t, changeSetOf(t, "shop", nil, web), template)); got != "" {
		t.Errorf("the service names %q, and nobody knows which of the two it is", got)
	}
}

// TestWhatElseRefersToAResourceThatStaysIsNotKnown asks for the instances of a
// cluster that stays: a change set lists none of those that stay with it.
func TestWhatElseRefersToAResourceThatStaysIsNotKnown(t *testing.T) {
	template := templateJSON(t, "Resources:\n  Reader: {Type: 'AWS::RDS::DBInstance', Properties: {DBClusterIdentifier: !Ref Data}}\n  Data: {Type: 'AWS::RDS::DBCluster', Properties: {Engine: aurora-mysql}}\n")
	p := parsed(t, changeSetOf(t, "shop", nil, added("Reader", "AWS::RDS::DBInstance", `{"Engine":"aurora-mysql","DBClusterIdentifier":"data"}`)), template)
	reader := at(t, p, "shop/Reader")
	if got := p.ReferencedAddress(reader, "cluster_identifier", "aws_rds_cluster"); got != "shop/Data" {
		t.Fatalf("the instance names %q", got)
	}
	if found, known := p.ReferencedReferrers(reader, "cluster_identifier", "aws_rds_cluster", reader.Type, "cluster_identifier"); known {
		t.Errorf("the cluster is said to have %d instances", len(found))
	}
}

// TestAReferenceGoesThroughNestedStacks passes a resource of a stack to one
// nested in it as a parameter, and one of the nested stack out as an output.
func TestAReferenceGoesThroughNestedStacks(t *testing.T) {
	const later = `"{{changeSet:KNOWN_AFTER_APPLY}}"`
	nested := added("Tasks", nestedStack, `{"TemplateURL":"https://templates.example/tasks.yaml"}`)
	nested["ChangeSetId"] = fmt.Sprintf(aChangeSetID, "shop-Tasks-1")
	parent := changeSetOf(t, "shop", nil, nested,
		added("Task", "AWS::ECS::TaskDefinition", "{}"),
		added("Outer", "AWS::ECS::Service", `{"TaskDefinition":`+later+`}`))
	child := changeSetOf(t, "shop-Tasks-1", nil,
		added("Task", "AWS::ECS::TaskDefinition", "{}"),
		added("Inner", "AWS::ECS::Service", `{"TaskDefinition":`+later+`}`))
	p := parsed(t,
		parent, templateJSON(t, "Resources:\n  Tasks: {Properties: {Parameters: {Task: !Ref Task}}}\n  Outer: {Properties: {TaskDefinition: !GetAtt Tasks.Outputs.Arn}}\n"),
		child, templateJSON(t, "Parameters: {Task: {Type: String}}\nResources:\n  Inner: {Properties: {TaskDefinition: !Ref Task}}\nOutputs: {Arn: {Value: !Ref Task}}\n"))
	if got := addressesOf(p); !slices.Equal(got, []string{"shop/Outer", "shop/Task", "shop/Tasks", "shop/Tasks/Inner", "shop/Tasks/Task"}) {
		t.Errorf("the plan holds %q", got)
	}
	// The parameter Task of the nested stack has the name of a resource in it,
	// which no template of AWS's may have: the resource wins.
	for from, want := range map[string]string{"shop/Tasks/Inner": "shop/Tasks/Task", "shop/Outer": "shop/Tasks/Task"} {
		if got := namesOf(t, p, from, "task_definition", "aws_ecs_task_definition"); !slices.Equal(got, []string{want}) {
			t.Errorf("%s names %q, want %s", from, got, want)
		}
	}
}

// TestANestedStackThatIsNotToldIsNamed reads nested stacks whose own change
// sets are not asked for, or not in the file.
func TestANestedStackThatIsNotToldIsNamed(t *testing.T) {
	for _, c := range []struct {
		action, id, want string
	}{
		{"Add", "", "create it with --include-nested-stacks"},
		{"Add", fmt.Sprintf(aChangeSetID, "elsewhere"), "describe it too, with --include-property-values"},
		{"Modify", "", "create it with --include-nested-stacks"},
		{"Remove", "", "create it with --include-nested-stacks"},
	} {
		change := aChange{"Action": c.action, "LogicalResourceId": "Jobs", "ResourceType": nestedStack, "BeforeContext": contextJSON("{}"), "AfterContext": contextJSON("{}")}
		if c.id != "" {
			change["ChangeSetId"] = c.id
		}
		p := parsed(t, changeSetOf(t, "shop", nil, change))
		if body := p.Resources[0].Body(); !strings.Contains(body.UntoldBefore+body.UntoldAfter, c.want) {
			t.Errorf("%s: %q%q, want %q", c.action, body.UntoldBefore, body.UntoldAfter, c.want)
		}
	}
}

// TestStacksThatNestEachOtherAreRefused reads two change sets that name each
// other, which would have no first one.
func TestStacksThatNestEachOtherAreRefused(t *testing.T) {
	nest := func(name, other string) string {
		change := added("Next", nestedStack, "{}")
		change["ChangeSetId"] = fmt.Sprintf(aChangeSetID, other)
		return changeSetOf(t, name, nil, change)
	}
	if _, err := Parse([]byte(nest("a", "b") + nest("b", "a"))); err == nil || !strings.Contains(err.Error(), "without end") {
		t.Errorf("two stacks nested in each other: %v", err)
	}
}

// TestTheShortFormsOfATemplateAreWrittenOut reads YAML as CloudFormation does.
func TestTheShortFormsOfATemplateAreWrittenOut(t *testing.T) {
	var node yaml.Node
	if err := yaml.Unmarshal([]byte("a: !Ref B\nb: !GetAtt C.Arn\nc: !If [D, 1, !Ref AWS::NoValue]\nd: !Condition E\ne: !!str 5\n"), &node); err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(ofYAML(node.Content[0], 0, plain))
	if want := `{"a":{"Ref":"B"},"b":{"Fn::GetAtt":"C.Arn"},"c":{"Fn::If":["D","1",{"Ref":"AWS::NoValue"}]},"d":{"Condition":"E"},"e":"5"}`; err != nil || string(got) != want {
		t.Errorf("the template reads as %s, want %s (%v)", got, want, err)
	}
}

// TestTheSettingsOfAChangeSet reads properties with the keys of a setting that
// the types of Azure have no use for.
func TestTheSettingsOfAChangeSet(t *testing.T) {
	const file = `schema: costroid.cloudformation/v1
types:
  AWS::Shop::Thing:
    as: aws_thing
    settings:
      count: {from: Count, later: true, new: 1}
      size: {from: Size, later: true}
      level: {from: Level}
      goes_to: {which: {bucket: [Bucket, BigBucket], queue: Queue}, default: nowhere}
      routes: {from: Routes, by_key: true, items: {metered: Metered}}
      disks: {from: Disks, later: true, items: {size: Size}}
`
	types, err := readTypes([]byte(file), "types.yaml", cloudFormationSchema, cloudFormationType, "aws_")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, properties, action, value, unknown string }{
		{"a new one", `{}`, "create", `{"count":1,"goes_to":"nowhere","level":null,"routes":[]}`, `{"disks":true,"routes":[],"size":true}`},
		{"one that is there", `{}`, "update", `{"goes_to":"nowhere","level":null,"routes":[]}`, `{"count":true,"disks":true,"routes":[],"size":true}`},
		{"each stated", `{"Count":3,"Size":4,"Level":"x","BigBucket":{},"Routes":{"b":{"Metered":true},"a":{"Metered":false}},"Disks":[{"Size":5}]}`, "create",
			`{"count":3,"disks":[{"size":5}],"goes_to":"bucket","level":"x","routes":[{"metered":false},{"metered":true}],"size":4}`, `{"disks":[{}],"routes":[{},{}]}`},
		{"one that waits", `{"Queue":"{{changeSet:KNOWN_AFTER_APPLY}}","Routes":{"a":{"Metered":"{{changeSet:KNOWN_AFTER_APPLY}}"}}}`, "create",
			`{"count":1,"goes_to":"queue","level":null,"routes":[{}]}`, `{"disks":true,"routes":[{"metered":true}],"size":true}`},
	} {
		side, err := contextOf(contextJSON(c.properties))
		if err != nil {
			t.Fatal(err)
		}
		r := &Resource{Actions: []string{c.action}, CloudFormation: &CloudFormation{Body: Body{at: map[string]string{}}}}
		(&stacks{}).translate(r, types["aws::shop::thing"], &changeSet{}, stackChange{}, side.properties, side.properties, propertiesOf)
		value, _ := json.Marshal(r.After.value)
		unknown, _ := json.Marshal(r.After.unknown)
		if string(value) != c.value || string(unknown) != c.unknown {
			t.Errorf("%s reads as\n%s\n%s\nwant\n%s\n%s", c.name, value, unknown, c.value, c.unknown)
		}
	}
}

// TestAPropertyTheChangeTakesOutIsSaid reads which attributes lose the value
// they had. A default that stands in the place of one does not hide it.
func TestAPropertyTheChangeTakesOutIsSaid(t *testing.T) {
	const file = `schema: costroid.cloudformation/v1
types:
  AWS::Shop::Thing:
    as: aws_thing
    settings:
      level: {from: Level}
      count: {from: Count, default: 1}
      size: {from: Size, later: true}
      goes_to: {which: {bucket: Bucket, queue: Queue}, default: nowhere}
      disks: {from: Disks, items: {size: Size, kind: {from: Kind, default: slow}}}
`
	types, err := readTypes([]byte(file), "types.yaml", cloudFormationSchema, cloudFormationType, "aws_")
	if err != nil {
		t.Fatal(err)
	}
	const all = `{"Level":"x","Count":3,"Size":4,"Bucket":"b","Disks":[{"Size":5,"Kind":"fast"}]}`
	paths := []string{"level", "count", "size", "goes_to", "disks", "disks[0].size", "disks[0].kind"}
	for name, c := range map[string]struct {
		before, after string
		actions       []string
		want          []string
	}{
		"nothing":            {all, all, []string{"update"}, nil},
		"every property":     {all, `{}`, []string{"update"}, paths},
		"a replacement":      {all, `{}`, []string{"delete", "create"}, nil},
		"one that changes":   {all, `{"Level":"y","Count":2,"Size":5,"Queue":"q","Disks":[{"Size":6,"Kind":"slow"}]}`, []string{"update"}, []string{"goes_to"}},
		"a part of a block":  {all, `{"Level":"x","Count":3,"Size":4,"Bucket":"b","Disks":[{"Size":5}]}`, []string{"update"}, []string{"disks[0].kind"}},
		"one of two blocks":  {`{"Disks":[{"Size":5,"Kind":"fast"},{"Size":6}]}`, `{"Disks":[{"Size":6}]}`, []string{"update"}, nil},
		"one that waits":     {`{"Level":"x"}`, `{"Level":"{{changeSet:KNOWN_AFTER_APPLY}}"}`, []string{"update"}, nil},
		"one never stated":   {`{}`, `{}`, []string{"update"}, nil},
		"one that is stated": {`{}`, all, []string{"update"}, nil},
	} {
		sides := [2]Object{}
		for n, properties := range []string{c.before, c.after} {
			side, err := contextOf(contextJSON(properties))
			if err != nil {
				t.Fatal(err)
			}
			sides[n] = side.properties
		}
		r := &Resource{Actions: c.actions, CloudFormation: &CloudFormation{Body: Body{at: map[string]string{}}}}
		(&stacks{}).translate(r, types["aws::shop::thing"], &changeSet{}, stackChange{}, sides[0], sides[1], propertiesOf)
		var got []string
		for _, path := range paths {
			if v, err := r.After.Get(path); err != nil {
				t.Fatal(err)
			} else if v.TakenOut {
				got = append(got, path)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: the change takes out %v, want %v", name, got, c.want)
		}
		offered, err := r.After.With("count", int64(7))
		if err != nil {
			t.Fatal(err)
		}
		if v, _ := offered.Get("count"); v.TakenOut {
			t.Errorf("%s: a count that is offered is taken out", name)
		}
	}
}

// TestAnAttributeIsNamedByItsProperty names the property that states an
// attribute, and the one that would where the template has none.
func TestAnAttributeIsNamedByItsProperty(t *testing.T) {
	p := parsed(t, changeSetOf(t, "shop", nil, added("Server", "AWS::EC2::Instance", anInstance)))
	body := p.Resources[0].Body()
	for attribute, want := range map[string]string{
		"instance_type":                    "Properties.InstanceType",
		"root_block_device[0].volume_type": "Properties.BlockDeviceMappings.Ebs.VolumeType",
		"no_such_attribute":                "",
	} {
		if got := body.Property(attribute); got != want {
			t.Errorf("%s is %q, want %q", attribute, got, want)
		}
	}
}

// TestAPartOfAResourceIsOneOfItsOwn reads a bucket whose parts Terraform makes
// as resources, before and after a change of them.
func TestAPartOfAResourceIsOneOfItsOwn(t *testing.T) {
	inventory := func(ids ...string) string {
		var list []string
		for _, id := range ids {
			list = append(list, fmt.Sprintf(`{"Id":%q,"Enabled":"true"}`, id))
		}
		return contextJSON(`{"InventoryConfigurations":[` + strings.Join(list, ",") + `]}`)
	}
	p := parsed(t, changeSetOf(t, "shop", nil,
		aChange{"Action": "Modify", "LogicalResourceId": "More", "ResourceType": "AWS::S3::Bucket", "BeforeContext": inventory("a"), "AfterContext": inventory("a", "b")},
		aChange{"Action": "Modify", "LogicalResourceId": "Fewer", "ResourceType": "AWS::S3::Bucket", "BeforeContext": inventory("a", "b"), "AfterContext": inventory("a")},
		aChange{"Action": "Remove", "LogicalResourceId": "Gone", "ResourceType": "AWS::S3::Bucket", "BeforeContext": inventory("a")}))
	got := map[string]string{}
	for _, r := range p.Resources {
		if r.Type == "aws_s3_bucket_inventory" {
			got[r.Address] = strings.Join(r.Actions, " ")
		}
	}
	want := map[string]string{
		"shop/More.InventoryConfigurations[0]": "update", "shop/More.InventoryConfigurations[1]": "create",
		"shop/Fewer.InventoryConfigurations[0]": "update", "shop/Fewer.InventoryConfigurations[1]": "delete",
		"shop/Gone.InventoryConfigurations[0]": "delete",
	}
	if !maps.Equal(got, want) {
		t.Errorf("the parts are %v, want %v", got, want)
	}
}

// TestAWhatIfOrAPlanIsNoChangeSet reads the first key that tells the forms
// apart.
func TestAWhatIfOrAPlanIsNoChangeSet(t *testing.T) {
	for file, want := range map[string]bool{
		`{"status": "Succeeded", "changes": []}`:              false,
		`{"format_version": "1.2", "StackId": "x"}`:           false,
		`{"resource_changes": [], "Changes": []}`:             false,
		`{"Status": "x", "Changes": []}`:                      true,
		`{"ResponseMetadata": {}, "StackId": "x"}`:            true,
		`{"AWSTemplateFormatVersion": "2010-09-09"}`:          true,
		"---\n# A stack.\nAWSTemplateFormatVersion: 2010\n":   true,
		"Transform: AWS::Serverless-2016-10-31\nResources:\n": true,
		`{"$schema": "x", "resources": []}`:                   false,
		"":                                                    false,
		"resource \"aws_eip\" \"a\" {}\n":                     false,
	} {
		if got := ofCloudFormation([]byte(file)); got != want {
			t.Errorf("%q is of CloudFormation: %v, want %v", file, got, want)
		}
	}
}

// TestASentenceNamesCloudFormationsOwnNames reads what a mapping says, in the
// aws provider's names, as a team that writes templates knows it.
func TestASentenceNamesCloudFormationsOwnNames(t *testing.T) {
	p := parsed(t, changeSetOf(t, "shop", nil,
		added("Server", "AWS::EC2::Instance", anInstance),
		added("Table", "AWS::DynamoDB::GlobalTable", contextJSON("{}"))))
	for _, c := range []struct{ said, wants string }{
		{"instance_type is not set, so it is not known", "Properties.InstanceType is not set, so it is not known"},
		{"it is priced on an aws_autoscaling_group or an aws_of_no_table", "it is priced on an AWS::AutoScaling::AutoScalingGroup or an aws_of_no_table"},
		{"multi_az of the aws_db_instance that db_name refers to is not set, so multi_az defaulted to false",
			"Properties.MultiAZ of the AWS::RDS::DBInstance that db_name refers to is not set, so Properties.MultiAZ defaulted to false"},
		{"instance_type is from the usage file", "instance_type is from the usage file"},
		{"it is priced on the aws_dynamodb_table", "it is priced on the AWS::DynamoDB::Table"},
	} {
		if says := p.Resources[0].Words(c.said); says != c.wants {
			t.Errorf("%q is said as\n%q, want\n%q", c.said, says, c.wants)
		}
	}
}

// TestAChangeSetIsWholeOnlyWhenItListsEveryResourceOfItsTemplate tells the
// change set of a new stack, whose month is the stack's, from one of a stack
// that runs. Where the file cannot tell, it is not whole.
func TestAChangeSetIsWholeOnlyWhenItListsEveryResourceOfItsTemplate(t *testing.T) {
	server := added("Server", "AWS::EC2::Instance", anInstance)
	jobs := added("Jobs", "AWS::CloudFormation::Stack", `{"TemplateURL":"https://example.com/jobs.yaml"}`)
	set := changeSetOf(t, "shop", nil, server)
	const both = "Resources:\n  Server: {Type: AWS::EC2::Instance}\n  Data: {Type: AWS::S3::Bucket}"
	for name, c := range map[string]struct {
		parts []string
		whole bool
	}{
		"every resource":            {[]string{set, templateJSON(t, "Resources:\n  Server: {Type: AWS::EC2::Instance}")}, true},
		"one that stays as it is":   {[]string{set, templateJSON(t, both)}, false},
		"every resource, of two":    {[]string{changeSetOf(t, "shop", nil, server, added("Data", "AWS::S3::Bucket", `{"BucketName":"a"}`)), templateJSON(t, both)}, true},
		"no template":               {[]string{set}, false},
		"what a macro makes":        {[]string{set, templateJSON(t, "Transform: AWS::Serverless-2016-10-31\nResources:\n  Server: {Type: AWS::EC2::Instance}")}, false},
		"a nested stack untold":     {[]string{changeSetOf(t, "shop", nil, server, jobs), templateJSON(t, "Resources:\n  Server: {Type: AWS::EC2::Instance}\n  Jobs: {Type: AWS::CloudFormation::Stack}")}, false},
		"beside one that is not":    {[]string{set, templateJSON(t, "Resources:\n  Server: {Type: AWS::EC2::Instance}"), changeSetOf(t, "site", nil, server)}, false},
		"a template of no resource": {[]string{set, templateJSON(t, "Resources: {}")}, false},
	} {
		if p := parsed(t, c.parts...); p.Stacks == nil || p.Stacks.Whole() != c.whole {
			t.Errorf("%s: %+v, want whole %t", name, p.Stacks, c.whole)
		}
	}
}

// TestAResourceThatAConditionLeavesOutIsNotMissed has a new stack whose
// template holds a server and, behind a condition, a bucket that the change set
// does not list. The change set is whole where its values show the condition to
// fail, and only there.
func TestAResourceThatAConditionLeavesOutIsNotMissed(t *testing.T) {
	parameters := map[string]any{"Parameters": []any{
		map[string]any{"ParameterKey": "Stage", "ParameterValue": "test"},
		map[string]any{"ParameterKey": "Certificate", "ParameterValue": ""},
		map[string]any{"ParameterKey": "Stored", "ParameterValue": "/shop/stage", "ResolvedValue": "live"},
		map[string]any{"ParameterKey": "Unread", "ParameterValue": "/shop/stage"},
		map[string]any{"ParameterKey": "Secret", "ParameterValue": "****"},
		map[string]any{"ParameterKey": "Unstated"},
		map[string]any{"ParameterKey": "Names", "ParameterValue": "live,test"},
		map[string]any{"ParameterKey": "Kept", "ParameterValue": "true"},
		map[string]any{"ParameterKey": "Release", "ParameterValue": "1.1"},
		map[string]any{"ParameterKey": "Later", "ParameterValue": "{{IntrinsicFunction:shop/Later}}"},
	}}
	set := changeSetOf(t, "shop", parameters, added("Server", "AWS::EC2::Instance", anInstance))
	const live = "!Equals [!Ref Stage, live]"
	for condition, fails := range map[string]bool{
		live:                                                            true,
		"!Equals [!Ref Stage, test]":                                    false,
		"!Not [!Equals [!Ref Stage, test]]":                             true,
		"!Not [!Equals [!Ref Certificate, '']]":                         true,
		"!Equals [!Ref Stored, live]":                                   false,
		"!Equals [!Ref Stored, test]":                                   true,
		"!Equals [!Ref Unread, live]":                                   false,
		"!Equals [!Ref Secret, live]":                                   false,
		"!Equals [!Ref Unstated, live]":                                 false,
		"!Equals [!Ref Missing, live]":                                  false,
		"!Equals [!Ref Names, live]":                                    false,
		"!Equals [!Sub '${Stage}', live]":                               false,
		"!Equals [!Ref 'AWS::Region', us-east-1]":                       true,
		"!Equals [!Ref 'AWS::AccountId', '999999999999']":               true,
		"!Equals [!Ref 'AWS::Partition', aws-cn]":                       true,
		"!Equals [!Ref 'AWS::StackName', shop]":                         false,
		"!Equals [!FindInMap [Kept, !Ref Stage, Data], 'yes']":          true,
		"!And [" + live + ", !Equals [!Ref Secret, live]]":              true,
		"!And [!Equals [!Ref Secret, live], !Equals [test, test]]":      false,
		"!Or [" + live + ", !Equals [!Ref Stage, next]]":                true,
		"!Or [" + live + ", !Equals [!Ref Secret, live]]":               false,
		"!Or [!Condition Live, !Equals [!Ref Stage, next]]":             true,
		"!Not [!Condition Data]":                                        false,
		"{'Fn::Equals': [!Ref Stage]}":                                  false,
		"{'Fn::Equals': [!Ref Stage, live], 'Fn::Not': [" + live + "]}": false,
		"live": false,
		// CloudFormation reads yes and True without quotes as true.
		"!Equals [!Ref Kept, yes]":                                 false,
		"!Equals [!Ref Kept, True]":                                false,
		"!Equals [!Ref Kept, 'yes']":                               true,
		"!Equals [!Ref Kept, Off]":                                 true,
		"!Equals [!Ref Kept, y]":                                   false,
		"!Equals [!FindInMap [Kept, !Ref Stage, Kept], !Ref Kept]": false,
		"!Equals [!FindInMap [Kept, !Ref Stage, Kept], 'no']":      true,
		"!Equals [!Ref Release, 1.10]":                             false,
		"!Equals [!Ref Release, '1.10']":                           true,
		"!Equals [!Ref Release, 1.2]":                              true,
		"!Equals [!Ref Release, 012]":                              false,
		"!Equals [!Ref Release, 12:30]":                            false,
		"!Equals [!Ref Release, 1_000]":                            false,
		"!Equals [!Ref Release, 1000]":                             true,
		"!Equals [!Ref Release, ]":                                 false,
		"!Equals [!FindInMap [Kept, !Ref Stage, Port], '10']":      false,
		"!Equals [!Ref Later, live]":                               false,
		"!Equals ['{{resolve:ssm:Stage}}', live]":                  false,
	} {
		template := "Conditions:\n  Live: " + live + "\n  Data: " + condition + "\nMappings: {Kept: {test: {Data: 'no', Kept: yes, Port: 012}}}\n" +
			"Parameters: {Unread: {Type: 'AWS::SSM::Parameter::Value<String>'}, Names: {Type: CommaDelimitedList}}\n" +
			"Resources:\n  Server: {Type: AWS::EC2::Instance}\n  Files: {Type: AWS::S3::Bucket, Condition: Data}"
		if p := parsed(t, set, templateJSON(t, template)); p.Stacks.Whole() != fails {
			t.Errorf("behind %s the change set is whole %t, want %t", condition, p.Stacks.Whole(), fails)
		}
	}
}

// TestASecretParameterIsNamedWhereItDecidesWhatAStackHas has a nested stack
// whose template states resources that the change set does not list, behind
// conditions on parameters of which AWS masks two. They are named only where
// they decide on all that is left out: otherwise more than they do is unknown.
func TestASecretParameterIsNamedWhereItDecidesWhatAStackHas(t *testing.T) {
	jobs := added("Jobs", "AWS::CloudFormation::Stack", `{"TemplateURL":"https://example.com/jobs.yaml"}`)
	jobs["ChangeSetId"] = fmt.Sprintf(aChangeSetID, "shop-Jobs-1")
	around := []string{changeSetOf(t, "shop", nil, jobs), templateJSON(t, "Resources:\n  Jobs: {Type: AWS::CloudFormation::Stack}")}
	set := changeSetOf(t, "shop-Jobs-1", map[string]any{"Parameters": []any{
		map[string]any{"ParameterKey": "Key", "ParameterValue": "****"},
		map[string]any{"ParameterKey": "Token", "ParameterValue": "****"},
		map[string]any{"ParameterKey": "Stage", "ParameterValue": "live"},
		map[string]any{"ParameterKey": "Unread", "ParameterValue": "/shop/stage"},
	}}, added("Server", "AWS::EC2::Instance", anInstance))
	const conditions = `Conditions:
  Keyed: !Not [!Equals [!Ref Key, '']]
  Both: !And [!Condition Keyed, !Condition Both, !Equals [!Ref Token, !Ref Stage]]
  Live: !Equals [!Ref Stage, live]
  Test: !Not [!Condition Live]
  Stored: !Equals [!Ref Unread, live]
  Either: !Or [!Condition Keyed, !Condition Live]
Parameters: {Unread: {Type: 'AWS::SSM::Parameter::Value<String>'}}
Resources:
  Server: {Type: AWS::EC2::Instance}
`
	secret := func(resources []string, parameters ...string) []Secret {
		return []Secret{{Stack: "shop/Jobs", Resources: resources, Parameters: parameters}}
	}
	for name, c := range map[string]struct {
		resources string
		want      Stacks
	}{
		"one":                      {"  Spare: {Type: AWS::EC2::Instance, Condition: Keyed}", Stacks{Secret: secret([]string{"Spare"}, "Key")}},
		"two":                      {"  Spare: {Type: AWS::EC2::Instance, Condition: Keyed}\n  Files: {Type: AWS::S3::Bucket, Condition: Both}", Stacks{Secret: secret([]string{"Files", "Spare"}, "Key", "Token")}},
		"beside one that is out":   {"  Spare: {Type: AWS::EC2::Instance, Condition: Keyed}\n  Files: {Type: AWS::S3::Bucket, Condition: Test}", Stacks{Secret: secret([]string{"Spare"}, "Key")}},
		"only what is out":         {"  Files: {Type: AWS::S3::Bucket, Condition: Test}", Stacks{}},
		"beside one that stays":    {"  Spare: {Type: AWS::EC2::Instance, Condition: Keyed}\n  Files: {Type: AWS::S3::Bucket}", Stacks{Rest: true}},
		"beside another unknown":   {"  Spare: {Type: AWS::EC2::Instance, Condition: Keyed}\n  Files: {Type: AWS::S3::Bucket, Condition: Stored}", Stacks{Rest: true}},
		"one that stays as it is":  {"  Spare: {Type: AWS::EC2::Instance, Condition: Either}", Stacks{Rest: true}},
		"a condition not in there": {"  Spare: {Type: AWS::EC2::Instance, Condition: Gone}", Stacks{Rest: true}},
	} {
		p := parsed(t, append(around, set, templateJSON(t, conditions+c.resources))...)
		if !reflect.DeepEqual(*p.Stacks, c.want) || p.Stacks.Whole() != (name == "only what is out") {
			t.Errorf("%s: %+v, want %+v", name, *p.Stacks, c.want)
		}
	}
}

// TestAConditionThatHoldsNamesTheResourceItChooses is a service that chooses
// between two tasks which both stay as they are, by a value the change set
// states.
func TestAConditionThatHoldsNamesTheResourceItChooses(t *testing.T) {
	const task = "{Type: 'AWS::ECS::TaskDefinition', Properties: {Cpu: 256}"
	template := templateJSON(t, "Conditions: {Busy: !Equals [!Ref Stage, live], Calm: !Not [!Condition Busy]}\nResources:\n"+
		"  Web: {Type: 'AWS::ECS::Service', Properties: {TaskDefinition: !If [Busy, !Ref New, !Ref Old]}}\n  New: "+task+", Condition: Busy}\n  Old: "+task+", Condition: Calm}\n")
	web := added("Web", "AWS::ECS::Service", `{"TaskDefinition":"{{changeSet:KNOWN_AFTER_APPLY}}"}`)
	for stage, want := range map[string]string{"live": "shop/New", "test": "shop/Old", "****": ""} {
		p := parsed(t, changeSetOf(t, "shop", map[string]any{"Parameters": []any{map[string]any{"ParameterKey": "Stage", "ParameterValue": stage}}}, web), template)
		if got := p.ReferencedAddress(at(t, p, "shop/Web"), "task_definition", "aws_ecs_task_definition"); got != want {
			t.Errorf("at the stage %s the service names %q, want %q", stage, got, want)
		}
	}
}

// TestAChangeSetWithNoChangeIsToldFromOneThatFailed reads what AWS and SAM say
// of a template that changes nothing, and what a workflow writes when the AWS
// CLI made no change set. Beside a change set that changes something, the
// latter is left out.
func TestAChangeSetWithNoChangeIsToldFromOneThatFailed(t *testing.T) {
	const written = `{"Changes": [ ]}`
	failed := func(reason string) string {
		return changeSetOf(t, "shop", map[string]any{"Status": "FAILED", "StatusReason": reason})
	}
	for _, file := range []string{written, written + "\n" + written, changeSetOf(t, "shop", nil), failed("No updates are to be performed."),
		failed("The submitted information didn't contain changes. Submit different information to create a change set.")} {
		if _, err := Parse([]byte(file)); !errors.Is(err, ErrUnchanged) {
			t.Errorf("%s: %v", file, err)
		}
	}
	for _, file := range []string{failed("Parameter Size: big is not allowed"), `{"Changes": {}}`, `{"Changes": [], "StackName": "shop"}`} {
		if _, err := Parse([]byte(file)); err == nil || errors.Is(err, ErrUnchanged) {
			t.Errorf("%s: %v", file, err)
		}
	}
	if p := parsed(t, written, changeSetOf(t, "shop", nil, added("Server", "AWS::EC2::Instance", anInstance))); len(p.Resources) != 1 {
		t.Errorf("beside one that changes a server: %d resources", len(p.Resources))
	}
}

// TestAResourceNamesItsConstruct reads the path that the CDK writes into a
// template beside each resource, and none where a template states no text there
// or there is no template.
func TestAResourceNamesItsConstruct(t *testing.T) {
	const template = `{"Resources":{
		"OrdersA9B65338":{"Type":"AWS::RDS::DBInstance","Properties":{"DBSubnetGroupName":{"Ref":"Group"}},"Metadata":{"aws:cdk:path":"Shop/Orders/Resource"}},
		"Group":{"Type":"AWS::RDS::DBSubnetGroup","Properties":{},"Metadata":{"aws:cdk:path":"Shop/Orders/SubnetGroup/Default"}},
		"Web":{"Type":"AWS::EC2::Instance","Properties":{},"Metadata":{"aws:cdk:path":["Shop/Web"]}},
		"Data":{"Type":"AWS::EC2::Volume","Properties":{},"Metadata":"Shop/Data"}}}`
	of := func(p *Plan) map[string]string {
		constructs := map[string]string{}
		for _, r := range p.Resources {
			if r.CloudFormation.Construct != "" {
				constructs[r.Address] = r.CloudFormation.Construct
			}
		}
		return constructs
	}
	set := changeSetOf(t, "shop", nil,
		aChange{"Action": "Modify", "LogicalResourceId": "OrdersA9B65338", "ResourceType": "AWS::RDS::DBInstance", "Replacement": "False", "PhysicalResourceId": "orders",
			"BeforeContext": contextJSON(`{"AllocatedStorage":"100"}`), "AfterContext": contextJSON(`{"AllocatedStorage":"200"}`)},
		added("Web", "AWS::EC2::Instance", anInstance), added("Data", "AWS::EC2::Volume", `{"Size":8}`))
	if got, want := of(parsed(t, set, templateJSON(t, template))), map[string]string{"shop/OrdersA9B65338": "Shop/Orders/Resource"}; !maps.Equal(got, want) {
		t.Errorf("the constructs are %v, want %v", got, want)
	}
	if got := of(parsed(t, set)); len(got) != 0 {
		t.Errorf("with no template the constructs are %v", got)
	}
}
