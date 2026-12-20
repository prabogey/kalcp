# Ask your agent to install Kalcp

[README](../README.md) · [Agent instructions](../AGENTS.md) · [Supported hosts](distribution.md) · [Account privacy](authentication.md)

Send **“Install Kalcp https://github.com/prabogey/kalcp”** in the chat connected to the computer that will run Kalcp. Leave that computer online. If the agent asks for permission to build or update your client’s settings, review the request in chat.

On a new install the agent connects public market data first. That is enough to draft a ticket. Connecting a Kalshi account is optional. You can also say “Install Kalcp with public access only” or “Set up signed reads only.” A repeat installation keeps your current mode by default. For public only, the agent uses `--public` directly and confirms before changing a shared signed profile. For signed only, it checks `--status` first and uses `--reuse` if already signed. Only a new connection needs private input.

## Example conversations

### Desktop

> **You** — Install Kalcp https://github.com/prabogey/kalcp
>
> **Agent** — I’m reading the setup instructions. I found Codex on this Mac and will check the connection after installing.
>
> **Agent** — Kalcp is registered. I verified its read-only drafting tool. You can use public market data or connect Kalshi to use your account’s read allowance. Would you like to connect?
>
> **You** — Stay public.
>
> **Agent** — You’re set. I can see `draft_buy_limit` in this chat. For a draft, give me the market ticker, Yes or No, limit price and number of contracts.

### Phone with a connected host and private input

