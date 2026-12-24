package main

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/recipelint"
)

// awsPlan is Terraform that names a cloud with prices.
const awsPlan = "provider \"aws\" {\n  region = \"eu-central-1\"\n}\n" + vpc

// pods is a workload of that many pods, each of half a vCPU.
func pods(count int) string {
	return fmt.Sprintf(aDeployment+"spec: {replicas: %d, template: {spec: {containers: [{name: web, resources: {requests: {cpu: 500m, memory: 1Gi}}}]}}}\n", count)
}

// fluxFiles are a cluster that Flux syncs, with one workload.
var fluxFiles = map[string]string{
	"clusters/live/apps.yaml": "apiVersion: source.toolkit.fluxcd.io/v1\nkind: GitRepository\nmetadata: {name: flux-system, namespace: flux-system}\nspec: {url: \"https://github.com/acme/app\", interval: 1m}\n---\n" +
		"apiVersion: kustomize.toolkit.fluxcd.io/v1\nkind: Kustomization\nmetadata: {name: flux-system, namespace: flux-system}\nspec: {path: ./clusters/live, interval: 10m, prune: true, sourceRef: {kind: GitRepository, name: flux-system}}\n---\n" +
		"apiVersion: kustomize.toolkit.fluxcd.io/v1\nkind: Kustomization\nmetadata: {name: apps, namespace: flux-system}\n" +
		"spec: {path: ./apps, interval: 10m, prune: true, sourceRef: {kind: GitRepository, name: flux-system}}\n",
	"apps/web.yaml": pods(2),
}

// aRepository is one with a commit, a remote on the host and the files, and with
// the file that init writes committed to main.
func aRepository(t *testing.T, host string, files ...map[string]string) (root, said string) {
	t.Helper()
	root = t.TempDir()
	for _, some := range files {
		for file, text := range some {
			writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
		}
	}
	runGit(t, root, "init", "--quiet", "--initial-branch=main")
	runGit(t, root, "remote", "add", "origin", map[string]string{githubHost: "https://github.com/acme/app.git", gitlabHost: "https://gitlab.com/acme/app.git", azureHost: "https://dev.azure.com/acme/app/_git/app"}[host])
	writeFile(t, filepath.Join(root, ".git", "info", "exclude"), "costroid-*\n")
	committed(t, root)
	code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, host, "--agent", noAgent)
	if code != 0 {
		t.Fatalf("%s: init exits %d: %s", host, code, stderr)
	}
	return root, strings.Join(strings.Fields(stdout+stderr), " ")
}

// credentialIn finds what gives a job a secret or signs it in to a cloud.
var credentialIn = regexp.MustCompile(`secrets\.|id-token|id_tokens|Connection|parameters\.secrets|costroid-plan"|name: costroid-plan\b|AWS_|ARM_`)

