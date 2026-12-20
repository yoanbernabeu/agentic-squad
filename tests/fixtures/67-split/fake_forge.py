#!/usr/bin/env python3
"""The stateful fake forge of the #67 tests (tests/split_topics.sh): one script, installed as
both `gh` and `glab` (it reads its own name). No network.

Environment:
  SF_STATE  the state file (JSON, read and written back by every call):
            {"repo": "o/r", "me": "<login>", "clock": <seconds>,
             "users": {"<login>": {"id": <int>, "assoc": "OWNER|MEMBER|COLLABORATOR|NONE|...",
                                   "level": <GitLab access level or null>}},
             "issues": {"<n>": {"title", "body", "author", "state": "open"|"closed",
                                "state_reason", "labels": [names], "created_at", "updated_at",
                                "pr": false}},
             "comments": [{"id", "issue", "author", "body", "created_at", "updated_at"}],
             "fail": [{"kind": "create"|"comment"|"label"|"read", "nth": k, "issue": n,
                       "path": "<substring of the endpoint>"}],
             "counts": {"<kind>": calls so far}}
  SF_LOG    one JSON line per call: {"tool", "argv", "kind", "method", "endpoint", "query",
            "issue", "labels", "title", "body", "input", "lock_held", "rc"}
  SF_LOCK   the claim.lock of the squad home: lock_held says whether another process held an
            exclusive flock on it during the call.
  SF_HOST   the GitLab URL (https://gitlab.example.com), API = SF_HOST + /api/v4.

GitHub (`gh`): `gh api [--paginate] [-X GET] <endpoint>[?query] [-f k=v ...]` reads
  repos/<r>/issues/<n>, repos/<r>/issues/<n>/comments, repos/<r>/issues/comments/<id>,
  repos/<r>/issues?state=&since=&labels=&sort=&direction=&per_page=&page= (pull requests
  included, as GitHub does, with a pull_request key), repos/<r>; writes
  `gh issue create -R <r> --title <t> --body-file <f> [--label <l>]` (prints the issue URL),
  `gh issue comment <n> -R <r> --body-file <f>` (prints the comment URL),
  `gh issue edit <n> -R <r> [--add-label <l>] [--remove-label <l>]`,
  `gh issue close <n> -R <r> [--reason <r>]`. Not found: `gh: Not Found (HTTP 404)`, exit 1.
GitLab (`glab`): `glab api --hostname <h> [--method M --header .. --input <f>] <API>/<endpoint>`
  GET projects/<P>/issues/<n>, projects/<P>/issues?iids[]=&state=&created_after=&labels=
  &order_by=&sort=&per_page=&page=, projects/<P>/issues/<n>/notes[?sort=&order_by=&page..],
  projects/<P>/issues/<n>/notes/<id>, projects/<P>/members/all?user_ids[]=<id>;
  POST projects/<P>/issues {title, description[, labels]}, POST projects/<P>/issues/<n>/notes
  {body}, PUT projects/<P>/issues/<n> {add_labels, remove_labels, state_event, description}.
  Not found: `glab: 404 Not Found (HTTP 404)`, exit 1.
Anything else: logged with kind "other", exit 1.
"""
import datetime
import fcntl
import json
import os
import sys
import urllib.parse

TOOL = os.path.basename(sys.argv[0])
ARGV = sys.argv[1:]
STATE = os.environ["SF_STATE"]
HOST = os.environ.get("SF_HOST", "https://gitlab.example.com")
API = HOST + "/api/v4"
T0 = datetime.datetime(2026, 12, 10, 8, 0, 0, tzinfo=datetime.timezone.utc)

with open(STATE, encoding="utf-8") as f:
    S = json.load(f)
REPO = S["repo"]
P = urllib.parse.quote(REPO, safe="")
WEB_GH = f"https://github.com/{REPO}"
WEB_GL = f"{HOST}/{REPO}"


def lock_held():
    p = os.environ.get("SF_LOCK")
    if not p or not os.path.exists(p):
        return False
    fd = os.open(p, os.O_RDONLY)
    try:
        fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except OSError:
        return True
    else:
        fcntl.flock(fd, fcntl.LOCK_UN)
        return False
    finally:
        os.close(fd)


REC = {"tool": TOOL, "argv": ARGV, "kind": "other", "lock_held": lock_held()}


def save():
    with open(STATE, "w", encoding="utf-8") as f:
        json.dump(S, f, ensure_ascii=False, indent=1)


