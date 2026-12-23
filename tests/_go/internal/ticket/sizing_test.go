package ticket

import (
	"strings"
	"testing"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/sample"
)

func TestSizingAtAsk(t *testing.T) {
	for _, tc := range []struct {
		ticker, side, budget, limit string
		quantity                    int64
		premium, remainder          string
	}{
		{sample.Red, "yes", "1.70", "0.17", 10, "1.70", "0.00"},
		{sample.Red, "no", "2.00", "0.84", 2, "1.68", "0.32"},
		{sample.Half, "yes", "5.1001", "0.425", 12, "5.10", "0.0001"},
		{sample.Half, "no", "1.16", "0.58", 2, "1.16", "0.00"},
		{sample.Red, "yes", "170000", "0.17", MaxQuantity, "170000.00", "0.00"},
	} {
		s := &stubSource{}
		r := New(s).Review(t.Context(), Request{Tickers: []string{tc.ticker}, Side: tc.side, PremiumBudget: &tc.budget})
		if r.Status != "ready" || r.Quantity != tc.quantity || r.Limit != tc.limit || r.AskNotice == "" ||
			r.MaximumPremium != tc.premium || r.Unallocated != tc.remainder || r.PremiumBudget != tc.budget ||
			r.Cap != "" || s.markets != 1 || s.fees != 1 {
			t.Fatalf("unexpected budget result: %+v", r)
		}
		contains(t, r.Markdown(), "snapshot ask", "may be delayed", "Fees are extra", "$"+tc.remainder+" unallocated")
	}
}

func TestUnusableAskAndExplicitOverride(t *testing.T) {
	for _, tc := range []struct {
		side   string
		prices *kalshi.Prices
	}{
		{"yes", nil},
		{"yes", &kalshi.Prices{Last: "0.16", YesBid: "0.15", NoAsk: "0.85"}},
		{"no", &kalshi.Prices{YesAsk: "0.17", YesBid: "0.16"}},
		{"yes", &kalshi.Prices{YesAsk: "1.00"}},
		{"yes", &kalshi.Prices{YesAsk: "0"}},
		{"yes", &kalshi.Prices{YesAsk: "0.175"}},
		{"yes", &kalshi.Prices{YesAsk: "0.17", YesAskSize: "0.00"}},
		{"no", &kalshi.Prices{NoAsk: "0.84", YesBidSize: "0.00"}},
		{"yes", &kalshi.Prices{YesAsk: "0.17", NoBid: "0.88"}},
		{"yes", &kalshi.Prices{YesAsk: "0.17", YesAskSize: "bad"}},
	} {
		s := &stubSource{change: func(m *kalshi.Market) { m.Prices = tc.prices }}
		a := order()
		a.Side, a.Limit = tc.side, ""
		d := New(s)
		if r := d.Review(t.Context(), a); r.Status != "blocked" || s.fees != 0 || r.MaximumPremium != "" {
			t.Fatalf("unexpected draft for %+v: %+v", tc.prices, r)
		}
		a.Limit = "0.16"
		if r := d.Review(t.Context(), a); r.Status != "ready" || r.Limit != a.Limit || r.AskNotice != "" {
			t.Fatalf("explicit limit depended on quote: %+v", r)
		}
	}
}

func TestInvalidBudget(t *testing.T) {
	for _, tc := range []struct {
		budget   string
		quantity int64
		reason   string
	}{
		{"", 0, "positive"}, {"sensitive", 0, "positive"}, {"-1", 0, "positive"},
		{"0.00001", 0, "positive"}, {"0", 0, "positive"}, {"0.1699", 0, "cannot cover one"},
		{"170000.17", 0, "more than"}, {"9999999999.9999", 0, "more than"},
		{"2", 2, "either"}, {"2", -1, "either"},
	} {
		s := &stubSource{}
		a := Request{Tickers: []string{sample.Red}, Side: "yes", PremiumBudget: &tc.budget, Quantity: tc.quantity}
		r := New(s).Review(t.Context(), a)
		if r.Status != "blocked" || s.fees != 0 || r.MaximumPremium != "" || !strings.Contains(r.Reason, tc.reason) ||
			strings.Contains(r.Markdown(), "sensitive") {
			t.Fatalf("unexpected budget result: %+v", r)
		}
	}
}
