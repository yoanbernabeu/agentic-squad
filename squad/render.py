#!/usr/bin/env python3
"""Render the squad for one project.

Reads the project's `.factory/project.yaml` (and `.factory/policy.yaml` if present),
fills the {{placeholders}} of the kit's bots, labels and automations, and writes
everything the foreman installs into an output directory:

    <out>/project.yaml   <out>/policy.yaml   <out>/FLOW.md
    <out>/labels.yaml    <out>/automations.yaml
    <out>/comments.py    (the trusted-comments helper, copied as is)
    <out>/deps.py        (the topic-dependencies helper, copied as is: `forge.py issue-deps`)
    <out>/forge.py       (the forge helper, copied as is: every forge call of the squad)
    <out>/forge_gitlab.py (the forge helper's GitLab backend, copied as is, loaded only for GitLab)
    <out>/forge.json     (the forge the helper talks to, from the profile's `forge` key)
    <out>/bots/<role>/SOUL.md     (role SOUL + COMMON.md, except for the foreman)

Usage: render.py --project <repo-clone> --out <dir> [--kit <kit-dir>] [--clone <path-on-server>]
       render.py --project <repo-clone> --print-home    (the squad's home: $HOME/.squad[-<bot_prefix>])
       render.py --project <repo-clone> --claim <dir>   (prints "absent" or "same", else refuses)
Refuses an --out that holds another squad (another repo or bot_prefix in its project.yaml).
Fails loudly on a missing field or an unknown placeholder: a half-rendered SOUL is
worse than no SOUL.
"""
import argparse
import json
import os
import pathlib
import re
import shutil
import sys
import unicodedata

import yaml

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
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


def triggers(data):
    """The three trigger placeholders: the defaults, or one cron for all when the key is set."""
    n = every_minutes_of("project.yaml", data)
    if n is None:
        return dict(TRIGGERS_DEFAULT)
    cron = "* * * * *" if n == 1 else "0 * * * *" if n == 60 else f"*/{n} * * * *"
    return {k: cron for k in TRIGGERS_DEFAULT}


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
    check_owner_language(path, data)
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
        "tests": paths.get("tests") or "tests/",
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
        "large_diff_lines": p.get("large_diff_lines", 1000),
        **triggers(p),
        **forge,
    }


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
    ap.add_argument("--kit", default=str(here.parent), help="kit path, as the bots will see it")
    ap.add_argument("--clone", help="clone path, as the bots will see it (default: --project)")
    a = ap.parse_args()

    project_file = a.project / ".factory" / "project.yaml"
    p = load_project(project_file)
    if a.print_home:
        print(home_of(p))
        return
    if a.claim:
        state = guard(a.claim, p, strict=True)
        print("same" if state == "same" else "absent")
        return
    if a.out is None:
        ap.error("--out is required")
    clone = a.clone or str(a.project.resolve())
    v = variables(p, clone, str(a.out), a.kit)

    out = a.out
    guard(out, p)
    if (out / "bots").exists():
        shutil.rmtree(out / "bots")
    (out / "bots").mkdir(parents=True, exist_ok=True)

    common = fill((here / "bots" / "COMMON.md").read_text(), v, "COMMON.md")
    roles = sorted(d.name for d in (here / "bots").iterdir() if d.is_dir())
    for role in roles:
        soul = fill((here / "bots" / role / "SOUL.md").read_text(), v, f"bots/{role}/SOUL.md")
        if role != "foreman":
            soul = soul.rstrip() + "\n\n" + common
        (out / "bots" / bot_name(p, role)).mkdir()
        (out / "bots" / bot_name(p, role) / "SOUL.md").write_text(soul)

    for name in ("labels.yaml", "automations.yaml", "FLOW.md"):
        text = fill((here / name).read_text(), v, name)
        if name.endswith(".yaml"):
            data = yaml.safe_load(text)  # must still parse once filled
            if name == "automations.yaml":
                for auto in data["automations"]:
                    if auto["bot"] not in roles:
                        fail(f"automations.yaml: unknown bot {auto['bot']!r}")
                    auto["bot"] = bot_name(p, auto["bot"])
                    if prefix_of(p):
                        auto["name"] = f"{prefix_of(p)}: {auto['name']}"
                header = "# Rendered by squad/render.py for " + p["repo"] + ". Edit the kit, not this file.\n"
                text = header + yaml.safe_dump(data, sort_keys=False, allow_unicode=True, width=200)
        (out / name).write_text(text)

    policy = a.project / ".factory" / "policy.yaml"
    if not policy.exists():
        policy = here.parent / "templates" / ".factory" / "policy.yaml"
    policy_text = fill(policy.read_text(), v, "policy.yaml")
    yaml.safe_load(policy_text)  # must still parse once filled
    (out / "policy.yaml").write_text(policy_text)
    shutil.copyfile(project_file, out / "project.yaml")
    shutil.copyfile(here / "comments.py", out / "comments.py")
    (out / "comments.py").chmod(0o755)
    shutil.copyfile(here / "deps.py", out / "deps.py")
    (out / "deps.py").chmod(0o755)
    shutil.copyfile(here / "forge.py", out / "forge.py")
    (out / "forge.py").chmod(0o755)
    shutil.copyfile(here / "forge_gitlab.py", out / "forge_gitlab.py")
    (out / "forge_gitlab.py").chmod(0o755)
    (out / "forge.json").write_text(json.dumps(forge_of(project_file, p)) + "\n")

    to_owner = f", to {p['owner']} in {owner_language(p)}" if is_split(p) else ""
    print(f"Rendered {len(roles)} bots for {p['repo']} into {out} (bots write in {p['language']}{to_owner}, model {p['model']}, foreman: {v['foreman']}).")


if __name__ == "__main__":
    main()
