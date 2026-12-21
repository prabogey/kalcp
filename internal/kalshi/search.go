package kalshi

import (
	"context"
	"errors"
	"net/url"
	"strconv"
)

const (
	eventPageSize  = 50
	maxEventBytes  = 4 << 20
	maxEventCursor = 1024
)

// EventPage holds an open event listing with its opaque continuation token.
type EventPage struct {
	Events []SearchEvent `json:"events"`
	Cursor string        `json:"cursor"`
}

type SearchEvent struct {
	Ticker   string   `json:"event_ticker"`
	Series   string   `json:"series_ticker"`
	Title    string   `json:"title"`
	Subtitle string   `json:"sub_title"`
	Markets  []Market `json:"markets"`
}

// Events fetches nested outcomes so discovery never has to fetch each market.
// The user's search phrase stays in the domain layer.
func (x *Client) Events(ctx context.Context, series, cursor string) (EventPage, error) {
	if (series != "" && !ValidTicker(series)) || len(cursor) > maxEventCursor {
		return EventPage{}, errors.New("invalid event filter")
	}
	q := url.Values{
		"status":              {"open"},
		"with_nested_markets": {"true"},
		"limit":               {strconv.Itoa(eventPageSize)},
	}
	if series != "" {
		q.Set("series_ticker", series)
	}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	var page EventPage
	if err := x.getPath(ctx, "events?"+q.Encode(), maxEventBytes, &page); err != nil {
		return EventPage{}, err
	}
	if page.Events == nil || len(page.Events) > eventPageSize || len(page.Cursor) > maxEventCursor {
		return EventPage{}, errors.New("invalid event page")
	}
	for _, e := range page.Events {
		if !ValidTicker(e.Series) || !ValidTicker(e.Ticker) ||
			(series != "" && series != e.Series) || e.Markets == nil {
			return EventPage{}, errors.New("event identity mismatch or missing nested markets")
		}
		for _, m := range e.Markets {
			if !ValidTicker(m.Ticker) || m.Event != e.Ticker || !m.Matches(m.Ticker) {
				return EventPage{}, errors.New("nested market identity mismatch")
			}
		}
	}
	return page, nil
}
