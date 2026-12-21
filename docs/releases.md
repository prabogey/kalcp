# Apple silicon releases

[GitHub Releases](https://github.com/prabogey/kalcp/releases) is the catalog. The
[workflow](../.github/workflows/release.yml) checks pull requests to main and
pushes to main or version tags on a native Apple silicon runner. Only a successful
push build can reach the separate job with permission to publish.

- By default, a successful main build publishes a numbered canary such as `v0.4`.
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

## Skip a canary

For test or documentation changes, put `[skip canary]` in the PR title
and keep it in the merge or squash commit message. For a rebase or a
multi-commit push, put the marker in the last commit reaching `main`.
The workflow reads that commit's message. A PR description alone has no effect.

The required Apple silicon check still runs before merge. On the marked
push, GitHub shows the release jobs as skipped. No Mac is assigned, no
archive is built and the canary version stays unchanged. Regular CI still
runs. The next unmarked push builds normally, and stable version tags
always run the release checks.

## Runner availability

The release checks run on native Apple silicon using `macos-26`. If GitHub
reports that it could not assign a hosted Mac before any step ran, the
[recovery workflow](../.github/workflows/retry-release.yml) retries that
push once on `macos-15`. It checks that the branch or version tag still
points to the original commit. Both attempts require all checks, including
launching the extracted binaries and verifying the MCP handshake.

If both queues are unavailable, wait for capacity and use **Re-run failed
jobs** on the affected Actions run after checking the ref is still current.
PRs, manual cancellations, failures after startup and publication failures
receive no automatic retry. Review the failed step before retrying manually.

## Versioning and notes

Main builds queue through publication so two simultaneous merges do not
choose the same version. The first canary is **v0.1**. An ordinary merge
increments the minor number, including **v0.9 → v0.10**. Add
[`release:major`](https://github.com/prabogey/kalcp/labels/release%3Amajor)
to a PR before merging to advance the major number and reset minor to zero.
Use **v1.0** to signal that the client and tool interfaces are ready for a
compatibility commitment. Reserve later major increments for changes that
require existing users or integrations to adapt. Include migration steps.

This two-part preview sequence is separate from stable releases. A stable
version requires a three-part tag such as `v1.0.0`. Main releases take the
highest published major and minor into account. Release titles and tags
match starting at v0.4. The first three canaries retain their original
immutable `canary-<full commit>` tags. Use those original tags for exact pins.

The workflow takes single-line bullets from the merged PR's
`## Release notes` section and links the PR. It falls back to the PR title
or the commit subject on a direct push. Commits and checksums remain in
`manifest.json`. MCP reports `vMAJOR.MINOR+<full commit>` for numbered canaries.

## Local packaging

For a local check on Apple silicon, run the [repository checks](../CONTRIBUTING.md#check-a-change)
in a clean checkout, then run `python3 scripts/package.py "$(mktemp -d)"`.
Pass `--canary v0.10` or `--tag v1.2.3` to exercise numbered canary or stable packaging. Neither command
publishes. The test checks architecture and ad hoc signatures, extracts the
archive, runs the helper with a disposable home and no Go on PATH, and requires
public MCP startup and discovery of the expected read-only tools. These binaries have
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
| Exact tag | Only that release, such as `v0.4` or `v1.0.0`. Use the full original tag for the first three canaries. |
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
reported mode and the [tool set](../README.md#tool-reference) for that build.
Versions through v0.6 have only `draft_buy_limit`. An unknown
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
