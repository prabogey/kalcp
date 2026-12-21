package marketdata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/sample"
)

// A lookup can only read one market. This source has no fee operation.
type exactSource struct {
	m     kalshi.Market
	err   error
	calls int
}

func (s *exactSource) Market(ctx context.Context, ticker string) (kalshi.Market, error) {
	if _, ok := ctx.Deadline(); !ok || ticker != sample.Red {
		panic("unbounded or unexpected request")
	}
	s.calls++
	return s.m, s.err
}

func redSource(t *testing.T) *exactSource {
	t.Helper()
	m, err := (sample.Source{}).Market(t.Context(), sample.Red)
	if err != nil {
		t.Fatal(err)
	}
	return &exactSource{m: m}
}

func TestMarketDetailsAndSnapshot(t *testing.T) {
	s := redSource(t)
	s.m.CanCloseEarly = true
	s.m.Early = "Ends when the relay finishes."
	s.m.Title = "Who wins?\n# Heading"
	s.m.Yes = "Red [click](url) | <tag>"
	s.m.Secondary = "A tie resolves No.\n**untrusted**"
	details, err := Details(t.Context(), s, MarketRequest{Ticker: sample.Red})
	if err != nil || details.RetrievedAt.Location() != time.UTC || s.calls != 1 {
		t.Fatal(details, err)
	}
	for _, fragment := range []string{sample.Red, "active", "May close early", s.m.Early, s.m.Rules, "A tie resolves No.", "Step 0.0010", "2100-01-01T00:00:00Z", "https://kalshi.com/events/demo-race"} {
		if !strings.Contains(details.Markdown(), fragment) {
			t.Errorf("missing %q in %s", fragment, details.Markdown())
		}
	}
	raw, err := json.Marshal(details)
	if err != nil || strings.Contains(string(raw), "yes_ask_dollars") || details.Market.Secondary != s.m.Secondary {
		t.Fatal("contract metadata changed or contained a quote", string(raw), err)
	}

	quote, err := Quote(t.Context(), s, QuoteRequest{Ticker: sample.Red})
	if err != nil || quote.RetrievedAt.Location() != time.UTC || quote.Source != "snapshot" || s.calls != 2 {
		t.Fatal(quote, err)
	}
	for _, fragment := range []string{"YES ask 17¢", "17% implied", "+488", "before fees", "16¢ × 24.50", "83¢ × 10.00", "84¢ × 24.50", "Last YES trade · 16¢", "may be delayed", "quote time unavailable"} {
		if !strings.Contains(quote.Markdown(), fragment) {
			t.Errorf("missing %q in %s", fragment, quote.Markdown())
		}
	}
	for _, rendered := range []string{details.Markdown(), quote.Markdown()} {
		for _, unsafe := range []string{"[click](url)", "<tag>", "\n# Heading", "**untrusted**", "BLOCKED", "Draft only"} {
			if strings.Contains(rendered, unsafe) {
				t.Errorf("found %q in %s", unsafe, rendered)
			}
		}
	}
}

func TestExactMarketGuards(t *testing.T) {
	for _, problem := range []error{kalshi.ErrAuth, kalshi.ErrLimited, kalshi.ErrStale, errors.New("transport error")} {
		s := redSource(t)
		s.err = fmt.Errorf("sensitive message %w", problem)
		_, de := Details(t.Context(), s, MarketRequest{Ticker: sample.Red})
		_, qe := Quote(t.Context(), s, QuoteRequest{Ticker: sample.Red})
		for _, err := range []error{de, qe} {
			if err == nil || strings.Contains(err.Error(), "sensitive") {
				t.Fatal(err)
			}
		}
	}
	s := redSource(t)
	if _, err := Details(t.Context(), s, MarketRequest{Ticker: "../path"}); err == nil || s.calls != 0 {
		t.Fatal("invalid ticker sent upstream")
	}
	s.m.Event = "BAD"
	if _, err := Details(t.Context(), s, MarketRequest{Ticker: sample.Red}); err == nil {
		t.Fatal("accepted wrong event")
	}
	s.m.Event, s.m.Ticker = "DEMO-RACE", sample.Blue
	if _, err := Quote(t.Context(), s, QuoteRequest{Ticker: sample.Red}); err == nil {
		t.Fatal("accepted wrong ticker")
	}
}
