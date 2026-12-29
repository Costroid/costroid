// Command testparts runs the tests of one package in several processes at
// once, so a package whose tests run one after another uses every core.
//
// It asks the test binary for the names of its tests, and fails when one of
// them did not run. It also runs every package but those that others run in
// parts, and fails when it does not know one that it is to leave out.
package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const usage = `Usage:
  go run ./scripts/testparts [-processes N] [-part I/N] [-race] [-short] [-tags LIST] [-timeout D] PACKAGE
  go run ./scripts/testparts -except PACKAGE,... [-part I/N] [-race] [-short] [-tags LIST] [-timeout D] PATTERN...

testparts builds the tests of PACKAGE once and hands them to N processes, a
few tests at a time, until none is left. With one process it runs them all at
once, as go test does.

-except runs go test on every package of the patterns but those it names. It
fails when the patterns hold none by such a name.

-part takes one part of the tests, or with -except of the packages, so that
several machines share them: the parts 1/2 and 2/2 hold each one once between
them.

It prints what a process wrote only when one of its tests failed, and at the
end the tests that took longest. It fails when a test that the package lists
did not run.

Exit codes: 0 every test passed or skipped itself, 1 one failed or did not
run, 2 usage.
`

// mostAtOnce bounds the tests one process is handed. A process that starts
// again costs a fraction of a second, and one that is handed many can end
// long after the others.
const mostAtOnce = 16

// named is how many of the slowest tests the last lines name.
const named = 10

type options struct {
	processes   int
	part, parts int
	race, short bool
	tags        string
	timeout     time.Duration
	except      []string
	// patterns are the packages: one of them, unless except names some.
	patterns []string
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	o, err := parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "testparts: %v\n\n%s", err, usage)
		return 2
	}
	do := o.test
	if len(o.except) > 0 {
		do = o.others
	}
	if err := do(ctx, stdout); err != nil {
		fmt.Fprintf(stderr, "testparts: %v\n", err)
		return 1
	}
	return 0
}

