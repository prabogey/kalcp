# Optional read-only access

[Chat setup](installation.md) · [Host requirements](distribution.md) · [Validation and fees](validation.md)

Public access is enough to check markets and draft tickets. Signing enables timestamped ticker updates and uses your account’s [read budget](https://docs.kalshi.com/getting_started/rate_limits). A separate Kalshi connector’s login cannot authorize this local server.

## Create a dedicated key

1. On the computer running Kalcp, ask “Connect my Kalshi account.” Kalcp opens a temporary local setup tab in your default browser. Existing signed access is checked and reused.
2. Choose **Copy public key**. The setup helper creates or resumes a local Ed25519 pair. Only the public part appears in the tab.
3. Choose **Open Kalshi API Keys**. Sign in directly on [Kalshi](https://kalshi.com/account/profile). Under **API Keys**, register your own public key in production. Paste the whole block including both PUBLIC KEY lines. Choose **Read** alone. Stop if that option is unavailable. Kalshi documents [public key registration](https://docs.kalshi.com/getting_started/api_keys) and [key scopes](https://docs.kalshi.com/api-reference/api-keys/create-api-key). Omitting scopes can grant write access.
4. Return to Kalcp's local tab. Paste the **API Key ID** shown by Kalshi into the masked field. Choose **Verify and connect**. No private key upload, password or login code belongs here. Never send credentials to the assistant. Decline any browser offer to save this field.
5. Select **Done**. If the browser keeps the tab open, close it. Your assistant can verify the installed connection. Restart the client if your chat still shows public mode.

Kalcp signs requests locally. Kalshi checks that the signature matches the registered key. The server checks that [key metadata](https://docs.kalshi.com/api-reference/api-keys/get-api-keys) contains exactly one matching ID with exactly `read` and validates a positive [read allowance](https://docs.kalshi.com/api-reference/account/get-account-api-limits). Even a read-only key may allow more access than Kalcp uses. Revoke exposed, unused or overly permissive keys in Kalshi's API Keys settings.

### Local setup and storage

Use a trusted single-user computer and browser. Kalcp opens a one-time page on an ephemeral IPv4 loopback port. The initial navigation must come directly from the desktop. Setup checks the host, origin, session token and a fresh token for each action. It closes the listener as soon as the tab connects. One local WebSocket remains until success, cancellation, tab close or timeout. The page ships inside the helper, disables caching and loads no remote assets. Only the Kalshi link opens another site.

The API Key ID travels over this socket to setup, then through a protected staging profile to the candidate server. It never goes in the URL, browser storage, command arguments, agent result, client registration or MCP. A successful check activates the profile. Setup verifies another server process from the installed paths and confirms the client entry before discarding backups. If either check fails, setup tries to restore the previous files. An interrupted setup can leave private staging files. Keep recovery copies if restoration fails.

Local peers can imitate browser headers. This design assumes a trusted local session. Other processes with the same file access, browser extensions, clipboard managers, password managers and device diagnostics may have access to sensitive data. Disable untrusted extensions, recording and clipboard sync. Never share the setup tab, forward the port or sync the installation folder.

| Platform | Per-user installation directory |
| --- | --- |
| macOS | `~/Library/Application Support/kalcp` |
| Windows | `%APPDATA%\kalcp` for the executable and profile. Generated keys and pending authorization stay under `%LOCALAPPDATA%\kalcp`. |
| Linux | `~/.config/kalcp` or `$XDG_CONFIG_HOME/kalcp` |

The managed directory contains the executable, a setup lock and a profile. A public profile stores only the selected mode. Signed profiles contain the ID and local key reference. Generated keys are unencrypted PKCS#8 PEMs protected by host access controls. On Unix the directory is owner-only (0700), with keys and profiles created at 0600. On Windows setup applies an owner-only inheritable access list. If a separate local directory cannot be secured, setup stops before generating a key. Existing keys keep their original paths. Keep the computer and backups secure. A pending key survives a dropped connection so you can resume. A private `last-desktop` file beside generated keys contains only a version and a digest of the latest desktop key’s randomly generated path. Status compares this with the active and pending paths to recover the outcome without returning any identifier. Cancelling or switching to public access invalidates the pending request. Rotation and disconnection preserve earlier key files. Revoke unused registrations and remove retired files only after confirming they are no longer needed.

Existing manually configured servers without a profile may still receive `KALSHI_API_KEY_ID` and `KALSHI_PRIVATE_KEY_PATH` from their private launcher. Kalcp accepts Ed25519 PKCS#8 or 2048-bit RSA PKCS#1 or PKCS#8, up to 16 KiB. Inline private keys are unsupported. An explicit `--config` overrides environment credentials. An invalid profile stops startup.

### Verify, rotate or disconnect

Ask the agent to recheck access, rotate the key or switch to public reads. It verifies changes before activating them. Reload the client and check the reported mode. Disconnecting locally does not revoke a key at Kalshi.

## What gets sent

Kalcp restricts REST requests to GETs under `https://external-api.kalshi.com/trade-api/v2`. No redirects are followed. Single-resource responses are limited to 64 KiB. A page of events and their nested markets can use up to 4 MiB. Signed startup, search and drafting each have a six-second deadline.

| When | Path | Purpose |
| --- | --- | --- |
| Signed startup | `/api_keys` | Kalshi returns metadata for all keys. The client compares the configured ID and scopes locally. |
| Signed startup | `/account/limits` | Verify the production account and read its token budget. |
| Discovery | `/events?status=open&with_nested_markets=true&limit=50` | Page through open events with an optional series ticker and an encoded continuation cursor. |
| Exact market | `/markets/{ticker}` | Read contract details or snapshot prices, or verify a contract for depth, a live quote or a draft. |
| Order book | `/markets/{ticker}/orderbook?depth=N` | Read up to 20 bid levels per side after verifying the contract. |
| Valid draft | `/events/{event_ticker}?exclude_markets=true` | Resolve the event's fee override and series. |
| No override | `/series/{series_ticker}` | Read the parent fee type and multiplier. |

Only an explicit `get_quote` call with `live: true` in signed mode opens a connection to `wss://external-api-ws.kalshi.com/trade-api/ws/v2`. The upgrade uses a signed GET. Kalcp subscribes to the public `ticker` channel for one market, waits for one update and closes the socket. It verifies contract status over REST before subscribing and after receiving the update. The [timing and freshness checks](validation.md#timestamped-ticker-updates) also apply when the market is quiet.

A draft uses at most three application requests. At startup Kalcp reads the ID and file path from the chosen local profile or process environment. It signs the timestamp, method and request path locally. Kalshi receives the key ID, timestamp and signature on signed GETs. The MCP setup instructions report the access mode and, for packaged builds, the public release identity. Neither the private key nor the user's limit, side, quantity or cap is sent to Kalshi. The MCP client receives requests and results and may retain them.

## Discovery limits

`search_markets` checks up to four pages of 50 [open events](https://docs.kalshi.com/api-reference/events/get-events) and ranks active binary contracts locally. It sends the series filter and the exchange pagination token when needed. The full phrase stays local. A partial search means more events were available. A zero count applies only to the events checked. Use a narrower `series_ticker` or look up a known contract directly. The default result limit is five and the maximum is twenty.

Use subject keywords or canonical team locations. For pro football winners, set `series_ticker` to `KXNFLGAME`. NFL or MNF wording and pairs of recognized team nicknames can also supply this filter. An explicit series takes precedence. Football nickname matching can ignore timing words such as “tonight”. Check the exact contract and date before using a candidate. A scheduled close can differ from kickoff.

## Order book snapshots

`get_orderbook` verifies an active, standard $1 binary contract before fetching [order book depth](https://docs.kalshi.com/api-reference/market/get-market-orderbook). The two reads share a twelve-second deadline. Depth defaults to five levels per side and accepts 1 through 20. Kalcp derives asks by subtracting the opposite bid from $1 and preserves fractional quantities. Each ask and its opposite bid represent the same liquidity.

The retrieval time records when Kalcp received the snapshot. Prices and sizes may have changed. Empty and one-sided books have no spread. A crossed book requires a fresh lookup.

## Troubleshooting

- **Missing or unusable key.** Retry the masked field in Kalcp setup on the original computer with the ID for the registered public key. A failed signed check never falls back to public automatically.
- **401 or 403.** Check that the key pair matches and the system clock is synchronized. Kalshi specifies a 30-second timestamp tolerance. A key with extra scopes, missing metadata or an unverified read budget stops startup.
- **429.** Wait before trying again. Keep one server running so requests share pacing. A 429 verifying the market blocks the draft. A 429 reading fees leaves the fee and total unknown. There is no automatic retry. Further 429s after each cooldown increase the delay from one to two, four, eight, sixteen and then thirty seconds. The delay resets after more than a minute past the previous cooldown.

[Kalshi's rate-limit guide](https://docs.kalshi.com/getting_started/rate_limits.md) describes IP limits and the account read budget for signed public requests. Authentication cannot eliminate throttling. Kalcp paces one process at up to five requests per second, burst one. Signed mode also limits it to half the nominal account throughput at the default ten tokens per request. Endpoint costs and other clients can affect available capacity.

Signature tests use temporary keys and local HTTP fixtures. They cover Ed25519 and RSA-PSS with SHA-256. Live production credentials have not been verified as part of these tests.
