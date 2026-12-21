package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/prabogey/kalcp/internal/mcpserver"
)

func noLeaks(t *testing.T, data string) {
	t.Helper()
	for _, marker := range []string{"fixture-", "PRIVATE KEY", "synthetic-secret", "test-key"} {
		if strings.Contains(data, marker) {
			t.Fatal("synthetic credential escaped")
		}
	}
}

// Copy the fixture MCP executable instead of the production binary. Even
// signed restarts from the installed path can only use the fixture transport.
func fixtureBuild(path string, _ bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0700)
}

func registerFixture(t *testing.T, public string) {
	t.Helper()
	block, _ := pem.Decode([]byte(public))
	if block == nil {
		t.Fatal("missing PEM")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("KALCP_TEST_PUBLIC", base64.StdEncoding.EncodeToString(key.(ed25519.PublicKey)))
}

// The original chat flow stopped here on hosts without a secret control.
func TestConnectWithoutHostInput(t *testing.T) {
	dir := t.TempDir()
	f := &fakeClient{t: t}
	r, err := fixtureRun(t, dir, "codex", "install", "", false, f)
	if err != nil || r.Mode != "public" || r.Verified != "draft_buy_limit" {
		t.Fatal("public install failed")
	}
	prepared, err := fixtureRun(t, dir, "codex", "prepare-key", "", false, f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixtureRun(t, dir, "codex", "finish", "", false, f); !errors.Is(err, errSecret) {
		t.Fatal("legacy finish needs protected input")
	}
	o, err := parse([]string{"--bundle", "--connect"})
	if err != nil {
		t.Fatal("no desktop route without host secret support")
	}
	cli := func(client string, args ...string) ([]byte, []byte, error) {
		noLeaks(t, strings.Join(args, " "))
		return f.invoke(client, args...)
	}
	start := func(show func(connection) error) (result, error) {
		out := result{Client: "codex"}
		err := run(o, &out, setupPaths{dir, dir}, "", fixtureBuild, verify, cli, show)
		data, _ := json.Marshal(out)
		noLeaks(t, string(data)+fmt.Sprint(err))
		if out.PublicKey != "" || out.Secret != nil || out.Servers != nil {
			t.Fatal("desktop metadata escaped")
		}
		return out, err
	}
	status := func() result {
		s, err := fixtureRun(t, dir, "codex", "status", "", false, f)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if _, err := start(func(c connection) error {
		if c.public != prepared.PublicKey || !status().Busy {
			t.Fatal("lost pending key or lock")
		}
		if _, err := fixtureRun(t, dir, "codex", "cancel", "", false, f); err == nil {
			t.Fatal("concurrent cancel succeeded")
		}
		return errClosed
	}); err != errClosed || !status().Pending {
		t.Fatal("close did not preserve registration")
	}
	out, err := start(func(c connection) error {
		if c.public != prepared.PublicKey {
			t.Fatal("retry rotated key")
		}
		t.Setenv("KALCP_TEST_PUBLIC", base64.StdEncoding.EncodeToString(make([]byte, 32)))
		if c.verify("fixture-PRIVATE-marker") != errRejected {
			t.Fatal("mismatched key accepted")
		}
		registerFixture(t, c.public)
		for id, want := range map[string]error{
			"fixture-BAD marker": errSecret, "fixture-UNKNOWN-marker": errRejected,
			"fixture-EXCESS-marker": errScope, "fixture-OFFLINE-marker": errOffline, "fixture-BUDGET-marker": errBudget,
		} {
			got := c.verify(id)
			if got != want {
				t.Fatalf("wrong feedback, got %v, want %v", got, want)
			}
			noLeaks(t, feedback(got))
			if data, _ := os.ReadFile(f.entry.Args[1]); string(data) != `{"public":true}` {
				t.Fatal("lost public profile")
			}
		}
		return c.verify("fixture-PRIVATE-marker")
	})
	if err != nil || out.Mode != "signed" || out.Registration != "confirmed" || out.Verified != "draft_buy_limit" {
		t.Fatal("connect failed", err)
	}
	if s := status(); s.Mode != "signed" || s.Pending || s.Busy {
		t.Fatal("lost completion")
	}
	if _, err := start(func(connection) error { t.Fatal("existing key prompted"); return nil }); err != nil || f.adds != 1 {
		t.Fatal("reuse failed")
	}
	entry, _ := json.Marshal(f.entry)
	noLeaks(t, string(entry))
	checkTraffic(t, f.entry)
	o.replace = true
	out, err = start(func(c connection) error { return c.cancel() })
	if err != nil || !out.Cancelled || status().Pending || status().Mode != "signed" {
		t.Fatal("cancel changed active access")
	}
	if _, err := fixtureRun(t, dir, "codex", "finish", "test-key", true, f); err != errPending {
		t.Fatal("stale finish accepted")
	}
}

func checkTraffic(t *testing.T, server command) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), server.Command, server.Args...)
	var diagnostic, traffic bytes.Buffer
	cmd.Stderr = &diagnostic
	client := mcp.NewClient(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.LoggingTransport{Transport: &mcp.CommandTransport{Command: cmd}, Writer: &traffic}, nil)
	if err != nil {
		t.Fatal("fixture restart failed")
	}
	list, err := session.ListTools(t.Context(), nil)
	if err := session.Close(); err != nil {
		t.Fatal("fixture shutdown failed")
	}
	if err != nil || len(list.Tools) != 1 || list.Tools[0].Name != "draft_buy_limit" || !strings.Contains(traffic.String(), mcpserver.SignedStatus) {
		t.Fatal("missing signed handshake")
	}
	noLeaks(t, traffic.String()+diagnostic.String()+strings.Join(cmd.Args, " "))
}

