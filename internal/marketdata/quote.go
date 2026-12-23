package marketdata

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/present"
)

type QuoteRequest struct {
	Ticker string `json:"ticker" jsonschema:"Exact market ticker from search_markets"`
	Live   bool   `json:"live,omitempty" jsonschema:"Require a timestamped update instead of a potentially delayed snapshot"`
}

type QuoteResult struct {
	Ticker            string        `json:"ticker"`
	Event             string        `json:"event_ticker"`
	Title             string        `json:"title"`
	Yes               string        `json:"yes_sub_title"`
	Prices            kalshi.Prices `json:"prices"`
	YesImpliedPercent string        `json:"yes_ask_implied_percent,omitempty"`
	YesAmericanOdds   string        `json:"yes_ask_american_odds_before_fees,omitempty"`
	Source            string        `json:"source"`
	RetrievedAt       time.Time     `json:"retrieved_at"`
	ExchangeUpdatedAt *time.Time    `json:"exchange_updated_at,omitempty"`
	Notice            string        `json:"notice"`
}

// Quote never uses the last trade, a bid or a user limit as a substitute ask.
func Quote(ctx context.Context, source MarketSource, req QuoteRequest) (QuoteResult, error) {
	if req.Live {
		return liveQuote(ctx, source, req.Ticker)
	}
	m, at, err := readMarket(ctx, source, req.Ticker)
	if err != nil {
		return QuoteResult{}, err
	}
	if err := checkActive(m, at); err != nil {
		return QuoteResult{}, err
	}
	if m.Prices == nil {
		return QuoteResult{}, errors.New("unreadable market prices")
	}
	return makeQuote(m, *m.Prices, at)
}

// SnapshotAsk uses the same checks as get_quote, without a second market read.
// The NO ask shares depth with the YES bid. Never substitute a bid or last trade.
func SnapshotAsk(prices *kalshi.Prices, side string) string {
	if prices == nil || validatePrices(*prices) != nil {
		return ""
	}
	switch side {
	case "yes":
		if offer(prices.YesAsk, prices.YesAskSize) > 0 {
			return prices.YesAsk
		}
	case "no":
		if offer(prices.NoAsk, prices.YesBidSize) > 0 {
			return prices.NoAsk
		}
	}
	return ""
}

func validatePrices(prices kalshi.Prices) error {
	for _, raw := range []string{prices.YesBid, prices.YesAsk, prices.NoBid, prices.NoAsk, prices.Last} {
		if _, ok := priceUnits(raw); raw != "" && !ok {
			return errors.New("invalid market price")
		}
	}
	for _, raw := range []string{prices.YesBidSize, prices.YesAskSize} {
		if raw != "" && !validSize(raw) {
			return errors.New("invalid market size")
		}
	}
	yb, ya := offer(prices.YesBid, prices.YesBidSize), offer(prices.YesAsk, prices.YesAskSize)
	nb, na := offer(prices.NoBid, prices.YesAskSize), offer(prices.NoAsk, prices.YesBidSize)
	if (ya > 0 && yb > ya) || (na > 0 && nb > na) ||
		(ya > 0 && nb > 0 && ya+nb != unit) || (na > 0 && yb > 0 && na+yb != unit) ||
		yb+nb > unit || (ya > 0 && na > 0 && ya+na < unit) {
		return errors.New("inconsistent bid and ask prices, request a fresh quote")
	}
	return nil
}

func makeQuote(m kalshi.Market, prices kalshi.Prices, at time.Time) (QuoteResult, error) {
	if err := validatePrices(prices); err != nil {
		return QuoteResult{}, err
	}
	ya := offer(prices.YesAsk, prices.YesAskSize)
	r := QuoteResult{
		Ticker: m.Ticker, Event: m.Event, Title: m.Title, Yes: m.Yes, Prices: prices,
		Source: "snapshot", RetrievedAt: at,
		Notice: "Prices and sizes may be delayed. Exchange quote time unavailable.",
	}
	if ya > 0 {
		r.YesImpliedPercent = hundredths(ya)
		// American odds quote profit on 100 below 50%, and the stake
		// needed for 100 profit above 50%. Round to nearest, ties away.
		sign, n, d := "+", unit-ya, ya
		if ya > unit/2 {
			sign, n, d = "-", ya, unit-ya
		}
		r.YesAmericanOdds = sign + strconv.Itoa((100*n+d/2)/d)
	}
	return r, nil
}

