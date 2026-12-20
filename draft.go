package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type request struct {
	Tickers  []string `json:"tickers" jsonschema:"One exact market ticker or 2-3 competing candidates for comparison"`
	Side     string   `json:"side,omitempty" jsonschema:"Explicit buy side yes or no"`
	Limit    string   `json:"limit,omitempty" jsonschema:"User limit per contract in dollars as a decimal string such as 0.425"`
	Quantity int64    `json:"quantity,omitempty" jsonschema:"Positive whole contracts up to 1000000"`
	Cap      *string  `json:"all_in_cap,omitempty" jsonschema:"User's hard all-in dollar cap as a decimal string. Omit only if none."`
}

const unit int64 = 10000
const notice = "Draft only. No order placed."

var decimal = regexp.MustCompile(`^[0-9]{1,10}(\.[0-9]{1,4})?$`)

// Parse nonnegative dollar strings into units of $0.0001. Never round.
func dollars(s string) int64 {
	if !decimal.MatchString(s) {
		return -1
	}
	whole, frac, _ := strings.Cut(s, ".")
	v, _ := strconv.ParseInt(whole+frac+strings.Repeat("0", 4-len(frac)), 10, 64)
	return v
}

func money(v int64) string {
	if v%100 == 0 {
		return fmt.Sprintf("$%d.%02d", v/unit, v%unit/100)
	}
	return strings.TrimSuffix(fmt.Sprintf("$%d.%04d", v/unit, v%unit), "0")
}

func describe(m market) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s | %s", m.Ticker, m.Title)
	if m.Yes == m.No && m.Yes != "" {
		fmt.Fprintf(&b, " | %s", m.Yes)
	} else if m.Yes != "" || m.No != "" {
		fmt.Fprintf(&b, " | Yes %q | No %q", m.Yes, m.No)
	}
	fmt.Fprintf(&b, "\n%s | scheduled close %s", m.Status, m.Close.UTC().Format(time.RFC3339))
	if m.CanCloseEarly {
		b.WriteString(" | may close early")
	}
	fmt.Fprintf(&b, "\nRules — %s", m.Rules)
	if m.Secondary != "" {
		fmt.Fprintf(&b, "\n%s", m.Secondary)
	}
	if m.Early != "" {
		fmt.Fprintf(&b, "\nEarly close — %s", m.Early)
	}
	b.WriteString("\nPrice bands (USD)")
	for _, r := range m.Ranges {
		fmt.Fprintf(&b, " [%s–%s step %s]", r.Start, r.End, r.Step)
	}
	fmt.Fprintf(&b, "\nhttps://kalshi.com/events/%s (event only, select the ticker and enter manually)", strings.ToLower(m.Event))
	return b.String()
}

func (x exchange) draft(ctx context.Context, a request) string {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	block := func(reason string) string { return notice + "\nBLOCKED — " + reason }
	if len(a.Tickers) < 1 || len(a.Tickers) > 3 {
		return block("Supply one exact market ticker or 2–3 candidates to compare.")
	}
	seen := map[string]bool{}
	for _, id := range a.Tickers {
		if !identifier.MatchString(id) || seen[id] {
			return block("Supply distinct exact market tickers.")
		}
		seen[id] = true
	}
	var descriptions []string
	var m market
	for _, id := range a.Tickers {
		var err error
		m, err = x.lookup(ctx, id)
		if err != nil {
			switch {
			case err == errAuth || err == errLimited:
				return block(err.Error() + ".")
			case errors.Is(err, stale):
				return block(id + " market snapshot stale or undated. Quote unavailable.")
			case errors.Is(err, context.DeadlineExceeded):
				return block(id + " market lookup timed out.")
			default:
				return block(id + " could not be verified. Check the ticker and retry.")
			}
		}
		descriptions = append(descriptions, describe(m))
	}
	if len(descriptions) > 1 {
		return block("Which contract do you mean? Choose one exact ticker.\n" + strings.Join(descriptions, "\n\n"))
	}
	checked := x.now()
	details := fmt.Sprintf("\n%s\nMarket retrieved %s. Quote unavailable — no quote timestamp.", descriptions[0], checked.UTC().Format(time.RFC3339))
	if !m.active(checked) {
		return block("Market is outside its trading window or not active." + details)
	}
	if (a.Side != "yes" && a.Side != "no") || a.Limit == "" || a.Quantity < 1 || a.Quantity > 1_000_000 {
		return block("Specify yes or no, a dollar limit and 1–1000000 whole contracts." + details)
	}
	p := dollars(a.Limit)
	step := m.tick(p, a.Side)
	if step == 0 {
		return block("Invalid limit or unverified price grid. Choose an allowed limit strictly between $0 and $1." + details)
	}
	premium := a.Quantity * p
	fee, feeErr := x.estimate(ctx, m, p, a.Quantity)
	if ctx.Err() != nil || !m.active(x.now()) {
		return block("Verification expired. Recheck the market." + details)
	}
	ticket := fmt.Sprintf("\nBUY %s LIMIT %s each | increment %s | %d contracts\nMaximum premium before fees %s\n%s\n%s",
		strings.ToUpper(a.Side), money(p), money(step), a.Quantity, money(premium), fee, details)
	if feeErr == errAuth || feeErr == errLimited {
		return block(feeErr.Error() + "." + ticket)
	}
	if a.Cap != nil {
		budget := dollars(*a.Cap)
		switch {
		case budget < 0:
			return block("Invalid all-in cap. Provide a nonnegative dollar amount." + ticket)
		case budget < premium:
			return block("Maximum premium exceeds all-in cap " + money(budget) + "." + ticket)
		default:
			return block("Cannot guarantee all-in cap " + money(budget) + ". No verified fee ceiling across partial fills and future fee changes." + ticket)
		}
	}
	return notice + "\nREADY for manual review" + ticket
}
