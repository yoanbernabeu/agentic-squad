#!/usr/bin/env python3
"""The squad's one way to the forge: forge-neutral verbs, one backend per forge.

Usage:
    forge.py <verb> -R <owner>/<name> [args]
    (on GitLab, -R names the project's full path: group/project or group/subgroup/.../project)

Verbs (the arguments come in this order, options in any order after them):
    issue-next     -R <repo> --with <labels> --without <labels>
    issue-count    -R <repo> --with <labels> --any <labels> [--without <labels>]
    issue-claim    -R <repo> <n> --with <labels> [--any <labels>] [--without <labels>] --lock <label>
    issue-list     -R <repo>
    issue-search   -R <repo> --label <labels> [--search <words>]
    issue-view     -R <repo> <n>
    issue-deps     -R <repo> <n>   (trusted `Depends on #n` lines and their state, through deps.py)
    issue-labels   -R <repo> <n> [--remove <labels>] [--add <labels>]   (at least one)
    issue-body     -R <repo> <n> --body-file <file>
    issue-close    -R <repo> <n> --reason not-planned|completed
    cr-view        -R <repo> <n>
    cr-diff        -R <repo> <n>
    cr-checks      -R <repo> <n> [--watch]
    cr-ready       -R <repo> <n>
    cr-merge       -R <repo> <n> --method merge|rebase|squash
    cr-create      -R <repo> --base <branch> --head <branch> --title <title> --body-file <file> [--draft]
    release-create -R <repo> vX.Y.Z --notes-file <file>
    run-watch      -R <repo> <run-id>
    label-create   -R <repo> <name> --color <rrggbb> --description <text>
    comments       -R <repo> issue|pr <n>   (trusted authors only, through comments.py)
    comment-create -R <repo> issue|pr <n> --body-file <file>
    issue-create   -R <repo> --title <title> --body-file <file> [--label <labels>]
    cr-close       -R <repo> <n>
    run-list       -R <repo> [--branch <name>]   (the 20 newest runs, as JSON)

<labels> is a comma-separated list of label names (no whitespace, no `"`, no `,` in a name).
Every option value is one argument and never starts with `-`.

The forge is read from forge.json, next to this file: {"type": "github", "url": "https://github.com"}
or {"type": "gitlab", "url": "https://<host>[:<port>][/<path>]"} (gitlab.com or a self-hosted
instance). Nothing is guessed: a missing or wrong forge.json calls nothing. GitHub goes through
`gh`, one command per verb; GitLab goes through the `api` command of `glab`, from forge_gitlab.py, next to this file,
which is loaded only for GitLab and prints the same shapes as GitHub (numbers are iids).

issue-count counts the open issues with the --with labels and at least one --any label, leaving
out those with any --without label.

issue-claim takes the lock label of one issue, so that two runs never work on the same issue. It
holds an exclusive lock on claim.lock, next to this file, while it re-reads the issue (not the
search, which lags) and, when the issue is free, adds the --lock label. The issue is free when
it is open, carries every --with label, at least one --any label (when given), none of the
--without labels (when given) and not the --lock label. Note that issue-claim --with requires
every label listed, unlike issue-next, whose search matches any of them. It prints
"claimed #<n>" when it took the lock.

Exit codes: 2 on a usage error and 3 on a config error (nothing is called), 1 when the forge's
command cannot be started, otherwise the exit code of the forge's command (its stdin, stdout
and stderr are the helper's own). For issue-claim, exit 4 means the issue is not free (taken,
or not in the state asked), and nothing else. Unlike the other verbs, issue-claim never passes
the forge's exit code through: a failed read or edit exits 1. On GitLab, every verb exits 1 when
a `glab` call fails or answers an unexpected shape (cr-checks keeps 8 for pending checks).
"""
import fcntl
import importlib.util
import json
import os
import re
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
CONFIG = os.path.join(HERE, "forge.json")
CLAIM_LOCK = os.path.join(HERE, "claim.lock")
USAGE = "usage: forge.py <verb> -R <owner>/<name> [args] (see the head of forge.py for every verb)"

REPO = re.compile(r"[\w.-]+/[\w.-]+")
NESTED_REPO = re.compile(r"[\w.-]+(?:/[\w.-]+)+")   # GitLab only: group/subgroup/.../project
GITLAB_URL = re.compile(r"https://([A-Za-z0-9.-]+)(?::([1-9][0-9]{0,4}))?((?:/[A-Za-z0-9._~-]+)*)")
REPO_MESSAGE = "the repo must look like owner/name, got {!r}"
NUMBER = re.compile(r"[1-9][0-9]*")
TAG = re.compile(r"v[0-9]+\.[0-9]+\.[0-9]+")
COLOR = re.compile(r"[0-9a-fA-F]{6}")
LABEL = re.compile(r'[^\s",]+')


