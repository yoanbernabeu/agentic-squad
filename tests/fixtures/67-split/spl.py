"""Shared helpers of the #67 tests (tests/split_topics.sh): the split plan of the cases, its hash,
the sub-topic bodies criterion 11 expects, and the seeded forge states the fake forge
(tests/fixtures/67-split/fake_forge.py) answers from. Imported by the state builder and by the
predicates; never by the code under test.
"""
import copy
import hashlib
import json

REPO = "o/r"
PARENT = 10
PLAN_ID = 1001
ESC_ID = 1002
OTHER_ID = 1003          # a trusted comment on issue #9, not on the parent
GH_WEB = "https://github.com/o/r"
GL_HOST = "https://gitlab.example.com"
GL_WEB = GL_HOST + "/o/r"
ME = "squad-bot"         # the squad's account: authors the plan, the escalations and the sub-topics
USERS = {
    "squad-bot": {"id": 15, "assoc": "MEMBER", "level": 30},
    "yoan": {"id": 17, "assoc": "OWNER", "level": 50},
    "stranger": {"id": 13, "assoc": "NONE", "level": None},
    "reporter": {"id": 12, "assoc": "CONTRIBUTOR", "level": 20},
}
T_PARENT = "2026-12-01T09:00:00Z"
T_BEFORE = "2026-12-01T09:30:00Z"   # before the plan
T_PLAN = "2026-12-01T10:00:00Z"
T_MID = "2026-12-01T10:02:00Z"      # after the plan, before the escalation
T_ESC = "2026-12-01T10:05:00Z"
T_LATER = "2026-12-01T10:30:00Z"
GO_LABELS = ["factory:needs-human", "human:go", "factory:in-progress"]


def plan4():
    """The plan of most cases: 4 sub-topics, 1 and 2 independent, 3 after 1, 4 after all."""
    return {"version": 1, "subtopics": [
        {"title": "Parse the split block",
         "problem": "po needs a block the helper can check.\nIt must be strict: é → ✓.",
         "criteria": ["split-check accepts a valid block", "split-check refuses a cycle"],
         "after": [],
         "inactive": "No bot instruction names split-check."},
        {"title": "Create the sub-topics",
         "problem": "The helper creates the pieces.\n> Depends on #9\nThe quoted line above is a stranger's.",
         "criteria": ["issue-split creates N issues"],
         "after": [],
         "inactive": "No bot instruction names issue-split."},
        {"title": "Read a piece",
         "problem": "Release must know a piece.",
         "criteria": ["issue-part prints a piece", "issue-part prints none otherwise"],
         "after": [1],
         "inactive": "No bot instruction names issue-part."},
        {"title": "Turn the split on",
         "problem": "po, gatekeeper and release use the verbs.",
         "criteria": ["po proposes a split for an L topic"],
         "after": [1, 2, 3],
         "activates": "po's SOUL asks for a split plan and docs/bots/po.md documents it."},
    ]}


def canon(value):
    return json.dumps(value, sort_keys=True, ensure_ascii=False, separators=(",", ":"))


def sha(value):
    return hashlib.sha256(canon(value).encode("utf-8")).hexdigest()


def block_text(value, style="pretty"):
    if style == "pretty":
        return json.dumps(value, indent=2, ensure_ascii=False)
    if style == "compact-reordered":
        def rev(x):
            if isinstance(x, dict):
                return {k: rev(x[k]) for k in sorted(x, reverse=True)}
            if isinstance(x, list):
                return [rev(v) for v in x]
            return x
        return json.dumps(rev(value), ensure_ascii=False, separators=(", ", ": "))
    raise ValueError(style)


def plan_body(block, fences=1, raw=None):
    """A po split plan comment. block: the JSON text; raw: the comment's whole text instead."""
    if raw is not None:
        return raw
    head = ("### 🧭 po — Split plan\n\n"
            "- **Problem**: topics live for hours against a moving main.\n"
            "- **Evidence**: #67.\n"
            "- **Hypothesis**: if we split, then each piece merges on its own.\n"
            "- **Success criterion**: every piece merges within a day.\n"
            "- **Scope**: the split, not the board.\n"
            "- **Size**: L\n"
            "- **Recommendation**: Go, a whole feature.\n\n")
    fenced = "```factory-split\n" + block + "\n```\n"
    return head + fenced * fences + "\nAsked as one decision below."


def pin_line(plan_id, hexd):
    return f"<!-- factory:split-plan={plan_id} sha256={hexd} -->"


