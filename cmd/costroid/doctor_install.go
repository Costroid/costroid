package main

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// defaultInstallHosts are the hosts a default install of Costroid reaches, by
// the action's install step, cosign-installer and the GitLab template: the
// release and cosign on github.com, the host github.com sends a release
// download to, and Sigstore's TUF repository, which cosign reads its trusted
// root from.
const defaultInstallHosts = "github.com, release-assets.githubusercontent.com and tuf-repo-cdn.sigstore.dev"

// mirrorDocs is the page that installs with no outbound access.
const mirrorDocs = "https://docs.costroid.com/mirror shows how to use a mirror where a network blocks them"

// mirrorNamed is one place a file installs Costroid, and the mirror it names
// there, or none.
type mirrorNamed struct {
	at, value string
}

// installHostsLine says what an install of Costroid reaches, read from the
// files alone: the hosts of a default install, and each mirror a workflow's
// step or a template names. It tests no network and never fails or warns. A
// repository whose files install no Costroid gets no line.
func installHostsLine(flows []workflow, templates []installTemplate, on string) []finding {
	var named, unnamed []string
	if on != githubHost {
		for _, template := range templates {
			if template.mirror.value == "" {
				unnamed = append(unnamed, template.path)
				continue
			}
			named = append(named, fmt.Sprintf("%s:%d names the mirror %s", template.path, template.mirror.line, template.mirror.value))
		}
	} else {
		for _, flow := range flows {
			steps := actionSteps(flow)
			if len(steps) == 0 && len(flow.costroid) > 0 {
				unnamed = append(unnamed, flow.path)
			}
			for _, step := range steps {
				if step.value == "" {
					unnamed = append(unnamed, step.at)
					continue
				}
				named = append(named, step.at+" names the mirror "+step.value)
			}
		}
	}
	if len(named)+len(unnamed) == 0 {
		return nil
	}
	if len(named) == 0 {
		if on == gitlabHost {
			return []finding{ok("installing Costroid downloads from %s, unless a CI/CD variable sets COSTROID_MIRROR, which doctor cannot read: %s", defaultInstallHosts, mirrorDocs)}
		}
		return []finding{ok("installing Costroid downloads from %s: %s", defaultInstallHosts, mirrorDocs)}
	}
	line := strings.Join(named, ", ")
	switch len(unnamed) {
	case 0:
	case 1:
		line += ", and " + unnamed[0] + " names none, so it downloads from " + defaultInstallHosts
	default:
		line += ", and " + joinNames(unnamed) + " name none, so they download from " + defaultInstallHosts
	}
	return []finding{ok("%s", line)}
}

// actionSteps lists each step of a workflow that runs Costroid's action, by
// its file and line, with the mirror its input names, or none.
func actionSteps(flow workflow) []mirrorNamed {
	var steps []mirrorNamed
	jobs := field(flow.root, "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return nil
	}
	for i := 1; i < len(jobs.Content); i += 2 {
		list := field(jobs.Content[i], "steps")
		if list == nil || list.Kind != yaml.SequenceNode {
			continue
		}
		for _, step := range list.Content {
			uses := field(step, "uses")
			if uses == nil || !costroidUses.MatchString(uses.Value) {
				continue
			}
			named := mirrorNamed{at: fmt.Sprintf("%s:%d", flow.path, uses.Line)}
			if mirror := field(field(step, "with"), "mirror"); mirror != nil {
				named.value = mirror.Value
			}
			steps = append(steps, named)
		}
	}
	return steps
}
