package main

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	costroid "github.com/Costroid/costroid"
)

// installLines are the lines of doctor's table that say what an install of
// Costroid reaches.
func installLines(stdout string) []string {
	var lines []string
	for line := range strings.SplitSeq(stdout, "\n") {
		if strings.Contains(line, "installing Costroid downloads from") || strings.Contains(line, "names the mirror") {
			lines = append(lines, line)
		}
	}
	return lines
}

// TestDoctorNamesTheHostsAnInstallReaches runs doctor on what init writes for
// each host, then with a mirror named in the workflow's step or the
// template. Each time it prints one ok line: the hosts an
// install downloads from, or where a mirror is named and which steps name none.
// It reads the files and sends no request. A repository whose files install
// no Costroid gets no such line.
func TestDoctorNamesTheHostsAnInstallReaches(t *testing.T) {
	const (
		hosts  = "github.com, release-assets.githubusercontent.com and tuf-repo-cdn.sigstore.dev"
		docs   = "https://docs.costroid.com/mirror shows how to use a mirror where a network blocks them"
		mirror = "https://mirror.example.com/costroid"
	)
	run := func(t *testing.T, root string) []string {
		t.Helper()
		host := ghHost("ANTHROPIC_API_KEY\n", "").host()
		var requests atomic.Int64
		host.client = &http.Client{Transport: refusingTransport{&requests}}
		var stdout, stderr bytes.Buffer
		if code := doctor(context.Background(), root, releaseBuild, host, nil, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d:\n%s%s", code, stdout.String(), stderr.String())
		}
		if sent := requests.Load(); sent != 0 {
			t.Errorf("doctor sent %d requests", sent)
		}
		return installLines(stdout.String())
	}
	initIn := func(t *testing.T, host string) string {
		t.Helper()
		agent := "claude"
		if host == azureHost {
			agent = noAgent
		}
		root := t.TempDir()
		if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, host, "--agent", agent); code != 0 {
			t.Fatalf("init exited %d: %s", code, stderr)
		}
		return root
	}
	for _, c := range []struct {
		name   string
		host   string
		change func(t *testing.T, root string)
		want   string
	}{
		{name: "GitHub", host: "github", want: "installing Costroid downloads from " + hosts + ": " + docs},
		{name: "GitHub with a mirror on the agent's step", host: "github", change: func(t *testing.T, root string) {
			path := filepath.Join(root, ".github/workflows/costroid.yml")
			writeFile(t, path, strings.Replace(readFile(t, path), "          stage: run\n", "          stage: run\n          mirror: "+mirror+"\n", 1))
		}},
		{name: "GitLab", host: "gitlab", want: "installing Costroid downloads from " + hosts + ", unless a CI/CD variable sets COSTROID_MIRROR, which doctor cannot read: " + docs},
		{name: "Azure DevOps", host: "azure", want: "installing Costroid downloads from " + hosts + ": " + docs},
		{name: "Azure DevOps with a mirror", host: "azure", change: func(t *testing.T, root string) {
			path := filepath.Join(root, ".azuredevops/costroid.yml")
			writeFile(t, path, strings.Replace(readFile(t, path), `  COSTROID_MIRROR: ""`, "  COSTROID_MIRROR: "+mirror, 1))
		}},
		{name: "GitLab with a mirror", host: "gitlab", change: func(t *testing.T, root string) {
			path := filepath.Join(root, ".gitlab/costroid.yml")
			writeFile(t, path, strings.Replace(readFile(t, path), `  COSTROID_MIRROR: ""`, "  COSTROID_MIRROR: "+mirror, 1))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := initIn(t, c.host)
			want := c.want
			if c.change != nil {
				c.change(t, root)
				want = mirrorLine(t, root, c.host, hosts, mirror)
			}
			if got := run(t, root); len(got) != 1 || got[0] != "ok: "+want {
				t.Errorf("doctor printed\n%s\nwant the one line\nok: %s", strings.Join(got, "\n"), want)
			}
		})
	}

	t.Run("no install", func(t *testing.T) {
		root := doctorRepository(t, map[string]string{".github/workflows/test.yml": "on: push\njobs:\n  test:\n    runs-on: ubuntu-24.04\n    steps:\n      - run: make test\n"})
		if got := run(t, root); len(got) != 0 {
			t.Errorf("doctor said what an install reaches in a repository that installs none:\n%s", strings.Join(got, "\n"))
		}
	})
}

// mirrorLine is the line doctor prints for a repository whose files name the
// mirror: off GitHub where the template names it, and on GitHub the agent's
// step that names it and each other step of Costroid's action, which names
// none.
func mirrorLine(t *testing.T, root, host, hosts, mirror string) string {
	t.Helper()
	if host != githubHost {
		return initOut[host] + ":" + lineNumber(t, filepath.Join(root, initOut[host]), "  COSTROID_MIRROR: ") + " names the mirror " + mirror
	}
	path := ".github/workflows/costroid.yml"
	source := readFile(t, filepath.Join(root, path))
	var steps []int
	named := -1
	for index, line := range strings.Split(source, "\n") {
		if strings.Contains(line, "uses: Costroid/costroid/action@") {
			steps = append(steps, index+1)
		}
		if strings.TrimSpace(line) == "mirror: "+mirror && len(steps) > 0 {
			named = steps[len(steps)-1]
		}
	}
	var unnamed []string
	for _, step := range steps {
		if step != named {
			unnamed = append(unnamed, path+":"+strconv.Itoa(step))
		}
	}
	if named < 0 || len(unnamed) == 0 {
		t.Fatalf("the workflow holds no step that names the mirror and another that does not:\n%s", source)
	}
	verb := " names none, so it downloads from "
	if len(unnamed) > 1 {
		verb = " name none, so they download from "
	}
	return path + ":" + strconv.Itoa(named) + " names the mirror " + mirror + ", and " + joinNames(unnamed) + verb + hosts
}

// lineNumber is the number of the first line of a file that starts with prefix.
func lineNumber(t *testing.T, path, prefix string) string {
	t.Helper()
	for index, line := range strings.Split(readFile(t, path), "\n") {
		if strings.HasPrefix(line, prefix) {
			return strconv.Itoa(index + 1)
		}
	}
	t.Fatalf("%s has no line that starts %q", path, prefix)
	return ""
}
