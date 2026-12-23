# Contributing to Kalcp

Use a local branch and keep changes focused. Start with the [offline example](README.md#try-the-demo). Tests and demos need no account. Use fictional contracts, synthetic JSON and temporary keys in examples, issues and pull requests.

## Code layout

| Location | Responsibility |
| --- | --- |
| [main.go](main.go) | Parse flags, initialize the client and run the stdio server. |
| [cmd/setup](cmd/setup) | Build, verify and register a per-user installation. The optional desktop tab lives in `cmd/setup/desktop`. |
| [internal/kalshi](internal/kalshi) | Authenticate, pace REST reads and signed ticker connections, and verify response identity. |
| [internal/marketdata](internal/marketdata) | Search, resolve contracts and format price and depth data independently of drafts. |
| [internal/present](internal/present) | Escape untrusted text for Markdown. |
| [internal/ticket](internal/ticket) | Resolve candidates, validate price bands, calculate premiums and fees and format drafts. |
| [internal/mcpserver](internal/mcpserver) | Register the read-only tools and embedded MCP Apps cards, validate schemas and return Markdown and structured data. |
| [internal/sample](internal/sample) and [examples/offline](examples/offline) | Supply fictional markets and a separate demo executable. |
| [tests](tests) | Go suites and fixtures under `_go`, the Go test runner and Python release tests. |
| [scripts](scripts) | Prepare a temporary setup bundle, exercise the MCP protocol and collect license notices. |

Keep credential handling outside MCP. Preserve explicit terms, reject unverifiable contracts and keep all order execution outside this project. A change to tick sizes, fee handling or allowed endpoints should include a regression test and a corresponding update to [validation](docs/validation.md) or [authentication](docs/authentication.md).

## Offline example

Use **Go 1.25+** and **Python 3.9+**. Python uses only the standard library and is optional for the server. The first build may download Go dependencies. The example itself uses fictional markets, ignores account credentials and never contacts Kalshi.

```sh
git clone --depth 1 https://github.com/prabogey/kalcp.git
cd kalcp
go mod download
python3 scripts/demo.py
```

The script launches a local server, lists its tools and checks four drafts. You can also [read the recorded MCP exchange](docs/transcript.txt) or print it with `python3 scripts/demo.py --jsonrpc`.

### Connect the offline example to a client

Build the example server first. These commands use a POSIX shell.

```sh
go build -o ./kalcp-example ./examples/offline
pwd
```

For clients that use `mcpServers`, replace the path below with the absolute path to the binary. Other clients may label the same settings **stdio**, **command** and **arguments**. On Windows, build with an `.exe` suffix and use a Windows path with escaped backslashes in JSON.

```json
{
  "mcpServers": {
    "kalcp-demo": {
      "command": "/absolute/path/to/kalcp-example",
      "args": []
    }
  }
}
```

Restart your client and confirm it lists the [five read-only tools](README.md#tool-reference). Try this prompt.

> Use kalcp-demo to draft a buy limit on DEMO-FAIR-RAIN. Buy 12 Yes at $0.425 per contract. My all-in cap is $5.10. Show the full result.

To test ambiguity, compare `DEMO-RACE-RED` and `DEMO-RACE-BLUE`. The tool should ask you to choose before calculating a premium.

## Check a change

Use Go 1.25 or newer and Python 3.9 or newer. Run from the repository root. The race detector needs a supported platform with cgo and a C compiler.

```sh
gofmt -w cmd internal examples main.go tests
go run ./tests go mod tidy -diff
go mod verify
go test ./...
go vet ./tests
go run ./tests go vet ./...
go test -race ./...
go build -o ./kalcp .
python3 scripts/demo.py
python3 scripts/notices.py --check
PYTHONPATH=scripts python3 -m unittest discover -s tests
```

### Where tests live

Mirror the package path under [tests/_go](tests/_go), including its `testdata`.
For example, put tests for `internal/ticket` in `tests/_go/internal/ticket`.
Go ignores directories starting with an underscore during package discovery.
The [runner](tests/main.go) copies sources, fixtures and tests into a temporary
module so tests can use private names and package-relative paths. It removes
the copy when the command exits.

`go test ./...` runs the suite through `tests/TestPackages`. To select a
package or test, pass the full command to the runner from the repository root.
For example, use `go run ./tests go test -run TestToolContract ./internal/mcpserver`.
Use `bash scripts/ci.sh coverage` for per-package coverage. Give output files
absolute paths if you want to keep them after the temporary module is removed.

The setup tests use disposable signing keys, fixture HTTP responses, simulated client CLIs and a real MCP subprocess. Leave the client integration flags unset for offline development. After changing the release pin in either preparation script, verify all six platform checksums against [official Go downloads](https://go.dev/dl/). If you have the corresponding CLIs on your PATH, you can also test registration in temporary client configurations.

```sh
KALCP_TEST_CODEX=1 go run ./tests go test -count=1 ./cmd/setup -run TestCodex
KALCP_TEST_CLAUDE=1 go run ./tests go test -count=1 ./cmd/setup -run TestClaudeRegistration
```

The setup suite binds ephemeral IPv4 loopback sockets. For an optional browser trial on a computer with Chrome, Node, `playwright-core` available to Node and Codex, run `KALCP_TEST_BROWSER=1 KALCP_TEST_CODEX=1 go run ./tests go test -count=1 ./cmd/setup -run TestDesktopBrowser`. The test uses an isolated headless browser in place of the system opener, an in-memory clipboard, disposable Codex settings and an installed test executable with a fixture HTTP transport. It never follows the Kalshi link. These tools are for development only. Check the default browser opener, OS file protections and client reload separately on each desktop. Keep real sign-in out of automated tests.

After an intentional protocol or output change, regenerate the synthetic transcript with `python3 scripts/demo.py --jsonrpc > docs/transcript.txt` and review the changes. Retrieval timestamps vary.

### Test the result cards

Four tools link to static `ui://kalcp/v2/` resources in the tool descriptor.
Keep the search descriptor free of a template URI. Some hosts mount a view
before arguments or results arrive. Only an explicit `purpose: "browse"`
search includes a result-level `_meta.ui.resourceUri` hint. Hosts that only
read descriptors can show the returned Markdown instead. Intermediate
search text is addressed to the assistant.

The server embeds [the shared assets](internal/mcpserver/ui)
at build time. No frontend build or CDN is required. Bump the resource version
when changing the card contract so hosts can invalidate cached templates.
The cards consume `structuredContent` through the MCP Apps bridge. Keep money
calculations in Go and use the quote's `display` labels for available prices.
Never turn raw exchange text into markup. The cards have no tool-call access.

Use the shared [card styles](internal/mcpserver/ui/cards.css) for both host
themes. Keep labeled YES and NO asks together at 320px with the bid, size,
timestamp and delay warning visible. Show missing prices as unavailable.
Keep the draft status and exact contract prominent. Separate premium, unused
budget, fee and total. Show the conditional payout with net profit for each
balance precision. Unknown fees mean an unknown total and net profit. Only the host
can open a verified event link. Selecting a ticker highlights text locally.

The default suite checks resource discovery, the five descriptors and quote
labels. To check the rendered snapshots and interactions, use Chrome, Node
and a copy of `playwright-core` available to Node.

```sh
KALCP_TEST_BROWSER=1 go run ./tests go test -count=1 ./internal/mcpserver -run TestCardBrowser
```

This test feeds fictional MCP results into the bundled pages inside a sandboxed
iframe. It intercepts navigation and rejects unexpected requests. It checks
640px light and 320px dark layouts, verifies the visible text against
[`cards.txt`](tests/_go/internal/mcpserver/testdata/cards.txt), and exercises
missing prices, blocked tickets and unknown fees. Set `KALCP_TEST_CAPTURE`
to an absolute temporary directory to inspect screenshots and the latest text
before accepting any intentional snapshot changes.

For a host check, run the offline example in an MCP Apps client and a text-only
client. Ask for the Red relay quote, then a $1.75 YES draft. Check the entire
turn after rendering. Each result should appear once, including on a delayed
render. Disable the view and confirm the text preserves the warnings. Resource
reads alone cannot verify visibility or the host's final assistant message.
Try `DEMO-RACE` as both a matchup overview and a request for one contract,
`DEMO` for multiple events, `snow` for no matches and an explicit browse.
Check that there is no intermediate list, and that selecting a ticker after
a clarification goes directly to the requested result.

### Run CI locally

The [CI workflow](.github/workflows/ci.yml) runs five Linux jobs for pull requests
to `main` and pushes to `main`. To run them together, use Bash, Go 1.26.12,
golangci-lint 2.16.0 and Gitleaks 8.30.1 on your PATH.

```sh
bash scripts/ci.sh
```

Pass a job name to run one check, for example `bash scripts/ci.sh lint`.

| Job | What it checks |
| --- | --- |
| `check` | Verifies modules, formatting, vet, tests with and without the race detector, the offline demo, notices and release tests. CI also cross-compiles both binaries for Apple silicon. |
| `lint` | [Go lint rules](.golangci.yml), package boundaries and import groups. Run `golangci-lint fmt ./... ./tests/_go` to fix imports. |
| `secrets` | Gitleaks scans the available history of HEAD and staged changes with redaction. CI fetches full history. |
| `vuln` | Go downloads the pinned govulncheck tool and checks for calls to known vulnerable functions using the public Go vulnerability database. |
| `coverage` | Runs the Go suite, including the MCP contract test, and writes `coverage.out`. CI reports per-package and overall statement coverage without a threshold. |

`TestToolContract` checks the tool names, read-only annotations and input schemas
returned by `tools/list` in offline, public and signed modes using fictional
data. For an intentional schema change, review the client impact and update
the relevant fixtures, including the [draft schema](tests/_go/internal/mcpserver/testdata/draft_buy_limit.schema.json).
Changes to argument descriptions alone require no fixture update.

## Licenses and review

Contributions are under the [MIT License](LICENSE). Confirm that you can contribute the code. For dependency changes, run `python3 scripts/notices.py` and review [the generated notices](THIRD_PARTY_NOTICES.md). The script reads top-level LICENSE and NOTICE files for modules linked by the server and installer builds. Check nested packages, platform-specific files and additional attribution requirements separately. Include applicable notices with distributed binaries.

Before opening a pull request, run `git diff --check` and review staged files for keys, local paths, account identifiers and real market data. Describe what changed, how to reproduce it offline and which checks you ran. Follow the [security guidance](SECURITY.md) for sensitive findings.

Include short, public-facing bullets under **Release notes** in the PR.
The [release workflow](docs/releases.md#versioning-and-notes) uses the PR
title if the section is empty. For a deliberate major change, add the
`release:major` label and explain migration steps.

Merges and tag pushes leave binary releases unchanged. A maintainer chooses
a version and [starts publication manually](docs/releases.md#publish-a-binary).
No special PR title or commit marker is needed.
