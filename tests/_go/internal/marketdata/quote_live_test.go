package marketdata

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/sample"
)

type syntheticFeed struct {
	*exactSource
	signed   bool
	reads    int
	update   kalshi.TickerUpdate
	err      error
	onUpdate func()
}

func (s *syntheticFeed) Signed() bool { return s.signed }
func (s *syntheticFeed) Ticker(ctx context.Context, ticker string) (kalshi.TickerUpdate, error) {
	if _, ok := ctx.Deadline(); !ok || ticker != sample.Red {
		panic("unbounded or unexpected subscription")
	}
	s.reads++
	if s.onUpdate != nil {
		s.onUpdate()
	}
	return s.update, s.err
}

func fixtureFeed(t *testing.T) *syntheticFeed {
	t.Helper()
	now := time.Now().UTC()
	return &syntheticFeed{
		exactSource: redSource(t), signed: true,
		update: kalshi.TickerUpdate{
			Ticker: sample.Red, UpdatedAt: now.Add(-time.Second), ReceivedAt: now,
			Prices: kalshi.Prices{YesBid: "0.4100", YesAsk: "0.4200", YesBidSize: "8.00", YesAskSize: "9.25", Last: "0.4000"},
		},
	}
}

func TestExplicitTickerUpdate(t *testing.T) {
	s := fixtureFeed(t)
	q, err := Quote(t.Context(), s, QuoteRequest{Ticker: sample.Red, Live: true})
	if err != nil || s.calls != 2 || s.reads != 1 || q.Source != "ticker" || q.ExchangeUpdatedAt == nil ||
		!q.ExchangeUpdatedAt.Equal(s.update.UpdatedAt) || !q.RetrievedAt.Equal(s.update.ReceivedAt) {
		t.Fatal(q, err)
	}
	if q.Prices.NoBid != "0.5800" || q.Prices.NoAsk != "0.5900" || q.YesAmericanOdds != "+138" || q.YesImpliedPercent != "42" {
		t.Fatal(q)
	}
	for _, part := range []string{"YES ask 42¢", "41¢ × 8.00", "58¢ × 9.25", "Last YES trade · 40¢", "Exchange update", "Received", "batches"} {
		if !strings.Contains(q.Markdown(), part) {
			t.Errorf("missing %q in %q", part, q.Markdown())
		}
	}
	raw, err := json.Marshal(q)
	if err != nil || !strings.Contains(string(raw), "exchange_updated_at") || strings.Contains(string(raw), "0.1700") || strings.Contains(q.Markdown(), "Snapshot") {
		t.Fatal(string(raw), err)
	}
}

func TestTickerOptIn(t *testing.T) {
	s := fixtureFeed(t)
	q, err := Quote(t.Context(), s, QuoteRequest{Ticker: sample.Red})
	if err != nil || s.calls != 1 || s.reads != 0 || q.Source != "snapshot" || q.ExchangeUpdatedAt != nil {
		t.Fatal("unexpected ticker access", q, err)
	}
	s.signed = false
	if _, err := Quote(t.Context(), s, QuoteRequest{Ticker: sample.Red, Live: true}); err == nil || s.calls != 1 || s.reads != 0 {
		t.Fatal("public access attempted a live request")
	}
}

func TestTickerNoFallback(t *testing.T) {
	for name, change := range map[string]func(*syntheticFeed){
		"no update":       func(s *syntheticFeed) { s.err = context.DeadlineExceeded },
		"auth":            func(s *syntheticFeed) { s.err = kalshi.ErrAuth },
		"connection":      func(s *syntheticFeed) { s.err = errors.New("sensitive upstream error") },
		"rate":            func(s *syntheticFeed) { s.err = kalshi.ErrLimited },
		"closed":          func(s *syntheticFeed) { s.onUpdate = func() { s.m.Status = "closed" } },
		"expired":         func(s *syntheticFeed) { s.onUpdate = func() { s.m.Close = time.Now().Add(-time.Second) } },
		"stale":           func(s *syntheticFeed) { s.update.UpdatedAt = time.Now().Add(-time.Minute) },
		"wrong ticker":    func(s *syntheticFeed) { s.update.Ticker = sample.Blue },
		"malformed price": func(s *syntheticFeed) { s.update.Prices.YesAsk = "1.0001" },
		"crossed":         func(s *syntheticFeed) { s.update.Prices.YesAsk = "0.1000" },
		"bad size":        func(s *syntheticFeed) { s.update.Prices.YesAskSize = "invalid" },
	} {
		t.Run(name, func(t *testing.T) {
			s := fixtureFeed(t)
			change(s)
			q, err := Quote(t.Context(), s, QuoteRequest{Ticker: sample.Red, Live: true})
			if err == nil || strings.Contains(err.Error(), "sensitive") || q.Source != "" || s.reads != 1 {
				t.Fatal(q, err)
			}
		})
	}
}
