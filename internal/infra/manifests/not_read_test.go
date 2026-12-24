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

// TestASourceThatNoReleaseShowsIsNamed gives a deployment sources of values that
// no release shows. The comment names them where the change moves something, or
// where it moves the sources, and none that a release names.
func TestASourceThatNoReleaseShowsIsNamed(t *testing.T) {
	sources := func(names ...string) string {
		var from []focusfile.ValueSource
		for _, name := range names {
			from = append(from, focusfile.ValueSource{Type: focusfile.SourceVariable, Name: name})
		}
		return SourcesNotRead(from)
	}
	web, bigger := deployed("web", 2), deployed("web", 3)
	for name, c := range map[string]struct {
		before, after string
		want          string
	}{
		"nothing moves":                  {web + sources("PODS"), web + sources("PODS"), ""},
		"something moves":                {web + sources("PODS"), bigger + sources("PODS"), "PODS"},
		"a source is new":                {web + sources("PODS"), web + sources("PODS", "SIZE"), "PODS SIZE"},
		"no source is unread now":        {web + sources("PODS"), web, "PODS"},
		"each side has its own":          {web + sources("OLD"), bigger + sources("PODS"), "PODS OLD"},
		"nothing is deployed before":     {"", web + sources("PODS"), "PODS"},
		"nothing is deployed after":      {web, sources("PODS"), "PODS"},
		"a release names it":             {web + sources("PODS"), deployed("web", 3, "PODS") + sources("SIZE"), "SIZE"},
		"a name that no variable has":    {web, web + sources("a b"), ""},
		"one that two of several repeat": {web, web + sources("PODS", "PODS"), "PODS"},
		"more than the comment names":    {web, web + sources("A", "B", "C", "D", "E", "F", "G"), "A B C D E and 2"},
	} {
		d := Compare("", read(t, c.before), read(t, c.after))
		var got []string
		for _, source := range d.SourcesNotRead {
			got = append(got, source.Name)
		}
		if d.MoreSources > 0 {
			got = append(got, fmt.Sprint("and ", d.MoreSources))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: it names %q, want %q", name, got, c.want)
		}
	}
	if d := Compare("", read(t, web), read(t, sources("PODS"))); !d.Gone {
		t.Error("a deployment of which only a source is left is not gone")
	}
	const secret = "kept-out-of-every-output"
	for _, from := range []string{"", ", values_from: []", ", values_from: " + secret, ", values_from: [{type: variable, name: \"" + secret + "\"}]"} {
		_, err := Read([]byte("{apiVersion: " + OwnVersion + ", kind: SourcesNotRead" + from + "}\n"))
		if err == nil || strings.Contains(err.Error(), secret) {
			t.Errorf("%s: %v", from, err)
		}
	}
}

// TestAReferenceStaysInItsCluster has the Gateways of two clusters take their
// scheme from an object of another namespace.
func TestAReferenceStaysInItsCluster(t *testing.T) {
	for namespace, want := range map[string]string{"web": "infra", "east:web": "east:infra", "": "infra"} {
		if got := (refersTo{Kind: "a", Name: "b", Namespace: "infra"}).in(namespace); got.Namespace != want {
			t.Errorf("from %q it refers to %q, want %q", namespace, got.Namespace, want)
		}
	}
	if got := (refersTo{Kind: "a", Name: "b"}).in("east:web"); got.Namespace != "east:web" {
		t.Errorf("with no namespace of its own it refers to %q", got.Namespace)
	}
}
