#!/usr/bin/env python3
"""The stateful fake `gh` of the #41 tests (tests/lock_before_start.sh). No network.

Everything lives in the folder $LB_DIR:
  issues.json  the state file: {"<n>": {"state": "OPEN"|"CLOSED", "labels": [names]}}
  list.json    the "list view": [{"number": n, "labels": [names], "state": "OPEN"|"CLOSED"}],
               which a test may leave stale (gh's search index lags behind a label change)
  log          every call, one line, its arguments joined by spaces
Optional switches, files in $LB_DIR:
  sleep        seconds `issue view` waits between reading the state and answering
  listrc       `issue list` exits with this code, nothing on stdout
  listfail     labels (one per line) whose `issue list` exits 1, nothing on stdout
  listbad      `issue list` prints text that is not JSON, exits 0
  viewfail     issue numbers (one per line) whose `issue view` exits 1, nothing on stdout
  viewbad      issue numbers whose `issue view` prints text that is not JSON, exits 0
  editrc       `issue edit` exits with this code and changes nothing
It answers only these calls (anything else exits 99):
  issue list -R <repo> --state open --label <l> --limit 1000 --json number,labels
  issue view <n> -R <repo> --json state,labels
  issue edit <n> -R <repo> --add-label <l>   |   issue edit <n> -R <repo> --remove-label <l>
  issue edit <n> -R <repo> --remove-label <l,...> --add-label <l,...>   (#71: both, comma lists)
"""
import fcntl
import json
import os
import sys
import time

D = os.environ["LB_DIR"]
A = sys.argv[1:]


def path(name):
    return os.path.join(D, name)


def has(name):
    return os.path.exists(path(name))


def lines(name):
    if not has(name):
        return []
    return [l.strip() for l in open(path(name)) if l.strip()]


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


if A[:2] == ["issue", "list"]:
    if len(A) != 12 or A[2] != "-R" or A[4:7] != ["--state", "open", "--label"] or A[8:] != ["--limit", "1000", "--json", "number,labels"]:
        bad("unexpected issue list")
    label = A[7]
    if has("listrc"):
        sys.stderr.write("gh: HTTP 502\n")
        sys.exit(int(lines("listrc")[0]))
    if label in lines("listfail"):
        sys.stderr.write("gh: HTTP 502\n")
        sys.exit(1)
    if has("listbad"):
        print("<html>Bad gateway</html>")
        sys.exit(0)
    items = json.load(open(path("list.json"))) if has("list.json") else []
    got = [i for i in items if i.get("state", "OPEN") == "OPEN" and label in i["labels"]]
    got.sort(key=lambda i: -i["number"])
    print(json.dumps([{"labels": gh_labels(i["labels"]), "number": i["number"]} for i in got]))
    sys.exit(0)

if A[:2] == ["issue", "view"]:
    if len(A) != 7 or A[3] != "-R" or A[5:] != ["--json", "state,labels"]:
        bad("unexpected issue view")
    n = A[2]
    # The answer is read first and sent after the delay, as a slow network would: two readers
    # that are not serialised both see the state from before either one's edit.
    issues = json.load(open(path("issues.json"))) if has("issues.json") else {}
    if has("sleep"):
        time.sleep(float(lines("sleep")[0]))
    if n in lines("viewfail"):
        sys.stderr.write(f"GraphQL: Could not resolve to an issue or pull request with the number of {n}.\n")
        sys.exit(1)
    if n in lines("viewbad"):
        print("{not json")
        sys.exit(0)
    if n not in issues:
        sys.stderr.write(f"GraphQL: Could not resolve to an issue or pull request with the number of {n}.\n")
        sys.exit(1)
    i = issues[n]
    print(json.dumps({"labels": gh_labels(i["labels"]), "state": i["state"]}))
    sys.exit(0)

if A[:2] == ["issue", "edit"]:
    if len(A) not in (7, 9) or A[3] != "-R" or any(A[k] not in ("--add-label", "--remove-label") for k in range(5, len(A), 2)):
        bad("unexpected issue edit")
    n = A[2]
    pairs = [(A[k], A[k + 1]) for k in range(5, len(A), 2)]
    if has("editrc"):
        sys.stderr.write("gh: edit failed\n")
        sys.exit(int(lines("editrc")[0]))
    fcntl.flock(lock, fcntl.LOCK_EX)
    issues = json.load(open(path("issues.json"))) if has("issues.json") else {}
    if n not in issues:
        sys.stderr.write(f"GraphQL: Could not resolve to an issue with the number of {n}.\n")
        sys.exit(1)
    names = issues[n]["labels"]
    for opt, value in pairs:
        for label in value.split(","):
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
