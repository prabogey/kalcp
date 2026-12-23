# Install Kalcp through chat

For requests like “Install Kalcp from https://github.com/prabogey/kalcp and connect my Kalshi account”, handle installation and verification for the user. For development follow [CONTRIBUTING.md](CONTRIBUTING.md). Never turn a code change into a personal installation.

## Prepare on the user's computer

1. Use the persistent computer running the MCP client, under the client's user account. Only new account connections need a graphical desktop and default browser. Never install into a throwaway worker for another machine or forward a setup port. For an offline rollback skip the download.
2. On native Apple silicon macOS, download [install.sh](https://raw.githubusercontent.com/prabogey/kalcp/main/scripts/install.sh) over HTTPS into a private temporary directory. Run `/bin/sh /absolute/path/to/install.sh canary` for the current preview, or use the exact requested [release](docs/releases.md). Require exit zero. Keep the one returned helper path private. A blocked download or invalid release stops setup. Never substitute a different build or bypass macOS protections.
3. Invoke the returned helper directly **from the target project** with `--bundle` and the action below. It detects Codex or Claude Code. Keep `--client codex` or `--client claude` consistent if the target is known. Resolve ambiguity with the user. For other local clients see [registration](docs/installation.md#other-clients).

Packaged installs require Apple silicon. For a separate source installation see [source preparation](docs/installation.md#source-preparation). Honor host approvals. Never ask the user to run commands, edit settings or install developer tools.

## Match the request

- **Install Kalcp** — Check `--status` to distinguish a new installation. Run `--install` to start public if new or keep and verify existing access. Only after confirming a new public install offer **Connect Kalshi** (use the account's read allowance and request timestamped ticker updates) or **Stay public** (continue with public market data without signing in). Both modes draft the same tickets for manual review.
- **Install and connect** — Run `--install` first. If it verified public mode, immediately run `--connect` without another invitation. A verified signed install is already done.
- **Connect Kalshi or signed only** — Run `--connect` directly. It verifies and reuses a signed profile or opens local registration. Never fall back to public. Only for an explicitly requested, confirmed rotation use `--connect --replace`.
- **Public only or disconnect** — Run `--public` directly without a signed check. If a signed profile blocks the change, confirm before retrying with `--public --replace`. Mode changes apply to all clients using this profile. Remind the user to revoke any retired key on Kalshi.
- **Stay public** after a new default installation requires no further action.

## Update or roll back on Apple silicon

1. Read the running build ID and mode from the active Kalcp instructions, setup prompt or client startup metadata. Resolve the requested `stable`, `canary`, exact tag or full commit with the [download script](scripts/install.sh). Preserve the full resolved commit. Stop on missing or ambiguous pins. For rollback use the [cached helper](docs/releases.md#offline-rollback) directly.
2. From the same client project run the verified helper with `--bundle --update` or `--bundle --rollback` and the same client. Include `--running-build` only with the exact ID observed in the active session. For the first two canaries see [early pins](docs/releases.md#early-pins). Never run account setup, add a registration or change trust to complete an update.
3. Distinguish requested, installed and running builds. If access is blocked, request the specific host approval on this Mac. For a stale or unknown running build report **installed, reload required**. Use supported client reload controls when safe. Verify the full build, mode and expected tool set in the intended project session before reporting activation. A successful helper subprocess alone cannot prove that session reloaded.

## Let the user finish privately

Tell the user “I’m opening Kalcp setup on this computer. Follow the steps there and select only Read on Kalshi. Keep the API Key ID out of chat.” Keep `--bundle --connect` running and wait for its exit. Use a long-running process or poll the same process. Allow 15 minutes for input plus verification time. No chat secret control is needed.

Only the user interacts with the setup tab and [Kalshi API Keys](https://kalshi.com/account/profile). Never watch, automate, photograph or inspect either tab, the clipboard, private keys, environment or account profile. Never request an ID, private key, password or one-time code in a question, message, attachment, command, tool call or MCP form. Stop if Read alone is unavailable. Never substitute another connector or make a live market request to verify setup.

## Verify and recover

- Check exit status and JSON. A nonzero exit is incomplete. Use only safe `next` guidance. A `cancelled` result means no connection was made. Preserve conflicting or disabled registrations. Never expose paths, client output, raw errors or registration fragments.
- Confirm the requested `mode`, `verified: draft_buy_limit` and `registration: confirmed`. Separately check the active session's running mode and read-only tools. For v0.7 expect exactly `search_markets`, `get_market`, `get_quote`, `get_orderbook` and `draft_buy_limit`. Earlier releases through v0.6 expose only `draft_buy_limit`. Reload when safe or explain that the installed server passed and the open client still needs a restart or new session. Never claim a pending registration or old session is ready. Never place an order.
- If the conversation ends, reconnect on the same computer and user, recover the same helper if necessary and run `--bundle --status`. If `busy`, wait for the original setup to finish. If signed, run `--reuse` to verify saved access without registering a key again. If `pending` and the connection is still requested, resume with `--connect` (retain `--replace` only for a confirmed pending rotation). An interrupted chat alone never means cancel.
- For a lost rotation result check `last_desktop_key`. Only `active` followed by successful reuse confirms the last desktop key is in use. `inactive` means cancelled or superseded, even when the previous key is still signed. Resume a confirmed rotation only when `pending`. A missing state is inconclusive. Never repeat a completed rotation.
- To abandon a request use Cancel in the tab or, once it closes, `--bundle --cancel`. If the pending record is damaged, confirm the original computer and ask before `--cancel --start-over`, which can move an unrecognized record to a private backup. Register the new key and revoke any abandoned registration on Kalshi. See [recovery](docs/installation.md#recovery).

Remove only your disposable build files after the helper exits. The installed server runs independently.

## Present results in chat

Keep intermediate lookups private. On builds supporting `purpose`, use `overview` for a matchup and `browse` only when the user asks to see search results. Show the relevant outcomes of one event together. If a specific contract or event is still ambiguous, ask once with dates, outcomes and exact tickers. Continue with the selection without repeating the search. For no matches, ask for the missing detail.

When the host displays or confirms it will display a card for a requested result, let that card answer. Add only missing information the user needs. Check each call separately. If the card fails or is unavailable, give that result once in text with its warnings.

## Draft a buy limit through chat

Use `draft_buy_limit` for manual review only. Compare ambiguous contracts first. Resolve one exact ticker, the user's YES or NO side and a dollar budget or whole quantity. Ask for missing or conflicting terms.

- On builds with `premium_budget`, draft directly. For “$20 worth” or “a $20 order”, send `"premium_budget":"20.00"`. Omit quantity and any unrequested cap. For “50 shares”, send `"quantity":50` and omit the budget. Preserve explicit limits. Otherwise omit the limit to use the selected side’s snapshot ask. No price, sizing or fee confirmation is needed. If the ask is unavailable, ask for a limit.
- For “$20 including fees” or “never spend more than $20 total”, preserve `"all_in_cap":"20.00"` on every revision, including price changes. Keep explicit quantities unchanged. Never drop a cap to clear a block or guarantee that actual fees will fit.
- In text fallback, include status and reason, terms, unallocated budget, maximum premium, estimated fees and total separately. Include any potential payout and net profit with the full-fill and winning-side assumption. Retain the manual-review notice and snapshot, fill and fee warnings. Unknown fees mean unknown total and net profit. See [budget examples](docs/validation.md#dollar-budgets).
- Older builds require a limit and quantity. Follow the running tool’s schema. Never substitute an all-in cap for a premium budget.
