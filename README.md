# Kalshi buy-limit drafts

**Draft only. No order placed.** One local MCP tool checks a standard $1 binary event contract and prepares a buy-limit ticket for manual review. Public mode needs no credentials. Optional production authentication signs read-only requests. No Kalshi Pro, trading permissions, listener or execution. Keep using the existing Kalshi connector for discovery, account reads and alerts.

## Run locally

Use Go 1.25+ and Python 3.9+ for the independent demo client. Tested on Linux with Go 1.27.5 and the official [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) v1.9.1. Run from the directory containing go.mod.

```sh
go test ./...
go vet ./...
go build -o ./kalshi-ticket .
python3 scripts/demo.py ./kalshi-ticket
```

The tests use local fixtures after Go downloads dependencies. The demo uses live public Kalshi data. It starts the binary over stdio and prints the JSON-RPC messages for initialize, initialized, tools/list and two tools/call requests. The first requests 12 Yes at $0.16. The second adds a $1.92 all-in cap. See the [actual transcript](docs/transcript.txt) and [initial transport probe](docs/probe.txt). `>` is the client and `<` is the server. If the market closes, its grid changes or the public API is unavailable, the live assertions can fail. The following command replays the captured cases offline.

```sh
go test -v -count=1 -run 'Test(ConnectorProbe|SignedOutPreview|HalfCentAndCap|NoFeeGuarantee|MCP)$' ./...
```

For a local MCP client, set its stdio command to the absolute path of the built binary with no arguments. Standard input expects newline-delimited JSON-RPC. The server has no interactive prompt.

## Optional read-only production account

The default works without credentials. To sign production reads, use a **dedicated key with only the `read` scope**. The existing Kalshi connector stays separate. Its login cannot be reused by this local process. No account credentials belong in a prompt, MCP request, source file or repository.

