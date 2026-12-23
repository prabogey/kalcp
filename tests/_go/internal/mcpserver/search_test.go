package mcpserver

import (
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/prabogey/kalcp/internal/sample"
)

func TestSearchPresentation(t *testing.T) {
	cs := connect(t, New(Offline, sample.Source{}))
	for _, tc := range []struct {
		name string
		args map[string]any
		want []string
	}{
		{"exact", map[string]any{"query": sample.Red}, []string{"use the ticker directly", sample.Red}},
		{"matchup", map[string]any{"query": "DEMO-RACE", "purpose": "overview"}, []string{"show them together", sample.Red, sample.Blue}},
		{"missing team", map[string]any{"query": "DEMO-RACE"}, []string{"Wait for a choice", "Red", "Blue", sample.Red, sample.Blue, "2100-01-01"}},
		{"two events", map[string]any{"query": "DEMO", "purpose": "overview"}, []string{"Wait for a choice", sample.Red, sample.Half}},
		{"truncated", map[string]any{"query": "DEMO-RACE", "limit": 1}, []string{"Partial results"}},
		{"no matches", map[string]any{"query": "snow"}, []string{"No matches", "missing detail"}},
		{"browse", map[string]any{"query": "DEMO-RACE", "purpose": "browse"}, []string{"2 of 2 matching contracts", sample.Red, sample.Blue}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := callTool(t, cs, "search_markets", tc.args)
			block := result.Content[0].(*mcp.TextContent)
			data, ok := result.StructuredContent.(map[string]any)
			if result.IsError || !ok || data["candidates"] == nil {
				t.Fatal("missing structured search result")
			}
			for _, want := range tc.want {
				if !strings.Contains(block.Text, want) {
					t.Errorf("missing %q in %q", want, block.Text)
				}
			}
			if tc.args["purpose"] == "browse" {
				ui, ok := result.Meta["ui"].(map[string]any)
				if !ok || ui["resourceUri"] != cardURI("search_markets") || block.Annotations != nil {
					t.Error("explicit browsing must provide the resource and visible text fallback")
				}
			} else if result.Meta["ui"] != nil || result.Meta["ui/resourceUri"] != nil || result.Meta["openai/outputTemplate"] != nil ||
				block.Annotations == nil ||
				!reflect.DeepEqual(block.Annotations.Audience, []mcp.Role{"assistant"}) ||
				strings.Contains(block.Text, "matching contracts") || strings.Contains(block.Text, "Confirm the exact ticker") {
				t.Error("intermediate discovery linked a card or included a user-facing search recap")
			}
		})
	}
}
