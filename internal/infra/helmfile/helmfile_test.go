package helmfile

import (
	"bytes"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/manifests"
)

// TestMain stands in for helm where a test's helmfile calls it.
func TestMain(m *testing.M) {
	if code, child := Child(); child {
		os.Exit(code)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	closedHost = listener.Addr().String()
	go hangUp(listener)
	os.Exit(m.Run())
}

// closedHost answers no request: it hangs up. A port with no listener would do on
// most machines, and on some a call to one waits instead. write puts it where a
// file says CLOSED_HOST.
var closedHost string

func hangUp(listener net.Listener) {
	for {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer connection.Close()
			_, _ = connection.Read(make([]byte, 4096))
		}()
	}
}

// theShop is a helmfile with a chart of the repository in two namespaces and one
// of a repository that takes a sign-in. The password is encrypted, and a second
// one is in a vault.
var theShop = map[string]string{
	"helmfile.yaml.gotmpl": `environments:
  live: {values: [live.yaml], secrets: [secrets.yaml]}
---
repositories:
  - {name: closed, url: "http://CLOSED_HOST/charts", username: a, password: b}
releases:
  - name: shop
    namespace: web
    chart: ./shop
    values: [{replicas: {{ .Values.replicas }}, password: "{{ .Values.password }}@{{ requiredEnv "SHOP_REGION" }}"}]
  - name: shop
    namespace: more
    chart: ./shop
    values: [{password: none}]
    set: [{name: password, value: "ref+vault://kv/shop#/password"}]
  - name: gone
    installed: false
    chart: ./shop
  - {name: billing, namespace: web, chart: closed/billing, version: 1.2.0, values: [{replicas: 3}]}
`,
	"live.yaml":       "replicas: 4\n",
	"secrets.yaml":    "password: ENC[AES256_GCM,data:one,iv:a,tag:b,type:str]\nsops: {mac: \"ENC[AES256_GCM,data:mac,iv:a,tag:b,type:str]\"}\n",
	"shop/Chart.yaml": "apiVersion: v2\nname: shop\nversion: 1.0.0\n", "shop/values.yaml": "replicas: 1\n",
	"shop/templates/all.yaml": `apiVersion: apps/v1
kind: Deployment
metadata: {name: "{{ .Release.Name }}", annotations: {password: "{{ .Values.password }}"}}
spec: {replicas: {{ .Values.replicas }}}
---
apiVersion: v1
kind: Secret
metadata: {name: "{{ .Release.Name }}"}
stringData: {password: "{{ .Values.password }}"}
`,
}

// standIns are a helmfile and a helm that do with theShop what the real ones do.
var standIns = map[string]string{
	"helmfile": `[ "$HELMFILE_DISABLE_VALS" = true ] || exit 9
case "$*" in *"--environment live"*) ;; *) echo 'err: no releases found that matches specified selector() and environment(qa), in any helmfile' >&2; exit 3 ;; esac
[ -n "$SHOP_REGION" ] || { echo 'in ./helmfile.yaml.gotmpl: error calling requiredEnv: required env var ` + "`SHOP_REGION`" + ` is not set' >&2; exit 1; }
version=$(sed -n 's/.*version: \([0-9.]*\), values.*/\1/p' helmfile.yaml.gotmpl)
case "$*" in
*" list "*) echo '[{"name":"billing","namespace":"web","enabled":true,"installed":true,"chart":"closed/billing","version":"'$version'"}]'; exit ;;
*" write-values "*) exit ;;
*" build") printf 'renderedvalues: {replicas: 4, password: "ENC[AES256_GCM,data:one,iv:a,tag:b,type:str]"}\nreleases: [{name: shop, values: [{password: "%s"}]}]\n' "$SHOP_REGION"; exit ;;
esac
helm repo add closed http://CLOSED_HOST/charts >&2 || exit 1
values=$(mktemp -d)
password=$(helm secrets decrypt "$PWD/secrets.yaml" | sed -n 's/^password: //p')
echo "replicas: $(sed 's/replicas: //' live.yaml)" >"$values/web"
echo "password: '$password@$SHOP_REGION'" >>"$values/web"
echo "password: none" >"$values/more"
helm template shop ./shop --namespace web --values "$values/web" || exit 1
helm template shop ./shop --namespace more --values "$values/more" --set 'password=ref+vault://kv/shop#/password' || exit 1
case "$*" in *"name!=billing"*) ;; *) helm template billing closed/billing --version 1.2.0 --namespace web || exit 1 ;; esac
`,
	"helm": `case "$1 $2" in "repo add") echo "Error: looks like that is no chart repository" >&2; exit 1 ;; "template billing") echo "Error: repo closed not found" >&2; exit 1 ;; esac
values=$(sed -n '/^password/{s/password: //;s/'"'"'//g;p;}' "$7") replicas=$(sed -n 's/^replicas: //p' "$7")
[ -z "$9" ] || values=${9#password=}
printf 'apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: "%s", annotations: {password: "%s"}}\nspec: {replicas: %s}\n---\napiVersion: v1\nkind: Secret\nmetadata: {name: "%s"}\nstringData: {password: "%s"}\n' "$2" "$values" "${replicas:-1}" "$2" "$values"
`,
}

