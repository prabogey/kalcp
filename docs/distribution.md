# Where Kalcp runs

[Chat setup](installation.md) · [Client compatibility](setup.md) · [Account access](authentication.md)

Share the [repository link](https://github.com/prabogey/kalcp) in a coding agent with access to the computer that will use Kalcp. The agent prepares a per-user executable. The client starts it over standard input and output (stdio). No separate Kalcp app, public endpoint or always-on service is required.

| Starting point | What must be available |
| --- | --- |
| macOS or Linux | A persistent user account, a local stdio client and a shell the agent can use. For a temporary compiler the script uses curl, tar and sha256sum or shasum. |
| Windows | A persistent user account with private storage supporting Windows access controls and hard links, and permission to run PowerShell scripts. Use the same environment as the target client. A Windows installation and a Linux workspace under WSL are separate. |
| Phone or tablet | Select a connected computer in [Codex](https://learn.chatgpt.com/docs/remote-connections) or an existing [Claude Code Remote Control session](https://code.claude.com/docs/en/remote-control). Keep that computer online. Availability varies by client, platform and policy. Installation and verification happen there. |
| Personal remote workspace | It must retain the binary, profile, keys and client settings, permit stdio and have outbound access. An isolated build job cannot install into another computer’s client. |
| Chat without command access or a URL-only MCP client | Cannot install this local server from a GitHub URL. Select a connected agent with host access. No tunnel or hosted deployment is provided. |

The agent can retrieve the source with Git or a trusted checkout facility. The build needs cached modules or access to Go dependencies. On Intel/AMD 64-bit and ARM64 hosts the preparation scripts can fetch a checksum-pinned [official Go archive](https://go.dev/dl/) if needed. Other architectures need compatible Go 1.25+ already available. The scripts do not change system PATH or install a global compiler. Host policy may restrict downloads or running binaries from temporary storage.

Automatic registration uses the [Codex CLI](https://developers.openai.com/codex/mcp/) or [Claude Code CLI](https://code.claude.com/docs/en/mcp). On Windows the helper looks for native .exe commands. A shell-only shim or a desktop client without a reachable CLI may need an agent with its own supported settings integration. A reload may require starting another session.

**A private secret control is a separate capability.** A client that supports MCP, a phone connection or ordinary chat questions may still lack private input for the installer. In that case public setup works and existing signed profiles can be reused. New signed setup waits for a host that can bind the API Key ID privately. Kalcp does not create a secret field in ChatGPT or inherit another connector's login.

## Verification boundary

Offline tests use temporary files, disposable keys, simulated client commands, a local MCP subprocess and synthetic exchange responses. Cross-compilation alone cannot validate Windows access controls, phone pairing, host secret controls, CLI versions, reload behavior or production authentication. Validate those separately in the live-test project.
