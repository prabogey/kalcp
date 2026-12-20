package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
)

// Codex skips untrusted project settings. A missing CLI result is insufficient
// authorization to add a global entry if a project might already define one.
// Only the CLI can confirm a match. Never load settings by changing trust.
func checkCodexProject() error {
	dir, err := os.Getwd()
	if err != nil {
		return errInspect
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return errInspect
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return errInspect
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return errInspect
	}
	for ; dir != home && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if err := checkProjectConfig(filepath.Join(dir, ".codex")); err != nil {
			return err
		}
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			return errInspect
		}
	}
	return nil
}

func checkProjectConfig(dir string) error {
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.IsDir() {
		return errInspect
	}
	path := filepath.Join(dir, "config.toml")
	info, err = os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return errInspect
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return errInspect
	}
	// Check only for possible keys. Fail closed on escaped TOML strings,
	// even if an unrelated value or comment can trigger a false positive.
	if (bytes.Contains(data, []byte("mcp_servers")) && bytes.Contains(data, []byte("kalcp"))) ||
		bytes.Contains(data, []byte(`\u`)) || bytes.Contains(data, []byte(`\U`)) || bytes.Contains(data, []byte(`\x`)) {
		return errProject
	}
	return nil
}
