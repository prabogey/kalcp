# Kalcp

Find a Kalshi market, check the price and read its settlement rules from a local [Model Context Protocol](https://modelcontextprotocol.io/) client. Kalcp also prepares buy-limit tickets for manual review. **All five tools are read-only. Kalcp cannot place orders.**

[Supported computers](docs/distribution.md) · [Installation](docs/installation.md) · [Try the demo](#try-the-demo) · [Tool reference](#tool-reference) · [Authentication](docs/authentication.md) · [Contributing](CONTRIBUTING.md)

## Install through chat

Ask an assistant that can run commands on the computer where you use Codex or Claude Code.

> Install Kalcp from https://github.com/prabogey/kalcp

**Agents should follow [AGENTS.md](AGENTS.md).** On Apple silicon Macs, your assistant downloads the latest verified [canary release](docs/releases.md), registers Kalcp and checks all five read-only tools. Review host approvals in chat. You need no Go compiler, checkout or configuration edits.

**Stay public** to search, read snapshots and draft tickets without signing in. A new default installation starts here. A repeat install keeps your existing access.

**Connect Kalshi** to request timestamped ticker updates and use your account’s read allowance. You can also ask for both steps at once.

> Install Kalcp from https://github.com/prabogey/kalcp and connect my Kalshi account.

Kalcp opens a temporary setup tab on this computer. Copy the public key, register it in [Kalshi API Keys](https://kalshi.com/account/profile) with **Read** alone, then paste the **API Key ID** into Kalcp’s masked field. Never send it in chat. The private key stays on the computer. Select **Verify and connect**. After success you can close setup. Restart your client if an existing chat still shows public mode.

Prebuilt downloads support Apple silicon Macs only. [Source preparation](docs/installation.md#source-preparation) remains available on macOS, Windows and Linux. New account registration needs a graphical desktop and browser. Mobile installation and pairing are unavailable. See [examples and recovery](docs/installation.md) and [platform requirements](docs/distribution.md).

### Update or roll back

Maintainers [publish Apple silicon binaries manually](docs/releases.md#publish-a-binary). The latest canary can lag behind `main`.

> Update Kalcp to the latest canary and verify which commit this chat is running.

You can also request the latest stable release, pin a published tag or full
commit, or say “Roll Kalcp back offline.” Updates reuse your client registration
and access mode. A new session may be needed to load the installed version.
See [release selection and rollback](docs/releases.md).

### Look up a market

> Use Kalcp to find the Red vs Blue relay. Show me the price for Red to win, when you checked it and what happens in a tie.

The assistant can search and read quotes without an order size or limit. If several contracts fit, compare the event, outcome, closing time and exact ticker. For a deeper look, ask how many contracts are available at the best prices.

Public quotes are snapshots. **Retrieved** tells you when Kalcp read the response. The exchange may have cached prices for several seconds. With signed access, ask for a live quote to wait for one timestamped ticker update. A quiet market can time out. You can still request a snapshot separately.

### Draft a ticket

Replace the placeholder with an exact market ticker from the search results.

> Use Kalcp to draft a buy limit for 12 Yes contracts on [market ticker] at $0.16 each. Show the rules, maximum premium and fee assumptions.

You can also leave out the limit. Kalcp uses the selected side’s ask from the latest market snapshot. Prices may be delayed and the full quantity may not fill.

- **“Buy $20 worth of YES”** gives 30 contracts at a 66¢ ask, with $19.80 in premium and $0.20 unallocated. Fees are extra and can bring the total above $20.
- **“Buy 50 shares of YES”** keeps all 50 contracts. At 66¢, that’s up to $33 before fees.

Say “including fees” to set a separate all-in cap. Kalcp warns when it cannot guarantee that cap. See [dollar budget examples](docs/validation.md#dollar-budgets).

Check the outcome, limit, quantity, close time and fees on Kalshi. The event link opens Kalshi without pre-filling an order. Kalcp has no order, balance, position or alert tools. Your existing connector stays separate.

## Try the demo

> Show me Kalcp’s offline demo. Explain the difference between the ready and blocked drafts.

The [recorded example](docs/transcript.txt) uses fictional markets and needs no account. The agent can also [run it locally](CONTRIBUTING.md#offline-example) without contacting Kalshi.

| Fictional request | Maximum premium | Result |
| --- | ---: | --- |
| Buy 12 Yes at $0.16 on the Red team | $1.92 | **Ready for manual review** |
| Buy $1.75 worth of Yes on the Red team | $1.70 | **Ready** for 10 at the 17¢ ask with 5¢ unallocated |
| Buy 50 Yes on rain | $21.25 | **Ready** at the 42.5¢ ask with fees and total unknown |
| Buy 12 Yes at $0.16 on the Red team with $1.92 all-in | $1.92 | **Blocked** because the $2.04 whole-cent estimate exceeds the cap |

A blocked draft explains what prevented verification. Check the exact ticker, status, closing time, price increments and complete rules before entering anything manually.

In the $1.75 example, the 5¢ left over stays out of the cost. If all ten contracts
fill at 17¢ and YES wins at $1 each, the potential payout is $10.00. At whole-cent
precision the estimated cost is $1.80 including fees, leaving $8.20 estimated
net profit. The card also shows the direct-member estimate. With unknown fees,
the payout can still be shown, but the total cost and net profit are unknown.

For existing manual installations and other clients, see [client compatibility](docs/setup.md).

## Tool reference

Each tool returns readable Markdown and structured fields. Clients that support
[MCP Apps](https://modelcontextprotocol.io/extensions/apps/overview) can also
show results as cards. Compare bid and ask sizes or expand settlement rules
and price bands. A displayed card can carry the whole answer.

Intermediate searches open no card. A matchup overview can include both
outcomes. When several contracts still fit a request for one, choose by
date, outcome and exact ticker in chat. Ask to browse for a full list of
matches. Some clients show that list in text.

Cards display the returned snapshot. They never refresh prices in the background,
submit orders or ask for credentials. Request a new quote to update the prices.
Clients without cards keep the same text and data workflow.

These examples use fictional contracts from the offline server.

| Tool | Example arguments | What to look for |
| --- | --- | --- |
| `search_markets` | `{"query":"Red vs Blue","purpose":"browse","limit":5}` | Use `contract` (default) to find one outcome, `overview` for a matchup or `browse` to list candidates. A partial search can miss matches. Narrow with `series_ticker`. |
| `get_market` | `{"ticker":"DEMO-RACE-RED"}` | Rules, trading window, status and price bands. |
| `get_quote` | `{"ticker":"DEMO-RACE-RED"}` | Bid, ask and last trade. Add `"live":true` for a signed ticker update on a connected server. |
| `get_orderbook` | `{"ticker":"DEMO-RACE-RED","depth":3}` | Price levels and available sizes on both sides. |
| `draft_buy_limit` | See below | Terms, premium, fees, potential payout, estimated net profit if the side wins and any blocking reason. |

An ask is an offered price. The last trade can differ. Price-implied percentages and American odds express the price before fees and assume a binary payout. Read the rules for ties and other special settlements. Quotes and displayed quantities can change before a trade.

### Draft arguments

```json
{
  "tickers": ["DEMO-RACE-RED"],
  "side": "yes",
  "limit": "0.16",
  "quantity": 12
}
```

| Field | Type | Meaning |
| --- | --- | --- |
| `tickers` | Array of strings | One exact ticker for drafting. Two or three distinct tickers for comparison only. |
| `side` | String | Explicit `yes` or `no` for a draft. |
| `limit` | Optional string | Dollar price of the chosen side, strictly between 0 and 1, on the market grid. Omit for the snapshot ask. |
| `quantity` | Integer | Exact number of whole contracts, from 1 through 1,000,000. Use this or `premium_budget`. |
| `premium_budget` | String | Maximum dollars for contracts before fees. Kalcp rounds the quantity down to whole contracts and shows the unused budget. |
| `all_in_cap` | Optional string | Explicit nonnegative dollar ceiling including fees. Preserve it on every revision. Omit for ordinary premium budgets. |

Use decimal strings with a leading digit and up to four decimal places for money. Do not pass market status, quotes, URLs or credentials. The draft tool checks only supplied candidates. Comparison needs only `tickers`. After the user chooses, send a new request with one ticker and the explicit terms.

**Ready** means the ticket is available for manual review. It says nothing about funds, eligibility or execution. An explicit cap blocks a draft if the premium or estimated whole-cent total exceeds it. Variable or unknown fees alone produce a warning. Check the final total on Kalshi. See [validation and fees](docs/validation.md) for the exact rules.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| The binary appears to wait | It reads JSON-RPC on stdin. Start it through the MCP client or use the demo script. |
| Tools are missing | Ask your agent to check Kalcp registration and reload the client. A new chat may be needed. |
| Invalid limit | Compare the exact decimal with the returned price bands. Ask for a new limit if necessary. |
| Stale market or timeout | Check connectivity and the system clock. Retry the read or request a fresh draft. |
| Authentication or rate-limit error | See the [account troubleshooting steps](docs/authentication.md#troubleshooting). |

## Development and licensing

[Contributing](CONTRIBUTING.md) covers the package layout, test commands and dependency review. [Security](SECURITY.md) describes the data boundary and how to report issues.

Review [Kalshi's Developer Agreement](https://kalshi.com/developer-agreement), [Data Terms](https://kalshi-public-docs.s3.amazonaws.com/kalshi-data-terms-of-service.pdf) and your client's data handling before using live markets.

Kalcp is an independent project. It is unaffiliated with Kalshi. Original project code is available under the [MIT License](LICENSE). Dependencies retain their [own licenses](THIRD_PARTY_NOTICES.md). The code license grants no rights to exchange data, trademarks or API access.
