package estimate

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// TestAStateCostsWhatItsPlanCostsBeforeTheChange reads the state that a golden
// plans from, which its plan holds too, and prices both.
func TestAStateCostsWhatItsPlanCostsBeforeTheChange(t *testing.T) {
	// The plan of a launch template's instance tells no volume of the template,
	// and the state of one that runs does. A plan takes the image that ran
	// before the change to be like the one it read, and a state does not: 16 GB
	// of the group's root volumes at 0.08.
	more := map[string]string{"instance-templates-running": "8.08", "image-changed": "-1.28"}
	f, held := newFixture(t), make(chan string, 1000)
	eachGolden(t, func(t *testing.T, dir string) {
		data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
		if err != nil || !strings.Contains(string(data), `"prior_state"`) {
			return
		}
		state, err := plan.ParseStates(plan.StateFile{Name: "plan.json", Data: data})
		if err != nil {
			t.Fatal(err)
		}
		if len(state.Resources) == 0 {
			return
		}
		held <- filepath.Base(dir)
		o := optionsOf(t, f, readDocument(t, dir), estimatetest.At)
		planned, err := Run(o)
		if err != nil {
			t.Fatal(err)
		}
		before, _ := planned.Totals()
		o.Plan = state
		stands, err := Run(o)
		if err != nil {
			t.Fatal(err)
		}
		was, is := stands.Totals()
		if was.Cmp(is) != 0 {
			t.Errorf("the state costs USD %s before a change it does not hold and USD %s after it", was, is)
		}
		if over := is.Sub(before).String(); over != "0" && over != more[filepath.Base(dir)] {
			t.Errorf("the state costs USD %s, USD %s more than the plan says of it", is, over)
		}
	})
	if raceSlowdown == 1 && len(held) < 10 {
		t.Errorf("%d goldens plan from a state, and there were 10", len(held))
	}
}

// inState is a resource of a state with these attributes.
func inState(address, values string) string {
	kind, _, _ := strings.Cut(address, ".")
	provider, _, _ := strings.Cut(kind, "_")
	return fmt.Sprintf(`{"address":%q,"mode":"managed","type":%q,"provider_name":"registry.terraform.io/hashicorp/%s","values":%s}`,
		address, kind, map[string]string{"aws": "aws", "azurerm": "azurerm"}[provider], values)
}

// statesOf are the options of the states given, each as its resources.
func statesOf(t *testing.T, f fixture, states ...[]string) Options {
	t.Helper()
	var files []plan.StateFile
	for n, resources := range states {
		files = append(files, plan.StateFile{Name: fmt.Sprint("state-", n), Data: fmt.Appendf(nil, `{"format_version":"1.0","values":{"root_module":{"resources":[%s]}}}`, strings.Join(resources, ","))})
	}
	p, err := plan.ParseStates(files...)
	if err != nil {
		t.Fatal(err)
	}
	return Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At}
}

const (
	oldInstance = `{"id":"i-1","region":"eu-central-1","availability_zone":"eu-central-1a","instance_type":"m4.large","tenancy":"default","ami":"ami-1"%s}`
	oldTemplate = `{"id":"lt-1","arn":"arn:aws:ec2:eu-central-1:1:launch-template/lt-1","name":"web","latest_version":1,"default_version":1,"image_id":"ami-1","instance_type":"m4.large"}`
)