class Usage(Exception):
    pass


class ConfigError(Exception):
    pass


# --- Arguments --------------------------------------------------------------------------------

def number(value, what="number"):
    if not NUMBER.fullmatch(value):
        raise Usage(f"the {what} must be a positive whole number without leading zeros, got {value!r}")
    return value


def labels(value):
    names = value.split(",")
    if not all(LABEL.fullmatch(n) for n in names):
        raise Usage(f"labels must be comma-separated names, each non-empty, with no whitespace, '\"' or ',': got {value!r}")
    return names


def text(value):
    if not value:
        raise Usage("an option value must not be empty")
    return value


def any_text(value):
    return value


def tag(value):
    if not TAG.fullmatch(value):
        raise Usage(f"the tag must look like vX.Y.Z, got {value!r}")
    return value


def color(value):
    if not COLOR.fullmatch(value):
        raise Usage(f"the colour must be 6 hexadecimal digits, got {value!r}")
    return value


def label_name(value):
    if not LABEL.fullmatch(value):
        raise Usage(f"a label name must be non-empty, with no whitespace, '\"' or ',': got {value!r}")
    return value


def choice(*allowed):
    def check(value):
        if value not in allowed:
            raise Usage(f"expected one of {', '.join(allowed)}, got {value!r}")
        return value
    return check


def run_id(value):
    return number(value, "run id")


FLAG = object()

# verb: (positionals [(name, check)], options {option: (check or FLAG, required)})
VERBS = {
    "issue-next": ([], {"--with": (labels, True), "--without": (labels, True)}),
    "issue-count": ([], {"--with": (labels, True), "--any": (labels, True), "--without": (labels, False)}),
    "issue-claim": ([("n", number)], {"--with": (labels, True), "--any": (labels, False),
                                      "--without": (labels, False), "--lock": (label_name, True)}),
    "issue-list": ([], {}),
    "issue-search": ([], {"--label": (labels, True), "--search": (text, False)}),
    "issue-view": ([("n", number)], {}),
    "issue-deps": ([("n", number)], {}),
    "issue-labels": ([("n", number)], {"--remove": (labels, False), "--add": (labels, False)}),
    "issue-body": ([("n", number)], {"--body-file": (text, True)}),
    "issue-close": ([("n", number)], {"--reason": (choice("not-planned", "completed"), True)}),
    "cr-view": ([("n", number)], {}),
    "cr-diff": ([("n", number)], {}),
    "cr-checks": ([("n", number)], {"--watch": (FLAG, False)}),
    "cr-ready": ([("n", number)], {}),
    "cr-merge": ([("n", number)], {"--method": (choice("merge", "rebase", "squash"), True)}),
    "cr-create": ([], {"--base": (text, True), "--head": (text, True), "--title": (text, True),
                       "--body-file": (text, True), "--draft": (FLAG, False)}),
    "release-create": ([("tag", tag)], {"--notes-file": (text, True)}),
    "run-watch": ([("run_id", run_id)], {}),
    "label-create": ([("name", label_name)], {"--color": (color, True), "--description": (any_text, True)}),
    "comments": ([("kind", choice("issue", "pr")), ("n", number)], {}),
    "comment-create": ([("kind", choice("issue", "pr")), ("n", number)], {"--body-file": (text, True)}),
    "issue-create": ([], {"--title": (text, True), "--body-file": (text, True), "--label": (labels, False)}),
    "cr-close": ([("n", number)], {}),
    "run-list": ([], {"--branch": (text, False)}),
}


