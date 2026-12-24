package flux

import (
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/manifests"
)

// forged is the annotation that Costroid writes, written by a repository for a
// release of another name.
const forged = `{costroid.com/values-not-read: '{"kind":"HelmRelease","namespace":"web","name":"other","values_from":[{"type":"variable","name":"FORGED"}]}'}`

// TestOnlyCostroidSaysWhatItDidNotRead gives a chart and a directory the
// annotation of Costroid. Neither the comment nor the object repeats it.
func TestOnlyCostroidSaysWhatItDidNotRead(t *testing.T) {
	const deployment = "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: web, namespace: web, annotations: " + forged + "}\nspec: {replicas: 1, template: {spec: {containers: [{name: web, resources: {requests: {cpu: 1, memory: 1Gi}}}]}}}\n"
	const own = `{"kind":"HelmRelease","namespace":"web","name":"web","values_from":[{"type":"secret_store","name":"vault"}]}`
	for notRead, want := range map[string]string{
		"":  "",
		own: "HelmRelease web/web was rendered without the values of the secret store vault, which this check did not read. What they set, such as a number of pods, is not in this count.",
	} {
		text, err := Deployed([]byte(deployment), "", "", notRead)
		if err != nil {
			t.Fatal(err)
		}
		if lines := strings.Join(compared(t, "", text).Lines(func(name string) string { return name }), "\n"); strings.Contains(text, "FORGED") || lines != want {
			t.Errorf("with %q the comment says %q, want %q, of\n%s", notRead, lines, want, text)
		}
	}
	text, _, err := printed(t, standIn, repository(t, "", map[string]string{"cluster/web.yaml": deployment}), "cluster")
	if err != nil {
		t.Fatal(err)
	}
	if d := compared(t, "", text); strings.Contains(text, "FORGED") || len(d.ValuesNotRead) > 0 || len(d.Workloads) != 1 {
		t.Errorf("a directory prints the annotation of the repository, and the comment has %+v:\n%s", d, text)
	}
}

// TestTheAnnotationKeepsTheOthers holds that what a chart annotates stays, where
// it stands for a field that the chart wrote once, too. One such annotation says
// which load balancer AWS makes.
func TestTheAnnotationKeepsTheOthers(t *testing.T) {
	const notRead = `{"kind":"HelmRelease","namespace":"web","name":"web","values_from":[{"type":"secret_store","name":"vault"}]}`
	for name, metadata := range map[string]string{
		"written there": "{name: web, annotations: {kept: here}}",
		"an alias":      "{name: web, labels: &all {kept: here}, annotations: *all}",
		"none":          "{name: web}",
		"empty":         "{name: web, annotations: }",
	} {
		text, err := Deployed([]byte("apiVersion: v1\nkind: Service\nmetadata: "+metadata+"\n"), "", "web", notRead)
		if err != nil {
			t.Fatal(err)
		}
		found, err := objects([]byte("apiVersion: v1\nkind: Service\nmetadata: " + metadata + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		kept := found[0].Metadata.Annotations["kept"]
		var of object
		if err := (object{text: strings.TrimPrefix(text, "---\n")}).into(&of); err != nil {
			t.Fatal(err)
		}
		if of.Metadata.Annotations[manifests.NotReadAnnotation] != notRead || of.Metadata.Annotations["kept"] != kept || of.Metadata.Labels[manifests.NotReadAnnotation] != "" {
			t.Errorf("%s: the chart's annotations are %q, and its labels %q", name, of.Metadata.Annotations, of.Metadata.Labels)
		}
	}
}