def finish(rc, out="", err=""):
    REC["rc"] = rc
    if os.environ.get("SF_LOG"):
        with open(os.environ["SF_LOG"], "a", encoding="utf-8") as f:
            f.write(json.dumps(REC, ensure_ascii=False) + "\n")
    save()
    if out:
        sys.stdout.write(out)
    if err:
        sys.stderr.write(err)
    sys.exit(rc)


def gl_time(t):
    return t[:-1] + ".000Z" if TOOL == "glab" and t.endswith("Z") and "." not in t else t


def parse_time(t):
    t = t.replace("Z", "+00:00")
    return datetime.datetime.fromisoformat(t)


def tick():
    S["clock"] = S.get("clock", 0) + 60
    return (T0 + datetime.timedelta(seconds=S["clock"])).strftime("%Y-%m-%dT%H:%M:%SZ")


def failing(kind, issue=None, endpoint=""):
    S.setdefault("counts", {})
    S["counts"][kind] = S["counts"].get(kind, 0) + 1
    for rule in S.get("fail", []):
        if rule.get("kind") != kind:
            continue
        if "nth" in rule and rule["nth"] != S["counts"][kind]:
            continue
        if "issue" in rule and str(rule["issue"]) != str(issue):
            continue
        if "path" in rule and rule["path"] not in endpoint:
            continue
        return True
    return False


def user(login):
    return S["users"].get(login, {"id": 999, "assoc": "NONE", "level": None})


def not_found():
    if TOOL == "gh":
        finish(1, "", "gh: Not Found (HTTP 404)\n")
    finish(1, "", "glab: 404 Not Found (HTTP 404)\n")


def server_error():
    if TOOL == "gh":
        finish(1, "", "gh: Server Error (HTTP 500)\n")
    finish(1, "", "glab: 500 Internal Server Error (HTTP 500)\n")


def next_number():
    return max([int(n) for n in S["issues"]] or [0]) + 1


def next_comment_id():
    return max([c["id"] for c in S["comments"]] + [2000]) + 1


def read_file(path):
    with open(path, encoding="utf-8") as f:
        return f.read()


# --- Shapes -------------------------------------------------------------------------------------

def gh_user(login):
    return {"login": login, "id": user(login)["id"], "type": "User"}


def gh_issue(n):
    i = S["issues"][str(n)]
    d = {"number": int(n), "title": i["title"], "body": i["body"], "user": gh_user(i["author"]),
         "author_association": user(i["author"])["assoc"], "state": i["state"],
         "state_reason": i.get("state_reason"), "labels": [{"name": x} for x in i["labels"]],
         "created_at": i["created_at"], "updated_at": i["updated_at"],
         "html_url": f"{WEB_GH}/{'pull' if i.get('pr') else 'issues'}/{n}",
         "url": f"https://api.github.com/repos/{REPO}/issues/{n}", "comments": 0}
    if i.get("pr"):
        d["pull_request"] = {"url": f"https://api.github.com/repos/{REPO}/pulls/{n}"}
    return d


def gh_comment(c):
    return {"id": c["id"], "body": c["body"], "user": gh_user(c["author"]),
            "author_association": user(c["author"])["assoc"], "created_at": c["created_at"],
            "updated_at": c["updated_at"],
            "html_url": f"{WEB_GH}/issues/{c['issue']}#issuecomment-{c['id']}",
            "issue_url": f"https://api.github.com/repos/{REPO}/issues/{c['issue']}"}


def gl_user(login):
    return {"id": user(login)["id"], "username": login, "name": login.capitalize(), "state": "active",
            "web_url": f"{HOST}/{login}"}


def gl_issue(n):
    i = S["issues"][str(n)]
    return {"id": 90000 + int(n), "iid": int(n), "project_id": 42, "title": i["title"],
            "description": i["body"], "state": "opened" if i["state"] == "open" else "closed",
            "labels": list(i["labels"]), "author": gl_user(i["author"]),
            "created_at": gl_time(i["created_at"]), "updated_at": gl_time(i["updated_at"]),
            "web_url": f"{WEB_GL}/-/issues/{n}", "issue_type": "issue", "merge_requests_count": 0}


def gl_note(c):
    return {"id": c["id"], "type": None, "body": c["body"], "author": gl_user(c["author"]),
            "created_at": gl_time(c["created_at"]), "updated_at": gl_time(c["updated_at"]),
            "system": bool(c.get("system")), "noteable_type": "Issue", "noteable_iid": c["issue"],
            "noteable_id": 90000 + c["issue"], "resolvable": False}


