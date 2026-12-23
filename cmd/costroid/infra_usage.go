package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	usagefile "github.com/Costroid/costroid/internal/infra/usage"
	"github.com/Costroid/costroid/internal/prices"
)

// infraUsageFile writes the usage file of a plan: each key its resources ask
// for, with no value. It adds to a file that is there and changes no line of
// it. With --platform-url, it puts beside them what the last whole month of
// the person's own bill holds.
func infraUsageFile(ctx context.Context, args []string, now func() time.Time, stdout, stderr io.Writer) error {
	set := flag.NewFlagSet("infra usage", flag.ContinueOnError)
	planPath := set.String("plan", "", "")
	pricesDir := set.String("prices", "", "")
	path := set.String("usage", defaultUsageFile, "")
	address := set.String("platform-url", "", "")
	if err := parseFlags(set, args, infraUsage, stdout, stderr); err != nil {
		return err
	}
	switch {
	case set.NArg() > 0:
		return cli.Mistaken("infra", fmt.Errorf("infra usage takes no arguments, and was given %q: name the plan with --plan", set.Arg(0)))
	case *planPath == "":
		return cli.Mistaken("infra", errors.New("infra usage needs --plan, such as --plan plan.json"))
	case *path == "":
		return cli.Mistaken("infra", errors.New("--usage names no file"))
	}
	if !named(set, "usage") {
		// The file the estimate reads is the one to add to.
		*path = cmp.Or(usageFile("", *planPath), *path)
	}
	from, err := billPlatform(*address, os.Getenv, stderr)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(*planPath)
	if err != nil {
		return fmt.Errorf("plan: %w", err)
	}
	p, err := plan.ParseBeside(data, filepath.Dir(*planPath))
	if err != nil {
		return fmt.Errorf("plan %s: %w", *planPath, err)
	}
	if err := failedPreview(*planPath, p); err != nil {
		return err
	}
	mappingSet, err := mapping.Load(mappings.Files, p.Types())
	if err != nil {
		return err
	}
	bundle := prices.Empty()
	if *pricesDir != "" {
		if bundle, err = prices.Open(*pricesDir, nil); err != nil {
			return fmt.Errorf("prices %s: %w", *pricesDir, err)
		}
	}
	text, err := os.ReadFile(*path)
	isNew := errors.Is(err, fs.ErrNotExist)
	file := &usagefile.File{}
	switch {
	case isNew:
	case err != nil:
		return fmt.Errorf("usage file: %w", err)
	default:
		if file, err = readUsage(*path, mappingSet); err != nil {
			return err
		}
	}
	if *pricesDir == "" {
		needs, _, err := estimate.Needs(p, mappingSet, file, now().UTC())
		if err != nil {
			return err
		}
		bundle = keptToday(needs, now(), stderr)
	}
	// The keys are read without what an earlier run had from a bill, which
	// this run writes again.
	earlier := file.Bill
	bill := earlier
	file.Bill = usagefile.Bill{}
	options := estimate.Options{Plan: p, Mappings: mappingSet, Usage: file, Bundle: bundle, At: now().UTC()}
	var read *billRead
	if from != nil {
		switch is, err := from.readBill(ctx, options); {
		case err != nil:
			fmt.Fprintf(stderr, "costroid: warning: no quantity was read from a bill: %s\n", cli.Plain(err))
		default:
			read, bill = &is, is.bill
			is.tell(*path, stderr)
		}
	}
	keys, err := estimate.Keys(options)
	if err != nil {
		return err
	}
	var resources []usagefile.Resource
	for _, r := range keys {
		resources = append(resources, usagefile.Resource{Of: r.Of, Asked: r.Asked})
	}
	for _, clause := range file.Unmatched(resources) {
		cli.Say(stderr, "costroid: note: in %s, %s. The line stays as it is\n", *path, clause)
	}
	write := usageWriter{built: builtOn(bundle), dated: !isNew, told: map[string]string{}}
	file.Bill = bill
	for n := range keys {
		keys[n].Keys = slices.DeleteFunc(keys[n].Keys, func(key estimate.Key) bool {
			return file.Names(keys[n].Of, key.Name)
		})
	}
	keys = slices.DeleteFunc(keys, func(r estimate.ResourceKeys) bool { return len(r.Keys) == 0 })
	if read != nil {
		fmt.Fprintln(stdout, read.said())
	}
	switch {
	case !bill.Equal(earlier):
	case len(keys) == 0 && isNew:
		fmt.Fprintln(stdout, "No resource of the plan asks for a usage key, so no file was written.")
		return nil
	case len(keys) == 0:
		fmt.Fprintf(stdout, "%s names every key the plan asks for. Nothing was added.\n", *path)
		return nil
	}
	blocks := write.blocks(keys, p)
	if isNew {
		text, err = usagefile.Write(write.head(bundle), usageFoot, blocks)
	} else if text, err = usagefile.SetBill(text, usagefile.Bill{}); err == nil && len(blocks) > 0 {
		text, err = usagefile.Add(text, usageFoot, blocks)
	}
	if err == nil {
		text, err = usagefile.SetBill(text, bill)
	}
	if err != nil {
		return fmt.Errorf("usage file %s, which stays as it is: %w", *path, err)
	}
	if err := replaceFile(*path, text); err != nil {
		return fmt.Errorf("usage file %s: %w", *path, err)
	}
	total := 0
	for _, r := range keys {
		total += len(r.Keys)
	}
	if total == 0 {
		fmt.Fprintf(stdout, "Wrote %s, and no other key of the plan waits for a value.\n", *path)
		return nil
	}
	what, where := "Wrote", "each empty until you fill it in"
	if !isNew {
		what, where = "Added", "each empty until you fill it in, and changed no line that was there"
	}
	fmt.Fprintf(stdout, "%s %s for %s to %s, %s.", what, count(total, "key", "keys"), count(len(keys), "resource", "resources"), *path, where)
	if most := dearestKeys(keys, 3); len(most) > 0 {
		fmt.Fprintf(stdout, " One more unit costs the most for %s.", strings.Join(most, ", "))
	}
	fmt.Fprintln(stdout)
	return nil
}

