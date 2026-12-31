package deploy

import (
	"bufio"
	"bytes"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/recipelint"
)

const (
	actionInstall = "../action/install.sh"
	// mirrorPath is where the scratch mirror keeps its releases.
	mirrorPath = "/costroid"
	// stubRoot stands for Sigstore's trusted root on the scratch mirror.
	stubRoot = `{"mediaType": "a trusted root for tests alone"}`
	// issuer is the OIDC issuer of Costroid's release signatures.
	issuer = "https://token.actions.githubusercontent.com"
)

var (
	trustedRootPin = regexp.MustCompile(`(?m)^trusted_root_sha256=([0-9a-f]{64})$`)
	actionCosign   = regexp.MustCompile(`(?m)^  \[(amd64|arm64)\]=([0-9a-f]{64})$`)
)

// stubCosign stands in for cosign verify-blob. It reads what cosign reads: the
// trusted root, the bundle and the blob. The scratch bundle states the SHA-256
// of the blob it signs, then the identity, the issuer and the commit, so the
// stub accepts a blob only when the bundle signs those bytes for that identity
// and commit, and only against the scratch trusted root.
const stubCosign = `#!/usr/bin/env bash
printf '%s\n' "$@" > "$STUB_ROOT/cosign-argv"
[ "$1" = verify-blob ] || exit 2
shift
root= bundle= identity= issuer= commit=
while [ $# -gt 1 ]; do
  case $1 in
    --bundle) bundle=$2; shift ;;
    --trusted-root) root=$2; shift ;;
    --certificate-identity) identity=$2; shift ;;
    --certificate-oidc-issuer) issuer=$2; shift ;;
    --certificate-github-workflow-sha) commit=$2; shift ;;
  esac
  shift
done
if [ -z "$root" ] || [ "$(cat "$root")" != "$STUB_TRUSTED_ROOT" ]; then
  echo "Error: no trusted root to verify against" >&2
  exit 1
fi
if [ "$(cat "$bundle")" != "$(sha256sum "$1" | cut -d ' ' -f 1) $identity $issuer $commit" ]; then
  echo "Error: failed to verify signature" >&2
  exit 1
fi
echo "Verified OK" >&2
`

// mirror is a scratch mirror of one release: an https server on loopback that
// serves the release's folder and logs each path asked for, and a proxy that
// every other host goes through, which logs the host and hangs up. Both hold
// their ports until the test ends.
type mirror struct {
	t       *testing.T
	root    string
	folder  string
	version string
	url     string
	proxy   string
	// cosignPin and rootPin are the SHA-256 of the cosign and the trusted root
	// the folder was filled with, which the runs pin.
	cosignPin, rootPin string

	mu      sync.Mutex
	served  []string
	refused []string
}

// newMirror fills the folder of release version, signed at commit, with a
// binary for linux-amd64, its SHA256SUMS and the bundle that signs them, cosign
// for linux-amd64 and the trusted root.
func newMirror(t *testing.T, version, commit string) *mirror {
	t.Helper()
	m := &mirror{t: t, root: t.TempDir(), version: version}
	m.folder = filepath.Join(m.root, "mirror", "v"+version)
	for _, dir := range []string{m.folder, filepath.Join(m.root, "bin"), filepath.Join(m.root, "home")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	m.put("costroid-linux-amd64", "the released bytes", 0o755)
	m.put("SHA256SUMS", fmt.Sprintf("%s  costroid-linux-arm64\n%s  costroid-linux-amd64\n", sumOf([]byte("arm64")), sumOf([]byte("the released bytes"))), 0o644)
	m.sign(version, commit)
	m.put("cosign-linux-amd64", stubCosign, 0o755)
	m.put("trusted_root.json", stubRoot, 0o644)
	m.cosignPin, m.rootPin = m.sum("cosign-linux-amd64"), m.sum("trusted_root.json")

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		m.served = append(m.served, r.URL.Path)
		m.mu.Unlock()
		name, found := strings.CutPrefix(r.URL.Path, mirrorPath+"/v"+version+"/")
		if !found || strings.Contains(name, "/") {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(m.folder, name))
	}))
	t.Cleanup(server.Close)
	m.url = server.URL + mirrorPath
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(m.path("ca.pem"), ca, 0o644); err != nil {
		t.Fatal(err)
	}
	m.startProxy()
	return m
}

func (m *mirror) path(name string) string { return filepath.Join(m.root, name) }

// put writes one file into the release's folder.
func (m *mirror) put(name, body string, mode os.FileMode) {
	m.t.Helper()
	if err := os.WriteFile(filepath.Join(m.folder, name), []byte(body), mode); err != nil {
		m.t.Fatal(err)
	}
}

// sign writes the bundle that signs the folder's SHA256SUMS as the release
// workflow does at the tag of version and at commit.
func (m *mirror) sign(version, commit string) {
	m.t.Helper()
	sums := read(m.t, filepath.Join(m.folder, "SHA256SUMS"))
	m.put("SHA256SUMS.sigstore.json", sumOf(sums)+" "+releaseIdentity+version+" "+issuer+" "+commit, 0o644)
}

