package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/prabogey/kalcp/internal/buildinfo"
)

type stagedServer struct {
	id, helper string
	check      func(string, string, bool) error
}

// Source installs, releases and offline restores use the same installation
// transaction. The selected build supplies both pre- and post-switch checks.
func stageServer(o options, target, binary string, public bool, buildServer func(string, bool) error, check func(string, string, bool) error) (stagedServer, error) {
	var p stagedServer
	if o.action == "rollback" {
		id, verify, err := stageRollback(target, binary, public)
		return stagedServer{id: id, check: verify}, err
	}
	if o.from != "" {
		id, err := stagePin(o.from, binary)
		p.id, p.helper = id, o.from
		p.check = func(program, profile string, public bool) error {
			return verifyBuild(program, profile, public, id, nil, allowLegacyTools)
		}
		return p, err
	}
	p.check = check
	if buildinfo.Commit != "" {
		if !o.bundle {
			return p, errOptions
		}
		self, err := os.Executable()
		if err != nil || buildServer(binary, true) != nil {
			return p, errStorage
		}
		p.id, p.helper = buildinfo.ID(), self
	} else if buildServer(binary, o.bundle) != nil {
		return p, errBuild
	}
	return p, nil
}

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
	if err != nil || json.Unmarshal(data, &r) != nil || !validBuild.MatchString(r.Build) {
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
	var helperSum string
	if helper != "" {
		helperSum, err = digest(helper)
		if err != nil {
			return errStorage
		}
	}
	want := release{Build: id, Helper: helperSum}
	dir := filepath.Join(versions, sum)
	if info, err := os.Lstat(dir); err == nil {
		if !info.IsDir() || !privateFile(dir, info) {
			return errStorage
		}
		have, err := readRelease(dir)
		if err != nil || have.Build != id || !sameBinary(server, filepath.Join(dir, "kalcp")) {
			return errStorage
		}
		// A previously unversioned install may have only a verified server.
		// A later exact pin can supply its missing setup helper.
		if have.Helper == "" && helper != "" {
			path := filepath.Join(dir, "setup")
			if !sameBinary(helper, path) && copyProgram(helper, path) != nil {
				return errStorage
			}
			data, err := json.Marshal(want)
			tmp := filepath.Join(filepath.Dir(server), "build.json")
			if err != nil || writePrivate(tmp, data) != nil || os.Rename(tmp, filepath.Join(dir, "build.json")) != nil {
				return errStorage
			}
		} else if have != want || helper != "" && !sameBinary(helper, filepath.Join(dir, "setup")) {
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
	defer func() { _ = os.RemoveAll(stage) }()
	data, err := json.Marshal(want)
	if err != nil || writePrivate(filepath.Join(stage, "build.json"), data) != nil ||
		copyProgram(server, filepath.Join(stage, "kalcp")) != nil ||
		helper != "" && copyProgram(helper, filepath.Join(stage, "setup")) != nil {
		return errStorage
	}
	return os.Rename(stage, dir)
}
