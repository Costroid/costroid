package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// manifestsIn writes files into a new directory, and returns it.
func manifestsIn(t *testing.T, files map[string]string) string {
	t.Helper()
	directory := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func podAsking(cpu string) string {
	return "apiVersion: v1\nkind: Pod\nmetadata: {name: web}\nspec: {containers: [{resources: {requests: {cpu: " + cpu + "}}}]}\n"
}

func TestInfraManifestsSaysWhatAChangeAsksFor(t *testing.T) {
	chart := filepath.Join("..", "..", "internal", "infra", "manifests", "testdata")
	code, stdout, stderr := execute(t, "infra", "manifests", "--before", filepath.Join(chart, "before.yaml"), "--after", filepath.Join(chart, "after.yaml"))
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{
		"Kubernetes: the change asks the cluster for 4.5 vCPU and 9.75 GiB more, and for 6.5 vCPU and 13.75 GiB more when it is scaled out.\n",
		"Deployment shop  2 to 10    0.25 vCPU, 512 MiB  0.5 vCPU, 1 GiB",
		"The change also asks for 200 GiB more of volumes. For their price, state the cluster's region under kubernetes in costroid.yml.\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the output does not hold %q:\n%s", want, stdout)
		}
	}
}

// The note carries the answer to the comment, and the rows hold nothing of it.
func TestInfraManifestsLeavesTheNoteTheCommentReads(t *testing.T) {
	before := manifestsIn(t, map[string]string{"production.yaml": podAsking("1"), "staging.yaml": podAsking("1"), "gone.yaml": podAsking("1")})
	after := manifestsIn(t, map[string]string{"production.yaml": podAsking("3"), "staging.yaml": podAsking("1"), "preview.yml": podAsking("2"), "notes.txt": "read by nobody"})
	rows := filepath.Join(t.TempDir(), "rows.jsonl")
	code, _, stderr := execute(t, "infra", "manifests", "--before", before, "--after", after, "--out", rows)
	if code != 125 || !strings.Contains(stderr, "gone.yaml are not there") {
		t.Errorf("exit %d for a deployment the change does not render: %s", code, stderr)
	}
	if data, err := os.ReadFile(rows); err != nil || len(data) > 0 {
		t.Errorf("the rows are %q, %v", data, err)
	}
	_, comment, warned := execute(t, "report", "--preview", "--rows", rows)
	for _, want := range []string{
		"**Kubernetes: the change moves what the pods of 2 deployments ask for. The manifests of 1 more could not be read.**",
		"Kubernetes, `production`: the change asks the cluster for 2 vCPU more.",
		"Kubernetes, `preview`: the change asks the cluster for 2 vCPU more. There were no manifests before it to compare with, so all of it counts as new.",
		"Kubernetes, `gone`: the manifests of this commit could not be read, as the job log says.",
		"Kubernetes: the change does not move what the pods of `staging` ask for.",
	} {
		if !strings.Contains(comment, want) {
			t.Errorf("the comment does not say %q:\n%s%s", want, comment, warned)
		}
	}
}

