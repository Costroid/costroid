package deploy

import (
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestTheDatedTablesAreCheckedOnlyOnScheduleOrByHand holds the check that a
// mapping's dated table is current to the weekly and manual runs: it fails
// on the date alone, so a pull request that runs the same job never does.
func TestTheDatedTablesAreCheckedOnlyOnScheduleOrByHand(t *testing.T) {
	var workflow struct {
		On   map[string]any `yaml:"on"`
		Jobs map[string]struct {
			If    string `yaml:"if"`
			Steps []struct {
				Name string            `yaml:"name"`
				If   string            `yaml:"if"`
				Env  map[string]string `yaml:"env"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(read(t, filepath.Join(workflows, "infra-goldens.yml")), &workflow); err != nil {
		t.Fatal(err)
	}
	if _, ok := workflow.On["pull_request"]; !ok {
		t.Fatal("the workflow runs on no pull request, so this test proves nothing")
	}
	const onlyScheduled = "github.event_name == 'schedule' || github.event_name == 'workflow_dispatch'"
	found := 0
	for name, job := range workflow.Jobs {
		for _, step := range job.Steps {
			if _, ok := step.Env["COSTROID_CHECK_TABLES"]; !ok {
				continue
			}
			found++
			if step.If != onlyScheduled && job.If != onlyScheduled {
				t.Errorf("%s: step %q checks the dated tables with if %q, so a pull request can run it", name, step.Name, step.If)
			}
		}
	}
	if found == 0 {
		t.Error("no step checks the dated tables")
	}
}