// remove takes one file out of the release's folder.
func (m *mirror) remove(name string) {
	m.t.Helper()
	if err := os.Remove(filepath.Join(m.folder, name)); err != nil {
		m.t.Fatal(err)
	}
}

// sum is the SHA-256 of one file in the release's folder.
func (m *mirror) sum(name string) string {
	m.t.Helper()
	return sumOf(read(m.t, filepath.Join(m.folder, name)))
}

// startProxy listens on loopback. It reads each request's first line, logs
// the host it names, and hangs up.
func (m *mirror) startProxy() {
	m.t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		m.t.Fatal(err)
	}
	m.t.Cleanup(func() { listener.Close() })
	m.proxy = "http://" + listener.Addr().String()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(conn).ReadString('\n')
			fields := strings.Fields(line)
			host := line
			if len(fields) > 1 {
				host = fields[1]
			}
			m.mu.Lock()
			m.refused = append(m.refused, host)
			m.mu.Unlock()
			conn.Close()
		}
	}()
}

// fetched lists the files of the release's folder asked for, in order.
func (m *mirror) fetched() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var names []string
	for _, path := range m.served {
		names = append(names, strings.TrimPrefix(path, mirrorPath+"/v"+m.version+"/"))
	}
	return names
}

// elsewhere lists every host anything tried to reach besides the mirror.
func (m *mirror) elsewhere() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.refused)
}

// tools puts on PATH the system programs a run needs, by name, and nothing
// else, so no cosign, git or package manager of this machine is found.
func (m *mirror) tools(names ...string) string {
	m.t.Helper()
	bin := filepath.Join(m.root, "bin")
	for _, name := range names {
		found, err := exec.LookPath(name)
		if err != nil {
			m.t.Fatalf("%s is not on PATH: %v", name, err)
		}
		if err := os.Symlink(found, filepath.Join(bin, name)); err != nil && !os.IsExist(err) {
			m.t.Fatal(err)
		}
	}
	return bin
}

// stub writes a program into the directory on PATH, in the place of a link that
// tools made there: written through the link, it would replace the machine's own.
func (m *mirror) stub(name, body string) {
	m.t.Helper()
	if err := os.Remove(filepath.Join(m.root, "bin", name)); err != nil && !os.IsNotExist(err) {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.root, "bin", name), []byte("#!/usr/bin/env bash\n"+body+"\n"), 0o755); err != nil {
		m.t.Fatal(err)
	}
}

// env is the environment of a run: every host but the mirror goes through the
// proxy, curl trusts the mirror's certificate alone, and HOME is empty.
func (m *mirror) env(more ...string) []string {
	return append([]string{
		"PATH=" + filepath.Join(m.root, "bin"),
		"HOME=" + m.path("home"),
		"TMPDIR=" + m.root,
		"STUB_ROOT=" + m.root,
		"STUB_TRUSTED_ROOT=" + stubRoot,
		"CURL_CA_BUNDLE=" + m.path("ca.pem"),
		"https_proxy=" + m.proxy, "HTTPS_PROXY=" + m.proxy,
		"http_proxy=" + m.proxy, "ALL_PROXY=" + m.proxy,
		"no_proxy=127.0.0.1", "NO_PROXY=127.0.0.1",
	}, more...)
}

// run runs a command in the scratch directory and returns its exit code and
// what it printed.
func (m *mirror) run(env []string, name string, args ...string) (int, string) {
	m.t.Helper()
	command := exec.Command(name, args...)
	command.Dir = m.root
	command.Env = env
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	err := command.Run()
	if err != nil && command.ProcessState == nil {
		m.t.Fatal(err)
	}
	return command.ProcessState.ExitCode(), output.String()
}

// cosignArgs is what the stub cosign last ran with, one a line.
func (m *mirror) cosignArgs() string {
	data, _ := os.ReadFile(m.path("cosign-argv"))
	return string(data)
}

// release is the mirror's folder for the release, as a run names it.
func (m *mirror) release() string { return m.url + "/v" + m.version }

// installScript is the release's copy of costroid-install.sh, pinned to the
// mirror's cosign and trusted root, run with uname naming linux on amd64.
func (m *mirror) installScript(t *testing.T) string {
	t.Helper()
	script := withPin(t, stampedInstallScript(t), "linux-amd64", m.cosignPin)
	if !trustedRootPin.Match(script) {
		t.Fatal("the script holds no trusted root pin")
	}
	script = trustedRootPin.ReplaceAll(script, []byte("trusted_root_sha256="+m.rootPin))
	path := m.path("costroid-install.sh")
	write(t, path, script)
	m.tools("sh", "bash", "env", "curl", "mktemp", "rm", "awk", "cut", "cat", "sha256sum", "mkdir", "cp", "chmod", "mv")
	m.stub("uname", `case $1 in -s) echo Linux ;; -m) echo x86_64 ;; esac`)
	return path
}

// installed is what the run put at path, or nothing.
func installedAt(path string) (string, bool) {
	data, err := os.ReadFile(path)
	return string(data), err == nil
}

var mirroredFiles = []string{"cosign-linux-amd64", "SHA256SUMS", "SHA256SUMS.sigstore.json", "trusted_root.json", "costroid-linux-amd64"}

