package kalshi

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

const (
	orderbookPath    = "markets/DEMO-RACE-RED/orderbook?depth=1"
	orderbookFixture = `{"orderbook_fp":{"yes_dollars":[["0.1600","24.50"]],"no_dollars":[]}}`
)

func TestOrderbookGET(t *testing.T) {
	for _, mode := range []string{"signed", "public"} {
		t.Run(mode, func(t *testing.T) {
			r := synthetic(t)
			if mode == "signed" {
				r.auth = testCredentials(t, "ed25519")
			}
			r.data[orderbookPath] = orderbookFixture
			book, err := r.Orderbook(t.Context(), red, 1)
			if err != nil || len(r.calls) != 1 || len(book.Yes) != 1 || book.Yes[0][1] != "24.50" || book.No == nil || len(book.No) != 0 {
				t.Fatal(book, err)
			}
			r.age = "31"
			if _, err := r.Orderbook(t.Context(), red, 1); !errors.Is(err, ErrStale) {
				t.Fatal(err)
			}
			r.http.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusTooManyRequests, Body: http.NoBody}, nil
			})
			if _, err := r.Orderbook(t.Context(), red, 1); !errors.Is(err, ErrLimited) {
				t.Fatal(err)
			}
		})
	}
}

func TestOrderbookRejectsInvalidFiltersAndResponses(t *testing.T) {
	r := synthetic(t)
	for _, id := range []string{"", "../portfolio", "DEMO?DEPTH=0"} {
		if _, err := r.Orderbook(t.Context(), id, 1); err == nil {
			t.Fatal(id)
		}
	}
	for _, depth := range []int{-1, 0, 21} {
		if _, err := r.Orderbook(t.Context(), red, depth); err == nil {
			t.Fatal(depth)
		}
	}
	if len(r.calls) != 0 {
		t.Fatal(r.calls)
	}
	for _, body := range []string{
		"{}",
		`{"orderbook_fp":{"yes_dollars":[]}}`,
		`{"orderbook_fp":{"yes_dollars":null,"no_dollars":[]}}`,
		`{"orderbook_fp":{"yes_dollars":[[0.16,24.5]],"no_dollars":[]}}`,
		`{"orderbook_fp":{"yes_dollars":[],"no_dollars":[["0.2","1"],["0.3","2"]]}}`,
		strings.Repeat(" ", maxResponse) + orderbookFixture,
	} {
		r.data[orderbookPath] = body
		if _, err := r.Orderbook(t.Context(), red, 1); err == nil {
			t.Fatal("invalid book accepted")
		}
	}
}
