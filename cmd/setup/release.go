package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// The registered command remains a regular file. Its digest identifies the
// installed pair even if setup is interrupted immediately after the rename.
type release struct {
	Build  string `json:"build"`
	Helper string `json:"setup_sha256"`
}

func copyProgram(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}

func installedBuild(target string) string {
	sum, err := digest(target)
	if err != nil {
		return ""
	}
	r, _ := readRelease(filepath.Join(filepath.Dir(target), "versions", sum))
	return r.Build
}

func readRelease(dir string) (release, error) {
	var r release
	data, err := os.ReadFile(filepath.Join(dir, "build.json"))
	if err != nil || json.Unmarshal(data, &r) != nil || r.Build == "" {
		return release{}, errStorage
	}
	return r, nil
}

// Save both programs outside the account and key storage. Never replace the
// contents of a pinned directory, including when the same version is retried.
func saveRelease(root, server, helper, id string) error {
	versions := filepath.Join(root, "versions")
	if err := os.Mkdir(versions, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return errStorage
	}
	if info, err := os.Lstat(versions); err != nil || !info.IsDir() || !privateFile(versions, info) {
		return errStorage
	}
	sum, err := digest(server)
	if err != nil {
		return errStorage
	}
	helperSum, err := digest(helper)
	if err != nil {
		return errStorage
	}
	want := release{Build: id, Helper: helperSum}
	dir := filepath.Join(versions, sum)
	if info, err := os.Lstat(dir); err == nil {
		if !info.IsDir() || !privateFile(dir, info) {
			return errStorage
		}
		have, err := readRelease(dir)
		if err != nil || have != want || !sameBinary(server, filepath.Join(dir, "kalcp")) ||
			!sameBinary(helper, filepath.Join(dir, "setup")) {
			return errStorage
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return errStorage
	}
	stage, err := os.MkdirTemp(versions, ".new-")
	if err != nil {
		return errStorage
	}
	defer os.RemoveAll(stage)
	data, err := json.Marshal(want)
	if err != nil || writePrivate(filepath.Join(stage, "build.json"), data) != nil ||
		copyProgram(server, filepath.Join(stage, "kalcp")) != nil ||
		copyProgram(helper, filepath.Join(stage, "setup")) != nil {
		return errStorage
	}
	return os.Rename(stage, dir)
}
