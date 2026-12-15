package usage

import (
	"strings"
	"testing"
)

func TestTheMostExactKeyThatStatesAValueWins(t *testing.T) {
	f, err := Parse([]byte(`version: 1
resources:
  aws_nat_gateway:
    data_processed_gb: 10
    availability_zones: 2
  module.edge.*:
    data_processed_gb: 20
  module.*:
    data_processed_gb: 30
  module.*.aws_nat_gateway.*:
    data_processed_gb: 40
  module.e*.aws_nat_gateway.*:
    data_processed_gb: 60
  module.edge.aws_nat_gateway.main:
    data_processed_gb: 50
`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ address, key, want, from string }{
		{"module.edge.aws_nat_gateway.main", "data_processed_gb", "50", "module.edge.aws_nat_gateway.main"},
		{"module.edge.aws_nat_gateway.other", "data_processed_gb", "20", "module.edge.*"},
		{"module.core.aws_nat_gateway.main", "data_processed_gb", "30", "module.*"},
		{"module.east.aws_nat_gateway.main", "data_processed_gb", "30", "module.*"},
		{"aws_nat_gateway.main", "data_processed_gb", "10", "aws_nat_gateway"},
		{"module.edge.aws_nat_gateway.main", "availability_zones", "2", "aws_nat_gateway"},
	} {
		value, ok := f.Lookup(tc.address, "aws_nat_gateway", tc.key)
		if !ok || stated(value) != tc.want || value.From != tc.from {
			t.Errorf("%s %s: %+v from %s, want %s from %s", tc.address, tc.key, value, value.From, tc.want, tc.from)
		}
	}
	if _, ok := f.Lookup("aws_instance.web", "aws_instance", "data_processed_gb"); ok {
		t.Error("a key no entry for the resource states was found")
	}
}

func TestAFileThatIsNotAUsageFileIsRefused(t *testing.T) {
	for text, want := range map[string]string{
		"version: 2\nresources: {}\n":                                "states version 2, and this release reads version 1",
		"version: 1\nresources:\n  Not-A-Key:\n    a: 1\n":           `key "Not-A-Key" is not a resource address`,
		"version: 1\nresources:\n  aws_instance:\n    Bad: 1\n":      `"Bad" is not a usage key`,
		"version: 1\nresources:\n  aws_instance:\n    hours: -1\n":   `"-1" is not a number from 0`,
		"version: 1\nresources:\n  aws_instance:\n    hours: [1]\n":  "is not a number or a text",
		"version: 1\nresources:\n  aws_instance:\n    hours: \"\"\n": "is empty",
		"version: 1\nresources: {}\nextra: true\n":                   "field extra not found",
		"version: 1\nresources:\n  aws_instance:\n    hours: true\n": `"true" is not a number or a text`,
	} {
		if _, err := Parse([]byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
}

func TestAKeyNoMappingReadsIsRefused(t *testing.T) {
	declared := func(resourceType, key string) (bool, bool) {
		if resourceType != "aws_nat_gateway" {
			return false, false
		}
		return key == "data_processed_gb", true
	}
	reads := func(key string) bool { return key == "data_processed_gb" || key == "operating_system" }
	for text, want := range map[string]string{
		"version: 1\nresources:\n  aws_nat_gateway:\n    data_processed_gb: 1\n":    "",
		"version: 1\nresources:\n  module.a.*:\n    operating_system: Linux\n":      "",
		"version: 1\nresources:\n  aws_nat_gateway:\n    operating_system: Linux\n": "the usage file's aws_nat_gateway states operating_system, which the mapping of aws_nat_gateway does not read",
		"version: 1\nresources:\n  aws_nat_gateway.main:\n    hours: 1\n":           "states hours, which the mapping of aws_nat_gateway does not read",
		"version: 1\nresources:\n  module.a.*:\n    hours: 1\n":                     "the usage file's module.a.* states hours, which no mapping reads",
	} {
		f, err := Parse([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		err = f.Check(declared, reads)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
}

// stated writes a value as the file stated it.
func stated(v Value) string {
	if v.Number != nil {
		return v.Number.String()
	}
	return v.Text
}