// TestInitChecksAPlanAndAClusterTogether runs init on each host where a
// repository holds a cloud's Terraform and a cluster, and holds the jobs apart.
func TestInitChecksAPlanAndAClusterTogether(t *testing.T) {
	for host, says := range map[string][]string{
		githubHost: {"so the workflow checks both, and one comment states them with one month. A first job reads which files a pull request changes, and a side it does not touch does not run."},
		gitlabHost: {"so the pipeline checks both, and one comment states them with one month. A first job reads which files a merge request changes, and the job of a side it does not touch ends at once."},
		azureHost:  {"so the pipeline checks both, and one comment states them with one month. A first job reads which files a pull request changes, and a side it does not touch does not run."},
	} {
		for name, terraform := range map[string]map[string]string{
			"one":     {"terraform/live/main.tf": awsPlan},
			"several": {"terraform/live/main.tf": awsPlan, "terraform/dns/main.tf": awsPlan},
		} {
			t.Run(host+"/"+name, func(t *testing.T) {
				root, said := aRepository(t, host, terraform, fluxFiles)
				for _, want := range append(says, "This repository holds Terraform and Kubernetes manifests", "For what the pods cost, uncomment kubernetes in costroid.yml") {
					if !strings.Contains(said, want) {
						t.Errorf("init does not say %q: %s", want, said)
					}
				}
				if strings.Contains(said, clustersToo) {
					t.Errorf("init says that it does not read the manifests: %s", said)
				}
				written := readFile(t, filepath.Join(root, filepath.FromSlash(initOut[host])))
				if got := strings.Join(writtenDeployments(t, written), "\n"); got != "live costroid infra flux clusters/live" {
					t.Errorf("DEPLOYMENTS holds %q", got)
				}
				if host == githubHost {
					if findings := recipelint.LintBytes("costroid.yml", []byte(written)).Findings; len(findings) != 0 {
						t.Error(findings)
					}
				}
				held := heldBy(t, host, written)
				for _, job := range []string{"changed", "kubernetes"} {
					if found := credentialIn.FindString(held[job]); held[job] == "" || found != "" {
						t.Errorf("the job %s holds %q:\n%s", job, found, held[job])
					}
				}
				if !credentialIn.MatchString(held["plan"]) {
					t.Errorf("the plan job holds no credential:\n%s", held["plan"])
				}
				if _, stdout, _ := runDoctor(t, root, ghHost("", "")); strings.Contains(stdout, "does not plan") || strings.Contains(stdout, "does not exist") {
					t.Errorf("doctor says:\n%s", stdout)
				}
			})
		}
	}
}

// heldBy is the text of each job, by the name GitHub's file gives it.
func heldBy(t *testing.T, host, written string) map[string]string {
	t.Helper()
	document, held := decodeYAML(t, written), map[string]string{}
	switch host {
	case githubHost:
		for name, job := range document["jobs"].(map[string]any) {
			held[name] = fmt.Sprint(job)
		}
	case gitlabHost:
		for of, name := range map[string]string{"changed": "costroid:changed", "plan": "costroid:terraform", "kubernetes": "costroid:kubernetes"} {
			held[of] = fmt.Sprint(document[name])
		}
		held["plan"] += fmt.Sprint(document[".costroid-plan"])
	default:
		for _, one := range document["jobs"].([]any) {
			job := one.(map[string]any)
			held[job["job"].(string)] = fmt.Sprint(job)
		}
	}
	return held
}

// TestInitReadsTheClusterAloneBesideNoPricedCloud has Terraform of a provider
// with no prices here, so a plan would ask for a credential and price nothing.
func TestInitReadsTheClusterAloneBesideNoPricedCloud(t *testing.T) {
	const dns = "provider \"cloudflare\" {\n}\n"
	for host := range clusterHosts {
		root, said := aRepository(t, host, map[string]string{"zone/main.tf": dns}, fluxFiles)
		if want := "The Terraform in zone names no cloud that Costroid prices, so the "; !strings.Contains(said, want) || !strings.Contains(said, "does not plan it.") || strings.Contains(said, clustersToo) {
			t.Errorf("%s: init says: %s", host, said)
		}
		file := initOut[host]
		if written := readFile(t, filepath.Join(root, filepath.FromSlash(file))); strings.Contains(written, "TF_DIRECTORY: zone") || !strings.Contains(written, " live costroid infra flux clusters/live\n") {
			t.Errorf("%s: init wrote:\n%s", host, written)
		}
		// Doctor is quiet until a cloud with prices comes in.
		if _, stdout, _ := runDoctor(t, root, ghHost("", "")); strings.Contains(stdout, "does not plan") {
			t.Errorf("%s: doctor says:\n%s", host, stdout)
		}
		writeFile(t, filepath.Join(root, "network", "main.tf"), awsPlan)
		if _, stdout, _ := runDoctor(t, root, ghHost("", "")); !strings.Contains(stdout, "warn: "+file+" does not plan the Terraform in network, which names AWS, so no comment prices it: ") {
			t.Errorf("%s: doctor does not name the new Terraform:\n%s", host, stdout)
		}
	}
}