// tools are what a test runs the repository with: the stand-ins, and helmfile and
// helm themselves where both are on PATH.
func tools(t *testing.T) map[string]string {
	t.Helper()
	bin := t.TempDir()
	for name, script := range standIns {
		write(t, filepath.Join(bin, name), "#!/bin/sh\n"+script)
	}
	all := map[string]string{"stand-ins": bin + ":" + os.Getenv("PATH")}
	if _, err := exec.LookPath("helmfile"); err == nil {
		if _, err := exec.LookPath("helm"); err == nil {
			all["helmfile"] = os.Getenv("PATH")
		}
	}
	return all
}

func write(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	text = strings.ReplaceAll(text, "CLOSED_HOST", closedHost)
	if err := os.WriteFile(file, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

// theRepository writes theShop, with some of its files changed.
func theRepository(t *testing.T, changed map[string]string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range theShop {
		if other, is := changed[name]; is {
			text = other
		}
		write(t, filepath.Join(root, name), text)
	}
	return root
}

// printed runs Print on the repository.
func printed(t *testing.T, root, environment string, skip ...string) (string, []string, error) {
	t.Helper()
	// helmfile reads the version of helm-secrets, and this program answers for it.
	plugins := t.TempDir()
	write(t, filepath.Join(plugins, "secrets", "plugin.yaml"), "name: secrets\nversion: 4.7.10\n")
	for name, value := range map[string]string{"HELM_PLUGINS": plugins, "HELM_CONFIG_HOME": t.TempDir(), "HELM_CACHE_HOME": t.TempDir(), "XDG_CACHE_HOME": t.TempDir()} {
		t.Setenv(name, value)
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	var notes []string
	err = Print(context.Background(), Options{Root: root, Directory: root, Environment: environment, Skip: skip, Program: program, Note: func(line string) { notes = append(notes, line) }}, &out)
	return out.String(), notes, err
}

var (
	space    = regexp.MustCompile(`\s+`)
	digest   = regexp.MustCompile(`notRead: [0-9a-f]{64}`)
	source   = regexp.MustCompile(`(?m)^# Source: .*\n`)
	replicas = regexp.MustCompile(`spec: \{replicas: ([0-9]+)\}`)
	// The marker of a release holds this alone among its annotations.
	notRead = regexp.MustCompile(`(?:, |\n *annotations: \{)costroid\.com/values-not-read: (?:'[^']*'|"(?:[^"\\]|\\.)*"\})`)
)

// plain leaves out how the text is laid out, and where the values come from that
// were not read.
func plain(text string) string {
	return strings.TrimSpace(space.ReplaceAllString(notRead.ReplaceAllString(source.ReplaceAllString(text, ""), ""), " "))
}

const (
	webShop     = `--- apiVersion: apps/v1 kind: Deployment metadata: {name: "shop", annotations: {password: "not-read@not-read"}, namespace: web} spec: {replicas: 4}`
	moreShop    = `--- apiVersion: apps/v1 kind: Deployment metadata: {name: "shop", annotations: {password: "not-read"}, namespace: more} spec: {replicas: 1}`
	markerStart = `--- apiVersion: helmfile.costroid.com/v1 kind: HelmfileRelease metadata: name: `
)

// TestTheReleasesOfAnEnvironment prints each release in its namespace, without
// its Secret, and names what it did not read. No encrypted text is among it.
func TestTheReleasesOfAnEnvironment(t *testing.T) {
	want := []string{
		webShop, moreShop, markerStart + `"shop" namespace: "more" spec: notRead`, markerStart + `"shop" namespace: "web" spec: notRead`, markerStart + `"billing" namespace: "web" spec: notRead`,
	}
	says := []string{
		"SHOP_REGION is not set, and the helmfile requires it: it is read as not-read",
		"secrets.yaml is encrypted: no value in it is read",
		"chart repository closed could not be read: a release with a chart of it fails, unless --skip leaves it out",
		"release more/shop takes a value from vault, which is not read: it is rendered without it",
		"release web/shop takes an encrypted value: it is rendered without it",
		"release web/billing is left out: --skip names it",
	}
	for name, path := range tools(t) {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PATH", path)
			text, notes, err := printed(t, theRepository(t, nil), "live", "billing")
			if err != nil {
				t.Fatal(err)
			}
			got := digest.ReplaceAllString(plain(text), "notRead")
			for _, part := range want {
				before, after, found := strings.Cut(got, part)
				if !found {
					t.Errorf("no %s in\n%s", part, text)
				}
				got = before + after
			}
			if left := strings.TrimSpace(got); left != "" {
				t.Errorf("it prints more: %s", left)
			}
			if !slices.Equal(notes, says) {
				t.Errorf("notes:\n%s\nwant:\n%s", strings.Join(notes, "\n"), strings.Join(says, "\n"))
			}
		})
	}
}

// TestAChangeToAPartThatIsNotReadShows changes one part at a time. Only the
// object of its release moves.
func TestAChangeToAPartThatIsNotReadShows(t *testing.T) {
	for name, path := range tools(t) {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PATH", path)
			base, _, err := printed(t, theRepository(t, nil), "live", "billing")
			if err != nil {
				t.Fatal(err)
			}
			for what, c := range map[string]struct{ file, from, to, moves string }{
				"an encrypted value":                    {"secrets.yaml", "data:one", "data:two", `name: "shop" namespace: "web"`},
				"what SOPS adds":                        {"secrets.yaml", "data:mac", "data:new", ""},
				"the version of a release that is left": {"helmfile.yaml.gotmpl", "1.2.0", "1.3.0", `name: "billing" namespace: "web"`},
			} {
				after, _, err := printed(t, theRepository(t, map[string]string{c.file: strings.Replace(theShop[c.file], c.from, c.to, 1)}), "live", "billing")
				if err != nil {
					t.Fatal(err)
				}
				var moved []string
				for _, of := range strings.Split(after, "---\n") {
					if !strings.Contains(base, of) {
						moved = append(moved, plain(of))
					}
				}
				if c.moves == "" && len(moved) == 0 {
					continue
				}
				if len(moved) != 1 || !strings.Contains(moved[0], "kind: HelmfileRelease metadata: "+c.moves) || c.moves == "" {
					t.Errorf("%s moves %q", what, moved)
				}
			}
		})
	}
}

