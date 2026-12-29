package recipelint

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	releaseCommit = "c8ab388e1cd410ca9a0cf327f062e0256017d94f"
	releaseBinary = "the released bytes"
	releaseAsset  = "costroid-linux-amd64"
)

// lsRemote is what git ls-remote --tags prints for annotated tags: the tag
// object, then the commit it points at.
const lsRemote = "2703a5a5cbc86bde1a32f5a04ca554988c33c5ec\trefs/tags/v1.2.2\n" +
	"17ec021200c2e0c5dc11ac28fceb7fc834819518\trefs/tags/v1.2.2^{}\n" +
	"0be99bdf73564b9c305bfd027dbf2f2d824f5272\trefs/tags/v" + testVersion + "\n" +
	releaseCommit + "\trefs/tags/v" + testVersion + "^{}\n" +
	"a3eafe5698de9b4803b468854d29fb8bd709f100\trefs/tags/nightly\n"

func sumOf(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

// release is a scratch runner whose curl serves the files of one release, git
// lists its tags and cosign accepts or refuses by STUB_COSIGN_EXIT.
type release struct {
	*shell
	files string
}

func newRelease(t *testing.T) *release {
	t.Helper()
	r := &release{shell: newShell(t), files: filepath.Join(t.TempDir(), "release")}
	if err := os.Mkdir(r.files, 0o755); err != nil {
		t.Fatal(err)
	}
	r.serve(releaseAsset, releaseBinary)
	r.serve("SHA256SUMS", sumOf(releaseBinary)+"  "+releaseAsset+"\n"+sumOf("arm")+"  costroid-linux-arm64\n")
	r.serve("SHA256SUMS.sigstore.json", "{}")
	r.stub("uname", "echo x86_64")
	r.stub("git", `printf '%s\n' "$@" > "`+r.root+`/git-argv"
printf '%s' "$STUB_TAGS"`)
	r.stub("cosign", `printf '%s\n' "$@" > "`+r.root+`/cosign-argv"
if [ -n "${STUB_BLOCKED:-}" ] && [[ " $* " != *" --trusted-root "* ]]; then
  echo "$STUB_BLOCKED" >&2
  exit 1
fi
exit ${STUB_COSIGN_EXIT:-0}`)
	r.stub("curl", `while [ $# -gt 0 ]; do
  case $1 in --output) out=$2; shift ;; https://*) url=$1 ;; esac
  shift
done
echo "$url" >> "`+r.root+`/urls"
file="`+r.files+`/${url##*/}"
[ -f "$file" ] || exit 22
cp "$file" "$out"`)
	return r
}

func (r *release) serve(name, body string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.files, name), []byte(body), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *release) install(env ...string) (int, string) {
	r.t.Helper()
	return r.run("install.sh", append([]string{
		"RUNNER_TEMP=" + r.root, "GITHUB_PATH=" + filepath.Join(r.root, "github-path"),
		"COSTROID_ACTION_REF=" + releaseCommit, "STUB_TAGS=" + lsRemote,
	}, env...)...)
}

func (r *release) installed() bool {
	_, err := os.Stat(filepath.Join(r.root, "costroid-bin", "costroid"))
	return err == nil
}

func (r *release) fetched() string {
	data, err := os.ReadFile(filepath.Join(r.root, "urls"))
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		r.t.Fatal(err)
	}
	return string(data)
}

