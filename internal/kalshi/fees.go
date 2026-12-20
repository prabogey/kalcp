package kalshi

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// FeeSchedule describes the applicable model, without any account assumptions.
type FeeSchedule struct {
	Model      string
	Multiplier json.Number
	Source     string
}

// Fees resolves a complete event override or falls back to the parent series.
// Missing data and partial overrides never imply a zero fee.
func (x *Client) Fees(ctx context.Context, eventID string) (FeeSchedule, error) {
	var event struct {
		Data struct {
			Ticker     string       `json:"event_ticker"`
			Series     string       `json:"series_ticker"`
			Type       *string      `json:"fee_type_override"`
			Multiplier *json.Number `json:"fee_multiplier_override"`
		} `json:"event"`
	}
	if err := x.get(ctx, "events", eventID, &event); err != nil {
		return FeeSchedule{}, err
	}
	e := event.Data
	if e.Ticker != eventID {
		return FeeSchedule{}, errors.New("event identity mismatch")
	}
	if e.Type != nil || e.Multiplier != nil {
		if e.Type == nil || e.Multiplier == nil {
			return FeeSchedule{}, errors.New("incomplete event override")
		}
		return FeeSchedule{Model: *e.Type, Multiplier: *e.Multiplier, Source: "event override"}, nil
	}
	if !strings.HasPrefix(eventID, e.Series+"-") {
		return FeeSchedule{}, errors.New("series identity mismatch")
	}

	var series struct {
		Data struct {
			Ticker     string      `json:"ticker"`
			Type       string      `json:"fee_type"`
			Multiplier json.Number `json:"fee_multiplier"`
		} `json:"series"`
	}
	if err := x.get(ctx, "series", e.Series, &series); err != nil {
		return FeeSchedule{}, err
	}
	s := series.Data
	if s.Ticker != e.Series {
		return FeeSchedule{}, errors.New("series identity mismatch")
	}
	return FeeSchedule{Model: s.Type, Multiplier: s.Multiplier, Source: "series " + e.Series}, nil
}