// TestTheInstallScriptFetchesEveryFileFromTheMirrorAlone runs the release's
// install script with COSTROID_MIRROR naming a scratch mirror on loopback,
// while every other host goes through a proxy that refuses it. The script
// fetches each file from the mirror's folder for the release and nothing from
// anywhere else, checks the signature with the trusted root from the mirror,
// installs, and prints the line a default install prints, but for the source.
// The same script without the mirror reaches for github.com, which the proxy
// refuses, so the proxy stands between the script and every other host.
func TestTheInstallScriptFetchesEveryFileFromTheMirrorAlone(t *testing.T) {
	for _, onPath := range []string{"", "v3.0.6"} {
		t.Run("cosign on PATH "+onPath, func(t *testing.T) {
			m := newMirror(t, installVersion, installCommit)
			script := m.installScript(t)
			want := mirroredFiles
			if onPath != "" {
				m.stub("cosign", `if [ "$1" = version ]; then echo 'GitVersion:    `+onPath+`'; exit 0; fi
exec "$STUB_ROOT/mirror/v`+installVersion+`/cosign-linux-amd64" "$@"`)
				want = want[1:]
			}
			directory := m.path("target")
			code, output := m.run(m.env("COSTROID_MIRROR="+m.url+"/"), "sh", script, directory)
			if code != 0 {
				t.Fatalf("exit %d:\n%s", code, output)
			}
			if got, _ := installedAt(filepath.Join(directory, "costroid")); got != "the released bytes" {
				t.Fatalf("installed %q", got)
			}
			if got := m.fetched(); !slices.Equal(got, want) {
				t.Errorf("fetched from the mirror\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			if hosts := m.elsewhere(); len(hosts) > 0 {
				t.Errorf("the install reached for %v besides the mirror", hosts)
			}
			args := m.cosignArgs()
			for _, flag := range []string{
				"--trusted-root\n" + m.root + "/",
				"--certificate-identity\n" + releaseIdentity + installVersion + "\n",
				"--certificate-github-workflow-sha\n" + installCommit + "\n",
			} {
				if !strings.Contains(args, flag) {
					t.Errorf("cosign ran without %q:\n%s", flag, args)
				}
			}
			installed := "costroid: installed v" + installVersion + " from " + m.release() + "/ at " + directory + "/costroid, checked by its signature\n"
			if !strings.Contains(output, installed) {
				t.Fatalf("no line %q in\n%s", installed, output)
			}
			if def := strings.Replace(installed, " from "+m.release()+"/", "", 1); def != "costroid: installed v"+installVersion+" at "+directory+"/costroid, checked by its signature\n" {
				t.Errorf("the line differs from a default install's by more than its source: %q", def)
			}
			if onPath == "" {
				fetching := "costroid: cosign 3 or later is not on PATH, so this script downloads cosign v3.0.6 from " + m.release() + "/ to its temporary directory, checks it against the SHA-256 it holds and removes it afterwards\n"
				if !strings.HasPrefix(output, fetching) {
					t.Errorf("the script opened with\n%s\nwant\n%s", output, fetching)
				}
			}
		})
	}

	t.Run("without the mirror", func(t *testing.T) {
		m := newMirror(t, installVersion, installCommit)
		script := m.installScript(t)
		code, output := m.run(m.env(), "sh", script, m.path("target"))
		if code != 1 || len(m.fetched()) != 0 {
			t.Fatalf("exit %d, fetched %v:\n%s", code, m.fetched(), output)
		}
		if hosts := m.elsewhere(); !slices.Equal(hosts, []string{"github.com:443"}) {
			t.Errorf("the default install reached for %v, want github.com alone, refused", hosts)
		}
	})
}

// TestAMirrorInstallStillChecksTheSignature serves a mirror whose binary, or
// whose SHA256SUMS and binary together, were changed after the release was
// signed. The script refuses each with the line a default install prints for
// that refusal, and installs nothing. A trusted root or a cosign other than
// the ones the script pins is refused before cosign runs.
func TestAMirrorInstallStillChecksTheSignature(t *testing.T) {
	refusedByDefault := func(t *testing.T, env []string, swap func(r *release)) string {
		t.Helper()
		r := newRelease(t)
		r.serveBinary("linux-amd64")
		if swap != nil {
			swap(r)
		}
		got := installRun{r: r, script: stampedInstallScript(t), machine: "x86_64", cosign: "v3.0.6"}.start(t, env, filepath.Join(r.root, "target"))
		lines := strings.Split(strings.TrimSpace(got.output), "\n")
		return lines[len(lines)-1]
	}
	cases := []struct {
		name    string
		change  func(m *mirror)
		def     func(t *testing.T) string
		refusal string
		cosign  bool
	}{
		{
			name:   "a binary off its line",
			change: func(m *mirror) { m.put("costroid-linux-amd64", "another binary", 0o755) },
			def: func(t *testing.T) string {
				return refusedByDefault(t, nil, func(r *release) { r.file("costroid-linux-amd64", "another binary") })
			},
			cosign: true,
		},
		{
			name: "SHA256SUMS changed to match another binary",
			change: func(m *mirror) {
				m.put("costroid-linux-amd64", "another binary", 0o755)
				m.put("SHA256SUMS", sumOf([]byte("another binary"))+"  costroid-linux-amd64\n", 0o644)
			},
			def:    func(t *testing.T) string { return refusedByDefault(t, []string{"STUB_COSIGN_EXIT=1"}, nil) },
			cosign: true,
		},
		{
			name:    "another trusted root",
			change:  func(m *mirror) { m.put("trusted_root.json", `{"mediaType": "a root the mirror chose"}`, 0o644) },
			refusal: "costroid: trusted_root.json from %s/ is not the Sigstore trusted root whose SHA-256 this script holds, so nothing was installed",
		},
		{
			name:    "another cosign",
			change:  func(m *mirror) { m.put("cosign-linux-amd64", "#!/bin/sh\nexit 0\n", 0o755) },
			refusal: "costroid: cosign v3.0.6 does not match its pinned SHA-256, so nothing was installed",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := newMirror(t, installVersion, installCommit)
			script := m.installScript(t)
			c.change(m)
			want := c.refusal
			if c.def != nil {
				want = c.def(t)
			} else if strings.Contains(want, "%s") {
				want = fmt.Sprintf(want, m.release())
			}
			directory := m.path("target")
			code, output := m.run(m.env("COSTROID_MIRROR="+m.url), "sh", script, directory)
			lines := strings.Split(strings.TrimSpace(output), "\n")
			if code != 1 || lines[len(lines)-1] != want {
				t.Fatalf("exit %d, want 1 and the last line\n%s\ngot\n%s", code, want, output)
			}
			if _, ok := installedAt(filepath.Join(directory, "costroid")); ok {
				t.Error("a refused release was installed")
			}
			if ran := m.cosignArgs() != ""; ran != c.cosign {
				t.Errorf("cosign ran: %v, want %v", ran, c.cosign)
			}
			if hosts := m.elsewhere(); len(hosts) > 0 {
				t.Errorf("the install reached for %v besides the mirror", hosts)
			}
		})
	}
}

