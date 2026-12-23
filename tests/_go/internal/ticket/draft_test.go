package ticket

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/sample"
)

func order() Request {
	return Request{Tickers: []string{sample.Red}, Side: "yes", Limit: "0.16", Quantity: 12}
}

func contains(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(got, s) {
			t.Fatalf("missing %q in %s", s, got)
		}
	}
}

type stubSource struct {
	sample.Source
	change            func(*kalshi.Market)
	marketErr, feeErr error
	afterFees         func()
	markets, fees     int
}

func (s *stubSource) Market(ctx context.Context, id string) (kalshi.Market, error) {
	s.markets++
	if s.marketErr != nil {
		return kalshi.Market{}, s.marketErr
	}
	m, err := s.Source.Market(ctx, id)
	if s.change != nil {
		s.change(&m)
	}
	return m, err
}

func (s *stubSource) Fees(ctx context.Context, id string) (kalshi.FeeSchedule, error) {
	s.fees++
	if s.afterFees != nil {
		s.afterFees()
	}
	if s.feeErr != nil {
		return kalshi.FeeSchedule{}, s.feeErr
	}
	return s.Source.Fees(ctx, id)
}

func TestSingleFill(t *testing.T) {
	s := &stubSource{}
	got := New(s).Draft(t.Context(), order())
	contains(t, got, Notice, "READY", sample.Red, "Buy YES limit", "12 contracts at $0.16 each", "increment $0.01",
		"premium before fees $1.92", "Direct member | $0.1129 | $2.0329", "Whole cent | $0.12 | $2.04",
		"https://kalshi.com/events/demo-race", "2100-01-01T00:00:00Z", "Red team finishes first", "A tie resolves No", "Market retrieved")
	if s.markets != 1 || s.fees != 1 {
		t.Fatal("expected one market and one fee lookup")
	}
}

func TestCompareFirst(t *testing.T) {
	s := &stubSource{}
	a := order()
	a.Tickers = append(a.Tickers, sample.Blue)
	r := New(s).Review(t.Context(), a)
	if r.Status != "blocked" || r.Fee != nil || r.MaximumPremium != "" || len(r.Markets) != 2 ||
		r.Markets[0].Ticker != sample.Red || r.Markets[1].Ticker != sample.Blue {
		t.Fatalf("invalid comparison: %+v", r)
	}
	got := r.Markdown()
	contains(t, got, "BLOCKED", "Choose one", sample.Red, sample.Blue, "Red team", "Blue team")
	if s.markets != 2 || s.fees != 0 || strings.Contains(got, "premium") {
		t.Fatal(got)
	}
}

func TestNoAndTaperedGrid(t *testing.T) {
	a := order()
	a.Side = "no"
	a.Limit = "0.903"
	got := New(sample.Source{}).Draft(t.Context(), a)
	contains(t, got, "READY", "Buy NO limit", "12 contracts at $0.903 each", "increment $0.001", "premium before fees $10.836")
	if strings.Contains(got, "Buy YES") {
		t.Fatal(got)
	}
}

func TestHalfCentAndCap(t *testing.T) {
	d := New(sample.Source{})
	a := order()
	a.Tickers = []string{sample.Half}
	a.Limit = "0.425"
	r := d.Review(t.Context(), a)
	contains(t, r.Markdown(), "READY", "increment $0.005", "premium before fees $5.10", "Fee unknown", "Total unknown")
	if r.Fee == nil || r.Fee.UnknownReason == "" || r.Fee.DirectFee != "" || r.Fee.DirectTotal != "" ||
		r.Fee.CentFee != "" || r.Fee.CentTotal != "" {
		t.Fatalf("expected unknown fees and totals, got %+v", r.Fee)
	}
	cap := "5.10"
	a.Cap = &cap
	got := d.Draft(t.Context(), a)
	contains(t, got, Notice, "READY", "**All-in cap** $5.10", "cannot guarantee the all-in cap", "premium before fees $5.10", "Fee unknown", "Total unknown")
	a.Limit = "0.426"
	contains(t, d.Draft(t.Context(), a), "BLOCKED", "Invalid limit")
}

func TestExplicitCap(t *testing.T) {
	for c, want := range map[string]string{
		"": "BLOCKED — Invalid all-in cap", "1.91": "BLOCKED — Maximum premium exceeds",
		"1.92": "BLOCKED — Estimated whole-cent total exceeds", "2.0399": "BLOCKED — Estimated whole-cent total exceeds",
		"2.04": "READY", "999.00": "READY",
	} {
		a := order()
		a.Cap = &c
		contains(t, New(sample.Source{}).Draft(t.Context(), a), want, "cannot guarantee the all-in cap", "premium before fees $1.92", "Direct member | $0.1129")
	}
}