// TestInitRunsBothJobsBesideAPlanOfAnotherKind has a Pulumi project, whose
// files Costroid does not follow, so nothing tells what a change reaches.
func TestInitRunsBothJobsBesideAPlanOfAnotherKind(t *testing.T) {
	pulumi := map[string]string{"infra/Pulumi.yaml": "name: shop\nruntime: nodejs\n"}
	root, said := aRepository(t, githubHost, pulumi, fluxFiles)
	written := readFile(t, filepath.Join(root, filepath.FromSlash(initOut[githubHost])))
	if findings := recipelint.LintBytes("costroid.yml", []byte(written)).Findings; len(findings) != 0 {
		t.Error(findings)
	}
	if strings.Contains(written, "  changed:\n") || strings.Count(written, "    needs: [plan, kubernetes]\n") != 2 || !strings.Contains(said, "This repository holds a Pulumi project and Kubernetes manifests, so the workflow checks both, and one comment states them with one month. Both jobs run on each pull request, whichever side it changes.") {
		t.Errorf("init says %s\nand wrote:\n%s", said, written)
	}
	for _, host := range []string{gitlabHost, azureHost} {
		if _, said := aRepository(t, host, pulumi, fluxFiles); !strings.Contains(said, clustersToo) {
			t.Errorf("%s: init does not say that it leaves the cluster out: %s", host, said)
		}
	}
}

// oneSide are a change each and what the first job then lets run.
var oneSide = map[string]struct {
	files      []string
	plans      bool
	kubernetes bool
}{
	"neither":             {[]string{".github/CODEOWNERS", "terraform/dev/new.tf"}, false, false},
	"the plan alone":      {[]string{"terraform/live/new.tf"}, true, false},
	"the cluster alone":   {[]string{"apps/web.yaml"}, false, true},
	"both":                {[]string{"terraform/live/new.tf", "apps/web.yaml"}, true, true},
	"Terraform's chart":   {[]string{"charts/shop/values.yaml"}, true, true},
	"the check's own set": {[]string{"costroid.yml"}, true, true},
}

// TestTheFirstJobLetsEachSideRun runs the first job's script of each host's file
// in a real shell, over the merge of a real branch, and then the job that reads
// the manifests, where it runs.
func TestTheFirstJobLetsEachSideRun(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	// The runners hold helm and kubectl. These two print the files that a
	// kustomization lists, and nothing of a chart.
	tools := t.TempDir()
	script(t, filepath.Join(tools, "helm"), "exit 0\n")
	script(t, filepath.Join(tools, "kubectl"), "for last; do :; done\ncd \"$last\"\nsed -n 's/^ *- //p' kustomization.yaml | while read -r file; do echo ---; cat \"$file\"; done\n")
	onPath := strings.Replace(costroidOnPath(t), "PATH=", "PATH="+tools+":", 1)
	chart := map[string]string{
		"terraform/live/main.tf": awsPlan + "resource \"helm_release\" \"shop\" {\n  name = \"shop\"\n  chart = \"../../charts/shop\"\n}\n",
		"charts/shop/Chart.yaml": aChart, "charts/shop/values.yaml": "a: 1\n",
	}
	for host := range clusterHosts {
		for name, more := range map[string]map[string]string{"one": nil, "several": {"terraform/dns/main.tf": awsPlan}} {
			root, _ := aRepository(t, host, chart, fluxFiles, more)
			committed(t, root)
			runGit(t, root, "remote", "set-url", "origin", root)
			document := decodeYAML(t, readFile(t, filepath.Join(root, filepath.FromSlash(initOut[host]))))
			for _, change := range slices.Sorted(maps.Keys(oneSide)) {
				want := oneSide[change]
				t.Run(host+"/"+name+"/"+change, func(t *testing.T) {
					runGit(t, root, "checkout", "--quiet", "--force", "-B", "change", "main")
					for _, file := range want.files {
						text := "# changed\n"
						if file == "apps/web.yaml" {
							text = pods(3)
						}
						writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
					}
					head := committed(t, root)
					runGit(t, root, "checkout", "--quiet", "--detach", "main")
					runGit(t, root, "-c", "user.name=a", "-c", "user.email=a@example.com", "merge", "--quiet", "--no-ff", "--message", "x", head)
					shell := &sideShell{t: t, bash: bash, root: root, document: document, scratch: t.TempDir(), env: []string{onPath, "SYSTEM_PULLREQUEST_SOURCECOMMITID=" + head, "CI_MERGE_REQUEST_DIFF_BASE_SHA=" + runGit(t, root, "rev-parse", "main")}}
					plans, kubernetes, note := shell.first(host)
					if plans != want.plans || kubernetes != want.kubernetes {
						t.Errorf("plans run: %v, want %v. The manifests are read: %v, want %v", plans, want.plans, kubernetes, want.kubernetes)
					}
					if read, err := focusfile.ParseEstimateNote([]byte(note)); err != nil {
						t.Errorf("the first job's note: %v: %s", err, note)
					} else if left := read.Unchanged; (left != nil && left.Kubernetes) == want.kubernetes {
						t.Errorf("the note leaves out %+v", left)
					}
					if !kubernetes || change != "the cluster alone" {
						return
					}
					shell.scratch = t.TempDir()
					if note := shell.cluster(host); !strings.Contains(note, `1500`) {
						t.Errorf("the note of the manifests is %s", note)
					}
				})
			}
		}
	}
}

