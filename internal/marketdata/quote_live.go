package marketdata

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
)

type tickerSource interface {
	Signed() bool
	Ticker(context.Context, string) (kalshi.TickerUpdate, error)
}

func liveQuote(ctx context.Context, source MarketSource, ticker string) (QuoteResult, error) {
	feed, ok := source.(tickerSource)
	if !ok || !feed.Signed() {
		return QuoteResult{}, errors.New("live quotes require connected read access, omit live for a potentially delayed snapshot")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	m, at, err := readMarket(ctx, source, ticker)
	if err != nil {
		return QuoteResult{}, err
	}
	if err := checkActive(m, at); err != nil {
		return QuoteResult{}, err
	}
	u, err := feed.Ticker(ctx, ticker)
	switch {
	case errors.Is(err, kalshi.ErrAuth):
		return QuoteResult{}, kalshi.ErrAuth
	case errors.Is(err, kalshi.ErrLimited):
		return QuoteResult{}, kalshi.ErrLimited
	case errors.Is(err, kalshi.ErrStale):
		return QuoteResult{}, kalshi.ErrStale
	case errors.Is(err, context.Canceled):
		return QuoteResult{}, context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return QuoteResult{}, errors.New("no ticker update arrived in time, retry or omit live for a potentially delayed snapshot")
	case err != nil || u.Ticker != ticker:
		return QuoteResult{}, errors.New("could not verify a live ticker update")
	}

	// The ticker channel has no trading status. A market may close early
	// while we wait. Recheck its terms without copying any REST prices.
	current, checked, err := readMarket(ctx, source, ticker)
	if err != nil {
		return QuoteResult{}, err
	}
	if err := checkActive(current, checked); err != nil {
		return QuoteResult{}, err
	}
	if current.Event != m.Event || u.UpdatedAt.Before(current.Open) || u.UpdatedAt.After(u.ReceivedAt) ||
		u.ReceivedAt.After(checked) || checked.Sub(u.UpdatedAt) > 5*time.Second {
		return QuoteResult{}, kalshi.ErrStale
	}
	p := u.Prices
	// The ticker channel publishes only YES. Complement the opposite offer
	// using the same update, omitting any empty side.
	p.NoBid = complementOffer(p.YesAsk, p.YesAskSize)
	p.NoAsk = complementOffer(p.YesBid, p.YesBidSize)
	r, err := makeQuote(current, p, u.ReceivedAt)
	if err != nil {
		return QuoteResult{}, err
	}
	r.Source = "ticker"
	r.ExchangeUpdatedAt = &u.UpdatedAt
	r.Notice = "Kalshi batches ticker changes about once a second. Prices may have changed."
	return r, nil
}

func complementOffer(price, size string) string {
	value := offer(price, size)
	if value == 0 {
		return ""
	}
	return fmt.Sprintf("0.%04d", unit-value)
}
