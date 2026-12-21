// Package export writes a rows file in the import format of another cost tool:
// FOCUS 1.4 CSV, a Vantage custom provider's CSV, Datadog's Custom Costs CSV,
// Harness's custom cost CSV, a Cloudability FOCUS drop, Ternary's daily FOCUS
// 1.2 files, or FOCUS 1.5 with its metadata. Every amount leaves as the row
// wrote it. Nothing is converted, rounded or added up, and a tool that takes
// one currency refuses a row in another.
package export

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/focus"
)

// Format is a value of costroid export --format.
type Format string

// The formats export writes.
const (
	FocusCSV     Format = "focus-csv"
	Vantage      Format = "vantage"
	Datadog      Format = "datadog"
	Harness      Format = "harness"
	Cloudability Format = "cloudability"
	Ternary      Format = "ternary"
	Focus15      Format = "focus-1.5"
)

// focus15Candidate is the name the format had while FOCUS 1.5 was a candidate
// release. The name states a version the file no longer declares, so it is
// refused, and the refusal names the format's name now.
const focus15Candidate = "focus-1.5-cr"

// Formats are the formats in the order the help names them.
var Formats = []Format{FocusCSV, Vantage, Datadog, Harness, Cloudability, Ternary, Focus15}

// Layout reports a format that writes a tree of named files under a directory,
// where the other formats write one file, or numbered parts of one.
func (f Format) Layout() bool {
	return f == Cloudability || f == Ternary || f == Focus15
}

// ErrNoRows is a rows file that holds no row, of which no format writes a file.
var ErrNoRows = errors.New("the rows file holds no rows")

// maxNamedRows bounds the rows a refusal names.
const maxNamedRows = 10

// RowsError refuses rows a format cannot take. It names the first 10 and
// counts the rest.
type RowsError struct {
	Format Format
	Rows   []string
	Reason string
}

func (e *RowsError) Error() string {
	named := e.Rows[:min(len(e.Rows), maxNamedRows)]
	text := fmt.Sprintf("%s refuses %s", e.Format, strings.Join(named, "; "))
	if rest := len(e.Rows) - len(named); rest > 0 {
		text += fmt.Sprintf(" and %d more rows", rest)
	}
	return text + ": " + e.Reason
}

// ParseFormat reads a --format value.
func ParseFormat(name string) (Format, error) {
	if slices.Contains(Formats, Format(name)) {
		return Format(name), nil
	}
	if name == focus15Candidate {
		return "", fmt.Errorf("--format is %q, FOCUS 1.5's candidate release, which became FOCUS 1.5 on 2026-12-03: export writes it as %s", name, Focus15)
	}
	names := make([]string, len(Formats))
	for i, format := range Formats {
		names[i] = string(format)
	}
	return "", fmt.Errorf("--format is %q, and export writes %s", name, strings.Join(names, ", "))
}

// File is one file of an export and the number of rows it holds.
type File struct {
	// Name is the file's path under the directory a layout format writes,
	// and empty in a format that writes one file.
	Name string
	Body []byte
	Rows int
	// Note says what the file holds where its rows do not: what a file of no
	// rows is, or the billing period of a part.
	Note string
}

// Options are what a format takes besides the rows.
type Options struct {
	// Now is when the export runs, which a Cloudability drop is named by.
	Now time.Time
	// RootDir is the bucket or container a Cloudability manifest names.
	RootDir string
}

// Export is what a format made of a rows file.
type Export struct {
	Files []File
	// OmittedTags are the tag keys a Datadog file has no column for, because
	// a row lacks them and Datadog takes no blank cell.
	OmittedTags []string
	// OmittedInformational counts the informational rows a FOCUS 1.5 file
	// leaves out, because each repeats tokens another row counts.
	OmittedInformational int
}

// Write reads rows as JSON lines and writes them in format. A line that is
// not a row of the contract refuses the export, as does a row the format
// cannot take, and nothing is written. A row that names a credential and no
// name for it is written with the name focus.SubAccountName makes, the name
// focus.NewRow writes beside every credential. FOCUS 1.5 alone takes rows of
// the strict profile, and only where every row is strict: every other format
// reads x_CostroidMeasuredCost as a column the row contract does not have.
func Write(format Format, lines io.Reader, options Options) (Export, error) {
	data, err := io.ReadAll(lines)
	if err != nil {
		return Export{}, fmt.Errorf("export: read the rows: %w", err)
	}
	var profiles []rowProfile
	if format == Focus15 {
		data, profiles, err = splitProfiles(data)
		if err != nil {
			return Export{}, err
		}
	}
	named, err := withNames(data)
	if err != nil {
		return Export{}, err
	}
	var contract bytes.Buffer
	count, err := focus.WriteCSV(&contract, bytes.NewReader(named))
	if err != nil {
		return Export{}, err
	}
	if count == 0 {
		return Export{}, ErrNoRows
	}
	rows, err := readTable(contract.Bytes())
	if err != nil {
		return Export{}, err
	}
	switch format {
	case FocusCSV:
		return writeFocusCSV(rows, count)
	case Vantage:
		return writeVantage(rows)
	case Datadog:
		return writeDatadog(rows)
	case Harness:
		return writeHarness(rows)
	case Cloudability:
		return writeCloudability(rows, options)
	case Ternary:
		return writeTernary(rows)
	case Focus15:
		return writeFocus15(rows, profiles)
	}
	return Export{}, fmt.Errorf("export writes no format %q", format)
}

