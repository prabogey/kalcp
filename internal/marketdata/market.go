package marketdata

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/present"
)

// MarketSource has no fee or order operations.
type MarketSource interface {
	Market(context.Context, string) (kalshi.Market, error)
}

type MarketRequest struct {
	Ticker string `json:"ticker" jsonschema:"Exact market ticker from search_markets"`
}

type MarketResult struct {
	Market      kalshi.Market `json:"market"`
	EventURL    string        `json:"event_url,omitempty"`
	RetrievedAt time.Time     `json:"retrieved_at"`
}

// Details returns the terms even when trading has ended.
func Details(ctx context.Context, source MarketSource, req MarketRequest) (MarketResult, error) {
	m, at, err := readMarket(ctx, source, req.Ticker)
	if err != nil {
		return MarketResult{}, err
	}
	m.Prices = nil
	return MarketResult{Market: m, EventURL: "https://kalshi.com/events/" + strings.ToLower(m.Event), RetrievedAt: at}, nil
}

// readFailure returns only known safe errors. Upstream errors can include
// sensitive request details, even when wrapping an otherwise safe sentinel.
func readFailure(err error, fallback string) error {
	for _, safe := range []error{kalshi.ErrStale, kalshi.ErrAuth, kalshi.ErrLimited, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, safe) {
			return safe
		}
	}
	return errors.New(fallback)
}

func readMarket(ctx context.Context, source MarketSource, ticker string) (kalshi.Market, time.Time, error) {
	if !kalshi.ValidTicker(ticker) {
		return kalshi.Market{}, time.Time{}, errors.New("supply one exact market ticker")
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	m, err := source.Market(ctx, ticker)
	at := time.Now().UTC()
	switch {
	case ctx.Err() != nil:
		err = ctx.Err()
	case err != nil || !m.Matches(ticker):
		err = readFailure(err, "could not verify the market, check the ticker and retry")
	case m.Status == "" || m.Open.IsZero() || !m.Close.After(m.Open) || strings.TrimSpace(m.Title+m.Yes) == "":
		err = errors.New("incomplete market details")
	default:
		return m, at, nil
	}
	return kalshi.Market{}, time.Time{}, err
}

func checkActive(m kalshi.Market, now time.Time) error {
	if price, ok := priceUnits(m.Notional); !ok || price != unit || m.Kind != "binary" || m.Bounds != "default" {
		return errors.New("prices require a standard $1 binary market")
	}
	if m.Status != "active" || m.Result != "" || now.Before(m.Open) || !now.Before(m.Close) {
		return errors.New("market is inactive or outside its trading window, use get_market for details")
	}
	return nil
}

func (r MarketResult) Markdown() string {
	m := r.Market
	var b strings.Builder
	title := m.Title
	if title == "" {
		title = m.Yes
	}
	fmt.Fprintf(&b, "### %s\n\n`%s` · %s", present.Text(title), m.Ticker, present.Text(m.Status))
	if m.Result != "" {
		fmt.Fprintf(&b, " · Result %s", present.Text(m.Result))
	}
	if m.Yes != "" {
		fmt.Fprintf(&b, "\n\n**YES** %s", present.Text(m.Yes))
	}
	if m.No != "" && m.No != m.Yes {
		fmt.Fprintf(&b, " · **NO** %s", present.Text(m.No))
	}
	fmt.Fprintf(&b, "\n\nOpens %s · Scheduled close %s", m.Open.UTC().Format(time.RFC3339), m.Close.UTC().Format(time.RFC3339))
	if m.CanCloseEarly {
		b.WriteString(" · May close early")
	}
	if m.Early != "" {
		fmt.Fprintf(&b, "\n\n**Early close** %s", present.Text(m.Early))
	}
	b.WriteString("\n\n**Settlement rules**\n\n")
	if m.Rules == "" {
		b.WriteString("Primary rules unavailable.")
	} else {
		b.WriteString(present.Text(m.Rules))
	}
	if m.Secondary != "" {
		fmt.Fprintf(&b, "\n\n%s", present.Text(m.Secondary))
	}
	if len(m.Ranges) > 0 {
		b.WriteString("\n\n**Price bands (USD)**")
		for _, band := range m.Ranges {
			fmt.Fprintf(&b, "\n- %s–%s · Step %s", present.Text(band.Start), present.Text(band.End), present.Text(band.Step))
		}
	}
	b.WriteString("\n\n")
	if r.EventURL != "" {
		fmt.Fprintf(&b, "[View event on Kalshi](%s) · ", r.EventURL)
	}
	fmt.Fprintf(&b, "Retrieved %s · Status may be delayed.", r.RetrievedAt.Format(time.RFC3339))
	return b.String()
}