1. In [Kalshi profile settings](https://kalshi.com/account/profile), open API Keys. Choose a dedicated read-only key. Kalshi recommends Ed25519. The program accepts unencrypted PKCS#8 Ed25519 or 2048-bit RSA PEM (PKCS#1 or PKCS#8). [Kalshi's key guide](https://docs.kalshi.com/getting_started/api_keys) warns that omitting scopes can grant both read and write. If the UI cannot restrict permissions, use a key provisioned explicitly with `scopes: ["read"]` or stay in public mode. The drafter never creates or changes keys.
2. Save the private key outside the project, for example at `~/.config/kalshi/drafter.key`. Restrict it to your user. From the directory with the built binary, run the following on macOS or Linux. Replace the placeholder with your key ID. Keep the private key in the file.

```sh
export KALSHI_PRIVATE_KEY_PATH="$HOME/.config/kalshi/drafter.key"
chmod 600 "$KALSHI_PRIVATE_KEY_PATH"
export KALSHI_API_KEY_ID='your-read-only-key-id'
./kalshi-ticket --check-auth
```

3. On success the check prints the production tier, read token refill rate and capacity, then exits. Try `python3 scripts/demo.py ./kalshi-ticket` in the same shell. Give the stdio server process those same two environment variables when starting it from an MCP client. Restart after key rotation. To return to public mode, unset both variables and restart.

```sh
unset KALSHI_API_KEY_ID KALSHI_PRIVATE_KEY_PATH
```

**Verification.** Every signed startup, including `--check-auth`, first reads key metadata and then the account limits. Kalshi lists metadata for all keys. The program compares the configured ID and scopes locally and never prints the list. Missing, malformed, duplicate, overprivileged or unverified credentials stop startup. Authentication failures never trigger an unsigned retry. Check the production key pair, scope, file permissions and system clock on 401 or 403. Kalshi allows 30 seconds of clock skew. The read scope itself permits access to sensitive account data, so protect the key even though the program has no balance, positions, orders or transfer endpoints.

**Rate limits still apply.** [Kalshi's rate-limit guide](https://docs.kalshi.com/getting_started/rate_limits) says signed public reads use the IP budget first, then the account read budget if needed. Most cached market responses omit quota headers. One server process paces reads at up to five GETs per second with burst size one. After authentication it also caps the rate at half the account's nominal default-cost throughput (10 tokens per request). Other clients, variable endpoint costs and shared IPs can still exhaust limits. A 429 blocks the draft and starts a shared backoff of 1, 2, 4, 8, 16 then 30 seconds without automatic retries. Reuse one long-running server.

**Test boundary.** Local tests generate disposable keys and independently verify signatures on all five GET paths, permission checks, throttling, and rejection of redirects and bad credentials. The recorded MCP demo uses public mode. A live production credential check requires your own local key.

## From a trade description to a ticket

ChatGPT handles the conversation. The Go tool accepts exact identifiers and user terms. A sample request is “Draft a buy limit for 12 Yes on Jon Ossoff in the 2028 US presidential election at 16 cents.” This is a verification example only.

1. Use Kalshi search to find candidate events and outcomes. Confirm the election, year and person against the rules. A truncated search page cannot establish uniqueness. Ask for clarification if needed. Never derive a side, price or quantity from a quote.
2. When outcomes compete, pass two or three exact candidates to `draft_buy_limit`, for example `{"tickers":["KXPRESPERSON-28-JOSS","KXPRESPERSON-28-MRUB"]}`. The tool shows the verified differences, asks which ticker to use and stops before pricing. Narrow larger sets in conversation. Only the client sees the user's intent and discovery results. The server cannot detect an omitted alternative or cap.
3. After the choice, call the same tool with one ticker and the user's explicit terms. Preserve any cap on every call. The Go server looks up the exact ticker again. Extra market fields are rejected.

```json
{"tickers":["KXPRESPERSON-28-JOSS"],"side":"yes","limit":"0.16","quantity":12,"all_in_cap":"1.92"}
```

Use lowercase `yes` or `no`. The limit is the price **of that side**. Dollar amounts are strings with a leading digit and up to four fractional digits. Quantity is an integer from 1 through 1,000,000, a local arithmetic guard. Omit `all_in_cap` only when no cap was specified. No automatic rounding or resizing. For a blocked result, show the reason and known amounts. Never silently remove a constraint.

4. Show the complete ticket. Open the event on [Kalshi](https://kalshi.com/), select the exact outcome and buy side, check rules, eligibility, status, close time, limit units, quantity and actual fees in the form. The link has no order parameters. The example [event link](https://kalshi.com/events/kxpresperson-28) was verified against Kalshi's canonical event page. Other event links use the same route with the exchange's event ID. There is no per-draft web page fetch.

## What the probes settled

* **Discovery.** Kalshi search returned candidate tickers in this client. On 2026-12-20 at 00:53 UTC, [connector get_market](testdata/connector.json) and [public GetMarket](testdata/joss.json) agreed on KXPRESPERSON-28-JOSS, KXPRESPERSON-28, binary, Jon Ossoff, active, 2029-11-07 15:00 UTC and the resolution rules. The market can close early. Only the public record supplied price_ranges. The $0.001 edge step changes to $0.01 between $0.10 and $0.90. Search stays in the connector. The server accepts ticker candidates, revalidates the market and reads event and series fee metadata only as needed.
* **Quote.** The connector returned a null quote timestamp. Kalshi's HTTP date and market updated_time cannot establish quote age. Quotes are reported unavailable and bid, ask and last trade are omitted. The user limit alone drives the premium. A stale or undated HTTP snapshot blocks market verification. Even fresh public responses may lag the exchange by seconds.
* **Transport.** Before building the tool, a minimal SDK echo server and independent Python standard-library process completed the stdio round trip. The final binary passed the same exchange. No remote MCP connection or automatic ChatGPT handoff was tested.
* **Next decision.** Choose whether to connect the local process to ChatGPT. [OpenAI's connection guide](https://developers.openai.com/apps-sdk/deploy/connect-chatgpt/) (checked 2026-12-20) describes Secure MCP Tunnel for stdio when available to the workspace. The smallest test would connect that tunnel to the binary, add it as a custom MCP server, and try both a two-outcome prompt and a capped prompt alongside the existing connector. Check the arguments for exact ticker, side, price, quantity and cap. Otherwise a reachable HTTPS Streamable HTTP endpoint would require separate work. No tunnel, provider, release or deployment was configured.

## Preview and fee limits

Kalshi's [signed-out buy-limit form](testdata/preview.json) was accessible. The event and Jon Ossoff outcome matched the API and page image identifier KXPRESPERSON-28-JOSS. The form had Yes selected, accepted 12 shares at 16¢ and flagged 16.5¢ with “Whole cents only in this range”. It showed $2.04 cost with “Includes a fee of $0.12”. Subtraction gives $1.92 premium, independently equal to 12 × $0.16. No signed-in review, submission or fill was attempted.

For a single taker fill at that price, the published general formula gives 0.07 × 12 × 0.16 × 0.84 = $0.112896. Rounding up the debit at direct-member precision gives a $0.1129 fee and $2.0329 total. At whole-cent precision it gives $0.12 and $2.04, matching the form. The display alone cannot establish what an account would be charged.

The estimate supports quadratic and quadratic_with_maker_fees with multiplier 1 only, after checking event overrides first. Other models, incomplete data and unsupported multipliers give “Fee unknown”. No broker charges are estimated. The [schedule, terms and precision notes](testdata/sources.md) record the rules used. Recheck those assumptions if the schedule changes.

**All hard caps block in this version.** A premium above the cap already fails. Otherwise the estimate covers just one fill. Whole orders can receive fractional fills at different prices, with maker/taker differences and per-fill rounding and rebates. These public reads give no guaranteed fee ceiling for the lifetime of a resting order or account-specific charges. A ready uncapped draft means the ticket can be reviewed manually. It makes no claim about affordability or execution.

The [synthetic half-cent market](testdata/half.json) exercises a separate documented grid. 12 × $0.425 = $5.10 before fees. With fees unknown, $5.10 all-in is blocked. The captured election market rejects $0.425 in its center band.

## Read boundary

Each call has a six-second deadline, at most three application GETs, a 64 KiB body limit per response, a 30-second HTTP freshness check and no redirects. Authenticated startup has its own six-second deadline for two additional GETs with the same response bounds. Only these paths on `https://external-api.kalshi.com/trade-api/v2` are used.

* `/api_keys` to verify the configured key has only read scope at signed startup
* `/account/limits` to verify the read budget at signed startup
* `/markets/{ticker}` for each candidate
* `/events/{event_ticker}?exclude_markets=true` for current overrides and series identity
* `/series/{series_ticker}` when the event has no override

The server validates identifiers, requires active status and an open trading window, and checks that the full price grid is consistent. It uses integer ten-thousandths of a dollar. Missing or malformed bands, unsupported contracts and off-grid prices fail closed. No general URL input, background work or write tool exists.