// actionRun runs the action's install step, as action.yml runs it, against
// the mirror: its pins moved to the mirror's cosign and trusted root, no git
// and no cosign on PATH, so no tag list and no cosign of this machine is read.
func (m *mirror) actionRun(t *testing.T, env ...string) (int, string) {
	t.Helper()
	script := read(t, actionInstall)
	for _, pin := range [][]byte{actionCosign.Find(script), trustedRootPin.Find(script)} {
		if pin == nil {
			t.Fatal("the action's install step holds no pin for cosign or the trusted root")
		}
	}
	script = actionCosign.ReplaceAll(script, []byte("  [${1}]="+m.cosignPin))
	script = trustedRootPin.ReplaceAll(script, []byte("trusted_root_sha256="+m.rootPin))
	path := m.path("action-install.sh")
	write(t, path, script)
	m.tools("bash", "env", "curl", "mktemp", "rm", "awk", "cut", "cat", "sha256sum", "mkdir", "chmod", "install")
	m.stub("uname", "echo x86_64")
	return m.run(m.env(append([]string{
		"COSTROID_STAGE=install", "RUNNER_TEMP=" + m.root, "GITHUB_PATH=" + m.path("github-path"),
	}, env...)...), "bash", path)
}

// TestTheActionInstallsFromAMirror runs the action's install step with the
// input mirror set and version naming the release at the action's commit. It
// fetches every file from the mirror and none from github.com, checks the
// signature with the mirror's cosign and trusted root, and installs. action.yml
// skips sigstore/cosign-installer then, and passes the input to the step, as
// the Marketplace listing does. A version that is not the release at the
// action's commit is refused by the signature, and a mirror with no version is
// refused before anything is fetched. The action, the install script and the
// GitLab template pin one cosign and one trusted root.
func TestTheActionInstallsFromAMirror(t *testing.T) {
	m := newMirror(t, installVersion, installCommit)
	code, output := m.actionRun(t, "COSTROID_MIRROR="+m.url, "COSTROID_VERSION="+installVersion, "COSTROID_RELEASE_COMMIT="+installCommit)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, output)
	}
	if got, _ := installedAt(m.path("costroid-bin/costroid")); got != "the released bytes" {
		t.Fatalf("installed %q", got)
	}
	if got := m.fetched(); !slices.Equal(got, []string{"SHA256SUMS", "SHA256SUMS.sigstore.json", "cosign-linux-amd64", "trusted_root.json", "costroid-linux-amd64"}) {
		t.Errorf("fetched from the mirror %v", got)
	}
	if hosts := m.elsewhere(); len(hosts) > 0 {
		t.Errorf("the step reached for %v besides the mirror", hosts)
	}
	if line := "costroid: installing " + installVersion + " from " + m.release() + "/, the release at this action's commit, checked by its signature\n"; !strings.Contains(output, line) {
		t.Errorf("no line %q in\n%s", line, output)
	}
	if args := m.cosignArgs(); !strings.Contains(args, "--trusted-root\n") || !strings.Contains(args, "--certificate-github-workflow-sha\n"+installCommit+"\n") {
		t.Errorf("cosign ran with\n%s", args)
	}

	t.Run("a version that is not the release at the action's commit", func(t *testing.T) {
		m := newMirror(t, "1.0.0-alpha.98", "fedcba9876543210fedcba9876543210fedcba98")
		code, output := m.actionRun(t, "COSTROID_MIRROR="+m.url, "COSTROID_VERSION=1.0.0-alpha.98", "COSTROID_RELEASE_COMMIT="+installCommit)
		if code != 1 || !strings.HasSuffix(output, "costroid: the signature on SHA256SUMS of v1.0.0-alpha.98 does not verify, so nothing was installed\n") {
			t.Fatalf("exit %d:\n%s", code, output)
		}
		if _, ok := installedAt(m.path("costroid-bin/costroid")); ok {
			t.Error("a refused release was installed")
		}
	})
	t.Run("no version", func(t *testing.T) {
		m := newMirror(t, installVersion, installCommit)
		code, output := m.actionRun(t, "COSTROID_MIRROR="+m.url, "COSTROID_RELEASE_COMMIT="+installCommit)
		if code != 1 || !strings.HasSuffix(output, "costroid: set version to the release this action's commit belongs to: with a mirror, the step reads no tag from github.com\n") || len(m.fetched()) != 0 {
			t.Fatalf("exit %d, fetched %v:\n%s", code, m.fetched(), output)
		}
	})

	for _, file := range []string{actionFile, "../marketplace/action.yml"} {
		source := string(read(t, file))
		if !strings.Contains(source, "\n  mirror:\n") {
			t.Errorf("%s takes no input mirror", file)
		}
	}
	action := string(read(t, actionFile))
	for _, want := range []string{
		"if: inputs.version == '' && inputs.sha256 == '' && inputs.mirror == ''\n      uses: sigstore/cosign-installer@",
		"COSTROID_MIRROR: ${{ inputs.mirror }}",
	} {
		if !strings.Contains(action, want) {
			t.Errorf("action.yml lacks %q", want)
		}
	}
	if !strings.Contains(string(read(t, "../marketplace/action.yml")), "        mirror: ${{ inputs.mirror }}\n") {
		t.Error("the Marketplace listing does not pass mirror on")
	}

	_, scriptPins := scriptCosign(t)
	actionScriptText := read(t, actionInstall)
	for _, pin := range actionCosign.FindAllSubmatch(actionScriptText, -1) {
		if string(pin[2]) != scriptPins["linux-"+string(pin[1])] {
			t.Errorf("the action pins cosign for %s at %s, the install script at %s", pin[1], pin[2], scriptPins["linux-"+string(pin[1])])
		}
	}
	_, template := readGitLabTemplate(t)
	roots := map[string]string{
		"the install script":  string(trustedRootPin.FindSubmatch(read(t, installScript))[1]),
		"the action":          string(trustedRootPin.FindSubmatch(actionScriptText)[1]),
		"the GitLab template": template.Install.Variables["SIGSTORE_TRUSTED_ROOT_SHA256"],
	}
	for holder, pin := range roots {
		if pin != roots["the install script"] {
			t.Errorf("%s pins the trusted root at %q, the install script at %q", holder, pin, roots["the install script"])
		}
	}
}

