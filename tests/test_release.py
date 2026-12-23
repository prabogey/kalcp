"""Exercise manual release validation and public notes without publishing."""
import unittest

from unittest.mock import patch

from release import changes, main, major_requested, notes, validate


class ReleaseTests(unittest.TestCase):
    def test_explicit_major_only(self):
        prs = [{"labels": [{"name": "major"}]}]
        self.assertFalse(major_requested(prs))
        prs.append({"labels": [{"name": "release:major"}]})
        self.assertTrue(major_requested(prs))

    def test_only_manual_main_can_prepare(self):
        for event, ref in [("push", "refs/heads/main"), ("push", "refs/tags/v1.0.0"),
                           ("pull_request", "refs/heads/main"), ("workflow_dispatch", "refs/heads/feature"),
                           ("workflow_dispatch", "refs/tags/v1.0.0")]:
            with self.subTest(event=event, ref=ref), patch.dict("os.environ", GITHUB_EVENT_NAME=event, GITHUB_REF=ref):
                with self.assertRaisesRegex(SystemExit, "manual release"):
                    main()

    def test_manual_versions(self):
        self.assertEqual(validate("v0.10", "head", {}, []), "canary")
        self.assertEqual(validate("v1.0.0", "head", {"v1.0.0": "head"}, []), "stable")
        for version in ["", "0.10", "v1", "v0.10\n", "v1.0.1-beta", "v1.2; echo hi"]:
            with self.subTest(version=version), self.assertRaises(ValueError):
                validate(version, "head", {}, [])

    def test_reject_tag_conflicts_and_existing_drafts(self):
        for version, tags, releases in [
                ("v0.10", {"v0.10": "head"}, []),
                ("v0.10", {}, [{"tag_name": "v0.10", "draft": True}]),
                ("v1.0.0", {}, []),
                ("v1.0.0", {"v1.0.0": "other"}, []),
                ("v1.0.0", {"v1.0.0": "head"}, [{"tag_name": "v1.0.0", "draft": False}])]:
            with self.subTest(version=version, tags=tags), self.assertRaises(ValueError):
                validate(version, "head", tags, releases)

    def test_batched_release_notes(self):
        history = ["head", "middle", "canary", "older", "stable"]
        tags = {"v0.8": "canary", "v0.7.0": "stable"}
        releases = [dict(tag_name=tag, draft=False, published_at="date", prerelease=tag == "v0.8")
                    for tag in tags]
        pulls = [dict(merge_commit_sha=sha, base={"ref": "main"}, merged_at="date") for sha in history]
        extra = [dict(pulls[0], merged_at=None), dict(pulls[1], base={"ref": "feature"})]
        self.assertEqual(changes("canary", history, tags, releases, pulls + extra), pulls[:2])
        self.assertEqual(changes("stable", history, tags, releases, pulls + extra), pulls[:4])

    def test_public_notes_only(self):
        pr = dict(number=8, title="Update the installer", body=(
            "Private discussion\n## Release notes\n<!-- internal -->\n"
            "- Keep existing settings.\n- Show the current version.\n## Test plan\n- Run checks\n"))
        body = notes([pr], "unused", True)
        self.assertIn("Major release", body)
        self.assertIn("Keep existing settings. (#8)", body)
        self.assertIn("Show the current version.", body)
        for hidden in ["Private", "internal", "Run checks", "unused"]:
            self.assertNotIn(hidden, body)
        pr["body"] = None
        self.assertIn("Update the installer (#8)", notes([pr], "", False))
        self.assertNotIn("a" * 40, notes([], "Change " + "a" * 40, False))
