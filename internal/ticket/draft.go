// Package ticket validates exact buy limits and formats drafts for manual entry.
package ticket

import (
	"context"
	"errors"
	"fmt"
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
	Limit    string   `json:"limit,omitempty" jsonschema:"User limit per contract in dollars as a decimal string such as 0.425"`
	Quantity int64    `json:"quantity,omitempty" jsonschema:"Positive whole contracts up to 1000000"`
	Cap      *string  `json:"all_in_cap,omitempty" jsonschema:"User's hard all-in dollar cap as a decimal string. Omit only if none."`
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

func blocked(reason string) string { return Notice + "\nBLOCKED — " + reason }

func active(m kalshi.Market, now time.Time) bool {
	return m.Status == "active" && m.Result == "" && !now.Before(m.Open) && now.Before(m.Close)
}

// resolve never selects a winner from several plausible outcomes.
func (d *Drafter) resolve(ctx context.Context, tickers []string) (kalshi.Market, string) {
	if len(tickers) < 1 || len(tickers) > MaxCandidates {
		return kalshi.Market{}, "Supply one exact market ticker or 2–3 candidates to compare."
	}
	seen := map[string]bool{}
	for _, id := range tickers {
		if !kalshi.ValidTicker(id) || seen[id] {
			return kalshi.Market{}, "Supply distinct exact market tickers."
		}
		seen[id] = true
	}
	var choices []string
	for _, id := range tickers {
		m, err := d.source.Market(ctx, id)
		if err != nil {
			return kalshi.Market{}, lookupFailure(id, err)
		}
		if !m.Matches(id) {
			return kalshi.Market{}, id + " market identity mismatch."
		}
		if m.Kind != "binary" || dollars(m.Notional) != unit || m.Bounds != "default" {
			return kalshi.Market{}, id + " is not a supported $1 binary market."
		}
		if strings.TrimSpace(m.Rules) == "" || m.Open.IsZero() || !m.Close.After(m.Open) ||
			(strings.TrimSpace(m.Yes) == "" && strings.TrimSpace(m.Title) == "") {
			return kalshi.Market{}, id + " has incomplete market metadata."
		}
		if len(tickers) == 1 {
			return m, ""
		}
		choices = append(choices, describe(m))
	}
	return kalshi.Market{}, "Which contract do you mean? Choose one exact ticker.\n" + strings.Join(choices, "\n\n")
}

func lookupFailure(id string, err error) string {
	switch {
	case errors.Is(err, kalshi.ErrAuth):
		return kalshi.ErrAuth.Error() + "."
	case errors.Is(err, kalshi.ErrLimited):
		return kalshi.ErrLimited.Error() + "."
	case errors.Is(err, kalshi.ErrStale):
		return id + " market snapshot stale or undated. Quote unavailable."
	case errors.Is(err, context.DeadlineExceeded):
		return id + " market lookup timed out."
	default:
		return id + " could not be verified. Check the ticker and retry."
	}
}

// Draft rechecks the trading window after fee reads and never uses quotes as limits.
func (d *Drafter) Draft(ctx context.Context, a Request) string {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	m, problem := d.resolve(ctx, a.Tickers)
	if problem != "" {
		return blocked(problem)
	}

	checked := d.now()
	details := fmt.Sprintf("\n%s\nMarket retrieved %s. Quote unavailable — no quote timestamp.", describe(m), checked.UTC().Format(time.RFC3339))
	if !active(m, checked) {
		return blocked("Market is outside its trading window or not active." + details)
	}
	if (a.Side != "yes" && a.Side != "no") || a.Limit == "" || a.Quantity < 1 || a.Quantity > MaxQuantity {
		return blocked("Specify yes or no, a dollar limit and 1–1000000 whole contracts." + details)
	}
	p := dollars(a.Limit)
	step := tick(m, p, a.Side)
	if step == 0 {
		return blocked("Invalid limit or unverified price grid. Choose an allowed limit strictly between $0 and $1." + details)
	}

	premium := a.Quantity * p
	schedule, err := d.source.Fees(ctx, m.Event)
	if ctx.Err() != nil || !active(m, d.now()) {
		return blocked("Verification expired. Recheck the market." + details)
	}
	fee := "Fee unknown — could not verify event or series fees."
	if err == nil {
		fee = estimate(schedule, p, a.Quantity)
	}
	ticket := fmt.Sprintf("\nBUY %s LIMIT %s each | increment %s | %d contracts\nMaximum premium before fees %s\n%s\n%s",
		strings.ToUpper(a.Side), money(p), money(step), a.Quantity, money(premium), fee, details)
	if errors.Is(err, kalshi.ErrAuth) || errors.Is(err, kalshi.ErrLimited) {
		return blocked(lookupFailure(m.Ticker, err) + ticket)
	}
	if a.Cap != nil {
		return blocked(capReason(*a.Cap, premium) + ticket)
	}
	return Notice + "\nREADY for manual review" + ticket
}

func capReason(cap string, premium int64) string {
	budget := dollars(cap)
	switch {
	case budget < 0:
		return "Invalid all-in cap. Provide a nonnegative dollar amount."
	case budget < premium:
		return "Maximum premium exceeds all-in cap " + money(budget) + "."
	default:
		return "Cannot guarantee all-in cap " + money(budget) + ". No verified fee ceiling across partial fills and future fee changes."
	}
}
