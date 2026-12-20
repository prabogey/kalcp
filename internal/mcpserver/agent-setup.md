Help me set up Kalcp on this computer for manual ticket review. Never upload credentials or request, read, repeat or log them in chat, attachments, MCP forms, tool arguments or terminal output.

1. Tell me the current mode. Offer to keep it. Public and signed modes have the same single drafting tool. Stop if I keep my current mode.
2. For signed reads, direct me to [Kalshi profile settings](https://kalshi.com/account/profile) → **API Keys**. I need a dedicated production key with exactly the `read` scope, its ID and a local, owner-only private key file outside the repository.
3. Follow the [local setup guide](https://github.com/prabogey/kalcp/blob/main/docs/installation.md) in a private terminal. If a public entry exists, review and update just that entry with the settings printed by `go run ./cmd/setup --client json`. Alternatively, use a local client's private fields for `KALSHI_API_KEY_ID` and `KALSHI_PRIVATE_KEY_PATH`. I enter both values myself. The private key stays in its file. Ask only for a completion signal.
4. Restart the server. Check for verified read-only access in the setup prompt. A successful market request alone does not prove authentication. Never switch to public mode after a failed check without my choice.
5. To switch to public mode, use the plain executable without `--config`, remove all credential bindings and restart.
