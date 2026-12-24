package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
)

const (
	aChart      = "apiVersion: v2\nname: shop\nversion: 0.1.0\n"
	aDeployment = "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: web}\n"
)

// writtenDeployments are the lines of DEPLOYMENTS in the workflow init wrote.
func writtenDeployments(t *testing.T, workflow string) []string {
	t.Helper()
	block := clusterLines.FindString(workflow)
	if block == "" {
		t.Fatalf("the workflow names no deployments:\n%s", workflow)
	}
	lines := strings.Split(strings.TrimSpace(block), "\n")[1:]
	for n := range lines {
		lines[n] = strings.TrimSpace(lines[n])
	}
	return lines
}

// TestInitNamesTheManifestsARepositoryDeploys holds the commands init writes to
// what the repository holds: how a workflow or Argo CD deploys a chart, the
// values files beside a chart that nothing deploys, the overlays that no other
// builds on, and the directory of plain manifests.
func TestInitNamesTheManifestsARepositoryDeploys(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  []string
		says  []string
	}{
		"a chart alone": {
			map[string]string{"deploy/shop/Chart.yaml": aChart, "deploy/shop/values.yaml": "", "deploy/shop/templates/web.yaml": aDeployment},
			[]string{"shop helm template shop deploy/shop"},
			[]string{"It reads shop. Compare the commands in DEPLOYMENTS with how you deploy", "The workflow needs no secret and reaches no cluster."},
		},
		"a chart at the root": {
			map[string]string{"Chart.yaml": aChart, "values-staging.yaml": "", "templates/web.yaml": aDeployment},
			[]string{"staging helm template app . --values values-staging.yaml"}, nil,
		},
		"values of each environment, production first": {
			map[string]string{"shop/Chart.yaml": aChart, "shop/values.yaml": "", "shop/values-dev.yaml": "", "shop/values.prod.yaml": "", "shop/environments/eu.yml": "",
				"shop/ci/test-values.yaml": "", "shop/values.example.yaml": "", "shop/values.schema.json": "{}", "shop/templates/values-x.yaml": ""},
			[]string{"prod helm template shop shop --values shop/values.prod.yaml", "eu helm template shop shop --values shop/environments/eu.yml", "dev helm template shop shop --values shop/values-dev.yaml"},
			[]string{"It reads prod, eu and dev."},
		},
		"two charts, a library and a part of one": {
			map[string]string{"charts/api/Chart.yaml": aChart, "charts/api/values-prod.yaml": "", "charts/web/Chart.yaml": aChart,
				"charts/common/Chart.yaml": aChart + "type: library\n", "charts/api/charts/cache/Chart.yaml": aChart},
			[]string{"api-prod helm template api charts/api --values charts/api/values-prod.yaml", "web helm template web charts/web"}, nil,
		},
		"how a workflow deploys it": {
			map[string]string{"shop/Chart.yaml": aChart, "shop/values-dev.yaml": "", "ops/production/values.yaml": "", ".github/workflows/deploy.yml": `jobs:
  deploy:
    steps:
      - run: |
          helm upgrade --install shop ./shop \
            --namespace shop --create-namespace \
            -f ops/production/values.yaml \
            --set replicas=3 --set image.tag=${{ github.sha }} --wait
      - run: helm upgrade --install $NAME ./shop -f "$VALUES"
      - run: helm upgrade --install ingress ingress-nginx/ingress-nginx
`},
			[]string{"shop-production helm template shop shop --values ops/production/values.yaml --namespace shop --set replicas=3"}, nil,
		},
		"Argo CD's Applications": {
			map[string]string{"shop/Chart.yaml": aChart, "shop/values-eu.yaml": "", "argo/apps.yaml": `apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: shop-eu}
spec:
  source: {path: shop, helm: {releaseName: shop, valueFiles: [values.yaml, values-eu.yaml]}}
  destination: {namespace: web}
---
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: elsewhere}
spec: {source: {path: other}}
`},
			[]string{"shop-eu helm template shop shop --values shop/values.yaml --values shop/values-eu.yaml --namespace web"}, nil,
		},
		"overlays": {
			map[string]string{"k8s/base/kustomization.yaml": "resources: [web.yaml]\n", "k8s/base/web.yaml": aDeployment, "k8s/parts/kustomization.yaml": "kind: Component\n",
				"k8s/overlays/staging/kustomization.yaml": "resources: [../../base]\n", "k8s/overlays/production/kustomization.yml": "bases: [../../base]\ncomponents: [../../parts]\n"},
			[]string{"production kubectl kustomize k8s/overlays/production", "staging kubectl kustomize k8s/overlays/staging"}, nil,
		},
		"overlays of two services": {
			map[string]string{"api/overlays/prod/kustomization.yaml": "resources: []\n", "web/overlays/prod/kustomization.yaml": "resources: []\n"},
			[]string{"api-prod kubectl kustomize api/overlays/prod", "web-prod kubectl kustomize web/overlays/prod"}, nil,
		},
		"plain manifests": {
			map[string]string{"deploy/web/web.yaml": aDeployment, "deploy/db.yml": strings.Replace(aDeployment, "Deployment", "StatefulSet", 1), "docs/page.yaml": "kind: page\n"},
			[]string{`deploy find deploy -name '*.y*ml' -not -path '*/.*' -exec awk 'FNR == 1 {print "---"} 1' {} +`}, nil,
		},
		"more than a comment names": {
			map[string]string{"shop/Chart.yaml": aChart, "shop/values-a.yaml": "", "shop/values-b.yaml": "", "shop/values-c.yaml": "", "shop/values-d.yaml": "", "shop/values-e.yaml": "", "shop/values-live.yaml": ""},
			[]string{"live helm template shop shop --values shop/values-live.yaml", "a helm template shop shop --values shop/values-a.yaml", "b helm template shop shop --values shop/values-b.yaml",
				"c helm template shop shop --values shop/values-c.yaml", "d helm template shop shop --values shop/values-d.yaml"},
			[]string{"init found 1 more and left it out, since a comment names 5."},
		},
		"a chart with dependencies": {
			map[string]string{"shop/Chart.yaml": aChart + "dependencies:\n  - {name: redis, version: 1.0.0, repository: \"https://charts.example.com/stable\"}\n  - {name: pg, version: 1.0.0, repository: \"oci://registry.example.com:5000/charts\"}\n  - {name: own, version: 1.0.0, repository: \"file://../own\"}\n"},
			[]string{"shop helm dependency update shop >&2 && helm template shop shop"},
			[]string{"Charts fetch their dependencies from charts.example.com:443 and registry.example.com:5000."},
		},
		"a chart that keeps its dependencies": {
			map[string]string{"shop/Chart.yaml": aChart + "dependencies: [{name: redis, version: 1.0.0, repository: \"https://charts.example.com\"}]\n", "shop/charts/redis-1.0.0.tgz": ""},
			[]string{"shop helm template shop shop"}, nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			written, said := initStack(t, githubHost, c.files)
			if got := writtenDeployments(t, written); strings.Join(got, "\n") != strings.Join(c.want, "\n") {
				t.Errorf("init wrote:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
			for _, want := range append(c.says, "This repository holds Kubernetes manifests and no Terraform to plan", firstClusterComment, clusterGuide) {
				if !strings.Contains(said, want) {
					t.Errorf("init does not say %q: %s", want, said)
				}
			}
			for _, never := range []string{"gh secret set", firstPlanComment, "TF_DIRECTORY", clustersToo} {
				if strings.Contains(said, never) {
					t.Errorf("init says %q: %s", never, said)
				}
			}
			hosts := regexp.MustCompile(`(?m)^            (\S+\.example\.com:\d+)$`).FindAllString(written, -1)
			if want := strings.Contains(name, "with dependencies"); want != (len(hosts) == 2) {
				t.Errorf("the job reaches %q", hosts)
			}
		})
	}
}

