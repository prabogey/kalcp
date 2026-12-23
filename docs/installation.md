# Ask your agent to install Kalcp

[README](../README.md) · [Agent instructions](../AGENTS.md) · [Supported hosts](distribution.md) · [Account privacy](authentication.md)

Send **“Install Kalcp https://github.com/prabogey/kalcp”** in the chat connected to the computer that will run Kalcp. Leave that computer online. If the agent asks for permission to build or update your client’s settings, review the request in chat.

On a new install the agent connects public market data first. That covers discovery, market details, quote snapshots, order books and manual drafts. Connecting a Kalshi account is optional. You can also say “Install Kalcp with public access only” or “Set up signed reads only.” A repeat installation keeps your current mode by default. For public only, the agent uses `--public` directly and confirms before changing a shared signed profile. For signed only it uses `--connect` directly. This requires no preliminary public installation.

## Example conversations

### Desktop

> **You** — Install Kalcp https://github.com/prabogey/kalcp
>
> **Agent** — I’m reading the setup instructions. I found Codex on this Mac and will check the connection after installing.
>
> **Agent** — Kalcp is registered. I verified its five read-only tools. You can use public market data or connect Kalshi to use your account’s read allowance. Would you like to connect?
>
> **You** — Stay public.
>
> **Agent** — You’re set. You can ask me to find a market and check its price. For a draft, give me the market, Yes or No, and a dollar amount before fees or a number of contracts. I’ll use the snapshot ask unless you specify a limit.

### Install and connect

> **You** — Install Kalcp from https://github.com/prabogey/kalcp and connect my Kalshi account.
>
> **Agent** — Public access is ready. I’m opening Kalcp setup on this computer. Follow the three steps there. Keep the API Key ID out of chat.

In the local tab, choose **Copy public key**. Choose **Open Kalshi API Keys**, sign in on Kalshi and register that public key with only **Read** selected. Stop if that choice is unavailable. Paste the resulting ID only in Kalcp’s masked field and choose **Verify and connect**. The assistant waits for the result.

> **Agent** — The installed server verified read-only access and all five tools. This chat still has the old connection. Restart the client to load the new one.

For an existing installation, say “Connect my Kalshi account.” Kalcp reuses working signed access. If the tab closes, ask the assistant to check setup on the same computer. No phone, private chat prompt or terminal step is needed.

## What the agent runs

