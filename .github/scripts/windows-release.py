"""Plan and publish a stable Windows release from the checked-out commit."""
import hashlib
import json
import os
import re
import subprocess
import sys
import time
from pathlib import Path


def run(*args):
    env = os.environ.copy()
    if args[0] == "node":
        env.pop("GH_TOKEN", None)
        env.pop("GITHUB_TOKEN", None)
    else:
        env.pop("LX_UPDATE_SIGNING_KEY", None)
    return subprocess.check_output(args, text=True, encoding="utf-8", env=env).strip()


def version(value):
    match = re.fullmatch(r"[vV]?((?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*))", value)
    if not match:
        raise ValueError(f"Invalid stable version: {value}")
    return tuple(map(int, match[1].split(".")))


def latest_release():
    releases = json.loads(run("gh", "release", "list", "--exclude-drafts",
                              "--exclude-pre-releases", "--limit", "100",
                              "--json", "tagName,isLatest"))
    return next((r["tagName"] for r in releases if r["isLatest"]), releases[0]["tagName"] if releases else None)


def product_change(path):
    if path.startswith((".github/", "docs/", "release/", "pic/", "test/", "frontend/tests/")):
        return False
    if "testdata" in Path(path).parts or path.endswith((".md", "_test.go")) or Path(path).name.startswith("test-"):
        return False
    return path.startswith(("backend/", "internal/", "frontend/", "bin/", "chrome/", "build/",
                            "publish/", "tools/", "bat/")) or path.endswith(".go") or path in {
                                "go.mod", "go.sum", "wails.json"}


def plan():
    requested = os.getenv("REQUESTED_VERSION") or ""
    ref = os.environ["GITHUB_REF"]
    if ref.startswith("refs/tags/"):
        requested = ref.removeprefix("refs/tags/")
    elif ref != "refs/heads/main":
        raise ValueError("Stable releases require main or a stable version tag")
    latest = latest_release()
    declared = version(json.loads(Path("wails.json").read_text(encoding="utf-8-sig"))["info"]["productVersion"])
    result = version(requested) if requested else declared
    if latest:
        base = f"refs/tags/{latest}"
        previous = version(latest)
        if run("git", "rev-parse", base + "^{commit}") == run("git", "rev-parse", "HEAD") and (not requested or result == previous):
            return ""
        if requested and result <= previous:
            raise ValueError("Requested version must exceed the published stable version")
        if not requested:
            paths = run("git", "diff", "--no-renames", "--name-only", "-z", base, "HEAD").split("\0")
            if not any(map(product_change, paths)):
                return ""
            if subprocess.run(["git", "merge-base", "--is-ancestor", "HEAD", base]).returncode == 0:
                return ""
            result = (*previous[:2], previous[2] + 1)
    number = ".".join(map(str, result))
    if not requested:
        drafts = json.loads(run("gh", "release", "list", "--limit", "100", "--json", "tagName,isDraft"))
        reserved = {r["tagName"] for r in drafts if r["isDraft"]}
        while "v" + number in reserved:
            draft = json.loads(run("gh", "release", "view", "v" + number, "--json", "targetCommitish"))
            if draft["targetCommitish"] == run("git", "rev-parse", "HEAD"):
                break
            result = (*result[:2], result[2] + 1)
            number = ".".join(map(str, result))
    return number


def verify_packages(folder, number):
    base = f"LianXiangBrowser-{number}-windows-amd64"
    names = {f"LianXiangBrowser-Setup-{number}.exe", base + ".exe", base + "-portable.zip"}
    manifest = folder / "SHA256SUMS.txt"
    if {p.name for p in folder.iterdir()} != names | {manifest.name}:
        raise ValueError("Unexpected or missing Windows assets")
    expected = {}
    for line in manifest.read_text(encoding="ascii").splitlines():
        digest, name = line.split("  ", 1)
        if name in expected:
            raise ValueError("Duplicate checksum entry")
        expected[name] = digest
    if set(expected) != names:
        raise ValueError("Checksum list does not cover release assets")
    for name in names:
        path = folder / name
        if not path.stat().st_size or hashlib.sha256(path.read_bytes()).hexdigest() != expected[name]:
            raise ValueError(f"Invalid release asset: {name}")
    return sorted(folder.iterdir())


def write_update_manifest(folder, tag, number):
    if version(tag) != version(number):
        raise ValueError("Installer version does not match the release tag")
    installer = folder / f"LianXiangBrowser-Setup-{number}.exe"
    repo = os.environ["GITHUB_REPOSITORY"]
    base = os.environ.get("LX_ASSET_BASE", "").rstrip("/") or f"https://github.com/{repo}/releases/download"
    if not base.startswith("https://"):
        raise ValueError("Only HTTPS assets can be published")
    def asset(path):
        return {"name": path.name, "state": "uploaded", "size": path.stat().st_size,
                "digest": "sha256:" + hashlib.sha256(path.read_bytes()).hexdigest(),
                "browser_download_url": f"{base}/{tag}/{path.name}"}
    payload = {"tag_name": tag, "assets": [asset(installer), asset(folder / f"LianXiangBrowser-{number}-windows-amd64.exe")]}
    for source in (Path(f"docs/changelogs/{number}.md"), Path(f"docs/changelogs/v{number}.md"), Path(f"RELEASE-NOTES-v{number}.md")):
        if source.is_file():
            payload["body"] = source.read_text(encoding="utf-8")[:16000]
            break
    path = folder.parent / "latest.json"
    path.write_text(json.dumps(payload, ensure_ascii=False), encoding="utf-8")
    run("node", str(Path(__file__).with_name("sign-update.mjs")), str(path))
    return path


