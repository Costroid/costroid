package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/mcpserver"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/status"
)

// ledgerTokenVariable holds the bearer ledger_pull sends to the ledger.
const ledgerTokenVariable = "COSTROID_LEDGER_TOKEN"

var (
	errMCPArguments  = errors.New("mcp takes no argument")
	errTrustKeyAlone = errors.New("--trust-key checks a bundle someone signed, so it needs --prices, which names the bundle")
)

var mcpHelp = cli.Page{
	Command: "mcp",
	Summary: `mcp answers the Model Context Protocol on stdin and stdout, so an agent can
ask what its run has cost while it works, and what its change will cost.`,
	Usage: []string{
		"costroid mcp [--repo OWNER/NAME] [--ledger URL] [--prices DIR]",
		"             [--trust-key FILE]",
	},
	Examples: []string{
		"costroid mcp",
		"costroid mcp --repo example/api --ledger https://ledger.example",
	},
	Flags: []cli.Row{
		{"--repo OWNER/NAME", "the repository as owner/name"},
		{"--ledger URL", "the URL of a costroid serve"},
		{"--prices DIR", "the prices change_cost reads, as costroid prices build wrote them; those costroid infra estimate kept, unless given"},
		{"--trust-key FILE", "the public key those prices must be signed with"},
	},
	Sections: []cli.Section{
		{Heading: "Tools", Body: []cli.Block{
			cli.Text("Its five tools only read:"),
			cli.Rows{
				{"run_status", `the status file costroid run writes: the spend so far,
the cap, what is left and what holds it`},
				{"pull_result", `the result object of the newest costroid check run on a
pull request's head commit, as costroid result reads it`},
				{"policy_check", `the verdict costroid policy gives on a rows file and a
costroid.yml`},
				{"change_cost", `what a plan or a change to Kubernetes manifests costs a
month, and one word by the base branch's costroid.yml: fine, warn or stop`},
				{"ledger_pull", "GET /v1/pulls/{pr} on the costroid serve --ledger names"},
			},
			cli.Text("Every amount in an answer is a decimal string beside its currency."),
		}},
		{Heading: "What each tool reaches", Body: []cli.Block{cli.Text(`pull_result reads GitHub with GITHUB_TOKEN, and the repository from --repo,
else GITHUB_REPOSITORY, else the GitHub repository the git remote origin
names, or the only remote. ledger_pull sends COSTROID_LEDGER_TOKEN, an ingest
key or a CI job's OIDC token, as its bearer, and asks for
github.com/OWNER/NAME unless the agent names another repository. --ledger must
be https, or http on a loopback address. The agent names a pull request and
never a host, so no token goes anywhere the command line did not name.
policy_check and change_cost read files inside the repository mcp was started
in, or inside its directory outside a repository: a rows file, a plan, a
costroid.yml or a policy pack anywhere else is refused, through a symbolic
link too. change_cost runs no Terraform and opens no connection. It reads
costroid.yml at the base branch as the clone last fetched it, and the prices
that costroid infra estimate kept on this machine in the last 7 days, or those
of --prices, which the agent cannot name.`)}},
		{Heading: "In Claude Code", Body: []cli.Block{
			cli.Text("To add it to Claude Code:"),
			cli.Lines{"claude mcp add costroid -- costroid mcp"},
		}},
	},
	Environment: []cli.Block{cli.Rows{
		{"GITHUB_TOKEN", "the token pull_result reads GitHub with"},
		{"GITHUB_REPOSITORY", "the repository, when --repo is not given"},
		{ledgerTokenVariable, "the bearer ledger_pull sends"},
		{status.FileVariable, "the status file run_status reads"},
	}},
	Exits: []cli.Row{
		{"0", "the client closed the session"},
		cli.UsageExit,
		{"125", "costroid could not read --ledger, or the session failed"},
	},
	Docs: "agents",
}.String()

