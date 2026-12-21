package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/sample"
	"github.com/prabogey/kalcp/internal/ticket"
)

// Use the fictional fair with a fixed cent grid and known fees. The offline
// demo still exercises the half-cent grid and unavailable fees.
type budgetSource struct{ sample.Source }

func (s budgetSource) Market(ctx context.Context, id string) (kalshi.Market, error) {
	m, err := s.Source.Market(ctx, id)
	m.Ranges = []kalshi.Band{{Start: "0", End: "1", Step: "0.01"}}
	m.Prices = nil
	return m, err
}

func (budgetSource) Fees(context.Context, string) (kalshi.FeeSchedule, error) {
	return kalshi.FeeSchedule{Model: "quadratic", Multiplier: "1", Source: "example series"}, nil
}

// Chat interprets the user's words before the server sees any arguments.
// Check the actual client guidance, then replay the documented confirmations.
func checkBudgetGuidance(t *testing.T, instructions, description string) {
	t.Helper()
	for _, want := range []string{
		"“$10 worth” or “a $10 order”", "premium budget before fees", "Omit all_in_cap without asking about fees",
		"all_in_cap, even on follow-ups", "A quote never sets the limit",
	} {
		if !strings.Contains(instructions, want) {
			t.Errorf("missing initialization guidance %q", want)
		}
	}
	for _, want := range []string{
		"confirm the exact ticker, side, limit and whole quantity", "Ask for missing terms",
		"floor(budget / limit)", "integer $0.0001 units", "unallocated", "explain and stop",
		"confirmation of proposed quantities", "“$10 including fees”", "preserve all_in_cap on every call",
	} {
		if !strings.Contains(description, want) {
			t.Errorf("missing draft guidance %q", want)
		}
	}
}

func TestBudgetExamples(t *testing.T) {
	doc, err := os.ReadFile("../../docs/validation.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(doc), "## Dollar budgets\n")
	section, _, _ = strings.Cut(section, "\n## ")
	cases := []struct {
		prompt, limit       string
		quantity            int
		cap                 string
		premium, fee, total string
	}{
		{"Buy $10 worth", "0.50", 20, "", "10.00", "0.35", "10.35"},
		{"$10 at 53¢", "0.53", 18, "", "9.54", "0.32", "9.86"},
		{"$10 including fees", "0.50", 19, "10.00", "9.50", "0.34", "9.84"},
		{"Change only the limit", "0.49", 19, "10.00", "9.31", "0.34", "9.65"},
	}
	if strings.Count(section, "```json\n") != len(cases) {
		t.Fatal("expected exactly four confirmed drafts")
	}
	for _, want := range []string{
		"What limit", "20 YES at 50¢", "Fees are extra", "Should I draft", "18 YES for $9.54 with $0.46 unallocated",
		"49¢ at a 50¢ limit", "stop without calling the draft tool",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("missing budget example guidance %q", want)
		}
	}
	cs := connect(t, New(Public, budgetSource{}))
	for _, tc := range cases {
		prose, block, _ := strings.Cut(section, "```json\n")
		raw, rest, _ := strings.Cut(block, "\n```")
		section = rest
		t.Run(tc.prompt, func(t *testing.T) {
			var args map[string]any
			if err := json.Unmarshal([]byte(raw), &args); err != nil {
				t.Fatal(err)
			}
			want := map[string]any{"tickers": []any{sample.Half}, "side": "yes", "limit": tc.limit, "quantity": float64(tc.quantity)}
			if tc.cap != "" {
				want["all_in_cap"] = tc.cap
			}
			if !strings.Contains(prose, tc.prompt) || !reflect.DeepEqual(args, want) {
				t.Fatalf("unexpected mapping for %q: %s", tc.prompt, raw)
			}
			res := callTool(t, cs, "draft_buy_limit", args)
			text := res.Content[0].(*mcp.TextContent).Text
			data, ok := res.StructuredContent.(map[string]any)
			fee, _ := data["fee"].(map[string]any)
			if res.IsError || !ok || data["maximum_premium"] != tc.premium || fee["whole_cent_fee"] != tc.fee ||
				fee["whole_cent_total"] != tc.total || !strings.Contains(text, ticket.Notice) ||
				!strings.Contains(text, "premium before fees $"+tc.premium) ||
				!strings.Contains(text, "Whole cent | $"+tc.fee+" | $"+tc.total) {
				t.Fatalf("unexpected draft: %s", text)
			}
			if tc.cap == "" {
				if _, capped := data["all_in_cap"]; capped || data["status"] != "ready" {
					t.Fatalf("unexpected cap or block: %s", text)
				}
			} else if data["all_in_cap"] != tc.cap || data["status"] != "blocked" || !strings.Contains(text, "Cannot guarantee all-in cap") {
				t.Fatalf("missing fee ceiling block: %s", text)
			}
		})
	}
}
