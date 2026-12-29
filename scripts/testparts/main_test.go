package main

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const sample = "./testdata/sample"

func TestEveryTestOfAPackageRunsAndPasses(t *testing.T) {
	for _, processes := range []string{"1", "4"} {
		var stdout, stderr bytes.Buffer
		if code := run(t.Context(), []string{"-processes", processes, sample}, &stdout, &stderr); code != 0 {
			t.Fatalf("%s processes: exit %d\n%s%s", processes, code, stdout.String(), stderr.String())
		}
		if !strings.Contains(stdout.String(), "7 of 7 tests") || !strings.Contains(stdout.String(), "ok  \t"+sample+"\t7 tests in ") {
			t.Errorf("%s processes: %s", processes, stdout.String())
		}
	}
}

// TestATestThatFailsOrDoesNotRunIsNamed holds that a test which fails, one
// that ends its process and those after it in that process each fail the
// command, also where the output claims that they passed.
func TestATestThatFailsOrDoesNotRunIsNamed(t *testing.T) {
	for _, test := range []struct {
		does, processes string
		named, silent   []string
	}{
		{"fail", "4", []string{"asked to fail", "1 of 7", "\n  TestFails"}, []string{"\n  TestLast"}},
		{"leave", "4", []string{"1 of 7", "\n  TestLeaves"}, []string{"\n  TestLast"}},
		{"leave", "1", []string{"4 of 7", "\n  TestLeaves", "\n  TestLast"}, nil},
		{"claim", "1", []string{"4 of 7", "\n  TestLeaves", "\n  TestLast"}, nil},
	} {
		t.Setenv("SAMPLE", test.does)
		var said bytes.Buffer
		if code := run(t.Context(), []string{"-processes", test.processes, sample}, &said, &said); code != 1 {
			t.Errorf("%s with %s processes: exit %d", test.does, test.processes, code)
		}
		for _, want := range test.named {
			if !strings.Contains(said.String(), want) {
				t.Errorf("%s with %s processes does not say %q:\n%s", test.does, test.processes, want, said.String())
			}
		}
		for _, not := range test.silent {
			if strings.Contains(said.String(), not) {
				t.Errorf("%s with %s processes names %q:\n%s", test.does, test.processes, not, said.String())
			}
		}
	}
}

func TestThePartsHoldEachTestOnce(t *testing.T) {
	var names []string
	for i := range 101 {
		names = append(names, fmt.Sprintf("Test%03d", i))
	}
	for parts := 1; parts <= 5; parts++ {
		var held []string
		for part := 1; part <= parts; part++ {
			for _, hand := range handfuls(share(names, part, parts), 4) {
				held = append(held, hand...)
			}
		}
		slices.Sort(held)
		if !slices.Equal(held, names) {
			t.Errorf("%d parts hold %d tests of %d", parts, len(held), len(names))
		}
	}
}

func TestAWrongCommandLineIsRefused(t *testing.T) {
	for _, args := range [][]string{{}, {"a", "b"}, {"-except", "a"}, {"-processes", "0", sample}, {"-part", "0/2", sample}, {"-part", "3/2", sample}, {"-part", "1/2x", sample}, {"-part", "2", sample}} {
		var said bytes.Buffer
		if code := run(t.Context(), args, &said, &said); code != 2 {
			t.Errorf("%q: exit %d\n%s", args, code, said.String())
		}
	}
}

// TestEveryOtherPackageRuns leaves out the package it names, and refuses a
// name that no package has, so a package that was renamed is not run twice
// and none is run nowhere.
func TestEveryOtherPackageRuns(t *testing.T) {
	t.Setenv("SAMPLE", "fail")
	for _, test := range []struct {
		except string
		code   int
		want   string
	}{
		{"github.com/Costroid/costroid/scripts/testparts/testdata/sample", 0, "1 of 1 packages, without "},
		{"github.com/Costroid/costroid/scripts/testparts/testdata/other", 1, "TestFails"},
		{"github.com/Costroid/costroid/scripts/testparts/testdata/gone", 1, "holds no package"},
	} {
		var said bytes.Buffer
		if code := run(t.Context(), []string{"-except", test.except, sample, "./testdata/other"}, &said, &said); code != test.code || !strings.Contains(said.String(), test.want) {
			t.Errorf("without %s: exit %d, want %d and %q:\n%s", test.except, code, test.code, test.want, said.String())
		}
	}
}
