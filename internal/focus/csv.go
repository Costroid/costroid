package focus

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/decimal"
)

// maxLineBytes bounds one line of a rows file.
const maxLineBytes = 1 << 20

// csvColumns are the row contract's columns in the order Row declares them,
// which is the order of the CSV header. amountColumns are those of them that
// hold an amount.
var csvColumns, amountColumns = rowColumns()

// ColumnResourceID is the column row version 0.13 adds.
const ColumnResourceID = "ResourceId"

// v12Columns are the columns of row versions 0.11 and 0.12: csvColumns without
// the one version 0.13 adds.
var v12Columns = slices.DeleteFunc(slices.Clone(csvColumns), func(column string) bool {
	return column == ColumnResourceID
})

// focus14Columns are the columns of row version 0.10 and earlier, whose rows
// are FOCUS 1.4's: v12Columns without the ones version 0.11 adds.
var focus14Columns = slices.DeleteFunc(slices.Clone(v12Columns), func(column string) bool {
	return slices.Contains(focus15Columns, column)
})

// jsonColumns are the columns a CSV cell holds as serialized JSON.
var jsonColumns = []string{columnTags, columnRequesterDetails, columnSkuPriceDetails}

func rowColumns() (columns, amounts []string) {
	row := reflect.TypeFor[Row]()
	amount := reflect.TypeFor[decimal.Decimal]()
	columns = make([]string, row.NumField())
	for i := range columns {
		field := row.Field(i)
		columns[i], _, _ = strings.Cut(field.Tag.Get("json"), ",")
		if field.Type == amount || field.Type == reflect.PointerTo(amount) {
			amounts = append(amounts, columns[i])
		}
	}
	return columns, amounts
}

// IsAmountColumn reports whether a column of the row contract holds an
// amount, which its CSV writes as a plain decimal.
func IsAmountColumn(column string) bool {
	return slices.Contains(amountColumns, column)
}

// WriteCSV reads rows as JSON lines and writes them as the row contract's CSV:
// a header of every column, then one record per row. A null is a blank cell,
// and a JSON column is its JSON, compacted, in the order the line names its
// keys. An amount must be a plain non-negative decimal of at most
// decimal.MaxLength characters and MaxScale fractional digits, as costroid
// policy reads one, so no -5, 1e3 or NaN reaches a cell. A line an earlier
// release wrote holds none of the columns of row version 0.11. It is written
// with the ones its other columns decide, and with no request key, because it
// names no request. A line of version 0.12 or earlier has no ResourceId, and
// its cell is blank. It returns the number of rows. A line that is not a row
// refuses the file, and the caller discards what was written.
func WriteCSV(out io.Writer, lines io.Reader) (int, error) {
	return writeCSV(out, lines, csvColumns)
}

// WriteV12CSV is WriteCSV in the columns of row versions 0.11 and 0.12, for a
// reader that knows no ResourceId. It refuses the lines WriteCSV refuses.
func WriteV12CSV(out io.Writer, lines io.Reader) (int, error) {
	return writeCSV(out, lines, v12Columns)
}

// WriteFocus14CSV is WriteCSV in the columns of row version 0.10 and earlier,
// for a reader that knows none of version 0.11's. It refuses the lines
// WriteCSV refuses.
func WriteFocus14CSV(out io.Writer, lines io.Reader) (int, error) {
	return writeCSV(out, lines, focus14Columns)
}

func writeCSV(out io.Writer, lines io.Reader, columns []string) (int, error) {
	writer := csv.NewWriter(out)
	if err := writer.Write(columns); err != nil {
		return 0, fmt.Errorf("focus: write the CSV header: %w", err)
	}
	scanner := bufio.NewScanner(lines)
	scanner.Buffer(nil, maxLineBytes)
	rows := 0
	for line := 1; scanner.Scan(); line++ {
		if len(bytes.TrimSpace(scanner.Bytes())) == 0 {
			continue
		}
		record, err := csvRecord(scanner.Bytes(), columns)
		if err != nil {
			return rows, fmt.Errorf("focus: rows line %d: %w", line, err)
		}
		if err := writer.Write(record); err != nil {
			return rows, fmt.Errorf("focus: write row %d as CSV: %w", line, err)
		}
		rows++
	}
	if err := scanner.Err(); errors.Is(err, bufio.ErrTooLong) {
		return rows, fmt.Errorf("focus: a rows line is past %d bytes", maxLineBytes)
	} else if err != nil {
		return rows, fmt.Errorf("focus: read rows: %w", err)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return rows, fmt.Errorf("focus: write CSV: %w", err)
	}
	return rows, nil
}

// csvRecord is a line's cells in the columns, once every column of the row
// contract reads.
func csvRecord(line []byte, columns []string) ([]string, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(line, &fields); err != nil {
		return nil, fmt.Errorf("not a JSON object: %w", err)
	}
	var extra []string
	for name := range fields {
		if !slices.Contains(csvColumns, name) {
			extra = append(extra, name)
		}
	}
	if len(extra) > 0 {
		slices.Sort(extra)
		return nil, fmt.Errorf("%s is not a column of the row contract", strings.Join(extra, ", "))
	}
	if err := fillFocus15(fields); err != nil {
		return nil, err
	}
	if _, stated := fields[ColumnResourceID]; !stated {
		fields[ColumnResourceID] = json.RawMessage("null")
	}
	record := make([]string, 0, len(columns))
	for _, column := range csvColumns {
		raw, found := fields[column]
		if !found {
			return nil, fmt.Errorf("the column %s is missing", column)
		}
		cell, err := csvCell(column, raw)
		if err != nil {
			return nil, err
		}
		if slices.Contains(columns, column) {
			record = append(record, cell)
		}
	}
	return record, nil
}

// jsonCell is a JSON column's cell: an object of strings in Tags, and the
// shape Row gives any other.
func jsonCell(column string, raw json.RawMessage) (string, error) {
	var read any
	want := "an object of strings"
	switch column {
	case columnRequesterDetails:
		read, want = &[]RequesterEntry{}, "a list of entries, each a key and its value"
	case columnSkuPriceDetails:
		read, want = &SkuPriceDetails{}, "an object of the properties the row contract names"
	default:
		read = &map[string]string{}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(read); err != nil {
		return "", fmt.Errorf("the column %s is not %s", column, want)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return "", fmt.Errorf("the column %s: %w", column, err)
	}
	return compact.String(), nil
}

func csvCell(column string, raw json.RawMessage) (string, error) {
	if string(raw) == "null" {
		return "", nil
	}
	if slices.Contains(jsonColumns, column) {
		return jsonCell(column, raw)
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return "", fmt.Errorf("%s is not a string or null", column)
	}
	if text == "" {
		return "", fmt.Errorf("%s is an empty string, which a CSV cell cannot tell from null", column)
	}
	if IsAmountColumn(column) {
		if err := checkAmount(column, text); err != nil {
			return "", err
		}
	}
	return text, nil
}

// checkAmount refuses an amount costroid policy would refuse: one that is not
// a plain non-negative decimal, is longer than decimal.MaxLength, or has more
// than MaxScale fractional digits.
func checkAmount(column, text string) error {
	amount, err := decimal.Parse(text)
	if err != nil {
		return fmt.Errorf("%s: %w", column, err)
	}
	if amount.Scale() > MaxScale {
		return fmt.Errorf("%s has more than %d fractional digits", column, MaxScale)
	}
	return nil
}
