package recipelint

import (
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// GitHub ships these actions inside GitHub Enterprise Server, and only the
// server's own administrators can change what a version names there. No later
// version of the artifact actions runs on a server.
const (
	serverUpload   = "actions/upload-artifact@v3"
	serverDownload = "actions/download-artifact@v3"
)

var (
	serverCheckout = regexp.MustCompile(`^actions/checkout@v[1-9][0-9]*$`)
	artifactAction = regexp.MustCompile(`(?i)^actions/(upload|download)-artifact(/[^@]*)?@(.*)$`)
	// hostedLabel is a label of a runner GitHub hosts.
	hostedLabel = regexp.MustCompile(`(?i)^(ubuntu|windows|macos)-`)
	costroidUse = regexp.MustCompile(`(?i)^costroid/costroid(-action)?(/[^@]*)?@`)
)

// serverWorkflow reports a workflow that can run on GitHub Enterprise Server
// alone: it moves its files with version 3 of the artifact actions, which
// github.com refuses, every job names a runner of the company's own, and it
// calls nothing of Costroid's from github.com. There, and only there, the
// actions the server ships may stand by their major version: a commit the server
// does not hold would stop the first run.
func serverWorkflow(root *yaml.Node) bool {
	artifacts, others := false, false
	Uses(root, func(_, value *yaml.Node) {
		switch {
		case value.Value == serverUpload || value.Value == serverDownload:
			artifacts = true
		case artifactAction.MatchString(value.Value) && !shaPin.MatchString(value.Value) || costroidUse.MatchString(value.Value):
			others = true
		}
	})
	return artifacts && !others && !slices.ContainsFunc(entries(field(root, "jobs")), func(job entry) bool {
		return field(job.value, "uses") != nil || len(hostedLabels(job.value)) > 0 || len(runnerLabels(job.value)) == 0
	})
}

// sendsFromServer reports the steps of a job that sends the kept rows from a
// server, where Costroid's action cannot run: a download of the artifact, then
// one script, which takes a ledger's address and audience and no secret.
func sendsFromServer(steps []*yaml.Node) bool {
	if len(steps) != 2 || scalarField(steps[0], "uses") != serverDownload || field(steps[0], "run") != nil || field(steps[1], "uses") != nil {
		return false
	}
	env := entries(field(steps[1], "env"))
	return len(env) == 2 && !slices.ContainsFunc(env, func(variable entry) bool {
		return !slices.Contains([]string{"COSTROID_INGEST_URL", "COSTROID_INGEST_AUDIENCE"}, variable.key.Value) || variable.value.Value != "${{ vars."+variable.key.Value+" }}"
	})
}

// shippedWithServer reports a reference that may stand by its major version in
// a workflow of a server.
func shippedWithServer(ref string) bool {
	return ref == serverUpload || ref == serverDownload || serverCheckout.MatchString(ref)
}

// runnerLabels are the labels a job asks its runner for, written as one, as a
// list or under labels.
func runnerLabels(job *yaml.Node) []*yaml.Node {
	on := resolve(field(job, "runs-on"))
	if on != nil && on.Kind == yaml.MappingNode {
		on = resolve(field(on, "labels"))
	}
	if on == nil {
		return nil
	}
	if on.Kind == yaml.ScalarNode {
		return []*yaml.Node{on}
	}
	return sequence(on)
}

// hostedLabels are the ones that name a runner GitHub hosts, and those an
// expression fills in, which may.
func hostedLabels(job *yaml.Node) []*yaml.Node {
	return slices.DeleteFunc(slices.Clone(runnerLabels(job)), func(label *yaml.Node) bool {
		return !hostedLabel.MatchString(label.Value) && !strings.Contains(label.Value, "${{")
	})
}

// ServerGap is one reason why a workflow does not run on GitHub Enterprise
// Server. Refused says that the server refuses it, and not that it may lack it.
type ServerGap struct {
	Line    int
	Message string
	Refused bool
}

// ServerGaps lists what a workflow asks for that a GitHub Enterprise Server
// does not have.
func ServerGaps(root *yaml.Node) []ServerGap {
	var gaps []ServerGap
	Uses(root, func(key, value *yaml.Node) {
		if match := artifactAction.FindStringSubmatch(value.Value); match != nil {
			release := match[3]
			if shaPin.MatchString(value.Value) {
				_, release, _ = strings.Cut(lineComment(nil, value)+key.LineComment, "#")
			}
			if major, _, _ := strings.Cut(strings.TrimSpace(release), "."); major != "" && major != "v3" {
				gaps = append(gaps, ServerGap{value.Line, value.Value + " runs on github.com alone, and version 3 is the last a server takes", true})
			}
			return
		}
		if costroidUse.MatchString(value.Value) {
			gaps = append(gaps, ServerGap{value.Line, value.Value + " is on github.com, and it moves its files with an artifact action a server refuses", true})
		}
	})
	for _, job := range entries(field(root, "jobs")) {
		for _, label := range hostedLabels(job.value) {
			if hostedLabel.MatchString(label.Value) {
				gaps = append(gaps, ServerGap{label.Line, "the job " + job.key.Value + " asks for the runner " + label.Value + ", and GitHub hosts none for a server", false})
			}
		}
	}
	return gaps
}

// ForServer reports a workflow that runs on GitHub Enterprise Server alone.
func ForServer(root *yaml.Node) bool { return serverWorkflow(root) }
