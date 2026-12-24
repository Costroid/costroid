package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/infra/helmfile"
)

// releaseName is a name that a selector of helmfile can hold.
var releaseName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)

// infraHelmfile prints the manifests that helmfile deploys.
func infraHelmfile(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	set := flag.NewFlagSet("infra helmfile", flag.ContinueOnError)
	file := set.String("file", "", "")
	environment := set.String("environment", "", "")
	var skip []string
	set.Func("skip", "", func(name string) error {
		if !releaseName.MatchString(name) {
			return errors.New("it takes the name of a release")
		}
		skip = append(skip, name)
		return nil
	})
	if err := parseFlags(set, args, infraUsage, stdout, stderr); err != nil {
		return err
	}
	if set.NArg() > 0 {
		return cli.Mistaken("infra", fmt.Errorf("infra helmfile takes no argument beside its flags, so not %s", set.Arg(0)))
	}
	directory, err := os.Getwd()
	if err != nil {
		return err
	}
	if directory, err = filepath.EvalSymlinks(directory); err != nil {
		return err
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	return helmfile.Print(ctx, helmfile.Options{
		Root: repositoryOf(directory), Directory: directory, File: *file, Environment: *environment, Skip: skip, Program: program,
		Note: func(line string) { cli.Say(stderr, "costroid: note: %s\n", line) },
	}, stdout)
}
