# How Kalcp checks a draft

[Back to Kalcp](../README.md) · [Account setup and GET paths](authentication.md)

## Contract and price

The client supplies one to three exact market tickers. For each one, Kalcp checks the returned ticker and its parent event, a standard $1 binary payoff with default settlement bounds, readable rules and a coherent trading window. If multiple candidates verify, it shows each outcome and asks the user to choose. An unverifiable candidate stops the comparison. The server never selects the first match by default.

A draft requires one active, unresolved market and a time at or after opening but strictly before the scheduled close. Kalcp checks the window again after reading fee information. The HTTP response date must be within 30 seconds of the local clock. An invalid or over-30-second cache age also fails verification. A recent HTTP response can still contain an old bid or ask. Drafts using a snapshot ask show a delay warning because the market’s metadata timestamp cannot date a quote.

Prices use integers in units of $0.0001. Kalcp reads the market's individual `price_ranges`, requires a contiguous grid from zero to one dollar, and checks the offset from each band's start against that band's step. Shared boundaries must lie on both grids. For a No buy the complementary Yes price must also be representable. An explicit limit takes precedence and works even without a usable quote. Otherwise Kalcp checks the chosen side’s snapshot ask against the same grid.

The fictional relay has $0.001 steps near the edges and a $0.01 center step. A $0.425 limit is invalid in that center band. The [fictional fair](../internal/sample/half.json) instead allows $0.005 steps throughout. Its $0.425 price is valid, and 12 × $0.425 equals $5.10 before fees.

## Contract details and snapshot quotes

