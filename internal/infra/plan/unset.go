package plan

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strings"
)

// dropUnset takes out of a change of Terraform what stands for a value that
// nobody gave.
//
// The plan of a new resource states null there. The plan of one that changes
// states what the provider's code holds for it, an empty text, a 0 or a false,
// and so can the state it is read from: Google's provider writes the storage
// pool of a VM's boot disk as an empty text where there is none, and an update
// of a Spanner instance states 0 processing units where its nodes are set. Read
// as values, they price another resource than the one that runs.
//
// What the configuration itself gives stays as it is. So does what a new
// resource states, where a 0 is the provider's own default. An empty text is no
// value elsewhere, but for one at the top of a resource that the configuration
// names, or of one it does not hold: that can be what somebody chose, but for an
// id, which names nothing then. A 0 and a false are none after the change, inside
// a block that has null there before it or that the change takes the setting out
// of.
func (p *Plan) dropUnset(c *resourceChange) {
	address := BlockAddress(c.Address)
	from := scope{plan: p, address: address, prefix: strings.TrimSuffix(address, configName(address))}
	expressions := p.expressions[address]
	before, _ := c.Change.Before.(map[string]any)
	if before == nil {
		return
	}
	if after, _ := c.Change.After.(map[string]any); after != nil && !slices.Contains(c.Change.Actions, "create") {
		c.Change.After = from.withoutUnset(after, before, expressions, false)
	}
	c.Change.Before = from.withoutUnset(before, nil, expressions, false)
}

// scope is where the configuration of one resource stands: the module its
// expressions are read in, and its own address.
type scope struct {
	plan            *Plan
	address, prefix string
}

// withoutUnset answers the attributes of a resource, or of one block of it,
// without the ones dropUnset names. before is the same block before the change,
// nil where there is none to compare with, and block what the configuration
// states of it, nil where that is not told, as of a dynamic one.
func (s scope) withoutUnset(values, before map[string]any, block map[string]json.RawMessage, inBlock bool) map[string]any {
	out := maps.Clone(values)
	for name, value := range values {
		raw, named := block[name]
		switch v := value.(type) {
		case string:
			if v == "" && !s.givesEmpty(raw) && (inBlock || strings.HasSuffix(name, "_id") || block != nil && (!named || s.gives(raw))) {
				out[name] = nil
			}
		case bool, json.Number:
			had, held := before[name]
			// A setting that had a value and is no longer in the block was
			// taken out: the provider reads the 0 as it does null.
			unset := held && had == nil || held && block != nil && !named && !isZero(had)
			if inBlock && unset && isZero(v) && !s.gives(raw) {
				out[name] = nil
			}
		case []any:
			blocks := statedBlocks(raw)
			if named && blocks == nil {
				continue
			}
			had, _ := before[name].([]any)
			list := slices.Clone(v)
			for n, item := range v {
				one, isBlock := item.(map[string]any)
				if !isBlock {
					continue
				}
				var was map[string]any
				if len(had) == len(v) {
					was, _ = had[n].(map[string]any)
				}
				list[n] = s.withoutUnset(one, was, blockOf(one, n, blocks), true)
			}
			out[name] = list
		}
	}
	return out
}

// blockOf answers the block of the configuration that item n of a list is from:
// the one in its place, or the first other whose values it has, since the plan
// keeps a set in an order of its own. It is nil where no block has them, as of a
// dynamic one.
func blockOf(item map[string]any, n int, blocks []map[string]json.RawMessage) map[string]json.RawMessage {
	if n < len(blocks) && hasValues(item, blocks[n]) {
		return blocks[n]
	}
	if at := slices.IndexFunc(blocks, func(block map[string]json.RawMessage) bool { return hasValues(item, block) }); at >= 0 {
		return blocks[at]
	}
	return nil
}

// hasValues says item holds each value the block itself gives.
func hasValues(item map[string]any, block map[string]json.RawMessage) bool {
	for name, raw := range block {
		value := constantOf(raw)
		switch value.(type) {
		case string, bool, json.Number:
			if fmt.Sprint(item[name]) != fmt.Sprint(value) {
				return false
			}
		}
	}
	return true
}

// gives says an entry of the configuration states a value: a constant, or an
// expression that a variable, a module's input or another value the plan holds
// gives one. One whose value the plan does not tell, such as a local value, can
// stand for null, and the provider reads the 0 and the empty text of either
// alike.
func (s scope) gives(raw json.RawMessage) bool {
	entry, isAttribute := statedOf(raw)
	if !isAttribute {
		return false
	}
	t := s.plan.trace(entry, s.prefix, s.address, 0)
	return t.told && !t.null && t.untold == ""
}

// givesEmpty says an entry of the configuration states a value that can be the
// empty text a side of the change holds. One known to be another text is what
// the change sets, so the empty text before it was nobody's.
func (s scope) givesEmpty(raw json.RawMessage) bool {
	if !s.gives(raw) {
		return false
	}
	entry, _ := statedOf(raw)
	t := s.plan.trace(entry, s.prefix, s.address, 0)
	return !t.exact || t.value == ""
}

// constantOf answers the constant an entry of the configuration is, and nil
// where it is none.
func constantOf(raw json.RawMessage) any {
	entry, _ := statedOf(raw)
	return entry.value
}

// statedBlocks answers the blocks an entry of the configuration holds, and nil
// for an attribute.
func statedBlocks(raw json.RawMessage) []map[string]json.RawMessage {
	var blocks []map[string]json.RawMessage
	if json.Unmarshal(raw, &blocks) != nil {
		return nil
	}
	return blocks
}

func isZero(value any) bool {
	switch v := value.(type) {
	case bool:
		return !v
	case json.Number:
		number, stated := new(big.Rat).SetString(v.String())
		return stated && number.Sign() == 0
	}
	return false
}
