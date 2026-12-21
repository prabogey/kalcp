//go:build darwin || linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/prabogey/kalcp/internal/buildinfo"
)

func TestUpdateOptions(t *testing.T) {
	for _, args := range [][]string{
		{"--update"}, {"--rollback"}, {"--bundle", "--update", "--replace"},
		{"--bundle", "--rollback", "--connect"}, {"--running-build", "unexpected"},
	} {
		if _, err := parse(args); err == nil {
			t.Fatal("accepted invalid options")
		}
	}
	if _, err := parse([]string{"--bundle", "--update", "--running-build", "v1.0.0+" + strings.Repeat("a", 40)}); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseSwitch(t *testing.T) {
	for _, mode := range []string{"public", "signed"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			client := &fakeClient{t: t}
			actions := []string{"install"}
			if mode == "signed" {
				actions = []string{"prepare-key", "finish"}
			}
			for _, name := range actions {
				if _, err := fixtureRun(t, root, "codex", name, "test-key", false, client); err != nil {
					t.Fatal(err)
				}
			}
			// The test executable doubles as an unversioned MCP server with
			// synthetic account responses. Migrate it on the first upgrade.
			t.Setenv("KALCP_TEST_LEGACY", "1")
			old := buildinfo.ID()
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			target, account := client.entry.Command, client.entry.Args[1]
			if os.Remove(target) != nil || copyProgram(exe, target) != nil {
				t.Fatal("cannot stage the legacy server")
			}
			if verify(exe, account, mode == "public") == nil {
				t.Fatal("fresh install accepted a legacy-only tool list")
			}
			profile, err := digest(account)
			if err != nil {
				t.Fatal(err)
			}
			version, commit := buildinfo.Version, buildinfo.Commit
			defer func() { buildinfo.Version, buildinfo.Commit = version, commit }()
			buildinfo.Commit = strings.Repeat("b", 40)
			buildinfo.Version = "canary-" + buildinfo.Commit
			next := buildinfo.ID()
			if verify(exe, account, mode == "public") == nil {
				t.Fatal("accepted the wrong server revision")
			}
			failRestart := false
			step := func(action, running string) (result, error) {
				build := func(path string, _ bool) error {
					if action != "update" {
						t.Fatal("tried to build or download on rollback")
					}
					return os.WriteFile(path, []byte("synthetic B"), 0700)
				}
				check := func(program, path string, public bool) error {
					if failRestart && program == target {
						return errOffline
					}
					if public != (mode == "public") || path != account {
						t.Fatal("update changed access")
					}
					return nil
				}
				o := options{action: action, running: running, bundle: true}
				r := result{Client: "codex"}
				err := run(o, &r, setupPaths{root, root}, "", build, check, client.invoke, nil)
				return r, err
			}
			lock, err := os.Open(filepath.Join(root, "setup.lock"))
			if err != nil || lockSetup(lock) != nil {
				t.Fatal("cannot simulate concurrent update")
			}
			if _, err := step("update", old); err == nil || !sameBinary(exe, target) {
				t.Fatal("competing update changed installation")
			}
			if err := lock.Close(); err != nil {
				t.Fatal(err)
			}
			failRestart = true
			if _, err := step("update", old); !errors.Is(err, errOffline) || !sameBinary(exe, target) {
				t.Fatal("restart failure did not restore A", err)
			}
			failRestart = false
			r, err := step("update", old)
			if err != nil || r.Mode != mode || r.Requested != next || r.Installed != next ||
				r.Running != old || r.Activation != "reload_required" {
				t.Fatal("did not detect stale client", err)
			}
			before, _ := os.Stat(target)
			r, err = step("update", next)
			after, _ := os.Stat(target)
			if err != nil || r.Activation != "current" || !os.SameFile(before, after) {
				t.Fatal("repeat update replaced B", err)
			}
			r, err = step("rollback", next)
			if err != nil || r.Mode != mode || r.Installed != old || !sameBinary(exe, target) ||
				r.Activation != "reload_required" || r.Verified != "draft_buy_limit" {
				t.Fatal("offline rollback failed", err)
			}
			if got, err := digest(account); err != nil || got != profile || client.adds != 1 {
				t.Fatal("changed profile or registration")
			}
			if err := verifyBuild(target, account, mode == "public", old, nil, allowLegacyTools); err != nil {
				t.Fatal("restored server did not confirm original mode", err)
			}
		})
	}
}

func TestInterruptedSwitch(t *testing.T) {
	root, stage := t.TempDir(), t.TempDir()
	target, candidate := filepath.Join(root, "kalcp"), filepath.Join(stage, "kalcp")
	for path, id := range map[string]string{target: "0.2.0", candidate: "0.3.0"} {
		if os.WriteFile(path, []byte(id), 0700) != nil || saveRelease(root, path, path, id) != nil {
			t.Fatal("cannot stage release")
		}
	}
	if err := rememberPrevious(target, candidate, stage); err != nil || installedBuild(target) != "0.2.0" {
		t.Fatal("preparing rollback changed A", err)
	}
	old, _ := digest(target)
	if err := os.Rename(candidate, target); err != nil || installedBuild(target) != "0.3.0" {
		t.Fatal("interruption after atomic switch lost B", err)
	}
	if id, _, err := stageRollback(target, candidate, true); err != nil || id != "0.2.0" {
		t.Fatal("interruption lost rollback path", err)
	}
	if err := os.WriteFile(filepath.Join(root, "versions", old, "kalcp"), []byte("corrupt"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := stageRollback(target, candidate, true); err != errPrevious || installedBuild(target) != "0.3.0" {
		t.Fatal("corrupt rollback accepted")
	}
}