def parse(argv):
    """argv (without the program) → (verb, repo, {name: value}). Raises Usage."""
    if not argv:
        raise Usage("no verb given")
    verb = argv[0]
    if verb not in VERBS:
        raise Usage(f"unknown verb {verb!r}")
    if len(argv) < 3 or argv[1] != "-R":
        raise Usage("-R <owner>/<name> must come right after the verb")
    repo = argv[2]
    # A nested repo (group/sub/project) is GitLab's only: main() accepts it once forge.json says so.
    if repo.startswith("-") or not NESTED_REPO.fullmatch(repo) or any(p in (".", "..") for p in repo.split("/")):
        raise Usage(REPO_MESSAGE.format(repo))
    positionals, options = VERBS[verb]
    rest = argv[3:]
    args = {}
    for name, check in positionals:
        if not rest or rest[0].startswith("-"):
            raise Usage(f"{verb}: missing <{name}>")
        args[name] = check(rest.pop(0))
    while rest:
        opt = rest.pop(0)
        if opt not in options:
            raise Usage(f"{verb}: unexpected argument {opt!r}")
        if opt in args:
            raise Usage(f"{verb}: {opt} given twice")
        check, _ = options[opt]
        if check is FLAG:
            args[opt] = True
            continue
        if not rest:
            raise Usage(f"{verb}: {opt} needs a value")
        value = rest.pop(0)
        if value.startswith("-"):
            raise Usage(f"{verb}: the value of {opt} must not start with '-', got {value!r}")
        args[opt] = check(value)
    for opt, (check, required) in options.items():
        if required and opt not in args:
            raise Usage(f"{verb}: {opt} is required")
    if verb == "issue-labels" and "--add" not in args and "--remove" not in args:
        raise Usage("issue-labels: give --add, --remove or both")
    return verb, repo, args


# --- Config -----------------------------------------------------------------------------------

def gitlab_url_ok(url):
    """A GitLab instance url: https://<host>[:<port>][/<path>], no trailing /, user, query or fragment."""
    if not isinstance(url, str):
        return False
    m = GITLAB_URL.fullmatch(url)
    return bool(m) and (m.group(2) is None or 1 <= int(m.group(2)) <= 65535)


def load_config():
    """(type, url) of forge.json, next to this file. Raises ConfigError, never guesses."""
    try:
        with open(CONFIG, encoding="utf-8") as f:
            raw = f.read()
    except FileNotFoundError:
        raise ConfigError(f"{CONFIG} not found: render the squad again (render.sh)") from None
    except (OSError, UnicodeDecodeError) as e:
        raise ConfigError(f"{CONFIG} cannot be read ({type(e).__name__})") from None
    try:
        data = json.loads(raw)
    except ValueError:
        raise ConfigError(f"{CONFIG} is not valid JSON") from None
    if not isinstance(data, dict):
        raise ConfigError(f"{CONFIG} must hold a JSON object")
    if "type" not in data:
        raise ConfigError(f"{CONFIG} has no type")
    kind = data["type"]
    if not isinstance(kind, str) or kind not in BACKENDS:
        raise ConfigError(f"{CONFIG}: unknown forge type {json.dumps(kind)}; supported: {', '.join(sorted(BACKENDS))}")
    extra = sorted(set(data) - {"type", "url"})
    if extra:
        raise ConfigError(f"{CONFIG}: unknown key {json.dumps(extra[0])}")
    url = data.get("url")
    BACKENDS[kind].check_url(kind, url)
    return kind, url


# --- Backends: one class per forge ------------------------------------------------------------

