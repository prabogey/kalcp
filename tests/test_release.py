"""Exercise release numbering and public notes without publishing."""
import unittest

from release import major_requested, next_version, notes


def published(tag):
    return dict(tag_name=tag, published_at="2026-12-20", draft=False)


class ReleaseTests(unittest.TestCase):
    def test_explicit_major_only(self):
        prs = [{"labels": [{"name": "major"}]}]
        self.assertFalse(major_requested(prs))
        prs.append({"labels": [{"name": "release:major"}]})
        self.assertTrue(major_requested(prs))

    def test_version_sequence(self):
        self.assertEqual(next_version([], False), "v0.1")
        legacy = dict(published("canary-" + "a" * 40), name="v0.3")
        self.assertEqual(next_version([legacy], False), "v0.4")
        releases = [published("v0.9"), dict(published("v3.1"), draft=True)]
        self.assertEqual(next_version(releases, False), "v0.10")
        releases.append(published("v0.10"))
        self.assertEqual(next_version(releases, False), "v0.11")
        self.assertEqual(next_version(releases, True), "v1.0")
        releases.append(published("v1.0.0"))
        self.assertEqual(next_version(releases, False), "v1.1")
        self.assertEqual(next_version(releases, True), "v2.0")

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
