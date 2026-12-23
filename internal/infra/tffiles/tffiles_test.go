package tffiles

import (
	"errors"
	"os"
	"path/filepath"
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

// TestAFileOfAPullRequestEndsNothing reads directories with one file that a
// reader may not take. What the other file says is read, and the needs say that
// something was not.
func TestAFileOfAPullRequestEndsNothing(t *testing.T) {
	const kept = "resource \"aws_eip\" \"kept\" {\n}\n"
	many := func(part string, n int) string { return strings.Repeat(part, n) }
	held := func(name, root string, want error) {
		t.Helper()
		if _, _, err := parseFile(filepath.Join(root, "a.tf")); !errors.Is(err, want) {
			t.Errorf("%s: the error is %v, want %v", name, err, want)
		}
		if needs := ReadNeeds(root, root); !needs.Unread || len(needs.Types) != 1 {
			t.Errorf("%s: unread is %t, and the types are %v", name, needs.Unread, needs.Types)
		}
	}
	for name, c := range map[string]struct {
		text string
		want error
	}{
		"not HCL":           {"resource {{", errNotHCL},
		"too big":           {"# " + many("x", maxFile), errTooBig},
		"brackets":          {"locals {\n  a = " + many("[", 100_000) + many("]", 100_000) + "\n}\n", errNested},
		"blocks":            {many("a {\n", 50_000) + many("}\n", 50_000), errNested},
		"strings":           {"locals {\n  a = " + many(`"${`, 50_000) + "1" + many(`}"`, 50_000) + "\n}\n", errNested},
		"minus signs":       {"locals {\n  a = " + many("-", 500_000) + "1\n}\n", errNested},
		"a long sum":        {"locals {\n  a = 1" + many("+1", 400_000) + "\n}\n", errNested},
		"a sum of calls":    {"locals {\n  a = 1" + many("+f(1,1)", 100_000) + "\n}\n", errNested},
		"a sum in lines":    {"locals {\n  a = (1" + many("\n+1", 300_000) + ")\n}\n", errNested},
		"choices":           {"locals {\n  a = " + many("a ? 1 : ", 100_000) + "1\n}\n", errNested},
		"indexes":           {"locals {\n  a = b" + many("[c]", 300_000) + "\n}\n", errNested},
		"ifs of a template": {"locals {\n  a = \"" + many("%{if b}", 30_000) + many("%{endif}", 30_000) + "\"\n}\n", errNested},
		"a number":          {"locals {\n  a = 1e999999999\n}\n", errNumber},
	} {
		held(name, write(t, map[string]string{"main.tf": kept, "a.tf": c.text}), c.want)
	}
	root := write(t, map[string]string{"main.tf": kept})
	if err := syscall.Mkfifo(filepath.Join(root, "a.tf"), 0o600); err != nil {
		t.Fatal(err)
	}
	held("a pipe", root, errNotFile)
	root = write(t, map[string]string{"main.tf": kept})
	if err := os.Symlink("/etc/passwd", filepath.Join(root, "a.tf")); err != nil {
		t.Fatal(err)
	}
	held("a link out of the repository", root, errNotFile)
}

// TestALoopIsNotWorkedOut reads loops over constants whose work grows with
// their product.
func TestALoopIsNotWorkedOut(t *testing.T) {
	list := "[" + strings.Repeat("1,", 5000) + "]"
	for name, c := range map[string]struct {
		text string
		want bool
	}{
		"nested": {"[for a in " + list + " : [for b in " + list + " : [for c in " + list + " : a]]]", false},
		"long":   {"[for a in " + list + " : " + list + "]", false},
		"short":  {"[for a in [1] : a]", true},
	} {
		body, _, err := parseFile(filepath.Join(write(t, map[string]string{"a.tf": "a = " + c.text + "\n"}), "a.tf"))
		if err != nil {
			t.Fatal(err)
		}
		if value, ok := constant(body.Attributes["a"].Expr); ok != c.want || ok && string(value) != "[1]" {
			t.Errorf("%s: worked out %t: %s", name, ok, value)
		}
	}
}

// FuzzReadNeeds reads files a pull request could hold.
func FuzzReadNeeds(f *testing.F) {
	for _, seed := range []string{"resource \"a\" \"b\" {\n  c = d.e[0].f\n}\n", "a = \"%{for x in [1]}${x}%{endfor}\"\n", "module \"m\" {\n  source = \"./\"\n}\n", "x = <<EOT\n${1}\nEOT\n", "terraform {\n  backend \"s3\" {\n  }\n}\nvariable \"a\" {\n  validation {\n    condition = contains([\"b\"], var.a)\n  }\n}\n"} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		root := t.TempDir()
		for _, name := range []string{"main.tf", "a.tfvars"} {
			if err := os.WriteFile(filepath.Join(root, name), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if ReadNeeds(root, root) == nil {
			t.Fatal("no needs")
		}
		Values(filepath.Join(root, "a.tfvars"))
	})
}
