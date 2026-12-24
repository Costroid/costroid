package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	costroid "github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/infra/helmfile"
)

const (
	aChart      = "apiVersion: v2\nname: shop\nversion: 0.1.0\n"
	aDeployment = "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: web}\n"
)

// clusterHosts are the hosts init writes a check of manifests for, and what it
// says on each.
var clusterHosts = map[string][]string{
	githubHost: {"so the workflow says how much more or less CPU and memory a pull request asks the cluster for", "The workflow needs no secret and reaches no cluster."},
	gitlabHost: {"so the job costroid:kubernetes says how much more or less CPU and memory a merge request asks the cluster for", "Set COSTROID_GITLAB_TOKEN as a CI/CD variable with the environment scope costroid-report", "The job reads no other credential and reaches no cluster."},
	azureHost:  {"so the pipeline says how much more or less CPU and memory a pull request asks the cluster for", "It needs no service connection and no secret, and reaches no cluster.", "Three steps are then left in Azure DevOps."},
}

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
			[]string{"It reads shop. Compare the commands in DEPLOYMENTS with how you deploy"},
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
		"how a pipeline of GitLab deploys it": {
			map[string]string{"shop/Chart.yaml": aChart, "shop/values-dev.yaml": "", "ops/live-values.yaml": "", ".gitlab-ci.yml": "deploy:\n  script:\n    - helm upgrade --install shop shop --values ops/live-values.yaml --set image.tag=$CI_COMMIT_SHA --set replicas=3\n"},
			[]string{"shop-live helm template shop shop --values ops/live-values.yaml --set replicas=3"}, nil,
		},
		"how a pipeline of Azure deploys it": {
			map[string]string{"shop/Chart.yaml": aChart, "azure-pipelines.yml": "steps:\n  - script: helm upgrade --install web ./shop --namespace web --set image.tag=$(Build.SourceVersion)\n"},
			[]string{"web helm template web shop --namespace web"}, nil,
		},
		"the example of a template of ours": {
			map[string]string{"charts/shop/Chart.yaml": aChart, ".gitlab/costroid.yml": "variables:\n  COSTROID_VERSION: 0.1.0\n  DEPLOYMENTS: |\n    production helm template shop charts/shop --values charts/shop/values-production.yaml\n"},
			[]string{"shop helm template shop charts/shop"}, nil,
		},
		"a workflow init wrote before": {
			map[string]string{"shop/Chart.yaml": aChart, "shop/values-live.yaml": "", ".github/workflows/costroid.yml": "env:\n  DEPLOYMENTS: |\n    live helm template shop shop --values shop/values-live.yaml\n\njobs: {}\n"},
			[]string{"live helm template shop shop --values shop/values-live.yaml"}, nil,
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
			[]string{"shop-eu " + fromApplication("shop-eu", "argo/apps.yaml", ".source", `select(.path == "shop")`, "VALUES | helm template shop shop --values shop/values.yaml --values shop/values-eu.yaml --values - SET --namespace web")}, nil,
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
			[]string{"Charts come from charts.example.com:443 and registry.example.com:5000."},
		},
		"charts of a registry, as a workflow installs them": {
			map[string]string{"shop/Chart.yaml": aChart, "deploy/db.yaml": "", ".github/workflows/deploy.yml": `jobs:
  deploy:
    steps:
      - run: |
          helm repo add stable https://charts.example.com/stable --force-update
          helm repo add ours https://private.example.com --username bot --password ${{ secrets.CHARTS }}
          helm registry login login.example.com -u bot
          helm upgrade --install db oci://registry.example.com:5000/charts/postgresql --version 18.1.0 -n shop -f deploy/db.yaml
          helm upgrade --install cache stable/redis --version ^28.3 --set replica.replicaCount=2
          helm install queue rabbitmq --repo https://charts.example.com/stable
          helm upgrade --install shop ./shop
      - run: |
          helm upgrade --install secret ours/secret
          helm upgrade --install signed oci://login.example.com/charts/signed
          helm upgrade --install unknown nowhere/unknown
          helm upgrade --install variable oci://$REGISTRY/charts/variable
`},
			[]string{
				"shop helm template shop shop",
				"db helm template db oci://registry.example.com:5000/charts/postgresql --version 18.1.0 --values deploy/db.yaml -n shop",
				"cache helm template cache redis --repo https://charts.example.com/stable --version '^28.3' --set replica.replicaCount=2",
				"queue helm template queue rabbitmq --repo https://charts.example.com/stable",
			},
			[]string{"Charts come from registry.example.com:5000 and charts.example.com:443."},
		},
		"charts of a registry, as Argo CD's Applications state them": {
			map[string]string{"values/db.yaml": "", "argo/cache.yml": `apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: cache}
spec:
  source:
    repoURL: registry.example.com:5000/charts
    chart: redis
    targetRevision: 28.3.20
    helm: {releaseName: redis, valuesObject: {replica: {replicaCount: 2}}, parameters: [{name: master.count, value: "1"}]}
  destination: {namespace: shop}
`, "argo/more.yaml": `apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: db}
spec:
  sources:
    - {repoURL: "https://example.com/shop.git", targetRevision: main, ref: own}
    - {repoURL: "https://charts.example.com", chart: postgresql, targetRevision: 18.*, helm: {valueFiles: [$own/values/db.yaml]}}
---
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: gone}
spec:
  sources:
    - {repoURL: "https://charts.example.com", chart: gone, helm: {valueFiles: [$other/values.yaml]}}
---
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: twice}
spec:
  sources:
    - {repoURL: "https://charts.example.com", chart: same, helm: {releaseName: one}}
    - {repoURL: "https://charts.example.com", chart: same, helm: {releaseName: two}}
`},
			[]string{
				"cache " + fromApplication("cache", "argo/cache.yml", ".source", `select(.chart == "redis")`, "VALUES | helm template redis oci://registry.example.com:5000/charts/redis VERSION --values - SET --namespace shop"),
				"db " + fromApplication("db", "argo/more.yaml", ".sources[]", `select(.chart == "postgresql")`, "VALUES | helm template db postgresql --repo https://charts.example.com VERSION --values values/db.yaml --values - SET"),
				"twice " + fromApplication("twice", "argo/more.yaml", ".sources[0]", `select(.chart == "same")`, "VALUES | helm template one same --repo https://charts.example.com VERSION --values - SET"),
				"twice-2 " + fromApplication("twice", "argo/more.yaml", ".sources[1]", `select(.chart == "same")`, "VALUES | helm template two same --repo https://charts.example.com VERSION --values - SET"),
			},
			[]string{"Charts come from registry.example.com:5000 and charts.example.com:443."},
		},
		"values that an Application states for a chart of the repository": {
			map[string]string{"shop/Chart.yaml": aChart + "dependencies: [{name: redis, version: 1.0.0, repository: \"https://charts.example.com\"}, {name: pg, version: 1.0.0, repository: \"oci://registry.example.com:5000/charts\"}]\n",
				"argo/shop.yaml": "apiVersion: argoproj.io/v1alpha1\nkind: Application\nmetadata: {name: shop}\nspec:\n  source:\n    path: shop\n    helm:\n      values: |\n        replicas: 3\n"},
			[]string{"shop " + fromApplication("shop", "argo/shop.yaml", ".source", `select(.path == "shop")`, "helm dependency update shop >&2 && VALUES | helm template shop shop --values - SET")},
			nil,
		},
		"the clusters that flux bootstrap made, over one base": {
			map[string]string{
				"clusters/production/flux-system/gotk-sync.yaml": fluxSync("flux-system", "./clusters/production"), "clusters/staging/flux-system/gotk-sync.yaml": fluxSync("flux-system", "./clusters/staging"),
				"clusters/production/flux-system/kustomization.yaml": "resources: [gotk-sync.yaml]\n", "clusters/staging/flux-system/kustomization.yaml": "resources: [gotk-sync.yaml]\n",
				"clusters/production/apps.yaml": fluxSync("apps", "./apps/production"), "clusters/staging/apps.yaml": fluxSync("apps", "./apps/staging"),
				"apps/base/kustomization.yaml": "resources: [cache.yaml, web.yaml]\n", "apps/base/web.yaml": aDeployment, "apps/production/kustomization.yaml": "resources: [../base]\n", "apps/staging/kustomization.yaml": "resources: [../base]\n",
				"apps/base/cache.yaml": fluxChartOf("HelmRepository", "charts", "https://charts.example.com", "") + fluxChartOf("HelmRepository", "ours", "oci://registry.example.com:5000/charts", "") + fluxChartOf("HelmRepository", "closed", "https://closed.example.com", ", secretRef: {name: closed}"),
				"shop/Chart.yaml":      aChart, "apps/base/shop.yaml": "apiVersion: helm.toolkit.fluxcd.io/v2\nkind: HelmRelease\nmetadata: {name: shop}\nspec: {chart: {spec: {chart: ./shop, sourceRef: {kind: GitRepository, name: flux-system}}}}\n",
			},
			[]string{"production costroid infra flux --skip closed clusters/production", "staging costroid infra flux --skip closed clusters/staging"},
			[]string{"Charts come from charts.example.com:443 and registry.example.com:5000.", "The charts of closed take a sign-in, which the job does not have, so --skip leaves them out."},
		},
		"the directory that a FluxInstance syncs": {
			map[string]string{"clusters/live/instance.yaml": "apiVersion: fluxcd.controlplane.io/v1\nkind: FluxInstance\nmetadata: {name: flux}\nspec: {sync: {kind: GitRepository, path: clusters/live}}\n", "clusters/live/apps/shop.yaml": fluxSync("shop", "apps/shop")},
			[]string{"live costroid infra flux clusters/live"}, nil,
		},
		"clusters with no sync in the repository": {
			map[string]string{"clusters/eu/apps/shop.yaml": fluxSync("shop", "apps/shop"), "clusters/eu/infra/db.yaml": fluxSync("db", "infra"), "clusters/us/shop.yaml": fluxSync("shop", "apps/shop"), "apps/shop/more.yaml": fluxSync("more", "apps/more")},
			[]string{"eu costroid infra flux clusters/eu", "us costroid infra flux clusters/us"}, nil,
		},
		"the directory that the chart of a FluxInstance syncs": {
			map[string]string{
				"deploy/apps/flux/release.yaml": "apiVersion: helm.toolkit.fluxcd.io/v2\nkind: HelmRelease\nmetadata: {name: flux-instance}\nspec: {values: {instance: {sync: {kind: GitRepository, path: ./deploy/apps}}}}\n",
				"deploy/apps/shop/sync.yaml":    fluxSync("shop", "./deploy/apps/shop/app"),
				// The path of another chart's own instance is no directory here.
				"deploy/apps/db/release.yaml": "apiVersion: helm.toolkit.fluxcd.io/v2\nkind: HelmRelease\nmetadata: {name: db}\nspec: {values: {instance: {sync: {path: /data}}}}\n",
			},
			[]string{"apps costroid infra flux deploy/apps"}, nil,
		},
		"a base with Kustomizations of its own, under an overlay that Flux syncs": {
			map[string]string{
				"clusters/live/tenants.yaml": fluxSync("tenants", "./tenants/live"), "tenants/live/kustomization.yaml": "resources: [../base/team]\n",
				"tenants/base/team/kustomization.yaml": "resources: [sync.yaml]\n", "tenants/base/team/sync.yaml": fluxSync("team", "./deploy"),
			},
			[]string{"live costroid infra flux clusters/live"}, nil,
		},
		"a Kustomization after an object of another form": {
			map[string]string{"clusters/live/all.yaml": "apiVersion: example.com/v1\nkind: Site\nmetadata: {name: a}\nspec: {values: some text, path: [a]}\n---\n" + fluxSync("shop", "apps/shop")},
			[]string{"live costroid infra flux clusters/live"}, nil,
		},
		"releases of Flux in overlays alone": {
			map[string]string{"base/kustomization.yaml": "resources: [shop.yaml]\n", "base/shop.yaml": "apiVersion: helm.toolkit.fluxcd.io/v2\nkind: HelmRelease\nmetadata: {name: shop}\n", "live/kustomization.yaml": "resources: [../base]\n"},
			[]string{"live costroid infra flux live"}, nil,
		},
		"releases of Flux alone": {
			map[string]string{"deploy/shop/release.yaml": "apiVersion: helm.toolkit.fluxcd.io/v2\nkind: HelmRelease\nmetadata: {name: shop}\n", "deploy/db.yaml": "apiVersion: helm.toolkit.fluxcd.io/v2\nkind: HelmRelease\nmetadata: {name: db}\n"},
			[]string{"deploy costroid infra flux deploy"}, nil,
		},
		"the environments of a helmfile": {
			map[string]string{
				"helmfile.yaml.gotmpl": "bases: [deploy/environments.yaml]\n---\nrepositories:\n  - {name: charts, url: \"https://charts.example.com\"}\n  - {name: ours, url: \"registry.example.com:5000/charts\", oci: true}\n" +
					"  - name: closed\n    url: https://closed.example.com\n    password: {{ requiredEnv \"CLOSED\" | quote }}\n" +
					"releases:\n{{ if eq .Environment.Name \"production\" }}\n  - {name: cache, chart: ours/redis}\n{{- end }}\n  - {name: billing, chart: closed/billing}\n  - {name: shop, chart: ./shop}\n  - name: {{ .Values.x }}\n    chart: ./parts/{{ .Values.x }}\n  - {name: web, chart: ./web}\nhelmfiles: [teams/*/helmfile.yaml]\n",
				"deploy/environments.yaml": "environments:\n  default: {}\n  staging: {values: [staging.yaml]}\n  production: {values: [production.yaml]}\n",
				"teams/a/helmfile.yaml":    "releases: [{name: a, chart: charts/a}]\n",
				"shop/Chart.yaml":          aChart, "parts/db/Chart.yaml": aChart, "web/kustomization.yaml": "resources: [web.yaml]\n", "web/web.yaml": aDeployment,
			},
			[]string{"production costroid infra helmfile --skip billing --environment production", "staging costroid infra helmfile --skip billing --environment staging"},
			[]string{"Charts come from charts.example.com:443 and registry.example.com:5000.", "The charts of billing take a sign-in, which the job does not have, so --skip leaves them out."},
		},
		"a helmfile.d beside a chart that it does not deploy": {
			map[string]string{"helmfile.d/10-web.yaml": "releases: [{name: web, chart: ../web}]\n", "helmfile.d/20-db.yaml.gotmpl": "releases: [{name: db, chart: ../db}]\n", "web/Chart.yaml": aChart, "db/Chart.yaml": aChart, "other/Chart.yaml": aChart},
			[]string{"app costroid infra helmfile", "other helm template other other"}, nil,
		},
		"helmfiles of two teams": {
			map[string]string{"a/helmfile.yaml": "environments: {live: {}}\nreleases: [{name: web, chart: charts/web}]\n", "b/helmfile-db.yaml": "releases: [{name: db, chart: charts/db}]\n"},
			[]string{"a-live costroid infra helmfile --file a/helmfile.yaml --environment live", "b costroid infra helmfile --file b/helmfile-db.yaml"}, nil,
		},
		"charts at the version of a variable": {
			map[string]string{"shop/Chart.yaml": aChart, ".github/workflows/deploy.yml": `env: {}
run: |
  helm upgrade --install shop ./shop --version ${{ github.sha }}
  helm upgrade --install db oci://registry.example.com:5000/pg --version ${{ env.DB }}
  helm upgrade --install cache redis --repo https://charts.example.com --version "$REDIS"
`},
			[]string{"shop helm template shop shop", "db helm template db oci://registry.example.com:5000/pg", "cache helm template cache redis --repo https://charts.example.com"},
			[]string{"You deploy the charts of db and cache at versions that variables hold. Their lines name none, so they print the newest ones: write the versions there."},
		},
		"one chart at the version of a variable": {
			map[string]string{"shop/Chart.yaml": aChart + "dependencies: [{name: redis, version: 1.0.0, repository: \"https://charts.example.com\"}]\n",
				".github/workflows/deploy.yml": "run: helm install db oci://registry.example.com:5000/pg --version=$DB\n"},
			[]string{"shop helm dependency update shop >&2 && helm template shop shop", "db helm template db oci://registry.example.com:5000/pg"},
			[]string{"You deploy the chart of db at a version that a variable holds. Its line names none, so it prints the newest one: write the version there."},
		},
		"plain manifests beside a chart of a registry": {
			map[string]string{"deploy/web.yaml": aDeployment, ".github/workflows/deploy.yml": "run: |\n  helm install db oci://registry.example.com:5000/pg\n  helm install cache redis --repo https://charts.example.com\n"},
			[]string{`deploy find deploy -name '*.y*ml' -not -path '*/.*' -exec awk 'FNR == 1 {print "---"} 1' {} +`, "db helm template db oci://registry.example.com:5000/pg", "cache helm template cache redis --repo https://charts.example.com"},
			nil,
		},
		"a chart that keeps its dependencies": {
			map[string]string{"shop/Chart.yaml": aChart + "dependencies: [{name: redis, version: 1.0.0, repository: \"https://charts.example.com\"}]\n", "shop/charts/redis-1.0.0.tgz": ""},
			[]string{"shop helm template shop shop"}, nil,
		},
	} {
		for host, says := range clusterHosts {
			t.Run(name+"/"+host, func(t *testing.T) {
				written, said := initStack(t, host, c.files)
				if got := writtenDeployments(t, written); strings.Join(got, "\n") != strings.Join(c.want, "\n") {
					t.Errorf("init wrote:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
				}
				// GitLab puts a value in place of a name after a dollar sign, and so
				// does its runner, for $1 too.
				for _, line := range c.want {
					if got := os.Expand(line, func(string) string { return "" }); got != line {
						t.Errorf("GitLab makes %q of %q", got, line)
					}
				}
				for _, want := range slices.Concat(c.says, says, []string{"This repository holds Kubernetes manifests and no Terraform to plan", firstClusterComment, clusterGuide}) {
					if !strings.Contains(said, want) {
						t.Errorf("init does not say %q: %s", want, said)
					}
				}
				for _, never := range []string{"gh secret set", firstPlanComment, "TF_DIRECTORY", "costroid-plan", "azureConnection", clustersToo} {
					if strings.Contains(said, never) {
						t.Errorf("init says %q: %s", never, said)
					}
				}
				hosts := regexp.MustCompile(`(?m)^            (\S+\.example\.com:\d+)$`).FindAllString(written, -1)
				if want := host == githubHost && slices.ContainsFunc(c.want, func(line string) bool {
					return strings.Contains(line, "--skip closed") || strings.Contains(line, "--skip billing") || strings.Contains(line, ".example.com") || strings.Contains(line, "dependency update")
				}); want != (len(hosts) == 2) {
					t.Errorf("the job reaches %q", hosts)
				}
				if plan := map[string]*regexp.Regexp{gitlabHost: gitlabPlan, azureHost: azurePlanDefault}[host]; plan != nil && !strings.HasSuffix(plan.FindString(written), ": "+kubernetesPlan) {
					t.Errorf("the template plans %q", plan.FindString(written))
				}
				if runs := strings.Contains(strings.Join(c.want, " "), "infra helmfile"); host != azureHost && runs != strings.Contains(written, map[string]string{githubHost: " ghcr.io:443\n            pkg-containers.githubusercontent.com:443\n", gitlabHost: "COSTROID_PLAN_IMAGE: " + helmfile.Image + "\n"}[host]) {
					t.Errorf("a command runs helmfile: %t, and the job is\n%s", runs, written)
				}
				var document yaml.Node
				if err := yaml.Unmarshal([]byte(written), &document); err != nil {
					t.Error(err)
				}
			})
		}
	}
}

