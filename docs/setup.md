# Connect kalshi-ticket to an agent

Start without a key. Public mode can verify a market and draft a buy-limit ticket. Signing lets Kalshi apply the account's read budget when needed. It adds no tools or trading capabilities.

## Build once

Install [Go 1.25 or later](https://go.dev/doc/install) and Git on the machine that will run the MCP server. From a terminal, run the following. If you already have the checkout, start in its root and run just the build.

```sh
git clone https://github.com/prabogey/kalcp.git
cd kalcp
go build -o kalshi-ticket .
```

On Windows use `go build -o kalshi-ticket.exe .`. Replace the example paths below with the **absolute path** to the binary. The server speaks MCP over stdio and needs outbound HTTPS to `external-api.kalshi.com`. It has no web address. Leave all `KALSHI_*` credential variables unset for the first connection.

## Choose a client

### Claude Code

From the build directory on macOS or Linux, register the [local server](https://code.claude.com/docs/en/mcp) and restart Claude Code.

```sh
claude mcp add --scope user --transport stdio kalshi-ticket -- "$PWD/kalshi-ticket"
```

In a trusted project, check `/mcp`. For guided setup, choose the server's `setup` prompt from the slash menu or run `/mcp__kalshi-ticket__setup`.

**Optional signed plugin for Claude Code.** After [preparing a read-only key](#optional-signed-reads), you can use the included [plugin](../.claude-plugin/plugin.json) for a session in place of the public registration. Disable the public entry in `/mcp` to avoid duplicate tools. From the build directory run `claude --plugin-dir "$PWD"`. Use the plugin's **Configure options** dialog under `/plugin` if it doesn't open automatically. Enter the ID in the masked field and select the local key file. [Claude Code's credential store](https://code.claude.com/docs/en/plugins/manifest-reference#user-configuration) holds the ID. The file setting saves the path, so keep the PEM in place. Reconnect and verify the mode. Use the same flag for later sessions. If your version lacks these controls, use the private launcher below.

### Claude Desktop and other stdio clients

In [Claude Desktop](https://modelcontextprotocol.io/docs/develop/connect-local-servers), open **Settings → Developer → Edit Config**. Merge this entry into `claude_desktop_config.json` and fully restart the app. Keep existing servers. On Windows, use an escaped path such as `C:\\Tools\\kalshi-ticket.exe`.

```json
{
  "mcpServers": {
    "kalshi-ticket": {
      "command": "/absolute/path/to/kalshi-ticket",
      "args": []
    }
  }
}
```

For other clients, choose **stdio**, the same command and no arguments. Client configuration formats vary. A client that only accepts URLs needs a supported bridge or a separately hosted MCP service.

### Codex

Add the following to your [Codex config](https://developers.openai.com/codex/mcp/) in `~/.codex/config.toml` and reconnect.

```toml
[mcp_servers.kalshi-ticket]
command = "/absolute/path/to/kalshi-ticket"
```

For local signed reads, use the private launcher below or forward existing ID and file-path variables with `env_vars = ["KALSHI_API_KEY_ID", "KALSHI_PRIVATE_KEY_PATH"]` in that table. Keep the PEM out of the config.

### ChatGPT

ChatGPT needs a connection to the process. If your workspace supports custom MCP servers and [Secure MCP Tunnel](https://developers.openai.com/api/docs/guides/secure-mcp-tunnels), you can keep the binary on your machine.

1. In OpenAI Platform tunnel settings, create a tunnel associated with the target ChatGPT workspace. Install the official `tunnel-client` and configure its separate runtime credential securely as described in the tunnel guide. Keep the Kalshi credentials on the machine running the drafter.
2. Replace the tunnel ID and command path below. Keep the tunnel client running.

   ```sh
   tunnel-client init --sample sample_mcp_stdio_local --profile kalshi-ticket \
     --tunnel-id YOUR_TUNNEL_ID --mcp-command "/absolute/path/to/kalshi-ticket"
   tunnel-client doctor --profile kalshi-ticket --explain
   tunnel-client run --profile kalshi-ticket
   ```

3. In [ChatGPT Plugins](https://developers.openai.com/plugins/deploy/connect-chatgpt), choose **Add custom MCP server → Tunnel**. Select the tunnel, review access and create the plugin. This stdio server has no OAuth flow of its own. Start a new chat with the plugin enabled.

Use public mode for shared tunnels. Everyone who can reach a signed server uses the same key and quota. If the workspace accepts only an HTTPS URL, this repository does not supply that endpoint. A GitHub URL or local file path won't connect.

## Check the connection

Confirm that `draft_buy_limit` is the only tool. Choose the **setup** prompt if available. Otherwise give the agent the [setup instructions](agent-setup.md) or ask “Help me configure kalshi-ticket. Keep secrets out of chat.” The server also sends its current mode during MCP initialization. Clients decide which prompts and instructions they display.

To test a draft, provide an exact active market ticker, side, price and quantity. The first line should read **Draft only. No order placed.** A public draft can succeed without authentication, so use the checks below to verify signing.

## Optional signed reads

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
exec "/absolute/path/to/kalshi-ticket" "$@"
```

```sh
chmod 700 "$HOME/.config/kalshi/start-ticket"
"$HOME/.config/kalshi/start-ticket" --check-auth
```

Use the absolute launcher path as the client's command with no arguments. This also works for GUI clients that don't inherit terminal variables. On Windows restrict the PEM's file permissions to your account and use the host's ID and path bindings.

### Verify, rotate or disconnect

Run `kalshi-ticket --check-auth` privately with the same bindings if you have terminal access. It verifies the scope and read budget, prints the tier and limits, then exits. Leave the flag off the MCP command. Restart after any change and check for **Read-only production access verified at startup** in the setup prompt or initialization instructions.

Incomplete settings, both key sources (even if one is empty), unsafe file permissions or failed checks stop startup before the prompt is available. Check the pair, permissions, scope and clock locally. Never send the PEM for troubleshooting. If exposed, revoke the key in Kalshi and replace it.

To return to public mode, remove all three bindings, switch back to the plain binary and restart. Empty strings count as configured.
