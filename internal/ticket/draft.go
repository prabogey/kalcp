// Package ticket validates exact buy limits and formats drafts for manual entry.
package ticket

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/marketdata"
)

const (
	Notice        = "Draft only. No order placed."
	MaxCandidates = 3
	MaxQuantity   = 1_000_000
)

// Request contains only the user's terms. Multiple tickers select comparison mode.
type Request struct {
	Tickers       []string `json:"tickers" jsonschema:"One exact market ticker or 2-3 competing candidates for comparison"`
	Side          string   `json:"side,omitempty" jsonschema:"Explicit buy side yes or no"`
	Limit         string   `json:"limit,omitempty" jsonschema:"Explicit limit per contract in dollars such as 0.425. Omit to use the selected side's current snapshot ask."`
	Quantity      int64    `json:"quantity,omitempty" jsonschema:"Exact whole shares or contracts from 1 to 1000000. Omit when using premium_budget."`
	PremiumBudget *string  `json:"premium_budget,omitempty" jsonschema:"Dollar amount for contracts before fees, as a decimal string. Use for $20 worth. Omit quantity."`
	Cap           *string  `json:"all_in_cap,omitempty" jsonschema:"Explicit hard total including fees as a decimal dollar string. Preserve across revisions. Omit for ordinary dollar budgets."`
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

// Review resolves price and size from one verified market before estimating fees.
func (d *Drafter) Review(parent context.Context, a Request) Result {
	ctx, cancel := context.WithTimeout(parent, 6*time.Second)
	defer cancel()
	r := initialResult(a)
	markets, problem := d.resolve(ctx, a.Tickers)
	if problem != "" {
		return r.blocked(problem)
	}
	if ctx.Err() != nil {
		return r.blocked("Verification expired. Recheck the market.")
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
	if r.Side == "" {
		return r.blocked("Specify yes or no.")
	}
	if (a.PremiumBudget == nil && r.Quantity == 0) || (a.PremiumBudget != nil && a.Quantity != 0) {
		return r.blocked("Specify either 1–1000000 whole contracts or a premium budget.")
	}
	p := dollars(a.Limit)
	if a.Limit == "" {
		p = dollars(marketdata.SnapshotAsk(m.Prices, r.Side))
		if p <= 0 {
			return r.blocked("No usable " + strings.ToUpper(r.Side) + " ask. Supply a limit or refresh the market.")
		}
		r.Limit = amount(p)
		r.AskNotice = "Limit from the " + strings.ToUpper(r.Side) + " snapshot ask. Prices may be delayed and the full quantity may not fill."
	}
	step := tick(m, p, a.Side)
	if step == 0 {
		return r.blocked("Invalid limit or unverified price grid. Choose an allowed limit strictly between $0 and $1.")
	}
	if a.PremiumBudget != nil {
		budget := dollars(*a.PremiumBudget)
		switch {
		case budget <= 0:
			return r.blocked("Provide a positive dollar amount for the premium budget.")
		case budget < p:
			return r.blocked("The budget cannot cover one contract at $" + amount(p) + " before fees.")
		case budget/p > MaxQuantity:
			return r.blocked("The budget buys more than 1000000 contracts. Specify a smaller budget or quantity.")
		}
		r.Quantity = budget / p
		r.Unallocated = amount(budget % p)
	}

	premium := r.Quantity * p
	schedule, err := d.source.Fees(ctx, m.Event)
	// Only fee lookup is optional. Still honor caller cancellation and market close.
	if parent.Err() != nil || !active(m, d.now()) {
		return r.blocked("Verification expired. Recheck the market.")
	}
	r.Increment, r.MaximumPremium = amount(step), amount(premium)
	r.FeeNotice = "Fees are extra and may vary. Check the final total on Kalshi."
	if err != nil || ctx.Err() != nil {
		r.Fee = &Fee{UnknownReason: "Could not verify event or series fees."}
		if errors.Is(err, kalshi.ErrAuth) || errors.Is(err, kalshi.ErrLimited) {
			r.Fee.UnknownReason = lookupFailure(m.Ticker, err)
		}
	} else {
		r.Fee = estimate(schedule, p, r.Quantity)
	}
	if a.Cap != nil {
		r.FeeNotice = "Fees may vary. This draft cannot guarantee the all-in cap. Check the final total on Kalshi."
		if reason := capReason(*a.Cap, premium, r.Fee); reason != "" {
			return r.blocked(reason)
		}
	}
	r.Status = "ready"
	r.IfWon = winningSettlement(r.Side, r.Quantity, r.Fee)
	return r
}

// resolve has verified a $1 binary payoff. Each total already includes its fee.
func winningSettlement(side string, quantity int64, fee *Fee) *Settlement {
	payout := quantity * unit
	w := &Settlement{
		Assumption:      "Assumes all contracts fill at the limit and " + strings.ToUpper(side) + " wins at $1 per contract.",
		PotentialPayout: amount(payout),
	}
	if fee != nil && fee.UnknownReason == "" {
		w.DirectNetProfit = netProfit(payout, fee.DirectTotal)
		w.CentNetProfit = netProfit(payout, fee.CentTotal)
	}
	return w
}

func netProfit(payout int64, total string) string {
	cost := dollars(total)
	if cost < 0 {
		return ""
	}
	if cost > payout {
		return "-" + amount(cost-payout)
	}
	return amount(payout - cost)
}

func capReason(cap string, premium int64, fee *Fee) string {
	budget := dollars(cap)
	switch {
	case budget < 0:
		return "Invalid all-in cap. Provide a nonnegative dollar amount."
	case budget < premium:
		return "Maximum premium exceeds all-in cap $" + amount(budget) + "."
	case fee.CentTotal != "" && dollars(fee.CentTotal) > budget:
		return "Estimated whole-cent total exceeds all-in cap $" + amount(budget) + "."
	default:
		return ""
	}
}