// templateRun runs the GitLab template's install, its before_script, as the
// template's variables and GitLab set them, with the binary's destination in
// the scratch directory.
func (m *mirror) templateRun(t *testing.T, file gitLabTemplateFile, env ...string) (int, string) {
	t.Helper()
	script := strings.ReplaceAll(strings.Join(file.Install.BeforeScript, "\n"), "/usr/local/bin/costroid", m.path("costroid"))
	m.tools("bash", "env", "curl", "mktemp", "rm", "cut", "cat", "grep", "sha256sum", "chmod", "install")
	var variables []string
	for _, layer := range []map[string]string{file.Variables, file.Install.Variables} {
		for key, value := range layer {
			variables = append(variables, key+"="+value)
		}
	}
	variables = append(variables, "COSIGN_SHA256="+m.cosignPin, "SIGSTORE_TRUSTED_ROOT_SHA256="+m.rootPin)
	return m.run(m.env(append(variables, env...)...), "bash", "-eo", "pipefail", "-c", script)
}

// TestTheGitLabTemplateInstallsFromAMirror runs the template's install with
// COSTROID_MIRROR naming the scratch mirror. Every file comes from the mirror
// and none from github.com, cosign checks the signature with the mirror's
// trusted root at the template's tag and commit, and the binary is installed.
// lint-recipes holds the variable as it holds the rest: an address it would
// print with a password in it, or one over plain HTTP, is rejected, and so is
// an image named by a variable whose value is not pinned to a digest.
func TestTheGitLabTemplateInstallsFromAMirror(t *testing.T) {
	source, file := readGitLabTemplate(t)
	version := file.Variables["COSTROID_VERSION"]
	m := newMirror(t, version, file.Variables["COSTROID_COMMIT"])
	code, output := m.templateRun(t, file, "COSTROID_MIRROR="+m.url)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, output)
	}
	if got, _ := installedAt(m.path("costroid")); got != "the released bytes" {
		t.Fatalf("installed %q", got)
	}
	if got := m.fetched(); !slices.Equal(got, mirroredFiles) {
		t.Errorf("fetched from the mirror %v, want %v", got, mirroredFiles)
	}
	if hosts := m.elsewhere(); len(hosts) > 0 {
		t.Errorf("the job reached for %v besides the mirror", hosts)
	}
	if line := "costroid: installed " + version + " from " + m.release() + ", checked by its signature\n"; !strings.HasSuffix(output, line) {
		t.Errorf("the job ended\n%s\nwant\n%s", output, line)
	}
	args := m.cosignArgs()
	for _, flag := range []string{"--trusted-root\n", releaseIdentity + version + "\n", "--certificate-github-workflow-sha\n" + file.Variables["COSTROID_COMMIT"] + "\n"} {
		if !strings.Contains(args, flag) {
			t.Errorf("cosign ran without %q:\n%s", flag, args)
		}
	}

	for name, value := range map[string]string{
		"an https mirror":          "https://mirror.example.com/costroid",
		"a mirror over plain HTTP": "http://mirror.example.com/costroid",
		"a mirror with a password": "https://ci:secret@mirror.example.com/costroid",
	} {
		t.Run(name, func(t *testing.T) {
			set := strings.Replace(source, `  COSTROID_MIRROR: ""`, "  COSTROID_MIRROR: "+value, 1)
			if set == source {
				t.Fatal("the template sets no COSTROID_MIRROR")
			}
			var rules []string
			for _, finding := range recipelint.LintBytes("gitlab-ci.yml", []byte(set)).Findings {
				rules = append(rules, finding.Rule)
			}
			if rejected := slices.Contains(rules, recipelint.RuleMirror); rejected != (name != "an https mirror") {
				t.Errorf("lint-recipes found %v", rules)
			}
		})
	}
	image := regexp.MustCompile(`(?m)^  COSTROID_JOB_IMAGE: (\S+)$`)
	if !image.MatchString(source) || !strings.Contains(source, "\n  image: $COSTROID_JOB_IMAGE\n") {
		t.Fatal("the install's image is not the variable COSTROID_JOB_IMAGE")
	}
	unpinned := image.ReplaceAllString(source, "  COSTROID_JOB_IMAGE: node:24-bookworm")
	var rules []string
	for _, finding := range recipelint.LintBytes("gitlab-ci.yml", []byte(unpinned)).Findings {
		rules = append(rules, finding.Rule)
	}
	if !slices.Contains(rules, recipelint.RuleUnpinned) {
		t.Errorf("an image variable with no digest passed lint-recipes: %v", rules)
	}
}

