// Package units reads what a query counted, such as the orders of each
// product, as the days that Costroid Platform divides a bill by.
package units

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// MaxNames is how many names one day may hold, and maxName how many
	// characters a name, by the integration contract.
	MaxNames = 200
	maxName  = 512
	// maxDays is how many days one file may reach over, so that a day typed
	// wrong is not a request for each day of a century.
	maxDays = 400
	// decimals is how many digits a count may hold after its point.
	decimals = 12
)

var (
	countPattern = regexp.MustCompile(`^[0-9]{1,26}(?:\.[0-9]{1,12})?$`)
	// midnight is what a database writes after the day of a time that it cut
	// to its day in UTC.
	midnight = regexp.MustCompile(`^[ T]00:00(?::00(?:\.0+)?)? ?(?:Z|UTC|\+00(?::?00)?)?$`)
	// noNumber is how a database writes that it counted nothing it knows.
	noNumber = regexp.MustCompile(`(?i)^(?:null|nan|none|n/a|\\n)$`)
)

// Count is how many units one name had on a day.
type Count struct {
	Name  string `json:"value"`
	Count string `json:"count"`
}

// Day is one UTC day and every count of it.
type Day struct {
	Date   time.Time
	Counts []Count
	// Filled counts the names that stand as 0 because the file leaves them
	// out and the person named them.
	Filled int
}

// String is the day as the contract writes it.
func (d Day) String() string { return d.Date.Format(time.DateOnly) }

// File is what a query wrote.
type File struct {
	// Days are in order, oldest first.
	Days []Day
	// Headings is the first line, where it names the columns.
	Headings []string
	// Dated says that each line names its own day.
	Dated bool
}

// Read reads lines of a name and a count, which are of day, or of a day, a
// name and a count. A comma, a semicolon, a tab or a bar stands between them.
// Every name of names that a day leaves out counts 0 on it, on each day from
// the first to the last.
func Read(data []byte, day time.Time, names []string) (File, error) {
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	switch start := bytes.TrimSpace(data); {
	case len(start) == 0:
		return File{}, errors.New("it is empty, so the query that wrote it may have failed")
	case start[0] == '{' || start[0] == '[':
		return File{}, errors.New("it holds JSON: write lines of a name and a count, such as checkout,1840")
	case !utf8.Valid(data):
		return File{}, errors.New("it is no UTF-8 text")
	}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = separator(data)
	read := reading{day: day, days: map[time.Time]*Day{}, lines: map[place]int{}}
	for {
		fields, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return File{}, lineError(err)
		}
		line, _ := reader.FieldPos(0)
		if err := read.line(fields, line); err != nil {
			return File{}, fmt.Errorf("line %d: %w", line, err)
		}
	}
	if err := read.fill(names); err != nil {
		return File{}, err
	}
	return read.file(), nil
}

// Names reads a list of names with a comma between them. A name with a comma
// of its own stands in quotation marks.
func Names(text string) ([]string, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	names, err := csv.NewReader(strings.NewReader(text)).Read()
	if err != nil {
		return nil, errors.New("a name with a comma or a quotation mark stands in quotation marks")
	}
	var seen []string
	for _, name := range names {
		name = strings.TrimSpace(name)
		if err := checkName(name); err != nil {
			return nil, err
		}
		if !slices.Contains(seen, name) {
			seen = append(seen, name)
		}
	}
	return seen, nil
}

// lineError says what the csv package said, by the line of the file.
func lineError(err error) error {
	var parse *csv.ParseError
	if !errors.As(err, &parse) {
		return err
	}
	if errors.Is(parse.Err, csv.ErrFieldCount) {
		return fmt.Errorf("line %d: it holds more or fewer columns than the first line", parse.Line)
	}
	return fmt.Errorf("line %d: a quotation mark stands where none can: write \"\" for one in a name, and put the name in quotation marks", parse.Line)
}

// separator is the first of a tab, a bar, a semicolon and a comma that the
// first line holds outside quotation marks.
func separator(data []byte) rune {
	first, _, _ := strings.Cut(strings.TrimLeft(string(data), "\r\n"), "\n")
	var bare strings.Builder
	quoted := false
	for _, r := range first {
		if r == '"' {
			quoted = !quoted
		} else if !quoted {
			bare.WriteRune(r)
		}
	}
	for _, mark := range "\t|;" {
		if strings.ContainsRune(bare.String(), mark) {
			return mark
		}
	}
	return ','
}

// place is one name on one day.
type place struct {
	day  time.Time
	name string
}

// reading is a file as far as it was read.
type reading struct {
	day      time.Time
	days     map[time.Time]*Day
	lines    map[place]int
	headings []string
	dated    bool
	begun    bool
}

