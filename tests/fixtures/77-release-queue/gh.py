#!/usr/bin/env python3
"""The stateful fake `gh` of the #77 tests (tests/release_queue.sh). No network.

The state lives in the folder $RQ_DIR (written by st.py):
  issues.json    {"<n>": {"state": "OPEN"|"CLOSED", "labels": [names], "title", "body"}}
  comments.json  {"<n>": [{"id", "body", "created_at", "trusted": bool}, ...]}
  log            every call, one line, its arguments joined by spaces
Optional switches, files in $RQ_DIR:
  commentsfail   issue numbers (one per line) whose comments read exits 1, nothing on stdout
  listfail       every `issue list` exits 1, nothing on stdout
It answers the reads (anything else that is not listed exits 99):
  issue list -R <repo> [--state open|closed|all] [--label <l,...>] [--limit <n>] [--json <fields>] [-q|--jq <filter>]
  issue view <n> -R <repo> [--json <fields>] [-q|--jq <filter>]
  api [--paginate] repos/<repo>/issues/<n>/comments[?...]
  api [--paginate] repos/<repo>/issues[?state=open...]   (REST shape, open issues)
and one write, recorded in the state:
  issue edit <n> -R <repo> [--add-label <l,...>] [--remove-label <l,...>]
"""
import fcntl
import json
import os
import re
import subprocess
import sys

D = os.environ["RQ_DIR"]
A = sys.argv[1:]


def path(name):
    return os.path.join(D, name)


def load(name, default):
    return json.load(open(path(name), encoding="utf-8")) if os.path.exists(path(name)) else default


def lines(name):
    if not os.path.exists(path(name)):
        return []
    return [l.strip() for l in open(path(name)) if l.strip()]


lock = open(path(".gh.lock"), "a")
fcntl.flock(lock, fcntl.LOCK_EX)
with open(path("log"), "a", encoding="utf-8") as f:
    f.write(" ".join(A) + "\n")
fcntl.flock(lock, fcntl.LOCK_UN)


def bad(msg):
    sys.stderr.write(f"fake gh: {msg}: {' '.join(A)}\n")
    sys.exit(99)


def gh_labels(names):
    return [{"id": f"L{i}", "name": n, "description": "", "color": "ededed"} for i, n in enumerate(names)]


def gh_issue(n, i):
    return {"number": int(n), "title": i.get("title", f"Topic {n}"), "body": i.get("body", ""),
            "author": {"login": "yoan"}, "labels": gh_labels(i["labels"]), "state": i.get("state", "OPEN"),
            "createdAt": "2026-12-01T00:00:00Z", "url": f"https://github.com/o/r/issues/{n}"}


def opts(args):
    """[--opt value | positional] → ({opt: value}, [positionals])."""
    o, pos, k = {}, [], 0
    while k < len(args):
        a = args[k]
        if a.startswith("-"):
            if k + 1 >= len(args):
                bad("option without a value")
            o[a] = args[k + 1]
            k += 2
        else:
            pos.append(a)
            k += 1
    return o, pos


def out_json(value, o):
    data = json.dumps(value)
    q = o.get("-q") or o.get("--jq")
    if q:
        p = subprocess.run(["jq", "-r", q], input=data, capture_output=True, text=True)
        sys.stdout.write(p.stdout)
        sys.exit(p.returncode)
    print(data)
    sys.exit(0)


def pick(item, o):
    fields = o.get("--json")
    if not fields:
        return item
    return {k: item.get(k) for k in fields.split(",")}


issues = load("issues.json", {})

if A[:2] == ["issue", "list"]:
    o, pos = opts(A[2:])
    if pos or "-R" not in o or "--search" in o:
        bad("unexpected issue list")
    if os.path.exists(path("listfail")):
        sys.stderr.write("gh: HTTP 502\n")
        sys.exit(1)
    state = o.get("--state", "open").upper()
    want = o["--label"].split(",") if "--label" in o else []
    got = []
    for n, i in sorted(issues.items(), key=lambda x: -int(x[0])):
        if state != "ALL" and i.get("state", "OPEN") != state:
            continue
        if not all(w in i["labels"] for w in want):
            continue
        got.append(pick(gh_issue(n, i), o))
    out_json(got, o)

if A[:2] == ["issue", "view"]:
    if len(A) < 3:
        bad("unexpected issue view")
    n = A[2]
    o, pos = opts(A[3:])
    if pos or "-R" not in o:
        bad("unexpected issue view")
    if n not in issues:
        sys.stderr.write(f"GraphQL: Could not resolve to an issue with the number of {n}.\n")
        sys.exit(1)
    out_json(pick(gh_issue(n, issues[n]), o), o)

if A[:1] == ["api"]:
    rest = [a for a in A[1:] if a != "--paginate"]
    if len(rest) != 1:
        bad("unexpected api call (a write, or options)")
    ep, _, q = rest[0].partition("?")
    m = re.fullmatch(r"repos/[\w.-]+/[\w.-]+/issues/([1-9][0-9]*)/comments", ep)
    if m:
        n = m.group(1)
        if n in lines("commentsfail"):
            sys.stderr.write("gh: HTTP 502\n")
            sys.exit(1)
        items = []
        for c in load("comments.json", {}).get(n, []):
            items.append({"id": c["id"], "body": c["body"], "created_at": c["created_at"],
                          "updated_at": c["created_at"],
                          "user": {"login": "yoan" if c.get("trusted", True) else "stranger"},
                          "author_association": "OWNER" if c.get("trusted", True) else "CONTRIBUTOR",
                          "html_url": f"https://github.com/o/r/issues/{n}#issuecomment-{c['id']}"})
        print(json.dumps(items))
        sys.exit(0)
    if re.fullmatch(r"repos/[\w.-]+/[\w.-]+/issues", ep):
        if os.path.exists(path("listfail")):
            sys.stderr.write("gh: HTTP 502\n")
            sys.exit(1)
        got = [{"number": int(n), "title": i.get("title", ""), "body": i.get("body", ""), "state": "open",
                "labels": [{"name": x} for x in i["labels"]]}
               for n, i in sorted(issues.items(), key=lambda x: -int(x[0])) if i.get("state", "OPEN") == "OPEN"]
        print(json.dumps(got))
        sys.exit(0)
    bad("unexpected api endpoint")

if A[:2] == ["issue", "edit"]:
    if len(A) < 3:
        bad("unexpected issue edit")
    n = A[2]
    o, pos = opts(A[3:])
    if pos or "-R" not in o or set(o) - {"-R", "--add-label", "--remove-label"}:
        bad("unexpected issue edit")
    fcntl.flock(lock, fcntl.LOCK_EX)
    issues = load("issues.json", {})
    if n not in issues:
        sys.stderr.write(f"GraphQL: Could not resolve to an issue with the number of {n}.\n")
        sys.exit(1)
    names = issues[n]["labels"]
    for x in o.get("--add-label", "").split(","):
        if x and x not in names:
            names.append(x)
    for x in o.get("--remove-label", "").split(","):
        if x in names:
            names.remove(x)
    with open(path("issues.json.tmp"), "w", encoding="utf-8") as f:
        json.dump(issues, f)
    os.replace(path("issues.json.tmp"), path("issues.json"))
    fcntl.flock(lock, fcntl.LOCK_UN)
    print(f"https://github.com/{o['-R']}/issues/{n}")
    sys.exit(0)

bad("unexpected call")
