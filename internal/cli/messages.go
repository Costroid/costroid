package cli

import (
	"fmt"
	"io"
)

// Messages is a command's standard error. Standard output holds what a
// command was asked to print, and Messages holds what it says about its work.
// A warning or an error is written to it as to any writer, and stays under
// --quiet. Every other line goes through Say or Notes, and --quiet drops it.
// What it repeats of a file is written as Harmless makes it.
type Messages struct {
	to    io.Writer
	quiet bool
	// said says a line has been written: a warning, an error, or a line
	// --quiet did not drop.
	said bool
	// section is the section of the troubleshooting page that lists the
	// lines of the command these messages belong to.
	section string
}

// NewMessages is the standard error of one command line, written to to.
func NewMessages(to io.Writer) *Messages {
	return &Messages{to: to}
}

func (m *Messages) Write(p []byte) (int, error) {
	m.said = m.said || len(p) > 0
	return Log(m.to).Write(p)
}

// Said reports whether the command stderr belongs to has written a line on
// it. A command that then prints a paragraph for a person at a terminal sets
// it a blank line under what it said, as it sets each paragraph under the
// one before.
func Said(stderr io.Writer) bool {
	messages, ok := stderr.(*Messages)
	return ok && messages.said
}

// About names the section of the troubleshooting page that lists the lines
// of the command stderr belongs to, so that an error with no next step of
// its own ends on that section's address.
func About(stderr io.Writer, section string) {
	if messages, ok := stderr.(*Messages); ok {
		messages.section = section
	}
}

// The flag every command takes, under both its names. Parse defines it, so no
// command does.
const (
	quietName  = "quiet"
	quietShort = "q"
)

// QuietRow is the flag's line under Flags on every help page.
var QuietRow = Row{"-q, --quiet", "keep warnings and errors on standard error, and drop every other line"}

// Quiet reports whether the command line stderr belongs to gave --quiet.
func Quiet(stderr io.Writer) bool {
	messages, ok := stderr.(*Messages)
	return ok && messages.quiet
}

// Under is the writer stderr was made from, which a child process is given so
// that it holds the file itself.
func Under(stderr io.Writer) io.Writer {
	if messages, ok := stderr.(*Messages); ok {
		return messages.to
	}
	return stderr
}

// Notes is where a command writes the lines --quiet drops: what it did, what
// it is about to wait for, and what to do next.
func Notes(stderr io.Writer) io.Writer { return notes{stderr} }

type notes struct{ stderr io.Writer }

func (n notes) Write(p []byte) (int, error) {
	if Quiet(n.stderr) {
		return len(p), nil
	}
	return n.stderr.Write(p)
}

// Say prints one of the lines --quiet drops on stderr. A line under
// costroid's name that is wider than Width is hung there when a person reads
// stderr at a terminal, as NotesFor hangs it, so a line that names a long
// path still fits. A pipe, a file and a job's log get every line whole.
func Say(stderr io.Writer, format string, args ...any) {
	fmt.Fprintf(NotesFor(stderr), format, args...)
}
