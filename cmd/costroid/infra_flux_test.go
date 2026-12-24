package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fluxTools puts a kubectl and a helm on an otherwise empty PATH. The first
// prints the one file beside the cluster, and the second a Deployment or, for a
// chart named closed, an error.
func fluxTools(t *testing.T, root string) {
	t.Helper()
	bin := t.TempDir()
	for name, lines := range map[string]string{
		"kubectl": "while IFS= read -r line; do echo \"$line\"; done <" + filepath.Join(root, "clusters", "live", "shop.yaml"),
		"helm": `case "$*" in *closed*) echo "Error: 401 Unauthorized" >&2; exit 1;; esac
echo "in the values" >&2
echo "kind: Deployment"; echo "metadata: {name: $2}"`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+lines+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
}

func fluxShop(chart string) string {
	return "apiVersion: source.toolkit.fluxcd.io/v1\nkind: HelmRepository\nmetadata: {name: charts, namespace: web}\nspec: {url: \"https://charts.example.com\"}\n---\n" +
		"apiVersion: helm.toolkit.fluxcd.io/v2\nkind: HelmRelease\nmetadata: {name: shop, namespace: web}\nspec: {chart: {spec: {chart: " + chart + ", sourceRef: {kind: HelmRepository, name: charts}}}}\n"
}

// TestFluxPrintsManifestsAndNothingElse runs the command from the repository and
// from a directory of it. What helm says where it succeeds is no part of a log.
func TestFluxPrintsManifestsAndNothingElse(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".git", "config"), "")
	writeFile(t, filepath.Join(root, "clusters", "live", "shop.yaml"), fluxShop("shop"))
	fluxTools(t, root)
	want := "---\nkind: Deployment\nmetadata: {name: shop, namespace: web}\n"
	for from, directory := range map[string]string{root: "clusters/live", filepath.Join(root, "clusters"): "./live/"} {
		t.Chdir(from)
		code, stdout, stderr := execute(t, "infra", "flux", directory)
		if code != 0 || stdout != want || stderr != "" {
			t.Errorf("%s: exit %d, %q, %q, want %q", directory, code, stdout, stderr, want)
		}
	}
	t.Chdir(root)
	code, stdout, stderr := execute(t, "infra", "flux", "--skip", "web/shop", "clusters/live")
	if code != 0 || !strings.Contains(stdout, "kind: HelmRelease\n") || stderr != "costroid: note: HelmRelease web/shop is left out: --skip names it\n" {
		t.Errorf("--skip: exit %d, %q, %q", code, stdout, stderr)
	}
}

func TestFluxSaysWhatItCannotRender(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "clusters", "live", "shop.yaml"), fluxShop("closed"))
	fluxTools(t, root)
	t.Chdir(root)
	for name, c := range map[string]struct {
		args []string
		code int
		says string
	}{
		"no directory":           {nil, 2, "costroid: infra flux takes the directory that Flux syncs a cluster from, such as clusters/production\n"},
		"two directories":        {[]string{"clusters", "clusters/live"}, 2, "costroid: infra flux takes the directory"},
		"one that is not there":  {[]string{"clusters/gone"}, 125, "costroid: clusters/gone is no directory\n"},
		"a chart with a sign-in": {[]string{"clusters/live"}, 125, "costroid: HelmRelease web/shop could not be rendered: helm template failed: Error: 401 Unauthorized\n"},
	} {
		code, stdout, stderr := execute(t, append([]string{"infra", "flux"}, c.args...)...)
		if code != c.code || stdout != "" || !strings.HasPrefix(stderr, c.says) {
			t.Errorf("%s: exit %d, %q, %q, want %d and %q", name, code, stdout, stderr, c.code, c.says)
		}
	}
	t.Setenv("PATH", t.TempDir())
	if code, _, stderr := execute(t, "infra", "flux", "clusters/live"); code != 125 || !strings.HasPrefix(stderr, "costroid: clusters/live could not be built: kubectl is not installed here\n") {
		t.Errorf("with no kubectl: exit %d, %q", code, stderr)
	}
}
