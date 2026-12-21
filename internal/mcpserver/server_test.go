package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/prabogey/kalcp/internal/buildinfo"
	"github.com/prabogey/kalcp/internal/sample"
	"github.com/prabogey/kalcp/internal/ticket"
)

func connect(t *testing.T, srv *mcp.Server) *mcp.ClientSession {
	t.Helper()
	ctx := t.Context()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func TestReleaseIdentity(t *testing.T) {
	version, commit := buildinfo.Version, buildinfo.Commit
	defer func() { buildinfo.Version, buildinfo.Commit = version, commit }()
	buildinfo.Commit = strings.Repeat("a", 40)
	for tag, want := range map[string]string{
		"v1.0.0":                     "v1.0.0+" + buildinfo.Commit,
		"canary-" + buildinfo.Commit: "canary-" + buildinfo.Commit,
	} {
		buildinfo.Version = tag
		cs := connect(t, New(Public, ticket.New(sample.Source{}).Draft))
		init := cs.InitializeResult()
		if init.ServerInfo.Version != want || !strings.Contains(init.Instructions, want) {
			t.Fatal("missing release identity")
		}
	}
}

func TestSetupPrompt(t *testing.T) {
	// Setup must never look up credentials or echo supplied values.
	t.Setenv("KALSHI_API_KEY_ID", "test-id")
	t.Setenv("KALSHI_PRIVATE_KEY_PATH", "test-path")
	t.Setenv("KALSHI_PRIVATE_KEY_PEM", "test-secret")
	for mode, status := range map[Mode]string{Public: "Public mode", Signed: "Read-only production access verified"} {
		t.Run(status, func(t *testing.T) {
			ctx := t.Context()
			cs := connect(t, New(mode, ticket.New(sample.Source{}).Draft))
			instructions := cs.InitializeResult().Instructions
			list, err := cs.ListPrompts(ctx, nil)
			if err != nil || len(list.Prompts) != 1 || list.Prompts[0].Name != "setup" || len(list.Prompts[0].Arguments) != 0 {
				t.Fatal("expected one setup prompt without arguments", err)
			}
			prompt, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "setup"})
			if err != nil || len(prompt.Messages) != 1 || prompt.Messages[0].Role != "user" {
				t.Fatal("missing setup instructions", err)
			}
			guide := prompt.Messages[0].Content.(*mcp.TextContent).Text
			for _, want := range []string{status, "--bundle --connect", "public key", "local setup tab", "Never upload"} {
				if !strings.Contains(instructions, want) || !strings.Contains(guide, want) {
					t.Errorf("missing setup information: %s", want)
				}
			}
			for _, secret := range []string{"test-id", "test-path", "test-secret", "private terminal", "KALCP_SETUP_KEY_ID", "chmod", "KALSHI_PRIVATE_KEY_PATH"} {
				if strings.Contains(instructions+guide, secret) {
					t.Fatal("credential data in setup")
				}
			}
			_, err = cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "setup", Arguments: map[string]string{"key": "test-secret"}})
			if err == nil || strings.Contains(err.Error(), "test-secret") {
				t.Fatal("setup accepted or echoed input")
			}
		})
	}
}

func TestToolContract(t *testing.T) {
	data, err := os.ReadFile("testdata/draft_buy_limit.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	for name, mode := range map[string]Mode{"offline": Offline, "public": Public, "signed": Signed} {
		t.Run(name, func(t *testing.T) {
			cs := connect(t, New(mode, ticket.New(sample.Source{}).Draft))
			list, err := cs.ListTools(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(list.Tools) != 1 || list.NextCursor != "" {
				t.Fatal("expected exactly one tool")
			}
			tool := list.Tools[0]
			if tool.Name != "draft_buy_limit" || tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
				t.Fatalf("expected read-only draft_buy_limit, got %q with annotations %+v", tool.Name, tool.Annotations)
			}
			// Compare the schema seen by clients, allowing edits to the help text.
			got, ok := tool.InputSchema.(map[string]any)
			if !ok {
				t.Fatalf("unexpected input schema type %T", tool.InputSchema)
			}
			properties, _ := got["properties"].(map[string]any)
			for _, value := range properties {
				property, _ := value.(map[string]any)
				delete(property, "description")
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("draft_buy_limit input schema changed\ngot  %v\nwant %v", got, want)
			}
		})
	}
}

func TestMCP(t *testing.T) {
	ctx := t.Context()
	d := ticket.New(sample.Source{})
	calls := 0
	cs := connect(t, New(Offline, func(ctx context.Context, r ticket.Request) string {
		calls++
		return d.Draft(ctx, r)
	}))
	init := cs.InitializeResult()
	if init.Capabilities.Prompts != nil || !strings.Contains(init.Instructions, "Offline example") {
		t.Fatal("offline demo should not offer credential setup")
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
