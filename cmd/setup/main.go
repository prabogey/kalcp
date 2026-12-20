// Command setup installs a per-user Kalcp executable and verifies a local MCP
// session. It is separate from the server so stdio startup never prompts.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/mcpserver"
)

func main() {
	client := flag.String("client", "json", "registration target: codex, claude or json")
	public := flag.Bool("public", false, "install unsigned market reads without credentials or a terminal")
	reuse := flag.Bool("reuse", false, "recheck the saved profile without prompting")
	replace := flag.Bool("replace", false, "prompt for a replacement key and verify it before saving")
	flag.Parse()
	if flag.NArg() != 0 || (*reuse && *replace) || (*public && (*reuse || *replace)) {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*client, *public, *reuse, *replace); err != nil {
		fmt.Fprintln(os.Stderr, "Setup stopped.", err)
		os.Exit(1)
	}
}

func run(client string, public, reuse, replace bool) error {
	if client != "json" && client != "codex" && client != "claude" {
		return errors.New("choose --client codex, claude or json")
	}
	if client != "json" {
		if _, err := exec.LookPath(client); err != nil {
			return fmt.Errorf("%s CLI unavailable. Use --client json for manual registration", client)
		}
	}
	base, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(base) {
		return errors.New("cannot find the current user's configuration directory")
	}
	dir := filepath.Join(base, "kalcp")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() ||
		(runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return fmt.Errorf("use a private directory for %s (owner access only)", dir)
	}
	name := "kalcp"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	target := filepath.Join(dir, name)
	account := filepath.Join(dir, "account.json")
	stage, err := os.MkdirTemp(dir, ".setup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	binary := filepath.Join(stage, name)
	if err := build(binary); err != nil {
		return err
	}
	ask := prompt
	if public {
		ask = func() (kalshi.Profile, error) { return kalshi.Profile{Public: true}, nil }
	}
	if err := install(binary, target, account, reuse, replace, ask, verify); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Verified draft_buy_limit. Installed", target)
	return register(client, target, account)
}

func build(binary string) error {
	module, err := os.ReadFile("go.mod")
	if err != nil || strings.TrimSpace(strings.SplitN(string(module), "\n", 2)[0]) != "module github.com/prabogey/kalcp" {
		return errors.New("run setup from the Kalcp repository root")
	}
	fmt.Fprintln(os.Stderr, "Building Kalcp for this computer…")
	cmd := exec.Command("go", "build", "-trimpath", "-o", binary, ".")
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// The candidate server must confirm the requested mode and real MCP discovery.
// No market lookup or order is needed to test the connection.
func verify(binary, profile string, public bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "--config", profile)
	cmd.Stderr = os.Stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "kalcp-setup", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		return errors.New("server startup failed. Check the profile and any signed connection settings")
	}
	defer session.Close()
	expected := mcpserver.SignedStatus
	if public {
		expected = mcpserver.PublicStatus
	}
	if !strings.HasPrefix(session.InitializeResult().Instructions, expected) {
		return errors.New("server did not confirm the requested access mode")
	}
	list, err := session.ListTools(ctx, nil)
	if err != nil || len(list.Tools) != 1 || list.Tools[0].Name != "draft_buy_limit" ||
		list.Tools[0].Annotations == nil || !list.Tools[0].Annotations.ReadOnlyHint {
		return errors.New("MCP verification failed. Expected only the read-only draft_buy_limit tool")
	}
	fmt.Fprintln(os.Stderr, expected)
	return nil
}
