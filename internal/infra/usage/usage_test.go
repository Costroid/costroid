package usage

import (
	"os"
	"path/filepath"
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
		value, ok := f.Lookup(Of{Address: tc.address, Type: "aws_nat_gateway"}, tc.key)
		if !ok || stated(value) != tc.want || value.From != tc.from {
			t.Errorf("%s %s: %+v from %s, want %s from %s", tc.address, tc.key, value, value.From, tc.want, tc.from)
		}
	}
	if _, ok := f.Lookup(Of{Address: "aws_instance.web", Type: "aws_instance"}, "data_processed_gb"); ok {
		t.Error("a key no entry for the resource states was found")
	}
}

// TestAzuresOwnTypeNamesAResource reads a file with Azure's types, in any case,
// for a resource named by one. An address of a template with no symbolic names
// has the form of a type.
func TestAzuresOwnTypeNamesAResource(t *testing.T) {
	f, err := Parse([]byte(`version: 1
resources:
  azurerm_mssql_database:
    backup_storage_gb: 1
    long_term_backup_gb: 2
  microsoft.sql/Servers/databases:
    backup_storage_gb: 3
  Microsoft.Sql/servers/databases.*:
    backup_storage_gb: 4
  Microsoft.Sql/servers/databases/shop/stock:
    backup_storage_gb: 5
`))
	if err != nil {
		t.Fatal(err)
	}
	const azure = "Microsoft.Sql/servers/databases"
	for _, tc := range []struct {
		of              Of
		key, want, from string
	}{
		{Of{Address: azure + "/shop/stock", Type: "azurerm_mssql_database", Written: azure}, "backup_storage_gb", "5", azure + "/shop/stock"},
		{Of{Address: azure + ".stock", Type: "azurerm_mssql_database", Written: azure}, "backup_storage_gb", "4", azure + ".*"},
		{Of{Address: azure + "/shop/orders", Type: "azurerm_mssql_database", Written: azure}, "backup_storage_gb", "3", "microsoft.sql/Servers/databases"},
		{Of{Address: "azapi_resource.stock", Type: "azurerm_mssql_database", Written: azure}, "backup_storage_gb", "3", "microsoft.sql/Servers/databases"},
		{Of{Address: "azapi_resource.stock", Type: "azurerm_mssql_database", Written: azure}, "long_term_backup_gb", "2", "azurerm_mssql_database"},
		// The plan of an azurerm resource states no Azure type.
		{Of{Address: "azurerm_mssql_database.stock", Type: "azurerm_mssql_database", Written: ""}, "backup_storage_gb", "1", "azurerm_mssql_database"},
	} {
		value, ok := f.Lookup(tc.of, tc.key)
		if !ok || stated(value) != tc.want || value.From != tc.from {
			t.Errorf("%+v %s: %+v, want %s from %s", tc.of, tc.key, value, tc.want, tc.from)
		}
		if !f.Names(tc.of, tc.key) {
			t.Errorf("the file does not name %s of %+v", tc.key, tc.of)
		}
	}
	// The address goes first though its entry comes after that of the type.
	f, err = Parse([]byte("version: 1\nresources:\n  Microsoft.A/b: {gb: 1}\n  Microsoft.a/B: {gb: 2}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := f.Lookup(Of{Address: "Microsoft.a/B", Written: "Microsoft.A/b"}, "gb"); value.From != "Microsoft.a/B" {
		t.Errorf("the address's value comes from %s", value.From)
	}
}

func TestAFileThatIsNotAUsageFileIsRefused(t *testing.T) {
	for text, want := range map[string]string{
		"version: 3\nresources: {}\n":                                "states version 3, and this release reads versions 1 and 2",
		"version: 1\nresources:\n  Not-A-Key:\n    a: 1\n":           `key "Not-A-Key" is not a resource address`,
		"version: 1\nresources:\n  aws_instance:\n    Bad: 1\n":      `"Bad" is not a usage key`,
		"version: 1\nresources:\n  aws_instance:\n    hours: -1\n":   `"-1" is not a number from 0`,
		"version: 1\nresources:\n  aws_instance:\n    hours: [1]\n":  "is not a number or a text",
		"version: 1\nresources:\n  aws_instance:\n    hours: \"\"\n": "is empty",
		"version: 1\nresources: {}\nextra: true\n":                   "field extra not found",
		"version: 1\nresources:\n  aws_instance:\n    hours: true\n": `"true" is not a number or a text`,
		"version: 1\nresources: {}\n---\nversion: 1\n":               "more than one YAML document",
	} {
		if _, err := Parse([]byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
}

func TestAKeyNoMappingReadsIsRefused(t *testing.T) {
	declared := func(resourceType, key string) (bool, bool) {
		switch resourceType {
		case "aws_nat_gateway":
			return key == "data_processed_gb", true
		case "azurerm_linux_virtual_machine", "azurerm_windows_virtual_machine":
			return key == "os_disk_transactions" || key == "hours" && resourceType == "azurerm_windows_virtual_machine", true
		}
		return false, false
	}
	azure := func(key string) (string, []string) {
		if strings.HasPrefix(key, "Microsoft.Compute/virtualMachines") {
			return "Microsoft.Compute/virtualMachines", []string{"azurerm_linux_virtual_machine", "azurerm_windows_virtual_machine"}
		}
		return "", nil
	}
	reads := func(key string) bool { return key == "data_processed_gb" || key == "operating_system" }
	for text, want := range map[string]string{
		"version: 1\nresources:\n  aws_nat_gateway:\n    data_processed_gb: 1\n":    "",
		"version: 1\nresources:\n  module.a.*:\n    operating_system: Linux\n":      "",
		"version: 1\nresources:\n  aws_nat_gateway:\n    operating_system: Linux\n": "the usage file's aws_nat_gateway states operating_system, which the mapping of aws_nat_gateway does not read",
		"version: 1\nresources:\n  aws_nat_gateway.main:\n    hours: 1\n":           "states hours, which the mapping of aws_nat_gateway does not read",
		"version: 1\nresources:\n  module.a.*:\n    hours: 1\n":                     "the usage file's module.a.* states hours, which no mapping reads",
		// Any type of azurerm the Azure type is priced as may read the key.
		"version: 1\nresources:\n  Microsoft.Compute/virtualMachines:\n    hours: 1\n":                 "",
		"version: 1\nresources:\n  Microsoft.Compute/virtualMachines.api:\n    data_processed_gb: 1\n": "the usage file's Microsoft.Compute/virtualMachines.api states data_processed_gb, which the mapping of Microsoft.Compute/virtualMachines does not read",
	} {
		f, err := Parse([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		err = f.Check(Types{Written: azure, Declared: declared, Reads: reads})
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

// FuzzUsage reads any bytes as a usage file, from the golden plans' files
// on, and looks up a key of each kind of address in it: neither may panic,
// and a value that reads is never both a number and a text.
func FuzzUsage(f *testing.F) {
	paths, err := filepath.Glob(filepath.Join("..", "estimate", "testdata", "plans", "*", "usage.yaml"))
	if err != nil || len(paths) == 0 {
		f.Fatalf("no golden usage files: %v", err)
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Add([]byte("version: 1\nresources:\n  module.edge.*:\n    operating_system: Windows\n  aws_nat_gateway:\n    data_processed_gb: 0.5\n  Microsoft.Web/serverfarms:\n    data_processed_gb: 2\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		file, err := Parse(data)
		if err != nil {
			return
		}
		for _, address := range []string{"aws_instance.web", "module.edge.aws_instance.a[0]", `aws_nat_gateway.main["x"]`} {
			for _, key := range []string{"operating_system", "data_processed_gb", "availability_zones"} {
				value, ok := file.Lookup(Of{Address: address, Type: strings.SplitN(strings.TrimPrefix(address, "module.edge."), ".", 2)[0], Written: "Microsoft.Web/serverfarms"}, key)
				if ok && value.Number != nil && value.Text != "" {
					t.Errorf("%s %s reads as %+v", address, key, value)
				}
			}
		}
	})
}

// TestWhatStaysGoesOnWithTheUseOfItsAddress reads the use of a resource that
// stays beside the one that takes its place: its own entry first, and until one
// states it, that of the address it had.
func TestWhatStaysGoesOnWithTheUseOfItsAddress(t *testing.T) {
	f, err := Parse([]byte(`version: 2
resources:
  aws_cloudwatch_log_group.app:
    ingested_gb: 100
    stored_gb: 500
  aws_cloudwatch_log_group.app (kept):
    ingested_gb: 0
  aws_cloudwatch_log_group.*:
    stored_gb: 7
billed:
  month: 2026-11
  resources:
    aws_cloudwatch_log_group.app:
      queried_gb: 3
`))
	if err != nil {
		t.Fatal(err)
	}
	stays := Of{Address: "aws_cloudwatch_log_group.app (kept)", Type: "aws_cloudwatch_log_group", Replaced: "aws_cloudwatch_log_group.app"}
	for _, tc := range []struct {
		of        Of
		key, want string
	}{
		{stays, "ingested_gb", "0"},
		{stays, "stored_gb", "500"},
		{stays, "queried_gb", "3"},
		{Of{Address: stays.Replaced, Type: stays.Type}, "ingested_gb", "100"},
		{Of{Address: "aws_cloudwatch_log_group.other (kept)", Type: stays.Type, Replaced: "aws_cloudwatch_log_group.other"}, "stored_gb", "7"},
	} {
		if value, ok := f.Lookup(tc.of, tc.key); !ok || stated(value) != tc.want {
			t.Errorf("%s of %s is %+v, want %s", tc.key, tc.of.Address, value, tc.want)
		}
	}
	if _, ok := f.Lookup(Of{Address: "aws_lb.web (kept)", Type: "aws_lb", Replaced: "aws_lb.web"}, "stored_gb"); ok {
		t.Error("a resource has the use of another")
	}
}

// TestAstrayNamesTheAddressesOfNoResource passes over types and what a cluster
// runs, which other plans or a manifest can hold.
func TestAstrayNamesTheAddressesOfNoResource(t *testing.T) {
	f, err := Parse([]byte(`version: 1
resources:
  aws_nat_gateway.egress:
    data_processed_gb: 1
  aws_nat_gateway.egres:
    data_processed_gb: 1
  aws_nat_gateway.empty:
    data_processed_gb:
  module.old.*:
    data_processed_gb: 1
  aws_nat_*:
    data_processed_gb: 1
  aws_lb:
    capacity_unit_hours: 1
  aws:ec2:NatGateway:
    data_processed_gb: 1
`))
	if err != nil {
		t.Fatal(err)
	}
	written := func(key string) (string, []string) {
		if key == "aws:ec2:NatGateway" {
			return key, nil
		}
		return "", nil
	}
	got := strings.Join(f.Astray([]Of{{Address: "aws_nat_gateway.egress", Type: "aws_nat_gateway"}}, written), " ")
	if want := "aws_nat_gateway.egres module.old.*"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}
