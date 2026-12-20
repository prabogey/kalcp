package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

type command struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

var (
	errConflict = errors.New("I found a different or disabled Kalcp connection. I left it alone. Choose another client or review that connection first")
	errInspect  = errors.New("I couldn't confirm this client's Kalcp settings. Check that the client is available and retry")
	errProject  = errors.New("Codex may have a project Kalcp entry that its CLI cannot see. Retry from the trusted project with the same Codex settings")
	errRegister = errors.New("The client didn't confirm registration. Check client permissions and retry on the same host")
)

// Do not dump client configuration or diagnostics. They can contain secrets.
type clientCLI func(client string, args ...string) (stdout, stderr []byte, err error)

// Desktop sessions may not inherit the interactive shell PATH. Check
// known per-user locations, never search the checkout or scan the disk.
func findCLI(client string) (string, error) {
	if client != "codex" && client != "claude" {
		return "", exec.ErrNotFound
	}
	name := client
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if path, err := exec.LookPath(name); err == nil && filepath.IsAbs(path) {
		return path, nil
	}
	home, _ := os.UserHomeDir()
	candidates := []string{filepath.Join(home, ".local", "bin", name)}
	if client == "codex" {
		candidates = append(candidates, filepath.Join(home, ".codex", "bin", name))
		switch runtime.GOOS {
		case "darwin":
			candidates = append(candidates, "/Applications/Codex.app/Contents/Resources/codex")
		case "windows":
			candidates = append(candidates, filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "OpenAI", "Codex", "bin", name))
		}
	}
	for _, path := range candidates {
		if filepath.IsAbs(path) {
			if found, err := exec.LookPath(path); err == nil {
				return found, nil
			}
		}
	}
	return "", exec.ErrNotFound
}

func runCLI(client string, args ...string) ([]byte, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	path, err := findCLI(client)
	if err != nil {
		return nil, nil, err
	}
	cmd := exec.CommandContext(ctx, path, args...)
	data, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && ctx.Err() == nil {
		return data, exit.Stderr, err
	}
	return data, nil, err
}

func registered(cli clientCLI, client string, want command) (bool, error) {
	args := []string{"mcp", "get", "kalcp"}
	if client == "codex" {
		args = append(args, "--json")
	}
	data, diagnostic, err := cli(client, args...)
	if err != nil {
		// Only a definite negative can authorize add. Fail closed on
		// timeouts, malformed config and unrecognized CLI versions.
		missing := "No MCP server named 'kalcp' found"
		if client == "claude" {
			missing = "No MCP server found with name: kalcp"
		}
		for _, line := range strings.Split(string(diagnostic)+"\n"+string(data), "\n") {
			line = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(line), "Error: "), ".")
			if client == "codex" && line == missing {
				return false, checkCodexProject()
			}
			if client == "claude" && (line == missing || line == "No MCP server named \"kalcp\". Run `claude mcp add` to add one") {
				return false, nil
			}
		}
		return false, errInspect
	}
	if client == "codex" {
		var saved struct {
			Transport     command  `json:"transport"`
			Enabled       bool     `json:"enabled"`
			EnabledTools  []string `json:"enabled_tools"`
			DisabledTools []string `json:"disabled_tools"`
		}
		if json.Unmarshal(data, &saved) == nil && saved.Enabled &&
			(saved.EnabledTools == nil || slices.Contains(saved.EnabledTools, "draft_buy_limit")) &&
			!slices.Contains(saved.DisabledTools, "draft_buy_limit") &&
			saved.Transport.Command == want.Command && slices.Equal(saved.Transport.Args, want.Args) {
			return true, nil
		}
	} else {
		// Claude Code's get output is labeled text. Reject duplicates,
		// other scopes and unknown formats instead of guessing.
		fields := map[string]string{}
		for _, line := range strings.Split(string(data), "\n") {
			name, value, ok := strings.Cut(strings.TrimSpace(line), ":")
			if !ok {
				continue
			}
			if _, exists := fields[name]; exists {
				return false, errConflict
			}
			fields[name] = strings.TrimSpace(value)
		}
		if strings.HasPrefix(fields["Scope"], "User config") && fields["Type"] == "stdio" &&
			fields["Command"] == want.Command && fields["Args"] == strings.Join(want.Args, " ") &&
			!strings.Contains(strings.ToLower(fields["Status"]), "disabled") {
			return true, nil
		}
	}
	return false, errConflict
}

// Inspect before touching the installation. Recheck immediately before adding
// and read the entry back. An existing match needs no configuration writes.
func registration(cli clientCLI, client string, server command) (func() error, error) {
	if client == "json" {
		return nil, nil
	}
	if client != "codex" && client != "claude" {
		return nil, errInspect
	}
	wasRegistered, err := registered(cli, client, server)
	if err != nil {
		return nil, err
	}
	return func() error {
		exists, err := registered(cli, client, server)
		if err != nil || exists {
			return err
		}
		if wasRegistered {
			// A project entry can disappear between inspection and activation.
			// Never turn it into a new global registration.
			return errInspect
		}
		args := []string{"mcp", "add"}
		if client == "claude" {
			args = append(args, "--transport", "stdio", "--scope", "user")
		}
		args = append(args, "kalcp", "--", server.Command)
		args = append(args, server.Args...)
		if _, _, err := cli(client, args...); err != nil {
			return errRegister
		}
		if ok, err := registered(cli, client, server); err != nil || !ok {
			return errRegister
		}
		return nil
	}, nil
}

func selectClient(request string, lookup func(string) (string, error), env func(string) string) (string, error) {
	if request == "json" {
		return request, nil
	}
	if request != "auto" && request != "codex" && request != "claude" {
		return "", errOptions
	}
	codex := env("CODEX_THREAD_ID") != "" || env("CODEX_CI") == "1"
	claude := env("CLAUDECODE") == "1"
	if request == "auto" && codex != claude {
		if codex {
			request = "codex"
		} else {
			request = "claude"
		}
	}
	var found []string
	for _, name := range []string{"codex", "claude"} {
		if request != "auto" && request != name {
			continue
		}
		if _, err := lookup(name); err == nil {
			found = append(found, name)
		}
	}
	switch len(found) {
	case 0:
		return "", errors.New("I can't find the client's command on this host. Connect the computer running the client or choose a supported local connection")
	case 1:
		return found[0], nil
	default:
		return "", errors.New("I found both Codex and Claude Code. Which should I connect?")
	}
}
