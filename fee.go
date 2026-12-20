package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Current event overrides take priority. Unknown schedules never imply zero.
func (x exchange) estimate(ctx context.Context, m market, p, quantity int64) (string, error) {
	const unknown = "Fee unknown — "
	var event struct {
		Data struct {
			Ticker     string       `json:"event_ticker"`
			Series     string       `json:"series_ticker"`
			Type       *string      `json:"fee_type_override"`
			Multiplier *json.Number `json:"fee_multiplier_override"`
		} `json:"event"`
	}
	if err := x.get(ctx, "events", m.Event, &event); err != nil || event.Data.Ticker != m.Event {
		return unknown + "could not verify event overrides.", err
	}
	e := event.Data
	var model string
	var multiplier json.Number
	source := "event override"
	if e.Type != nil || e.Multiplier != nil {
		if e.Type == nil || e.Multiplier == nil {
			return unknown + "incomplete event override.", nil
		}
		model, multiplier = *e.Type, *e.Multiplier
	} else {
		var series struct {
			Data struct {
				Ticker     string      `json:"ticker"`
				Type       string      `json:"fee_type"`
				Multiplier json.Number `json:"fee_multiplier"`
			} `json:"series"`
		}
		if !strings.HasPrefix(m.Event, e.Series+"-") {
			return unknown + "unverified series.", nil
		}
		if err := x.get(ctx, "series", e.Series, &series); err != nil || series.Data.Ticker != e.Series {
			return unknown + "could not verify series fees.", err
		}
		model, multiplier = series.Data.Type, series.Data.Multiplier
		source = "series " + e.Series
	}
	if (model != "quadratic" && model != "quadratic_with_maker_fees") || dollars(multiplier.String()) != unit {
		return unknown + "unsupported fee type or multiplier.", nil
	}

	// 0.07 * quantity * P * (1-P), expressed in $0.0001. For a single
	// whole-quantity fill, cost is already aligned to that grid. Ceiling
	// first at $0.000001 then at $0.0001 equals a single ceiling here.
	denom := 100 * unit
	fee := (7*quantity*p*(unit-p) + denom - 1) / denom
	premium := p * quantity
	centTotal := (premium + fee + 99) / 100 * 100
	return fmt.Sprintf("Estimated fee %s (direct member), estimated total %s. At whole-cent balance precision, fee %s and total %s.\nAssumes one taker fill at the limit, %s %s, M=1, 7%% × quantity × P × (1−P). Excludes broker fees. Maker and split fills may differ.",
		money(fee), money(premium+fee), money(centTotal-premium), money(centTotal), source, model), nil
}
