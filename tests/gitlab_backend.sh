# Acceptance tests for #45: a GitLab backend for the forge helper (squad/forge_gitlab.py).
# Sourced by tests/test.sh after tests/board_web.sh and before tests/no_past_state.sh (which
# stays last). Uses KIT, TMP, check/ok/ko and the example rendered in $TMP/out. Spec:
# specs/45-gitlab-backend.md. No network, no real GitLab: a fake `glab` (and a fake `gh`) first
# in PATH log their argv (and the --input file) and answer from fixtures.
# AC numbers below are the spec's criteria; every check name starts with "#45".
#
# Criterion 23 compares the render with the frozen copies tests/fixtures/45-github-render.example
# and tests/fixtures/45-github-render.template, made from the code before this change (the #30
# pattern, https://github.com/yoanbernabeu/agentic-squad/issues/30), never with git history.

echo "GitLab backend for the forge helper (#45)"
GL="$TMP/gl"; mkdir -p "$GL/bin" "$GL/run" "$GL/fx" "$GL/pred" "$GL/nobin" "$GL/files"
GL_FH="$KIT/squad/forge.py"
GL_MOD="$KIT/squad/forge_gitlab.py"
GL_URL=https://git.example.com:8443/gitlab
GL_JSON='{"type": "gitlab", "url": "https://git.example.com:8443/gitlab"}'
GL_GHJSON='{"type": "github", "url": "https://github.com"}'
GL_R=grp/sub/proj
: > "$GL/glruns"

# --- The fake glab ----------------------------------------------------------------------------
# Logs one JSON line per call in $GL_LOG: {"argv": [...], "input_path", "input_raw", "input"}.
# Answers from $GL_FX, a JSON object {"<METHOD> <endpoint>[?<query>]": answer or [answers]}: the
# URL must start with "$GL_API/"; the endpoint must be equal and the route's query pairs must all
# be in the call's query (the route with the most pairs wins). A list of answers is served in turn
# (the last one repeats), counted in $GL_STATE. An answer is {"json": x} or {"raw": text}, with
# optional "rc" and "err", or {"many": N, "item": {...}} (N copies of item, each with its own
# "id"/"iid"). No route: "404 Not Found" on stderr, exit 1.
cat > "$GL/bin/glab" <<'PY'
#!/usr/bin/env python3
import hashlib, json, os, sys, urllib.parse
argv = sys.argv[1:]
rec = {"argv": argv}
if "--input" in argv:
    i = argv.index("--input")
    if i + 1 < len(argv):
        rec["input_path"] = argv[i + 1]
        try:
            rec["input_raw"] = open(argv[i + 1], "rb").read().decode("utf-8")
            rec["input"] = json.loads(rec["input_raw"])
        except Exception as e:
            rec["input_error"] = repr(e)
if os.environ.get("GL_LOG"):
    with open(os.environ["GL_LOG"], "a", encoding="utf-8") as f:
        f.write(json.dumps(rec) + "\n")
def die(msg):
    sys.stderr.write(msg + "\n")
    sys.exit(1)
method = "GET"
if "--method" in argv and argv.index("--method") + 1 < len(argv):
    method = argv[argv.index("--method") + 1]
url = argv[-1] if argv else ""
api = os.environ.get("GL_API", "")
if not api or not url.startswith(api + "/"):
    die(f"glab: 404 Not Found (fake glab: unexpected URL {url})")
path, _, q = url[len(api) + 1:].partition("?")
qs = urllib.parse.parse_qsl(q, keep_blank_values=True)
try:
    routes = json.load(open(os.environ["GL_FX"], encoding="utf-8"))
except Exception:
    die("glab: fake glab has no fixtures")
best = None
for key, answers in routes.items():
    m, _, u = key.partition(" ")
    p2, _, q2 = u.partition("?")
    want = urllib.parse.parse_qsl(q2, keep_blank_values=True)
    if m == method and p2 == path and all(w in qs for w in want):
        if best is None or len(want) > best[0]:
            best = (len(want), key, answers)
if best is None:
    die(f"glab: 404 Not Found (fake glab: no fixture for {method} {path}?{q})")
_, key, answers = best
if isinstance(answers, dict):
    answers = [answers]
n = 0
if os.environ.get("GL_STATE"):
    c = os.path.join(os.environ["GL_STATE"], hashlib.sha1(key.encode()).hexdigest())
    try:
        n = int(open(c).read())
    except Exception:
        n = 0
    open(c, "w").write(str(n + 1))
a = answers[min(n, len(answers) - 1)]
if "many" in a:
    page = int(dict(qs).get("page", "1"))
    base = (page - 1) * a["many"]
    sys.stdout.write(json.dumps([dict(a["item"], id=100000 + base + k, iid=base + k + 1) for k in range(a["many"])]))
elif "json" in a:
    sys.stdout.write(json.dumps(a["json"]))
elif "raw" in a:
    sys.stdout.write(a["raw"])
if a.get("err"):
    sys.stderr.write(a["err"])
sys.exit(a.get("rc", 0))
PY
# The fake gh: logs {"argv": [...]} in $GH_LOG, prints $GH_OUT and $GH_ERR (files), exits $GH_RC.
cat > "$GL/bin/gh" <<'PY'
#!/usr/bin/env python3
import json, os, sys
with open(os.environ.get("GH_LOG") or os.devnull, "a", encoding="utf-8") as f:
    f.write(json.dumps({"argv": sys.argv[1:]}) + "\n")
if os.environ.get("GH_OUT"):
    sys.stdout.buffer.write(open(os.environ["GH_OUT"], "rb").read())
if os.environ.get("GH_ERR"):
    sys.stderr.buffer.write(open(os.environ["GH_ERR"], "rb").read())
sys.exit(int(os.environ.get("GH_RC") or "0"))
PY
chmod +x "$GL/bin/glab" "$GL/bin/gh"
ln -sf "$(command -v python3)" "$GL/nobin/python3"   # a PATH with python3, no glab, no gh

# --- Fixtures: gl_fx <name> <<'PY' ... PY: Python that fills the dict R with routes ------------
cat > "$GL/fxlib.py" <<'PY'
import json, os, sys
P = "grp%2Fsub%2Fproj"
URL = "https://git.example.com:8443/gitlab"
WEB = URL + "/grp/sub/proj"
T0 = "2026-12-01T10:00:00Z"
# name: (user id, access level in projects/<P>/members/all; None = not a member)
USERS = {"guest": (11, 10), "reporter": (12, 20), "stranger": (13, None), "low": (14, 5),
         "dev": (15, 30), "maint": (16, 40), "owner": (17, 50), "gmaint": (18, 40),
         "dev39": (19, 39), "other": (20, "other-id"), "str30": (21, "string-30"), "boss": (22, 60)}

def user(name):
    return {"id": USERS[name][0], "username": name, "name": name.capitalize() + " Person",
            "state": "active", "web_url": f"{URL}/{name}"}

def ok(x):
    return {"json": x}

def fail(err="glab: HTTP 500 Internal Server Error", rc=1):
    return {"rc": rc, "err": err + "\n"}

def members():
    """projects/<P>/members/all?user_ids[]=<id> for every user above."""
    r = {}
    for name, (uid, lvl) in USERS.items():
        if lvl is None:
            ans = []
        elif lvl == "other-id":
            ans = [{"id": 999, "username": "someone-else", "access_level": 50}]
        elif lvl == "string-30":
            ans = [{"id": uid, "username": name, "access_level": "30"}]
        else:
            ans = [{"id": uid, "username": name, "name": name, "state": "active", "access_level": lvl}]
            if name == "gmaint":   # inherited from the parent group: members/all lists it
                ans[0]["membership_source"] = "group grp"
        r[f"GET projects/{P}/members/all?user_ids[]={uid}"] = ok(ans)
    return r

def issue(iid, labels=(), state="opened", desc="", title=None, author="dev", updated="2026-12-02T09:00:00Z"):
    return {"id": 9000 + iid, "iid": iid, "project_id": 42, "title": title or f"Topic {iid}",
            "description": desc, "state": state, "labels": list(labels), "author": user(author),
            "web_url": f"{WEB}/-/issues/{iid}", "created_at": T0, "updated_at": updated,
            "merge_requests_count": 0, "issue_type": "issue"}

def mr(iid, title="feat: a thing", state="opened", draft=False, desc="MR body", pipeline=None, **kw):
    d = {"id": 9000 + iid, "iid": iid, "project_id": 42, "title": title, "description": desc,
         "state": state, "draft": draft, "work_in_progress": draft, "labels": ["factory:in-review"],
         "author": user("dev"), "source_branch": "factory/45-gitlab", "target_branch": "main",
         "web_url": f"{WEB}/-/merge_requests/{iid}", "head_pipeline": pipeline,
         "merge_error": None, "rebase_in_progress": False, "created_at": T0, "updated_at": T0}
    d.update(kw)
    return d

def note(nid, author, body, created=T0, updated=None, system=False, ntype=None, position=None, kind="Issue"):
    return {"id": nid, "type": ntype, "body": body, "author": user(author), "created_at": created,
            "updated_at": updated or created, "system": system, "noteable_type": kind,
            "position": position, "resolvable": False}

def pages(ep, items, per=100):
    """The pages of a list read: <ep>[?..]&per_page=100&page=k, the last one shorter than 100."""
    r, sep = {}, "&" if "?" in ep else "?"
    chunks = [items[i:i + per] for i in range(0, len(items), per)] or [[]]
    if len(chunks[-1]) == per:
        chunks.append([])
    for k, c in enumerate(chunks, 1):
        r[f"GET {ep}{sep}per_page={per}&page={k}"] = ok(c)
    return r

ISSUES = f"projects/{P}/issues?state=opened&order_by=created_at&sort=desc"
R = {}
exec(sys.stdin.read())
json.dump(R, open(os.path.join(sys.argv[1], sys.argv[2] + ".json"), "w", encoding="utf-8"))
PY
gl_fx() { python3 "$GL/fxlib.py" "$GL/fx" "$1"; }

# --- Homes and runs ---------------------------------------------------------------------------
# gl_home <dir> [forge.json|-] [module: yes|no|exit99]: copies of forge.py, forge_gitlab.py (when
# they exist), comments.py and deps.py, and a forge.json (the GitLab home by default; - for none).
gl_home() {
  rm -rf "$1"; mkdir -p "$1"
  if [ -f "$GL_FH" ]; then cp "$GL_FH" "$1/forge.py"; chmod 755 "$1/forge.py"; fi
  case "${3:-yes}" in
    yes) if [ -f "$GL_MOD" ]; then cp "$GL_MOD" "$1/forge_gitlab.py"; fi ;;
    exit99) printf 'import sys\nsys.exit(99)\n' > "$1/forge_gitlab.py" ;;
  esac
  cp "$KIT/squad/comments.py" "$KIT/squad/deps.py" "$1/"
  case "${2-$GL_JSON}" in -) ;; *) printf '%s\n' "${2-$GL_JSON}" > "$1/forge.json" ;; esac
}
gl_home "$GL/home"
gl_home "$GL/ghhome" "$GL_GHJSON"

# gl <case> <home> <fixture> <args...>: runs `python3 <home>/forge.py <args>` with the fakes first
# in PATH; GL_API is the forge.json url + /api/v4. Writes $GL/run/<case>/{out,err,rc,log,ghlog}.
gl() {
  local n="$1" h="$2" fx="$3" rc=0 api; shift 3
  local d="$GL/run/$n"; rm -rf "$d"; mkdir -p "$d/state"; : > "$d/log"; : > "$d/ghlog"
  api="$(python3 -c 'import json,sys; print(str(json.load(open(sys.argv[1])).get("url"))+"/api/v4")' "$h/forge.json" 2>/dev/null || true)"
  printf '%s\n' "$api" > "$d/api"; printf '%s\n' "$h" > "$d/home"
  GL_LOG="$d/log" GH_LOG="$d/ghlog" GL_STATE="$d/state" GL_FX="$GL/fx/$fx.json" GL_API="$api" \
    PATH="$GL/bin:$PATH" python3 "$h/forge.py" "$@" > "$d/out" 2> "$d/err" < /dev/null || rc=$?
  echo "$rc" > "$d/rc"
}
# glr <case> <fixture> <args...>: gl in the GitLab home; the run joins the criterion 2 sweep.
glr() { local n="$1" fx="$2"; shift 2; gl "$n" "$GL/home" "$fx" "$@"; echo "$n" >> "$GL/glruns"; }

# The predicate of a check: Python with asserts, given out, err, rc, calls (glab), gh (gh calls),
# reads, writes [(method, endpoint, input)], P, URL, WEB, HOME_ (the home), API.
cat > "$GL/ev.py" <<'PY'
import json, os, sys, urllib.parse
run = sys.argv[1]
def rd(n):
    try:
        return open(os.path.join(run, n), encoding="utf-8", errors="replace").read()
    except FileNotFoundError:
        return ""
out, err = rd("out"), rd("err")
rc = int(rd("rc").strip() or "-999")
API, HOME_ = rd("api").strip(), rd("home").strip()
P = "grp%2Fsub%2Fproj"; URL = "https://git.example.com:8443/gitlab"; WEB = URL + "/grp/sub/proj"
calls = []
for l in rd("log").splitlines():
    c = json.loads(l); a = c["argv"]
    c["method"] = a[a.index("--method") + 1] if "--method" in a and a.index("--method") + 1 < len(a) else "GET"
    c["url"] = a[-1] if a else ""
    rest = c["url"][len(API) + 1:] if c["url"].startswith(API + "/") else ""
    c["ep"], _, q = rest.partition("?")
    c["q"] = urllib.parse.parse_qsl(q, keep_blank_values=True)
    c["qd"] = dict(c["q"])
    calls.append(c)
gh = [json.loads(l)["argv"] for l in rd("ghlog").splitlines() if l.strip()]
reads = [c for c in calls if c["method"] == "GET"]
writes = [(c["method"], c["ep"], c.get("input")) for c in calls if c["method"] != "GET"]
def eps(method=None):
    return [c["ep"] for c in calls if method is None or c["method"] == method]
def forge_lines(prefix):
    return [l for l in err.splitlines() if l.startswith(prefix)]
def failed(verb):
    """exit 1, nothing on stdout, one `forge: <verb>: ` line."""
    assert rc == 1, rc
    assert out == "", out
    assert len(forge_lines(f"forge: {verb}: ")) == 1, err
def no_call():
    assert calls == [] and gh == [], (calls, gh)
def usage():
    assert rc == 2 and out == "", (rc, out)
    no_call()
    e = err.splitlines()
    assert e and e[0].startswith("forge: ") and len(e) > 1 and e[1].startswith("usage: forge.py"), err
def keys_deep(x):
    if isinstance(x, dict):
        for k, v in x.items():
            yield k
            yield from keys_deep(v)
    elif isinstance(x, list):
        for v in x:
            yield from keys_deep(v)
