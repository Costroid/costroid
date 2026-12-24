package manifests

import (
	"encoding/json"
	"errors"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/focusfile"
)

// NotReadAnnotation marks each object of a release that was rendered without some
// of its values. Its text is a focusfile.ValuesNotRead as JSON.
const NotReadAnnotation = "costroid.com/values-not-read"

// NotRead is the annotation of a release that was rendered without the values of
// the sources. It is empty where there is none, and where a name is one that no
// cluster takes.
func NotRead(release focusfile.WorkloadName, from []focusfile.ValueSource) string {
	of := focusfile.ValuesNotRead{WorkloadName: release, From: Union(nil, from)}
	text, err := json.Marshal(of)
	if !of.Check() || err != nil {
		return ""
	}
	return string(text)
}

// OwnVersion is the apiVersion of an object that only Costroid writes. A reader
// of Costroid drops one that a repository holds.
const OwnVersion = "costroid.com/v1"

const kindSourcesNotRead = "SourcesNotRead"

// own is the object that names the sources of values which nobody read and which
// no release shows.
type own struct {
	APIVersion string                  `json:"apiVersion"`
	Kind       string                  `json:"kind"`
	From       []focusfile.ValueSource `json:"values_from"`
}

// SourcesNotRead is the document that says so of the sources among the manifests
// of a deployment, empty where there is none.
func SourcesNotRead(from []focusfile.ValueSource) string {
	from = slices.DeleteFunc(Union(nil, from), func(source focusfile.ValueSource) bool { return !source.Check() })
	text, err := json.Marshal(own{OwnVersion, kindSourcesNotRead, from})
	if len(from) == 0 || err != nil {
		return ""
	}
	return "---\n" + string(text) + "\n"
}

// withoutSources takes that document out of the others.
func withoutSources(documents []*yaml.Node) (others []*yaml.Node, from []focusfile.ValueSource, err error) {
	for _, document := range documents {
		var o object
		if document.Decode(&o) != nil || o.APIVersion != OwnVersion || o.Kind != kindSourcesNotRead {
			others = append(others, document)
			continue
		}
		var fields map[string]any
		var stated own
		if document.Decode(&fields) == nil {
			if text, err := json.Marshal(fields); err == nil {
				_ = json.Unmarshal(text, &stated)
			}
		}
		if len(stated.From) == 0 || slices.ContainsFunc(stated.From, func(source focusfile.ValueSource) bool { return !source.Check() }) {
			return nil, nil, errors.New("an object of the kind " + kindSourcesNotRead + " is not in its form")
		}
		from = Union(from, stated.From)
	}
	return others, from, nil
}

// sourcesNotRead names the sources that no release shows, of either side, where
// the change d moves something, or where it moves the sources. One that d names
// with a release is not named twice.
func sourcesNotRead(before, after *Set, d focusfile.Deployment) (named []focusfile.ValueSource, more int) {
	if !d.Moves() && slices.Equal(before.sources, after.sources) {
		return nil, 0
	}
	named = slices.DeleteFunc(Union(after.sources, before.sources), func(source focusfile.ValueSource) bool {
		return slices.ContainsFunc(d.ValuesNotRead, func(of focusfile.ValuesNotRead) bool { return slices.Contains(of.From, source) })
	})
	kept := min(len(named), focusfile.MaxNotRead)
	return named[:kept], len(named) - kept
}

// partial is a release that was rendered without some of its values: where those
// come from, and what the release asks for by itself.
type partial struct {
	from []focusfile.ValueSource
	set  *Set
}

// releases reads what each release that was rendered without some of its values
// asks for by itself.
func releases(documents []*yaml.Node) (map[focusfile.WorkloadName]partial, error) {
	from, of := map[focusfile.WorkloadName][]focusfile.ValueSource{}, map[focusfile.WorkloadName][]*yaml.Node{}
	for _, document := range documents {
		var o object
		if document.Decode(&o) != nil || o.Metadata.Annotations[NotReadAnnotation] == "" {
			continue
		}
		var stated focusfile.ValuesNotRead
		if json.Unmarshal([]byte(o.Metadata.Annotations[NotReadAnnotation]), &stated) != nil || !stated.Check() {
			return nil, errors.New(o.label() + ": its annotation " + NotReadAnnotation + " is not in its form")
		}
		name := stated.WorkloadName
		from[name], of[name] = Union(from[name], stated.From), append(of[name], document)
	}
	all := map[focusfile.WorkloadName]partial{}
	for release, documents := range of {
		set, err := setOf(documents)
		if err != nil {
			return nil, err
		}
		all[release] = partial{from[release], set}
	}
	return all, nil
}

// Union are the sources of both, each once.
func Union(a, b []focusfile.ValueSource) []focusfile.ValueSource {
	both := slices.Clone(a)
	for _, of := range b {
		if !slices.Contains(both, of) {
			both = append(both, of)
		}
	}
	return both
}

// valuesNotRead names the releases that the change moves and that were rendered
// without some of their values, before the change or after it.
func valuesNotRead(before, after *Set) (named []focusfile.ValuesNotRead, more int) {
	for _, release := range names(before.unread, after.unread) {
		was, stood := before.unread[release]
		is, stands := after.unread[release]
		if stood && stands && slices.Equal(was.from, is.from) && !Compare("", was.set, is.set).Moves() {
			continue
		}
		if len(named) == focusfile.MaxNotRead {
			more++
			continue
		}
		from := Union(is.from, was.from)
		kept := min(len(from), focusfile.MaxNotRead)
		named = append(named, focusfile.ValuesNotRead{WorkloadName: release, From: from[:kept], More: len(from) - kept})
	}
	return named, more
}
