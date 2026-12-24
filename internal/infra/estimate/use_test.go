package estimate

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// useOf answers the moves of the price of use of a plan, a line each.
func useOf(t *testing.T, f fixture, data []byte, stated string) string {
	t.Helper()
	p, err := plan.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	file := &usage.File{}
	if stated != "" {
		if file, err = usage.Parse([]byte("version: 1\nresources:\n" + stated)); err != nil {
			t.Fatal(err)
		}
	}
	o := Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: estimatetest.At}
	r, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	early, waits := r.Early, r.WaitForKey
	moves, err := r.UseMoves(o)
	if err != nil {
		t.Fatal(err)
	}
	if r.Early != early || r.WaitForKey != waits {
		t.Error("asking for the price of use changed what the estimate counts")
	}
	var lines []string
	for _, m := range moves {
		line := m.Address + " " + m.Key + " " + m.Price
		if m.Price == focusfile.UsePriceMoves {
			if line += " " + m.Percent.String(); m.Least.Cmp(m.Percent) != 0 {
				line += " or " + m.Least.String()
			}
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// TestTheEstimateSaysHowTheChangeMovesThePriceOfUse prices changes whose cost
// depends on use that nobody stated. Each share is one that a person can work
// out from the setting and the price list. Where the list falls at another
// volume on each side, the least and the most of it are told.
func TestTheEstimateSaysHowTheChangeMovesThePriceOfUse(t *testing.T) {
	f := newFixture(t)
	function := func(memory int, architecture string, storage int) string {
		return fmt.Sprintf(`{"function_name": "scan", "memory_size": %d, "architectures": [%q], "ephemeral_storage": [{"size": %d}]}`, memory, architecture, storage)
	}
	table := func(mode, class string) string {
		return fmt.Sprintf(`{"name": "orders", "billing_mode": %q, "table_class": %q, "read_capacity": 5, "write_capacity": 5, "replica": []}`, mode, class)
	}
	task := func(cpu, memory, launch string) string {
		return fmt.Sprintf(`{"family": "report", "network_mode": "awsvpc", "requires_compatibilities": [%q], "cpu": %q, "memory": %q, "ephemeral_storage": [], "runtime_platform": []}`, launch, cpu, memory)
	}
	job := func(platform, vcpu, memory string) string {
		properties := fmt.Sprintf(`{"image": "report", "resourceRequirements": [{"type": "VCPU", "value": %q}, {"type": "MEMORY", "value": %q}]}`, vcpu, memory)
		return fmt.Sprintf(`{"name": "report", "platform_capabilities": [%q], "container_properties": %q}`, platform, properties)
	}
	const (
		logsBlock     = `{"log_destination_type": {}, "traffic_type": {}, "destination_options": [{}]}`
		functionBlock = `{"function_name": {}, "memory_size": {}, "architectures": {}, "ephemeral_storage": [{"size": {}}]}`
		tableBlock    = `{"name": {}, "billing_mode": {}, "table_class": {}, "read_capacity": {}, "write_capacity": {}}`
		taskBlock     = `{"family": {}, "network_mode": {}, "requires_compatibilities": {}, "cpu": {}, "memory": {}}`
		jobBlock      = `{"name": {}, "platform_capabilities": {}, "container_properties": {}}`
	)
	for name, c := range map[string]struct {
		actions, before, after, block, usage string
		want                                 string
	}{
		"twice the memory": {
			"update", function(512, "x86_64", 512), function(1024, "x86_64", 512), functionBlock, "",
			"it average_duration_ms moves 100",
		},
		"half the memory": {
			"update", function(1024, "x86_64", 512), function(512, "x86_64", 512), functionBlock, "",
			"it average_duration_ms moves -50",
		},
		"a function made anew": {
			"delete create", function(512, "x86_64", 512), function(768, "x86_64", 512), functionBlock, "",
			"it average_duration_ms moves 50",
		},
		"the use is stated": {
			"update", function(512, "x86_64", 512), function(1024, "x86_64", 512), functionBlock,
			"  aws_lambda_function:\n    requests: 5\n    average_duration_ms: 5\n", "",
		},
		"part of the use is stated": {
			"update", function(512, "x86_64", 512), function(1024, "x86_64", 512), functionBlock,
			"  aws_lambda_function:\n    requests: 5\n", "it average_duration_ms moves 100",
		},
		"no change":  {"no-op", function(512, "x86_64", 512), function(512, "x86_64", 512), functionBlock, "", ""},
		"a new one":  {"create", "", function(512, "x86_64", 512), functionBlock, "", ""},
		"one less":   {"delete", function(512, "x86_64", 512), "", "", "", ""},
		"a new name": {"update", function(512, "x86_64", 512), strings.Replace(function(512, "x86_64", 512), "scan", "read", 1), functionBlock, "", ""},
		"from capacity to requests": {
			"update", table("PROVISIONED", "STANDARD"), table("PAY_PER_REQUEST", "STANDARD"), tableBlock, "",
			"it read_request_units starts\nit write_request_units starts",
		},
		"from requests to capacity": {
			"update", table("PAY_PER_REQUEST", "STANDARD"), table("PROVISIONED", "STANDARD"), tableBlock, "",
			"it read_request_units ends\nit write_request_units ends",
		},
		"another table class": {
			"update", table("PAY_PER_REQUEST", "STANDARD"), table("PAY_PER_REQUEST", "STANDARD_INFREQUENT_ACCESS"), tableBlock, "",
			"it read_request_units moves 25\nit storage_gb moves -57.14\nit write_request_units moves 33.33",
		},
		"another architecture": {
			"update", function(512, "x86_64", 512), function(512, "arm64", 512), functionBlock, "",
			"it requests moves -16.67\nit average_duration_ms moves -25",
		},
		"more storage past the free one": {
			"update", function(512, "x86_64", 512), function(512, "x86_64", 10240), functionBlock, "",
			"it average_duration_ms moves 4.75",
		},
		"twice the size of a task that no service runs": {
			"delete create", task("1024", "2048", "FARGATE"), task("2 vCPU", "4 GB", "FARGATE"), taskBlock, "",
			"it fargate_task_hours moves 100",
		},
		"twice the memory of such a task": {
			"delete create", task("1024", "2048", "FARGATE"), task("1024", "4096", "FARGATE"), taskBlock, "",
			"it fargate_task_hours moves 19.35",
		},
		"twice the size of a batch job": {
			"update", job("FARGATE", "0.5", "1024"), job("FARGATE", "1", "2048"), jobBlock, "",
			"it fargate_job_hours moves 100",
		},
		"twice the memory of a batch job": {
			"update", job("FARGATE", "1", "2048"), job("FARGATE", "1", "4096"), jobBlock, "",
			"it fargate_job_hours moves 19.35",
		},
		"a batch job on instances":       {"update", job("EC2", "1", "2048"), job("EC2", "2", "4096"), jobBlock, "", ""},
		"such a task moves to instances": {"delete create", task("1024", "2048", "FARGATE"), task("1024", "2048", "EC2"), taskBlock, "", ""},
		"a task moves from instances":    {"delete create", task("1024", "2048", "EC2"), task("1024", "2048", "FARGATE"), taskBlock, "", ""},
		// At 30,720 GB the log group costs 0.3659 for the first 10,240 GB and
		// 0.0365 for the rest, and the bucket 0.2597 and 0.3477.
		"another price list": {
			"update", `{"log_destination_type": "cloud-watch-logs", "traffic_type": "ALL"}`, `{"log_destination_type": "s3", "traffic_type": "ALL"}`, logsBlock, "",
			"it log_gb moves 117.61 or -29.02",
		},
		"another part of one price list": {
			"update", `{"log_destination_type": "s3", "traffic_type": "ALL"}`, `{"log_destination_type": "s3", "traffic_type": "ALL", "destination_options": [{"file_format": "parquet"}]}`, logsBlock, "",
			"it log_gb moves 131.11 or 117.09",
		},
	} {
		kind := "aws_lambda_function"
		if c.block == tableBlock {
			kind = "aws_dynamodb_table"
		}
		if c.block == logsBlock {
			kind = "aws_flow_log"
		}
		if c.block == taskBlock {
			kind = "aws_ecs_task_definition"
		}
		if c.block == jobBlock {
			kind = "aws_batch_job_definition"
		}
		got := useOf(t, f, planText(planning{kind + ".it", c.actions, c.before, c.after, "", c.block}), c.usage)
		if got = strings.ReplaceAll(got, kind+".it ", "it "); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, c.want)
		}
	}
}

