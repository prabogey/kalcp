# Install Kalcp on your computer

[README](../README.md) · [Agent instructions](../AGENTS.md) · [Authentication details](authentication.md)

Kalcp runs as a child process of your MCP client. Each person installs their own copy. Credentials are optional. To use an agent from your phone, see [phone and desktop access](distribution.md).

## Before you begin

- Install [Go 1.25 or newer](https://go.dev/dl/). Use a local MCP client that supports stdio. The installer supports the Codex and Claude Code CLIs directly and prints a configuration snippet for other clients.
- **Signed access only.** Open [Kalshi profile settings](https://kalshi.com/account/profile) and find **API Keys**. Use a dedicated production key with **only** the `read` scope. A key with write or trading permissions will fail verification. See [account setup](authentication.md) for supported formats and scope details.
- **Signed access only.** Save the key file outside the checkout in a private, stable location. On macOS or Linux run `chmod 600 "/absolute/path/to/your.key"` with the actual path. On Windows restrict the file's permissions to your user account. Keep the key ID handy.

## Run setup

In your own terminal, clone the repository and enter its root directory. If you already have a checkout, use it instead.

```sh
git clone --depth 1 https://github.com/prabogey/kalcp.git
cd kalcp
```

For a keyless install without a terminal prompt, use `go run ./cmd/setup --public --client codex`, substituting `claude` or `json` as appropriate. Public access checks MCP startup and tool discovery. The profile records only the public mode. To enable signed access later, run `go run ./cmd/setup --replace` in a private terminal and restart the client.

For signed access, choose one command. The client-specific options register the server for the current user and require that client's CLI on your PATH.

| Client | Command |
| --- | --- |
| Codex | `go run ./cmd/setup --client codex` |
| Claude Code | `go run ./cmd/setup --client claude` |
| Other local stdio client | `go run ./cmd/setup --client json` |

Enter the **key ID**, then the **file path**. Both prompts hide your input. Use an absolute path, including any spaces, or a path beginning with `~/`. Never enter the private key contents, a password or a login code. No credentials should be pasted into chat.

For a new signed installation where the agent cannot hand you a private terminal, run `go run ./cmd/setup` yourself in the checkout. Then tell the agent setup finished so it can register the saved profile using `--reuse`.

## What success looks like

Setup starts the candidate binary and checks its reported mode, MCP initialization and tool list. Signed startup also verifies read permissions and account limits. It must find exactly one read-only tool named `draft_buy_limit`. The check does not request a market or place an order. A verification failure leaves any existing installation unchanged.

The installer reports the executable path. With `--client json` (the default), it prints a JSON object to stdout. Merge the `kalcp` entry into your client's existing `mcpServers` settings or use its command and arguments in the client's stdio configuration. The generated settings contain paths only.

Restart your client or reload its MCP configuration and check the tool list. For Codex use `codex mcp get kalcp`. For Claude Code use `claude mcp get kalcp`. An entry proves registration. A newly opened client session should also show `draft_buy_limit`. If your client supports the `setup` MCP prompt, open it with no arguments and look for **Public mode** or **Read-only production access verified at startup**, as appropriate. The prompt only reports the mode and gives guidance. Enter credentials only in the installer or a private local credential dialog. The client starts Kalcp as needed. You can close the setup terminal.

## Files and privacy

The executable and `account.json` are installed together under the current user's configuration directory. You can move or remove the source checkout after installation. Keep the original private key file in place.

| Platform | Default location |
| --- | --- |
| Linux | `~/.config/kalcp` or `$XDG_CONFIG_HOME/kalcp` |
| macOS | `~/Library/Application Support/kalcp` |
| Windows | `%AppData%\kalcp` |

The signed profile stores the key ID and absolute file path. Keep the key separate from both installation files. Setup does not copy the private key. On Unix the installation directory is private and the profile is created with mode `0600`. Protect the directory and avoid sharing or syncing it. An explicit `--config` takes precedence over environment variables. Missing or invalid profile data stops startup.

## Updates, rotation and removal

- **Update.** Close clients using the binary. Update your checkout with `git pull --ff-only` and run `go run ./cmd/setup --reuse`. The paths stay the same, so an existing registration needs no change.
- **Rotate.** Run `go run ./cmd/setup --replace` and enter the new details locally. Restart the client. Revoke the retired key in your account.
- **Repair registration.** If setup already installed the binary and the client CLI failed, use `go run ./cmd/setup --reuse --client json` to recover its configuration. Resolve conflicting client entries before registering again. A normal install will not overwrite an existing profile.
- **Uninstall.** Run `codex mcp remove kalcp` or `claude mcp remove --scope user kalcp`, or remove just the `kalcp` entry from your client settings. Close the client, then remove the installed Kalcp executable and profile from the directory above. This does not revoke the API key. Revoke it separately if no longer needed.

See [manual client setup](setup.md) for public mode or the optional Claude Code plugin. For connectivity, key or permissions failures, see [troubleshooting](authentication.md#troubleshooting).
