package recipelint

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

const (
	kubernetesRecipe = "github-kubernetes.yml"
	manifestsJob     = "costroid:kubernetes"

	// shownChart stands for a chart: the manifests that its stand-in helm
	// prints, with the CPU a pod asks for.
	shownChart  = "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: shop}\nspec:\n  replicas: 2\n  template:\n    spec:\n      containers: [{name: shop, image: shop, resources: {requests: {cpu: CPU, memory: 1Gi}}}]\n"
	shownSecret = "kept-out-of-the-log"
	// deadPriceList has a build of prices fail at once, and reach no network.
	deadPriceList = "COSTROID_PRICE_LIST=http://127.0.0.1:9"
)

// renderStep is the script of the recipe that renders both sides.
func renderStep(t *testing.T) string {
	t.Helper()
	documents, err := parse([]byte(read(t, filepath.Join(recipesDir, kubernetesRecipe))))
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range sequence(field(field(field(documents[0], "jobs"), "plan"), "steps")) {
		if scalarField(step, "name") == "Render" {
			return scalarField(step, "run")
		}
	}
	t.Fatal("the recipe has no step Render")
	return ""
}

// readManifests runs the action's steps on what the recipe rendered: the one that
// reads the manifests, and the one that prices what they bill where that says
// there is something. The first restores no price from the cache.
func readManifests(t *testing.T, s *shell, repository, prices string) (int, string) {
	t.Helper()
	const reads, estimates = "Read the Kubernetes manifests", "Estimate what the manifests bill"
	steps := actionSteps(t)
	if order := []int{steps["Add the infrastructure estimate"].index, steps[reads].index, steps[estimates].index, steps["Keep the rows"].index}; steps[reads].node == nil || !slices.IsSorted(order) {
		t.Errorf("the manifests are read and priced at the steps %v", order)
	}
	path, err := filepath.Abs(actionDir)
	if err != nil {
		t.Fatal(err)
	}
	inputs := newPlanRun(t, s, "", prices).inputs
	inputs["inputs.manifests-before"], inputs["inputs.manifests-after"] = filepath.Join(s.root, "before"), filepath.Join(s.root, "after")
	// The name of a job's plan is of no deployment.
	inputs["inputs.infrastructure-project"] = "ignored"
	for _, output := range []string{"steps.manifests.outputs.cache-key", "steps.manifests.outputs.unavailable", "steps.manifest-prices.outputs.cache-hit", "steps.manifest-prices.outputs.cache-matched-key"} {
		inputs[output] = ""
	}
	outputs := filepath.Join(s.root, "github-output")
	write(t, outputs, "")
	run := func(step string) (int, string) {
		env := append(stepEnv(t, step, s.root, inputs), "PATH="+s.bin+":"+os.Getenv("PATH"), deadPriceList, "GITHUB_ACTION_PATH="+path, "GITHUB_OUTPUT="+outputs)
		return s.runLines(repository, []string{scalarField(steps[step].node, "run")}, env...)
	}
	code, said := run(reads)
	if strings.Contains(read(t, outputs), "billed=true\n") {
		priced, more := run(estimates)
		code, said = max(code, priced), said+more
	}
	return code, said
}

// clusterRun is what a host's job left: how it ended, its log, the note for the
// report, and every file that an artifact takes.
type clusterRun struct {
	failed bool
	log    string
	note   string
	kept   []string
}

