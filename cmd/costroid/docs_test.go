package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/Costroid/costroid/internal/cli"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
	catalogdata "github.com/Costroid/costroid/catalog"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"go.yaml.in/yaml/v3"
)

// recipePin is the release a recipe pins Costroid's action to, from the
// comment beside the commit.
var recipePin = regexp.MustCompile(regexp.QuoteMeta(costroidActionPath) + `@[0-9a-f]{40} # v(\S+)`)

// pinnedRelease is the one release every GitHub recipe pins.
func pinnedRelease(t *testing.T) string {
	t.Helper()
	pins := map[string]bool{}
	for _, file := range readerFiles(t, "recipes") {
		for _, match := range recipePin.FindAllStringSubmatch(readFile(t, file), -1) {
			pins[match[1]] = true
		}
	}
	if len(pins) != 1 {
		t.Fatalf("the recipes pin %d releases, want 1: %v", len(pins), pins)
	}
	var pin string
	for release := range pins {
		pin = release
	}
	return pin
}

// readerFiles lists every file a reader opens under dir, a directory of the
// repository, with its path from cmd/costroid.
func readerFiles(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(filepath.Join(repositoryRoot, dir), func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("%s holds no file", dir)
	}
	return files
}

// readerPages are the README, every page of docs/ and every recipe: what a
// reader is told.
func readerPages(t *testing.T) []string {
	t.Helper()
	return slices.Concat([]string{filepath.Join(repositoryRoot, "README.md")}, readerFiles(t, "docs"), readerFiles(t, "recipes"))
}

// commentBreak is a line break inside a YAML comment, or any run of white
// space, so a sentence reads the same however it wraps.
var commentBreak = regexp.MustCompile(`\s*\n\s*(?:#\s*)?|\s+`)

// featureLacks are the sentences that say the release a reader runs lacks a
// feature: a release after the pinned one, or none yet.
func featureLacks(pin string) *regexp.Regexp {
	return regexp.MustCompile("(?i)release after `?v?" + regexp.QuoteMeta(pin) + "|in no release yet")
}

// TestNoPageSaysTheCurrentReleaseLacksAFeature fails on a sentence that sends
// a reader to a release after the one the recipes pin, or says a feature is in
// no release yet. A release pin rewrites the number inside such a sentence, so
// it would stay false across releases. The one sentence it passes is the mark
// internal/docstest holds a part of main to, which names the pinned release or
// the latest one CHANGELOG.md describes, whose pin is still to come: that pin
// refuses the mark of an earlier release, so a release removes it.
func TestNoPageSaysTheCurrentReleaseLacksAFeature(t *testing.T) {
	pin := pinnedRelease(t)
	lacks := featureLacks(pin)
	mark := regexp.MustCompile("In no release yet: this is on `main`, after (" + regexp.QuoteMeta(pin) + "|" + regexp.QuoteMeta(describedRelease(t)) + `)\.`)
	for _, page := range readerPages(t) {
		text := mark.ReplaceAllString(commentBreak.ReplaceAllString(readFile(t, page), " "), "")
		for _, found := range lacks.FindAllString(text, -1) {
			t.Errorf("%s says %q, and the recipes pin that release", strings.TrimPrefix(page, repositoryRoot+"/"), found)
		}
	}
}

// describedRelease is the version of the first release CHANGELOG.md describes.
func describedRelease(t *testing.T) string {
	t.Helper()
	found := regexp.MustCompile(`(?m)^## ([0-9][0-9A-Za-z.-]*) \(`).FindStringSubmatch(readFile(t, filepath.Join(repositoryRoot, "CHANGELOG.md")))
	if found == nil {
		t.Fatal("CHANGELOG.md describes no release")
	}
	return found[1]
}

