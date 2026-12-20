# Kalcp

A local [Model Context Protocol](https://modelcontextprotocol.io/) server that turns an exact Kalshi binary contract, buy side, limit and quantity into a ticket you can check by hand.

**Draft only. No order placed.** Kalcp has one read-only tool, `draft_buy_limit`. It checks the exchange's price grid, calculates the maximum premium and explains fee uncertainty. You decide whether to enter anything on Kalshi.

[Supported computers](docs/distribution.md) · [Installation](docs/installation.md) · [Try the demo](#try-the-demo) · [Tool reference](#tool-reference) · [Authentication](docs/authentication.md) · [Contributing](CONTRIBUTING.md)

## Install through chat

Ask an assistant that can run commands on the computer where you use Codex or Claude Code.

> Install Kalcp from https://github.com/prabogey/kalcp

**Agents should follow [AGENTS.md](AGENTS.md).** On Apple silicon Macs, your assistant downloads the latest verified [canary release](docs/releases.md), registers Kalcp and checks its one drafting tool. Review host approvals in chat. You need no Go compiler, checkout or configuration edits.

**Stay public** to draft tickets without signing in. A new default installation starts here. A repeat install keeps your existing access.

**Connect Kalshi** to use your account’s read allowance. You can also ask for both steps at once.

> Install Kalcp from https://github.com/prabogey/kalcp and connect my Kalshi account.

Kalcp opens a temporary setup tab on this computer. Copy the public key, register it in [Kalshi API Keys](https://kalshi.com/account/profile) with **Read** alone, then paste the **API Key ID** into Kalcp’s masked field. Never send it in chat. The private key stays on the computer. Select **Verify and connect**. After success you can close setup. Restart your client if an existing chat still shows public mode.

Prebuilt downloads support Apple silicon Macs only. [Source preparation](docs/installation.md#source-preparation) remains available on macOS, Windows and Linux. New account registration needs a graphical desktop and browser. Mobile installation and pairing are unavailable. See [examples and recovery](docs/installation.md) and [platform requirements](docs/distribution.md).

### Update or roll back

> Update Kalcp to the latest canary and verify which commit this chat is running.

You can also request the latest stable release, pin a published tag or full
commit, or say “Roll Kalcp back offline.” Updates reuse your client registration
and access mode. A new session may be needed to load the installed version.
See [release selection and rollback](docs/releases.md).

### Draft a ticket

Replace the placeholder with an exact market ticker from Kalshi or your existing connector.

> Use Kalcp to draft a buy limit for 12 Yes contracts on [market ticker] at $0.16 each. Show the rules, maximum premium and fee assumptions.

Check the outcome, limit, quantity, close time and fees on Kalshi. The event link opens Kalshi without pre-filling an order. Kalcp has no order, balance, position or alert tools. Your existing connector stays separate.

## Try the demo

> Show me Kalcp’s offline demo. Explain the difference between the ready and blocked drafts.

The [recorded example](docs/transcript.txt) uses fictional markets and needs no account. The agent can also [run it locally](CONTRIBUTING.md#offline-example) without contacting Kalshi.

| Fictional request | Maximum premium | Result |
| --- | ---: | --- |
| Buy 12 Yes at $0.16 on the Red team | $1.92 | **Ready for manual review** |
| Buy 12 Yes at $0.425 on rain, with $5.10 all-in | $5.10 | **Blocked** because the premium uses the entire cap and fees are unknown |

### What a blocked draft looks like

```text
OFFLINE EXAMPLE
Draft only. No order placed.
BLOCKED — Cannot guarantee all-in cap $5.10. No verified fee ceiling across partial fills and future fee changes.
BUY YES LIMIT $0.425 each | increment $0.005 | 12 contracts
Maximum premium before fees $5.10
Fee unknown — could not verify event or series fees.
```

The full response also shows the exact ticker, outcome, rules, status, close time, price bands and quote availability. All examples in the current tree are synthetic.

For existing manual installations and other clients, see [client compatibility](docs/setup.md).

## Tool reference

The client calls `draft_buy_limit` with a JSON object. These identifiers work in the offline example.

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
| `limit` | String | Dollar price of the chosen side, strictly between 0 and 1, on the market grid. |
| `quantity` | Integer | 1 through 1,000,000 whole contracts. The upper bound is a local arithmetic safeguard. |
| `all_in_cap` | Optional string | Nonnegative dollar cap including fees. Preserve it on every call when specified. |

Use decimal strings with a leading digit and up to four decimal places for money. Do not pass market status, quotes, URLs or credentials. Kalcp only checks supplied candidates. Comparison needs only `tickers`. After the user chooses, send a new request with one ticker and the explicit terms.

**Ready** means the uncapped ticket passed the available checks for manual review. It says nothing about funds, eligibility or execution. **Every hard cap currently blocks.** A single-fill estimate cannot guarantee the total across partial fills, fee changes and account-specific charges. Quotes are unavailable because the market response does not establish quote age. See [validation and fees](docs/validation.md) for the exact rules.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| The binary appears to wait | It reads JSON-RPC on stdin. Start it through the MCP client or use the demo script. |
| The tool is missing | Ask your agent to check Kalcp registration and reload the client. A new chat may be needed. |
| Invalid limit | Compare the exact decimal with the returned price bands. Ask for a new limit if necessary. |
| Stale market or timeout | Check connectivity and the system clock. Request a fresh draft. |
| Authentication or rate-limit error | See the [account troubleshooting steps](docs/authentication.md#troubleshooting). |

## Development and licensing

[Contributing](CONTRIBUTING.md) covers the package layout, test commands and dependency review. [Security](SECURITY.md) describes the data boundary and how to report issues.

Review [Kalshi's Developer Agreement](https://kalshi.com/developer-agreement), [Data Terms](https://kalshi-public-docs.s3.amazonaws.com/kalshi-data-terms-of-service.pdf) and your client's data handling before using live markets.

Kalcp is an independent project. It is unaffiliated with Kalshi. Original project code is available under the [MIT License](LICENSE). Dependencies retain their [own licenses](THIRD_PARTY_NOTICES.md). The code license grants no rights to exchange data, trademarks or API access.
