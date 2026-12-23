// Run a development command with the same-package tests beside their sources.
// The temporary module keeps private identifiers private and the checkout clean.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tests go test ./...")
		os.Exit(2)
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) (err error) {
	dir, err := os.MkdirTemp("", "kalcp-tests-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()

	// Copy only the module inputs, assets, examples and scripts used by tests.
	// Exclude the runner itself so a nested go test ./... cannot recurse.
	for _, name := range []string{"cmd", "internal", "examples"} {
		if err := os.CopyFS(filepath.Join(dir, name), os.DirFS(name)); err != nil {
			return err
		}
	}
	for _, name := range []string{"scripts", "docs"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0755); err != nil {
			return err
		}
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		return err
	}
	files = append(files, "go.mod", "go.sum", ".golangci.yml", "scripts/install.sh", "scripts/prepare.sh", "docs/validation.md", "docs/transcript.txt")
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0644); err != nil {
			return err
		}
	}
	if err := os.CopyFS(dir, os.DirFS("tests/_go")); err != nil {
		return err
	}

	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
