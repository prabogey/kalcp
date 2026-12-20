# Read-only account setup

[Back to Kalcp](../README.md) · [Validation and fees](validation.md)

The live server supports unsigned market reads and optional production authentication. The offline example never loads keys. An existing connector's login is separate from the credentials used by this process.

## Create a dedicated key

Review [Kalshi's API key guide](https://docs.kalshi.com/getting_started/api_keys.md). In [profile settings](https://kalshi.com/account/profile), choose a dedicated production key with exactly the `read` scope. Omitted scopes can grant both read and write. If the UI cannot restrict permissions, use a key explicitly provisioned with only `read` or leave authentication off.

The server accepts one unencrypted Ed25519 private key in PKCS#8 PEM or a 2048-bit RSA private key in PKCS#1 or PKCS#8 PEM. A read key can access sensitive data outside this program. Keep the private file outside the repository and accessible only to you.

## Check access locally

Build from the repository root. Adjust the key path and replace the key ID placeholder. These commands are for macOS or Linux.

```sh
go build -o ./kalcp .
export KALSHI_PRIVATE_KEY_PATH="$HOME/.config/kalshi/drafter.key"
chmod 600 "$KALSHI_PRIVATE_KEY_PATH"
export KALSHI_API_KEY_ID='your-read-only-key-id'
./kalcp --check-auth
```

Success prints the production tier, read refill rate and token capacity, then exits. The server checks these again on signed startup. Configure the same two environment variables for the process your MCP client launches. Restart the process after rotating a key. On Windows, use an absolute file path and restrict access with file permissions.

To return to unsigned mode, remove both variables from the client process and restart it. For a POSIX shell, use `unset KALSHI_API_KEY_ID KALSHI_PRIVATE_KEY_PATH`. Setting a variable to an empty string counts as incomplete configuration.

## What gets sent

The live binary restricts GET requests to `https://external-api.kalshi.com/trade-api/v2`. No redirects are followed. Each body is limited to 64 KiB. Signed startup and each draft have separate six-second deadlines.

| When | Path | Purpose |
| --- | --- | --- |
| Signed startup | `/api_keys` | Kalshi returns metadata for all keys. The client compares the configured ID and scopes locally. |
| Signed startup | `/account/limits` | Verify the production account and read its token budget. |
| Each candidate | `/markets/{ticker}` | Check the exact outcome and trading rules. |
| Valid draft | `/events/{event_ticker}?exclude_markets=true` | Resolve the event's fee override and series. |
| No override | `/series/{series_ticker}` | Read the parent fee type and multiplier. |

A draft uses at most three application requests. Credentials come only from the process environment and local key file. Kalshi receives the key ID, timestamp and signature on signed GETs. The tool omits private startup metadata. Neither the private key nor the user's limit, side, quantity or cap is sent to Kalshi. The MCP client receives the request and draft and may retain them.

## Troubleshooting

- **Missing or unusable key.** Check both environment variables, PEM format, absolute path, owner-only access and production account. No automatic fallback to unsigned requests occurs.
- **401 or 403.** Check that the key pair matches and the system clock is synchronized. Kalshi specifies a 30-second timestamp tolerance. A key with extra scopes, missing metadata or an unverified read budget stops startup.
- **429.** Wait before trying again. Keep one server running so requests share pacing. A 429 blocks the draft, with no automatic retry. Further 429s after each cooldown increase the delay from one to two, four, eight, sixteen and then thirty seconds. The delay resets after more than a minute past the previous cooldown.

[Kalshi's rate-limit guide](https://docs.kalshi.com/getting_started/rate_limits.md) describes IP limits and the account read budget for signed public requests. Authentication cannot eliminate throttling. Kalcp paces one process at up to five requests per second, burst one. Signed mode also limits it to half the nominal account throughput at the default ten tokens per request. Endpoint costs and other clients can affect available capacity.

Signature tests use temporary keys and local HTTP fixtures. They cover Ed25519 and RSA-PSS with SHA-256. Live production credentials have not been verified as part of these tests.
