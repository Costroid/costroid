package mapping

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Costroid/costroid/internal/infra/mappings"
)

// TestATypeThatMakesWhatNoPlanStatesHasAReason reads the shipped lists: a Helm
// release has a reason, a Kubernetes Secret is free, and a Service is unless it
// is a load balancer.
func TestATypeThatMakesWhatNoPlanStatesHasAReason(t *testing.T) {
	set, err := Load(mappings.Files, []string{"none"})
	if err != nil {
		t.Fatal(err)
	}
	if why := set.Named("hashicorp/helm", "helm_release"); !strings.Contains(why, "costroid infra manifests") {
		t.Errorf("a Helm release has the reason %q", why)
	}
	for name, always := range map[string]bool{"kubernetes_secret_v1": true, "kubernetes_service_v1": false} {
		if free, ok := set.Free("hashicorp/kubernetes", name); !ok || free.Always() != always {
			t.Errorf("%s is free %t, always %t", name, ok, free.Always())
		}
		if why := set.Named("hashicorp/kubernetes", name); why != "" {
			t.Errorf("%s has the reason %q", name, why)
		}
	}
}

// TestTheListOfNamedTypesSaysWhy refuses a list that does not.
func TestTheListOfNamedTypesSaysWhy(t *testing.T) {
	const list = "schema: costroid.mapping/v1\ngroups:\n  - provider: hashicorp/helm\n    reason: The plan does not list it.\n    types: [helm_release]\n"
	for _, c := range [][3]string{
		{"mapping/v1", "mapping/v9", "this release reads"},
		{"hashicorp/helm", "helm", "needs a provider"},
		{"The plan does not list it.", "''", "needs a provider"},
		{"[helm_release]", "[]", "needs a provider"},
		{"[helm_release]", "[Release]", "is not a resource type"},
		{"[helm_release]", "[helm_release, helm_release]", "twice"},
		{"types:", "kinds:", "not found"},
	} {
		if _, err := Load(fstest.MapFS{NamedTypes: {Data: []byte(strings.Replace(list, c[0], c[1], 1))}}, nil); err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("with %s for %s the list loads with %v, want %q", c[1], c[0], err, c[2])
		}
	}
	if set, err := Load(fstest.MapFS{NamedTypes: {Data: []byte(list)}}, nil); err != nil || set.Named("hashicorp/helm", "helm_release") != "The plan does not list it." {
		t.Errorf("the list loads with %v", err)
	}
}