// TestTheGitLabTemplateTrustsACompanysOwnAuthority installs from a mirror whose
// certificate no public authority signed. The job trusts it once
// COSTROID_CA_FILE names that authority's certificate, and trusts the public
// ones still, for the commands that follow as for the install.
func TestTheGitLabTemplateTrustsACompanysOwnAuthority(t *testing.T) {
	_, file := readGitLabTemplate(t)
	file.Install.BeforeScript = append(slices.Clone(file.Install.BeforeScript), `if [ -n "${SSL_CERT_FILE:-}" ]; then cat "$SSL_CERT_FILE" >"$STUB_ROOT/trusted.pem"; fi`)
	company := filepath.Join(t.TempDir(), "not-a-certificate")
	if err := os.WriteFile(company, []byte("-----BEGIN PUBLIC KEY-----\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	refused := "costroid: COSTROID_CA_FILE names no file with a certificate in PEM: give the CI/CD variable the type File\n"
	for name, want := range map[string]struct {
		authority func(*mirror) string
		output    string
	}{
		"no authority":         {func(*mirror) string { return "" }, "costroid: could not download cosign v3.0.6"},
		"the text of one":      {func(*mirror) string { return "-----BEGIN CERTIFICATE-----" }, refused},
		"a file of other text": {func(*mirror) string { return company }, refused},
		"its certificate":      {func(m *mirror) string { return m.path("ca.pem") }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMirror(t, file.Variables["COSTROID_VERSION"], file.Variables["COSTROID_COMMIT"])
			code, output := m.templateRun(t, file, "COSTROID_MIRROR="+m.url, "CURL_CA_BUNDLE=", "COSTROID_CA_FILE="+want.authority(m))
			if want.output != "" {
				if code == 0 || !strings.Contains(output, want.output) {
					t.Fatalf("exit %d, want a failure that says %q:\n%s", code, want.output, output)
				}
				return
			}
			if code != 0 {
				t.Fatalf("exit %d:\n%s", code, output)
			}
			trusted, authority := string(read(t, m.path("trusted.pem"))), string(read(t, m.path("ca.pem")))
			if !strings.Contains(trusted, authority) || strings.Count(trusted, "-----BEGIN CERTIFICATE-----") < 50 {
				t.Errorf("the jobs trust %d certificates, want the company's beside the public ones", strings.Count(trusted, "-----BEGIN CERTIFICATE-----"))
			}
		})
	}
}

// TestTheInstallScriptSaysWhenItDoesNotTrustTheMirror runs the install script
// against a mirror whose certificate no public authority signed, with nothing
// that names its authority. It says that, and not that a file is missing.
func TestTheInstallScriptSaysWhenItDoesNotTrustTheMirror(t *testing.T) {
	m := newMirror(t, installVersion, installCommit)
	script := m.installScript(t)
	want := "costroid: curl does not trust the certificate that answered for " + m.release() + "/, so nothing was installed: name a file with your company's authority in CURL_CA_BUNDLE, as https://github.com/Costroid/costroid/blob/main/docs/mirror.md#a-certificate-of-your-own shows"
	code, output := m.run(m.env("COSTROID_MIRROR="+m.url, "CURL_CA_BUNDLE="), "sh", script, m.path("target"))
	m.expectNoFallback(t, code, output, want, m.path("target/costroid"))
}

// TestNoInstallFallsBackFromAMirror takes each file in turn out of the
// mirror's folder. The install script, the action's step and the GitLab
// template each fail, install nothing, and send no request to any other host.
func TestNoInstallFallsBackFromAMirror(t *testing.T) {
	_, file := readGitLabTemplate(t)
	for _, missing := range mirroredFiles {
		t.Run("the install script without "+missing, func(t *testing.T) {
			m := newMirror(t, installVersion, installCommit)
			script := m.installScript(t)
			m.remove(missing)
			code, output := m.run(m.env("COSTROID_MIRROR="+m.url), "sh", script, m.path("target"))
			want := "costroid: could not download " + missing + " of v" + installVersion + " from " + m.release() + "/, so nothing was installed"
			if missing == "cosign-linux-amd64" {
				want = "costroid: could not download cosign-linux-amd64 from " + m.release() + "/, so nothing was installed: put cosign v3.0.6 there, or install cosign 3 or later, as https://github.com/Costroid/costroid/blob/main/docs/mirror.md shows"
			}
			m.expectNoFallback(t, code, output, want, m.path("target/costroid"))
		})
		t.Run("the action without "+missing, func(t *testing.T) {
			m := newMirror(t, installVersion, installCommit)
			m.remove(missing)
			code, output := m.actionRun(t, "COSTROID_MIRROR="+m.url, "COSTROID_VERSION="+installVersion, "COSTROID_RELEASE_COMMIT="+installCommit)
			want := "costroid: could not download " + missing + " of v" + installVersion + " from " + m.release() + "/, so nothing was installed"
			m.expectNoFallback(t, code, output, want, m.path("costroid-bin/costroid"))
		})
		t.Run("the GitLab template without "+missing, func(t *testing.T) {
			m := newMirror(t, file.Variables["COSTROID_VERSION"], file.Variables["COSTROID_COMMIT"])
			m.remove(missing)
			code, output := m.templateRun(t, file, "COSTROID_MIRROR="+m.url)
			want := "costroid: v" + m.version + " has no " + missing + " from " + m.release()
			switch missing {
			case "cosign-linux-amd64":
				want = "costroid: could not download cosign v3.0.6 from " + m.release()
			case "SHA256SUMS.sigstore.json":
				want = "costroid: v" + m.version + " has no signature for SHA256SUMS from " + m.release()
			}
			m.expectNoFallback(t, code, output, want, m.path("costroid"))
		})
	}
}

// expectNoFallback holds a run to its refusal: it failed on the line want,
// installed nothing at installed, and reached for no host but the mirror.
func (m *mirror) expectNoFallback(t *testing.T, code int, output, want, installed string) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if code == 0 || lines[len(lines)-1] != want {
		t.Fatalf("exit %d, want a failure and the last line\n%s\ngot\n%s", code, want, output)
	}
	if _, ok := installedAt(installed); ok {
		t.Error("a release with a file missing was installed")
	}
	if hosts := m.elsewhere(); len(hosts) > 0 {
		t.Errorf("the install reached for %v besides the mirror", hosts)
	}
}

