package mcpserver

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/prabogey/kalcp/internal/sample"
)

// Exercise resource discovery and reads over the same protocol as the tools.
func readCards(t *testing.T, cs *mcp.ClientSession) map[string]string {
	t.Helper()
	ctx := t.Context()
	list, err := cs.ListResources(ctx, nil)
	if err != nil || len(list.Resources) != 5 || list.NextCursor != "" {
		t.Fatalf("expected five card resources: %v", err)
	}
	available := map[string]bool{}
	for _, res := range list.Resources {
		if res.MIMEType != "text/html;profile=mcp-app" {
			t.Errorf("wrong MIME type on %s", res.URI)
		}
		available[res.URI] = true
	}
	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	pages := map[string]string{}
	for _, tool := range tools.Tools {
		uri := "ui://kalcp/v2/" + tool.Name + ".html"
		ui, ok := tool.Meta["ui"].(map[string]any)
		if !ok || !available[uri] || !reflect.DeepEqual(ui["visibility"], []any{"model"}) {
			t.Fatalf("incorrect descriptor for %s", tool.Name)
		}
		if tool.Name == "search_markets" {
			if ui["resourceUri"] != nil || tool.Meta["ui/resourceUri"] != nil || tool.Meta["openai/outputTemplate"] != nil {
				t.Fatal("search can open a card at invocation")
			}
		} else if ui["resourceUri"] != uri {
			t.Fatalf("missing resource URI for %s", tool.Name)
		}
		read, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
		if err != nil || len(read.Contents) != 1 {
			t.Fatalf("reading %s: %v", uri, err)
		}
		item := read.Contents[0]
		summary, _ := item.Meta["openai/widgetDescription"].(string)
		if !strings.Contains(summary, tool.Name) || !strings.Contains(summary, "No recap") {
			t.Errorf("missing call-specific card summary for %s", tool.Name)
		}
		if item.URI != uri || item.MIMEType != cardMIME || item.Meta["ui"] == nil ||
			!strings.Contains(item.Text, `data-tool="`+tool.Name+`"`) || strings.Contains(item.Text, "{{") ||
			!strings.Contains(item.Text, "ui/notifications/tool-result") || strings.Contains(item.Text, sample.Red) {
			t.Errorf("invalid static card for %s", tool.Name)
		}
		pages[tool.Name] = item.Text
	}
	return pages
}

func TestCards(t *testing.T) {
	var baseline map[string]string
	for _, mode := range []Mode{Offline, Public, Signed} {
		src := &countingSource{}
		cs := connect(t, New(mode, src))
		pages := readCards(t, cs)
		if baseline != nil && !reflect.DeepEqual(pages, baseline) {
			t.Fatal("static resource varied by server mode")
		}
		baseline = pages
		if src.markets.Load() != 0 || src.fees.Load() != 0 {
			t.Fatal("card discovery fetched market data")
		}
		res := callTool(t, cs, "get_quote", map[string]any{"ticker": sample.Half})
		labels := res.StructuredContent.(map[string]any)["display"]
		want := map[string]any{"yes_bid": "42¢", "yes_ask": "42.5¢", "no_bid": "57.5¢", "no_ask": "58¢", "last": "42¢"}
		if !reflect.DeepEqual(labels, want) || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "42.5¢ × 20.00") {
			t.Errorf("quote display disagrees with fallback: %v", labels)
		}
	}
}

