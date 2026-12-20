// Package sample supplies fictional markets for tests and the offline example.
// It is excluded from the production executable.
package sample

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
)

const (
	Red  = "DEMO-RACE-RED"
	Blue = "DEMO-RACE-BLUE"
	Half = "DEMO-FAIR-RAIN"
)

//go:embed half.json
var half []byte

type Source struct{}

func (Source) Market(_ context.Context, id string) (kalshi.Market, error) {
	if id == Half {
		var m kalshi.Market
		err := json.Unmarshal(half, &m)
		return m, err
	}
	if id != Red && id != Blue {
		return kalshi.Market{}, errors.New("unknown demo market")
	}
	team := "Red"
	if id == Blue {
		team = "Blue"
	}
	return kalshi.Market{
		Ticker: id, Event: "DEMO-RACE", Kind: "binary", Notional: "1.0000", Bounds: "default",
		Title: "Which team wins the fictional relay?", Yes: team, No: team,
		Status: "active", Open: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), Close: time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC),
		Rules: "Resolves Yes if the " + team + " team finishes first.", Secondary: "A tie resolves No.",
		Ranges: []kalshi.Band{
			{Start: "0.0000", End: "0.1000", Step: "0.0010"},
			{Start: "0.1000", End: "0.9000", Step: "0.0100"},
			{Start: "0.9000", End: "1.0000", Step: "0.0010"},
		},
	}, nil
}

func (Source) Fees(_ context.Context, eventID string) (kalshi.FeeSchedule, error) {
	if eventID != "DEMO-RACE" {
		return kalshi.FeeSchedule{}, errors.New("fees unavailable")
	}
	return kalshi.FeeSchedule{Model: "quadratic", Multiplier: "1", Source: "example series"}, nil
}