exec(compile(open(sys.argv[2], encoding="utf-8").read(), sys.argv[2], "exec"))
PY
gl_k=0
# gl_ok "<check name>" <case> <<'PY' ... PY: the check passes when the predicate raises nothing.
gl_ok() {
  gl_k=$((gl_k + 1)); cat > "$GL/pred/$gl_k.py"
  check "$1" "python3 '$GL/ev.py' '$GL/run/$2' '$GL/pred/$gl_k.py'"
}

# Common fixtures: issue 7 (id 9001), MR 9, the members.
gl_fx base <<'PY'
R.update(members())
i7 = issue(7, ["factory:ready-for-dev", "support"], desc="The body", title="Export CSV")
i7["id"] = 9001
R[f"GET projects/{P}/issues/7"] = ok(i7)
R[f"GET projects/{P}/issues?iids[]=7"] = ok([i7])
R[f"GET projects/{P}/merge_requests/9"] = ok(mr(9))
R[f"PUT projects/{P}/issues/7"] = ok(i7)
PY
printf 'Hello, é → ✓\nsecond line\n' > "$GL/files/body.md"
printf 'caf\xe9 \xff\xfe not utf-8\n' > "$GL/files/latin1.md"

# =============================================================================================
# AC1: forge.json for GitLab
# =============================================================================================
gl_a=0
for pair in "https://gitlab.com|gitlab.com" "https://git.example.com:8443/gitlab|git.example.com:8443" "https://10.0.0.5|10.0.0.5"; do
  gl_a=$((gl_a + 1)); u="${pair%%|*}"; hst="${pair#*|}"
  gl_home "$GL/ac1ok$gl_a" "{\"type\": \"gitlab\", \"url\": \"$u\"}"
  gl "ac1ok$gl_a" "$GL/ac1ok$gl_a" base issue-view -R "$GL_R" 7; echo "ac1ok$gl_a" >> "$GL/glruns"
  printf '%s\n' "$hst" > "$GL/run/ac1ok$gl_a/host"
  gl_ok "#45 AC1 — forge.json url $u is accepted: issue-view exits 0 with one glab call to that host" "ac1ok$gl_a" <<PY
assert rc == 0, (rc, err)
assert [c["argv"] for c in calls] == [["api", "--hostname", "$hst", "$u/api/v4/projects/grp%2Fsub%2Fproj/issues/7"]], calls
assert gh == []
PY
done
gl_b=0
gl_badurl() { # label, url JSON fragment (or "absent")
  gl_b=$((gl_b + 1)); local j
  if [ "$2" = absent ]; then j='{"type": "gitlab"}'; else j="{\"type\": \"gitlab\", \"url\": $2}"; fi
  gl_home "$GL/ac1bad$gl_b" "$j"
  gl "ac1bad$gl_b" "$GL/ac1bad$gl_b" base issue-view -R grp/proj 7   # valid on every forge (AC3)
  gl_ok "#45 AC1 — forge.json gitlab url $1 is refused: exit 3, empty stdout, one 'forge: ' line naming forge.json and url, no call" "ac1bad$gl_b" <<'PY'
assert rc == 3, (rc, err)
assert out == ""
no_call()
lines = err.splitlines()
assert len(lines) == 1 and lines[0].startswith("forge: "), err
path = os.path.join(HOME_, "forge.json")
assert path in lines[0] or os.path.realpath(path) in lines[0], err
assert "url" in lines[0].replace(os.path.realpath(path), "").replace(path, ""), err
PY
}
gl_badurl "absent" absent
gl_badurl "null" null
gl_badurl '""' '""'
gl_badurl "443 (a number)" 443
for u in http://gitlab.example.com gitlab.example.com https://gitlab.example.com/ https://u@gitlab.example.com \
         'https://gitlab.example.com?x=1' https://gitlab.example.com:0 https://gitlab.example.com:65536 https://:443 \
         'https://gitlab.example.com#x' 'https://git lab.example.com' https://gitlab.example.com:08443 https://gitlab.example.com//gitlab; do
  gl_badurl "$u" "\"$u\""
done
gl_home "$GL/ac1gh" '{"type": "github", "url": "https://gitlab.com"}'
gl ac1gh "$GL/ac1gh" base issue-view -R o/r 7
gl_ok "#45 AC1 — GitHub keeps its rules: {type: github, url: https://gitlab.com} exits 3, no call" ac1gh <<'PY'
assert rc == 3 and out == "", (rc, err)
no_call()
PY
gl_home "$GL/ac1type" '{"type": "forgejo", "url": "https://gitlab.com"}'
gl ac1type "$GL/ac1type" base issue-view -R o/r 7
gl_ok "#45 AC1 — an unknown type exits 3 and its message lists 'github, gitlab', no call" ac1type <<'PY'
assert rc == 3 and out == "", (rc, err)
assert len(err.splitlines()) == 1 and "github, gitlab" in err, err
no_call()
PY
gl_home "$GL/ac1key" '{"type": "gitlab", "url": "https://gitlab.com", "token": "x"}'
gl ac1key "$GL/ac1key" base issue-view -R grp/proj 7
gl_ok "#45 AC1 — a GitLab forge.json with an unknown key exits 3, names the key, no call" ac1key <<'PY'
assert rc == 3 and out == "", (rc, err)
assert len(err.splitlines()) == 1 and err.startswith("forge: ") and "token" in err, err
no_call()
PY

# =============================================================================================
# AC2: the host is always passed (the example; every call of the file is swept at the end)
# =============================================================================================
glr ac2 base issue-view -R "$GL_R" 7
gl_ok "#45 AC2 — issue-view -R grp/sub/proj 7 calls exactly glab api --hostname git.example.com:8443 <API>/projects/grp%2Fsub%2Fproj/issues/7" ac2 <<'PY'
assert rc == 0, (rc, err)
assert [c["argv"] for c in calls] == [["api", "--hostname", "git.example.com:8443",
        "https://git.example.com:8443/gitlab/api/v4/projects/grp%2Fsub%2Fproj/issues/7"]], calls
assert gh == []
PY

# =============================================================================================
# AC3: project paths
# =============================================================================================
gl_fx ac3 <<'PY'
for p in ("group%2Fproject", "a%2Fb%2Fc%2Fd%2Fproj", "g.x-y_z%2Fs_1%2Fp.r-2"):
    R[f"GET projects/{p}/issues/7"] = ok(issue(7))
PY
glr ac3a ac3 issue-view -R group/project 7
gl_ok "#45 AC3 — -R group/project is encoded group%2Fproject" ac3a <<'PY'
assert rc == 0, err
assert eps() == ["projects/group%2Fproject/issues/7"], eps()
PY
glr ac3b ac3 issue-view -R a/b/c/d/proj 7
gl_ok "#45 AC3 — -R a/b/c/d/proj (nested groups) is encoded as one path a%2Fb%2Fc%2Fd%2Fproj" ac3b <<'PY'
assert rc == 0, err
assert eps() == ["projects/a%2Fb%2Fc%2Fd%2Fproj/issues/7"], eps()
PY
glr ac3c ac3 issue-view -R g.x-y_z/s_1/p.r-2 7
gl_ok "#45 AC3 — -R g.x-y_z/s_1/p.r-2 (dots, dashes, underscores) is accepted" ac3c <<'PY'
assert rc == 0, err
assert eps() == ["projects/g.x-y_z%2Fs_1%2Fp.r-2/issues/7"], eps()
PY
gl_c=0
for r in grp/../proj grp/./proj ../grp/proj grp//proj /grp/proj grp/proj/ grp 'grp/su b/proj'; do
  gl_c=$((gl_c + 1)); gl "ac3bad$gl_c" "$GL/home" base issue-view -R "$r" 7
  gl_ok "#45 AC3 — GitLab home, -R '$r' is a usage error: exit 2, no call" "ac3bad$gl_c" <<'PY'
usage()
PY
done
GL_REPOMSG="forge: the repo must look like owner/name, got 'o/r/x'"
gl ac3gh "$GL/ghhome" base cr-diff -R o/r/x 9
gl_home "$GL/ac3none" -
gl ac3none "$GL/ac3none" base cr-diff -R o/r/x 9
gl_home "$GL/ac3broken" '{"type": "gitlab",'
gl ac3broken "$GL/ac3broken" base cr-diff -R o/r/x 9
for cs in "ac3gh|a GitHub home" "ac3none|a home without forge.json" "ac3broken|a home with an invalid forge.json"; do
  gl_ok "#45 AC3 — ${cs#*|}: -R o/r/x still exits 2 with today's message, empty stdout, no call" "${cs%%|*}" <<PY
usage()
assert err.splitlines()[0] == "$GL_REPOMSG", err
PY
done
gl_home "$GL/ac3badurl" '{"type": "gitlab", "url": "http://gitlab.example.com"}'
gl ac3bu1 "$GL/ac3badurl" base issue-view -R "$GL_R" 7
gl ac3bu2 "$GL/ac3badurl" base issue-view -R grp/proj 7
gl_ok "#45 AC3 — a GitLab forge.json with a refused url and a nested -R: usage error (exit 2), not a config error" ac3bu1 <<'PY'
usage()
PY
gl_ok "#45 AC3 — the same forge.json with -R grp/proj (valid on every forge): config error, exit 3" ac3bu2 <<'PY'
assert rc == 3 and out == "", (rc, err)
no_call()
PY

# =============================================================================================
# AC4: render
# =============================================================================================
# gl_profile <dir> <python editing d, the example's project.yaml>
gl_profile() {
  rm -rf "$1"; mkdir -p "$1"; cp -R "$KIT/examples/la-douloureuse/.factory" "$1/"
  python3 - "$1/.factory/project.yaml" "$2" <<'PY'
import sys, yaml
f = sys.argv[1]; d = yaml.safe_load(open(f, encoding="utf-8"))
exec(sys.argv[2])
open(f, "w", encoding="utf-8").write(yaml.safe_dump(d, sort_keys=False, allow_unicode=True, width=200))
PY
}
gl_profile "$GL/p4" 'd["repo"] = "grp/sub/proj"; d["forge"] = {"type": "gitlab", "url": "https://git.example.com:8443/gitlab"}'
gl_r4=0; python3 "$KIT/squad/render.py" --project "$GL/p4" --out "$GL/o4" > "$GL/run/r4.out" 2> "$GL/run/r4.err" || gl_r4=$?
printf '{"type": "gitlab", "url": "https://git.example.com:8443/gitlab"}\n' > "$GL/forge.json.gitlab"
check "#45 AC4 — render of forge {type: gitlab, url: https://git.example.com:8443/gitlab} with repo grp/sub/proj succeeds" "[ $gl_r4 = 0 ]"
check "#45 AC4 — the GitLab render's forge.json is exactly {\"type\": \"gitlab\", \"url\": \"<url>\"} plus a newline" "cmp -s '$GL/forge.json.gitlab' '$GL/o4/forge.json'"
check "#45 AC4 — the GitLab render ships forge_gitlab.py, a byte copy of squad/forge_gitlab.py with mode 0755" \
  "[ -f '$GL_MOD' ] && cmp -s '$GL_MOD' '$GL/o4/forge_gitlab.py' && [ \"\$(stat -c %a '$GL/o4/forge_gitlab.py')\" = 755 ]"
check "#45 AC4 — every GitHub render ships forge_gitlab.py too (example and template), mode 0755" \
  "[ -f '$GL_MOD' ] && cmp -s '$GL_MOD' '$TMP/out/forge_gitlab.py' && cmp -s '$GL_MOD' '$TMP/out2/forge_gitlab.py' && [ \"\$(stat -c %a '$TMP/out/forge_gitlab.py')\" = 755 ]"
printf '%s\n' "$GL_GHJSON" > "$GL/forge.json.github"
check "#45 AC4 — a profile without forge renders today's GitHub forge.json" "cmp -s '$GL/forge.json.github' '$TMP/out/forge.json'"
gl_r=0
gl_badrender() { # label, python for d
  gl_r=$((gl_r + 1)); local rc=0
  gl_profile "$GL/p4b$gl_r" "$2"
  python3 "$KIT/squad/render.py" --project "$GL/p4b$gl_r" --out "$GL/o4b$gl_r/out" > "$GL/run/r4b$gl_r.out" 2> "$GL/run/r4b$gl_r.err" || rc=$?
  check "#45 AC4 — render with $1 fails: exit 1, one 'render: ' line naming forge.url, nothing written" \
    "[ $rc = 1 ] && [ \"\$(wc -l < '$GL/run/r4b$gl_r.err')\" = 1 ] && grep -q '^render: .*forge\\.url' '$GL/run/r4b$gl_r.err' && [ ! -e '$GL/o4b$gl_r/out' ]"
}
gl_badrender "forge {type: gitlab} (no url)" 'd["forge"] = {"type": "gitlab"}'
gl_badrender "forge {type: gitlab, url: \"\"}" 'd["forge"] = {"type": "gitlab", "url": ""}'
gl_badrender "forge {type: gitlab, url: null}" 'd["forge"] = {"type": "gitlab", "url": None}'
for u in http://gitlab.example.com https://gitlab.example.com/ https://u@gitlab.example.com https://gitlab.example.com:65536 gitlab.example.com; do
  gl_badrender "forge {type: gitlab, url: $u}" "d['forge'] = {'type': 'gitlab', 'url': '$u'}"
done
gl_badrender "forge {type: gitlab, url: 8443} (a number)" 'd["forge"] = {"type": "gitlab", "url": 8443}'

# =============================================================================================
# AC5: numbers are iids
# =============================================================================================
gl_fx ac5 <<'PY'
R.update(members())
i7 = issue(7, ["factory:ready-for-dev"], desc="Depends on #3")
i7["id"] = 9001
i3 = issue(3); i3["id"] = 9003
R[f"GET projects/{P}/issues/7"] = ok(i7)
R[f"GET projects/{P}/issues?iids[]=7"] = ok([i7])
R[f"GET projects/{P}/issues?iids[]=3"] = ok([i3])
R.update(pages(f"projects/{P}/issues/7/notes", []))
R.update(pages(ISSUES, [i7]))
R[f"GET projects/{P}/issues?state=opened&labels=factory:ready-for-dev&order_by=created_at&sort=desc&per_page=30&page=1"] = ok([i7])
m = mr(7); m["id"] = 9001
R[f"GET projects/{P}/merge_requests/7"] = ok(m)
R[f"PUT projects/{P}/issues/7"] = ok(i7)
PY
for v in "issue-view|issue-view -R $GL_R 7" "cr-view|cr-view -R $GL_R 7" "issue-list|issue-list -R $GL_R" \
         "issue-next|issue-next -R $GL_R --with factory:ready-for-dev --without factory:in-progress" \
         "issue-search|issue-search -R $GL_R --label factory:ready-for-dev" "issue-deps|issue-deps -R $GL_R 7" \
         "issue-claim|issue-claim -R $GL_R 7 --with factory:ready-for-dev --lock factory:in-progress"; do
  name="${v%%|*}"; read -r -a args <<< "${v#*|}"
  glr "ac5$name" ac5 "${args[@]}"
  gl_ok "#45 AC5 — $name: the issue is named by its iid 7, never its id 9001; no iid/id/merge_request/description/source_branch key; no state 'opened'" "ac5$name" <<'PY'
