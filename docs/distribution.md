# Installing from a phone, desktop or cloud workspace

[Installation commands](installation.md) · [Client configuration](setup.md) · [Account access](authentication.md)

**Share the GitHub link. Each user chooses the computer or workspace that runs the agent.** The phone can control that agent. The agent needs permission to run Go and register a local stdio MCP server on the chosen host. Kalcp does not require a shared service.

> Install https://github.com/prabogey/kalcp on the host running this agent. Follow AGENTS.md. Start with public reads using --public, register Kalcp for my client and verify draft_buy_limit. Keep any existing signed setup intact. Never ask for keys in chat.

## Where to send that request

| Starting point | Where the MCP runs | How to proceed |
| --- | --- | --- |
| Codex on mobile | Connected Mac or Windows PC | [Pair the computer](https://learn.chatgpt.com/docs/mobile), keep it online, select it and the project in Codex, then send the prompt. [MCP configuration comes from the connected host](https://learn.chatgpt.com/docs/remote-connections). Availability depends on rollout and workspace settings. |
| Claude Code on mobile or web | The computer running Claude Code | Enable [Remote Control](https://code.claude.com/docs/en/remote-control) on the computer and open its session in the Claude app or browser. Ask that session to install Kalcp. Keep the session available. |
| Local coding agent | The computer running the client | Run the [installer](installation.md) for Codex, Claude Code or another stdio client. Restart the client to load its updated tool list. |
| Personal remote workspace | The selected runtime | Check that it permits stdio servers, persists the profile and executable, loads its own MCP settings, and can reach Kalshi. An ephemeral build worker may pass the installer check without making the tool available in later chats. |
| Regular ChatGPT chat | A connected MCP service | [OpenAI lists direct custom MCP setup as web-only](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt). Eligible workspaces can connect a private stdio server using [Secure MCP Tunnel](https://developers.openai.com/api/docs/guides/secure-mcp-tunnels). This is separate from Codex on mobile. |
| Claude custom connector | A reachable remote MCP service | [Claude connects from Anthropic's infrastructure](https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp). Use Claude Code Remote Control to access an existing computer's stdio tools. |

A phone with only a chat window and no compatible execution host cannot install this Go process from a URL. If a client requires an endpoint, a GitHub repository URL will not work. The installer never opens a port, creates a tunnel or publishes a plugin.

## Choosing credentials

**Public access** works for market verification and ticket drafting. On a new installation, `go run ./cmd/setup --public --client codex` needs no terminal input. Use `--client claude` or `--client json` where appropriate. It explicitly ignores inherited credentials. A successful public check confirms tool discovery, with no live market or account request.

**Signed access** is a per-user choice. A user can add it later by running `go run ./cmd/setup --replace` on that host in a private terminal. This keeps the same client entry. Alternatively, use the [manual client configuration](authentication.md#private-client-settings) with the host's private secret controls. A user-controlled secret manager can mount a protected key file for the Kalcp process and supply the ID and absolute path. The file must remain available whenever the process starts. Do not give an agent shell access to a key you would not trust it to read. Other processes running as your user may read the same files.

[Kalshi's public endpoints](https://docs.kalshi.com/getting_started/quick_start_market_data) do not require a key. Signed public requests use the IP budget first and can fall through to the account's [read budget](https://docs.kalshi.com/getting_started/rate_limits). Authentication does not remove rate limits.

[Kalshi's own MCP](https://docs.kalshi.com/getting_started/mcp) offers public discovery and OAuth for portfolio reads and alerts. Keep that connection separate. The [exchange schema](https://docs.kalshi.com/openapi.yaml) specifies an API key, timestamp and signature for both `GET /api_keys` and `GET /account/limits`. These are Kalcp's signed startup checks. A sign-in to a separate MCP does not grant Kalcp those credentials.

## Distribution options

| Method | What it distributes | Fit for Kalcp |
| --- | --- | --- |
| GitHub and agent setup | Source, instructions and a per-user installer | Available today. The user chooses the execution host and retains control of credentials. |
| [MCP bundle](https://github.com/modelcontextprotocol/mcpb) | A local executable and manifest for supported desktop clients | A possible future alternative to a Go toolchain. Requires building, checking and distributing platform artifacts. |
| [MCP Registry](https://modelcontextprotocol.io/registry/quickstart) | Discovery metadata for packages or remote servers | A listing does not run a service or supply per-user credentials. |
| [Streamable HTTP](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports) | A reachable MCP endpoint | A separate design for URL-only clients. A shared service would need [MCP authorization](https://modelcontextprotocol.io/specification/2025-11-25/basic/authorization), isolated user accounts and a separate exchange authentication strategy. |

**Verification boundary.** The local setup and stdio checks were exercised on Linux with temporary client configurations. Signed tests used disposable keys and synthetic exchange responses. Phone pairing, user-specific workspaces, tunnels, interactive sign-in and a live production account remain unverified. No hosted endpoint, bundle release or registry listing is part of this project.
