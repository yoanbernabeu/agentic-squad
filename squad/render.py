#!/usr/bin/env python3
"""Render the squad for one project.

Reads the project's `.factory/project.yaml` (and `.factory/policy.yaml` if present),
fills the {{placeholders}} of the kit's bots, labels and automations, and writes
everything the foreman installs into an output directory:

    <out>/project.yaml   <out>/policy.yaml   <out>/FLOW.md
    <out>/labels.yaml    <out>/automations.yaml
    <out>/comments.py    (the trusted-comments helper, copied as is)
    <out>/deps.py        (the topic-dependencies helper, copied as is: `forge.py issue-deps`)
    <out>/owner.py       (the owner's-topic check, copied as is: `forge.py issue-owner-topic`)
    <out>/forge.py       (the forge helper, copied as is: every forge call of the squad)
    <out>/forge_gitlab.py (the forge helper's GitLab backend, copied as is, loaded only for GitLab)
    <out>/split.py       (the split-plan helper, copied as is: `forge.py split-check`, `issue-split`, `issue-part`)
    <out>/forge.json     (the forge the helper talks to, from the profile's `forge` key)
    <out>/bin/squad      (the Go forge helper, copied from <kit>/bin/squad when the kit has it,
                          removed otherwise: forge.py hands its calls over to it, see #59)
    <out>/bots/<role>/SOUL.md     (role SOUL + COMMON.md, except for the foreman)

Usage: render.py --project <repo-clone> --out <dir> [--kit <kit-dir>] [--clone <path-on-server>]
       render.py --project <repo-clone> --print-home    (the squad's home: $HOME/.squad[-<bot_prefix>])
       render.py --project <repo-clone> --claim <dir>   (prints "absent" or "same", else refuses)
       render.py --project <repo-clone> --print-agents  (one line per bot, then per role's workers:
                                                         "bot|worker <TAB> <bot name> <TAB> <agent>")
Refuses an --out that holds another squad (another repo or bot_prefix in its project.yaml).
Fails loudly on a missing field or an unknown placeholder: a half-rendered SOUL is
worse than no SOUL.

When <kit>/bin/squad is there and has `render` (the Go port, #59), every call is handed over to
it, as `squad render <same arguments>`: same checks, messages, files and exit codes. This file's
own code runs when there is no binary, when it cannot be started or predates `render`, and when
SQUAD_RENDER_PYTHON=1 is set.
"""
import argparse
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import unicodedata

BINARY = pathlib.Path(__file__).resolve().parent.parent / "bin" / "squad"


def handover(argv):
    """Run `<kit>/bin/squad render <argv>` when the binary is there and has `render` (#59): its
    exit code. None, and the Python code runs, when SQUAD_RENDER_PYTHON=1 is set, when there is
    no binary, when it cannot be started, or when it predates `render` (`render --help` fails)."""
    if os.environ.get("SQUAD_RENDER_PYTHON") == "1" or not BINARY.is_file():
        return None
    try:
        probe = subprocess.run([str(BINARY), "render", "--help"], stdout=subprocess.DEVNULL,
                               stderr=subprocess.DEVNULL, check=False)
        if probe.returncode != 0:
            return None
        rc = subprocess.run([str(BINARY), "render", *argv], check=False).returncode
    except OSError:
        return None
    return 128 - rc if rc < 0 else rc


if __name__ == "__main__":
    # Before PyYAML and forge.py are imported: the binary needs neither.
    _rc = handover(sys.argv[1:])
    if _rc is not None:
        sys.exit(_rc)

import yaml  # noqa: E402

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))  # noqa: E402
from forge import GitHub, gitlab_url_ok  # noqa: E402  (the helper's own url rule and CLI)
import forge_gitlab  # noqa: E402  (GitLab's CLI)

