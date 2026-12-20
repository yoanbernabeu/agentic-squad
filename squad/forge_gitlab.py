#!/usr/bin/env python3
"""The GitLab backend of forge.py: every verb through `glab api`, with GitHub's output shapes.

forge.py loads this file (from its own folder) only when forge.json says {"type": "gitlab", "url": ...},
after it has checked the arguments and the config. It is not run on its own.

Every GitLab call is one of:
    glab api --hostname <host[:port]> <url>/api/v4/<endpoint>[?<query>]                (a read)
    glab api --hostname <host[:port]> --method PUT|POST --header 'Content-Type: application/json'
             --input <file> <url>/api/v4/<endpoint>                                      (a write)
with a full URL, so glab's default host is never used. The helper paginates itself
(per_page=100&page=1, 2, ... until a page holds fewer than 100 items, at most 100 pages), filters
and shapes the answers in Python. Numbers are iids, never global ids.

Trust (comments and issue-deps): a note counts only when its author is a member of the project
with an access level of 30 (Developer) or more, direct or inherited from a group
(projects/<P>/members/all?user_ids[]=<id>). An issue description counts for issue-deps only when
its author and every editor seen in its "changed the description" system notes are trusted.

Failures: a glab call that fails, cannot be started or answers an unexpected shape stops the verb:
nothing on stdout, glab's stderr passed through, one `forge: <verb>: ` line, exit 1.
"""
import json
import os
import re
import subprocess
import sys
import tempfile
import time
import urllib.parse

from deps import numbers, parse as parse_deps  # noqa: F401  (the Depends on parser is deps.py's own)

CLI = "glab"   # the forge's command line tool, also named in the rendered instructions
PER_PAGE = 100
MAX_PAGES = 100
TRUSTED_LEVEL = 30
DRAFT = re.compile(r"(?:draft:|\[draft\]|\(draft\))\s*", re.I)
RUN_ACTIVE = ("created", "waiting_for_resource", "preparing", "pending", "running", "scheduled", "canceling")
RUN_STATES = {
    "running": ("in_progress", ""), "canceling": ("in_progress", ""),
    "success": ("completed", "success"), "failed": ("completed", "failure"),
    "canceled": ("completed", "cancelled"), "skipped": ("completed", "skipped"),
    "manual": ("completed", "action_required"),
}
ISSUE_STATES = {"opened": "OPEN", "closed": "CLOSED"}
MR_STATES = {"opened": "OPEN", "locked": "OPEN", "closed": "CLOSED", "merged": "MERGED"}
NOT_PLANNED = "factory:not-planned"
OWNER_TOPIC = "owner:topic"


class Fail(Exception):
    """A GitLab verb stops: one `forge: <verb>: <message>` line, exit 1."""


def is_int(value):
    return isinstance(value, int) and not isinstance(value, bool)


def obj(value, what):
    if not isinstance(value, dict):
        raise Fail(f"unexpected answer: {what} is not a JSON object")
    return value


def objects(value, what):
    if not isinstance(value, list) or not all(isinstance(x, dict) for x in value):
        raise Fail(f"unexpected answer: {what} is not a JSON array of objects")
    return value


def string(value, what, null=False):
    if value is None and null:
        return ""
    if not isinstance(value, str):
        raise Fail(f"unexpected answer: {what} is not a string")
    return value


def iid(item, what):
    value = item.get("iid")
    if not is_int(value):
        raise Fail(f"unexpected answer: {what} has no iid")
    return value


def label_names(item, what):
    value = item.get("labels")
    if not isinstance(value, list) or not all(isinstance(x, str) for x in value):
        raise Fail(f"unexpected answer: the labels of {what} are not a list of names")
    return value


def read_text(path):
    """A body or notes file, as UTF-8. Read before any call."""
    try:
        with open(path, "rb") as f:
            raw = f.read()
    except OSError as e:
        raise Fail(f"cannot read {path}: {e.strerror or type(e).__name__}") from None
    try:
        return raw.decode("utf-8")
    except UnicodeDecodeError:
        raise Fail(f"{path} is not UTF-8") from None


