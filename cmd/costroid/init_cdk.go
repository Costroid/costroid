package main

import (
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// maxSources is how many files of a CDK app init reads.
const maxSources = 400

var (
	cdkSource = []string{".ts", ".js", ".mjs", ".py"}
	// cdkTest is a file or a directory that holds an app's tests, whose stacks
	// nobody deploys.
	cdkTest = regexp.MustCompile(`(^|/)(tests?|__tests__)/|\.(test|spec)\.[a-z]+$|(^|/)test_[^/]*$|_test\.py$|\.d\.ts$`)
	// cdkClass is the first line of a class at the start of a line, with the
	// class it extends, in TypeScript and in Python.
	cdkClass = regexp.MustCompile(`(?m)^(?:export )?(?:default )?(?:abstract )?class (\w+)(?:<[^{]*>)?(?: extends (?:\w+\.)*(\w+)|\((?:\w+\.)*(\w+))?`)
	// cdkMade is a construct that the code makes: the variable that holds it,
	// its class, the construct it is made in and its name.
	cdkMade = regexp.MustCompile("(?:\\b(\\w+)\\s*(?::[^=\\n]*)?=\\s*)?(?:\\bnew\\s+)?(?:\\b\\w+\\.)*\\b(\\w+)\\(\\s*((?:self\\.|this\\.)?\\w+)\\s*,\\s*[\"'`]([A-Za-z][A-Za-z0-9-]*)[\"'`]")
	// commentLine is a line of the code that is a comment, in the languages init
	// reads an app in.
	commentLine = regexp.MustCompile(`(?m)^[ \t]*(?://|#|\*).*$`)
)

// madeConstruct is one match of cdkMade.
type madeConstruct struct{ held, class, in, name string }

// cdkCode is what the code of a CDK app makes, as far as it can be read
// without running it.
type cdkCode struct {
	// app are the constructs made in the files that can hold the app, and of
	// those that each class makes, by the class.
	app []madeConstruct
	of  map[string][]madeConstruct
	// extends is the class that a class extends.
	extends map[string]string
}

// readCDK reads the sources of the app in a directory. The app itself is made
// in that directory, in bin or in src, and its classes anywhere below it.
func readCDK(directory string) cdkCode {
	code := cdkCode{of: map[string][]madeConstruct{}, extends: map[string]string{}}
	files := 0
	walkOwn(directory, func(file, name string, _ fs.DirEntry) {
		if files == maxSources || !slices.Contains(cdkSource, filepath.Ext(name)) || cdkTest.MatchString(name) {
			return
		}
		files++
		text, _ := readStart(file)
		source := string(codeOf(text))
		classes := cdkClass.FindAllStringSubmatchIndex(source, -1)
		for n, at := range classes {
			end := len(source)
			if n+1 < len(classes) {
				end = classes[n+1][0]
			}
			class := source[at[2]:at[3]]
			for _, base := range [][2]int{{at[4], at[5]}, {at[6], at[7]}} {
				if base[0] >= 0 {
					code.extends[class] = source[base[0]:base[1]]
				}
			}
			code.of[class] = append(code.of[class], madeIn(source[at[0]:end])...)
		}
		if slices.Contains([]string{".", "bin", "src"}, path.Dir(name)) {
			code.app = append(code.app, madeIn(source)...)
		}
	})
	return code
}

func madeIn(text string) []madeConstruct {
	var made []madeConstruct
	for _, match := range cdkMade.FindAllStringSubmatch(text, -1) {
		made = append(made, madeConstruct{match[1], match[2], match[3], match[4]})
	}
	return made
}

// kind is the class of the CDK that a class extends, through others of the
// code, or the class itself.
func (c cdkCode) kind(class string) string {
	for range len(c.extends) {
		base, ok := c.extends[class]
		if !ok {
			break
		}
		class = base
	}
	return class
}

func (c cdkCode) isStage(class string) bool { return c.kind(class) == "Stage" }

// isStack says a class is a stack by what it extends, or by its name where its
// code is not the app's.
func (c cdkCode) isStack(class string) bool {
	return !c.isStage(class) && !strings.Contains(c.kind(class), "NestedStack") &&
		(c.kind(class) == "Stack" || strings.Contains(class, "Stack"))
}

// stacks are the names under which the CDK lists the stacks of the app: those
// of a stage after its name, as Prod/Shop, and those of a stage that a
// pipeline deploys after the pipeline's too.
func (c cdkCode) stacks() []string {
	var names []string
	add := func(name string) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	// into adds the stacks out of the constructs made that are in one of the class,
	// which the code calls by one of the names.
	var into func(under, class string, made []madeConstruct, names []string, depth int)
	into = func(under, class string, made []madeConstruct, names []string, depth int) {
		if depth > 5 {
			return
		}
		for _, one := range made {
			if !slices.Contains(names, one.in) {
				continue
			}
			name := under + one.name
			switch {
			case c.isStage(one.class):
				if one.held != "" {
					into(name+"/", one.class, made, []string{one.held, "this." + one.held, "self." + one.held}, depth+1)
				}
				// What a class makes, the ones that extend it make too.
				for class, n := one.class, 0; class != "" && n < len(c.extends); class, n = c.extends[class], n+1 {
					into(name+"/", one.class, c.of[class], []string{"this", "self"}, depth+1)
				}
			case c.isStack(one.class) && (!c.isStack(class) || c.kind(one.class) == "Stack"):
				// A class of someone else's in a stack may be a nested one.
				add(name)
				into(name+"/", one.class, c.of[one.class], []string{"this", "self"}, depth+1)
			}
		}
	}
	into("", "", c.app, []string{"app", "this.app", "self.app"}, 0)
	return names
}

// codeOf is a source with no line that is a comment alone.
func codeOf(source []byte) []byte { return commentLine.ReplaceAll(source, nil) }
