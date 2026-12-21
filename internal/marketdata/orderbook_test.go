package marketdata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/sample"
)

type bookSource struct {
	*exactSource
	book    kalshi.Orderbook
	failure error
	depth   int
	delay   time.Duration
}

func (s *bookSource) Orderbook(ctx context.Context, ticker string, depth int) (kalshi.Orderbook, error) {
	if _, ok := ctx.Deadline(); !ok || ticker != sample.Red || s.calls != 1 {
		panic("expected a bounded request after verifying the exact market")
	}
	s.depth = depth
	time.Sleep(s.delay)
	return s.book, s.failure
}

func TestOrderbookDemo(t *testing.T) {
	r, err := Orderbook(t.Context(), sample.Source{}, OrderbookRequest{Ticker: sample.Red})
	if err != nil || r.State != "two_sided" || r.Spread != "0.0100" || r.RetrievedAt.Location() != time.UTC || len(r.YesBids) != 3 || len(r.NoBids) != 2 {
		t.Fatal(r, err)
	}
	if r.YesBids[0] != (Level{"0.1600", "24.50"}) || r.NoAsks[0] != (Level{"0.8400", "24.50"}) || r.YesAsks[0] != (Level{"0.1700", "10.00"}) || r.NoBids[0] != (Level{"0.8300", "10.00"}) {
		t.Fatal(r)
	}
	for _, want := range []string{sample.Red, "Spread **1¢**", "16¢ × 24.50", "17¢ × 10.00", "84¢ × 24.50", "Snapshot retrieved", "may be delayed"} {
		if !strings.Contains(r.Markdown(), want) {
			t.Error(r.Markdown())
		}
	}
	for _, id := range []string{sample.Red, sample.Blue, sample.Half} {
		book, err := Orderbook(t.Context(), sample.Source{}, OrderbookRequest{Ticker: id, Depth: 1})
		if err != nil || len(book.YesBids) != 1 || len(book.NoAsks) != 1 || len(book.YesAsks) != 1 || len(book.NoBids) != 1 {
			t.Fatal(book, err)
		}
		m, err := (sample.Source{}).Market(t.Context(), id)
		if err != nil || book.YesBids[0].Price != m.Prices.YesBid || book.YesAsks[0].Price != m.Prices.YesAsk {
			t.Fatal(book, err)
		}
	}
}

func TestOrderbookOneSidedAndEmpty(t *testing.T) {
	for _, side := range []string{"yes", "no", "empty"} {
		raw := kalshi.Orderbook{Yes: [][]string{}, No: [][]string{}}
		levels := [][]string{{"0.101", "0.05"}, {"0.4250", "12.75"}, {"0.1001", "100"}}
		if side == "yes" {
			raw.Yes = levels
		}
		if side == "no" {
			raw.No = levels
		}
		s := &bookSource{exactSource: redSource(t), book: raw}
		s.m.Yes = "Red [link](url)"
		r, err := Orderbook(t.Context(), s, OrderbookRequest{Ticker: sample.Red})
		if err != nil || s.depth != 5 || r.Spread != "" || strings.Contains(r.Markdown(), "[link]") {
			t.Fatal(r, err)
		}
		data, err := json.Marshal(r)
		if err != nil || strings.Contains(string(data), "null") || strings.Contains(string(data), "spread_dollars") {
			t.Fatal(string(data), err)
		}
		if side == "empty" {
			if r.State != "empty" || !strings.Contains(r.Markdown(), "No resting bids") {
				t.Fatal(r)
			}
			continue
		}
		bids, asks := r.YesBids, r.NoAsks
		if side == "no" {
			bids, asks = r.NoBids, r.YesAsks
		}
		if r.State != "one_sided" || !strings.Contains(r.Markdown(), "Spread unavailable") || bids[0].Price != "0.4250" || asks[1] != (Level{"0.8990", "0.05"}) || asks[2].Price != "0.8999" {
			t.Fatal(r)
		}
	}
}

func TestOrderbookRejectsInvalidLevels(t *testing.T) {
	for _, pairs := range [][][]string{
		nil, {{}}, {{"0.2"}}, {{"0.2", "3", "4"}}, {{"0.1", "0.00"}}, {{"0.1", "-1"}}, {{"0.1", "0.001"}},
		{{"1", "2"}}, {{"0", "1"}}, {{"1.1", "2"}}, {{"0.00001", "1"}}, {{"0.1", "1"}, {"0.100", "2"}},
	} {
		src := &bookSource{exactSource: redSource(t), book: kalshi.Orderbook{Yes: pairs, No: [][]string{}}}
		if _, err := Orderbook(t.Context(), src, OrderbookRequest{Ticker: sample.Red}); err == nil {
			t.Error(pairs)
		}
	}
	src := &bookSource{exactSource: redSource(t), book: kalshi.Orderbook{Yes: [][]string{{"0.75", "1"}}, No: [][]string{{"0.3", "10"}}}}
	if _, err := Orderbook(t.Context(), src, OrderbookRequest{Ticker: sample.Red}); err == nil || !strings.Contains(err.Error(), "crossed") {
		t.Fatal(err)
	}
}

func TestOrderbookGuards(t *testing.T) {
	for _, req := range []OrderbookRequest{{}, {Ticker: "../bad"}, {Ticker: sample.Red, Depth: -1}, {Ticker: sample.Red, Depth: 21}} {
		s := &bookSource{exactSource: redSource(t)}
		if _, err := Orderbook(t.Context(), s, req); err == nil || s.calls != 0 || s.depth != 0 {
			t.Fatal(req, err)
		}
	}
	for _, change := range []func(*exactSource){
		func(s *exactSource) { s.err = errors.New("missing") },
		func(s *exactSource) { s.m.Event = "BAD" },
		func(s *exactSource) { s.m.Status = "finalized" },
		func(s *exactSource) { s.m.Notional = "2" },
	} {
		s := &bookSource{exactSource: redSource(t)}
		change(s.exactSource)
		if _, err := Orderbook(t.Context(), s, OrderbookRequest{Ticker: sample.Red}); err == nil || s.depth != 0 {
			t.Fatal("book read without active contract")
		}
	}
	for _, failure := range []error{kalshi.ErrStale, kalshi.ErrAuth, kalshi.ErrLimited, errors.New("upstream")} {
		s := &bookSource{exactSource: redSource(t), failure: fmt.Errorf("sensitive failure: %w", failure)}
		if _, err := Orderbook(t.Context(), s, OrderbookRequest{Ticker: sample.Red, Depth: 20}); err == nil || strings.Contains(err.Error(), "sensitive") || s.depth != 20 {
			t.Fatal(err)
		}
	}
}

func TestOrderbookRechecksActivity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &bookSource{exactSource: redSource(t), delay: time.Second, book: kalshi.Orderbook{Yes: [][]string{}, No: [][]string{}}}
		s.m.Close = time.Now().Add(s.delay)
		if _, err := Orderbook(t.Context(), s, OrderbookRequest{Ticker: sample.Red}); err == nil || s.depth != 5 || !strings.Contains(err.Error(), "inactive") {
			t.Fatal(err)
		}
	})
}
