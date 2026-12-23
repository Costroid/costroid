package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// jenkinsVariable finds the settings of a Jenkinsfile's environment that doctor
// reads: the pins, the mirror and where Terraform runs.
var (
	jenkinsVariable  = regexp.MustCompile(`(?m)^ +COSTROID_(VERSION|COMMIT|MIRROR) *= *(.*?) *$`)
	jenkinsDirectory = regexp.MustCompile(`(?m)^ +TF_DIRECTORY *= *['"](.*?)['"] *$`)
	// jenkinsExample is the credential the shipped file names in a comment.
	jenkinsExample = regexp.MustCompile(`(?m)^ *// *string\(credentialsId: 'costroid-aws-key-id'`)
)

// jenkinsPaths are the files a repository keeps its Jenkins pipelines in. A job
// takes a pipeline from any path, so one kept elsewhere is not found.
func jenkinsPaths(root string) []string {
	return globbed(root, "Jenkinsfile*", "*.jenkinsfile", "jenkins/Jenkinsfile*", "jenkins/*.jenkinsfile", "jenkins/*.groovy", ".jenkins/Jenkinsfile*", ".jenkins/*.jenkinsfile", ".jenkins/*.groovy")
}

// globbed are the regular files under root that match the patterns, by slash
// path from it. The patterns are constants, so none is malformed.
func globbed(root string, patterns ...string) []string {
	var paths []string
	for _, pattern := range patterns {
		found, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		for _, file := range found {
			info, err := os.Stat(file)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			if name, err := filepath.Rel(root, file); err == nil {
				paths = append(paths, filepath.ToSlash(name))
			}
		}
	}
	return paths
}

// jenkinsLines name what a pipeline of Jenkins still needs, and what doctor
// cannot read on the server.
func jenkinsLines(root string, templates []installTemplate) []finding {
	var lines []finding
	for _, template := range templates {
		// Terragrunt finds its units itself.
		plan := jenkinsPlan.Find(template.source)
		if match := jenkinsDirectory.FindSubmatch(template.source); match != nil && !bytes.Contains(plan, []byte(terragruntPlan)) {
			for _, directory := range strings.Split(string(match[1]), ",") {
				lines = append(lines, planSettingLines(root, template.path, map[string]string{"plan": terraformPlan, "TF_DIRECTORY": strings.TrimSpace(directory)})...)
			}
		}
		if jenkinsExample.Match(template.source) {
			lines = append(lines, warn(template.path+" names no credential, so the plan reaches no cloud", "name yours in withCredentials, or delete the example there where the agent has a role of its own, as "+jenkinsPage+" says"))
		}
	}
	return append(lines, ok("doctor reads nothing on a Jenkins server; the pipeline needs a credential with the ID costroid-token and a Multibranch Pipeline whose script path is %s, as %s says", strings.Join(templatePaths(templates), " or "), jenkinsPage))
}

func templatePaths(templates []installTemplate) []string {
	paths := make([]string, len(templates))
	for i, template := range templates {
		paths[i] = template.path
	}
	return paths
}