// usageFoot ends the file that infra usage writes.
var usageFoot = []string{
	"A key that only takes the place of a value the plan states, such as a count of",
	"nodes, is not listed here. The guide lists every key, under The usage file:",
	cli.Documentation + "/infrastructure",
}

type usageWriter struct {
	// built is the day the price bundle was built, empty without one, and
	// dated says to state it beside each price, as the file's head states
	// another.
	built string
	dated bool
	// told is the first entry that holds each key's comment, so the entries
	// after it do not repeat it.
	told map[string]string
}

func builtOn(bundle *prices.Bundle) string {
	at, err := prices.ParseTime(bundle.Manifest.BuiltAt)
	if err != nil {
		return ""
	}
	return at.UTC().Format("2006-01-02")
}

func (w usageWriter) head(bundle *prices.Bundle) []string {
	head := []string{
		"What the plan does not state, for costroid infra estimate. Fill in the keys you",
		"know. The estimate leaves out the part of an empty key, or says what it assumes.",
	}
	if w.built == "" {
		return append(head, "Written without prices. With --prices, the keys that cost the most come first.")
	}
	return append(head,
		fmt.Sprintf("The prices are those of bundle %s, built on %s. They only put", bundle.Manifest.BundleID, w.built),
		"the keys in order: the estimate reads the prices of its own bundle.")
}

// instances is each instance key of an address.
var instances = regexp.MustCompile(`\[(?:[0-9]+|"(?:[^"\\]|\\.)*")\]`)

// blocks makes an entry for each resource, or one for all the instances of a
// block that ask for the same keys.
func (w usageWriter) blocks(keys []estimate.ResourceKeys, p *plan.Plan) []usagefile.Block {
	byBlock := map[string][]estimate.ResourceKeys{}
	name := ofBlock
	for _, r := range keys {
		byBlock[name(r.Address)] = append(byBlock[name(r.Address)], r)
	}
	var out []usagefile.Block
	done := map[string]bool{}
	for _, r := range keys {
		block := name(r.Address)
		group := byBlock[block]
		if done[block] {
			continue
		}
		if len(group) == 1 || !alike(group) || !covers(block, group, p) {
			out = append(out, w.block(r.Address, []estimate.ResourceKeys{r}))
			continue
		}
		done[block] = true
		out = append(out, w.block(block, group))
	}
	return out
}

// alike says the resources ask for the same keys, and that the estimate does
// the same without each.
func alike(group []estimate.ResourceKeys) bool {
	byName := func(r estimate.ResourceKeys) []estimate.Key {
		return slices.SortedFunc(slices.Values(r.Keys), func(a, b estimate.Key) int { return cmp.Compare(a.Name, b.Name) })
	}
	first := byName(group[0])
	return !slices.ContainsFunc(group[1:], func(r estimate.ResourceKeys) bool {
		return !slices.EqualFunc(first, byName(r), func(a, b estimate.Key) bool {
			return a.Name == b.Name && a.Assumed == b.Assumed && a.Default == b.Default && a.Optional == b.Optional && a.Beside == b.Beside
		})
	})
}

// covers says the pattern names the resources of the group and no other of
// the plan.
func covers(pattern string, group []estimate.ResourceKeys, p *plan.Plan) bool {
	file, err := usagefile.Parse(fmt.Appendf(nil, "version: %d\nresources: {%q: {x: }}\n", usagefile.Version, pattern))
	if err != nil {
		return false
	}
	n := 0
	for _, r := range p.Resources {
		if file.Names(estimate.UsageOf(r), "x") {
			n++
		}
	}
	return n == len(group)
}

