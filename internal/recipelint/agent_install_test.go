package recipelint

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// agentScripts are the install scripts an agent needs after npm, run by their
// path: each copies the native binary of the runner's platform over a
// placeholder. An agent the map leaves out needs none.
var agentScripts = map[string]string{
	"@anthropic-ai/claude-code": `node "$(npm root --global)/@anthropic-ai/claude-code/install.cjs"`,
	"opencode-ai":               `node "$(npm root --global)/opencode-ai/postinstall.mjs"`,
}

var npmGlobalInstall = regexp.MustCompile(`npm install --global (.*)$`)

// TestEveryShippedFileInstallsTheAgentWithNoInstallScript reads each recipe and
// the listing's README. Every npm install of an agent runs with
// --ignore-scripts, so no package's install script runs, and an agent that
// needs its own script has it on the next line, run by its path.
func TestEveryShippedFileInstallsTheAgentWithNoInstallScript(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(recipesDir, "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, filepath.Join(marketplaceDir, "README.md"))
	installs := 0
	for _, file := range files {
		lines := strings.Split(read(t, file), "\n")
		for i, line := range lines {
			match := npmGlobalInstall.FindStringSubmatch(line)
			if match == nil {
				continue
			}
			installs++
			words := strings.Fields(match[1])
			if len(words) != 2 || words[0] != "--ignore-scripts" {
				t.Errorf("%s:%d installs with install scripts on: %s", file, i+1, strings.TrimSpace(line))
				continue
			}
			pkg := words[1][:strings.LastIndex(words[1], "@")]
			script, needs := agentScripts[pkg]
			next := ""
			if i+1 < len(lines) {
				next = strings.TrimPrefix(strings.TrimSpace(lines[i+1]), "- ")
			}
			if needs && next != script {
				t.Errorf("%s:%d installs %s and then runs %q, want %q", file, i+1, pkg, next, script)
			}
		}
	}
	if installs < 10 {
		t.Errorf("%d installs read, fewer than the recipes hold", installs)
	}
}