func mcpCommand(ctx context.Context, args []string, std stdio) int {
	set := flag.NewFlagSet("mcp", flag.ContinueOnError)
	repository := set.String("repo", os.Getenv("GITHUB_REPOSITORY"), "the repository as owner/name")
	ledgerURL := set.String("ledger", "", "the URL of a costroid serve")
	pricesDir := set.String("prices", "", "the prices change_cost reads")
	trustKey := set.String("trust-key", "", "the public key those prices must be signed with")
	if err := parseFlags(set, args, mcpHelp, std.stdout, std.stderr); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return cli.Fail(std.stderr, cli.Mistaken("mcp", err))
	}
	if set.NArg() > 0 {
		return cli.Fail(std.stderr, cli.Mistaken("mcp", errMCPArguments))
	}
	if *trustKey != "" && *pricesDir == "" {
		return cli.Fail(std.stderr, cli.Mistaken("mcp", errTrustKeyAlone))
	}
	if err := repositoryFlag(set, *repository); err != nil {
		return cli.Fail(std.stderr, cli.Mistaken("mcp", err))
	}
	root, err := workingRoot()
	if err != nil {
		return cli.Fail(std.stderr, err)
	}
	coster := changeCoster{root: root, pricesDir: *pricesDir, trustKey: *trustKey, now: time.Now}
	options := mcpserver.Options{
		Version: version,
		Getenv:  os.Getenv,
		Result:  resultTarget{repository: *repository}.newest,
		Policy: func(ctx context.Context, request mcpserver.PolicyRequest) (policy.Verdict, error) {
			return policyAnswer(ctx, root, request)
		},
		Cost: coster.answer,
	}
	if *ledgerURL != "" {
		ledger, err := mcpserver.NewLedger(*ledgerURL, os.Getenv(ledgerTokenVariable), ledgerRepository(*repository))
		if err != nil {
			return cli.Fail(std.stderr, err)
		}
		options.Ledger = ledger
	}
	err = mcpserver.Serve(ctx, options, std.stdin, std.stdout)
	if err != nil && !errors.Is(err, context.Canceled) {
		return cli.Fail(std.stderr, err)
	}
	return 0
}

// ledgerRepository names a GitHub repository as the ledger keys it.
func ledgerRepository(repository string) string {
	if repository == "" {
		return ""
	}
	return "github.com/" + strings.ToLower(repository)
}

// workingRoot is the root of the git working tree the current directory is
// in, or the current directory outside one, with every symbolic link
// resolved: the directory policy_check and change_cost read files inside.
func workingRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("read the current directory: %w", err)
	}
	command := exec.Command("git", "rev-parse", "--show-toplevel")
	command.Dir = dir
	if output, err := command.Output(); err == nil {
		dir = strings.TrimSpace(string(output))
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", fmt.Errorf("read the repository's root: %w", err)
	}
	return root, nil
}

// inside refuses to a tool a path whose file, once every symbolic link is
// resolved, is outside root. A file that does not exist is judged by its directory, so
// the reading that follows can say it does not exist.
func inside(tool, root, what, path string) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("read the path %s names: %w", what, err)
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		resolved, err = filepath.EvalSymlinks(filepath.Dir(absolute))
		resolved = filepath.Join(resolved, filepath.Base(absolute))
	}
	if err != nil {
		return fmt.Errorf("read the path %s names: %w", what, err)
	}
	if relative, err := filepath.Rel(root, resolved); err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%s reads files inside %s, and %s names %s, which is outside it", tool, root, what, path)
	}
	return nil
}

// policyAnswer gives the verdict costroid policy gives, by reading the same
// flags through the same parser. It reads no file outside root.
func policyAnswer(ctx context.Context, root string, request mcpserver.PolicyRequest) (policy.Verdict, error) {
	args := []string{"--rows", request.Rows}
	for _, option := range []struct{ name, value string }{
		{"--config", request.Config},
		{"--workflow-added", request.WorkflowAdded},
		{"--at", request.At},
	} {
		if option.value != "" {
			args = append(args, option.name, option.value)
		}
	}
	flags, err := parsePolicy(args, io.Discard, io.Discard)
	if err != nil {
		return policy.Verdict{}, err
	}
	// The server's standard input carries the protocol, so it holds no rows.
	if flags.rows.onStandardInput() {
		return policy.Verdict{}, errors.New("rows names a file: standard input carries the MCP session")
	}
	if err := inside(mcpserver.PolicyCheck, root, "rows", flags.rows.path); err != nil {
		return policy.Verdict{}, err
	}
	if err := inside(mcpserver.PolicyCheck, root, "config", flags.config); err != nil {
		return policy.Verdict{}, err
	}
	if pack := policy.ConfigFromFile(flags.config).PackPath(); pack != "" {
		path := filepath.Join(filepath.Dir(flags.config), filepath.FromSlash(pack))
		if err := inside(mcpserver.PolicyCheck, root, "policy_pack in "+flags.config, path); err != nil {
			return policy.Verdict{}, err
		}
	}
	flags.rows = flags.heldToConfig()
	return offlineVerdict(ctx, flags)
}
