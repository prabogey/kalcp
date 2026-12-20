# Where Kalcp runs

[Chat setup](installation.md) · [Client compatibility](setup.md) · [Account access](authentication.md)

Share the [repository link](https://github.com/prabogey/kalcp) in a coding agent with access to the computer that will use Kalcp. The agent prepares a per-user executable. The client starts it over standard input and output (stdio). The setup helper exits after registration. The computer must remain available to run the server.

| Starting point | What must be available |
| --- | --- |
| Apple silicon macOS | [Verified prebuilt releases](releases.md). A native shell, GitHub access and writable Application Support storage. A graphical desktop and browser are needed only for new account connections. |
| Intel macOS | Source build. For registration, a logged-in graphical session and a default browser accessible through `/usr/bin/open`. |
| Linux | For registration, a graphical session with `DISPLAY` or `WAYLAND_DISPLAY`, `xdg-open` and a default browser on this computer. |
| Windows | PowerShell script execution, per-user storage supporting ACLs and hard links, and a default browser accessible via Windows URL handling (`rundll32.exe`). Use the same environment as the client. Windows and WSL are separate. |
| Phone or tablet | Installation, registration and runtime require a computer. Mobile installation and device pairing are deferred to KAL-016. |
| Computer without a graphical desktop | Public mode and reuse of working signed credentials are available. Open new registration from the desktop of the same computer. |
| Chat without command access or a URL-only MCP client | Cannot install this local server from a GitHub URL. Select a connected agent with host access. No tunnel or hosted deployment is provided. |

Use a persistent user account and local stdio client. For [source builds](installation.md#source-preparation), the agent can retrieve the source with a trusted checkout facility or Git. macOS and Linux need a shell, curl, tar and sha256sum or shasum to bootstrap Go. The build needs cached modules or access to Go dependencies. On Intel/AMD 64-bit and ARM64 hosts the preparation scripts can fetch a checksum-pinned [official Go archive](https://go.dev/dl/) if needed. Other architectures need compatible Go 1.25+ already available. The scripts do not change system PATH or install a global compiler. Host policy may restrict downloads or running binaries from temporary storage.

Automatic registration uses the [Codex CLI](https://developers.openai.com/codex/mcp/) or [Claude Code CLI](https://code.claude.com/docs/en/mcp). On Windows the helper looks for native .exe commands. A shell-only shim or a desktop client without a reachable CLI may need an agent with its own supported settings integration. A reload may require starting another session.

New signed connections need a current browser supporting JavaScript, Fetch Metadata and WebSockets, plus permission to launch it and use an ephemeral loopback port. Keep the setup helper running. If the tab does not connect within 45 seconds, retry from the same desktop. Do not copy setup links to another browser or device. No chat secret field, hosted endpoint or persistent listener is needed.

## Verification boundary

Offline tests use temporary files, disposable keys, isolated or simulated client configurations, local MCP subprocesses and synthetic exchange responses. Cross-compilation alone cannot validate desktop launch, Windows access controls, CLI versions, client reloads or production authentication. Keep live account testing separate.
