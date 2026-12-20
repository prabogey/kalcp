#!/bin/sh
# Agent build step. No credentials, account access or client changes.
set -eu
umask 077
unset KALCP_SETUP_KEY_ID KALSHI_API_KEY_ID KALSHI_PRIVATE_KEY_PATH KALSHI_PRIVATE_KEY_PEM
unset GOOS GOARCH GOROOT GOFLAGS
export CGO_ENABLED=0 GOWORK=off GOENV=off GOTOOLCHAIN=local
cd "$(dirname "$0")/.."
work=$(mktemp -d "${TMPDIR:-/tmp}/kalcp-build.XXXXXXXX")
work=$(cd "$work" && pwd -P)
trap 'rm -rf "$work"' EXIT
compiler=go
if ! go version 2>/dev/null | grep -Eq '^go version go(1\.(2[5-9]|[3-9][0-9]|[1-9][0-9]{2,})|[2-9][0-9]*\.)'; then
    case "$(uname -s)-$(uname -m)" in
        Darwin-arm64) platform=darwin-arm64; digest=8b4ad658d0e26c675a8ea1577dd19720e0abaa71d1b74745fb780e271889674d ;;
        Darwin-x86_64) platform=darwin-amd64; digest=2fe7122cfcb50fd1e41e804402900c9ff142bd00aa9e4ffaa0de4f0340b0b5e6 ;;
        Linux-aarch64|Linux-arm64) platform=linux-arm64; digest=f9d17b1a3568a74cf5ff519f43de64dd6b90460fb0fc875324b3df8aba991428 ;;
        Linux-x86_64) platform=linux-amd64; digest=625e6b3f7170876645a980a9c5813c1bba8b3182ba2d06f002b8dcbb599b9f1f ;;
        *) echo "This host needs an available Go 1.25+ compiler." >&2; exit 1 ;;
    esac
    echo "Preparing a temporary Go compiler for this host." >&2
    curl -fsSL --retry 2 --proto '=https' --proto-redir '=https' \
        "https://go.dev/dl/go1.26.12.$platform.tar.gz" -o "$work/go.tar.gz"
    if command -v sha256sum >/dev/null; then
        actual=$(sha256sum "$work/go.tar.gz")
    else
        actual=$(shasum -a 256 "$work/go.tar.gz")
    fi
    [ "${actual%% *}" = "$digest" ] || { echo "Go download verification failed." >&2; exit 1; }
    tar -xzf "$work/go.tar.gz" -C "$work"
    compiler="$work/go/bin/go"
fi
mkdir "$work/tools"
"$compiler" build -buildvcs=false -mod=readonly -trimpath -o "$work/tools/" . ./cmd/setup
rm -rf "$work/go" "$work/go.tar.gz"
trap - EXIT
printf '%s\n' "$work/tools/setup"