// TestWhatHelmfileCannotRender repeats what helm or helmfile says, and prints
// nothing.
func TestWhatHelmfileCannotRender(t *testing.T) {
	for name, path := range tools(t) {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PATH", path)
			for environment, want := range map[string]string{
				"live": "release web/billing could not be rendered: Error: repo closed not found",
				"qa":   "helmfile failed: err: no releases found that matches specified selector() and environment(qa), in any helmfile",
			} {
				if text, _, err := printed(t, theRepository(t, nil), environment); err == nil || err.Error() != want || text != "" {
					t.Errorf("%s: %q and %v, want %s", environment, text, err, want)
				}
			}
		})
	}
	t.Setenv("PATH", t.TempDir())
	if _, _, err := printed(t, theRepository(t, nil), "live"); err == nil || err.Error() != "helmfile is not installed here, and neither is docker to run its image" {
		t.Errorf("with neither: %v", err)
	}
}

// TestWhatHelmfileRepeats holds what an error and a note repeat of helmfile: the
// first line of what kustomize or helm says, no argument of theirs, nothing that a
// hook or an exec printed, and no line that a job's host would take for a command.
func TestWhatHelmfileRepeats(t *testing.T) {
	bin := t.TempDir()
	write(t, filepath.Join(bin, "helm"), "#!/bin/sh\nprintf 'Error: x\\n::warning::from helm\\n' >&2; exit 1\n")
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for want, script := range map[string]string{
		"helmfile failed: in ./helmfile.yaml: [exit status 1\n  | Error: no resource matches the patch": `printf 'in ./helmfile.yaml: [exit status 1\nCOMMAND:\n  kustomize build --token kept-out\nOUTPUT:\n  Error: no resource matches the patch\n  patch: kept-out]\n' >&2; exit 1`,
		"helmfile failed: in ./helmfile.yaml: hook[h]: command \"./h\" exited with non-zero status:":    `printf 'in ./helmfile.yaml: hook[h]: command "./h" exited with non-zero status:\n\nSTDERR:\n  err: kept-out\n\nCOMBINED OUTPUT:\n  COMMAND:\n    kustomize build\n  OUTPUT:\n  Error: kept-out\n  in ./kept-out\n' >&2; exit 1`,
		"release web/a?::warning::b could not be rendered: Error: x\n  | ::warning::from helm":          "helm template 'a\n::warning::b' shop --namespace web",
	} {
		write(t, filepath.Join(bin, "helmfile"), "#!/bin/sh\n"+script+"\n")
		if _, _, err := printed(t, theRepository(t, nil), ""); err == nil || err.Error() != want {
			t.Errorf("it says\n%v\nwant\n%s", err, want)
		}
	}
	write(t, filepath.Join(bin, "helm"), "#!/bin/sh\n")
	write(t, filepath.Join(bin, "helmfile"), "#!/bin/sh\nhelm template 'a\n::warning::b' shop --namespace web --set a=ref+vault://a#/b\n")
	_, notes, err := printed(t, theRepository(t, nil), "")
	if want := "release web/a?::warning::b takes a value from vault, which is not read: it is rendered without it"; err != nil || !slices.Equal(notes, []string{want}) {
		t.Errorf("it notes %q and %v, want %s", notes, err, want)
	}
}

