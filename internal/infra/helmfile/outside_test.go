package helmfile

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/manifests"
)

// compared is what the comment says of the change from one output to another.
func compared(t *testing.T, before, after string) focusfile.Deployment {
	t.Helper()
	var sets []*manifests.Set
	for _, text := range []string{before, after} {
		set, err := manifests.Read([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		sets = append(sets, set)
	}
	return manifests.Compare("", sets[0], sets[1])
}

// countingHelm stands in for a helm that renders a chart of one Deployment. Its
// annotation is the text of a file that --set-file names.
const countingHelm = `#!/bin/sh
[ "$1 $2" != "repo add" ] || exit 1
[ "$1" = template ] || exit 0
[ "$2" != broken ] || { printf 'Error: one\n::warning::two\n' >&2; exit 1; }
text=none
for each; do case $each in text=*) text=$(cat "${each#text=}") ;; esac; done
printf 'apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: "%s", annotations: {text: "%s"}}\n' "$2" "$text"
`

const countingChart = `{{ if eq .Release.Name "broken" }}{{ fail "one\n::warning::two" }}{{ end }}
apiVersion: apps/v1
kind: Deployment
metadata: {name: {{ .Release.Name | quote }}, annotations: {text: {{ .Values.text | trim | quote }}}}
`

// TestWhatAHelmfileCanDoToACount has helmfiles that call helm by another name,
// for several clusters, for releases that --skip names and for none.
func TestWhatAHelmfileCanDoToACount(t *testing.T) {
	const none = `echo 'err: no releases found that matches specified selector(name!=web) and environment(default), in any helmfile' >&2; exit 3`
	const web = `[{"name":"web","namespace":"shop","enabled":true,"installed":true,"chart":"./chart"}]`
	for name, c := range map[string]struct {
		// files are the helmfile's, and script does what helmfile does with them.
		files  map[string]string
		script string
		skip   []string
		// want are the names of the objects, with their namespaces.
		want  []string
		notes []string
		// sources are those of values that no release shows.
		sources []focusfile.ValueSource
		fails   string
	}{
		"a helm of another name": {
			files:  map[string]string{"helmfile.yaml": "helmBinary: helm3\nreleases: [{name: web, namespace: shop, chart: ./chart, set: [{name: text, value: ref+vault://a/b}]}]\n"},
			script: "helm3 template web ./chart --namespace shop --set text=ref+vault://a/b",
			want:   []string{"shop/web", "shop/web"},
			notes:  []string{"release shop/web takes a value from vault, which is not read: it is rendered without it"},
		},
		"a helm at a path": {
			files:  map[string]string{"helmfile.yaml": "helmBinary: HELM_AT\nreleases: [{name: web, chart: ./chart}]\n"},
			script: "HELM_AT template web ./chart",
			fails:  "the helmfile names a program of its own in helmBinary",
		},
		"one release for two clusters": {
			files:  map[string]string{"helmfile.yaml": "releases: [{name: web, namespace: shop, chart: ./chart, kubeContext: \"arn:aws/eu\"}, {name: web, namespace: shop, chart: ./chart, kubeContext: us}, {name: db, namespace: shop, chart: ./chart, kubeContext: us}]\n"},
			script: "helm template web ./chart --kube-context arn:aws/eu --namespace shop && helm template web ./chart --kube-context us --namespace shop && helm template db ./chart --kube-context us --namespace shop",
			want:   []string{"arn-aws-eu:shop/web", "shop/db", "us:shop/web"},
			notes:  []string{"release shop/web goes to more than one cluster: each counts, with the name of its cluster before its namespace"},
		},
		"no release beside those that --skip names": {
			files:  map[string]string{"helmfile.yaml": "releases: [{name: web, namespace: shop, chart: ./chart}]\n"},
			script: `case "$*" in *" list "*) echo '` + web + `' ;; *" write-values "*|*" build") ;; *) ` + none + ` ;; esac`,
			skip:   []string{"web"},
			want:   []string{"shop/web"},
			notes:  []string{"release shop/web is left out: --skip names it"},
		},
		"a word of --skip that names no release": {
			files:  map[string]string{"helmfile.yaml": "releases: [{name: web, namespace: shop, chart: ./chart}, {name: db, namespace: shop, chart: ./chart}]\n"},
			script: `case "$*" in *" list "*) echo '` + web + `' ;; *" write-values "*) ;; *) helm template db ./chart --namespace shop ;; esac`,
			skip:   []string{"wbe", "web"},
			want:   []string{"shop/db", "shop/web"},
			notes:  []string{"release shop/web is left out: --skip names it", "--skip names wbe, and no release has that name"},
		},
		// A release shows another value of the encrypted file than the one that
		// becomes a number.
		"values that a template turns into another": {
			files: map[string]string{
				"helmfile.yaml.gotmpl": `environments: {default: {values: [env.yaml]}}
---
repositories: [{name: closed, url: "http://CLOSED_HOST/charts", username: {{ requiredEnv "A_USER" | quote }}, password: {{ requiredEnv "A_WORD" | quote }}}]
releases:
- {name: web, namespace: {{ requiredEnv "A_SPACE" | quote }}, chart: ./chart, kubeContext: {{ requiredEnv "A_CLUSTER" | quote }}, set: [{name: count, value: {{ requiredEnv "PODS" | int }}}, {name: text, value: {{ .Values.pass | quote }}}]}
- {name: db, namespace: shop, chart: ./chart, set: [{name: count, value: {{ .Values.pods | int }}}, {name: size, value: {{ .Values.size | int }}}, {name: text, value: {{ .Values.word | quote }}}]}
- {name: old, namespace: shop, chart: ./chart, values: [{text: {{ requiredEnv "OLD" | quote }}}]}
`,
				"env.yaml": "pods: ref+vault://a/pods\nsize: ENC[AES256_GCM,data:one,type:int]\npass: ENC[AES256_GCM,data:two,type:str]\nword: ref+awsssm://a/word\n",
			},
			script: `for name in A_USER A_WORD A_SPACE A_CLUSTER PODS OLD; do eval "[ -n \"\$$name\" ]" || { echo "in ./helmfile.yaml.gotmpl: error calling requiredEnv: required env var ` + "\\`$name\\`" + ` is not set" >&2; exit 1; }; done
case "$*" in
*" list "*) echo '[{"name":"old","namespace":"shop","enabled":true,"installed":true,"chart":"./chart"}]' ;;
*" write-values "*) ;;
*" build") printf 'repositories: [{username: %s, password: %s}]\nreleases: [{namespace: %s, kubeContext: %s, values: [{pods: 0}]}, {name: old, values: [{text: %s}]}]\nrenderedvalues: {pods: ref+vault://a/pods, size: "ENC[AES256_GCM,data:one,type:int]", pass: "ENC[AES256_GCM,data:two,type:str]", word: ref+awsssm://a/word}\n' "$A_USER" "$A_WORD" "$A_SPACE" "$A_CLUSTER" "$OLD" ;;
*) helm repo add closed http://CLOSED_HOST/charts; helm template web ./chart --namespace "$A_SPACE" --kube-context "$A_CLUSTER" --set count=0 --set "text=ENC[AES256_GCM\\,data:two\\,type:str]" && helm template db ./chart --namespace shop --set count=0,size=0 --set text=ref+awsssm://a/word ;;
esac`,
			skip: []string{"old"},
			want: []string{"not-read-3/web", "not-read-3/web", "shop/db", "shop/db", "shop/old"},
			notes: []string{
				"A_USER is not set, and the helmfile requires it: it is read as not-read", "A_WORD is not set, and the helmfile requires it: it is read as not-read-2",
				"A_SPACE is not set, and the helmfile requires it: it is read as not-read-3", "A_CLUSTER is not set, and the helmfile requires it: it is read as not-read-4",
				"PODS is not set, and the helmfile requires it: it is read as not-read-5", "OLD is not set, and the helmfile requires it: it is read as not-read-6",
				"chart repository closed could not be read: a release with a chart of it fails, unless --skip leaves it out",
				"release not-read-3/web takes an encrypted value: it is rendered without it",
				"release shop/db takes a value from awsssm, which is not read: it is rendered without it", "release shop/old is left out: --skip names it",
				"no release shows the value of an encrypted file, which is not read: a number of pods can rest on it",
				"no release shows the value of secret store vault, which is not read: a number of pods can rest on it",
				"no release shows the value of PODS, which is not read: a number of pods can rest on it",
			},
			// A release that moves names an encrypted file already.
			sources: []focusfile.ValueSource{{Type: focusfile.SourceSecretStore, Name: "vault"}, {Type: focusfile.SourceVariable, Name: "PODS"}},
		},
		"no release at all": {
			files:  map[string]string{"helmfile.yaml": "releases: []\n"},
			script: none,
			skip:   []string{"web"},
			fails:  "no releases found",
		},
		"a helmfile that is taken in with a selector": {
			files: map[string]string{
				"helmfile.yaml":     "helmfiles: [{path: sub/helmfile.yaml, selectors: [name=web]}]\nreleases: [{name: db, namespace: shop, chart: ./chart}]\n",
				"sub/helmfile.yaml": "releases: [{name: web, namespace: shop, chart: ../chart}]\n",
			},
			script: `case "$*" in *" list "*) echo '` + web + `' ;; *" write-values "*) ;; *) helm template web ./chart --namespace shop && helm template db ./chart --namespace shop ;; esac`,
			skip:   []string{"web"},
			want:   []string{"shop/db", "shop/web"},
			notes:  []string{"release shop/web is left out: --skip names it"},
		},
		"a value from an encrypted file": {
			files: map[string]string{
				"helmfile.yaml": "releases: [{name: web, namespace: shop, chart: ./chart, set: [{name: text, file: text.txt}]}]\n",
				"text.txt":      "ENC[AES256_GCM,data:one,type:str]\n",
			},
			script: "helm template web ./chart --namespace shop --set-file text=text.txt",
			want:   []string{"shop/web", "shop/web"},
			notes:  []string{"release shop/web takes an encrypted value: it is rendered without it"},
		},
		"an error of two lines": {
			files:  map[string]string{"helmfile.yaml": "releases: [{name: broken, chart: ./chart}]\n"},
			script: "helm template broken ./chart",
			fails:  "one\n  | ::warning::two",
		},
	} {
		for tool, path := range counting(t, c.script) {
			t.Run(name+" with "+tool, func(t *testing.T) {
				t.Setenv("PATH", path)
				root, err := filepath.EvalSymlinks(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				at, err := exec.LookPath("helm")
				if err != nil {
					t.Fatal(err)
				}
				write(t, filepath.Join(root, "chart", "Chart.yaml"), "apiVersion: v2\nname: chart\nversion: 1.0.0\n")
				write(t, filepath.Join(root, "chart", "values.yaml"), "text: none\n")
				write(t, filepath.Join(root, "chart", "templates", "web.yaml"), countingChart)
				for file, text := range c.files {
					write(t, filepath.Join(root, file), strings.ReplaceAll(text, "HELM_AT", at))
				}
				text, notes, err := printed(t, root, "", c.skip...)
				if c.fails != "" {
					if err == nil || !strings.Contains(err.Error(), c.fails) || text != "" {
						t.Errorf("it prints %q, and fails with %v, want %q", text, err, c.fails)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if d := compared(t, "", text); !slices.Equal(d.SourcesNotRead, c.sources) {
					t.Errorf("a deployment names the sources %+v, want %+v, of\n%s", d.SourcesNotRead, c.sources, text)
				}
				var names []string
				for _, document := range strings.Split(text, "---\n") {
					if name, namespace := nameIn.FindStringSubmatch(document), namespaceIn.FindStringSubmatch(document); name != nil && namespace != nil {
						names = append(names, namespace[1]+"/"+name[1])
					}
				}
				if slices.Sort(names); !slices.Equal(names, c.want) || !slices.Equal(notes, c.notes) || strings.Contains(text, "ENC[") || strings.Contains(text, "ref+") {
					t.Errorf("it names %q and notes %q, want %q and %q, in\n%s", names, notes, c.want, c.notes, text)
				}
			})
		}
	}
}

var (
	nameIn      = regexp.MustCompile(`\bname: ["']?([^"',}\s]+)`)
	namespaceIn = regexp.MustCompile(`\bnamespace: ["']?([^"',}\s]+)`)
)

// counting are the directories that hold helmfile and helm: a stand-in that does
// the script, and the real ones where both are on PATH.
func counting(t *testing.T, script string) map[string]string {
	t.Helper()
	bin := t.TempDir()
	at := filepath.Join(bin, "at", "helm")
	for _, helm := range []string{filepath.Join(bin, "helm"), filepath.Join(bin, "helm3"), at} {
		write(t, helm, countingHelm)
	}
	write(t, filepath.Join(bin, "helmfile"), "#!/bin/sh\n"+strings.ReplaceAll(script, "HELM_AT", at)+"\n")
	all := map[string]string{"stand-ins": bin + ":" + os.Getenv("PATH")}
	helm, err := exec.LookPath("helm")
	if _, missing := exec.LookPath("helmfile"); err != nil || missing != nil {
		return all
	}
	named := t.TempDir()
	if err := os.Symlink(helm, filepath.Join(named, "helm3")); err != nil {
		t.Fatal(err)
	}
	all["helmfile"] = os.Getenv("PATH") + ":" + named
	return all
}
