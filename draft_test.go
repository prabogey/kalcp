package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	joss       = "KXPRESPERSON-28-JOSS"
	mrub       = "KXPRESPERSON-28-MRUB"
	half       = "TEST-28-HALF"
	eventPath  = "events/KXPRESPERSON-28?exclude_markets=true"
	seriesPath = "series/KXPRESPERSON"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func order() request {
	return request{Tickers: []string{joss}, Side: "yes", Limit: "0.16", Quantity: 12}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type replay struct {
	exchange
	nowUTC time.Time
	data   map[string]string
	calls  []string
	age    string
}

func captured(t *testing.T) *replay {
	r := &replay{
		nowUTC: time.Date(2026, 12, 20, 1, 0, 0, 0, time.UTC),
		data: map[string]string{
			"markets/" + joss:                     fixture(t, "joss"),
			"markets/" + mrub:                     fixture(t, "mrub"),
			"markets/" + half:                     fixture(t, "half"),
			"events/TEST-28?exclude_markets=true": "{}",
			eventPath:                             fixture(t, "event"),
			seriesPath:                            fixture(t, "series"),
		},
	}
	r.now = func() time.Time { return r.nowUTC }
	r.transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		const origin = "https://external-api.kalshi.com/trade-api/v2/"
		path := strings.TrimPrefix(req.URL.String(), origin)
		body, ok := r.data[path]
		headerCount := 0
		if r.auth != nil {
			headerCount = 3
		}
		if !ok || req.URL.String() != origin+path || req.Method != "GET" || req.Body != nil || len(req.Header) != headerCount {
			t.Errorf("unexpected %s request for %s", req.Method, req.URL.Path)
			return nil, context.Canceled
		}
		if _, ok := req.Context().Deadline(); !ok {
			t.Error("unbounded request")
		}
		r.calls = append(r.calls, path)
		h := http.Header{"Date": {r.nowUTC.Format(http.TimeFormat)}}
		if r.age != "" {
			h.Set("Age", r.age)
		}
		return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	return r
}

func contains(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(got, s) {
			t.Fatalf("missing %q in %s", s, got)
		}
	}
}

func TestSignedOutPreview(t *testing.T) {
	r := captured(t)
	var ui struct {
		Ticker, Outcome, Side, Cost, Tooltip string
		Shares                               int64
		Limit                                string `json:"limit_cents"`
	}
	if err := json.Unmarshal([]byte(fixture(t, "preview")), &ui); err != nil {
		t.Fatal(err)
	}
	a := order()
	if ui.Shares != a.Quantity || ui.Side != a.Side || ui.Ticker != a.Tickers[0] || ui.Limit != "16" {
		t.Fatal(ui)
	}
	got := r.draft(t.Context(), a)
	contains(t, got, notice, "READY", joss, ui.Outcome, "BUY YES LIMIT $0.16 each | increment $0.01 | 12 contracts", "premium before fees $1.92", "Estimated fee $0.1129", "fee "+strings.TrimPrefix(ui.Tooltip, "Includes a fee of ")+" and total "+ui.Cost, "https://kalshi.com/events/kxpresperson-28", "2029-11-07T15:00:00Z", "inaugurated", "Quote unavailable")
	if strings.Join(r.calls, ",") != "markets/"+joss+","+eventPath+","+seriesPath {
		t.Fatal(r.calls)
	}
}

func TestCompareFirst(t *testing.T) {
	r := captured(t)
	a := order()
	a.Tickers = append(a.Tickers, mrub)
	got := r.draft(t.Context(), a)
	contains(t, got, "BLOCKED", "Choose one", joss, mrub, "Jon Ossoff", "Marco Rubio")
	if len(r.calls) != 2 || strings.Contains(got, "premium") {
		t.Fatal(got)
	}
}

func TestNoAndTaperedGrid(t *testing.T) {
	r := captured(t)
	a := order()
	a.Side = "no"
	a.Limit = "0.903"
	got := r.draft(t.Context(), a)
	contains(t, got, "READY", "BUY NO LIMIT $0.903 each | increment $0.001", "premium before fees $10.836")
	if strings.Contains(got, "BUY YES") {
		t.Fatal(got)
	}
}

func TestHalfCentAndCap(t *testing.T) {
	r := captured(t)
	a := order()
	a.Tickers = []string{half}
	a.Limit = "0.425"
	contains(t, r.draft(t.Context(), a), "READY", "increment $0.005", "premium before fees $5.10", "Fee unknown")
	cap := "5.10"
	a.Cap = &cap
	got := r.draft(t.Context(), a)
	contains(t, got, notice, "BLOCKED", "all-in cap $5.10", "premium before fees $5.10", "Fee unknown")
	if strings.Contains(got, "READY") {
		t.Fatal(got)
	}
	a.Limit = "0.426"
	contains(t, r.draft(t.Context(), a), "BLOCKED", "Invalid limit")
}

