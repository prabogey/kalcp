package mcpserver

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prabogey/kalcp/internal/sample"
	"github.com/prabogey/kalcp/internal/ticket"
)

func TestMCP(t *testing.T) {
	ctx := t.Context()
	st, ct := mcp.NewInMemoryTransports()
	d := ticket.New(sample.Source{})
	calls := 0
	srv := New(func(ctx context.Context, r ticket.Request) string {
		calls++
		return d.Draft(ctx, r)
	})
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	list, err := cs.ListTools(ctx, nil)
	if err != nil || len(list.Tools) != 1 || list.Tools[0].Name != "draft_buy_limit" || !list.Tools[0].Annotations.ReadOnlyHint {
		t.Fatal(list, err)
	}
	call := func(changes map[string]any) *mcp.CallToolResult {
		t.Helper()
		args := map[string]any{"tickers": []string{sample.Red}, "side": "yes", "limit": "0.16", "quantity": 12}
		for k, v := range changes {
			args[k] = v
		}
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "draft_buy_limit", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	for _, override := range []map[string]any{
		{"quantity": 1.5},
		{"all_in_cap": nil},
		{"status": "active"},
		{"side": "maybe"},
		{"url": "https://example.org"},
		{"private_key": "never accepted"},
	} {
		if !call(override).IsError {
			t.Fatalf("accepted %v", override)
		}
	}
	if calls != 0 {
		t.Fatal("schema errors reached the drafter")
	}
	for want, changes := range map[string]map[string]any{"READY": nil, "BLOCKED": {"all_in_cap": "1.92"}} {
		res := call(changes)
		if res.IsError || !strings.HasPrefix(res.Content[0].(*mcp.TextContent).Text, ticket.Notice+"\n"+want) {
			t.Fatal(res)
		}
	}
}
