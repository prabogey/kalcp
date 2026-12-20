# Security and privacy

Kalcp is designed for one local user. The server speaks MCP over stdin and stdout. The server has no inbound network listener. Only the separate desktop setup helper temporarily listens on IPv4 loopback. There is no remote-user authentication or tenant isolation. Do not expose an authenticated process as a shared service.

- Use the [offline example](README.md#try-the-demo) when demonstrating the tool. It uses fictional markets and ignores credentials.
- Keep keys outside the checkout. Never put a key, signature, account identifier or live API payload in a chat, issue, pull request or demo transcript. The `read` scope can access more data than Kalcp uses.
- Register only the generated public key. Enter the ID only in Kalcp’s local setup tab on a trusted computer. Never record or share that tab. Protect the local private keys and `account.json` as sensitive data. See [account privacy](docs/authentication.md). Setup stores only the executable and profile paths in the client entry. Keep credentials out of MCP requests, including the zero-argument `setup` prompt.
- Treat market text as untrusted data. Check the exact market, rules and prices on the exchange yourself. A ready draft does not place, reserve or authorize an order.
- A client can retain the prompt, tool arguments and result. Review client logging and data policies before using live data. See [the network boundary](docs/authentication.md#what-gets-sent) for the server's outbound requests.
- If a key is exposed, revoke it through your account, create a replacement with only read permission, and restart the client. Removing a file from Git does not revoke a key or erase earlier commits.

## Report a problem

For sensitive reports, use **Security → Report a vulnerability** on the GitHub repository if available. If private reporting is unavailable, request a private contact channel from the maintainer without posting the details publicly. Include the affected commit, platform and reproduction steps using synthetic inputs. Omit secrets and live data.
