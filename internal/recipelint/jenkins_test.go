package recipelint

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const jenkinsRecipe = "Jenkinsfile"

// jenkinsParts are the shipped pipeline's install script, without the
// indentation it has there, and each of its stages by name.
func jenkinsParts(t *testing.T) (source, install string, stages map[string]string) {
	t.Helper()
	source = read(t, filepath.Join(recipesDir, jenkinsRecipe))
	_, rest, _ := strings.Cut(source, "def installCostroid = '''\n")
	install, rest, found := strings.Cut(rest, "'''\n")
	if !found {
		t.Fatal("the pipeline has no install script")
	}
	install = regexp.MustCompile(`(?m)^  `).ReplaceAllString(install, "")
	stages = map[string]string{}
	for _, stage := range regexp.MustCompile(`(?m)^    stage\('`).Split(rest, -1)[1:] {
		name, body, _ := strings.Cut(stage, "'")
		stages[name] = body
	}
	if len(stages) != 3 {
		t.Fatalf("the pipeline has %d stages, want 3", len(stages))
	}
	return source, install, stages
}

// The install of the Jenkins pipeline is the GitLab template's, with the same
// pins: it writes beside the workspace, because an agent of Jenkins keeps its
// disk and need not run as root.
func TestJenkinsInstallsWhatTheGitLabTemplateDoes(t *testing.T) {
	_, gitlab := gitLabTemplate(t)
	source, install, _ := jenkinsParts(t)
	want := "set +x -eu\n" + strings.NewReplacer(
		`scratch=$(mktemp -d)`, `mkdir -p "$WORKSPACE_TMP/costroid-bin"`+"\n"+`scratch=$(mktemp -d "$WORKSPACE_TMP/install.XXXXXX")`,
		`"$scratch/costroid-linux-amd64" /usr/local/bin/costroid`, `"$scratch/costroid-linux-amd64" "$WORKSPACE_TMP/costroid-bin/costroid"`,
		`-n "${COSTROID_MIRROR}"`, `-n "${COSTROID_MIRROR:-}"`,
	).Replace(text(field(field(gitlab, ".costroid-install"), "before_script")))
	if strings.TrimSpace(install) != strings.TrimSpace(want) {
		t.Errorf("the pipeline installs by\n%s\nwant\n%s", install, want)
	}
	held := 0
	for _, holder := range []*yaml.Node{gitlab, field(gitlab, ".costroid-install"), field(gitlab, ".costroid-terraform"), field(gitlab, terragruntJob)} {
		for name, value := range mergeVariables(field(holder, "variables")) {
			if name != "COSTROID_COMMIT" && !strings.HasSuffix(name, "_VERSION") && !strings.HasSuffix(name, "_SHA256") {
				continue
			}
			held++
			if line := "    " + name + " = '" + value + "'\n"; strings.Count(source, line) != 1 {
				t.Errorf("the pipeline does not set %q once, as the GitLab template does", strings.TrimSpace(line))
			}
		}
	}
	if held != 11 {
		t.Errorf("held %d pins, want 11", held)
	}
}

// The credential of a team's cloud stands in the first stage, around the one
// step that plans, and the token that comments in the second. A fork reaches
// neither. No script is a string Groovy fills in, so a branch's name reaches a
// shell as a variable alone, and what one stage hands to the next is one
// directory, which the plan is never in.
func TestJenkinsCredentialAndTokenStandApart(t *testing.T) {
	source, _, stages := jenkinsParts(t)
	price, comment := stages["Price the change"], stages["Comment on the pull request"]
	_, around, _ := strings.Cut(price, "withCredentials([")
	planned, after, _ := strings.Cut(around, "\n          }\n")
	if strings.Count(source, "withCredentials(") != 1 || !strings.Contains(planned, " plan -input=false") || strings.Contains(planned, "costroid infra") || !strings.Contains(after, "costroid infra estimate") {
		t.Error("the credential reaches more than the step that plans")
	}
	if strings.Count(source, "credentials('") != 1 || !strings.Contains(comment, "COSTROID_TOKEN = credentials('costroid-token')") {
		t.Error("the token that comments stands outside the stage that comments")
	}
	for name, stage := range map[string]string{"price": price, "comment": comment} {
		if before, _, _ := strings.Cut(stage, "agent any"); !strings.Contains(before, "beforeAgent true") || !strings.Contains(before, "changeRequest()") || !strings.Contains(before, "!env.CHANGE_FORK") {
			t.Errorf("the stage that would %s runs for a fork, or for no pull request", name)
		}
	}
	if strings.Contains(source, `"""`) || regexp.MustCompile(`\bsh\s*\(?\s*"`).MatchString(source) {
		t.Error("a script is a string Groovy fills in")
	}
	if strings.Count(source, "stash name:") != 1 || !strings.Contains(price, "stash name: 'costroid-rows', includes: 'costroid-rows/**'") || strings.Contains(source, "archiveArtifacts") {
		t.Error("the pipeline keeps more than the priced rows")
	}
	if strings.Contains(planned, "costroid-rows") {
		t.Error("the step that holds the plan writes to what the pipeline keeps")
	}
	if strings.Contains(comment, "checkout") || strings.Contains(comment, "terraform") {
		t.Error("the stage that holds the token holds something of the branch")
	}
}