PLACEHOLDER = re.compile(r"\{\{\s*([a-z_]+)\s*\}\}")
REQUIRED = ["repo", "product", "owner", "language", "agent", "model"]
PREFIX = re.compile(r"[a-z0-9]+(-[a-z0-9]+)*")
LANGUAGE_SHAPE = re.compile(r"L[LM]*(?:SL[LM]*)*")
# The forges forge.py has a backend for, and the instance URLs each one accepts (None: GitLab's
# url is required and checked by forge.py's own rule, https://<host>[:<port>][/<path>]).
FORGES = {"github": ("https://github.com",), "gitlab": None}
REPO = re.compile(r"[\w.-]+/[\w.-]+")
NESTED_REPO = re.compile(r"[\w.-]+(?:/[\w.-]+)+")
FORGE_DEFAULT = {"type": "github", "url": "https://github.com"}
# The policy's opt-in exception to product-go-no-go (#54), and the label it adds when on.
OWNER_TOPICS_KEY = "skip_for_owner_topics"
OWNER_TOPICS_RULE = "product-go-no-go"
OWNER_TOPICS_LABEL = ('  - { name: "owner:topic",               color: "0052cc", '
                      'description: "Added by the owner, by hand: my own topic (po may skip the Go)" }\n')
# An agent or model name of `roles`: it ends up in shell commands, so no space, quote or sign.
NAME = re.compile(r"[A-Za-z0-9][A-Za-z0-9._:/@+-]*")
NAME_RULE = "must be a name of letters, digits and . _ : / @ + - that starts with a letter or digit"
BOTS_DIR = pathlib.Path(__file__).resolve().parent / "bots"


def fail(msg):
    sys.exit(f"render: {msg}")


def language_shape(value):
    """Map each character to L (letter), M (combining mark), S (space, apostrophe, dash) or X."""
    def kind(c):
        if c in " '-":
            return "S"
        cat = unicodedata.category(c)
        return cat[0] if cat[0] in "LM" else "X"

    return "".join(kind(c) for c in value)


def check_owner_language(path, data):
    """`owner_language` is optional: null or blank means absent. Otherwise a language name."""
    value = data.get("owner_language")
    if value is None or (isinstance(value, str) and not value.strip()):
        return
    name = value.strip() if isinstance(value, str) else ""
    if not (1 <= len(name) <= 40 and LANGUAGE_SHAPE.fullmatch(language_shape(name))):
        fail(f"{path}: owner_language must be a language name (letters, spaces, apostrophes and dashes, "
             f"40 characters at most), got {value!r}")


# paths.tests is a folder (a string, a prefix of the paths, as always) or a list of patterns, each
# matched on the whole path by factory-guard: `*` and `?` match within one folder, a `**` folder any
# number of folders, and a pattern ending in `/` everything under that folder. The guard refuses
# the same patterns as check_tests: keep the two in step.
GLOB_RULE = ("`*` and `?` match within one folder, a `**` folder any number of folders, "
             "and a pattern ending in `/` everything under that folder")


def pattern_problem(g):
    """Why factory-guard cannot use g as a pattern of paths.tests, or None."""
    if not isinstance(g, str):
        return "it is not text"
    if not g:
        return "it is empty"
    if g.startswith("/"):
        return "it starts with /"
    if any(ord(c) < 32 or ord(c) == 127 for c in g):
        return "it holds a control character"
    if any(c in "[]{}\\" for c in g):
        return "it holds [ ] { } or \\ (only * ? and ** are special)"
    if all(c in "*?/" for c in g):
        return "it matches every path: it needs a character other than * ? and /"
    segs = (g[:-1] if g.endswith("/") else g).split("/")
    if "" in segs:
        return "it has an empty folder name (//)"
    if any("**" in x and x != "**" for x in segs):
        return "** must be a whole folder name, as in **/x or x/**"
    return None


def check_tests(path, data):
    """paths.tests: a folder or a non-empty list of patterns factory-guard can use."""
    paths = data.get("paths") or {}
    if not isinstance(paths, dict):
        return
    tests = paths.get("tests")
    if isinstance(tests, dict):
        fail(f"{path}: paths.tests must be a folder or a list of patterns, got {tests!r}")
    if not isinstance(tests, list):
        return
    if not tests:
        fail(f"{path}: paths.tests is an empty list: list at least one folder or pattern")
    for g in tests:
        why = pattern_problem(g)
        if why:
            fail(f"{path}: paths.tests has a pattern factory-guard cannot use, {g!r}: {why}")