func TestInstallWithNoPinTakesTheSignedSumOfTheReleaseAtTheActionsCommit(t *testing.T) {
	r := newRelease(t)
	code, output := r.install()
	if code != 0 {
		t.Fatalf("exit %d: %s", code, output)
	}
	if got := read(t, filepath.Join(r.root, "costroid-bin", "costroid")); got != releaseBinary {
		t.Fatalf("installed %q", got)
	}
	if got := read(t, filepath.Join(r.root, "git-argv")); got != "ls-remote\n--tags\nhttps://github.com/Costroid/costroid\n" {
		t.Fatalf("git argv:\n%s", got)
	}
	argv := read(t, filepath.Join(r.root, "cosign-argv"))
	for _, want := range []string{
		"verify-blob\n",
		"--certificate-identity\nhttps://github.com/Costroid/costroid/.github/workflows/release.yml@refs/tags/v" + testVersion + "\n",
		"--certificate-oidc-issuer\nhttps://token.actions.githubusercontent.com\n",
		"--certificate-github-workflow-sha\n" + releaseCommit + "\n",
		"/SHA256SUMS.sigstore.json\n",
	} {
		if !strings.Contains(argv, want) {
			t.Errorf("cosign argv lacks %q:\n%s", want, argv)
		}
	}
	if !strings.HasSuffix(argv, "/SHA256SUMS\n") {
		t.Errorf("cosign did not check SHA256SUMS last:\n%s", argv)
	}
	for _, want := range []string{"SHA256SUMS", "SHA256SUMS.sigstore.json", releaseAsset} {
		if !strings.Contains(r.fetched(), "/releases/download/v"+testVersion+"/"+want+"\n") {
			t.Errorf("did not fetch %s from v%s:\n%s", want, testVersion, r.fetched())
		}
	}
	if !strings.Contains(output, "costroid: installing "+testVersion+", the release at this action's commit") {
		t.Errorf("output: %s", output)
	}
}

// A runner whose egress blocks Sigstore's host reads as that, not as a release
// that was tampered with. The step takes the copy of Sigstore's trusted root
// that the release carries, at the SHA-256 it pins, and cosign checks the same
// signature against it. cosign 3.0 and 3.1 say it in different words.
func TestInstallWhereCosignCannotReadTheTrustedRoot(t *testing.T) {
	root := read(t, filepath.Join("..", "..", "scripts", "trusted_root.json"))
	unread := "costroid: cosign could not read Sigstore's trusted root from tuf-repo-cdn.sigstore.dev, "
	copied := unread + "so it checks the signature with the copy v" + testVersion + " carries, whose SHA-256 this step holds\n"
	installing := "costroid: installing " + testVersion + ", the release at this action's commit, checked by its signature\n"
	for name, want := range map[string]struct {
		root, says string
		blocked    string
		env        []string
	}{
		"cosign 3.1":             {root: root, says: installing, blocked: "Error: setting trusted material: getting trusted root from TUF for new bundle verification: error getting live trusted root: failed to create TUF client"},
		"the copy the step pins": {root: root, says: installing},
		"no copy":                {says: unread + "and v" + testVersion + " carries no copy of it, so the signature on SHA256SUMS of v" + testVersion + " was not checked and nothing was installed: let the job reach that host, or name a mirror\n"},
		"another root":           {root: "{}", says: "costroid: trusted_root.json from https://github.com/Costroid/costroid/releases/download/v" + testVersion + "/ is not the Sigstore trusted root whose SHA-256 this step holds, so nothing was installed\n"},
		"a signature cosign refuses against the copy": {root: root, env: []string{"STUB_COSIGN_EXIT=1"},
			says: "costroid: the signature on SHA256SUMS of v" + testVersion + " does not verify, so nothing was installed\n"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t)
			if want.root != "" {
				r.serve("trusted_root.json", want.root)
			}
			code, output := r.install(append(want.env, "STUB_BLOCKED="+cmp.Or(want.blocked, "Error: trusted root is required when using new bundle format"))...)
			if !strings.HasSuffix(output, want.says) || strings.Contains(output, copied) != (want.root != "") {
				t.Errorf("exit %d:\n%s", code, output)
			}
			installs := want.root == root && want.env == nil
			if (code == 0) != installs || r.installed() != installs || strings.Contains(r.fetched(), releaseAsset) != installs {
				t.Errorf("exit %d, installed %v, and it fetched\n%s", code, r.installed(), r.fetched())
			}
			if installs && !strings.Contains(read(t, filepath.Join(r.root, "cosign-argv")), "--trusted-root\n") {
				t.Error("cosign ran without the copy")
			}
		})
	}
}

func TestInstallWithNoPinRefusesASignatureCosignRejects(t *testing.T) {
	r := newRelease(t)
	code, output := r.install("STUB_COSIGN_EXIT=1")
	if code == 0 || !strings.Contains(output, "the signature on SHA256SUMS of v"+testVersion+" does not verify") {
		t.Fatalf("exit %d: %s", code, output)
	}
	if r.installed() || strings.Contains(r.fetched(), releaseAsset) {
		t.Fatalf("it went on after the signature failed:\n%s", r.fetched())
	}
}

