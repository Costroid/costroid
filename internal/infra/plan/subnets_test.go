package plan

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestTheZonesOfManySubnetsAreReadOnce asks for the zone of each of 20,000
// subnets by its id, as the databases and groups of so many networks do. To
// look through all of them for each takes a minute.
func TestTheZonesOfManySubnetsAreReadOnce(t *testing.T) {
	const subnets = 20_000
	var changes strings.Builder
	for n := range subnets {
		if n > 0 {
			changes.WriteString(",")
		}
		side := fmt.Sprintf(`{"id": "subnet-%d", "availability_zone": "eu-central-1%c"}`, n, 'a'+n%3)
		fmt.Fprintf(&changes, `{"address": "aws_subnet.one[%d]", "mode": "managed", "type": "aws_subnet", "name": "one", "index": %d, "provider_name": "registry.terraform.io/hashicorp/aws",
			"change": {"actions": ["no-op"], "before": %s, "after": %s, "after_unknown": {}}}`, n, n, side, side)
	}
	p, err := Parse(fmt.Appendf(nil, `{"format_version": "1.2", "terraform_version": "1.17.3", "complete": true, "errored": false, "resource_changes": [%s], "configuration": {"root_module": {}}}`, &changes))
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	for n := range subnets {
		if zone, ok := p.subnetByID(fmt.Sprintf("subnet-%d", n)); !ok || zone != fmt.Sprintf("eu-central-1%c", 'a'+n%3) {
			t.Fatalf("subnet %d is in %q", n, zone)
		}
	}
	if took := time.Since(started); took > 5*time.Second {
		t.Errorf("asking took %s", took)
	}
	if zone, ok := p.subnetByID("subnet-none"); ok || zone != "" {
		t.Errorf("a subnet the plan does not hold is in %q", zone)
	}
}
