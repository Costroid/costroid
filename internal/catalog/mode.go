package catalog

import (
	"fmt"
	"strings"
)

// Mode is a model in one of the modes OpenCode sells as a model of its own.
type Mode struct {
	// Model is the model the requests name to the provider.
	Model string
	// ServiceTier is the tier the requests ask for, as the sheets name it.
	ServiceTier string
	// Words say what the name stands for, for a row's note.
	Words string
}

// modes are the endings put behind a model's name, and the service tier each
// asks for. OpenCode names its models so: `opencode models --verbose` prints
// the model and the options behind each name. Microsoft Foundry's name for an
// Anthropic model in fast mode ends in -fast, and Claude Code states it. Pro is a reasoning mode and no service tier: its
// requests name the model itself, at the standard tier.
var modes = []struct {
	provider, ending, tier string
}{
	{"anthropic", "-fast", TierFast},
	{"openai", "-fast", TierFast},
	{"openai", "-flex", "flex"},
	{"openai", "-ultrafast", "ultrafast"},
	{"openai", "-pro", TierStandard},
}

// Mode reads a name given to a model in one of its modes, such as
// gpt-5.6-sol-flex. It reads none for a name the sheet prices as it stands,
// such as o3-pro, and for one whose model the sheet does not name.
func (c *Catalog) Mode(provider, name string) (Mode, bool) {
	s := c.sheets[provider]
	if s == nil || s.names(name) {
		return Mode{}, false
	}
	for _, mode := range modes {
		model, ended := strings.CutSuffix(name, mode.ending)
		if !ended || mode.provider != provider || !s.names(model) {
			continue
		}
		words := fmt.Sprintf("%s is %s in the %s service tier", name, model, mode.tier)
		if mode.tier == TierStandard {
			words = fmt.Sprintf("%s is %s in its %s mode, at the model's own prices", name, model, strings.TrimPrefix(mode.ending, "-"))
		}
		return Mode{Model: model, ServiceTier: mode.tier, Words: words}, true
	}
	return Mode{}, false
}

// LacksTier reports whether the provider's sheet prices the model and prices
// it in no such service tier. A model that onAKey names is judged by the one
// that does its work.
func (c *Catalog) LacksTier(provider, model, tier string) bool {
	s := c.sheets[provider]
	if s == nil {
		return false
	}
	if priced := onAKey[model]; priced != "" && !s.names(model) {
		model = priced
	}
	if !s.names(model) {
		return false
	}
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.RowType == "unit_price" && r.ModelID == model && r.ServiceTier == tier {
			return false
		}
	}
	return true
}