func TestInstallWithNoPinRefusesABinaryTheSignedSumsDoNotName(t *testing.T) {
	for name, sums := range map[string]string{
		"another binary": sumOf("a swapped binary") + "  " + releaseAsset + "\n",
		"no line":        sumOf(releaseBinary) + "  costroid-darwin-amd64\n",
		"a longer name":  sumOf(releaseBinary) + "  " + releaseAsset + ".sigstore.json\n",
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t)
			r.serve("SHA256SUMS", sums)
			if code, output := r.install(); code == 0 || r.installed() {
				t.Fatalf("exit %d: %s", code, output)
			}
		})
	}
}

func TestInstallWithNoPinRefusesARefThatIsNoReleaseCommit(t *testing.T) {
	for name, ref := range map[string]string{
		"a local action":    "",
		"a branch":          "main",
		"a tag name":        "v" + testVersion,
		"an untagged SHA":   strings.Repeat("ab", 20),
		"a non-release":     "a3eafe5698de9b4803b468854d29fb8bd709f100",
		"the tag object":    "0be99bdf73564b9c305bfd027dbf2f2d824f5272",
		"a shortened SHA":   releaseCommit[:12],
		"an upper-case SHA": strings.ToUpper(releaseCommit),
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t)
			code, output := r.install("COSTROID_ACTION_REF=" + ref)
			if code == 0 || !strings.Contains(output, "pin Costroid/costroid/action to the full commit SHA of a release tag") {
				t.Fatalf("exit %d: %s", code, output)
			}
			if r.fetched() != "" || r.installed() {
				t.Fatalf("it fetched:\n%s", r.fetched())
			}
			if _, err := os.Stat(filepath.Join(r.root, "cosign-argv")); !os.IsNotExist(err) {
				t.Fatal("cosign ran")
			}
		})
	}
}

func TestInstallWithNoPinTakesTheHigherOfTwoReleasesOnOneCommit(t *testing.T) {
	r := newRelease(t)
	tags := lsRemote + "1111111111111111111111111111111111111111\trefs/tags/v" + testVersion + "-rc.1\n" +
		releaseCommit + "\trefs/tags/v" + testVersion + "-rc.1^{}\n"
	if code, output := r.install("STUB_TAGS=" + tags); code != 0 {
		t.Fatalf("exit %d: %s", code, output)
	}
	if got := read(t, filepath.Join(r.root, "cosign-argv")); !strings.Contains(got, "@refs/tags/v"+testVersion+"\n") {
		t.Fatalf("cosign argv:\n%s", got)
	}
}

func TestInstallWithAPinNeverAsksGitOrCosign(t *testing.T) {
	r := newRelease(t)
	code, output := r.install("COSTROID_VERSION="+testVersion, "COSTROID_SHA256="+sumOf(releaseBinary))
	if code != 0 || !r.installed() {
		t.Fatalf("exit %d: %s", code, output)
	}
	for _, name := range []string{"git-argv", "cosign-argv"} {
		if _, err := os.Stat(filepath.Join(r.root, name)); !os.IsNotExist(err) {
			t.Errorf("%s ran", name)
		}
	}
}

// A pinned version that is no release ends on a line of costroid's own, not
// on curl's alone.
func TestInstallWithAPinNamesAVersionThatIsNoRelease(t *testing.T) {
	r := newRelease(t)
	if err := os.Remove(filepath.Join(r.files, releaseAsset)); err != nil {
		t.Fatal(err)
	}
	code, output := r.install("COSTROID_VERSION="+testVersion, "COSTROID_SHA256="+sumOf(releaseBinary))
	want := "costroid: could not download " + releaseAsset + " of v" + testVersion + " from https://github.com/Costroid/costroid/releases/download/v" + testVersion + "/, so nothing was installed: check that " + testVersion + " is a release of Costroid/costroid"
	if code != 1 || !strings.Contains(output, want) {
		t.Fatalf("exit %d, want 1 and %q: %s", code, want, output)
	}
	if r.installed() {
		t.Fatal("it installed a binary it could not download")
	}
}

