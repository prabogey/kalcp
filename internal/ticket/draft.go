// Package ticket validates exact buy limits and formats drafts for manual entry.
package ticket

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
)

const (
	Notice        = "Draft only. No order placed."
	MaxCandidates = 3
	MaxQuantity   = 1_000_000
)

// Request contains only the user's terms. Multiple tickers select comparison mode.
type Request struct {
	Tickers  []string `json:"tickers" jsonschema:"One exact market ticker or 2-3 competing candidates for comparison"`
	Side     string   `json:"side,omitempty" jsonschema:"Explicit buy side yes or no"`
	Limit    string   `json:"limit,omitempty" jsonschema:"User-supplied or confirmed limit per contract in dollars as a decimal string such as 0.425. Never infer from a quote."`
	Quantity int64    `json:"quantity,omitempty" jsonschema:"User-supplied or confirmed whole contracts from 1 to 1000000. Keep explicit quantities unchanged."`
	Cap      *string  `json:"all_in_cap,omitempty" jsonschema:"Explicit hard total including fees as a decimal dollar string. Preserve across revisions. Omit for ordinary dollar budgets."`
}

// Source is the read-only boundary. The production adapter verifies identifiers.
type Source interface {
	Market(context.Context, string) (kalshi.Market, error)
	Fees(context.Context, string) (kalshi.FeeSchedule, error)
}

// Drafter resolves and validates a fresh market on every request.
type Drafter struct {
	source Source
	now    func() time.Time
}

// New binds a drafter to its market data source.
func New(source Source) *Drafter { return &Drafter{source: source, now: time.Now} }

func active(m kalshi.Market, now time.Time) bool {
	return m.Status == "active" && m.Result == "" && !now.Before(m.Open) && now.Before(m.Close)
}

// resolve never selects a winner from several plausible outcomes.
func (d *Drafter) resolve(ctx context.Context, tickers []string) ([]kalshi.Market, string) {
	if len(tickers) < 1 || len(tickers) > MaxCandidates {
		return nil, "Supply one exact market ticker or 2–3 candidates to compare."
	}
	seen := map[string]bool{}
	for _, id := range tickers {
		if !kalshi.ValidTicker(id) || seen[id] {
			return nil, "Supply distinct exact market tickers."
		}
		seen[id] = true
	}
	var choices []kalshi.Market
	for _, id := range tickers {
		m, err := d.source.Market(ctx, id)
		if err != nil {
			return nil, lookupFailure(id, err)
		}
		if !m.Matches(id) {
			return nil, id + " market identity mismatch."
		}
		if m.Kind != "binary" || dollars(m.Notional) != unit || m.Bounds != "default" {
			return nil, id + " is not a supported $1 binary market."
		}
		if strings.TrimSpace(m.Rules) == "" || m.Open.IsZero() || !m.Close.After(m.Open) ||
			(strings.TrimSpace(m.Yes) == "" && strings.TrimSpace(m.Title) == "") {
			return nil, id + " has incomplete market metadata."
		}
		choices = append(choices, m)
	}
	return choices, ""
}

func lookupFailure(id string, err error) string {
	switch {
	case errors.Is(err, kalshi.ErrAuth):
		return kalshi.ErrAuth.Error() + "."
	case errors.Is(err, kalshi.ErrLimited):
		return kalshi.ErrLimited.Error() + "."
	case errors.Is(err, kalshi.ErrStale):
		return id + " market snapshot stale or undated. Recheck the market."
	case errors.Is(err, context.DeadlineExceeded):
		return id + " market lookup timed out."
	default:
		return id + " could not be verified. Check the ticker and retry."
	}
}

// Draft preserves the text-only interface for existing callers.
func (d *Drafter) Draft(ctx context.Context, a Request) string {
	return d.Review(ctx, a).Markdown()
}

// Review rechecks the trading window after fee reads and never uses quotes as limits.
func (d *Drafter) Review(ctx context.Context, a Request) Result {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	r := initialResult(a)
	markets, problem := d.resolve(ctx, a.Tickers)
	if problem != "" {
		return r.blocked(problem)
	}
	r.RetrievedAt = d.now().UTC()
	for _, m := range markets {
		r.Markets = append(r.Markets, contract(m))
	}
	if len(markets) != 1 {
		return r.blocked("Which contract do you mean? Choose one exact ticker.")
	}
	m := markets[0]
	if !active(m, r.RetrievedAt) {
		return r.blocked("Market is outside its trading window or not active.")
	}
	if r.Side == "" || a.Limit == "" || r.Quantity == 0 {
		return r.blocked("Specify yes or no, a dollar limit and 1–1000000 whole contracts.")
	}
	p := dollars(a.Limit)
	step := tick(m, p, a.Side)
	if step == 0 {
		return r.blocked("Invalid limit or unverified price grid. Choose an allowed limit strictly between $0 and $1.")
	}

	premium := a.Quantity * p
	schedule, err := d.source.Fees(ctx, m.Event)
	if ctx.Err() != nil || !active(m, d.now()) {
		return r.blocked("Verification expired. Recheck the market.")
	}
	r.Increment, r.MaximumPremium = amount(step), amount(premium)
	if err != nil {
		r.Fee = &Fee{UnknownReason: "Could not verify event or series fees."}
	} else {
		r.Fee = estimate(schedule, p, a.Quantity)
	}
	if errors.Is(err, kalshi.ErrAuth) || errors.Is(err, kalshi.ErrLimited) {
		return r.blocked(lookupFailure(m.Ticker, err))
	}
	if a.Cap != nil {
		return r.blocked(capReason(*a.Cap, premium))
	}
	r.Status = "ready"
	return r
}

func capReason(cap string, premium int64) string {
	budget := dollars(cap)
	switch {
	case budget < 0:
		return "Invalid all-in cap. Provide a nonnegative dollar amount."
	case budget < premium:
		return "Maximum premium exceeds all-in cap $" + amount(budget) + "."
	default:
		return "Cannot guarantee all-in cap $" + amount(budget) + ". No verified fee ceiling across partial fills and future fee changes."
	}
}
