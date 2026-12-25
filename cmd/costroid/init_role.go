package main

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
	"go.yaml.in/yaml/v3"
)

// heldRole is the sign-in to AWS that a workflow of the repository plans pull
// requests with. arn is empty where the workflow does not say which one role
// the job's ID token opens.
type heldRole struct {
	workflow, arn string
}

var (
	signsInToAWS = regexp.MustCompile(`^aws-actions/configure-aws-credentials@`)
	makesAPlan   = regexp.MustCompile(`(?i)\bplan\b`)
	roleOfAWS    = regexp.MustCompile(`^arn:aws:iam::[0-9]{12}:role/[A-Za-z0-9+=,.@_/-]+$`)
)

// roleHeld finds the role that the workflows of the repository plan with.
// Where they name several, or one the file does not spell out, it names the
// first workflow and no role.
func roleHeld(root string) heldRole {
	const directory = ".github/workflows"
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(directory)))
	if err != nil {
		return heldRole{}
	}
	var held heldRole
	for _, entry := range entries {
		if name := entry.Name(); !entry.Type().IsRegular() || path.Ext(name) != ".yml" && path.Ext(name) != ".yaml" {
			continue
		}
		source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(directory), entry.Name()))
		if err != nil || !startsOnPush(source) {
			continue
		}
		for _, arn := range rolesIn(source) {
			switch {
			case held.workflow == "":
				held = heldRole{path.Join(directory, entry.Name()), arn}
			case held.arn != arn:
				held.arn = ""
			}
		}
	}
	return held
}

// rolesIn lists the roles that the jobs of a workflow plan with, each empty
// where the file does not spell it out. A job of an environment signs in as
// that environment, so its role need not trust another job.
func rolesIn(source []byte) []string {
	var workflow struct {
		Jobs map[string]struct {
			Environment yaml.Node `yaml:"environment"`
			Steps       []struct {
				Uses string    `yaml:"uses"`
				Run  string    `yaml:"run"`
				With yaml.Node `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if yaml.Unmarshal(source, &workflow) != nil {
		return nil
	}
	var roles []string
	for _, job := range workflow.Jobs {
		var opened []string
		plans := false
		for _, step := range job.Steps {
			plans = plans || makesAPlan.MatchString(step.Run) || makesAPlan.MatchString(step.Uses)
			if !signsInToAWS.MatchString(step.Uses) {
				continue
			}
			_, role := mappingPair(&step.With, "role-to-assume")
			_, key := mappingPair(&step.With, "aws-access-key-id")
			if role == nil || key != nil {
				// A stored key opens it, and not the job's token.
				continue
			}
			arn := strings.TrimSpace(role.Value)
			if !roleOfAWS.MatchString(arn) || !job.Environment.IsZero() {
				arn = ""
			}
			opened = append(opened, arn)
		}
		if plans {
			roles = append(roles, opened...)
		}
	}
	return roles
}

// needs is what init says of a plan that signs in with the role, in place of
// how to make one. It keeps what shipped says of the settings.
func (h heldRole) needs(shipped string) string {
	return ownSettings.FindString(shipped) + " " + h.workflow + " plans with an AWS role and stores no key, so this workflow signs in with the same role. The command below names it. Only the plan step gets its credential: Costroid's step does not. The plan reads and changes nothing, so a role that can only read is enough, and " + cli.Documentation + "/infrastructure#sign-in-with-no-stored-key has the commands that make one. With --auth api-key, init writes a stored key."
}

// note says that a workflow signs in with no stored key, where init cannot say
// with which role.
func (h heldRole) note() string {
	return h.workflow + " plans with an AWS role and stores no key. With --auth oidc, init writes such a sign-in here too, and AWS_ROLE_ARN then names the role."
}
