package kalshi

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

const tickerURL = "wss://external-api-ws.kalshi.com/trade-api/ws/v2"

var errTicker = errors.New("could not verify a ticker update")

// TickerUpdate contains values from one exchange message, never from REST.
type TickerUpdate struct {
	Ticker     string
	Prices     Prices
	UpdatedAt  time.Time
	ReceivedAt time.Time
}

// Ticker opens one signed, market-specific subscription and closes after one
// update. Gorilla does not follow redirects. The TLS dialer verifies the host.
func (x *Client) Ticker(ctx context.Context, ticker string) (TickerUpdate, error) {
	return x.streamTicker(ctx, ticker, new(tls.Dialer).DialContext)
}

type dialTLS func(context.Context, string, string) (net.Conn, error)

func (x *Client) streamTicker(ctx context.Context, ticker string, dial dialTLS) (TickerUpdate, error) {
	if !x.Signed() {
		return TickerUpdate{}, ErrAuth
	}
	if !ValidTicker(ticker) {
		return TickerUpdate{}, errTicker
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := x.throttle.wait(ctx); err != nil {
		return TickerUpdate{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tickerURL, nil)
	if err != nil {
		return TickerUpdate{}, errTicker
	}
	if err := x.auth.sign(req, x.now()); err != nil {
		return TickerUpdate{}, ErrAuth
	}

	// DialContext alone cannot interrupt a blocked HTTP upgrade or frame
	// read. Tie the socket lifetime to the call as soon as TLS completes.
	var stop func() bool
	d := websocket.Dialer{
		HandshakeTimeout: 3 * time.Second,
		NetDialTLSContext: func(dialCtx context.Context, network, addr string) (net.Conn, error) {
			conn, err := dial(dialCtx, network, addr)
			if err == nil {
				stop = context.AfterFunc(ctx, func() { _ = conn.Close() })
			}
			return conn, err
		},
	}
	ws, resp, err := d.DialContext(ctx, tickerURL, req.Header)
	if stop != nil {
		defer stop()
	}
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		if resp != nil {
			switch resp.StatusCode {
			case http.StatusUnauthorized, http.StatusForbidden:
				return TickerUpdate{}, ErrAuth
			case http.StatusTooManyRequests:
				x.throttle.backoff()
				return TickerUpdate{}, ErrLimited
			}
		}
		return TickerUpdate{}, streamFailure(ctx, err)
	}
	defer ws.Close()
	deadline, _ := ctx.Deadline()
	if err := ws.SetWriteDeadline(deadline); err != nil {
		return TickerUpdate{}, errTicker
	}
	if err := ws.SetReadDeadline(deadline); err != nil {
		return TickerUpdate{}, errTicker
	}
	ws.SetReadLimit(16 << 10)
	sid, err := subscribeTicker(ctx, ws, ticker)
	if err != nil {
		return TickerUpdate{}, err
	}
	return x.readTicker(ctx, ws, ticker, sid)
}

func subscribeTicker(ctx context.Context, ws *websocket.Conn, ticker string) (int, error) {
	err := ws.WriteJSON(map[string]any{
		"id": 1, "cmd": "subscribe",
		"params": map[string]any{"channels": []string{"ticker"}, "market_ticker": ticker},
	})
	if err != nil {
		return 0, streamFailure(ctx, err)
	}
	var ack struct {
		Type string `json:"type"`
		ID   int    `json:"id"`
		Msg  struct {
			Channel string `json:"channel"`
			SID     int    `json:"sid"`
		} `json:"msg"`
	}
	if err := readTickerFrame(ctx, ws, &ack); err != nil {
		return 0, err
	}
	if ack.Type != "subscribed" || ack.ID != 1 || ack.Msg.Channel != "ticker" || ack.Msg.SID <= 0 {
		return 0, errTicker
	}
	return ack.Msg.SID, nil
}

func (x *Client) readTicker(ctx context.Context, ws *websocket.Conn, ticker string, sid int) (TickerUpdate, error) {
	var frame struct {
		Type string `json:"type"`
		SID  int    `json:"sid"`
		Msg  struct {
			Ticker  string `json:"market_ticker"`
			TS      int64  `json:"ts_ms"`
			Bid     string `json:"yes_bid_dollars"`
			Ask     string `json:"yes_ask_dollars"`
			BidSize string `json:"yes_bid_size_fp"`
			AskSize string `json:"yes_ask_size_fp"`
			Last    string `json:"price_dollars"`
		} `json:"msg"`
	}
	if err := readTickerFrame(ctx, ws, &frame); err != nil {
		return TickerUpdate{}, err
	}
	msg := frame.Msg
	if frame.Type != "ticker" || frame.SID != sid || msg.Ticker != ticker ||
		msg.Bid == "" || msg.Ask == "" || msg.BidSize == "" || msg.AskSize == "" || msg.Last == "" {
		return TickerUpdate{}, errTicker
	}
	at := x.now().UTC()
	updated := time.UnixMilli(msg.TS).UTC()
	if msg.TS <= 0 || updated.After(at) || at.Sub(updated) > 5*time.Second {
		return TickerUpdate{}, ErrStale
	}
	return TickerUpdate{Ticker: msg.Ticker, UpdatedAt: updated, ReceivedAt: at,
		Prices: Prices{YesBid: msg.Bid, YesAsk: msg.Ask, YesBidSize: msg.BidSize, YesAskSize: msg.AskSize, Last: msg.Last}}, nil
}

func readTickerFrame(ctx context.Context, ws *websocket.Conn, out any) error {
	kind, data, err := ws.ReadMessage()
	if err != nil {
		return streamFailure(ctx, err)
	}
	if kind != websocket.TextMessage || json.Unmarshal(data, out) != nil {
		return errTicker
	}
	return ctx.Err()
}

func streamFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return context.DeadlineExceeded
	}
	return errTicker
}
