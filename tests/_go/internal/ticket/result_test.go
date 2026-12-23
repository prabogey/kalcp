package ticket

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/sample"
)

func TestReviewStructuredAmounts(t *testing.T) {
	r := New(sample.Source{}).Review(t.Context(), order())
	if r.Status != "ready" || r.Notice != Notice || r.Reason != "" || r.RetrievedAt.IsZero() ||
		len(r.Markets) != 1 || r.Markets[0].Ticker != sample.Red || r.Markets[0].Secondary == "" ||
		r.Side != "yes" || r.Quantity != 12 || r.Limit != "0.16" || r.Increment != "0.01" ||
		r.MaximumPremium != "1.92" || r.Fee == nil || r.Fee.DirectFee != "0.1129" ||
		r.Fee.DirectTotal != "2.0329" || r.Fee.CentFee != "0.12" || r.Fee.CentTotal != "2.04" ||
		r.Fee.Assumptions == "" || r.Fee.UnknownReason != "" {
		t.Fatalf("unexpected result: %+v", r)
	}
	contains(t, r.Markdown(), "$"+r.MaximumPremium, "$"+r.Fee.DirectTotal, r.Fee.Assumptions, r.Markets[0].Secondary)
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(data), `"status":"ready"`, `"maximum_premium":"1.92"`, `"direct_fee":"0.1129"`,
		`"potential_payout":"12.00"`, `"direct_net_profit":"9.9671"`, `"whole_cent_net_profit":"9.96"`)
	if strings.Contains(string(data), "all_in_cap") {
		t.Fatal("invented a cap")
	}
}

func TestWinningSettlement(t *testing.T) {
	budget := "1.75"
	for _, tc := range []struct {
		side, limit          string
		quantity             int64
		budget               *string
		payout, direct, cent string
	}{
		{"yes", "", 0, &budget, "10.00", "8.2012", "8.20"},
		{"no", "0.84", 2, nil, "2.00", "0.3011", "0.30"},
		{"yes", "0.999", 1, nil, "1.00", "0.0009", "0.00"},
	} {
		a := Request{Tickers: []string{sample.Red}, Side: tc.side, Limit: tc.limit, Quantity: tc.quantity, PremiumBudget: tc.budget}
		r := New(sample.Source{}).Review(t.Context(), a)
		w := r.IfWon
		if r.Status != "ready" || w == nil || w.PotentialPayout != tc.payout || w.DirectNetProfit != tc.direct || w.CentNetProfit != tc.cent {
			t.Fatalf("unexpected settlement for %+v: %+v", a, w)
		}
		contains(t, r.Markdown(), "Potential payout $"+tc.payout, "Estimated net profit", "$"+tc.direct+" (direct member)",
			"$"+tc.cent+" (whole cent)", "all contracts fill at the limit", strings.ToUpper(tc.side)+" wins at $1 per contract")
	}
}

func TestNegativeNetProfit(t *testing.T) {
	// A synthetic cost above the winning payout must retain its sign.
	w := winningSettlement("no", 1, &Fee{DirectTotal: "1.0001", CentTotal: "1.01"})
	if w.DirectNetProfit != "-0.0001" || w.CentNetProfit != "-0.01" {
		t.Fatal(w)
	}
	var b strings.Builder
	w.write(&b)
	contains(t, b.String(), "-$0.0001", "-$0.01")
}

func TestBlockedDraftOmitsSettlement(t *testing.T) {
	cap := "1.92"
	a := order()
	a.Cap = &cap
	r := New(sample.Source{}).Review(t.Context(), a)
	if r.Status != "blocked" || r.IfWon != nil || strings.Contains(r.Markdown(), "Potential payout") {
		t.Fatal(r)
	}
	contains(t, r.Markdown(), "Estimated whole-cent total exceeds all-in cap $1.92", "12 contracts at $0.16", "$2.04")
}

func TestReviewCapAndUnknownFees(t *testing.T) {
	a := order()
	cap := "2.0000"
	a.Cap = &cap
	for _, err := range []error{errors.New("sensitive"), kalshi.ErrLimited, kalshi.ErrAuth} {
		r := New(&stubSource{feeErr: err}).Review(t.Context(), a)
		if r.Status != "ready" || r.Cap != cap || r.Reason != "" || r.Fee == nil ||
			r.Fee.UnknownReason == "" || r.Fee.DirectFee != "" || r.MaximumPremium != "1.92" {
			t.Fatal(r)
		}
		if w := r.IfWon; w == nil || w.PotentialPayout != "12.00" || w.DirectNetProfit != "" || w.CentNetProfit != "" {
			t.Fatal(w)
		}
		contains(t, r.Markdown(), "READY", "cannot guarantee the all-in cap", "$"+cap, r.Fee.UnknownReason,
			"Potential payout $12.00", "Estimated net profit** unknown")
		if strings.Contains(r.Markdown(), "sensitive") {
			t.Fatal("fee lookup error leaked")
		}
	}
	cap = "sensitive"
	a.Limit = "sensitive"
	r := New(sample.Source{}).Review(t.Context(), a)
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if !r.InvalidCap || r.Status != "blocked" || strings.Contains(string(data)+r.Markdown(), "sensitive") {
		t.Fatal("invalid terms leaked or cap dropped")
	}
	contains(t, r.Markdown(), "All-in cap", "Invalid amount")
}

func TestReviewUntrustedMarketText(t *testing.T) {
	raw := "A\n# Heading | [link](url) <img> **bold**"
	s := &stubSource{change: func(m *kalshi.Market) {
		m.Title, m.Yes, m.Rules, m.Secondary, m.Early = raw, raw, raw, raw, raw
	}}
	r := New(s).Review(t.Context(), order())
	if len(r.Markets) != 1 || r.Markets[0].Rules != raw || r.Markets[0].Early != raw {
		t.Fatal("lost unformatted rules")
	}
	md := r.Markdown()
	contains(t, md, `A \# Heading \| \[link\](url) &lt;img&gt; \*\*bold\*\*`, "(https://kalshi.com/events/demo-race)")
	for _, unsafe := range []string{"\n# Heading", "[link](url)", "<img>", "**bold**"} {
		if strings.Contains(md, unsafe) {
			t.Fatalf("unescaped data %q in %s", unsafe, md)
		}
	}
}

func TestOffGridRequestedTerms(t *testing.T) {
	a := order()
	cap := "3.0000"
	a.Cap, a.Limit = &cap, "0.1650"
	s := &stubSource{}
	r := New(s).Review(t.Context(), a)
	if r.Status != "blocked" || r.Limit != a.Limit || r.Cap != cap || r.Side != a.Side || r.Quantity != a.Quantity ||
		r.Increment != "" || r.MaximumPremium != "" || r.Fee != nil || s.fees != 0 {
		t.Fatalf("unexpected off-grid review: %+v", r)
	}
	md := r.Markdown()
	contains(t, md, "BLOCKED", "Invalid limit", "**Requested terms** Buy YES · 12 contracts · Limit $0.1650 each", "**All-in cap** $3.0000")
	for _, unwanted := range []string{"premium", "Estimated fee", "Fee unknown", "Price increment", "READY"} {
		if strings.Contains(md, unwanted) {
			t.Fatalf("unexpected %q in %s", unwanted, md)
		}
	}
}