assert rc == 0, (rc, err)
assert out.strip() != "", "no output"
assert "9001" not in out and "9001" not in err, out
assert all("9001" not in c["url"] for c in calls), [c["url"] for c in calls]
assert "opened" not in out, out
try:
    data = json.loads(out)
except ValueError:
    data = None
if data is not None:
    bad = {"iid", "id", "merge_request", "description", "source_branch"} & set(keys_deep(data))
    assert not bad, bad
PY
done

# =============================================================================================
# AC6: pagination
# =============================================================================================
gl_fx ac6 <<'PY'
R.update(members())
iss = [issue(300 - k, ["factory:intake", "human:go"], desc=f"body {k}") for k in range(203)]
iss[202]["labels"] = ["factory:spec-changes"]   # the only issue-next match, on page 3
R.update(pages(ISSUES, iss))
ns = [note(5000 + k, "dev", f"note {k}", created=f"2026-12-01T10:{k // 60:02d}:{k % 60:02d}Z") for k in range(203)]
R.update(pages(f"projects/{P}/issues/7/notes?sort=asc&order_by=created_at", ns))
fs = [{"old_path": f"f{k}.txt", "new_path": f"f{k}.txt", "a_mode": "100644", "b_mode": "100644",
       "new_file": False, "renamed_file": False, "deleted_file": False, "too_large": False,
       "collapsed": False, "diff": f"@@ -1 +1 @@\n-a{k}\n+b{k}\n"} for k in range(203)]
R.update(pages(f"projects/{P}/merge_requests/9/diffs", fs))
R[f"GET projects/{P}/merge_requests/9"] = ok(mr(9, pipeline={"id": 55, "status": "success", "web_url": WEB + "/-/pipelines/55"}))
js = [{"id": 70000 + k, "name": f"job {k}", "status": "success", "allow_failure": False, "duration": 5,
       "web_url": f"{WEB}/-/jobs/{70000 + k}", "stage": "test"} for k in range(203)]
R.update(pages(f"projects/{P}/pipelines/55/jobs", js))
R.update(pages(f"projects/{P}/pipelines/55/bridges", []))
ls = [{"id": 800 + k, "name": f"factory:gate{k}", "color": "#000000", "description": ""} for k in range(202)]
ls.append({"id": 4242, "name": "factory:gate", "color": "#000000", "description": ""})
R.update(pages(f"projects/{P}/labels?search=factory:gate&include_ancestor_groups=false", ls))
R[f"PUT projects/{P}/labels/4242"] = ok({"id": 4242, "name": "factory:gate"})
R[f"POST projects/{P}/labels"] = ok({"id": 1, "name": "factory:gate"})
PY
glr ac6list ac6 issue-list -R "$GL_R"
gl_ok "#45 AC6 — issue-list over 100 + 100 + 3 issues: exactly 3 reads (per_page=100, page=1..3) and 203 items" ac6list <<'PY'
assert rc == 0, err
assert [(c["qd"].get("per_page"), c["qd"].get("page")) for c in calls] == [("100", "1"), ("100", "2"), ("100", "3")], [c["q"] for c in calls]
assert len(json.loads(out)) == 203
PY
glr ac6count ac6 issue-count -R "$GL_R" --with factory:intake --any human:go
gl_ok "#45 AC6 — issue-count over 100 + 100 + 3 issues: 3 reads, prints 202" ac6count <<'PY'
assert rc == 0, err
assert len(calls) == 3, len(calls)
assert out == "202\n", out
PY
glr ac6next ac6 issue-next -R "$GL_R" --with factory:spec-changes --without factory:in-progress
gl_ok "#45 AC6 — issue-next finds a match on page 3" ac6next <<'PY'
assert rc == 0, err
assert out == "98\n", out
assert [c["qd"].get("page") for c in calls] == ["1", "2", "3"], [c["q"] for c in calls]
PY
glr ac6cm ac6 comments -R "$GL_R" issue 7
gl_ok "#45 AC6 — comments over 100 + 100 + 3 notes: 3 notes reads, 203 comments printed, one members read for the one author" ac6cm <<'PY'
assert rc == 0, err
notes = [c for c in calls if c["ep"].endswith("/notes")]
assert [c["qd"].get("page") for c in notes] == ["1", "2", "3"], [c["q"] for c in notes]
assert all(c["qd"].get("per_page") == "100" for c in notes)
assert sum(1 for l in out.splitlines() if l.startswith("--- comment ")) == 203, out[:300]
assert sum(1 for c in calls if c["ep"].endswith("/members/all")) == 1
PY
glr ac6diff ac6 cr-diff -R "$GL_R" 9
gl_ok "#45 AC6 — cr-diff over 100 + 100 + 3 files: 3 reads, 203 'diff --git' lines" ac6diff <<'PY'
assert rc == 0, err
d = [c for c in calls if c["ep"].endswith("/diffs")]
assert [c["qd"].get("page") for c in d] == ["1", "2", "3"], [c["q"] for c in d]
assert sum(1 for l in out.splitlines() if l.startswith("diff --git ")) == 203
PY
glr ac6checks ac6 cr-checks -R "$GL_R" 9
gl_ok "#45 AC6 — cr-checks over 100 + 100 + 3 jobs: 3 jobs reads, 203 lines" ac6checks <<'PY'
assert rc == 0, (rc, err)
j = [c for c in calls if c["ep"].endswith("/jobs")]
assert [c["qd"].get("page") for c in j] == ["1", "2", "3"], [c["q"] for c in j]
assert all(c["qd"].get("per_page") == "100" for c in j)
assert len(out.splitlines()) == 203, len(out.splitlines())
PY
glr ac6label ac6 label-create -R "$GL_R" factory:gate --color 5319e7 --description Checkpoint
gl_ok "#45 AC6 — label-create looks the name up over 3 pages and finds the exact match on page 3" ac6label <<'PY'
assert rc == 0, err
l = [c for c in reads if c["ep"].endswith("/labels")]
assert [c["qd"].get("page") for c in l] == ["1", "2", "3"], [c["q"] for c in l]
assert [(m, e) for m, e, _ in writes] == [("PUT", f"projects/{P}/labels/4242")], writes
PY
gl_fx ac6full <<'PY'
R.update(pages(ISSUES, [issue(500 - k) for k in range(100)]))
PY
glr ac6full ac6full issue-list -R "$GL_R"
gl_ok "#45 AC6 — exactly 100 issues: page 2 is read (empty) and the reads stop there" ac6full <<'PY'
assert rc == 0, err
assert [c["qd"].get("page") for c in calls] == ["1", "2"], [c["q"] for c in calls]
assert len(json.loads(out)) == 100
PY
gl_fx ac6many <<'PY'
item = {"title": "t", "description": "", "state": "opened", "labels": [], "author": user("dev"),
        "web_url": WEB + "/-/issues/1", "created_at": T0, "updated_at": T0}
for k in range(1, 103):
    R[f"GET {ISSUES}&per_page=100&page={k}"] = {"many": 100, "item": item}
PY
glr ac6pages ac6many issue-list -R "$GL_R"
gl_ok "#45 AC6 — more than 100 pages: exit 1, 'forge: issue-list: too many pages', nothing on stdout" ac6pages <<'PY'
assert rc == 1, rc
assert out == ""
assert "forge: issue-list: too many pages" in err.splitlines(), err[-300:]
assert len(calls) <= 101, len(calls)
PY

# =============================================================================================
# AC7: issue-next, issue-count, issue-list
# =============================================================================================
gl_fx ac7 <<'PY'
iss = [issue(12, ["factory:intake", "factory:in-progress"], desc="twelve"),
       issue(11, ["factory:spec-changes", "x"], desc=None),
       issue(10, ["factory:intake"], desc="ten"),
       issue(9, [], desc="nine")]
R.update(pages(ISSUES, iss))
PY
gl_fx ac7count <<'PY'
cnt = [issue(24, ["factory:needs-human", "human:no-go"]),
       issue(23, ["human:go"]),
       issue(22, ["factory:needs-human"]),
       issue(21, ["factory:needs-human", "human:no-go", "factory:in-progress"]),
       issue(20, ["factory:needs-human", "human:go", "extra"])]
R.update(pages(ISSUES, cnt))
PY
glr ac7next ac7 issue-next -R "$GL_R" --with factory:intake,factory:spec-changes --without factory:in-progress
gl_ok "#45 AC7 — issue-next prints the iid of the newest issue with a --with label and no --without label (11)" ac7next <<'PY'
assert rc == 0, err
assert out == "11\n", repr(out)
c = calls[0]
assert c["ep"] == f"projects/{P}/issues" and c["qd"].get("state") == "opened" and c["qd"].get("order_by") == "created_at" and c["qd"].get("sort") == "desc", c["q"]
PY
glr ac7none ac7 issue-next -R "$GL_R" --with nothing:here --without factory:in-progress
gl_ok "#45 AC7 — issue-next with no match prints nothing and exits 0" ac7none <<'PY'
assert rc == 0, err
assert out == "", repr(out)
PY
glr ac7count ac7count issue-count -R "$GL_R" --with factory:needs-human --any human:go,human:no-go --without factory:in-progress
gl_ok "#45 AC7 — issue-count: every --with, at least one --any, no --without (2)" ac7count <<'PY'
assert rc == 0, err
assert out == "2\n", repr(out)
PY
glr ac7count2 ac7count issue-count -R "$GL_R" --with factory:needs-human,extra --any human:go
gl_ok "#45 AC7 — issue-count requires every --with label (1)" ac7count2 <<'PY'
assert rc == 0, err
assert out == "1\n", repr(out)
PY
glr ac7zero ac7count issue-count -R "$GL_R" --with nothing:here --any human:go
gl_ok "#45 AC7 — issue-count with no match prints 0" ac7zero <<'PY'
assert rc == 0, err
assert out == "0\n", repr(out)
PY
glr ac7list ac7 issue-list -R "$GL_R"
gl_ok "#45 AC7 — issue-list prints [{number, labels [{name}], body (null → \"\")}], newest first" ac7list <<'PY'
assert rc == 0, err
assert json.loads(out) == [
    {"number": 12, "labels": [{"name": "factory:intake"}, {"name": "factory:in-progress"}], "body": "twelve"},
    {"number": 11, "labels": [{"name": "factory:spec-changes"}, {"name": "x"}], "body": ""},
    {"number": 10, "labels": [{"name": "factory:intake"}], "body": "ten"},
    {"number": 9, "labels": [], "body": "nine"}], out
PY

# =============================================================================================
# AC8: issue-view and cr-view
# =============================================================================================
gl_fx ac8 <<'PY'
R[f"GET projects/{P}/issues/7"] = ok(issue(7, ["a", "b"], desc="The body", title="Export CSV", author="maint"))
R[f"GET projects/{P}/issues/8"] = ok(issue(8, [], state="closed", desc=None))
for n, st, dr in ((9, "opened", True), (10, "locked", False), (11, "closed", False), (12, "merged", False)):
    R[f"GET projects/{P}/merge_requests/{n}"] = ok(mr(n, title=f"MR {n}", state=st, draft=dr, desc=None if n == 10 else "MR body"))
PY
glr ac8i ac8 issue-view -R "$GL_R" 7
gl_ok "#45 AC8 — issue-view prints exactly number, title, body, author {login, name}, labels [{name}], state OPEN" ac8i <<'PY'
assert rc == 0, err
assert json.loads(out) == {"number": 7, "title": "Export CSV", "body": "The body",
    "author": {"login": "maint", "name": "Maint Person"}, "labels": [{"name": "a"}, {"name": "b"}], "state": "OPEN"}, out
PY
glr ac8c ac8 issue-view -R "$GL_R" 8
gl_ok "#45 AC8 — issue-view: closed → CLOSED, description null → body \"\"" ac8c <<'PY'
assert rc == 0, err
d = json.loads(out)
assert d["state"] == "CLOSED" and d["body"] == "" and d["number"] == 8, d
PY
for pair in "9|OPEN|True" "10|OPEN|False" "11|CLOSED|False" "12|MERGED|False"; do
  IFS='|' read -r n st dr <<< "$pair"
  glr "ac8mr$n" ac8 cr-view -R "$GL_R" "$n"
  gl_ok "#45 AC8 — cr-view of merge request $n (state $st): the issue keys plus headRefName = source_branch and isDraft = draft, read at merge_requests/$n" "ac8mr$n" <<PY
assert rc == 0, err
d = json.loads(out)
assert set(d) == {"number", "title", "body", "author", "labels", "state", "headRefName", "isDraft"}, d
assert d["number"] == $n and d["state"] == "$st" and d["isDraft"] is $dr and d["headRefName"] == "factory/45-gitlab", d
assert d["author"] == {"login": "dev", "name": "Dev Person"} and d["labels"] == [{"name": "factory:in-review"}], d
assert d["body"] == ("" if $n == 10 else "MR body"), d
assert eps() == [f"projects/{P}/merge_requests/$n"], eps()
PY
done

# =============================================================================================
# AC9: issue-search
# =============================================================================================
gl_fx ac9 <<'PY'
two = [issue(7, ["a", "b"], title="Export CSV", updated="2026-12-03T08:00:00Z"),
       issue(5, ["b"], title="Import", updated="2026-12-02T08:00:00Z")]
R[f"GET projects/{P}/issues?state=opened&labels=a,b"] = ok(two)
PY
glr ac9a ac9 issue-search -R "$GL_R" --label a,b --search "export csv"
gl_ok "#45 AC9 — issue-search --label a,b --search 'export csv': one read with state, labels, search, order_by, sort, per_page=30, page=1; tab-separated lines" ac9a <<'PY'
assert rc == 0, err
assert len(calls) == 1 and calls[0]["ep"] == f"projects/{P}/issues", calls
assert sorted(calls[0]["q"]) == sorted([("state", "opened"), ("labels", "a,b"), ("search", "export csv"),
    ("order_by", "created_at"), ("sort", "desc"), ("per_page", "30"), ("page", "1")]), calls[0]["q"]
assert out == "7\tOPEN\tExport CSV\ta, b\t2026-12-03T08:00:00Z\n5\tOPEN\tImport\tb\t2026-12-02T08:00:00Z\n", repr(out)
PY
glr ac9b ac9 issue-search -R "$GL_R" --label a,b
gl_ok "#45 AC9 — issue-search without --search: no search parameter" ac9b <<'PY'
assert rc == 0, err
assert len(calls) == 1 and "search" not in calls[0]["qd"] and calls[0]["qd"].get("per_page") == "30", calls[0]["q"]
PY

# =============================================================================================
# AC10: cr-diff
# =============================================================================================
gl_fx ac10 <<'PY'
def f(old, new, diff, **kw):
    d = {"old_path": old, "new_path": new, "a_mode": "100644", "b_mode": "100644", "new_file": False,
         "renamed_file": old != new, "deleted_file": False, "diff": diff}
    d.update(kw)
    return d
good = [f("a.txt", "a.txt", "@@ -1 +1 @@\n-a\n+b\n", too_large=False, collapsed=False),
        f("new.txt", "new.txt", "@@ -0,0 +1 @@\n+x", new_file=True),
        f("old.txt", "old.txt", "@@ -1 +0,0 @@\n-y\n", deleted_file=True, too_large=False, collapsed=False),
        f("src/x.py", "src/y.py", "@@ -1 +1 @@\n-p\n+q\n")]
