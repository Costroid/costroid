package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	catalogdata "github.com/Costroid/costroid/catalog"
)

// renamingWorkflow names a model of its own in each place doctor reads one,
// beside models the catalog prices, a value doctor does not resolve, and a
// -m that is no agent's.
const renamingWorkflow = `name: agents
on: pull_request
env:
  ANTHROPIC_MODEL: claude-haiku-5-5
jobs:
  claude:
    runs-on: ubuntu-latest
    steps:
      - run: |
          python -m pytest
          costroid run --budget-usd 5 -- claude -p \
            --model corp-claude-opus "Fix the failing test."
      - uses: anthropics/claude-code-action@0000000000000000000000000000000000000000
        with:
          claude_args: --max-budget-usd 5 --model us.anthropic.claude-opus-5-5
      - run: codex exec -m "${{ vars.MODEL }}" "Fix the failing test."
      - run: opencode run --model anthropic/claude-haiku-5-5 "Fix the failing test."
  codex:
    runs-on: ubuntu-latest
    env:
      ANTHROPIC_MODEL: corp-claude-opus
    steps:
      - uses: openai/codex-action@0000000000000000000000000000000000000000
        with:
          model: my-gpt-deployment
      - run: codex exec --model=gpt-6.1-sol "Fix the failing test."
`

// modelWarning is the line doctor prints of a model a workflow names that no
// sheet prices and no entry names.
func modelWarning(workflow, model, suggestion string) string {
	line := "warn: " + workflow + " names the model " + model + ", which no sheet of catalog " + catalogdata.Version +
		" prices and no entry of prices.models in costroid.yml names, so its requests are priced at the sheet's fallback: if " + model +
		" is a name your gateway or cloud gives a model, say which model it is under prices.models in costroid.yml, as " + namesPage + " shows"
	if suggestion != "" {
		line += "; it reads as " + suggestion
	}
	return line
}

// modelWarnings are the lines doctor printed of models a workflow names.
func modelWarnings(stdout string) []string {
	var lines []string
	for line := range strings.Lines(stdout) {
		if strings.Contains(line, " names the model ") {
			lines = append(lines, strings.TrimSuffix(line, "\n"))
		}
	}
	return lines
}

// TestDoctorSaysANewVersionTakesTheNearestPrice holds doctor to send a workflow
// that names a version newer than the catalog's to a newer release, and never to
// prices.models, since the name is the provider's own.
func TestDoctorSaysANewVersionTakesTheNearestPrice(t *testing.T) {
	const workflow = ".github/workflows/agents.yml"
	root := doctorRepository(t, map[string]string{
		".github/workflows/costroid.yml": pinnedRecipe(t, "github-claude-code.yml", "claude"),
		workflow: "on: pull_request\njobs:\n  agent:\n    runs-on: ubuntu-latest\n    steps:\n" +
			"      - run: claude -p --model claude-opus-5-99 \"Fix the failing test.\"\n" +
			"      - run: opencode run --model openai/gpt-6.99-sol \"Fix the failing test.\"\n",
	})
	warning := func(workflow, version, model string) string {
		return "warn: " + workflow + " names the model " + model + ", which no sheet of catalog " + version +
			" prices, so its requests take the price of the nearest version a sheet does"
	}
	const fix = ": install the newest release, whose catalog may price it"
	_, stdout, stderr := runDoctor(t, root, ghHost("", ""))
	want := []string{
		warning(workflow, catalogdata.Version, "claude-opus-5-99") + fix,
		warning(workflow, catalogdata.Version, "openai/gpt-6.99-sol") + fix,
	}
	if got := modelWarnings(stdout); !slices.Equal(got, want) {
		t.Errorf("doctor warns\n%s\nwant\n%s\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"), stderr)
	}
	troubleshootingLists(t, warning("<workflow>", "<version>", "<model>"))
}

// TestDoctorWarnsOfAWorkflowModelNoSheetPrices runs doctor on a repository
// whose workflow names models in each place doctor reads one. It warns of
// each model no sheet prices, once, with where to name it, and with the entry
// to write for a cloud's id. It says nothing of a model a sheet prices, of
// one an OpenCode model names on its sheet, of a value it does not resolve,
// or of -m on a command that is no agent's. An entry of prices.models in
// costroid.yml ends the warning for its name. docs/troubleshooting.md lists
// the line.
func TestDoctorWarnsOfAWorkflowModelNoSheetPrices(t *testing.T) {
	const workflow = ".github/workflows/agents.yml"
	files := map[string]string{
		".github/workflows/costroid.yml": pinnedRecipe(t, "github-claude-code.yml", "claude"),
		workflow:                         renamingWorkflow,
	}
	root := doctorRepository(t, files)
	_, stdout, stderr := runDoctor(t, root, ghHost("", ""))
	want := []string{
		modelWarning(workflow, "corp-claude-opus", ""),
		modelWarning(workflow, "us.anthropic.claude-opus-5-5", "anthropic/claude-opus-5-5"),
		modelWarning(workflow, "my-gpt-deployment", ""),
	}
	if got := modelWarnings(stdout); !slices.Equal(got, want) {
		t.Errorf("doctor warns\n%s\nwant\n%s\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"), stderr)
	}

	writeFile(t, filepath.Join(root, "costroid.yml"), "prices:\n  models:\n    - name: corp-claude-opus\n      price_as: anthropic/claude-opus-5-5\n")
	_, stdout, stderr = runDoctor(t, root, ghHost("", ""))
	if got := modelWarnings(stdout); !slices.Equal(got, want[1:]) {
		t.Errorf("with an entry for corp-claude-opus doctor warns\n%s\nwant\n%s\n%s", strings.Join(got, "\n"), strings.Join(want[1:], "\n"), stderr)
	}

	fact, _, _ := strings.Cut(modelWarning("<workflow>", "<model>", ""), ": if ")
	troubleshootingLists(t, strings.Replace(fact, "catalog "+catalogdata.Version, "catalog <version>", 1))
}
