"""Build and smoke-test one Apple silicon release from a clean checkout."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import subprocess
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parents[1]
ARCHIVE = "kalcp-darwin-arm64.tar.gz"
PACKAGE = "github.com/prabogey/kalcp/internal/buildinfo"


def package(output, tag=None, canary=None):
    if platform.system() != "Darwin" or platform.machine() != "arm64":
        raise SystemExit("Package and test releases on a native Apple silicon Mac")
    commit = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
    if tag and not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", tag):
        raise SystemExit("Stable releases require a vX.Y.Z tag")
    if canary and not re.fullmatch(r"v[0-9]+\.[0-9]+", canary):
        raise SystemExit("Canary releases require a vX.Y version")
    version = tag or canary or f"canary-{commit}"
    channel = "stable" if tag else "canary"
    output.mkdir(parents=True, exist_ok=True)
    archive = output / ARCHIVE
    with tempfile.TemporaryDirectory() as work:
        stage = Path(work)
        flags = f"-X {PACKAGE}.Version={version} -X {PACKAGE}.Commit={commit}"
        subprocess.run([
            "go", "build", "-mod=readonly", "-buildvcs=false", "-trimpath",
            "-ldflags", flags, "-o", work + "/", ".", "./cmd/setup",
        ], cwd=ROOT, env=dict(os.environ, GOOS="darwin", GOARCH="arm64", CGO_ENABLED="0"), check=True)
        with tarfile.open(archive, "x:gz", format=tarfile.USTAR_FORMAT) as bundle:
            for path in [stage / "kalcp", stage / "setup", ROOT / "LICENSE", ROOT / "THIRD_PARTY_NOTICES.md"]:
                entry = bundle.gettarinfo(str(path), arcname=path.name)
                entry.uid = entry.gid = entry.mtime = 0
                entry.uname = entry.gname = ""
                with path.open("rb") as source:
                    bundle.addfile(entry, source)
        # Run the packaged pair, without Go, a real profile, a client or a market call.
        extracted = stage / "extracted"
        extracted.mkdir()
        subprocess.run(["tar", "-xzf", archive.resolve()], cwd=extracted, check=True)
        for name in ["kalcp", "setup"]:
            path = extracted / name
            if not os.access(path, os.X_OK) or subprocess.check_output(
                    ["lipo", "-archs", path], text=True).strip() != "arm64":
                raise SystemExit(f"Invalid Apple silicon executable: {name}")
            subprocess.run(["codesign", "--verify", "--strict", path], check=True)
        result = json.loads(subprocess.check_output(
            ["./setup", "--bundle", "--install", "--client", "json"], cwd=extracted,
            env={"HOME": str(stage / "home"), "PATH": "/usr/bin:/bin"}, timeout=45))
        expected = version + "+" + commit if tag or canary else version
        if (result.get("helper_build"), result.get("mode"), result.get("verified")) != (
                expected, "public", "draft_buy_limit"):
            raise SystemExit("Release MCP verification failed")
    manifest = dict(version=version, channel=channel, commit=commit, os="darwin", arch="arm64",
                    archive=ARCHIVE, sha256=hashlib.sha256(archive.read_bytes()).hexdigest())
    (output / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(manifest))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    versions = parser.add_mutually_exclusive_group()
    versions.add_argument("--tag", help="Stable version tag")
    versions.add_argument("--canary", help="Canary version")
    args = parser.parse_args()
    package(args.output, args.tag, args.canary)
