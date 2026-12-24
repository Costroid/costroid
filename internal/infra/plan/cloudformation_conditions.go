package plan

import (
	"fmt"
	"strings"
)

// ifFunction is the function whose first item names a condition and whose
// other two are what it gives when the condition holds and when it does not.
const ifFunction = "Fn::If"

// truth is what a change set tells of a condition of its template.
type truth int

const (
	// untold is a condition on a value that the change set does not state, as
	// a secret parameter.
	untold truth = iota
	holds
	fails
)

func truthOf(yes bool) truth {
	if yes {
		return holds
	}
	return fails
}

// condition works out a condition of the template from the values the change
// set states. One that names itself is untold.
func (c *changeSet) condition(name string) truth {
	if told, read := c.conditions[name]; read {
		return told
	}
	if c.conditions == nil {
		c.conditions = map[string]truth{}
	}
	c.conditions[name] = untold
	c.conditions[name] = c.truth(member(c.template["Conditions"], name))
	return c.conditions[name]
}

// truth works out a part of a condition.
func (c *changeSet) truth(node any) truth {
	stated, _ := node.(map[string]any)
	if len(stated) != 1 {
		return untold
	}
	for function, of := range stated {
		items, _ := of.([]any)
		switch {
		case function == "Condition":
			if name, isName := of.(string); isName {
				return c.condition(name)
			}
		case function == "Fn::Equals" && len(items) == 2:
			a, toldA := c.scalar(items[0])
			b, toldB := c.scalar(items[1])
			if toldA && toldB {
				return truthOf(a == b)
			}
		case function == "Fn::Not" && len(items) == 1:
			switch c.truth(items[0]) {
			case holds:
				return fails
			case fails:
				return holds
			}
		case function == "Fn::And" && len(items) > 0:
			return c.each(items, fails)
		case function == "Fn::Or" && len(items) > 0:
			return c.each(items, holds)
		}
	}
	return untold
}

// each works out a list of conditions of which one that is decides them all.
func (c *changeSet) each(items []any, decides truth) truth {
	all := holds
	if decides == holds {
		all = fails
	}
	for _, item := range items {
		switch c.truth(item) {
		case decides:
			return decides
		case untold:
			all = untold
		}
	}
	return all
}

// scalar is a value that a condition compares, as the text CloudFormation
// compares it by, and false for one the change set does not tell.
func (c *changeSet) scalar(node any) (string, bool) {
	value, waits := waiting(c.settled(node, 0))
	switch value.(type) {
	case nil, map[string]any, []any:
		return "", false
	}
	return fmt.Sprint(value), waits == nil
}

// chosen is the part of a template that an Fn::If gives, where the change set
// tells its condition, and any other part as it is.
func (c *changeSet) chosen(node any) any {
	for {
		items, _ := member(node, ifFunction).([]any)
		if len(items) != 3 || !isFunction(node) {
			return node
		}
		name, _ := items[0].(string)
		switch c.condition(name) {
		case holds:
			node = items[1]
		case fails:
			node = items[2]
		default:
			return node
		}
	}
}

// leavesOut says a condition leaves the resource of the template out of the
// stack.
func (c *changeSet) leavesOut(resource any) bool {
	name, conditional := member(resource, "Condition").(string)
	return conditional && c.condition(name) == fails
}

// mapped is what an Fn::FindInMap gives, nil for one that takes more to work
// out.
func (c *changeSet) mapped(items any, depth int) any {
	steps, _ := items.([]any)
	if len(steps) != 3 {
		return nil
	}
	var at any = c.template["Mappings"]
	for _, step := range steps {
		name, _ := c.settled(step, depth+1).(string)
		at = member(at, name)
	}
	return at
}

// partition is the part of AWS the stack is in, as aws-cn.
func (c *changeSet) partition() string {
	_, after, _ := strings.Cut(c.StackID, ":")
	partition, _, _ := strings.Cut(after, ":")
	return partition
}

// account is the account of the stack.
func (c *changeSet) account() string {
	return c.home()[strings.LastIndex(c.home(), ":")+1:]
}