// changedInto is a golden's plan with each resource that has another of its
// type before it changed from that one, nil when none has.
func changedInto(t *testing.T, dir string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if json.Unmarshal(data, &document) != nil {
		return nil // a change set holds several values
	}
	changes, _ := document["resource_changes"].([]any)
	last, found := map[string]any{}, false
	for _, one := range changes {
		resource, _ := one.(map[string]any)
		change, _ := resource["change"].(map[string]any)
		kind, _ := resource["type"].(string)
		after, ok := change["after"].(map[string]any)
		if !ok || resource["mode"] != "managed" {
			continue
		}
		if before, ok := last[kind]; ok {
			change["before"], change["actions"], found = before, []string{"update"}, true
		}
		last[kind] = after
	}
	if !found {
		return nil
	}
	if data, err = json.Marshal(document); err != nil {
		t.Fatal(err)
	}
	return data
}

// TestNoUseMovesACostPastWhatIsSaid holds what is said of a change to the cost
// at several uses, over the resources of every golden, each changed into the
// next of its type: what the use costs after the change is never more than the
// highest share says, nor less than the lowest, up to the use a share is held
// to.
func TestNoUseMovesACostPastWhatIsSaid(t *testing.T) {
	f := newFixture(t)
	var held atomic.Int64
	eachGolden(t, func(t *testing.T, dir string) {
		data := changedInto(t, dir)
		if data == nil {
			return
		}
		p, err := plan.Parse(data)
		if err != nil {
			return
		}
		o := Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At}
		r, err := Run(o)
		if err != nil {
			return
		}
		moves, err := r.UseMoves(o)
		if err != nil {
			t.Fatal(err)
		}
		said := map[string][]UseMove{}
		for _, m := range moves {
			said[m.Address] = append(said[m.Address], m)
		}
		for _, resource := range p.Resources {
			if resource.Creates() || resource.Deletes() || len(said[resource.Address]) == 0 {
				continue
			}
			m, _ := f.mappings.Lookup(resource.Provider, resource.Type)
			held.Add(int64(holdsUse(t, r.again().reader(o, m, resource), said[resource.Address])))
		}
	})
	if held.Load() < 100 && raceSlowdown == 1 {
		t.Errorf("only %d costs were held to what is said", held.Load())
	}
}

