"""Check Git objects, including files no longer present in the working tree."""
import hashlib
import re
import subprocess
import sys


def git(*args):
    return subprocess.check_output(["git", *args])


# Reviewed fixtures and binary assets. A change requires explicit review.
PINNED = {
    "examples/sample-invoice.pdf": "25deba925cfd8c460bb10b8aec5b6ef81ac1cb3cc6155726b08abbdab551f4cc",
    "examples/sample-invoice-de.pdf": "8db10cd6570460f2434eb813c6a87192702cf7df130efc83e1d3265862f5ebd3",
    "examples/config.json": "3ca36b0acfdb8866dbe732f1df06ab176b79c821b161d4f6d22ee5d6126993ae",
    "examples/report.csv": "a7b3d9c27c2223e9981698c31cd30ea074001362ffc8eeba0cdd3bdfeb41d032",
    "fonts/Inter-Medium.ttf": "227e263f4d8863f0ca38b6283d9eba36a5cd59b5e7e2b185fe51fee988b8db4d",
    "fonts/Inter-Regular.ttf": "a91b46e4228e92cd7526b335337164e231a3f7529df1b92397b038d0b128755e",
    "fonts/Inter-SemiBold.ttf": "a92dabaf555e9e0eec69f28e1fa3f6a3bb048b62c16bc99d6be7f5f715f6301a",
}
# The first sample is valid only in the tree that originally published it.
HISTORICAL = {
    ("f81bc9f73f8a51fba349a727cd10fa67e63c1672", "examples/sample-invoice.pdf"):
        "131ed83279ad98d6c9874410262c973bd80f5fb50775e8e847c1d42b6095b26b",
}
TEXT = {".goreleaser.yaml", ".gitignore", ".gitattributes", ".gitleaks.toml", "go.mod", "go.sum",
        ".githooks/pre-commit", ".githooks/pre-push", "scripts/check-privacy",
        "fonts/metrics.json", "fonts/OFL.txt", "LICENSE", "Makefile"}


def allowed(path):
    return (path in TEXT or path in PINNED or
            re.fullmatch(r"[a-zA-Z0-9_-]+\.(go|md)", path) or
            re.fullmatch(r"locales/[a-zA-Z0-9_-]+\.json", path) or
            re.fullmatch(r"scripts/[a-zA-Z0-9_-]+\.(py|sh)", path) or
            re.fullmatch(r"\.github/workflows/[a-zA-Z0-9_-]+\.ya?ml", path))


def check(tree, checked):
    for entry in git("ls-tree", "-rz", tree).split(b"\0"):
        if not entry:
            continue
        meta, name = entry.split(b"\t", 1)
        mode, kind, oid = meta.decode().split()
        path = name.decode("utf-8", "replace")
        if mode not in ("100644", "100755") or kind != "blob" or not allowed(path):
            sys.exit("Blocked an unapproved path or file type. Review git status.")
        expected = HISTORICAL.get((tree, path), PINNED.get(path))
        if (path, oid, expected) in checked:
            continue
        checked.add((path, oid, expected))
        if int(git("cat-file", "-s", oid)) > 1_000_000:
            sys.exit("Unexpectedly large file. Review staged files.")
        data = git("cat-file", "blob", oid)
        if expected is not None:
            if hashlib.sha256(data).hexdigest() != expected:
                sys.exit("Changed example or font. Review before updating the checksum.")
        elif b"\0" in data or data.startswith((b"%PDF-", b"PK\x03\x04")):
            sys.exit("Unexpected binary content.")
        else:
            data.decode("utf-8")


def main(rev):
    if rev == "--index":
        check(git("write-tree").decode().strip(), set())
        return
    checked = set()
    for tree in set(git("log", "--format=%T", rev).decode().splitlines()):
        check(tree, checked)


if __name__ == "__main__":
    main(sys.argv[1])