// sideShell runs the scripts of a file init wrote.
type sideShell struct {
	t                   *testing.T
	bash, root, scratch string
	document            map[string]any
	env                 []string
}

func (s *sideShell) run(script string, env ...string) string {
	s.t.Helper()
	cmd := exec.Command(s.bash, "-e", "-o", "pipefail", "-c", script)
	cmd.Dir = s.root
	cmd.Env = append(append(append(os.Environ(), "HTTPS_PROXY=http://127.0.0.1:9", "HOME="+s.scratch), s.env...), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		s.t.Fatalf("%v: %s%s", err, &stdout, &stderr)
	}
	return stdout.String()
}

// variables are the string variables of a mapping, as a shell gets them.
func variables(of any) []string {
	var set []string
	values, _ := of.(map[string]any)
	for name, value := range values {
		if text, ok := value.(string); ok {
			set = append(set, name+"="+text)
		}
	}
	return set
}

// azureSteps are the scripts of a job on Azure Pipelines by their names.
func (s *sideShell) azureSteps(job string) map[string]string {
	scripts := map[string]string{}
	for _, one := range s.document["jobs"].([]any) {
		if held := one.(map[string]any); held["job"] == job {
			for _, step := range held["steps"].([]any) {
				if text, ok := step.(map[string]any)["bash"].(string); ok {
					scripts[step.(map[string]any)["displayName"].(string)] = text
				}
			}
		}
	}
	return scripts
}

