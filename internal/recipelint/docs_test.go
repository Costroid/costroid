package recipelint

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/policy"
)

const (
	readmePath          = "../../README.md"
	installPage         = "../../docs/install.md"
	listingTemplate     = "../../marketplace/README.md"
	changelogPath       = "../../CHANGELOG.md"
	olderReleasesPath   = "../../CHANGELOG-before-alpha.60.md"
	docsDir             = "../../docs"
	releaseWorkflowFile = "../../.github/workflows/release.yml"
	// buildWorkflowFile builds the files release.yml publishes.
	buildWorkflowFile = "../../.github/workflows/build.yml"
	// fakeBinary stands for the released binary when the install block runs.
	// It prints installedMark.
	installedMark = "the installed costroid ran"
	fakeBinary    = "#!/bin/sh\necho '" + installedMark + "'\n"
	// minuteOfReading is STYLE.md's bar for a README, under a minute of
	// reading, at 220 words a minute.
	minuteOfReading = 220
	// wholeReadme bounds the README outside its code and its licence, at two
	// minutes of reading.
	wholeReadme = 2 * minuteOfReading
)

var (
	actionPin     = regexp.MustCompile(regexp.QuoteMeta(costroidAction) + `@[0-9a-f]{40} # v(\S+)`)
	actionCommit  = regexp.MustCompile(regexp.QuoteMeta(costroidAction) + `@([0-9a-f]{40}) # v`)
	actionRef     = regexp.MustCompile("`--action-ref ([0-9a-f]{40})`")
	gitlabVersion = regexp.MustCompile(`(?m)^\s+COSTROID_VERSION: (\S+)$`)
	// releaseNumber is the form every release of Costroid has taken so far.
	// The pin is held to it, so a release of another form fails here first.
	releaseNumber = regexp.MustCompile(`1\.0\.0-alpha\.([0-9]+)`)
	// pastOrExample is the text before a release named as the end of a range
	// that is over, or as an example of the form, never as the one to use.
	pastOrExample    = regexp.MustCompile("(up to|such as) `?v?$")
	changelogHeading = regexp.MustCompile(`^## (\S+) \(([0-9]{4}-[0-9]{2}-[0-9]{2})\)$`)
	shellBlock       = regexp.MustCompile("(?s)```sh\n(.*?)```")
	fencedBlock      = regexp.MustCompile("(?s)```.*?```")
	linkTarget       = regexp.MustCompile(`\]\([^)]*\)`)
	recipeLink       = regexp.MustCompile(`\]\(\.\./recipes/([^)]+)\)`)
	releaseTargets   = regexp.MustCompile(`for target in ([a-z0-9/ ]+); do`)
)

// dayRow is a line of the accuracy page's table of days. It names the release
// the day's agent ran under, a record of that day and never the one to use.
var dayRow = regexp.MustCompile(`^\| [0-9]{4}-[0-9]{2}-[0-9]{2} \|`)

// accuracyPage is the one page whose day rows are read as records.
const accuracyPage = "docs/accuracy.md"

// pendingPages are pages whose release lines other changes own. Each must
// still name another release, so the list only shrinks.
var pendingPages = map[string]string{}

// pinnedRelease is the one release every recipe pins.
func pinnedRelease(t *testing.T) string {
	t.Helper()
	pins := map[string]bool{}
	for _, file := range recipeFiles(t) {
		source := read(t, file)
		for _, match := range actionPin.FindAllStringSubmatch(source, -1) {
			pins[match[1]] = true
		}
		for _, match := range gitlabVersion.FindAllStringSubmatch(source, -1) {
			pins[match[1]] = true
		}
	}
	if len(pins) != 1 {
		t.Fatalf("the recipes pin %d releases, want 1: %v", len(pins), pins)
	}
	var pin string
	for value := range pins {
		pin = value
	}
	if releaseNumber.FindString(pin) != pin {
		t.Fatalf("the recipes pin %s, a form this test does not read: teach releaseNumber the new form", pin)
	}
	return pin
}

// namedRelease is a release a page names as the one to use, and its line.
type namedRelease struct {
	line    int
	release string
}