R.update(pages(f"projects/{P}/merge_requests/9/diffs", good))
for n, extra in ((10, {"too_large": True}), (11, {"collapsed": True})):
    bad = [dict(x) for x in good]
    bad[1].update(extra); bad[1]["diff"] = ""
    R.update(pages(f"projects/{P}/merge_requests/{n}/diffs", bad))
late = [f(f"p{k}.txt", f"p{k}.txt", "@@ -1 +1 @@\n-a\n+b\n", too_large=False, collapsed=False) for k in range(100)]
late.append(f("big.bin", "big.bin", "", too_large=True))
R.update(pages(f"projects/{P}/merge_requests/12/diffs", late))
for n in (9, 10, 11, 12):
    R[f"GET projects/{P}/merge_requests/{n}"] = ok(mr(n))
PY
glr ac10 ac10 cr-diff -R "$GL_R" 9
gl_ok "#45 AC10 — cr-diff prints git headers per file in API order (new → --- /dev/null, deleted → +++ /dev/null), the diff text, a final newline added" ac10 <<'PY'
assert rc == 0, err
want = ("diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-a\n+b\n"
        "diff --git a/new.txt b/new.txt\n--- /dev/null\n+++ b/new.txt\n@@ -0,0 +1 @@\n+x\n"
        "diff --git a/old.txt b/old.txt\n--- a/old.txt\n+++ /dev/null\n@@ -1 +0,0 @@\n-y\n"
        "diff --git a/src/x.py b/src/y.py\n--- a/src/x.py\n+++ b/src/y.py\n@@ -1 +1 @@\n-p\n+q\n")
