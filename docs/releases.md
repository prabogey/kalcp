# Apple silicon releases

[GitHub Releases](https://github.com/prabogey/kalcp/releases) is the catalog. The
[workflow](../.github/workflows/release.yml) checks pull requests to main and
pushes to main or version tags on a native Apple silicon runner. Only a successful
push build can reach the separate job with permission to publish.

- Each main commit gets a prerelease called `canary-<full commit>`.
- A maintainer can push a `vMAJOR.MINOR.PATCH` tag at the intended commit for a
  stable release. Other tag formats cannot publish.
- The two assets are `manifest.json` and `kalcp-darwin-arm64.tar.gz`. The archive
  holds the matching `kalcp` and `setup` executables, license and notices. The
  manifest binds the version, channel, full commit, OS, architecture, archive
  name and lowercase SHA-256. The server reports its version and full commit in
  MCP initialization and the setup prompt. Setup checks them during discovery.

The job downloads both uploaded draft assets and compares them byte for byte
before publication. Keep [immutable releases](https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases)
enabled. Never overwrite a published asset or move a tag. If an upload fails,
inspect the draft and remove only that unpublished draft before retrying the
job. Publish corrections from a new commit or version. There is no mutable
channel file to update after publishing.

For a local check on Apple silicon, run the [repository checks](../CONTRIBUTING.md#check-a-change)
in a clean checkout, then run `python3 scripts/package.py "$(mktemp -d)"`.
Pass `--tag v1.2.3` to exercise stable packaging locally. Neither command
publishes. The test checks architecture and ad hoc signatures, extracts the
archive, runs the helper with a disposable home and no Go on PATH, and requires
public MCP startup and discovery of the sole read-only tool. These binaries have
no Developer ID signature or notarization. If macOS blocks launch, stop and
record the blocker. Keep platform protections and quarantine attributes intact.

## Select and verify a build

Use the [installation steps](installation.md#what-the-agent-runs) with exactly
one selector for `install.sh`. The preview defaults to canary in the agent
instructions. The script itself requires an explicit selector.

| Request | Selection |
| --- | --- |
| `canary` | Newest complete immutable main prerelease by GitHub creation time. |
| `stable` | Newest complete immutable version release. Unavailable until a maintainer tags one. |
| Exact tag | Only that release, including the complete hash for a canary. |
| Full lowercase 40-character commit | Exactly one release. If both channels point at it, select the tag instead. |

The script reads all pages of public GitHub release and tag metadata, reports
the full commit before downloading assets and checks both file digests. An
unpublished draft, a failed build and an incomplete release are ineligible.
A verification failure stops the request. Do not silently try another build.

On the Mac where the client runs, ask for host permission to download from
GitHub and write to the user's Kalcp Application Support folder if blocked.
Retry the same operation in that user's session. Never change trust or use a
temporary installation to stand in for their live one.

Run the selected helper with `--bundle --update --client codex` from the
target project. Use the same client as the install. For an existing manual
JSON registration, verify the entry independently before and after setup.
Updates never add a missing registration. The setup lock covers staging,
an MCP handshake, the atomic server rename and a second handshake through
the registered path. A failed second check restores the earlier files.

Pass `--running-build` only with an ID observed in the active session.
`requested_build` and `installed_build` identify the switch. `running_build`
echoes the observation. Use the client’s reload control or a fresh session,
then compare MCP `serverInfo.version` or the setup prompt against the installed
build. Codex project registrations require a project session. Check the
reported mode and exactly one read-only tool, `draft_buy_limit`. An unknown
or mismatched ID requires reload. A legacy source version lacks a commit.

## Offline rollback

Use the cached helper from the installed release on the same Mac. The agent
runs these commands in the target project. Keep all paths private.

```sh
set -eu
root="$HOME/Library/Application Support/kalcp"
sum=$(shasum -a 256 "$root/kalcp")
pair="$root/versions/${sum%% *}"
expected=$(plutil -extract setup_sha256 raw "$pair/build.json")
actual=$(shasum -a 256 "$pair/setup")
[ -n "$expected" ] && [ "${actual%% *}" = "$expected" ] || exit 1
"$pair/setup" --bundle --rollback --client codex
```

The old release is identified by the installed server's digest. An interrupted
switch leaves the link for the active build intact. A first upgrade also
preserves a working unversioned server. A repeat keeps the same rollback point.
On a signed installation offline rollback probes only public startup using a
temporary profile. It leaves the signed profile untouched. Reconnect to confirm
signed startup and the version in a fresh session. No account tab is needed.

## Early pins

The first two canaries predate the update flags. To pin either one on an
existing installation, prepare the exact requested download with `install.sh`.
Use a verified update-capable helper with `--bundle --update --from` followed
by that downloaded helper path. Keep the update-capable helper for offline
rollback from these early builds. Only supply a pair just verified by the
download script. The requested pin determines the installed version.

See the [Apple silicon test record](release-check.md) for the first two
downloaded archives and the isolated Codex results.