func releasesNamed(text string) []namedRelease {
	var named []namedRelease
	for index, line := range strings.Split(text, "\n") {
		for _, span := range releaseNumber.FindAllStringIndex(line, -1) {
			start, end := span[0], span[1]
			if start > 0 && strings.ContainsAny(line[start-1:start], "0123456789.") {
				continue
			}
			if end+1 < len(line) && line[end] == '.' && strings.ContainsAny(line[end+1:end+2], "0123456789") {
				continue
			}
			if pastOrExample.MatchString(line[:start]) {
				continue
			}
			named = append(named, namedRelease{index + 1, line[start:end]})
		}
	}
	return named
}

// TestDocsNameOnlyTheRecipesRelease holds every release the README and the
// docs tell a reader to use to the release the recipes pin.
func TestDocsNameOnlyTheRecipesRelease(t *testing.T) {
	pin := pinnedRelease(t)
	pages, err := filepath.Glob(filepath.Join(docsDir, "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	pages = append(pages, readmePath)
	readmeNamesPin := false
	for _, page := range pages {
		name, err := filepath.Rel(repositoryRoot, page)
		if err != nil {
			t.Fatal(err)
		}
		name = filepath.ToSlash(name)
		var stale []string
		lines := strings.Split(read(t, page), "\n")
		for _, named := range releasesNamed(strings.Join(lines, "\n")) {
			if name == accuracyPage && dayRow.MatchString(lines[named.line-1]) {
				continue
			}
			if named.release != pin {
				stale = append(stale, name+":"+strconv.Itoa(named.line)+" names "+named.release)
			} else if page == readmePath {
				readmeNamesPin = true
			}
		}
		_, pending := pendingPages[name]
		switch {
		case pending && len(stale) == 0:
			t.Errorf("%s names only %s now: remove it from pendingPages", name, pin)
		case pending:
			t.Logf("pending, %s: %v", pendingPages[name], stale)
		default:
			for _, line := range stale {
				t.Errorf("%s, and the recipes pin %s", line, pin)
			}
		}
	}
	if !readmeNamesPin {
		t.Errorf("README.md does not name %s", pin)
	}
}

func TestReleasesNamedSkipsHistoryExamplesAndOtherVersions(t *testing.T) {
	text := "Versions up to 1.0.0-alpha.8 derived it.\n" +
		"Releases up to `1.0.0-alpha.5` wrote it.\n" +
		"A number such as `1.0.0-alpha.3`.\n" +
		"Codex 0.164.0-alpha.11.1 and 21.0.0-alpha.2.\n" +
		"Install v1.0.0-alpha.7 and `1.0.0-alpha.12`.\n"
	got := releasesNamed(text)
	want := []namedRelease{{5, "1.0.0-alpha.7"}, {5, "1.0.0-alpha.12"}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// section is the text under a level-two heading, up to the next one.
func section(t *testing.T, text, heading string) string {
	t.Helper()
	_, after, found := strings.Cut(text, "\n## "+heading+"\n")
	if !found {
		t.Fatalf("no section %q", heading)
	}
	body, _, _ := strings.Cut(after, "\n## ")
	return body
}

// installRun runs an install page block in a scratch directory, with HOME in
// the scratch directory. curl serves the release's files, and sudo fails as
// it does on a machine that has none.
func installRun(t *testing.T, block, sums string) (int, string, []string, string) {
	t.Helper()
	s := newShell(t)
	served := filepath.Join(s.root, "release")
	work := filepath.Join(s.root, "work")
	for _, directory := range []string{served, work} {
		if err := os.Mkdir(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(served, releaseAsset), fakeBinary)
	write(t, filepath.Join(served, "SHA256SUMS"), sums)
	s.stub("curl", `for argument in "$@"; do
  case $argument in https://*) url=$argument ;; esac
done
echo "$url" >> "`+s.root+`/urls"
cp "`+served+`/${url##*/}" . || exit 22`)
	s.stub("sudo", `echo "sudo: not found" >&2; exit 127`)
	command := exec.Command("bash", "-eo", "pipefail", "-c", block)
	command.Dir = work
	command.Env = []string{"PATH=" + s.bin + ":" + os.Getenv("PATH"), "HOME=" + s.root}
	output, err := command.CombinedOutput()
	if err != nil && command.ProcessState == nil {
		t.Fatal(err)
	}
	urls, _ := os.ReadFile(filepath.Join(s.root, "urls"))
	return command.ProcessState.ExitCode(), string(output), strings.Fields(string(urls)), s.root
}

// pinnedCommit is the one commit of Costroid's action every GitHub recipe pins.
func pinnedCommit(t *testing.T) string {
	t.Helper()
	commits := map[string]bool{}
	for _, file := range recipeFiles(t) {
		for _, match := range actionCommit.FindAllStringSubmatch(read(t, file), -1) {
			commits[match[1]] = true
		}
	}
	if len(commits) != 1 {
		t.Fatalf("the recipes pin %d commits of %s, want 1: %v", len(commits), costroidAction, commits)
	}
	var commit string
	for value := range commits {
		commit = value
	}
	return commit
}

// TestInstallPageBlockIsComplete runs the install page's block that installs
// by hand, so a stranger who pastes it, with no sudo, ends with costroid in
// ~/.local/bin, where the install script puts it, from the release the recipes
// pin, checked against SHA256SUMS.
func TestInstallPageBlockIsComplete(t *testing.T) {
	pin := pinnedRelease(t)
	page := read(t, installPage)
	binary := section(t, page, "The binary")
	blocks := shellBlock.FindAllStringSubmatch(binary, -1)
	if len(blocks) != 1 {
		t.Fatalf("the binary section has %d shell blocks, want the install", len(blocks))
	}
	block := blocks[0][1]
	sums := sumOf(fakeBinary) + "  " + releaseAsset + "\n" + sumOf("arm") + "  costroid-linux-arm64\n"

	code, output, urls, home := installRun(t, block, sums)
	if code != 0 || !strings.Contains(output, installedMark) {
		t.Fatalf("the block exited %d without running the installed costroid:\n%s", code, output)
	}
	if info, err := os.Stat(filepath.Join(home, ".local", "bin", "costroid")); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("the block left no executable costroid in ~/.local/bin: %v, %v", info, err)
	}
	if len(urls) == 0 {
		t.Fatal("the block downloaded nothing")
	}
	for _, url := range urls {
		if !strings.HasPrefix(url, "https://github.com/Costroid/costroid/releases/download/v"+pin+"/") {
			t.Errorf("the block downloads %s, not from the release the recipes pin, %s", url, pin)
		}
	}

	tampered := sumOf("other bytes") + "  " + releaseAsset + "\n"
	if code, output, _, _ := installRun(t, block, tampered); code == 0 || strings.Contains(output, installedMark) {
		t.Errorf("the block installed a binary that does not match SHA256SUMS, exit %d:\n%s", code, output)
	}

	if !strings.Contains(section(t, page, "The signature"), "release.yml@refs/tags/v"+pin+" ") {
		t.Errorf("the signature check does not name the tag v%s", pin)
	}
	if !strings.Contains(binary, "prints `costroid "+pin+", catalog ") {
		t.Errorf("the binary section does not say what costroid version prints for %s", pin)
	}
	if !strings.Contains(binary, "`shasum -a 256 -c` takes the place of `sha256sum -c`") {
		t.Error("the binary section does not give macOS's checksum command")
	}
	match := releaseTargets.FindStringSubmatch(read(t, buildWorkflowFile))
	if match == nil {
		t.Fatal("build.yml lists no targets")
	}
	for _, target := range strings.Fields(match[1]) {
		if asset := "costroid-" + strings.ReplaceAll(target, "/", "-"); !strings.Contains(binary, "`"+asset+"`") {
			t.Errorf("the binary section does not name %s, which the release builds", asset)
		}
	}

	goInstall := section(t, page, "With Go")
	if want := "go install github.com/Costroid/costroid/cmd/costroid@v" + pin + "\n"; !strings.Contains(goInstall, want) {
		t.Errorf("the Go section does not install v%s with %q", pin, want)
	}
	refs := actionRef.FindAllStringSubmatch(goInstall, -1)
	if len(refs) != 1 || refs[0][1] != pinnedCommit(t) {
		t.Errorf("the Go section names --action-ref %v, want the commit the recipes pin, %s", refs, pinnedCommit(t))
	}
}

// TestChecksumBlocksUseTheFlagBusyBoxTakes holds every checksum command in a
// shell block of the install and verify pages to -c, which GNU coreutils,
// BusyBox and macOS's shasum all take. BusyBox refuses --check.
func TestChecksumBlocksUseTheFlagBusyBoxTakes(t *testing.T) {
	for _, page := range []string{installPage, filepath.Join(docsDir, "verify.md")} {
		checks := 0
		for _, block := range shellBlock.FindAllStringSubmatch(read(t, page), -1) {
			for _, line := range strings.Split(block[1], "\n") {
				if !strings.Contains(line, "sha256sum") && !strings.Contains(line, "shasum") {
					continue
				}
				checks++
				if strings.Contains(line, "--check") || !strings.Contains(line, " -c") {
					t.Errorf("%s: %q checks with a flag other than -c", page, line)
				}
			}
		}
		if checks == 0 {
			t.Errorf("%s holds no checksum command", page)
		}
	}
}

// notesShell is the shell block of the release notes, as release.yml writes
// it inside a here-document, with each backtick escaped.
var notesShell = regexp.MustCompile("(?s)" + regexp.QuoteMeta("\\`\\`\\`sh") + "\n(.*?)" + regexp.QuoteMeta("\\`\\`\\`"))

// TestReadmeInstallBlockIsTheInstallPagesOwn holds the README's install block
// to the block under "In one step" of the install page, byte for byte, and
// both to the block the release notes carry for the release the recipes pin.
func TestReadmeInstallBlockIsTheInstallPagesOwn(t *testing.T) {
	pin := pinnedRelease(t)
	blocks := shellBlock.FindAllStringSubmatch(section(t, read(t, readmePath), "Install"), -1)
	if len(blocks) != 1 {
		t.Fatalf("the README's Install section has %d shell blocks, want the install", len(blocks))
	}
	readme := blocks[0][1]
	page := shellBlock.FindStringSubmatch(section(t, read(t, installPage), "In one step"))
	if page == nil {
		t.Fatal("the install page has no shell block under In one step")
	}
	if readme != page[1] {
		t.Errorf("the README installs with\n%sand the install page with\n%s", readme, page[1])
	}
	if want := "curl -fsSLO https://github.com/Costroid/costroid/releases/download/v" + pin + "/costroid-install.sh\n"; !strings.HasPrefix(readme, want) {
		t.Errorf("the README's block does not open with %q, the script of the release the recipes pin:\n%s", want, readme)
	}

	notes := notesShell.FindAllStringSubmatch(read(t, releaseWorkflowFile), -1)
	if len(notes) != 1 {
		t.Fatalf("release.yml writes %d shell blocks into the notes, want the install", len(notes))
	}
	var published strings.Builder
	for _, line := range strings.SplitAfter(notes[0][1], "\n") {
		published.WriteString(strings.TrimLeft(line, " "))
	}
	if got := strings.NewReplacer("$GH_REPO", strings.TrimSuffix(costroidAction, "/action"), "$TAG", "v"+pin).Replace(published.String()); got != readme {
		t.Errorf("the release notes of v%s install with\n%sand the README with\n%s", pin, got, readme)
	}
}

// TestListingStatesItsStepsBeforeTheWorkflow holds the listing to say what a
// person does on GitHub, as three numbered steps in order, the secret, the
// workflow's file and the pull request, above the workflow it asks them to
// paste, with the install page linked for a reader who wants costroid init.
// Nothing follows the workflow in its section, where a reader would miss it.
func TestListingStatesItsStepsBeforeTheWorkflow(t *testing.T) {
	body := section(t, read(t, listingTemplate), "Run Claude Code under a budget")
	above, workflow, found := strings.Cut(body, "\n```yaml\n")
	if !found {
		t.Fatal("the listing's section holds no workflow")
	}
	var steps []string
	for _, line := range strings.Split(above, "\n") {
		if number, step, numbered := strings.Cut(line, ". "); numbered && number == strconv.Itoa(len(steps)+1) {
			steps = append(steps, step)
		}
	}
	names := []string{"Set one secret, `ANTHROPIC_API_KEY`", "`.github/workflows/costroid.yml`", "pull request"}
	if len(steps) != len(names) {
		t.Fatalf("the listing counts %d steps above the workflow, want %d: %q", len(steps), len(names), steps)
	}
	for index, name := range names {
		if !strings.Contains(steps[index], name) {
			t.Errorf("step %d reads %q and does not name %s", index+1, steps[index], name)
		}
	}
	if !strings.Contains(above, "/docs/install.md)") {
		t.Error("the listing does not link the install page above the workflow")
	}
	if _, below, _ := strings.Cut(workflow, "\n```\n"); strings.TrimSpace(below) != "" {
		t.Errorf("the listing goes on under the workflow, where a reader misses it:\n%s", below)
	}
}

// readingWords counts the words a reader reads: those outside fenced blocks,
// which are copied rather than read, with link targets left out.
func readingWords(text string) int {
	text = linkTarget.ReplaceAllString(fencedBlock.ReplaceAllString(text, " "), "]")
	words := 0
	for _, field := range strings.Fields(text) {
		if strings.ContainsFunc(field, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			words++
		}
	}
	return words
}

// TestReadmeReadsInAMinute holds the README to a minute of reading from its
// first line to the end of its first commands: what Costroid is, how to
// install it and what the first command shows. The sections after that are
// for a reader who goes on, and the whole page outside its code and its
// licence stays under a second bound. The README installs, then leads with demo, which costs nothing,
// then init --pr, then a recipe pasted with no install, then lint and the path
// for a workflow a team already runs, then what the reader's own sessions cost
// and a run on the reader's own machine.
func TestReadmeReadsInAMinute(t *testing.T) {
	readme := read(t, readmePath)
	body, _, found := strings.Cut(readme, "\n## Licence\n")
	if !found {
		t.Fatal("README.md has no Licence section")
	}
	first, _, found := strings.Cut(body, "\n## Try it on a pull request\n")
	if !found {
		t.Fatal("README.md has no section Try it on a pull request after its first commands")
	}
	if words := readingWords(first); words > minuteOfReading {
		t.Errorf("README.md reads %d words to the end of its first commands, past a minute at %d", words, minuteOfReading)
	}
	if words := readingWords(body); words > wholeReadme {
		t.Errorf("README.md reads %d words outside its code and its licence, past %d", words, wholeReadme)
	}
	at := 0
	for _, step := range []string{"\nsh costroid-install.sh\n", "\ncostroid demo ", "`--pr`", "\n## Without installing anything\n", "\ncostroid lint ", "costroid init github > costroid.patch", "\ncostroid receipt ", "costroid report --preview --rows rows.jsonl\n"} {
		next := strings.Index(readme[at:], step)
		if next < 0 {
			t.Fatalf("README.md does not name %q after byte %d: it leads with the install, demo, --pr, a pasted recipe, lint, the patch, receipt, then report --preview", step, at)
		}
		at += next + len(step)
	}
	if !strings.Contains(section(t, readme, "A run on your machine"), "Claude Code installed and signed in") {
		t.Error("the run on your machine does not say it needs Claude Code installed and signed in")
	}
}

func TestReadingWordsSkipsCodeAndLinkTargets(t *testing.T) {
	text := "One [two](https://example.com/three four) `five`.\n\n```sh\nsix seven\n```\n\n- eight, 9 -- ...\n"
	if got := readingWords(text); got != 5 {
		t.Errorf("got %d words, want 5: One, two, five, eight, 9", got)
	}
}

// unnamedRelease is a call of Costroid with the commit left for the reader to
// fill in, and no place for its release.
var unnamedRelease = regexp.MustCompile(`(?m)uses: Costroid/costroid/\S+@<commit>$`)

// TestDocsLeaveAPlaceForTheRelease holds each step a page gives a reader to
// what costroid doctor asks of it: the release in a comment after the commit.
// Without one, a team that followed the page is warned of its own pin.
func TestDocsLeaveAPlaceForTheRelease(t *testing.T) {
	pages, err := filepath.Glob(filepath.Join(docsDir, "*.md"))
	if err != nil || len(pages) == 0 {
		t.Fatalf("no page under docs: %v", err)
	}
	for _, page := range pages {
		for _, call := range unnamedRelease.FindAllString(read(t, page), -1) {
			t.Errorf("%s gives %q, want # v<release> after it", page, call)
		}
	}
}

// TestDocsNameEveryShippedRecipe holds docs/recipes.md to recipes/: each file
// a release ships, and init can write, is linked from the page that lists them.
func TestDocsNameEveryShippedRecipe(t *testing.T) {
	linked := map[string]bool{}
	for _, match := range recipeLink.FindAllStringSubmatch(read(t, recipesDoc), -1) {
		linked[match[1]] = true
	}
	files := recipeFiles(t)
	if len(files) == 0 {
		t.Fatal("recipes/ holds no recipe")
	}
	for _, file := range files {
		if name := filepath.Base(file); !linked[name] {
			t.Errorf("docs/recipes.md does not link recipes/%s", name)
		}
	}
	for name := range linked {
		if _, err := os.Stat(filepath.Join(recipesDir, name)); err != nil {
			t.Errorf("docs/recipes.md links recipes/%s, which does not exist", name)
		}
	}
}

// TestListingNamesItsReleaseFirst holds the wrapper's README to name the
// release and its commit before its first section, where a reader of the
// Marketplace page sees them. scripts/marketplace.sh fills both in.
func TestListingNamesItsReleaseFirst(t *testing.T) {
	top, _, found := strings.Cut(read(t, listingTemplate), "\n## ")
	if !found {
		t.Fatal("marketplace/README.md has no section")
	}
	for _, placeholder := range []string{"__RELEASE_TAG__", "__RELEASE_COMMIT__"} {
		if !strings.Contains(top, placeholder) {
			t.Errorf("marketplace/README.md does not name %s before its first section", placeholder)
		}
	}
}

// changelogEntry is one release of CHANGELOG.md or CHANGELOG-before-alpha.60.md.
type changelogEntry struct {
	version string
	date    string
	number  int
}

func changelogEntries(t *testing.T) []changelogEntry {
	t.Helper()
	var entries []changelogEntry
	for _, line := range strings.Split(read(t, changelogPath)+"\n"+read(t, olderReleasesPath), "\n") {
		if !strings.HasPrefix(line, "## ") {
			continue
		}
		match := changelogHeading.FindStringSubmatch(line)
		if match == nil {
			t.Fatalf("the heading %q is not ## <release> (<date>)", line)
		}
		if _, err := time.Parse(time.DateOnly, match[2]); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		number := releaseNumber.FindStringSubmatch(match[1])
		if number == nil || number[0] != match[1] {
			t.Fatalf("%q names a release of a form this test does not read", line)
		}
		n, _ := strconv.Atoi(number[1])
		entries = append(entries, changelogEntry{version: match[1], date: match[2], number: n})
	}
	return entries
}

// tagDates reads each release tag's date, in UTC. A checkout without tags,
// such as a shallow clone, returns none.
func tagDates(t *testing.T) map[string]string {
	t.Helper()
	command := exec.Command("git", "-C", repositoryRoot, "tag", "--list", "v*", "--format=%(refname:strip=2) %(creatordate:unix)")
	output, err := command.Output()
	if err != nil {
		t.Fatalf("git tag: %v", err)
	}
	dates := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		tag, stamp, found := strings.Cut(line, " ")
		if !found || releaseNumber.FindString(tag) != strings.TrimPrefix(tag, "v") {
			continue
		}
		seconds, err := strconv.ParseInt(stamp, 10, 64)
		if err != nil {
			t.Fatalf("tag %s: %v", tag, err)
		}
		dates[strings.TrimPrefix(tag, "v")] = time.Unix(seconds, 0).UTC().Format(time.DateOnly)
	}
	return dates
}

// tagProblems says where the changelog's entries, newest first, and the tags'
// dates disagree, and which releases wait for their tags. Releases go out one
// after the other, so a branch can hold several entries that are newer than
// every tag. They wait there. On main and on a tag, landed is true, and the
// newest entry alone may wait: a release lands before its tag is pushed.
func tagProblems(entries []changelogEntry, tags map[string]string, landed bool) (problems, waiting []string) {
	newestTag := 0
	for version := range tags {
		n, _ := strconv.Atoi(releaseNumber.FindStringSubmatch(version)[1])
		newestTag = max(newestTag, n)
	}
	listed := map[string]bool{}
	for i, entry := range entries {
		listed[entry.version] = true
		date, tagged := tags[entry.version]
		switch {
		case !tagged && entry.number > newestTag && (i == 0 || !landed):
			waiting = append(waiting, entry.version)
		case !tagged:
			problems = append(problems, entry.version+" has no tag")
		case date != entry.date:
			problems = append(problems, fmt.Sprintf("%s is dated %s, and its tag %s", entry.version, entry.date, date))
		}
	}
	for _, version := range slices.Sorted(maps.Keys(tags)) {
		if !listed[version] {
			problems = append(problems, "the tag v"+version+" has no entry")
		}
	}
	return problems, waiting
}

// TestChangelogMatchesTags holds CHANGELOG.md, and CHANGELOG-before-alpha.60.md
// after it, to the release tags: one entry per tag, newest first, each dated by
// its tag in UTC. An entry newer than every tag may precede its tag, as
// tagProblems says. The check job runs this test once more with -v, so its log
// names the releases that wait.
func TestChangelogMatchesTags(t *testing.T) {
	entries := changelogEntries(t)
	if len(entries) == 0 {
		t.Fatal("CHANGELOG.md has no release")
	}
	for i, entry := range entries {
		if want := len(entries) - i; entry.number != want {
			t.Errorf("entry %d is %s, want alpha.%d: newest first, from alpha.1, none missing", i+1, entry.version, want)
		}
		if i > 0 && entry.date > entries[i-1].date {
			t.Errorf("%s is dated %s, after the newer %s", entry.version, entry.date, entries[i-1].version)
		}
	}
	tags := tagDates(t)
	if len(tags) == 0 {
		t.Skip("this checkout holds no release tags")
	}
	landed := os.Getenv("GITHUB_REF") == "refs/heads/main" || os.Getenv("GITHUB_REF_TYPE") == "tag"
	problems, waiting := tagProblems(entries, tags, landed)
	for _, problem := range problems {
		t.Error(problem)
	}
	for _, version := range waiting {
		t.Logf("%s waits for its tag", version)
	}
}

// TestTagProblems holds each way in which the changelog and the tags differ.
func TestTagProblems(t *testing.T) {
	entries := []changelogEntry{
		{"1.0.0-alpha.4", "2026-12-04", 4}, {"1.0.0-alpha.3", "2026-12-03", 3},
		{"1.0.0-alpha.2", "2026-12-02", 2}, {"1.0.0-alpha.1", "2026-12-01", 1},
	}
	for _, c := range []struct {
		name     string
		tags     map[string]string
		landed   bool
		problems []string
		waiting  []string
	}{
		{"two releases wait on a branch", map[string]string{"1.0.0-alpha.2": "2026-12-02", "1.0.0-alpha.1": "2026-12-01"}, false,
			nil, []string{"1.0.0-alpha.4", "1.0.0-alpha.3"}},
		{"the second of them landed before the first was tagged", map[string]string{"1.0.0-alpha.2": "2026-12-02", "1.0.0-alpha.1": "2026-12-01"}, true,
			[]string{"1.0.0-alpha.3 has no tag"}, []string{"1.0.0-alpha.4"}},
		{"the newest alone waits on main", map[string]string{"1.0.0-alpha.3": "2026-12-03", "1.0.0-alpha.2": "2026-12-02", "1.0.0-alpha.1": "2026-12-01"}, true,
			nil, []string{"1.0.0-alpha.4"}},
		{"a release between two tags has none", map[string]string{"1.0.0-alpha.3": "2026-12-03", "1.0.0-alpha.1": "2026-12-01"}, false,
			[]string{"1.0.0-alpha.2 has no tag"}, []string{"1.0.0-alpha.4"}},
		{"a tag of another day", map[string]string{"1.0.0-alpha.4": "2026-12-05", "1.0.0-alpha.3": "2026-12-03", "1.0.0-alpha.2": "2026-12-02", "1.0.0-alpha.1": "2026-12-01"}, false,
			[]string{"1.0.0-alpha.4 is dated 2026-12-04, and its tag 2026-12-05"}, nil},
		{"a tag with no entry", map[string]string{"1.0.0-alpha.5": "2026-12-05", "1.0.0-alpha.4": "2026-12-04", "1.0.0-alpha.3": "2026-12-03", "1.0.0-alpha.2": "2026-12-02", "1.0.0-alpha.1": "2026-12-01"}, false,
			[]string{"the tag v1.0.0-alpha.5 has no entry"}, nil},
	} {
		problems, waiting := tagProblems(entries, c.tags, c.landed)
		if !slices.Equal(problems, c.problems) || !slices.Equal(waiting, c.waiting) {
			t.Errorf("%s: problems %q and waiting %q, want %q and %q", c.name, problems, waiting, c.problems, c.waiting)
		}
	}
}

// TestTheApprovalsPageHoldsBothChecks reads the three files the page asks a
// reader to save: a policy for the change that covers the cost check's own
// files, a policy Costroid accepts, and a ruleset that requires both checks,
// each from the app that posts it.
func TestTheApprovalsPageHoldsBothChecks(t *testing.T) {
	page := read(t, "../../docs/claude-approvals.md")
	change := yamlBlock.FindStringSubmatch(section(t, page, "The rules for the change"))
	cost := yamlBlock.FindStringSubmatch(section(t, page, "The rules for its cost"))
	_, after, opened := strings.Cut(section(t, page, "Require both"), "\n```json\n")
	ruleset, _, closed := strings.Cut(after, "\n```\n")
	if change == nil || cost == nil || !opened || !closed {
		t.Fatal("the page lacks one of its three files")
	}

	var approvals struct {
		Version int
		Rules   []struct{ Paths []string }
	}
	if err := yaml.Unmarshal([]byte(change[1]), &approvals); err != nil {
		t.Fatal(err)
	}
	if approvals.Version != 1 || len(approvals.Rules) != 1 || !slices.Equal(approvals.Rules[0].Paths, []string{"**"}) {
		t.Errorf("the rule for the change does not cover every file, costroid.yml and the workflows among them: %+v", approvals)
	}

	settings, err := policy.ParseSettings([]byte(cost[1]))
	if err != nil {
		t.Fatal(err)
	}
	for _, budget := range []string{"run_budget_usd", "pr_budget_usd"} {
		if _, set := settings.Amounts[budget]; !set {
			t.Errorf("costroid.yml on the page sets no %s", budget)
		}
	}

	type check struct {
		Context       string `json:"context"`
		IntegrationID int    `json:"integration_id"`
	}
	var branch struct {
		Enforcement string
		Rules       []struct {
			Type       string
			Parameters struct {
				Checks []check `json:"required_status_checks"`
			}
		}
	}
	if err := json.Unmarshal([]byte(ruleset), &branch); err != nil {
		t.Fatal(err)
	}
	want := []check{{"Claude Approvals", 1236702}, {"costroid", 15368}}
	if branch.Enforcement != "active" || len(branch.Rules) != 1 || branch.Rules[0].Type != "required_status_checks" ||
		!slices.Equal(branch.Rules[0].Parameters.Checks, want) {
		t.Errorf("the ruleset does not require both checks: %+v", branch)
	}
}
