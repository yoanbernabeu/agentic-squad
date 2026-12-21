#!/usr/bin/env python3
"""The fake `glab` of the #77 tests (tests/release_queue.sh), on the same state as gh.py. No network.

It answers `glab api --hostname <host> <url>` reads under https://git.example.com/api/v4/projects/<id>/:
  issues[?...]              the issues (state=opened keeps the open ones), GitLab's shape
  issues/<iid>              one issue
  issues/<iid>/notes[?...]  the notes: a comment that is not trusted is by user 99, who is no
                            member; every created_at gets ".123" milliseconds; a comment with
                            "system": true is a system note (by the trusted user)
  members/all?user_ids[]=<id>  access level 40 for user 1, nothing for user 99
Lists are paged with per_page and page. Every call is logged in $RQ_DIR/log as "glab <args>".
A call with --method (a write), or any other URL, exits 1. commentsfail and listfail as gh.py.
"""
import json
import os
import re
import sys
import urllib.parse

D = os.environ["RQ_DIR"]
A = sys.argv[1:]
API = "https://git.example.com/api/v4/"


def path(name):
    return os.path.join(D, name)


def load(name, default):
    return json.load(open(path(name), encoding="utf-8")) if os.path.exists(path(name)) else default


def lines(name):
    if not os.path.exists(path(name)):
        return []
    return [l.strip() for l in open(path(name)) if l.strip()]


with open(path("log"), "a", encoding="utf-8") as f:
    f.write("glab " + " ".join(A) + "\n")


def die(msg):
    sys.stderr.write(msg + "\n")
    sys.exit(1)


if "--method" in A or not A or A[0] != "api" or not A[-1].startswith(API):
    die(f"fake glab: unexpected call {' '.join(A)}")
url = A[-1][len(API):]
ep, _, q = url.partition("?")
qs = urllib.parse.parse_qsl(q, keep_blank_values=True)
qd = dict(qs)
m = re.fullmatch(r"projects/([^/]+)/(.*)", ep)
if not m:
    die(f"fake glab: 404 {url}")
rest = m.group(2)
issues = load("issues.json", {})
USER = {"id": 1, "username": "yoan", "name": "Yoan"}
STRANGER = {"id": 99, "username": "stranger", "name": "Stranger"}


def issue(n, i):
    return {"id": 1000 + int(n), "iid": int(n), "title": i.get("title", f"Topic {n}"),
            "description": i.get("body", ""), "state": "opened" if i.get("state", "OPEN") == "OPEN" else "closed",
            "labels": list(i["labels"]), "author": USER, "web_url": f"https://git.example.com/o/r/-/issues/{n}",
            "created_at": "2026-12-01T00:00:00.000Z", "updated_at": "2026-12-01T00:00:00.000Z"}


def page(items):
    per = int(qd.get("per_page", "20"))
    p = int(qd.get("page", "1"))
    print(json.dumps(items[(p - 1) * per:p * per]))
    sys.exit(0)


def ms(t):
    return t[:-1] + ".123Z" if t.endswith("Z") and "." not in t else t


if rest == "issues":
    if os.path.exists(path("listfail")):
        die("glab: 502 Bad Gateway")
    got = sorted(issues.items(), key=lambda x: -int(x[0]))
    if qd.get("state") == "opened":
        got = [x for x in got if x[1].get("state", "OPEN") == "OPEN"]
    if "iids[]" in qd:
        got = [x for x in got if x[0] == qd["iids[]"]]
    page([issue(n, i) for n, i in got])
m = re.fullmatch(r"issues/([1-9][0-9]*)", rest)
if m:
    n = m.group(1)
    if n not in issues:
        die("glab: 404 Not Found")
    print(json.dumps(issue(n, issues[n])))
    sys.exit(0)
m = re.fullmatch(r"issues/([1-9][0-9]*)/notes", rest)
if m:
    n = m.group(1)
    if n in lines("commentsfail"):
        die("glab: 502 Bad Gateway")
    notes = []
    for c in load("comments.json", {}).get(n, []):
        notes.append({"id": c["id"], "body": c["body"], "system": bool(c.get("system", False)),
                      "author": USER if c.get("trusted", True) else STRANGER, "type": None,
                      "created_at": ms(c["created_at"]), "updated_at": ms(c["created_at"]),
                      "noteable_iid": int(n), "noteable_type": "Issue"})
    notes.sort(key=lambda x: (x["created_at"], x["id"]))
    page(notes)
if rest == "members/all":
    uid = qd.get("user_ids[]")
    print(json.dumps([{"id": 1, "username": "yoan", "access_level": 40}] if uid == "1" else []))
    sys.exit(0)
die(f"fake glab: 404 {url}")
