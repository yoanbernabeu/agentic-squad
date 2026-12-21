#!/usr/bin/env python3
"""Writes the state of the #35 fake gh (tests/fixtures/stale-lock/gh.py) in a case folder.

    st.py DIR issue N STATE LABELS        # LABELS comma-separated, "" for none
    st.py DIR labels N +a,-b,...          # add (+) or remove (-) labels
    st.py DIR event N EVENT LABEL AGO     # append an event AGO seconds before now to the last
                                          # page; prints its created_at
    st.py DIR page N                      # start a new page of events
    st.py DIR comment N ASSOC             # append a comment (body on stdin) by @alice with this
                                          # author_association; prints its html_url
    st.py DIR time AGO                    # prints now minus AGO seconds, GitHub's format
"""
import datetime
import json
import os
import sys

D, cmd, *a = sys.argv[1:]


def path(name):
    return os.path.join(D, name)


def load(name, default):
    return json.load(open(path(name))) if os.path.exists(path(name)) else default


def save(name, data):
    with open(path(name) + ".tmp", "w") as f:
        json.dump(data, f)
    os.replace(path(name) + ".tmp", path(name))


def ago(secs):
    t = datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(seconds=int(secs))
    return t.strftime("%Y-%m-%dT%H:%M:%SZ")


if cmd == "issue":
    n, state, labels = a
    issues = load("issues.json", {})
    issues[n] = {"state": state, "labels": [l for l in labels.split(",") if l]}
    save("issues.json", issues)
elif cmd == "labels":
    n, ops = a
    issues = load("issues.json", {})
    names = issues[n]["labels"]
    for op in ops.split(","):
        if op.startswith("+") and op[1:] not in names:
            names.append(op[1:])
        if op.startswith("-") and op[1:] in names:
            names.remove(op[1:])
    save("issues.json", issues)
elif cmd == "event":
    n, event, label, secs = a
    events = load("events.json", {})
    pages = events.setdefault(n, [[]])
    t = ago(secs)
    e = {"id": 1000 + sum(len(p) for p in pages), "event": event, "created_at": t,
         "actor": {"login": "alice"}}
    if label != "-":
        e["label"] = {"name": label, "color": "ededed"}
    pages[-1].append(e)
    save("events.json", events)
    print(t)
elif cmd == "page":
    (n,) = a
    events = load("events.json", {})
    events.setdefault(n, [[]]).append([])
    save("events.json", events)
elif cmd == "comment":
    n, assoc = a
    body = sys.stdin.read()
    comments = load("comments.json", {})
    count = load("ccount.json", 0) + 1
    save("ccount.json", count)
    pages = comments.setdefault(n, [[]])
    cid = 5000 + count
    t = (datetime.datetime(2026, 1, 1, tzinfo=datetime.timezone.utc) + datetime.timedelta(minutes=count)).strftime("%Y-%m-%dT%H:%M:%SZ")
    url = f"https://github.com/o/r/issues/{n}#issuecomment-{cid}"
    pages[-1].append({"id": cid, "user": {"login": "alice"}, "author_association": assoc, "created_at": t,
                      "updated_at": t, "html_url": url, "body": body})
    save("comments.json", comments)
    print(url)
elif cmd == "time":
    print(ago(a[0]))
else:
    raise SystemExit(f"st.py: unknown command {cmd}")
