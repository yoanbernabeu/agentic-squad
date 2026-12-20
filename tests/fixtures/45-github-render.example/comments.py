#!/usr/bin/env python3
"""Print the comments of an issue or a PR, keeping only trusted authors.

Usage:
    comments.py -R <owner>/<name> issue <n>
    comments.py -R <owner>/<name> pr <n>

Trusted means `author_association` is exactly OWNER, MEMBER or COLLABORATOR.
Every other comment is dropped before anything is printed, without a trace.
For a PR, review bodies and inline review comments are read as well.

Exit codes: 0 on success, 2 on a usage error (nothing is called), 1 when a gh
call fails or its output is not the expected JSON (nothing is printed on stdout).
"""
import json
import re
import subprocess
import sys

TRUSTED = frozenset({"OWNER", "MEMBER", "COLLABORATOR"})
KIND_ORDER = {"comment": 0, "review": 1, "inline": 2}
REPO = re.compile(r"[\w.-]+/[\w.-]+")
NUMBER = re.compile(r"[1-9][0-9]*")
USAGE = "usage: comments.py -R <owner>/<name> (issue|pr) <n>"


class GhError(Exception):
    pass


def usage(msg):
    sys.stderr.write(f"comments.py: {msg}\n{USAGE}\n")
    sys.exit(2)


def parse_args(argv):
    if len(argv) != 4 or argv[0] != "-R":
        usage("expected -R <owner>/<name> followed by a kind and a number")
    repo, kind, number = argv[1], argv[2], argv[3]
    if not REPO.fullmatch(repo) or any(part in (".", "..") for part in repo.split("/")):
        usage("the repo must look like owner/name")
    if kind not in ("issue", "pr"):
        usage("the kind must be issue or pr")
    if not NUMBER.fullmatch(number):
        usage("the number must be a positive whole number without leading zeros")
    return repo, kind, number


def parse_pages(text):
    """Parse one or more JSON arrays written one after the other into one list."""
    decoder = json.JSONDecoder()
    items, pos, end, pages = [], 0, len(text), 0
    while True:
        while pos < end and text[pos] in " \t\r\n":
            pos += 1
        if pos >= end:
            break
        try:
            value, pos = decoder.raw_decode(text, pos)
        except ValueError:
            raise GhError("invalid JSON") from None
        if not isinstance(value, list):
            raise GhError("wrong shape: expected a JSON array")
        if not all(isinstance(x, dict) for x in value):
            raise GhError("wrong shape: an array element is not a JSON object")
        items.extend(value)
        pages += 1
    if not pages:
        raise GhError("invalid JSON: empty output")
    return items


def fetch(endpoint):
    try:
        proc = subprocess.run(["gh", "api", "--paginate", endpoint], capture_output=True, check=False)
    except OSError:
        raise GhError("could not run gh") from None
    if proc.returncode != 0:
        raise GhError(f"gh exited with code {proc.returncode}")
    try:
        text = proc.stdout.decode("utf-8")
    except UnicodeDecodeError:
        raise GhError("invalid JSON: output is not UTF-8") from None
    return parse_pages(text)


def trusted(item):
    assoc = item.get("author_association")
    return isinstance(assoc, str) and assoc in TRUSTED


def text(value):
    return "" if value is None else str(value)


def edited(item):
    created, updated = item.get("created_at"), item.get("updated_at")
    return f", edited {updated}" if updated and updated != created else ""


def block(kind, item):
    """Return (sort key, text) for one trusted item, or None when it is skipped."""
    user = item.get("user")
    login = text(user.get("login")) if isinstance(user, dict) and user.get("login") is not None else "ghost"
    if kind == "review":
        time = item.get("submitted_at")
        if not time:
            return None  # a pending review is not submitted yet
        extra = f" [{text(item.get('state'))}]"
    else:
        time = item.get("created_at")
        extra = ""
        if kind == "inline":
            line = item.get("line")
            if line is None:
                line = item.get("original_line")
            extra = f" on {text(item.get('path'))}:{'?' if line is None else line}"
        extra += edited(item)
    time = text(time)
    body = text(item.get("body")).replace("\r\n", "\n")
    header = f"--- {kind} {text(item.get('id'))} by @{login} ({item['author_association']}) at {time}{extra}"
    item_id = item.get("id")
    id_key = (0, item_id, "") if isinstance(item_id, int) and not isinstance(item_id, bool) else (1, 0, text(item_id))
    return (time, KIND_ORDER[kind], id_key), f"{header}\n{text(item.get('html_url'))}\n{body}\n\n"


def main(argv):
    repo, kind, number = parse_args(argv)
    calls = [("comment", f"repos/{repo}/issues/{number}/comments")]
    if kind == "pr":
        calls += [
            ("review", f"repos/{repo}/pulls/{number}/reviews"),
            ("inline", f"repos/{repo}/pulls/{number}/comments"),
        ]
    blocks = []
    for item_kind, endpoint in calls:
        try:
            items = fetch(endpoint)
        except GhError as e:
            sys.stderr.write(f"comments.py: {endpoint}: {e}\n")
            return 1
        for item in items:
            if trusted(item):
                b = block(item_kind, item)
                if b:
                    blocks.append(b)
    blocks.sort(key=lambda b: b[0])
    out = "".join(b[1] for b in blocks) or "No comments from trusted authors.\n"
    sys.stdout.buffer.write(out.encode("utf-8"))
    sys.stdout.flush()
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