// TestTheReportPostsOneTableOfManifestsOnEachHost gives report the note of one
// chart in a job of each host. Each comment holds the headline and the table
// that the others hold.
func TestTheReportPostsOneTableOfManifestsOnEachHost(t *testing.T) {
	chart := filepath.Join("..", "..", "internal", "infra", "manifests", "testdata")
	rows := filepath.Join(t.TempDir(), "costroid-rows.jsonl")
	if code, _, stderr := execute(t, "infra", "manifests", "--project", "production", "--before", filepath.Join(chart, "before.yaml"), "--after", filepath.Join(chart, "after.yaml"), "--out", rows); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	tables := map[string]string{}
	for host, posted := range map[string]func(t *testing.T) func() string{
		"GitHub": func(t *testing.T) func() string {
			stub := reportEnvironment(t, pullRequestEvent())
			return func() string { return stub.Comments[0].Body }
		},
		"GitLab": func(t *testing.T) func() string {
			stub := gitLabEnvironment(t)
			return func() string { return stub.Notes[0].Body }
		},
		"Azure Pipelines": func(t *testing.T) func() string {
			stub := azureEnvironment(t)
			return func() string { return stub.Threads[0].Body }
		},
	} {
		t.Run(host, func(t *testing.T) {
			body := posted(t)
			// With no limit to keep, the verdict is neutral.
			want := 3
			if host == "GitHub" {
				want = 0
			}
			if code, _, stderr := execute(t, "report", "--rows", rows, "--agent-result", "none", "--exit-on-verdict"); code != want {
				t.Fatalf("exit %d, want %d: %s", code, want, stderr)
			}
			_, sentence, said := strings.Cut(body(), "**Kubernetes")
			sentence, _, _ = strings.Cut(sentence, "\n")
			_, table, listed := strings.Cut(body(), "<summary>What the pods ask for</summary>")
			table, _, _ = strings.Cut(table, "</details>")
			if !said || !listed || !strings.Contains(table, "| Deployment `shop` |") {
				t.Fatalf("the comment holds no table:\n%s", body())
			}
			tables[host] = sentence + table
		})
	}
	for host, table := range tables {
		if table != tables["GitHub"] {
			t.Errorf("%s states\n%s\nand GitHub\n%s", host, table, tables["GitHub"])
		}
	}
}

// A cluster whose name is not the deployment's prices nothing, and the log says
// which names do not meet.
func TestInfraManifestsNamesTheClusterThatIsNotStated(t *testing.T) {
	side := filepath.Join(manifestsIn(t, map[string]string{"a.yaml": podAsking("1")}), "a.yaml")
	for want, test := range map[string]struct {
		clusters string
		project  []string
	}{
		"costroid: note: costroid.yml states a cluster for prod, staging and none for production, so nothing of it is priced\n":                                 {"[{name: staging, region: eu-central-1}, {name: prod, region: eu-central-1}]", []string{"--project", "production"}},
		"costroid: note: costroid.yml states a cluster for prod and none for a deployment with no name, which --project gives it, so nothing of it is priced\n": {"[{name: prod, region: eu-central-1}]", nil},
		"": {"[{name: prod, region: eu-central-1}, {region: eu-west-1}]", []string{"--project", "production"}},
	} {
		t.Chdir(manifestsIn(t, map[string]string{"costroid.yml": "kubernetes: " + test.clusters + "\n"}))
		code, _, stderr := execute(t, append([]string{"infra", "manifests", "--before", side, "--after", side}, test.project...)...)
		if code != 0 || stderr != want {
			t.Errorf("%s: exit %d: %q, want %q", test.clusters, code, stderr, want)
		}
	}
}

// A command can print nothing where its deployment is not there: before the change
// that adds it, or after the one that takes it out. Nothing on both sides is
// said, since the line that names it may read a file that moved.
func TestInfraManifestsReadsASideThatIsEmpty(t *testing.T) {
	sides := manifestsIn(t, map[string]string{"none.yaml": "", "one.yaml": podAsking("1")})
	none, one := filepath.Join(sides, "none.yaml"), filepath.Join(sides, "one.yaml")
	const asks, isNew, isGone = "the change asks the cluster for 1 vCPU ", "all of it counts as new", "Its command prints nothing after the change."
	for _, c := range []struct {
		before, after, says string
		isNew, isGone       bool
		stderr              string
	}{
		{none, one, asks + "more", true, false, ""},
		{one, none, asks + "less", false, true, ""},
		{none, none, "the change does not move what the pods ask for.", false, false, "costroid: note: the manifests of db are empty before the change and after it\n"},
		{one + ".not", none, "the change does not move what the pods ask for.", false, false, "costroid: note: the manifests of db are empty before the change and after it\n"},
	} {
		code, stdout, stderr := execute(t, "infra", "manifests", "--before", c.before, "--after", c.after, "--project", "db")
		if code != 0 || !strings.Contains(stdout, c.says) || strings.Contains(stdout, isNew) != c.isNew || strings.Contains(stdout, isGone) != c.isGone || stderr != c.stderr {
			t.Errorf("%s to %s: exit %d: %s%s", filepath.Base(c.before), filepath.Base(c.after), code, stdout, stderr)
		}
	}
}

