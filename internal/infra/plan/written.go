package plan

import (
	"encoding/json"
	"slices"

	"github.com/Costroid/costroid/internal/infra/tffiles"
)

// literals answers the texts that the list at path of r writes out beside what
// it refers to, through the inputs and outputs of modules. A plan leaves them
// out while the list waits for the apply, so they are read from the .tf files.
// It answers none where the files are not beside the plan, and where they refer
// to something else than the plan does: they are then of another version.
func (p *Plan) literals(r Resource, path string) []string {
	files := p.inFiles()
	if files == nil {
		return nil
	}
	list, inFiles := files.arguments[r.configAddress][path]
	inPlan, planned := p.arguments[r.configAddress][path]
	if !inFiles || !planned || !sameTexts(list.refs, inPlan.refs) {
		return nil
	}
	prefix := r.configAddress[:len(r.configAddress)-len(configName(r.configAddress))]
	return files.literalsOf(list, prefix, 0)
}

// inFiles answers the configuration in the .tf files beside the plan, nil where
// they are not there or cannot be read.
func (p *Plan) inFiles() *Plan {
	if p.gaps.isRedacted() {
		return p
	}
	if p.written == nil && p.directory != "" {
		p.written = newPlan()
		var written configuration
		if files, err := tffiles.Read(p.directory); err == nil && json.Unmarshal(files.JSON, &written) == nil {
			p.written.configure("", written.RootModule, 0)
		}
	}
	return p.written
}

func (p *Plan) literalsOf(list stated, prefix string, depth int) []string {
	texts := slices.Clone(list.literals)
	if depth > maxInputDepth {
		return texts
	}
	for i, ref := range list.refs {
		// Of module.net.ids[0] and then module.net.ids, the first is the
		// reference, and it picks one item that the plan tells or does not.
		if i > 0 && within(list.refs[i-1], ref) {
			continue
		}
		if call, output, rest, is := outputOf(ref); is && rest == "" {
			inner := prefix + call.name + "."
			if s, ok := p.output(inner, output); ok {
				texts = append(texts, p.literalsOf(s, inner, depth+1)...)
			}
		} else if name, rest, is := inputOf(ref); is && rest == "" && prefix != "" {
			texts = append(texts, p.literalsOf(p.arguments[prefix][name], callerOf(prefix), depth+1)...)
		}
	}
	return texts
}

func sameTexts(a, b []string) bool {
	a, b = slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b))
	return slices.Equal(slices.Compact(a), slices.Compact(b))
}
