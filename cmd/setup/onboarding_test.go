package main

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/prabogey/kalcp/internal/kalshi"
)

func TestSetupActions(t *testing.T) {
	o, err := parse(nil)
	if err != nil || o.action != "status" || o.client != "auto" {
		t.Fatal("default should only inspect")
	}
	for _, args := range [][]string{{"--install", "--public"}, {"--public", "--start-over"}, {"--install", "--secret-stdin"}, {"--reuse", "--replace"}, {"--finish", "--prepare-key"}, {"--finish"}, {"--cancel", "--attempt", "stale"}, {"--key-id", "synthetic-secret"}, {"--finish", "synthetic-secret"}, {"--replace"}} {
		if _, err := parse(args); err != errOptions {
			t.Fatal("accepted ambiguous or sensitive arguments")
		}
	}
}

func TestClientDetection(t *testing.T) {
	for _, tc := range []struct{ request, available, marker, want string }{
		{"auto", "claude", "", "claude"}, {"auto", "codex", "", "codex"},
		{"auto", "codex claude", "", ""}, {"auto", "", "", ""},
		{"auto", "codex claude", "CODEX_THREAD_ID", "codex"},
		{"auto", "codex claude", "CLAUDECODE", "claude"},
		{"auto", "codex", "CLAUDECODE", ""},
		{"claude", "codex claude", "CODEX_THREAD_ID", "claude"},
		{"json", "", "", "json"}, {"bogus", "codex", "", ""},
	} {
		lookup := func(name string) (string, error) {
			if slices.Contains(strings.Fields(tc.available), name) {
				return name, nil
			}
			return "", os.ErrNotExist
		}
		env := func(name string) string {
			if name == tc.marker {
				return "1"
			}
			return ""
		}
		got, err := selectClient(tc.request, lookup, env)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("%+v got %q %v", tc, got, err)
		}
	}
}

func TestSetupSecretIsOneShot(t *testing.T) {
	names := []string{secretName, "KALSHI_API_KEY_ID", "KALSHI_PRIVATE_KEY_PATH", "KALSHI_PRIVATE_KEY_PEM"}
	for _, name := range names {
		t.Setenv(name, "unrelated")
	}
	t.Setenv(secretName, "synthetic-id")
	id, err := takeSecret(nil)
	if err != nil || id != "synthetic-id" {
		t.Fatal("wrong binding")
	}
	for _, name := range names {
		if _, ok := os.LookupEnv(name); ok {
			t.Fatal("child would inherit account settings")
		}
	}
	if id, err := takeSecret(nil); err != nil || id != "" {
		t.Fatal("reused secret")
	}
}

// Fake client CLI. No real client, installed server, or account is used.
type fakeClient struct {
	t                     *testing.T
	entry                 command
	adds                  int
	failAdd, failReadback bool
	keys, attempt         string
}

func (f *fakeClient) invoke(name string, args ...string) ([]byte, []byte, error) {
	f.t.Helper()
	switch args[1] {
	case "get":
		if f.entry.Command == "" {
			msg := "Error: No MCP server named 'kalcp' found."
			if name == "claude" {
				msg = "No MCP server found with name: kalcp"
			}
			return nil, []byte(msg), errors.New("missing")
		}
		if f.failReadback {
			return nil, []byte("synthetic-secret"), errors.New("cli failed")
		}
		if name == "claude" {
			return []byte(fmt.Sprintf("kalcp:\n  Scope: User config (available in all your projects)\n  Type: stdio\n  Command: %s\n  Args: %s\n", f.entry.Command, strings.Join(f.entry.Args, " "))), nil, nil
		}
		data, _ := json.Marshal(map[string]any{"transport": f.entry, "enabled": true})
		return data, nil, nil
	case "add":
		f.adds++
		if f.failAdd {
			return nil, []byte("synthetic-secret"), errors.New("denied")
		}
		prefix := []string{"mcp", "add"}
		if name == "claude" {
			prefix = append(prefix, "--transport", "stdio", "--scope", "user")
		}
		prefix = append(prefix, "kalcp", "--")
		if len(args) != len(prefix)+3 || !slices.Equal(args[:len(prefix)], prefix) || args[len(args)-2] != "--config" {
			f.t.Fatal("unexpected registration")
		}
		f.entry = command{args[len(prefix)], args[len(prefix)+1:]}
		return nil, nil, nil
	}
	f.t.Fatal("unexpected client command")
	return nil, nil, nil
}

