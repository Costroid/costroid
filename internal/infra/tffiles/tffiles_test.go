package tffiles

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
)

// write writes files into a new directory, and answers it.
func write(t testing.TB, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func read(t testing.TB, directory string) (map[string]any, map[string]string) {
	t.Helper()
	configuration, err := Read(directory, "")
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(configuration.JSON, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded, configuration.Unread
}

// at walks a decoded configuration by keys and by places in a list.
func at(t testing.TB, value any, path ...any) any {
	t.Helper()
	for _, step := range path {
		switch step := step.(type) {
		case string:
			value = value.(map[string]any)[step]
		case int:
			value = value.([]any)[step]
		}
	}
	return value
}

// TestReadWritesTheFormOfTerraformsOwnJSON reads what the JSON of Terraform
// states of the same files.
func TestReadWritesTheFormOfTerraformsOwnJSON(t *testing.T) {
	got, unread := read(t, write(t, map[string]string{
		"main.tf": `
terraform {
  required_providers {
    aws = { source = "hashicorp/aws", version = "~> 6.0" }
  }
}
resource "aws_instance" "web" {
  count         = 2
  instance_type = "t3.micro"
  subnet_id     = aws_subnet.a[0].id
  tags          = { Name = "web-${count.index}", Of = local.team }
  root_block_device {
    volume_size = 1 + 7
    kms_key_id  = var.key
  }
  dynamic "ebs_block_device" {
    for_each = [1]
    content {}
  }
  lifecycle { ignore_changes = [tags] }
}
resource "aws_eip" "east" {
  provider = aws.east
  for_each = toset(["a"])
  domain   = data.aws_vpc.main.tags["kind"]
}
variable "key" { default = null }
output "id" { value = module.net.ids[0] }
module "net" {
  source    = "./net"
  name      = "n"
  providers = { aws = aws.east }
}
`,
		// Read last, though the resources above use it.
		"providers.tf": "provider \"aws\" {\n  region = var.region\n}\nprovider \"aws\" {\n  alias = \"east\"\n  region = \"us-east-1\"\n}\n",
		"net/main.tf":  "resource \"aws_subnet\" \"a\" {\n}\nvariable \"name\" {\n}\noutput \"ids\" {\n  value = aws_subnet.a[*].id\n}\n",
	}))
	if len(unread) != 0 {
		t.Errorf("unread: %v", unread)
	}
	refs := func(names ...any) map[string]any { return map[string]any{"references": names} }
	constant := func(value any) map[string]any { return map[string]any{"constant_value": value} }
	root := at(t, got, "root_module")
	for name, c := range map[string]struct {
		path []any
		want any
	}{
		"the resource": {[]any{"resources", 0}, map[string]any{
			"address": "aws_instance.web", "mode": "managed", "type": "aws_instance", "name": "web", "provider_config_key": "aws",
			"expressions": map[string]any{
				"instance_type":     constant("t3.micro"),
				"subnet_id":         refs("aws_subnet.a[0].id", "aws_subnet.a[0]", "aws_subnet.a"),
				"tags":              refs("count.index", "local.team"),
				"root_block_device": []any{map[string]any{"volume_size": constant(8.0), "kms_key_id": refs("var.key")}},
			},
		}},
		"its for_each":     {[]any{"resources", 1, "for_each_expression"}, map[string]any{}},
		"a data source":    {[]any{"resources", 1, "expressions", "domain"}, refs(`data.aws_vpc.main.tags["kind"]`, "data.aws_vpc.main.tags", "data.aws_vpc.main")},
		"a named provider": {[]any{"resources", 1, "provider_config_key"}, "aws.east"},
		"a variable":       {[]any{"variables", "key"}, map[string]any{"default": nil}},
		"an output":        {[]any{"outputs", "id", "expression"}, refs("module.net.ids[0]", "module.net.ids", "module.net")},
		"a call":           {[]any{"module_calls", "net", "expressions"}, map[string]any{"name": constant("n")}},
		"what it is given": {[]any{"module_calls", "net", "module", "resources", 0, "provider_config_key"}, "aws.east"},
		"a splat":          {[]any{"module_calls", "net", "module", "outputs", "ids", "expression"}, refs("aws_subnet.a")},
	} {
		if got := at(t, root, c.path...); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s is %#v, want %#v", name, got, c.want)
		}
	}
	if got := at(t, got, "provider_config", "aws"); !reflect.DeepEqual(got, map[string]any{"name": "aws", "full_name": "registry.terraform.io/hashicorp/aws", "expressions": map[string]any{"region": refs("var.region")}}) {
		t.Errorf("the provider is %#v", got)
	}
}

// TestReadFindsTheModulesTerraformFetched reads the list terraform get keeps.
func TestReadFindsTheModulesTerraformFetched(t *testing.T) {
	const call = "module \"net\" {\n  source = \"terraform-aws-modules/vpc/aws\"\n}\n"
	files := map[string]string{"main.tf": call}
	_, unread := read(t, write(t, files))
	if want := map[string]string{"module.net.": "the files of module.net are not there: run terraform get first"}; !reflect.DeepEqual(unread, want) {
		t.Errorf("unread: %v, want %v", unread, want)
	}
	files[".terraform/modules/modules.json"] = `{"Modules":[{"Key":"","Source":"","Dir":"."},{"Key":"net","Dir":".terraform/modules/net"},{"Key":"net.inner","Dir":".terraform/modules/net/modules/inner"},{"Key":"gone","Dir":"/etc"}]}`
	files[".terraform/modules/net/main.tf"] = "module \"inner\" {\n  source = \"registry.example.com/a/b/c\"\n}\n"
	files[".terraform/modules/net/modules/inner/main.tf"] = "resource \"aws_eip\" \"a\" {\n}\n"
	got, unread := read(t, write(t, files))
	if address := at(t, got, "root_module", "module_calls", "net", "module", "module_calls", "inner", "module", "resources", 0, "address"); address != "aws_eip.a" || len(unread) != 0 {
		t.Errorf("the module holds %v, unread %v", address, unread)
	}
}

// TestAFileOfAPullRequestEndsNothing reads directories with one file that a
// reader may not take. The rest of the configuration is read, and the file is
// named.
func TestAFileOfAPullRequestEndsNothing(t *testing.T) {
	const kept = "resource \"aws_eip\" \"kept\" {\n}\n"
	many := func(part string, n int) string { return strings.Repeat(part, n) }
	for name, c := range map[string]struct{ file, text, why string }{
		"not HCL":            {"a.tf", "resource {{", "a.tf of the root module cannot be read: it is not HCL"},
		"too big":            {"a.tf", "# " + many("x", maxFile), "a.tf of the root module cannot be read: it is over 1 MiB"},
		"JSON":               {"a.tf.json", "{}", "a.tf.json of the root module cannot be read: it is JSON, and only HCL is read"},
		"brackets":           {"a.tf", "locals {\n  a = " + many("[", 100_000) + many("]", 100_000) + "\n}\n", "a.tf of the root module cannot be read: it nests too deep"},
		"blocks":             {"a.tf", many("a {\n", 50_000) + many("}\n", 50_000), "a.tf of the root module cannot be read: it nests too deep"},
		"strings":            {"a.tf", "locals {\n  a = " + many(`"${`, 50_000) + "1" + many(`}"`, 50_000) + "\n}\n", "a.tf of the root module cannot be read: it nests too deep"},
		"minus signs":        {"a.tf", "locals {\n  a = " + many("-", 500_000) + "1\n}\n", "a.tf of the root module cannot be read: it nests too deep"},
		"a long sum":         {"a.tf", "locals {\n  a = 1" + many("+1", 400_000) + "\n}\n", "a.tf of the root module cannot be read: it nests too deep"},
		"a sum of calls":     {"a.tf", "locals {\n  a = 1" + many("+f(1,1)", 100_000) + "\n}\n", "a.tf of the root module cannot be read: it nests too deep"},
		"a sum in lines":     {"a.tf", "locals {\n  a = (1" + many("\n+1", 300_000) + ")\n}\n", "a.tf of the root module cannot be read: it nests too deep"},
		"choices":            {"a.tf", "locals {\n  a = " + many("a ? 1 : ", 100_000) + "1\n}\n", "a.tf of the root module cannot be read: it nests too deep"},
		"indexes":            {"a.tf", "locals {\n  a = b" + many("[c]", 300_000) + "\n}\n", "a.tf of the root module cannot be read: it nests too deep"},
		"ifs of a template":  {"a.tf", "locals {\n  a = \"" + many("%{if b}", 30_000) + many("%{endif}", 30_000) + "\"\n}\n", "a.tf of the root module cannot be read: it nests too deep"},
		"a number":           {"a.tf", "locals {\n  a = 1e999999999\n}\n", "a.tf of the root module cannot be read: it holds a number that is too large"},
		"one that overrides": {"a_override.tf", "resource \"aws_eip\" \"other\" {\n}\n", "a_override.tf of the root module changes blocks of other files, which is not read"},
		"a backend override": {"backend_override.tf", "terraform {\n  backend \"local\" {}\n}\n", ""},
	} {
		got, unread := read(t, write(t, map[string]string{"main.tf": kept + "resource \"aws_eip\" \"other\" {\n}\n", c.file: c.text}))
		if address := at(t, got, "root_module", "resources", 0, "address"); address != "aws_eip.kept" {
			t.Errorf("%s: the other file's resource is %v", name, address)
		}
		if unread[""] != c.why {
			t.Errorf("%s: unread is %q, want %q", name, unread[""], c.why)
		}
		if held := len(at(t, got, "root_module", "resources").([]any)); held != 1 && strings.HasPrefix(c.file, "a_") {
			t.Errorf("%s: %d resources, want the one that is not overridden", name, held)
		}
	}
	for name, make := range map[string]func(file string) error{
		"a link": func(file string) error { return os.Symlink("/etc/passwd", file) },
		"a pipe": func(file string) error { return syscall.Mkfifo(file, 0o600) },
	} {
		root := write(t, map[string]string{"main.tf": kept})
		if err := make(filepath.Join(root, "a.tf")); err != nil {
			t.Fatal(err)
		}
		if _, unread := read(t, root); unread[""] != "a.tf of the root module cannot be read: it is a link or no file" {
			t.Errorf("%s: unread is %q", name, unread[""])
		}
	}
}

// TestModulesThatCallEachOtherEnd reads modules whose number grows with each
// level, and one that calls itself.
func TestModulesThatCallEachOtherEnd(t *testing.T) {
	files := map[string]string{"main.tf": "module \"m\" {\n  source = \"./m\"\n}\n", "m/main.tf": ""}
	for _, name := range []string{"a", "b"} {
		files["m/main.tf"] += "module \"" + name + "\" {\n  source = \"../m\"\n}\n"
	}
	_, unread := read(t, write(t, files))
	reasons := map[string]bool{}
	for address, why := range unread {
		_, reason, _ := strings.Cut(why, " is left out: ")
		if !strings.HasPrefix(why, strings.TrimSuffix(address, ".")) {
			t.Fatalf("%s: %s", address, why)
		}
		reasons[reason] = true
	}
	if !reasons["the configuration calls modules more than 5000 times"] || !reasons["it is more than 32 modules deep"] || len(reasons) != 2 {
		t.Errorf("the reasons are %v", reasons)
	}
	files["m/main.tf"] += "# " + strings.Repeat("x", maxFile/2) + "\n"
	_, unread = read(t, write(t, files))
	for _, why := range unread {
		if strings.HasSuffix(why, " is left out: the modules, counted at each call, are over 64 MiB") {
			return
		}
	}
	t.Error("no module is left out for its size")
}

// TestALoopIsNotWorkedOut reads loops over constants whose work grows with
// their product.
func TestALoopIsNotWorkedOut(t *testing.T) {
	list := "[" + strings.Repeat("1,", 5000) + "]"
	got, _ := read(t, write(t, map[string]string{"main.tf": "output \"nested\" {\n  value = [for a in " + list + " : [for b in " + list + " : [for c in " + list + " : a]]]\n}\n" +
		"output \"long\" {\n  value = [for a in " + list + " : " + list + "]\n}\noutput \"short\" {\n  value = [for a in [1] : a]\n}\n"}))
	for name, want := range map[string]any{"nested": map[string]any{}, "long": map[string]any{}, "short": map[string]any{"constant_value": []any{1.0}}} {
		if got := at(t, got, "root_module", "outputs", name, "expression"); !reflect.DeepEqual(got, want) {
			t.Errorf("%s is %v, want %v", name, got, want)
		}
	}
}

// TestReadOpensNoModuleOutsideItsBound calls a module outside the bound in each
// way Terraform finds one: by its path, through Terraform's own list and through
// a link. The one inside is still read.
func TestReadOpensNoModuleOutsideItsBound(t *testing.T) {
	const disk = `resource "aws_ebs_volume" "data" { size = 8 }`
	outside := write(t, map[string]string{"disk/main.tf": disk, "modules/modules.json": `{"Modules":[{"Key":"listed","Dir":"inside"}]}`})
	root := write(t, map[string]string{
		"inside/main.tf": disk, "main.tf": `
module "inside" { source = "./inside" }
module "climbs" { source = "` + "../" + filepath.Base(outside) + `/disk" }
module "linked" { source = "./linked" }
module "listed" { source = "example/disk/aws" }`,
		".terraform/modules/modules.json": `{"Modules":[{"Key":"listed","Dir":"` + "../" + filepath.Base(outside) + `/disk"}]}`,
	})
	if err := os.Symlink(filepath.Join(outside, "disk"), filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	held := func(within string) []string {
		t.Helper()
		configuration, err := Read(root, within)
		if err != nil {
			t.Fatal(err)
		}
		var found []string
		for _, name := range []string{"inside", "climbs", "linked", "listed"} {
			if _, unread := configuration.Unread["module."+name+"."]; !unread {
				found = append(found, name)
			}
		}
		return found
	}
	if found := held(""); len(found) != 4 {
		t.Errorf("with no bound, the modules read are %q", found)
	}
	if found := held(root); !reflect.DeepEqual(found, []string{"inside"}) {
		t.Errorf("within %s, the modules read are %q", root, found)
	}
	if _, err := Read(outside+"/disk", root); !errors.Is(err, ErrNone) {
		t.Errorf("a directory outside: %v", err)
	}
}

func TestReadSaysThatADirectoryHoldsNoConfiguration(t *testing.T) {
	if _, err := Read(write(t, map[string]string{"plan.json": "{}"}), ""); !errors.Is(err, ErrNone) {
		t.Errorf("the error is %v", err)
	}
	if _, err := Read(filepath.Join(t.TempDir(), "none"), ""); err == nil || errors.Is(err, ErrNone) {
		t.Errorf("a directory that is not there: %v", err)
	}
}

// FuzzRead reads files a pull request could hold.
func FuzzRead(f *testing.F) {
	for _, seed := range []string{"resource \"a\" \"b\" {\n  c = d.e[0].f\n}\n", "a = \"%{for x in [1]}${x}%{endfor}\"\n", "module \"m\" {\n  source = \"./\"\n}\n", "x = <<EOT\n${1}\nEOT\n"} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		directory := t.TempDir()
		if err := os.WriteFile(filepath.Join(directory, "main.tf"), data, 0o600); err != nil {
			t.Fatal(err)
		}
		configuration, err := Read(directory, "")
		if err != nil || !json.Valid(configuration.JSON) {
			t.Fatalf("%v", err)
		}
	})
}
