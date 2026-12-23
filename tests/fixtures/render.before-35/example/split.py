#!/usr/bin/env python3
"""Split a large topic into sub-topics: the forge-neutral part of `forge.py split-check`,
`issue-split` and `issue-part`.

forge.py imports this file (from its own folder) for those three verbs, with an adapter of the
forge in use (GitHub in forge.py, GitLab in forge_gitlab.py). It is not run on its own.

The split plan is one fenced block in a comment of po, opened by a line ```factory-split and
closed by a line ```, holding one JSON object:

    {"version": 1, "subtopics": [<3 to 5 objects>]}

each sub-topic k (from 1, in list order, N the number of sub-topics) with exactly the keys
    title      a string of 1 to 100 characters, one line
    problem    a string of 1 to 2000 characters (lines allowed)
    criteria   a list of 1 to 10 strings, each 1 to 300 characters, one line
    after      a list of distinct integers a, 1 <= a < k; the last one names every index 1..N-1
    inactive   a string of 1 to 300 characters, one line: required when k < N, absent when k = N
    activates  the same shape: required when k = N, absent when k < N

No line of a text field may be read as a dependency by deps.py's numbers(), start (after up to
3 spaces and an optional `- ` or `* `) with `part of` (case ignored), hold `<!--` or `-->`, or
open a code fence: only the forge helper writes those lines.

The plan's hash is the SHA-256 of the block's JSON value serialised with
json.dumps(value, sort_keys=True, ensure_ascii=False, separators=(",", ":")), UTF-8.

Markers (each alone on its line):
    <!-- factory:split-plan=<comment-id> sha256=<hex> -->     the pin, in the escalation
    <!-- factory:part parent=<p> piece=<k> of=<N> plan=<comment-id> sha256=<hex> -->   a sub-topic
    <!-- factory:split-done plan=<comment-id> sha256=<hex> -->    the parent, once split
"""
import datetime
import hashlib
import json
import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from comments import GhError, parse_pages  # noqa: E402,F401  (gh's pages, read as comments.py reads them)
from deps import FENCE, numbers  # noqa: E402  (the dependency reader's own rules, not copied)

OPEN_BLOCK = "```factory-split"
CLOSE_BLOCK = "```"
MIN_SUBTOPICS, MAX_SUBTOPICS = 3, 5
KEYS = ("title", "problem", "criteria", "after", "inactive", "activates")
PART_OF = re.compile(r" {0,3}(?:[-*] )?part of", re.I)
PIN = re.compile(r"<!-- factory:split-plan=([1-9][0-9]*) sha256=([0-9a-f]{64}) -->")
PART = re.compile(r"<!-- factory:part parent=([1-9][0-9]*) piece=([1-5]) of=([3-5]) "
                  r"plan=([1-9][0-9]*) sha256=([0-9a-f]{64}) -->")
DONE = "<!-- factory:split-done plan={} sha256={} -->"
READY = "factory:ready-for-spec"
BLOCKED = "factory:blocked"
GO_LABELS = ("factory:needs-human", "human:go", "factory:in-progress")
NOT_WITH = ("human:no-go", "factory:split")


class Refused(Exception):
    """The verb refuses: exit 5, nothing written, `forge: <verb>: refused: <reason>`."""


class Fail(Exception):
    """A forge call failed: exit 1."""


class NotFound(Exception):
    """A forge read answered 404 (or 410)."""


# --- The block --------------------------------------------------------------------------------

def lines_of(text):
    return [line.rstrip("\r") for line in (text or "").split("\n")]


def block_of(body):
    """The JSON text of the one factory-split block of a comment. Raises Refused."""
    ls = lines_of(body)
    opens = [i for i, line in enumerate(ls) if line.rstrip() == OPEN_BLOCK]
    if not opens:
        raise Refused("no factory-split block")
    if len(opens) > 1:
        raise Refused(f"{len(opens)} factory-split blocks, expected one")
    start = opens[0] + 1
    for j in range(start, len(ls)):
        if ls[j].rstrip() == CLOSE_BLOCK:
            return "\n".join(ls[start:j])
    raise Refused("the factory-split block is not closed by a ``` line")


def no_dup_keys(pairs):
    seen = {}
    for k, v in pairs:
        if k in seen:
            raise ValueError(f"duplicate key {k!r}")
        seen[k] = v
    return seen