func fixtureRun(t *testing.T, dir, client, action, id string, replace bool, f *fakeClient) (result, error) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	build := func(path string, _ bool) error { return os.WriteFile(path, []byte("candidate-"+action), 0700) }
	check := func(_ string, profile string, public bool) error { return verify(exe, profile, public) }
	r := result{Client: client}
	paths := setupPaths{dir, dir}
	if f.keys != "" {
		paths.keys = f.keys
	}
	o := options{action: action, replace: replace}
	if action == "start-over" {
		o, err = parse([]string{"--cancel", "--start-over"})
		if err != nil {
			t.Fatal(err)
		}
	}
	if action == "finish" {
		o.attempt = f.attempt
	}
	err = run(o, &r, paths, id, build, check, f.invoke, nil)
	if r.Secret != nil {
		resume, e := parse(r.Secret.Resume)
		if e != nil || resume.action != "finish" || resume.client != client || resume.replace != replace {
			t.Fatal("invalid resume arguments")
		}
		f.attempt = resume.attempt
	}
	data, _ := json.Marshal(r)
	output := string(data) + fmt.Sprint(err)
	for _, secret := range []string{"test-key", "rejected-key", "synthetic-secret", "PRIVATE KEY", "key_id", "private_key_path"} {
		if strings.Contains(output, secret) {
			t.Fatal("setup exposed credential data")
		}
	}
	return r, err
}

func TestAgentConversation(t *testing.T) {
	for _, client := range []string{"codex", "claude"} {
		t.Run(client, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "with spaces", "kalcp")
			f := &fakeClient{t: t}
			step := func(action, id string) result {
				t.Helper()
				r, err := fixtureRun(t, dir, client, action, id, false, f)
				if err != nil {
					t.Fatal(err)
				}
				return r
			}
			if r := step("status", ""); r.Mode != "none" {
				t.Fatal("unexpected profile")
			}
			if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("status wrote files")
			}
			r := step("install", "")
			if r.Mode != "public" || r.Verified != "draft_buy_limit" || r.Registration != "confirmed" || f.adds != 1 {
				t.Fatal("public install failed")
			}
			prepare := step("prepare-key", "")
			block, _ := pem.Decode([]byte(prepare.PublicKey))
			if block == nil || block.Type != "PUBLIC KEY" || prepare.Secret == nil || prepare.Secret.Environment != secretName || prepare.Secret.Label != "Kalshi API Key ID" || !slices.Equal(prepare.Secret.Resume, []string{"--finish", "--client", client, "--attempt", fingerprint(prepare.PublicKey)}) {
				t.Fatal("missing public registration data")
			}
			pub, err := x509.ParsePKIXPublicKey(block.Bytes)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := pub.(ed25519.PublicKey); !ok {
				t.Fatal("expected Ed25519")
			}
			if step("prepare-key", "").PublicKey != prepare.PublicKey {
				t.Fatal("retry changed public key")
			}
			for _, bad := range []string{"", "synthetic-secret\nsecond-line", "rejected-key"} {
				if _, err := fixtureRun(t, dir, client, "finish", bad, false, f); err == nil {
					t.Fatal("invalid binding succeeded")
				}
				if step("status", "").Mode != "public" || step("prepare-key", "").PublicKey != prepare.PublicKey {
					t.Fatal("failed retry changed state")
				}
			}
			r = step("finish", "test-key")
			if r.Mode != "signed" || r.Verified != "draft_buy_limit" || r.Registration != "confirmed" {
				t.Fatal("signed upgrade did not verify")
			}
			profile, err := kalshi.ReadProfile(filepath.Join(dir, "account.json"))
			if err != nil || profile.KeyID != "test-key" || filepath.Dir(profile.KeyPath) != dir {
				t.Fatal("wrong signed profile")
			}
			if key, err := publicKey(profile.KeyPath); err != nil || key != prepare.PublicKey {
				t.Fatal("stored different key")
			}
			if _, err := os.Stat(filepath.Join(dir, "pending")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("pending marker survived")
			}
			if runtime.GOOS != "windows" {
				for name, mode := range map[string]os.FileMode{dir: 0700, profile.KeyPath: 0600, filepath.Join(dir, "account.json"): 0600} {
					if info, err := os.Stat(name); err != nil || info.Mode().Perm() != mode {
						t.Fatal("unsafe storage")
					}
				}
			}
			if step("install", "").Mode != "signed" || f.adds != 1 {
				t.Fatal("reinstall changed mode or duplicated registration")
			}
			for _, action := range []string{"public", "prepare-key", "finish"} {
				if _, err := fixtureRun(t, dir, client, action, "", false, f); err != errRotate {
					t.Fatal("signed profile unprotected")
				}
			}
			rotate, err := fixtureRun(t, dir, client, "prepare-key", "", true, f)
			if err != nil || rotate.PublicKey == prepare.PublicKey {
				t.Fatal("rotation reused active key")
			}
			if r, err := fixtureRun(t, dir, client, "public", "", true, f); err != nil || r.Mode != "public" {
				t.Fatal("explicit disconnect failed")
			}
			if key, err := publicKey(profile.KeyPath); err != nil || key != prepare.PublicKey {
				t.Fatal("lost previous private key")
			}
		})
	}
}

