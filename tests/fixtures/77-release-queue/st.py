#!/usr/bin/env python3
"""The state of the fake gh.py and glab.py of the #77 tests (tests/release_queue.sh).

  st.py DIR base               the open issues of criterion 4 (#78, #80-#88), their comments
  st.py DIR nomarker           the same issues, no factory:release-go marker anywhere
  st.py DIR extra              base, plus #79 (factory:intake, a marker), #89 (Factory:Human-Owned,
                               a marker) and #90 (factory:gate and factory:ready-for-tests, a marker)
  st.py DIR go <n> <HH:MM:SS> <tag>     one more trusted relay comment holding a marker for head(<tag>)
  st.py DIR system <n> <HH:MM:SS> <tag> a system note (GitLab) holding a marker for head(<tag>)
  st.py DIR label <n> add|remove <label>
  st.py DIR labels <n>         prints the labels, comma-separated
  st.py head <tag>             prints head(<tag>): 40 lowercase hex characters
"""
import hashlib
import json
import os
import sys

DAY = "2026-12-21"
RTR, RFD, INR, GATE, RFT = ("factory:ready-to-release", "factory:ready-for-dev", "factory:in-review",
                            "factory:gate", "factory:ready-for-tests")
NH, HO = "factory:needs-human", "factory:human-owned"


def head(tag):
    return hashlib.sha1(f"head-{tag}".encode()).hexdigest()


def marker(tag):
    return f"<!-- factory:release-go head={head(tag)} -->"


def relay(tag):
    return f"### 🛡️ gatekeeper — Decision relayed\nHuman decision: Go ✅, starting `{RTR}`\n{marker(tag)}"


if sys.argv[1] == "head":
    print(head(sys.argv[2]))
    sys.exit(0)

D, op = sys.argv[1], sys.argv[2]
os.makedirs(D, exist_ok=True)
IP, CP = os.path.join(D, "issues.json"), os.path.join(D, "comments.json")


def load(p):
    return json.load(open(p, encoding="utf-8")) if os.path.exists(p) else {}


def save(p, v):
    with open(p, "w", encoding="utf-8") as f:
        json.dump(v, f, ensure_ascii=False, indent=1)


def t(hms):
    return f"{DAY}T{hms}Z"


def base(with_markers):
    issues = {
        "78": [RTR], "80": [RTR], "81": [RFD], "82": [RTR, NH], "83": [RTR, HO], "84": [RTR],
        "85": [INR], "86": [GATE], "87": [RTR], "88": [RTR],
    }
    issues = {n: {"state": "OPEN", "labels": l, "title": f"Topic {n}", "body": f"Topic {n}."} for n, l in issues.items()}
    cid = [100]

    def c(body, hms, trusted=True):
        cid[0] += 1
        return {"id": cid[0], "body": body, "created_at": t(hms), "trusted": trusted}

    notes = {n: [c("### 🧭 po — Brief\nA topic.", "07:00:00")] for n in issues}
    if with_markers:
        notes["80"].append(c(relay("80"), "10:00:00"))
        notes["78"].append(c(relay("78"), "10:05:00"))
        notes["81"].append(c(relay("81"), "10:05:00"))
        notes["82"].append(c(relay("82"), "09:00:00"))
        notes["83"].append(c(relay("83"), "09:00:00"))
        notes["84"].append(c("### 🛡️ gatekeeper — Decision relayed\nHuman decision: Go ✅", "09:10:00"))
        notes["85"].append(c(relay("85"), "08:30:00", trusted=False))
        notes["86"].append(c(f"Human decision: Go ✅\n<!-- factory:release-go head={head('86')[:39]} -->", "08:40:00"))
        notes["87"].append(c(relay("87-early"), "09:50:00"))
        notes["87"].append(c("### 🔍 review — Verdict\nReady.", "10:10:00"))
        notes["87"].append(c(relay("87"), "10:20:00"))
        notes["88"].append(c(f"Human decision: Go ✅ {marker('88')} (relayed)", "08:50:00"))
    save(IP, issues)
    save(CP, notes)


def add(n, body, hms, **kw):
    notes = load(CP)
    ids = [x["id"] for v in notes.values() for x in v] or [100]
    notes.setdefault(n, []).append(dict({"id": max(ids) + 1, "body": body, "created_at": t(hms), "trusted": True}, **kw))
    save(CP, notes)


if op == "base":
    base(True)
elif op == "nomarker":
    base(False)
elif op == "extra":
    base(True)
    issues = load(IP)
    issues["79"] = {"state": "OPEN", "labels": ["factory:intake"], "title": "Topic 79", "body": ""}
    issues["89"] = {"state": "OPEN", "labels": [RTR, "Factory:Human-Owned"], "title": "Topic 89", "body": ""}
    issues["90"] = {"state": "OPEN", "labels": [GATE, RFT], "title": "Topic 90", "body": ""}
    save(IP, issues)
    add("79", relay("79"), "08:00:00")
    add("89", relay("89"), "08:00:00")
    add("90", relay("90"), "10:40:00")
elif op == "go":
    add(sys.argv[3], relay(sys.argv[5]), sys.argv[4])
elif op == "system":
    add(sys.argv[3], f"changed the description\n{marker(sys.argv[5])}", sys.argv[4], system=True)
elif op == "label":
    issues = load(IP)
    names = issues[sys.argv[3]]["labels"]
    if sys.argv[4] == "add" and sys.argv[5] not in names:
        names.append(sys.argv[5])
    if sys.argv[4] == "remove" and sys.argv[5] in names:
        names.remove(sys.argv[5])
    save(IP, issues)
elif op == "labels":
    print(",".join(load(IP)[sys.argv[3]]["labels"]))
else:
    sys.exit(2)