// Resource reads can happen before or after the result, or never. They are
// not render receipts and must not suppress this or the next call's fallback.
func TestCardDelivery(t *testing.T) {
	cs := connect(t, New(Offline, sample.Source{}))
	instructions := cs.InitializeResult().Instructions
	for _, want := range []string{"each requested result separately", "after your reply", "card fails", "Markdown once"} {
		if !strings.Contains(instructions, want) {
			t.Errorf("missing host guidance: %s", want)
		}
	}
	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool.Name != "search_markets" && !strings.Contains(tool.Description, cardGuidance) {
			t.Errorf("missing presentation guidance for %s", tool.Name)
		}
	}

	check := func(name string, args map[string]any, want ...string) {
		t.Helper()
		r := callTool(t, cs, name, args)
		text, ok := r.Content[0].(*mcp.TextContent)
		if r.IsError || r.StructuredContent == nil || !ok || text.Annotations != nil {
			t.Fatalf("%s did not return a usable result", name)
		}
		for _, phrase := range want {
			if !strings.Contains(text.Text, phrase) {
				t.Errorf("%s missing %q in fallback", name, phrase)
			}
		}
	}
	check("get_quote", map[string]any{"ticker": sample.Red}, "17¢", "Snapshot retrieved", "may be delayed")
	readCards(t, cs)
	draft := map[string]any{"tickers": []string{sample.Red}, "side": "yes", "premium_budget": "1.75"}
	check("draft_buy_limit", draft, "Draft only. No order placed.", "manual review", "may not fill", "Fees are extra and may vary")
	draft["all_in_cap"] = "1.70"
	check("draft_buy_limit", draft, "Draft only. No order placed.", "BLOCKED", "exceeds all-in cap $1.70")
}

// Reuse the recorded stdio exchange as the Markdown snapshot. Normalize only
// the retrieval clock, preserving the scheduled trading window and every term.
func TestFallbackSnapshots(t *testing.T) {
	transcript, err := os.ReadFile("../../docs/transcript.txt")
	if err != nil {
		t.Fatal(err)
	}
	cs := connect(t, New(Offline, sample.Source{}))
	normalize := func(result *mcp.CallToolResult) string {
		text := result.Content[0].(*mcp.TextContent).Text
		at, ok := result.StructuredContent.(map[string]any)["retrieved_at"].(string)
		if !ok {
			return text
		}
		stamp, err := time.Parse(time.RFC3339Nano, at)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(text, stamp.Format(time.RFC3339), "<retrieved>")
	}
	var args *mcp.CallToolParams
	seen := map[string]bool{}
	for line := range bytes.Lines(transcript) {
		var msg struct {
			Method string
			Params *mcp.CallToolParams
			Result *mcp.CallToolResult
		}
		if err := json.Unmarshal(line[2:], &msg); err != nil {
			t.Fatal(err)
		}
		if msg.Method == "tools/call" {
			args = msg.Params
		} else if args != nil {
			got, err := cs.CallTool(t.Context(), args)
			if err != nil || got.IsError || msg.Result == nil || normalize(got) != normalize(msg.Result) {
				t.Fatalf("%s Markdown changed, check the offline transcript: %v", args.Name, err)
			}
			seen[args.Name] = true
			args = nil
		}
	}
	if args != nil || len(seen) != 5 {
		t.Fatal("incomplete offline transcript")
	}
}

func TestCardBrowser(t *testing.T) {
	if os.Getenv("KALCP_TEST_BROWSER") != "1" {
		t.Skip("optional headless Chrome test")
	}
	cs := connect(t, New(Offline, sample.Source{}))
	ticker := map[string]any{"ticker": sample.Red}
	ticket := func(id, cap string) *mcp.CallToolResult {
		args := map[string]any{"tickers": []string{id}, "side": "yes", "premium_budget": "1.75"}
		if cap != "" {
			args["all_in_cap"] = cap
		}
		return callTool(t, cs, "draft_buy_limit", args)
	}
	data, err := json.Marshal(map[string]any{
		"pages":   readCards(t, cs),
		"search":  callTool(t, cs, "search_markets", map[string]any{"query": "Red vs Blue", "purpose": "browse"}),
		"market":  callTool(t, cs, "get_market", ticker),
		"quote":   callTool(t, cs, "get_quote", ticker),
		"book":    callTool(t, cs, "get_orderbook", ticker),
		"ready":   ticket(sample.Red, ""),
		"blocked": ticket(sample.Red, "1.70"),
		"unknown": ticket(sample.Half, ""),
		"no": callTool(t, cs, "draft_buy_limit", map[string]any{
			"tickers": []string{sample.Red}, "side": "no", "quantity": 2, "limit": "0.84",
		}),
		"failure": callTool(t, cs, "get_quote", map[string]any{"ticker": "UNKNOWN"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "node", "testdata/cards.cjs")
	cmd.Stdin = bytes.NewReader(data)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("browser: %v\n%s", err, out)
	}
}
