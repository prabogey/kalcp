package marketdata

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/sample"
)

type searchPageFunc func(context.Context, string, string) (kalshi.EventPage, error)

func (f searchPageFunc) Events(ctx context.Context, series, cursor string) (kalshi.EventPage, error) {
	return f(ctx, series, cursor)
}

func TestSearchOffline(t *testing.T) {
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"Who wins the Red vs Blue relay?", []string{sample.Blue, sample.Red}},
		{"RED!", []string{sample.Red}},
		{"rain, FAIR", []string{sample.Half}},
		{"DEMO-RACE-RED", []string{sample.Red}},
		{"demo-race-blue", []string{sample.Blue}},
		{"rain in a relay", nil},
	} {
		r, err := Search(t.Context(), sample.Source{}, SearchRequest{Query: tc.query})
		if err != nil || len(r.Candidates) != len(tc.want) || r.Partial || r.EventsScanned != 2 {
			t.Errorf("%s: %+v, %v", tc.query, r, err)
			continue
		}
		for i, id := range tc.want {
			c := r.Candidates[i]
			if c.Ticker != id || c.Title == "" || c.Outcome == "" || c.Status != "active" || !strings.Contains(r.Markdown(), id) || !strings.Contains(r.Markdown(), c.EventTicker) {
				t.Errorf("incomplete result %+v", c)
			}
		}
		if strings.Contains(r.Markdown(), "BLOCKED") || (len(tc.want) == 0 && !strings.Contains(r.Markdown(), "No matches")) {
			t.Error(r.Markdown())
		}
	}
}

func TestSearchMatchup(t *testing.T) {
	event := kalshi.SearchEvent{Series: "KXNFLGAME", Ticker: "KXNFLGAME-DEMO", Title: "Kansas City vs New England [demo](link)", Subtitle: "Fictional week"}
	for _, outcome := range []string{"New England", "Kansas City"} {
		event.Markets = append(event.Markets, kalshi.Market{
			Event: event.Ticker, Ticker: event.Ticker + "-" + strings.ToUpper(strings.ReplaceAll(outcome, " ", "")), Kind: "binary",
			Title: outcome + " wins", Yes: outcome, Status: "active",
		})
	}
	other := kalshi.SearchEvent{Series: "KXNFLGAME", Ticker: "KXNFLGAME-OTHER", Title: "Kansas City vs Seattle", Markets: []kalshi.Market{
		{Event: "KXNFLGAME-OTHER", Ticker: "KXNFLGAME-OTHER-SEA", Kind: "binary", Yes: "Seattle", Status: "active"},
	}}
	src := searchPageFunc(func(ctx context.Context, series, cursor string) (kalshi.EventPage, error) {
		if series != "KXNFLGAME" || cursor != "" {
			t.Fatal(series, cursor)
		}
		return kalshi.EventPage{Events: []kalshi.SearchEvent{other, event}}, nil
	})
	for _, req := range []SearchRequest{
		{Query: "Patriots vs Chiefs"},
		{Query: "new England at KANSAS city", SeriesTicker: "KXNFLGAME"},
		{Query: "MNF Patriots vs. Chiefs moneyline"},
		{Query: "Patriots vs Chiefs MNF tonight"},
	} {
		r, err := Search(t.Context(), src, req)
		if err != nil || r.MatchesFound != 2 || r.Candidates[0].EventTicker != event.Ticker || strings.Contains(r.Markdown(), "[demo]") || !strings.Contains(r.Markdown(), "Fictional week") || !strings.Contains(r.Markdown(), "kickoff") {
			t.Fatal(r, err)
		}
	}
}

func TestSearchPaginationAndRanking(t *testing.T) {
	src := sample.Source{}
	page, err := src.Events(t.Context(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	event := page.Events[0]
	event.Title = "Blue vs Red relay"
	m := event.Markets[0]
	m.Status = "finalized"
	m.Ticker += "-CLOSED"
	event.Markets = append(event.Markets, m)
	calls := 0
	stub := searchPageFunc(func(ctx context.Context, series, cursor string) (kalshi.EventPage, error) {
		if _, ok := ctx.Deadline(); !ok || (calls > 0 && cursor != fmt.Sprint(calls)) || series != "DEMO" {
			t.Fatal(cursor, series)
		}
		calls++
		page := kalshi.EventPage{Cursor: fmt.Sprint(calls)}
		if calls > 1 {
			page.Events = []kalshi.SearchEvent{event}
		}
		return page, nil
	})
	r, err := Search(t.Context(), stub, SearchRequest{Query: "red", SeriesTicker: "DEMO", Limit: 1})
	if err != nil || !r.Partial || calls != maxSearchPages || r.MatchesFound != 2 || len(r.Candidates) != 1 || r.Candidates[0].Ticker != sample.Red || !strings.Contains(r.Markdown(), "Partial") {
		t.Fatal(r, err)
	}
}

func TestSearchRejectsInvalidQueries(t *testing.T) {
	stub := searchPageFunc(func(context.Context, string, string) (kalshi.EventPage, error) {
		t.Fatal("unexpected network call")
		return kalshi.EventPage{}, nil
	})
	for _, req := range []SearchRequest{
		{}, {Query: "Who wins?"}, {Query: " ? "}, {Query: "red\nblue"}, {Query: strings.Repeat("é", 161)},
		{Query: "red", Limit: -1}, {Query: "red", Limit: 21}, {Query: "red", SeriesTicker: "../invalid"},
	} {
		if _, err := Search(t.Context(), stub, req); err == nil {
			t.Errorf("accepted %+v", req)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Search(ctx, stub, SearchRequest{Query: "red"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSearchRejectsBadContinuationAndSanitizesErrors(t *testing.T) {
	for _, failure := range []error{nil, kalshi.ErrStale, kalshi.ErrLimited, kalshi.ErrAuth, context.DeadlineExceeded, errors.New("raw failure")} {
		calls := 0
		stub := searchPageFunc(func(ctx context.Context, series, cursor string) (kalshi.EventPage, error) {
			calls++
			if calls == 2 && failure != nil {
				return kalshi.EventPage{}, fmt.Errorf("sensitive details: %w", failure)
			}
			page, err := (sample.Source{}).Events(ctx, "", "")
			page.Cursor = "again"
			return page, err
		})
		r, err := Search(t.Context(), stub, SearchRequest{Query: "red"})
		if err == nil || len(r.Candidates) != 0 || calls != 2 || strings.Contains(err.Error(), "sensitive") || strings.Contains(err.Error(), "raw") {
			t.Fatal(r, err)
		}
	}
}