def change_release(args, confirmed):
    """A failed GitHub response can follow a committed write. Retry only reads."""
    try:
        run("gh", "release", *args)
    except subprocess.CalledProcessError:
        for delay in (0, 2, 5, 10):
            if delay:
                time.sleep(delay)
            try:
                if confirmed():
                    print(f"Confirmed {args[0]} of {args[1]} after a failed GitHub response")
                    return
            except (subprocess.CalledProcessError, json.JSONDecodeError):
                continue
        raise


def matching_draft(tag, sha):
    draft = json.loads(run("gh", "release", "view", tag, "--json",
                           "tagName,targetCommitish,isDraft,isPrerelease"))
    return (draft.get("tagName") == tag and draft.get("targetCommitish") == sha
            and draft.get("isDraft") is True and draft.get("isPrerelease") is False)


def published_as_latest(repo, release_id, tag, sha, sizes, hashes):
    latest = json.loads(run("gh", "api", f"repos/{repo}/releases/latest"))
    if (latest.get("id") != release_id or latest.get("tag_name") != tag
            or latest.get("target_commitish") != sha or latest.get("draft") is not False
            or latest.get("prerelease") is not False):
        return False
    assets = latest.get("assets", [])
    uploaded = {a["name"]: (a["size"], a["digest"]) for a in assets if a.get("state") == "uploaded"}
    expected = {name: (size, hashes[name]) for name, size in sizes.items()}
    if len(assets) != len(expected) or uploaded != expected:
        return False
    ref = f"refs/tags/{tag}"
    return run("git", "ls-remote", "--refs", "origin", ref).split() == [sha, ref]


def publish():
    number = os.environ["VERSION"]
    version(number)
    tag = os.environ["GITHUB_REF_NAME"] if os.getenv("GITHUB_REF_TYPE") == "tag" else "v" + number
    sha = run("git", "rev-parse", "HEAD")
    assets = verify_packages(Path("release-artifacts"), number)
    assets.append(write_update_manifest(Path("release-artifacts"), tag, number))
    # An existing tag is immutable, including on a retry of a failed upload.
    tagref = "refs/tags/" + tag
    if run("git", "ls-remote", "--refs", "origin", tagref):
        run("git", "fetch", "origin", tagref)
        if run("git", "rev-parse", "FETCH_HEAD^{commit}") != sha:
            raise ValueError("Existing tag points to another commit")
    releases = json.loads(run("gh", "release", "list", "--limit", "100", "--json", "tagName,isDraft"))
    existing = next((r for r in releases if r["tagName"] == tag), None)
    if existing and not existing["isDraft"]:
        raise ValueError("Refusing to overwrite a published release")
    if existing:
        details = json.loads(run("gh", "release", "view", tag, "--json", "targetCommitish"))
        if details["targetCommitish"] != sha:
            raise ValueError("Draft belongs to another commit")
    else:
        notes = next((p for p in (Path(f"docs/changelogs/{number}.md"), Path(f"docs/changelogs/v{number}.md"), Path(f"RELEASE-NOTES-v{number}.md")) if p.is_file()), None)
        notes_args = ["--notes-file", str(notes)] if notes else ["--generate-notes"]
        change_release(("create", tag, "--draft", "--target", sha, "--title", tag, *notes_args),
                       lambda: matching_draft(tag, sha))
    run("gh", "release", "upload", tag, *map(str, assets), "--clobber")
    remote = json.loads(run("gh", "release", "view", tag, "--json", "assets,isDraft"))
    sizes = {p.name: p.stat().st_size for p in assets}
    hashes = {p.name: "sha256:" + hashlib.sha256(p.read_bytes()).hexdigest() for p in assets}
    uploaded = {a["name"]: a["size"] for a in remote["assets"] if a["state"].lower() == "uploaded"}
    if not remote["isDraft"] or sizes != uploaded or len(remote["assets"]) != len(assets):
        raise ValueError("Uploaded draft assets do not match the verified package set")
    # REST exposes the digest used by the desktop updater, including on draft assets.
    release_id = json.loads(run("gh", "release", "view", tag, "--json", "databaseId"))["databaseId"]
    endpoint = f"repos/{os.environ['GITHUB_REPOSITORY']}/releases/{release_id}/assets"
    uploaded_hashes = {a["name"]: a["digest"] for a in json.loads(run("gh", "api", endpoint))}
    if hashes != uploaded_hashes:
        raise ValueError("GitHub asset checksums do not match the local files")
    change_release(("edit", tag, "--draft=false", "--latest"),
                   lambda: published_as_latest(os.environ["GITHUB_REPOSITORY"], release_id,
                                               tag, sha, sizes, hashes))


if __name__ == "__main__":
    if sys.argv[1:] == ["plan"]:
        selected = plan()
        with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as output:
            print("version=" + selected, file=output)
        print("Publishing " + selected if selected else "No release required")
    elif sys.argv[1:] == ["publish"]:
        publish()
    else:
        sys.exit("Expected plan or publish")