// TestDoctorReadsTheClustersOfFlux names the directory of a cluster that is gone,
// past the releases that --skip leaves out.
func TestDoctorReadsTheClustersOfFlux(t *testing.T) {
	root := doctorRepository(t, map[string]string{"clusters/live/shop.yaml": fluxSync("shop", "apps") + fluxChartOf("HelmRepository", "closed", "https://closed.example.com", ", secretRef: {name: closed}")})
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent); code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	if _, stdout, _ := runDoctor(t, root, ghHost("", "")); strings.Contains(stdout, "renders") {
		t.Errorf("doctor misses a cluster that is there:\n%s", stdout)
	}
	if err := os.RemoveAll(filepath.Join(root, "clusters")); err != nil {
		t.Fatal(err)
	}
	if _, stdout, _ := runDoctor(t, root, ghHost("", "")); lineWith(stdout, "warn: "+initOut[githubHost]+" renders live from clusters/live, which this repository does not hold") == "" {
		t.Errorf("doctor does not name the cluster that is gone:\n%s", stdout)
	}
}

// TestDoctorReadsTheHelmfile names a helmfile that is gone.
func TestDoctorReadsTheHelmfile(t *testing.T) {
	root := doctorRepository(t, map[string]string{"deploy/helmfile.yaml": "releases: [{name: web, chart: charts/web}]\n"})
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent); code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	if _, stdout, _ := runDoctor(t, root, ghHost("", "")); strings.Contains(stdout, "renders") {
		t.Errorf("doctor misses a helmfile that is there:\n%s", stdout)
	}
	if err := os.RemoveAll(filepath.Join(root, "deploy")); err != nil {
		t.Fatal(err)
	}
	if _, stdout, _ := runDoctor(t, root, ghHost("", "")); lineWith(stdout, "warn: "+initOut[githubHost]+" renders app from deploy/helmfile.yaml, which this repository does not hold") == "" {
		t.Errorf("doctor does not name the helmfile that is gone:\n%s", stdout)
	}
}