The assistant follows [AGENTS.md](../AGENTS.md). On Apple silicon, save the
[download script](https://raw.githubusercontent.com/prabogey/kalcp/main/scripts/install.sh)
in a private temporary directory. Run `/bin/sh /absolute/path/to/install.sh canary`.
The script checks the native host, storage, immutable release, tag commit,
manifest, both SHA-256 digests and both executables before returning one local
helper path. No checkout, compiler or GitHub login is needed. Keep this path
private. A failed check stops preparation.

Run that helper from the intended client project with `--bundle --install --client codex`
or `--bundle --install --client claude`. Use the same project for later checks.
The existing per-user launch command and profile path stay fixed. The matching
pair lives under `versions/<server SHA-256>` separately from account data.
Codex can hide untrusted project settings. If setup detects a possible hidden
entry, retry from the trusted project with its usual settings. Never change
project trust automatically or add a second global entry to work around this.

### Source preparation

For a source install, obtain a trusted checkout using Git or the agent's checkout tools. Run the preparation script from its root. The scripts detect installed Go 1.25+ or verify and extract an official temporary toolchain. They build the helper and server together, discard the temporary compiler and return the helper path for the agent. They never install Kalcp by themselves.

| Host | Agent build step |
| --- | --- |
| macOS or Linux | `sh scripts/prepare.sh` |
| Windows | `powershell.exe -NoProfile -NonInteractive -File .\scripts\prepare.ps1` |

### Helper actions

The agent invokes the returned executable with `--bundle` and one action. A prepared pair can be discarded after setup. With an existing Go toolchain, developers may use `go run ./cmd/setup` without `--bundle` for non-secret operations.

| Action | Result |
| --- | --- |
| `--status` or no action | Report saved mode and any pending attempt, or busy while setup holds the lock. No account request. |
| `--install` | Start public if new, otherwise verify and reuse the existing profile. |
| `--update` | Activate a [verified download](releases.md) with the existing profile and registration. Requires `--bundle`. |
| `--rollback` | Restore the previous verified server offline using the [cached helper](releases.md#offline-rollback). Requires `--bundle`. |
| `--connect` | Open or resume the setup tab. Reuse signed access without a new key unless rotation was confirmed with `--replace`. |
| `--prepare-key` | Create or recover the pending key. Share only the public PEM. |
| `--finish --attempt …` | Resume the current authorization using the returned arguments and a private secret binding. |
| `--cancel` | Abandon the pending authorization. The active profile, registrations and key files stay intact. |
| `--reuse` | Rebuild and verify an existing profile, including registration repair. |
| `--public` | Choose unsigned reads. Changing a signed setup requires `--replace`. |

For deliberate signed rotation, use `--connect --replace` (or include `--replace` on both legacy key steps). The installer will not change an existing signed profile otherwise. A new profile also applies to other client registrations pointing to the same per-user installation. Check that scope with the user before a mode change.

The helper returns JSON. Treat a nonzero exit as incomplete. `mode` is the saved selection, `verified` confirms the candidate server’s reported mode and the expected [read-only tools](../README.md#tool-reference) for that build, and `registration` distinguishes confirmed CLI registration from pending settings. The legacy value `verified: draft_buy_limit` remains for compatibility. The agent must separately check the active client’s tools. Verification makes no market lookup or trade. Signed verification does contact Kalshi for permissions and limits.

### Existing noninteractive integrations

A host with a separate secret provider can still use `--prepare-key`, then the exact `secret_request.resume_args` including `--attempt` for that public key. The provider binds the ID privately to the compiled finish process as `KALCP_SETUP_KEY_ID` or appends `--secret-stdin` and supplies a dedicated private pipe. Never use both or construct input in a shell or agent tool. For ordinary chat requests use `--connect`.

## Other clients

The helper detects Codex and Claude Code through session markers and available commands. An explicit `--client codex` or `--client claude` takes precedence. When both are available without a clear target, ask which one. For a client with no CLI adapter, the agent can explicitly select `--client json`. The helper returns a local `mcpServers.kalcp` fragment and leaves registration pending. Desktop connection returns only pending status for this adapter. Retrieve the fragment with `--reuse --client json` locally. Check for conflicts **before** installation. Use the client's supported settings API to merge only that entry, preserving other settings. If this cannot be done safely, explain the limitation. Never post configuration in chat or claim a pending connection works.

## Recovery

| Situation | Agent response |
| --- | --- |
| Assistant or computer interrupted | On the same computer and account, rebuild if needed and run `--bundle --status`. If busy, wait. If signed, use `--reuse` to verify and repair registration without rotating. If still pending, resume the requested connection. |
| Rotation result lost | Check `last_desktop_key` from `--status`. An active key means the last desktop attempt is saved. Confirm with `--reuse`. A pending key can resume with `--connect --replace` for a previously confirmed rotation. An inactive key was cancelled or superseded. Never infer rotation from signed mode alone or repeat a completed rotation. |
| Setup tab closed, refreshed or timed out | Ask for `--connect` again. The pending public key survives. The input window lasts 15 minutes. Never navigate back to a stored setup URL. |
| No desktop, default browser or loopback access | Keep current access. Resume on the computer’s graphical desktop. Never forward a port or ask for the ID in chat. |
| Pending key missing or damaged | Confirm the original host and ask whether to start over. Explain that any unrecognized record will be preserved in a new private backup directory. If confirmed, use `--cancel --start-over`, repeat preparation and register the new public key. Revoke any abandoned registration at Kalshi. |
| User cancels while connecting | Use Cancel in the tab or `--cancel` after it closes. Keep the active profile. Revoke any abandoned key under API Keys on Kalshi. |
| Key ID rejected | Check the host clock and production account. Correct the ID in the local tab and retry. Never request a screenshot. |
| Additional permissions or no Read option | Stop signed setup. Only a dedicated Read key qualifies. Keep the prior mode. |
| Client missing or ambiguous | Select the intended host or ask which available client to use. Never create a duplicate entry. |
| Conflicting or disabled registration | Leave it intact. Explain the conflict before considering a change. |
| Host permissions, network or locked file | Resolve the specific host approval or wait for the running client to release the binary. Retry the same action. |
| Registration failed | Check the previous mode and retry. Even when local files were restored, a client may have saved its entry before reporting a failure. Recheck it first. |
| Update requested | Resolve the exact [release](releases.md), run the packaged update, then confirm the full running ID, mode and tool in the intended project. |
| Startup fails after a switch | Setup restores the prior files on a failed activation check. For a later client failure use [offline rollback](releases.md#offline-rollback). Keep recovery copies if restoration fails. |
| Session still shows the old version | Report installed, reload required. Reload or restart in the correct project and verify again. |
| Disconnect requested | Confirm the shared profile change, select public access explicitly and ask the user to revoke the retired key in Kalshi. |
| Removal requested | Remove only the verified Kalcp registration. Check for other users of the profile before deleting managed files. Never remove a user-supplied key. Local removal does not revoke a key. |

See [account details](authentication.md) for storage and the exact data sent to Kalshi.