func TestRegistrationFailures(t *testing.T) {
	for _, cause := range []string{"conflict", "add", "readback"} {
		t.Run(cause, func(t *testing.T) {
			dir := t.TempDir()
			f := &fakeClient{t: t}
			if _, err := fixtureRun(t, dir, "codex", "install", "", false, f); err != nil {
				t.Fatal(err)
			}
			if _, err := fixtureRun(t, dir, "codex", "prepare-key", "", false, f); err != nil {
				t.Fatal(err)
			}
			switch cause {
			case "conflict":
				f.entry.Command = "unrelated"
			case "add":
				f.entry = command{}
				f.failAdd = true
			case "readback":
				f.entry = command{}
				f.failReadback = true
			}
			if _, err := fixtureRun(t, dir, "codex", "finish", "test-key", false, f); err == nil {
				t.Fatal("unconfirmed registration succeeded")
			}
			if cause == "conflict" && f.adds != 1 {
				t.Fatal("replaced conflicting entry")
			}
			for name, want := range map[string]string{executable(): "candidate-install", "account.json": `{"public":true}`} {
				if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != want {
					t.Fatal("failed upgrade changed installation")
				}
			}
		})
	}
}

func TestManagedKeySafety(t *testing.T) {
	dir := t.TempDir()
	if err := secureDirectory(dir); err != nil {
		t.Fatal(err)
	}
	path, err := pendingKey(dir, true, kalshi.Profile{})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := publicKey(path); err != errPending {
			t.Fatal("used exposed key")
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(dir, "pending"), path); err != nil {
			t.Fatal(err)
		}
		if _, err := publicKey(path); err != errPending {
			t.Fatal("used linked key")
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "pending"), []byte(markerPrefix+strings.Repeat("../", 10)+"xx"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := pendingKey(dir, true, kalshi.Profile{}); err != errPending {
		t.Fatal("path traversal accepted")
	}
}

func TestRegistrationIsFailClosed(t *testing.T) {
	for _, client := range []string{"codex", "claude"} {
		for _, invalid := range []string{"unexpected settings", "synthetic-secret", ""} {
			cli := func(_ string, _ ...string) ([]byte, []byte, error) {
				if invalid == "" {
					return nil, []byte("permission denied"), errors.New("synthetic-secret")
				}
				return []byte(invalid), nil, nil
			}
			if _, err := registration(cli, client, command{Command: "expected"}); err != errInspect && err != errConflict {
				t.Fatal("unsafe registration")
			}
		}
	}
}

func TestPrivateSecretPipe(t *testing.T) {
	for _, name := range []string{secretName, "KALSHI_API_KEY_ID", "KALSHI_PRIVATE_KEY_PATH", "KALSHI_PRIVATE_KEY_PEM"} {
		t.Setenv(name, "")
	}
	fromPipe := func(data string) (string, error) {
		t.Helper()
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		if _, err := w.WriteString(data); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return takeSecret(r)
	}
	if id, err := fromPipe("test-key"); err != nil || id != "test-key" {
		t.Fatal("did not read protected input")
	}
	if _, err := fromPipe(strings.Repeat("x", 131)); err != errSecret {
		t.Fatal("accepted oversized input")
	}
	t.Setenv(secretName, "other")
	if _, err := fromPipe("test-key"); err != errSecret {
		t.Fatal("accepted multiple sources")
	}
	file, err := os.CreateTemp(t.TempDir(), "not-a-pipe")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := takeSecret(file); err != errSecret {
		t.Fatal("accepted ordinary file")
	}
}

func TestMissingLegacyKeyNeedsExplicitChange(t *testing.T) {
	dir := privateStage(t)
	data, _ := json.Marshal(kalshi.Profile{KeyID: "test-key", KeyPath: filepath.Join(dir, "missing.pem")})
	if err := os.WriteFile(filepath.Join(dir, "account.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	f := &fakeClient{t: t}
	if _, err := fixtureRun(t, dir, "codex", "install", "", false, f); err == nil || f.adds != 0 {
		t.Fatal("silently switched modes")
	}
	if _, err := fixtureRun(t, dir, "codex", "public", "", false, f); err != errRotate {
		t.Fatal("lost protection for existing profile")
	}
	if r, err := fixtureRun(t, dir, "codex", "public", "", true, f); err != nil || r.Mode != "public" {
		t.Fatal("could not explicitly disconnect missing key")
	}
}

func TestIdenticalBuildKeepsInstalledExecutable(t *testing.T) {
	dir := t.TempDir()
	f := &fakeClient{t: t}
	if _, err := fixtureRun(t, dir, "claude", "install", "", false, f); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(f.entry.Command)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixtureRun(t, dir, "claude", "install", "", false, f); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(f.entry.Command)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("replaced a running copy unnecessarily")
	}
}

func TestWindowsKeysStayLocal(t *testing.T) {
	root := t.TempDir()
	roaming, local := filepath.Join(root, "Roaming"), filepath.Join(root, "Local")
	paths := hostPaths("windows", roaming, local)
	if paths.install != filepath.Join(roaming, "kalcp") || paths.keys != filepath.Join(local, "kalcp") {
		t.Fatal("wrong Windows paths")
	}
	for _, bad := range []string{"", "relative", roaming, filepath.Join(roaming, "subdir")} {
		if err := hostPaths("windows", roaming, bad).secureKeys(true); err != errPrivate {
			t.Fatal("unsafe local storage accepted")
		}
	}
	f := &fakeClient{t: t, keys: paths.keys}
	for _, action := range []string{"install", "prepare-key", "finish", "reuse"} {
		if _, err := fixtureRun(t, paths.install, "codex", action, "test-key", false, f); err != nil {
			t.Fatal(err)
		}
		if action == "prepare-key" {
			if _, err := os.Stat(filepath.Join(paths.keys, "pending")); err != nil {
				t.Fatal("missing local pending state")
			}
		}
	}
	if f.entry.Command != filepath.Join(paths.install, executable()) || f.adds != 1 {
		t.Fatal("registration changed")
	}
	ref, err := kalshi.ReadProfile(filepath.Join(paths.install, "account.json"))
	if err != nil || filepath.Dir(ref.KeyPath) != paths.keys {
		t.Fatal("key outside local storage")
	}
	files, err := os.ReadDir(paths.install)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".pem") || file.Name() == "pending" {
			t.Fatal("roaming private material")
		}
	}
}

