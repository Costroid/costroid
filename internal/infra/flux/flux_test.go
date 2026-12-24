package flux

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/manifests"
)

// webChart is a chart whose one Deployment runs replicas pods of cpu each.
func webChart(version, replicas string) map[string]string {
	return map[string]string{
		"Chart.yaml":              "apiVersion: v2\nname: web\nversion: " + version + "\n",
		"values.yaml":             "replicas: " + replicas + "\ncpu: 100m\nmemory: 64Mi\n",
		"values-large.yaml":       "replicas: 8\ncpu: \"1\"\nmemory: 1Gi\n",
		"templates/web.yaml":      webTemplate,
		"templates/a-secret.yaml": "apiVersion: v1\nkind: Secret\nmetadata: {name: kept}\nstringData: {password: kept-out}\n",
	}
}

const webTemplate = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ .Release.Name }}
spec:
  replicas: {{ .Values.replicas }}
  template:
    spec:
      containers:
        - name: web
          image: web
          resources: {requests: {cpu: {{ .Values.cpu | quote }}, memory: {{ .Values.memory }}}}
`

// published are the versions of the chart that the registry of the tests holds.
var published = map[string]map[string]string{"1.0.0": webChart("1.0.0", "1"), "1.1.0": webChart("1.1.0", "2")}

// registry serves the published charts as a chart repository.
func registry(t *testing.T) string {
	files, index := map[string][]byte{}, "apiVersion: v1\nentries:\n  web:\n"
	for _, version := range slices.Sorted(maps.Keys(published)) {
		var packed bytes.Buffer
		zipped := gzip.NewWriter(&packed)
		archive := tar.NewWriter(zipped)
		for name, text := range published[version] {
			if err := archive.WriteHeader(&tar.Header{Name: "web/" + name, Mode: 0o644, Size: int64(len(text))}); err != nil {
				t.Fatal(err)
			}
			if _, err := archive.Write([]byte(text)); err != nil {
				t.Fatal(err)
			}
		}
		if err := errors.Join(archive.Close(), zipped.Close()); err != nil {
			t.Fatal(err)
		}
		files["/web-"+version+".tgz"] = packed.Bytes()
		index += "  - {apiVersion: v2, name: web, version: " + version + ", urls: [web-" + version + ".tgz]}\n"
	}
	files["/index.yaml"] = []byte(index)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, held := files[r.URL.Path]; !held {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(files[r.URL.Path])
	}))
	t.Cleanup(server.Close)
	return server.URL
}

// tools run kubectl and helm: the ones of this machine, and stand-ins for the
// few parts of them that these tests use.
func tools(t *testing.T) map[string]Runner {
	all := map[string]Runner{"stand-ins": standIn}
	_, noKubectl := exec.LookPath("kubectl")
	_, noHelm := exec.LookPath("helm")
	if noKubectl != nil || noHelm != nil {
		t.Log("kubectl or helm is not on PATH, so the stand-ins alone are read")
		return all
	}
	home := t.TempDir()
	all["kubectl and helm"] = func(ctx context.Context, directory, program string, args ...string) ([]byte, error) {
		command := exec.CommandContext(ctx, program, args...)
		command.Dir, command.Env = directory, append(os.Environ(), "HELM_CACHE_HOME="+home, "HELM_CONFIG_HOME="+home, "HELM_DATA_HOME="+home)
		out, err := command.Output()
		if failed, ok := errors.AsType[*exec.ExitError](err); ok {
			err = fmt.Errorf("%s: %s", program, failed.Stderr)
		}
		return out, err
	}
	return all
}

func readYAML(file string) (map[string]any, error) {
	text, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var fields map[string]any
	return fields, yaml.Unmarshal(text, &fields)
}

func standIn(_ context.Context, directory, program string, args ...string) ([]byte, error) {
	if program == "kubectl" {
		all, err := kustomized(args[len(args)-1])
		var out bytes.Buffer
		for _, of := range all {
			text, _ := yaml.Marshal(of)
			out.WriteString("---\n" + string(text))
		}
		return out.Bytes(), err
	}
	named, values, version, repository := []string{}, map[string]any{}, "", ""
	namespace, into := "", ""
	var files, sets []string
	for _, arg := range args[1:] {
		flag, value, _ := strings.Cut(arg, "=")
		switch flag {
		case "--values":
			files = append(files, value)
		case "--set", "--set-string":
			sets = append(sets, value)
		case "--version":
			version = value
		case "--repo":
			repository = value
		case "--namespace":
			namespace = value
		case "--untardir":
			into = value
		case "--untar":
		default:
			named = append(named, arg)
		}
	}
	chart := named[len(named)-1]
	if repository != "" {
		if version == "" || version == "1.x" {
			version = "1.1.0"
		}
		if published[version] == nil || chart != "web" || !strings.HasPrefix(repository, "http") {
			return nil, fmt.Errorf("helm: no chart %s %s", chart, version)
		}
		chart = filepath.Join(directory, "fetched")
		if args[0] == "pull" {
			chart = filepath.Join(into, "web")
		}
		for name, text := range published[version] {
			if err := errors.Join(os.MkdirAll(filepath.Dir(filepath.Join(chart, name)), 0o755), os.WriteFile(filepath.Join(chart, name), []byte(text), 0o644)); err != nil {
				return nil, err
			}
		}
	}
	if args[0] != "template" {
		return nil, nil
	}
	for _, file := range append([]string{filepath.Join(chart, "values.yaml")}, files...) {
		more, err := readYAML(file)
		if err != nil {
			return nil, err
		}
		merge(values, more)
	}
	for _, set := range sets {
		name, value, _ := strings.Cut(set, "=")
		values[name] = value
	}
	_ = namespace // helm writes none into an object whose template states none
	return fmt.Appendf(nil, "---\n# Source: web/templates/a-secret.yaml\napiVersion: v1\nkind: Secret\nmetadata: {name: kept}\nstringData: {password: kept-out}\n---\n# Source: web/templates/web.yaml\n%s",
		strings.NewReplacer("{{ .Release.Name }}", named[0], "{{ .Values.replicas }}", fmt.Sprint(values["replicas"]), "{{ .Values.cpu | quote }}", strconv.Quote(fmt.Sprint(values["cpu"])), "{{ .Values.memory }}", fmt.Sprint(values["memory"])).Replace(webTemplate)), nil
}

// kustomized is what a directory of Kustomize builds, with the keys that these
// tests write.
func kustomized(directory string) ([]map[string]any, error) {
	file, err := readYAML(filepath.Join(directory, "kustomization.yaml"))
	if err != nil {
		return nil, err
	}
	list := func(name string) []any { all, _ := file[name].([]any); return all }
	var built []map[string]any
	for _, resource := range list("resources") {
		at := filepath.Join(directory, resource.(string))
		if info, err := os.Stat(at); err != nil {
			return nil, err
		} else if info.IsDir() {
			more, err := kustomized(at)
			if err != nil {
				return nil, err
			}
			built = append(built, more...)
			continue
		}
		text, err := os.ReadFile(at)
		if err != nil {
			return nil, err
		}
		for _, document := range separator.Split(string(text), -1) {
			var of map[string]any
			if err := yaml.Unmarshal([]byte(document), &of); err != nil {
				return nil, err
			}
			if of != nil {
				built = append(built, of)
			}
		}
	}
	for _, each := range list("patches") {
		patch := each.(map[string]any)
		text := []byte(fmt.Sprint(patch["patch"]))
		if name, stated := patch["path"].(string); stated {
			if text, err = os.ReadFile(filepath.Join(directory, name)); err != nil {
				return nil, err
			}
		}
		var fields map[string]any
		if err := yaml.Unmarshal(text, &fields); err != nil {
			return nil, err
		}
		for _, of := range built {
			if of["kind"] == fields["kind"] && of["metadata"].(map[string]any)["name"] == fields["metadata"].(map[string]any)["name"] {
				merge(of, fields)
			}
		}
	}
	if namespace, stated := file["namespace"].(string); stated {
		for _, of := range built {
			of["metadata"].(map[string]any)["namespace"] = namespace
		}
	}
	return built, nil
}

// repository writes files into a new directory. REGISTRY in one is the address
// of a chart repository.
func repository(t *testing.T, address string, all ...map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for _, files := range all {
		for name, text := range files {
			file := filepath.Join(root, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(strings.ReplaceAll(text, "REGISTRY", address)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root
}

// printed runs the command on a cluster, and gives its output and its notes.
func printed(t *testing.T, run Runner, root, cluster string, skip ...string) (string, []string, error) {
	t.Helper()
	var out bytes.Buffer
	var notes []string
	err := Print(t.Context(), Options{Root: root, Cluster: cluster, Skip: skip, Run: run, Note: func(line string) { notes = append(notes, line) }}, &out)
	if strings.Contains(out.String()+strings.Join(notes, "")+fmt.Sprint(err), "kept-out") {
		t.Errorf("a value of a Secret stands in the output:\n%s\n%s\n%v", out.String(), notes, err)
	}
	return out.String(), notes, err
}

// asked are the workloads of an output, each with its pods and what one of them
// asks for, and the objects of Flux in it.
func asked(t *testing.T, output string) []string {
	t.Helper()
	all, err := objects([]byte(output))
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, of := range all {
		var fields struct {
			Spec struct {
				Replicas any `yaml:"replicas"`
				Template struct {
					Spec struct {
						Containers []struct {
							Resources struct {
								Requests map[string]string `yaml:"requests"`
							} `yaml:"resources"`
						} `yaml:"containers"`
					} `yaml:"spec"`
				} `yaml:"template"`
			} `yaml:"spec"`
		}
		if err := of.into(&fields); err != nil {
			t.Fatal(err)
		}
		line := of.key().String()
		for _, container := range fields.Spec.Template.Spec.Containers {
			line += fmt.Sprintf(": %v of %s", fields.Spec.Replicas, container.Resources.Requests["cpu"])
		}
		lines = append(lines, line)
	}
	slices.Sort(lines)
	return lines
}

const (
	fluxKustomization = "apiVersion: kustomize.toolkit.fluxcd.io/v1\nkind: Kustomization\n"
	fluxRelease       = "apiVersion: helm.toolkit.fluxcd.io/v2\nkind: HelmRelease\n"
	fluxSource        = "apiVersion: source.toolkit.fluxcd.io/v1\nkind: "
	ownSource         = "sourceRef: {kind: GitRepository, name: flux-system}"
	chartRepository   = fluxSource + "HelmRepository\nmetadata: {name: charts, namespace: apps}\nspec: {url: \"REGISTRY\"}\n"
	fromCharts        = "chart: {spec: {chart: web, version: 1.0.0, sourceRef: {kind: HelmRepository, name: charts}}}"
)

// fleet is a repository as Flux's guide lays one out: a base, and for each of
// two clusters an overlay on it that patches the release.
var fleet = map[string]string{
	"clusters/production/flux-system/kustomization.yaml": "resources: [gotk-sync.yaml]\n",
	"clusters/production/flux-system/gotk-sync.yaml": fluxSource + "GitRepository\nmetadata: {name: flux-system, namespace: flux-system}\nspec: {url: \"ssh://git@github.com/example/fleet\"}\n---\n" +
		fluxKustomization + "metadata: {name: flux-system, namespace: flux-system}\nspec: {path: ./clusters/production, " + ownSource + "}\n",
	"clusters/production/apps.yaml":      fluxKustomization + "metadata: {name: apps, namespace: flux-system}\nspec: {path: ./apps/production, " + ownSource + "}\n",
	"clusters/staging/apps.yaml":         fluxKustomization + "metadata: {name: apps, namespace: flux-system}\nspec: {path: ./apps/staging, " + ownSource + "}\n",
	"apps/base/kustomization.yaml":       "resources: [charts.yaml, shop.yaml]\n",
	"apps/base/charts.yaml":              chartRepository,
	"apps/base/shop.yaml":                fluxRelease + "metadata: {name: shop, namespace: apps}\nspec:\n  " + fromCharts + "\n  values: {cpu: 250m}\n",
	"apps/production/kustomization.yaml": "resources: [../base]\npatches: [{path: shop.yaml}]\n",
	"apps/production/shop.yaml":          fluxRelease + "metadata: {name: shop, namespace: apps}\nspec: {values: {replicas: 4}}\n",
	"apps/staging/kustomization.yaml":    "resources: [../base]\n",
}

// TestAChangeOfTheBaseMovesEachCluster renders two clusters that share a base,
// before a change to the base and after it.
func TestAChangeOfTheBaseMovesEachCluster(t *testing.T) {
	address := registry(t)
	change := map[string]string{"apps/base/shop.yaml": strings.Replace(fleet["apps/base/shop.yaml"], "250m", "500m", 1)}
	for name, run := range tools(t) {
		t.Run(name, func(t *testing.T) {
			before, after := repository(t, address, fleet), repository(t, address, fleet, change)
			for cluster, want := range map[string]struct{ was, is, says string }{
				// Four pods take 0.25 vCPU more each, and one pod does.
				"clusters/production": {"Deployment apps/shop: 4 of 250m", "Deployment apps/shop: 4 of 500m", "the change asks the cluster for 1 vCPU more"},
				"clusters/staging":    {"Deployment apps/shop: 1 of 250m", "Deployment apps/shop: 1 of 500m", "the change asks the cluster for 0.25 vCPU more"},
			} {
				was, _, err := printed(t, run, before, cluster)
				if err != nil {
					t.Fatal(err)
				}
				is, notes, err := printed(t, run, after, cluster)
				if err != nil || len(notes) > 0 {
					t.Fatal(err, notes)
				}
				if got := asked(t, was); !slices.Equal(got, []string{want.was}) {
					t.Errorf("%s ran %q before, want %q", cluster, got, want.was)
				}
				if got := asked(t, is); !slices.Equal(got, []string{want.is}) {
					t.Errorf("%s runs %q after, want %q", cluster, got, want.is)
				}
				if got := compared(t, was, is).Sentence(); !strings.Contains(got, want.says) {
					t.Errorf("%s: %q, want %q", cluster, got, want.says)
				}
			}
		})
	}
}

func compared(t *testing.T, before, after string) focusfile.Deployment {
	t.Helper()
	was, err := manifests.Read([]byte(before))
	if err != nil {
		t.Fatal(err)
	}
	is, err := manifests.Read([]byte(after))
	if err != nil {
		t.Fatal(err)
	}
	return manifests.Compare("", was, is)
}

// release is a cluster of one release with these lines in its spec.
func release(spec string) map[string]string {
	return map[string]string{"cluster/charts.yaml": chartRepository, "cluster/shop.yaml": fluxRelease + "metadata: {name: shop, namespace: apps}\nspec:\n  " + spec + "\n"}
}

func and(files map[string]string, name, text string) map[string]string {
	more := maps.Clone(files)
	more[name] = text
	return more
}

func encoded(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }

func gitSource(name, url, branch string) string {
	return fluxSource + "GitRepository\nmetadata: {name: " + name + ", namespace: flux-system}\nspec: {url: \"" + url + "\", ref: {branch: " + branch + "}}\n"
}

// fromArtifact is a Kustomization on what an ArtifactGenerator makes, and madeOf
// is such a generator.
func fromArtifact(name, directory string) string {
	return fluxKustomization + "metadata: {name: " + name + ", namespace: flux-system}\nspec: {path: " + directory + ", sourceRef: {kind: ExternalArtifact, name: " + name + "}}\n"
}

func madeOf(artifact string) string {
	return "apiVersion: source.extensions.fluxcd.io/v1beta1\nkind: ArtifactGenerator\nmetadata: {name: parts, namespace: flux-system}\nspec:\n  sources: [{alias: fleet, kind: GitRepository, name: flux-system}]\n  artifacts: [" + artifact + "]\n"
}

const deployment = "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: api, namespace: apps}\nspec:\n  replicas: 2\n  template:\n    spec:\n      containers:\n        - name: api\n          resources:\n            requests:\n              cpu: 100m\n"

// TestWhatFluxDeploys holds the output to what Flux's pages say of each field.
func TestWhatFluxDeploys(t *testing.T) {
	address := registry(t)
	inChart := map[string]string{}
	for name, text := range webChart("0.1.0", "3") {
		inChart["charts/web/"+name] = text
	}
	inChart["cluster/shop.yaml"] = fluxRelease + "metadata: {name: shop, namespace: apps}\nspec: {chart: {spec: {chart: ./charts/web, " + ownSource + "}}}\n"
	large := maps.Clone(inChart)
	large["cluster/shop.yaml"] = strings.Replace(inChart["cluster/shop.yaml"], "./charts/web,", "./charts/web, valuesFiles: [charts/web/values-large.yaml, missing.yaml], ignoreMissingValuesFiles: true,", 1)
	configMap := "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: sizes, namespace: apps}\ndata:\n  values.yaml: |\n    replicas: 5\n    cpu: 300m\n  count: \"7\"\n"
	variables := func(spec string) string {
		return fluxKustomization + "metadata: {name: apps, namespace: flux-system}\nspec:\n  path: apps\n  " + ownSource + "\n  " + spec + "\n"
	}
	const toEast = " deploys to another cluster, the one of its kubeConfig: it counts here, and each namespace there starts with east:"
	named := func(name, config string) string {
		return strings.Replace(variables("kubeConfig: {"+config+"}"), "name: apps", "name: "+name, 1)
	}
	counted := strings.NewReplacer("replicas: 2", "replicas: ${COUNT:=6}", "100m", "${CPU}").Replace(deployment)

	for name, c := range map[string]struct {
		files map[string]string
		skip  []string
		want  []string
		notes []string
	}{
		"the version and the chart's own values": {files: release(fromCharts), want: []string{"Deployment apps/shop: 1 of 100m"}},
		"a range of versions": {
			files: release(strings.Replace(fromCharts, "1.0.0", "1.x", 1)), want: []string{"Deployment apps/shop: 2 of 100m"},
		},
		"values files in place of the chart's own": {
			files: release(strings.Replace(fromCharts, "chart: web,", "chart: web, valuesFiles: [values-large.yaml],", 1)), want: []string{"Deployment apps/shop: 8 of 1"},
		},
		"a target namespace, which starts the name": {
			files: release(fromCharts + "\n  targetNamespace: live"), want: []string{"Deployment live/live-shop: 1 of 100m"},
		},
		"a name of its own":                                 {files: release(fromCharts + "\n  releaseName: store"), want: []string{"Deployment apps/store: 1 of 100m"}},
		"a chart of the repository":                         {files: inChart, want: []string{"Deployment apps/shop: 3 of 100m"}},
		"a chart of the repository with other values files": {files: large, want: []string{"Deployment apps/shop: 8 of 1"}},
		"a HelmChart": {
			files: and(release("chartRef: {kind: HelmChart, name: web}"), "cluster/web.yaml", fluxSource+"HelmChart\nmetadata: {name: web, namespace: apps}\nspec: {chart: web, version: 1.1.0, sourceRef: {kind: HelmRepository, name: charts}}\n"),
			want:  []string{"Deployment apps/shop: 2 of 100m"},
		},
		"values of a ConfigMap, then its own, then those with a path": {
			files: and(release(fromCharts+"\n  values: {replicas: 6, cpu: 200m}\n  valuesFrom: [{kind: ConfigMap, name: sizes, valuesKey: count, targetPath: replicas}, {kind: ConfigMap, name: sizes}]"), "cluster/sizes.yaml", configMap),
			want:  []string{"ConfigMap apps/sizes", "Deployment apps/shop: 7 of 200m"},
		},
		"values of a Secret that stands open": {
			files: and(release(fromCharts+"\n  valuesFrom: [{kind: Secret, name: sizes}]"), "cluster/sizes.yaml", "apiVersion: v1\nkind: Secret\nmetadata: {name: sizes, namespace: apps}\ndata: {values.yaml: "+encoded("replicas: 5\nnote: kept-out\n")+"}\n"),
			want:  []string{"Deployment apps/shop: 5 of 100m"},
		},
		"values of a Secret in the cluster alone": {
			files: release(fromCharts + "\n  valuesFrom: [{kind: Secret, name: sizes, optional: true}]"),
			want:  []string{"Deployment apps/shop: 1 of 100m"},
			notes: []string{"HelmRelease apps/shop takes values from Secret apps/sizes, which this repository does not hold: it is rendered without them"},
		},
		"values of a Secret that SOPS encrypted": {
			files: and(release(fromCharts+"\n  valuesFrom: [{kind: Secret, name: sizes}]"), "cluster/sizes.yaml", "apiVersion: v1\nkind: Secret\nmetadata: {name: sizes, namespace: apps}\nstringData: {values.yaml: \"ENC[AES256_GCM,data:kept-out,type:str]\"}\nsops: {mac: x}\n"),
			want:  []string{"Deployment apps/shop: 1 of 100m", "HelmRelease apps/shop"},
			notes: []string{"HelmRelease apps/shop takes values from Secret apps/sizes, which is encrypted: it is rendered without them"},
		},
		"the patches of a post renderer": {
			files: release(fromCharts + "\n  postRenderers: [{kustomize: {images: [{name: web, newTag: v2}]}}, {kustomize: {patches: [{patch: \"{apiVersion: apps/v1, kind: Deployment, metadata: {name: shop}, spec: {replicas: 9}}\"}]}}]"),
			want:  []string{"Deployment apps/shop: 9 of 100m"},
		},
		"a release that is left out": {
			files: release(fromCharts), skip: []string{"apps/shop"}, want: []string{"HelmRelease apps/shop"}, notes: []string{"HelmRelease apps/shop is left out: --skip names it"},
		},
		"a chart of a source in the cluster alone": {
			files: release(strings.Replace(fromCharts, "name: charts", "name: others", 1)), want: []string{"HelmRelease apps/shop"},
			notes: []string{"HelmRelease apps/shop is left out: its chart is of HelmRepository apps/others, which this repository does not hold"},
		},
		"plain manifests, and a namespace from the Kustomization": {
			files: map[string]string{"cluster/apps.yaml": variables("targetNamespace: live"), "apps/api/api.yaml": deployment}, want: []string{"Deployment live/api: 2 of 100m"},
		},
		"variables, with a value to fall back on": {
			files: map[string]string{"cluster/apps.yaml": variables("postBuild: {substitute: {CPU: 700m}}"), "apps/api.yaml": counted}, want: []string{"Deployment apps/api: 6 of 700m"},
		},
		"variables of a ConfigMap that a later Kustomization brings": {
			files: map[string]string{
				"cluster/apps.yaml": variables("postBuild: {substituteFrom: [{kind: ConfigMap, name: sizes}]}"), "apps/api.yaml": counted,
				"cluster/sizes.yaml": strings.NewReplacer("name: apps", "name: sizes", "path: apps", "path: sizes").Replace(variables("")),
				"sizes/sizes.yaml":   "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: sizes, namespace: flux-system}\ndata: {COUNT: \"3\", CPU: 900m}\n",
			},
			want: []string{"ConfigMap flux-system/sizes", "Deployment apps/api: 3 of 900m"},
		},
		"no variable at all": {
			files: map[string]string{"cluster/apps.yaml": variables("prune: true"), "apps/api.yaml": strings.Replace(deployment, "name: api,", "name: api, labels: {a: \"${B}\"},", 1)}, want: []string{"Deployment apps/api: 2 of 100m"},
		},
		"a variable that is encrypted": {
			files: map[string]string{
				"cluster/apps.yaml": variables("postBuild: {substituteFrom: [{kind: Secret, name: hidden}]}"), "apps/api.yaml": strings.Replace(deployment, "name: api,", "name: api, annotations: {host: \"api.${DOMAIN}\"},", 1),
				"cluster/hidden.yaml": "apiVersion: v1\nkind: Secret\nmetadata: {name: hidden, namespace: flux-system}\nstringData: {DOMAIN: \"ENC[AES256_GCM,data:kept-out]\", OTHER: \"ENC[AES256_GCM,data:kept-out]\"}\nsops: {mac: x}\n",
			},
			want:  []string{"Deployment apps/api: 2 of 100m", "Kustomization flux-system/apps"},
			notes: []string{"Kustomization flux-system/apps takes DOMAIN from Secret flux-system/hidden, which is encrypted: it is rendered without the value"},
		},
		"a variable of a Secret in the cluster alone": {
			files: map[string]string{"cluster/apps.yaml": variables("postBuild: {substituteFrom: [{kind: Secret, name: hidden}], substitute: {CPU: 100m}}"), "apps/api.yaml": counted},
			want:  []string{"Deployment apps/api: 6 of 100m"},
			notes: []string{"Kustomization flux-system/apps takes COUNT from Secret flux-system/hidden, which this repository does not hold: it is rendered without the value"},
		},
		"another repository": {
			files: map[string]string{"cluster/apps.yaml": strings.Replace(variables(""), "name: flux-system}\n", "name: other}\n", 1) + "---\n" + fluxSource + "GitRepository\nmetadata: {name: other, namespace: flux-system}\nspec: {url: \"https://github.com/example/other\"}\n"},
			want:  []string{"Kustomization flux-system/apps"},
			notes: []string{"Kustomization flux-system/apps is left out: it deploys GitRepository flux-system/other, which is not this repository"},
		},
		"another branch of this repository": {
			files: map[string]string{
				"cluster/sync.yaml": strings.Replace(strings.Replace(variables(""), "path: apps", "path: cluster", 1), "name: apps", "name: flux-system", 1) + "---\n" +
					gitSource("flux-system", "https://github.com/example/fleet", "main") + "---\n" + gitSource("team", "ssh://git@github.com/example/fleet", "team"),
				"cluster/apps.yaml": strings.Replace(variables(""), "name: flux-system}\n", "name: team}\n", 1),
				"apps/api.yaml":     deployment,
			},
			want:  []string{"Kustomization flux-system/apps"},
			notes: []string{"Kustomization flux-system/apps is left out: it deploys GitRepository flux-system/team, which is another branch or tag of this repository"},
		},
		"another cluster, which a kubeConfig names": {
			files: map[string]string{
				"cluster/apps.yaml": variables("kubeConfig: {secretRef: {name: east}}"), "apps/api.yaml": deployment, "cluster/charts.yaml": chartRepository,
				"cluster/shop.yaml": fluxRelease + "metadata: {name: shop, namespace: apps}\nspec: {kubeConfig: {secretRef: {name: west}}, " + fromCharts + "}\n",
			},
			want:  []string{"Deployment east:apps/api: 2 of 100m", "Deployment west:apps/shop: 1 of 100m"},
			notes: []string{"Kustomization flux-system/apps" + toEast, "HelmRelease apps/shop" + strings.ReplaceAll(toEast, "east", "west")},
		},
		"one directory for several clusters": {
			files: map[string]string{
				"apps/api.yaml": deployment, "cluster/here.yaml": variables(""), "cluster/east.yaml": named("east", "secretRef: {name: east, key: value}"), "cluster/west.yaml": named("west", "configMapRef: {name: west}"),
				"cluster/keys.yaml": named("keys", "secretRef: {name: east, key: other}"),
			},
			want: []string{"Deployment apps/api: 2 of 100m", "Deployment east.other:apps/api: 2 of 100m", "Deployment east:apps/api: 2 of 100m", "Deployment west:apps/api: 2 of 100m"},
			notes: []string{
				"Kustomization flux-system/east" + toEast, "Kustomization flux-system/keys" + strings.ReplaceAll(toEast, "east", "east.other"), "Kustomization flux-system/west" + strings.ReplaceAll(toEast, "east", "west"),
			},
		},
		"two clusters whose kubeConfigs have one name": {
			files: map[string]string{
				"apps/api.yaml": deployment, "cluster/a.yaml": strings.Replace(named("a", "secretRef: {name: east}"), "namespace: flux-system", "namespace: one", 1), "cluster/b.yaml": strings.Replace(named("b", "secretRef: {name: east}"), "namespace: flux-system", "namespace: two", 1),
			},
			want:  []string{"Deployment east:apps/api: 2 of 100m", "Deployment two.east:apps/api: 2 of 100m"},
			notes: []string{"Kustomization one/a" + toEast, "Kustomization two/b" + strings.ReplaceAll(toEast, "east", "two.east")},
		},
		"a release that several clusters deploy themselves": {
			files: map[string]string{
				"apps/shop.yaml": release(fromCharts)["cluster/shop.yaml"], "apps/charts.yaml": chartRepository, "cluster/east.yaml": named("east", "secretRef: {name: east}"), "cluster/west.yaml": named("west", "secretRef: {name: west}"),
			},
			want:  []string{"Deployment east:apps/shop: 1 of 100m", "Deployment west:apps/shop: 1 of 100m"},
			notes: []string{"Kustomization flux-system/east" + toEast, "Kustomization flux-system/west" + strings.ReplaceAll(toEast, "east", "west")},
		},
		"a Kustomization that takes itself to another cluster": {
			files: map[string]string{"apps/api.yaml": deployment, "apps/again.yaml": named("again", "secretRef: {name: east}"), "cluster/again.yaml": named("again", "secretRef: {name: east}")},
			// Two manifests of one name count once.
			want:  []string{"Deployment east:apps/api: 2 of 100m", "Deployment east:apps/api: 2 of 100m"},
			notes: []string{"Kustomization flux-system/again" + toEast, "Kustomization east:flux-system/again" + toEast},
		},
		"a word of --skip that names nothing": {
			files: map[string]string{"cluster/apps.yaml": variables(""), "apps/api.yaml": deployment}, skip: []string{"flux-system/app", "other/apps"},
			want:  []string{"Deployment apps/api: 2 of 100m"},
			notes: []string{"--skip names flux-system/app, and no HelmRelease or Kustomization has that name", "--skip names other/apps, and no HelmRelease or Kustomization has that name"},
		},
		"a name with a line of its own": {
			files: map[string]string{"cluster/apps.yaml": strings.Replace(variables(""), "name: apps", `name: "a\n::error::b\r"`, 1)}, skip: []string{"a\n::error::b\r"},
			want: []string{"Kustomization flux-system/a?::error::b?"}, notes: []string{"Kustomization flux-system/a?::error::b? is left out: --skip names it"},
		},
		"an artifact of parts of the repository": {
			files: map[string]string{"cluster/apps.yaml": fromArtifact("apps", "./apps/live"), "cluster/made.yaml": madeOf(`{name: apps, copy: [{from: "@fleet/apps/**", to: "@artifact/apps/"}]}`), "apps/base/api.yaml": deployment, "apps/live/kustomization.yaml": "resources: [../base/api.yaml]\n"},
			want:  []string{"Deployment apps/api: 2 of 100m"},
		},
		"an artifact for each directory of a pattern": {
			files: map[string]string{
				"cluster/apps.yaml":        fromArtifact("apps-shop", ".") + "---\n" + fromArtifact("apps-db", "."),
				"cluster/made.yaml":        strings.Replace(madeOf(`{name: "{ns}-{app}", copy: [{from: "@fleet/teams/{ns}/{app}/**", to: "@artifact/"}]}`), "spec:", "spec:\n  pathPattern: \"@fleet/teams/{ns}/{app}\"", 1),
				"teams/apps/Shop/api.yaml": deployment, "teams/apps/db/db.yaml": strings.Replace(deployment, "name: api,", "name: db,", 1),
			},
			want: []string{"Deployment apps/api: 2 of 100m", "Deployment apps/db: 2 of 100m"},
		},
		"an artifact whose later copies win, merge and leave out": {
			files: map[string]string{
				"cluster/apps.yaml": fromArtifact("apps", "."),
				"cluster/made.yaml": madeOf(`{name: apps, copy: [{from: "@fleet/base/api.yaml", to: "@artifact/api.yaml"}, {from: "@fleet/live/", to: "@artifact/live", exclude: ["*.txt", "old/**"]}, {from: "@fleet/more/api.yaml", to: "@artifact/api.yaml", strategy: Merge}, {from: "@fleet/none/**", to: "@artifact/", optional: true}]}`),
				"base/api.yaml":     deployment, "more/api.yaml": "spec: {replicas: 9}\n",
				"live/db.yaml": strings.Replace(deployment, "name: api,", "name: db,", 1), "live/old/x.yaml": deployment, "live/notes.txt": "",
			},
			want: []string{"Deployment apps/api: 9 of 100m", "Deployment apps/db: 2 of 100m"},
		},
		"an artifact in a form that is not read": {
			files: map[string]string{"cluster/apps.yaml": fromArtifact("apps", "."), "cluster/made.yaml": madeOf(`{name: apps, copy: [{from: "@fleet/apps/**", to: "@artifact/", strategy: Extract}]}`)},
			want:  []string{"Kustomization flux-system/apps"},
			notes: []string{"Kustomization flux-system/apps is left out: it deploys ExternalArtifact flux-system/apps, whose ArtifactGenerator flux-system/parts this command does not read"},
		},
		"an artifact that nothing here makes": {
			files: map[string]string{"cluster/apps.yaml": fromArtifact("apps", ".")},
			want:  []string{"Kustomization flux-system/apps"},
			notes: []string{"Kustomization flux-system/apps is left out: it deploys ExternalArtifact flux-system/apps, which nothing in this repository makes"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			for tool, run := range tools(t) {
				output, notes, err := printed(t, run, repository(t, address, c.files), "cluster", c.skip...)
				if err != nil {
					t.Fatalf("%s: %v", tool, err)
				}
				if got := asked(t, output); !slices.Equal(got, c.want) {
					t.Errorf("%s: Flux deploys %q, want %q", tool, got, c.want)
				}
				if !slices.Equal(notes, c.notes) {
					t.Errorf("%s: it notes %q, want %q", tool, notes, c.notes)
				}
			}
		})
	}
}

// TestWhatKeepsItFromRendering holds that a part that cannot be read fails the
// command with the name of its object, and never prints a part of the rest.
func TestWhatKeepsItFromRendering(t *testing.T) {
	address := registry(t)
	counted := strings.Replace(deployment, "replicas: 2", "replicas: ${COUNT}", 1)
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"a version that is not published": {release(strings.Replace(fromCharts, "1.0.0", "7.0.0", 1)), "HelmRelease apps/shop could not be rendered: "},
		"a key that a ConfigMap lacks": {
			and(release(fromCharts+"\n  valuesFrom: [{kind: ConfigMap, name: sizes}]"), "cluster/sizes.yaml", "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: sizes, namespace: apps}\ndata: {other: \"1\"}\n"),
			"ConfigMap apps/sizes has no key values.yaml",
		},
		"a directory that is not there": {
			map[string]string{"cluster/all.yaml": fluxSource + "GitRepository\nmetadata: {name: flux-system}\nspec: {url: \"https://github.com/example/fleet\"}\n---\n" +
				fluxKustomization + "metadata: {name: self}\nspec: {path: cluster, " + ownSource + "}\n---\n" + fluxKustomization + "metadata: {name: apps}\nspec: {path: ./apps, " + ownSource + "}\n"},
			"Kustomization apps deploys ./apps, which is no directory of the repository",
		},
		"an artifact of a directory that is not there": {
			map[string]string{"cluster/apps.yaml": fromArtifact("apps", "."), "cluster/made.yaml": madeOf(`{name: apps, copy: [{from: "@fleet/gone/**", to: "@artifact/"}]}`)},
			"Kustomization flux-system/apps could not be built: @fleet/gone/** of ArtifactGenerator flux-system/parts names nothing in the repository",
		},
		"an empty directory": {map[string]string{"cluster/README.md": ""}, "cluster holds no manifests"},
		"a name that helm would read as a flag": {
			release(fromCharts + "\n  releaseName: --post-renderer=x"), `"--post-renderer=x" is no name`,
		},
		"a function that Flux does not read": {
			map[string]string{"cluster/apps.yaml": fluxKustomization + "metadata: {name: apps}\nspec: {path: apps, " + ownSource + ", postBuild: {substitute: {A: b}}}\n", "apps/api.yaml": strings.Replace(counted, "${COUNT}", "${COUNT", 1)},
			"Kustomization apps: the variables in Deployment apps/api are not in a form that Flux reads",
		},
	} {
		t.Run(name, func(t *testing.T) {
			for tool, run := range tools(t) {
				output, _, err := printed(t, run, repository(t, address, c.files), "cluster")
				if err == nil || !strings.Contains(err.Error(), c.want) || output != "" {
					t.Errorf("%s: it printed %q and said %v, want %q", tool, output, err, c.want)
				}
			}
		})
	}
}

// TestAChangeToWhatIsNotReadIsNamed holds that no change to an encrypted value,
// or to a release that is left out, reads as none.
func TestAChangeToWhatIsNotReadIsNamed(t *testing.T) {
	address := registry(t)
	secret := func(values, other string) string {
		return "apiVersion: v1\nkind: Secret\nmetadata: {name: sizes, namespace: apps}\nstringData: {values.yaml: \"ENC[AES256_GCM,data:" + values + "]\", other: \"ENC[AES256_GCM,data:" + other + "]\"}\nsops: {mac: " + values + other + "}\n"
	}
	sealed := "apiVersion: bitnami.com/v1alpha1\nkind: SealedSecret\nmetadata: {name: sizes, namespace: apps}\nspec: {encryptedData: {values.yaml: "
	takes := release(fromCharts + "\n  valuesFrom: [{kind: Secret, name: sizes}]")
	left := release(strings.Replace(fromCharts, "name: charts", "name: others", 1))
	extracted := map[string]string{
		"cluster/apps.yaml": fromArtifact("shop", "."),
		"cluster/made.yaml": madeOf(`{name: shop, copy: [{from: "@fleet/apps/**", to: "@artifact/", strategy: Extract}]}`),
	}
	for name, c := range map[string]struct {
		before, after map[string]string
		moves         bool
	}{
		"the encrypted values":                   {and(takes, "cluster/sizes.yaml", secret("a", "b")), and(takes, "cluster/sizes.yaml", secret("c", "b")), true},
		"another key of the same Secret":         {and(takes, "cluster/sizes.yaml", secret("a", "b")), and(takes, "cluster/sizes.yaml", secret("a", "c")), false},
		"a sealed Secret":                        {and(takes, "cluster/sizes.yaml", sealed+"AgA}}\n"), and(takes, "cluster/sizes.yaml", sealed+"AgB}}\n"), true},
		"a file of an artifact that is not read": {and(extracted, "apps/shop.yaml", "a: 1\n"), and(extracted, "apps/shop.yaml", "a: 2\n"), true},
		"a release that is left out":             {left, and(left, "cluster/shop.yaml", strings.Replace(left["cluster/shop.yaml"], "1.0.0", "1.1.0", 1)), true},
	} {
		t.Run(name, func(t *testing.T) {
			was, _, err := printed(t, standIn, repository(t, address, c.before), "cluster")
			if err != nil {
				t.Fatal(err)
			}
			is, _, err := printed(t, standIn, repository(t, address, c.after), "cluster")
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Join(compared(t, was, is).Lines(func(name string) string { return name }), "\n")
			if named := regexp.MustCompile(`The change also moves a part of (HelmRelease apps|Kustomization flux-system)/shop `).MatchString(lines); named != c.moves {
				t.Errorf("the comment says %q", lines)
			}
		})
	}
}

// TestKustomizationsWithoutEnd holds that the reading ends where each
// Kustomization makes one of another name.
func TestKustomizationsWithoutEnd(t *testing.T) {
	root := repository(t, "", map[string]string{
		"cluster/apps.yaml": fluxKustomization + "metadata: {name: more}\nspec: {path: apps, " + ownSource + ", postBuild: {substitute: {N: \"1\"}}}\n",
		"apps/more.yaml":    fluxKustomization + "metadata: {name: \"more-${N}\"}\nspec: {path: apps, " + ownSource + ", postBuild: {substitute: {N: \"${N}1\"}}}\n",
	})
	if _, _, err := printed(t, standIn, root, "cluster"); err == nil || err.Error() != "cluster holds more than 2000 Kustomizations" {
		t.Errorf("it said %v", err)
	}
}

// TestNoLinkLeadsOutOfTheRepository holds that a link in a chart is not followed
// when the chart's values are written, and that no link goes into an artifact.
func TestNoLinkLeadsOutOfTheRepository(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside.yaml")
	if err := os.WriteFile(outside, []byte("replicas: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"cluster/shop.yaml": fluxRelease + "metadata: {name: shop, namespace: apps}\nspec: {chart: {spec: {chart: ./web, valuesFiles: [web/values-large.yaml], " + ownSource + "}}}\n",
		"cluster/apps.yaml": fromArtifact("apps", "."), "cluster/made.yaml": madeOf(`{name: apps, copy: [{from: "@fleet/apps/**", to: "@artifact/"}]}`), "apps/api.yaml": deployment,
	}
	for name, text := range webChart("0.1.0", "3") {
		files["web/"+name] = text
	}
	delete(files, "web/values.yaml")
	root := repository(t, "", files)
	for _, link := range []string{"web/values.yaml", "apps/outside.yaml"} {
		if err := os.Symlink(outside, filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	output, _, err := printed(t, standIn, root, "cluster")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := asked(t, output), []string{"Deployment apps/api: 2 of 100m", "Deployment apps/shop: 8 of 1"}; !slices.Equal(got, want) {
		t.Errorf("Flux deploys %q, want %q", got, want)
	}
	if text, err := os.ReadFile(outside); err != nil || string(text) != "replicas: 1\n" {
		t.Errorf("the file outside the repository is %q, %v", text, err)
	}
}

// TestTheNameOfALongRelease is the example of Flux's own page, with the hash that
// it states. The page writes two letters more than the 40 that it says and that
// the controller keeps.
func TestTheNameOfALongRelease(t *testing.T) {
	var h helmRelease
	h.of.Metadata.Name, h.Spec.Namespace = "with-a-nice-object-name", "a-very-lengthy-target-namespace"
	if got, want := h.name(), "a-very-lengthy-target-namespace-with-a-n-97af5d7f41f3"; got != want {
		t.Errorf("the release is %s, want %s", got, want)
	}
}

// TestTheRepositoryKnowsItself reads the remote of a clone and of a worktree of
// one, and compares it with a source in every form of an address.
func TestTheRepositoryKnowsItself(t *testing.T) {
	config := "[core]\n\tbare = false\n[remote \"fork\"]\n\turl = https://github.com/other/fleet\n[remote \"origin\"]\n\turl = https://x-access-token:secret@github.com/Example/Fleet.git\n"
	clone := repository(t, "", map[string]string{".git/config": config, ".git/worktrees/base/commondir": "../..\n"})
	worktree := repository(t, "", map[string]string{".git": "gitdir: " + filepath.Join(clone, ".git", "worktrees", "base") + "\n"})
	for _, root := range []string{clone, worktree} {
		if got := originOf(root); got != "example/fleet" {
			t.Errorf("the repository is %q", got)
		}
	}
	if got := originOf(t.TempDir()); got != "" {
		t.Errorf("a directory with no repository is %q", got)
	}
	for _, url := range []string{"ssh://git@github.com/example/fleet", "git@github.com:example/fleet.git", "https://github.com/example/fleet/", "ssh://git@git.example.com:2222/example/fleet.git"} {
		if got := address(url); got != "example/fleet" {
			t.Errorf("%s is %q", url, got)
		}
	}
	if got := path.Clean(within("./a/../b")); got != "b" || within("../x") != "" || within("") != "." {
		t.Errorf("a path in the repository is %q", got)
	}
}

// TestAReleaseSaysWhereItsValuesComeFrom moves a release that takes values which
// the repository does not tell, and one that takes them all from it. The comment
// names the first and where the values come from, and says nothing of the second.
func TestAReleaseSaysWhereItsValuesComeFrom(t *testing.T) {
	address := registry(t)
	const more = ", which this check did not read. What they set, such as a number of pods, is not in this count."
	secret := func(value string) string {
		return "apiVersion: v1\nkind: Secret\nmetadata: {name: sizes, namespace: apps}\nstringData: {values.yaml: \"" + value + "\"}\n"
	}
	of := func(from string) map[string]string { return release(fromCharts + "\n  valuesFrom: [" + from + "]") }
	bumped := func(files map[string]string) map[string]string {
		return and(files, "cluster/shop.yaml", strings.Replace(files["cluster/shop.yaml"], "1.0.0", "1.1.0", 1))
	}
	hidden, open := of("{kind: Secret, name: sizes}"), and(of("{kind: Secret, name: sizes}"), "cluster/sizes.yaml", secret("cpu: 200m"))
	several := of("{kind: Secret, name: sizes}, {kind: ConfigMap, name: common}, {kind: Secret, name: sizes, valuesKey: other}")
	encrypted := and(hidden, "cluster/sizes.yaml", secret("ENC[AES256_GCM,data:kept-out]")+"sops: {mac: x}\n")
	for name, c := range map[string]struct {
		before, after map[string]string
		want          string
	}{
		"a Secret in the cluster alone":            {hidden, bumped(hidden), "HelmRelease apps/shop was rendered without the values of Secret apps/sizes" + more},
		"several objects, one of them twice":       {several, bumped(several), "HelmRelease apps/shop was rendered without the values of Secret apps/sizes and ConfigMap apps/common" + more},
		"a Secret that is encrypted":               {encrypted, bumped(encrypted), "HelmRelease apps/shop was rendered without the values of Secret apps/sizes" + more},
		"a Secret that the change starts to take":  {release(fromCharts), hidden, "HelmRelease apps/shop was rendered without the values of Secret apps/sizes" + more},
		"a change to nothing of the release":       {hidden, hidden, ""},
		"each value in the repository":             {open, bumped(open), ""},
		"a Secret that the change puts in reach":   {hidden, open, "HelmRelease apps/shop was rendered without the values of Secret apps/sizes" + more},
		"no value but those of the release itself": {release(fromCharts), bumped(release(fromCharts)), ""},
	} {
		t.Run(name, func(t *testing.T) {
			was, _, err := printed(t, standIn, repository(t, address, c.before), "cluster")
			if err != nil {
				t.Fatal(err)
			}
			is, _, err := printed(t, standIn, repository(t, address, c.after), "cluster")
			if err != nil {
				t.Fatal(err)
			}
			d := compared(t, was, is)
			lines := strings.Join(d.Lines(func(name string) string { return name }), "\n")
			if lines != c.want || (len(d.ValuesNotRead) > 0) != (c.want != "") {
				t.Errorf("the comment says %q of %+v, want %q", lines, d.ValuesNotRead, c.want)
			}
			if strings.Contains(was+is, "kept-out") {
				t.Error("an encrypted value is printed")
			}
		})
	}
}

// TestAValueThatOnlyTheClusterHoldsIsSaid deploys objects that rest on a variable
// of a ConfigMap which the repository does not hold, and moves the number that
// stands beside it. The comment names what was rendered without the value, once,
// and only where the change moves that.
func TestAValueThatOnlyTheClusterHoldsIsSaid(t *testing.T) {
	address := registry(t)
	apps := fluxKustomization + "metadata: {name: apps, namespace: flux-system}\nspec: {path: apps, " + ownSource + ", postBuild: {substituteFrom: [{kind: ConfigMap, name: sizes}]}}\n"
	api := func(name, replicas string) string {
		return strings.NewReplacer("name: api,", "name: "+name+",", "replicas: 2", "replicas: "+replicas, "cpu: 100m", "cpu: 100m\n              memory: 64Mi").Replace(deployment)
	}
	shop := func(spec string) string {
		return chartRepository + "---\n" + fluxRelease + "metadata: {name: shop, namespace: apps}\nspec:\n  " + fromCharts + "\n  " + spec + "\n"
	}
	values := func(replicas string) string {
		return "\n---\napiVersion: v1\nkind: ConfigMap\nmetadata: {name: shop, namespace: apps}\ndata: {values.yaml: \"replicas: " + replicas + "\"}\n"
	}
	const more = " was rendered without the values of ConfigMap flux-system/sizes, which this check did not read. What they set, such as a number of pods, is not in this count."
	for name, c := range map[string]struct {
		// apps is what the Kustomization deploys, with NUMBER where the change moves a
		// number from 2 to 3.
		apps    string
		cluster string
		want    string
	}{
		"a manifest that falls back on a number": {apps: api("api", "${COUNT:=NUMBER}"), want: "Kustomization flux-system/apps" + more},
		"a manifest beside such a one":           {apps: api("api", "${COUNT:=2}") + "---\n" + api("web", "NUMBER")},
		"a manifest in which the value shows as missing": {
			apps: strings.Replace(api("api", "NUMBER"), "name: api,", "name: api, annotations: {host: \"${HOST}\"},", 1),
		},
		"a release that falls back on a number":      {apps: shop("values: {replicas: \"${COUNT:=NUMBER}\"}"), want: "HelmRelease apps/shop" + more},
		"a release that takes the value as it is":    {apps: shop("values: {replicas: NUMBER, note: \"${NOTE}\"}"), want: "HelmRelease apps/shop" + more},
		"a release of a ConfigMap with the fallback": {apps: shop("valuesFrom: [{kind: ConfigMap, name: shop}]") + values("${COUNT:=NUMBER}"), want: "HelmRelease apps/shop" + more},
		"a release of a ConfigMap without one":       {apps: shop("valuesFrom: [{kind: ConfigMap, name: shop}]") + values("NUMBER") + "---\n" + api("api", "${COUNT:=2}")},
		"a Kustomization that hands the value on": {
			apps: strings.NewReplacer("name: apps,", "name: more,", "path: apps", "path: more", "substituteFrom: [{kind: ConfigMap, name: sizes}]", "substitute: {OWN: \"${COUNT:=NUMBER}\"}").Replace(apps),
			want: "Kustomization flux-system/more" + more,
		},
		"a ConfigMap of variables that rests on the value": {
			apps: "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: own, namespace: flux-system}\ndata: {OWN: \"${COUNT:=NUMBER}\"}\n---\n" +
				strings.NewReplacer("name: apps,", "name: more,", "path: apps", "path: more", "name: sizes", "name: own").Replace(apps),
			want: "Kustomization flux-system/more" + more,
		},
		"a release in another cluster": {
			apps: shop("values: {replicas: \"${COUNT:=NUMBER}\"}"), cluster: strings.Replace(apps, "path: apps,", "path: apps, kubeConfig: {secretRef: {name: east}},", 1), want: "HelmRelease east:apps/shop" + more,
		},
	} {
		t.Run(name, func(t *testing.T) {
			for tool, run := range tools(t) {
				var sides []string
				for _, number := range []string{"2", "3"} {
					text, _, err := printed(t, run, repository(t, address, map[string]string{
						"cluster/apps.yaml": cmp.Or(c.cluster, apps), "apps/all.yaml": strings.ReplaceAll(c.apps, "NUMBER", number), "more/api.yaml": api("api", "${OWN}"),
					}), "cluster")
					if err != nil {
						t.Fatalf("%s: %v", tool, err)
					}
					sides = append(sides, text)
				}
				d := compared(t, sides[0], sides[1])
				if lines := strings.Join(d.Lines(func(name string) string { return name }), "\n"); lines != c.want || len(d.Workloads) != 1 {
					t.Errorf("%s: the comment says %q of %d workloads, want %q", tool, lines, len(d.Workloads), c.want)
				}
			}
		})
	}
}