func (w usageWriter) block(key string, group []estimate.ResourceKeys) usagefile.Block {
	block := usagefile.Block{Key: key}
	first := group[0]
	if len(group) > 1 {
		block.Comment = append(block.Comment, fmt.Sprintf("%d resources of one block.", len(group)))
	}
	priced := slices.DeleteFunc(slices.Clone(first.Priced), func(part string) bool {
		return slices.ContainsFunc(group, func(r estimate.ResourceKeys) bool { return !slices.Contains(r.Priced, part) })
	})
	if len(priced) > 0 {
		block.Comment = append(block.Comment, wrapped("Priced without these keys: "+strings.Join(priced, ", ")+".")...)
	}
	// from is the entry that explains every key so far, empty when no one does.
	from := ""
	for n, key := range first.Keys {
		low, high := key, key
		for _, r := range group[1:] {
			other := r.Keys[slices.IndexFunc(r.Keys, func(k estimate.Key) bool { return k.Name == key.Name })]
			if other.PerUnit.Cmp(low.PerUnit) < 0 {
				low = other
			}
			if other.PerUnit.Cmp(high.PerUnit) > 0 {
				high = other
			}
		}
		about := w.about(key, low, high)
		where, told := w.told[about]
		if told {
			about = "As for " + where + "."
		} else {
			w.told[about] = block.Key
		}
		if n == 0 {
			from = where
		} else if where != from {
			from = ""
		}
		block.Lines = append(block.Lines, usagefile.Line{Name: key.Name, Comment: wrapped(about)})
	}
	if from != "" && len(block.Lines) > 1 {
		for n := range block.Lines {
			block.Lines[n].Comment = nil
		}
		block.Lines[0].Comment = wrapped("These keys are explained at " + from + ".")
	}
	return block
}

// about is the comment of a key: what it is, its unit and price, and what the
// estimate does without it. The price is that of the resources with the
// lowest and the highest.
func (w usageWriter) about(key, low, high estimate.Key) string {
	text := key.Description
	if key.Kind == "number" {
		text += " In " + key.Unit
		switch {
		case low.WithOthers || high.WithOthers:
			text += ", priced once another key here has a value"
		case high.PerUnit.Sign() > 0:
			text += ", at " + comment.Money("USD", low.PerUnit.String())
			if low.PerUnit.Cmp(high.PerUnit) != 0 {
				text += " to " + comment.Money("USD", high.PerUnit.String())
			}
			text += " a month for one more"
			if w.dated {
				text += " by the prices of " + w.built
			}
		}
		text += "."
	} else if len(key.Values) > 0 {
		text += " One of " + strings.Join(key.Values, ", ") + "."
	}
	if key.Beside {
		text += " Read only once other keys here have a value."
	}
	switch {
	case key.Assumed && key.Default == "":
		text += " Empty: the estimate takes a value of its own, not shown here, as the plan marks one it reads as sensitive."
	case key.Assumed && key.Reason != "":
		text += fmt.Sprintf(" Empty: taken as %s, as %s.", key.Default, strings.TrimSuffix(key.Reason, "."))
	case key.Assumed:
		text += fmt.Sprintf(" Empty: taken as %s.", key.Default)
	case key.Beside:
	case key.Optional:
		text += " Empty: the estimate does not count it."
	default:
		text += " Empty: left out of the figure."
	}
	return text
}

// dearestKeys names the keys whose next unit costs the most, a name once.
func dearestKeys(keys []estimate.ResourceKeys, most int) []string {
	type priced struct {
		address string
		key     estimate.Key
	}
	var all []priced
	for _, r := range keys {
		for _, key := range r.Keys {
			if key.PerUnit.Sign() > 0 && !key.WithOthers {
				all = append(all, priced{r.Address, key})
			}
		}
	}
	slices.SortStableFunc(all, func(a, b priced) int { return b.key.PerUnit.Cmp(a.key.PerUnit) })
	var out, seen []string
	for _, p := range all {
		if len(out) < most && !slices.Contains(seen, p.key.Name) {
			seen = append(seen, p.key.Name)
			out = append(out, fmt.Sprintf("%s of %s (%s, in %s)", p.key.Name, p.address, comment.Money("USD", p.key.PerUnit.String()), p.key.Unit))
		}
	}
	return out
}

// wrapped breaks a comment into lines a terminal shows whole.
func wrapped(text string) []string {
	const width = 92
	var lines []string
	for _, word := range strings.Fields(text) {
		if n := len(lines) - 1; n >= 0 && len(lines[n])+1+len(word) <= width {
			lines[n] += " " + word
			continue
		}
		lines = append(lines, word)
	}
	return lines
}

// replaceFile writes the text to path in one rename, so a stop midway leaves
// the file that was there. A file keeps its mode, and a link stays one.
func replaceFile(path string, text []byte) error {
	mode := fs.FileMode(0o644)
	if to, err := filepath.EvalSymlinks(path); err == nil {
		path = to
	}
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	_, err = temporary.Write(text)
	if err := errors.Join(err, temporary.Chmod(mode), temporary.Close()); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}