def example_of(g):
    """A file a pattern of paths.tests matches, for the bots' examples."""
    if g.endswith("/**"):
        g = g[:-2]
    if g.endswith("/"):
        g += "a.sh"
    return g.replace("**/", "").replace("*", "a").replace("?", "a")


def tests_values(paths):
    """The placeholders of the tests lane. A string reads as it always did."""
    tests = paths.get("tests") or "tests/"
    if not isinstance(tests, list):
        return {"tests": tests, "tests_lane": f"`{tests}`", "tests_fixtures": f"`{tests}fixtures/`",
                "tests_example": f"`{tests}a.sh`", "tests_rule": f"its path starts with `{tests}`"}
    quoted = [f"`{g}`" for g in tests]
    folder = next((g for g in tests if g.endswith("/") and not any(c in g for c in "*?")), "")
    return {
        "tests": ", ".join(tests),
        "tests_lane": f"the tests lane ({', '.join(quoted)})",
        "tests_fixtures": f"`{folder}fixtures/`" if folder else "a `fixtures/` folder of the tests lane",
        "tests_example": f"`{example_of(folder or tests[0])}`",
        "tests_rule": f"its path matches a pattern of the tests lane, {' or '.join(quoted)} ({GLOB_RULE})",
    }


def owner_language(p):
    """The language of the bots' messages to the owner in Orca: owner_language, else language."""
    value = p.get("owner_language")
    if isinstance(value, str) and value.strip():
        return value.strip()
    return p["language"]


def is_split(p):
    return str(owner_language(p)).strip() != str(p["language"]).strip()


def blank(value):
    return value is None or (isinstance(value, str) and not value.strip())


def forge_of(path, data):
    """The profile's `forge` mapping, checked: {"type": ..., "url": ...}. Absent or blank: GitHub."""
    value = data.get("forge")
    if value is None:
        return dict(FORGE_DEFAULT)
    if not isinstance(value, dict):
        fail(f"{path}: forge must be a mapping with type and url, got {value!r}")
    extra = sorted(str(k) for k in value if k not in ("type", "url"))
    if extra:
        fail(f"{path}: forge has an unknown key {extra[0]!r} (only type and url)")
    kind = FORGE_DEFAULT["type"] if blank(value.get("type")) else value["type"]
    if not isinstance(kind, str) or kind not in FORGES:
        fail(f"{path}: forge.type {kind!r} is not supported (supported: {', '.join(sorted(FORGES))})")
    if FORGES[kind] is None:
        url = value.get("url")
        if blank(url):
            fail(f"{path}: forge.url is required for {kind}: https://<host>[:<port>][/<path>]")
        if not gitlab_url_ok(url):
            fail(f"{path}: forge.url {url!r} is not supported for {kind} "
                 f"(expected https://<host>[:<port>][/<path>], with no trailing /, user, query or fragment)")
        return {"type": kind, "url": url}
    url = FORGES[kind][0] if blank(value.get("url")) else value["url"]
    if url not in FORGES[kind]:
        fail(f"{path}: forge.url {url!r} is not supported for {kind} (supported: {', '.join(FORGES[kind])})")
    return {"type": kind, "url": url}


def forge_values(p):
    """The forge-neutral placeholders: GitHub's values reproduce the kit's text before #45."""
    forge, repo = forge_of("project.yaml", p), p["repo"]
    if forge["type"] == "gitlab":
        return {
            "forge_name": "GitLab",
            "forge_cli": forge_gitlab.CLI,
            "issue_url": f"{forge['url']}/{repo}/-/issues/",
            "trusted_authors": "`DEVELOPER`, `MAINTAINER` or `OWNER` on the project (the Developer role or "
                               "above, given directly or inherited from a group)",
            "squad_authors": "`OWNER` or `MAINTAINER` (owner's token) or as `DEVELOPER` or above (a dedicated "
                             "bot account, a member of the project)",
            "forge_terms": " This repo is a GitLab project: a PR is a merge request, and an issue or PR number "
                           "(`<n>`, `#<n>`) is its iid, the number GitLab shows in the project, never its global id.",
        }
    return {
        "forge_name": "GitHub",
        "forge_cli": GitHub.CLI,
        "issue_url": f"https://github.com/{repo}/issues/",
        "trusted_authors": "`OWNER`, `MEMBER` or `COLLABORATOR` on the repo",
        "squad_authors": "`OWNER` (owner's token) or as `COLLABORATOR`/`MEMBER` (a dedicated bot account)",
        "forge_terms": "",
    }