func TestNoFeeGuarantee(t *testing.T) {
	for _, c := range []string{"", "1.91", "1.92", "2.04", "999.00"} {
		a := order()
		a.Cap = &c
		got := captured(t).draft(t.Context(), a)
		contains(t, got, "BLOCKED", "cap", "premium before fees $1.92", "Estimated fee $0.1129")
	}
}

func TestInvalidInputs(t *testing.T) {
	for _, change := range []func(*request){
		func(a *request) { a.Side = "" },
		func(a *request) { a.Side = "buy" },
		func(a *request) { a.Limit = "" },
		func(a *request) { a.Limit = "0.165" },
		func(a *request) { a.Limit = "0.16001" },
		func(a *request) { a.Limit = "1e-2" },
		func(a *request) { a.Limit = "1" },
		func(a *request) { a.Limit = "0" },
		func(a *request) { a.Quantity = 0 },
		func(a *request) { a.Quantity = -1 },
		func(a *request) { a.Quantity = 1000001 },
	} {
		a := order()
		change(&a)
		r := captured(t)
		got := r.draft(t.Context(), a)
		contains(t, got, "BLOCKED")
		if strings.Contains(got, "premium") || len(r.calls) != 1 {
			t.Fatal(a, got)
		}
	}
}

func TestUnverifiableMarket(t *testing.T) {
	for _, pair := range [][2]string{
		{joss, mrub}, {"active", "closed"}, {"active", "inactive"},
		{"2029-11-07T15:00:00Z", "2026-12-20T01:00:00Z"},
		{"2025-12-27T22:00:00Z", "2027-12-27T22:00:00Z"},
		{"binary", "scalar"}, {"0.0100", "0.0000"}, {"price_ranges", "unknown"},
		{"rules_primary", "absent"}, {"settlement_bounds_type", "absent"},
	} {
		r := captured(t)
		key := "markets/" + joss
		r.data[key] = strings.ReplaceAll(r.data[key], pair[0], pair[1])
		got := r.draft(t.Context(), order())
		contains(t, got, "BLOCKED")
		if len(r.calls) != 1 || strings.Contains(got, "premium") {
			t.Fatal(pair, got)
		}
	}
}

func TestStaleQuote(t *testing.T) {
	r := captured(t)
	// Even with a recent HTTP date, don't present an undated ask as live.
	a := order()
	a.Limit = "0.42"
	got := r.draft(t.Context(), a)
	contains(t, got, "Quote unavailable", "LIMIT $0.42")
	if strings.Contains(got, "0.1600") {
		t.Fatal(got)
	}
	r.age = "90"
	got = r.draft(t.Context(), a)
	contains(t, got, "BLOCKED", "stale", "Quote unavailable")
	if strings.Contains(got, "0.1600") {
		t.Fatal(got)
	}
}

func TestOverrideAndUnknownModel(t *testing.T) {
	r := captured(t)
	r.data[eventPath] = `{"event":{"event_ticker":"KXPRESPERSON-28","fee_type_override":"quadratic","fee_multiplier_override":1}}`
	contains(t, r.draft(t.Context(), order()), "event override", "Estimated fee $0.1129")
	if len(r.calls) != 2 {
		t.Fatal(r.calls)
	}
	r.data[eventPath] = strings.Replace(r.data[eventPath], "quadratic", "flat", 1)
	contains(t, r.draft(t.Context(), order()), "Fee unknown")
	r.data[eventPath] = fixture(t, "event")
	r.data[seriesPath] = strings.Replace(r.data[seriesPath], `"fee_multiplier": 1`, `"fee_multiplier": 0.5`, 1)
	contains(t, r.draft(t.Context(), order()), "Fee unknown")
}

func TestOnlyAllowlistedGETs(t *testing.T) {
	r := captured(t)
	for _, id := range []string{"../portfolio", "HTTPS://HOST", "A%2FB", "A?b", "A#B", "..", strings.Repeat("A", 129)} {
		contains(t, r.draft(t.Context(), request{Tickers: []string{id}}), "BLOCKED")
	}
	if r.get(t.Context(), "portfolio", joss, nil) == nil || len(r.calls) > 0 {
		t.Fatal(r.calls)
	}
	r.data["markets/"+joss] = strings.Repeat(" ", maxResponse) + fixture(t, "joss")
	contains(t, r.draft(t.Context(), order()), "BLOCKED")
	calls := 0
	r.transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://example.org/"}}, Body: http.NoBody}, nil
	})
	contains(t, r.draft(t.Context(), order()), "BLOCKED")
	if calls != 1 {
		t.Fatal("followed redirect")
	}
}

