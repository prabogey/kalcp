//go:build darwin || linux

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareScript(t *testing.T) {
	// A closed PATH keeps this fixture independent of installed Go, curl,
	// client tools and network access. Neither script branch runs setup.
	bin := t.TempDir()
	for _, name := range []string{"dirname", "mktemp", "mkdir", "rm", "grep", "uname"} {
		real, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(real, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	stub := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nset -eu\n"+body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	stub("go", `
		[ -z "${KALCP_SETUP_KEY_ID-}${KALSHI_API_KEY_ID-}" ] || exit 99
		case "$1" in
			version) echo "go version go$VERSION linux/amd64" ;;
			build) [ "$CGO_ENABLED" = 0 ] && [ "$2" = -buildvcs=false ] && [ "$7" = . ] && [ "$8" = ./cmd/setup ] && : > "$6/setup" ;;
			*) exit 2 ;;
		esac`)
	stub("curl", `for arg do last=$arg; done
		echo untrusted > "$last"`)
	stub("sha256sum", `echo "mismatched  $1"`)
	run := func(version string) (string, error) {
		cmd := exec.Command("/bin/sh", "../../scripts/prepare.sh")
		cmd.Env = []string{"PATH=" + bin, "TMPDIR=" + t.TempDir(), "VERSION=" + version, "KALCP_SETUP_KEY_ID=fixture", "KALSHI_API_KEY_ID=fixture"}
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	if out, err := run("1.25.0"); err != nil || filepath.Base(out) != "setup" {
		t.Fatalf("existing compiler: %q, %v", out, err)
	}
	if out, err := run("1.24.0"); err == nil || !strings.Contains(out, "verification failed") {
		t.Fatal("unverified archive did not stop preparation")
	}
}

func TestClientOutsideShellPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir())
	dir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "claude")
	if err := os.WriteFile(path, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if got, err := findCLI("claude"); err != nil || got != path {
		t.Fatal("missed the user's client")
	}
}

func TestRepairMissingExecuteBit(t *testing.T) {
	dir := t.TempDir()
	f := &fakeClient{t: t}
	if _, err := fixtureRun(t, dir, "codex", "install", "", false, f); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f.entry.Command, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := fixtureRun(t, dir, "codex", "install", "", false, f); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(f.entry.Command); err != nil || info.Mode().Perm()&0100 == 0 {
		t.Fatal("executable was not repaired")
	}
	if f.adds != 1 {
		t.Fatal("recreated registration")
	}
}
