package bill

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// DefaultTeamTag is the tag that carries the team where nobody names another.
const DefaultTeamTag = "team"

// productTag carries Anthropic's own word for the product a cost is of.
const productTag = "anthropic/product"

// Teams says which team each person is in. Only the team is ever written: a
// person is read to find the team, and stands in no file and in no error.
type Teams struct {
	// Tag is the name of the tag that carries the team.
	Tag string
	// members are by address, or by id where the provider states no address,
	// in lower case.
	members map[string]membership
}

type membership struct {
	team string
	// line is where the file says it, for a refusal that names nobody.
	line int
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

// ReadTeams reads lines of an address and a team under those two headings, in
// either order. A comma or a semicolon stands between them, as a spreadsheet
// writes them. No error holds a cell: a run's log is read by more people than
// the file is.
func ReadTeams(data []byte, tag string) (*Teams, error) {
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	if !utf8.Valid(data) {
		return nil, errors.New("it is no UTF-8 text")
	}
	reader := csv.NewReader(bytes.NewReader(data))
	if first, _, _ := bytes.Cut(bytes.TrimLeft(data, "\r\n"), []byte("\n")); bytes.ContainsRune(first, ';') {
		reader.Comma = ';'
	}
	headings, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return nil, errors.New("it is empty")
	}
	if err != nil {
		return nil, teamsLineError(err)
	}
	address, team, err := teamsColumns(headings)
	if err != nil {
		return nil, err
	}
	teams := &Teams{Tag: strings.TrimSpace(tag), members: map[string]membership{}}
	for {
		cells, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, teamsLineError(err)
		}
		line, _ := reader.FieldPos(0)
		if err := teams.add(trimmed(cells[address]), trimmed(cells[team]), line); err != nil {
			return nil, fmt.Errorf("line %d %w", line, err)
		}
	}
	if len(teams.members) == 0 {
		return nil, errors.New("it names nobody under its headings")
	}
	return teams, nil
}

func teamsColumns(headings []string) (address, team int, err error) {
	for i, heading := range headings {
		headings[i] = trimmed(heading)
	}
	address, team = slices.Index(headings, "address"), slices.Index(headings, "team")
	if len(headings) != 2 || address < 0 || team < 0 {
		return 0, 0, errors.New("its first line must be address,team")
	}
	return address, team, nil
}

func (t *Teams) add(address, team string, line int) error {
	known := strings.ToLower(address)
	before, twice := t.members[known]
	switch {
	case address == "" && team == "":
		// A spreadsheet writes such a line for a row that was cleared.
		return nil
	case address == "":
		return errors.New("has a team and no address")
	case strings.ContainsFunc(address+team, unicode.IsControl):
		return errors.New("holds a control character or a line break")
	case strings.Contains(team, "@"):
		return errors.New("has an address where the team stands")
	case twice:
		return fmt.Errorf("names a person whom line %d names already", before.line)
	}
	t.members[known] = membership{team, line}
	return nil
}

func trimmed(cell string) string { return strings.TrimFunc(cell, isEdgeSpace) }

// teamsLineError says what the csv package said, by the line of the file.
func teamsLineError(err error) error {
	var parse *csv.ParseError
	if !errors.As(err, &parse) {
		return err
	}
	if errors.Is(parse.Err, csv.ErrFieldCount) {
		return fmt.Errorf("line %d has more or fewer columns than the first line", parse.Line)
	}
	return fmt.Errorf("line %d has a quotation mark where none can stand", parse.Line)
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

// person is somebody Anthropic's answer names. Whoever has no id is known by
// the address, and failing that by the name.
type person struct{ id, name, address string }

// of is a person's team, or no team.
func (t *Teams) of(who person) membership {
	known := who.address
	if known == "" {
		known = who.id
	}
	return t.members[strings.ToLower(known)]
}

// hold counts the people who have no team, and refuses a team that is called
// as one of them is, because it would carry the person after all.
func (t *Teams) hold(people map[string]person) (without int, err error) {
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
