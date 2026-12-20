package kalshi

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Band describes a range of allowed prices in fixed-point dollars.
type Band struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Step  string `json:"step"`
}

// Market omits quote fields because the API provides no trustworthy quote timestamp.
type Market struct {
	Ticker        string    `json:"ticker"`
	Event         string    `json:"event_ticker"`
	Kind          string    `json:"market_type"`
	Notional      string    `json:"notional_value_dollars"`
	Bounds        string    `json:"settlement_bounds_type"`
	Title         string    `json:"title"`
	Yes           string    `json:"yes_sub_title"`
	No            string    `json:"no_sub_title"`
	Rules         string    `json:"rules_primary"`
	Secondary     string    `json:"rules_secondary"`
	Early         string    `json:"early_close_condition"`
	CanCloseEarly bool      `json:"can_close_early"`
	Status        string    `json:"status"`
	Result        string    `json:"result"`
	Open          time.Time `json:"open_time"`
	Close         time.Time `json:"close_time"`
	Ranges        []Band    `json:"price_ranges"`
}

// ValidTicker restricts input to one path segment.
func ValidTicker(id string) bool { return identifier.MatchString(id) }

// Matches checks both the exact contract and its parent event.
func (m Market) Matches(id string) bool {
	return m.Ticker == id && ValidTicker(m.Event) && strings.HasPrefix(id, m.Event+"-")
}

// Market rejects a mismatched ticker or parent event before returning data.
func (x *Client) Market(ctx context.Context, ticker string) (Market, error) {
	var data struct {
		Market Market `json:"market"`
	}
	if err := x.get(ctx, "markets", ticker, &data); err != nil {
		return Market{}, err
	}
	m := data.Market
	if !m.Matches(ticker) {
		return Market{}, errors.New("market identity mismatch")
	}
	return m, nil
}