// first runs the first job. It says whether a plan runs and whether the
// manifests are read, and gives the note the job keeps.
func (s *sideShell) first(host string) (plans, kubernetes bool, note string) {
	s.t.Helper()
	switch host {
	case githubHost:
		output, script := filepath.Join(s.scratch, "output"), ""
		for _, one := range s.document["jobs"].(map[string]any)["changed"].(map[string]any)["steps"].([]any) {
			if text, ok := one.(map[string]any)["run"].(string); ok {
				script += text
			}
		}
		s.run(script, append(variables(s.document["env"]), "RUNNER_TEMP="+s.scratch, "GITHUB_OUTPUT="+output, "GITHUB_REPOSITORY=acme/app", "GITHUB_WORKFLOW_REF=acme/app/"+initOut[host]+"@refs/pull/1/merge")...)
		said := readFile(s.t, output)
		return !strings.Contains(said, "plans=[]\n"), strings.Contains(said, "kubernetes=true\n"), s.noteIn(s.scratch)
	case gitlabHost:
		job := s.document["costroid:changed"].(map[string]any)
		env := append(variables(job["variables"]), variables(s.document["costroid:kubernetes"].(map[string]any)["variables"])...)
		s.run(job["script"].([]any)[0].(string), env...)
		listed, err := filepath.Glob(filepath.Join(s.root, "costroid-plans", "[0-9]*.sh"))
		if err != nil {
			s.t.Fatal(err)
		}
		_, err = os.Stat(filepath.Join(s.root, "costroid-plans", "kubernetes.sh"))
		return len(listed) > 0, err == nil, s.noteIn(filepath.Join(s.root, "costroid-rows"))
	default:
		said := s.run(s.azureSteps("changed")["Read the change"], append(variables(s.document["variables"]), "AGENT_TEMPDIRECTORY="+s.scratch)...)
		return strings.Contains(said, "variable=plans;isOutput=true]true"), strings.Contains(said, "variable=kubernetes;isOutput=true]true"), s.noteIn(filepath.Join(s.scratch, "costroid-rows"))
	}
}

// cluster runs the job that reads the manifests and gives the note it keeps.
func (s *sideShell) cluster(host string) string {
	s.t.Helper()
	switch host {
	case githubHost:
		steps := s.document["jobs"].(map[string]any)["kubernetes"].(map[string]any)["steps"].([]any)
		i := slices.IndexFunc(steps, func(step any) bool { return step.(map[string]any)["name"] == "Render" })
		s.run(steps[i].(map[string]any)["run"].(string), append(variables(s.document["env"]), "RUNNER_TEMP="+s.scratch)...)
		return s.run(`costroid infra manifests --before "$RUNNER_TEMP/before" --after "$RUNNER_TEMP/after" --out "$RUNNER_TEMP/rows.jsonl" >&2; cat "$RUNNER_TEMP/rows.infrastructure.json"`, "RUNNER_TEMP="+s.scratch)
	case gitlabHost:
		job := s.document["costroid:kubernetes"].(map[string]any)
		s.run("fail() { echo \"$1\" >&2; exit 1; }\n"+job["before_script"].([]any)[0].(string)+job["script"].([]any)[0].(string),
			append(variables(job["variables"]), "CI_PROJECT_DIR="+s.root, "COSTROID_PLAN=terraform kubernetes")...)
		return readFile(s.t, filepath.Join(s.root, "costroid-rows", "kubernetes.infrastructure.json"))
	default:
		steps := s.azureSteps("kubernetes")
		env := append(variables(s.document["variables"]), "AGENT_TEMPDIRECTORY="+s.scratch, "PIPELINE_WORKSPACE="+s.scratch, "COSTROID_PLAN=kubernetes", "COSTROID_PROJECT=kubernetes", "SYSTEM_JOBATTEMPT=1")
		s.run(steps["Plan"], env...)
		if said := s.run(steps["Price it"], env...); !strings.Contains(said, "variable=costroidArtifact]costroid-rows-") {
			s.t.Errorf("the job names no artifact of its own: %s", said)
		}
		return s.noteIn(filepath.Join(s.scratch, "costroid-rows"))
	}
}

// noteIn is the one note of a directory.
func (s *sideShell) noteIn(directory string) string {
	s.t.Helper()
	notes, err := filepath.Glob(filepath.Join(directory, "*.infrastructure.json"))
	if err != nil || len(notes) != 1 {
		s.t.Fatalf("%s holds the notes %v (%v)", directory, notes, err)
	}
	return readFile(s.t, notes[0])
}