// packageManagers are the programs that install packages from a distribution
// or a language's registry.
var packageManagers = regexp.MustCompile(`(?m)(^|[\s;&|(])(apt-get|apt|apk|dnf|yum|microdnf|zypper|pip3?|gem|npm|npx|yarn|pnpm|bun)\s`)

// agentInstall is the one install the template runs with a package manager:
// the agent's, from npm, at an exact version, with npm's install scripts off.
var agentInstall = regexp.MustCompile(`^npm install --global --ignore-scripts @(anthropic-ai/claude-code|openai/codex)@[0-9][0-9A-Za-z.-]*$`)

// claudeInstaller is Claude Code's own install script, which places its native
// binary, run by its path once npm has installed the package with no script.
// It is the one other line that names npm, and only Claude Code's job runs it.
const claudeInstaller = `node "$(npm root --global)/@anthropic-ai/claude-code/install.cjs"`

// ownCommands are the commands a job of the template lists itself. A !reference
// among them repeats those of another job, which is read by its own name.
type ownCommands []string

func (c *ownCommands) UnmarshalYAML(list *yaml.Node) error {
	if list.Kind != yaml.SequenceNode {
		return fmt.Errorf("line %d: the commands are no list", list.Line)
	}
	for _, command := range list.Content {
		if command.Tag != "!reference" {
			*c = append(*c, command.Value)
		}
	}
	return nil
}