// TestNoErrorHoldsWhatAHookPrinted has a hook and an exec that print a value and
// then fail. The error names the program alone.
func TestNoErrorHoldsWhatAHookPrinted(t *testing.T) {
	const line = `in ./helmfile.yaml.gotmpl: `
	for name, path := range tools(t) {
		for text, script := range map[string]string{
			"hooks: [{name: h, events: [prepare], command: ./says}]\nreleases: [{name: a, chart: ./shop}]\n":        line + `hook[h]: command "./says" exited with non-zero status:`,
			"releases: [{name: a, chart: ./shop, hooks: [{events: [prepare], showlogs: true, command: ./says}]}]\n": line + `[hook[./says]: command "./says" exited with non-zero status:`,
			"releases: [{name: a, chart: ./shop, values: [{b: '{{ exec \"./says\" (list \"a\") }}'}]}]\n":           line + `error calling exec: command "./says" exited with non-zero status:`,
		} {
			t.Run(name+"/"+text, func(t *testing.T) {
				t.Setenv("PATH", path)
				root := t.TempDir()
				write(t, filepath.Join(root, "shop", "Chart.yaml"), "apiVersion: v2\nname: shop\nversion: 1.0.0\n")
				write(t, filepath.Join(root, "helmfile.yaml.gotmpl"), text)
				write(t, filepath.Join(root, "says"), "#!/bin/sh\nfor each in err: OUTPUT: '  kustomize build' 'Error:' 'in ./'; do echo \"$each kept-out\"; echo \"$each kept-out\" >&2; done; exit 1\n")
				if name != "helmfile" {
					bin := t.TempDir()
					write(t, filepath.Join(bin, "helmfile"), "#!/bin/sh\necho '"+script+"' >&2; { echo; echo 'COMBINED OUTPUT:'; ./says 2>&1 | sed 's/^/  /'; } >&2; exit 1\n")
					t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
				}
				if _, _, err := printed(t, root, ""); err == nil || !strings.Contains(err.Error(), "./says") || strings.Contains(err.Error(), "kept-out") {
					t.Errorf("it says %v", err)
				}
			})
		}
	}
}

