# Connect Kalcp to an agent

**For a personal installation, use the [local installer](installation.md).** It handles the build, checks account access and registers your client or prints its settings. Skip the manual registration below if you already installed Kalcp. A duplicate registration can leave you connected to the wrong mode.

## Manual and unsigned connections

For manual setup or unsigned access, follow the steps below. Public mode can verify a market and draft a buy-limit ticket. Signing lets Kalshi apply the account's read budget when needed. Both modes expose the same drafting tool.

Review [live data permissions](../README.md#development-and-licensing) before sending results to an AI client. For shared demos, use the [offline example](../README.md#connect-the-offline-example-to-a-client). That binary ignores credentials and has no setup prompt.

### Build once

Install [Go 1.25 or later](https://go.dev/doc/install) and Git on the machine that will run the MCP server. From a terminal, run the following. If you already have the checkout, start in its root and run just the build.

```sh
git clone https://github.com/prabogey/kalcp.git
cd kalcp
go build -o kalcp .
```

On Windows use `go build -o kalcp.exe .`. Replace the example paths below with the **absolute path** to the binary. The server speaks MCP over stdio and needs outbound HTTPS to `external-api.kalshi.com`. It has no web address. Leave all `KALSHI_*` credential variables unset for a public connection.

## Choose a client

### Claude Code

From the build directory on macOS or Linux, register the [local server](https://code.claude.com/docs/en/mcp) and restart Claude Code.

```sh
claude mcp add --scope user --transport stdio kalcp -- "$PWD/kalcp"
```

In a trusted project, check `/mcp`. For guided setup, choose the server's `setup` prompt from the slash menu or run `/mcp__kalcp__setup`.

**Optional signed plugin for Claude Code.** After [preparing a read-only key](authentication.md#create-a-dedicated-key), you can use the included [plugin](../.claude-plugin/plugin.json) for a session in place of the public registration.

1. Disable the public entry in `/mcp` to avoid duplicate tools. From the build directory run `claude --plugin-dir "$PWD"`. Use the same flag for later sessions.
2. Use the plugin's **Configure options** dialog under `/plugin` if it doesn't open automatically. Enter the ID in the masked field and select the local key file. [Claude Code's credential store](https://code.claude.com/docs/en/plugins/manifest-reference#user-configuration) holds the ID. The file setting saves the path, so keep the PEM in place.
3. Reconnect and verify the mode. If your version lacks these controls, use the [private launcher](authentication.md#private-local-launcher).

### Claude Desktop and other stdio clients

In [Claude Desktop](https://modelcontextprotocol.io/docs/develop/connect-local-servers), open **Settings → Developer → Edit Config**. Merge this entry into `claude_desktop_config.json` and fully restart the app. Keep existing servers. On Windows, use an escaped path such as `C:\\Tools\\kalcp.exe`.

```json
{
  "mcpServers": {
    "kalcp": {
      "command": "/absolute/path/to/kalcp",
      "args": []
    }
  }
}
```

For other clients, choose **stdio**, the same command and no arguments. Client configuration formats vary.

### Codex

Add the following to your [Codex config](https://developers.openai.com/codex/mcp/) in `~/.codex/config.toml` and reconnect.

```toml
[mcp_servers.kalcp]
command = "/absolute/path/to/kalcp"
```

For local signed reads, use the [private launcher](authentication.md#private-local-launcher) or forward existing ID and file-path variables with `env_vars = ["KALSHI_API_KEY_ID", "KALSHI_PRIVATE_KEY_PATH"]` in that table. Keep the PEM out of the config.

### ChatGPT

This project runs locally over stdio. A client that requires a URL cannot connect directly to the repository or an executable path. See [OpenAI's connection guide](https://developers.openai.com/apps-sdk/deploy/connect-chatgpt/) for separate client requirements. Keep authenticated instances private.

## Check the connection

Confirm that `draft_buy_limit` is the only tool. Choose the **setup** prompt if available. Otherwise give the agent the [setup instructions](../internal/mcpserver/agent-setup.md) or ask “Help me configure kalcp. Keep secrets out of chat.” The server also sends its current mode during MCP initialization. Clients decide which prompts and instructions they display.

To test a draft, provide an exact active market ticker, side, price and quantity. The first line should read **Draft only. No order placed.** A public draft can succeed without authentication, so use the [authentication checks](authentication.md#verify-rotate-or-disconnect) to verify signing.
