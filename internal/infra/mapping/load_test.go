package mapping

import (
	"testing"

	"github.com/Costroid/costroid/internal/infra/mappings"
)

func TestTheShippedMappingsLoad(t *testing.T) {
	set, err := Load(mappings.Files, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, resourceType := range []string{"aws_instance", "aws_ebs_volume", "aws_nat_gateway"} {
		if _, ok := set.Lookup("hashicorp/aws", resourceType); !ok {
			t.Errorf("no mapping for %s", resourceType)
		}
	}
}