// clusterRuns run each host's own lines in repository, a checkout of the merge
// of a change, with costroid itself on PATH.
var clusterRuns = map[string]func(t *testing.T, s *shell, repository, deployments, prices string) clusterRun{
	"GitHub": func(t *testing.T, s *shell, repository, deployments, prices string) clusterRun {
		output, err := inDirectory(t, repository, renderStep(t), "RUNNER_TEMP="+s.root, "PATH="+s.bin+":"+os.Getenv("PATH"), "DEPLOYMENTS="+deployments)
		for _, side := range []string{"before", "after"} {
			keptPrivate(t, filepath.Join(s.root, side))
		}
		code, said := readManifests(t, s, repository, prices)
		return clusterRun{failed: err != nil || code != 0, log: output + said, note: filepath.Join(s.root, "costroid-rows.infrastructure.json")}
	},
	"GitLab": func(t *testing.T, s *shell, repository, deployments, prices string) clusterRun {
		_, root := gitLabTemplate(t)
		job := field(root, manifestsJob)
		install := sequence(field(field(root, ".costroid-install"), "before_script"))
		fail, _, _ := strings.Cut(install[0].Value, "\n")
		lines := []string{fail}
		for _, line := range sequence(field(job, "script")) {
			lines = append(lines, line.Value)
		}
		base, err := inDirectory(t, repository, "git rev-parse HEAD^1")
		if err != nil {
			t.Fatal(err)
		}
		temporary := filepath.Join(s.root, "tmp")
		if err := os.Mkdir(temporary, 0o755); err != nil {
			t.Fatal(err)
		}
		code, output := s.runLines(repository, lines, "PATH="+s.bin+":"+os.Getenv("PATH"), "TMPDIR="+temporary, deadPriceList, "CI_PROJECT_DIR="+repository,
			"CI_MERGE_REQUEST_DIFF_BASE_SHA="+strings.TrimSpace(base), "DEPLOYMENTS="+deployments, "COSTROID_PRICES="+prices)
		if left, err := os.ReadDir(temporary); err != nil || len(left) > 0 {
			t.Errorf("the job left %v in its temporary directory, %v", left, err)
		}
		run := clusterRun{failed: code != 0, log: output, note: filepath.Join(repository, "costroid-rows.infrastructure.json")}
		for _, path := range sequence(field(field(job, "artifacts"), "paths")) {
			// A path that the job did not write is a line in GitLab's log.
			if _, err := os.Stat(filepath.Join(repository, path.Value)); err == nil {
				run.kept = append(run.kept, filepath.Join(repository, path.Value))
			}
		}
		return run
	},
	"Azure Pipelines": func(t *testing.T, s *shell, repository, deployments, prices string) clusterRun {
		_, root := azureTemplate(t)
		temporary := filepath.Join(s.root, "tmp")
		head, err := inDirectory(t, repository, "git rev-parse HEAD^2")
		if err != nil {
			t.Fatal(err)
		}
		env := []string{"PATH=" + s.bin + ":" + os.Getenv("PATH"), "AGENT_TEMPDIRECTORY=" + temporary, "SYSTEM_JOBATTEMPT=1", "COSTROID_PLAN=kubernetes", deadPriceList, "PIPELINE_WORKSPACE=" + s.root, "COSTROID_PRICES=" + prices,
			"SYSTEM_PULLREQUEST_SOURCECOMMITID=" + strings.TrimSpace(head), "DEPLOYMENTS=" + deployments}
		rendered, output := s.runLines(repository, []string{azureScriptOf(azureStep(t, root, "plan", planStep)).Value}, env...)
		for _, side := range []string{"before", "after"} {
			keptPrivate(t, filepath.Join(temporary, "costroid", side))
		}
		read, said := s.runLines(repository, []string{azureScriptOf(azureStep(t, root, "plan", priceStep)).Value}, env...)
		rows := filepath.Join(temporary, "costroid-rows")
		if left, err := os.ReadDir(temporary); err != nil || len(left) != 1 || left[0].Name() != "costroid-rows" {
			t.Errorf("the job left %v in its temporary directory, %v", left, err)
		}
		files, err := filepath.Glob(filepath.Join(rows, "*"))
		if err != nil {
			t.Fatal(err)
		}
		return clusterRun{failed: rendered != 0 || read != 0, log: output + said, note: filepath.Join(rows, "costroid-rows.infrastructure.json"), kept: files}
	},
}

// keptPrivate holds the rendered files of one side to be the job's user's alone.
func keptPrivate(t *testing.T, directory string) {
	t.Helper()
	files, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if info, err := file.Info(); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("the rendered file %s: %v, %v", file.Name(), info.Mode(), err)
		}
	}
}