func TestDisconnectInvalidatesDelayedFinish(t *testing.T) {
	dir := t.TempDir()
	f := &fakeClient{t: t}
	for _, action := range []string{"prepare-key", "finish", "prepare-key"} {
		if _, err := fixtureRun(t, dir, "codex", action, "test-key", true, f); err != nil {
			t.Fatal(err)
		}
	}
	stale := f.attempt
	if _, err := fixtureRun(t, dir, "codex", "public", "", true, f); err != nil {
		t.Fatal(err)
	}
	if _, err := fixtureRun(t, dir, "codex", "finish", "test-key", true, f); err != errPending {
		t.Fatal("late authorization reconnected account")
	}
	if _, err := fixtureRun(t, dir, "codex", "prepare-key", "", false, f); err != nil {
		t.Fatal(err)
	}
	if f.attempt == stale {
		t.Fatal("reused cancelled authorization")
	}
	f.attempt = stale
	if _, err := fixtureRun(t, dir, "codex", "finish", "test-key", true, f); err != errExpired {
		t.Fatal("stale callback accepted on new attempt")
	}
	if r, err := fixtureRun(t, dir, "codex", "status", "", false, f); err != nil || r.Mode != "public" {
		t.Fatal("late callback changed access")
	}
}

func TestCancelAndRestartDamagedSetup(t *testing.T) {
	for _, damage := range []string{"missing key", "truncated pointer", "cancelled"} {
		t.Run(damage, func(t *testing.T) {
			dir := t.TempDir()
			f := &fakeClient{t: t}
			for _, action := range []string{"prepare-key", "finish"} {
				if _, err := fixtureRun(t, dir, "codex", action, "test-key", false, f); err != nil {
					t.Fatal(err)
				}
			}
			account := filepath.Join(dir, "account.json")
			current, err := kalshi.ReadProfile(account)
			if err != nil {
				t.Fatal(err)
			}
			first, err := fixtureRun(t, dir, "codex", "prepare-key", "", true, f)
			if err != nil {
				t.Fatal(err)
			}
			path, err := pendingKey(dir, false, current)
			if err != nil {
				t.Fatal(err)
			}
			switch damage {
			case "missing key":
				err = os.Remove(path)
			case "truncated pointer":
				err = os.Truncate(filepath.Join(dir, "pending"), 2)
			}
			if err != nil {
				t.Fatal(err)
			}
			if damage != "cancelled" {
				if _, err := fixtureRun(t, dir, "codex", "prepare-key", "", true, f); err != errPending {
					t.Fatal("damaged key reused")
				}
			}
			cancel := "cancel"
			if damage != "cancelled" {
				cancel = "start-over"
			}
			if _, err := fixtureRun(t, dir, "codex", cancel, "", false, f); err != nil {
				t.Fatal(err)
			}
			if _, err := fixtureRun(t, dir, "codex", "finish", "test-key", true, f); err != errPending {
				t.Fatal("cancelled callback accepted")
			}
			next, err := fixtureRun(t, dir, "codex", "prepare-key", "", true, f)
			if err != nil || next.PublicKey == first.PublicKey {
				t.Fatal("could not restart rotation")
			}
			if damage != "missing key" {
				if key, err := publicKey(path); err != nil || key != first.PublicKey {
					t.Fatal("deleted old key")
				}
			}
			if after, err := kalshi.ReadProfile(account); err != nil || after != current {
				t.Fatal("changed active profile")
			}
			if _, err := publicKey(current.KeyPath); err != nil {
				t.Fatal("lost active key")
			}
		})
	}
}