const unit = 10000 // one dollar in $0.0001 increments

var (
	pricePattern = regexp.MustCompile(`^[01](\.[0-9]{1,4})?$`)
	sizePattern  = regexp.MustCompile(`^[0-9]{1,19}(\.[0-9]{1,2})?$`)
)

func priceUnits(value string) (int, bool) {
	if !pricePattern.MatchString(value) {
		return 0, false
	}
	whole, frac, _ := strings.Cut(value, ".")
	n, _ := strconv.Atoi(whole + frac + strings.Repeat("0", 4-len(frac)))
	return n, n <= unit
}

func validSize(value string) bool { return sizePattern.MatchString(value) }

// Empty sides can appear as boundary prices or as explicit zero depth.
// Preserve the exchange fields but do not present either as an offer.
func offer(price, size string) int {
	n, ok := priceUnits(price)
	if !ok || n == unit || (size != "" && strings.Trim(size, "0.") == "") {
		return 0
	}
	return n
}

// Prices and spreads use integer ten-thousandths of a dollar.
func priceDollars(units int) string { return fmt.Sprintf("%d.%04d", units/unit, units%unit) }

func hundredths(units int) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%d.%02d", units/100, units%100), "0"), ".")
}

func formatCents(units int) string { return hundredths(units) + "¢" }

// QuoteLabels keeps the rules for empty sides and sub-cent precision in Go.
// The raw exchange fields remain available even when a quote is unavailable.
type QuoteLabels struct {
	YesBid string `json:"yes_bid,omitempty"`
	YesAsk string `json:"yes_ask,omitempty"`
	NoBid  string `json:"no_bid,omitempty"`
	NoAsk  string `json:"no_ask,omitempty"`
	Last   string `json:"last,omitempty"`
}

func (r QuoteResult) Labels() QuoteLabels {
	p := r.Prices
	return QuoteLabels{
		YesBid: priceLabel(p.YesBid, p.YesBidSize), YesAsk: priceLabel(p.YesAsk, p.YesAskSize),
		NoBid: priceLabel(p.NoBid, p.YesAskSize), NoAsk: priceLabel(p.NoAsk, p.YesBidSize),
		Last: priceLabel(p.Last, ""),
	}
}

func priceLabel(price, size string) string {
	n := offer(price, size)
	if n == 0 {
		return ""
	}
	return formatCents(n)
}

func priceCell(s, size string) string {
	if s == "" {
		return "—"
	}
	if size != "" {
		s += " × " + size
	}
	return s
}

func (r QuoteResult) Markdown() string {
	var b strings.Builder
	p, labels := r.Prices, r.Labels()
	label := r.Yes
	if label == "" {
		label = r.Title
	}
	fmt.Fprintf(&b, "### %s · YES ask ", present.Text(label))
	if r.YesAmericanOdds == "" {
		b.WriteString("unavailable")
	} else {
		fmt.Fprintf(&b, "%s¢\n\n%s%% implied · **%s** American odds equivalent before fees", r.YesImpliedPercent, r.YesImpliedPercent, r.YesAmericanOdds)
	}
	fmt.Fprintf(&b, "\n\n`%s`", r.Ticker)
	if r.Title != "" && r.Title != label {
		fmt.Fprintf(&b, " · %s", present.Text(r.Title))
	}
	b.WriteString("\n\n| Side | Bid × size | Ask × size |\n| --- | ---: | ---: |\n")
	fmt.Fprintf(&b, "| YES | %s | %s |\n", priceCell(labels.YesBid, p.YesBidSize), priceCell(labels.YesAsk, p.YesAskSize))
	fmt.Fprintf(&b, "| NO | %s | %s |\n", priceCell(labels.NoBid, p.YesAskSize), priceCell(labels.NoAsk, p.YesBidSize))
	fmt.Fprintf(&b, "\nLast YES trade · %s\n\n", priceCell(labels.Last, ""))
	if r.ExchangeUpdatedAt != nil {
		fmt.Fprintf(&b, "Exchange update %s · Received %s · %s", r.ExchangeUpdatedAt.Format(time.RFC3339Nano), r.RetrievedAt.Format(time.RFC3339Nano), r.Notice)
	} else {
		fmt.Fprintf(&b, "Snapshot retrieved %s · %s", r.RetrievedAt.Format(time.RFC3339), r.Notice)
	}
	return b.String()
}