// TestAChartThatCannotBeFetched names the chart and what helm says, which
// helmfile's own message leaves out.
func TestAChartThatCannotBeFetched(t *testing.T) {
	const hungUp = "EOF"
	bin := t.TempDir()
	for name, script := range map[string]string{
		"helmfile": `case "$*" in *" list "*|*" write-values "*) exit ;; esac
if [ -e shop ]; then helm dependency build shop; else helm pull oci://CLOSED_HOST/charts/redis --version 1.0.0; fi && exit
echo 'in ./helmfile.yaml: [release "a": command "helm" exited with non-zero status:' >&2; exit 1
`,
		"helm": "echo 'Error: " + hungUp + "' >&2; exit 1\n",
	} {
		write(t, filepath.Join(bin, name), "#!/bin/sh\n"+script)
	}
	all := tools(t)
	all["stand-ins"] = bin + ":" + os.Getenv("PATH")
	for name, path := range all {
		for want, files := range map[string]map[string]string{
			"chart oci://" + closedHost + "/charts/redis could not be fetched: ": {
				"helmfile.yaml": "repositories: [{name: closed, url: \"CLOSED_HOST/charts\", oci: true}]\nreleases: [{name: a, chart: closed/redis, version: 1.0.0}]\n",
			},
			"a dependency of chart shop could not be fetched: ": {
				"helmfile.yaml":         "releases: [{name: a, chart: ./shop}]\n",
				"shop/Chart.yaml":       "apiVersion: v2\nname: shop\nversion: 1.0.0\ndependencies: [{name: redis, version: 1.0.0, repository: \"oci://CLOSED_HOST/charts\"}]\n",
				"shop/templates/a.yaml": "",
			},
		} {
			t.Run(name+"/"+want, func(t *testing.T) {
				t.Setenv("PATH", path)
				root := t.TempDir()
				for file, text := range files {
					write(t, filepath.Join(root, file), text)
				}
				if text, _, err := printed(t, root, ""); err == nil || !strings.HasPrefix(err.Error(), want) || !strings.Contains(err.Error(), hungUp) || text != "" {
					t.Errorf("%q and %v, want %s", text, err, want)
				}
			})
		}
	}
}