func testWindow(t *testing.T, c connection, lifetime time.Duration) (string, <-chan error) {
	t.Helper()
	addresses := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- window(c, func(_ context.Context, url string) error { addresses <- url; return nil }, 5*time.Second, lifetime)
	}()
	select {
	case url := <-addresses:
		if !strings.HasPrefix(url, "http://127.0.0.1:") || strings.ContainsAny(url, "?#") {
			t.Fatal("unsafe launch URL")
		}
		return strings.TrimPrefix(strings.TrimSuffix(url, "/"), "http://"), done
	case err := <-done:
		t.Fatal(err)
	}
	return "", nil
}

func visit(t *testing.T, host string, change func(*http.Request), want int) string {
	t.Helper()
	req, _ := http.NewRequest("GET", "http://"+host+"/", nil)
	req.Header.Set("Sec-Fetch-Site", "none")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	req.Header.Set("Sec-Fetch-Dest", "document")
	if change != nil {
		change(req)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	noLeaks(t, string(body))
	h := res.Header
	if res.StatusCode != want || h.Get("Cache-Control") != "no-store" || h.Get("Access-Control-Allow-Origin") != "" ||
		!strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'none'") || h.Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("unsafe navigation", res.Status)
	}
	if want != 200 {
		return ""
	}
	token := regexp.MustCompile(`data-session="([A-Z2-7]+)"`).FindSubmatch(body)
	if len(token) != 2 || !bytes.Contains(body, []byte(`type="password"`)) {
		t.Fatal("missing session or mask")
	}
	return string(token[1])
}