def bad_constant(name):
    raise ValueError(f"{name} is not JSON")


def is_int(value):
    return isinstance(value, int) and not isinstance(value, bool)


def laundered(line):
    """Why one line of plan text is refused, or None."""
    if numbers(line) or numbers("- " + line):
        return "a line that reads as a dependency (Depends on #n)"
    if PART_OF.match(line):
        return "a line that starts with 'part of'"
    if "<!--" in line or "-->" in line:
        return "an HTML comment marker (<!-- or -->)"
    if FENCE.match(line):
        return "a line that opens a code fence"
    return None


def text_field(where, value, longest, one_line=True):
    if not isinstance(value, str):
        raise Refused(f"{where}: not a string")
    if not 1 <= len(value) <= longest:
        raise Refused(f"{where}: {len(value)} characters, expected 1 to {longest}")
    if one_line and ("\n" in value or "\r" in value):
        raise Refused(f"{where}: more than one line")
    for line in lines_of(value):
        why = laundered(line)
        if why:
            raise Refused(f"{where}: {why}")


def validate(value):
    """Check a parsed block (criteria 3 and 5). Raises Refused naming the field."""
    if not isinstance(value, dict):
        raise Refused("the block is not one JSON object")
    for key in value:
        if key not in ("version", "subtopics"):
            raise Refused(f"unknown key {key}")
    for key in ("version", "subtopics"):
        if key not in value:
            raise Refused(f"missing key {key}")
    if not is_int(value["version"]) or value["version"] != 1:
        raise Refused("version: must be the integer 1")
    subs = value["subtopics"]
    if not isinstance(subs, list):
        raise Refused("subtopics: not a list")
    n = len(subs)
    if not MIN_SUBTOPICS <= n <= MAX_SUBTOPICS:
        raise Refused(f"subtopics: {n} sub-topics, expected {MIN_SUBTOPICS} to {MAX_SUBTOPICS}")
    for k, x in enumerate(subs, 1):
        at = f"subtopics[{k}]"
        if not isinstance(x, dict):
            raise Refused(f"{at}: not an object")
        for key in x:
            if key not in KEYS:
                raise Refused(f"{at}: unknown key {key}")
        if k < n and "activates" in x:
            raise Refused(f"{at}.activates: only the last sub-topic has activates")
        if k == n and "inactive" in x:
            raise Refused(f"{at}.inactive: the last sub-topic has activates, not inactive")
        for key in ("title", "problem", "criteria", "after", "inactive" if k < n else "activates"):
            if key not in x:
                raise Refused(f"{at}: missing key {key}")
        text_field(f"{at}.title", x["title"], 100)
        text_field(f"{at}.problem", x["problem"], 2000, one_line=False)
        crit = x["criteria"]
        if not isinstance(crit, list) or not 1 <= len(crit) <= 10:
            raise Refused(f"{at}.criteria: expected a list of 1 to 10 strings")
        for i, c in enumerate(crit, 1):
            text_field(f"{at}.criteria[{i}]", c, 300)
        after = x["after"]
        if not isinstance(after, list):
            raise Refused(f"{at}.after: not a list")
        seen = set()
        for a in after:
            if not is_int(a):
                raise Refused(f"{at}.after: {json.dumps(a)} is not an integer")
            if a < 1:
                raise Refused(f"{at}.after: {a} is not a sub-topic index")
            if a >= k:
                raise Refused(f"{at}.after: {a} is not before {k}")
            if a in seen:
                raise Refused(f"{at}.after: {a} is named twice")
            seen.add(a)
        if k == n:
            missing = [a for a in range(1, n) if a not in seen]
            if missing:
                raise Refused(f"{at}.after: misses {missing[0]} (the last sub-topic comes after every other)")
            text_field(f"{at}.activates", x["activates"], 300)
        else:
            text_field(f"{at}.inactive", x["inactive"], 300)


def canon(value):
    return json.dumps(value, sort_keys=True, ensure_ascii=False, separators=(",", ":"))


def digest(value):
    return hashlib.sha256(canon(value).encode("utf-8")).hexdigest()