EVERY_MINUTES = (1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30, 60)
# The triggers when schedule.every_minutes is absent: the kit's defaults.
TRIGGERS_DEFAULT = {"trigger_default": "*/3 * * * *", "trigger_relay": "*/2 * * * *", "trigger_triage": "*/10 * * * *"}


def every_minutes_of(path, data):
    """schedule.every_minutes, checked: None when absent (null and empty mean absent)."""
    value = data.get("schedule")
    if value is None:
        return None
    if not isinstance(value, dict):
        fail(f"{path}: schedule must be a mapping with every_minutes, got {value!r}")
    extra = sorted(str(k) for k in value if k != "every_minutes")
    if extra:
        fail(f"{path}: schedule has an unknown key {extra[0]!r} (only every_minutes)")
    n = value.get("every_minutes")
    if n is None:
        return None
    if isinstance(n, bool) or not isinstance(n, int) or n not in EVERY_MINUTES:
        allowed = ", ".join(str(x) for x in EVERY_MINUTES[:-1]) + f" or {EVERY_MINUTES[-1]}"
        fail(f"{path}: schedule.every_minutes must be one of {allowed}, got {n!r}")
    return n


LOCK_TIMEOUT_DEFAULT = 6
LOCK_TIMEOUT_MAX = 168
# "Stale locks" runs every 10 minutes, or every schedule.every_minutes when that is larger.
TRIGGER_STALE_MIN = 10


def lock_timeout_hours_of(path, data):
    """lock_timeout_hours, checked: 6 when absent or null; 0 turns the check off."""
    value = data.get("lock_timeout_hours")
    if value is None:
        return LOCK_TIMEOUT_DEFAULT
    if isinstance(value, bool) or not isinstance(value, int) or not 0 <= value <= LOCK_TIMEOUT_MAX:
        fail(f"{path}: lock_timeout_hours must be a whole number of hours from 1 to {LOCK_TIMEOUT_MAX}, "
             f"or 0 to turn the check off, got {value!r}")
    return value


def cron_of(n):
    return "* * * * *" if n == 1 else "0 * * * *" if n == 60 else f"*/{n} * * * *"


def triggers(data):
    """The trigger placeholders: the defaults, or one cron for all the work automations when the
    key is set; "Stale locks" runs every 10 minutes, or every every_minutes when that is larger."""
    n = every_minutes_of("project.yaml", data)
    if n is None:
        out = dict(TRIGGERS_DEFAULT)
    else:
        out = {k: cron_of(n) for k in TRIGGERS_DEFAULT}
    out["trigger_stale"] = cron_of(max(n or 0, TRIGGER_STALE_MIN))
    return out


def all_bots():
    """The kit's bots: the folder names of squad/bots/, sorted (the foreman included)."""
    return sorted(d.name for d in BOTS_DIR.iterdir() if d.is_dir())


def role_names():
    """The roles: the bots except the foreman, which is created by hand and starts no workers."""
    return [b for b in all_bots() if b != "foreman"]


def check_name(path, where, value):
    if not (isinstance(value, str) and NAME.fullmatch(value)):
        fail(f"{path}: {where} {NAME_RULE}, got {value!r}")