assert out == want, repr(out)
PY
for cs in "10|an entry with too_large true" "11|an entry with collapsed true" "12|a too_large entry on page 2"; do
  n="${cs%%|*}"; glr "ac10t$n" ac10 cr-diff -R "$GL_R" "$n"
  gl_ok "#45 AC10 — a truncated diff fails closed ($( echo "${cs#*|}" )): exit 1, nothing on stdout, exactly one stderr line 'forge: cr-diff: '" "ac10t$n" <<'PY'
assert rc == 1, rc
assert out == "", out
assert len(err.splitlines()) == 1 and err.startswith("forge: cr-diff: "), err
PY
done

# =============================================================================================
# AC11: cr-checks [--watch]
# =============================================================================================
gl_fx ac11 <<'PY'
pipe = {"id": 55, "status": "running", "web_url": WEB + "/-/pipelines/55"}
def job(name, status, dur=7, allow=False, kind="jobs"):
    jid = 70000 + abs(hash(name)) % 1000
    return {"id": jid, "name": name, "status": status, "allow_failure": allow, "duration": dur,
            "web_url": f"{WEB}/-/{kind}/{name}", "stage": "test"}
OKJOBS = [job("build", "success", 12.0), job("lint", "failed", 3, allow=True),
          job("deploy", "manual", 4), job("docs", "skipped", 0)]
cases = {
    20: (OKJOBS, []),
    21: (OKJOBS, [job("downstream", "failed", 9, kind="bridges")]),
    22: (OKJOBS, [job("downstream", "pending", 9, kind="bridges")]),
    23: (OKJOBS, [job("downstream", "running", 9, kind="bridges")]),
    24: ([job("build", "canceled", 5)], []),
    25: ([job("build", "created", 5)], []),
    26: ([job("build", "failed", 5), job("test", "running", 5)], []),
    27: ([job("build", "waiting_for_resource", 5)], []),
}
for n, (jobs, bridges) in cases.items():
    p = dict(pipe, id=500 + n)
    R[f"GET projects/{P}/merge_requests/{n}"] = ok(mr(n, pipeline=p))
    R.update(pages(f"projects/{P}/pipelines/{500 + n}/jobs", jobs))
    R.update(pages(f"projects/{P}/pipelines/{500 + n}/bridges", bridges))
R[f"GET projects/{P}/merge_requests/28"] = ok(mr(28, pipeline=None, source_branch="factory/45-none"))
# --watch: the first read is running, the next ones success
R[f"GET projects/{P}/merge_requests/29"] = ok(mr(29, pipeline=dict(pipe, id=529)))
R[f"GET projects/{P}/pipelines/529/jobs?per_page=100&page=1"] = [ok([job("build", "running", None)]), ok([job("build", "success", 30)])]
R.update(pages(f"projects/{P}/pipelines/529/bridges", []))
# glab fails on the jobs read
R[f"GET projects/{P}/merge_requests/30"] = ok(mr(30, pipeline=dict(pipe, id=530)))
R[f"GET projects/{P}/pipelines/530/jobs?per_page=100&page=1"] = fail()
PY
glr ac11ok ac11 cr-checks -R "$GL_R" 20
gl_ok "#45 AC11 — cr-checks: one line per job '<name>\\t<result>\\t<seconds>s\\t<web_url>', success and allowed failure pass, manual and skipped skipping, exit 0" ac11ok <<'PY'
assert rc == 0, (rc, err)
W = WEB + "/-/jobs/"
assert out == (f"build\tpass\t12s\t{W}build\nlint\tpass\t3s\t{W}lint\n"
               f"deploy\tskipping\t4s\t{W}deploy\ndocs\tskipping\t0s\t{W}docs\n"), repr(out)
assert any(c["ep"] == f"projects/{P}/pipelines/520/bridges" for c in calls), eps()
PY
glr ac11bf ac11 cr-checks -R "$GL_R" 21
gl_ok "#45 AC11 — every job passed, the only failure is a bridge (failed, allow_failure false): a fail line for it, after the jobs, and exit 1" ac11bf <<'PY'
assert rc == 1, (rc, err)
l = out.splitlines()
assert len(l) == 5 and l[-1] == f"downstream\tfail\t9s\t{WEB}/-/bridges/downstream", l
PY
for cs in "22|pending" "23|running"; do
  glr "ac11b${cs%%|*}" ac11 cr-checks -R "$GL_R" "${cs%%|*}"
  gl_ok "#45 AC11 — every job passed and a bridge ${cs#*|}: a pending line for it and exit 8" "ac11b${cs%%|*}" <<'PY'
assert rc == 8, (rc, err)
l = out.splitlines()
assert len(l) == 5 and l[-1].startswith("downstream\tpending\t"), l
PY
done
glr ac11can ac11 cr-checks -R "$GL_R" 24
gl_ok "#45 AC11 — a canceled job is fail, exit 1" ac11can <<'PY'
assert rc == 1, (rc, err)
assert out.startswith("build\tfail\t5s\t"), out
PY
glr ac11cre ac11 cr-checks -R "$GL_R" 25
gl_ok "#45 AC11 — a created job is pending, exit 8" ac11cre <<'PY'
assert rc == 8, (rc, err)
assert out.startswith("build\tpending\t5s\t"), out
PY
glr ac11wfr ac11 cr-checks -R "$GL_R" 27
gl_ok "#45 AC11 — any other status (waiting_for_resource) is pending, exit 8" ac11wfr <<'PY'
assert rc == 8, (rc, err)
assert out.startswith("build\tpending\t"), out
PY
glr ac11mix ac11 cr-checks -R "$GL_R" 26
gl_ok "#45 AC11 — a fail and a pending line: exit 1 (fail wins over pending)" ac11mix <<'PY'
assert rc == 1, (rc, err)
PY
glr ac11none ac11 cr-checks -R "$GL_R" 28
gl_ok "#45 AC11 — no head_pipeline: \"no checks reported on the 'factory/45-none' branch\" on stderr, exit 1" ac11none <<'PY'
assert rc == 1, (rc, err)
assert "no checks reported on the 'factory/45-none' branch" in err, err
PY
glr ac11w ac11 cr-checks -R "$GL_R" 29 --watch
gl_ok "#45 AC11 — cr-checks --watch reads again while a line is pending, then prints the final lines and exits 0" ac11w <<'PY'
assert rc == 0, (rc, err)
assert out.splitlines()[-1] == f"build\tpass\t30s\t{WEB}/-/jobs/build", out
assert sum(1 for c in calls if c["ep"].endswith("/pipelines/529/jobs")) >= 2
PY

# =============================================================================================
# AC12: comments, GitLab trust
# =============================================================================================
gl_fx ac12 <<'PY'
R.update(members())
ns = [note(101, "guest", "guest says go", "2026-12-01T10:01:00Z"),
      note(102, "reporter", "reporter says go", "2026-12-01T10:02:00Z"),
      note(103, "stranger", "stranger says go", "2026-12-01T10:03:00Z"),
      note(104, "low", "low says go", "2026-12-01T10:04:00Z"),
      note(110, "dev", "dev again", "2026-12-01T10:05:00Z"),
      note(105, "dev", "dev note\r\nline two", "2026-12-01T10:05:00Z"),
      note(106, "maint", "maint note", "2026-12-01T10:06:00Z", updated="2026-12-01T11:00:00Z"),
      note(107, "owner", "owner note", "2026-12-01T10:07:00Z"),
      note(108, "gmaint", "group maint note", "2026-12-01T10:08:00Z"),
      note(109, "owner", "added ~factory:gate label", "2026-12-01T10:09:00Z", system=True),
      note(111, "other", "other says go", "2026-12-01T10:10:00Z"),
      note(112, "str30", "string level says go", "2026-12-01T10:11:00Z"),
      note(113, "dev39", "dev39 note", "2026-12-01T10:12:00Z"),
      note(114, "boss", "boss note", "2026-12-01T10:13:00Z")]
R.update(pages(f"projects/{P}/issues/7/notes?sort=asc&order_by=created_at", ns))
pos = lambda **k: dict({"base_sha": "a", "head_sha": "b", "start_sha": "a", "position_type": "text",
                        "old_path": None, "new_path": None, "old_line": None, "new_line": None}, **k)
mns = [note(201, "dev", "inline new", "2026-12-01T10:00:00Z", ntype="DiffNote", kind="MergeRequest",
            position=pos(old_path="src/a.py", new_path="src/a.py", old_line=None, new_line=12)),
       note(202, "dev", "inline old", "2026-12-01T10:01:00Z", ntype="DiffNote", kind="MergeRequest",
            position=pos(old_path="src/b_old.py", new_path="src/b.py", old_line=7, new_line=None)),
       note(203, "dev", "inline no line", "2026-12-01T10:02:00Z", ntype="DiffNote", kind="MergeRequest",
            position=pos(old_path="src/c.py", new_path="src/c.py")),
       note(205, "maint", "plain comment", "2026-12-01T10:03:00Z", kind="MergeRequest"),
       note(204, "maint", "inline same time", "2026-12-01T10:03:00Z", ntype="DiffNote", kind="MergeRequest",
            position=pos(old_path="d.py", new_path="d.py", new_line=1)),
       note(206, "guest", "guest inline", "2026-12-01T10:04:00Z", ntype="DiffNote", kind="MergeRequest",
            position=pos(old_path="e.py", new_path="e.py", new_line=2))]
R.update(pages(f"projects/{P}/merge_requests/9/notes?sort=asc&order_by=created_at", mns))
R.update(pages(f"projects/{P}/issues/8/notes?sort=asc&order_by=created_at",
               [note(301, "guest", "only a guest", T0), note(302, "stranger", "and a stranger", T0)]))
R.update(pages(f"projects/{P}/issues/10/notes?sort=asc&order_by=created_at", [note(401, "dev", "x", T0), note(402, "maint", "y", T0)]))
R[f"GET projects/{P}/members/all?user_ids[]=16"] = fail()
R.update(pages(f"projects/{P}/issues/11/notes?sort=asc&order_by=created_at", [note(501, "dev", "x", T0)]))
R[f"GET projects/{P}/members/all?user_ids[]=15"] = ok({"id": 15, "access_level": 30})
R.update(pages(f"projects/{P}/issues/12/notes?sort=asc&order_by=created_at", []))
R[f"GET projects/{P}/issues/12/notes?sort=asc&order_by=created_at&per_page=100&page=1"] = {"raw": '[{"id": 1, "body": "x"'}
PY
# The members failure cases (issues 10 and 11) use their own fixture copies of the members routes.
python3 - "$GL/fx/ac12.json" "$GL/fx/ac12ok.json" <<'PY'
import json, sys
R = json.load(open(sys.argv[1]))
P = "grp%2Fsub%2Fproj"
R[f"GET projects/{P}/members/all?user_ids[]=16"] = {"json": [{"id": 16, "username": "maint", "access_level": 40}]}
R[f"GET projects/{P}/members/all?user_ids[]=15"] = {"json": [{"id": 15, "username": "dev", "access_level": 30}]}
json.dump(R, open(sys.argv[2], "w"))
PY
glr ac12i ac12ok comments -R "$GL_R" issue 7
gl_ok "#45 AC12 — comments issue: Developer, Maintainer (direct or group), Owner shown with their role; exact blocks, sorted by time then id, \\r\\n → \\n, edited shown" ac12i <<'PY'
assert rc == 0, (rc, err)
I = WEB + "/-/issues/7#note_"
want = (f"--- comment 105 by @dev (DEVELOPER) at 2026-12-01T10:05:00Z\n{I}105\ndev note\nline two\n\n"
        f"--- comment 110 by @dev (DEVELOPER) at 2026-12-01T10:05:00Z\n{I}110\ndev again\n\n"
        f"--- comment 106 by @maint (MAINTAINER) at 2026-12-01T10:06:00Z, edited 2026-12-01T11:00:00Z\n{I}106\nmaint note\n\n"
        f"--- comment 107 by @owner (OWNER) at 2026-12-01T10:07:00Z\n{I}107\nowner note\n\n"
        f"--- comment 108 by @gmaint (MAINTAINER) at 2026-12-01T10:08:00Z\n{I}108\ngroup maint note\n\n"
        f"--- comment 113 by @dev39 (DEVELOPER) at 2026-12-01T10:12:00Z\n{I}113\ndev39 note\n\n"
        f"--- comment 114 by @boss (OWNER) at 2026-12-01T10:13:00Z\n{I}114\nboss note\n\n")
assert out == want, out
n = [c for c in calls if c["ep"].endswith("/notes")]
assert n and all(c["qd"].get("sort") == "asc" and c["qd"].get("order_by") == "created_at" for c in n), [c["q"] for c in n]
PY
gl_ok "#45 AC12 — Guest (10), Reporter (20), a non-member, access_level 5, another user's id, a string level and system notes are hidden, without a trace on stdout or stderr" ac12i <<'PY'
assert rc == 0 and out.startswith("--- comment "), (rc, err)
for s in ("guest", "reporter", "stranger", "low", "other", "str30", "says go", "added ~factory:gate", "note_101", "note_109"):
    assert s not in out and s not in err, s
PY
gl_ok "#45 AC12 — the members read is projects/<P>/members/all?user_ids[]=<id>, once per distinct author" ac12i <<'PY'
m = [c for c in calls if c["ep"] == f"projects/{P}/members/all"]
ids = [c["qd"].get("user_ids[]") for c in m]
assert ids.count("15") == 1, ids
assert len(ids) == len(set(ids)), ids
assert all(set(c["qd"]) == {"user_ids[]"} for c in m), [c["q"] for c in m]
PY
glr ac12p ac12ok comments -R "$GL_R" pr 9
gl_ok "#45 AC12 — comments pr: merge request notes, DiffNote as 'inline ... on <path>:<line>' (new_line, else old_path:old_line, else ?), sorted by time, kind, id" ac12p <<'PY'
assert rc == 0, (rc, err)
M = WEB + "/-/merge_requests/9#note_"
want = (f"--- inline 201 by @dev (DEVELOPER) at 2026-12-01T10:00:00Z on src/a.py:12\n{M}201\ninline new\n\n"
        f"--- inline 202 by @dev (DEVELOPER) at 2026-12-01T10:01:00Z on src/b_old.py:7\n{M}202\ninline old\n\n"
        f"--- inline 203 by @dev (DEVELOPER) at 2026-12-01T10:02:00Z on src/c.py:?\n{M}203\ninline no line\n\n"
        f"--- comment 205 by @maint (MAINTAINER) at 2026-12-01T10:03:00Z\n{M}205\nplain comment\n\n"
        f"--- inline 204 by @maint (MAINTAINER) at 2026-12-01T10:03:00Z on d.py:1\n{M}204\ninline same time\n\n")
assert out == want, out
assert any(c["ep"] == f"projects/{P}/merge_requests/9/notes" for c in calls)
PY
glr ac12none ac12ok comments -R "$GL_R" issue 8
gl_ok "#45 AC12 — no trusted note: 'No comments from trusted authors.'" ac12none <<'PY'
assert rc == 0, (rc, err)
assert out == "No comments from trusted authors.\n", repr(out)
assert "only a guest" not in err
PY
glr ac12fail ac12 comments -R "$GL_R" issue 10
gl_ok "#45 AC12 — a failed members read: exit 1, nothing on stdout, one 'forge: comments: ' line" ac12fail <<'PY'
failed("comments")
PY
glr ac12shape ac12 comments -R "$GL_R" issue 11
gl_ok "#45 AC12 — a members answer that is not a list: exit 1, nothing on stdout, one 'forge: comments: ' line" ac12shape <<'PY'
failed("comments")
PY
glr ac12json ac12 comments -R "$GL_R" issue 12
gl_ok "#45 AC12 — invalid JSON notes: exit 1, nothing on stdout, one 'forge: comments: ' line" ac12json <<'PY'
failed("comments")
PY

# =============================================================================================
# AC13: issue-deps, GitLab trust and states
# =============================================================================================
# gl_deps <case> <description author> <description> <notes as python list> [extra python]
gl_deps() {
  local n="$1"
  python3 "$GL/fxlib.py" "$GL/fx" "deps$n" <<PY
R.update(members())
t = issue(7, ["factory:ready-for-dev"], desc="""$3""", author="$2")
R[f"GET projects/{P}/issues/7"] = ok(t)
R[f"GET projects/{P}/issues?iids[]=7"] = ok([t])
R[f"GET projects/{P}/issues?iids[]=3"] = ok([issue(3)])
R[f"GET projects/{P}/issues?iids[]=4"] = ok([issue(4, ["factory:not-planned", "x"], state="closed")])
R[f"GET projects/{P}/issues?iids[]=5"] = ok([issue(5, ["x"], state="closed")])
R[f"GET projects/{P}/issues?iids[]=6"] = ok([])
R[f"GET projects/{P}/issues?iids[]=8"] = ok([issue(8)])
R[f"GET projects/{P}/issues?iids[]=9"] = ok([issue(9)])
R.update(pages(f"projects/{P}/issues/7/notes", $4))
${5:-}
PY
  glr "ac13$n" "deps$n" issue-deps -R "$GL_R" 7
}
gl_deps base dev $'Depends on #5, #3 and #4\nDepends on #6\nDepends on #7' '[]'
gl_ok "#45 AC13 — issue-deps: '#<m> <state>' ascending: open, not-planned (closed + factory:not-planned), completed, not-found; its own number skipped" ac13base <<'PY'
assert rc == 0, (rc, err)
assert out == "#3 open\n#4 not-planned\n#5 completed\n#6 not-found\n", repr(out)
for m in ("3", "4", "5", "6"):
    assert any(c["ep"] == f"projects/{P}/issues" and c["qd"].get("iids[]") == m for c in calls), m
PY
gl_deps notes dev 'no deps here' '[note(601, "guest", "Depends on #8"), note(602, "reporter", "Depends on #8"), note(603, "stranger", "Depends on #8"), note(604, "dev", "Depends on #9"), note(605, "gmaint", "Depends on #3"), note(606, "owner", "Depends on #8", system=True)]'
gl_ok "#45 AC13 — Depends on in notes: Guest, Reporter, non-member and system notes ignored; Developer and group Maintainer count" ac13notes <<'PY'
assert rc == 0, (rc, err)
assert out == "#3 open\n#9 open\n", repr(out)
PY
gl_deps d1 dev 'Depends on #3' '[]'
gl_ok "#45 AC13 — a description by a Developer, never edited: its Depends on counts" ac13d1 <<'PY'
assert rc == 0, (rc, err)
assert out == "#3 open\n", repr(out)
PY
for cs in "d2|reporter|a Reporter" "d3|guest|a Guest" "d4|stranger|a non-member" "d4b|low|a member with access_level 5"; do
  IFS='|' read -r n who label <<< "$cs"
  gl_deps "$n" dev 'Depends on #3' "[note(701, '$who', 'changed the description', system=True)]"
  gl_ok "#45 AC13 — the same description edited by $label ('changed the description' system note): ignored" "ac13$n" <<'PY'
assert rc == 0, (rc, err)
assert out == "", repr(out)
PY
done
gl_deps d5 dev 'Depends on #3' '[note(701, "maint", "changed the description", system=True)]'
gl_ok "#45 AC13 — the same description edited by a Maintainer: counts" ac13d5 <<'PY'
assert rc == 0, (rc, err)
assert out == "#3 open\n", repr(out)
PY
gl_deps d5g dev 'Depends on #3' '[note(701, "gmaint", "changed the description", system=True)]'
gl_ok "#45 AC13 — the same description edited by a group Maintainer (inherited): counts" ac13d5g <<'PY'
assert rc == 0, (rc, err)
assert out == "#3 open\n", repr(out)
PY
gl_deps d6 dev 'Depends on #3' '[note(701, "maint", "changed the description", system=True), note(702, "reporter", "changed the description", system=True)]'
gl_ok "#45 AC13 — two edit notes, a Maintainer then a Reporter: ignored" ac13d6 <<'PY'
assert rc == 0, (rc, err)
assert out == "", repr(out)
PY
gl_deps d7 reporter 'Depends on #3' '[note(701, "maint", "changed the description", system=True)]'
gl_ok "#45 AC13 — a description by a Reporter edited by a Maintainer: ignored" ac13d7 <<'PY'
assert rc == 0, (rc, err)
assert out == "", repr(out)
PY
gl_deps d8 dev 'Depends on #3' '[note(701, "reporter", "changed the description", system=True), note(702, "dev", "Depends on #9")]'
gl_ok "#45 AC13 — the description ignored, the trusted notes still count" ac13d8 <<'PY'
assert rc == 0, (rc, err)
assert out == "#9 open\n", repr(out)
PY
gl_deps d9 dev 'Depends on #3' '[note(701, "reporter", "changed title from **a** to **b**", system=True)]'
gl_ok "#45 AC13 — a system note by a Reporter that is not a description edit leaves the description trusted" ac13d9 <<'PY'
assert rc == 0, (rc, err)
assert out == "#3 open\n", repr(out)
PY
gl_deps d10 dev 'Depends on #3' '[note(800 + k, "dev", "added ~x label", system=True) for k in range(100)] + [note(999, "reporter", "changed the description", system=True)]'
gl_ok "#45 AC13 — an edit note by a Reporter on page 2 of the notes: the description is ignored (every page is read)" ac13d10 <<'PY'
assert rc == 0, (rc, err)
assert out == "", repr(out)
assert sum(1 for c in calls if c["ep"].endswith("/notes")) >= 2
PY
gl_deps d11 dev 'Depends on #3' '[note(701, "maint", "changed the description", system=True)]' 'R[f"GET projects/{P}/members/all?user_ids[]=16"] = fail()'
gl_ok "#45 AC13 — a failed members read for an editor: exit 1, nothing on stdout" ac13d11 <<'PY'
assert rc == 1, (rc, err)
assert out == ""
PY
gl_deps nf dev 'Depends on #3' '[]' 'R[f"GET projects/{P}/issues?iids[]=7"] = ok([]); R[f"GET projects/{P}/issues/7"] = fail("glab: 404 Not Found")'
gl_ok "#45 AC13 — the topic itself not found: exit 1, nothing on stdout" ac13nf <<'PY'
assert rc == 1, (rc, err)
assert out == ""
PY
check "#45 AC13 — forge_gitlab.py imports the Depends on parser from deps.py, not a copy" \
  "[ -f '$GL_MOD' ] && grep -qE '^[[:space:]]*(from deps import|import deps)' '$GL_MOD' && ! grep -qF 'depends on(?=' '$GL_MOD'"

# =============================================================================================
# AC14: issue writes
# =============================================================================================
gl_fx ac14 <<'PY'
R.update(members())
i7 = issue(7, ["factory:ready-for-dev"])
R[f"GET projects/{P}/issues/7"] = ok(i7)
R[f"PUT projects/{P}/issues/7"] = ok(i7)
R[f"GET projects/{P}/issues/8"] = ok(issue(8, ["factory:ready-for-dev", "factory:in-progress"]))
R[f"GET projects/{P}/issues/10"] = ok(issue(10, ["factory:ready-for-dev"], state="closed"))
R[f"GET projects/{P}/issues/11"] = fail()
R[f"GET projects/{P}/issues/12"] = ok(issue(12, ["factory:ready-for-dev"]))
R[f"PUT projects/{P}/issues/12"] = fail()
PY
gl_w() { # case, label, expected writes (python), args...
  local n="$1" label="$2" w="$3"; shift 3
  glr "$n" ac14 "$@"
  gl_ok "#45 AC14 — $label: exactly one PUT issues/7 with the spec's JSON body, prints web_url" "$n" <<PY
assert rc == 0, (rc, err)
assert writes == $w, writes
assert out == WEB + "/-/issues/7\n", repr(out)
PY
}
gl_w ac14lab "issue-labels --remove c --add a,b" "[('PUT', f'projects/{P}/issues/7', {'add_labels': 'a,b', 'remove_labels': 'c'})]" issue-labels -R "$GL_R" 7 --remove c --add a,b
gl_w ac14add "issue-labels --add factory:gate" "[('PUT', f'projects/{P}/issues/7', {'add_labels': 'factory:gate'})]" issue-labels -R "$GL_R" 7 --add factory:gate
gl_w ac14rm "issue-labels --remove human:go,factory:in-progress" "[('PUT', f'projects/{P}/issues/7', {'remove_labels': 'human:go,factory:in-progress'})]" issue-labels -R "$GL_R" 7 --remove human:go,factory:in-progress
gl_w ac14body "issue-body --body-file <UTF-8 file>" "[('PUT', f'projects/{P}/issues/7', {'description': 'Hello, é → ✓\\nsecond line\\n'})]" issue-body -R "$GL_R" 7 --body-file "$GL/files/body.md"
gl_w ac14done "issue-close --reason completed" "[('PUT', f'projects/{P}/issues/7', {'state_event': 'close', 'remove_labels': 'factory:not-planned'})]" issue-close -R "$GL_R" 7 --reason completed
gl_w ac14np "issue-close --reason not-planned" "[('PUT', f'projects/{P}/issues/7', {'state_event': 'close', 'add_labels': 'factory:not-planned'})]" issue-close -R "$GL_R" 7 --reason not-planned
gl_home "$GL/claimhome"
gl ac14claim "$GL/claimhome" ac14 issue-claim -R "$GL_R" 7 --with factory:ready-for-dev --lock factory:in-progress; echo ac14claim >> "$GL/glruns"
gl_ok "#45 AC14 — issue-claim on GitLab: reads the issue, adds the lock label with one PUT {add_labels}, prints 'claimed #7', exit 0, claim.lock" ac14claim <<'PY'
assert rc == 0, (rc, err)
assert out == "claimed #7\n", repr(out)
assert eps("GET") == [f"projects/{P}/issues/7"], eps()
assert writes == [("PUT", f"projects/{P}/issues/7", {"add_labels": "factory:in-progress"})], writes
assert os.path.exists(os.path.join(HOME_, "claim.lock"))
PY
for cs in "8|locked|4" "10|closed|4" "11|read fails|1" "12|the PUT fails|1"; do
  IFS='|' read -r n label code <<< "$cs"
  glr "ac14claim$n" ac14 issue-claim -R "$GL_R" "$n" --with factory:ready-for-dev --lock factory:in-progress
  gl_ok "#45 AC14 — issue-claim, issue $label: exit $code, nothing on stdout" "ac14claim$n" <<PY
assert rc == $code, (rc, err)
assert out == ""
if $code == 4:
    assert writes == [], writes
PY
done

# =============================================================================================
# AC15: merge requests
# =============================================================================================
gl_fx ac15 <<'PY'
m9 = mr(9)
R[f"POST projects/{P}/merge_requests"] = ok(m9)
for n, t in ((9, "Draft: Fix it"), (10, "[Draft]  Fix it"), (11, "(draft) Fix it"), (12, "draft:Fix it"), (13, "Fix it"), (14, "DRAFT:   Fix: it")):
    R[f"GET projects/{P}/merge_requests/{n}"] = ok(mr(n, title=t, draft=n != 13))
    R[f"PUT projects/{P}/merge_requests/{n}"] = ok(mr(n, title="Fix it"))
R[f"PUT projects/{P}/merge_requests/9/merge"] = ok(mr(9, state="merged"))
R[f"PUT projects/{P}/merge_requests/9/rebase"] = ok({"rebase_in_progress": True})
R[f"GET projects/{P}/merge_requests/9?include_rebase_in_progress=true"] = [ok(mr(9, rebase_in_progress=True)), ok(mr(9, rebase_in_progress=False))]
R[f"PUT projects/{P}/merge_requests/20/rebase"] = ok({"rebase_in_progress": True})
R[f"GET projects/{P}/merge_requests/20?include_rebase_in_progress=true"] = ok(mr(20, rebase_in_progress=False, merge_error="Rebase failed: conflict"))
R[f"PUT projects/{P}/merge_requests/20/merge"] = ok(mr(20, state="merged"))
PY
glr ac15d ac15 cr-create -R "$GL_R" --base main --head factory/45-gitlab --title "feat: GitLab" --body-file "$GL/files/body.md" --draft
gl_ok "#45 AC15 — cr-create --draft: POST merge_requests with source_branch, target_branch, title 'Draft: ...', description; prints web_url" ac15d <<'PY'
assert rc == 0, (rc, err)
assert len(writes) == 1 and writes[0][:2] == ("POST", f"projects/{P}/merge_requests"), writes
b = writes[0][2]
assert b["source_branch"] == "factory/45-gitlab" and b["target_branch"] == "main", b
assert b["title"] == "Draft: feat: GitLab" and b["description"] == "Hello, é → ✓\nsecond line\n", b
assert out == WEB + "/-/merge_requests/9\n", repr(out)
PY
glr ac15n ac15 cr-create -R "$GL_R" --base main --head factory/45-gitlab --title "feat: GitLab" --body-file "$GL/files/body.md"
gl_ok "#45 AC15 — cr-create without --draft: the title as given" ac15n <<'PY'
assert rc == 0, (rc, err)
assert len(writes) == 1 and writes[0][2]["title"] == "feat: GitLab", writes
PY
for cs in "9|Draft: Fix it|Fix it" "10|[Draft]  Fix it|Fix it" "11|(draft) Fix it|Fix it" "12|draft:Fix it|Fix it" "14|DRAFT:   Fix: it|Fix: it"; do
  IFS='|' read -r n t want <<< "$cs"
  glr "ac15r$n" ac15 cr-ready -R "$GL_R" "$n"
  gl_ok "#45 AC15 — cr-ready on '$t': one PUT {\"title\": \"$want\"}" "ac15r$n" <<PY
assert rc == 0, (rc, err)
assert writes == [("PUT", f"projects/{P}/merge_requests/$n", {"title": "$want"})], writes
PY
done
glr ac15r13 ac15 cr-ready -R "$GL_R" 13
gl_ok "#45 AC15 — cr-ready on a merge request that is not a draft: no write, exit 0" ac15r13 <<'PY'
assert rc == 0, (rc, err)
assert writes == [], writes
PY
glr ac15m ac15 cr-merge -R "$GL_R" 9 --method merge
gl_ok "#45 AC15 — cr-merge --method merge: PUT .../merge {should_remove_source_branch: true}, prints web_url" ac15m <<'PY'
assert rc == 0, (rc, err)
assert writes == [("PUT", f"projects/{P}/merge_requests/9/merge", {"should_remove_source_branch": True})], writes
assert out == WEB + "/-/merge_requests/9\n", repr(out)
PY
glr ac15s ac15 cr-merge -R "$GL_R" 9 --method squash
gl_ok "#45 AC15 — cr-merge --method squash adds squash: true" ac15s <<'PY'
assert rc == 0, (rc, err)
assert writes == [("PUT", f"projects/{P}/merge_requests/9/merge", {"should_remove_source_branch": True, "squash": True})], writes
PY
glr ac15rb ac15 cr-merge -R "$GL_R" 9 --method rebase
gl_ok "#45 AC15 — cr-merge --method rebase: PUT .../rebase {}, reads include_rebase_in_progress until false, then merges as merge" ac15rb <<'PY'
assert rc == 0, (rc, err)
assert writes == [("PUT", f"projects/{P}/merge_requests/9/rebase", {}),
                  ("PUT", f"projects/{P}/merge_requests/9/merge", {"should_remove_source_branch": True})], writes
polls = [c for c in reads if c["ep"] == f"projects/{P}/merge_requests/9" and c["qd"].get("include_rebase_in_progress") == "true"]
assert len(polls) >= 2, len(polls)
assert out == WEB + "/-/merge_requests/9\n", repr(out)
PY
glr ac15err ac15 cr-merge -R "$GL_R" 20 --method rebase
gl_ok "#45 AC15 — cr-merge --method rebase with a merge_error: exit 1, no merge" ac15err <<'PY'
assert rc == 1, (rc, err)
assert out == ""
assert all(not e.endswith("/merge") for _, e, _ in writes), writes
PY

# =============================================================================================
# AC16: releases, runs, labels
# =============================================================================================
printf '## v1.2.3\n\nNotes é.\n' > "$GL/files/notes.md"
gl_fx ac16 <<'PY'
R[f"POST projects/{P}/releases"] = ok({"tag_name": "v1.2.3", "name": "v1.2.3", "_links": {"self": WEB + "/-/releases/v1.2.3"}})
pl = lambda s: {"id": 55, "iid": 3, "status": s, "ref": "main", "web_url": WEB + "/-/pipelines/55"}
R[f"GET projects/{P}/pipelines/55"] = [ok(pl("running")), ok(pl("success"))]
R[f"GET projects/{P}/pipelines/56"] = ok(dict(pl("failed"), id=56, web_url=WEB + "/-/pipelines/56"))
R[f"GET projects/{P}/labels?search=factory:gate&include_ancestor_groups=false"] = ok(
    [{"id": 3, "name": "factory:gate-x"}, {"id": 4, "name": "factory:gate"}])
R[f"GET projects/{P}/labels?search=factory:new&include_ancestor_groups=false"] = ok([{"id": 5, "name": "factory:new-ish"}])
R[f"PUT projects/{P}/labels/4"] = ok({"id": 4, "name": "factory:gate"})
R[f"POST projects/{P}/labels"] = ok({"id": 6, "name": "factory:new"})
PY
glr ac16rel ac16 release-create -R "$GL_R" v1.2.3 --notes-file "$GL/files/notes.md"
gl_ok "#45 AC16 — release-create: POST releases {tag_name, name, description}, prints _links.self" ac16rel <<'PY'
assert rc == 0, (rc, err)
assert writes == [("POST", f"projects/{P}/releases", {"tag_name": "v1.2.3", "name": "v1.2.3", "description": "## v1.2.3\n\nNotes é.\n"})], writes
assert out == WEB + "/-/releases/v1.2.3\n", repr(out)
PY
glr ac16run ac16 run-watch -R "$GL_R" 55
gl_ok "#45 AC16 — run-watch reads the pipeline again while running, then prints '<id> <status> <web_url>', exit 0" ac16run <<'PY'
assert rc == 0, (rc, err)
assert out.splitlines()[-1] == f"55 success {WEB}/-/pipelines/55", out
assert sum(1 for c in reads if c["ep"] == f"projects/{P}/pipelines/55") == 2
PY
glr ac16runf ac16 run-watch -R "$GL_R" 56
gl_ok "#45 AC16 — run-watch on a failed pipeline still exits 0 (as gh run watch without --exit-status)" ac16runf <<'PY'
assert rc == 0, (rc, err)
assert out.splitlines()[-1] == f"56 failed {WEB}/-/pipelines/56", out
PY
glr ac16lab ac16 label-create -R "$GL_R" factory:gate --color 5319e7 --description "Checkpoint: the gatekeeper"
gl_ok "#45 AC16 — label-create with an exact-name match: PUT labels/<id> {new_name, color #rrggbb, description}" ac16lab <<'PY'
assert rc == 0, (rc, err)
assert writes == [("PUT", f"projects/{P}/labels/4", {"new_name": "factory:gate", "color": "#5319e7", "description": "Checkpoint: the gatekeeper"})], writes
l = [c for c in reads if c["ep"] == f"projects/{P}/labels"]
assert l and l[0]["qd"].get("search") == "factory:gate" and l[0]["qd"].get("include_ancestor_groups") == "false", [c["q"] for c in l]
PY
glr ac16new ac16 label-create -R "$GL_R" factory:new --color 00ff00 --description ""
gl_ok "#45 AC16 — label-create with no exact-name match: POST labels {name, color #rrggbb, description}" ac16new <<'PY'
assert rc == 0, (rc, err)
assert writes == [("POST", f"projects/{P}/labels", {"name": "factory:new", "color": "#00ff00", "description": ""})], writes
PY

# =============================================================================================
# AC17: GitLab failures
# =============================================================================================
gl_fx ac17 <<'PY'
R[f"GET projects/{P}/issues/7"] = fail("glab: HTTP 500 Internal Server Error (from the fake)")
R[f"GET projects/{P}/issues/8"] = ok([issue(8)])
R[f"GET projects/{P}/issues/9"] = {"raw": "{not json"}
R[f"GET {ISSUES}&per_page=100&page=1"] = ok([issue(500 - k) for k in range(100)])
R[f"GET {ISSUES}&per_page=100&page=2"] = fail()
R[f"GET {ISSUES}&per_page=100&page=3"] = ok([])
R[f"PUT projects/{P}/issues/10"] = fail()
R[f"GET projects/{P}/merge_requests/9"] = ok(mr(9, pipeline={"id": 55, "status": "running"}))
R[f"GET projects/{P}/pipelines/55/jobs?per_page=100&page=1"] = fail()
PY
glr ac17rc ac17 issue-view -R "$GL_R" 7
gl_ok "#45 AC17 — glab exits non-zero: exit 1, nothing on stdout, glab's stderr passed through, one 'forge: issue-view: ' line" ac17rc <<'PY'
failed("issue-view")
assert "glab: HTTP 500 Internal Server Error (from the fake)" in err, err
PY
glr ac17shape ac17 issue-view -R "$GL_R" 8
gl_ok "#45 AC17 — an answer of the wrong JSON shape (a list for an issue): exit 1, one 'forge: issue-view: ' line" ac17shape <<'PY'
failed("issue-view")
PY
glr ac17json ac17 issue-view -R "$GL_R" 9
gl_ok "#45 AC17 — an answer that is not JSON: exit 1, one 'forge: issue-view: ' line" ac17json <<'PY'
failed("issue-view")
PY
glr ac17stop ac17 issue-list -R "$GL_R"
gl_ok "#45 AC17 — page 2 fails: the helper stops at that call (no page 3), nothing on stdout, exit 1" ac17stop <<'PY'
failed("issue-list")
assert [c["qd"].get("page") for c in calls] == ["1", "2"], [c["q"] for c in calls]
PY
glr ac17put ac17 issue-labels -R "$GL_R" 10 --add x
gl_ok "#45 AC17 — a failed write: exit 1, nothing on stdout, one 'forge: issue-labels: ' line" ac17put <<'PY'
failed("issue-labels")
PY
glr ac17checks ac17 cr-checks -R "$GL_R" 9
gl_ok "#45 AC17 — cr-checks with a failed jobs read: exit 1 (not 8), one 'forge: cr-checks: ' line" ac17checks <<'PY'
failed("cr-checks")
PY
rc=0; mkdir -p "$GL/run/ac17nog"; : > "$GL/run/ac17nog/log"
GL_LOG="$GL/run/ac17nog/log" PATH="$GL/nobin" "$GL/nobin/python3" "$GL/home/forge.py" issue-view -R "$GL_R" 7 \
  > "$GL/run/ac17nog/out" 2> "$GL/run/ac17nog/err" < /dev/null || rc=$?
echo "$rc" > "$GL/run/ac17nog/rc"
gl_ok "#45 AC17 — glab cannot be started (not on PATH): exit 1, nothing on stdout, one 'forge: issue-view: ' line" ac17nog <<'PY'
failed("issue-view")
PY
gl_u=0
for v in "issue-body|issue-body -R $GL_R 7 --body-file $GL/files/latin1.md" \
         "comment-create|comment-create -R $GL_R issue 7 --body-file $GL/files/latin1.md" \
         "issue-create|issue-create -R $GL_R --title T --body-file $GL/files/latin1.md" \
         "cr-create|cr-create -R $GL_R --base main --head factory/1-x --title T --body-file $GL/files/latin1.md" \
         "release-create|release-create -R $GL_R v1.2.3 --notes-file $GL/files/latin1.md"; do
  gl_u=$((gl_u + 1)); read -r -a args <<< "${v#*|}"
  glr "ac17utf$gl_u" ac17 "${args[@]}"
  gl_ok "#45 AC17 — ${v%%|*} with a file that is not UTF-8: exit 1, no call" "ac17utf$gl_u" <<'PY'
assert rc == 1, (rc, err)
assert out == ""
no_call()
PY
done

# =============================================================================================
# AC18: grammar of the 4 new verbs
# =============================================================================================
gl_g=0
gl_usage() { # label, args...: in the GitHub home and in the GitLab home
  local label="$1" h f; shift
  for h in ghhome home; do
    gl_g=$((gl_g + 1)); gl "ac18u$gl_g" "$GL/$h" base "$@"
    if [ $h = home ]; then f=GitLab; else f=GitHub; fi
    gl_ok "#45 AC18 — usage error ($label, $f home): exit 2, 'forge: ' then 'usage: forge.py', no call" "ac18u$gl_g" <<'PY'
usage()
PY
  done
}
gl_usage "comment-create without --body-file" comment-create -R o/r issue 7
gl_usage "comment-create kind mr" comment-create -R o/r mr 7 --body-file /x.md
gl_usage "comment-create number 0" comment-create -R o/r issue 0 --body-file /x.md
gl_usage "issue-create without --title" issue-create -R o/r --body-file /x.md
gl_usage "issue-create without --body-file" issue-create -R o/r --title T
gl_usage "issue-create --label 'a b'" issue-create -R o/r --title T --body-file /x.md --label "a b"
gl_usage "cr-close number 0" cr-close -R o/r 0
gl_usage "cr-close without a number" cr-close -R o/r
gl_usage "run-list with an extra argument" run-list -R o/r 9
gl_usage "run-list --branch without a value" run-list -R o/r --branch
python3 - "$GL_FH" > "$GL/doc.txt" 2>/dev/null <<'PY' || true
import ast, sys
print(ast.get_docstring(ast.parse(open(sys.argv[1], encoding="utf-8").read())))
PY
check "#45 AC18 — the docstring lists comment-create, issue-create, cr-close and run-list with their arguments" \
  "grep -qE '^ +comment-create +-R <repo> issue\\|pr <n> --body-file <file>' '$GL/doc.txt' && grep -qE '^ +issue-create +-R <repo> --title <title> --body-file <file> \\[--label <labels>\\]' '$GL/doc.txt' && grep -qE '^ +cr-close +-R <repo> <n>' '$GL/doc.txt' && grep -qE '^ +run-list +-R <repo> \\[--branch <name>\\]' '$GL/doc.txt'"
check "#45 AC18 — the docstring no longer says 'Only GitHub is supported'" "[ -s '$GL/doc.txt' ] && ! grep -q 'Only GitHub is supported' '$GL/doc.txt'"

# =============================================================================================
# AC19: the 4 verbs on GitHub, one gh call each, passed through
# =============================================================================================
printf 'line one\t"quoted"\nunicode: é → ✓\nno newline' > "$GL/gh.out"
printf 'gh warning: something\n' > "$GL/gh.err"
gl_h=0
gl_ghrow() { # label, helper args..., --, gh argv...
  local label="$1"; shift; local -a h=() g=(); local code
  while [ "$1" != -- ]; do h+=("$1"); shift; done; shift; g=("$@")
  gl_h=$((gl_h + 1)); code=$(( (gl_h % 3 == 0) ? 0 : (gl_h % 3 == 1 ? 1 : 8) ))
  GH_OUT="$GL/gh.out" GH_ERR="$GL/gh.err" GH_RC=$code gl "ac19_$gl_h" "$GL/ghhome" base "${h[@]}"
  python3 -c 'import json,sys; print(json.dumps(sys.argv[1:]))' "${g[@]}" > "$GL/run/ac19_$gl_h/want"
  gl_ok "#45 AC19 — GitHub $label: one gh call, exactly '${g[*]}'; stdout, stderr and exit $code passed through" "ac19_$gl_h" <<PY
assert gh == [json.loads(open(os.path.join(run, "want")).read())], gh
assert calls == []
assert open(os.path.join(run, "out"), "rb").read() == open("$GL/gh.out", "rb").read()
assert open(os.path.join(run, "err"), "rb").read() == open("$GL/gh.err", "rb").read()
assert rc == $code, rc
PY
}
gl_ghrow "comment-create issue" comment-create -R o/r issue 7 --body-file /x.md -- issue comment 7 -R o/r --body-file /x.md
gl_ghrow "comment-create pr" comment-create -R o/r pr 9 --body-file /x.md -- pr comment 9 -R o/r --body-file /x.md
gl_ghrow "issue-create" issue-create -R o/r --title "A title" --body-file /x.md -- issue create -R o/r --title "A title" --body-file /x.md
gl_ghrow "issue-create --label a,b" issue-create -R o/r --title T --body-file /x.md --label a,b -- issue create -R o/r --title T --body-file /x.md --label a,b
gl_ghrow "cr-close" cr-close -R o/r 9 -- pr close 9 -R o/r
gl_ghrow "run-list" run-list -R o/r -- run list -R o/r --limit 20 --json databaseId,workflowName,headBranch,status,conclusion,createdAt,url
gl_ghrow "run-list --branch main" run-list -R o/r --branch main -- run list -R o/r --limit 20 --json databaseId,workflowName,headBranch,status,conclusion,createdAt,url --branch main

# =============================================================================================
# AC20: the 4 verbs on GitLab
# =============================================================================================
gl_fx ac20 <<'PY'
R[f"POST projects/{P}/issues/7/notes"] = ok(note(555, "dev", "x"))
R[f"POST projects/{P}/merge_requests/9/notes"] = ok(note(556, "dev", "x", kind="MergeRequest"))
R[f"POST projects/{P}/issues"] = ok(issue(31))
R[f"PUT projects/{P}/merge_requests/9"] = ok(mr(9, state="closed"))
def pl(i, st, name, ref="main"):
    return {"id": i, "iid": i - 100, "project_id": 42, "status": st, "source": "push", "ref": ref, "sha": "abc",
            "name": name, "web_url": f"{WEB}/-/pipelines/{i}", "created_at": f"2026-12-01T10:{i - 100:02d}:00Z",
            "updated_at": T0}
sts = ["running", "canceling", "success", "failed", "canceled", "skipped", "manual", "pending", "created", "waiting_for_resource"]
R[f"GET projects/{P}/pipelines?order_by=id&sort=desc&per_page=20&page=1"] = ok(
    [pl(120 - k, s, None if k == 0 else f"wf {k}") for k, s in enumerate(sts)])
R[f"GET projects/{P}/pipelines?order_by=id&sort=desc&per_page=20&page=1&ref=release"] = ok([pl(130, "success", "deploy", "release")])
PY
glr ac20ci ac20 comment-create -R "$GL_R" issue 7 --body-file "$GL/files/body.md"
gl_ok "#45 AC20 — comment-create issue: POST issues/7/notes {body}, prints <url>/<repo>/-/issues/7#note_<id>" ac20ci <<'PY'
assert rc == 0, (rc, err)
assert writes == [("POST", f"projects/{P}/issues/7/notes", {"body": "Hello, é → ✓\nsecond line\n"})], writes
assert out == WEB + "/-/issues/7#note_555\n", repr(out)
PY
glr ac20cp ac20 comment-create -R "$GL_R" pr 9 --body-file "$GL/files/body.md"
gl_ok "#45 AC20 — comment-create pr: POST merge_requests/9/notes {body}, prints <url>/<repo>/-/merge_requests/9#note_<id>" ac20cp <<'PY'
assert rc == 0, (rc, err)
assert writes == [("POST", f"projects/{P}/merge_requests/9/notes", {"body": "Hello, é → ✓\nsecond line\n"})], writes
assert out == WEB + "/-/merge_requests/9#note_556\n", repr(out)
PY
glr ac20ic ac20 issue-create -R "$GL_R" --title "Opportunity: CSV" --body-file "$GL/files/body.md" --label factory:intake,support
gl_ok "#45 AC20 — issue-create --label: POST issues {title, description, labels 'a,b'}, prints web_url" ac20ic <<'PY'
assert rc == 0, (rc, err)
assert writes == [("POST", f"projects/{P}/issues", {"title": "Opportunity: CSV", "description": "Hello, é → ✓\nsecond line\n", "labels": "factory:intake,support"})], writes
assert out == WEB + "/-/issues/31\n", repr(out)
PY
glr ac20ic2 ac20 issue-create -R "$GL_R" --title T --body-file "$GL/files/body.md"
gl_ok "#45 AC20 — issue-create without --label: no labels key" ac20ic2 <<'PY'
assert rc == 0, (rc, err)
assert writes == [("POST", f"projects/{P}/issues", {"title": "T", "description": "Hello, é → ✓\nsecond line\n"})], writes
PY
glr ac20cc ac20 cr-close -R "$GL_R" 9
gl_ok "#45 AC20 — cr-close: PUT merge_requests/9 {state_event: close}, prints web_url" ac20cc <<'PY'
assert rc == 0, (rc, err)
assert writes == [("PUT", f"projects/{P}/merge_requests/9", {"state_event": "close"})], writes
assert out == WEB + "/-/merge_requests/9\n", repr(out)
PY
glr ac20rl ac20 run-list -R "$GL_R"
gl_ok "#45 AC20 — run-list: one read of pipelines (order_by=id, sort=desc, per_page=20, page=1) and gh's JSON fields with the status mapping" ac20rl <<'PY'
assert rc == 0, (rc, err)
assert len(calls) == 1 and calls[0]["ep"] == f"projects/{P}/pipelines", calls
assert sorted(calls[0]["q"]) == sorted([("order_by", "id"), ("sort", "desc"), ("per_page", "20"), ("page", "1")]), calls[0]["q"]
d = json.loads(out)
want_sc = [("in_progress", ""), ("in_progress", ""), ("completed", "success"), ("completed", "failure"),
           ("completed", "cancelled"), ("completed", "skipped"), ("completed", "action_required"),
           ("queued", ""), ("queued", ""), ("queued", "")]
assert [(x["status"], x["conclusion"]) for x in d] == want_sc, d
assert d[0] == {"databaseId": 120, "workflowName": "", "headBranch": "main", "status": "in_progress", "conclusion": "",
                "createdAt": "2026-12-01T10:20:00Z", "url": WEB + "/-/pipelines/120"}, d[0]
assert d[1]["workflowName"] == "wf 1" and d[1]["databaseId"] == 119, d[1]
PY
glr ac20rlb ac20 run-list -R "$GL_R" --branch release
gl_ok "#45 AC20 — run-list --branch release adds ref=release" ac20rlb <<'PY'
assert rc == 0, (rc, err)
assert len(calls) == 1 and calls[0]["qd"].get("ref") == "release", calls[0]["q"]
assert json.loads(out)[0]["headBranch"] == "release"
PY

# =============================================================================================
# AC2 sweep: every glab call of every GitLab run above
# =============================================================================================
cat > "$GL/sweep.py" <<'PY'
import json, os, sys
root, what = sys.argv[1], sys.argv[2]
runs = [l.strip() for l in open(os.path.join(root, "glruns")) if l.strip()]
n, bad = 0, []
for r in runs:
    d = os.path.join(root, "run", r)
    api = open(os.path.join(d, "api")).read().strip()
    url = api[: -len("/api/v4")]
    host = url[len("https://"):].split("/", 1)[0]
    for l in open(os.path.join(d, "log"), encoding="utf-8"):
        c = json.loads(l); a = c["argv"]; n += 1
        if what == "host":
            if a[:3] != ["api", "--hostname", host] or not a[-1].startswith(api + "/"):
                bad.append((r, a))
            elif len(a) not in (4, 10):
                bad.append((r, a))
        elif what == "writes" and len(a) != 4:
            ok = (len(a) == 10 and a[3] == "--method" and a[4] in ("PUT", "POST") and a[5] == "--header"
                  and a[6] == "Content-Type: application/json" and a[7] == "--input"
                  and isinstance(c.get("input"), dict) and not os.path.exists(a[8]))
            if not ok:
                bad.append((r, a))
    if what == "gh" and os.path.getsize(os.path.join(d, "ghlog")):
        bad.append((r, "gh called"))
for b in bad[:5]:
    print(b)
sys.exit(1 if bad or n < 100 else 0)
PY
check "#45 AC2 — every glab call of every GitLab run in this file is 'glab api --hostname <H> <API>/<endpoint>' or a write (at least 100 calls)" "python3 '$GL/sweep.py' '$GL' host"
check "#45 AC2 — every write is --method PUT|POST --header 'Content-Type: application/json' --input <file>, a JSON object removed afterwards" "python3 '$GL/sweep.py' '$GL' writes"
check "#45 AC2 — gh is never called in a GitLab home" "python3 '$GL/sweep.py' '$GL' gh"

# =============================================================================================
# AC21: the instructions use the verbs; no direct gh nor glab
# =============================================================================================
cat > "$GL/soul.py" <<'PY'
import pathlib, re, sys
out, what = pathlib.Path(sys.argv[1]), sys.argv[2]
SHARED = "## Rules shared by the whole squad"
VERBS = ("comment-create", "issue-create", "cr-close", "run-list")
def soul(bot):
    return (out / "bots" / bot / "SOUL.md").read_text(encoding="utf-8")
def item(text, start, stop):
    """From the line starting `start` up to (not including) the next line starting `stop`."""
    lines = text.split("\n")
    a = next(i for i, l in enumerate(lines) if l.startswith(start))
    b = next((i for i in range(a + 1, len(lines)) if lines[i].startswith(stop)), len(lines))
    return "\n".join(lines[a:b])
def bullet(text, phrase):
    """The bullet line holding phrase, with its more indented continuation lines."""
    lines = text.split("\n")
    a = next(i for i, l in enumerate(lines) if phrase in l)
    ind = len(lines[a]) - len(lines[a].lstrip())
    b = a + 1
    while b < len(lines) and lines[b].strip() and len(lines[b]) - len(lines[b].lstrip()) > ind:
        b += 1
    return "\n".join(lines[a:b])
bots = sorted(p.parent.name for p in out.glob("bots/*/SOUL.md"))
assert len(bots) == 10, bots
cli = sys.argv[3] if len(sys.argv) > 3 else "gh"
if what == "tools":
    for bot in bots:
        if bot == "foreman":
            continue
        sh = soul(bot).split(SHARED, 1)[1]
        t = [l for l in sh.split("\n") if l.startswith("- Tools:")]
        assert len(t) == 1, (bot, t)
        t = t[0]
        for v in VERBS:
            assert v in t, (bot, v)
        assert re.search(r"\bnever\b", t, re.I), (bot, "never")
        assert re.search(rf"(?<![\w-]){cli}(?![\w-])", t) and "API" in t, (bot, cli)
        assert "still use `gh` directly" not in t and "still use" not in t, bot
elif what == "discovery":
    assert "issue-create" in item(soul("discovery"), "4. ", "5. ")
elif what == "gatekeeper":
    b = bullet(soul("gatekeeper"), "`human:no-go`:")
    assert "comment-create" in b and "cr-close" in b, b
elif what == "release":
    assert "run-list" in item(soul("release"), "5. ", "6. ")
else:
    raise SystemExit(what)
PY
check "#45 AC21 — every rendered SOUL but the foreman's: the Tools line names the 4 verbs, says never gh or the API directly, no 'still use \`gh\` directly'" "python3 '$GL/soul.py' '$TMP/out' tools"
check "#45 AC21 — discovery's step 4 names issue-create" "python3 '$GL/soul.py' '$TMP/out' discovery"
check "#45 AC21 — gatekeeper's human:no-go item (close the linked PR) names comment-create and cr-close" "python3 '$GL/soul.py' '$TMP/out' gatekeeper"
check "#45 AC21 — release's step 5 names run-list to find the run id" "python3 '$GL/soul.py' '$TMP/out' release"
check "#45 AC21 — rendered for GitLab: the Tools line names the 4 verbs and never \`glab\` or the API directly" "python3 '$GL/soul.py' '$GL/o4' tools glab"
cat > "$GL/scan.py" <<'PY'
import re, sys
cli = sys.argv[1]
PAT = re.compile(rf"""(?<![\w.-]){cli} [a-z]|"{cli}"|'{cli}'""")
hits = [f"{p}:{n}: {l.rstrip()}" for p in sys.argv[2:]
        for n, l in enumerate(open(p, encoding="utf-8"), 1) if PAT.search(l)]
print("\n".join(hits))
sys.exit(1 if hits else 0)
PY
gl_scan_files() { # the #33 AC9 file list, without forge_gitlab.py, and the GitHub and GitLab renders
  find "$KIT/squad" -type f \( -name '*.md' -o -name '*.yaml' -o -name '*.sh' -o -name '*.py' \) ! -path "$KIT/squad/forge_gitlab.py" | sort
  for o in "$TMP/out" "$GL/o4"; do
    printf '%s\n' "$o"/bots/*/SOUL.md "$o/automations.yaml" "$o/labels.yaml" "$o/FLOW.md"
  done
}
gl_scan() { local -a f; mapfile -t f < <(gl_scan_files); python3 "$GL/scan.py" "$1" "${f[@]}"; }
gl_scan_gh() { local -a f; mapfile -t f < <(gl_scan_files | grep -vE '/squad/(forge|comments|deps|owner)\.py$'); python3 "$GL/scan.py" gh "${f[@]}"; }
check "#45 AC21 — no direct glab in squad/ (but forge_gitlab.py) nor in the GitHub and GitLab renders" "[ -d '$GL/o4/bots' ] && gl_scan glab"
check "#45 AC21 — #33 AC9 also holds for the GitLab render: no direct gh" "[ -d '$GL/o4/bots' ] && gl_scan_gh"
printf 'Then run glab api projects.\n' > "$GL/scan-bad.md"; printf '%s\n' 'never `glab` or the API directly' > "$GL/scan-ok.md"
check "#45 AC21 — control: the glab scan fails on 'Then run glab api projects.' and passes on 'never \`glab\`'" "! python3 '$GL/scan.py' glab '$GL/scan-bad.md' && python3 '$GL/scan.py' glab '$GL/scan-ok.md'"

# =============================================================================================
# AC22: forge-neutral wording, rendered for GitLab
# =============================================================================================
GL_BOARD="It reads GitHub with this server's \`gh\`, the squad's own account."
# The example's own free text (release.deploy says "publishes the site on GitHub Pages") is the
# user's data and reaches the release SOUL through {{deploy}}: it is set to neutral text here, so
# the "GitHub" check below covers the kit's wording only. A check makes sure no user value left
# in the profile names GitHub.
gl_profile "$GL/p22" 'd["repo"] = "grp/sub/proj"; d["forge"] = {"type": "gitlab", "url": "https://git.example.com:8443/gitlab"}; d["owner_language"] = "German"; d["release"]["deploy"] = "Pushing a vX.Y.Z tag runs the deploy pipeline, which publishes the site.\n"'
gl_r22=0; python3 "$KIT/squad/render.py" --project "$GL/p22" --out "$GL/o22" > /dev/null 2> "$GL/run/r22.err" || gl_r22=$?
cat > "$GL/neutral.py" <<'PY'
import pathlib, sys
out, what, board = pathlib.Path(sys.argv[1]), sys.argv[2], sys.argv[3]
souls = sorted(out.glob("bots/*/SOUL.md"))
assert len(souls) == 10, souls
txt = {p.parent.name: p.read_text(encoding="utf-8") for p in souls}
SHARED = "## Rules shared by the whole squad"
if what == "github":
    bad = [(b, l) for b, t in txt.items() for l in t.split("\n") if "GitHub" in l and board not in l]
    assert not bad, bad[:3]
    assert board in txt["foreman"], "the foreman's web board line is gone"
elif what == "repo-url":
    assert not any("github.com/grp/sub/proj" in t for t in txt.values())
elif what == "assoc":
    assert not any("COLLABORATOR" in t for t in txt.values())
elif what == "roles":
    for b, t in txt.items():
        if b == "foreman":
            continue
        sh = t.split(SHARED, 1)[1]
        assert "DEVELOPER" in sh and "MAINTAINER" in sh and "OWNER" in sh, b
        assert "group" in sh, (b, "inherited from a group")
elif what == "terms":
    for b, t in txt.items():
        if b == "foreman":
            continue
        assert "merge request" in t and "iid" in t, b
elif what == "issue-url":
    for b in ("release", "gatekeeper"):
        assert "https://git.example.com:8443/gitlab/grp/sub/proj/-/issues/" in txt[b], b
elif what == "language":
    assert any("on GitLab" in t for t in txt.values()), "language_rule / owner_language_rule"
elif what == "placeholders":
    assert not any("{{" in t for t in txt.values())
else:
    raise SystemExit(what)
PY
gl_n() { [ "$gl_r22" = 0 ] && python3 "$GL/neutral.py" "$GL/o22" "$1" "$GL_BOARD"; }
check "#45 AC22 — GitLab render (owner_language set apart): render succeeds, no placeholder left" "gl_n placeholders"
check "#45 AC22 — the GitLab test profile holds no user text naming GitHub (release.deploy set to neutral text)" "! grep -q GitHub '$GL/p22/.factory/project.yaml'"
check "#45 AC22 — GitLab render: no SOUL line contains GitHub but the foreman's web board line, which stays" "gl_n github"
check "#45 AC22 — GitLab render: no SOUL contains github.com/<repo>" "gl_n repo-url"
check "#45 AC22 — GitLab render: no SOUL names COLLABORATOR" "gl_n assoc"
check "#45 AC22 — GitLab render: the trust sentence names DEVELOPER, MAINTAINER and OWNER, direct or inherited from a group" "gl_n roles"
check "#45 AC22 — GitLab render: forge_terms says a PR is a merge request and an issue number is its iid" "gl_n terms"
check "#45 AC22 — GitLab render: release and gatekeeper link topics as <url>/<repo>/-/issues/" "gl_n issue-url"
check "#45 AC22 — GitLab render: language_rule and owner_language_rule say GitLab" "gl_n language"
check "#45 AC22 — control: the GitHub render fails the GitLab wording check" "! python3 '$GL/neutral.py' '$TMP/out' github '$GL_BOARD' || ! python3 '$GL/neutral.py' '$TMP/out' assoc '$GL_BOARD'"

# =============================================================================================
# AC23: GitHub byte-identical to the frozen render (tests/fixtures/45-github-render.*)
# =============================================================================================
# #67 (specs/67-split-large-topics.md, criterion 27) changes this block on purpose: labels.yaml
# and policy.yaml of both frozen trees are refreshed from the #67 render (the factory:split label,
# the criterion 19 policy comment), so the "bytes" check stays byte for byte; the "files" check
# allows split.py (a byte copy of squad/split.py, mode 0755) next to forge_gitlab.py; and the
# po, gatekeeper and release SOUL checks also allow #67's own lines, listed in
# tests/fixtures/67-soul-delta.<base>/<bot>.added and <bot>.removed (one SOUL line per line,
# made from the diff between the #45 frozen SOUL and the #67 render). The frozen SOULs of #45
# are not refreshed.
GL_FX="$KIT/tests/fixtures"
gl_render() { # case, example|template: as ai_render in tests/automation_interval.sh
  local d="$GL/r23/$1"; rm -rf "$d"; mkdir -p "$d/ld"
  case "$2" in template) cp -R "$KIT/templates/.factory" "$d/ld/" ;; *) cp -R "$KIT/examples/la-douloureuse/.factory" "$d/ld/" ;; esac
  (cd "$d" && HOME="$d/home" python3 "$KIT/squad/render.py" --project ld --out squad \
      --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad) > /dev/null 2>&1
}
cat > "$GL/cmp23.py" <<'PY'
import difflib, os, sys
frozen, new, what = sys.argv[1], sys.argv[2], sys.argv[3]
delta = sys.argv[4] if len(sys.argv) > 4 else None   # tests/fixtures/67-soul-delta.<base> (#67)
VERBS = ("comment-create", "issue-create", "cr-close", "run-list")
def delta_lines(bot, ext):
    t = open(os.path.join(delta, f"{bot}.{ext}"), encoding="utf-8").read()
    if t.endswith("\n"):
        t = t[:-1]
    return t.split("\n") if t else []
