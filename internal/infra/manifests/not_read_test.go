package manifests

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
)

// deployed is a Deployment of a release that was rendered without the value of
// each variable.
func deployed(release string, pods int, variables ...string) string {
	var from []focusfile.ValueSource
	for _, name := range variables {
		from = append(from, focusfile.ValueSource{Type: focusfile.SourceVariable, Name: name})
	}
	text := NotRead(focusfile.WorkloadName{Kind: "HelmfileRelease", Namespace: "shop", Name: release}, from)
	return fmt.Sprintf("---\napiVersion: apps/v1\nkind: Deployment\nmetadata: {name: %s, namespace: shop, annotations: {%s: '%s'}}\nspec: {replicas: %d, template: {spec: {containers: [{name: a, resources: {requests: {cpu: 1}}}]}}}\n", release, NotReadAnnotation, text, pods)
}

func TestAReleaseWithoutItsValuesIsNamedWhereTheChangeMovesIt(t *testing.T) {
	one := deployed("web", 2, "PODS")
	for name, c := range map[string]struct {
		before, after string
		want          string
	}{
		"nothing moves":              {one, one, ""},
		"every value is read":        {deployed("web", 2), deployed("web", 3), ""},
		"its pods move":              {one, deployed("web", 3, "PODS"), "web PODS"},
		"it is new":                  {"", one, "web PODS"},
		"it is gone":                 {one, "", "web PODS"},
		"another moves":              {one + deployed("queue", 1), one + deployed("queue", 2), ""},
		"a second value is not read": {one, deployed("web", 2, "PODS", "REGION"), "web PODS REGION"},
		"no value is unread now":     {one, deployed("web", 2), "web PODS"},
		"two objects of one release": {"", one + strings.Replace(deployed("web", 1, "PODS", "REGION"), "{name: web,", "{name: jobs,", 1), "web PODS REGION"},
	} {
		d := Compare("", read(t, c.before), read(t, c.after))
		var got []string
		for _, release := range d.ValuesNotRead {
			got = append(got, release.Name)
			for _, source := range release.From {
				got = append(got, source.Name)
			}
		}
		if strings.Join(got, " ") != c.want || d.MoreNotRead != 0 {
			t.Errorf("%s: it names %q and %d more, want %q", name, got, d.MoreNotRead, c.want)
		}
	}
}

func TestTheReleasesWithoutTheirValuesAreCountedPastTheMost(t *testing.T) {
	var all strings.Builder
	var variables []string
	for n := range focusfile.MaxNotRead + 2 {
		variables = append(variables, fmt.Sprint("V", n))
		all.WriteString(deployed(fmt.Sprint("web-", n), 1, variables...))
	}
	d := Compare("", nil, read(t, all.String()))
	if len(d.ValuesNotRead) != focusfile.MaxNotRead || d.MoreNotRead != 2 {
		t.Errorf("%d releases are named and %d counted", len(d.ValuesNotRead), d.MoreNotRead)
	}
	d = Compare("", nil, read(t, deployed("web", 1, variables...)))
	if of := d.ValuesNotRead[0]; len(of.From) != focusfile.MaxNotRead || of.More != 2 {
		t.Errorf("%d sources are named and %d counted", len(of.From), of.More)
	}
}

func TestAnAnnotationOutsideItsFormIsRefusedWithoutItsText(t *testing.T) {
	const secret = "kept-out-of-every-output"
	for _, text := range []string{secret, `{}`, `{"kind":"HelmRelease","name":"a"}`, `{"kind":"HelmRelease","name":"a","values_from":[{"type":"secret_store","name":"vault://` + secret + `"}]}`} {
		_, err := Read(fmt.Appendf(nil, "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: a, annotations: {%s: '%s'}}\n", NotReadAnnotation, text))
		if err == nil || !strings.Contains(err.Error(), NotReadAnnotation) || strings.Contains(err.Error(), secret) {
			t.Errorf("%s: %v", text, err)
		}
	}
}
