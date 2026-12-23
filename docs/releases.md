# Apple silicon releases

Binary releases are manual. Pull requests and pushes to `main` run
[Linux CI](../.github/workflows/ci.yml), including an Apple silicon cross-build.
Merges and tags leave [GitHub Releases](https://github.com/prabogey/kalcp/releases)
unchanged. The latest download can lag behind `main`.

## Publish a binary

1. Check that the intended commit is at the tip of `main` and review its CI results.
2. Open [Actions → Apple silicon release](https://github.com/prabogey/kalcp/actions/workflows/release.yml).
   Select **Run workflow** and choose **main**.
3. Enter the exact version and run the workflow. This requests publication
   once verification succeeds. Use [local packaging](#local-packaging) for a dry run.

| Version input | What the maintainer prepares | Result |
| --- | --- | --- |
| `vX.Y`, for example `v0.9` | Choose an unused two-part version. Leave the tag creation to the workflow. | Canary prerelease |
| `vX.Y.Z`, for example `v1.0.0` | Push the three-part tag at the selected `main` commit before starting the workflow. | Stable release |

The [workflow](../.github/workflows/release.yml) pins the selected commit at dispatch.
Linux validates the version and tag and prepares release notes before requesting a Mac.
Apple silicon runs the offline checks, builds the server and setup helper, verifies
the extracted executables and checks the MCP handshake. Only the final Linux job
can write a release. It checks the tag again and verifies the manifest against
the requested version, channel, commit, platform and archive digest.

The two assets are `manifest.json` and `kalcp-darwin-arm64.tar.gz`. The archive
contains the matching `kalcp` and `setup` executables, license and notices.
The job downloads both draft assets and compares them byte for byte before
publication. Keep [immutable releases](https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases)
enabled. Never overwrite a published asset or move a tag. If an upload fails,
inspect the draft and remove only that unpublished draft before trying again.
Publish corrections from a new commit or version.

## Runner availability

Only a manual release requests a hosted Mac. If GitHub cannot assign the first
`macos-26` job, check the selected commit and choose **Re-run failed jobs**
to try `macos-15`. Both use Apple silicon and run the same checks. There is
no automatic retry. If the run's artifacts have expired, start a fresh manual
release after checking the version, tag and any existing draft.

## Versioning and notes

Maintainers choose the version at publication time. Use the next minor number
for ordinary canaries, such as **v0.9 → v0.10**, and reserve major increases
for deliberate compatibility changes. The `release:major` label adds a notice
to the release notes. It does not select a version or trigger a release.

Each release includes merged PRs on the first-parent history of `main` since
the last published commit in that channel. The workflow uses single-line bullets
from each PR's `## Release notes` section or falls back to its title.
If there are no matching PRs it uses the commit subject. The first three canaries
retain their original immutable `canary-<full commit>` tags. Use those tags for
exact pins. MCP reports `vMAJOR.MINOR+<full commit>` for numbered canaries.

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
| `stable` | Newest complete immutable version release. Unavailable until a maintainer publishes one. |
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