// TestTheGitLabTemplateRunsNoPackageManager reads every job of the template.
// The install runs no package manager, and no job runs one but the agent's
// own install from npm, at an exact version with install scripts off, and, in
// the job that installs Claude Code alone, Claude Code's own install script
// run by its path. The install then runs under a
// PATH that holds the tools the template's comment says the image must hold,
// and no package manager at all, and installs as before, from github.com.
func TestTheGitLabTemplateRunsNoPackageManager(t *testing.T) {
	source, _ := readGitLabTemplate(t)
	var root map[string]struct {
		Image        any         `yaml:"image"`
		BeforeScript ownCommands `yaml:"before_script"`
		Script       ownCommands `yaml:"script"`
	}
	if err := yaml.Unmarshal([]byte(source), &root); err != nil {
		t.Fatal(err)
	}
	for name, job := range root {
		commands := slices.Concat(job.Script, job.BeforeScript)
		installsClaude := slices.ContainsFunc(commands, func(command string) bool {
			found := agentInstall.FindStringSubmatch(strings.TrimSpace(command))
			return found != nil && found[1] == "anthropic-ai/claude-code"
		})
		for _, command := range commands {
			if !packageManagers.MatchString(command) {
				continue
			}
			command = strings.TrimSpace(command)
			allowed := agentInstall.MatchString(command) || installsClaude && command == claudeInstaller
			if name == ".costroid-install" || !allowed {
				t.Errorf("%s runs a package manager: %s", name, command)
			}
		}
	}
	if image := root[".costroid-install"].Image; image != "$COSTROID_JOB_IMAGE" {
		t.Errorf("the install's image is %v", image)
	}
	for _, held := range []string{"curl", "CA certificates", "sha256sum", "git", "Node.js", "npm"} {
		if !regexp.MustCompile(`(?m)^  # .*` + regexp.QuoteMeta(held)).MatchString(source[:strings.Index(source, "  COSTROID_JOB_IMAGE:")]) {
			t.Errorf("the comment on COSTROID_JOB_IMAGE does not say the image holds %s", held)
		}
	}

	_, file := readGitLabTemplate(t)
	r := newRelease(t)
	for _, manager := range []string{"apt-get", "apk", "dnf", "yum", "npm"} {
		r.script(filepath.Join(r.bin, manager), `echo "`+manager+` ran" >> "$STUB_ROOT/managers"; exit 1`)
	}
	system := filepath.Join(r.root, "system")
	if err := os.Mkdir(system, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"bash", "sh", "env", "mktemp", "rm", "grep", "sha256sum", "chmod", "install", "cp", "cat", "cut"} {
		found, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(found, filepath.Join(system, tool)); err != nil {
			t.Fatal(err)
		}
	}
	installed := filepath.Join(r.root, "costroid")
	script := strings.ReplaceAll(strings.Join(file.Install.BeforeScript, "\n"), "/usr/local/bin/costroid", installed)
	command := exec.Command(filepath.Join(system, "bash"), "-eo", "pipefail", "-c", script)
	command.Dir = r.root
	command.Env = []string{"PATH=" + r.bin + ":" + system, "HOME=" + r.root, "TMPDIR=" + r.root, "STUB_ROOT=" + r.root, r.cosignPin()}
	for _, layer := range []map[string]string{file.Variables, file.Install.Variables} {
		for key, value := range layer {
			if key != "COSIGN_SHA256" {
				command.Env = append(command.Env, key+"="+value)
			}
		}
	}
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%v:\n%s", err, output)
	}
	if got, _ := installedAt(installed); got != releaseBytes {
		t.Fatalf("installed %q", got)
	}
	if managers, _ := os.ReadFile(filepath.Join(r.root, "managers")); len(managers) > 0 {
		t.Errorf("the install ran a package manager:\n%s", managers)
	}
	var fetched []string
	for _, url := range strings.Fields(string(read(t, filepath.Join(r.root, "urls")))) {
		if !strings.HasPrefix(url, "https://github.com/") {
			t.Errorf("the default install fetched %s", url)
		}
		fetched = append(fetched, url[strings.LastIndex(url, "/")+1:])
	}
	if want := []string{"cosign-linux-amd64", "SHA256SUMS", "SHA256SUMS.sigstore.json", "costroid-linux-amd64"}; !slices.Equal(fetched, want) {
		t.Errorf("the default install fetched %v, want %v", fetched, want)
	}
	if slices.Contains(fetched, "trusted_root.json") || strings.Contains(string(read(t, filepath.Join(r.root, "cosign"))), "--trusted-root") {
		t.Error("the default install read a trusted root file in place of Sigstore's TUF repository")
	}
	if !strings.HasSuffix(string(output), "costroid: installed "+file.Variables["COSTROID_VERSION"]+", checked by its signature\n") {
		t.Errorf("the default install ended\n%s", output)
	}
}
