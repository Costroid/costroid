package main

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/recipelint"
)

// serverHost is the host of a repository whose workflows run on a GitHub
// Enterprise Server.
const serverHost = "github-server"

const (
	serverInitFix = "run " + serverInitCommand + ", which writes the workflow for a server"
	hostedFix     = "name the labels of a runner of your own, or keep the label where a runner of your own has it"
)

var (
	workflowDirectory = regexp.MustCompile(`(?m)^ +TF_DIRECTORY: *(.*?) *$`)
	installsVersion   = regexp.MustCompile(`(?m)^ +COSTROID_VERSION: `)
	installsCommit    = regexp.MustCompile(`(?m)^ +COSTROID_COMMIT: `)
)

// serverTemplates are the workflows that install Costroid themselves, as the one
// for a server does, in place of a call of Costroid's action. On github.com a
// team can do that too, so there only the one for a server is meant.
func serverTemplates(root string, flows []workflow, address string) ([]installTemplate, error) {
	var names []string
	for _, flow := range flows {
		if flow.installs && (gitHubServer(address) != "" || recipelint.ForServer(flow.root)) {
			names = append(names, flow.path)
		}
	}
	templates, err := readTemplates(root, templateVariable, names)
	for i := range templates {
		templates[i].agent = noAgent
	}
	return templates, err
}

// onServerOf reports whether the repository runs its workflows on a server: the
// remote origin is on one, and is GitHub's by its name or by a workflow that
// calls Costroid.
func onServerOf(address string, flows []workflow) bool {
	server := gitHubServer(address)
	return strings.Contains(server, githubHost) ||
		server != "" && slices.ContainsFunc(flows, func(flow workflow) bool { return len(flow.costroid) > 0 })
}

// serverWorkflowLines name what each workflow of Costroid asks for that the
// host does not have. A workflow for a server fails on github.com too, which
// refuses the artifact actions a server takes.
func serverWorkflowLines(root string, flows []workflow, templates []installTemplate, address string) []finding {
	onDotCom := address != "" && gitHubServer(address) == "" && strings.Contains(remoteServer(address), githubHost)
	var lines []finding
	found := false
	for _, flow := range flows {
		if !flow.installs && len(flow.costroid) == 0 {
			continue
		}
		found = true
		if onDotCom {
			if recipelint.ForServer(flow.root) {
				lines = append(lines, fail(flow.path+" is for a GitHub Enterprise Server, and github.com refuses version 3 of the artifact actions", "delete it, then "+initFix(root, githubHost)))
			}
			continue
		}
		gaps := recipelint.ServerGaps(flow.root)
		at := func(gap recipelint.ServerGap) string {
			return fmt.Sprintf("%s:%d: %s", flow.path, gap.Line, gap.Message)
		}
		// Another file takes the place of one the server refuses, so the first
		// reason is enough.
		if refused := slices.IndexFunc(gaps, func(gap recipelint.ServerGap) bool { return gap.Refused }); refused >= 0 {
			lines = append(lines, fail(at(gaps[refused]), serverInitFix))
			continue
		}
		for _, gap := range gaps {
			lines = append(lines, warn(at(gap), hostedFix))
		}
	}
	if !found {
		return []finding{warn("no workflow in "+defaultWorkflows+" installs Costroid", serverInitFix)}
	}
	for _, template := range templates {
		if match := workflowDirectory.FindSubmatch(template.source); match != nil {
			directories := listDirectories(template.source)
			if len(directories) == 0 {
				directories = strings.Split(strings.Trim(string(match[1]), `"'`), ",")
			}
			for _, directory := range directories {
				lines = append(lines, planSettingLines(root, template.path, map[string]string{"plan": terraformPlan, "TF_DIRECTORY": strings.TrimSpace(directory)})...)
			}
		}
	}
	return lines
}

// serverLines try the server from this machine: the API a job names, or the one
// the remote's address does.
func serverLines(ctx context.Context, host doctorHost, address string) []finding {
	api := ""
	if gitHubServer(address) != "" {
		api = serverAPI(address)
	}
	if named := host.getenv("GITHUB_API_URL"); strings.HasSuffix(named, "/api/v3") {
		api = named
	}
	if !strings.HasPrefix(api, "https://") {
		return nil
	}
	return []finding{serverLine(ctx, host, api)}
}