def check_roles(path, data):
    """`roles` is optional (null means absent): per role, agent, model and workers.{agent,model}."""
    value = data.get("roles")
    if value is None:
        return
    if not isinstance(value, dict):
        fail(f"{path}: roles must be a mapping of role names, got {value!r}")
    roles = role_names()
    for role in sorted(value, key=str):
        if role == "foreman":
            fail(f"{path}: roles.foreman cannot be set: the foreman is created by hand in Orca and starts no workers")
        if not isinstance(role, str) or role not in roles:
            fail(f"{path}: roles has an unknown role {role!r} (roles: {', '.join(roles)})")
        conf = value[role]
        if not isinstance(conf, dict):
            fail(f"{path}: roles.{role} must be a mapping with agent, model or workers, got {conf!r}")
        for key in sorted(conf, key=str):
            if key in ("agent", "model"):
                check_name(path, f"roles.{role}.{key}", conf[key])
            elif key == "workers":
                workers = conf[key]
                if not isinstance(workers, dict):
                    fail(f"{path}: roles.{role}.workers must be a mapping with agent or model, got {workers!r}")
                for wkey in sorted(workers, key=str):
                    if wkey not in ("agent", "model"):
                        fail(f"{path}: roles.{role}.workers has an unknown key {wkey!r} (only agent and model)")
                    check_name(path, f"roles.{role}.workers.{wkey}", workers[wkey])
            else:
                fail(f"{path}: roles.{role} has an unknown key {key!r} (only agent, model and workers)")


def role_setup(p, role):
    """A role's (bot agent, bot model, worker agent, worker model), the defaults filling the gaps.

    The foreman's bot agent and model are always the defaults."""
    conf = {} if role == "foreman" else ((p.get("roles") or {}).get(role) or {})
    workers = conf.get("workers") or {}
    bot_agent = conf.get("agent", p["agent"])
    bot_model = conf.get("model", p["model"])
    return bot_agent, bot_model, workers.get("agent", bot_agent), workers.get("model", bot_model)


def bot_agents(p):
    """The foreman's step-3 sentence: which agent each bot is created with."""
    default = p["agent"]
    items = [f"`{role_setup(p, r)[0]}` for `{bot_name(p, r)}`" for r in role_names() if role_setup(p, r)[0] != default]
    if not items:
        return f"`{default}` for every bot"
    return ", ".join(items) + f", and `{default}` for every other bot"


def load_project(path):
    if not path.exists():
        fail(f"{path} not found. Copy templates/.factory/project.yaml into the repo and fill it in.")
    data = yaml.safe_load(path.read_text()) or {}
    missing = [k for k in REQUIRED if not str(data.get(k) or "").strip()]
    if missing:
        fail(f"{path}: missing {', '.join(missing)}")
    forge = forge_of(path, data)
    repo = str(data["repo"])
    if forge["type"] == "gitlab":
        if not NESTED_REPO.fullmatch(repo) or any(part in (".", "..") for part in repo.split("/")):
            fail(f"{path}: repo must look like group/project or group/subgroup/.../project, got {data['repo']!r}")
    elif not REPO.fullmatch(repo):
        fail(f"{path}: repo must look like owner/name, got {data['repo']!r}")
    prefix = str(data.get("bot_prefix") or "")
    if prefix and not PREFIX.fullmatch(prefix):
        fail(f"{path}: bot_prefix must be lowercase letters, digits and dashes, got {prefix!r}")
    lines = data.get("large_diff_lines", 1000)
    if isinstance(lines, bool) or not isinstance(lines, int) or lines < 1:
        fail(f"{path}: large_diff_lines must be a positive whole number, got {lines!r}")
    every_minutes_of(path, data)
    lock_timeout_hours_of(path, data)
    check_owner_language(path, data)
    check_tests(path, data)
    check_roles(path, data)
    return data


def prefix_of(data):
    """The bot_prefix as the kit reads it: absent, null, false, 0 and "" are all no prefix."""
    return str(data.get("bot_prefix") or "")


def home_of(p):
    """The squad's own home: $HOME/.squad, or $HOME/.squad-<bot_prefix> for a prefixed squad."""
    home = os.environ.get("HOME") or fail("HOME is not set")
    prefix = prefix_of(p)
    return pathlib.Path(home) / (f".squad-{prefix}" if prefix else ".squad")


