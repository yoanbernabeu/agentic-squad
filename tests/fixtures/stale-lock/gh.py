#!/usr/bin/env python3
"""The stateful fake `gh` of the #35 tests (tests/stale_lock.sh). No network.

Everything lives in the folder $SL_DIR:
  issues.json    the state: {"<n>": {"state": "OPEN"|"CLOSED", "labels": [names]}}
  list.json      optional "list view" ([{"number": n, "labels": [names], "state": ...}]), which a
                 test may leave stale; without it the list is read from issues.json
  events.json    {"<n>": [[event, ...], [event, ...]]}: the issue's events as GitHub's JSON
                 ({"event", "label": {"name"}, "created_at"}), one list per page
  comments.json  {"<n>": [[comment, ...], ...]}: the issue's comments, one list per page
  log            every call, one line, its arguments joined by spaces
Optional switches, files in $SL_DIR:
  listrc         `issue list` exits with this code, nothing on stdout
  listbad        `issue list` prints text that is not JSON, exits 0
  eventsfail     issue numbers (one per line) whose events read exits 1, nothing on stdout
  eventsbad      issue numbers whose events read prints text that is not JSON, exits 0
  commentsfail   issue numbers whose comments read exits 1
  editrc         `issue edit` exits with this code and changes nothing
It answers only these calls (anything else exits 99):
  issue list -R <repo> --state open --label <l> --limit 1000 --json number,labels
  issue list -R <repo> --state open --label <l> --json labels -q <jq filter>   (issue-count)
  api --paginate repos/<repo>/issues/<n>/events
  api --paginate repos/<repo>/issues/<n>/comments
  issue edit <n> -R <repo> [--remove-label <l,...>] [--add-label <l,...>]
"""
import fcntl
import json
import os
import re
import subprocess
import sys

D = os.environ["SL_DIR"]
A = sys.argv[1:]


def path(name):
    return os.path.join(D, name)


def has(name):
    return os.path.exists(path(name))


def lines(name):
    if not has(name):
        return []
    return [l.strip() for l in open(path(name)) if l.strip()]


def load(name, default):
    return json.load(open(path(name))) if has(name) else default


def gh_labels(names):
    return [{"id": f"L{i}", "name": n, "description": "", "color": "ededed"} for i, n in enumerate(names)]


lock = open(path(".gh.lock"), "a")
fcntl.flock(lock, fcntl.LOCK_EX)
with open(path("log"), "a") as f:
    f.write(" ".join(A) + "\n")
fcntl.flock(lock, fcntl.LOCK_UN)


def bad(msg):
    sys.stderr.write(f"fake gh: {msg}: {' '.join(A)}\n")
    sys.exit(99)


def listed(label):
    if has("list.json"):
        items = load("list.json", [])
    else:
        items = [{"number": int(n), "labels": i["labels"], "state": i["state"]} for n, i in load("issues.json", {}).items()]
    got = [i for i in items if i.get("state", "OPEN") == "OPEN" and label in i["labels"]]
    got.sort(key=lambda i: -i["number"])
    return got


if A[:2] == ["issue", "list"]:
    if len(A) < 8 or A[2] != "-R" or A[4:7] != ["--state", "open", "--label"]:
        bad("unexpected issue list")
    label = A[7]
    if has("listrc"):
        sys.stderr.write("gh: HTTP 502\n")
        sys.exit(int(lines("listrc")[0]))
    if has("listbad"):
        print("<html>Bad gateway</html>")
        sys.exit(0)
    if A[8:] == ["--limit", "1000", "--json", "number,labels"]:
        print(json.dumps([{"labels": gh_labels(i["labels"]), "number": i["number"]} for i in listed(label)]))
        sys.exit(0)
    if len(A) == 12 and A[8:11] == ["--json", "labels", "-q"]:
        names = label.split(",")
        items = [i for i in listed(names[0]) if all(n in i["labels"] for n in names)]
        data = json.dumps([{"labels": gh_labels(i["labels"])} for i in items])
        p = subprocess.run(["jq", "-r", A[11]], input=data, capture_output=True, text=True)
        sys.stdout.write(p.stdout)
        sys.exit(p.returncode)
    bad("unexpected issue list")

if A[:2] == ["api", "--paginate"] and len(A) == 3:
    m = re.fullmatch(r"repos/[\w.-]+/[\w.-]+/issues/([1-9][0-9]*)/(events|comments)", A[2])
    if not m:
        bad("unexpected api endpoint")
    n, what = m.group(1), m.group(2)
    if n in lines(f"{what}fail"):
        sys.stderr.write("gh: HTTP 502\n")
        sys.exit(1)
    if n in lines(f"{what}bad"):
        print("{not json")
        sys.exit(0)
    pages = load(f"{what}.json", {}).get(n, [[]]) or [[]]
    for page in pages:
        print(json.dumps(page))
    sys.exit(0)

if A[:2] == ["issue", "edit"]:
    if len(A) < 7 or A[3] != "-R":
        bad("unexpected issue edit")
    n = A[2]
    ops, k = [], 5
    while k < len(A):
        if A[k] not in ("--add-label", "--remove-label") or k + 1 >= len(A):
            bad("unexpected issue edit")
        ops.append((A[k], A[k + 1].split(",")))
        k += 2
    if has("editrc"):
        sys.stderr.write("gh: edit failed\n")
        sys.exit(int(lines("editrc")[0]))
    fcntl.flock(lock, fcntl.LOCK_EX)
    issues = load("issues.json", {})
    if n not in issues:
        sys.stderr.write(f"GraphQL: Could not resolve to an issue with the number of {n}.\n")
        sys.exit(1)
    names = issues[n]["labels"]
    for opt, labels in ops:
        for label in labels:
            if opt == "--add-label" and label not in names:
                names.append(label)
            if opt == "--remove-label" and label in names:
                names.remove(label)
    with open(path("issues.json.tmp"), "w") as f:
        json.dump(issues, f)
    os.replace(path("issues.json.tmp"), path("issues.json"))
    fcntl.flock(lock, fcntl.LOCK_UN)
    print(f"https://github.com/{A[4]}/issues/{n}")
    sys.exit(0)

bad("unexpected call")
