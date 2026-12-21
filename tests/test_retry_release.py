"""Replay GitHub's pre-start capacity failure without starting Actions jobs."""
import unittest
from unittest.mock import patch

from retry_release import retry


class RetryTests(unittest.TestCase):
    def setUp(self):
        self.run_info = dict(path=".github/workflows/release.yml", event="push", head_branch="main",
                             head_sha="current", run_attempt=1, conclusion="failure")
        self.check = dict(name="check", id=11, labels=["macos-26"], steps=[], runner_name="",
                          conclusion="cancelled")
        self.publish = dict(name="publish", conclusion="skipped")
        self.responses = {
            "actions/runs/7": self.run_info,
            "actions/runs/7/attempts/1/jobs": {"jobs": [self.check, self.publish]},
            "check-runs/11/annotations": [
                {"message": "The job was not acquired by Runner of type hosted even after multiple attempts"}],
            "commits/main": {"sha": "current"},
            "commits/v1.0.0": {"sha": "current"},
        }

    def requests(self):
        posts = []

        def fake_api(path, *, post=False):
            if post:
                posts.append(path)
            else:
                return self.responses[path]

        with patch("retry_release.api", fake_api):
            self.assertEqual(retry(7), bool(posts))
        return posts

    def test_unassigned_mac(self):
        for ref in ["main", "v1.0.0"]:
            self.run_info["head_branch"] = ref
            self.assertEqual(self.requests(), ["actions/runs/7/rerun-failed-jobs"])

    def test_skip_other_failures(self):
        for item, changes in [
            (self.run_info, dict(event="pull_request")),
            (self.run_info, dict(path=".github/workflows/ci.yml")),
            (self.run_info, dict(head_branch="feature")),
            (self.run_info, dict(run_attempt=2)),
            (self.run_info, dict(conclusion="cancelled")),
            (self.run_info, dict(head_sha="superseded")),
            (self.check, dict(conclusion="failure")),
            (self.check, dict(runner_name="assigned")),
            (self.check, dict(steps=[{"name": "Build"}])),
            (self.check, dict(labels=["ubuntu-latest"])),
            (self.publish, dict(conclusion="failure")),
            (self.responses, {"check-runs/11/annotations": []}),
        ]:
            with self.subTest(changes=changes), patch.dict(item, changes):
                self.assertEqual(self.requests(), [])