// TestInitSaysWhereManifestsAreNotRead holds the notes and the refusals of a
// repository whose manifests stand beside something else.
func TestInitSaysWhereManifestsAreNotRead(t *testing.T) {
	chart := map[string]string{"shop/Chart.yaml": aChart}
	beside := map[string]string{"shop/Chart.yaml": aChart, "infra/main.tf": ""}
	for _, c := range []struct {
		host  string
		files map[string]string
	}{{githubHost, beside}, {gitlabHost, chart}, {azureHost, chart}} {
		written, said := initStack(t, c.host, c.files)
		if strings.Contains(written, "DEPLOYMENTS") || !strings.Contains(said, clustersToo) {
			t.Errorf("%s: init says: %s", c.host, said)
		}
	}
	// A manifest of no workload, or in a hidden directory, is none to read.
	for _, files := range []map[string]string{{"rbac.yaml": "kind: Role\n"}, {".cache/web.yaml": aDeployment}, {"my charts/Chart.yaml": aChart}} {
		if written, said := initStack(t, githubHost, files); strings.Contains(written, "DEPLOYMENTS") || strings.Contains(said, "Kubernetes") {
			t.Errorf("%v: init says: %s", files, said)
		}
	}

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "shop", "Chart.yaml"), aChart)
	code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, "github", "--agent", noAgent, "--platform-url", "https://costroid.example.com")
	if code != 0 || !strings.Contains(stdout+stderr, connectWorkflow) {
		t.Errorf("--platform-url: exit %d: %s%s", code, stdout, stderr)
	}
	// costroid.yml holds a cluster for the deployment, to be taken as it is once
	// its region and its node are the right ones.
	settings, err := os.ReadFile(filepath.Join(root, configFile))
	if want := "\n# kubernetes:\n#   # The region and the node are examples: put those of each cluster.\n#   - name: shop\n#     region: eu-central-1\n#     node: m7g.xlarge\n"; err != nil || !strings.Contains(string(settings), want) {
		t.Errorf("costroid.yml does not hold %q: %v", want, err)
	}
	code, stdout, stderr = runInit(t, root, releaseBuild, costroid.Recipes, "github", "--agent", noAgent, "--auth", "oidc", "--force")
	if said := strings.Join(strings.Fields(stdout+stderr), " "); code != 0 || !strings.Contains(said, "It signs in to no cloud, so --auth oidc has nothing to change.") {
		t.Errorf("--auth oidc: exit %d: %s", code, said)
	}
	agent, err := costroid.Recipes.ReadFile("recipes/github-claude-code.yml")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, ".github", "workflows", "agent.yml"), string(agent))
	code, stdout, stderr = runInit(t, root, releaseBuild, costroid.Recipes, "github", "--agent", noAgent)
	if want := "costroid: .github/workflows/agent.yml posts the costroid check already, and a second workflow would write over it: add the job that reads your manifests to that one, as " + clusterGuide + " shows\n"; code != 125 || !strings.HasPrefix(stderr, want) {
		t.Errorf("beside an agent's workflow: exit %d: %s%s", code, stdout, stderr)
	}
}