def page(items, q, default_per):
    per = int(q.get("per_page", default_per))
    pg = int(q.get("page", "1"))
    return items[(pg - 1) * per: pg * per], len(items) > pg * per


# --- GitHub -------------------------------------------------------------------------------------

def gh_list_issues(q):
    st = q.get("state", "open")
    items = [n for n, i in S["issues"].items() if st == "all" or i["state"] == st]
    if "since" in q:
        since = parse_time(q["since"])
        items = [n for n in items if parse_time(S["issues"][n]["updated_at"]) >= since]
    if q.get("labels"):
        want = q["labels"].split(",")
        items = [n for n in items if all(w in S["issues"][n]["labels"] for w in want)]
    key = "updated_at" if q.get("sort") == "updated" else "created_at"
    rev = q.get("direction", "desc") != "asc"
    items.sort(key=lambda n: (S["issues"][n][key], int(n)), reverse=rev)
    return [gh_issue(n) for n in items]


def gh_api():
    a = ARGV[1:]
    method, fields, paginate, ep, i = None, [], False, None, 0
    while i < len(a):
        x = a[i]
        if x == "--paginate":
            paginate = True
        elif x in ("-X", "--method"):
            method = a[i + 1]; i += 1
        elif x in ("-f", "-F", "--field", "--raw-field"):
            fields.append(a[i + 1]); i += 1
        elif x in ("-H", "--header"):
            i += 1
        elif x in ("-q", "--jq", "-t", "--template", "--input"):
            finish(1, "", f"fake gh: {x} is not supported by this fake\n")
        elif x.startswith("-"):
            pass
        elif ep is None:
            ep = x
        i += 1
    method = method or ("POST" if fields else "GET")
    ep = (ep or "").lstrip("/")
    path, _, qs = ep.partition("?")
    q = dict(urllib.parse.parse_qsl(qs, keep_blank_values=True))
    for fv in fields:
        k, _, v = fv.partition("=")
        q[k] = v
    REC.update(method=method, endpoint=path, query=q)
    if method != "GET":
        finish(1, "", "fake gh: gh api writes are not supported\n")
    REC["kind"] = "read"
    if failing("read", endpoint=path):
        server_error()
    parts = path.split("/")
    base = ["repos"] + REPO.split("/")
    if parts[:3] != base:
        not_found()
    rest = parts[3:]
    if rest == []:
        owner = REPO.split("/")[0]
        out = {"full_name": REPO, "owner": {"login": owner, "type": "User"}}
    elif rest == ["issues"]:
        items = gh_list_issues(q)
        if paginate:
            per = int(q.get("per_page", 30))
            chunks = [items[k:k + per] for k in range(0, len(items), per)] or [[]]
            finish(0, "".join(json.dumps(c) for c in chunks))
        out, _ = page(items, q, 30)
    elif len(rest) == 2 and rest[0] == "issues" and rest[1].isdigit():
        if rest[1] not in S["issues"]:
            not_found()
        out = gh_issue(rest[1])
    elif len(rest) == 3 and rest[0] == "issues" and rest[1].isdigit() and rest[2] == "comments":
        if rest[1] not in S["issues"]:
            not_found()
        out = [gh_comment(c) for c in sorted(S["comments"], key=lambda c: (c["created_at"], c["id"]))
               if str(c["issue"]) == rest[1] and not c.get("system")]
        if not paginate:
            out, _ = page(out, q, 30)
    elif len(rest) == 3 and rest[:2] == ["issues", "comments"] and rest[2].isdigit():
        found = [c for c in S["comments"] if str(c["id"]) == rest[2] and not c.get("system")]
        if not found:
            not_found()
        out = gh_comment(found[0])
    else:
        not_found()
    finish(0, json.dumps(out))


def opt(name, a):
    return a[a.index(name) + 1] if name in a and a.index(name) + 1 < len(a) else None