// fluxSync is a Kustomization of Flux on a directory of the repository.
func fluxSync(name, directory string) string {
	return "apiVersion: kustomize.toolkit.fluxcd.io/v1\nkind: Kustomization\nmetadata: {name: " + name + ", namespace: flux-system}\nspec: {path: " + directory + ", sourceRef: {kind: GitRepository, name: flux-system}}\n"
}

// fluxChartOf is a source of Flux and a release of the same name whose chart
// comes from it.
func fluxChartOf(kind, name, address, more string) string {
	return "---\napiVersion: source.toolkit.fluxcd.io/v1\nkind: " + kind + "\nmetadata: {name: " + name + "}\nspec: {url: \"" + address + "\"" + more + "}\n" +
		"---\napiVersion: helm.toolkit.fluxcd.io/v2\nkind: HelmRelease\nmetadata: {name: " + name + "}\nspec: {chart: {spec: {chart: " + name + ", sourceRef: {kind: " + kind + ", name: " + name + "}}}}\n"
}

// fromApplication is the command that reads what an Application of Argo CD states
// of a chart: nothing where the file does not hold the Application, and a failure
// where its source at the place is not the one that selects names. The template
// holds VALUES, VERSION and SET where the command reads those.
func fromApplication(name, file, at, selects, template string) string {
	found := at + " | " + selects + " | "
	if strings.HasSuffix(at, "[]") {
		at = found
	}
	from := func(what string) string {
		return `yq 'select(.kind == "Application" and .metadata.name == "` + name + `") | ` + what + "' " + file
	}
	held := from(".spec")
	reads := func(what string) string { return `"$(` + held + ` | yq '` + at + what + `')"` }
	return "[ ! -e " + file + " ] || " + from(".kind") + " | while read -r _; do " +
		strings.NewReplacer("VALUES", held+" | yq -e '"+found+`.helm | .valuesObject // .values // ""'`, "VERSION", "--version "+reads(`.targetRevision // ""`),
			"SET", "--set "+reads(`.helm.parameters // [] | map(.name + "=" + .value) | join(",")`)).Replace(template) + "; done"
}

