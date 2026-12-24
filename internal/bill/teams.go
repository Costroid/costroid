package bill

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// DefaultTeamTag is the tag that carries the team where nobody names another.
const DefaultTeamTag = "team"

// productTag carries Anthropic's own word for the product a cost is of.
const productTag = "anthropic/product"

// Teams says which team each person is in. Only the team is ever written: a
// person is read to find the team, and stands in no file and in no error.
type Teams struct {
	// Tag is the name of the tag that carries the team.
	Tag     string
	members map[string]membership
}

// CheckTeamTag refuses a tag that is blank, holds a control character or is
// the product's.
func CheckTeamTag(tag string) error {
	switch {
	case strings.TrimSpace(tag) == "":
		return errors.New("--team-tag names the tag that carries the team, and it is empty")
	case strings.ContainsFunc(tag, unicode.IsControl):
		return errors.New("--team-tag holds a control character")
	case strings.TrimSpace(tag) == productTag:
		return fmt.Errorf("--team-tag is %s, which carries the product: name another tag", productTag)
	}
	return nil
}

// ReadTeams reads a file of teams that names somebody.
func ReadTeams(data []byte, tag string) (*Teams, error) {
	list, err := ReadList(data)
	if err != nil {
		return nil, err
	}
	if len(list.members) == 0 {
		return nil, errors.New("it names nobody under its headings")
	}
	return &Teams{Tag: strings.TrimSpace(tag), members: list.members}, nil
}

// OfOne counts the teams that hold one person. Whoever sees the cost of such
// a team sees what that person cost.
func (t *Teams) OfOne() int {
	size := map[string]int{}
	for _, member := range t.members {
		if member.team != "" {
			size[member.team]++
		}
	}
	ones := 0
	for _, people := range size {
		if people == 1 {
			ones++
		}
	}
	return ones
}

// of is a person's team, or no team.
func (t *Teams) of(who person) membership {
	return t.members[strings.ToLower(who.called())]
}

// hold counts the people who have no team, and refuses a team that is called
// as one of them is, because it would carry the person after all.
func (t *Teams) hold(people People) (without int, err error) {
	called := map[string]bool{}
	for _, who := range people {
		for _, name := range []string{who.id, who.name, who.address} {
			called[strings.ToLower(name)] = true
		}
	}
	naming := 0
	for _, who := range people {
		switch member := t.of(who); {
		case member.team == "":
			without++
		case called[strings.ToLower(member.team)] && (naming == 0 || member.line < naming):
			naming = member.line
		}
	}
	if naming != 0 {
		return 0, &Failure{Reason: Refused, Say: fmt.Sprintf("line %d of the file of teams has a person's name where the team stands: write the name of a team", naming)}
	}
	return without, nil
}