func TestInfraManifestsRefusesWhatItCannotRead(t *testing.T) {
	good := filepath.Join(manifestsIn(t, map[string]string{"a.yaml": podAsking("1")}), "a.yaml")
	for name, test := range map[string]struct {
		args []string
		code int
		says string
	}{
		"no side":            {[]string{"--after", good}, 2, "needs --before and --after"},
		"an argument":        {[]string{"--before", good, "--after", good, "more"}, 2, `was given "more"`},
		"a named directory":  {[]string{"--before", filepath.Dir(good), "--after", filepath.Dir(good), "--project", "a"}, 2, "--project names one deployment"},
		"a file to a folder": {[]string{"--before", good, "--after", filepath.Dir(good)}, 2, "are a file and a directory"},
		"no file":            {[]string{"--before", good, "--after", good + ".not"}, 125, "are not there: the step that renders them failed"},
		"an empty directory": {[]string{"--before", t.TempDir(), "--after", t.TempDir()}, 125, "holds no manifests"},
		"a chart":            {[]string{"--before", t.TempDir(), "--after", manifestsIn(t, map[string]string{"Chart.yaml": "name: a"})}, 125, "save what helm template "},
		"another file":       {[]string{"--before", good, "--after", filepath.Join(manifestsIn(t, map[string]string{"v.yaml": "replicas: 3"}), "v.yaml")}, 125, "no Kubernetes object"},
	} {
		t.Run(name, func(t *testing.T) {
			code, _, stderr := execute(t, append([]string{"infra", "manifests"}, test.args...)...)
			if code != test.code || !strings.Contains(stderr, test.says) {
				t.Errorf("exit %d and %q, want %d and %q", code, stderr, test.code, test.says)
			}
		})
	}
}

