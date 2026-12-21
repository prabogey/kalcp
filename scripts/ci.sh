#!/usr/bin/env bash
# Run the same checks as .github/workflows/ci.yml from a local checkout.
set -euo pipefail
cd "$(dirname "$0")/.."

lint() {
    golangci-lint run ./tests
    go run ./tests golangci-lint run ./...
}

vuln() {
    go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
}

secrets() {
    # Include merge resolutions as well as changes removed by later commits.
    gitleaks git --redact --log-opts="--full-history -m HEAD" .
    gitleaks git --redact --pre-commit --staged .
}

coverage() {
    go run ./tests go test -coverprofile="$PWD/coverage.out" ./...
    go tool cover -func=coverage.out | tail -n 1
}

case "${1:-all}" in
    lint|vuln|secrets|coverage) "$1" ;;
    all)
        lint
        secrets
        vuln
        coverage
        ;;
    *) echo "Usage: bash scripts/ci.sh [lint|vuln|secrets|coverage]" >&2; exit 2 ;;
esac