def identity(out):
    """The identity of a home: (repo, bot_prefix) of <out>/project.yaml.

    None when there is no project.yaml; ("?", "?") when it cannot be read or has no repo.
    """
    f = out / "project.yaml"
    if not f.exists():
        return None
    try:
        data = yaml.safe_load(f.read_text())
    except Exception:
        return ("?", "?")
    if not isinstance(data, dict) or not str(data.get("repo") or "").strip():
        return ("?", "?")
    return (str(data["repo"]), prefix_of(data))


def refuse(out, theirs, p):
    def show(repo, prefix):
        return f"repo {repo}, bot_prefix {prefix or 'none'}"

    fail(f"{out} holds another squad ({show(*theirs)}; this profile: {show(p['repo'], prefix_of(p))}): nothing written")


def guard(out, p, strict=False):
    """Refuse a home that holds another squad. strict: files with no project.yaml are refused too."""
    found = identity(out)
    if found is None:
        if strict and out.is_dir() and any(out.iterdir()):
            refuse(out, ("?", "?"), p)
        return "absent" if not out.is_dir() or not any(out.iterdir()) else "none"
    if found != (str(p["repo"]), prefix_of(p)):
        refuse(out, found, p)
    return "same"


def bot_name(p, role):
    """A role's bot name: `<bot_prefix>-<role>`, or just the role without a prefix."""
    prefix = p.get("bot_prefix") or ""
    return f"{prefix}-{role}" if prefix else role


def variables(p, clone, squad_home, kit):
    paths = p.get("paths") or {}
    cmds = p.get("commands") or {}
    release = p.get("release") or {}
    protected = paths.get("protected") or [".github/", ".factory/"]
    lang, owner, to_owner = p["language"], p["owner"], owner_language(p)
    forge = forge_values(p)
    on = forge["forge_name"]
    if is_split(p):
        language_rule = (
            f"You write **in {lang}**: issues, comments, PR descriptions and release notes. "
            f"You write to {owner} **in {to_owner}** in Orca. When you relay {owner}'s answer on {on}, "
            f"quote it word for word, in the language it was given; the rest of the comment is in {lang}."
        )
        owner_language_rule = f"I write to {owner} in {to_owner}, in Orca. Anything I write on {on} is in {lang}."
    else:
        language_rule = f"You write **in {lang}**: issues, comments, PR descriptions, release notes and messages in Orca."
        owner_language_rule = f"I write to {owner} in {lang}."
    steps = [cmds.get(k) for k in ("install", "check", "test", "build") if (cmds.get(k) or "").strip()]
    return {
        "repo": p["repo"],
        "repo_name": p["repo"].rsplit("/", 1)[1],
        "product": p["product"],
        "context": (p.get("context") or "").strip() or f"{p['product']} (no context given in .factory/project.yaml).",
        "owner": p["owner"],
        "language": p["language"],
        "language_rule": language_rule,
        "owner_language_rule": owner_language_rule,
        "timezone": p.get("timezone") or "UTC",
        "agent": p["agent"],
        "model": p["model"],
        "specs": paths.get("specs") or "specs/",
        "protected": ", ".join(f"`{x}`" for x in protected),
        "cmd_install": cmds.get("install") or "(none)",
        "cmd_check": cmds.get("check") or "(none)",
        "cmd_test": cmds.get("test") or fail("commands.test is required: the squad works test-first"),
        "cmd_build": cmds.get("build") or "(none)",
        "cmd_all": " && ".join(steps),
        "test_framework": p.get("test_framework") or "the project's test framework",
        "release_branch": release.get("branch") or "main",
        "merge": release.get("merge") or "rebase",
        "deploy": (release.get("deploy") or "").strip() or "Releases do not deploy anything.",
        "release_url": release.get("url") or "the product",
        "support_label": p.get("support_label") or "support",
        "clone": clone,
        "squad_home": squad_home,
        "kit": kit,
        "bot_prefix": p.get("bot_prefix") or "",
        "foreman": bot_name(p, "foreman"),
        "bot_agents": bot_agents(p),
        "large_diff_lines": p.get("large_diff_lines", 1000),
        "lock_timeout_hours": lock_timeout_hours_of("project.yaml", p),
        "bot_name_prefix": f"{p['bot_prefix']}-" if p.get("bot_prefix") else "",
        **tests_values(paths),
        **triggers(p),
        **forge,
    }