// A rule that a plan offers a new resource alone has an answer on one that a
// state holds: a figure, or a word to look at it with none.
func TestAStateIsAskedTheRulesForNewResourcesToo(t *testing.T) {
	f := newFixture(t)
	for name, one := range map[string]struct {
		state        []string
		offers, look []string
	}{
		"an instance": {
			state:  []string{inState("aws_instance.a", fmt.Sprintf(oldInstance, ""))},
			offers: []string{"aws_instance.a ec2_previous_generation at_once"},
		},
		"its disk": {
			state: []string{inState("aws_instance.a", fmt.Sprintf(strings.Replace(oldInstance, "m4", "m5", 1), `,"ebs_block_device":[{"device_name":"/dev/sdb","volume_id":"vol-1","volume_type":"gp2","volume_size":1200}]`))},
			look:  []string{"aws_instance.a ec2_disk_gp2_to_gp3"},
		},
		"local disks": {
			state: []string{inState("aws_instance.a", fmt.Sprintf(strings.Replace(oldInstance, "m4.large", "i2.xlarge", 1), ""))},
			look:  []string{"aws_instance.a ec2_i2_to_i3"},
		},
		"a template": {
			state: []string{
				inState("aws_launch_template.web", oldTemplate),
				inState("aws_autoscaling_group.web", `{"id":"web","name":"web","arn":"arn:aws:autoscaling:eu-central-1:1:autoScalingGroup:1:autoScalingGroupName/web","desired_capacity":2,"min_size":2,"max_size":2,"availability_zones":["eu-central-1a"],"launch_template":[{"id":"lt-1","name":"web","version":"$Latest"}]}`),
			},
			offers: []string{"aws_launch_template.web launch_template_previous_generation new_instances"},
		},
		// Its instance holds the type itself, and a change of the template does
		// not reach it: the two would count one saving twice.
		"an instance of a template": {
			state: []string{
				inState("aws_launch_template.web", oldTemplate),
				inState("aws_instance.a", fmt.Sprintf(oldInstance, `,"launch_template":[{"id":"lt-1","name":"web","version":"$Latest"}]`)),
			},
			offers: []string{"aws_instance.a ec2_previous_generation at_once"},
		},
		"an app's plan": {
			state: []string{inState("azurerm_service_plan.a", `{"id":"/subscriptions/s/resourceGroups/g/providers/Microsoft.Web/serverFarms/a","name":"a","location":"westeurope","os_type":"Linux","sku_name":"S1","worker_count":1}`)},
			look:  []string{"azurerm_service_plan.a app_service_to_premium_v3"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			found, _ := cheaper(t, statesOf(t, f, one.state))
			var offers, look []string
			for _, offer := range found.Offers {
				offers = append(offers, fmt.Sprintf("%s %s %s", offer.Address, offer.Rule, offer.Applies))
			}
			for _, offer := range found.Look {
				look = append(look, offer.Address+" "+offer.Rule)
			}
			if !slices.Equal(offers, one.offers) || !slices.Equal(look, one.look) {
				t.Errorf("offers %q and to look at %q, want %q and %q", offers, look, one.offers, one.look)
			}
		})
	}
}

// AWS waits for the maintenance window unless the resource says otherwise, and
// refuses a new major version that the resource does not allow.
func TestAStateTellsWhenAndWithWhatAChangeIsMade(t *testing.T) {
	f := newFixture(t)
	database := `{"id":"db-1","identifier":"orders","arn":"arn:aws:rds:eu-central-1:1:db:orders","engine":"postgres","engine_version":"13.20","engine_lifecycle_support":"open-source-rds-extended-support","instance_class":"db.m7g.large","multi_az":false,"availability_zone":"eu-central-1a","storage_type":"gp3","allocated_storage":100%s}`
	for set, want := range map[string]string{
		"": "maintenance_window, also allow_major_version_upgrade <nil> to true",
		`,"apply_immediately":false,"allow_major_version_upgrade":false`: "maintenance_window, also allow_major_version_upgrade false to true",
		`,"apply_immediately":true,"allow_major_version_upgrade":true`:   "at_once",
	} {
		found, lines := cheaper(t, statesOf(t, f, []string{inState("aws_db_instance.orders", fmt.Sprintf(database, set))}))
		if len(found.Offers) != 1 {
			t.Fatalf("%s: offers %q", set, lines)
		}
		got := found.Offers[0].Applies
		for _, also := range found.Offers[0].Also {
			got += fmt.Sprintf(", also %s %v to %v", also.Path, also.From, also.To)
		}
		if got != want {
			t.Errorf("%s: %s, want %s", set, got, want)
		}
	}
}

