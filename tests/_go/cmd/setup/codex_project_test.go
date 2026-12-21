package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func codexProject(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	project := filepath.Join(home, "test project")
	for _, dir := range []string{os.Getenv("CODEX_HOME"), filepath.Join(project, ".git"), filepath.Join(project, ".codex")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(project)
	return filepath.Join(project, ".codex", "config.toml"), filepath.Join(home, ".codex", "config.toml")
}

func TestCodexHiddenEntry(t *testing.T) {
	local, _ := codexProject(t)
	if err := checkCodexProject(); err != nil {
		t.Fatalf("empty project settings directory should be allowed: %v", err)
	}
	if err := os.Mkdir("subdir", 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir("subdir")
	f := &fakeClient{t: t}
	for _, settings := range []string{
		"[mcp_servers.kalcp]",
		`mcp_servers = { "kalcp" = { enabled = false } }`,
		`["mcp_serv\u0065rs".'kalcp']`,
	} {
		if err := os.WriteFile(local, []byte(settings), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := registration(f.invoke, "codex", command{}); err != errProject {
			t.Fatalf("expected project warning, got %v", err)
		}
	}
	if err := os.WriteFile(local, []byte("[mcp_servers.other]"), 0600); err != nil {
		t.Fatal(err)
	}
	want := command{"test", []string{"--config", "test.json"}}
	apply, err := registration(f.invoke, "codex", want)
	if err != nil || apply() != nil || f.adds != 1 {
		t.Fatal("unrelated entries should not prevent registration")
	}
	apply, err = registration(f.invoke, "codex", want)
	if err != nil {
		t.Fatal(err)
	}
	f.entry = command{}
	if apply() != errInspect || f.adds != 1 {
		t.Fatal("recreated an entry that disappeared during installation")
	}
}

func TestCodexToolFilters(t *testing.T) {
	for _, filter := range []string{
		`"enabled_tools":[]`, `"disabled_tools":["draft_buy_limit"]`,
		`"enabled_tools":["draft_buy_limit"]`, `"disabled_tools":["get_quote"]`,
	} {
		cli := func(string, ...string) ([]byte, []byte, error) {
			return []byte(`{"enabled":true,"transport":{"command":"test"},` + filter + `}`), nil, nil
		}
		if _, err := registered(cli, "codex", command{Command: "test"}); err != errConflict {
			t.Fatal("accepted an entry hiding a required tool")
		}
	}
}

func TestCodexProjectRegistration(t *testing.T) {
	if os.Getenv("KALCP_TEST_CODEX") != "1" {
		t.Skip("set KALCP_TEST_CODEX=1 to check project settings with the installed CLI")
	}
	local, global := codexProject(t)
	const settings = `[mcp_servers.kalcp]
command = "test path/kalcp"
args = ["--config", "test path/account.json"]

[mcp_servers.other]
command = "other"
`
	if err := os.WriteFile(local, []byte(settings), 0600); err != nil {
		t.Fatal(err)
	}
	match := func() error { return register("codex", "test path/kalcp", "test path/account.json") }
	if err := match(); err != errProject {
		t.Fatalf("expected hidden project warning, got %v", err)
	}
	project, err := filepath.EvalSymlinks(filepath.Dir(filepath.Dir(local)))
	if err != nil {
		t.Fatal(err)
	}
	trust := fmt.Sprintf("[projects.%q]\ntrust_level = \"trusted\"\n", project)
	if err := os.WriteFile(global, []byte(trust), 0600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := match(); err != nil {
			t.Fatal(err)
		}
	}
	if err := register("codex", "conflict", "test path/account.json"); err != errConflict {
		t.Fatal("accepted a different project command")
	}
	for path, want := range map[string]string{local: settings, global: trust} {
		if data, err := os.ReadFile(path); err != nil || string(data) != want {
			t.Fatal("changed project or global settings")
		}
	}
}
