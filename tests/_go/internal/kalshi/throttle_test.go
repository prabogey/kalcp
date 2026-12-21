package kalshi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestPacingAndBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		if readRate(200) != 5 || readRate(40) != 2 {
			t.Fatal("incorrect read pacing")
		}
		r := synthetic(t)
		r.throttle = newThrottle()
		calls := 0
		r.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: 429, Body: http.NoBody}, nil
		})
		if _, err := r.Market(t.Context(), red); !errors.Is(err, ErrLimited) {
			t.Fatal(err)
		}
		if calls != 1 || r.throttle.delay != time.Second {
			t.Fatal(calls)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
		defer cancel()
		if err := r.throttle.wait(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
		if _, err := r.Market(t.Context(), red); !errors.Is(err, ErrLimited) {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Fatal("sent request while backing off")
		}
		time.Sleep(time.Second)
		r.throttle.backoff()
		if r.throttle.delay != 2*time.Second {
			t.Fatal("expected exponential backoff")
		}
	})
}

func TestLimitDuringFeeRead(t *testing.T) {
	r := synthetic(t)
	next := r.http.Transport
	r.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/series/DEMO") {
			return &http.Response{StatusCode: 429, Body: http.NoBody}, nil
		}
		return next.RoundTrip(req)
	})
	if _, err := r.Fees(t.Context(), "DEMO-RACE"); !errors.Is(err, ErrLimited) {
		t.Fatal(err)
	}
}