// TestOneCommentHoldsBothSides posts what the jobs of a run keep, for a change
// to each side, to both, and where the job of one side fails.
func TestOneCommentHoldsBothSides(t *testing.T) {
	const (
		list      = "- directory: terraform/live\n- directory: terraform/dns\n"
		month     = "USD 91.68 for 2026-12"
		asks      = "the change asks the cluster for 2 vCPU more."
		noCluster = "This month leaves out the Kubernetes deployments that the pull request does not change."
		noPlans   = "This month leaves out the 2 Terraform plans that the pull request does not change."
		missing   = "nfrastructure estimate: not available"
	)
	plan := projectPlan(t)
	before, after := manifestsIn(t, map[string]string{"live.yaml": podAsking("1")}), manifestsIn(t, map[string]string{"live.yaml": podAsking("3")})
	cases := map[string]struct {
		files         []string
		planned, read bool
		after, result string
		says, never   []string
	}{
		"the plan alone":    {[]string{"terraform/live/main.tf", "terraform/dns/main.tf"}, true, false, "", "success", []string{month, noCluster}, []string{asks, missing}},
		"the cluster alone": {[]string{"clusters/live/apps.yaml"}, false, true, after, "success", []string{asks}, []string{month, missing, "This month"}},
		// What a cluster bills apart from its nodes makes a month.
		"the cluster's own": {[]string{"clusters/live/apps.yaml"}, true, true, after, "success", []string{month, asks, noPlans}, []string{missing}},
		"both":              {[]string{"terraform/live/main.tf", "terraform/dns/main.tf", "clusters/live/apps.yaml"}, true, true, after, "success", []string{month, asks}, []string{"This month leaves out", missing}},
		"the plan fails":    {[]string{"terraform/live/main.tf", "terraform/dns/main.tf", "clusters/live/apps.yaml"}, false, true, after, "failure", []string{asks, "the plan ended in an error"}, []string{month, "This month leaves out"}},
		"the cluster fails": {[]string{"terraform/live/main.tf", "terraform/dns/main.tf", "clusters/live/apps.yaml"}, true, true, manifestsIn(t, nil), "failure", []string{month, "the manifests of this commit could not be read"}, []string{asks, missing}},
	}
	kept := map[string]string{}
	t.Chdir(bothSides(t))
	for name, c := range cases {
		kept[name] = t.TempDir()
		at := func(file string) string { return filepath.Join(kept[name], file) }
		changedPlans(t, list, []string{"--deployments", writeTemp(t, "deployments", "live costroid infra flux clusters/live\n"), "--variables", filepath.Join(t.TempDir(), "changed"), "--out", at("costroid-rows-0000000000000000.jsonl")}, c.files...)
		if c.planned {
			done(t, append(plan(at("live.jsonl")), "--project", "terraform/live")...)
		} else if c.result == "failure" {
			done(t, missingPlan(at("live.jsonl"), "--project", "terraform/live")...)
		}
		if c.read {
			// It exits 125 where the change renders nothing.
			execute(t, "infra", "manifests", "--before", before, "--after", c.after, "--out", at("cluster.jsonl"))
		}
	}
	inPullRequest(t)
	for name, c := range cases {
		stub := reportEnvironment(t, pullRequestEvent())
		code, _, stderr := execute(t, "report", "--rows", kept[name], "--agent-result", noAgentRuns, "--plan-result", c.result)
		if code != 0 || len(stub.Checks) != 1 || len(stub.Comments) != 1 {
			t.Fatalf("%s: exit %d, %d checks, %d comments: %s", name, code, len(stub.Checks), len(stub.Comments), stderr)
		}
		body := stub.Comments[0].Body
		for _, want := range c.says {
			if !strings.Contains(body, want) {
				t.Errorf("%s: the comment lacks %q:\n%s", name, want, body)
			}
		}
		for _, never := range c.never {
			if strings.Contains(body, never) {
				t.Errorf("%s: the comment holds %q:\n%s", name, never, body)
			}
		}
	}
}
