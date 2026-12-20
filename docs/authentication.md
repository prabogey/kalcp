# Read-only account setup

[Back to Kalcp](../README.md) · [Validation and fees](validation.md)

The live server supports unsigned market reads and optional production authentication. The offline example never loads keys. An existing connector's login is separate from the credentials used by this process.

Start in public mode with all three variables unset. To sign requests, use the [client setup guide](setup.md) and configure the process the client launches.

## Create a dedicated key

1. Go to [Kalshi profile settings → API Keys](https://kalshi.com/account/profile). Obtain a dedicated **production** key with exactly the `read` scope. Save the key ID and matching private PEM when shown. Kalshi does not let you retrieve the private key again. The default scopes can include write access. If you cannot select read-only permissions, use a key explicitly provisioned with `scopes: ["read"]` or stay public. See [Kalshi's key guide](https://docs.kalshi.com/getting_started/api_keys).
2. Use an unencrypted Ed25519 PKCS#8 key (recommended) or 2048-bit RSA PKCS#1 or PKCS#8 key, at most 16 KiB. Keep the private key outside the project. Even read-only keys can access sensitive account data.
3. Choose **one** of the following methods on a trusted server you control. The separate Kalshi connector's login and the tunnel credential cannot sign these requests.

### Host-managed secrets

Use a host's dedicated secure credential UI only if it sends values directly to this server without exposing them to the model or logs. An agent can open that UI only when its host provides that capability. Ordinary attachments, chat messages and [MCP form fields](https://modelcontextprotocol.io/specification/2025-11-25/client/elicitation) are unsafe for keys.

| Server environment variable | Set through the host |
| --- | --- |
| `KALSHI_API_KEY_ID` | The matching key ID in a private field |
| `KALSHI_PRIVATE_KEY_PATH` (preferred) | Upload the PEM as a **secret file**. Bind its absolute mounted path inside the server. On Unix use mode `0400` or `0600`. |
| `KALSHI_PRIVATE_KEY_PEM` (alternative) | If file mounts are unavailable, use an isolated multiline secret containing the entire PEM with real line breaks. Leave the path variable unset. |

Environment values can appear in process diagnostics. Never put the PEM in a shell command, shared environment, JSON/TOML config or repository. If the host cannot securely bind the ID and one key source, use the local method or stay public.

### Private local launcher

On macOS or Linux, save the ID as one line in `~/.config/kalshi/drafter.id` and the PEM in `~/.config/kalshi/drafter.key` using a private editor. Run `chmod 600 "$HOME/.config/kalshi/drafter.id" "$HOME/.config/kalshi/drafter.key"`. Save the following as `~/.config/kalshi/start-ticket`, replacing the executable path.

```sh
#!/bin/sh
set -eu
KALSHI_API_KEY_ID=$(cat "$HOME/.config/kalshi/drafter.id")
export KALSHI_API_KEY_ID
export KALSHI_PRIVATE_KEY_PATH="$HOME/.config/kalshi/drafter.key"
exec "/absolute/path/to/kalcp" "$@"
```

```sh
chmod 700 "$HOME/.config/kalshi/start-ticket"
"$HOME/.config/kalshi/start-ticket" --check-auth
```

Use the absolute launcher path as the client's command with no arguments. This also works for GUI clients that don't inherit terminal variables. On Windows restrict the PEM's file permissions to your account and use the host's ID and path bindings.

### Verify, rotate or disconnect

Run `kalcp --check-auth` privately with the same bindings if you have terminal access. It verifies the scope and read budget, prints the tier and limits, then exits. Leave the flag off the MCP command. Restart after any change and check for **Read-only production access verified at startup** in the setup prompt or initialization instructions.

Incomplete settings, both key sources (even if one is empty), unsafe file permissions or failed checks stop startup before the prompt is available. Check the pair, permissions, scope and clock locally. Never send the PEM for troubleshooting. If exposed, revoke the key in Kalshi and replace it.

To return to public mode, remove all three bindings, switch back to the plain binary and restart. For a POSIX shell, use `unset KALSHI_API_KEY_ID KALSHI_PRIVATE_KEY_PATH KALSHI_PRIVATE_KEY_PEM`. Empty strings count as configured.

## What gets sent

The live binary restricts GET requests to `https://external-api.kalshi.com/trade-api/v2`. No redirects are followed. Each body is limited to 64 KiB. Signed startup and each draft have separate six-second deadlines.

| When | Path | Purpose |
| --- | --- | --- |
| Signed startup | `/api_keys` | Kalshi returns metadata for all keys. The client compares the configured ID and scopes locally. |
| Signed startup | `/account/limits` | Verify the production account and read its token budget. |
| Each candidate | `/markets/{ticker}` | Check the exact outcome and trading rules. |
| Valid draft | `/events/{event_ticker}?exclude_markets=true` | Resolve the event's fee override and series. |
| No override | `/series/{series_ticker}` | Read the parent fee type and multiplier. |

A draft uses at most three application requests. At startup Kalcp reads the ID and either a protected file path or a multiline secret from the server's environment. It signs the timestamp, method and request path locally. Kalshi receives the key ID, timestamp and signature on signed GETs. The MCP setup instructions report only the mode. Neither the private key nor the user's limit, side, quantity or cap is sent to Kalshi. The MCP client receives the request and draft and may retain them.

## Troubleshooting

- **Missing or unusable key.** Check the ID, PEM format and production account. For files check the absolute path and owner-only access. For a multiline secret check the original line breaks. No automatic fallback to unsigned requests occurs.
- **401 or 403.** Check that the key pair matches and the system clock is synchronized. Kalshi specifies a 30-second timestamp tolerance. A key with extra scopes, missing metadata or an unverified read budget stops startup.
- **429.** Wait before trying again. Keep one server running so requests share pacing. A 429 blocks the draft, with no automatic retry. Further 429s after each cooldown increase the delay from one to two, four, eight, sixteen and then thirty seconds. The delay resets after more than a minute past the previous cooldown.

[Kalshi's rate-limit guide](https://docs.kalshi.com/getting_started/rate_limits.md) describes IP limits and the account read budget for signed public requests. Authentication cannot eliminate throttling. Kalcp paces one process at up to five requests per second, burst one. Signed mode also limits it to half the nominal account throughput at the default ten tokens per request. Endpoint costs and other clients can affect available capacity.

Signature tests use temporary keys and local HTTP fixtures. They cover Ed25519 and RSA-PSS with SHA-256. Live production credentials have not been verified as part of these tests.
