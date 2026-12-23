package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/prabogey/kalcp/internal/buildinfo"
	"github.com/prabogey/kalcp/internal/kalshi"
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
		cs := connect(t, New(Public, sample.Source{}))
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
			cs := connect(t, New(mode, sample.Source{}))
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
	for name, mode := range map[string]Mode{"offline": Offline, "public": Public, "signed": Signed} {
		t.Run(name, func(t *testing.T) {
			cs := connect(t, New(mode, sample.Source{}))
			list, err := cs.ListTools(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			expected := map[string]bool{
				"search_markets": true, "get_market": true, "get_quote": true,
				"get_orderbook": true, "draft_buy_limit": true,
			}
			if len(list.Tools) != len(expected) || list.NextCursor != "" {
				t.Fatal("expected exactly five tools")
			}
			for _, tool := range list.Tools {
				if !expected[tool.Name] || tool.Annotations == nil || !tool.Annotations.ReadOnlyHint || tool.OutputSchema == nil {
					t.Fatalf("unexpected or incomplete tool %q", tool.Name)
				}
				delete(expected, tool.Name)
				if !strings.Contains(cs.InitializeResult().Instructions, tool.Name) {
					t.Errorf("missing guidance for %q", tool.Name)
				}
				if tool.Name == "draft_buy_limit" {
					checkBudgetGuidance(t, cs.InitializeResult().Instructions, tool.Description)
				}
				checkSchema(t, tool)
			}
		})
	}
}

func checkSchema(t *testing.T, tool *mcp.Tool) {
	t.Helper()
	data, err := os.ReadFile("testdata/" + tool.Name + ".schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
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
		t.Errorf("%s input schema changed\ngot %v\nwant %v", tool.Name, got, want)
	}
}

type countingSource struct {
	sample.Source
	markets, fees atomic.Int32
}

func (s *countingSource) Market(ctx context.Context, id string) (kalshi.Market, error) {
	s.markets.Add(1)
	return s.Source.Market(ctx, id)
}

func (s *countingSource) Fees(ctx context.Context, id string) (kalshi.FeeSchedule, error) {
	s.fees.Add(1)
	return s.Source.Fees(ctx, id)
}

func callTool(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Content) != 1 {
		t.Fatalf("%s returned %d text blocks", name, len(res.Content))
	}
	return res
}

func TestToolResults(t *testing.T) {
	for name, mode := range map[string]Mode{"offline": Offline, "public": Public, "signed": Signed} {
		t.Run(name, func(t *testing.T) {
			src := &countingSource{}
			cs := connect(t, New(mode, src))
			init := cs.InitializeResult()
			if mode == Offline && (init.Capabilities.Prompts != nil || !strings.Contains(init.Instructions, "Offline example")) {
				t.Fatal("offline demo should not offer credential setup")
			}
			exact := map[string]any{"ticker": sample.Red}
			order := map[string]any{"tickers": []string{sample.Red}, "side": "yes", "limit": "0.16", "quantity": 12}
			check := func(tool string, args map[string]any, heading, field string) map[string]any {
				t.Helper()
				res := callTool(t, cs, tool, args)
				text := res.Content[0].(*mcp.TextContent).Text
				data, ok := res.StructuredContent.(map[string]any)
				if res.IsError || !ok || data[field] == nil || !strings.Contains(text, heading) {
					t.Fatalf("%s missing %q or %q in %v", tool, heading, field, text)
				}
				if (data["offline"] == true) != (mode == Offline) || strings.HasPrefix(text, "OFFLINE EXAMPLE") != (mode == Offline) {
					t.Fatalf("incorrect offline designation on %q", tool)
				}
				raw, err := json.Marshal(res)
				if err != nil || (mode == Offline && strings.Contains(string(raw), "kalshi.com/events")) {
					t.Fatalf("unexpected offline link or serialization error for %q", tool)
				}
				if tool != "draft_buy_limit" && (strings.Contains(text, "BLOCKED") || strings.Contains(text, ticket.Notice)) {
					t.Fatal("lookup returned draft messaging")
				}
				return data
			}
			check("search_markets", map[string]any{"query": "Who wins the Red vs Blue relay?"}, sample.Red, "candidates")
			check("get_market", exact, "Settlement rules", "market")
			if check("get_quote", exact, "17¢", "prices")["yes_ask_american_odds_before_fees"] != "+488" {
				t.Fatal("unexpected odds")
			}
			check("get_orderbook", exact, "Spread", "yes_asks")
			if src.fees.Load() != 0 {
				t.Fatal("lookup checked draft fees")
			}
			if check("draft_buy_limit", order, ticket.Notice+"\nREADY", "fee")["maximum_premium"] != "1.92" {
				t.Fatal("incorrect manual premium")
			}
			order["all_in_cap"] = "1.92"
			if check("draft_buy_limit", order, ticket.Notice+"\nBLOCKED", "reason")["all_in_cap"] != "1.92" {
				t.Fatal("lost hard cap")
			}
		})
	}
}

