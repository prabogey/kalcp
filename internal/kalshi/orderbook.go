package kalshi

import (
	"context"
	"errors"
	"strconv"
)

// MaxOrderbookDepth limits the number of price levels returned per side.
const MaxOrderbookDepth = 20

// Orderbook contains bid levels in [price, quantity] pairs. Slices preserve
// malformed lengths for validation rather than silently truncating values.
type Orderbook struct {
	Yes [][]string `json:"yes_dollars"`
	No  [][]string `json:"no_dollars"`
}

// Orderbook only accepts positive depths. Kalshi interprets zero as unlimited.
func (x *Client) Orderbook(ctx context.Context, ticker string, depth int) (Orderbook, error) {
	if !ValidTicker(ticker) || depth < 1 || depth > MaxOrderbookDepth {
		return Orderbook{}, errors.New("invalid order book filter")
	}
	path := "markets/" + ticker + "/orderbook?depth=" + strconv.Itoa(depth)
	var data struct {
		Book Orderbook `json:"orderbook_fp"`
	}
	if err := x.getPath(ctx, path, maxResponse, &data); err != nil {
		return Orderbook{}, err
	}
	if data.Book.Yes == nil || data.Book.No == nil || len(data.Book.Yes) > depth || len(data.Book.No) > depth {
		return Orderbook{}, errors.New("missing or excessive order book levels")
	}
	return data.Book, nil
}
