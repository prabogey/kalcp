# Contributing to Kalcp

Use a local branch and keep changes focused. Start with the [offline example](README.md#try-the-demo). Tests and demos need no account. Use fictional contracts, synthetic JSON and temporary keys in examples, issues and pull requests.

## Code layout

| Location | Responsibility |
| --- | --- |
| [main.go](main.go) | Parse flags, initialize the client and run the stdio server. |
| [internal/kalshi](internal/kalshi) | Authenticate, pace allowed GETs, verify response identity and read fee metadata. |
| [internal/ticket](internal/ticket) | Resolve candidates, validate price bands, calculate premiums and fees and format drafts. |
| [internal/mcpserver](internal/mcpserver) | Expose the read-only tool and validate its schema. |
| [internal/sample](internal/sample) and [examples/offline](examples/offline) | Supply fictional markets and a separate demo executable. |
| [scripts](scripts) | Exercise the MCP protocol and collect license notices. |

Keep credential handling outside MCP. Preserve explicit terms, reject unverifiable contracts and keep all order execution outside this project. A change to tick sizes, fee handling or allowed endpoints should include a regression test and a corresponding update to [validation](docs/validation.md) or [authentication](docs/authentication.md).

## Check a change

Use Go 1.25 or newer and Python 3.9 or newer. Run from the repository root. The race detector needs a supported platform with cgo and a C compiler.

```sh
go fmt ./...
go mod tidy
go mod verify
go test ./...
go vet ./...
go test -race ./...
go build -o ./kalcp .
python3 scripts/demo.py
python3 scripts/notices.py --check
```

After an intentional protocol or output change, regenerate the synthetic transcript with `python3 scripts/demo.py --jsonrpc > docs/transcript.txt` and review the changes. Retrieval timestamps vary.

## Licenses and review

Contributions are under the [MIT License](LICENSE). Confirm that you can contribute the code. For dependency changes, run `python3 scripts/notices.py` and review [the generated notices](THIRD_PARTY_NOTICES.md). The script reads top-level LICENSE and NOTICE files for modules linked by the default Go build. Check nested packages, platform-specific files and additional attribution requirements separately. Include applicable notices with distributed binaries.

Before opening a pull request, run `git diff --check` and review staged files for keys, local paths, account identifiers and real market data. Describe what changed, how to reproduce it offline and which checks you ran. Follow the [security guidance](SECURITY.md) for sensitive findings.
