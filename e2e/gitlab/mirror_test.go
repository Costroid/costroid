//go:build gitlab

package gitlab

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/docstest"
)

const (
	// helperImage is GitLab Runner 19.5.1's helper for the Docker executor,
	// which clones the repository and moves the artifacts, pushed on
	// 2026-10-22 and pinned by its digest.
	helperImage = "registry.gitlab.com/gitlab-org/gitlab-runner/gitlab-runner-helper:x86_64-v19.5.1@sha256:ca7cc8f66a6c6931281aa2ae974b62f80111a4f578cabc442b1d39388a0dee91"

	gitlabHost = "gitlab.costroid.test"
	mirrorHost = "mirror.costroid.test"
	mirrorBase = "https://" + mirrorHost + "/costroid"

	// mirrorFiles are the files one job of the template asks the mirror for,
	// in order.
	mirrorFiles = "cosign-linux-amd64 SHA256SUMS SHA256SUMS.sigstore.json trusted_root.json costroid-linux-amd64"
)

// TestTheTemplateInstallsOnARunnerThatReachesAMirrorAlone runs the template as
// it ships on a GitLab Runner with the Docker executor. Every container sits
// on a Docker network with no route out and no address on this machine: it
// holds GitLab, on https, a mirror filled by the commands docs/mirror.md
// gives, and the jobs. With COSTROID_MIRROR set, each job installs the
// release the template pins from the mirror, cosign checks its signature
// there with no network, and the report then fails the pipeline on the
// recorded run's cost and posts its note, as the journey on loopback does.
func TestTheTemplateInstallsOnARunnerThatReachesAMirrorAlone(t *testing.T) {
	recipe := read(t, "../../recipes/gitlab-ci.yml")
	jobImage := templateVariable(t, recipe, "COSTROID_JOB_IMAGE")
	version := templateVariable(t, recipe, "COSTROID_VERSION")
	for _, image := range []string{gitLabImage, runnerImage, helperImage, jobImage} {
		if out, err := docker("image", "inspect", "--format", "{{.Id}}", image); err != nil {
			t.Fatalf("%s is not on this machine, and the run pulls nothing: docker pull %s\n%s", image, image, out)
		}
	}
	name := fmt.Sprintf("%s-%d", label, os.Getpid())
	files := t.TempDir()
	fillMirror(t, filepath.Join(files, "mirror", "costroid"), version)
	ca := writeCertificates(t, filepath.Join(files, "tls"))
	network := isolatedNetwork(t, name+"-net")
	jobLabel := name + "-job"
	t.Cleanup(func() { removeJobs(t, jobLabel) })

	gitlab := launch(t, func(in *instance) layout {
		return layout{
			url: "https://" + gitlabHost, port: "443",
			tls: &tls.Config{RootCAs: ca, ServerName: gitlabHost},
			gitlab: []string{"--network", network, "--network-alias", gitlabHost,
				"--volume", filepath.Join(files, "tls") + ":/costroid-e2e/tls:ro"},
			failed: "Job failed: exit code %d",
			omnibus: "letsencrypt['enable'] = false\n" +
				"nginx['ssl_certificate'] = '/costroid-e2e/tls/tls.crt'\n" +
				"nginx['ssl_certificate_key'] = '/costroid-e2e/tls/tls.key'\n",
			runner: []string{"--network", network,
				"--volume", "/var/run/docker.sock:/var/run/docker.sock",
				"--volume", filepath.Join(files, "tls") + ":/costroid-e2e/tls:ro"},
			executor: []string{"--executor", "docker", "--tls-ca-file", "/costroid-e2e/tls/ca.pem",
				"--docker-image", jobImage, "--docker-network-mode", network,
				"--docker-pull-policy", "never", "--docker-helper-image", helperImage,
				"--docker-disable-cache", "--docker-container-labels", `{"` + label + `":"` + jobLabel + `"}`},
		}
	})
	// launch sweeps the containers an earlier run left, so the mirror starts
	// after it.
	mirror := startMirror(t, name+"-mirror", network, jobImage, files)
	root := gitlab.rootToken()
	project := newProject(t, gitlab, maintainer(t, root), "widgets")
	caPEM := string(read(t, filepath.Join(files, "tls", "ca.pem")))
	for _, variable := range []map[string]any{
		{"key": "COSTROID_MIRROR", "value": mirrorBase},
		{"key": "CURL_CA_BUNDLE", "value": caPEM, "variable_type": "file"},
		{"key": "SSL_CERT_FILE", "value": caPEM, "variable_type": "file"},
	} {
		project.must(http.MethodPost, project.path+"/variables", variable, nil)
	}

	project.commit("main", "", "Add the pipeline and the base budget",
		create(".gitlab-ci.yml", read(t, "testdata/gitlab-ci-mirror.yml")),
		create("costroid-gitlab-ci.yml", recipe),
		create("costroid.yml", budget("0.01")),
		create("recorded-rows.jsonl", read(t, "../../cmd/costroid/demo/rows.jsonl")))
	head := project.commit(sourceBranch, "main", "Start the change", create("change.txt", "one\n"))
	request := project.openMergeRequest(agentLabel)
	run := project.awaitPipeline(request, head)
	project.expectGate(run, overBudget)
	project.stickyNote(request, head, overBudget)

	installed := "costroid: installed " + version + " from " + mirrorBase + "/v" + version + ", checked by its signature"
	var ran []job
	project.must(http.MethodGet, fmt.Sprintf("%s/pipelines/%d/jobs", project.path, run.ID), nil, &ran)
	for _, one := range ran {
		var trace string
		project.must(http.MethodGet, fmt.Sprintf("%s/jobs/%d/trace", project.path, one.ID), nil, &trace)
		for _, line := range []string{"Using Docker executor with image " + jobImage, "Verified OK", installed} {
			if !strings.Contains(trace, line) {
				t.Errorf("no %q in the log of %s:\n%s", line, one.Name, trace)
			}
		}
		t.Logf("%s: %s", one.Name, installed)
	}
	want := strings.Repeat(mirrorFiles+" ", len(ran))
	if got := strings.Join(mirror.served(t, version), " ") + " "; got != want {
		t.Errorf("the mirror served\n%s\nwant\n%s", got, want)
	}
	expectIsolated(t, network)
}

