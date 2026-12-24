package plan

import (
	"bytes"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/pulumi"
)

// A resource can be told to outlast the block that made it: its destroy takes
// it out of the state and leaves it in the cloud, where it goes on being
// billed. A plan says "delete" of it like of any other.

// The notes of a resource that its destroy leaves behind.
const (
	abandoned   = "Its deletion_policy is ABANDON, so its destroy leaves it in the cloud, and it goes on costing the same."
	notDeleted  = "Its noop_on_destroy is true, so its destroy leaves the version in the cloud, and it goes on costing the same."
	skipped     = "Its skip_destroy is true, so its destroy leaves it in the cloud, and it goes on costing the same."
	fleetStays  = "The fleet is deleted and its instances go on running, as terminate_instances is not true. They go on costing the same until somebody terminates them."
	shieldRuns  = "Its destroy ends the renewal alone. The subscription runs to the end of its year, and goes on costing the same until then."
	spotOutlast = "The request is cancelled and its instances go on running, as neither terminate_instances_on_delete nor terminate_instances_with_expiration is true. They go on costing the same until they are interrupted or somebody terminates them."
)

// skipsDestroy are the types with a price whose skip_destroy leaves them in the
// cloud. An old revision of a task definition stays too and costs nothing.
var skipsDestroy = []string{"aws_cloudwatch_log_group", "aws_dx_connection", "aws_lambda_function", "aws_lambda_provisioned_concurrency_config"}

// notDeletes are the versions of App Engine, which stay where noop_on_destroy
// says so. One that is stopped costs nothing before or after.
var notDeletes = []string{"google_app_engine_flexible_app_version", "google_app_engine_standard_app_version"}

// leftBehind says why the destroy of a resource leaves it in the cloud, and is
// empty of one that it deletes. state answers the attributes that the resource
// has before the change, which are what the provider goes by.
func leftBehind(kind string, state func(attribute string) any) string {
	is := func(attribute string) bool { value := state(attribute); return value == true || value == "true" }
	switch {
	case kind == "aws_ec2_fleet":
		// AWS terminates the instances of an instant fleet with it.
		if !is("terminate_instances") && state("type") != "instant" {
			return fleetStays
		}
	case kind == "aws_spot_fleet_request":
		by := "terminate_instances_on_delete"
		if told := state(by); told == nil || told == "" {
			by = "terminate_instances_with_expiration"
		}
		if !is(by) {
			return spotOutlast
		}
	case kind == "aws_shield_subscription":
		return shieldRuns
	case slices.Contains(skipsDestroy, kind) && is("skip_destroy"):
		return skipped
	case slices.Contains(notDeletes, kind) && is("noop_on_destroy") && state("serving_status") != "STOPPED":
		return notDeleted
	case strings.HasPrefix(kind, "google_") && state("deletion_policy") == "ABANDON":
		return abandoned
	}
	return ""
}

// leftBehind says it of a resource of a plan of Terraform.
func (c resourceChange) leftBehind() string {
	if !slices.Contains(c.Change.Actions, "delete") {
		return ""
	}
	return leftBehind(c.Type, func(attribute string) any { return descend(c.Change.Before, step{key: attribute}) })
}

// leftBehind says it of the state of a resource of a preview, whose names are
// those of Terraform in camel case.
func (s *previewState) leftBehind(name urn) string {
	provider, kind := typeIn(name.kind())
	if provider != "aws" && provider != "gcp" {
		return ""
	}
	table, err := bridgeOf(provider)
	if err != nil || table == nil {
		return ""
	}
	return leftBehind(table.as(kind), func(attribute string) any {
		property := pulumi.Name(attribute, false)
		if value, stated := s.Outputs[property]; stated {
			return value
		}
		return s.Inputs[property]
	})
}

// LeftRules is the file of the charges that outlast a resource and that no plan
// sizes.
const LeftRules = "left.yaml"

// leftRule is one of them: what is billed on, of which types, and where the
// vendor says so.
type leftRule struct {
	Name    string       `yaml:"name"`
	Reason  string       `yaml:"reason"`
	Types   []leftOf     `yaml:"types"`
	Sources []leftSource `yaml:"sources"`
}

// leftOf is a type of a rule, with the attributes it must have before the
// change, and those that stop the rule.
type leftOf struct {
	Type   string            `yaml:"type"`
	When   map[string]string `yaml:"when"`
	Unless map[string]string `yaml:"unless"`
}

type leftSource struct {
	URL       string `yaml:"url"`
	Retrieved string `yaml:"retrieved"`
	For       string `yaml:"for"`
	Quote     string `yaml:"quote"`
}

// leftRules are the rules of the file, read once.
var leftRules = sync.OnceValues(func() ([]leftRule, error) {
	text, err := fs.ReadFile(mappings.Files, LeftRules)
	if err != nil {
		return nil, err
	}
	var file struct {
		Schema string     `yaml:"schema"`
		Rules  []leftRule `yaml:"rules"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("%s: %w", LeftRules, err)
	}
	if file.Schema != "costroid.left/v1" {
		return nil, fmt.Errorf("%s: its schema is %q, want costroid.left/v1", LeftRules, file.Schema)
	}
	return file.Rules, nil
})

// holds says a resource with the attributes of before the change is one of the
// rule's.
func (l leftOf) holds(was Object) bool {
	is := func(path, wanted string) bool {
		value := pathIn(was.value, path)
		if value == "" || !holdsValue(value) {
			return false
		}
		return wanted == "stated" || fmt.Sprint(value) == wanted
	}
	for path, wanted := range l.When {
		if !is(path, wanted) {
			return false
		}
	}
	for path, wanted := range l.Unless {
		if is(path, wanted) {
			return false
		}
	}
	return true
}

// leave gives what outlasts a resource that goes its place in the plan: what the
// plan sizes a resource of its own, and the rest a note.
func (p *Plan) leave() error {
	p.outlast()
	p.nameKept()
	return p.nameLeft()
}

// nameLeft notes on each resource that the change deletes or replaces what goes
// on being billed after it. A stack of CloudFormation has rules of its own for
// what it deletes.
func (p *Plan) nameLeft() error {
	if p.stood == nil {
		return nil
	}
	rules, err := leftRules()
	if err != nil {
		return err
	}
	for n, r := range p.Resources {
		if !slices.Contains(r.Actions, "delete") || r.CloudFormation != nil {
			continue
		}
		_, was := p.Stood(r)
		for _, rule := range rules {
			if slices.ContainsFunc(rule.Types, func(of leftOf) bool { return of.Type == was.Type && of.holds(was.After) }) {
				r.Notes = append(slices.Clip(r.Notes), Part{Name: rule.Name, Reason: rule.Reason})
			}
		}
		p.Resources[n] = r
	}
	return nil
}