func TestInstallRefusesHalfAPin(t *testing.T) {
	for name, env := range map[string][]string{
		"a version alone": {"COSTROID_VERSION=" + testVersion},
		"a sum alone":     {"COSTROID_SHA256=" + sumOf(releaseBinary)},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t)
			code, output := r.install(env...)
			if code == 0 || !strings.Contains(output, "set both version and sha256, or neither") {
				t.Fatalf("exit %d: %s", code, output)
			}
			if r.fetched() != "" || r.installed() {
				t.Fatalf("it fetched:\n%s", r.fetched())
			}
		})
	}
}

// The GitHub recipes leave the install to the action, so a repository needs
// no variable to name a release or its SHA-256.
func TestTheGitHubRecipesPinNoReleaseOfTheirOwn(t *testing.T) {
	for _, name := range []string{"github-claude-code.yml", "github-claude-code-action.yml", "github-codex.yml"} {
		source := read(t, filepath.Join(recipesDir, name))
		documents, err := parse([]byte(source))
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, job := range entries(field(documents[0], "jobs")) {
			for _, step := range sequence(field(job.value, "steps")) {
				if costroidStage(step) == "" {
					continue
				}
				found++
				with := field(step, "with")
				for _, input := range []string{"version", "sha256"} {
					if field(with, input) != nil {
						t.Errorf("%s: job %s passes %s", name, job.key.Value, input)
					}
				}
			}
		}
		if found == 0 {
			t.Errorf("%s uses no Costroid step", name)
		}
		if strings.Contains(source, "COSTROID_VERSION") || strings.Contains(source, "COSTROID_SHA256") {
			t.Errorf("%s still names a release variable", name)
		}
	}
}

// otherRelease is the commit of v1.2.2 in lsRemote, a release the action was
// not checked out at.
const otherRelease = "17ec021200c2e0c5dc11ac28fceb7fc834819518"

func actionPath(owner, ref string) string {
	return "GITHUB_ACTION_PATH=/home/runner/work/_actions/" + owner + "/" + ref + "/action"
}

func TestInstallWithNoPinFindsTheReleaseByTheActionsCheckoutPath(t *testing.T) {
	for name, env := range map[string][]string{
		"the path alone":       {"COSTROID_ACTION_REF=", actionPath("Costroid/costroid", releaseCommit)},
		"the ref alone":        {"COSTROID_ACTION_REF=" + releaseCommit},
		"both agreeing":        {"COSTROID_ACTION_REF=" + releaseCommit, actionPath("Costroid/costroid", releaseCommit)},
		"the path over a ref":  {"COSTROID_ACTION_REF=" + otherRelease, actionPath("Costroid/costroid", releaseCommit)},
		"another repository":   {"COSTROID_ACTION_REF=" + releaseCommit, actionPath("Costroid/costroid-action", otherRelease)},
		"a tag name in a path": {"COSTROID_ACTION_REF=" + releaseCommit, actionPath("Costroid/costroid", "v1.2.2")},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t)
			code, output := r.install(env...)
			if code != 0 || !r.installed() {
				t.Fatalf("exit %d: %s", code, output)
			}
			argv := read(t, filepath.Join(r.root, "cosign-argv"))
			for _, want := range []string{
				"@refs/tags/v" + testVersion + "\n",
				"--certificate-github-workflow-sha\n" + releaseCommit + "\n",
			} {
				if !strings.Contains(argv, want) {
					t.Errorf("cosign argv lacks %q:\n%s", want, argv)
				}
			}
		})
	}
}

func TestInstallWithNoPinRefusesWhenNeitherThePathNorTheRefNamesACommit(t *testing.T) {
	for name, path := range map[string]string{
		"another repository": actionPath("Costroid/costroid-action", releaseCommit),
		"a tag name":         actionPath("Costroid/costroid", "v"+testVersion),
		"a local action":     "GITHUB_ACTION_PATH=/home/runner/work/app/app/action",
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t)
			code, output := r.install("COSTROID_ACTION_REF=", path)
			if code == 0 || !strings.Contains(output, "the action's ref '' is not a commit SHA") {
				t.Fatalf("exit %d: %s", code, output)
			}
			if r.fetched() != "" || r.installed() {
				t.Fatalf("it fetched:\n%s", r.fetched())
			}
		})
	}
}
