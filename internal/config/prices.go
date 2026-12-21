package config

import (
	"fmt"
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/configdoc"
)

// embedded is the catalog this binary carries, parsed once and only for a
// file that states prices.models.
var embedded = sync.OnceValues(catalog.Load)

// Names reads prices.models from a costroid.yml and holds each entry to the
// catalog load gives, which it calls only when the file states an entry. The
// problems name each entry that is not applied, and why. A file that is not
// YAML is an error, and a file that states no prices.models states nothing.
func Names(data []byte, load func() (*catalog.Catalog, error)) (catalog.Names, []Problem, error) {
	root, err := configdoc.Parse(data)
	if err != nil {
		return catalog.Names{}, nil, fmt.Errorf("config: parse costroid.yml: %w", err)
	}
	entries, problems := priceEntries(&root)
	if len(entries) == 0 {
		return catalog.Names{}, problems, nil
	}
	prices, err := load()
	if err != nil {
		return catalog.Names{}, nil, err
	}
	names, refused := prices.Names(entries)
	return names, append(problems, entryProblems(refused, entries)...), nil
}

// ModelsPath is prices.models in a Problem: its own path when the value is no
// list, and the head of an entry's.
const ModelsPath = "/prices/models"

// priceEntries are the entries of prices.models that state a name and a
// price_as as YAML strings, each kept at its place in the list. Any other
// entry is a problem, and so is a value that is no list, which the schema
// words more closely when validate reads the file.
func priceEntries(root *yaml.Node) ([]catalog.Entry, []Problem) {
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 {
		return nil, nil
	}
	prices := valueOf(root.Content[0], "prices")
	if prices == nil {
		return nil, nil
	}
	models := valueOf(prices, "models")
	if models == nil || models.Tag == "!!null" {
		return nil, nil
	}
	if models.Kind != yaml.SequenceNode {
		return nil, []Problem{{Path: ModelsPath, Message: "must be a list of entries, each with a name and a price_as"}}
	}
	entries := make([]catalog.Entry, 0, len(models.Content))
	var problems []Problem
	for index, node := range models.Content {
		name, priceAs := text(valueOf(resolved(node), catalog.FieldName)), text(valueOf(resolved(node), catalog.FieldPriceAs))
		if name == "" || priceAs == "" {
			problems = append(problems, Problem{Path: entryPath(index), Message: "an entry states a name and a price_as, each a string"})
			name, priceAs = "", ""
		}
		entries = append(entries, catalog.Entry{Name: name, PriceAs: priceAs})
	}
	return entries, problems
}

// text is a scalar's value when YAML resolves it as a string, empty for any
// other node.
func text(node *yaml.Node) string {
	if node == nil || node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return ""
	}
	return node.Value
}

func entryPath(index int) string {
	return fmt.Sprintf(ModelsPath+"/%d", index)
}

// entryProblems words the catalog's refusals as problems at each entry's
// field. An entry priceEntries already refused is named once.
func entryProblems(refused []catalog.EntryProblem, entries []catalog.Entry) []Problem {
	var problems []Problem
	for _, problem := range refused {
		if entries[problem.Index] == (catalog.Entry{}) {
			continue
		}
		problems = append(problems, Problem{Path: entryPath(problem.Index) + "/" + problem.Field, Message: problem.Message})
	}
	return problems
}

// priceForms holds prices.models to the catalog the binary carries, beside
// what the schema says of each entry's shape. Only a file that states the
// key parses the catalog.
func priceForms(root *yaml.Node) ([]Problem, error) {
	entries, _ := priceEntries(root)
	if len(entries) == 0 {
		return nil, nil
	}
	prices, err := embedded()
	if err != nil {
		return nil, err
	}
	_, refused := prices.Names(entries)
	return entryProblems(refused, entries), nil
}