def emit(text):
    sys.stdout.buffer.write(text.encode("utf-8"))
    sys.stdout.flush()


def dumps(value):
    return json.dumps(value, ensure_ascii=False) + "\n"


class GitLab:
    """One GitLab instance: https://<host>[:<port>][/<path>], already checked by forge.py."""

    def __init__(self, url, claim_lock, not_free):
        self.url = url
        self.host = urllib.parse.urlsplit(url).netloc
        self.api = url + "/api/v4"
        self.claim_lock = claim_lock
        self.not_free = not_free
        self.members = {}

    # --- Calls --------------------------------------------------------------------------------

    def full(self, endpoint, query=()):
        q = urllib.parse.urlencode(list(query), safe=",:[]", quote_via=urllib.parse.quote)
        return f"{self.api}/{endpoint}" + (f"?{q}" if q else "")

    def glab(self, argv):
        try:
            proc = subprocess.run([CLI] + argv, check=False, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE)
        except OSError as e:
            raise Fail(f"could not run glab: {e.strerror or type(e).__name__}") from None
        if proc.returncode != 0:
            raise Fail(f"glab exited with code {proc.returncode} on {argv[-1]}")
        try:
            return json.loads(proc.stdout.decode("utf-8"))
        except (UnicodeDecodeError, ValueError):
            raise Fail(f"unexpected answer: not JSON from {argv[-1]}") from None

    def get(self, endpoint, query=()):
        return self.glab(["api", "--hostname", self.host, self.full(endpoint, query)])

    def write(self, method, endpoint, body):
        fd, path = tempfile.mkstemp(prefix="forge-gitlab-", suffix=".json")
        try:
            with os.fdopen(fd, "w", encoding="utf-8") as f:
                json.dump(body, f, ensure_ascii=False)
            return self.glab(["api", "--hostname", self.host, "--method", method,
                              "--header", "Content-Type: application/json", "--input", path,
                              self.full(endpoint)])
        finally:
            try:
                os.unlink(path)
            except OSError:
                pass

    def pages(self, endpoint, query=()):
        """Every item of a list read, page after page (a generator: it stops where the caller stops)."""
        for page in range(1, MAX_PAGES + 2):
            items = objects(self.get(endpoint, list(query) + [("per_page", PER_PAGE), ("page", page)]), endpoint)
            if page > MAX_PAGES and items:
                raise Fail("too many pages")
            yield from items
            if len(items) < PER_PAGE:
                return

    def project(self, repo):
        return "projects/" + urllib.parse.quote(repo, safe="")

    # --- Shapes -------------------------------------------------------------------------------

    def author(self, item, what):
        a = obj(item.get("author"), f"the author of {what}")
        return {"login": string(a.get("username"), "a username"), "name": string(a.get("name"), "a name", null=True)}

    def issue_shape(self, item, states, what):
        state = item.get("state")
        if state not in states:
            raise Fail(f"unexpected answer: {what} has the state {state!r}")
        return {
            "number": iid(item, what),
            "title": string(item.get("title"), "a title"),
            "body": string(item.get("description"), "a description", null=True),
            "author": self.author(item, what),
            "labels": [{"name": n} for n in label_names(item, what)],
            "state": states[state],
        }

    def web_url(self, item, what):
        return string(obj(item, what).get("web_url"), f"the web_url of {what}") + "\n"

    # --- Trust --------------------------------------------------------------------------------

    def level(self, P, user):
        """The access level of a note's or an issue's author, 0 when not a trusted shape."""
        if not isinstance(user, dict) or not is_int(user.get("id")):
            return 0
        uid = user["id"]
        if uid not in self.members:
            answer = objects(self.get(f"{P}/members/all", [("user_ids[]", uid)]), "a members answer")
            found = 0
            for m in answer:
                if m.get("id") == uid and is_int(m.get("id")) and is_int(m.get("access_level")):
                    found = max(found, m["access_level"])
            self.members[uid] = found
        return self.members[uid]

    def trusted(self, P, user):
        return self.level(P, user) >= TRUSTED_LEVEL

    @staticmethod
    def role(level):
        return "OWNER" if level >= 50 else "MAINTAINER" if level >= 40 else "DEVELOPER"

    def notes(self, P, kind, n):
        ep = f"{P}/{'issues' if kind == 'issue' else 'merge_requests'}/{n}/notes"
        return list(self.pages(ep, [("sort", "asc"), ("order_by", "created_at")]))

    # --- Verbs --------------------------------------------------------------------------------

    def run(self, verb, repo, a):
        try:
            return getattr(self, "do_" + verb.replace("-", "_"))(repo, self.project(repo), a)
        except Fail as e:
            sys.stdout.flush()
            sys.stderr.write(f"forge: {verb}: {e}\n")
            return 1

    def open_issues(self, P):
        return self.pages(f"{P}/issues", [("state", "opened"), ("order_by", "created_at"), ("sort", "desc")])

    def do_issue_next(self, repo, P, a):
        for item in self.open_issues(P):
            names = label_names(item, "an issue")
            if any(x in names for x in a["--with"]) and not any(x in names for x in a["--without"]):
                emit(f"{iid(item, 'an issue')}\n")
                return 0
        return 0

    def do_issue_count(self, repo, P, a):
        count = 0
        for item in self.open_issues(P):
            names = label_names(item, "an issue")
            if (all(x in names for x in a["--with"]) and any(x in names for x in a["--any"])
                    and not any(x in names for x in a.get("--without", []))):
                count += 1
        emit(f"{count}\n")
        return 0

    def do_issue_list(self, repo, P, a):
        out = [{"number": iid(i, "an issue"), "labels": [{"name": n} for n in label_names(i, "an issue")],
                "body": string(i.get("description"), "a description", null=True)} for i in self.open_issues(P)]
        emit(dumps(out))
        return 0

    def do_issue_search(self, repo, P, a):
        query = [("state", "opened"), ("labels", ",".join(a["--label"]))]
        if "--search" in a:
            query.append(("search", a["--search"]))
        query += [("order_by", "created_at"), ("sort", "desc"), ("per_page", 30), ("page", 1)]
        lines = []
        for i in objects(self.get(f"{P}/issues", query), "the issues"):
            lines.append(f"{iid(i, 'an issue')}\tOPEN\t{string(i.get('title'), 'a title')}\t"
                         f"{', '.join(label_names(i, 'an issue'))}\t{string(i.get('updated_at'), 'updated_at')}\n")
        emit("".join(lines))
        return 0

    def do_issue_view(self, repo, P, a):
        item = obj(self.get(f"{P}/issues/{a['n']}"), "the issue")
        emit(dumps(self.issue_shape(item, ISSUE_STATES, "the issue")))
        return 0

    def do_cr_view(self, repo, P, a):
        item = obj(self.get(f"{P}/merge_requests/{a['n']}"), "the merge request")
        out = self.issue_shape(item, MR_STATES, "the merge request")
        out["headRefName"] = string(item.get("source_branch"), "source_branch")
        if not isinstance(item.get("draft"), bool):
            raise Fail("unexpected answer: draft is not a boolean")
        out["isDraft"] = item["draft"]
        emit(dumps(out))
        return 0

    def do_issue_deps(self, repo, P, a):
        n = a["n"]
        found = objects(self.get(f"{P}/issues", [("iids[]", n)]), "the issue")
        if not found:
            raise Fail(f"#{n} not found")
        topic = found[0]
        body = string(topic.get("description"), "a description", null=True)
        notes = self.notes(P, "issue", n)
        texts, body_trusted = [], self.trusted(P, topic.get("author"))
        for note in notes:
            if note.get("system") is True:
                if string(note.get("body"), "a note body", null=True).startswith("changed the description"):
                    if not self.trusted(P, note.get("author")):
                        body_trusted = False
                continue
            if self.trusted(P, note.get("author")):
                texts.append(string(note.get("body"), "a note body", null=True))
        lines = []
        for m in parse_deps(body, body_trusted, texts):
            if str(m) == n:
                continue
            dep = objects(self.get(f"{P}/issues", [("iids[]", m)]), f"issue #{m}")
            if not dep:
                lines.append(f"#{m} not-found\n")
                continue
            state = dep[0].get("state")
            if state == "opened":
                lines.append(f"#{m} open\n")
            elif state == "closed":
                done = "not-planned" if NOT_PLANNED in label_names(dep[0], f"issue #{m}") else "completed"
                lines.append(f"#{m} {done}\n")
            else:
                raise Fail(f"unexpected answer: issue #{m} has the state {state!r}")
        emit("".join(lines))
        return 0

    def do_comments(self, repo, P, a):
        kind, n = a["kind"], a["n"]
        web = f"{self.url}/{repo}/-/{'issues' if kind == 'issue' else 'merge_requests'}/{n}#note_"
        blocks = []
        for note in self.notes(P, kind, n):
            if note.get("system") is True:
                continue
            level = self.level(P, note.get("author"))
            if level < TRUSTED_LEVEL:
                continue
            user = note["author"]
            login = string(user.get("username"), "a username")
            created = string(note.get("created_at"), "created_at")
            updated = note.get("updated_at")
            edited = f", edited {updated}" if isinstance(updated, str) and updated and updated != created else ""
            nid = note.get("id")
            if not is_int(nid):
                raise Fail("unexpected answer: a note has no id")
            if note.get("type") == "DiffNote":
                pos = note.get("position") if isinstance(note.get("position"), dict) else {}
                if pos.get("new_line") is not None:
                    where = f"{pos.get('new_path')}:{pos['new_line']}"
                elif pos.get("old_line") is not None:
                    where = f"{pos.get('old_path')}:{pos['old_line']}"
                else:
                    where = f"{pos.get('new_path') or pos.get('old_path')}:?"
                head, order, extra = "inline", 2, f" on {where}{edited}"
            else:
                head, order, extra = "comment", 0, edited
            body = string(note.get("body"), "a note body", null=True).replace("\r\n", "\n")
            text = f"--- {head} {nid} by @{login} ({self.role(level)}) at {created}{extra}\n{web}{nid}\n{body}\n\n"
            blocks.append(((created, order, nid), text))
        blocks.sort(key=lambda b: b[0])
        emit("".join(b[1] for b in blocks) or "No comments from trusted authors.\n")
        return 0

    def do_issue_owner_topic(self, repo, P, a):
        """`yes` only when the project is in one person's namespace, #n is an open issue that person
        opened, it carries owner:topic and its last `add` label event names that person; else `no`."""
        n = a["n"]
        project = obj(self.get(P), "the project")
        kind = obj(project.get("namespace"), "the project's namespace").get("kind")
        if kind != "user":
            return self.owner_no(f"the project's namespace is not a person's account (kind {kind})")
        owner = obj(project.get("owner"), "the project's owner")
        login = string(owner.get("username"), "the owner's username")
        if not is_int(owner.get("id")):
            raise Fail("unexpected answer: the project's owner has no id")
        issue = obj(self.get(f"{P}/issues/{n}"), "the issue")
        state = string(issue.get("state"), "the issue's state")
        author = obj(issue.get("author"), "the author of the issue")
        names = label_names(issue, "the issue")
        if state != "opened":
            return self.owner_no(f"#{n} is not open (state {state})")
        if author.get("id") != owner["id"] or author.get("username") != login:
            return self.owner_no(f"#{n} was not opened by the owner {login} "
                                 f"(author {string(author.get('username'), 'the author username')})")
        if OWNER_TOPIC not in names:
            return self.owner_no(f"#{n} does not carry {OWNER_TOPIC}")
        last = None
        for event in self.pages(f"{P}/issues/{n}/resource_label_events"):
            label = event.get("label")
            if event.get("action") == "add" and isinstance(label, dict) and label.get("name") == OWNER_TOPIC:
                if not is_int(event.get("id")):
                    raise Fail("unexpected answer: a label event has no id")
                if last is None or event["id"] > last["id"]:
                    last = event
        if last is None:
            return self.owner_no(f"no label event adding {OWNER_TOPIC} on #{n}")
        user = obj(last.get("user"), "the user of a label event")
        actor = string(user.get("username"), "the username of a label event")
        if user.get("id") != owner["id"] or actor != login:
            return self.owner_no(f"{OWNER_TOPIC} was last added by {actor}, not by the owner {login}")
        emit("yes\n")
        return 0

    @staticmethod
    def owner_no(reason):
        emit("no\n")
        sys.stderr.write("forge: issue-owner-topic: " + " ".join(reason.split()) + "\n")
        return 0

    def do_cr_diff(self, repo, P, a):
        files = list(self.pages(f"{P}/merge_requests/{a['n']}/diffs"))
        out = []
        for f in files:
            if f.get("too_large") is True or f.get("collapsed") is True:
                raise Fail(f"the diff of {f.get('new_path') or f.get('old_path')} is too large: "
                           f"GitLab left it out, so the diff is not complete")
            old, new = string(f.get("old_path"), "old_path"), string(f.get("new_path"), "new_path")
            diff = string(f.get("diff"), "a diff", null=True)
            if diff and not diff.endswith("\n"):
                diff += "\n"
            out.append(f"diff --git a/{old} b/{new}\n"
                       + ("--- /dev/null\n" if f.get("new_file") is True else f"--- a/{old}\n")
                       + ("+++ /dev/null\n" if f.get("deleted_file") is True else f"+++ b/{new}\n")
                       + diff)
        emit("".join(out))
        return 0

    @staticmethod
    def check_line(job):
        status, name = job.get("status"), string(job.get("name"), "a job name")
        if status == "success" or (status == "failed" and job.get("allow_failure") is True):
            result = "pass"
        elif status in ("failed", "canceled"):
            result = "fail"
        elif status in ("skipped", "manual"):
            result = "skipping"
        else:
            result = "pending"
        duration = job.get("duration")
        if duration is None:
            seconds = ""
        elif isinstance(duration, (int, float)) and not isinstance(duration, bool):
            seconds = f"{int(duration)}s"
        else:
            raise Fail("unexpected answer: a job duration is not a number")
        return result, f"{name}\t{result}\t{seconds}\t{string(job.get('web_url'), 'a job web_url', null=True)}\n"

    def checks(self, P, n):
        mr = obj(self.get(f"{P}/merge_requests/{n}"), "the merge request")
        pipeline = mr.get("head_pipeline")
        if pipeline is None:
            return None, string(mr.get("source_branch"), "source_branch")
        pid = obj(pipeline, "head_pipeline").get("id")
        if not is_int(pid):
            raise Fail("unexpected answer: head_pipeline has no id")
        lines = [self.check_line(j) for j in self.pages(f"{P}/pipelines/{pid}/jobs")]
        lines += [self.check_line(j) for j in self.pages(f"{P}/pipelines/{pid}/bridges")]
        return lines, None

    def do_cr_checks(self, repo, P, a):
        while True:
            lines, branch = self.checks(P, a["n"])
            if lines is None:
                sys.stderr.write(f"no checks reported on the '{branch}' branch\n")
                return 1
            results = [r for r, _ in lines]
            if a.get("--watch") and "pending" in results:
                time.sleep(10)
                continue
            break
        emit("".join(line for _, line in lines))
        return 1 if "fail" in results else 8 if "pending" in results else 0

    def do_issue_labels(self, repo, P, a):
        body = {}
        if "--add" in a:
            body["add_labels"] = ",".join(a["--add"])
        if "--remove" in a:
            body["remove_labels"] = ",".join(a["--remove"])
        emit(self.web_url(self.write("PUT", f"{P}/issues/{a['n']}", body), "the issue"))
        return 0

    def do_issue_body(self, repo, P, a):
        text = read_text(a["--body-file"])
        emit(self.web_url(self.write("PUT", f"{P}/issues/{a['n']}", {"description": text}), "the issue"))
        return 0

    def do_issue_close(self, repo, P, a):
        key = "add_labels" if a["--reason"] == "not-planned" else "remove_labels"
        body = {"state_event": "close", key: NOT_PLANNED}
        emit(self.web_url(self.write("PUT", f"{P}/issues/{a['n']}", body), "the issue"))
        return 0

    def claim_locked(self, repo, a):
        """issue-claim, under claim.lock (held by forge.py): 0 claimed, 4 not free, 1 on a failure."""
        P, n = self.project(repo), a["n"]
        try:
            item = obj(self.get(f"{P}/issues/{n}"), "the issue")
            names = label_names(item, "the issue")
            reason = self.not_free(item.get("state") == "opened", names, a)
            if reason:
                sys.stderr.write(f"forge: issue-claim: #{n} is not free ({reason})\n")
                return 4
            self.write("PUT", f"{P}/issues/{n}", {"add_labels": a["--lock"]})
        except Fail as e:
            sys.stderr.write(f"forge: issue-claim: {e}\n")
            return 1
        emit(f"claimed #{n}\n")
        return 0

    # --- issue-take / issue-taken (their queue and claim.lock are forge.py's) -----------------

    def labelled(self, verb, repo, label):
        """[(iid, [label names])] of the open issues carrying label; None (and a line) on a failure."""
        try:
            return [(iid(i, "an issue"), label_names(i, "an issue"))
                    for i in self.pages(f"{self.project(repo)}/issues", [("state", "opened"), ("labels", label)])]
        except Fail as e:
            sys.stderr.write(f"forge: {verb}: could not list the issues with {label}: {e}\n")
            return None

    def issue_state(self, verb, repo, n, quiet=False):
        """(open, [label names]) of issue n; None (and a line unless quiet) on a failure."""
        try:
            item = obj(self.get(f"{self.project(repo)}/issues/{n}"), "the issue")
            return item.get("state") == "opened", label_names(item, "the issue")
        except Fail as e:
            if not quiet:
                sys.stderr.write(f"forge: {verb}: could not read #{n}: {e}\n")
            return None

    def set_lock(self, verb, repo, n, lock, add):
        """Add (or remove) the lock label of issue n: True when done, False (and a line) on a failure."""
        try:
            self.write("PUT", f"{self.project(repo)}/issues/{n}", {"add_labels" if add else "remove_labels": lock})
            return True
        except Fail as e:
            sys.stderr.write(f"forge: {verb}: could not {'add' if add else 'remove'} {lock} "
                             f"{'to' if add else 'from'} #{n}: {e}\n")
            return False

    def do_cr_create(self, repo, P, a):
        text = read_text(a["--body-file"])
        title = ("Draft: " if a.get("--draft") else "") + a["--title"]
        body = {"source_branch": a["--head"], "target_branch": a["--base"], "title": title, "description": text}
        emit(self.web_url(self.write("POST", f"{P}/merge_requests", body), "the merge request"))
        return 0

    def do_cr_ready(self, repo, P, a):
        ep = f"{P}/merge_requests/{a['n']}"
        mr = obj(self.get(ep), "the merge request")
        title = string(mr.get("title"), "a title")
        m = DRAFT.match(title)
        if m:
            mr = self.write("PUT", ep, {"title": title[m.end():]})
        emit(self.web_url(mr, "the merge request"))
        return 0

    def do_cr_merge(self, repo, P, a):
        ep = f"{P}/merge_requests/{a['n']}"
        if a["--method"] == "rebase":
            obj(self.write("PUT", f"{ep}/rebase", {}), "the rebase answer")
            for k in range(60):
                if k:
                    time.sleep(2)
                mr = obj(self.get(ep, [("include_rebase_in_progress", "true")]), "the merge request")
                if mr.get("rebase_in_progress") is False:
                    if mr.get("merge_error") is not None:
                        raise Fail(f"the rebase failed: {mr.get('merge_error')}")
                    break
            else:
                raise Fail("the rebase is still in progress after 60 reads")
        body = {"should_remove_source_branch": True}
        if a["--method"] == "squash":
            body["squash"] = True
        emit(self.web_url(self.write("PUT", f"{ep}/merge", body), "the merge request"))
        return 0

    def do_release_create(self, repo, P, a):
        text = read_text(a["--notes-file"])
        answer = obj(self.write("POST", f"{P}/releases",
                                {"tag_name": a["tag"], "name": a["tag"], "description": text}), "the release")
        links = obj(answer.get("_links"), "the release's _links")
        emit(string(links.get("self"), "the release's link") + "\n")
        return 0

    def do_run_watch(self, repo, P, a):
        while True:
            run = obj(self.get(f"{P}/pipelines/{a['run_id']}"), "the pipeline")
            status = string(run.get("status"), "a pipeline status")
            if status not in RUN_ACTIVE:
                break
            time.sleep(3)
        emit(f"{a['run_id']} {status} {string(run.get('web_url'), 'a pipeline web_url')}\n")
        return 0

    def do_label_create(self, repo, P, a):
        name, color = a["name"], "#" + a["--color"]
        found = None
        for label in self.pages(f"{P}/labels", [("search", name), ("include_ancestor_groups", "false")]):
            if label.get("name") == name and is_int(label.get("id")):
                found = label["id"]
                break
        if found is not None:
            body = {"new_name": name, "color": color, "description": a["--description"]}
            obj(self.write("PUT", f"{P}/labels/{found}", body), "the label")
        else:
            body = {"name": name, "color": color, "description": a["--description"]}
            obj(self.write("POST", f"{P}/labels", body), "the label")
        return 0

    def do_comment_create(self, repo, P, a):
        text = read_text(a["--body-file"])
        kind = "issues" if a["kind"] == "issue" else "merge_requests"
        note = obj(self.write("POST", f"{P}/{kind}/{a['n']}/notes", {"body": text}), "the note")
        if not is_int(note.get("id")):
            raise Fail("unexpected answer: the note has no id")
        emit(f"{self.url}/{repo}/-/{kind}/{a['n']}#note_{note['id']}\n")
        return 0

    def do_issue_create(self, repo, P, a):
        text = read_text(a["--body-file"])
        body = {"title": a["--title"], "description": text}
        if "--label" in a:
            body["labels"] = ",".join(a["--label"])
        emit(self.web_url(self.write("POST", f"{P}/issues", body), "the issue"))
        return 0

    def do_cr_close(self, repo, P, a):
        mr = self.write("PUT", f"{P}/merge_requests/{a['n']}", {"state_event": "close"})
        emit(self.web_url(mr, "the merge request"))
        return 0

    def do_run_list(self, repo, P, a):
        query = [("order_by", "id"), ("sort", "desc"), ("per_page", 20), ("page", 1)]
        if "--branch" in a:
            query.append(("ref", a["--branch"]))
        out = []
        for run in objects(self.get(f"{P}/pipelines", query), "the pipelines"):
            if not is_int(run.get("id")):
                raise Fail("unexpected answer: a pipeline has no id")
            status, conclusion = RUN_STATES.get(run.get("status"), ("queued", ""))
            out.append({"databaseId": run["id"], "workflowName": string(run.get("name"), "a name", null=True),
                        "headBranch": string(run.get("ref"), "a ref", null=True), "status": status,
                        "conclusion": conclusion, "createdAt": string(run.get("created_at"), "created_at"),
                        "url": string(run.get("web_url"), "a web_url")})
        emit(dumps(out))
        return 0

    # --- split-check, issue-split, issue-part (their logic is split.py's) ------------------------

    def split_adapter(self, repo, split):
        return GitLabSplit(self, repo, split)


