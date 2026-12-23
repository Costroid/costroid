package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// templateStage is the stage the GitLab template puts its jobs in, and
// templateStageLine each line that says so. GitLab gives every pipeline that
// lists no stages of its own that one.
const templateStage = "test"

var templateStageLine = regexp.MustCompile(`(?m)^(  stage: )` + templateStage + `$`)

// plainStage is a name that YAML reads as it stands.
var plainStage = regexp.MustCompile(`^[A-Za-z_.][A-Za-z0-9_. /-]*$`)

// planningStages are the names a pipeline gives the stage a plan belongs in,
// the best first.
var planningStages = []string{"plan", "validate", "lint", "check", "build"}

// gitlabPipeline is what init and doctor read of the pipeline file that
// includes the template.
type gitlabPipeline struct {
	// stages are the ones it lists, and empty where it lists none or a name that
	// this file does not say.
	stages []string
	// placed is true where it states the stage of the template's jobs itself.
	placed bool
	// variables are the names every job gets.
	variables []string
}

// readPipeline reads .gitlab-ci.yml at root. A file that is not there, or that
// init cannot read, states nothing.
func readPipeline(root string) gitlabPipeline {
	var pipeline gitlabPipeline
	source, err := os.ReadFile(repository{root: root}.file(gitlabCI))
	if err != nil {
		return pipeline
	}
	top, err := pipelineRoot(source)
	if err != nil {
		return pipeline
	}
	pipeline.placed = field(field(top, ".costroid-plan"), "stage") != nil && field(field(top, ".costroid-agent"), "stage") != nil
	if variables := field(top, "variables"); variables != nil && variables.Kind == yaml.MappingNode {
		for i := 0; i < len(variables.Content); i += 2 {
			pipeline.variables = append(pipeline.variables, variables.Content[i].Value)
		}
	}
	stages := field(top, "stages")
	if stages == nil || stages.ShortTag() != "!!seq" {
		return pipeline
	}
	for _, stage := range stages.Content {
		if stage.Kind != yaml.ScalarNode {
			pipeline.stages = nil
			return pipeline
		}
		pipeline.stages = append(pipeline.stages, stage.Value)
	}
	return pipeline
}

// lacksStage is true where the pipeline lists its own stages and not the
// template's. GitLab then refuses the whole pipeline, the jobs of the
// repository with it.
func (p gitlabPipeline) lacksStage() bool {
	return len(p.stages) > 0 && !p.placed && !slices.Contains(p.stages, templateStage)
}

// stage is the one of the pipeline's own that the template's jobs go in: the
// one that names a plan, or else the first.
func (p gitlabPipeline) stage() string {
	for _, name := range planningStages {
		if slices.Contains(p.stages, name) {
			return name
		}
	}
	for _, name := range p.stages {
		if name != ".pre" && name != ".post" {
			return name
		}
	}
	return ".pre"
}

// inStage puts the jobs of the template in a stage the pipeline has, and says
// which. It says nothing where the template's own is there.
func (p gitlabPipeline) inStage(recipe []byte) ([]byte, string) {
	if !p.lacksStage() {
		return recipe, ""
	}
	stage := p.stage()
	written := yamlText(stage)
	if !plainStage.MatchString(stage) {
		written = strconv.Quote(stage)
	}
	recipe = templateStageLine.ReplaceAll(recipe, []byte("${1}"+strings.ReplaceAll(written, "$", "$$")))
	recipe = []byte(strings.Replace(string(recipe), "run in the stage "+templateStage+",", "run in the stage "+stage+",", 1))
	return recipe, fmt.Sprintf("costroid: %s lists no stage %s, so Costroid's jobs run in its stage %s", gitlabCI, templateStage, stage)
}