func TestToolErrors(t *testing.T) {
	src := &countingSource{}
	cs := connect(t, New(Public, src))
	for _, test := range []struct {
		name string
		args map[string]any
	}{
		{"search_markets", map[string]any{"query": "red", "limit": 0}},
		{"search_markets", map[string]any{"query": "red", "purpose": "secret"}},
		{"search_markets", map[string]any{"query": "red", "series_ticker": "../secret"}},
		{"get_market", map[string]any{"ticker": sample.Red, "secret": "value"}},
		{"get_quote", map[string]any{"ticker": sample.Red, "live": "secret"}},
		{"get_orderbook", map[string]any{"ticker": sample.Red, "depth": 0}},
		{"get_orderbook", map[string]any{"ticker": sample.Red, "depth": 21}},
		{"draft_buy_limit", map[string]any{"tickers": []string{sample.Red}, "quantity": 1.5}},
		{"draft_buy_limit", map[string]any{"tickers": []string{sample.Red}, "quantity": 0, "premium_budget": "20"}},
		{"draft_buy_limit", map[string]any{"tickers": []string{sample.Red}, "limit": ""}},
		{"draft_buy_limit", map[string]any{"tickers": []string{sample.Red}, "limit": nil}},
		{"draft_buy_limit", map[string]any{"tickers": []string{sample.Red}, "premium_budget": nil}},
		{"draft_buy_limit", map[string]any{"tickers": []string{sample.Red}, "premium_budget": 20}},
		{"draft_buy_limit", map[string]any{"tickers": []string{sample.Red}, "all_in_cap": nil}},
		{"draft_buy_limit", map[string]any{"tickers": []string{sample.Red}, "status": "active"}},
		{"draft_buy_limit", map[string]any{"tickers": []string{sample.Red}, "side": "secret"}},
		{"draft_buy_limit", map[string]any{"tickers": []string{sample.Red}, "url": "https://example.org"}},
		{"draft_buy_limit", map[string]any{"tickers": []string{sample.Red}, "private_key": "secret"}},
	} {
		res := callTool(t, cs, test.name, test.args)
		if !res.IsError || res.StructuredContent != nil || res.Content[0].(*mcp.TextContent).Text != "Invalid arguments. Check the tool schema." {
			t.Fatalf("invalid input accepted or echoed by %q", test.name)
		}
	}
	res := callTool(t, cs, "get_quote", map[string]any{"ticker": sample.Red, "live": true})
	if !res.IsError || res.StructuredContent != nil || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "live") {
		t.Fatal("public live request must return guidance without a quote")
	}
	if src.markets.Load() != 0 || src.fees.Load() != 0 {
		t.Fatal("schema errors or live request reached the public market adapter")
	}
}

type signedFeed struct{ sample.Source }

func (signedFeed) Signed() bool { return true }

func (signedFeed) Ticker(_ context.Context, ticker string) (kalshi.TickerUpdate, error) {
	now := time.Now().UTC()
	return kalshi.TickerUpdate{
		Ticker: ticker, UpdatedAt: now.Add(-time.Second), ReceivedAt: now,
		Prices: kalshi.Prices{YesBid: "0.4100", YesAsk: "0.4200", YesBidSize: "8.00", YesAskSize: "9.25", Last: "0.4000"},
	}, nil
}

func TestSignedTicker(t *testing.T) {
	cs := connect(t, New(Signed, signedFeed{}))
	res := callTool(t, cs, "get_quote", map[string]any{"ticker": sample.Red, "live": true})
	data, ok := res.StructuredContent.(map[string]any)
	if res.IsError || !ok || data["source"] != "ticker" || data["exchange_updated_at"] == nil ||
		!strings.Contains(res.Content[0].(*mcp.TextContent).Text, "YES ask 42¢") {
		t.Fatal("missing timestamped update")
	}
}
