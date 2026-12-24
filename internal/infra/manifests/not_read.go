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
	of := focusfile.ValuesNotRead{WorkloadName: release, From: union(nil, from)}
	text, err := json.Marshal(of)
	if !of.Check() || err != nil {
		return ""
	}
	return string(text)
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
		from[name], of[name] = union(from[name], stated.From), append(of[name], document)
	}
	all := map[focusfile.WorkloadName]partial{}
	for release, documents := range of {
		set, _, err := setOf(documents)
		if err != nil {
			return nil, err
		}
		all[release] = partial{from[release], set}
	}
	return all, nil
}

func union(a, b []focusfile.ValueSource) []focusfile.ValueSource {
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
		from := union(is.from, was.from)
		kept := min(len(from), focusfile.MaxNotRead)
		named = append(named, focusfile.ValuesNotRead{WorkloadName: release, From: from[:kept], More: len(from) - kept})
	}
	return named, more
}
