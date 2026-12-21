package marketdata

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/present"
)

type OrderbookSource interface {
	MarketSource
	Orderbook(context.Context, string, int) (kalshi.Orderbook, error)
}

type OrderbookRequest struct {
	Ticker string `json:"ticker" jsonschema:"Exact market ticker from search_markets"`
	Depth  int    `json:"depth,omitempty" jsonschema:"Best price levels per side, from 1 to 20. Default 5."`
}

type Level struct {
	Price    string `json:"price_dollars"`
	Quantity string `json:"quantity_fp"`
}

type OrderbookResult struct {
	Ticker      string    `json:"ticker"`
	Event       string    `json:"event_ticker"`
	Title       string    `json:"title"`
	Yes         string    `json:"yes_sub_title"`
	State       string    `json:"state"`
	YesBids     []Level   `json:"yes_bids"`
	YesAsks     []Level   `json:"yes_asks"`
	NoBids      []Level   `json:"no_bids"`
	NoAsks      []Level   `json:"no_asks"`
	Spread      string    `json:"spread_dollars,omitempty"`
	RetrievedAt time.Time `json:"retrieved_at"`
	Notice      string    `json:"notice"`
}

// Orderbook verifies the contract first because even an unknown ticker can
// receive an empty book. Neither request takes an order or user credentials.
func Orderbook(ctx context.Context, src OrderbookSource, req OrderbookRequest) (OrderbookResult, error) {
	// The MCP schema rejects an explicit zero. Omitted depth defaults to five.
	if req.Depth == 0 {
		req.Depth = 5
	}
	if req.Depth < 1 || req.Depth > kalshi.MaxOrderbookDepth {
		return OrderbookResult{}, errors.New("supply an order book depth from 1 to 20")
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	m, checked, err := readMarket(ctx, src, req.Ticker)
	if err != nil {
		return OrderbookResult{}, err
	}
	if err := checkActive(m, checked); err != nil {
		return OrderbookResult{}, err
	}
	book, err := src.Orderbook(ctx, m.Ticker, req.Depth)
	at := time.Now().UTC()
	if ctx.Err() != nil {
		return OrderbookResult{}, ctx.Err()
	}
	if err != nil {
		for _, safe := range []error{kalshi.ErrStale, kalshi.ErrAuth, kalshi.ErrLimited, context.Canceled, context.DeadlineExceeded} {
			if errors.Is(err, safe) {
				return OrderbookResult{}, safe
			}
		}
		return OrderbookResult{}, errors.New("could not verify the order book, retry the lookup")
	}
	if err := checkActive(m, at); err != nil {
		return OrderbookResult{}, err
	}

	r := OrderbookResult{
		Ticker: m.Ticker, Event: m.Event, Title: m.Title, Yes: m.Yes, RetrievedAt: at,
		Notice: "Asks reflect the opposite bids. Prices and sizes may be delayed and do not guarantee a fill.",
	}
	r.YesBids, r.NoAsks, err = bookLevels(book.Yes, req.Depth)
	if err != nil {
		return OrderbookResult{}, err
	}
	r.NoBids, r.YesAsks, err = bookLevels(book.No, req.Depth)
	if err != nil {
		return OrderbookResult{}, err
	}
	switch {
	case len(r.YesBids) == 0 && len(r.NoBids) == 0:
		r.State = "empty"
	case len(r.YesBids) == 0 || len(r.NoBids) == 0:
		r.State = "one_sided"
	default:
		bid, _ := priceUnits(r.YesBids[0].Price)
		ask, _ := priceUnits(r.YesAsks[0].Price)
		if ask < bid {
			return OrderbookResult{}, errors.New("crossed order book, request a fresh snapshot")
		}
		r.State = "two_sided"
		r.Spread = bookDollars(ask - bid)
	}
	return r, nil
}

// All valid levels and spreads are strictly below $1.
func bookDollars(units int) string { return fmt.Sprintf("0.%04d", units) }

// A bid for one outcome is also an ask for the other at the complementary price.
// Sorting once by descending bid produces ascending asks with the same sizes.
func bookLevels(raw [][]string, depth int) ([]Level, []Level, error) {
	if raw == nil || len(raw) > depth {
		return nil, nil, errors.New("invalid order book depth")
	}
	prices := make([]int, 0, len(raw))
	quantities := make(map[int]string, len(raw))
	for _, pair := range raw {
		if len(pair) != 2 || !validSize(pair[1]) {
			return nil, nil, errors.New("invalid order book price or size")
		}
		price := offer(pair[0], pair[1])
		if price == 0 || quantities[price] != "" {
			return nil, nil, errors.New("invalid or duplicate order book level")
		}
		prices = append(prices, price)
		quantities[price] = pair[1]
	}
	slices.Sort(prices)
	slices.Reverse(prices)
	bids, asks := make([]Level, len(raw)), make([]Level, len(raw))
	for i, p := range prices {
		bids[i] = Level{Price: bookDollars(p), Quantity: quantities[p]}
		asks[i] = Level{Price: bookDollars(unit - p), Quantity: quantities[p]}
	}
	return bids, asks, nil
}

func bookCell(side []Level, index int) string {
	if index >= len(side) {
		return "—"
	}
	return priceCell(side[index].Price, side[index].Quantity)
}

func (r OrderbookResult) Markdown() string {
	label := r.Yes
	if label == "" {
		label = r.Title
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### %s · Order book\n\n`%s`", present.Text(label), r.Ticker)
	switch r.State {
	case "empty":
		b.WriteString("\n\nNo resting bids on either side.")
	case "one_sided":
		b.WriteString(" · One-sided book · Spread unavailable")
	default:
		spread, _ := priceUnits(r.Spread)
		fmt.Fprintf(&b, " · Spread **%s**", formatCents(spread))
	}
	if rows := max(len(r.YesBids), len(r.NoBids)); rows > 0 {
		b.WriteString("\n\nBest prices first · Price × contracts\n\n| YES bid | YES ask | NO bid | NO ask |\n| ---: | ---: | ---: | ---: |")
		for i := range rows {
			fmt.Fprintf(&b, "\n| %s | %s | %s | %s |", bookCell(r.YesBids, i), bookCell(r.YesAsks, i), bookCell(r.NoBids, i), bookCell(r.NoAsks, i))
		}
	}
	fmt.Fprintf(&b, "\n\nSnapshot retrieved %s · %s", r.RetrievedAt.Format(time.RFC3339), r.Notice)
	return b.String()
}
