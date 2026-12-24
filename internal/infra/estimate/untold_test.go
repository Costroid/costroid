package estimate

import (
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/usage"
)

// TestAnUnknownCostBeforeIsSaid holds a removed group whose template the plan
// does not hold: what the month before leaves out has its words.
func TestAnUnknownCostBeforeIsSaid(t *testing.T) {
	result := estimateOf(t, newFixture(t), planText(planning{
		"aws_autoscaling_group.web", "delete",
		`{"id": "web", "desired_capacity": 4, "min_size": 4, "max_size": 4, "availability_zones": ["eu-central-1a"], "launch_template": [{"id": "lt-1", "version": "3"}]}`, "", "", "",
	}), &usage.File{})
	if !slices.ContainsFunc(result.Resources[0].LeftOut, func(left LeftOut) bool {
		return left.Note && left.Component == "what it cost" && strings.Contains(left.Reason, "compute")
	}) {
		t.Errorf("no word on what the removed group cost: %+v", result.Resources[0].LeftOut)
	}
}
