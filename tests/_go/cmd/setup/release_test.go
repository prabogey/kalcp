//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoredRelease(t *testing.T) {
	root, pair := t.TempDir(), t.TempDir()
	target := filepath.Join(root, "kalcp")
	server, helper := filepath.Join(pair, "kalcp"), filepath.Join(pair, "setup")
	for _, path := range []string{server, helper} {
		if err := os.WriteFile(path, []byte(filepath.Base(path)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyProgram(server, target); err != nil {
		t.Fatal(err)
	}
	if installedBuild(target) != "" {
		t.Fatal("reported an unversioned install as a release")
	}
	for range 2 {
		if err := saveRelease(root, server, helper, "0.2.0"); err != nil || installedBuild(target) != "0.2.0" {
			t.Fatal("did not preserve installed version", err)
		}
	}
	sum, _ := digest(target)
	dir := filepath.Join(root, "versions", sum)
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 3 ||
		!sameBinary(target, filepath.Join(dir, "kalcp")) || !sameBinary(helper, filepath.Join(dir, "setup")) {
		t.Fatal("expected a separate server, helper and build record")
	}
	if err := os.WriteFile(helper, []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	if saveRelease(root, server, helper, "0.2.0") == nil || installedBuild(target) != "0.2.0" {
		t.Fatal("replaced the pinned pair")
	}
}