def gh_issue_cmd():
    sub = ARGV[1] if len(ARGV) > 1 else ""
    a = ARGV[2:]
    if opt("-R", a) != REPO:
        finish(1, "", "fake gh: wrong or missing -R\n")
    if sub == "create":
        title, bf, lab = opt("--title", a), opt("--body-file", a), opt("--label", a)
        body = read_file(bf) if bf else None
        REC.update(kind="create", title=title, body=body, labels=lab.split(",") if lab else None)
        if failing("create"):
            server_error()
        n = next_number(); t = tick()
        S["issues"][str(n)] = {"title": title, "body": body, "author": S["me"], "state": "open",
                               "state_reason": None, "labels": lab.split(",") if lab else [],
                               "created_at": t, "updated_at": t}
        REC["issue"] = n
        finish(0, f"{WEB_GH}/issues/{n}\n")
    n = a[0] if a and a[0].isdigit() else None
    REC["issue"] = int(n) if n else None
    if n is None or n not in S["issues"]:
        finish(1, "", "fake gh: no such issue\n")
    i = S["issues"][n]
    if sub == "comment":
        bf = opt("--body-file", a)
        body = read_file(bf) if bf else None
        REC.update(kind="comment", body=body)
        if failing("comment", issue=n):
            server_error()
        cid = next_comment_id(); t = tick()
        S["comments"].append({"id": cid, "issue": int(n), "author": S["me"], "body": body,
                              "created_at": t, "updated_at": t})
        finish(0, f"{WEB_GH}/issues/{n}#issuecomment-{cid}\n")
    if sub == "edit":
        add, rem = opt("--add-label", a), opt("--remove-label", a)
        if opt("--body-file", a) or opt("--title", a):
            REC["kind"] = "edit"
            finish(1, "", "fake gh: issue edit of a body or title is not expected here\n")
        REC.update(kind="label", labels=add.split(",") if add else [], remove=rem.split(",") if rem else [])
        if failing("label", issue=n):
            server_error()
        for x in (rem.split(",") if rem else []):
            if x in i["labels"]:
                i["labels"].remove(x)
        for x in (add.split(",") if add else []):
            if x not in i["labels"]:
                i["labels"].append(x)
        i["updated_at"] = tick()
        finish(0, f"{WEB_GH}/issues/{n}\n")
    if sub == "close":
        REC.update(kind="close")
        i["state"] = "closed"; i["state_reason"] = "not_planned" if "not planned" in (opt("--reason", a) or "") else "completed"
        i["updated_at"] = tick()
        finish(0, "")
    finish(1, "", f"fake gh: issue {sub} is not supported\n")


# --- GitLab -------------------------------------------------------------------------------------

