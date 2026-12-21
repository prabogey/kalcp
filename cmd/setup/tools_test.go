package main

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestVerifyTools(t *testing.T) {
	tool := func(name string) *mcp.Tool {
		return &mcp.Tool{Name: name, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}
	}
	full := &mcp.ListToolsResult{Tools: []*mcp.Tool{
		tool("draft_buy_limit"), tool("search_markets"), tool("get_orderbook"), tool("get_market"), tool("get_quote"),
	}}
	if !verifyTools(full, "", currentTools) {
		t.Fatal("rejected a complete unordered list")
	}
	for name, edit := range map[string]func(*mcp.ListToolsResult){
		"missing":    func(l *mcp.ListToolsResult) { l.Tools = l.Tools[:4] },
		"duplicate":  func(l *mcp.ListToolsResult) { l.Tools[1] = l.Tools[0] },
		"unexpected": func(l *mcp.ListToolsResult) { l.Tools[1] = tool("unknown") },
		"write":      func(l *mcp.ListToolsResult) { l.Tools[1].Annotations.ReadOnlyHint = false },
		"unmarked":   func(l *mcp.ListToolsResult) { l.Tools[1].Annotations = nil },
		"nil":        func(l *mcp.ListToolsResult) { l.Tools[1] = nil },
		"more":       func(l *mcp.ListToolsResult) { l.NextCursor = "next" },
	} {
		list := &mcp.ListToolsResult{}
		for _, item := range full.Tools {
			list.Tools = append(list.Tools, tool(item.Name))
		}
		edit(list)
		if verifyTools(list, "", currentTools) || verifyTools(list, "0.2.0", allowLegacyTools) {
			t.Errorf("accepted invalid tools: %s", name)
		}
	}
}

func TestLegacyToolPolicy(t *testing.T) {
	tool := &mcp.Tool{Name: "draft_buy_limit", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}
	list := &mcp.ListToolsResult{Tools: []*mcp.Tool{tool}}
	hash := strings.Repeat("b", 40)
	for _, id := range []string{"0.2.0", "canary-" + hash, "v0.6+" + hash} {
		if verifyTools(list, id, currentTools) || !verifyTools(list, id, allowLegacyTools) {
			t.Fatalf("incorrect legacy policy for %q", id)
		}
	}
	if verifyTools(list, "v0.7+"+hash, allowLegacyTools) {
		t.Fatal("accepted incomplete tool set on a newer release")
	}
	tool.Annotations.ReadOnlyHint = false
	if verifyTools(list, "0.2.0", allowLegacyTools) {
		t.Fatal("accepted unsafe legacy draft")
	}
}
