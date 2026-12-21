package sample

import (
	"context"
	"errors"

	"github.com/prabogey/kalcp/internal/kalshi"
)

// Orderbook supplies ascending bid levels matching the offline quote fixtures.
func (Source) Orderbook(_ context.Context, ticker string, depth int) (kalshi.Orderbook, error) {
	if depth < 1 || depth > kalshi.MaxOrderbookDepth {
		return kalshi.Orderbook{}, errors.New("invalid depth")
	}
	var book kalshi.Orderbook
	switch ticker {
	case Red, Blue:
		book.Yes = [][]string{{"0.1400", "60.00"}, {"0.1500", "40.25"}, {"0.1600", "24.50"}}
		book.No = [][]string{{"0.8200", "15.50"}, {"0.8300", "10.00"}}
		if ticker == Blue {
			book.Yes, book.No = book.No, book.Yes
		}
	case Half:
		book.Yes = [][]string{{"0.4200", "12.50"}}
		book.No = [][]string{{"0.5750", "20.00"}}
	default:
		return kalshi.Orderbook{}, errors.New("unknown demo market")
	}
	book.Yes = book.Yes[max(0, len(book.Yes)-depth):]
	book.No = book.No[max(0, len(book.No)-depth):]
	return book, nil
}