// TestAUsePricedAgainCostsWhatItDoesAfresh prices each resource of the goldens
// at one use after another, which runs only the components that read a value
// that moved. Each answer is that of a reader that priced nothing before.
func TestAUsePricedAgainCostsWhatItDoesAfresh(t *testing.T) {
	f := newFixture(t)
	var held atomic.Int64
	eachGolden(t, func(t *testing.T, dir string) {
		data := changedInto(t, dir)
		if data == nil {
			return
		}
		p, err := plan.Parse(data)
		if err != nil {
			return
		}
		o := Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At}
		r, err := Run(o)
		if err != nil {
			return
		}
		for n, resource := range p.Resources {
			m, mapped := f.mappings.Lookup(resource.Provider, resource.Type)
			if !mapped || resource.Creates() || resource.Deletes() || !r.Resources[n].waitsForUse() {
				continue
			}
			again := r.again().reader(o, m, resource)
			numbers, words, err := again.waiting()
			if err != nil {
				t.Fatal(err)
			}
			for turn, count := range []int64{1000, 1, 70_000} {
				for _, but := range append([]string{""}, numbers...) {
					uses := again.beside(numbers, words, count, turn == 1, but)
					got, asked, err := again.price(uses)
					if err != nil {
						t.Fatal(err)
					}
					want, wantAsked, err := r.again().reader(o, m, resource).price(uses)
					if err != nil {
						t.Fatal(err)
					}
					if got[0].Cmp(want[0]) != 0 || got[1].Cmp(want[1]) != 0 || !maps.Equal(asked, wantAsked) {
						t.Errorf("%s at %v costs %s and %s, and afresh %s and %s", resource.Address, uses, got[0], got[1], want[0], want[1])
					}
					held.Add(1)
				}
			}
		}
	})
	if held.Load() < 1000 && raceSlowdown == 1 {
		t.Errorf("only %d costs were held to those afresh", held.Load())
	}
}

// holdsUse prices the resource at uses that differ from key to key, and answers
// how many it could hold to the moves.
func holdsUse(t *testing.T, u *useReader, said []UseMove) (held int) {
	t.Helper()
	numbers, words, err := u.waiting()
	if err != nil {
		t.Fatal(err)
	}
	var least, most decimal.Decimal
	for n, m := range said {
		if m.Price != focusfile.UsePriceMoves {
			return 0
		}
		if n == 0 && len(said) == len(numbers) || m.Least.Cmp(least) < 0 {
			least = m.Least
		}
		if n == 0 && len(said) == len(numbers) || m.Percent.Cmp(most) > 0 {
			most = m.Percent
		}
	}
	without, err := u.cost(u.beside(numbers, words, 0, false, ""))
	if err != nil {
		t.Fatal(err)
	}
	for mix := range 12 {
		uses := u.beside(numbers, words, 0, mix%2 == 1, "")
		counts := [][]int64{{1, 1000, 37}, {1000, 37, 1}, {700, 12_000, 45_000}, {90_000, 700_000, 27_000}, {3_000_000, 170_000, 2100}, {60_000_000, 800_000_000, 5_000_000}}[mix/2]
		for n, name := range numbers {
			count := decimal.FromInt(counts[(n+mix)%3])
			uses[name] = mapping.Value{Number: &count}
		}
		with, err := u.cost(uses)
		if err != nil {
			t.Fatal(err)
		}
		costs := with.less(without)
		if u.untold || costs[0].Sign() <= 0 || costs[0].Cmp(mostUse) > 0 || costs[1].Cmp(mostUse) > 0 {
			continue
		}
		hundred := decimal.FromInt(100)
		moved := costs[1].Sub(costs[0]).Mul(hundred).Quo(costs[0], 2)
		if slack := decimal.MustParse("0.2"); moved.Add(slack).Cmp(least) < 0 || moved.Sub(slack).Cmp(most) > 0 {
			t.Errorf("%s at %v costs %s%% more, and what is said is %s%% to %s%%", u.resource.Address, uses, moved, least, most)
		}
		held++
	}
	return held
}
