package kalshi

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

const subscribed = `{"id":1,"type":"subscribed","msg":{"channel":"ticker","sid":3}}`
const tickerFrame = `{"type":"ticker","sid":3,"msg":{"market_ticker":"DEMO-RACE-RED","ts_ms":%d,"price_dollars":"0.4000","yes_ask_dollars":"0.4200","yes_bid_dollars":"0.4100","yes_ask_size_fp":"8.00","yes_bid_size_fp":"9.50"}}`

func streamClient(t *testing.T) *replay {
	t.Helper()
	r := synthetic(t)
	r.auth = testCredentials(t, "ed25519")
	r.throttle = newThrottle()
	return r
}

// Inject only the connected socket. All handshake, subscription and message
// code runs unchanged, with disposable credentials on a loopback fixture.
func streamDial(t *testing.T, handler http.HandlerFunc) dialTLS {
	t.Helper()
	s := httptest.NewServer(handler)
	t.Cleanup(s.Close)
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "external-api-ws.kalshi.com:443" || network != "tcp" {
			t.Fatal("unexpected stream endpoint")
		}
		return new(net.Dialer).DialContext(ctx, network, s.Listener.Addr().String())
	}
}

func tickerFixture(t *testing.T, r *replay, send func(*websocket.Conn)) dialTLS {
	t.Helper()
	done := make(chan struct{})
	dial := streamDial(t, func(w http.ResponseWriter, req *http.Request) {
		defer close(done)
		ts := strconv.FormatInt(r.nowUTC.UnixMilli(), 10)
		sig, err := base64.StdEncoding.DecodeString(req.Header.Get("KALSHI-ACCESS-SIGNATURE"))
		if err != nil || req.Method != "GET" || req.URL.RequestURI() != "/trade-api/ws/v2" ||
			req.Header.Get("KALSHI-ACCESS-KEY") != "local-test-id" || req.Header.Get("KALSHI-ACCESS-TIMESTAMP") != ts ||
			!ed25519.Verify(r.auth.key.Public().(ed25519.PublicKey), []byte(ts+"GET/trade-api/ws/v2"), sig) {
			t.Error("invalid ticker handshake")
			return
		}
		ws, err := new(websocket.Upgrader).Upgrade(w, req, nil)
		if err != nil {
			t.Error("upgrade failed")
			return
		}
		defer ws.Close()
		var got map[string]any
		want := map[string]any{"id": float64(1), "cmd": "subscribe", "params": map[string]any{"channels": []any{"ticker"}, "market_ticker": red}}
		if err := ws.ReadJSON(&got); err != nil || !reflect.DeepEqual(got, want) {
			t.Error("expected one filtered subscription")
			return
		}
		send(ws)
		if err := ws.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			t.Error(err)
		}
		_, _, err = ws.ReadMessage()
		var timeout net.Error
		if err == nil || (errors.As(err, &timeout) && timeout.Timeout()) {
			t.Error("expected prompt connection close and no other messages")
		}
	})
	t.Cleanup(func() {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("stream fixture failed to finish")
		}
	})
	return dial
}

func writeFrame(t *testing.T, ws *websocket.Conn, message string) {
	t.Helper()
	if err := ws.WriteMessage(websocket.TextMessage, []byte(message)); err != nil {
		t.Error(err)
	}
}

func TestOneTickerSubscription(t *testing.T) {
	r := streamClient(t)
	update := r.nowUTC.Add(-350 * time.Millisecond)
	dial := tickerFixture(t, r, func(ws *websocket.Conn) {
		writeFrame(t, ws, subscribed)
		writeFrame(t, ws, fmt.Sprintf(tickerFrame, update.UnixMilli()))
	})
	got, err := r.streamTicker(t.Context(), red, dial)
	want := Prices{YesBid: "0.4100", YesAsk: "0.4200", YesBidSize: "9.50", YesAskSize: "8.00", Last: "0.4000"}
	if err != nil || got.Ticker != red || !got.UpdatedAt.Equal(update) || !got.ReceivedAt.Equal(r.nowUTC) || got.Prices != want {
		t.Fatal(got, err)
	}
}

func TestTickerGuards(t *testing.T) {
	r := streamClient(t)
	valid := fmt.Sprintf(tickerFrame, r.nowUTC.UnixMilli())
	for name, message := range map[string]string{
		"stale":              fmt.Sprintf(tickerFrame, r.nowUTC.Add(-6*time.Second).UnixMilli()),
		"future":             fmt.Sprintf(tickerFrame, r.nowUTC.Add(time.Millisecond).UnixMilli()),
		"missing timestamp":  strings.Replace(valid, "ts_ms", "sending_ts_ms", 1),
		"wrong ticker":       strings.Replace(valid, red, "DEMO-RACE-BLUE", 1),
		"wrong subscription": strings.Replace(valid, `"sid":3`, `"sid":2`, 1),
		"missing ask":        strings.Replace(valid, "yes_ask_dollars", "unused", 1),
		"error":              `{"type":"error","msg":{"msg":"sensitive"}}`,
		"oversized":          valid + strings.Repeat(" ", 16<<10),
	} {
		t.Run(name, func(t *testing.T) {
			r := streamClient(t)
			dial := tickerFixture(t, r, func(ws *websocket.Conn) {
				writeFrame(t, ws, subscribed)
				writeFrame(t, ws, message)
			})
			if _, err := r.streamTicker(t.Context(), red, dial); err == nil || strings.Contains(err.Error(), "sensitive") {
				t.Fatal(err)
			}
		})
	}
}

func TestTickerSubscriptionRefused(t *testing.T) {
	r := streamClient(t)
	dial := tickerFixture(t, r, func(ws *websocket.Conn) {
		writeFrame(t, ws, `{"type":"error","msg":{"code":9,"msg":"sensitive"}}`)
	})
	if _, err := r.streamTicker(t.Context(), red, dial); !errors.Is(err, errTicker) {
		t.Fatal("expected a safe subscription failure")
	}
}

func TestTickerAccessAndRateLimit(t *testing.T) {
	r := streamClient(t)
	if _, err := r.streamTicker(t.Context(), "BAD/TICKER", nil); err == nil {
		t.Fatal("accepted invalid ticker")
	}
	r.auth = nil
	if _, err := r.Ticker(t.Context(), red); !errors.Is(err, ErrAuth) {
		t.Fatal(err)
	}
	for code, want := range map[int]error{401: ErrAuth, 403: ErrAuth, 429: ErrLimited, 302: errTicker} {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			r := streamClient(t)
			dial := streamDial(t, func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Location", "https://invalid.example")
				http.Error(w, "sensitive", code)
			})
			if _, err := r.streamTicker(t.Context(), red, dial); err != want {
				t.Fatal(err)
			}
			if code == 429 && r.throttle.wait(t.Context()) != ErrLimited {
				t.Fatal("missing rate limit backoff")
			}
		})
	}
}

func TestTickerCancellation(t *testing.T) {
	r := streamClient(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dial := tickerFixture(t, r, func(ws *websocket.Conn) {
		writeFrame(t, ws, subscribed)
		cancel()
	})
	if _, err := r.streamTicker(ctx, red, dial); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestUpgradeCancellation(t *testing.T) {
	r := streamClient(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dial := streamDial(t, func(_ http.ResponseWriter, req *http.Request) {
		cancel()
		select {
		case <-req.Context().Done():
		case <-time.After(time.Second):
			t.Error("upgrade was not interrupted")
		}
	})
	if _, err := r.streamTicker(ctx, red, dial); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