// templateVariable is the value the template gives a variable.
func templateVariable(t *testing.T, recipe, name string) string {
	t.Helper()
	match := regexp.MustCompile(`(?m)^  ` + name + `: (\S+)$`).FindStringSubmatch(recipe)
	if match == nil {
		t.Fatalf("the template sets no %s", name)
	}
	return match[1]
}

// fillMirror runs the block docs/mirror.md gives to fill a mirror, in
// directory, with an empty HOME. It downloads the release the template pins,
// cosign and Sigstore's trusted root from github.com, on this machine.
func fillMirror(t *testing.T, directory, version string) {
	t.Helper()
	blocks := docstest.At(t, "../..", docstest.Place{Page: "docs/mirror.md", Heading: "Fill the mirror", Language: "sh"})
	if !strings.Contains(blocks[0], "mkdir v"+version+"\n") {
		t.Fatalf("docs/mirror.md fills a mirror for another release than %s:\n%s", version, blocks[0])
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	fill := exec.Command("bash", "-eo", "pipefail", "-c", blocks[0])
	fill.Dir = directory
	fill.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home}
	if out, err := fill.CombinedOutput(); err != nil {
		t.Fatalf("the block of docs/mirror.md failed: %v\n%s", err, out)
	}
}

// writeCertificates writes a certificate authority made for this run, and
// one certificate it issued for GitLab and the mirror, into directory, and
// returns the authority as a pool.
func writeCertificates(t *testing.T, directory string) *x509.CertPool {
	t.Helper()
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	authorityKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	authority := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "costroid-e2e"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	authorityDER, err := x509.CreateCertificate(rand.Reader, authority, authority, &authorityKey.PublicKey, authorityKey)
	if err != nil {
		t.Fatal(err)
	}
	authority, err = x509.ParseCertificate(authorityDER)
	if err != nil {
		t.Fatal(err)
	}
	serverKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	server := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: gitlabHost},
		DNSNames:  []string{gitlabHost, mirrorHost},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	serverDER, err := x509.CreateCertificate(rand.Reader, server, authority, &serverKey.PublicKey, authorityKey)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(serverKey)
	if err != nil {
		t.Fatal(err)
	}
	for name, block := range map[string]*pem.Block{
		"ca.pem":  {Type: "CERTIFICATE", Bytes: authorityDER},
		"tls.crt": {Type: "CERTIFICATE", Bytes: serverDER},
		"tls.key": {Type: "EC PRIVATE KEY", Bytes: keyDER},
	} {
		if err := os.WriteFile(filepath.Join(directory, name), pem.EncodeToMemory(block), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pool := x509.NewCertPool()
	pool.AddCert(authority)
	return pool
}

// isolatedNetwork creates a Docker network with no route out of it and no
// address on this machine, so its containers reach one another and nothing
// else, and nothing outside reaches them. It is removed by its name when the
// test ends, after the containers on it.
func isolatedNetwork(t *testing.T, name string) string {
	t.Helper()
	sweep(t)
	for _, left := range leftoverNetworks(t) {
		t.Logf("removing %s, left by an earlier run", left)
		if out, err := docker("network", "rm", left); err != nil {
			t.Fatalf("remove %s: %v\n%s", left, err, out)
		}
	}
	if out, err := docker("network", "create", "--internal",
		"--opt", "com.docker.network.bridge.inhibit_ipv4=true",
		"--label", label+"="+name, name); err != nil {
		t.Fatalf("create the network %s: %v\n%s", name, err, out)
	}
	t.Cleanup(func() {
		if out, err := docker("network", "rm", name); err != nil {
			t.Errorf("remove the network %s: %v\n%s", name, err, out)
		}
		if left := leftoverNetworks(t); len(left) > 0 {
			t.Errorf("still in Docker after the removal: %v", left)
		}
	})
	return name
}

func leftoverNetworks(t *testing.T) []string {
	t.Helper()
	out, err := docker("network", "ls", "--filter", "label="+label, "--format", "{{.Name}}")
	if err != nil {
		t.Fatalf("list networks: %v\n%s", err, out)
	}
	return strings.Fields(string(out))
}

// expectIsolated holds the network to what the test needs of it: no route
// out, and no address on this machine.
func expectIsolated(t *testing.T, network string) {
	t.Helper()
	out, err := docker("network", "inspect", "--format", `{{.Internal}} {{index .Options "com.docker.network.bridge.inhibit_ipv4"}}`, network)
	if err != nil || strings.TrimSpace(string(out)) != "true true" {
		t.Errorf("the network %s is not internal with no address here: %v %s", network, err, out)
	}
}

// removeJobs removes, by name, the job containers the runner left, and the
// volumes it made for them.
func removeJobs(t *testing.T, jobLabel string) {
	for _, name := range leftovers(t, label+"="+jobLabel) {
		out, err := docker("inspect", "--format", `{{range .Mounts}}{{if eq .Type "volume"}}{{.Name}} {{end}}{{end}}`, name)
		if err != nil {
			t.Errorf("inspect %s: %v\n%s", name, err, out)
		}
		if out, err := docker("rm", "--force", name); err != nil {
			t.Errorf("remove %s: %v\n%s", name, err, out)
		}
		for _, volume := range strings.Fields(string(out)) {
			if out, err := docker("volume", "rm", volume); err != nil {
				t.Errorf("remove the volume %s: %v\n%s", volume, err, out)
			}
		}
	}
}

// mirrorServer is the mirror's container.
type mirrorServer struct{ name string }

// startMirror serves files/mirror over https at mirrorHost on the network,
// from the job's image, with the certificate this run made. It is removed
// by its name when the test ends.
func startMirror(t *testing.T, name, network, image, files string) *mirrorServer {
	t.Helper()
	serve, err := filepath.Abs("testdata/serve-mirror.py")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if out, err := docker("rm", "--force", name); err != nil {
			t.Errorf("remove %s: %v\n%s", name, err, out)
		}
	})
	if out, err := docker("run", "--detach", "--name", name, "--label", label+"="+name,
		"--network", network, "--network-alias", mirrorHost,
		"--volume", filepath.Join(files, "mirror")+":/mirror:ro",
		"--volume", filepath.Join(files, "tls")+":/tls:ro",
		"--volume", serve+":/serve-mirror.py:ro",
		"--entrypoint", "python3", image, "-I", "/serve-mirror.py"); err != nil {
		t.Fatalf("start %s: %v\n%s", name, err, out)
	}
	return &mirrorServer{name: name}
}

// served lists the files of release version the mirror sent, in order, and
// fails the test on any other request.
func (m *mirrorServer) served(t *testing.T, version string) []string {
	t.Helper()
	out, err := docker("logs", m.name)
	if err != nil {
		t.Fatalf("read the mirror's log: %v\n%s", err, out)
	}
	var names []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		var request struct {
			Path   string `json:"path"`
			Status int    `json:"status"`
		}
		if err := json.Unmarshal([]byte(line), &request); err != nil {
			t.Errorf("the mirror logged %q", line)
			continue
		}
		name, found := strings.CutPrefix(request.Path, "/costroid/v"+version+"/")
		if !found || request.Status != http.StatusOK {
			t.Errorf("the mirror answered %s with %d", request.Path, request.Status)
		}
		names = append(names, name)
	}
	return names
}
