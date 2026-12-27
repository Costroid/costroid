package flux

import "testing"

// FuzzObjects reads what kubectl and helm printed of a repository's manifests.
func FuzzObjects(f *testing.F) {
	f.Add([]byte("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n  annotations: {x: y}\n---\n# none\n---\nkind: List\nitems: [{kind: Pod}]\n"))
	f.Add([]byte("a: &a [*a]\nkind: X\n"))
	f.Fuzz(func(t *testing.T, printed []byte) {
		_, _ = objects(printed)
		_, _ = Deployed(printed, "production", "default", "")
		_, _ = merged(printed, printed)
	})
}