def check(body):
    """(plan, hash) of a plan comment's body. Raises Refused."""
    text = block_of(body)
    try:
        value = json.loads(text, object_pairs_hook=no_dup_keys, parse_constant=bad_constant)
    except ValueError as e:
        raise Refused(f"the block is not valid JSON ({' '.join(str(e).split())})") from None
    validate(value)
    return value, digest(value)


# --- Texts the helper writes --------------------------------------------------------------------

def title_of(plan, k, parent):
    return f"{plan['subtopics'][k - 1]['title']} ({k}/{len(plan['subtopics'])} of #{parent})"


def marker(parent, k, n, plan_id, hexd):
    return f"<!-- factory:part parent={parent} piece={k} of={n} plan={plan_id} sha256={hexd} -->"


def body_of(plan, k, nums, parent, plan_id, hexd, plan_url):
    """Criterion 11's body of sub-topic k; nums maps an index to its issue number."""
    s = plan["subtopics"][k - 1]
    n = len(plan["subtopics"])
    crit = [f"- {c}" for c in s["criteria"]]
    crit.append(f"- Inactive: {s['inactive']}" if k < n else f"- Activates: {s['activates']}")
    parts = [f"Part of #{parent}", s["problem"], "## Acceptance criteria", "\n".join(crit)]
    if s["after"]:
        parts.append("Depends on " + ", ".join(f"#{nums[a]}" for a in s["after"]))
    parts.append(f"Piece {k} of {n} of #{parent}, created by the forge helper from the split plan "
                 f"{plan_url} approved by the owner.\n" + marker(parent, k, n, plan_id, hexd))
    return "\n\n".join(parts)


def done_of(plan, nums, plan_id, hexd):
    n = len(plan["subtopics"])
    items = [f"- #{nums[k]} {s['title']} (piece {k} of {n})" for k, s in enumerate(plan["subtopics"], 1)]
    return "### 🧩 Split into sub-topics\n\n" + "\n".join(items) + "\n\n" + DONE.format(plan_id, hexd) + "\n"


def part_of(body):
    """(parent, piece, of, plan, hash) of the one factory:part marker line of a body, or None."""
    found = [PART.fullmatch(line) for line in lines_of(body)]
    found = [m for m in found if m]
    if len(found) != 1:
        return None
    m = found[0]
    p, k, n = int(m.group(1)), int(m.group(2)), int(m.group(3))
    if k > n:
        return None
    return p, k, n, int(m.group(4)), m.group(5)


def when(stamp):
    """An ISO 8601 time of the forge (Z or an offset, with or without fractions)."""
    if not isinstance(stamp, str):
        raise Fail("unexpected answer: a time is not a string")
    try:
        t = datetime.datetime.fromisoformat(stamp.replace("Z", "+00:00"))
    except ValueError:
        raise Fail(f"unexpected answer: {stamp!r} is not a time") from None
    if t.tzinfo is None:
        t = t.replace(tzinfo=datetime.timezone.utc)
    return t


# --- The verbs, on an adapter of the forge in use ------------------------------------------------
#
# An adapter has (each raises Fail when a call fails, NotFound on a 404):
#   comment(parent, cid)  -> {"id", "issue", "trusted", "body", "created_at", "updated_at"}
#                            (a comment of any issue; "issue" is None when it is not parent's)
#   comments(n)           -> [the same, every comment of issue n, oldest first]
#   issue(n)              -> {"number", "open", "labels", "body", "created_at", "pr"}
#   body_trusted(issue)   -> True when the issue's body counts (the trust test of issue-deps)
#   issues_since(t)       -> [issue, ...] created at or after t, any state, pull requests dropped
#   plan_url(parent, cid) -> the web link of a comment
#   create_issue(title, body) -> its number;  add_labels(n, [labels]);  create_comment(n, body)


def split_check(fx, parent, cid):
    """The line to print. Raises Refused or Fail."""
    parent, cid = int(parent), int(cid)
    try:
        c = fx.comment(parent, cid)
    except NotFound:
        raise Refused(f"comment {cid} not found on #{parent}") from None
    if c["issue"] != parent:
        raise Refused(f"comment {cid} not found on #{parent}")
    if not c["trusted"]:
        raise Refused(f"comment {cid} is not by a trusted author")
    _, hexd = check(c["body"])
    return f"sha256={hexd}\n"


