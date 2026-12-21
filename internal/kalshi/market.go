package kalshi

import (
	"context"
	"encoding/json"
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

// Prices preserves the exchange's fixed-point strings. Missing fields stay
// empty so a missing bid can be distinguished from a reported "0.0000".
type Prices struct {
	YesBid     string `json:"yes_bid_dollars,omitempty"`
	YesAsk     string `json:"yes_ask_dollars,omitempty"`
	NoBid      string `json:"no_bid_dollars,omitempty"`
	NoAsk      string `json:"no_ask_dollars,omitempty"`
	YesBidSize string `json:"yes_bid_size_fp,omitempty"`
	YesAskSize string `json:"yes_ask_size_fp,omitempty"`
	Last       string `json:"last_price_dollars,omitempty"`
}

// Market holds contract metadata. Only get_quote consumes the separate prices.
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
	Prices        *Prices   `json:"-"`
}

// ValidTicker restricts input to one path segment.
func ValidTicker(id string) bool { return identifier.MatchString(id) }

// Matches checks both the exact contract and its parent event.
func (m Market) Matches(id string) bool {
	return m.Ticker == id && ValidTicker(m.Event) && len(id) > len(m.Event)+1 && strings.HasPrefix(id, m.Event+"-")
}

// Market rejects a mismatched ticker or parent event before returning data.
func (x *Client) Market(ctx context.Context, ticker string) (Market, error) {
	var data struct {
		Market json.RawMessage `json:"market"`
	}
	if err := x.get(ctx, "markets", ticker, &data); err != nil {
		return Market{}, err
	}
	var m Market
	if err := json.Unmarshal(data.Market, &m); err != nil {
		return Market{}, err
	}
	if !m.Matches(ticker) {
		return Market{}, errors.New("market identity mismatch")
	}
	// A malformed quote must not prevent independent contract checks or drafts.
	var prices Prices
	if err := json.Unmarshal(data.Market, &prices); err == nil {
		m.Prices = &prices
	}
	return m, nil
}