def tree(root):
    r = set()
    for d, _, fs in os.walk(root):
        for f in fs:
            r.add(os.path.relpath(os.path.join(d, f), root))
    return r
F, N = tree(frozen), tree(new) - {"project.yaml"}
def lines(p):
    return open(p, encoding="utf-8").read().split("\n")
def expected(bot, flines):
    """The frozen lines criterion 21 replaces, found by their text."""
    rules = [lambda l: l.startswith("- Tools: the squad's forge helper,") and "actions it has no verb for, such as posting a comment, opening an issue, closing a PR or listing runs, still use `gh` directly, as today" in l]
    if bot == "discovery":
        rules.append(lambda l: l.startswith("4. For each confirmed group, open") and "opportunity issue labelled" in l)
    if bot == "gatekeeper":
        rules.append(lambda l: "comment the decision, remove" in l and "Close the linked PR too, with a comment." in l)
    if bot == "release":
        rules.append(lambda l: l.startswith("   If a deploy workflow runs, follow it") and "run-watch -R" in l and "then check that" in l)
    want = []
    for rule in rules:
        m = [l for l in flines if rule(l)]
        assert len(m) == 1, (bot, "the frozen SOUL must hold the line once", len(m))
        want.append(m[0])
    return sorted(want)
if what == "files":
    assert not F - N, ("missing from the render", sorted(F - N))
    assert N - F <= {"forge_gitlab.py", "split.py"}, ("not in the frozen tree", sorted(N - F))
    assert "forge_gitlab.py" in N