class GitHub:
    """GitHub, through the gh CLI. The JSON shapes the bots read are gh's field names."""

    URLS = ("https://github.com",)
    CLI = "gh"   # the forge's command line tool, named in the rendered instructions
    ISSUE_FIELDS = "number,title,body,author,labels,state"
    CR_FIELDS = "number,title,body,author,labels,state,headRefName,isDraft"
    REASONS = {"not-planned": "not planned", "completed": "completed"}

    @classmethod
    def check_url(cls, kind, url):
        if url not in cls.URLS:
            raise ConfigError(f"{CONFIG}: url {json.dumps(url)} is not supported for {kind}; "
                              f"supported: {', '.join(cls.URLS)}")

    @classmethod
    def load(cls, url):
        return cls

    @classmethod
    def command(cls, verb, repo, a):
        """The argv to run for a verb (a list, never a string)."""
        n = a.get("n")
        if verb == "comments":
            return [sys.executable, os.path.join(HERE, "comments.py"), "-R", repo, a["kind"], n]
        if verb == "issue-deps":
            return [sys.executable, os.path.join(HERE, "deps.py"), "-R", repo, n]
        if verb == "issue-next":
            search = f"label:{','.join(a['--with'])} -label:{','.join(a['--without'])}"
            return ["gh", "issue", "list", "-R", repo, "--state", "open", "--search", search,
                    "--json", "number", "-q", ".[0].number"]
        if verb == "issue-count":
            names = " or ".join(f'.name == "{name}"' for name in a["--any"])
            query = f"[.[] | select(any(.labels[]; {names}))] | length"
            if "--without" in a:
                skip = " or ".join(f'.name == "{name}"' for name in a["--without"])
                query = f"[.[] | select(any(.labels[]; {names})) | select(any(.labels[]; {skip}) | not)] | length"
            return ["gh", "issue", "list", "-R", repo, "--state", "open", "--label", ",".join(a["--with"]),
                    "--json", "labels", "-q", query]
        if verb == "issue-list":
            return ["gh", "issue", "list", "-R", repo, "--state", "open", "--limit", "1000",
                    "--json", "number,labels,body"]
        if verb == "issue-search":
            argv = ["gh", "issue", "list", "-R", repo, "--label", ",".join(a["--label"])]
            if "--search" in a:
                argv += ["--search", a["--search"]]
            return argv
        if verb == "issue-view":
            return ["gh", "issue", "view", n, "-R", repo, "--json", cls.ISSUE_FIELDS]
        if verb == "issue-labels":
            argv = ["gh", "issue", "edit", n, "-R", repo]
            if "--remove" in a:
                argv += ["--remove-label", ",".join(a["--remove"])]
            if "--add" in a:
                argv += ["--add-label", ",".join(a["--add"])]
            return argv
        if verb == "issue-body":
            return ["gh", "issue", "edit", n, "-R", repo, "--body-file", a["--body-file"]]
        if verb == "issue-close":
            return ["gh", "issue", "close", n, "-R", repo, "--reason", cls.REASONS[a["--reason"]]]
        if verb == "cr-view":
            return ["gh", "pr", "view", n, "-R", repo, "--json", cls.CR_FIELDS]
        if verb == "cr-diff":
            return ["gh", "pr", "diff", n, "-R", repo]
        if verb == "cr-checks":
            return ["gh", "pr", "checks", n, "-R", repo] + (["--watch"] if a.get("--watch") else [])
        if verb == "cr-ready":
            return ["gh", "pr", "ready", n, "-R", repo]
        if verb == "cr-merge":
            return ["gh", "pr", "merge", n, "-R", repo, f"--{a['--method']}", "--delete-branch"]
        if verb == "cr-create":
            argv = ["gh", "pr", "create", "-R", repo, "--base", a["--base"], "--head", a["--head"],
                    "--title", a["--title"], "--body-file", a["--body-file"]]
            return argv + (["--draft"] if a.get("--draft") else [])
        if verb == "release-create":
            return ["gh", "release", "create", a["tag"], "-R", repo, "--notes-file", a["--notes-file"]]
        if verb == "run-watch":
            return ["gh", "run", "watch", a["run_id"], "-R", repo]
        if verb == "label-create":
            return ["gh", "label", "create", a["name"], "-R", repo, "--color", a["--color"],
                    "--description", a["--description"], "--force"]
        if verb == "comment-create":
            return ["gh", a["kind"], "comment", n, "-R", repo, "--body-file", a["--body-file"]]
        if verb == "issue-create":
            argv = ["gh", "issue", "create", "-R", repo, "--title", a["--title"], "--body-file", a["--body-file"]]
            return argv + (["--label", ",".join(a["--label"])] if "--label" in a else [])
        if verb == "cr-close":
            return ["gh", "pr", "close", n, "-R", repo]
        if verb == "run-list":
            argv = ["gh", "run", "list", "-R", repo, "--limit", "20",
                    "--json", "databaseId,workflowName,headBranch,status,conclusion,createdAt,url"]
            return argv + (["--branch", a["--branch"]] if "--branch" in a else [])
        raise AssertionError(verb)

    @classmethod
    def claim_read(cls, repo, n):
        """argv that prints the issue's state and labels (a read, not the search)."""
        return ["gh", "issue", "view", n, "-R", repo, "--json", "state,labels"]

    @classmethod
    def claim_edit(cls, repo, n, lock):
        """argv that adds the lock label to the issue."""
        return ["gh", "issue", "edit", n, "-R", repo, "--add-label", lock]

    @staticmethod
    def claim_state(raw):
        """gh's JSON → (open, [label names]). Raises ValueError on an unexpected shape."""
        data = json.loads(raw)
        if not isinstance(data, dict) or not isinstance(data.get("labels"), list):
            raise ValueError("unexpected issue shape")
        names = [x["name"] for x in data["labels"] if isinstance(x, dict) and isinstance(x.get("name"), str)]
        return str(data.get("state", "")).upper() == "OPEN", names


