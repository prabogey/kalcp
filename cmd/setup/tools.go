package main

import (
	"regexp"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var requiredTools = []string{"search_markets", "get_market", "get_quote", "get_orderbook", "draft_buy_limit"}

// Legacy probes are limited to migration of an installed executable, cached
// rollback, and explicitly pinned early canaries. Never use this exception to
// verify a fresh installation, even when packaging a build with a test version.
type toolPolicy int

const (
	currentTools toolPolicy = iota
	allowLegacyTools
)

var legacyVersion = regexp.MustCompile(`^(0\.2\.0|canary-[0-9a-f]{40}|v0\.[1-6]\+[0-9a-f]{40})$`)

func verifyTools(list *mcp.ListToolsResult, version string, policy toolPolicy) bool {
	if list == nil || list.NextCursor != "" {
		return false
	}
	want := requiredTools
	if policy == allowLegacyTools && len(list.Tools) == 1 && legacyVersion.MatchString(version) {
		want = []string{"draft_buy_limit"}
	}
	if len(list.Tools) != len(want) {
		return false
	}
	seen := make(map[string]bool)
	for _, tool := range list.Tools {
		if tool == nil || seen[tool.Name] || !slices.Contains(want, tool.Name) ||
			tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			return false
		}
		seen[tool.Name] = true
	}
	return true
}

func toolsVisible(enabled, disabled []string) bool {
	for _, name := range requiredTools {
		if (enabled != nil && !slices.Contains(enabled, name)) || slices.Contains(disabled, name) {
			return false
		}
	}
	return true
}