func dial(t *testing.T, host, origin, token string, want bool) *websocket.Conn {
	t.Helper()
	d := websocket.Dialer{Subprotocols: []string{token}, HandshakeTimeout: 2 * time.Second}
	ws, res, err := d.Dial("ws://"+host+"/connect", http.Header{"Origin": {origin}})
	if (err == nil) != want {
		t.Fatal("unexpected socket access", err)
	}
	if res != nil {
		_ = res.Body.Close()
	}
	if ws != nil {
		t.Cleanup(func() { _ = ws.Close() })
		if err := ws.SetReadDeadline(time.Now().Add(4 * time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	return ws
}

func receive(t *testing.T, ws *websocket.Conn) view {
	t.Helper()
	var v view
	if err := ws.ReadJSON(&v); err != nil {
		t.Fatal(err)
	}
	noLeaks(t, v.Error)
	return v
}

func closed(t *testing.T, host string) {
	t.Helper()
	if conn, err := net.DialTimeout("tcp", host, time.Second); err == nil {
		_ = conn.Close()
		t.Fatal("listener left behind")
	}
}

func TestSingleBrowserSession(t *testing.T) {
	for _, action := range []string{"verify", "cancel", "replay", "close", "timeout", "duplicate", "bad token"} {
		t.Run(action, func(t *testing.T) {
			calls := 0
			c := connection{public: "synthetic public", verify: func(id string) error {
				calls++
				if id == "fixture-bad" {
					return errors.New("fixture-PRIVATE-marker")
				}
				return nil
			}, cancel: func() error { calls++; return nil }}
			lifetime := time.Minute
			if action == "timeout" {
				lifetime = 150 * time.Millisecond
			}
			host, done := testWindow(t, c, lifetime)
			for _, change := range []func(*http.Request){
				func(r *http.Request) { r.Host = "example.org" },
				func(r *http.Request) { r.Header.Set("Origin", "https://example.org") },
				func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
				func(r *http.Request) { r.Header.Set("Sec-Fetch-Dest", "iframe") },
				func(r *http.Request) { r.Method = "POST" },
			} {
				visit(t, host, change, 403)
			}
			visit(t, host, func(r *http.Request) { r.URL.RawQuery = "anything" }, 404)
			token := visit(t, host, nil, 200)
			visit(t, host, nil, 403)
			origin := "http://" + host
			dial(t, host, "https://example.org", token, false)
			dial(t, host, "null", token, false)
			dial(t, host, origin, "wrong", false)
			ws := dial(t, host, origin, token, true)
			first := receive(t, ws)
			if first.Token == "" || first.Public != c.public {
				t.Fatal("missing setup state")
			}
			closed(t, host)
			send := func(action, id string) { _ = ws.WriteJSON(submission{Token: first.Token, Action: action, ID: id}) }
			wantErr, wantCalls := errClosed, 0
			switch action {
			case "close":
				if err := ws.Close(); err != nil {
					t.Fatal(err)
				}
			case "timeout":
			case "bad token":
				first.Token = "bad"
				send("cancel", "")
			case "cancel":
				send("cancel", "")
				if receive(t, ws).State != "cancelled" {
					t.Fatal("cancel failed")
				}
				wantErr, wantCalls = nil, 1
			case "duplicate":
				send("verify", "fixture-good")
				send("verify", "fixture-good")
				if receive(t, ws).State != "connected" {
					t.Fatal("duplicate handling failed")
				}
				wantErr, wantCalls = nil, 1
			default:
				send("verify", "fixture-bad")
				reply := receive(t, ws)
				if reply.Error == "" || reply.Token == first.Token {
					t.Fatal("missing error or nonce reuse")
				}
				wantCalls = 1
				if action == "verify" {
					first = reply
				}
				send("verify", "fixture-good")
				if action == "verify" {
					if receive(t, ws).State != "connected" {
						t.Fatal("retry failed")
					}
					wantErr, wantCalls = nil, 2
				}
			}
			select {
			case err := <-done:
				if err != wantErr || calls != wantCalls {
					t.Fatal("unexpected outcome", err, calls)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("setup did not exit")
			}
			if _, _, err := ws.ReadMessage(); err == nil {
				t.Fatal("socket still open")
			}
		})
	}
}

func TestNoDesktop(t *testing.T) {
	for _, launchErr := range []error{nil, errors.New("fixture-PRIVATE-marker")} {
		address := make(chan string, 1)
		err := window(connection{}, func(ctx context.Context, url string) error {
			address <- strings.TrimSuffix(strings.TrimPrefix(url, "http://"), "/")
			return launchErr
		}, 100*time.Millisecond, time.Minute)
		if err != errDesktop {
			t.Fatal("expected safe desktop failure")
		}
		select {
		case host := <-address:
			closed(t, host)
		case <-time.After(time.Second):
			t.Fatal("loopback unavailable")
		}
	}
}

// Optional browser trial. Only the browser driver replaces the OS opener.
// Both the real CLI and the installed fixture subprocess use temporary paths.
func TestDesktopBrowser(t *testing.T) {
	if os.Getenv("KALCP_TEST_BROWSER") != "1" || os.Getenv("KALCP_TEST_CODEX") != "1" {
		t.Skip("opt in with a local Chrome, playwright-core and Codex CLI")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", home)
	dir := filepath.Join(home, "temporary install")
	paths := setupPaths{dir, dir}
	cli := func(client string, args ...string) ([]byte, []byte, error) {
		out, diagnostic, err := runCLI(client, args...)
		noLeaks(t, strings.Join(args, " ")+string(out)+string(diagnostic))
		return out, diagnostic, err
	}
	for _, action := range []string{"install", "install", "connect", "reuse"} {
		r := result{Client: "codex"}
		o, err := parse([]string{"--bundle", "--client", "codex", "--" + action})
		if err != nil {
			t.Fatal(err)
		}
		show := func(c connection) error {
			registerFixture(t, c.public)
			ctx, stop := context.WithTimeout(t.Context(), 60*time.Second)
			defer stop()
			type runResult struct {
				output []byte
				err    error
			}
			done := make(chan runResult, 1)
			err := window(c, func(_ context.Context, url string) error {
				cmd := exec.CommandContext(ctx, "node", "testdata/browser.cjs", url)
				out, err := cmd.CombinedOutput()
				done <- runResult{out, err}
				return err
			}, 30*time.Second, 45*time.Second)
			select {
			case result := <-done:
				noLeaks(t, string(result.output))
				if result.err != nil {
					t.Fatalf("browser trial: %s", result.output)
				}
			case <-ctx.Done():
				t.Fatal("browser did not finish")
			}
			return err
		}
		if err := run(o, &r, paths, "", fixtureBuild, verify, cli, show); err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(r)
		noLeaks(t, string(data))
		want := "signed"
		if action == "install" {
			want = "public"
		}
		if r.Mode != want || r.Registration != "confirmed" || r.Verified != "draft_buy_limit" {
			t.Fatal("incomplete setup")
		}
	}
	data, err := os.ReadFile(filepath.Join(home, "config.toml"))
	if err != nil || bytes.Count(data, []byte("[mcp_servers.kalcp]")) != 1 {
		t.Fatal("unexpected Codex entry")
	}
	noLeaks(t, string(data))
}

func TestInstalledRestartFailureRollsBack(t *testing.T) {
	dir := t.TempDir()
	f := &fakeClient{t: t}
	if _, err := fixtureRun(t, dir, "codex", "install", "", false, f); err != nil {
		t.Fatal(err)
	}
	candidate := func(path string, _ bool) error { return os.WriteFile(path, []byte("replacement"), 0700) }
	checks := 0
	check := func(binary, profile string, public bool) error {
		checks++
		if public {
			t.Fatal("downgraded")
		}
		if binary == f.entry.Command && profile == f.entry.Args[1] {
			return errOffline
		}
		return nil
	}
	r := result{Client: "codex"}
	err := run(options{action: "connect"}, &r, setupPaths{dir, dir}, "", candidate, check, f.invoke, func(c connection) error {
		return c.verify("fixture-PRIVATE-marker")
	})
	if err != errOffline || checks != 2 || !r.Pending || r.Mode != "public" {
		t.Fatal("missing failed restart")
	}
	for path, want := range map[string]string{f.entry.Command: "candidate-install", f.entry.Args[1]: `{"public":true}`} {
		if data, _ := os.ReadFile(path); string(data) != want {
			t.Fatal("rollback failed")
		}
	}
	if stages, _ := filepath.Glob(filepath.Join(dir, ".setup-*")); len(stages) != 0 {
		t.Fatal("staging data retained")
	}
}

func TestSignedOnlyJSONAndRecovery(t *testing.T) {
	dir := t.TempDir()
	paths := setupPaths{dir, dir}
	start := func(show func(connection) error) {
		r := result{Client: "json"}
		err := run(options{action: "connect"}, &r, paths, "", fixtureBuild, verify, nil, show)
		if err != nil || r.Mode != "signed" || r.Registration != "pending" || r.Servers != nil || r.Secret != nil {
			t.Fatal("incorrect manual registration result", err)
		}
	}
	start(func(c connection) error {
		if !c.manual {
			t.Fatal("manual adapter reported confirmed")
		}
		registerFixture(t, c.public)
		return c.verify("fixture-PRIVATE-marker")
	})
	// Model a first install interrupted between the profile and binary renames.
	if err := os.Remove(filepath.Join(dir, executable())); err != nil {
		t.Fatal(err)
	}
	start(func(connection) error { t.Fatal("recovery rotated key"); return nil })
}

func TestLostRotationResult(t *testing.T) {
	dir := t.TempDir()
	f := &fakeClient{t: t}
	start := func(replace bool, show func(connection) error) error {
		// Discard the helper's original result, as if the chat had ended.
		return run(options{action: "connect", replace: replace}, &result{Client: "codex"}, setupPaths{dir, dir}, "", fixtureBuild, verify, f.invoke, show)
	}
	confirm := func(c connection) error {
		registerFixture(t, c.public)
		return c.verify("fixture-PRIVATE-marker")
	}
	check := func(want string) {
		t.Helper()
		r, err := fixtureRun(t, dir, "codex", "status", "", false, f)
		if err != nil || r.Mode != "signed" || r.DesktopKey != want || r.Pending != (want == "pending") {
			t.Fatal("lost rotation state", want, r.DesktopKey)
		}
		data, _ := os.ReadFile(filepath.Join(dir, "last-desktop"))
		noLeaks(t, string(data))
		out, _ := json.Marshal(r)
		if strings.Contains(string(out), strings.TrimPrefix(string(data), desktopPrefix)) || strings.Contains(string(out), dir) {
			t.Fatal("leaked attempt metadata")
		}
	}
	if err := start(false, confirm); err != nil {
		t.Fatal(err)
	}
	check("active")
	if err := start(true, func(connection) error { return errClosed }); err != errClosed {
		t.Fatal("expected interruption")
	}
	check("pending")
	if err := start(true, func(c connection) error { return c.cancel() }); err != nil {
		t.Fatal(err)
	}
	check("inactive")
	if err := start(true, confirm); err != nil {
		t.Fatal(err)
	}
	check("active")
	if _, err := fixtureRun(t, dir, "codex", "public", "", true, f); err != nil {
		t.Fatal(err)
	}
	if s, err := fixtureRun(t, dir, "codex", "status", "", false, f); err != nil || s.DesktopKey != "inactive" {
		t.Fatal("stale rotation reported success")
	}
}

func TestDesktopRecordWriteErrorIsPrivate(t *testing.T) {
	if err := rememberDesktopKey(filepath.Join(t.TempDir(), "missing"), "synthetic"); err != errPrivate {
		t.Fatal("desktop status write returned an unsafe diagnostic")
	}
}

func TestProtectUnrecognizedDesktopRecord(t *testing.T) {
	dir := privateStage(t)
	name := filepath.Join(dir, "last-desktop")
	if err := os.WriteFile(name, []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := rememberDesktopKey(dir, "fixture"); err == nil {
		t.Fatal("unrecognized record overwritten")
	}
	if data, _ := os.ReadFile(name); string(data) != "unrelated" {
		t.Fatal("lost unrelated file")
	}
}