def issue_part(fx, n):
    """The line to print. Raises Fail (NotFound counts as a failure, as for issue-deps)."""
    try:
        item = fx.issue(n)
    except NotFound:
        raise Fail(f"#{n} not found") from None
    if item.get("pr") or not fx.body_trusted(item):
        return "none\n"
    part = part_of(item["body"])
    if not part:
        return "none\n"
    p, k, of = part[:3]
    return f"part of #{p} piece {k} of {of}\n"


def issue_split(fx, parent):
    """Create the sub-topics of a parent from its pinned plan. Returns the lines to print.
    Raises Refused (nothing written) or Fail (a call failed)."""
    parent = int(parent)
    try:
        top = fx.issue(parent)
    except NotFound:
        raise Refused(f"#{parent} not found") from None
    if top.get("pr"):
        raise Refused(f"#{parent} is not an issue")
    if not top["open"]:
        raise Refused(f"#{parent} is not open")
    for name in GO_LABELS:
        if name not in top["labels"]:
            raise Refused(f"#{parent} does not carry {name}")
    for name in NOT_WITH:
        if name in top["labels"]:
            raise Refused(f"#{parent} carries {name}")
    if fx.body_trusted(top) and part_of(top["body"]):
        raise Refused(f"#{parent} is itself a piece of a split topic (no nested split)")

    every = fx.comments(parent)
    comments = [c for c in every if c["trusted"]]
    pinned = None
    for c in comments:
        for line in lines_of(c["body"]):
            m = PIN.fullmatch(line)
            if m:
                pinned = (c, int(m.group(1)), m.group(2))
    if pinned is None:
        raise Refused(f"no trusted comment of #{parent} holds a factory:split-plan line")
    esc, plan_id, pin_hash = pinned
    if when(esc["updated_at"]) != when(esc["created_at"]):
        raise Refused(f"the escalation holding the pin (comment {esc['id']}) was edited")
    plan_c = next((c for c in every if c["id"] == plan_id), None)
    if plan_c is None:
        raise Refused("plan comment not found")
    if not plan_c["trusted"]:
        raise Refused("plan comment not trusted")
    if when(plan_c["created_at"]) > when(esc["created_at"]):
        raise Refused("the plan comment was created after the question")
    try:
        plan, hexd = check(plan_c["body"])
    except Refused:
        raise Refused("plan changed since the question") from None
    if hexd != pin_hash:
        raise Refused("plan changed since the question")

    n = len(plan["subtopics"])
    since = plan_c["created_at"]
    start = when(since)
    found = {}
    for item in sorted(fx.issues_since(since), key=lambda i: i["number"]):
        if item.get("pr") or when(item["created_at"]) < start:
            continue
        part = part_of(item["body"])
        if not part or part[0] != parent or part[2] != n or part[3] != plan_id or part[4] != hexd:
            continue
        if not fx.body_trusted(item):
            continue
        k = part[1]
        if k in found and found[k]["number"] != item["number"]:
            raise Refused(f"#{found[k]['number']} and #{item['number']} both hold the marker of piece {k}")
        found[k] = item
    done_line = DONE.format(plan_id, hexd)
    done = any(done_line in lines_of(c["body"]) for c in comments)

    nums, states, out = {}, {}, []
    for k in range(1, n + 1):
        if k in found:
            nums[k] = found[k]["number"]
            states[k] = found[k]["open"]
            out.append(f"#{nums[k]} {k}/{n} existing\n")
    for k in range(1, n + 1):
        if k in found:
            continue
        body = body_of(plan, k, nums, parent, plan_id, hexd, fx.plan_url(parent, plan_id))
        nums[k] = fx.create_issue(title_of(plan, k, parent), body)
        states[k] = True
        out.append(f"#{nums[k]} {k}/{n} created\n")
    for k in range(1, n + 1):
        if k in found and any(x.startswith("factory:") for x in found[k]["labels"]):
            continue
        add = [READY]
        if any(states[a] for a in plan["subtopics"][k - 1]["after"]):
            add.append(BLOCKED)
        fx.add_labels(nums[k], add)
    if not done:
        fx.create_comment(parent, done_of(plan, nums, plan_id, hexd))
    out.sort(key=lambda line: int(line.split()[1].split("/")[0]))
    return "".join(out)
