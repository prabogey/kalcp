package kalshi

import (
	"strings"
	"testing"
)

func TestPriceParsingIndependentOfMetadata(t *testing.T) {
	r := synthetic(t)
	path := "markets/" + red
	r.data[path] = strings.Replace(r.data[path], `"yes_ask_dollars":"0.3700"`, `"yes_ask_dollars":"0.3700","yes_bid_dollars":"0.0000","yes_ask_size_fp":"2.50","yes_bid_size_fp":"0.00","no_bid_dollars":"0.6300","last_price_dollars":"0.3400"`, 1)
	m, err := r.Market(t.Context(), red)
	want := Prices{YesAsk: "0.3700", YesBid: "0.0000", YesAskSize: "2.50", YesBidSize: "0.00", NoBid: "0.6300", Last: "0.3400"}
	if err != nil || m.Prices == nil || *m.Prices != want {
		t.Fatal(m.Prices, err)
	}
	r.data[path] = strings.Replace(r.data[path], `"0.3700"`, "0.37", 1)
	m, err = r.Market(t.Context(), red)
	if err != nil || m.Ticker != red || m.Prices != nil {
		t.Fatal("unexpected price type affected metadata or exposed a partial quote", m, err)
	}
}

func TestMarketRequiresOutcomeSuffix(t *testing.T) {
	m := Market{Event: "DEMO-RACE", Ticker: "DEMO-RACE-"}
	if m.Matches(m.Ticker) {
		t.Fatal("accepted an empty outcome suffix")
	}
}
