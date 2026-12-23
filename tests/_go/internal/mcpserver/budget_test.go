package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/sample"
	"github.com/prabogey/kalcp/internal/ticket"
)

// The fictional fair has a 66-cent YES ask here. The regular offline demo
// keeps its half-cent grid and unavailable fees.
type budgetSource struct{ sample.Source }

func (s budgetSource) Market(ctx context.Context, id string) (kalshi.Market, error) {
	m, err := s.Source.Market(ctx, id)
	m.Ranges = []kalshi.Band{{Start: "0", End: "1", Step: "0.01"}}
	m.Prices = &kalshi.Prices{YesAsk: "0.6600", YesAskSize: "75.00"}
	return m, err
}

func (budgetSource) Fees(context.Context, string) (kalshi.FeeSchedule, error) {
	return kalshi.FeeSchedule{Model: "quadratic", Multiplier: "1", Source: "example series"}, nil
}

func checkBudgetGuidance(t *testing.T, instructions, description string) {
	t.Helper()
	for _, guidance := range []string{instructions, description} {
		for _, want := range []string{
			"“$20 worth” send premium_budget", "without quantity or all_in_cap", "Fees are extra",
			"“50 shares” send quantity 50", "omit limit", "snapshot ask", "explicit all_in_cap",
		} {
			if !strings.Contains(guidance, want) {
				t.Errorf("missing draft guidance %q", want)
			}
		}
	}
}

// Replay the exact documented calls over MCP, including the omitted fields.
func TestBudgetExamples(t *testing.T) {
	doc, err := os.ReadFile("../../docs/validation.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(doc), "## Dollar budgets\n")
	section, _, _ = strings.Cut(section, "\n## ")
	cases := []struct {
		prompt, budget, explicitLimit, cap    string
		quantity                              int
		limit, premium, remainder, fee, total string
	}{
		{"Buy $20 worth", "20.00", "", "", 30, "0.66", "19.80", "0.20", "0.48", "20.28"},
		{"Buy 50 shares", "", "", "", 50, "0.66", "33.00", "", "0.79", "33.79"},
		{"$10 at 50¢", "10.00", "0.50", "", 20, "0.50", "10.00", "0.00", "0.35", "10.35"},
		{"$10 at 53¢", "10.00", "0.53", "", 18, "0.53", "9.54", "0.46", "0.32", "9.86"},
		{"$20 including fees", "", "0.66", "20.00", 29, "0.66", "19.14", "", "0.46", "19.60"},
		{"Change only the limit", "", "0.65", "20.00", 29, "0.65", "18.85", "", "0.47", "19.32"},
	}
	if strings.Count(section, "```json\n") != len(cases) {
		t.Fatal("unexpected number of draft examples")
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
			want := map[string]any{"tickers": []any{sample.Half}, "side": "yes"}
			if tc.budget != "" {
				want["premium_budget"] = tc.budget
			} else {
				want["quantity"] = float64(tc.quantity)
			}
			if tc.explicitLimit != "" {
				want["limit"] = tc.explicitLimit
			}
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
			if res.IsError || !ok || data["status"] != "ready" || data["reason"] != nil ||
				data["limit"] != tc.limit || data["quantity"] != json.Number(strconv.Itoa(tc.quantity)) ||
				data["maximum_premium"] != tc.premium || fee["whole_cent_fee"] != tc.fee ||
				fee["whole_cent_total"] != tc.total || !strings.Contains(text, ticket.Notice) ||
				!strings.Contains(text, "premium before fees $"+tc.premium) ||
				!strings.Contains(text, "Whole cent | $"+tc.fee+" | $"+tc.total) {
				t.Fatalf("unexpected draft (quantity %T %v): %s", data["quantity"], data["quantity"], text)
			}
			if data["all_in_cap"] != args["all_in_cap"] || data["premium_budget"] != args["premium_budget"] ||
				(data["ask_notice"] != nil) != (tc.explicitLimit == "") || data["fee_notice"] == nil {
				t.Fatalf("wrong budget or missing disclosure: %s", text)
			}
			if tc.budget != "" && (data["unallocated_premium"] != tc.remainder || !strings.Contains(text, "Fees are extra")) {
				t.Fatalf("unexpected premium sizing: %s", text)
			}
			if tc.cap != "" && !strings.Contains(text, "cannot guarantee the all-in cap") {
				t.Fatalf("missing cap warning: %s", text)
			}
		})
	}
}
