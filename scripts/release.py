"""Validate a manual release request and prepare public notes before reserving a Mac."""
import json
import os
from pathlib import Path
import re
import subprocess

MAJOR = "release:major"


def api(path):
    repo = os.environ["GITHUB_REPOSITORY"]
    separator = "&" if "?" in path else "?"
    data = subprocess.check_output(["gh", "api", "--paginate", "--slurp",
                                    f"repos/{repo}/{path}{separator}per_page=100"])
    return [item for page in json.loads(data) for item in page]


def validate(version, sha, tags, releases):
    if any(r["tag_name"] == version for r in releases):
        raise ValueError("A release or draft already exists for this version.")
    if re.fullmatch(r"v[0-9]+\.[0-9]+", version):
        if version in tags:
            raise ValueError("Choose an unused canary tag.")
        return "canary"
    if re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", version):
        if tags.get(version) != sha:
            raise ValueError("The stable tag must already point at the selected main commit.")
        return "stable"
    raise ValueError("Enter vX.Y for a canary or vX.Y.Z for stable.")


def changes(channel, history, tags, releases, pulls):
    # A manual release may cover several merges. Stop at the most recent
    # published commit on this channel in main's first-parent history.
    previous = {tags.get(r["tag_name"]) for r in releases
                if not r["draft"] and r["published_at"] and r["prerelease"] == (channel == "canary")}
    merged = {pr["merge_commit_sha"]: pr for pr in pulls
              if pr["merged_at"] and pr["base"]["ref"] == "main"}
    result = []
    for commit in history:
        if commit in previous:
            break
        if commit in merged:
            result.append(merged[commit])
    return result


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


def main():
    if os.environ["GITHUB_EVENT_NAME"] != "workflow_dispatch" or os.environ["GITHUB_REF"] != "refs/heads/main":
        raise SystemExit("Start a manual release from main.")
    sha = os.environ["GITHUB_SHA"]
    version = os.environ["VERSION"]
    history = subprocess.check_output(["git", "rev-list", "--first-parent", "HEAD"], text=True).splitlines()
    if history[0] != sha:
        raise SystemExit("The selected commit differs from the checkout.")
    tags = {t["name"]: t["commit"]["sha"] for t in api("tags")}
    releases = api("releases")
    channel = validate(version, sha, tags, releases)
    prs = changes(channel, history, tags, releases, api("pulls?state=closed&base=main"))
    subject = subprocess.check_output(["git", "log", "-1", "--format=%s"], text=True).strip()
    Path("notes.md").write_text(notes(prs, subject, major_requested(prs)), encoding="utf-8")
    with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as outputs:
        print(f"channel={channel}", file=outputs)


if __name__ == "__main__":
    main()