// Two offers of one resource are priced as one change, and one that the larger
// leaves nothing of is beside it.
func TestOffersTakenTogetherCountNothingTwice(t *testing.T) {
	f := newFixture(t)
	o := statesOf(t, f, []string{
		inState("aws_db_instance.orders", `{"id":"db-1","identifier":"orders","arn":"arn:aws:rds:eu-central-1:1:db:orders","engine":"postgres","engine_version":"13.20","engine_lifecycle_support":"open-source-rds-extended-support","instance_class":"db.t3.medium","multi_az":false,"availability_zone":"eu-central-1a","storage_type":"gp3","allocated_storage":100}`),
		inState("aws_ebs_volume.data", `{"id":"vol-1","arn":"arn:aws:ec2:eu-central-1:1:volume/vol-1","availability_zone":"eu-central-1a","type":"gp2","size":1200}`),
	})
	result, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	found, err := result.Cheaper(o)
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Offers) != 3 {
		t.Fatalf("%d offers, want the version and the class of the database and the type of the volume", len(found.Offers))
	}
	together, err := result.Together(o, found.Offers)
	if err != nil {
		t.Fatal(err)
	}
	// The database with both settings, priced as a state of its own.
	_, was := result.Totals()
	after := statesOf(t, f, []string{
		inState("aws_db_instance.orders", fmt.Sprintf(`{"id":"db-1","identifier":"orders","arn":"arn:aws:rds:eu-central-1:1:db:orders","engine":"postgres","engine_version":%q,"engine_lifecycle_support":"open-source-rds-extended-support","instance_class":"db.t4g.medium","multi_az":false,"availability_zone":"eu-central-1a","storage_type":"gp3","allocated_storage":100}`, valueOf(t, found.Offers, "engine_version"))),
		inState("aws_ebs_volume.data", fmt.Sprintf(`{"id":"vol-1","arn":"arn:aws:ec2:eu-central-1:1:volume/vol-1","availability_zone":"eu-central-1a","type":"gp3","size":1200,"iops":%v,"throughput":%v}`, valueOf(t, found.Offers, "iops"), valueOf(t, found.Offers, "throughput"))),
	})
	changed, err := Run(after)
	if err != nil {
		t.Fatal(err)
	}
	if _, is := changed.Totals(); was.Sub(is).Cmp(together.Less) != 0 || len(together.Beside) != 0 {
		t.Errorf("together they take USD %s off, with %v beside, and the state with every one of them costs USD %s less", together.Less, together.Beside, was.Sub(is))
	}
	if sum := together.Of["aws_db_instance.orders"].Add(together.Of["aws_ebs_volume.data"]); sum.Cmp(together.Less) != 0 {
		t.Errorf("the resources take USD %s off and the sum is USD %s", sum, together.Less)
	}
	// The same offer twice takes no more off than once.
	twice, err := result.Together(o, append(slices.Clone(found.Offers), found.Offers[0]))
	if err != nil {
		t.Fatal(err)
	}
	if twice.Less.Cmp(together.Less) != 0 || !slices.Equal(twice.Beside, []int{3}) {
		t.Errorf("with one offer twice they take USD %s off, with %v beside", twice.Less, twice.Beside)
	}
}

func valueOf(t *testing.T, offers []CheaperOffer, path string) any {
	t.Helper()
	for _, offer := range offers {
		for _, setting := range offer.Settings {
			if setting.Path == path {
				return setting.To
			}
		}
	}
	t.Fatalf("no offer sets %s", path)
	return nil
}

// An endpoint of one network ends no charge of another, whichever state holds
// the one and the other.
func TestAGatewayEndpointCountsForItsNetworkAlone(t *testing.T) {
	f := newFixture(t)
	network := func(n string) []string {
		return []string{
			inState("aws_vpc.main", `{"id":"vpc-`+n+`","arn":"arn:aws:ec2:eu-central-1:1:vpc/vpc-`+n+`"}`),
			inState("aws_subnet.main", `{"id":"subnet-`+n+`","vpc_id":"vpc-`+n+`","availability_zone":"eu-central-1a"}`),
			inState("aws_nat_gateway.main", `{"id":"nat-`+n+`","subnet_id":"subnet-`+n+`","connectivity_type":"public","availability_mode":""}`),
		}
	}
	endpoint := func(n, service string) string {
		return inState("aws_vpc_endpoint."+service, `{"id":"vpce-`+n+service+`","vpc_id":"vpc-`+n+`","service_name":"com.amazonaws.eu-central-1.`+service+`","vpc_endpoint_type":"Gateway"}`)
	}
	o := statesOf(t, f, network("1"), network("2"), []string{endpoint("1", "s3"), endpoint("1", "dynamodb"), endpoint("2", "s3"),
		// The word on DynamoDB is for a Region with a table, whichever state holds it.
		inState("aws_dynamodb_table.carts", `{"id":"carts","name":"carts","arn":"arn:aws:dynamodb:eu-central-1:1:table/carts","billing_mode":"PAY_PER_REQUEST"}`)})
	result, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, charge := range result.Avoidable(o) {
		got = append(got, charge.Address+" "+charge.Rule)
	}
	if want := []string{"state-1: aws_nat_gateway.main nat_gateway_data_to_dynamodb"}; !slices.Equal(got, want) {
		t.Errorf("the charges are %q, want %q", got, want)
	}
}