def owner_topics(data):
    """Whether the policy turns skip_for_owner_topics on. Refuses a value or a place it cannot take.

    The key is looked for on every mapping item of every top-level list; anything else is skipped.
    """
    where = f"policy.yaml: {OWNER_TOPICS_KEY}"
    found = set()
    sections = data.items() if isinstance(data, dict) else ()
    for section, items in sections:
        if not isinstance(items, list):
            continue
        for item in items:
            if not isinstance(item, dict) or OWNER_TOPICS_KEY not in item:
                continue
            rule = item.get("id")
            if not (isinstance(rule, str) and rule == OWNER_TOPICS_RULE):
                fail(f"{where} is only allowed on the rule {OWNER_TOPICS_RULE}, found on {rule!r} in {section!r}")
            value = item[OWNER_TOPICS_KEY]
            if value is not None and not isinstance(value, bool):
                fail(f"{where} must be true or false, got {value!r}")
            found.add(bool(value))
    if len(found) > 1:
        fail(f"{where} is set both on and off on two {OWNER_TOPICS_RULE} rules: keep one")
    return found == {True}


def load_policy(project, here, values):
    """The filled policy text and whether skip_for_owner_topics is on. Nothing is written."""
    policy = project / ".factory" / "policy.yaml"
    if not policy.exists():
        policy = here.parent / "templates" / ".factory" / "policy.yaml"
    text = fill(policy.read_text(), values, "policy.yaml")
    try:
        data = yaml.safe_load(text)  # must still parse once filled
    except yaml.YAMLError as e:
        fail(f"policy.yaml does not parse once filled: {' '.join(str(e).split())}")
    return text, owner_topics(data)


def fill(text, values, where):
    def sub(m):
        key = m.group(1)
        if key not in values:
            fail(f"{where}: unknown placeholder {{{{{key}}}}}")
        return str(values[key])

    return PLACEHOLDER.sub(sub, text)