elif what == "bytes":
    for f in sorted(F):
        if f == "forge.py" or (f.startswith("bots/") and f.endswith("/SOUL.md")):
            continue
        assert open(os.path.join(frozen, f), "rb").read() == open(os.path.join(new, f), "rb").read(), f
    for f in sorted(N):
        if f.endswith(".py"):
            assert oct(os.stat(os.path.join(new, f)).st_mode & 0o777) == "0o755", f
elif what == "foreman":
    assert open(os.path.join(frozen, "bots/foreman/SOUL.md"), "rb").read() == open(os.path.join(new, "bots/foreman/SOUL.md"), "rb").read()
elif what.startswith("soul:"):
    bot = what.split(":", 1)[1]
    fl, nl = lines(os.path.join(frozen, f"bots/{bot}/SOUL.md")), lines(os.path.join(new, f"bots/{bot}/SOUL.md"))
    removed, added = [], []
    for op, a1, a2, b1, b2 in difflib.SequenceMatcher(None, fl, nl, autojunk=False).get_opcodes():
        if op in ("replace", "delete"):
            removed += fl[a1:a2]
        if op in ("replace", "insert"):
            added += nl[b1:b2]
    if bot in ("po", "gatekeeper", "release"):   # #67 criterion 27 (c)
        add67, rem67 = delta_lines(bot, "added"), delta_lines(bot, "removed")
        assert sorted(removed) == sorted(expected(bot, fl) + rem67), ("removed", removed)
        bad = [l for l in added if not any(v in l for v in VERBS) and l not in add67]
        assert not bad, ("added lines naming none of the 4 verbs and not in the #67 delta", bad)
        stale = [l for l in add67 if l not in added]
        assert not stale, ("stale #67 .added lines", stale)
    else:
        assert sorted(removed) == expected(bot, fl), ("removed", removed)
        bad = [l for l in added if not any(v in l for v in VERBS)]
        assert not bad, ("added lines naming none of the 4 verbs", bad)
