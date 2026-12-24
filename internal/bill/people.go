package bill

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Costroid/costroid/internal/adminapi"
)

// List is a file of teams as it stands: whom it names, and how it writes a
// line. A line that is added reads as the others do, and no line that stands
// is written again.
type List struct {
	// members are by address, or by id where the provider states no address,
	// in lower case.
	members map[string]membership
	comma   rune
	// teamFirst says that the team stands before the address.
	teamFirst bool
	// crlf says that a line ends as a spreadsheet on Windows ends it.
	crlf bool
	// headed says that the headings stand, and open that the last line has no
	// end.
	headed, open bool
}

type membership struct {
	team string
	// line is where the file says it, for a refusal that names nobody.
	line int
}

// NewList is a list that is not written yet.
func NewList() *List { return &List{members: map[string]membership{}, comma: ','} }

// ReadList reads lines of an address and a team under those two headings, in
// either order. A comma or a semicolon stands between them, as a spreadsheet
// writes them. No error holds a cell: a run's log is read by more people than
// the file is.
func ReadList(data []byte) (*List, error) {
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
	list := &List{
		members: map[string]membership{}, comma: reader.Comma, teamFirst: team < address, headed: true,
		crlf: bytes.Contains(data, []byte("\r\n")), open: !bytes.HasSuffix(data, []byte("\n")),
	}
	for {
		cells, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return list, nil
		}
		if err != nil {
			return nil, teamsLineError(err)
		}
		line, _ := reader.FieldPos(0)
		if err := list.add(trimmed(cells[address]), trimmed(cells[team]), line); err != nil {
			return nil, fmt.Errorf("line %d %w", line, err)
		}
	}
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

func (l *List) add(address, team string, line int) error {
	known := strings.ToLower(address)
	before, twice := l.members[known]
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
	l.members[known] = membership{team, line}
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

// Count is how many people the list names, and how many of them have no team.
func (l *List) Count() (people, without int) {
	for _, member := range l.members {
		if member.team == "" {
			without++
		}
	}
	return len(l.members), without
}

// Missing are the lines for those whom the list does not name, to stand after
// its last one, and how many they are. Each has an empty team, and they stand
// in the order of the addresses, which says nothing about what anybody cost.
func (l *List) Missing(people People) (lines []byte, count int, err error) {
	var added []string
	for _, id := range slices.Sorted(maps.Keys(people)) {
		called := people[id].called()
		if strings.ContainsFunc(called, unicode.IsControl) {
			return nil, 0, notRead("Anthropic names a person by a text with a control character, which no file of teams can hold")
		}
		known := strings.ToLower(called)
		if _, named := l.members[known]; !named {
			l.members[known] = membership{}
			added = append(added, called)
		}
	}
	if len(added) == 0 {
		return nil, 0, nil
	}
	slices.SortFunc(added, func(one, other string) int {
		return strings.Compare(strings.ToLower(one), strings.ToLower(other))
	})
	var file bytes.Buffer
	if l.open {
		file.WriteString(map[bool]string{false: "\n", true: "\r\n"}[l.crlf])
	}
	writer := csv.NewWriter(&file)
	writer.Comma, writer.UseCRLF = l.comma, l.crlf
	write := func(address, team string) {
		if l.teamFirst {
			address, team = team, address
		}
		// A buffer takes every write.
		_ = writer.Write([]string{address, team})
	}
	if !l.headed {
		write("address", "team")
	}
	for _, address := range added {
		write(address, "")
	}
	writer.Flush()
	return file.Bytes(), len(added), nil
}

// person is somebody Anthropic's answer names. Whoever has no id is known by
// the address, and failing that by the name.
type person struct{ id, name, address string }

// called is what a file of teams calls a person.
func (p person) called() string {
	if p.address == "" {
		return p.id
	}
	return p.address
}

// People are those whom a provider's costs name, by id.
type People map[string]person

type analyticsActor struct {
	Type    stated[string] `json:"type"`
	ID      stated[string] `json:"user_id"`
	Name    stated[string] `json:"name"`
	Address stated[string] `json:"email_address"`
}

// person is who an actor is, or nobody: a service account, an API key of
// nobody's, or none.
func (a *analyticsActor) person() person {
	if a == nil || a.Type.or("") != personActor {
		return person{}
	}
	who := person{trimmed(a.ID.or("")), trimmed(a.Name.or("")), trimmed(a.Address.or(""))}
	if who.id == "" {
		who.id = who.address
	}
	if who.id == "" {
		who.id = who.name
	}
	return who
}

// AddPeople adds those who ran something up in a month. The question names no
// width of a day, so Anthropic answers one row a person, and a month is
// seldom more than a page.
func (r *Reader) AddPeople(ctx context.Context, people People, month Month, now time.Time) error {
	until := month.until(now)
	if !until.After(month.start) {
		return nil
	}
	type row struct {
		Group struct {
			Actor stated[analyticsActor] `json:"actor"`
		} `json:"group"`
	}
	query := url.Values{
		"starting_at": {month.start.Format(midnight)},
		"ending_at":   {until.Format(midnight)},
		"group_by[]":  {personDimension},
		"limit":       {strconv.Itoa(anthropicPageSize)},
	}
	_, err := analytics(ctx, r, adminapi.AnthropicCost, query, func(one row) error {
		if !one.Group.Actor.present {
			return notRead("Anthropic's cost answer by person holds a row this release does not read")
		}
		if who := one.Group.Actor.value.person(); who.id != "" {
			people[who.id] = who
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("%s: %w", month, err)
	}
	return nil
}
