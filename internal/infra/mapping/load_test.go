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

// TestAnOpenSetIsMadeReadyForOnePlanAfterAnother opens the shipped mappings,
// asks for the types of two plans, and finds the first plan's as they were.
func TestAnOpenSetIsMadeReadyForOnePlanAfterAnother(t *testing.T) {
	set, err := Open(mappings.Files)
	if err != nil {
		t.Fatal(err)
	}
	compiled := func(resourceType string) (ready bool) {
		defer func() { ready = recover() == nil }()
		set.Lookup("hashicorp/aws", resourceType)
		return
	}
	if compiled("aws_instance") {
		t.Error("an open set has a mapping ready that no plan named")
	}
	if err := set.Ready([]string{"aws_instance", "aws_iam_role"}); err != nil {
		t.Fatal(err)
	}
	first, _ := set.Lookup("hashicorp/aws", "aws_instance")
	program := first.location
	if err := set.Ready([]string{"aws_ebs_volume", "aws_instance"}); err != nil {
		t.Fatal(err)
	}
	if !compiled("aws_ebs_volume") || compiled("aws_nat_gateway") {
		t.Error("the second plan's types are not the ones made ready")
	}
	if again, _ := set.Lookup("hashicorp/aws", "aws_instance"); again != first || again.location != program {
		t.Error("the mapping of the first plan was read again")
	}
}
