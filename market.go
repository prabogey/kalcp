package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const api = "https://external-api.kalshi.com/trade-api/v2/"
const maxResponse = 64 << 10

var identifier = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]{0,127}$`)

type band struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Step  string `json:"step"`
}

type market struct {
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
	Ranges        []band    `json:"price_ranges"`
}

type exchange struct {
	auth      *credentials
	throttle  *throttle
	transport http.RoundTripper
	now       func() time.Time
}

var stale = errors.New("stale or undated exchange response")

// Only identifiers vary. Don't follow redirects or accept URLs from callers,
// including links in exchange data.
func (x exchange) get(ctx context.Context, resource, id string, out any) error {
	var path string
	switch resource {
	case "markets", "events", "series":
		if !identifier.MatchString(id) {
			return errors.New("invalid identifier")
		}
		path = resource + "/" + id
		if resource == "events" {
			path += "?exclude_markets=true"
		}
	case "api_keys", "account/limits":
		if id != "" || x.auth == nil {
			return errConfig
		}
		path = resource
	default:
		return errors.New("unsupported resource")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api+path, nil)
	if err != nil {
		return err
	}
	if x.throttle != nil {
		if err := x.throttle.wait(ctx); err != nil {
			return err
		}
	}
	if x.auth != nil {
		if err := x.auth.sign(req, x.now()); err != nil {
			return err
		}
	}
	client := http.Client{Transport: x.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusTooManyRequests:
		if x.throttle != nil {
			x.throttle.backoff()
		}
		return errLimited
	case http.StatusUnauthorized, http.StatusForbidden:
		if x.auth != nil {
			return errAuth
		}
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return err
	}
	if len(body) > maxResponse {
		return errors.New("response too large")
	}

	// This checks snapshot age only. Neither Date nor updated_time dates a quote.
	date, err := http.ParseTime(resp.Header.Get("Date"))
	if lag := x.now().Sub(date); err != nil || lag > 30*time.Second || lag < -30*time.Second {
		return stale
	}
	if age := resp.Header.Get("Age"); age != "" {
		seconds, err := strconv.ParseUint(age, 10, 64)
		if err != nil || seconds > 30 {
			return stale
		}
	}
	return json.Unmarshal(body, out)
}

func (x exchange) lookup(ctx context.Context, ticker string) (market, error) {
	var data struct {
		Market market `json:"market"`
	}
	if err := x.get(ctx, "markets", ticker, &data); err != nil {
		return market{}, err
	}
	m := data.Market
	if m.Ticker != ticker || !identifier.MatchString(m.Event) || !strings.HasPrefix(ticker, m.Event+"-") {
		return market{}, errors.New("market identity mismatch")
	}
	if m.Kind != "binary" || dollars(m.Notional) != unit || m.Bounds != "default" {
		return market{}, errors.New("expected a standard $1 binary event contract")
	}
	if strings.TrimSpace(m.Rules) == "" || m.Open.IsZero() || !m.Close.After(m.Open) ||
		(strings.TrimSpace(m.Yes) == "" && strings.TrimSpace(m.Title) == "") {
		return market{}, errors.New("incomplete market metadata")
	}
	return m, nil
}

func (m market) active(now time.Time) bool {
	return m.Status == "active" && m.Result == "" && !now.Before(m.Open) && now.Before(m.Close)
}

// Require a complete grid. Shared boundaries must be ticks on both bands.
// For a No buy the corresponding Yes price must also be representable.
func (m market) tick(price int64, side string) int64 {
	var previous, step int64
	var complement bool
	for _, b := range m.Ranges {
		lo, hi, s := dollars(b.Start), dollars(b.End), dollars(b.Step)
		if lo != previous || hi <= lo || hi > unit || s <= 0 || (hi-lo)%s != 0 {
			return 0
		}
		onGrid := func(p int64) bool { return p >= lo && p <= hi && (p-lo)%s == 0 }
		if onGrid(price) {
			step = s
		}
		if onGrid(unit - price) {
			complement = true
		}
		previous = hi
	}
	if previous != unit || price <= 0 || price >= unit || (side == "no" && !complement) {
		return 0
	}
	return step
}
