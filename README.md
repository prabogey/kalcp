# Kalcp

A local [Model Context Protocol](https://modelcontextprotocol.io/) server that turns an exact Kalshi binary contract, buy side, limit and quantity into a ticket you can check by hand.

**Draft only. No order placed.** Kalcp has one read-only tool, `draft_buy_limit`. It checks the exchange's price grid, calculates the maximum premium and explains fee uncertainty. You decide whether to enter anything on Kalshi.

[Phone and desktop](docs/distribution.md) · [Installation](docs/installation.md) · [Try the demo](#try-the-demo) · [Tool reference](#tool-reference) · [Authentication](docs/authentication.md) · [Contributing](CONTRIBUTING.md)

## Ask your agent to install Kalcp

From your computer or phone, use a coding agent that can install tools on your chosen host. On a phone, select a connected computer in Codex or use Claude Code Remote Control. See [supported clients and limits](docs/distribution.md).

> Install https://github.com/prabogey/kalcp on the host running this agent. Read AGENTS.md, offer public or signed read-only access, register the server and verify `draft_buy_limit`. Keep credentials out of chat.

Each user runs their own copy. The client starts Kalcp over stdio as needed. Public reads work without a Kalshi key. Signed reads can use the user's account budget. Both modes draft the same tickets.

### Run setup yourself

You'll need [Go 1.25+](https://go.dev/dl/) on the host running the MCP client.

```sh
git clone --depth 1 https://github.com/prabogey/kalcp.git
cd kalcp
```

Choose one command from the repository root for signed access. **For a keyless install**, add `--public`, for example `go run ./cmd/setup --client codex --public`.

| Client | Install and verify |
| --- | --- |
| Codex | `go run ./cmd/setup --client codex` |
| Claude Code | `go run ./cmd/setup --client claude` |
| Other local stdio client | `go run ./cmd/setup --client json` prints settings to merge |

For signed access, find **API Keys** in [Kalshi profile settings](https://kalshi.com/account/profile). Use a dedicated production key with only the `read` scope. Keep its private file outside the repository, with owner-only access. Setup prompts for the key ID and file path. Both inputs are hidden. It verifies the account's read permissions and checks MCP tool discovery before installing. Your private key stays in its original file. Restart the client and look for `draft_buy_limit`. The optional `setup` MCP prompt reports the connection mode and accepts no arguments. See the [installation guide](docs/installation.md) for terminal handoff, updates, key rotation and removal.

### Draft a ticket

Replace the placeholder with an exact market ticker from Kalshi or your existing connector.

> Use Kalcp to draft a buy limit for 12 Yes contracts on [market ticker] at $0.16 each. Show the rules, maximum premium and fee assumptions.

Check the outcome, limit, quantity, close time and fees on Kalshi. The event link opens Kalshi without pre-filling an order. Kalcp has no order, balance, position or alert tools. Your existing connector stays separate.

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

### Connect the offline example to a client

Build the example server first. These commands use a POSIX shell.

```sh
go build -o ./kalcp-example ./examples/offline
pwd
```

For clients that use `mcpServers`, replace the path below with the absolute path to the binary. Other clients may label the same settings **stdio**, **command** and **arguments**. On Windows, build with an `.exe` suffix and use a Windows path with escaped backslashes in JSON.

```json
{
  "mcpServers": {
    "kalcp-demo": {
      "command": "/absolute/path/to/kalcp-example",
      "args": []
    }
  }
}
```

Restart your client and confirm it lists `draft_buy_limit`. Try this prompt.

> Use kalcp-demo to draft a buy limit on DEMO-FAIR-RAIN. Buy 12 Yes at $0.425 per contract. My all-in cap is $5.10. Show the full result.

To test ambiguity, compare `DEMO-RACE-RED` and `DEMO-RACE-BLUE`. The tool should ask you to choose before calculating a premium.

**Manual live configuration.** Build with `go build -o ./kalcp .` and point your client to the absolute path of this executable. With no `--config` and all credential variables unset, it uses unsigned public reads. See [authentication](docs/authentication.md) for signed startup and the [client guide](docs/setup.md) for the Claude Code plugin, public mode and ChatGPT compatibility. Only local stdio has been tested.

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
| The tool is missing | Confirm the executable path, restart the client and check stderr. Use the offline binary to isolate account configuration. |
| Invalid limit | Compare the exact decimal with the returned price bands. Ask for a new limit if necessary. |
| Stale market or timeout | Check connectivity and the system clock. Request a fresh draft. |
| Authentication or rate-limit error | See the [account troubleshooting steps](docs/authentication.md#troubleshooting). |

## Development and licensing

[Contributing](CONTRIBUTING.md) covers the package layout, test commands and dependency review. [Security](SECURITY.md) describes the data boundary and how to report issues.

Review [Kalshi's Developer Agreement](https://kalshi.com/developer-agreement), [Data Terms](https://kalshi-public-docs.s3.amazonaws.com/kalshi-data-terms-of-service.pdf) and your client's data handling before using live markets.

Kalcp is an independent project. It is unaffiliated with Kalshi. Original project code is available under the [MIT License](LICENSE). Dependencies retain their [own licenses](THIRD_PARTY_NOTICES.md). The code license grants no rights to exchange data, trademarks or API access.