def gl_api():
    a = ARGV[1:]
    method = opt("--method", a) or "GET"
    host = opt("--hostname", a)
    url = a[-1] if a else ""
    inp = None
    if opt("--input", a):
        try:
            inp = json.loads(read_file(opt("--input", a)))
        except Exception as e:
            inp = {"__error__": repr(e)}
    if not url.startswith(API + "/") or host != urllib.parse.urlsplit(HOST).netloc:
        REC.update(method=method, endpoint=url)
        finish(1, "", f"glab: 404 Not Found (fake glab: unexpected URL {url} or host {host})\n")
    path, _, qs = url[len(API) + 1:].partition("?")
    ql = urllib.parse.parse_qsl(qs, keep_blank_values=True)
    q = dict(ql)
    REC.update(method=method, endpoint=path, query=q, input=inp)
    parts = path.split("/")
    if parts[:2] != ["projects", P]:
        not_found()
    rest = parts[2:]
    if method == "GET":
        REC["kind"] = "read"
        if failing("read", endpoint=path):
            server_error()
        if rest == ["issues"]:
            items = list(S["issues"].items())
            items = [(n, i) for n, i in items if not i.get("pr")]
            iids = [v for k, v in ql if k == "iids[]"]
            if iids:
                items = [(n, i) for n, i in items if n in iids]
            st = q.get("state", "all")
            if st in ("opened", "closed"):
                items = [(n, i) for n, i in items if (i["state"] == "open") == (st == "opened")]
            if "created_after" in q:
                ca = parse_time(q["created_after"])
                items = [(n, i) for n, i in items if parse_time(i["created_at"]) >= ca]
            if "updated_after" in q:
                ua = parse_time(q["updated_after"])
                items = [(n, i) for n, i in items if parse_time(i["updated_at"]) >= ua]
            if q.get("labels"):
                want = q["labels"].split(",")
                items = [(n, i) for n, i in items if all(w in i["labels"] for w in want)]
            key = "updated_at" if q.get("order_by") == "updated_at" else "created_at"
            items.sort(key=lambda x: (x[1][key], int(x[0])), reverse=q.get("sort", "desc") != "asc")
            out, _ = page([gl_issue(n) for n, _ in items], q, 20)
        elif len(rest) == 2 and rest[0] == "issues" and rest[1].isdigit():
            if rest[1] not in S["issues"] or S["issues"][rest[1]].get("pr"):
                not_found()
            out = gl_issue(rest[1])
        elif len(rest) == 3 and rest[0] == "issues" and rest[2] == "notes":
            if rest[1] not in S["issues"]:
                not_found()
            notes = [c for c in S["comments"] if str(c["issue"]) == rest[1]]
            notes.sort(key=lambda c: (c["created_at"], c["id"]), reverse=q.get("sort", "desc") != "asc")
            out, _ = page([gl_note(c) for c in notes], q, 20)
        elif len(rest) == 4 and rest[0] == "issues" and rest[2] == "notes" and rest[3].isdigit():
            found = [c for c in S["comments"] if str(c["id"]) == rest[3] and str(c["issue"]) == rest[1]]
            if not found:
                not_found()
            out = gl_note(found[0])
        elif rest == ["members", "all"]:
            ids = [v for k, v in ql if k == "user_ids[]"]
            out = []
            for login, u in S["users"].items():
                if str(u["id"]) in ids and u.get("level") is not None:
                    out.append({"id": u["id"], "username": login, "name": login, "state": "active",
                                "access_level": u["level"]})
        else:
            not_found()
        finish(0, json.dumps(out))
    if method == "POST" and rest == ["issues"]:
        inp = inp or {}
        REC.update(kind="create", title=inp.get("title"), body=inp.get("description"),
                   labels=inp["labels"].split(",") if inp.get("labels") else None)
        if failing("create"):
            server_error()
        n = next_number(); t = tick()
        S["issues"][str(n)] = {"title": inp.get("title"), "body": inp.get("description"), "author": S["me"],
                               "state": "open", "state_reason": None,
                               "labels": inp["labels"].split(",") if inp.get("labels") else [],
                               "created_at": t, "updated_at": t}
        REC["issue"] = n
        finish(0, json.dumps(gl_issue(n)))
    if len(rest) == 2 and rest[0] == "issues" and rest[1].isdigit():
        n = rest[1]
        REC["issue"] = int(n)
        if n not in S["issues"]:
            not_found()
    if method == "POST" and len(rest) == 3 and rest[0] == "issues" and rest[2] == "notes":
        n = rest[1]
        REC.update(kind="comment", issue=int(n), body=(inp or {}).get("body"))
        if n not in S["issues"]:
            not_found()
        if failing("comment", issue=n):
            server_error()
        cid = next_comment_id(); t = tick()
        c = {"id": cid, "issue": int(n), "author": S["me"], "body": (inp or {}).get("body"),
             "created_at": t, "updated_at": t}
        S["comments"].append(c)
        finish(0, json.dumps(gl_note(c)))
    if method == "PUT" and len(rest) == 2 and rest[0] == "issues":
        i = S["issues"][rest[1]]
        inp = inp or {}
        if set(inp) - {"add_labels", "remove_labels"}:
            REC["kind"] = "close" if inp.get("state_event") == "close" else "edit"
        else:
            REC["kind"] = "label"
        REC.update(labels=inp["add_labels"].split(",") if inp.get("add_labels") else [],
                   remove=inp["remove_labels"].split(",") if inp.get("remove_labels") else [])
        if REC["kind"] == "label" and failing("label", issue=rest[1]):
            server_error()
        for x in REC["remove"]:
            if x in i["labels"]:
                i["labels"].remove(x)
        for x in REC["labels"]:
            if x not in i["labels"]:
                i["labels"].append(x)
        if inp.get("state_event") == "close":
            i["state"] = "closed"
        if "description" in inp:
            i["body"] = inp["description"]
        i["updated_at"] = tick()
        finish(0, json.dumps(gl_issue(rest[1])))
    finish(1, "", f"fake glab: {method} {path} is not supported\n")


if TOOL == "gh":
    if ARGV[:1] == ["api"]:
        gh_api()
    if ARGV[:1] == ["issue"]:
        gh_issue_cmd()
    finish(1, "", f"fake gh: {' '.join(ARGV[:2])} is not supported\n")
if TOOL == "glab":
    if ARGV[:1] == ["api"]:
        gl_api()
    finish(1, "", f"fake glab: {' '.join(ARGV[:2])} is not supported\n")
finish(1, "", f"fake forge: unknown tool {TOOL}\n")
