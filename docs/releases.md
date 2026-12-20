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
