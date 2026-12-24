package recipelint

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
)

const (
	kubernetesRecipe = "github-kubernetes.yml"

	// shownChart stands for a chart: the manifests that its stand-in helm
	// prints, with the CPU a pod asks for.
	shownChart  = "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: shop}\nspec:\n  replicas: 2\n  template:\n    spec:\n      containers: [{name: shop, image: shop, resources: {requests: {cpu: CPU, memory: 1Gi}}}]\n"
	shownSecret = "kept-out-of-the-log"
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

// readManifests runs the action's step on what the recipe rendered, and answers
// the note it leaves for the report.
func readManifests(t *testing.T, s *shell, project string) (int, string, focusfile.EstimateNote) {
	t.Helper()
	step := actionSteps(t)["Read the Kubernetes manifests"]
	if step.node == nil {
		t.Fatal("action.yml has no step that reads the manifests")
	}
	if keep := actionSteps(t)["Keep the rows"]; step.index > keep.index || step.index < actionSteps(t)["Add the infrastructure estimate"].index {
		t.Errorf("the manifests are read at step %d", step.index)
	}
	var env []string
	for _, item := range entries(field(step.node, "env")) {
		value := strings.NewReplacer("${{ inputs.manifests-before }}", filepath.Join(s.root, "before"), "${{ inputs.manifests-after }}", filepath.Join(s.root, "after"),
			"${{ inputs.infrastructure-project }}", project).Replace(onRunner(item.value.Value, s.root))
		env = append(env, item.key.Value+"="+value)
	}
	code, output := s.runScript(scalarField(step.node, "run"), env...)
	note, err := focusfile.ParseEstimateNote([]byte(read(t, filepath.Join(s.root, "costroid-rows.infrastructure.json"))))
	if err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	return code, output, note
}

// TestTheKubernetesRecipeRendersBothSides runs the recipe's step in a checkout
// of a merge commit, with stand-ins for helm and kubectl, then the action's step
// on what it rendered. A deployment that only the change renders is new. One
// that the change cannot render fails the job, and the report still names it
// and states the others. The log holds nothing of what was rendered.
func TestTheKubernetesRecipeRendersBothSides(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	s.stub("helm", `echo "reading $3" >&2; cat "$3/rendered.yaml"`)
	s.stub("kubectl", `cat "$2/rendered.yaml"`)
	repository := filepath.Join(s.root, "repository")
	for name, text := range map[string]string{
		"chart/rendered.yaml":  strings.Replace(shownChart, "CPU", "250m", 1) + "---\napiVersion: v1\nkind: Secret\nmetadata: {name: db}\nstringData: {password: " + shownSecret + "}\n",
		"broken/rendered.yaml": shownChart,
	} {
		writeUnder(t, repository, name, text)
	}
	const commit = " && git -c user.name=a -c user.email=a@example.com commit -q "
	if output, err := inDirectory(t, repository, "git init -q . && git add -A"+commit+"-m base"); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	writeUnder(t, repository, "chart/rendered.yaml", strings.Replace(shownChart, "CPU", "500m", 1))
	writeUnder(t, repository, "k8s/rendered.yaml", strings.Replace(shownChart, "CPU", "1", 1))
	if output, err := inDirectory(t, repository, "git rm -q broken/rendered.yaml && git add -A"+commit+"-m change"); err != nil {
		t.Fatalf("%v: %s", err, output)
	}

	output, err := inDirectory(t, repository, renderStep(t), "RUNNER_TEMP="+s.root, "PATH="+s.bin+":"+os.Getenv("PATH"),
		"DEPLOYMENTS=production helm template shop chart\nstaging kubectl kustomize k8s\n\nbroken helm template shop broken\n")
	if err == nil {
		t.Error("the step passes where the change cannot be rendered")
	}
	for _, want := range []string{"reading chart\n", "::warning::staging could not be rendered on the base branch, so all of it counts as new.\n", "::error::broken could not be rendered, as the lines above say.\n"} {
		if !strings.Contains(output, want) {
			t.Errorf("the log lacks %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "::error::production") || strings.Contains(output, shownSecret) || strings.Contains(output, "kind:") {
		t.Errorf("the log says:\n%s", output)
	}
	if info, err := os.Stat(filepath.Join(s.root, "after", "production.yaml")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the rendered file: %v, %v", info, err)
	}

	code, output, note := readManifests(t, s, "ignored")
	if code == 0 {
		t.Errorf("the action's step passes: %s", output)
	}
	said := map[string]string{}
	for _, deployment := range note.Kubernetes.Deployments {
		said[deployment.Name] = fmt.Sprintf("new %t, unread %t", deployment.New, deployment.Unread)
	}
	if want := map[string]string{"production": "new false, unread false", "staging": "new true, unread false", "broken": "new false, unread true"}; !maps.Equal(said, want) {
		t.Errorf("the note names %v", said)
	}
	for _, want := range []string{"Kubernetes, production: the change asks the cluster for 0.5 vCPU more", "Kubernetes, staging: "} {
		if !strings.Contains(output, want) {
			t.Errorf("the action's step does not say %q:\n%s", want, output)
		}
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

// TestTheKubernetesRecipeHoldsNoSecret holds the recipe to what its header
// says, and lint to the three ways its two inputs reach no report.
func TestTheKubernetesRecipeHoldsNoSecret(t *testing.T) {
	source := read(t, filepath.Join(recipesDir, kubernetesRecipe))
	if strings.Contains(source, "secrets.") || strings.Contains(source, "id-token") {
		t.Error("the recipe reads a secret or asks for a token")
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