func (r *reading) line(fields []string, line int) error {
	for i, field := range fields {
		fields[i] = strings.TrimSpace(field)
	}
	first := !r.begun
	r.begun = true
	if first {
		if len(fields) != 2 && len(fields) != 3 {
			return errors.New("it needs two columns, a name and a count, or three, a day, a name and a count")
		}
		r.dated = len(fields) == 3
	}
	text := fields[len(fields)-1]
	if first && isHeading(text) {
		r.headings = slices.Clone(fields)
		return nil
	}
	day := r.day
	if r.dated {
		var err error
		if day, err = dayOf(fields[0]); err != nil {
			return err
		}
	}
	name := fields[len(fields)-2]
	if err := checkName(name); err != nil {
		return err
	}
	count, err := countOf(text)
	if err != nil {
		return err
	}
	at := place{day, name}
	if before, twice := r.lines[at]; twice {
		return fmt.Errorf("%q stands on line %d already: add the two up in the query", name, before)
	}
	r.lines[at] = line
	r.add(at, count)
	return nil
}

func (r *reading) add(at place, count string) *Day {
	day := r.days[at.day]
	if day == nil {
		day = &Day{Date: at.day}
		r.days[at.day] = day
	}
	day.Counts = append(day.Counts, Count{at.name, count})
	return day
}

// isHeading reports the first line's last cell as a column's name: it holds a
// letter and no digit, and it is no database's word for an unknown number.
func isHeading(text string) bool {
	return strings.ContainsFunc(text, unicode.IsLetter) && !strings.ContainsFunc(text, unicode.IsDigit) && !noNumber.MatchString(text)
}

func dayOf(text string) (time.Time, error) {
	if len(text) > len(time.DateOnly) && midnight.MatchString(text[len(time.DateOnly):]) {
		text = text[:len(time.DateOnly)]
	}
	day, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is no day: write it as 2027-01-04", text)
	}
	return day, nil
}

func checkName(name string) error {
	switch {
	case name == "":
		return errors.New("the name is empty: leave such units out in the query, or give them the name that the bill has for them")
	case utf8.RuneCountInString(name) > maxName:
		return fmt.Errorf("the name is longer than %d characters", maxName)
	case strings.ContainsFunc(name, unicode.IsControl):
		return errors.New("the name holds a control character")
	}
	return nil
}

func countOf(text string) (string, error) {
	// A database writes a sum with more zeros than a count may hold.
	if whole, part, _ := strings.Cut(text, "."); len(part) > decimals && strings.Trim(part[decimals:], "0") == "" {
		text = whole + "." + part[:decimals]
	}
	if !countPattern.MatchString(text) {
		return "", fmt.Errorf("%q is no count: write digits alone, with a point before at most %d decimals, such as 1840", text, decimals)
	}
	return text, nil
}

// fill gives every name a day leaves out a count of 0 there. A file that
// names no day of its own has one.
func (r *reading) fill(names []string) error {
	if !r.dated && r.days[r.day] == nil && len(names) != 0 {
		r.days[r.day] = &Day{Date: r.day}
	}
	switch {
	case len(r.days) == 0 && r.dated:
		return errors.New("it holds headings and no day")
	case len(r.days) == 0:
		return errors.New("it holds headings and no count: say with --names which names had none")
	}
	first, last := r.span()
	if last.Sub(first) >= maxDays*24*time.Hour {
		return fmt.Errorf("it reaches from %s to %s: send at most %d days at once", first.Format(time.DateOnly), last.Format(time.DateOnly), maxDays)
	}
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		for _, name := range names {
			at := place{day, name}
			if _, counted := r.lines[at]; !counted {
				r.add(at, "0").Filled++
			}
		}
		if held := r.days[day]; held != nil && len(held.Counts) > MaxNames {
			return fmt.Errorf("%s holds %d names, and a day takes %d", held, len(held.Counts), MaxNames)
		}
	}
	return nil
}

func (r *reading) span() (first, last time.Time) {
	for day := range r.days {
		if first.IsZero() || day.Before(first) {
			first = day
		}
		if day.After(last) {
			last = day
		}
	}
	return first, last
}

func (r *reading) file() File {
	file := File{Headings: r.headings, Dated: r.dated}
	for _, day := range r.days {
		file.Days = append(file.Days, *day)
	}
	slices.SortFunc(file.Days, func(a, b Day) int { return a.Date.Compare(b.Date) })
	return file
}

// Gap is what a file of several days lacks: a name that some of its days
// have, on the days that leave it out.
type Gap struct {
	Name string
	Days []string
}

// Gaps are the names that a day between the first and the last leaves out, in
// order. A month that lacks a day of a name has no cost of one unit of it.
func (f File) Gaps() []Gap {
	if len(f.Days) == 0 {
		return nil
	}
	held := map[string]map[string]bool{}
	for _, day := range f.Days {
		for _, count := range day.Counts {
			if held[count.Name] == nil {
				held[count.Name] = map[string]bool{}
			}
			held[count.Name][day.String()] = true
		}
	}
	var gaps []Gap
	for name, days := range held {
		gap := Gap{Name: name}
		for day := f.Days[0].Date; !day.After(f.Days[len(f.Days)-1].Date); day = day.AddDate(0, 0, 1) {
			if text := day.Format(time.DateOnly); !days[text] {
				gap.Days = append(gap.Days, text)
			}
		}
		if gap.Days != nil {
			gaps = append(gaps, gap)
		}
	}
	slices.SortFunc(gaps, func(a, b Gap) int { return strings.Compare(a.Name, b.Name) })
	return gaps
}
