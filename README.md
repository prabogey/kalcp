# Kalcp

A local [Model Context Protocol](https://modelcontextprotocol.io/) server that turns an exact Kalshi binary contract, buy side, limit and quantity into a ticket you can check by hand.

**Draft only. No order placed.** Kalcp has one read-only tool, `draft_buy_limit`. It checks the exchange's price grid, calculates the maximum premium and explains fee uncertainty. You decide whether to enter anything on Kalshi.

[Try the demo](#try-the-demo) · [Connect a client](#connect-a-client) · [Agent setup](docs/setup.md) · [Tool reference](#tool-reference) · [Authentication](docs/authentication.md) · [Contributing](CONTRIBUTING.md)

## Try the demo

Use **Go 1.25+** and **Python 3.9+**. Python uses only the standard library and is optional for the server. The first build may download Go dependencies. The example itself uses fictional markets, ignores account credentials and never contacts Kalshi.

```sh
git clone --depth 1 https://github.com/prabogey/kalcp.git
cd kalcp
go mod download
python3 scripts/demo.py
```

The script launches a local server, lists its tools and checks two drafts. You can also [read the recorded MCP exchange](docs/transcript.txt) or print it with `python3 scripts/demo.py --jsonrpc`.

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

## Connect a client

Build the example server first. These commands use a POSIX shell.

```sh
go build -o ./kalcp-example ./examples/offline
pwd
```

For clients that use `mcpServers`, replace the path below with the absolute path to the binary. Other clients may label the same settings **stdio**, **command** and **arguments**. On Windows, build with an `.exe` suffix and use a Windows path with escaped backslashes in JSON.

```json
{
  "mcpServers": {
    "kalcp": {
      "command": "/absolute/path/to/kalcp-example",
      "args": []
    }
  }
}
```

Restart your client and confirm it lists `draft_buy_limit`. Try this prompt.

> Use Kalcp to draft a buy limit on DEMO-FAIR-RAIN. Buy 12 Yes at $0.425 per contract. My all-in cap is $5.10. Show the full result.

To test ambiguity, compare `DEMO-RACE-RED` and `DEMO-RACE-BLUE`. The tool should ask you to choose before calculating a premium.

See the [agent setup guide](docs/setup.md) for Claude Code, Claude Desktop, Codex, ChatGPT via Secure MCP Tunnel, and other stdio clients. Only local stdio has been tested. This repository includes no hosted endpoint.

## Using the live server

Review [Kalshi's Developer Agreement](https://kalshi.com/developer-agreement) and [Data Terms](https://kalshi-public-docs.s3.amazonaws.com/kalshi-data-terms-of-service.pdf) before connecting real markets. The agreement limits API use to a member's own trading and restricts data sharing, facilitating other members' trading and public disclosures. Use the offline example for shared demos. Check permissions before sending live results to any third party, including a remote AI client. Never share a key or run one authenticated instance for friends.

```sh
go build -o ./kalcp .
```

Point your local client at the absolute path to `kalcp` instead of `kalcp-example`. The live binary uses production market data and accepts real market tickers. **Public reads need no keys.** For optional [signed reads](docs/authentication.md), choose the live server's **`setup` MCP prompt**. It takes no arguments and tells the agent the current mode. Clients without a prompt menu can use the [same instructions](internal/mcpserver/agent-setup.md).

If your agent can install tools, give it this request.

> Help me install [Kalcp](https://github.com/prabogey/kalcp) using its setup guide. Connect in public mode and confirm you can see `draft_buy_limit`. Ask whether I want signed read-only access. Only use private credential controls that keep values out of chat and model context, or guide me through local setup. Never ask me to paste or attach keys here.

### Draft a ticket

- **Find the contract.** Use an available market search connector or supply the exact market ticker. Kalcp checks supplied candidates. It cannot discover alternatives omitted by the client.
- **Check the draft.** Verify the outcome, side, quantity, limit, expiration and fees. Kalcp never rounds a limit or changes quantity. The scheduled close can move earlier.
- **Enter manually.** The event link opens Kalshi. Select the exact outcome yourself. The link contains no order parameters. Kalcp has no order, balance, position or alert tools.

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

Use decimal strings with a leading digit and up to four decimal places for money. Do not pass market status, quotes, URLs or credentials. Comparison needs only `tickers`. After the user chooses, send a new request with one ticker and the explicit terms.

**Ready** means the uncapped ticket passed the available checks for manual review. It says nothing about funds, eligibility or execution. **Every hard cap currently blocks.** A single-fill estimate cannot guarantee the total across partial fills, fee changes and account-specific charges. Quotes are unavailable because the market response does not establish quote age. See [validation and fees](docs/validation.md) for the exact rules.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| The binary appears to wait | It reads JSON-RPC on stdin. Start it through the MCP client or use the demo script. |
| The tool is missing | Confirm the executable path, restart the client and check stderr. Use the offline binary to isolate account configuration. |
| Invalid limit | Compare the exact decimal with the returned price bands. Ask for a new limit if necessary. |
| Stale market or timeout | Check connectivity and the system clock. Request a fresh draft. |
| Authentication or rate-limit error | See the [account troubleshooting steps](docs/authentication.md#troubleshooting). |

## Development and licensing

[Contributing](CONTRIBUTING.md) covers the package layout, test commands and dependency review. [Security](SECURITY.md) describes the data boundary and how to report issues.

Kalcp is an independent project. It is unaffiliated with Kalshi. Original project code is available under the [MIT License](LICENSE). Dependencies retain their [own licenses](THIRD_PARTY_NOTICES.md). The code license grants no rights to exchange data, trademarks or API access.