// TestInitAllowsTheHostsARegistrySendsADownloadTo has a chart of each registry
// that is known to sign a download in on one host or to send it from another.
func TestInitAllowsTheHostsARegistrySendsADownloadTo(t *testing.T) {
	const hub = "auth.docker.io:443 production.cloudflare.docker.com:443 production.cloudfront.docker.com:443 docker-images-prod.6aa30f8b08e16409b46e0173d6de2f56.r2.cloudflarestorage.com:443 docker-images-prod.s3.dualstack.us-east-1.amazonaws.com:443"
	for from, want := range map[string]string{
		"oci://registry-1.docker.io/bitnamicharts": "registry-1.docker.io:443 " + hub,
		"https://charts.bitnami.com/bitnami":       "charts.bitnami.com:443 registry-1.docker.io:443 " + hub,
		"oci://ghcr.io/example/charts":             "ghcr.io:443 pkg-containers.githubusercontent.com:443",
		"oci://quay.io/example/charts":             "quay.io:443 cdn.quay.io:443 cdn01.quay.io:443 cdn02.quay.io:443 cdn03.quay.io:443 cdn04.quay.io:443 cdn05.quay.io:443 cdn06.quay.io:443",
	} {
		written, said := initStack(t, githubHost, map[string]string{"shop/Chart.yaml": aChart + "dependencies: [{name: db, version: 1.0.0, repository: \"" + from + "\"}]\n"})
		_, after, _ := strings.Cut(written, "tuf-repo-cdn.sigstore.dev:443\n")
		hosts, _, _ := strings.Cut(after, "pricing.us-east-1")
		if got := strings.Join(strings.Fields(hosts), " "); got != want {
			t.Errorf("%s: the job reaches %q, want %q", from, got, want)
		}
		if strings.Contains(said, "A host that sends the download elsewhere") {
			t.Errorf("%s: init leaves a host to find that it wrote: %s", from, said)
		}
	}
	if written, _ := initStack(t, githubHost, map[string]string{"shop/Chart.yaml": aChart + "dependencies: [{name: db, version: 1.0.0, repository: \"http://charts.example.com\"}]\n"}); !strings.Contains(written, "\n            charts.example.com:80\n") {
		t.Error("the job does not reach a repository without TLS at its port")
	}
	if _, said := initStack(t, githubHost, map[string]string{"shop/Chart.yaml": aChart + "dependencies: [{name: db, version: 1.0.0, repository: \"https://charts.example.com\"}]\n"}); !strings.Contains(said, "A host that sends the download elsewhere needs that one in allowed-endpoints too.") {
		t.Errorf("init does not say that another host may be missing: %s", said)
	}
}