func TestFeatureLacksReadsAWrappedComment(t *testing.T) {
	text := commentBreak.ReplaceAllString("# It needs a Costroid release\n# after 1.0.0-alpha.9, which has none.\n`--x` is in no release yet.\nA release after 1.0.0-alpha.90.\n", " ")
	got := featureLacks("1.0.0-alpha.9").FindAllString(text, -1)
	if want := []string{"release after 1.0.0-alpha.9", "in no release yet", "release after 1.0.0-alpha.9"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// contractCitation is a version of the row or the tag set a page names, as
// focus-row/v0.5 or tags/v0.4. A git ref such as refs/tags/v1.0.0 is not one.
var contractCitation = regexp.MustCompile(`(refs/)?((?:focus-row|tags)/v[0-9]+\.[0-9]+)\b`)

// historyWords open or mark a sentence that names a past version as history.
var historyWords = regexp.MustCompile(`\b(?:[Uu]p to|[Bb]efore|[Ee]arlier|[Uu]ntil)\b`)

// sentenceEnd ends a sentence of prose, or a table cell.
var sentenceEnd = regexp.MustCompile(`\.\s|\n\n|\|`)

// staleCitations lists each contract version text names that export sends by
// no integration contract, outside a sentence that names it as history.
func staleCitations(text string, sent []string) []string {
	var stale []string
	for _, match := range contractCitation.FindAllStringSubmatchIndex(text, -1) {
		if match[2] >= 0 {
			continue
		}
		version := text[match[4]:match[5]]
		if slices.Contains(sent, version) {
			continue
		}
		start := 0
		if ends := sentenceEnd.FindAllStringIndex(text[:match[0]], -1); len(ends) > 0 {
			start = ends[len(ends)-1][1]
		}
		end := len(text)
		if next := sentenceEnd.FindStringIndex(text[match[1]:]); next != nil {
			end = match[1] + next[0]
		}
		if !historyWords.MatchString(text[start:end]) {
			stale = append(stale, version)
		}
	}
	return stale
}

// TestDocsCiteTheRowContractTheCodeSends holds every focus-row and tags
// version the README and the docs name to one export sends by, read from the
// code's own contracts, or to the one run and ingest-run write, which
// TestAWorkloadReachesEveryRow holds their rows to. A sentence may name another
// as history.
func TestDocsCiteTheRowContractTheCodeSends(t *testing.T) {
	// infra estimate writes the same contracts, estimate.RowContract and
	// estimate.TagSet.
	sent := []string{writtenRowContract, writtenTagSet, estimate.RowContract, estimate.TagSet}
	for _, version := range exportContracts {
		sent = append(sent, version.FocusRow, version.TagSet)
	}
	cited := 0
	for _, page := range slices.Concat([]string{filepath.Join(repositoryRoot, "README.md")}, readerFiles(t, "docs")) {
		text := readFile(t, page)
		cited += len(contractCitation.FindAllString(text, -1))
		for _, version := range staleCitations(text, sent) {
			t.Errorf("%s names %s, and export sends %v", strings.TrimPrefix(page, repositoryRoot+"/"), version, sent)
		}
	}
	if cited == 0 {
		t.Fatal("no page names a row contract")
	}
	page := readFile(t, filepath.Join(repositoryRoot, "docs", "export.md"))
	_, contract, found := strings.Cut(page, "\n### The row contract\n")
	if !found {
		t.Fatal("docs/export.md has no section The row contract")
	}
	contract, _, _ = strings.Cut(contract, "\n#")
	for _, version := range exportContracts {
		row := "| `integration/v" + version.Version + "` | `" + version.FocusRow + "` | `" + version.TagSet + "` |"
		if !strings.Contains(contract, row) {
			t.Errorf("docs/export.md's row contract lacks the line %q", row)
		}
	}
}

func TestStaleCitationsSkipsHistoryAndGitRefs(t *testing.T) {
	text := "Rows are `focus-row/v0.5`. Up to 1.0.0-alpha.20 they were `focus-row/v0.4`.\n" +
		"| `tags/v0.3` | old |\n" +
		"See refs/tags/v1.0 and `tags/v0.4` and `tags/v0.3`.\n"
	got := staleCitations(text, []string{"focus-row/v0.5", "tags/v0.4"})
	if want := []string{"tags/v0.3", "tags/v0.3"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestReaderPagesIncludeTheRecipes(t *testing.T) {
	pages := readerPages(t)
	for _, want := range []string{"README.md", "docs/install.md", "recipes/github-opencode.yml"} {
		if !slices.Contains(pages, filepath.Join(repositoryRoot, filepath.FromSlash(want))) {
			t.Errorf("the pages read lack %s", want)
		}
	}
}

// flagName is a long flag as help text and the docs write it.
var flagName = regexp.MustCompile(`--[a-z][a-z0-9-]*[a-z0-9]`)

// TestDocsNameEveryFlagTheHelpNames holds the docs to each command's help:
// every flag the help names, the README or a page of docs/ names as well.
func TestDocsNameEveryFlagTheHelpNames(t *testing.T) {
	named := map[string]bool{}
	for _, page := range slices.Concat([]string{filepath.Join(repositoryRoot, "README.md")}, readerFiles(t, "docs")) {
		for _, flag := range flagName.FindAllString(readFile(t, page), -1) {
			named[flag] = true
		}
	}
	checked := 0
	for _, c := range commands {
		flags := flagName.FindAllString(c.help, -1)
		slices.Sort(flags)
		for _, flag := range slices.Compact(flags) {
			checked++
			if !named[flag] {
				t.Errorf("costroid %s --help names %s, and no page does", c.name, flag)
			}
		}
	}
	if checked < 50 {
		t.Fatalf("read %d flags from the help, too few to be every command's", checked)
	}
}

// readmeSection is the text under a level-two heading of the README, up to
// the next one.
func readmeSection(t *testing.T, heading string) string {
	t.Helper()
	_, section, found := strings.Cut(readFile(t, filepath.Join(repositoryRoot, "README.md")), "\n## "+heading+"\n")
	if !found {
		t.Fatalf("README.md has no section %q", heading)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	return section
}

// readmeCommands are the lines of the first shell block under a heading of
// the README, each without its comment.
func readmeCommands(t *testing.T, heading string) []string {
	t.Helper()
	block := markdownShell.FindStringSubmatch(readmeSection(t, heading))
	if block == nil {
		t.Fatalf("the README's section %q has no shell block", heading)
	}
	var commands []string
	for line := range strings.SplitSeq(strings.TrimSuffix(block[1], "\n"), "\n") {
		command, _, _ := strings.Cut(line, "#")
		commands = append(commands, strings.TrimSpace(command))
	}
	return commands
}

// noKeyNoSettings empties the provider keys and keeps git from the settings
// of the machine the test runs on.
func noKeyNoSettings(t *testing.T) {
	t.Helper()
	for _, key := range []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GITHUB_TOKEN", "GH_TOKEN"} {
		t.Setenv(key, "")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
}

// runsCostroid finds a shell line that starts the costroid binary.
var runsCostroid = regexp.MustCompile(`(?m)(?:^|[\s;&|(])costroid\s`)

// TestReadmeInstallsBeforeItRunsCostroid holds the README's order: nothing
// above the end of its Install section runs costroid, in a shell block or in
// a command quoted in a sentence, and the block that installs it stands above
// the first block that runs it.
func TestReadmeInstallsBeforeItRunsCostroid(t *testing.T) {
	readme := readFile(t, filepath.Join(repositoryRoot, "README.md"))
	above, section, found := strings.Cut(readme, "\n## Install\n")
	if !found {
		t.Fatal("README.md has no section Install")
	}
	install := markdownShell.FindStringSubmatchIndex(section)
	if install == nil || strings.Contains(section[:install[0]], "\n## ") {
		t.Fatal("the README's Install section has no shell block")
	}
	if block := section[install[2]:install[3]]; !strings.Contains(block, "\nsh costroid-install.sh\n") {
		t.Errorf("the Install block does not run the install script:\n%s", block)
	}
	installed := len(readme) - len(section) + install[1]
	for _, block := range markdownShell.FindAllStringSubmatch(readme[:installed], -1) {
		if runsCostroid.MatchString(block[1]) {
			t.Errorf("a block above the end of Install runs costroid, which is not installed yet:\n%s", block[1])
		}
	}
	for _, span := range regexp.MustCompile("`costroid [^`]+`").FindAllString(above, -1) {
		t.Errorf("a sentence above Install names the command %s, which is not installed yet", span)
	}
	if !runsCostroid.MatchString(readme[installed:]) {
		t.Fatal("nothing under the Install block runs costroid")
	}
}

// TestReadmeFirstCommandsRunWithNoKey runs each command of the README's first
// block as a reader would after the install, with no key and in no
// repository, then the one command under it, init --pr: as it stands beside
// stubs of gh and git, and without --pr, where it writes the workflow alone,
// in a new git repository with no remote.
func TestReadmeFirstCommandsRunWithNoKey(t *testing.T) {
	first := readmeCommands(t, "First commands")
	block := readmeCommands(t, "Try it on a pull request")
	if len(block) != 1 || !strings.HasSuffix(block[0], " --pr") {
		t.Fatalf("the block under the first commands holds %q, want one init command that ends in --pr", block)
	}
	workflow := strings.TrimSuffix(block[0], " --pr")
	noKeyNoSettings(t)
	t.Chdir(t.TempDir())
	if _, err := locateRepository(); !errors.Is(err, errNoRepository) {
		t.Fatalf("the test's directory is in a repository, so it cannot show the commands need none: %v", err)
	}
	if first[0] != "costroid demo" {
		t.Errorf("the first command is %q, want costroid demo", first[0])
	}
	for _, command := range first {
		args := strings.Fields(command)
		if len(args) == 0 || args[0] != "costroid" {
			t.Fatalf("the block holds %q, which is not a costroid command", command)
		}
		if code, _, stderr := execute(t, args[1:]...); code != 0 {
			t.Errorf("%s exited %d: %s", command, code, stderr)
		}
	}

	args := strings.Fields(workflow)
	if len(args) < 2 || args[0] != "costroid" || args[1] != "init" {
		t.Fatalf("the block under the first commands opens with %q, not costroid init", workflow)
	}
	root := t.TempDir()
	runGit(t, root, "init", "--quiet")
	t.Chdir(root)
	var stdout, stderr bytes.Buffer
	if code := initRepository(locateRepository, releaseBuild, costroid.Recipes, testPR, args[2:], &stdout, &stderr); code != 0 {
		t.Fatalf("%s exited %d in a new repository with no remote: %s", workflow, code, stderr.String())
	}
	for _, name := range []string{filepath.Join(".github", "workflows", "costroid.yml"), "costroid.yml"} {
		if _, err := os.Stat(name); err != nil {
			t.Errorf("%s did not write %s: %v", workflow, name, err)
		}
	}

	installFakes(t)
	t.Setenv("TEST_AGENT_KEY", "sk-ant-test-0123456789")
	if code, output := runPR(t, t.TempDir(), testPR, append(strings.Fields(block[0])[2:], "--key-env", "TEST_AGENT_KEY")...); code != 0 || !strings.Contains(output, "costroid: the run posted its comment at "+fakeComment+"\n") {
		t.Errorf("%s exited %d and does not print the comment's address:\n%s", block[0], code, output)
	}
}

// TestReadmeExistingWorkflowBlockRunsOnAClaudeCodeActionWorkflow runs the
// block the README gives a team that already runs claude-code-action, in a
// repository that holds such a workflow: lint judges it, init finds it and
// prints a patch, and git applies the patch.
func TestReadmeExistingWorkflowBlockRunsOnAClaudeCodeActionWorkflow(t *testing.T) {
	commands := readmeCommands(t, "Add it to the workflow you have")
	if want := []string{"costroid lint", "costroid init github > costroid.patch", "git apply costroid.patch"}; !slices.Equal(commands, want) {
		t.Fatalf("the block runs %q, and this test runs %q", commands, want)
	}
	noKeyNoSettings(t)
	root := t.TempDir()
	runGit(t, root, "init", "--quiet")
	workflow := filepath.Join(root, ".github", "workflows", "claude-code-review.yml")
	writeFile(t, workflow, existingReview)
	t.Chdir(root)
	if code, _, stderr := execute(t, "lint"); code != 0 {
		t.Fatalf("costroid lint exited %d: %s", code, stderr)
	}
	var patch, stderr bytes.Buffer
	if code := initRepository(locateRepository, releaseBuild, costroid.Recipes, testPR, []string{"github"}, &patch, &stderr); code != 0 {
		t.Fatalf("%s exited %d: %s", commands[1], code, stderr.String())
	}
	writeFile(t, filepath.Join(root, "costroid.patch"), patch.String())
	if output, err := exec.Command("git", "apply", "costroid.patch").CombinedOutput(); err != nil {
		t.Fatalf("git apply costroid.patch: %v: %s", err, output)
	}
	if applied := readFile(t, workflow); applied == existingReview || !strings.Contains(applied, costroidActionPath+"@") {
		t.Errorf("the patch did not add Costroid's action to the workflow:\n%s", applied)
	}
}

// TestReadmePastedRecipesNeedNoInstall holds each recipe the README offers
// with no install to what it claims: pasted as .github/workflows/costroid.yml
// it passes lint --strict and lint-recipes, calls Costroid's action at the
// release the recipes pin, and runs no costroid binary of its own.
func TestReadmePastedRecipesNeedNoInstall(t *testing.T) {
	linked := regexp.MustCompile(`\]\(recipes/([a-z0-9-]+\.yml)\)`).FindAllStringSubmatch(readmeSection(t, "Without installing anything"), -1)
	var names []string
	for _, link := range linked {
		names = append(names, link[1])
	}
	if want := []string{"github-claude-code.yml", "github-codex.yml"}; !slices.Equal(names, want) {
		t.Fatalf("the section offers %v, want %v", names, want)
	}
	pin := pinnedRelease(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			source := readFile(t, filepath.Join(repositoryRoot, "recipes", name))
			dir := t.TempDir()
			path := filepath.Join(".github", "workflows", "costroid.yml")
			copyInto(t, filepath.Join(repositoryRoot, "recipes", name), filepath.Join(dir, path))
			t.Chdir(dir)
			for _, args := range [][]string{{"lint", "--strict"}, {"lint-recipes", path}} {
				if code, stdout, stderr := execute(t, args...); code != 0 {
					t.Errorf("costroid %s exited %d:\n%s%s", strings.Join(args, " "), code, stdout, stderr)
				}
			}
			pins := recipePin.FindAllStringSubmatch(source, -1)
			if len(pins) == 0 {
				t.Error("the recipe does not call Costroid's action")
			}
			for _, match := range pins {
				if match[1] != pin {
					t.Errorf("the recipe calls Costroid's action at v%s, and the recipes pin v%s", match[1], pin)
				}
			}
			var workflow struct {
				Jobs map[string]struct {
					Steps []struct {
						Run string `yaml:"run"`
					} `yaml:"steps"`
				} `yaml:"jobs"`
			}
			if err := yaml.Unmarshal([]byte(source), &workflow); err != nil {
				t.Fatal(err)
			}
			for job, steps := range workflow.Jobs {
				for _, step := range steps.Steps {
					if runsCostroid.MatchString(step.Run) {
						t.Errorf("job %s runs costroid itself: %q", job, step.Run)
					}
				}
			}
		})
	}
}

// TestCatalogPageNamesTheCatalogTheBinaryCarries holds docs/catalog.md to the
// catalog release this binary embeds: its version, each sheet's file, and
// every day a price in it was read.
func TestCatalogPageNamesTheCatalogTheBinaryCarries(t *testing.T) {
	page := readFile(t, filepath.Join(repositoryRoot, "docs", "catalog.md"))
	if !strings.Contains(page, "Catalog "+catalogdata.Version+" holds ") {
		t.Errorf("docs/catalog.md does not name catalog %s, which the binary carries", catalogdata.Version)
	}
	sheets, err := fs.Glob(catalogdata.Sheets, catalogdata.Version+"/*.json")
	if err != nil || len(sheets) == 0 {
		t.Fatalf("catalog %s holds no sheet: %v", catalogdata.Version, err)
	}
	read := map[string]bool{}
	for _, sheet := range sheets {
		if name := filepath.Base(sheet); !strings.Contains(page, "`"+name+"`") {
			t.Errorf("docs/catalog.md does not name the sheet %s", name)
		}
		data, err := fs.ReadFile(catalogdata.Sheets, sheet)
		if err != nil {
			t.Fatal(err)
		}
		var parsed struct {
			Rows []struct {
				RetrievalDate string `json:"RetrievalDate"`
			} `json:"rows"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatalf("%s: %v", sheet, err)
		}
		for _, row := range parsed.Rows {
			read[row.RetrievalDate] = true
		}
	}
	for day := range read {
		if !strings.Contains(page, day) {
			t.Errorf("docs/catalog.md does not name %s, a day a price in catalog %s was read", day, catalogdata.Version)
		}
	}
}

var (
	// indexLine is one line of docs/README.md: a link to a page, then one clause.
	indexLine = regexp.MustCompile("^- \\[`([a-z0-9-]+\\.md)`\\]\\(([a-z0-9-]+\\.md)(?:#[a-z0-9-]+)?\\): (.+)\\.$")
	// relativeLink is a Markdown link's target that is not a URL.
	relativeLink = regexp.MustCompile(`\]\(([^)\s:]+)\)`)
	headingLine  = regexp.MustCompile(`(?m)^#{1,6} +(.+)$`)
	fencedBlock  = regexp.MustCompile("(?s)```.*?```")
	// slugDrops are the characters GitHub leaves out of a heading's anchor.
	slugDrops = regexp.MustCompile(`[^\p{L}\p{N}_\- ]`)
)

// TestDocsIndexLinksEveryPage holds docs/README.md to docs/: each page is on
// one line of its own, a link and one clause, and each line names a page.
func TestDocsIndexLinksEveryPage(t *testing.T) {
	index := readFile(t, filepath.Join(repositoryRoot, "docs", "README.md"))
	linked := map[string]bool{}
	for line := range strings.SplitSeq(index, "\n") {
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		match := indexLine.FindStringSubmatch(line)
		if match == nil || match[1] != match[2] || strings.Contains(match[3], "](") {
			t.Errorf("docs/README.md holds %q, not one link and one clause", line)
			continue
		}
		if linked[match[1]] {
			t.Errorf("docs/README.md links %s twice", match[1])
		}
		linked[match[1]] = true
	}
	pages, err := filepath.Glob(filepath.Join(repositoryRoot, "docs", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, page := range pages {
		name := filepath.Base(page)
		if name != "README.md" && !linked[name] {
			t.Errorf("docs/README.md does not link %s", name)
		}
		delete(linked, name)
	}
	for name := range linked {
		t.Errorf("docs/README.md links %s, which is not in docs/", name)
	}
	if !strings.Contains(readFile(t, filepath.Join(repositoryRoot, "README.md")), "](docs/README.md)") {
		t.Error("README.md does not link docs/README.md")
	}
}

// largestPage is what the HTML of a page of docs/ stays under, as htmlSize
// counts it. GitHub shows no page whose HTML is over about 512 KB: a reader gets
// an empty page, and every link into it lands nowhere. Of 48 earlier versions
// of three files read on 2026-12-27, GitHub showed each one up to 501,543 bytes
// of HTML and none that would have had 514,000. For these files htmlSize counts
// 1% to 7% less than GitHub writes.
const largestPage = 460_000

// htmlSize is about how many bytes of HTML GitHub makes of a page. The tags of
// a table's cells and of code count for much of it.
func htmlSize(text string) int {
	size, code := 0, false
	for line := range strings.SplitSeq(text, "\n") {
		switch {
		case strings.HasPrefix(strings.TrimSpace(line), "```"):
			code = !code
			size += 200
			continue
		case code:
			size += len(line) * 7 / 2
			continue
		case strings.HasPrefix(line, "|"):
			size += 7 * (strings.Count(line, "|") - 1)
		case strings.HasPrefix(line, "#"):
			size += 330 + 2*len(line)
		}
		size += len(cellPadding.ReplaceAllString(line, " ")) + 9
		size += 11*(strings.Count(line, "`")/2) + 13*(strings.Count(line, "**")/2)
		size += 12*strings.Count(line, "](") + 15*strings.Count(line, "](http")
	}
	return size
}

var cellPadding = regexp.MustCompile(` {2,}`)

// largestChangelog is what a file of the changelog stays under. The changelog
// makes more HTML of its text than a page of docs/ does: GitHub showed none of
// its versions over 243,000 bytes.
const largestChangelog = 242_000

// changelogs are CHANGELOG.md and the files that hold its older releases.
func changelogs(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(repositoryRoot, "CHANGELOG*.md"))
	if err != nil || len(files) < 2 {
		t.Fatalf("the changelog is %q: %v", files, err)
	}
	return files
}

// TestGitHubShowsEveryPage holds each page of docs/ and the changelog to a size
// GitHub shows.
func TestGitHubShowsEveryPage(t *testing.T) {
	pages, err := filepath.Glob(filepath.Join(repositoryRoot, "docs", "*.md"))
	if err != nil || len(pages) == 0 {
		t.Fatalf("no pages: %v", err)
	}
	for _, page := range pages {
		if size := htmlSize(readFile(t, page)); size > largestPage {
			t.Errorf("docs/%s makes about %d bytes of HTML, over %d: move a section to a page of its own", filepath.Base(page), size, largestPage)
		}
	}
	for _, page := range changelogs(t) {
		if size := len(readFile(t, page)); size > largestChangelog {
			t.Errorf("%s holds %d bytes, over %d: move its oldest releases to a file of their own", filepath.Base(page), size, largestChangelog)
		}
	}
}

// TestTheInstallPageNamesEveryAgent holds docs/install.md to the agents `init
// github` writes a recipe for.
func TestTheInstallPageNamesEveryAgent(t *testing.T) {
	page := readFile(t, filepath.Join(repositoryRoot, "docs", "install.md"))
	_, sentence, _ := strings.Cut(page, "`--agent` takes ")
	sentence, _, _ = strings.Cut(sentence, ". ")
	for agent := range initRecipes["github"] {
		if agent != noAgent && !strings.Contains(sentence, "`"+agent+"`") {
			t.Errorf("docs/install.md says --agent takes %s, and leaves out %s", sentence, agent)
		}
	}
}

// TestTheConfigurationPageNamesEveryKey holds the table of docs/configuration.md
// to the schema: a row for each key the release reads, of the file and of its
// sections.
func TestTheConfigurationPageNamesEveryKey(t *testing.T) {
	var schema struct {
		Properties map[string]struct {
			Description string
			Properties  map[string]json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(repositoryRoot, "costroid.schema.json"))), &schema); err != nil {
		t.Fatal(err)
	}
	page := readFile(t, filepath.Join(repositoryRoot, "docs", "configuration.md"))
	for section, holds := range schema.Properties {
		if strings.Contains(holds.Description, "Reserved: ") {
			continue
		}
		keys := []string{section}
		if len(holds.Properties) > 0 {
			keys = nil
			for key := range holds.Properties {
				keys = append(keys, section+"."+key)
			}
		}
		for _, key := range keys {
			if !strings.Contains(page, "\n| `"+key+"`") {
				t.Errorf("the table of docs/configuration.md has no row for %s", key)
			}
		}
	}
}

// TestTheGatewaySetupNamesWhatItsRecipesRead holds the steps of docs/gateway.md
// to the secrets, the variables and the environment the two recipes read.
func TestTheGatewaySetupNamesWhatItsRecipesRead(t *testing.T) {
	_, setup, _ := strings.Cut(readFile(t, filepath.Join(repositoryRoot, "docs", "gateway.md")), "\n## Set it up\n")
	setup, _, _ = strings.Cut(setup, "\n## ")
	reads := regexp.MustCompile(`(?:secrets|vars)\.([A-Z_]+)|(?m:^    environment: ([a-z-]+)$)`)
	for _, recipe := range []string{"github-gateway.yml", "github-claude-code-litellm.yml"} {
		found := reads.FindAllStringSubmatch(readFile(t, filepath.Join(repositoryRoot, "recipes", recipe)), -1)
		if len(found) == 0 || !strings.Contains(setup, "](../recipes/"+recipe+")") {
			t.Errorf("the set-up of docs/gateway.md does not link %s", recipe)
		}
		for _, name := range found {
			if !strings.Contains(setup, "`"+name[1]+name[2]+"`") {
				t.Errorf("the set-up of docs/gateway.md does not name %s, which %s reads", name[1]+name[2], recipe)
			}
		}
	}
}

// TestTheOutputPageNamesEveryCommandThatPrints holds the table of
// docs/output.md to the commands of infra and prices, which all print a result.
func TestTheOutputPageNamesEveryCommandThatPrints(t *testing.T) {
	table, _, found := strings.Cut(readFile(t, filepath.Join(repositoryRoot, "docs", "output.md")), "\nEvery other command")
	if !found {
		t.Fatal("docs/output.md does not say what every other command does")
	}
	for _, command := range regexp.MustCompile(`(?m)^  costroid (infra|prices) ([a-z]+)`).FindAllStringSubmatch(infraUsage+pricesUsage, -1) {
		if !regexp.MustCompile("(?m)^\\| `costroid " + command[1] + " .*\\b" + command[2] + "`.* \\| .+ \\|$").MatchString(table) {
			t.Errorf("the table of docs/output.md has no row for costroid %s %s", command[1], command[2])
		}
	}
}

// anchors are the fragments GitHub gives the headings of a Markdown file.
func anchors(text string) map[string]bool {
	found, seen := map[string]bool{}, map[string]int{}
	for _, heading := range headingLine.FindAllStringSubmatch(fencedBlock.ReplaceAllString(text, ""), -1) {
		slug := strings.ReplaceAll(slugDrops.ReplaceAllString(strings.ToLower(strings.TrimSpace(heading[1])), ""), " ", "-")
		if n := seen[slug]; n > 0 {
			found[slug+"-"+strconv.Itoa(n)] = true
		} else {
			found[slug] = true
		}
		seen[slug]++
	}
	return found
}

// TestDocsRelativeLinksResolve holds every link from the README, the changelog
// or a page of docs/ to a file of this tree to a file that exists, and a
// fragment to a heading of that file.
func TestDocsRelativeLinksResolve(t *testing.T) {
	checked := 0
	// Hundreds of links go to one page, whose headings are read once.
	headings := map[string]map[string]bool{}
	for _, page := range slices.Concat([]string{filepath.Join(repositoryRoot, "README.md")}, changelogs(t), readerFiles(t, "docs")) {
		text := readFile(t, page)
		for _, link := range relativeLink.FindAllStringSubmatch(fencedBlock.ReplaceAllString(text, ""), -1) {
			path, fragment, _ := strings.Cut(link[1], "#")
			target, targetText := page, text
			if path != "" {
				target = filepath.Join(filepath.Dir(page), filepath.FromSlash(path))
				data, err := os.ReadFile(target)
				if err != nil {
					if _, statErr := os.Stat(target); statErr == nil {
						continue
					}
					t.Errorf("%s links %s, which does not exist", page, link[1])
					continue
				}
				targetText = string(data)
			}
			checked++
			if fragment == "" || !strings.HasSuffix(target, ".md") {
				continue
			}
			if headings[target] == nil {
				headings[target] = anchors(targetText)
			}
			if !headings[target][fragment] {
				t.Errorf("%s links %s, and no heading there gives #%s", page, link[1], fragment)
			}
		}
	}
	if checked < 50 {
		t.Fatalf("checked %d links, too few to be the docs'", checked)
	}
}

func TestAnchorsAreGitHubs(t *testing.T) {
	got := anchors("# Read the `costroid/repo_visibility` tag\n## On `openai/codex-action`\n```sh\n# not a heading\n```\n## Two departures from FOCUS 1.4\n## Two departures from FOCUS 1.4\n")
	for _, want := range []string{"read-the-costroidrepo_visibility-tag", "on-openaicodex-action", "two-departures-from-focus-14", "two-departures-from-focus-14-1"} {
		if !got[want] {
			t.Errorf("no anchor %s in %v", want, got)
		}
	}
	if got["not-a-heading"] {
		t.Error("a comment in a code block made an anchor")
	}
}

// repositoryDocsFile is a page of the documentation named by its file in the
// repository, and siteAddress a page named by its address, with the heading
// it names when it names one.
var (
	repositoryDocsFile = regexp.MustCompile(`\bdocs/[a-z0-9-]+\.md\b`)
	siteAddress        = regexp.MustCompile(regexp.QuoteMeta(cli.Documentation) + `/([a-z0-9-]+)(?:#([a-z0-9-]+))?`)
)

// TestNoLineSendsAReaderToAFileTheyDoNotHave reads every string of the
// command's own source, which holds each line it prints and each help page. A
// person with the binary alone has no docs/ directory, so no string names a
// page by its file there. Each names the page by its address, as an error
// does, and every address is a page docs/ holds, with a heading the page
// holds when it names one.
func TestNoLineSendsAReaderToAFileTheyDoNotHave(t *testing.T) {
	addresses := 0
	for _, dir := range []string{".", filepath.Join(repositoryRoot, "internal", "cli")} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(parsed, func(node ast.Node) bool {
				literal, ok := node.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					return true
				}
				text, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Fatalf("%s: %v", file, err)
				}
				if named := repositoryDocsFile.FindString(text); named != "" {
					t.Errorf("%s holds a string that names %s, a file a reader of the binary does not have", file, named)
				}
				for _, address := range siteAddress.FindAllStringSubmatch(text, -1) {
					addresses++
					page, err := os.ReadFile(filepath.Join(repositoryRoot, "docs", address[1]+".md"))
					if err != nil {
						t.Errorf("%s names %s, and docs/ holds no such page", file, address[0])
						continue
					}
					if address[2] != "" && !anchors(string(page))[address[2]] {
						t.Errorf("%s names %s, and the page has no heading that makes #%s", file, address[0], address[2])
					}
				}
				return true
			})
		}
	}
	if addresses < 40 {
		t.Errorf("read %d addresses, which is too few to be every one the commands print", addresses)
	}
}
