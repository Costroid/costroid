package tffiles

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestReadsNamesWhatAPlanReadsBesideItsDirectory lays out a directory whose
// plan reads a module, the module that one calls, files by their paths and
// files by links.
func TestReadsNamesWhatAPlanReadsBesideItsDirectory(t *testing.T) {
	root := write(t, map[string]string{
		"live/main.tf": "module \"a\" {\n  source = \"../modules/a\"\n}\nmodule \"gone\" {\n  source = \"terraform-aws-modules/vpc/aws\"\n}\nmodule \"brought\" {\n  source = \"./.terraform/modules/gone/part\"\n}\n" +
			"locals {\n  shared = yamldecode(file(\"../shared/all.yaml\"))\n  own = file(\"own.txt\")\n  text = \"../no/such/file\"\n}\n",
		"live/own.txt": "x", "shared/all.yaml": "a: 1\n", "shared/other.yaml": "a: 1\n",
		"modules/a/main.tf":      "module \"b\" {\n  source = \"../b\"\n}\nresource \"aws_iam_policy\" \"p\" {\n  policy = templatefile(\"${path.module}/../../policies/${var.name}.json\", {})\n}\n",
		"modules/b/main.tf":      "resource \"aws_vpc\" \"v\" {}\ndata \"archive_file\" \"z\" {\n  source_dir = \"${path.root}/../code\"\n}\n",
		"policies/x.json":        "{}",
		"code/main.py":           "",
		"common/providers.tf":    "provider \"aws\" {}\n",
		"common/templates/x.tpl": "",
	})
	for link, to := range map[string]string{"live/providers.tf": "../common/providers.tf", "modules/b/templates": "../../common/templates"} {
		if err := os.Symlink(to, filepath.Join(root, filepath.FromSlash(link))); err != nil {
			t.Skip("this system makes no link")
		}
	}
	paths, whole := Reads(root, filepath.Join(root, "live"))
	slices.Sort(paths)
	if want := []string{"code", "common/providers.tf", "common/templates", "live/.terraform/modules/gone/part", "modules/a", "modules/b", "policies", "shared/all.yaml"}; !slices.Equal(paths, want) || !whole {
		t.Errorf("the plan reads %q (all of it: %t), want %q", paths, whole, want)
	}
	if err := os.WriteFile(filepath.Join(root, "modules", "b", "main.tf"), []byte("resource {"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, whole := Reads(root, filepath.Join(root, "live")); whole {
		t.Error("a module that cannot be read counts as read")
	}
	if !Holds(filepath.Join(root, "live")) || Holds(filepath.Join(root, "shared")) || Holds(filepath.Join(root, "none")) {
		t.Error("Holds names a directory of Terraform wrong")
	}
}
