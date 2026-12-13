package deploy

import (
	"encoding/base64"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const attestAction = "actions/attest-build-provenance@"

// TestOnlyTheBuildsProvenanceJobCanSignProvenance holds build.yml to one job
// with an OIDC token. That job waits for both build jobs, checks out nothing,
// downloads nothing, runs only the attest action besides decoding the digests,
// and attests the digests the build jobs hand out. No job of release.yml
// attests, so every provenance a release carries names build.yml.
func TestOnlyTheBuildsProvenanceJobCanSignProvenance(t *testing.T) {
	for _, job := range workflowJobs(t, buildWorkflow) {
		holds := job.permissions["id-token"] == "write"
		if holds != (job.name == "provenance") {
			t.Errorf("build.yml's %s job holds id-token: %q", job.name, job.permissions["id-token"])
		}
	}
	provenance := buildJob(t, "provenance")
	if !slices.Equal(provenance.needs, []string{"binaries", "image"}) {
		t.Errorf("the provenance job waits for %v, want binaries and image", provenance.needs)
	}
	var subjects []string
	for _, step := range provenance.steps {
		switch {
		case strings.HasPrefix(step.Uses, attestAction):
			subjects = append(subjects, step.With["subject-checksums"]+step.With["subject-digest"])
		case step.Uses != "":
			t.Errorf("the provenance job uses %s", step.Uses)
		case step.Run != `base64 -d <<<"$FILES" >"$RUNNER_TEMP/subjects"`:
			t.Errorf("the provenance job runs %q", step.Run)
		}
	}
	want := []string{"${{ runner.temp }}/subjects", "${{ needs.image.outputs.digest }}"}
	if !slices.Equal(subjects, want) {
		t.Errorf("the provenance job attests %v, want %v", subjects, want)
	}
	if !strings.Contains(string(read(t, filepath.Join(workflows, buildWorkflow))), "FILES: ${{ needs.binaries.outputs.files }}\n") {
		t.Error("the provenance job does not read the digests from the binaries job's output")
	}

	for _, job := range releaseJobs(t) {
		for _, step := range job.steps {
			if strings.HasPrefix(step.Uses, attestAction) {
				t.Errorf("release.yml's %s job attests provenance, which only %s does", job.name, buildWorkflow)
			}
		}
		if job.permissions["attestations"] == "write" && job.uses == "" {
			t.Errorf("release.yml's %s job may write attestations", job.name)
		}
	}
}

// TestTheReleaseAndTheDryRunCallTheSameBuild holds release.yml to calling
// build.yml with the image pushed, and the dry run to calling it with nothing
// pushed and to no step that signs, tags or publishes.
func TestTheReleaseAndTheDryRunCallTheSameBuild(t *testing.T) {
	for name, push := range map[string]string{"release.yml": "true", "release-dry-run.yml": "false"} {
		calls := 0
		for _, job := range workflowJobs(t, name) {
			if job.uses == "" {
				continue
			}
			calls++
			if job.uses != "./.github/workflows/"+buildWorkflow || job.with["push"] != push {
				t.Errorf("%s's %s job calls %s with push %q, want %s with push %s", name, job.name, job.uses, job.with["push"], buildWorkflow, push)
			}
		}
		if calls != 1 {
			t.Errorf("%s calls %d workflows, want one", name, calls)
		}
	}
	dryRun := string(read(t, filepath.Join(workflows, "release-dry-run.yml")))
	for _, publishing := range []string{"cosign sign", "gh release", "imagetools create", "docker/login-action", "git tag", "git push"} {
		if strings.Contains(dryRun, publishing) {
			t.Errorf("the dry run runs %q", publishing)
		}
	}
}

// TestTheBuildReadsNoCache holds the release build to a Go build and an image
// build that read no cache another run wrote.
func TestTheBuildReadsNoCache(t *testing.T) {
	goSetups := 0
	for _, step := range buildJob(t, "binaries").steps {
		if strings.HasPrefix(step.Uses, "actions/setup-go@") {
			goSetups++
			if step.With["cache"] != "false" {
				t.Errorf("setup-go in the binaries job reads cache %q", step.With["cache"])
			}
		}
	}
	if goSetups != 1 {
		t.Errorf("the binaries job sets Go up %d times", goSetups)
	}
	for _, step := range buildJob(t, "image").steps {
		for _, input := range []string{"cache-from", "cache-to", "no-cache-filters"} {
			if value, ok := step.With[input]; ok {
				t.Errorf("the image job's %s sets %s: %q", step.Uses, input, value)
			}
		}
	}
}

// TestTheSignJobSignsOnlyWhatTheBuildAttested runs the sign job's check of the
// files it downloads against the digests the build attested. The check runs
// before cosign signs, passes only when every file has its attested digest,
// and refuses a changed file, a missing file and a file the build did not
// attest.
func TestTheSignJobSignsOnlyWhatTheBuildAttested(t *testing.T) {
	var sign releaseJob
	for _, job := range releaseJobs(t) {
		if job.name == "sign" {
			sign = job
		}
	}
	hold := stepRunning(t, sign, "sha256sum --check")
	if hold.WorkingDirectory != "dist" {
		t.Errorf("the check runs in %q, not dist", hold.WorkingDirectory)
	}
	for i, step := range sign.steps {
		if strings.Contains(step.Run, "cosign sign-blob") && !slices.ContainsFunc(sign.steps[:i], func(s releaseStep) bool { return s.Run == hold.Run }) {
			t.Error("cosign signs before the files are held to the attested digests")
		}
	}

	built := map[string]string{"costroid-linux-amd64": "binary", "costroid.spdx.json": "sbom", "NOTICE": "notice"}
	var sums strings.Builder
	for _, name := range slices.Sorted(maps.Keys(built)) {
		sums.WriteString(sumOf([]byte(built[name])) + "  " + name + "\n")
	}
	built["SHA256SUMS"] = sums.String()
	files := base64.StdEncoding.EncodeToString([]byte(sums.String() + sumOf([]byte(sums.String())) + "  SHA256SUMS\n"))

	for name, check := range map[string]struct {
		change  func(dist string)
		refusal string
	}{
		"the files the build attested": {func(string) {}, ""},
		"a changed binary": {func(dist string) { write(t, filepath.Join(dist, "costroid-linux-amd64"), []byte("another binary")) },
			"::error::the files in dist are not the files the build attested, so nothing is signed"},
		"a missing notice": {func(dist string) { remove(t, filepath.Join(dist, "NOTICE")) },
			"::error::the files in dist are not the files the build attested, so nothing is signed"},
		"a file the build did not attest": {func(dist string) { write(t, filepath.Join(dist, "costroid-extra"), []byte("extra")) },
			"::error::dist holds files the build did not attest, so nothing is signed: costroid-extra"},
	} {
		t.Run(name, func(t *testing.T) {
			work := t.TempDir()
			dist := filepath.Join(work, "dist")
			for _, dir := range []string{dist, filepath.Join(work, "runner")} {
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for name, body := range built {
				write(t, filepath.Join(dist, name), []byte(body))
			}
			check.change(dist)
			code, output := runStepFor(t, hold, dist, append(os.Environ(),
				"FILES="+files, "RUNNER_TEMP="+filepath.Join(work, "runner")))
			if check.refusal == "" {
				if code != 0 {
					t.Fatalf("exit %d: %s", code, output)
				}
			} else if code == 0 || !strings.Contains(output, check.refusal) {
				t.Fatalf("exit %d, want the refusal %q: %s", code, check.refusal, output)
			}
		})
	}
}

func remove(t *testing.T, name string) {
	t.Helper()
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
}
