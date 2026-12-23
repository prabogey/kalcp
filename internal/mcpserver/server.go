// Package mcpserver exposes Kalcp's read-only tools over MCP.
package mcpserver

import (
	"context"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/prabogey/kalcp/internal/marketdata"
	"github.com/prabogey/kalcp/internal/ticket"
)

// Source combines the capabilities used by the domain packages. Keep the
// concrete client intact so signed reads share a single connection budget.
type Source interface {
	marketdata.SearchSource
	marketdata.OrderbookSource
	ticket.Source
}

type marketOutput struct {
	marketdata.MarketResult
	Offline bool `json:"offline,omitempty"`
}

type quoteOutput struct {
	marketdata.QuoteResult
	Display marketdata.QuoteLabels `json:"display"`
	Offline bool                   `json:"offline,omitempty"`
}

type orderbookOutput struct {
	marketdata.OrderbookResult
	Offline bool `json:"offline,omitempty"`
}

type draftOutput struct {
	ticket.Result
	Offline bool `json:"offline,omitempty"`
}

// New builds the server without opening a connection.
func New(mode Mode, source Source) *mcp.Server {
	s := serverWithSetup(mode)
	s.AddReceivingMiddleware(redactToolErrors)
	register(s, mode, "search_markets",
		"Find open markets by team, topic or ticker. Keep lookups private. Use overview for a matchup and browse only when asked to list search results.",
		func(ctx context.Context, a searchInput) (searchOutput, error) {
			r, err := marketdata.Search(ctx, source, a.SearchRequest)
			return searchOutput{r, mode == Offline, a.Purpose}, err
		})
	register(s, mode, "get_market",
		"Check the exact outcome, status, trading window, price bands and settlement rules. No order terms needed."+cardGuidance,
		func(ctx context.Context, a marketdata.MarketRequest) (marketOutput, error) {
			r, err := marketdata.Details(ctx, source, a)
			if mode == Offline {
				r.EventURL = ""
			}
			return marketOutput{r, mode == Offline}, err
		})
	register(s, mode, "get_quote",
		"Get prices, sizes, last trade and YES ask moneyline equivalent. Snapshots may be delayed. Use live=true for one timestamped update in signed mode."+cardGuidance,
		func(ctx context.Context, a marketdata.QuoteRequest) (quoteOutput, error) {
			r, err := marketdata.Quote(ctx, source, a)
			return quoteOutput{r, r.Labels(), mode == Offline}, err
		})
	register(s, mode, "get_orderbook",
		"Check depth, spread and available quantities for one exact market. Prices and sizes may be delayed."+cardGuidance,
		func(ctx context.Context, a marketdata.OrderbookRequest) (orderbookOutput, error) {
			r, err := marketdata.Orderbook(ctx, source, a)
			return orderbookOutput{r, mode == Offline}, err
		})
	d := ticket.New(source)
	register(s, mode, "draft_buy_limit", ticket.Notice+
		draftGuidance+" Ask before changing explicit terms."+cardGuidance+
		" In the text fallback, preserve status, reason, terms, unused budget, cap, rules, maximum premium, separate fee and total estimates, all notices "+
		"and any potential payout and estimated net profit assuming a full fill and winning settlement. Unknown fees mean unknown total and net profit.",
		func(ctx context.Context, a ticket.Request) (draftOutput, error) {
			r := d.Review(ctx, a)
			if mode == Offline {
				for i := range r.Markets {
					r.Markets[i].EventURL = ""
				}
			}
			return draftOutput{r, mode == Offline}, nil
		})
	return s
}

// Let the SDK validate both schemas and populate structuredContent. An explicit
// text block supplies the human-readable answer instead of a duplicate JSON dump.
func register[In any, Out interface{ Markdown() string }](s *mcp.Server, mode Mode, name, description string, run func(context.Context, In) (Out, error)) {
	mcp.AddTool(s, &mcp.Tool{
		Name: name, InputSchema: inputSchema[In](name), Description: description,
		Meta:        registerCard(s, name),
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args In) (*mcp.CallToolResult, Out, error) {
		result, err := run(ctx, args)
		var text string
		if err != nil {
			// The domain layer maps transport failures to safe guidance.
			text = err.Error()
		} else {
			text = result.Markdown()
		}
		if mode == Offline {
			text = "OFFLINE EXAMPLE\n\n" + text
		}
		block := &mcp.TextContent{Text: text}
		reply := &mcp.CallToolResult{Content: []mcp.Content{block}, IsError: err != nil}
		if search, ok := any(result).(searchOutput); ok && err == nil {
			if search.purpose == "browse" {
				// A hint only. Descriptor-only hosts use the full Markdown.
				reply.Meta = mcp.Meta{"ui": mcp.Meta{"resourceUri": cardURI(name)}}
			} else {
				block.Annotations = &mcp.Annotations{Audience: []mcp.Role{"assistant"}}
			}
		}
		return reply, result, nil
	})
}

// SDK schema and decoding errors can contain raw argument values. Domain errors
// above already have safe text and never set the SDK's error field.
func redactToolErrors(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		result, err := next(ctx, method, req)
		if r, ok := result.(*mcp.CallToolResult); ok && r != nil && r.GetError() != nil {
			r.Content = []mcp.Content{&mcp.TextContent{Text: "Invalid arguments. Check the tool schema."}}
		}
		return result, err
	}
}

func inputSchema[In any](name string) *jsonschema.Schema {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(err)
	}
	p := schema.Properties
	one, twenty := 1.0, 20.0
	switch name {
	case "draft_buy_limit":
		// Only omission requests defaults. Reject null budgets, empty limits and zero quantities.
		for _, field := range []string{"premium_budget", "all_in_cap"} {
			p[field].Type, p[field].Types = "string", nil
		}
		minLength := 1
		p["limit"].MinLength = &minLength
		maxQuantity := float64(ticket.MaxQuantity)
		p["quantity"].Minimum, p["quantity"].Maximum = &one, &maxQuantity
		tickers := p["tickers"]
		tickers.Type, tickers.Types = "array", nil
		minItems, maxItems := 1, ticket.MaxCandidates
		tickers.MinItems, tickers.MaxItems = &minItems, &maxItems
		p["side"].Enum = []any{"yes", "no"}
	case "search_markets":
		minLength, maxLength := 1, 160
		p["purpose"].Enum = []any{"contract", "overview", "browse"}
		p["query"].MinLength, p["query"].MaxLength = &minLength, &maxLength
		p["limit"].Minimum, p["limit"].Maximum = &one, &twenty
	case "get_orderbook":
		p["depth"].Minimum, p["depth"].Maximum = &one, &twenty
	}
	for _, field := range []string{"ticker", "series_ticker"} {
		if t := p[field]; t != nil {
			t.Pattern = "^[A-Z0-9][A-Z0-9._-]{0,127}$"
		}
	}
	return schema
}