// TestInitSaysWhereManifestsAreNotRead holds the notes and the refusals of a
// repository whose manifests stand beside something else.
func TestInitSaysWhereManifestsAreNotRead(t *testing.T) {
	for _, host := range []string{gitlabHost, azureHost} {
		written, said := initStack(t, host, map[string]string{"shop/Chart.yaml": aChart, "infra/Pulumi.yaml": "name: shop\nruntime: go\n"})
		if strings.Contains(written, "helm template shop shop") || !strings.Contains(said, clustersToo) {
			t.Errorf("%s: init says: %s", host, said)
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

// TestDoctorReadsTheDeployments runs doctor after init on each host in a
// repository that holds a chart, and again once a values file and an overlay
// that DEPLOYMENTS names are gone. No host's file wants a cloud's credential.
func TestDoctorReadsTheDeployments(t *testing.T) {
	for host := range clusterHosts {
		t.Run(host, func(t *testing.T) {
			root := doctorRepository(t, map[string]string{"shop/Chart.yaml": aChart, "shop/values-live.yaml": "", "k8s/overlays/dev/kustomization.yaml": "resources: []\n",
				"argo/db.yaml": "apiVersion: argoproj.io/v1alpha1\nkind: Application\nmetadata: {name: db}\nspec: {source: {repoURL: registry.example.com, chart: postgresql, targetRevision: 18.1.0}}\n"})
			if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, host, "--agent", noAgent); code != 0 {
				t.Fatalf("init exited %d: %s", code, stderr)
			}
			_, stdout, _ := runDoctor(t, root, ghHost("", ""))
			for _, never := range []string{"credential", "renders", "costroid-plan"} {
				if strings.Contains(stdout, never) {
					t.Errorf("doctor says %q:\n%s", never, stdout)
				}
			}
			if host == gitlabHost && !strings.Contains(stdout, "the template needs "+gitLabTokenVariable+" scoped to the environment costroid-report") {
				t.Errorf("doctor does not say what the report needs:\n%s", stdout)
			}

			for _, gone := range []string{"k8s", "argo"} {
				if err := os.RemoveAll(filepath.Join(root, gone)); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Remove(filepath.Join(root, "shop", "values-live.yaml")); err != nil {
				t.Fatal(err)
			}
			_, stdout, _ = runDoctor(t, root, ghHost("", ""))
			for _, want := range []string{"renders live from shop/values-live.yaml, which this repository does not hold: write the command that prints your own manifests", "renders k8s-dev from k8s/overlays/dev, which", "renders db from argo/db.yaml, which"} {
				if lineWith(stdout, "warn: "+initOut[host]+" "+want) == "" {
					t.Errorf("no line warns that it %q:\n%s", want, stdout)
				}
			}

			// A line that is commented out renders nothing.
			file := filepath.Join(root, filepath.FromSlash(initOut[host]))
			written, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, bytes.Replace(written, []byte("k8s-dev kubectl"), []byte("# k8s-dev kubectl"), 1), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, stdout, _ = runDoctor(t, root, ghHost("", "")); strings.Contains(stdout, "k8s/overlays/dev") || !strings.Contains(stdout, "renders live from") {
				t.Errorf("doctor reads a line that is commented out:\n%s", stdout)
			}
		})
	}
}

// TestTheHostedChecksRunWhatInitWrites holds each workflow that runs the
// Kubernetes check on GitHub's runners to what init writes for its made
// repository: the lines of DEPLOYMENTS, the hosts and the step that renders.
func TestTheHostedChecksRunWhatInitWrites(t *testing.T) {
	for _, made := range []string{"kubernetes-check", "flux-helmfile-check"} {
		t.Run(made, func(t *testing.T) { hostedCheckRunsWhatInitWrites(t, made) })
	}
}

func hostedCheckRunsWhatInitWrites(t *testing.T, made string) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../scripts/"+made+"/before")); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent); code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	type workflow struct {
		Env  map[string]string
		Jobs map[string]struct {
			Steps []struct {
				Name, Uses, Run string
				With            map[string]string
			}
		}
	}
	read := func(file string) (deployments, hosts, render string) {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var of workflow
		if err := yaml.Unmarshal(text, &of); err != nil {
			t.Fatal(err)
		}
		for _, step := range of.Jobs["plan"].Steps {
			if strings.HasPrefix(step.Uses, "step-security/harden-runner@") {
				hosts = step.Uses + " " + step.With["egress-policy"] + " " + step.With["allowed-endpoints"]
			}
			if step.Name == "Render" {
				render = step.Run
			}
		}
		return of.Env["DEPLOYMENTS"], hosts, render
	}
	deployments, hosts, render := read(filepath.Join(root, ".github", "workflows", "costroid.yml"))
	ranDeployments, ranHosts, ranRender := read("../../.github/workflows/" + made + ".yml")
	for what, pair := range map[string][2]string{"DEPLOYMENTS": {deployments, ranDeployments}, "the hosts": {hosts, ranHosts}, "the step Render": {render, ranRender}} {
		if pair[0] == "" || pair[0] != pair[1] {
			t.Errorf("%s of .github/workflows/%s.yml:\n%s\ninit writes:\n%s", what, made, pair[1], pair[0])
		}
	}
}
