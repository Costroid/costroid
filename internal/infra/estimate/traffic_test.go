package estimate

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/infra/usage"
)

// TestDataToAnotherRegionNeedsTheRegionItGoesTo states the data each AWS type
// sends to another Region without the Region, with its own, and with one AWS
// does not have. None has a price, and each is named with the reason.
func TestDataToAnotherRegionNeedsTheRegionItGoesTo(t *testing.T) {
	f := newFixture(t)
	p, _ := readGolden(t, filepath.Join("testdata", "plans", "aws-traffic-typical"))
	for _, address := range []string{
		"aws_instance.api", "aws_autoscaling_group.web", "aws_eks_node_group.main", "aws_ecs_service.app", "aws_ecs_task_set.green", "aws_nat_gateway.main",
		"aws_lb.inner", "aws_lb.site", "aws_alb.old", "aws_elb.classic", "aws_s3_bucket.backups", "aws_ecr_repository.app",
	} {
		for _, c := range []struct{ to, name, reason string }{
			{name: "data to a region not named", reason: "without cross_region_to"},
			{to: "eu-central-1", name: "data to its own region", reason: "the Region the data leaves from"},
			{to: "eu-west-9", name: "data to another region", reason: "sells no data transfer from there to eu-west-9"},
		} {
			stated := "version: 1\nresources:\n  " + address + ":\n    cross_region_gb: 250\n"
			if c.to != "" {
				stated += "    cross_region_to: " + c.to + "\n"
			}
			file, err := usage.Parse([]byte(stated))
			if err != nil {
				t.Fatal(err)
			}
			result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: time.Date(2026, time.December, 15, 12, 0, 0, 0, time.UTC)})
			if err != nil {
				t.Fatal(err)
			}
			resource := resourceOf(t, result, address)
			for _, part := range resource.After {
				if part.Component == "data to another region" {
					t.Errorf("%s prices data to %q", address, c.to)
				}
			}
			if reason := leftOutOf(resource)[c.name]; !strings.Contains(reason, c.reason) {
				t.Errorf("%s to %q leaves out %q for %q, want %q", address, c.to, c.name, reason, c.reason)
			}
		}
	}
}