class GitLabLoader:
    """GitLab: its url is checked here; its code, forge_gitlab.py, is loaded only for GitLab."""

    MODULE = os.path.join(HERE, "forge_gitlab.py")

    @staticmethod
    def check_url(kind, url):
        if not gitlab_url_ok(url):
            raise ConfigError(f"{CONFIG}: url {json.dumps(url)} is not supported for {kind}; "
                              f"expected https://<host>[:<port>][/<path>], with no trailing /, user, query or fragment")

    @classmethod
    def load(cls, url):
        if not os.path.isfile(cls.MODULE):
            raise ConfigError(f"{cls.MODULE} not found: the GitLab backend is missing, render the squad again (render.sh)")
        spec = importlib.util.spec_from_file_location("forge_gitlab", cls.MODULE)
        module = importlib.util.module_from_spec(spec)
        sys.modules["forge_gitlab"] = module
        try:
            spec.loader.exec_module(module)
        except Exception as e:
            raise ConfigError(f"{cls.MODULE} cannot be loaded ({type(e).__name__})") from None
        return module.GitLab(url, claim_lock=CLAIM_LOCK, not_free=not_free)


BACKENDS = {"github": GitHub, "gitlab": GitLabLoader}


# --- Main -------------------------------------------------------------------------------------

def not_free(is_open, names, a):
    """The reason the issue is not free (the first that applies), or None when it is free."""
    if not is_open:
        return "closed"
    for name in a["--with"]:
        if name not in names:
            return f"missing {name}"
    if "--any" in a and not any(name in names for name in a["--any"]):
        return f"none of {','.join(a['--any'])}"
    for name in a.get("--without", []):
        if name in names:
            return f"has {name}"
    if a["--lock"] in names:
        return f"locked by {a['--lock']}"
    return None


def claim(backend, repo, a):
    """issue-claim: 0 claimed, 4 not free, 1 on any forge failure (never the forge's own code)."""
    n = a["n"]
    try:
        fd = os.open(CLAIM_LOCK, os.O_RDWR | os.O_CREAT, 0o600)
    except OSError as e:
        sys.stderr.write(f"forge: issue-claim: cannot open {CLAIM_LOCK}: {e.strerror or type(e).__name__}\n")
        return 1
    try:
        fcntl.flock(fd, fcntl.LOCK_EX)
        if hasattr(backend, "claim_locked"):
            return backend.claim_locked(repo, a)
        read = backend.claim_read(repo, n)
        try:
            proc = subprocess.run(read, check=False, stdout=subprocess.PIPE)
        except OSError as e:
            sys.stderr.write(f"forge: could not run {read[0]}: {e.strerror or type(e).__name__}\n")
            return 1
        if proc.returncode != 0:
            sys.stderr.write(f"forge: issue-claim: could not read #{n}\n")
            return 1
        try:
            is_open, names = backend.claim_state(proc.stdout)
        except (ValueError, TypeError, KeyError):
            sys.stderr.write(f"forge: issue-claim: could not read #{n}: unexpected answer\n")
            return 1
        reason = not_free(is_open, names, a)
        if reason:
            sys.stderr.write(f"forge: issue-claim: #{n} is not free ({reason})\n")
            return 4
        edit = backend.claim_edit(repo, n, a["--lock"])
        try:
            proc = subprocess.run(edit, check=False, stdout=sys.stderr.fileno())
        except OSError as e:
            sys.stderr.write(f"forge: could not run {edit[0]}: {e.strerror or type(e).__name__}\n")
            return 1
        if proc.returncode != 0:
            sys.stderr.write(f"forge: issue-claim: could not add {a['--lock']} to #{n}\n")
            return 1
        print(f"claimed #{n}", flush=True)
        return 0
    finally:
        os.close(fd)


def main(argv):
    try:
        verb, repo, args = parse(argv)
    except Usage as e:
        sys.stderr.write(f"forge: {e}\n{USAGE}\n")
        return 2
    nested = repo.count("/") > 1
    try:
        kind, url = load_config()
    except ConfigError as e:
        if nested:   # not valid on every forge: the arguments are wrong first
            sys.stderr.write(f"forge: {REPO_MESSAGE.format(repo)}\n{USAGE}\n")
            return 2
        sys.stderr.write(f"forge: {e}\n")
        return 3
    if nested and kind != "gitlab":
        sys.stderr.write(f"forge: {REPO_MESSAGE.format(repo)}\n{USAGE}\n")
        return 2
    try:
        backend = BACKENDS[kind].load(url)
    except ConfigError as e:
        sys.stderr.write(f"forge: {e}\n")
        return 3
    if verb == "issue-claim":
        return claim(backend, repo, args)
    if hasattr(backend, "run"):
        return backend.run(verb, repo, args)
    command = backend.command(verb, repo, args)
    try:
        proc = subprocess.run(command, check=False)
    except OSError as e:
        sys.stderr.write(f"forge: could not run {command[0]}: {e.strerror or type(e).__name__}\n")
        return 1
    rc = proc.returncode
    return 128 - rc if rc < 0 else rc


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
