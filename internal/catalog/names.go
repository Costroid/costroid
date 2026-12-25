package catalog

import (
	"fmt"
	"regexp"
)

// targetPattern is the shape of price_as: a provider's sheet and a model on
// it, apart by a slash, as a row's SkuId names them.
var targetPattern = regexp.MustCompile(`^([a-z0-9-]{1,64})/([A-Za-z0-9._:@-]{1,128})$`)

// Target is one model on one provider's sheet.
type Target struct {
	Provider, Model string
}

// String writes the target as price_as does, provider/model.
func (t Target) String() string {
	return t.Provider + "/" + t.Model
}

// Entry is one entry of costroid.yml's prices.models, as the file writes it:
// a name a gateway or a cloud gives a model, and the model it is priced as.
type Entry struct {
	Name, PriceAs string
}

// EntryProblem is why one entry is not applied: the entry's place in the
// list, the field at fault and a sentence.
type EntryProblem struct {
	Index   int
	Field   string
	Message string
}

// The fields of an entry, as an EntryProblem names them.
const (
	FieldName    = "name"
	FieldPriceAs = "price_as"
)

// Names is what a team states of its model names: each name, and the model
// it is priced as. The zero Names states nothing, so every name is priced as
// itself.
type Names struct {
	targets map[string]Target
}

// Names reads a statement against this catalog. An entry is not applied, and
// a problem says why, when its price_as is not provider/model, when no unit
// price of the catalog names that model on that sheet, when the name reads as
// a model of another provider than price_as names, because the two sheets do
// not price the same token classes (GitHub's sheet prices models of many
// publishers, so any name can take a model of it), and when another entry states the same
// name, because the two could disagree.
func (c *Catalog) Names(entries []Entry) (Names, []EntryProblem) {
	count := map[string]int{}
	for _, entry := range entries {
		count[entry.Name]++
	}
	names := Names{targets: map[string]Target{}}
	var problems []EntryProblem
	for index, entry := range entries {
		problem := func(field, format string, args ...any) {
			problems = append(problems, EntryProblem{Index: index, Field: field, Message: fmt.Sprintf(format, args...)})
		}
		parts := targetPattern.FindStringSubmatch(entry.PriceAs)
		switch {
		case count[entry.Name] > 1:
			problem(FieldName, "%s is named by more than one entry, so none of them is applied", entry.Name)
		case parts == nil:
			problem(FieldPriceAs, "price_as must name a provider and a model as provider/model, such as anthropic/claude-opus-5-5")
		case c.sheets[parts[1]] == nil:
			problem(FieldPriceAs, "catalog %s holds no sheet for %s", c.version, parts[1])
		case !c.sheets[parts[1]].names(parts[2]):
			problem(FieldPriceAs, "catalog %s prices no model %s on the %s sheet", c.version, parts[2], parts[1])
		case OwnerOf(entry.Name) != "" && OwnerOf(entry.Name) != parts[1] && parts[1] != ProviderGitHubCopilot:
			problem(FieldPriceAs, "%s reads as a model on the %s sheet, and price_as names the %s sheet: the two sheets do not price the same token classes", entry.Name, OwnerOf(entry.Name), parts[1])
		default:
			names.targets[entry.Name] = Target{Provider: parts[1], Model: parts[2]}
		}
	}
	return names, problems
}

// PriceAs is the model the statement prices a name as, false when it states
// nothing of the name.
func (n Names) PriceAs(name string) (Target, bool) {
	target, stated := n.targets[name]
	return target, stated
}

// OwnerOf is OwnerOf for an adapter that reads a model's sheet from its name:
// the sheet of the model the statement prices a name as, else the sheet the
// name itself reads as.
func (n Names) OwnerOf(model string) string {
	if target, stated := n.targets[model]; stated {
		return target.Provider
	}
	return OwnerOf(model)
}