// formulaStarts are the characters a spreadsheet reads a cell as a formula
// by, when the cell begins with one: =, +, -, @, a tab and a carriage return.
const formulaStarts = "=+-@\t\r"

// asText is a cell of words as focus-csv writes it. A cell whose text, after
// any apostrophes it begins with, starts with one of formulaStarts is written
// behind one more apostrophe, which a spreadsheet reads as text. Every other
// cell is written as it is. A reader gets the row's text back by removing one
// apostrophe from a cell that begins with one and, after its apostrophes,
// starts with one of formulaStarts: an apostrophe the row's own text began
// with is kept, so the rule loses nothing.
func asText(cell string) string {
	if rest := strings.TrimLeft(cell, "'"); rest != "" && strings.ContainsRune(formulaStarts, rune(rest[0])) {
		return "'" + cell
	}
	return cell
}

// writeFocusCSV is the row contract's CSV, with every cell of words that a
// spreadsheet would run as a formula written as asText says. An amount is
// written as the row states it: WriteCSV took it as a plain non-negative
// decimal, which no spreadsheet runs.
func writeFocusCSV(rows table, count int) (Export, error) {
	var out bytes.Buffer
	writer := csv.NewWriter(&out)
	if err := writer.Write(rows.header); err != nil {
		return Export{}, fmt.Errorf("write the CSV header: %w", err)
	}
	for _, record := range rows.records {
		cells := slices.Clone(record)
		for i, column := range rows.header {
			if !focus.IsAmountColumn(column) {
				cells[i] = asText(cells[i])
			}
		}
		if err := writer.Write(cells); err != nil {
			return Export{}, fmt.Errorf("write a CSV record: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return Export{}, fmt.Errorf("write the CSV: %w", err)
	}
	return Export{Files: []File{{Body: out.Bytes(), Rows: count}}}, nil
}

// rowProfile is the profile of one row and, on a strict row, the figure its
// x_CostroidMeasuredCost held, as the row states it.
type rowProfile struct {
	profile  focus.Profile
	measured string
}

// splitProfiles reads the profile of each row, in the order WriteCSV reads the
// rows: a line that is blank but for spaces is no row. Each strict row loses
// x_CostroidMeasuredCost, which the row contract's CSV has no column for, and
// its figure is kept beside it. A strict row the contract rules out refuses
// the export at its line.
func splitProfiles(data []byte) ([]byte, []rowProfile, error) {
	split := bytes.Split(data, []byte("\n"))
	var profiles []rowProfile
	for i, line := range split {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		row, measured, profile, err := focus.SplitStrict(line)
		if err != nil {
			return nil, nil, fmt.Errorf("focus: rows line %d: %w", i+1, err)
		}
		split[i] = row
		profiles = append(profiles, rowProfile{profile: profile, measured: measured})
	}
	return bytes.Join(split, []byte("\n")), profiles, nil
}

// withNames fills SubAccountName beside each SubAccountId on a line that states
// the name null, as a row of an earlier release does. Every other line is kept
// as it is, so WriteCSV still refuses a line that is not a row, at its number.
func withNames(data []byte) ([]byte, error) {
	split := bytes.Split(data, []byte("\n"))
	for i, line := range split {
		named, err := withName(line)
		if err != nil {
			return nil, err
		}
		split[i] = named
	}
	return bytes.Join(split, []byte("\n")), nil
}

// withName is one line with the name of its credential, or the line as it is
// where there is nothing to fill.
func withName(line []byte) ([]byte, error) {
	var columns map[string]json.RawMessage
	if json.Unmarshal(line, &columns) != nil || string(columns["SubAccountName"]) != "null" {
		return line, nil
	}
	var id string
	if json.Unmarshal(columns["SubAccountId"], &id) != nil {
		return line, nil
	}
	name := focus.SubAccountName(id)
	if name == nil {
		return line, nil
	}
	cell, err := json.Marshal(*name)
	if err != nil {
		return nil, fmt.Errorf("export: name the credential: %w", err)
	}
	columns["SubAccountName"] = cell
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(columns); err != nil {
		return nil, fmt.Errorf("export: name the credential: %w", err)
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

// table is the contract's CSV read back: its header and one record per row.
type table struct {
	header  []string
	records [][]string
}

func readTable(data []byte) (table, error) {
	records, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		return table{}, fmt.Errorf("read the rows as CSV: %w", err)
	}
	return table{header: records[0], records: records[1:]}, nil
}

// row is one record of a table and its place among the rows, counted from 1.
type row struct {
	number int
	cells  []string
	header []string
}

func (t table) rows() []row {
	rows := make([]row, len(t.records))
	for i, record := range t.records {
		rows[i] = row{number: i + 1, cells: record, header: t.header}
	}
	return rows
}

// cell is the row's value of a contract column, empty for null.
func (r row) cell(column string) string {
	return r.cells[slices.Index(r.header, column)]
}

// name states the row as a refusal names it: its place and its id.
func (r row) name() string {
	return fmt.Sprintf("row %d (x_CostroidRowId %s)", r.number, r.cell("x_CostroidRowId"))
}

// encodeRecord is one record as a CSV line.
func encodeRecord(record []string) ([]byte, error) {
	var out bytes.Buffer
	writer := csv.NewWriter(&out)
	if err := writer.Write(record); err != nil {
		return nil, fmt.Errorf("write a CSV record: %w", err)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, fmt.Errorf("write a CSV record: %w", err)
	}
	return out.Bytes(), nil
}
