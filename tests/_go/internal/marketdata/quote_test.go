package marketdata

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/sample"
)

func TestAskEquivalents(t *testing.T) {
	for _, tc := range []struct{ ask, percent, odds string }{
		{"0.1700", "17", "+488"},
		{"0.6800", "68", "-213"},
		{"0.5", "50", "+100"},
		{"0.4250", "42.5", "+135"},
		{"0.0001", "0.01", "+999900"},
		{"0.9999", "99.99", "-999900"},
	} {
		s := redSource(t)
		s.m.Prices = &kalshi.Prices{YesAsk: tc.ask}
		r, err := Quote(t.Context(), s, QuoteRequest{Ticker: sample.Red})
		if err != nil || r.YesImpliedPercent != tc.percent || r.YesAmericanOdds != tc.odds || !strings.Contains(r.Markdown(), tc.percent+"¢") {
			t.Errorf("ask %s got %+v, %v", tc.ask, r, err)
		}
	}
}

func TestUnavailableOffers(t *testing.T) {
	for _, p := range []kalshi.Prices{
		{}, {YesBid: "0.1600", Last: "0.1600"}, {YesAsk: "1.0000"}, {YesAsk: "0.0000"}, {YesAsk: "0.1700", YesAskSize: "0.00"},
	} {
		s := redSource(t)
		s.m.Prices = &p
		r, err := Quote(t.Context(), s, QuoteRequest{Ticker: sample.Red})
		if err != nil || r.Labels().YesAsk != "" || r.YesImpliedPercent != "" || r.YesAmericanOdds != "" || !strings.Contains(r.Markdown(), "YES ask unavailable") {
			t.Fatal(r, err)
		}
		raw, err := json.Marshal(r)
		if err != nil || strings.Contains(string(raw), "yes_ask_dollars") != (p.YesAsk != "") || strings.Contains(string(raw), "american_odds") {
			t.Fatal(string(raw), err)
		}
	}
}

func TestInvalidBook(t *testing.T) {
	for _, p := range []*kalshi.Prices{
		nil, {YesBid: "-0.01"}, {YesAsk: "0.17001"}, {NoAsk: "1.1"}, {NoBid: "100"}, {Last: "1e-3"},
		{YesAskSize: "0.005"}, {YesBidSize: "-10.00"}, {YesBid: "0.20", YesAsk: "0.19"},
		{NoBid: "0.21", NoAsk: "0.19"}, {NoBid: "0.83", YesAsk: "0.16"}, {YesBid: "0.7", NoBid: "0.6"},
	} {
		s := redSource(t)
		s.m.Prices = p
		if _, err := Quote(t.Context(), s, QuoteRequest{Ticker: sample.Red}); err == nil {
			t.Errorf("accepted invalid book %+v", p)
		}
	}
}

func TestQuoteGuards(t *testing.T) {
	for _, change := range []func(*kalshi.Market){
		func(m *kalshi.Market) { m.Kind = "scalar" },
		func(m *kalshi.Market) { m.Bounds = "floor" },
		func(m *kalshi.Market) { m.Notional = "2.00" },
		func(m *kalshi.Market) { m.Status = "inactive" },
		func(m *kalshi.Market) { m.Result = "yes" },
		func(m *kalshi.Market) { m.Open = time.Now().Add(time.Hour) },
		func(m *kalshi.Market) { m.Close = time.Now() },
	} {
		s := redSource(t)
		change(&s.m)
		if _, err := Quote(t.Context(), s, QuoteRequest{Ticker: sample.Red}); err == nil {
			t.Errorf("accepted invalid market %+v", s.m)
		}
		if _, err := Details(t.Context(), s, MarketRequest{Ticker: sample.Red}); err != nil {
			t.Errorf("cannot read terms outside quote window: %v", err)
		}
	}
	s := redSource(t)
	if _, err := Quote(t.Context(), s, QuoteRequest{Ticker: sample.Red, Live: true}); err == nil || s.calls != 0 {
		t.Fatal("fell back to snapshot")
	}
}
