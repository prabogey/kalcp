package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

type command struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

// Only paths enter the client configuration. Use the client's own user-scoped
// registration command. Never edit unrelated application settings.
func register(client, binary, profile string) error {
	server := command{Command: binary, Args: []string{"--config", profile}}
	if client == "json" {
		fmt.Fprintln(os.Stderr, "Merge this entry into your local MCP client and restart it.")
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]map[string]command{"mcpServers": {"kalcp": server}})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var args []string
	switch client {
	case "codex":
		data, err := exec.CommandContext(ctx, "codex", "mcp", "get", "kalcp", "--json").Output()
		if err == nil {
			var saved struct {
				Transport command `json:"transport"`
				Enabled   bool    `json:"enabled"`
			}
			if json.Unmarshal(data, &saved) != nil || !saved.Enabled || saved.Transport.Command != binary || !slices.Equal(saved.Transport.Args, server.Args) {
				return errors.New("Codex has a different or disabled kalcp entry. Review it before replacing it")
			}
			fmt.Fprintln(os.Stderr, "Kalcp is already registered. Restart Codex to reload it.")
			return nil
		}
		var exit *exec.ExitError
		if !errors.As(err, &exit) || !strings.Contains(string(exit.Stderr), "No MCP server named 'kalcp' found") {
			return errors.New("could not check the existing Codex entry. Use --reuse --client json for manual registration")
		}
		args = []string{"mcp", "add", "kalcp", "--"}
	case "claude":
		args = []string{"mcp", "add", "--transport", "stdio", "--scope", "user", "kalcp", "--"}
	default:
		return errors.New("unsupported client")
	}
	args = append(args, binary)
	args = append(args, server.Args...)
	if err := exec.CommandContext(ctx, client, args...).Run(); err != nil {
		return fmt.Errorf("%s registration failed. Check for an existing kalcp entry or use --reuse --client json", client)
	}
	fmt.Fprintf(os.Stderr, "Registered kalcp. Restart %s and confirm draft_buy_limit is available.\n", client)
	return nil
}