// mergedRepository is a checkout of the merge of a change, with the files of
// the base and those of the change. A file that the change lacks is removed.
func mergedRepository(t *testing.T, root string, base, change map[string]string) string {
	t.Helper()
	repository := filepath.Join(root, "repository")
	const commit = "git add -A && git -c user.name=a -c user.email=a@example.com commit -q -m "
	write := func(files map[string]string) {
		for name, text := range files {
			writeUnder(t, repository, name, text)
		}
	}
	run := func(script string) {
		if output, err := inDirectory(t, repository, script); err != nil {
			t.Fatalf("%v: %s", err, output)
		}
	}
	write(base)
	run("git init -q -b main . && " + commit + "base && git switch -q -c change")
	run("git rm -q -r .")
	write(change)
	run(commit + "change && git switch -q main && git -c user.name=a -c user.email=a@example.com merge -q --no-ff -m merge change")
	return repository
}

// TestEachHostRendersBothSides runs the lines of each host's recipe in a
// checkout of a merge commit, with stand-ins for helm and kubectl, and then those
// that read what they rendered. A deployment that only the change renders is new.
// One that the change cannot render fails the job, and the report still names it
// and states the others. Neither the log nor an artifact holds anything of what
// was rendered, and a second run in the same checkout answers the same.
func TestEachHostRendersBothSides(t *testing.T) {
	for host, runs := range clusterRuns {
		t.Run(host, func(t *testing.T) {
			s := newShell(t)
			costroidOnPath(t, s)
			s.stub("helm", `echo "reading $3" >&2; cat "$3/rendered.yaml"`)
			s.stub("kubectl", `cat "$2/rendered.yaml"`)
			chart := func(cpu string) string {
				return strings.Replace(shownChart, "CPU", cpu, 1) + "---\napiVersion: v1\nkind: Secret\nmetadata: {name: db}\nstringData: {password: " + shownSecret + "}\n"
			}
			repository := mergedRepository(t, s.root,
				map[string]string{"chart/rendered.yaml": chart("250m"), "broken/rendered.yaml": chart("1")},
				map[string]string{"chart/rendered.yaml": chart("500m"), "k8s/rendered.yaml": chart("1")})
			const deployments = "production helm template shop chart\nstaging kubectl kustomize k8s\n\n# later kubectl kustomize later\nbroken helm template shop broken\n"
			for range 2 {
				run := runs(t, s, repository, deployments, "")
				if !run.failed {
					t.Error("the job passes where the change cannot be rendered")
				}
				if !strings.Contains(run.log, "reading chart\n") || !strings.Contains(run.log, "broken could not be rendered, as the lines above say") || strings.Contains(run.log, "production could not") ||
					!regexp.MustCompile(`staging could not be rendered (on the base branch|on the target branch|where the merge request starts), so all of it counts as new`).MatchString(run.log) {
					t.Errorf("the log says:\n%s", run.log)
				}
				for _, file := range append(run.kept, run.note) {
					if text := read(t, file); strings.Contains(text, shownSecret) || strings.Contains(text, "apiVersion") {
						t.Errorf("%s holds the manifests: %s", file, text)
					}
				}
				if strings.Contains(run.log, shownSecret) || strings.Contains(run.log, "kind:") {
					t.Errorf("the log holds the manifests:\n%s", run.log)
				}
				if output, err := inDirectory(t, repository, "git status --porcelain"); err != nil || strings.Contains(strings.ReplaceAll(output, "?? costroid-rows.", ""), "??") || strings.Contains(output, " M ") {
					t.Errorf("the checkout holds %s, %v", output, err)
				}

				note, err := focusfile.ParseEstimateNote([]byte(read(t, run.note)))
				if err != nil {
					t.Fatal(err)
				}
				said := map[string]string{}
				for _, deployment := range note.Kubernetes.Deployments {
					said[deployment.Name] = fmt.Sprintf("new %t, unread %t", deployment.New, deployment.Unread)
				}
				if want := map[string]string{"production": "new false, unread false", "staging": "new true, unread false", "broken": "new false, unread true"}; !maps.Equal(said, want) {
					t.Errorf("the note names %v", said)
				}
				for _, want := range []string{"Kubernetes, production: the change asks the cluster for 0.5 vCPU more", "Kubernetes, staging: "} {
					if !strings.Contains(run.log, want) {
						t.Errorf("the job does not say %q:\n%s", want, run.log)
					}
				}
				for _, directory := range []string{"tmp", "base", "before", "after"} {
					if err := os.RemoveAll(filepath.Join(s.root, directory)); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

// TestADeploymentNeedsANameOfItsOwn gives two lines one name, and one line a
// name that no file can have. Read, the second line would take the place of the
// first with nothing said, so the job fails and the report names no figure.
func TestADeploymentNeedsANameOfItsOwn(t *testing.T) {
	for host, runs := range clusterRuns {
		for wrong, deployments := range map[string]string{
			"production": "production helm template shop chart\nproduction kubectl kustomize k8s\n",
			"prod/shop":  "prod/shop helm template shop chart\n",
		} {
			s := newShell(t)
			costroidOnPath(t, s)
			s.stub("helm", `cat "$3/rendered.yaml"`)
			s.stub("kubectl", `cat "$2/rendered.yaml"`)
			shown := map[string]string{"chart/rendered.yaml": shownChart, "k8s/rendered.yaml": shownChart}
			run := runs(t, s, mergedRepository(t, s.root, shown, map[string]string{"chart/rendered.yaml": shownChart + "---\n", "k8s/rendered.yaml": shownChart}), deployments, "")
			if !run.failed || !strings.Contains(run.log, "DEPLOYMENTS names "+wrong+" twice, or with a slash: give each line a name of its own") {
				t.Errorf("%s, %s: failed %t:\n%s", host, wrong, run.failed, run.log)
			}
			note, err := focusfile.ParseEstimateNote([]byte(read(t, run.note)))
			if err != nil {
				t.Fatal(err)
			}
			if all := note.Kubernetes.Deployments; len(all) != 1 || !all[0].Unread {
				t.Errorf("%s, %s: the note names %+v", host, wrong, all)
			}
		}
	}
}

// TestTheSampleChartGivesOneTableOnEachHost gives each host's lines the two
// sides of one chart. The three notes are one, so the three comments hold the
// same table, which costroid report prints here from each.
func TestTheSampleChartGivesOneTableOnEachHost(t *testing.T) {
	const rendered = "../infra/manifests/testdata/"
	tables := map[string]string{}
	for host, runs := range clusterRuns {
		s := newShell(t)
		costroidOnPath(t, s)
		s.stub("helm", `cat "$3/rendered.yaml"`)
		repository := mergedRepository(t, s.root, map[string]string{"charts/shop/rendered.yaml": read(t, rendered+"before.yaml")}, map[string]string{"charts/shop/rendered.yaml": read(t, rendered+"after.yaml")})
		run := runs(t, s, repository, "production helm template shop charts/shop\n", "")
		if run.failed || strings.Contains(run.log, "kept-out-of-every-output") {
			t.Fatalf("%s: %s", host, run.log)
		}
		rows := filepath.Join(filepath.Dir(run.note), "costroid-rows.jsonl")
		output, err := inDirectory(t, s.root, filepath.Join(s.bin, "costroid")+" report --preview --rows "+rows+" 2>/dev/null")
		if err != nil {
			t.Fatalf("%s: %v: %s", host, err, output)
		}
		_, table, found := strings.Cut(output, "**Kubernetes")
		table, _, ended := strings.Cut(table, "Costroid is the cost check for pull requests.")
		if !found || !ended || !strings.Contains(table, "asks the cluster for 4.5 vCPU and 9.75 GiB more") || !strings.Contains(table, "| Deployment `shop` |") {
			t.Fatalf("%s: the comment holds no table:\n%s", host, output)
		}
		tables[host] = read(t, run.note) + table
	}
	for host, table := range tables {
		if table != tables["GitHub"] {
			t.Errorf("%s states\n%s\nand GitHub\n%s", host, table, tables["GitHub"])
		}
	}
}

// TestTheSampleClaimsCostTheSameOnEachHost has costroid.yml place the sample
// chart's cluster in a region, on a node. The chart claims 200 GiB more, and each
// host's rows and comment state one price for them and one worth for the room.
func TestTheSampleClaimsCostTheSameOnEachHost(t *testing.T) {
	const rendered = "../infra/manifests/testdata/"
	bundle := estimatetest.Bundle(t)
	stated := map[string]string{}
	for host, runs := range clusterRuns {
		s := newShell(t)
		costroidOnPath(t, s)
		s.stub("helm", `cat "$3/rendered.yaml"`)
		side := func(file string) map[string]string {
			return map[string]string{
				"charts/shop/rendered.yaml": read(t, rendered+file),
				"costroid.yml":              "kubernetes:\n  - name: production\n    region: eu-central-1\n    node: m7g.xlarge\n",
			}
		}
		repository := mergedRepository(t, s.root, side("before.yaml"), side("after.yaml"))
		run := runs(t, s, repository, "production helm template shop charts/shop\n", bundle)
		if run.failed || strings.Contains(run.log, "kept-out-of-every-output") {
			t.Fatalf("%s: %s", host, run.log)
		}
		rows := filepath.Join(filepath.Dir(run.note), "costroid-rows.jsonl")
		if held := read(t, rows); !strings.Contains(held, `"costroid/project":"production"`) || !strings.Contains(held, "PersistentVolumeClaim data-db-2") {
			t.Errorf("%s: the rows are\n%.900s", host, held)
		}
		output, err := inDirectory(t, s.root, filepath.Join(s.bin, "costroid")+" report --preview --rows "+rows+" 2>/dev/null")
		if err != nil {
			t.Fatalf("%s: %v: %s", host, err, output)
		}
		comment, _, ended := strings.Cut(output, "Costroid is the cost check for pull requests.")
		for _, want := range []string{
			"The change adds USD 16.00 a month.", "The change also asks for 200 GiB more of volumes. The estimate prices them.",
			"| `PersistentVolumeClaim data-db-1` |", "room worth USD ",
		} {
			if !ended || !strings.Contains(comment, want) {
				t.Errorf("%s: the comment does not say %q:\n%s", host, want, output)
			}
		}
		stated[host] = read(t, run.note) + comment
	}
	for host, said := range stated {
		if said != stated["GitHub"] {
			t.Errorf("%s states\n%s\nand GitHub\n%s", host, said, stated["GitHub"])
		}
	}
}

// TestPricesThatCannotBeReadLeaveWhatThePodsAskFor has no price list answer. The
// comment then says why there is no estimate, and beside it names the volumes
// that have no price. On GitLab and Azure Pipelines the job passes, as it does
// for a plan.
func TestPricesThatCannotBeReadLeaveWhatThePodsAskFor(t *testing.T) {
	const claim = "---\napiVersion: v1\nkind: PersistentVolumeClaim\nmetadata: {name: data}\nspec: {storageClassName: gp3, resources: {requests: {storage: SIZE}}}\n"
	for host, runs := range clusterRuns {
		t.Run(host, func(t *testing.T) {
			s := newShell(t)
			costroidOnPath(t, s)
			s.stub("helm", `cat "$3/rendered.yaml"`)
			side := func(cpu, size string) map[string]string {
				return map[string]string{"chart/rendered.yaml": strings.NewReplacer("CPU", cpu, "SIZE", size).Replace(shownChart + claim), "costroid.yml": "kubernetes:\n  - region: eu-central-1\n"}
			}
			repository := mergedRepository(t, s.root, side("250m", "10Gi"), side("500m", "30Gi"))
			run := runs(t, s, repository, "production helm template shop chart\n", "")
			note, err := focusfile.ParseEstimateNote([]byte(read(t, run.note)))
			if err != nil {
				t.Fatal(err)
			}
			if run.failed && host != "GitHub" || note.Reason != "prices_not_built" || len(note.Kubernetes.Deployments) != 1 || note.Kubernetes.Deployments[0].Unread {
				t.Errorf("failed %t, the note is %+v:\n%s", run.failed, note, run.log)
			}
			rows := filepath.Join(filepath.Dir(run.note), "costroid-rows.jsonl")
			comment, err := inDirectory(t, s.root, filepath.Join(s.bin, "costroid")+" report --preview --rows "+rows+" 2>/dev/null")
			if err != nil || !strings.Contains(comment, "**No infrastructure estimate: the prices the plan needs could not be built") ||
				!strings.Contains(comment, "The change also asks for 20 GiB more of volumes. There is no price for them this time.") || strings.Contains(comment, "The estimate prices them.") {
				t.Errorf("%v: the comment reads\n%s", err, comment)
			}
		})
	}
}

// TestGitLabSendsNothingWhereManifestsLeaveNoRow gives ingest the empty rows of
// manifests whose cluster has no region, and then the missing rows of an agent's
// job that failed, which are a failure still.
func TestGitLabSendsNothingWhereManifestsLeaveNoRow(t *testing.T) {
	s := newShell(t)
	s.stub("curl", "echo sent; exit 1")
	write(t, filepath.Join(s.root, "costroid-rows.jsonl"), "")
	if code, output := s.gitlabScript("costroid:ingest", "COSTROID_AGENT=none", "COSTROID_PLAN=kubernetes"); code != 0 || !strings.Contains(output, "left no rows to send") || strings.Contains(output, "sent") {
		t.Errorf("manifests with no region: exit %d: %s", code, output)
	}
	if code, output := s.gitlabScript("costroid:ingest", "COSTROID_AGENT=claude", "COSTROID_PLAN=terraform"); code == 0 {
		t.Errorf("an agent with no rows: exit %d: %s", code, output)
	}
}

// TestGitLabReadsManifestsWithNoCredential holds the job to what its comment
// says: no environment, so no credential scoped to one, no fork, no other
// pipeline than a merge request's, and the target branch where GitLab tests the
// merged result.
func TestGitLabReadsManifestsWithNoCredential(t *testing.T) {
	_, root := gitLabTemplate(t)
	job := field(root, manifestsJob)
	if name := environmentName(chain(root, job)); name != "" {
		t.Errorf("the job runs in the environment %q", name)
	}
	var conditions []string
	for _, rule := range sequence(field(job, "rules")) {
		conditions = append(conditions, scalarField(rule, "if")+" "+scalarField(rule, "when"))
	}
	if want := []string{
		`$CI_PIPELINE_SOURCE != "merge_request_event" never`,
		`$CI_MERGE_REQUEST_SOURCE_PROJECT_ID != $CI_MERGE_REQUEST_PROJECT_ID never`,
		`$COSTROID_AGENT == "none" && $COSTROID_PLAN =~ /^(terraform )?kubernetes$/ `,
	}; !slices.Equal(conditions, want) {
		t.Errorf("the job runs on %q", conditions)
	}
	if script := text(field(job, "script")); !strings.Contains(script, "merged_result | merge_train) base=$(git rev-parse HEAD^1)") {
		t.Error("the job reads another base where GitLab tests the merged result")
	}
}

// TestAChartMayTakeItsDependenciesFromAnyHost holds lint to pass a registry in
// a job that runs no agent, and to name it beside one.
func TestAChartMayTakeItsDependenciesFromAnyHost(t *testing.T) {
	const host = "            tuf-repo-cdn.sigstore.dev:443\n"
	source := strings.Replace(read(t, filepath.Join(recipesDir, kubernetesRecipe)), host, host+"            charts.example.com:443\n", 1)
	if notes := LintBytes("x.yml", []byte(source)).Notes; len(notes) != 0 {
		t.Errorf("with no agent, lint notes %v", notes)
	}
	const step = "      - name: Read the manifests\n"
	beside := strings.Replace(source, step, "      - run: claude -p review\n"+step, 1)
	if notes := LintBytes("x.yml", []byte(beside)).Notes; beside == source || !slices.ContainsFunc(notes, func(f Finding) bool { return f.Rule == RuleEgressEndpoint }) {
		t.Errorf("beside an agent, lint notes %v", notes)
	}
}

func writeUnder(t *testing.T, root, name, text string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, path, text)
}

// TestTheKubernetesRecipeHoldsNoSecret holds the job that runs for a fork to what
// its comment says, and lint to the three ways its two inputs reach no report.
func TestTheKubernetesRecipeHoldsNoSecret(t *testing.T) {
	source := read(t, filepath.Join(recipesDir, kubernetesRecipe))
	job, _, _ := strings.Cut(source, "\n  ingest:\n")
	if job == source || strings.Contains(job, "secrets.") || strings.Contains(job, "id-token") {
		t.Error("the job that renders the manifests reads a secret or asks for a token")
	}
	const before, after = "          manifests-before: ${{ runner.temp }}/before\n", "          manifests-after: ${{ runner.temp }}/after\n"
	for _, change := range []edit{
		{"no base", before, "", RuleInfrastructureFile},
		{"no change", after, "", RuleInfrastructureFile},
		{"a stage that keeps no rows", "stage: estimate", "stage: report", RuleInfrastructureFile},
	} {
		t.Run(change.name, func(t *testing.T) {
			edited := strings.Replace(source, change.from, change.to, 1)
			notes := LintBytes("x.yml", []byte(edited)).Findings
			if edited == source || !slices.ContainsFunc(notes, func(f Finding) bool { return f.Rule == change.rule && strings.Contains(f.String(), "manifests-") }) {
				t.Errorf("lint says %v", notes)
			}
		})
	}
}

// TestActionPricesWhatTheManifestsBill gives the action the manifests of two
// deployments and the cluster of one. That one's volume is priced into the rows
// as a project of its name, the room on its node into the note, which says so of
// it alone. The plans in between hold no more than sizes, and stay on the runner.
func TestActionPricesWhatTheManifestsBill(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	const claim = "apiVersion: v1\nkind: PersistentVolumeClaim\nmetadata: {name: data}\nspec: {storageClassName: gp3, resources: {requests: {storage: SIZE}}}\n"
	const pod = "---\napiVersion: v1\nkind: Pod\nmetadata: {name: web}\nspec: {containers: [{resources: {requests: {cpu: VCPU}}}]}\n"
	for _, name := range []string{"production", "staging"} {
		writeUnder(t, s.root, "before/"+name+".yaml", strings.NewReplacer("SIZE", "100Gi", "VCPU", "1").Replace(claim+pod))
		writeUnder(t, s.root, "after/"+name+".yaml", strings.NewReplacer("SIZE", "300Gi", "VCPU", "3").Replace(claim+pod))
	}
	write(t, filepath.Join(s.root, "costroid.yml"), "kubernetes:\n  - name: production\n    region: eu-central-1\n    node: m7g.xlarge\n")

	if code, said := readManifests(t, s, s.root, estimatetest.Bundle(t)); code != 0 {
		t.Fatalf("exit %d: %s", code, said)
	}
	rows := read(t, filepath.Join(s.root, "costroid-rows.jsonl"))
	if !strings.Contains(rows, `"costroid/project":"production"`) || !strings.Contains(rows, "PersistentVolumeClaim data") || strings.Contains(rows, "staging") {
		t.Errorf("the rows are\n%.900s", rows)
	}
	note, err := focusfile.ParseEstimateNote([]byte(read(t, filepath.Join(s.root, "costroid-rows.infrastructure.json"))))
	if err != nil {
		t.Fatal(err)
	}
	priced := map[string]string{}
	for _, d := range note.Kubernetes.Deployments {
		priced[d.Name] = d.Priced
		if on := d.Node != nil && d.Node.Unpriced == "" && d.Node.CPU == 4000; on != (d.Name == "production") {
			t.Errorf("%s has the node %+v", d.Name, d.Node)
		}
	}
	if want := map[string]string{"production": focusfile.PricedApart, "staging": ""}; !maps.Equal(priced, want) {
		t.Errorf("the note says %v, want %v", priced, want)
	}
}

// TestTheRecipeInstallsCostroidForACommandThatCallsIt holds that a line for a
// cluster that Flux syncs finds costroid before both sides are rendered, and that
// the other lines wait for no install.
func TestTheRecipeInstallsCostroidForACommandThatCallsIt(t *testing.T) {
	documents, err := parse([]byte(read(t, filepath.Join(recipesDir, kubernetesRecipe))))
	if err != nil {
		t.Fatal(err)
	}
	installs, renders := -1, -1
	for n, step := range sequence(field(field(field(documents[0], "jobs"), "plan"), "steps")) {
		switch {
		case scalarField(field(step, "with"), "stage") == "install":
			installs = n
			if got, want := scalarField(step, "if"), "contains(env.DEPLOYMENTS, 'costroid infra flux')"; got != want {
				t.Errorf("costroid is installed if %q, want %q", got, want)
			}
		case scalarField(step, "name") == "Render":
			renders = n
		}
	}
	if installs < 0 || installs > renders {
		t.Errorf("costroid is installed at step %d and called at step %d", installs, renders)
	}
}