func TestTimeout(t *testing.T) {
	r := captured(t)
	r.transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	contains(t, r.draft(ctx, order()), "BLOCKED", "timed out")
}

func connectMCP(t *testing.T, x exchange) *mcp.ClientSession {
	t.Helper()
	ctx := t.Context()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server(x).Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func TestSetupPrompt(t *testing.T) {
	for _, mode := range []string{"Public mode", "Read-only production access verified"} {
		t.Run(mode, func(t *testing.T) {
			r := captured(t)
			var path string
			if mode != "Public mode" {
				r.auth = testCredentials(t, "ed25519")
				path = os.Getenv("KALSHI_PRIVATE_KEY_PATH")
			}
			cs := connectMCP(t, r.exchange)
			ctx := t.Context()
			instructions := cs.InitializeResult().Instructions
			contains(t, instructions, mode, "Never ask for credentials")
			list, err := cs.ListPrompts(ctx, nil)
			if err != nil || len(list.Prompts) != 1 || list.Prompts[0].Name != "setup" || len(list.Prompts[0].Arguments) != 0 {
				t.Fatal("expected one setup prompt without arguments", err)
			}
			prompt, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "setup"})
			if err != nil || len(prompt.Messages) != 1 || prompt.Messages[0].Role != "user" {
				t.Fatal("missing setup instructions", err)
			}
			guide := prompt.Messages[0].Content.(*mcp.TextContent).Text
			contains(t, guide, mode, "KALSHI_API_KEY_ID", "KALSHI_PRIVATE_KEY_PATH", "KALSHI_PRIVATE_KEY_PEM", "--check-auth")
			for _, value := range []string{"local-test-id", "BEGIN PRIVATE KEY", path} {
				if value != "" && strings.Contains(instructions+guide, value) {
					t.Fatal("credential metadata in setup")
				}
			}
			_, err = cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "setup", Arguments: map[string]string{"key": "test-secret"}})
			if err == nil || strings.Contains(err.Error(), "test-secret") || len(r.calls) != 0 {
				t.Fatal("setup accepted or echoed input, or made an exchange request")
			}
		})
	}
}

func TestMCP(t *testing.T) {
	r := captured(t)
	ctx := t.Context()
	cs := connectMCP(t, r.exchange)
	for _, override := range []map[string]any{{"quantity": 1.5}, {"all_in_cap": nil}, {"status": "active"}, {"side": "maybe"}, {"url": "https://example.org"}, {"KALSHI_PRIVATE_KEY_PEM": "test-secret"}} {
		args := map[string]any{"tickers": []string{joss}, "side": "yes", "limit": "0.16", "quantity": 12}
		for k, v := range override {
			args[k] = v
		}
		result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "draft_buy_limit", Arguments: args})
		if err != nil || !result.IsError {
			t.Fatalf("%v: %v %v", args, result, err)
		}
	}
	if len(r.calls) > 0 {
		t.Fatal(r.calls)
	}
	result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "draft_buy_limit", Arguments: order()})
	if err != nil || result.IsError {
		t.Fatal(result, err)
	}
	contains(t, result.Content[0].(*mcp.TextContent).Text, "READY", "BUY YES")
}

func TestConnectorProbe(t *testing.T) {
	var c struct{ Response map[string]json.RawMessage }
	var p struct{ Market map[string]json.RawMessage }
	if err := json.Unmarshal([]byte(fixture(t, "connector")), &c); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(fixture(t, "joss")), &p); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"ticker", "event_ticker", "market_type", "yes_sub_title", "no_sub_title", "rules_primary", "rules_secondary", "status", "close_time"} {
		if len(c.Response[field]) == 0 || string(c.Response[field]) != string(p.Market[field]) {
			t.Errorf("probe mismatch on %s", field)
		}
	}
	if c.Response["price_ranges"] != nil || p.Market["price_ranges"] == nil || string(c.Response["quote_timestamp"]) != "null" {
		t.Error("review probe conclusions")
	}
}

func TestCloseDuringFeeLookup(t *testing.T) {
	r := captured(t)
	r.nowUTC = time.Date(2029, 11, 7, 14, 59, 59, 0, time.UTC)
	transport := r.transport
	r.transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/series/KXPRESPERSON") {
			r.nowUTC = r.nowUTC.Add(time.Second)
		}
		return transport.RoundTrip(req)
	})
	contains(t, r.draft(t.Context(), order()), "BLOCKED", "Verification expired")
}