// TestInfraManifestsHasTheEstimatePriceWhatIsBilledApart goes from the chart to
// the comment: the change asks for 200 GiB more, and its price is in the
// month's.
func TestInfraManifestsHasTheEstimatePriceWhatIsBilledApart(t *testing.T) {
	bundle := estimatetest.Bundle(t)
	chart, err := filepath.Abs(filepath.Join("..", "..", "internal", "infra", "manifests", "testdata"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	writeFile(t, "costroid.yml", "kubernetes:\n  - region: eu-central-1\n")
	sides := []string{"infra", "manifests", "--before", filepath.Join(chart, "before.yaml"), "--after", filepath.Join(chart, "after.yaml"), "--billed", "billed"}
	done(t, append(sides, "--out", "rows.jsonl")...)
	done(t, "infra", "estimate", "--plan", "billed", "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--out", "rows.jsonl")
	comment, _ := previewed(t, "rows.jsonl")
	for _, want := range []string{
		"The change also asks for 200 GiB more of volumes. The estimate prices them.",
		// Two volumes of 100 GiB at USD 0.08 for a GB-month.
		"the change adds USD 16.00 a month, to USD ", "| `PersistentVolumeClaim data-db-1` |", "| `PersistentVolumeClaim data-db-2` |",
	} {
		if !strings.Contains(comment, want) {
			t.Errorf("the comment does not say %q:\n%s", want, comment)
		}
	}

	done(t, append(slices.Clone(sides[:len(sides)-1]), "unpriced", "--out", "no-prices.jsonl")...)
	done(t, "infra", "estimate", "--unavailable", "prices_not_built", "--out", "no-prices.jsonl")
	if comment, _ := previewed(t, "no-prices.jsonl"); !strings.Contains(comment, "200 GiB more of volumes. There is no price for them this time.") {
		t.Errorf("with no price, the comment names an estimate:\n%s", comment)
	}

	if code, _, stderr := execute(t, sides...); code != 125 || !strings.Contains(stderr, "--billed names billed, which holds files already") {
		t.Errorf("a directory with a plan in it: exit %d: %s", code, stderr)
	}
	sides[len(sides)-1] = "again"
	writeFile(t, "costroid.yml", "kubernetes:\n  - region: frankfurt\n    billed_by: requests\n")
	rows := filepath.Join(t.TempDir(), "rows.jsonl")
	if code, _, stderr := execute(t, append(sides, "--out", rows)...); code != 125 || !strings.Contains(stderr, "the clusters in costroid.yml could not be read, so nothing is priced: /kubernetes/0/region: ") {
		t.Errorf("a cluster that cannot be read: exit %d: %s", code, stderr)
	}
	if note, err := os.ReadFile(estimateNotePath(rows)); err != nil || !strings.Contains(string(note), `"kind":"StatefulSet"`) {
		t.Errorf("what the pods ask for is lost with it: %v: %s", err, note)
	}
	writeFile(t, "costroid.yml", "comment: {show_cost: true}\n")
	if code, _, stderr := execute(t, sides...); code != 0 || !strings.Contains(stderr, "costroid.yml states no cluster under kubernetes, so volumes and load balancers are not priced") {
		t.Errorf("no cluster: exit %d: %s", code, stderr)
	}
	if _, err := os.Stat("again"); err == nil {
		t.Error("no cluster, and there is a plan")
	}
}

// The room is priced on the node that costroid.yml names for each deployment,
// and the change says what it asks for where no price can be read.
func TestInfraManifestsPricesTheRoomOnTheNodeOfACluster(t *testing.T) {
	bundle := estimatetest.Bundle(t)
	before := manifestsIn(t, map[string]string{"ankara.yaml": podAsking("1"), "frankfurt.yaml": podAsking("1"), "paris.yaml": podAsking("1")})
	after := manifestsIn(t, map[string]string{"ankara.yaml": podAsking("3"), "frankfurt.yaml": podAsking("3"), "paris.yaml": podAsking("3")})
	t.Chdir(manifestsIn(t, map[string]string{"costroid.yml": `kubernetes:
  - {name: frankfurt, region: eu-central-1, node: m7g.xlarge}
  - {name: paris, region: eu-west-3, node: m7g.xlarge}
  - {node: {vcpu: 64, memory_gib: 512, price_per_hour: 85.00, currency: TRY}}
`}))
	refusing := httptest.NewServer(http.NotFoundHandler())
	defer refusing.Close()
	t.Setenv(priceListVariable, refusing.URL)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	rows := filepath.Join(t.TempDir(), "rows.jsonl")
	code, _, stderr := execute(t, "infra", "manifests", "--before", before, "--after", after, "--prices", bundle, "--out", rows)
	if code != 0 || !strings.Contains(stderr, "costroid: warning: the node m7g.xlarge in eu-west-3 has no price here: the prices the plan needs could not be built: ") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if data, err := os.ReadFile(rows); err != nil || len(data) > 0 {
		t.Errorf("the rows are %q, %v", data, err)
	}
	_, comment, _ := execute(t, "report", "--preview", "--rows", rows)
	for _, want := range []string{
		"Kubernetes, `ankara`: the change asks the cluster for 2 vCPU more, room worth at most TRY ",
		"The room is priced on the node that `costroid.yml` describes, at the price `costroid.yml` states: 64 vCPU and 512 GiB for TRY ",
		"Kubernetes, `frankfurt`: the change asks the cluster for 2 vCPU more, room worth at most USD ",
		"The room is priced on `m7g.xlarge` in eu-central-1, on demand at list price: 4 vCPU and 16 GiB for USD ",
		"Kubernetes, `paris`: the change asks the cluster for 2 vCPU more.\n",
		"The room has no price here: the price of `m7g.xlarge` in eu-west-3 could not be read, as the job log says.",
	} {
		if !strings.Contains(comment, want) {
			t.Errorf("the comment does not say %q:\n%s", want, comment)
		}
	}
}

// A chart that people run names no storage class for its volumes, and EKS makes
// none the default. The comment then says of the volumes that the estimate
// leaves them out and what to state, whether or not a load balancer beside them
// has a price, and states the price once it is told.
func TestAClaimWithNoClassIsNotSaidToBePriced(t *testing.T) {
	const set = `apiVersion: apps/v1
kind: StatefulSet
metadata: {name: db}
spec:
  replicas: 1
  template: {spec: {containers: [{resources: {requests: {cpu: 1}}}]}}
  volumeClaimTemplates: [{metadata: {name: data}, spec: {resources: {requests: {storage: SIZE}}}}]
`
	const balancer = "---\napiVersion: v1\nkind: Service\nmetadata: {name: web}\nspec: {type: LoadBalancer}\n"
	const cure = " State the disk of the cluster's default class as `default` under `storage_classes` in `costroid.yml`."
	const key = "\n          \"no_default_class\": true,\n          \"config_key\": \"storage_classes.default\"\n"
	bundle := estimatetest.Bundle(t)
	for name, c := range map[string]struct {
		beside, cluster string
		says            []string
		never           []string
	}{
		"volumes alone": {"", "{region: eu-central-1}",
			[]string{"**Kubernetes: the change asks for 80 GiB more of volumes, and for as much CPU and memory as before.**", "The change also asks for 80 GiB more of volumes. The estimate leaves them out, because the volume claims name no storage class." + cure, `"of": "all",` + key},
			[]string{"**No infrastructure estimate", "The estimate prices them"}},
		"beside a load balancer": {balancer, "{region: eu-central-1}",
			[]string{"**Infrastructure, estimated: the change ", "Kubernetes: the change asks for 80 GiB more of volumes, and for as much CPU and memory as before. The estimate leaves out volumes that the change moves.\n", "The estimate leaves them out, because the volume claims name no storage class." + cure, `"of": "all",` + key},
			[]string{"The estimate prices them"}},
		"with the default stated": {balancer, "{region: eu-central-1, storage_classes: {default: gp3}}",
			[]string{"the change adds USD ", "The change also asks for 80 GiB more of volumes. The estimate prices them."},
			[]string{"leaves out volumes", "storage_classes", "not_priced"}},
	} {
		t.Run(name, func(t *testing.T) {
			before := manifestsIn(t, map[string]string{"a.yaml": strings.Replace(set, "SIZE", "20Gi", 1) + c.beside})
			after := manifestsIn(t, map[string]string{"a.yaml": strings.Replace(set, "SIZE", "100Gi", 1) + c.beside})
			t.Chdir(manifestsIn(t, map[string]string{"costroid.yml": "kubernetes: [" + c.cluster + "]\n"}))
			if code, _, stderr := execute(t, "infra", "manifests", "--before", filepath.Join(before, "a.yaml"), "--after", filepath.Join(after, "a.yaml"), "--billed", "billed", "--out", "rows.jsonl"); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if code, _, stderr := execute(t, "infra", "estimate", "--plan", "billed", "--prices", bundle, "--out", "rows.jsonl"); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			_, comment, _ := execute(t, "report", "--preview", "--rows", "rows.jsonl")
			for _, want := range c.says {
				if !strings.Contains(comment, want) {
					t.Errorf("the comment does not say %q:\n%s", want, comment)
				}
			}
			for _, never := range c.never {
				if strings.Contains(comment, never) {
					t.Errorf("the comment says %q:\n%s", never, comment)
				}
			}
		})
	}
}

// The month of a cluster leaves out a deployment whose manifests nobody read.
// The first line names it, and a budget is not said to be kept. Where the
// cluster has no region, the estimate would hold nothing of it either way.
func TestAMonthWithoutADeploymentKeepsNoBudget(t *testing.T) {
	outsideCI(t)
	const service = "apiVersion: v1\nkind: Service\nmetadata: {name: web}\nspec: {type: LoadBalancer}\n"
	const budget = "policy: {infrastructure_budget: {amount: 500, currency: USD}}\n"
	const failed = "Another infrastructure estimate: not available for `shop` (the step before it failed or did not run"
	before := manifestsIn(t, map[string]string{"shop.yaml": service, "web.yaml": podAsking("1")})
	bundle := estimatetest.Bundle(t)
	for name, c := range map[string]struct {
		after          map[string]string
		config, says   string
		missing, never string
	}{
		"beside another": {map[string]string{"web.yaml": podAsking("1") + "---\n" + service}, "kubernetes: [{region: eu-central-1}]\n",
			", without shop, which has no estimate.**", failed, "Within budget"},
		"beside another, with a budget": {map[string]string{"web.yaml": podAsking("1") + "---\n" + service}, budget + "kubernetes: [{region: eu-central-1}]\n",
			"**Not decided, because another estimate is missing: an infrastructure estimate is USD ", failed, "Within budget"},
		"alone": {map[string]string{"web.yaml": podAsking("2")}, "kubernetes: [{region: eu-central-1}]\n",
			"**Kubernetes: the change moves what the pods of 1 deployment ask for. The manifests of 1 more could not be read.**", strings.Replace(failed, "Another i", "I", 1), "**No infrastructure"},
		"no region": {map[string]string{"web.yaml": podAsking("2")}, "kubernetes: [{node: {vcpu: 4, memory_gib: 16, monthly_cost: 100, currency: USD}}]\n",
			"the change asks the cluster for 1 vCPU more", "", "nfrastructure estimate: not available"},
	} {
		t.Run(name, func(t *testing.T) {
			after := manifestsIn(t, c.after)
			t.Chdir(manifestsIn(t, map[string]string{"costroid.yml": c.config}))
			if code, _, stderr := execute(t, "infra", "manifests", "--before", before, "--after", after, "--billed", "billed", "--out", "rows.jsonl"); code != 125 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			// The action prices what the reading wrote, and nothing where it wrote none.
			if _, err := os.Stat("billed"); err == nil {
				execute(t, "infra", "estimate", "--plan", "billed", "--prices", bundle, "--out", "rows.jsonl")
			}
			_, comment, _ := execute(t, "report", "--preview", "--rows", "rows.jsonl")
			if !strings.Contains(comment, c.says) || !strings.Contains(comment, c.missing) || strings.Contains(comment, c.never) {
				t.Errorf("the comment lacks %q or %q, or says %q:\n%s", c.says, c.missing, c.never, comment)
			}
		})
	}
}

// A Service can ask a controller of the team's own for its load balancer. The
// comment and the object then do not say that the estimate prices it, whether or
// not a volume beside it has a price.
func TestALoadBalancerOfAnotherClassIsNotSaidToBePriced(t *testing.T) {
	const service = "---\napiVersion: v1\nkind: Service\nmetadata: {name: web}\nspec: {type: LoadBalancer, loadBalancerClass: example.com/own}\n"
	const claim = "---\napiVersion: v1\nkind: PersistentVolumeClaim\nmetadata: {name: files}\nspec: {storageClassName: gp3, resources: {requests: {storage: 10Gi}}}\n"
	bundle := estimatetest.Bundle(t)
	for name, c := range map[string]struct {
		more string
		says []string
	}{
		"alone":           {service, []string{"The change also asks for 1 load balancer more. The estimate leaves it out, and the job log says why.", "\"not_priced\": {\n          \"of\": \"all\"\n"}},
		"beside a volume": {service + claim, []string{"The estimate leaves out volumes or load balancers that the change moves, and the job log says why.", "\"not_priced\": {\n          \"of\": \"part\"\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			before := manifestsIn(t, map[string]string{"a.yaml": podAsking("1")})
			after := manifestsIn(t, map[string]string{"a.yaml": podAsking("1") + c.more})
			t.Chdir(manifestsIn(t, map[string]string{"costroid.yml": "kubernetes: [{region: eu-central-1}]\n"}))
			if code, _, stderr := execute(t, "infra", "manifests", "--before", filepath.Join(before, "a.yaml"), "--after", filepath.Join(after, "a.yaml"), "--billed", "billed", "--out", "rows.jsonl"); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if code, _, stderr := execute(t, "infra", "estimate", "--plan", "billed", "--prices", bundle, "--out", "rows.jsonl"); code != 0 || !strings.Contains(stderr, "Service web is not priced: its load balancer class is not one of AWS's") {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			_, comment, stderr := execute(t, "report", "--preview", "--rows", "rows.jsonl")
			for _, want := range c.says {
				if !strings.Contains(comment, want) {
					t.Errorf("the comment does not say %q:\n%s\n%s", want, comment, stderr)
				}
			}
			if strings.Contains(comment, "The estimate prices") {
				t.Errorf("the comment says that the estimate prices it:\n%s", comment)
			}
		})
	}
}

// Beside a cluster that costroid.yml states, no line asks for what it says: at a
// terminal the price is one flag away, and a data centre of the team's own has
// none.
func TestInfraManifestsAsksForNothingThatIsStated(t *testing.T) {
	chart, err := filepath.Abs(filepath.Join("..", "..", "internal", "infra", "manifests", "testdata"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	const asked, plan = "The change also asks for 200 GiB more of volumes.", " For their price, write their plan with --billed and run costroid infra estimate on it."
	for cluster, want := range map[string]string{
		"{region: eu-central-1}":                                                 asked + plan + "\n",
		"{region: eu-central-1, billed_by: requests}":                            asked + plan + "\n\nThe cloud bills these pods by what they ask for, so that plan holds them too.\n",
		"{node: {vcpu: 64, memory_gib: 512, price_per_hour: 85, currency: TRY}}": asked + "\n",
	} {
		writeFile(t, "costroid.yml", "kubernetes: ["+cluster+"]\n")
		code, stdout, stderr := execute(t, "infra", "manifests", "--before", filepath.Join(chart, "before.yaml"), "--after", filepath.Join(chart, "after.yaml"))
		if code != 0 || !strings.Contains(stdout, want) || strings.Contains(stdout, "state the cluster's region") {
			t.Errorf("%s: exit %d: %s%s", cluster, code, stdout, stderr)
		}
		if of := strings.Contains(cluster, "billed_by"); of == strings.Contains(stdout, "Where a cluster has nodes of its own") {
			t.Errorf("%s: the line on nodes is wrong:\n%s", cluster, stdout)
		}
	}
}

func TestInfraManifestsSaysWhatItReadsBesideAWrongFile(t *testing.T) {
	side := filepath.Join(manifestsIn(t, map[string]string{"a.yaml": podAsking("1")}), "a.yaml")
	t.Chdir(manifestsIn(t, map[string]string{"costroid.yml": "kubernetes: [{region: eu-central-1, node: e2-standard-4}]\n"}))
	code, stdout, stderr := execute(t, "infra", "manifests", "--before", side, "--after", side)
	if code != 125 || !strings.Contains(stdout, "the change does not move what the pods ask for.") ||
		!strings.Contains(stderr, "so nothing is priced: /kubernetes/0/node: e2-standard-4 is a type of Google Cloud, and the cluster's region is one of AWS") {
		t.Errorf("exit %d: %s%s", code, stdout, stderr)
	}
	if code, _, stderr := execute(t, "infra", "manifests", "--before", side, "--after", side, "--prices", t.TempDir()); code != 125 || !strings.Contains(stderr, "costroid.yml") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}
