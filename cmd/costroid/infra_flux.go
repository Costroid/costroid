package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/infra/flux"
)

// infraFlux prints the manifests that Flux deploys from a directory.
func infraFlux(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	set := flag.NewFlagSet("infra flux", flag.ContinueOnError)
	var skip []string
	set.Func("skip", "", func(name string) error {
		skip = append(skip, name)
		return nil
	})
	if err := parseFlags(set, args, infraUsage, stdout, stderr); err != nil {
		return err
	}
	if set.NArg() != 1 {
		return cli.Mistaken("infra", errors.New("infra flux takes the directory that Flux syncs a cluster from, such as clusters/production"))
	}
	directory, err := filepath.Abs(set.Arg(0))
	if err != nil {
		return err
	}
	if info, err := os.Stat(directory); err != nil || !info.IsDir() {
		return fmt.Errorf("%s is no directory", set.Arg(0))
	}
	root := repositoryOf(directory)
	cluster, err := filepath.Rel(root, directory)
	if err != nil {
		return err
	}
	return flux.Print(ctx, flux.Options{
		Root: root, Cluster: filepath.ToSlash(cluster), Skip: skip, Run: runRenderer,
		Note: func(line string) { cli.Say(stderr, "costroid: note: %s\n", line) },
	}, stdout)
}

// repositoryOf is the directory of the repository that holds this one. Outside of
// any, it is the working directory, where that holds it, or the directory itself.
func repositoryOf(directory string) string {
	for at := directory; ; at = filepath.Dir(at) {
		if _, err := os.Lstat(filepath.Join(at, ".git")); err == nil {
			return at
		}
		if at == filepath.Dir(at) {
			break
		}
	}
	if working, err := os.Getwd(); err == nil {
		if name, err := filepath.Rel(working, directory); err == nil && filepath.IsLocal(name) {
			return working
		}
	}
	return directory
}

// maxSaid bounds what an error repeats of a program that renders.
const maxSaid = 1000

// runRenderer runs helm or kubectl. What it prints are manifests, which can hold
// Secrets, so an error repeats only what it says on stderr.
func runRenderer(ctx context.Context, directory, program string, args ...string) ([]byte, error) {
	var printed, said bytes.Buffer
	command := exec.CommandContext(ctx, program, args...)
	command.Dir, command.Stdout, command.Stderr = directory, &printed, &said
	err := command.Run()
	if errors.Is(err, exec.ErrNotFound) {
		return nil, fmt.Errorf("%s is not installed here", program)
	}
	if err != nil {
		reason := strings.TrimSpace(strings.ToValidUTF8(said.String(), ""))
		if len(reason) > maxSaid {
			reason = strings.ToValidUTF8(reason[:maxSaid], "") + "..."
		}
		return nil, fmt.Errorf("%s %s failed: %s", program, args[0], strings.ReplaceAll(reason, "\n", "\n  "))
	}
	return printed.Bytes(), nil
}
