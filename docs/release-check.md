# Apple silicon release check · 2026-12-20

Mac running macOS 26.6.2 on arm64. Codex CLI 0.179.0-alpha.5.1 with a
disposable home and a trusted fixture project. The project defined one
Kalcp entry and an unrelated disabled entry. Go was absent from the install
and client PATH. The agent used the Mac's HTTPS download tools, with host
permission for network access. No login, browser, client settings edits or
market requests were needed during the trial.

| Build | Published commit | Archive SHA-256 |
| --- | --- | --- |
| A | [0867f4f37993f572a81f1ffc3539e0037af97ad3](https://github.com/prabogey/kalcp/releases/tag/canary-0867f4f37993f572a81f1ffc3539e0037af97ad3) | `7c600086a5c9309972826b81410e8c12e0e541fa9b97385294370c690e7cf11a` |
| B | [d34d8cc3c2fe6d7b7ba106af16bb332bae33a658](https://github.com/prabogey/kalcp/releases/tag/canary-d34d8cc3c2fe6d7b7ba106af16bb332bae33a658) | `b55986a3f8d004a8f7daa1a47c0e3dcc98d714f2e08fbe877f118d35ee30aa79` |

Both downloads passed tag, manifest, digest, thin Mach-O arm64, executable
permission and ad hoc signature checks. Both launched normally with system
protections in place. No quarantine bypass was used. Both early releases
predate the update flags. This trial used the KAL-017 helper built locally
to switch between the downloaded servers using the early pin path.

## Redacted transcript

Each letter stands for the exact full build ID `canary-<commit>` above.
The Codex app server reloaded its configuration and started a fresh project
thread for each client check. Global inventory alone missed the project entry.

| Action | Installed | Observed in Codex | Result |
| --- | --- | --- | --- |
| Install A twice | A | A | Public, registration confirmed, only `draft_buy_limit` |
| Update to B with A still reported | B | A | Reload required |
| Reload in project | B | B | Connected, public, only `draft_buy_limit` |
| Repeat B | B | B | Current, no registration change |
| Roll back with no download | A | B | Reload required |
| Reload in project | A | A | Connected, public, only `draft_buy_limit` |

Both project and user settings retained their original hashes. A separate
clean home also installed B twice and discovered the same single tool.

## Coverage limits

Stable packaging was exercised locally. Stable selection, incomplete and
unpublished releases, network failure, read-only storage, wrong architecture,
bad hashes, interruption and restart failure used fixtures. Signed mode used
temporary keys and synthetic HTTP responses. This check did not publish a
stable tag, connect a live account, use a browser-quarantined archive or
change an existing personal installation.
