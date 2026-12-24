package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHelmfilePrintsManifestsAndNothingElse runs the command with a helmfile that
// calls helm twice, as the real one does. This program answers the calls.
func TestHelmfilePrintsManifestsAndNothingElse(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(root, ".git", "config"), "")
	writeFile(t, filepath.Join(root, "deploy", "secrets.yaml"), "password: ENC[AES256_GCM,data:a]\n")
	for name, lines := range map[string]string{
		"helmfile": `case "$*" in *"--file deploy.yaml --environment live"*) ;; *) echo "err: $*" >&2; exit 1 ;; esac
helm template shop ./shop --namespace web --set "$(helm secrets decrypt secrets.yaml)"`,
		"helm": `echo "in the values" >&2; echo "kind: Deployment"; echo "metadata: {name: $2}"; echo "spec: {template: {metadata: {annotations: {set: '$7'}}}}"`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+lines+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Chdir(filepath.Join(root, "deploy"))
	code, stdout, stderr := execute(t, "infra", "helmfile", "--file", "deploy.yaml", "--environment", "live")
	want := "---\nkind: Deployment\nmetadata: {name: shop, namespace: web, annotations: {costroid.com/values-not-read: '{\"kind\":\"HelmfileRelease\",\"namespace\":\"web\",\"name\":\"shop\",\"values_from\":[{\"type\":\"encrypted_file\"}]}'}}\nspec: {template: {metadata: {annotations: {set: 'password: not-read'}}}}\n---\napiVersion: helmfile.costroid.com/v1\nkind: HelmfileRelease\n"
	says := "costroid: note: secrets.yaml is encrypted: no value in it is read\ncostroid: note: release web/shop takes an encrypted value: it is rendered without it\n"
	if code != 0 || !strings.HasPrefix(stdout, want) || stderr != says {
		t.Errorf("exit %d, %q, %q", code, stdout, stderr)
	}
	for name, c := range map[string]struct {
		args []string
		code int
		says string
	}{
		"another environment": {[]string{"--environment", "qa"}, 125, "costroid: helmfile failed: err: --quiet --no-color --environment qa template\n"},
		"an argument":         {[]string{"live"}, 2, "costroid: infra helmfile takes no argument beside its flags, so not live\n"},
		"a selector":          {[]string{"--skip", "a,name!=b"}, 2, "costroid: "},
	} {
		if code, stdout, stderr := execute(t, append([]string{"infra", "helmfile"}, c.args...)...); code != c.code || stdout != "" || !strings.HasPrefix(stderr, c.says) {
			t.Errorf("%s: exit %d, %q, %q, want %d and %q", name, code, stdout, stderr, c.code, c.says)
		}
	}
}
