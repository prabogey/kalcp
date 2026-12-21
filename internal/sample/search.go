package sample

import (
	"context"

	"github.com/prabogey/kalcp/internal/kalshi"
)

// Events exposes the same fictional contracts as Market in one page.
func (s Source) Events(ctx context.Context, series, cursor string) (kalshi.EventPage, error) {
	var page kalshi.EventPage
	if cursor != "" || (series != "" && series != "DEMO") {
		return page, nil
	}
	for _, ids := range [][]string{{Red, Blue}, {Half}} {
		event := kalshi.SearchEvent{Series: "DEMO"}
		for _, id := range ids {
			m, err := s.Market(ctx, id)
			if err != nil {
				return kalshi.EventPage{}, err
			}
			event.Ticker, event.Title = m.Event, m.Title
			event.Markets = append(event.Markets, m)
		}
		page.Events = append(page.Events, event)
	}
	return page, nil
}
