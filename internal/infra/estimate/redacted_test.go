package estimate

import (
	"bytes"
	"encoding/json"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// redactedOf writes a plan as HCP Terraform redacts it: the changes alone, with
// no sensitive value.
func redactedOf(t testing.TB, data []byte) []byte {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var whole map[string]any
	if err := decoder.Decode(&whole); err != nil {
		t.Fatal(err)
	}
	for _, change := range whole["resource_changes"].([]any) {
		of := change.(map[string]any)["change"].(map[string]any)
		of["before"] = redact(of["before"], of["before_sensitive"])
		of["after"] = redact(of["after"], of["after_sensitive"])
	}
	out, err := json.Marshal(map[string]any{
		"plan_format_version": whole["format_version"], "provider_format_version": "1.0",
		"resource_changes": whole["resource_changes"], "resource_drift": []any{}, "output_changes": map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// redact is the value with null for each part that mark covers.
func redact(value, mark any) any {
	switch mark := mark.(type) {
	case bool:
		if mark {
			return nil
		}
	case map[string]any:
		if of, ok := value.(map[string]any); ok {
			for name, inner := range mark {
				if held, ok := of[name]; ok {
					of[name] = redact(held, inner)
				}
			}
		}
	case []any:
		if of, ok := value.([]any); ok {
			for i := range min(len(of), len(mark)) {
				of[i] = redact(of[i], mark[i])
			}
		}
	}
	return value
}

// runRedacted estimates a golden's redacted plan with the .tf files in
// directory, in the month of the whole plan, which the redacted one does not
// state.
func (f fixture) runRedacted(t testing.TB, golden, directory string, data []byte) *Result {
	t.Helper()
	whole, err := plan.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.ParseBeside(redactedOf(t, data), directory)
	if err != nil {
		t.Fatal(err)
	}
	p.Timestamp = whole.Timestamp
	file := &usage.File{}
	if text, err := os.ReadFile(filepath.Join(golden, "usage.yaml")); err == nil {
		if file, err = usage.Parse(text); err != nil {
			t.Fatal(err)
		}
	}
	result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: estimatetest.At})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// configuredGolden reads the plan and the .tf file of a golden of Terraform or
// OpenTofu.
func configuredGolden(t testing.TB, dir string) (data, source []byte, ok bool) {
	t.Helper()
	source, err := os.ReadFile(filepath.Join(dir, "main.tf"))
	if os.IsNotExist(err) {
		return nil, nil, false
	} else if err != nil {
		t.Fatal(err)
	}
	if data, err = os.ReadFile(filepath.Join(dir, "plan.json")); err != nil {
		t.Fatal(err)
	}
	return data, source, true
}

// TestARedactedPlanPricesAsTheWholeOne prices every golden plan of Terraform
// and OpenTofu from what HCP Terraform gives to a token that may only read a
// run, and from the .tf files the plan was made of. Each line is the whole
// plan's, or that of the whole plan had it read no image and no Region.
func TestARedactedPlanPricesAsTheWholeOne(t *testing.T) {
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		data, _, ok := configuredGolden(t, dir)
		if !ok {
			t.Skip("no plan of Terraform")
		}
		want, err := os.ReadFile(filepath.Join(dir, "want.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if imageless := withoutWhatItRead(t, data); !bytes.Equal(imageless, data) {
			want = wants(t, f.runPlan(t, dir, imageless), data)["want.txt"]
		}
		if got := wants(t, f.runRedacted(t, dir, dir, data), data)["want.txt"]; !bytes.Equal(got, want) {
			t.Errorf("the redacted plan gives another estimate:\n%s\nwant:\n%s", got, want)
		}
	})
}

// block is one block of a golden's .tf file.
var block = regexp.MustCompile(`(?ms)^(resource|data|module|locals|variable|output) .*?^\}\n`)

// TestAFileThatCannotBeReadChangesNoFigureInSilence takes a third of the
// blocks of each golden into a file that is not HCL. What is then priced has the
// figure of the whole plan, and the rest says why it has none. The steps of
// a price that changes with volume are the one figure that moves, and the
// resource says so.
func TestAFileThatCannotBeReadChangesNoFigureInSilence(t *testing.T) {
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		data, source, ok := configuredGolden(t, dir)
		if !ok {
			t.Skip("no plan of Terraform")
		}
		of := fnv.New32()
		of.Write([]byte(filepath.Base(dir)))
		at, n := t.TempDir(), int(of.Sum32()%3)
		var lost []byte
		kept := block.ReplaceAllFunc(source, func(block []byte) []byte {
			if n++; n%3 != 0 || bytes.Contains(block, []byte(`"./`)) {
				return block
			}
			lost = append(lost, block...)
			return nil
		})
		for name, text := range map[string][]byte{"main.tf": kept, "lost.tf": append(lost, "}\n"...)} {
			if err := os.WriteFile(filepath.Join(at, name), text, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(filepath.Join(dir, "modules"), filepath.Join(at, "modules")); err != nil {
			t.Fatal(err)
		}
		whole := map[string]Resource{}
		want := f.runPlan(t, dir, withoutWhatItRead(t, data))
		for _, resource := range want.Resources {
			whole[resource.Address] = resource
		}
		for _, got := range f.runRedacted(t, dir, at, data).Resources {
			want := whole[got.Address]
			said := slices.ContainsFunc(got.LeftOut, func(left LeftOut) bool { return strings.HasSuffix(left.Reason, unfilledNote) })
			for _, side := range []struct{ got, want []Priced }{{got.Before, want.Before}, {got.After, want.After}} {
				for _, part := range side.got {
					if !slices.ContainsFunc(side.want, func(other Priced) bool {
						return other.Component == part.Component && other.Quantity.Cmp(part.Quantity) == 0 && other.SkuPriceID == part.SkuPriceID
					}) && !said {
						t.Errorf("%s: %s is %s x %s, which the whole plan does not state", got.Address, part.Component, part.Quantity, part.UnitPrice)
					}
				}
			}
			if len(got.After) < len(want.After) && got.Unsupported == "" && got.Missed() <= want.Missed() && !said {
				t.Errorf("%s has %d prices of %d, and does not say why", got.Address, len(got.After), len(want.After))
			}
			if got.Unsupported == "" && (got.Free != want.Free || got.ByUse != want.ByUse) {
				t.Errorf("%s: free %q and by use %t, want %q and %t", got.Address, got.Free, got.ByUse, want.Free, want.ByUse)
			}
		}
	})
}

// TestWhatARedactedPlanLeavesOutIsNotPriced prices resources whose figure
// depends on something that HCP Terraform redacts, or that no .tf file tells.
// Each says why it has none, and none takes a default in place of it.
func TestWhatARedactedPlanLeavesOutIsNotPriced(t *testing.T) {
	f := newFixture(t)
	const provider = "provider \"aws\" {\n  region = \"eu-central-1\"\n}\n"
	block := func(kind, name, held string) string {
		return "resource \"" + kind + "\" \"" + name + "\" {\n" + held + "\n}\n"
	}
	change := func(address, after, unknown, sensitive string) string {
		of := address[strings.LastIndex(address, "aws_"):]
		kind, _, _ := strings.Cut(of, ".")
		return `{"address": ` + strconv.Quote(address) + `, "mode": "managed", "type": "` + kind + `", "provider_name": "registry.terraform.io/hashicorp/aws",
			"change": {"actions": ["create"], "before": null, "after": {` + after + `}, "after_unknown": {` + unknown + `}, "before_sensitive": false, "after_sensitive": {` + sensitive + `}}}`
	}
	const volume = `"type": "gp3", "size": 100`
	for name, c := range map[string]struct {
		files   map[string]string
		changes []string
		// says is what the first resource says, and empty where it is priced.
		says string
	}{
		"a volume, for comparison": {map[string]string{"main.tf": provider + block("aws_ebs_volume", "a", "")},
			[]string{change("aws_ebs_volume.a", volume, "", "")}, ""},
		"a region in a variable": {map[string]string{"main.tf": "provider \"aws\" {\n  region = var.region\n}\nvariable \"region\" {\n  default = \"us-east-1\"\n}\n" + block("aws_ebs_volume", "a", "")},
			[]string{change("aws_ebs_volume.a", volume, "", "")}, "its provider reads the region from variable region, which HCP Terraform leaves out of the plan"},
		"a region the resource states": {map[string]string{"main.tf": "provider \"aws\" {\n  region = var.region\n}\n" + block("aws_ebs_volume", "a", "")},
			[]string{change("aws_ebs_volume.a", volume+`, "region": "eu-central-1"`, "", "")}, ""},
		"a region that is sensitive": {map[string]string{"main.tf": provider + block("aws_ebs_volume", "a", "")},
			[]string{change("aws_ebs_volume.a", volume+`, "region": null`, "", `"region": true`)}, "region is sensitive, which HCP Terraform leaves out of the plan"},
		"a sensitive size": {map[string]string{"main.tf": provider + block("aws_ebs_volume", "a", "")},
			[]string{change("aws_ebs_volume.a", `"type": "gp3", "size": null`, "", `"size": true`)}, "size is sensitive, which HCP Terraform leaves out of the plan"},
		"a block that is nowhere": {map[string]string{"main.tf": provider},
			[]string{change("aws_ebs_volume.a", volume, "", "")}, "its block is not in the .tf files beside the plan"},
		"a file that is not HCL": {map[string]string{"main.tf": provider, "volumes.tf": "}"},
			[]string{change("aws_ebs_volume.a", volume, "", "")}, "volumes.tf of the root module cannot be read: it is not HCL"},
		"a module that is not there": {map[string]string{"main.tf": provider + "module \"disk\" {\n  source = \"acme/disk/aws\"\n}\n"},
			[]string{change(`module.disk["a"].aws_ebs_volume.a`, volume, "", "")}, "the files of module.disk are not there: run terraform get first"},
		"a type a variable may leave to the provider": {map[string]string{"main.tf": provider + "variable \"class\" {\n  default = null\n}\n" + block("aws_cloudwatch_log_group", "a", "log_group_class = var.class")},
			[]string{change("aws_cloudwatch_log_group.a", `"name": "a"`, `"log_group_class": true`, "")}, "it reads variable class, which HCP Terraform leaves out of the plan"},
		"a type a module's default leaves to it": {map[string]string{"main.tf": provider + "module \"m\" {\n  source = \"./m\"\n}\n", "m/main.tf": "variable \"class\" {\n  default = null\n}\n" + block("aws_cloudwatch_log_group", "a", "log_group_class = var.class")},
			[]string{change("module.m.aws_cloudwatch_log_group.a", `"name": "a"`, `"log_group_class": true`, "")}, ""},
		"a count of resources in a module that is not there": {map[string]string{"main.tf": provider + block("aws_guardduty_detector", "a", "") + "module \"m\" {\n  source = \"acme/m/aws\"\n}\n"},
			[]string{change("aws_guardduty_detector.a", `"enable": true`, "", ""), change("module.m.aws_guardduty_detector_feature.a", `"name": "S3_DATA_EVENTS", "status": "ENABLED"`, `"detector_id": true`, "")}, "the files of module.m are not there: run terraform get first"},
		"an output of a module that is not there": {map[string]string{"main.tf": provider + block("aws_directory_service_region", "a", "directory_id = module.m.id") + "module \"m\" {\n  source = \"acme/m/aws\"\n}\n"},
			[]string{change("aws_directory_service_region.a", `"region_name": "eu-central-1", "desired_number_of_domain_controllers": 2`, `"directory_id": true`, "")}, "the files of module.m are not there: run terraform get first"},
		"a place among others whose region is not told": {map[string]string{"main.tf": provider + "provider \"aws\" {\n  alias = \"b\"\n  region = var.region\n}\n" + block("aws_opensearchserverless_collection", "a", "") + block("aws_opensearchserverless_collection", "b", "provider = aws.b")},
			[]string{change("aws_opensearchserverless_collection.a", `"name": "a", "type": "SEARCH", "standby_replicas": "ENABLED"`, "", ""), change("aws_opensearchserverless_collection.b", `"name": "b", "type": "SEARCH", "standby_replicas": "ENABLED"`, "", "")}, "its provider reads the region from variable region, which HCP Terraform leaves out of the plan"},
		"a subnet a data source reads": {map[string]string{"main.tf": provider + block("aws_lb", "a", "subnets = data.aws_subnets.a.ids") + "data \"aws_subnets\" \"a\" {\n}\n"},
			[]string{change("aws_lb.a", `"load_balancer_type": "application", "internal": true, "subnets": ["subnet-1", "subnet-2"]`, "", "")}, ""},
	} {
		root := t.TempDir()
		for file, text := range c.files {
			at := filepath.Join(root, filepath.FromSlash(file))
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		p, err := plan.ParseBeside([]byte(`{"plan_format_version": "1.2", "resource_changes": [`+strings.Join(c.changes, ",")+`]}`), root)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
		if err != nil {
			t.Fatal(err)
		}
		got := result.Resources[0]
		if c.says == "" && got.Unsupported != "" || c.says != "" && (len(got.After) > 0 || !strings.Contains(got.Unsupported, c.says)) {
			t.Errorf("%s: %d prices and %q, want %q", name, len(got.After), got.Unsupported, c.says)
		}
	}
}
