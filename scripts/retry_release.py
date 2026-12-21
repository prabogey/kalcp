"""Recover one release push that GitHub could not assign to a hosted Mac."""
import json
import os
import re
import subprocess


def api(path, *, post=False):
    endpoint = f"repos/{os.environ['GITHUB_REPOSITORY']}/{path}"
    if post:
        subprocess.run(["gh", "api", "--method", "POST", endpoint], check=True)
    else:
        return json.loads(subprocess.check_output(["gh", "api", endpoint]))


def retry(run_id):
    # Re-read the run so a stale event cannot restart a manual retry.
    path = f"actions/runs/{run_id}"
    run = api(path)
    if (run["path"] != ".github/workflows/release.yml" or run["event"] != "push"
            or run["conclusion"] != "failure" or run["run_attempt"] != 1):
        return False
    ref = run["head_branch"]
    if ref != "main" and not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", ref or ""):
        return False
    jobs = api(f"{path}/attempts/1/jobs")["jobs"]
    checks = [job for job in jobs if job["name"] == "check"]
    if len(checks) != 1:
        return False
    check = checks[0]
    if (check["conclusion"] != "cancelled" or check["runner_name"] or check["steps"]
            or not {"macos-15", "macos-26"}.intersection(check["labels"])
            or any(j["conclusion"] != "skipped" for j in jobs if j != check)):
        return False
    annotations = api(f"check-runs/{check['id']}/annotations")
    if not any("job was not acquired by Runner of type hosted" in a["message"] for a in annotations):
        return False
    if api(f"commits/{ref}")["sha"] != run["head_sha"]:
        return False
    api(f"{path}/rerun-failed-jobs", post=True)
    return True


if __name__ == "__main__":
    if retry(int(os.environ["RUN_ID"])):
        print("No Mac was assigned. Requested one retry on macos-15.")
    else:
        print("No automatic release retry needed.")