func TestUnrecognizedPendingFileSurvives(t *testing.T) {
	for _, contents := range []string{"keep me", strings.Repeat("a", 32), markerPrefix + strings.Repeat("x", 32)} {
		dir := privateStage(t)
		marker := filepath.Join(dir, "pending")
		if err := os.WriteFile(marker, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		f := &fakeClient{t: t, entry: command{Command: "other"}}
		if _, err := fixtureRun(t, dir, "codex", "public", "", false, f); err != errConflict {
			t.Fatal("expected conflict")
		}
		f.entry = command{}
		for _, action := range []string{"public", "cancel"} {
			if _, err := fixtureRun(t, dir, "codex", action, "", false, f); err != nil {
				t.Fatal(err)
			}
			if b, err := os.ReadFile(marker); err != nil || string(b) != contents {
				t.Fatal("changed unrelated file")
			}
		}
		if _, err := fixtureRun(t, dir, "codex", "prepare-key", "", false, f); err != errPending {
			t.Fatal("accepted unrelated file")
		}
		if _, err := fixtureRun(t, dir, "codex", "start-over", "", false, f); err != nil {
			t.Fatal(err)
		}
		if _, err := fixtureRun(t, dir, "codex", "prepare-key", "", false, f); err != nil {
			t.Fatal(err)
		}
		saved, err := filepath.Glob(filepath.Join(dir, ".preserved-*", "pending"))
		if err != nil || len(saved) != 1 {
			t.Fatal("missing recovery copy")
		}
		if b, err := os.ReadFile(saved[0]); err != nil || string(b) != contents {
			t.Fatal("changed recovery copy")
		}
	}
}

func TestClaudeMissingEntry(t *testing.T) {
	message := "No MCP server named \"kalcp\". Run `claude mcp add` to add one."
	cli := func(string, ...string) ([]byte, []byte, error) { return nil, []byte(message), errors.New("missing") }
	if found, err := registered(cli, "claude", command{}); err != nil || found {
		t.Fatal("missed current Claude response")
	}
	if _, err := registered(cli, "codex", command{}); err != errInspect {
		t.Fatal("wrong client accepted")
	}
	message = "unexpected " + message
	if _, err := registered(cli, "claude", command{}); err != errInspect {
		t.Fatal("ambiguous result accepted")
	}
}
