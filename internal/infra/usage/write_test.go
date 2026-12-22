package usage

import (
	"errors"
	"strings"
	"testing"
)

const written = `version: 1
resources:
  # Ours, by hand.
  aws_nat_gateway:
    data_processed_gb: 10 # a month, from the bill

  # The one for the workers.
  aws_nat_gateway.egress:
    availability_zones: 3
`

func TestAKeyWithNoValueStatesNothing(t *testing.T) {
	f, err := Parse([]byte(`version: 1
resources:
  aws_nat_gateway:
    data_processed_gb: 10
  aws_nat_gateway.main:
    data_processed_gb:
    availability_zones: ~
`))
	if err != nil {
		t.Fatal(err)
	}
	// The less exact entry that has a value still states it.
	if value, ok := f.Lookup(Of{Address: "aws_nat_gateway.main", Type: "aws_nat_gateway"}, "data_processed_gb"); !ok || stated(value) != "10" || value.From != "aws_nat_gateway" {
		t.Errorf("data_processed_gb: %+v, %v", value, ok)
	}
	if value, ok := f.Lookup(Of{Address: "aws_nat_gateway.main", Type: "aws_nat_gateway"}, "availability_zones"); ok {
		t.Errorf("availability_zones has no value, and states %+v", value)
	}
	for name, want := range map[string]bool{"data_processed_gb": true, "availability_zones": true, "internet_egress_gb": false} {
		if got := f.Names(Of{Address: "aws_nat_gateway.main", Type: "aws_nat_gateway"}, name); got != want {
			t.Errorf("the file names %s: %v", name, got)
		}
	}
	if f.Names(Of{Address: "aws_nat_gateway.other", Type: "aws_nat_gateway"}, "availability_zones") {
		t.Error("another address's key is named for this one")
	}
	// A typing mistake is refused before anyone fills it in.
	err = f.Check(Types{
		Written:  func(string) (string, []string) { return "", nil },
		Declared: func(_, key string) (bool, bool) { return key != "availability_zones", true },
		Reads:    func(string) bool { return true },
	})
	if err == nil || !strings.Contains(err.Error(), "states availability_zones, which") {
		t.Errorf("an empty key no mapping reads: %v", err)
	}
}

func TestAddKeepsEveryLine(t *testing.T) {
	foot := []string{"The guide lists every key."}
	line := func(names ...string) []Line {
		var out []Line
		for _, name := range names {
			out = append(out, Line{Name: name, Comment: []string{"What " + name + " is."}})
		}
		return out
	}
	added := []Block{
		{Key: "aws_nat_gateway.egress", Lines: line("data_processed_gb")},
		{Key: "aws_lb.web", Comment: []string{"Priced without: hours."}, Lines: line("capacity_unit_hours")},
	}
	fresh := `version: 1
resources:
  aws_nat_gateway.egress:
    # What data_processed_gb is.
    data_processed_gb:

  # Priced without: hours.
  aws_lb.web:
    # What capacity_unit_hours is.
    capacity_unit_hours:
`
	for name, tc := range map[string]struct{ text, want string }{
		"under its entry, and after the last": {written, `version: 1
resources:
  # Ours, by hand.
  aws_nat_gateway:
    data_processed_gb: 10 # a month, from the bill

  # The one for the workers.
  aws_nat_gateway.egress:
    # What data_processed_gb is.
    data_processed_gb:
    availability_zones: 3

  # Priced without: hours.
  aws_lb.web:
    # What capacity_unit_hours is.
    capacity_unit_hours:
`},
		"before the foot": {"version: 1\nresources:\n  aws_nat_gateway.egress:\n    availability_zones: 3\n\n# The guide lists every key.\n", `version: 1
resources:
  aws_nat_gateway.egress:
    # What data_processed_gb is.
    data_processed_gb:
    availability_zones: 3

  # Priced without: hours.
  aws_lb.web:
    # What capacity_unit_hours is.
    capacity_unit_hours:

# The guide lists every key.
`},
		"with the indent of the file": {"version: 1\nresources:\n    aws_nat_gateway.egress:\n          availability_zones: 3\n", `version: 1
resources:
    aws_nat_gateway.egress:
          # What data_processed_gb is.
          data_processed_gb:
          availability_zones: 3

    # Priced without: hours.
    aws_lb.web:
      # What capacity_unit_hours is.
      capacity_unit_hours:
`},
		"with no line break at the end, and the version last": {"resources:\n  aws_nat_gateway.egress:\n    availability_zones: 3\nversion: 1", `resources:
  # Priced without: hours.
  aws_lb.web:
    # What capacity_unit_hours is.
    capacity_unit_hours:
  aws_nat_gateway.egress:
    # What data_processed_gb is.
    data_processed_gb:
    availability_zones: 3
version: 1
`},
		"with no entry yet":     {"version: 1\nresources:\n", fresh},
		"with no resources yet": {"version: 1\n", fresh},
	} {
		got, err := Add([]byte(tc.text), foot, added)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if string(got) != tc.want {
			t.Errorf("%s:\n%s\nwant:\n%s", name, got, tc.want)
		}
		// Line breaks of Windows stay, and the lines added get the same.
		windows, err := Add([]byte(strings.ReplaceAll(tc.text, "\n", "\r\n")), foot, added)
		if err != nil || string(windows) != strings.ReplaceAll(string(got), "\n", "\r\n") {
			t.Errorf("%s, with line breaks of Windows: %v\n%q", name, err, windows)
		}
	}
}