func parse(args []string) (options, error) {
	o := options{part: 1, parts: 1}
	set := flag.NewFlagSet("testparts", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.IntVar(&o.processes, "processes", runtime.NumCPU(), "")
	set.BoolVar(&o.race, "race", false, "")
	set.BoolVar(&o.short, "short", false, "")
	set.StringVar(&o.tags, "tags", "", "")
	set.DurationVar(&o.timeout, "timeout", 10*time.Minute, "")
	set.Func("except", "", func(value string) error {
		o.except = strings.Split(value, ",")
		return nil
	})
	set.Func("part", "", func(value string) error {
		if _, err := fmt.Sscanf(value, "%d/%d", &o.part, &o.parts); err != nil || value != fmt.Sprintf("%d/%d", o.part, o.parts) || o.part < 1 || o.part > o.parts {
			return errors.New("want I/N, with I from 1 to N")
		}
		return nil
	})
	if err := set.Parse(args); err != nil {
		return o, err
	}
	if o.processes < 1 {
		return o, errors.New("-processes takes 1 or more")
	}
	if o.patterns = set.Args(); len(o.patterns) == 0 || len(o.except) == 0 && len(o.patterns) > 1 {
		return o, errors.New("name one package")
	}
	return o, nil
}

// others runs go test on the packages of the patterns that except does not name.
func (o options) others(ctx context.Context, stdout io.Writer) error {
	held := strings.Join(o.patterns, " ")
	out, err := exec.CommandContext(ctx, "go", append([]string{"list", "-tags", o.tags}, o.patterns...)...).Output()
	if err != nil {
		return fmt.Errorf("list %s: %w", held, err)
	}
	packages := strings.Fields(string(out))
	for _, name := range o.except {
		at := slices.Index(packages, name)
		if at < 0 {
			return fmt.Errorf("%s holds no package %s to leave out", held, name)
		}
		packages = slices.Delete(packages, at, at+1)
	}
	all := len(packages)
	if packages = share(packages, o.part, o.parts); len(packages) == 0 {
		return fmt.Errorf("part %d/%d of %s holds no other package", o.part, o.parts, held)
	}
	fmt.Fprintf(stdout, "%d of %d packages, without %s\n", len(packages), all, strings.Join(o.except, " and "))
	args := o.build("test", "-count=1", "-timeout", o.timeout.String())
	if o.short {
		args = append(args, "-short")
	}
	args = append(args, packages...)
	command := exec.CommandContext(ctx, "go", args...)
	command.Stdout, command.Stderr = stdout, stdout
	return command.Run()
}

// build adds the flags that change what go builds.
func (o options) build(args ...string) []string {
	args = append(args, "-tags", o.tags)
	if o.race {
		args = append(args, "-race")
	}
	return args
}

// test builds the package's tests and runs those of the part.
func (o options) test(ctx context.Context, stdout io.Writer) error {
	started, pkg := time.Now(), o.patterns[0]
	work, err := os.MkdirTemp("", "testparts-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	binary := filepath.Join(work, "tests")
	if out, err := exec.CommandContext(ctx, "go", append(o.build("test", "-c", "-o", binary), pkg)...).CombinedOutput(); err != nil {
		return fmt.Errorf("build the tests of %s: %w\n%s", pkg, err, out)
	}
	found, err := exec.CommandContext(ctx, "go", "list", "-tags", o.tags, "-f", "{{.Dir}}", pkg).Output()
	if err != nil {
		return fmt.Errorf("find %s: %w", pkg, err)
	}
	directory := strings.TrimSpace(string(found))
	names, err := list(ctx, binary, directory)
	if err != nil {
		return err
	}
	all := len(names)
	if names = share(names, o.part, o.parts); len(names) == 0 {
		return fmt.Errorf("part %d/%d of %s holds no test", o.part, o.parts, pkg)
	}
	fmt.Fprintf(stdout, "%s: %d of %d tests, built in %s\n", pkg, len(names), all, time.Since(started).Round(time.Second))

	hands := handfuls(names, o.processes)
	queue := make(chan []string, len(hands))
	for _, hand := range hands {
		queue <- hand
	}
	close(queue)
	var (
		workers sync.WaitGroup
		printed sync.Mutex
		failed  []string
		took    []timed
	)
	for range min(o.processes, len(hands)) {
		workers.Go(func() {
			for hand := range queue {
				out, times, wrong := o.hand(ctx, binary, directory, hand)
				printed.Lock()
				took = append(took, times...)
				if len(wrong) > 0 {
					stdout.Write(out)
					failed = append(failed, wrong...)
				}
				printed.Unlock()
			}
		})
	}
	workers.Wait()
	if len(failed) > 0 {
		slices.Sort(failed)
		return fmt.Errorf("%s: %d of %d tests failed or did not run:\n  %s", pkg, len(failed), len(names), strings.Join(failed, "\n  "))
	}
	slices.SortFunc(took, func(a, b timed) int { return cmp.Compare(b.seconds, a.seconds) })
	fmt.Fprintln(stdout, "the slowest, in seconds:")
	for _, test := range took[:min(named, len(took))] {
		fmt.Fprintf(stdout, "%8.2f %s\n", test.seconds, test.name)
	}
	fmt.Fprintf(stdout, "ok  \t%s\t%d tests in %s\n", pkg, len(names), time.Since(started).Round(time.Second))
	return nil
}

// list asks the test binary for the names of its tests, fuzz tests and
// examples. go test runs the same ones.
func list(ctx context.Context, binary, directory string) ([]string, error) {
	command := exec.CommandContext(ctx, binary, "-test.list", "^(Test|Fuzz|Example)")
	command.Dir = directory
	out, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("list the tests: %w", err)
	}
	return strings.Fields(string(out)), nil
}

// share is every parts-th name, from the part-th on.
func share(names []string, part, parts int) []string {
	var held []string
	for i := part - 1; i < len(names); i += parts {
		held = append(held, names[i])
	}
	return held
}

// handfuls cuts names into what one process runs at a time.
func handfuls(names []string, processes int) [][]string {
	if processes == 1 {
		return [][]string{names}
	}
	return slices.Collect(slices.Chunk(names, min(mostAtOnce, max(1, len(names)/(8*processes)))))
}

// ended is the line that a test binary writes when a test ends, with the mark
// that -test.v=test2json puts before it: no test writes that by itself.
var ended = regexp.MustCompile(`\x16 *--- (PASS|FAIL|SKIP): (\S+) \(([0-9.]+)s\)`)

// timed is a test that ended, and how long it took.
type timed struct {
	name    string
	seconds float64
}

// hand runs the named tests in one process. It returns what the process wrote,
// the time of each test and the tests that did not end well.
func (o options) hand(ctx context.Context, binary, directory string, names []string) ([]byte, []timed, []string) {
	args := []string{"-test.run", "^(" + strings.Join(names, "|") + ")$", "-test.v=test2json", "-test.paniconexit0", "-test.timeout", o.timeout.String()}
	if o.short {
		args = append(args, "-test.short")
	}
	command := exec.CommandContext(ctx, binary, args...)
	command.Dir = directory
	out, err := command.CombinedOutput()
	well := map[string]bool{}
	var times []timed
	for _, line := range ended.FindAllSubmatch(out, -1) {
		name := string(line[2])
		well[name] = string(line[1]) != "FAIL"
		if seconds, err := strconv.ParseFloat(string(line[3]), 64); err == nil && slices.Contains(names, name) {
			times = append(times, timed{name, seconds})
		}
	}
	var wrong []string
	for _, name := range names {
		if !well[name] {
			wrong = append(wrong, name)
		}
	}
	if err != nil && len(wrong) == 0 {
		wrong = []string{fmt.Sprintf("the process of %s to %s: %v", names[0], names[len(names)-1], err)}
	}
	return bytes.ReplaceAll(out, []byte{0x16}, nil), times, wrong
}