`get_market` returns the exact contract’s terms, status, scheduled trading window and price bands. It can report closed contracts. `get_quote` checks for an active, unresolved standard $1 binary contract and reads the [market snapshot](https://docs.kalshi.com/api-reference/market/get-market). Both operations work without a side, limit or quantity and never read fees.

A snapshot may be delayed. The UTC retrieval time records when Kalcp read the response. Neither that time nor the metadata field `updated_time` establishes when a bid or ask changed. Prices and sizes can change before an order fills. The YES ask is the cost of buying YES at the displayed offer before fees. Available sizes are in contracts. Opposite sides share size because a YES ask and the complementary NO bid represent the same orders.

On the fictional relay, a YES ask of $0.1700 implies 17% and rounds to American odds of +488 before fees. These express the ask price assuming a full $1 payout on YES and $0 on NO. They do not estimate the likelihood of settlement, account for ties or guarantee a fill. Check the contract rules. The last YES trade is separate. A missing ask, a boundary price ($0 or $1) or zero depth produces no odds. Structured prices retain reported zeros and omit absent fields. Kalcp rejects malformed or inconsistent prices.

## Timestamped ticker updates

A connected user can set `live` to `true` on `get_quote`. Kalcp verifies the active contract, opens one [authenticated WebSocket](https://docs.kalshi.com/getting_started/quick_start_websockets) filtered to that market’s [ticker](https://docs.kalshi.com/websockets/market-ticker), then closes after receiving one update. It checks the trading status again before returning. The default remains a snapshot in both public and connected modes.

Kalshi batches changes roughly once per second. A quiet market may produce no update. Kalcp allows five seconds for the stream, including connection time, and ten seconds for the entire lookup. A timeout or a failed check returns an error. To request a snapshot, omit `live`. Kalcp never substitutes a snapshot for a requested update.

For a ticker result, `exchange_updated_at` comes from the message’s `ts_ms` field and `retrieved_at` records local receipt. Kalcp rejects missing timestamps, future updates and updates older than five seconds. It derives NO prices from the opposite YES prices in that same update using the $1 complement. Neither REST prices nor a prior ticker message fill gaps. An update can already be out of date when you read it.

## Dollar budgets

Choose one exact market and side. For a new draft, send either `premium_budget` for dollars or `quantity` for shares. When the user leaves out the price, omit `limit`. Kalcp uses that side’s ask from the same snapshot it checked for the market. No separate quote call or confirmation is needed. If the ask is missing, invalid, off the price grid or has zero depth, ask for a limit or refresh the market. A draft never promises a fill.

The [test fixture](../tests/_go/internal/mcpserver/budget_test.go) gives the fictional fair a 66¢ YES ask, a one-cent grid and a quadratic fee multiplier of 1. These examples use whole-cent estimates for one immediate fill. The regular offline demo keeps its half-cent grid and unavailable fees.

### Buy $20 worth of YES

Use the entire $20 for contracts. Fees are extra. Omit `all_in_cap` unless the user explicitly includes fees in the ceiling.

```json
{"tickers":["DEMO-FAIR-RAIN"],"side":"yes","premium_budget":"20.00"}
```

**Ready for manual review.** At 66¢, 30 YES cost at most $19.80 before fees, leaving $0.20 unallocated. Estimated fees of $0.48 bring the estimated total to $20.28.

### Buy 50 shares of YES

```json
{"tickers":["DEMO-FAIR-RAIN"],"side":"yes","quantity":50}
```

Kalcp keeps all 50 contracts at the 66¢ ask. Maximum premium is $33.00, estimated fees are $0.79 and the estimated total is $33.79.

### Explicit limits

For **$10 at 50¢**, use the specified limit even if the ask differs.

```json
{"tickers":["DEMO-FAIR-RAIN"],"side":"yes","premium_budget":"10.00","limit":"0.50"}
```

This gives 20 YES for $10.00, plus an estimated $0.35 in fees. For **$10 at 53¢**, the same calculation yields 18 YES for $9.54 with $0.46 unallocated.

```json
{"tickers":["DEMO-FAIR-RAIN"],"side":"yes","premium_budget":"10.00","limit":"0.53"}
```

Kalcp divides the budget by the chosen-side price in integer $0.0001 units. The quotient gives the whole quantity and the remainder is unallocated premium. A 49¢ budget at 50¢ cannot cover one contract. Kalcp blocks that draft before looking up fees.

### Explicit total including fees

For “29 YES at 66¢, **$20 including fees**”, keep both the quantity and the cap.

```json
{"tickers":["DEMO-FAIR-RAIN"],"side":"yes","limit":"0.66","quantity":29,"all_in_cap":"20.00"}
```

**Ready for manual review.** The $19.14 premium plus $0.46 estimated fees gives a $19.60 estimate. Kalcp warns that the actual total may exceed the cap. Check the final amount before entering anything manually.

“Change only the limit to 65¢” retains the quantity and cap.

```json
{"tickers":["DEMO-FAIR-RAIN"],"side":"yes","limit":"0.65","quantity":29,"all_in_cap":"20.00"}
```

## Single-fill fee example

A complete event override takes precedence over the parent series. Partial overrides and unavailable or mismatched metadata leave the fee unknown. The estimate supports `quadratic` and `quadratic_with_maker_fees` with multiplier 1, assuming a single taker fill at the entered price. Other schedules are unsupported. If fee lookup alone times out, fails authentication or hits a rate limit, the premium remains available. Both fees and total are marked unknown. Market verification failures still block the draft.

For the synthetic relay, 12 contracts at $0.16 cost at most $1.92 before fees. The modeled fee in dollars is `0.07 × 12 × 0.16 × (1 − 0.16) = 0.112896`.

If all 12 contracts fill at the limit and the purchased side settles at $1 per contract, the potential payout is $12.00. Estimated net profit subtracts the matching estimated total from that payout. The total already includes fees and excludes any unallocated budget. When fees are unknown, net profit is unknown. Blocked drafts omit the payout and profit.

| Assumed balance precision | Estimated fee | Estimated total | Estimated net profit if the side wins |
| --- | ---: | ---: | ---: |
| Direct member, $0.0001 | $0.1129 | $2.0329 | $9.9671 |
| Whole cent, $0.01 | $0.12 | $2.04 | $9.96 |

The exchange rounds the trade fee up to a millionth of a dollar, then aligns the balance change to the applicable account precision. The premium for a whole-quantity fill already lies on the $0.0001 grid. Rounding the debit up to the target precision therefore produces the same result as the two steps for this example.

**No estimate guarantees an all-in ceiling.** Whole orders can fill in fractional parts. Maker treatment, prices, fee schedules, per-fill rounding, rebates and broker charges can differ from this example. An invalid cap, a premium above the cap or a whole-cent estimate above the cap blocks the draft. Unknown or variable fees alone produce a warning. Ready means the terms are available for manual review, with no guarantee of meeting the cap. Never drop a user-supplied cap to obtain a ready result.

## Evidence and limitations

During development, a connector lookup exposed contract identity and status but lacked the per-market price bands needed for validation. The server independently reads the market for every draft. A signed-out form comparison informed the rounding tests. Signed-in previews, actual fills and an end-to-end ChatGPT connection remain unverified.

The public examples reproduce calculation and protocol behavior using invented inputs. They do not contain exchange responses, screenshots or account records. The [example transcript](transcript.txt) comes from the offline server and the independent Python client. It includes MCP initialization, tool listing, four market lookups and four drafts.

## Reference documents

Check current rules before relying on an estimate. The implementation was reviewed against the following official documents on December 20, 2026.

- [OpenAPI schema](https://docs.kalshi.com/openapi.yaml) and [fixed-point representation](https://docs.kalshi.com/getting_started/fixed_point_migration.md)
- [Trading fee schedule](https://kalshi.com/docs/kalshi-fee-schedule.pdf), [scheduled changes](https://kalshi.com/fee-schedule) and [fee rounding](https://docs.kalshi.com/getting_started/fee_rounding.md)
- [API keys](https://docs.kalshi.com/getting_started/api_keys.md), [account limits](https://docs.kalshi.com/api-reference/account/get-account-api-limits.md) and [rate limits](https://docs.kalshi.com/getting_started/rate_limits.md)
