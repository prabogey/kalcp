package kalshi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

const (
	searchPath = "events?limit=50&status=open&with_nested_markets=true"
	searchDemo = `{"events":[{"event_ticker":"DEMO-RACE","series_ticker":"DEMO","markets":[{"event_ticker":"DEMO-RACE","ticker":"DEMO-RACE-RED","status":"active"}]}],"cursor":"a+b&c=/"}`
)

func TestEvents(t *testing.T) {
	for _, mode := range []string{"public", "signed"} {
		t.Run(mode, func(t *testing.T) {
			r := synthetic(t)
			if mode == "signed" {
				r.auth = testCredentials(t, "ed25519")
			}
			r.data[searchPath] = strings.Repeat(" ", maxResponse) + searchDemo
			page, err := r.Events(t.Context(), "", "")
			if err != nil || len(page.Events) != 1 || page.Events[0].Markets[0].Ticker != red {
				t.Fatal(err, page)
			}
			r.data["events?cursor=a%2Bb%26c%3D%2F&limit=50&series_ticker=DEMO&status=open&with_nested_markets=true"] = `{"events":[],"cursor":""}`
			last, err := r.Events(t.Context(), "DEMO", page.Cursor)
			if err != nil || len(last.Events) != 0 || last.Cursor != "" || len(r.calls) != 2 {
				t.Fatal(err, last)
			}
		})
	}
}

func TestEventsVerifyIdentityAndBounds(t *testing.T) {
	r := synthetic(t)
	for _, pair := range [][2]string{{"../portfolio", ""}, {"DEMO&limit=90", ""}, {"", strings.Repeat("a", maxEventCursor+1)}} {
		if _, err := r.Events(t.Context(), pair[0], pair[1]); err == nil || len(r.calls) != 0 {
			t.Fatal("unvalidated filter")
		}
	}
	for _, body := range []string{
		"{}",
		`{"events":[{"event_ticker":"DEMO-RACE","series_ticker":"DEMO"}]}`,
		strings.Replace(searchDemo, "DEMO-RACE-RED", "DEMO-RACE-RED/OTHER", 1),
		strings.Replace(searchDemo, "DEMO-RACE-RED", "DEMO-OTHER-RED", 1),
		strings.Replace(searchDemo, "DEMO-RACE", "DEMO-OTHER", 1),
		strings.Replace(searchDemo, `"DEMO"`, `"BAD&SERIES"`, 1),
		strings.Repeat(" ", maxEventBytes) + searchDemo,
	} {
		r.data[searchPath] = body
		if _, err := r.Events(t.Context(), "", ""); err == nil {
			t.Fatal("accepted unverified response")
		}
	}
	// Series and event identifiers need not share a prefix.
	r.data[searchPath] = strings.Replace(searchDemo, `"DEMO"`, `"OTHER"`, 1)
	if _, err := r.Events(t.Context(), "", ""); err != nil {
		t.Fatal(err)
	}
	r.data["events?limit=50&series_ticker=OTHER&status=open&with_nested_markets=true"] = searchDemo
	if _, err := r.Events(t.Context(), "OTHER", ""); err == nil {
		t.Fatal("accepted a different series")
	}
}

func TestEventsTransportFailures(t *testing.T) {
	r := synthetic(t)
	r.data[searchPath] = searchDemo
	r.age = "31"
	if _, err := r.Events(t.Context(), "", ""); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	r.http.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	if _, err := r.Events(t.Context(), "", ""); !errors.Is(err, ErrLimited) {
		t.Fatal(err)
	}
	r.throttle = newThrottle()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.Events(ctx, "", ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