func TestAddRefusesALayoutItCannotAddTo(t *testing.T) {
	blocks := []Block{{Key: "aws_lb.web", Lines: []Line{{Name: "capacity_unit_hours"}}}}
	for _, text := range []string{
		"version: 1\nresources: {}\n",
		"version: 1\nresources: {aws_lb: {capacity_unit_hours: 1}}\n",
		"version: 1\nresources:\n  aws_lb.web: {internet_egress_gb: 1}\n",
		"{version: 1, resources: {aws_lb.web: {internet_egress_gb: 1}}}\n",
	} {
		if got, err := Add([]byte(text), nil, blocks); !errors.Is(err, ErrLayout) || got != nil {
			t.Errorf("%q: %v\n%s", text, err, got)
		}
	}
	// A file of the largest size takes no more.
	full := written + "#" + strings.Repeat("x", MaxBytes-len(written)-2) + "\n"
	if _, err := Parse([]byte(full)); err != nil {
		t.Fatal(err)
	}
	if got, err := Add([]byte(full), nil, blocks); err == nil || !strings.Contains(err.Error(), "more keys than fit in a usage file") || got != nil {
		t.Errorf("a file over the largest size: %v, %d bytes", err, len(got))
	}
}

// TestAnyAddressIsWrittenAsTextYAMLReads writes the addresses a plan can
// hold, with the characters a for_each key can: each reads as itself, and no
// comment ends its line early.
func TestAnyAddressIsWrittenAsTextYAMLReads(t *testing.T) {
	for _, address := range []string{
		`aws_lb.web`,
		`aws_lb.web[0]`,
		`module.edge["eu west: a#b"].aws_lb.web["it's"]`,
		`aws_lb.web["C:\\logs"]`,
		`aws_lb.web["<b> & \u0131stanbul, ığüşöç"]`,
		"aws_lb.web[\"a\\nb\"]",
		`module.edge[*].aws_lb.web[*]`,
		`Microsoft.Web/serverfarms.plan`,
		`shop (old)/Microsoft.Web/serverfarms/shop-plan`,
	} {
		text, err := Write([]string{"a head"}, []string{"a foot\nresources: {}"}, []Block{
			{Key: address, Comment: []string{"Of " + address, "one\ntwo\u2028three\r: x"}, Lines: []Line{{Name: "capacity_unit_hours"}}},
		})
		if err != nil {
			t.Errorf("%s: %v", address, err)
			continue
		}
		f, err := Parse(text)
		if err != nil || !f.Names(Of{Address: address, Type: "aws_lb"}, "capacity_unit_hours") || len(f.entries) != 1 {
			t.Errorf("%s: %v:\n%s", address, err, text)
		}
	}
}

func TestUnmatchedNamesWhatIsOfNoUse(t *testing.T) {
	f, err := Parse([]byte(written + "  aws_lb.gone:\n    capacity_unit_hours:\n"))
	if err != nil {
		t.Fatal(err)
	}
	got := f.Unmatched([]Resource{
		{Of{Address: "aws_nat_gateway.egress", Type: "aws_nat_gateway"}, map[string]bool{"data_processed_gb": true}},
		{Of{Address: "aws_nat_gateway.other", Type: "aws_nat_gateway"}, map[string]bool{"data_processed_gb": true}},
	})
	want := []string{
		"aws_lb.gone is no resource of the plan that takes a usage key",
		"aws_nat_gateway.egress states availability_zones, which the plan does not ask for",
	}
	if len(got) != len(want) {
		t.Fatalf("%q", got)
	}
	for _, clause := range want {
		if !strings.Contains(strings.Join(got, "\n"), clause) {
			t.Errorf("no %q in %q", clause, got)
		}
	}
}
