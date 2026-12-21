# Client compatibility

For a new connection, [ask your agent to install Kalcp](installation.md). The agent handles the commands and local paths. For optional signed access the assistant launches Kalcp’s [local setup tab](authentication.md) on that computer, outside MCP. Existing manual connections can continue using the same executable, flags and credential bindings.

## Codex

The helper checks the `kalcp` entry with the Codex CLI. It adds a missing local server, accepts an enabled entry with the same command and arguments, and stops on a mismatch. The client must load the new settings before a conversation can use the tools. A client filter that exposes only the old drafting tool will hide market lookups. Review the filter with the user before changing it. See [Codex MCP configuration](https://developers.openai.com/codex/mcp/).

## Claude Code

The helper checks the entry through Claude Code and uses user scope for new registrations. Unrecognized CLI responses or a conflicting scope stop setup. See [Claude Code MCP configuration](https://code.claude.com/docs/en/mcp).

Existing users of the [optional Claude plugin](../.claude-plugin/plugin.json) can keep using its [private configuration](https://code.claude.com/docs/en/plugins/manifest-reference#user-configuration) with an existing key file. This is a separate connection. Avoid adding another server or changing plugin settings during a normal install. The plugin’s saved fields do not automatically supply secrets to an agent's commands.

## Other local clients

For clients such as Claude Desktop, the agent needs a safe way to merge a single local server entry. The [helper's JSON option](installation.md#other-clients) describes the command and arguments and never contains key material. Keep all unrelated settings intact. If a client accepts only remote URLs, this checkout cannot serve as its endpoint. See [host requirements](distribution.md).

## Already connected

The optional `setup` MCP prompt accepts no arguments and reports the running mode. “Public mode” indicates unsigned reads. “Read-only production access verified at startup” indicates successful verification for this process. A saved registration alone does not prove that the client reloaded it.

For changes, ask the agent to keep the current connection, add read-only access or return to public access. Never supply credentials to the prompt or any tool. A successful public market request cannot verify account access.
