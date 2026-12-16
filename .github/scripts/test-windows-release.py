import hashlib
import json
import importlib.util
import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("release", Path(__file__).with_name("windows-release.py"))
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)


class ReleaseTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        previous = os.getcwd()
        os.chdir(tmp.name)
        self.addCleanup(os.chdir, previous)
        self.enterContext(patch.dict(os.environ, {"GIT_CONFIG_COUNT": "0", "GITHUB_REF": "refs/heads/main", "REQUESTED_VERSION": ""}))
        release.run("git", "init", "-q")
        release.run("git", "config", "user.email", "test@example.invalid")
        release.run("git", "config", "user.name", "Test")
        Path("wails.json").write_text('{"info":{"productVersion":"1.9.4"}}')
        self.commit()
        release.run("git", "tag", "v1.9.4")
        self.enterContext(patch.object(release, "latest_release", return_value="v1.9.4"))
        original = release.run
        self.enterContext(patch.object(release, "run", side_effect=lambda *a: "[]" if a[:3] == ("gh","release","list") else original(*a)))

    def commit(self):
        release.run("git", "add", ".")
        release.run("git", "commit", "-qm", "fixture")

    def test_same_commit_docs_and_product(self):
        self.assertEqual(release.plan(), "")
        Path("README.md").write_text("notes")
        self.commit()
        self.assertEqual(release.plan(), "")
        Path("main.go").write_text("package main")
        self.commit()
        self.assertEqual(release.plan(), "1.9.5")
        Path("wails.json").write_text('{"info":{"productVersion":"2.0.0"}}')
        self.commit()
        self.assertEqual(release.plan(), "1.9.5")
        with patch.dict(os.environ, {"REQUESTED_VERSION": "2.0.0"}):
            self.assertEqual(release.plan(), "2.0.0")
        with patch.dict(os.environ, {"GITHUB_REF": "refs/tags/v1.10.0"}):
            self.assertEqual(release.plan(), "1.10.0")
        with patch.dict(os.environ, {"REQUESTED_VERSION": "1.9.4"}):
            with self.assertRaises(ValueError):
                release.plan()

    def test_publish_validates_remote_checksums_before_exposing_draft(self):
        root = Path("release-artifacts")
        root.mkdir()
        installer = root / "LianXiangBrowser-Setup-1.9.5.exe"
        files = [installer, root / "LianXiangBrowser-1.9.5-windows-amd64.exe",
                 root / "LianXiangBrowser-1.9.5-windows-amd64-portable.zip"]
        digest = hashlib.sha256(b"MZ").hexdigest()
        for path in files:
            path.write_bytes(b"MZ")
        (root / "SHA256SUMS.txt").write_text("".join(f"{digest}  {p.name}\n" for p in files))
        calls = []
        uploaded = []

        def fake_run(*args):
            calls.append(args)
            if args[:2] == ("git", "rev-parse"):
                return "fixture-commit"
            if args[:3] == ("gh", "release", "list"):
                return "[]"
            if args[:3] == ("gh", "release", "upload"):
                uploaded[:] = [Path(p) for p in args[4:-1]]
            if args[-1] == "assets,isDraft":
                assets = [{"state": "uploaded", "size": p.stat().st_size, "name": p.name} for p in uploaded]
                return json.dumps({"assets": assets, "isDraft": True})
            if args[-1] == "databaseId":
                return '{"databaseId": 42}'
            if args[:2] == ("gh", "api"):
                return json.dumps([{"name": p.name, "digest": "wrong" if p.name == corrupt else
                                    "sha256:" + hashlib.sha256(p.read_bytes()).hexdigest()} for p in uploaded])
            return ""

        env = {"VERSION": "1.9.5", "GITHUB_REF_TYPE": "branch", "GITHUB_REPOSITORY": "fixture/repo"}
        with patch.dict(os.environ, env), patch.object(release, "run", side_effect=fake_run):
            for corrupt in (installer.name, "latest.json"):
                with self.assertRaises(ValueError):
                    release.publish()
                self.assertFalse(any(c[:3] == ("gh", "release", "edit") for c in calls))
            corrupt = None
            release.publish()
            self.assertEqual(len(uploaded), 5)
            self.assertTrue(any(c[0] == "node" and c[1].endswith("sign-update.mjs") for c in calls))
            manifest = json.loads(Path("latest.json").read_text())
            self.assertEqual(manifest["tag_name"], "v1.9.5")
            self.assertEqual(manifest["assets"][0]["digest"], "sha256:" + digest)
            self.assertEqual(manifest["assets"][0]["size"], 2)
            self.assertEqual(manifest["assets"][1]["name"], files[1].name)
            self.assertEqual(manifest["assets"][0]["browser_download_url"],
                             "https://github.com/fixture/repo/releases/download/v1.9.5/" + installer.name)
            self.assertEqual(calls[-1], ("gh", "release", "edit", "v1.9.5", "--draft=false", "--latest"))

    def test_packages(self):
        root = Path("packages")
        root.mkdir()
        names = ["LianXiangBrowser-Setup-1.9.5.exe", "LianXiangBrowser-1.9.5-windows-amd64.exe",
                 "LianXiangBrowser-1.9.5-windows-amd64-portable.zip"]
        for name in names:
            (root / name).write_bytes(b"fixture")
        digest = hashlib.sha256(b"fixture").hexdigest()
        (root / "SHA256SUMS.txt").write_text("\n".join(f"{digest}  {name}" for name in names))
        self.assertEqual(len(release.verify_packages(root, "1.9.5")), 4)
        (root / names[0]).write_bytes(b"changed")
        with self.assertRaises(ValueError):
            release.verify_packages(root, "1.9.5")
        (root / names[0]).unlink()
        with self.assertRaises(ValueError):
            release.verify_packages(root, "1.9.5")


if __name__ == "__main__":
    unittest.main()
