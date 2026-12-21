package kalshi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	red        = "DEMO-RACE-RED"
	eventPath  = "events/DEMO-RACE?exclude_markets=true"
	seriesPath = "series/DEMO"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type replay struct {
	*Client
	nowUTC time.Time
	data   map[string]string
	calls  []string
	age    string
}

func synthetic(t *testing.T) *replay {
	t.Helper()
	r := &replay{Client: &Client{}, nowUTC: time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC),
		data: map[string]string{
			"markets/" + red: `{"market":{"ticker":"DEMO-RACE-RED","event_ticker":"DEMO-RACE","market_type":"binary","yes_ask_dollars":"0.3700","price_ranges":[{"start":"0","end":"1","step":"0.01"}]}}`,
			eventPath:        `{"event":{"event_ticker":"DEMO-RACE","series_ticker":"DEMO"}}`,
			seriesPath:       `{"series":{"ticker":"DEMO","fee_type":"quadratic","fee_multiplier":1}}`,
		},
	}
	r.now = func() time.Time { return r.nowUTC }
	r.http = newHTTPClient(roundTrip(func(req *http.Request) (*http.Response, error) {
		const origin = "https://external-api.kalshi.com/trade-api/v2/"
		path := strings.TrimPrefix(req.URL.String(), origin)
		body, ok := r.data[path]
		headerCount := 0
		if r.auth != nil {
			headerCount = 3
		}
		if !ok || req.URL.String() != origin+path || req.Method != "GET" || req.Body != nil || len(req.Header) != headerCount {
			t.Errorf("unexpected %s request for %s", req.Method, req.URL.Path)
			return nil, context.Canceled
		}
		if _, ok := req.Context().Deadline(); !ok {
			t.Error("unbounded request")
		}
		r.calls = append(r.calls, path)
		h := http.Header{"Date": {r.nowUTC.Format(http.TimeFormat)}}
		if r.age != "" {
			h.Set("Age", r.age)
		}
		return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(body))}, nil
	}))
	return r
}

func TestMarketAndFees(t *testing.T) {
	r := synthetic(t)
	m, err := r.Market(t.Context(), red)
	if err != nil || m.Ticker != red || m.Kind != "binary" || len(m.Ranges) != 1 || m.Ranges[0].Step != "0.01" {
		t.Fatal(m, err)
	}
	fees, err := r.Fees(t.Context(), m.Event)
	if err != nil || fees.Model != "quadratic" || fees.Multiplier != "1" || fees.Source != "series DEMO" {
		t.Fatal(fees, err)
	}
	if strings.Join(r.calls, ",") != "markets/"+red+","+eventPath+","+seriesPath {
		t.Fatal(r.calls)
	}
	r.data["markets/"+red] = strings.Replace(r.data["markets/"+red], red, "DEMO-RACE-BLUE", 1)
	if _, err := r.Market(t.Context(), red); err == nil {
		t.Fatal("accepted wrong ticker")
	}
}

func TestFeeIdentityAndOverride(t *testing.T) {
	r := synthetic(t)
	r.data[eventPath] = `{"event":{"event_ticker":"DEMO-RACE","fee_type_override":"flat","fee_multiplier_override":0.5}}`
	fees, err := r.Fees(t.Context(), "DEMO-RACE")
	if err != nil || fees.Model != "flat" || fees.Multiplier != "0.5" || fees.Source != "event override" || len(r.calls) != 1 {
		t.Fatal(fees, err)
	}
	for _, bad := range []string{
		`{"event":{"event_ticker":"DEMO-RACE","fee_type_override":"flat"}}`,
		`{"event":{"event_ticker":"DEMO-OTHER","series_ticker":"DEMO"}}`,
		`{"event":{"event_ticker":"DEMO-RACE","series_ticker":"BAD"}}`,
	} {
		r.data[eventPath] = bad
		if _, err := r.Fees(t.Context(), "DEMO-RACE"); err == nil {
			t.Fatal("unverified fees")
		}
	}
}

func TestOnlyAllowlistedGETs(t *testing.T) {
	r := synthetic(t)
	for _, id := range []string{"../portfolio", "HTTPS://HOST", "A%2FB", "A?b", "A#B", "..", strings.Repeat("A", 129)} {
		if _, err := r.Market(t.Context(), id); err == nil {
			t.Fatal(id)
		}
	}
	for _, resource := range []string{"portfolio", "api_keys", "account/limits"} {
		if err := r.get(t.Context(), resource, "", nil); err == nil {
			t.Fatal(resource)
		}
	}
	if len(r.calls) != 0 {
		t.Fatal(r.calls)
	}
	r.data["markets/"+red] = strings.Repeat(" ", maxResponse) + r.data["markets/"+red]
	if _, err := r.Market(t.Context(), red); err == nil {
		t.Fatal("accepted oversized response")
	}
}

func TestStaleQuote(t *testing.T) {
	r := synthetic(t)
	for _, age := range []string{"90", "invalid"} {
		r.age = age
		if _, err := r.Market(t.Context(), red); !errors.Is(err, ErrStale) {
			t.Fatal(age, err)
		}
	}
	for _, date := range []string{"", r.nowUTC.Add(-time.Minute).Format(http.TimeFormat), r.nowUTC.Add(time.Minute).Format(http.TimeFormat)} {
		if fresh(http.Header{"Date": {date}}, r.nowUTC) {
			t.Fatal(date)
		}
	}
}

func TestTimeout(t *testing.T) {
	r := synthetic(t)
	r.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := r.Market(ctx, red); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