> **You** — Install this MCP https://github.com/prabogey/kalcp
>
> **Agent** — I’m checking the setup on your connected Windows computer.
>
> **Agent** — I installed Kalcp for Claude Code and verified the drafting tool. Public access is ready. Would you like to add read-only account access?
>
> **You** — Yes.
>
> **Agent** — I made a key pair on your computer. Copy the public key below into [Kalshi API Keys](https://kalshi.com/account/profile). Choose only Read. Come back here when Kalshi shows your API Key ID.
>
> *The agent shows a copyable public key. You register it with Kalshi and return to the conversation.*
>
> **Agent** — Enter the API Key ID in the private field. Keep it out of messages.
>
> *You save the ID in the host’s protected input. The agent receives a completion signal.*
>
> **Agent** — Kalshi confirmed read-only access. Kalcp passed its connection check. This chat still has the old tool list. Start a new session on the same computer to use the updated connection.

### When the host has no private field

> **Agent** — This chat can’t collect an API Key ID privately. Your public setup still works. You can connect later from a chat with private input on the same host.

### When authorization needs another try

> **Agent** — Kalshi couldn’t verify the ID. Public access still works. I kept the same key. Would you like to retry with the ID from your production account?
>
> **You** — Retry.
>
> *The host reopens the private field. The agent verifies the new binding and resumes in chat.*

## What the agent runs

The user stays in chat. [AGENTS.md](../AGENTS.md) is the operational guide. The agent obtains the source using its checkout tools or Git. It runs the appropriate preparation script from the checkout root. The scripts detect installed Go 1.25+ or verify and extract an official temporary toolchain. They build the helper and server together, discard the temporary compiler and return the helper path for the agent. They never install Kalcp by themselves.

| Host | Agent build step |
| --- | --- |
| macOS or Linux | `sh scripts/prepare.sh` |
| Windows | `powershell.exe -NoProfile -NonInteractive -File .\scripts\prepare.ps1` |

The agent invokes the returned executable with `--bundle` and one action. Keep the working directory at the checkout root. A prepared pair can be discarded after setup. With an existing Go toolchain, developers may use `go run ./cmd/setup` without `--bundle` for non-secret operations.

| Action | Result |
| --- | --- |
| `--status` or no action | Report host, client and saved mode without installing or checking the account online. |
| `--install` | Start public if new, otherwise verify and reuse the existing profile. |
| `--prepare-key` | Create or recover the pending key. Share only the public PEM. |
| `--finish --attempt …` | Resume the current authorization using the returned arguments and a private secret binding. |
| `--cancel` | Abandon the pending authorization. The active profile, registrations and key files stay intact. |
| `--reuse` | Rebuild and verify an existing profile, including registration repair. |
| `--public` | Choose unsigned reads. Changing a signed setup requires `--replace`. |

For deliberate signed rotation, include `--replace` on both key steps. The installer will not change an existing signed profile otherwise. A new profile also applies to other client registrations pointing to the same per-user installation. Check that scope with the user before a mode change.

The helper returns JSON. Treat a nonzero exit as incomplete. `mode` is the saved selection, `verified` confirms the candidate server’s reported mode and discovery of exactly one read-only tool, and `registration` distinguishes confirmed CLI registration from pending settings. The agent must separately check the active client’s tools. Verification makes no market lookup or trade. Signed verification does contact Kalshi for permissions and limits.

### Private input contract for agent hosts

After key preparation the JSON includes a `secret_request` describing the native prompt. This is metadata for the host integration. It never contains a credential. For example, a Codex session can receive this request.

```json
{
  "secret_request": {
    "label": "Kalshi API Key ID",
    "environment": "KALCP_SETUP_KEY_ID",
    "resume_args": ["--finish", "--client", "codex", "--attempt", "a567280a2c3030b206e73ce27bce8bc1", "--bundle"]
  }
}
```

The example fingerprint is fictional. Use the exact `resume_args` from the latest preparation. The fingerprint identifies the public key. Cancelling or explicitly choosing public access invalidates that attempt, so a late response cannot reconnect the account.

The host displays its own protected field, invokes the same compiled helper with those nonsecret arguments and supplies the secret directly to that process. A host with private pipe support can append `--secret-stdin` and stream the ID through a dedicated pipe instead of binding the environment variable. Close the pipe to finish. Never substitute the secret into command text, send it through an agent tool or request it in MCP. The agent sees only the helper's status. If the host cannot provide either binding, leave the current mode alone.

## Other clients

The helper detects Codex and Claude Code through session markers and available commands. An explicit `--client codex` or `--client claude` takes precedence. When both are available without a clear target, ask which one. For a client with no CLI adapter, the agent can explicitly select `--client json`. The helper returns a local `mcpServers.kalcp` fragment and leaves registration pending. Check for conflicts **before** installation. Use the client's supported settings API to merge only that entry, preserving other settings. If this cannot be done safely, explain the limitation. Never post configuration in chat or claim a pending connection works.

## Recovery

| Situation | Agent response |
| --- | --- |
| Phone disconnects or the build directory disappears | Rejoin the same host and user. Rebuild if needed. Check status. Repeat key preparation to show the same public key. |
| Pending key missing or damaged | Confirm the original host and ask whether to start over. Explain that any unrecognized record will be preserved in a new private backup directory. If confirmed, use `--cancel --start-over`, repeat preparation and register the new public key. Revoke any abandoned registration at Kalshi. |
| User cancels while connecting | Release the private input and run `--cancel`. Leave the existing profile in place. |
| Key ID rejected | Check the host clock and production account. Offer the private field again and retry finish. Never request a screenshot. |
| Additional permissions or no Read option | Stop signed setup. Only a dedicated Read key qualifies. Keep the prior mode. |
| Client missing or ambiguous | Select the intended host or ask which available client to use. Never create a duplicate entry. |
| Conflicting or disabled registration | Leave it intact. Explain the conflict before considering a change. |
| Host permissions, network or locked file | Resolve the specific host approval or wait for the running client to release the binary. Retry the same action. |
| Registration failed | Check the previous mode and retry. Even when local files were restored, a client may have saved its entry before reporting a failure. Recheck it first. |
| Update requested | Obtain the intended version without discarding user edits. Rebuild, reuse the profile, then verify discovery after reload. |
| Disconnect requested | Confirm the shared profile change, select public access explicitly and ask the user to revoke the retired key in Kalshi. |
| Removal requested | Remove only the verified Kalcp registration. Check for other users of the profile before deleting managed files. Never remove a user-supplied key. Local removal does not revoke a key. |

See [account details](authentication.md) for storage and the exact data sent to Kalshi.
