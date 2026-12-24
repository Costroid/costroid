package plan

import (
	"encoding/json"
	"regexp"
	"strconv"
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
	switch v := c.settled(node, 0).(type) {
	case string:
		// Braces hold what only the deployment tells, as {{resolve:ssm:Name}}.
		return v, !strings.Contains(v, "{{") && !hidden.MatchString(v)
	case json.Number:
		return v.String(), compared(v.String()) != nil
	case bool:
		return strconv.FormatBool(v), true
	}
	return "", false
}

var (
	// yamlNumber is a scalar that YAML 1.1 reads as a number, 0x1F, 1_000 and
	// 12:30 among them, and ownNumber one that is written back as it stands.
	yamlNumber = regexp.MustCompile(`^[-+]?(0b[01_]+|0x[0-9a-fA-F_]+|[0-9][0-9_]*(:[0-5]?[0-9])*(\.[0-9_]*)?([eE][-+]?[0-9]+)?|\.[0-9_]+([eE][-+]?[0-9]+)?)$`)
	ownNumber  = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$|^-?(0|[1-9][0-9]{0,6})\.([0-9]|[0-9]{1,6}[1-9])$`)
)

// compared is a scalar without quotes that a condition can compare. It is nil
// for one that CloudFormation may compare by another text than the template
// has, as 012 or 1.10.
func compared(text string) any {
	switch text {
	case "", "~", "null", "Null", "NULL", "y", "Y", "n", "N":
		return nil
	}
	if yamlNumber.MatchString(text) && !ownNumber.MatchString(text) {
		return nil
	}
	return plain(text)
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

// maskedIn adds the parameters to masked that a part of a condition reads and
// whose values the change set masks. seen are the conditions read already.
func (c *changeSet) maskedIn(node any, masked, seen map[string]bool) {
	switch v := node.(type) {
	case []any:
		for _, item := range v {
			c.maskedIn(item, masked, seen)
		}
	case map[string]any:
		if name, isName := v["Condition"].(string); isName && !seen[name] {
			seen[name] = true
			c.maskedIn(member(c.template["Conditions"], name), masked, seen)
		}
		if name, isName := v["Ref"].(string); isName {
			for _, p := range c.Parameters {
				if p.Key == name && p.Value != nil && hidden.MatchString(*p.Value) && logicalID.MatchString(name) {
					masked[name] = true
				}
			}
		}
		for _, inner := range v {
			c.maskedIn(inner, masked, seen)
		}
	}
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