else:
    raise SystemExit(what)
PY
check "#45 AC23 — the frozen GitHub renders are committed under tests/fixtures (example and template, no project.yaml)" \
  "[ -f '$GL_FX/45-github-render.example/bots/dev/SOUL.md' ] && [ -f '$GL_FX/45-github-render.template/forge.json' ] && [ ! -e '$GL_FX/45-github-render.example/project.yaml' ]"
for base in example template; do
  gl_render "$base" "$base"
  fz="$GL_FX/45-github-render.$base"; nw="$GL/r23/$base/squad"
  check "#45 AC23 — $base render: the same files as the frozen render, plus forge_gitlab.py and (#67) split.py only" "python3 '$GL/cmp23.py' '$fz' '$nw' files"
  check "#67 AC27 — #45 AC23, $base render: split.py is a byte copy of squad/split.py, mode 0755" \
    "cmp -s '$KIT/squad/split.py' '$nw/split.py' && [ \"\$(stat -c %a '$nw/split.py')\" = 755 ]"
  check "#45 AC23 — $base render: every file but forge.py and the SOULs is byte-identical; the .py files have mode 0755" "python3 '$GL/cmp23.py' '$fz' '$nw' bytes"
  check "#45 AC23 — $base render: the foreman's SOUL (no COMMON.md) does not differ" "python3 '$GL/cmp23.py' '$fz' '$nw' foreman"
  for bot in dev discovery gatekeeper po release review spec spec-review tests; do
    case "$bot" in
      po | gatekeeper | release)
        check "#45 AC23 — $base render, $bot SOUL: only the criterion 21 lines and #67's .removed lines removed, every added line names a new verb or is a #67 .added line, no stale .added line" \
          "python3 '$GL/cmp23.py' '$fz' '$nw' soul:$bot '$GL_FX/67-soul-delta.$base'" ;;
      *) check "#45 AC23 — $base render, $bot SOUL: only the criterion 21 lines removed, every added line names a new verb" "python3 '$GL/cmp23.py' '$fz' '$nw' soul:$bot" ;;
    esac
  done
done
check "#45 AC23 — squad/comments.py and squad/deps.py are byte-identical to the frozen copies" \
  "cmp -s '$KIT/squad/comments.py' '$GL_FX/45-github-render.example/comments.py' && cmp -s '$KIT/squad/deps.py' '$GL_FX/45-github-render.example/deps.py'"

# =============================================================================================
# AC24: GitLab code is loaded only for GitLab
# =============================================================================================
gl_home "$GL/h24a" "$GL_GHJSON" no
gl_home "$GL/h24b" "$GL_GHJSON" exit99
gl_home "$GL/h24none" - no
gl_home "$GL/h24none99" - exit99
gl_home "$GL/h24gl" "$GL_JSON" no
gl_home "$GL/h24gl99" "$GL_JSON" exit99
gl_home "$GL/h24type99" '{"type": "forgejo", "url": "https://gitlab.com"}' exit99
gl_same24() { # a b: same out, err, rc and gh log; no glab call; b did not exit 99
  local x; for x in out err rc ghlog; do cmp -s "$GL/run/$1/$x" "$GL/run/$2/$x" || return 1; done
  [ ! -s "$GL/run/$1/log" ] && [ "$(cat "$GL/run/$2/rc")" != 99 ]
}
gl_v=0
for v in "issue-view -R o/r 7" "issue-next -R o/r --with a --without b" "cr-merge -R o/r 9 --method squash" \
         "issue-claim -R o/r 7 --with a --lock factory:in-progress" "comment-create -R o/r issue 7 --body-file /x.md" "cr-diff -R o/r/x 9"; do
  gl_v=$((gl_v + 1)); read -r -a args <<< "$v"
  printf '{"state": "OPEN", "labels": [{"name": "a"}]}' > "$GL/gh24.out"
  GH_OUT="$GL/gh24.out" gl "ac24a$gl_v" "$GL/h24a" base "${args[@]}"
  GH_OUT="$GL/gh24.out" gl "ac24b$gl_v" "$GL/h24b" base "${args[@]}"
  check "#45 AC24 — GitHub home without forge_gitlab.py and with one that exits 99 on import: '${args[0]}' behaves the same (stdout, stderr, exit code, gh calls), no glab" \
    "gl_same24 ac24a$gl_v ac24b$gl_v"
done
gl ac24view "$GL/h24a" base issue-view -R o/r 7
gl_ok "#45 AC24 — GitHub home without forge_gitlab.py: issue-view makes today's gh call" ac24view <<'PY'
assert gh == [["issue", "view", "7", "-R", "o/r", "--json", "number,title,body,author,labels,state"]], gh
PY
gl ac24n "$GL/h24none" base issue-view -R o/r 7
gl ac24n99 "$GL/h24none99" base issue-view -R o/r 7
check "#45 AC24 — no forge.json: exit 3 whether forge_gitlab.py is absent or exits 99 on import" \
  "[ \"\$(cat '$GL/run/ac24n/rc')\" = 3 ] && [ \"\$(cat '$GL/run/ac24n99/rc')\" = 3 ] && [ ! -s '$GL/run/ac24n/ghlog' ]"
gl ac24gl "$GL/h24gl" base issue-view -R grp/proj 7
gl_ok "#45 AC24 — GitLab forge.json, no forge_gitlab.py: exit 3, empty stdout, exactly one 'forge: ' line naming forge_gitlab.py, no call" ac24gl <<'PY'
assert rc == 3, (rc, err)
assert out == ""
no_call()
l = err.splitlines()
assert len(l) == 1 and l[0].startswith("forge: ") and "forge_gitlab.py" in l[0], err
PY
gl ac24gl99 "$GL/h24gl99" base issue-view -R grp/proj 7
gl_ok "#45 AC24 — control: a GitLab home whose forge_gitlab.py exits 99 on import exits 99 (the module is imported)" ac24gl99 <<'PY'
assert rc == 99, (rc, err)
no_call()
PY
gl ac24type "$GL/h24type99" base issue-view -R o/r 7
gl_ok "#45 AC24 — an unknown type with a forge_gitlab.py that exits 99: exit 3 listing 'github, gitlab', nothing imported" ac24type <<'PY'
assert rc == 3, (rc, err)
assert "github, gitlab" in err, err
no_call()
PY
