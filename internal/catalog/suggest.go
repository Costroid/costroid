package catalog

import (
	"regexp"
	"strings"
)

// cloudID is the shape Amazon Bedrock gives a model of Anthropic's or
// OpenAI's: an optional geography, the developer, and the model's name, as in
// us.anthropic.claude-opus-5-5, global.anthropic.claude-sonnet-4-5-20250929-v1:0
// and us.openai.gpt-6.1-sol. The geographies are the ones Bedrock's pages name
// in an inference profile's id: us, eu, apac and in on its page on geographic
// cross-Region inference, global on its page on global cross-Region
// inference, and au and jp on its model pages, read on 2026-12-07.
var cloudID = regexp.MustCompile(`^(?:(?:us|eu|apac|au|jp|in|global)\.)?(anthropic|openai)\.(.+)$`)

// cloudVersion is the version suffix Bedrock writes after some models' names,
// as in anthropic.claude-sonnet-4-5-20250929-v1:0.
var cloudVersion = regexp.MustCompile(`-v[0-9]+:[0-9]+$`)

// Suggest reads a name of the shape a cloud gives a model and names the model
// of the catalog it stands for: the developer's sheet, and the model whose
// exact name the shape holds, with or without its version suffix. It names
// none for a name of no such shape, for one whose model no unit price of that
// sheet names, and for one two models of the sheet would fit. A suggestion is
// what a team can write under prices.models; nothing prices by it.
func (c *Catalog) Suggest(name string) (Target, bool) {
	parts := cloudID.FindStringSubmatch(name)
	if parts == nil {
		return Target{}, false
	}
	provider, model := parts[1], parts[2]
	s := c.sheets[provider]
	if s == nil {
		return Target{}, false
	}
	candidates := []string{model}
	if stripped := cloudVersion.ReplaceAllString(model, ""); stripped != model {
		candidates = append(candidates, stripped)
	}
	var fits []string
	for _, candidate := range candidates {
		if s.names(candidate) {
			fits = append(fits, candidate)
		}
	}
	if len(fits) != 1 {
		return Target{}, false
	}
	return Target{Provider: provider, Model: fits[0]}, true
}

// Unpriced reports whether no unit price of any sheet names the model, so a
// request on it takes a fallback price. A name of the form an
// OpenCode model takes, provider/model, is read on that provider's sheet, and
// can name a model in one of OpenCode's modes.
func (c *Catalog) Unpriced(model string) bool {
	if provider, name, found := strings.Cut(model, "/"); found {
		if s := c.sheets[provider]; s != nil && s.names(name) {
			return false
		}
		if _, mode := c.Mode(provider, name); mode {
			return false
		}
	}
	for _, s := range c.sheets {
		if s.names(model) {
			return false
		}
	}
	return true
}