func TestInvalidInputs(t *testing.T) {
	for _, change := range []func(*Request){
		func(a *Request) { a.Side = "" },
		func(a *Request) { a.Side = "buy" },
		func(a *Request) { a.Limit = "0.165" },
		func(a *Request) { a.Limit = "0.16001" },
		func(a *Request) { a.Limit = "1e-2" },
		func(a *Request) { a.Limit = "1" },
		func(a *Request) { a.Limit = "0" },
		func(a *Request) { a.Quantity = 0 },
		func(a *Request) { a.Quantity = -1 },
		func(a *Request) { a.Quantity = MaxQuantity + 1 },
	} {
		a := order()
		change(&a)
		s := &stubSource{}
		r := New(s).Review(t.Context(), a)
		got := r.Markdown()
		if r.Status != "blocked" || r.Reason == "" || r.Fee != nil || r.MaximumPremium != "" {
			t.Fatal(r)
		}
		contains(t, got, "BLOCKED", r.Reason)
		if strings.Contains(got, "Maximum premium") || s.fees != 0 || s.markets != 1 {
			t.Fatal(a, got)
		}
	}
}

func TestInvalidTickers(t *testing.T) {
	for _, ids := range [][]string{nil, {"../portfolio"}, {sample.Red, sample.Red}, {"A", "B", "C", "D"}} {
		s := &stubSource{}
		contains(t, New(s).Draft(t.Context(), Request{Tickers: ids}), "BLOCKED")
		if s.markets != 0 {
			t.Fatal("queried invalid market")
		}
	}
}

func TestUnverifiableMarket(t *testing.T) {
	for name, edit := range map[string]func(*kalshi.Market){
		"wrong ticker":   func(m *kalshi.Market) { m.Ticker = sample.Blue },
		"wrong event":    func(m *kalshi.Market) { m.Event = "DEMO-OTHER" },
		"closed":         func(m *kalshi.Market) { m.Status = "closed" },
		"inactive":       func(m *kalshi.Market) { m.Status = "inactive" },
		"past close":     func(m *kalshi.Market) { m.Close = m.Open.Add(time.Hour) },
		"future":         func(m *kalshi.Market) { m.Open = m.Close.Add(-time.Hour) },
		"scalar":         func(m *kalshi.Market) { m.Kind = "scalar" },
		"invalid grid":   func(m *kalshi.Market) { m.Ranges[1].Step = "0" },
		"missing grid":   func(m *kalshi.Market) { m.Ranges = nil },
		"missing rules":  func(m *kalshi.Market) { m.Rules = "" },
		"missing bounds": func(m *kalshi.Market) { m.Bounds = "" },
	} {
		t.Run(name, func(t *testing.T) {
			s := &stubSource{change: edit}
			r := New(s).Review(t.Context(), order())
			got := r.Markdown()
			if r.Status != "blocked" || r.Reason == "" || r.Fee != nil || r.MaximumPremium != "" {
				t.Fatal(r)
			}
			contains(t, got, "BLOCKED", r.Reason)
			if s.fees != 0 || strings.Contains(got, "premium") {
				t.Fatal(got)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	for err, reason := range map[error]string{
		context.DeadlineExceeded: "timed out",
		kalshi.ErrStale:          "stale or undated",
		kalshi.ErrAuth:           "authentication failed",
		kalshi.ErrLimited:        "rate limit",
		errors.New("sensitive"):  "could not be verified",
	} {
		got := New(&stubSource{marketErr: err}).Draft(t.Context(), order())
		contains(t, got, "BLOCKED", reason)
		if strings.Contains(got, "sensitive") {
			t.Fatal(got)
		}
	}
	for _, err := range []error{kalshi.ErrLimited, kalshi.ErrAuth, context.DeadlineExceeded} {
		contains(t, New(&stubSource{feeErr: err}).Draft(t.Context(), order()), "READY", "Fees are extra", "Fee unknown", "Total unknown", "premium before fees $1.92")
	}
}

func TestCancellationDuringFeeLookup(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := New(&stubSource{afterFees: cancel}).Review(ctx, order())
	if r.Status != "blocked" || r.Fee != nil || r.MaximumPremium != "" {
		t.Fatalf("caller cancellation ignored: %+v", r)
	}
}

func TestCloseDuringFeeLookup(t *testing.T) {
	now := time.Date(2099, 12, 31, 23, 59, 59, 0, time.UTC)
	d := New(&stubSource{afterFees: func() { now = now.Add(time.Second) }})
	d.now = func() time.Time { return now }
	r := d.Review(t.Context(), order())
	if r.Status != "blocked" || r.Fee != nil || r.MaximumPremium != "" {
		t.Fatal(r)
	}
	contains(t, r.Markdown(), "BLOCKED", "Verification expired", r.Reason)
}

func TestUnknownModel(t *testing.T) {
	for _, fee := range []kalshi.FeeSchedule{{Model: "flat", Multiplier: "1"}, {Model: "quadratic", Multiplier: "0.5"}, {}} {
		got := estimate(fee, 1600, 12)
		if got.UnknownReason == "" || got.DirectFee != "" || got.CentFee != "" {
			t.Fatalf("expected unknown fee, got %+v", got)
		}
	}
}
