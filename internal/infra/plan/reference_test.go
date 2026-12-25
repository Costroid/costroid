package plan

import (
	"regexp"
	"testing"
)

// reference is what resourceOf reads, as a regular expression.
var reference = regexp.MustCompile(`^((?:data\.)?[a-z][a-z0-9_]*\.[A-Za-z_][A-Za-z0-9_-]*)(\[(?:[0-9]+|"(?:[^"\\]|\\.)*")\])?(?:\.|$)`)

// FuzzResourceOf holds resourceOf to the expression for references in each
// form Terraform writes, for some it never does, and for what fuzzing makes
// of them.
func FuzzResourceOf(f *testing.F) {
	for _, ref := range []string{
		"", ".", "a", "a.", "a.b", "a.b.", "a.b.c", "aws_subnet.a", "aws_subnet.a[0]", "aws_subnet.a[0].id", "aws_subnet.a[00].id", "aws_subnet.a-1_B.id",
		`aws_subnet.a["x"]`, `aws_subnet.a["x"].id`, `aws_subnet.a["x.y]"].id`, `aws_subnet.a["x\"y"].id`, `aws_subnet.a["x\\"].id`, `aws_subnet.a["x\`, `aws_subnet.a["x\"`,
		"aws_subnet.a[\"x\ny\"].id", "aws_subnet.a[\"x\\\ny\"].id", `aws_subnet.a["é\é"].id`, "aws_subnet.a[\"\xff\\\xff\"].id", `aws_subnet.a[""]`, `aws_subnet.a["]`, `aws_subnet.a["x"`,
		"aws_subnet.a[]", "aws_subnet.a[", "aws_subnet.a[1", "aws_subnet.a[1]x", "aws_subnet.a[1][2]", "aws_subnet.a[-1]", "aws_subnet.a[each.key]", "aws_subnet.a[*].id",
		"data.aws_subnet.b.id", "data.aws_subnet.b[1]", "data.aws_subnet", "data.aws_subnet[0].b", "data.a.b[x]", "data.a.1", "data.1.a", "data.", "data.data.a", "data.A.b", "data[0].a",
		"aws_subnet._a", "aws_subnet.1a", "Aws.a", "_aws.a", "1a.b", "a@.b", "a.b@", "a.@", "a.b c", "module.net.id", "local.x", "var.a[0].b", "each.value.id", "count.index", "a.b\n", "é.b", "a.é",
	} {
		f.Add(ref)
	}
	f.Fuzz(func(t *testing.T, ref string) {
		var address, key string
		match := reference.FindStringSubmatch(ref)
		if match != nil {
			address, key = match[1], match[2]
		}
		gotAddress, gotKey, ok := resourceOf(ref)
		if ok != (match != nil) || ok && (gotAddress != address || gotKey != key) {
			t.Errorf("%q names %q%q, %t, want %q%q, %t", ref, gotAddress, gotKey, ok, address, key, match != nil)
		}
	})
}
