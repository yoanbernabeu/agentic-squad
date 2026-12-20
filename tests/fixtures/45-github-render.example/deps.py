#!/usr/bin/env python3
"""Print the topics an issue waits for, read from trusted `Depends on #n` lines.

Usage:
    deps.py -R <owner>/<name> <n>

A dependency counts only when it is written by a trusted author: in the issue body when the
body's author is trusted, or in a trusted comment. The trust test is the one of comments.py.
A line counts when, after at most 3 spaces and an optional `- ` or `* `, it starts with
`depends on` (case ignored), an optional `:`, then references `#<n>` separated by whitespace,
`,` and/or `and`. Fenced code blocks, quotes, indented code and HTML comments are ignored.

Output: one line per dependency, ascending, `#<m> <state>` where <state> is one of
    open          the issue is open
    completed     closed as completed (or with no reason)
    not-planned   closed as not planned or as a duplicate
    not-found     no such issue (HTTP 404 or 410), or a pull request

Exit codes: 0 on success (nothing printed when there is no trusted dependency), 2 on a usage
error (nothing is called), 1 when a gh call fails or its output is not the expected JSON
(nothing is printed on stdout, one `deps.py:` line on stderr).
"""
import json
import os
import re
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from comments import GhError, fetch, trusted  # noqa: E402  (the trust test is comments.py's own)

REPO = re.compile(r"[\w.-]+/[\w.-]+")
NUMBER = re.compile(r"[1-9][0-9]*")
USAGE = "usage: deps.py -R <owner>/<name> <n>"

# --- The forge-neutral part: which numbers a text names ---------------------------------------

PREFIX = re.compile(r" {0,3}(?:[-*] )?depends on(?=[\s:])\s*:?", re.I)
REF = re.compile(r"#([1-9][0-9]*)(?![A-Za-z0-9_])")
SEP = re.compile(r"(?:\s|,|\band\b)+", re.I)
FENCE = re.compile(r" {0,3}(`{3,}|~{3,})")


def refs(line):
    """The numbers of one `Depends on` line, or none."""
    m = PREFIX.match(line)
    if not m:
        return []
    found, pos, first = [], m.end(), True
    while True:
        s = SEP.match(line, pos)
        if s:
            pos = s.end()
        elif not first:
            break
        r = REF.match(line, pos)
        if not r:
            break
        found.append(int(r.group(1)))
        pos, first = r.end(), False
    return found


def numbers(text):
    """Every number named by a `Depends on` line of one text (code and HTML comments skipped)."""
    found = []
    fence = None
    in_comment = False
    for line in (text or "").split("\n"):
        line = line.rstrip("\r")
        if in_comment:
            if "-->" in line:
                in_comment = False
            continue
        if fence:
            m = FENCE.match(line)
            if m and m.group(1)[0] == fence[0] and len(m.group(1)) >= len(fence) and not line[m.end():].strip():
                fence = None
            continue
        m = FENCE.match(line)
        if m:
            fence = m.group(1)
            continue
        start = line.find("<!--")
        if start >= 0:
            if "-->" not in line[start + 4:]:
                in_comment = True
            continue
        found += refs(line)
    return found


def parse(body, body_trusted, comments):
    """Sorted distinct numbers from the body (when trusted) and the trusted comments' bodies."""
    found = set()
    if body_trusted:
        found.update(numbers(body))
    for text in comments:
        found.update(numbers(text))
    return sorted(found)


# --- The GitHub part --------------------------------------------------------------------------

class NotFound(Exception):
    pass


def text_of(value, what):
    if value is None:
        return ""
    if not isinstance(value, str):
        raise GhError(f"wrong shape: {what} is not a string")
    return value


def get_object(endpoint):
    """One JSON object from `gh api <endpoint>`. Raises NotFound on HTTP 404/410, GhError otherwise."""
    try:
        proc = subprocess.run(["gh", "api", endpoint], capture_output=True, check=False)
    except OSError:
        raise GhError("could not run gh") from None
    if proc.returncode != 0:
        err = proc.stderr.decode("utf-8", "replace")
        if "(HTTP 404)" in err or "(HTTP 410)" in err:
            raise NotFound()
        raise GhError(f"gh exited with code {proc.returncode}")
    try:
        value = json.loads(proc.stdout.decode("utf-8"))
    except (UnicodeDecodeError, ValueError):
        raise GhError("invalid JSON") from None
    if not isinstance(value, dict):
        raise GhError("wrong shape: expected a JSON object")
    return value


def state(issue):
    if "pull_request" in issue:
        return "not-found"
    s = issue.get("state")
    if s == "open":
        return "open"
    if s == "closed":
        return "not-planned" if issue.get("state_reason") in ("not_planned", "duplicate") else "completed"
    raise GhError("wrong shape: no open or closed state")


def usage(msg):
    sys.stderr.write(f"deps.py: {msg}\n{USAGE}\n")
    sys.exit(2)


def parse_args(argv):
    if len(argv) != 3 or argv[0] != "-R":
        usage("expected -R <owner>/<name> followed by a number")
    repo, number = argv[1], argv[2]
    if not REPO.fullmatch(repo) or any(part in (".", "..") for part in repo.split("/")):
        usage("the repo must look like owner/name")
    if not NUMBER.fullmatch(number):
        usage("the number must be a positive whole number without leading zeros")
    return repo, number


def run(repo, number):
    endpoint = f"repos/{repo}/issues/{number}"
    try:
        topic = get_object(endpoint)
    except NotFound:
        raise GhError(f"{endpoint}: not found") from None
    except GhError as e:
        raise GhError(f"{endpoint}: {e}") from None
    body = text_of(topic.get("body"), "the body")
    comments_endpoint = f"{endpoint}/comments"
    try:
        items = fetch(comments_endpoint)
    except GhError as e:
        raise GhError(f"{comments_endpoint}: {e}") from None
    texts = [text_of(item.get("body"), "a comment body") for item in items if trusted(item)]
    lines = []
    for m in parse(body, trusted(topic), texts):
        if str(m) == number:
            continue
        dep = f"repos/{repo}/issues/{m}"
        try:
            lines.append(f"#{m} {state(get_object(dep))}\n")
        except NotFound:
            lines.append(f"#{m} not-found\n")
        except GhError as e:
            raise GhError(f"{dep}: {e}") from None
    return "".join(lines)


def main(argv):
    repo, number = parse_args(argv)
    try:
        out = run(repo, number)
    except GhError as e:
        sys.stderr.write(f"deps.py: {e}\n")
        return 1
    except Exception as e:  # never a traceback: one line, nothing on stdout
        sys.stderr.write(f"deps.py: unexpected error ({type(e).__name__})\n")
        return 1
    sys.stdout.write(out)
    sys.stdout.flush()
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
