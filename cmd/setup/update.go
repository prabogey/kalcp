package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

var (
	validBuild  = regexp.MustCompile(`^(canary-[0-9a-f]{40}|v[0-9]+\.[0-9]+(\.[0-9]+)?\+[0-9a-f]{40}|[0-9]+\.[0-9]+\.[0-9]+)$`)
	validSum    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	errPrevious = errors.New("no intact previous build was found. Keep this installation and request an exact published release")
)

func (o options) switching() bool {
	return o.action == "update" || o.action == "rollback"
}

// The first releases can be pinned but their helpers predate --update. The
// caller supplies the verified pair returned by install.sh. Bind both MCP
// checks to that release instead of the newer helper managing the switch.
func stagePin(helper, binary string) (string, error) {
	dir := filepath.Dir(helper)
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	var m struct{ Version, Commit, Channel, OS, Arch string }
	if err != nil || json.Unmarshal(data, &m) != nil || m.OS != "darwin" || m.Arch != "arm64" ||
		m.Channel != "canary" || m.Version != "canary-"+m.Commit || !validBuild.MatchString(m.Version) ||
		filepath.Base(helper) != "setup" {
		return "", errors.New("use the verified setup path returned by install.sh for this early canary")
	}
	if copyProgram(filepath.Join(dir, "kalcp"), binary) != nil {
		return "", errStorage
	}
	return m.Version, nil
}

// Only the active client can supply a running build. A probe launched by this
// helper cannot establish what an already open conversation is using.
func (r *result) compareBuilds() {
	if r.Installed == "" {
		return
	}
	r.Activation = "reload_required"
	if r.Registration == "pending" {
		return
	}
	if r.Running == r.Installed {
		r.Activation = "current"
		r.Next = "Builds match. Confirm the mode and read-only tools for this build in this conversation."
		return
	}
	r.Next = "Installed, reload required. Confirm the build, mode and read-only tools for this build in a fresh client session."
}

// Updating must never add a registration, even if a project entry disappeared.
func existingRegistration(cli clientCLI, client string, server command) (func() error, error) {
	if client == "json" {
		return nil, nil
	}
	check := func() error {
		ok, err := registered(cli, client, server)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("no matching Kalcp registration. Check the client and project before updating")
		}
		return nil
	}
	return check, check()
}

// Each new build points back to the verified bytes that it replaced. Write
// this link before the atomic switch. A crash on either side of the rename
// leaves the active executable's own rollback path usable.
func rememberPrevious(target, program, stage string) error {
	previous, err := digest(target)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errStorage
	}
	next, err := digest(program)
	if err != nil {
		return errStorage
	}
	if previous == next {
		return nil
	}
	root := filepath.Dir(target)
	versions := filepath.Join(root, "versions")
	old := filepath.Join(versions, previous)
	if _, err := os.Lstat(old); errors.Is(err, os.ErrNotExist) {
		// Legacy installs predate the cache. Verify the old program without
		// supplying account data and preserve its reported identity.
		profile := filepath.Join(stage, "probe.json")
		var id string
		if writePrivate(profile, []byte(`{"public":true}`)) != nil ||
			verifyBuild(target, profile, true, "", &id, allowLegacyTools) != nil ||
			saveRelease(root, target, "", id) != nil {
			return errPrevious
		}
	}
	if _, err := intactRelease(old); err != nil {
		return errPrevious
	}
	tmp := filepath.Join(stage, "previous")
	if writePrivate(tmp, []byte(previous)) != nil ||
		os.Rename(tmp, filepath.Join(versions, next, "previous")) != nil {
		return errStorage
	}
	return nil
}

func intactRelease(dir string) (release, error) {
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() || !privateFile(dir, info) {
		return release{}, errPrevious
	}
	r, err := readRelease(dir)
	if err != nil {
		return release{}, errPrevious
	}
	files := map[string]string{"kalcp": filepath.Base(dir)}
	if r.Helper != "" {
		files["setup"] = r.Helper
	}
	for name, want := range files {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0700 || !privateFile(path, info) {
			return release{}, errPrevious
		}
		if got, err := digest(path); err != nil || got != want {
			return release{}, errPrevious
		}
	}
	return r, nil
}

func stageRollback(target, binary string, public bool) (string, func(string, string, bool) error, error) {
	versions := filepath.Join(filepath.Dir(target), "versions")
	if info, err := os.Lstat(versions); err != nil || !info.IsDir() || !privateFile(versions, info) {
		return "", nil, errPrevious
	}
	current, err := digest(target)
	if err != nil {
		return "", nil, errPrevious
	}
	active := filepath.Join(versions, current)
	if _, err := intactRelease(active); err != nil {
		return "", nil, errPrevious
	}
	data, err := os.ReadFile(filepath.Join(active, "previous"))
	if err != nil || !validSum.Match(data) || string(data) == current {
		return "", nil, errPrevious
	}
	dir := filepath.Join(versions, string(data))
	r, err := intactRelease(dir)
	if err != nil {
		return "", nil, errPrevious
	}
	if copyProgram(filepath.Join(dir, "kalcp"), binary) != nil {
		return "", nil, errStorage
	}
	// A real signed startup requires Kalshi. Probe the previous server
	// offline using a disposable public profile and keep the signed one intact.
	probe := filepath.Join(filepath.Dir(binary), "probe.json")
	if !public && writePrivate(probe, []byte(`{"public":true}`)) != nil {
		return "", nil, errStorage
	}
	check := func(program, profile string, _ bool) error {
		if sum, err := digest(program); err != nil || sum != string(data) {
			return errPrevious
		}
		if !public {
			profile = probe
		}
		return verifyBuild(program, profile, true, r.Build, nil, allowLegacyTools)
	}
	return r.Build, check, nil
}
