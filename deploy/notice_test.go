package deploy

import (
	"bytes"
	"encoding/base64"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const (
	dockerignore = "../.dockerignore"
	docDirectory = "/usr/share/doc/costroid/"
)

// shipped are the two files that travel with every build of costroid, read
// from the repository's root.
var shipped = []string{"NOTICE", "LICENSE"}

func TestImageCarriesNoticeAndLicense(t *testing.T) {
	for _, name := range shipped {
		if info, err := os.Stat(filepath.Join("..", name)); err != nil || info.Size() == 0 {
			t.Errorf("the repository's %s is missing or empty: %v", name, err)
		}
		if pattern := excludedBy(t, string(read(t, dockerignore)), name); pattern != "" {
			t.Errorf(".dockerignore leaves %s out of the build context by %q", name, pattern)
		}
	}
	copied := map[string]bool{}
	for _, sources := range finalStageCopies(string(read(t, dockerfile)), docDirectory) {
		for _, source := range sources {
			copied[source] = true
		}
	}
	for _, name := range shipped {
		if !copied[name] {
			t.Errorf("the image's final stage does not copy %s from the build context to %s", name, docDirectory)
		}
	}
}

// excludedBy returns the .dockerignore pattern that leaves name, a path in the
// build context, out of it, or "" when name is sent. The last pattern that
// matches decides, and a pattern that names a directory leaves out everything
// under it, as Docker reads the file.
func excludedBy(t *testing.T, ignore, name string) string {
	t.Helper()
	decided := ""
	for _, line := range strings.Split(ignore, "\n") {
		pattern := strings.TrimSpace(line)
		if pattern == "" || strings.HasPrefix(pattern, "#") {
			continue
		}
		negated := strings.HasPrefix(pattern, "!")
		pattern = path.Clean(strings.TrimPrefix(strings.TrimPrefix(pattern, "!"), "/"))
		if strings.ContainsAny(pattern, `[\`) {
			t.Fatalf(".dockerignore pattern %q holds a character class or an escape, which this test does not read", line)
		}
		if dockerignorePattern(pattern).MatchString(name) {
			decided = line
			if negated {
				decided = ""
			}
		}
	}
	return decided
}

func dockerignorePattern(pattern string) *regexp.Regexp {
	var expression strings.Builder
	expression.WriteString("^")
	for i := 0; i < len(pattern); i++ {
		switch {
		case strings.HasPrefix(pattern[i:], "**/"):
			expression.WriteString("(.*/)?")
			i += 2
		case strings.HasPrefix(pattern[i:], "**"):
			expression.WriteString(".*")
			i++
		case pattern[i] == '*':
			expression.WriteString("[^/]*")
		case pattern[i] == '?':
			expression.WriteString("[^/]")
		default:
			expression.WriteString(regexp.QuoteMeta(pattern[i : i+1]))
		}
	}
	expression.WriteString("(/.*)?$")
	return regexp.MustCompile(expression.String())
}

// finalStageCopies returns the sources of each COPY in the Dockerfile's last
// stage that takes files from the build context into destination.
func finalStageCopies(dockerfileText, destination string) [][]string {
	var instructions []string
	for _, line := range strings.Split(strings.ReplaceAll(dockerfileText, "\\\n", " "), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "FROM ") {
			instructions = nil
		}
		instructions = append(instructions, line)
	}
	var copies [][]string
	for _, instruction := range instructions {
		fields := strings.Fields(instruction)
		if fields[0] != "COPY" {
			continue
		}
		var arguments []string
		fromStage := false
		for _, field := range fields[1:] {
			if strings.HasPrefix(field, "--from") {
				fromStage = true
			}
			if !strings.HasPrefix(field, "--") {
				arguments = append(arguments, field)
			}
		}
		if !fromStage && len(arguments) >= 2 && arguments[len(arguments)-1] == destination {
			copies = append(copies, arguments[:len(arguments)-1])
		}
	}
	return copies
}

type releaseStep struct {
	Name             string            `yaml:"name"`
	Uses             string            `yaml:"uses"`
	Run              string            `yaml:"run"`
	WorkingDirectory string            `yaml:"working-directory"`
	With             map[string]string `yaml:"with"`
}

type releaseWorkflow struct {
	Env  map[string]string `yaml:"env"`
	Jobs map[string]struct {
		Steps []releaseStep `yaml:"steps"`
	} `yaml:"jobs"`
}

// TestReleaseUploadsNoticeAndLicense runs the release build's and the release
// workflow's own shell steps on a stand-in build, with helm, cosign and gh
// replaced by recorders, from the binaries the build writes to the files gh
// uploads. Every file uploaded is one the build attested and cosign signed.
func TestReleaseUploadsNoticeAndLicense(t *testing.T) {
	var release, build releaseWorkflow
	for name, workflow := range map[string]*releaseWorkflow{"release.yml": &release, buildWorkflow: &build} {
		if err := yaml.Unmarshal(read(t, filepath.Join(workflows, name)), workflow); err != nil {
			t.Fatal(err)
		}
	}
	work := t.TempDir()
	dist := filepath.Join(work, "dist")
	recorded := filepath.Join(work, "recorded")
	tools := filepath.Join(work, "tools")
	outputs := filepath.Join(work, "outputs")
	for _, directory := range []string{dist, tools, filepath.Join(work, "changes"), filepath.Join(work, "runner")} {
		if err := os.Mkdir(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(work, "changes", "changes.md"), []byte("### Fixes\n\n- A fix.\n"))
	// The release also carries Sigstore's trusted root, which an install
	// reads where it cannot reach Sigstore's host.
	carried := map[string][]byte{"trusted_root.json": read(t, pinnedRoot)}
	if err := os.Mkdir(filepath.Join(work, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(work, "scripts", "trusted_root.json"), carried["trusted_root.json"])
	for _, name := range shipped {
		carried[name] = read(t, filepath.Join("..", name))
		write(t, filepath.Join(work, name), carried[name])
	}
	for _, name := range []string{"costroid-linux-amd64", "costroid-darwin-arm64", "costroid.spdx.json"} {
		write(t, filepath.Join(dist, name), []byte(name))
	}
	for _, tool := range []string{"cosign", "gh"} {
		stub(t, tools, tool, "echo \""+tool+" $*\" >>\""+recorded+"\"\n")
	}
	// helm package <chart> --version <v> --app-version <v> --destination <dir>
	stub(t, tools, "helm", "echo \"helm $*\" >>\""+recorded+"\"\nprintf chart >\"$8/costroid-$4.tgz\"\n")
	const version = "1.0.0-alpha.99"
	env := append(os.Environ(),
		"PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"),
		"IMAGE="+release.Env["IMAGE"], "DIGEST=sha256:"+strings.Repeat("0", 64),
		"TAG=v"+version, "VERSION="+version, "GH_REPO=Costroid/costroid", "GH_TOKEN=unused",
		"GITHUB_OUTPUT="+outputs, "RUNNER_TEMP="+filepath.Join(work, "runner"),
	)

	binaries := build.Jobs["binaries"].Steps
	built, uploaded := -1, -1
	for i, step := range binaries {
		if strings.Contains(step.Run, "go build") {
			built = i
		}
		if strings.HasPrefix(step.Uses, "actions/upload-artifact@") && step.With["name"] == "binaries" {
			uploaded = i
		}
	}
	if built < 0 || uploaded < built || binaries[uploaded].With["path"] != "dist" {
		t.Fatalf("the binaries job does not build and then upload dist: build step %d, upload step %d", built, uploaded)
	}
	for _, step := range binaries[built+1 : uploaded] {
		if step.Run != "" {
			runStep(t, step, work, env)
		}
	}
	for name, data := range carried {
		if !bytes.Equal(read(t, filepath.Join(dist, name)), data) {
			t.Errorf("the binaries job hands over a %s that is not the repository's", name)
		}
	}
	sums := string(read(t, filepath.Join(dist, "SHA256SUMS")))
	for name, data := range carried {
		if !strings.Contains(sums, sumOf(data)+"  "+name+"\n") {
			t.Errorf("SHA256SUMS holds no line for the repository's %s:\n%s", name, sums)
		}
	}
	files := attestedFiles(t, outputs)

	var hold, sign, publish *releaseStep
	for i, step := range release.Jobs["sign"].Steps {
		switch {
		case strings.Contains(step.Run, "sha256sum --check"):
			hold = &release.Jobs["sign"].Steps[i]
		case strings.Contains(step.Run, "cosign sign-blob"):
			sign = &release.Jobs["sign"].Steps[i]
		}
	}
	for i, step := range release.Jobs["publish"].Steps {
		if strings.Contains(step.Run, "gh release create") {
			publish = &release.Jobs["publish"].Steps[i]
		}
	}
	if hold == nil || sign == nil || publish == nil {
		t.Fatal("release.yml lost the step that holds the files to their attested digests, signs or publishes them")
	}
	runStep(t, *hold, work, append(env, "FILES="+files.encoded))
	runStep(t, *sign, work, env)
	runStep(t, *publish, work, env)
	calls := string(read(t, recorded))
	for _, name := range append([]string{"costroid-" + version + ".tgz", "SHA256SUMS", "trusted_root.json"}, shipped...) {
		if !files.names[name] {
			t.Errorf("the provenance attestation does not name %s", name)
		}
		if !strings.Contains(calls, "cosign sign-blob --yes --bundle "+name+".sigstore.json "+name+"\n") {
			t.Errorf("cosign did not sign %s:\n%s", name, calls)
		}
		if !regexp.MustCompile(`(?m)^gh release create .* dist/` + regexp.QuoteMeta(name) + ` `).MatchString(calls) {
			t.Errorf("gh release create does not upload %s:\n%s", name, calls)
		}
	}
}

// attested is what the binaries job hands the provenance job: the sha256sum
// lines of every file it built and of SHA256SUMS, in base64, and their names.
type attested struct {
	encoded string
	names   map[string]bool
}

// attestedFiles reads the files output the binaries job wrote to
// GITHUB_OUTPUT.
func attestedFiles(t *testing.T, outputs string) attested {
	t.Helper()
	encoded, found := "", false
	for _, line := range strings.Split(string(read(t, outputs)), "\n") {
		if value, ok := strings.CutPrefix(line, "files="); ok {
			encoded, found = value, true
		}
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if !found || err != nil {
		t.Fatalf("the binaries job wrote no files output: %v", err)
	}
	names := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(decoded)), "\n") {
		sum, name, ok := strings.Cut(line, "  ")
		if !ok || len(sum) != 64 {
			t.Fatalf("the files output holds %q, not a line of sha256sum", line)
		}
		names[name] = true
	}
	return attested{encoded: encoded, names: names}
}

func runStep(t *testing.T, step releaseStep, work string, env []string) {
	t.Helper()
	command := exec.Command("bash", "-e", "-o", "pipefail", "-c", step.Run)
	command.Dir = filepath.Join(work, step.WorkingDirectory)
	command.Env = env
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("step %q: %v\n%s", step.Name, err, output)
	}
}

func write(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(name, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
