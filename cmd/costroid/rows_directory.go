package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Costroid/costroid/internal/focusfile"
)

// The endings of the files a directory of estimates holds: rows, and the note
// beside them.
const (
	rowsEnding = ".jsonl"
	noteEnding = ".infrastructure.json"
	// opportunityEnding is of the note that names resources.
	opportunityEnding = ".opportunities.json"
)

// rowsDirectory is a directory of rows files as a report and an export read it,
// one file for each estimate, and defaultRowsFile for the agent's run where the
// workflow has one. Jobs that run at the same moment then write to no file
// together, so none loses another's rows or note.
type rowsDirectory struct {
	// rows are the agent's first and the estimates' after them, as one job that
	// does both writes them, so the digest the run's object states still holds.
	rows []byte
	// note joins the notes, nil when no estimate left one.
	note *focusfile.EstimateNote
	// opportunities are the paths of the notes that name resources. They change
	// no figure and no verdict, so one that cannot be read costs its own part.
	opportunities []string
	// empty says the directory holds no rows and no estimate's note.
	empty bool
}

// gather reads the rows a directory holds, when --rows names one. A file that
// cannot be read there leaves the whole directory unread, because a total of the
// others would read as the whole. A note counts without rows beside it: it says that an
// estimate is missing. A directory that holds nothing is refused, unless
// mayBeEmpty says that the job has another word for whether a plan is missing.
func (r *rowsFile) gather(mayBeEmpty bool) error {
	if r.onStandardInput() {
		return nil
	}
	info, err := os.Lstat(r.path)
	if err != nil || !info.IsDir() {
		// The reading of a rows file says what is wrong with one.
		return nil
	}
	entries, err := os.ReadDir(r.path)
	if err != nil {
		return err
	}
	var agent []byte
	directory := &rowsDirectory{rows: []byte{}, empty: true}
	for _, entry := range entries {
		path := filepath.Join(r.path, entry.Name())
		switch {
		case filepath.Ext(path) == rowsEnding:
			data, err := readRowsBeside(path)
			if err != nil {
				return fmt.Errorf("the rows file %s: %w", path, err)
			}
			if entry.Name() == defaultRowsFile {
				agent = data
			} else {
				directory.rows = append(directory.rows, data...)
			}
		case strings.HasSuffix(path, noteEnding):
			data, err := readNoteFile(path, focusfile.MaxEstimateNoteBytes)
			if err != nil {
				return fmt.Errorf("the estimate's note %s: %w", path, err)
			}
			note, err := focusfile.ParseEstimateNote(data)
			if err != nil {
				return fmt.Errorf("the estimate's note %s: %w", path, err)
			}
			if directory.note != nil {
				note = directory.note.With(note)
			}
			directory.note = &note
		case strings.HasSuffix(path, opportunityEnding):
			directory.opportunities = append(directory.opportunities, path)
			continue
		default:
			continue
		}
		directory.empty = false
	}
	if directory.empty && !mayBeEmpty {
		return fmt.Errorf("the directory %s holds no rows file, which ends in %s, and no estimate's note", r.path, rowsEnding)
	}
	directory.rows = append(agent, directory.rows...)
	r.directory = directory
	return nil
}

// readRowsBeside reads one rows file of a directory whole, and ends its last
// line, which the next file's first would join.
func readRowsBeside(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	switch {
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, errors.New("not a regular file")
	}
	data, err := os.ReadFile(path)
	if err == nil && len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	return data, err
}

// alone reports rows that no file of their own name stands beside: standard
// input's, and a directory's.
func (r rowsFile) alone() bool { return r.onStandardInput() || r.directory != nil }

// runResult is the path of the result object of the agent's run: beside the rows
// file, or in the directory that holds the rows of the run and of the plans.
func (r rowsFile) runResult() string {
	if r.directory != nil {
		return runResultPath(filepath.Join(r.path, defaultRowsFile))
	}
	return runResultPath(r.path)
}

// writeRowsAlone makes the rows the whole of the file, in one rename, so a
// reader finds the earlier rows or these. A path that names something else
// than a file is refused.
func writeRowsAlone(path string, rows []byte) error {
	if err := plainOrAbsent(path); err != nil {
		return err
	}
	if err := replaceNote(path, string(rows)); err != nil {
		return fmt.Errorf("write the rows to %s: %w", path, err)
	}
	return nil
}

// removeRows takes away the rows an earlier estimate wrote to the file.
func removeRows(path string) error {
	if err := plainOrAbsent(path); err != nil {
		return err
	}
	if err := os.Remove(path); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func plainOrAbsent(path string) error {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return fmt.Errorf("the rows path %s is not a regular file", path)
	}
	return nil
}