def main():
    here = pathlib.Path(__file__).resolve().parent
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--project", required=True, type=pathlib.Path, help="clone of the target repo")
    ap.add_argument("--out", type=pathlib.Path)
    ap.add_argument("--print-home", action="store_true", help="check the profile and print the squad's home")
    ap.add_argument("--claim", type=pathlib.Path, help='print "absent" or "same" for a home, or refuse it')
    ap.add_argument("--print-agents", action="store_true", help="check the profile and print each bot's and workers' agent")
    ap.add_argument("--kit", default=str(here.parent), help="kit path, as the bots will see it")
    ap.add_argument("--clone", help="clone path, as the bots will see it (default: --project)")
    a = ap.parse_args()

    project_file = a.project / ".factory" / "project.yaml"
    p = load_project(project_file)
    if a.print_home:
        print(home_of(p))
        return
    if a.print_agents:
        bots = all_bots()
        for b in bots:
            print(f"bot\t{bot_name(p, b)}\t{role_setup(p, b)[0]}")
        for b in bots:
            if b != "foreman":
                print(f"worker\t{bot_name(p, b)}\t{role_setup(p, b)[2]}")
        return
    if a.claim:
        state = guard(a.claim, p, strict=True)
        print("same" if state == "same" else "absent")
        return
    if a.out is None:
        ap.error("--out is required")
    clone = a.clone or str(a.project.resolve())
    v = variables(p, clone, str(a.out), a.kit)
    policy_text, skip_owner_topics = load_policy(a.project, here, v)
    v["owner_topic_rule"] = ""
    if skip_owner_topics:
        section = (here / "bots" / "po" / "OWNER_TOPICS.md").read_text().rstrip("\n")
        v["owner_topic_rule"] = fill(section, v, "bots/po/OWNER_TOPICS.md")

    out = a.out
    guard(out, p)
    if (out / "bots").exists():
        shutil.rmtree(out / "bots")
    (out / "bots").mkdir(parents=True, exist_ok=True)

    roles = all_bots()
    for role in roles:
        # A role's SOUL and its COMMON part give its workers' agent and model; the foreman's, the defaults.
        rv = v
        if role != "foreman":
            _, _, worker_agent, worker_model = role_setup(p, role)
            rv = {**v, "agent": worker_agent, "model": worker_model}
        soul = fill((here / "bots" / role / "SOUL.md").read_text(), rv, f"bots/{role}/SOUL.md")
        if role != "foreman":
            soul = soul.rstrip() + "\n\n" + fill((here / "bots" / "COMMON.md").read_text(), rv, "COMMON.md")
        (out / "bots" / bot_name(p, role)).mkdir()
        (out / "bots" / bot_name(p, role) / "SOUL.md").write_text(soul)

    for name in ("labels.yaml", "automations.yaml", "FLOW.md"):
        text = fill((here / name).read_text(), v, name)
        if name == "labels.yaml" and skip_owner_topics:
            text = text.rstrip("\n") + "\n" + OWNER_TOPICS_LABEL
        if name.endswith(".yaml"):
            data = yaml.safe_load(text)  # must still parse once filled
            if name == "automations.yaml":
                for auto in data["automations"]:
                    if auto["bot"] not in roles:
                        fail(f"automations.yaml: unknown bot {auto['bot']!r}")
                    bot_model = role_setup(p, auto["bot"])[1]
                    if bot_model != p["model"]:
                        auto["model"] = bot_model
                    auto["bot"] = bot_name(p, auto["bot"])
                    if prefix_of(p):
                        auto["name"] = f"{prefix_of(p)}: {auto['name']}"
                header = "# Rendered by squad/render.py for " + p["repo"] + ". Edit the kit, not this file.\n"
                # Keep the kit's head comment (what a precheck does), which yaml.safe_dump drops.
                for line in text.split("\n"):
                    if not line.startswith("#"):
                        break
                    header += line + "\n"
                text = header + yaml.safe_dump(data, sort_keys=False, allow_unicode=True, width=200)
        (out / name).write_text(text)

    (out / "policy.yaml").write_text(policy_text)
    shutil.copyfile(project_file, out / "project.yaml")
    shutil.copyfile(here / "comments.py", out / "comments.py")
    (out / "comments.py").chmod(0o755)
    shutil.copyfile(here / "deps.py", out / "deps.py")
    (out / "deps.py").chmod(0o755)
    shutil.copyfile(here / "owner.py", out / "owner.py")
    (out / "owner.py").chmod(0o755)
    shutil.copyfile(here / "forge.py", out / "forge.py")
    (out / "forge.py").chmod(0o755)
    shutil.copyfile(here / "forge_gitlab.py", out / "forge_gitlab.py")
    (out / "forge_gitlab.py").chmod(0o755)
    shutil.copyfile(here / "split.py", out / "split.py")
    (out / "split.py").chmod(0o755)
    (out / "forge.json").write_text(json.dumps(forge_of(project_file, p)) + "\n")
    # The binary of this kit's release (install/squad-binary.sh), next to the forge.py it serves;
    # without one, none of an earlier kit stays.
    binary = here.parent / "bin" / "squad"
    if binary.is_file():
        (out / "bin").mkdir(exist_ok=True)
        shutil.copyfile(binary, out / "bin" / "squad.new")
        (out / "bin" / "squad.new").chmod(0o755)
        os.replace(out / "bin" / "squad.new", out / "bin" / "squad")
    elif (out / "bin" / "squad").exists():
        (out / "bin" / "squad").unlink()

    to_owner = f", to {p['owner']} in {owner_language(p)}" if is_split(p) else ""
    print(f"Rendered {len(roles)} bots for {p['repo']} into {out} (bots write in {p['language']}{to_owner}, model {p['model']}, foreman: {v['foreman']}).")


if __name__ == "__main__":
    main()