// TestTheImageStandsInForHelmfile gives the command a docker that runs the
// stand-ins with the variables that a container would have, and no others.
func TestTheImageStandsInForHelmfile(t *testing.T) {
	inside, outside := t.TempDir(), t.TempDir()
	for name, script := range standIns {
		write(t, filepath.Join(inside, name), "#!/bin/sh\n"+script)
	}
	write(t, filepath.Join(outside, "docker"), `#!/bin/sh
echo "$@" >>`+outside+`/calls
[ "$1 $2 $3" = "run --rm --user" ] || exit 9
shift 4
set -f
stated="PATH=" mounted=""
while :; do
  case $1 in
  --workdir) cd "$2" || exit 9; shift 2 ;;
  --volume) mounted="$mounted $2"; shift 2 ;;
  --env) case $2 in *=*) stated="$stated
$2" ;; *) eval "stated=\"\$stated
$2=\$$2\"" ;; esac; shift 2 ;;
  *) break ;;
  esac
done
[ "$1" = '`+Image+`' ] || exit 9
shift
IFS='
'
exec env -i $stated "$@"
`)
	// The image's own PATH ends in the machine's, for sed and mktemp.
	script, err := os.ReadFile(filepath.Join(outside, "docker"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(outside, "docker"), strings.Replace(string(script), "exec env -i $stated", `stated=$(echo "$stated" | sed 's#:`+imagePath+`#:`+inside+`:`+os.Getenv("PATH")+`#')`+"\nexec env -i $stated", 1))
	t.Setenv("PATH", outside+":"+withoutHelmfile(t))
	t.Setenv("SHOP_REGION", "eu central")
	t.Setenv("ANOTHER_SECRET", "kept")
	root := theRepository(t, nil)
	text, notes, err := printed(t, root, "live", "billing")
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(webShop, "@not-read", "@eu central", 1); !strings.Contains(plain(text), want) {
		t.Errorf("no %s in\n%s", want, text)
	}
	if len(notes) != 5 {
		t.Errorf("notes: %q", notes)
	}
	calls, err := os.ReadFile(filepath.Join(outside, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(calls), "--volume "+root+":"+root+" ") || strings.Contains(string(calls), "ANOTHER_SECRET") || strings.Contains(string(calls), "eu central") {
		t.Errorf("docker is called with\n%s", calls)
	}
}

// withoutHelmfile is PATH without the directories that hold helmfile or helm.
func withoutHelmfile(t *testing.T) string {
	t.Helper()
	return strings.Join(slices.DeleteFunc(filepath.SplitList(os.Getenv("PATH")), func(directory string) bool {
		_, one := os.Stat(filepath.Join(directory, "helmfile"))
		_, two := os.Stat(filepath.Join(directory, "helm"))
		return one == nil || two == nil
	}), ":")
}

// TestAReleaseSaysWhereItsValuesComeFrom changes how many pods two releases run
// that rest on values nobody read, and one of whose values each is in the
// repository.
func TestAReleaseSaysWhereItsValuesComeFrom(t *testing.T) {
	for name, path := range tools(t) {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PATH", path)
			said := func(changed map[string]string) string {
				var sets []*manifests.Set
				for _, files := range []map[string]string{nil, changed} {
					text, _, err := printed(t, theRepository(t, files), "live", "billing")
					if err != nil {
						t.Fatal(err)
					}
					// The chart states no pod, which this comparison is of.
					text = replicas.ReplaceAllString(text, "spec: {replicas: $1, template: {spec: {containers: [{name: shop}]}}}")
					set, err := manifests.Read([]byte(text))
					if err != nil {
						t.Fatal(err)
					}
					sets = append(sets, set)
				}
				d := manifests.Compare("", sets[0], sets[1])
				return strings.Join(d.Lines(func(name string) string { return name }), "\n")
			}
			// The first change is of web/shop alone, and the second of more/shop.
			const more = "What they set, such as a number of pods, is not in this count."
			if lines := said(map[string]string{"live.yaml": "replicas: 6\n"}); !strings.Contains(lines, "HelmfileRelease web/shop was rendered without the values of an encrypted file and the variable SHOP_REGION, which this check did not read. "+more) || strings.Contains(lines, "more/shop") {
				t.Errorf("the comment says %q", lines)
			}
			if lines := said(map[string]string{"shop/values.yaml": "replicas: 2\n"}); !strings.Contains(lines, "HelmfileRelease more/shop was rendered without the values of the secret store vault, which this check did not read. "+more) && name == "helmfile" {
				t.Errorf("the comment says %q", lines)
			}
			if lines := said(nil); lines != "" {
				t.Errorf("a change to nothing says %q", lines)
			}
		})
	}
}

// TestAPlaceholderNamesItsVariable tells the variables apart that a job does not
// hold.
func TestAPlaceholderNamesItsVariable(t *testing.T) {
	variables := map[string]string{placeholder(0): "SHOP_REGION", placeholder(1): "SHOP_SIZE", "size=" + placeholder(0): "SHOP_NOTE"}
	for text, want := range map[string][]string{
		"a: 1": nil, "a: not-read": {"SHOP_REGION"}, "a: not-read-2\nb: x-not-read.example": {"SHOP_SIZE", "SHOP_REGION"}, "a: not-read-7": {"SHOP_REGION"},
	} {
		var got []string
		for _, source := range sourcesIn(text, variables) {
			got = append(got, source.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q holds %q, want %q", text, got, want)
		}
	}
}
