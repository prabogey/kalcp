# Optional read-only access

[Chat setup](installation.md) · [Host requirements](distribution.md) · [Validation and fees](validation.md)

Public access is enough to check markets and draft tickets. Signing can use your account’s [read budget](https://docs.kalshi.com/getting_started/rate_limits). A separate Kalshi connector’s login cannot authorize this local server.

## Create a dedicated key

1. Tell the agent “Connect Kalcp to my Kalshi account.” It checks for a private input on the host first. If it cannot present one, keep the current setup.
2. The installer creates an Ed25519 key pair on that computer. Copy the **public** key the agent shows you, including both PUBLIC KEY lines.
3. In [Kalshi profile settings](https://kalshi.com/account/profile), open **API Keys** and register your own public key for production. Choose **Read** alone. Stop if that option is unavailable. Kalshi documents [registering a public key](https://docs.kalshi.com/getting_started/api_keys) and [API key scopes](https://docs.kalshi.com/api-reference/api-keys/create-api-key). The registration API itself requires authentication. Kalcp makes no account changes.
4. Return to the chat and put the resulting **API Key ID** in the host’s private secret control. Never send it as a message. The agent will verify the connection and tell you the result.

The installer checks that exactly one matching key exists with only the `read` scope. It also checks the account's read budget. Even a read-only key may allow more access than Kalcp uses. Revoke any exposed or unused key through Kalshi.

### Private client settings

For agent setup, the agent host must accept a protected value, conceal it from the conversation, model and logs, and inject it directly into the compiled helper's finish process as `KALCP_SETUP_KEY_ID`. Alternatively a secret provider can stream the ID through a private process pipe with `--secret-stdin`. The helper requires one source, removes the environment binding before launching any child process and rejects ordinary files or terminal input on the pipe route. Never pass the value through a command string or use shell tracing. A chat question with hidden-looking text is insufficient. [MCP form elicitation](https://modelcontextprotocol.io/specification/2025-11-25/client/elicitation) cannot collect sensitive credentials.

The host owns this interaction. Kalcp cannot force a client to provide a private field. Use a trusted, single-user host. An agent or another process with the same file access could read local secrets. Do not share or sync the installation folder.

| Platform | Per-user installation directory |
| --- | --- |
| macOS | `~/Library/Application Support/kalcp` |
| Windows | `%APPDATA%\kalcp` for the executable and profile. Generated keys and pending authorization stay under `%LOCALAPPDATA%\kalcp`. |
| Linux | `~/.config/kalcp` or `$XDG_CONFIG_HOME/kalcp` |

The managed directory contains the executable, a setup lock and a profile. A public profile stores only the selected mode. Signed profiles contain the ID and local key reference. Generated keys are unencrypted PKCS#8 PEMs protected by host access controls. On Unix the directory is owner-only (0700), with keys and profiles created at 0600. On Windows setup applies an owner-only inheritable access list. If a separate local directory cannot be secured, setup stops before generating a key. Existing keys keep their original paths. Keep the computer and backups secure. A pending key survives a dropped connection so you can resume. Cancelling or switching to public access invalidates the pending request. Rotation and disconnection preserve earlier key files. Revoke unused registrations and remove retired files only after confirming they are no longer needed.

Existing manually configured servers without a profile may still receive `KALSHI_API_KEY_ID` and `KALSHI_PRIVATE_KEY_PATH` from their private launcher. Kalcp accepts Ed25519 PKCS#8 or 2048-bit RSA PKCS#1 or PKCS#8, up to 16 KiB. Inline private keys are unsupported. An explicit `--config` overrides environment credentials. An invalid profile stops startup.

### Verify, rotate or disconnect

Ask the agent to recheck access, rotate the key or switch to public reads. It verifies changes before activating them. Reload the client and check the reported mode. Disconnecting locally does not revoke a key at Kalshi.

## What gets sent

The live binary restricts GET requests to `https://external-api.kalshi.com/trade-api/v2`. No redirects are followed. Each body is limited to 64 KiB. Signed startup and each draft have separate six-second deadlines.

| When | Path | Purpose |
| --- | --- | --- |
| Signed startup | `/api_keys` | Kalshi returns metadata for all keys. The client compares the configured ID and scopes locally. |
| Signed startup | `/account/limits` | Verify the production account and read its token budget. |
| Each candidate | `/markets/{ticker}` | Check the exact outcome and trading rules. |
| Valid draft | `/events/{event_ticker}?exclude_markets=true` | Resolve the event's fee override and series. |
| No override | `/series/{series_ticker}` | Read the parent fee type and multiplier. |

A draft uses at most three application requests. At startup Kalcp reads the ID and file path from the chosen local profile or process environment. It signs the timestamp, method and request path locally. Kalshi receives the key ID, timestamp and signature on signed GETs. The MCP setup instructions report only the mode. Neither the private key nor the user's limit, side, quantity or cap is sent to Kalshi. The MCP client receives the request and draft and may retain them.

## Troubleshooting

- **Missing or unusable key.** Retry the private field on the original computer with the ID for the registered public key. A failed signed check never falls back to public automatically.
- **401 or 403.** Check that the key pair matches and the system clock is synchronized. Kalshi specifies a 30-second timestamp tolerance. A key with extra scopes, missing metadata or an unverified read budget stops startup.
- **429.** Wait before trying again. Keep one server running so requests share pacing. A 429 blocks the draft, with no automatic retry. Further 429s after each cooldown increase the delay from one to two, four, eight, sixteen and then thirty seconds. The delay resets after more than a minute past the previous cooldown.

[Kalshi's rate-limit guide](https://docs.kalshi.com/getting_started/rate_limits.md) describes IP limits and the account read budget for signed public requests. Authentication cannot eliminate throttling. Kalcp paces one process at up to five requests per second, burst one. Signed mode also limits it to half the nominal account throughput at the default ten tokens per request. Endpoint costs and other clients can affect available capacity.

Signature tests use temporary keys and local HTTP fixtures. They cover Ed25519 and RSA-PSS with SHA-256. Live production credentials have not been verified as part of these tests.
