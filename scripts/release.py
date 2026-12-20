"""Resolve the next Apple silicon release and prepare its public change notes."""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess

from package import package

MAJOR = "release:major"


def api(path):
    repo = os.environ["GITHUB_REPOSITORY"]
    data = subprocess.check_output(["gh", "api", "--paginate", "--slurp",
                                    f"repos/{repo}/{path}?per_page=100"])
    return [item for page in json.loads(data) for item in page]


def next_version(releases, major):
    latest = (0, 0)
    for release in releases:
        if release["draft"] or not release["published_at"]:
            continue
        tag = release["tag_name"]
        # The first three immutable tags predate numbered canaries.
        if re.fullmatch(r"canary-[0-9a-f]{40}", tag):
            tag = release["name"] or ""
        match = re.fullmatch(r"v([0-9]+)\.([0-9]+)(?:\.[0-9]+)?", tag)
        if match:
            latest = max(latest, tuple(map(int, match.groups())))
    x, y = latest
    return f"v{x + 1}.0" if major else f"v{x}.{y + 1}"


def highlights(pr):
    body = re.sub(r"<!--.*?-->", "", pr.get("body") or "", flags=re.S)
    sections = re.split(r"^##\s+Release notes\s*$", body, maxsplit=1, flags=re.I | re.M)
    if len(sections) == 2:
        section = re.split(r"^#{1,2}\s+", sections[1], maxsplit=1, flags=re.M)[0]
        bullets = re.findall(r"^[-*] +(.+)$", section, re.M)
        if bullets:
            return bullets
    return [pr["title"]]


def major_requested(prs):
    return any(label["name"] == MAJOR for pr in prs for label in pr["labels"])


def notes(prs, subject, major):
    lines = ["## What changed", ""]
    if major:
        lines += ["**Major release.** Review compatibility before updating.", ""]
    for pr in prs:
        for change in highlights(pr):
            lines.append(f"- {change} (#{pr['number']})")
    if not prs:
        lines.append(f"- {subject}")
    lines += ["", "Apple silicon macOS · [Install or update Kalcp]"
              "(https://github.com/prabogey/kalcp/blob/main/docs/installation.md)"]
    # Commit and archive hashes belong in the manifest.
    return re.sub(r"\b[0-9a-fA-F]{40,64}\b", "", "\n".join(lines)) + "\n"


def main(output):
    sha = os.environ["GITHUB_SHA"]
    prs = [pr for pr in api(f"commits/{sha}/pulls")
           if pr["merged_at"] and pr["base"]["ref"] == "main" and pr["merge_commit_sha"] == sha]
    major = major_requested(prs)
    subject = subprocess.check_output(["git", "log", "-1", "--format=%s"], text=True).strip()
    if os.environ["GITHUB_REF_TYPE"] == "tag":
        package(output, tag=os.environ["GITHUB_REF_NAME"])
    else:
        package(output, canary=next_version(api("releases"), major))
    (output / "notes.md").write_text(notes(prs, subject, major), encoding="utf-8")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    main(parser.parse_args().output)
