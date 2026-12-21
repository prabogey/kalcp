package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/mcpserver"
)

// In the test executable only, act as the child server with a fake HTTP transport.
// No real keys or network access are used during the setup handshake.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "--config" {
		http.DefaultTransport = fixtureTransport{}
		client, _, err := kalshi.New(context.Background(), os.Args[2], false)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		mode := mcpserver.Signed
		if !client.Signed() || os.Getenv("KALCP_TEST_REPORT_PUBLIC") == "1" {
			mode = mcpserver.Public
		}
		s := mcpserver.New(mode, client)
		if os.Getenv("KALCP_TEST_LEGACY") == "1" {
			s.RemoveTools("search_markets", "get_market", "get_quote", "get_orderbook")
		}
		if s.Run(context.Background(), mcpserver.Stdio()) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type fixtureTransport struct{}

func (fixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	id := req.Header.Get("KALSHI-ACCESS-KEY")
	sig, err := base64.StdEncoding.DecodeString(req.Header.Get("KALSHI-ACCESS-SIGNATURE"))
	if req.Method != "GET" || err != nil || len(sig) == 0 {
		return nil, errors.New("expected signed read")
	}
	if encoded := os.Getenv("KALCP_TEST_PUBLIC"); encoded != "" {
		pub, err := base64.StdEncoding.DecodeString(encoded)
		message := req.Header.Get("KALSHI-ACCESS-TIMESTAMP") + req.Method + req.URL.Path
		if err != nil || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, []byte(message), sig) {
			return &http.Response{StatusCode: 401, Body: http.NoBody}, nil
		}
	}
	scopes := `["read"]`
	switch id {
	case "test-key", "fixture-PRIVATE-marker":
	case "fixture-EXCESS-marker":
		scopes = `["read","write::trade"]`
	case "fixture-OFFLINE-marker":
		return nil, errors.New("synthetic outage")
	case "fixture-BUDGET-marker":
	default:
		return &http.Response{StatusCode: 401, Body: http.NoBody}, nil
	}
	var body string
	switch req.URL.Path {
	case "/trade-api/v2/api_keys":
		body = fmt.Sprintf(`{"api_keys":[{"api_key_id":"%s","scopes":%s}]}`, id, scopes)
	case "/trade-api/v2/account/limits":
		body = `{"usage_tier":"basic","read":{"refill_rate":200,"bucket_capacity":600}}`
		if id == "fixture-BUDGET-marker" {
			body = "{}"
		}
	default:
		return nil, errors.New("unexpected read")
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Date": {time.Now().UTC().Format(http.TimeFormat)}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestInstallerHandshake(t *testing.T) {
	dir := t.TempDir()
	stage := privateStage(t)
	account := filepath.Join(dir, "account.json")
	target := filepath.Join(dir, "kalcp")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	ref := kalshi.Profile{KeyID: "test-key", KeyPath: filepath.Join(dir, "original key.pem")}
	if err := os.WriteFile(ref.KeyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(stage, "kalcp")

	check := func(_ string, profile string, public bool) error { return verify(exe, profile, public) }
	if err := os.WriteFile(binary, []byte("candidate"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(account, []byte(`{"public":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := (installation{binary: binary, target: target, account: account, replace: true, profile: ref}).commit(check, nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(account)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(ref)
	if string(got) != string(want) {
		t.Fatal("saved more than the key reference")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(account)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("insecure profile mode")
		}
	}
	t.Setenv("KALCP_TEST_REPORT_PUBLIC", "1")
	if err := verify(exe, account, false); err == nil || !strings.Contains(err.Error(), "did not confirm") {
		t.Fatal("public mode passed signed setup")
	}
	t.Setenv("KALCP_TEST_REPORT_PUBLIC", "0")
	ref.KeyID = "rejected-key"
	if err := os.WriteFile(binary, []byte("new version"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := (installation{binary: binary, target: target, account: account, replace: true, profile: ref}).commit(check, nil); err == nil {
		t.Fatal("bad credential passed")
	}
	old, err := os.ReadFile(target)
	if err != nil || string(old) != "candidate" {
		t.Fatal("failed auth overwrote existing binary")
	}
	old, err = os.ReadFile(account)
	if err != nil || string(old) != string(want) {
		t.Fatal("failed auth overwrote profile")
	}
	if err := (installation{binary: binary, target: target, account: account, reuse: true}).commit(check, nil); err != nil {
		t.Fatal(err)
	}
}

func TestCodexRegistration(t *testing.T) {
	if os.Getenv("KALCP_TEST_CODEX") != "1" {
		t.Skip("set KALCP_TEST_CODEX=1 to exercise the installed CLI with a disposable CODEX_HOME")
	}
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	target := filepath.Join(dir, "test path", "kalcp")
	account := filepath.Join(dir, "account.json")
	for i := 0; i < 2; i++ {
		if err := register("codex", target, account); err != nil {
			t.Fatal(err)
		}
	}
	if err := register("codex", "unrelated", account); err == nil {
		t.Fatal("overwrote existing configuration")
	}
	data, err := exec.Command("codex", "mcp", "get", "kalcp", "--json").Output()
	var got struct {
		Transport command `json:"transport"`
	}
	if err != nil || json.Unmarshal(data, &got) != nil || got.Transport.Command != target ||
		len(got.Transport.Args) != 2 || got.Transport.Args[0] != "--config" || got.Transport.Args[1] != account {
		t.Fatal("Codex registration did not match the installed command")
	}
}

func TestProtectKeyFromReplacement(t *testing.T) {
	dir := t.TempDir()
	target, account := filepath.Join(dir, "kalcp"), filepath.Join(dir, "account.json")
	if err := os.WriteFile(account, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{target, account} {
		if err := os.WriteFile(path, []byte("synthetic-key"), 0600); err != nil {
			t.Fatal(err)
		}
		candidate := filepath.Join(privateStage(t), "candidate")

		check := func(string, string, bool) error { t.Fatal("credential collision reached verification"); return nil }
		if err := (installation{binary: candidate, target: target, account: account, replace: true, profile: kalshi.Profile{KeyID: "test-key", KeyPath: path}}).commit(check, nil); err == nil || !strings.Contains(err.Error(), "installation files") {
			t.Fatal("expected key collision error", err)
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != "synthetic-key" {
			t.Fatal("key was overwritten")
		}
	}
}

func TestClaudeRegistration(t *testing.T) {
	if os.Getenv("KALCP_TEST_CLAUDE") != "1" {
		t.Skip("set KALCP_TEST_CLAUDE=1 to test the installed Claude Code CLI in a temporary home")
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(dir, ".claude"))
	t.Setenv("CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "1")
	t.Setenv("DISABLE_AUTOUPDATER", "1")
	t.Chdir(dir)
	target := filepath.Join(dir, "test path", "kalcp")
	account := filepath.Join(dir, "account.json")
	if err := register("claude", target, account); err != nil {
		t.Fatal(err)
	}
	data, err := exec.Command("claude", "mcp", "get", "kalcp").Output()
	if err != nil || !strings.Contains(string(data), target) || !strings.Contains(string(data), "--config "+account) {
		t.Fatal("Claude registration did not match the installed command")
	}
	if err := register("claude", "unrelated", account); err == nil {
		t.Fatal("overwrote existing Claude configuration")
	}
}

func TestPublicInstall(t *testing.T) {
	// A remote agent can do this without a terminal or credentials. Inherited
	// environment variables must not change the selected account mode.
	t.Setenv("KALSHI_API_KEY_ID", "broken")
	t.Setenv("KALSHI_PRIVATE_KEY_PATH", "missing")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	target, account := filepath.Join(dir, "kalcp"), filepath.Join(dir, "account.json")
	candidate := filepath.Join(privateStage(t), "candidate")
	if err := os.WriteFile(candidate, []byte("executable"), 0700); err != nil {
		t.Fatal(err)
	}

	check := func(_ string, path string, public bool) error { return verify(exe, path, public) }
	if err := (installation{binary: candidate, target: target, account: account, profile: kalshi.Profile{Public: true}}).commit(check, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(account)
	if err != nil || string(data) != `{"public":true}` {
		t.Fatal("public profile contained credentials")
	}
	if err := verify(exe, account, false); err == nil {
		t.Fatal("public setup reported signed verification")
	}
	if err := (installation{binary: candidate, target: target, account: account}).commit(check, nil); err == nil {
		t.Fatal("profile replaced without explicit choice")
	}
	// A failed upgrade must leave the previously chosen mode in place.
	if err := os.WriteFile(candidate, []byte("upgrade"), 0700); err != nil {
		t.Fatal(err)
	}
	ref := kalshi.Profile{KeyID: "test-key", KeyPath: filepath.Join(dir, "not-a-key")}
	if err := os.WriteFile(ref.KeyPath, []byte("invalid fixture"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := (installation{binary: candidate, target: target, account: account, replace: true, profile: ref}).commit(check, nil); err == nil {
		t.Fatal("bad signed upgrade succeeded")
	}
	if err := verify(exe, account, true); err != nil {
		t.Fatal("failed upgrade broke public setup", err)
	}
}

// Used by the opt-in client integration tests.
func register(client, binary, profile string) error {
	apply, err := registration(runCLI, client, command{binary, []string{"--config", profile}})
	if err != nil || apply == nil {
		return err
	}
	return apply()
}

func privateStage(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := secureDirectory(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}