class GitLabSplit:
    """The GitLab adapter of split.py: GET reads, POST projects/<P>/issues, POST .../notes and
    PUT projects/<P>/issues/<n> {add_labels} (the calls of issue-create, comment-create and
    issue-labels)."""

    def __init__(self, gl, repo, split):
        self.gl, self.repo, self.split = gl, repo, split
        self.P = gl.project(repo)

    def call(self, fn, *args):
        """Run one GitLab call, turning a 404 into split.NotFound and any failure into split.Fail."""
        try:
            return fn(*args)
        except Fail as e:
            if "(HTTP 404)" in str(e) or "(HTTP 410)" in str(e):
                raise self.split.NotFound() from None
            raise self.split.Fail(str(e)) from None

    def get(self, endpoint, query=()):
        return self.call(self.read, endpoint, query)

    def read(self, endpoint, query=()):
        """A read whose stderr is kept, so that a 404 is told from a failure."""
        argv = ["api", "--hostname", self.gl.host, self.gl.full(endpoint, query)]
        try:
            proc = subprocess.run([CLI, *argv], check=False, stdin=subprocess.DEVNULL,
                                  stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        except OSError as e:
            raise Fail(f"could not run glab: {e.strerror or type(e).__name__}") from None
        if proc.returncode != 0:
            err = proc.stderr.decode("utf-8", "replace")
            if "(HTTP 404)" in err or "(HTTP 410)" in err or "404 Not Found" in err:
                raise Fail("(HTTP 404)")
            sys.stderr.write(err)
            raise Fail(f"glab exited with code {proc.returncode} on {argv[-1]}")
        try:
            return json.loads(proc.stdout.decode("utf-8"))
        except (UnicodeDecodeError, ValueError):
            raise Fail(f"unexpected answer: not JSON from {argv[-1]}") from None

    def note(self, n, item):
        item = self.call(obj, item, "a note")
        if not is_int(item.get("id")):
            raise self.split.Fail("unexpected answer: a note has no id")
        return {"id": item["id"], "issue": n, "trusted": self.call(self.gl.trusted, self.P, item.get("author")),
                "body": self.call(string, item.get("body"), "a note body", True),
                "created_at": item.get("created_at"), "updated_at": item.get("updated_at") or item.get("created_at"),
                "system": item.get("system") is True}

    def comment(self, parent, cid):
        item = self.get(f"{self.P}/issues/{parent}/notes/{cid}")
        c = self.note(parent, item)
        if c["system"]:
            raise self.split.NotFound()
        if item.get("noteable_iid") not in (None, parent):
            c["issue"] = item.get("noteable_iid")
        return c

    def all_notes(self, n):
        return self.call(lambda: list(self.gl.pages(f"{self.P}/issues/{n}/notes",
                                                    [("sort", "asc"), ("order_by", "created_at")])))

    def comments(self, n):
        return [c for c in (self.note(n, x) for x in self.all_notes(n)) if not c["system"]]

    def shape(self, item):
        item = self.call(obj, item, "an issue")
        state = item.get("state")
        if state not in ("opened", "closed"):
            raise self.split.Fail(f"unexpected answer: an issue has the state {state!r}")
        return {"number": self.call(iid, item, "an issue"), "open": state == "opened",
                "labels": self.call(label_names, item, "an issue"),
                "body": self.call(string, item.get("description"), "a description", True),
                "created_at": item.get("created_at"), "pr": False, "author": item.get("author")}

    def issue(self, n):
        return self.shape(self.get(f"{self.P}/issues/{n}"))

    def body_trusted(self, item):
        """The test of issue-deps: the author, and every editor of the description, are trusted."""
        if not self.call(self.gl.trusted, self.P, item.get("author")):
            return False
        for note in self.all_notes(item["number"]):
            if note.get("system") is True and str(note.get("body") or "").startswith("changed the description"):
                if not self.call(self.gl.trusted, self.P, note.get("author")):
                    return False
        return True

    def issues_since(self, since):
        query = [("created_after", since), ("scope", "all"), ("order_by", "created_at"), ("sort", "asc")]
        return [self.shape(i) for i in self.call(lambda: list(self.gl.pages(f"{self.P}/issues", query)))]

    def plan_url(self, parent, cid):
        return f"{self.gl.url}/{self.repo}/-/issues/{parent}#note_{cid}"

    def write(self, method, endpoint, body):
        return self.call(self.gl.write, method, endpoint, body)

    def create_issue(self, title, body):
        item = self.call(obj, self.write("POST", f"{self.P}/issues", {"title": title, "description": body}), "the issue")
        return self.call(iid, item, "the issue")

    def add_labels(self, n, names):
        self.write("PUT", f"{self.P}/issues/{n}", {"add_labels": ",".join(names)})

    def create_comment(self, n, body):
        self.write("POST", f"{self.P}/issues/{n}/notes", {"body": body})