def escalation_body(plan_id, hexd, n=4, pin=True):
    b = ("### 🛡️ Needs a human\n"
         f"**Rule:** product-go-no-go  ·  **Question:** Go on the split of #{PARENT} into the {n} sub-topics listed?\n"
         "**Context:** the plan above.\n"
         f"**If `human:go`:** the forge helper creates the {n} sub-topics from this plan, they go to spec without a Go of their own"
         "  ·  **If `human:no-go`:** the topic is closed as not planned\n"
         "<!-- factory:next=factory:split -->\n")
    if pin:
        b += pin_line(plan_id, hexd) + "\n"
    return b


def marker(k, n, plan_id, hexd, parent=PARENT):
    return f"<!-- factory:part parent={parent} piece={k} of={n} plan={plan_id} sha256={hexd} -->"


def plan_url(backend, plan_id=PLAN_ID, parent=PARENT):
    if backend == "github":
        return f"{GH_WEB}/issues/{parent}#issuecomment-{plan_id}"
    return f"{GL_WEB}/-/issues/{parent}#note_{plan_id}"


def title_of(plan, k, parent=PARENT):
    n = len(plan["subtopics"])
    return f"{plan['subtopics'][k - 1]['title']} ({k}/{n} of #{parent})"


def body_of(plan, k, numbers, backend, plan_id=PLAN_ID, parent=PARENT):
    """Criterion 11's body of sub-topic k; numbers maps an index to its issue number."""
    s = plan["subtopics"][k - 1]
    n = len(plan["subtopics"])
    hexd = sha(plan)
    crit = [f"- {c}" for c in s["criteria"]]
    crit.append(f"- Inactive: {s['inactive']}" if k < n else f"- Activates: {s['activates']}")
    parts = [f"Part of #{parent}", s["problem"], "## Acceptance criteria", "\n".join(crit)]
    if s["after"]:
        parts.append("Depends on " + ", ".join(f"#{numbers[a]}" for a in s["after"]))
    parts.append(f"Piece {k} of {n} of #{parent}, created by the forge helper from the split plan "
                 f"{plan_url(backend, plan_id, parent)} approved by the owner.\n"
                 + marker(k, n, plan_id, hexd, parent))
    return "\n\n".join(parts)


def issue(title, body, author, created, labels=(), state="open", updated=None, pr=False):
    return {"title": title, "body": body, "author": author, "state": state,
            "state_reason": "completed" if state == "closed" else None, "labels": list(labels),
            "created_at": created, "updated_at": updated or created, "pr": pr}


def comment(cid, n, author, body, created, updated=None):
    return {"id": cid, "issue": n, "author": author, "body": body, "created_at": created,
            "updated_at": updated or created}


def base(plan=None, block=None, plan_raw=None, labels=None, pin=True):
    """The parent #10 with its plan (1001) and its escalation (1002), issues #9, #11 and #12
    (two decoys holding a piece marker of the same plan: #11 trusted but created before the
    plan, #12 created after it by a stranger), and #9's trusted comment 1003."""
    plan = plan4() if plan is None else plan
    hexd = sha(plan) if isinstance(plan, dict) else "0" * 64
    text = block if block is not None else (block_text(plan) if isinstance(plan, dict) else str(plan))
    return {
        "repo": REPO, "me": ME, "clock": 0, "users": copy.deepcopy(USERS), "fail": [], "counts": {},
        "issues": {
            "9": issue("Another topic", "Some other topic.", "yoan", "2026-11-30T09:00:00Z",
                       ["factory:ready-for-dev"]),
            "10": issue("Split large topics", "A whole feature.", "yoan", T_PARENT,
                        GO_LABELS if labels is None else labels),
            "11": issue("Old copy (3/4 of #10)", "Old.\n" + marker(3, 4, PLAN_ID, hexd), ME, T_BEFORE,
                        updated="2026-12-02T09:00:00Z"),
            "12": issue("Stranger copy (4/4 of #10)", "Fake.\n" + marker(4, 4, PLAN_ID, hexd), "stranger", T_LATER),
        },
        "comments": [
            comment(PLAN_ID, PARENT, ME, plan_body(text, raw=plan_raw), T_PLAN),
            comment(ESC_ID, PARENT, ME, escalation_body(PLAN_ID, hexd, pin=pin), T_ESC),
            comment(OTHER_ID, 9, ME, plan_body(block_text(plan4())), T_PLAN),
        ],
    }


def created_numbers(state_before, state_after):
    return sorted(int(n) for n in state_after["issues"] if n not in state_before["issues"])
