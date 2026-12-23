#!/usr/bin/env python3
"""The squad's one way to the forge: forge-neutral verbs, one backend per forge.

Usage:
    forge.py <verb> -R <owner>/<name> [args]
    (on GitLab, -R names the project's full path: group/project or group/subgroup/.../project)

Verbs (the arguments come in this order, options in any order after them):
    issue-next     -R <repo> --with <labels> --without <labels>
    issue-count    -R <repo> --with <labels> --any <labels> [--without <labels>]
    issue-claim    -R <repo> <n> --with <labels> [--any <labels>] [--without <labels>] --lock <label>
    issue-take     -R <repo> --any <labels> [--without <labels>] --lock <label>
    issue-taken    -R <repo> --any <labels> [--without <labels>] --lock <label>
    issue-list     -R <repo>
    issue-search   -R <repo> --label <labels> [--search <words>]
    issue-view     -R <repo> <n>
    issue-deps     -R <repo> <n>   (trusted `Depends on #n` lines and their state, through deps.py)
    issue-owner-topic -R <repo> <n>   (`yes` or `no`: the owner's own topic, through owner.py)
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
    issue-stale    -R <repo> --lock <label> --hours <n> --inputs <labels> --asked <label> --go <label> --no-go <label>
    issue-locked-at -R <repo> <n> --lock <label>
    comment-create -R <repo> issue|pr <n> --body-file <file>
    issue-create   -R <repo> --title <title> --body-file <file> [--label <labels>]
    cr-close       -R <repo> <n>
    run-list       -R <repo> [--branch <name>]   (the 20 newest runs, as JSON)
    release-queue  -R <repo> --steps <labels> --without <labels>
    split-check    -R <repo> <parent> <comment-id>   (`sha256=<hex>` of a trusted split plan, through split.py)
    issue-split    -R <repo> <parent>   (creates the sub-topics of the pinned, approved plan, through split.py)
    issue-part     -R <repo> <n>   (`part of #<p> piece <k> of <N>` or `none`, through split.py)

<labels> is a comma-separated list of label names (no whitespace, no `"`, no `,` in a name).
The label `owner:topic` is reserved for the owner, who adds it by hand: issue-labels --add and
issue-claim --lock refuse it, in any letter case (a usage error). Removing it is not refused.
The label `factory:human-owned` is reserved for the owner, who adds and removes it by hand when
taking a topic out of the squad: issue-labels --add and --remove and the --lock of issue-claim,
issue-take and issue-taken refuse it, in any letter case (a usage error). issue-claim, issue-take
and issue-taken never treat an issue carrying `factory:human-owned` as free, whatever --without says.
Every option value is one argument and never starts with `-`.

The forge is read from forge.json, next to this file: {"type": "github", "url": "https://github.com"}
or {"type": "gitlab", "url": "https://<host>[:<port>][/<path>]"} (gitlab.com or a self-hosted
instance). Nothing is guessed: a missing or wrong forge.json calls nothing. GitHub goes through
`gh`, one command per verb; GitLab goes through the `api` command of `glab`, from forge_gitlab.py, next to this file,
which is loaded only for GitLab and prints the same shapes as GitHub (numbers are iids).

When bin/squad, next to this file, is there (the Go port of this helper, #59, copied there by
render.py from the kit's release), every call is handed over to it, as `squad forge <same
arguments>`: same verbs, outputs and exit codes, on both forges. This file's own code runs when
there is no binary, when it cannot be started, and when SQUAD_FORGE_PYTHON=1 is set.

issue-count counts the open issues with the --with labels and at least one --any label, leaving
out those with any --without label.

issue-owner-topic prints `yes` only when the repo belongs to one person's account, #<n> is an
open issue that account opened, it carries `owner:topic`, and the last time that label was added
it was by that account, in person. Otherwise `no` (exit 0), or exit 1 when anything cannot be
read. It only reads, and fails closed.

issue-claim takes the lock label of one issue, so that two runs never work on the same issue. It
holds an exclusive lock on claim.lock, next to this file, while it re-reads the issue (not the
search, which lags) and, when the issue is free, adds the --lock label. The issue is free when
it is open, carries every --with label, at least one --any label (when given), none of the
--without labels (when given) and not the --lock label. Note that issue-claim --with requires
every label listed, unlike issue-next, whose search matches any of them. It prints
"claimed #<n>" when it took the lock.

issue-take is run by an automation's precheck, before its bot starts: it takes the oldest free
issue (the lowest number) carrying at least one --any label and locks it with the --lock label.
It lists the open issues of each --any label (not the search), then, under the same lock on
claim.lock as issue-claim, re-reads the candidates in ascending order with issue-claim's free test
(at least one --any label in place of --with) and adds the --lock label to the first free one. It
prints "claimed #<n>" and records the number in taken.json, next to this file: a JSON object whose
keys are the --any labels sorted and joined with ",", each value the issue numbers taken for that
key, oldest take first (a number is in the file at most once). For issue-take, exit 4 means no
free issue.

issue-taken is run by the bot: under the same lock, it goes through its key's list in taken.json,
newest take first, and re-reads each issue until one is its own (open, carrying the --lock label,
at least one --any label and none of the --without labels). It prints "#<n> <label>", <label>
being the first --any label the issue carries, and removes the number from the file. A number
that is not its own is dropped (its lock is released first when it was blocked or taken over after the take);
one that cannot be read is moved to the front of its list and skipped. For issue-taken, exit 4
means nothing was taken for the bot, and exit 1 that a number could not be read.

split-check reads one comment of <parent> (trusted authors only, as `comments`) and checks its
`factory-split` block (see split.py): it prints the block's hash, or refuses. issue-split holds
claim.lock for its whole run; it reads the last trusted `factory:split-plan` pin of the parent
(the escalation the owner's Go answered), refuses unless the parent is open with
factory:needs-human, human:go and factory:in-progress and without human:no-go and factory:split,
the escalation is unedited and the plan unchanged since, then creates the missing sub-topics
(no label), hands them over (factory:ready-for-spec, plus factory:blocked when one waits) and
posts one `### 🧩 Split into sub-topics` comment on the parent. It prints `#<m> <k>/<N> created`
or `#<m> <k>/<N> existing` per sub-topic; a re-run completes a split and creates none twice. It
is the only verb that writes a `Depends on`, a `Part of` or a `factory:part` line. issue-part
only reads: a body by a trusted author (the test of issue-deps) holding one `factory:part` marker.

issue-stale is run by the gatekeeper's "Stale locks" automation: it only reads. It lists the open
issues carrying the --lock label, skips those carrying factory:human-owned (case ignored),
reads the events of each other one (ascending number order) and takes
the time the lock was set: the created_at of the latest `labeled` event of the --lock label, or
`unknown` when there is none. A lock is stale when it is at least --hours hours old (`unknown` is
stale). Only for a stale lock it reads the trusted comments (through comments.py) and looks for
the markers `<!-- factory:stale-lock=<set> -->` (M), `<!-- factory:stale-relay=<set> -->` (R)
and `<!-- factory:stale-decided=<set> -->` (D), each on a line of its own, for this lock's <set>.
It prints at most one line per stale lock, `#<n> <action> <set> <age> <label>`, <age> in whole
minutes (`-` when unknown), <action> from the first case that applies: R → nothing; M, --asked
and --no-go → `no-go`; M, --asked and --go → `go` (<label>: the `factory:next` of the latest M,
or `-`); M, no --asked, no --go or --no-go and no D → `ask`; M otherwise → nothing; no M and
--asked → `escalate-relay`; otherwise `escalate` (<label>: the first --inputs label the issue
carries, or `-`). --hours is a whole number from 0 to 168; 0 turns the check off. Exit codes: 0
when at least one line is printed; 4 when there is nothing to do, or the check is off (--hours
0); 1 on a forge failure with nothing printed (a failed read of one issue is said on stderr and
that issue skipped); 3 on a config error, a GitLab forge.json included (the check runs on GitHub
only).

issue-locked-at prints the time the --lock label of #<n> was set, read as issue-stale reads it
(or `unknown`), and only reads: exit 0 when #<n> carries the lock; 4 when it does not (or is
closed), with nothing printed; 1 when the list or the events cannot be read; 3 on a config
error, a GitLab forge.json included.

release-queue prints the release queue, the topics with a recorded release Go in the order of
that Go, and only reads. It lists the open issues (the reads of issue-list) that carry at least
one --steps label and none of the --without labels, never one carrying `factory:human-owned` (in
any letter case), whatever --without says. For each, in ascending number, it reads the trusted
comments (the reads of `comments ... issue <n>`) and keeps the latest one holding a line that is
exactly `<!-- factory:release-go head=<h> -->` (whitespace around aside), <h> being 40 lowercase
hexadecimal characters. It prints one line per issue holding one, `#<n> <time> <h> <label>`:
<time> is that comment's created_at in UTC, written YYYY-MM-DDTHH:MM:SSZ (fractions of a second
dropped), and <label> the first --steps label, in --steps order, that the issue carries. Lines are
sorted by <time>, then by <n>. For release-queue, exit 0 means at least one line is printed, 4
none, and 1 that a read failed (nothing is printed on stdout).

Exit codes: 2 on a usage error and 3 on a config error (nothing is called), 1 when the forge's
command cannot be started, otherwise the exit code of the forge's command (its stdin, stdout
and stderr are the helper's own). For issue-claim, exit 4 means the issue is not free (taken,
or not in the state asked), and nothing else. Unlike the other verbs, issue-claim never passes
the forge's exit code through: a failed read or edit exits 1. On GitLab, every verb exits 1 when
a `glab` call fails or answers an unexpected shape (cr-checks keeps 8 for pending checks).
split-check and issue-split exit 5 when they refuse (nothing written, one
`forge: <verb>: refused: <reason>` line), and 1 when a forge call fails, on both forges.
"""
import datetime
import fcntl
import importlib.util
import json
import os
import re
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
CONFIG = os.path.join(HERE, "forge.json")
CLAIM_LOCK = os.path.join(HERE, "claim.lock")
QUEUE = os.path.join(HERE, "taken.json")
USAGE = "usage: forge.py <verb> -R <owner>/<name> [args] (see the head of forge.py for every verb)"

REPO = re.compile(r"[\w.-]+/[\w.-]+")
NESTED_REPO = re.compile(r"[\w.-]+(?:/[\w.-]+)+")   # GitLab only: group/subgroup/.../project
GITLAB_URL = re.compile(r"https://([A-Za-z0-9.-]+)(?::([1-9][0-9]{0,4}))?((?:/[A-Za-z0-9._~-]+)*)")
REPO_MESSAGE = "the repo must look like owner/name, got {!r}"
NUMBER = re.compile(r"[1-9][0-9]*")
TAG = re.compile(r"v[0-9]+\.[0-9]+\.[0-9]+")
COLOR = re.compile(r"[0-9a-fA-F]{6}")
LABEL = re.compile(r'[^\s",]+')
# Labels only the owner adds, by hand: forge.py never adds them (compared with casefold()).
RESERVED = ("owner:topic",)
# The label the owner puts on a topic taken out of the squad: forge.py never adds or removes it,
# and the lock verbs never treat an issue carrying it as free, whatever --without says.
HUMAN_OWNED = "factory:human-owned"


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


HOURS = re.compile(r"0|[1-9][0-9]*")


def hours(value):
    if not HOURS.fullmatch(value) or int(value) > 168:
        raise Usage(f"--hours must be a whole number from 0 to 168 without leading zeros, got {value!r}")
    return int(value)


def run_id(value):
    return number(value, "run id")


FLAG = object()

# verb: (positionals [(name, check)], options {option: (check or FLAG, required)})
VERBS = {
    "issue-next": ([], {"--with": (labels, True), "--without": (labels, True)}),
    "issue-count": ([], {"--with": (labels, True), "--any": (labels, True), "--without": (labels, False)}),
    "issue-claim": ([("n", number)], {"--with": (labels, True), "--any": (labels, False),
                                      "--without": (labels, False), "--lock": (label_name, True)}),
    "issue-take": ([], {"--any": (labels, True), "--without": (labels, False), "--lock": (label_name, True)}),
    "issue-taken": ([], {"--any": (labels, True), "--without": (labels, False), "--lock": (label_name, True)}),
    "issue-list": ([], {}),
    "issue-search": ([], {"--label": (labels, True), "--search": (text, False)}),
    "issue-view": ([("n", number)], {}),
    "issue-deps": ([("n", number)], {}),
    "issue-owner-topic": ([("n", number)], {}),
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
    "issue-stale": ([], {"--lock": (label_name, True), "--hours": (hours, True), "--inputs": (labels, True),
                         "--asked": (label_name, True), "--go": (label_name, True), "--no-go": (label_name, True)}),
    "issue-locked-at": ([("n", number)], {"--lock": (label_name, True)}),
    "comment-create": ([("kind", choice("issue", "pr")), ("n", number)], {"--body-file": (text, True)}),
    "issue-create": ([], {"--title": (text, True), "--body-file": (text, True), "--label": (labels, False)}),
    "cr-close": ([("n", number)], {}),
    "run-list": ([], {"--branch": (text, False)}),
    "release-queue": ([], {"--steps": (labels, True), "--without": (labels, True)}),
    "split-check": ([("parent", number), ("comment_id", number)], {}),
    "issue-split": ([("parent", number)], {}),
    "issue-part": ([("n", number)], {}),
}
SPLIT_VERBS = ("split-check", "issue-split", "issue-part")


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
    # Every path that adds a label: issue-labels --add, and the --lock of the lock verbs.
    added = args.get("--add", []) if verb == "issue-labels" else []
    if verb in ("issue-claim", "issue-take", "issue-taken"):
        added = [args["--lock"]]
    for name in added:
        if name.casefold() in RESERVED:
            raise Usage(f"{verb}: the label {name!r} (owner:topic) is reserved for the owner, who adds it by hand")
    changed = added + (args.get("--remove", []) if verb == "issue-labels" else [])
    for name in changed:
        if name.casefold() == HUMAN_OWNED:
            raise Usage(f"{verb}: the label {name!r} ({HUMAN_OWNED}) is reserved for the owner, "
                        "who adds and removes it by hand")
    if verb in ("issue-take", "issue-taken"):
        for opt in ("--any", "--without"):
            if args["--lock"] in args.get(opt, []):
                raise Usage(f"{verb}: the --lock label {args['--lock']} must not be in {opt}")
    if verb == "issue-stale":
        lock = args["--lock"]
        if lock in args["--inputs"]:
            raise Usage(f"{verb}: the --lock label {lock} must not be in --inputs")
        for opt in ("--asked", "--go", "--no-go"):
            if args[opt] == lock:
                raise Usage(f"{verb}: the --lock label {lock} must not be the {opt} label")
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
        if verb == "issue-owner-topic":
            return [sys.executable, os.path.join(HERE, "owner.py"), "-R", repo, n]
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

    @classmethod
    def take_list(cls, repo, label):
        """argv that lists the open issues carrying one label, with their labels (not the search)."""
        return ["gh", "issue", "list", "-R", repo, "--state", "open", "--label", label,
                "--limit", "1000", "--json", "number,labels"]

    @classmethod
    def take_release(cls, repo, n, lock):
        """argv that removes the lock label from the issue."""
        return ["gh", "issue", "edit", n, "-R", repo, "--remove-label", lock]

    @staticmethod
    def take_issues(raw):
        """gh's JSON list → [(number, [label names])]. Raises ValueError on an unexpected shape."""
        data = json.loads(raw)
        if not isinstance(data, list):
            raise ValueError("unexpected list shape")
        out = []
        for item in data:
            if not isinstance(item, dict) or not isinstance(item.get("labels"), list):
                raise ValueError("unexpected list shape")
            n = item.get("number")
            if type(n) is not int or n < 1:
                raise ValueError("unexpected list shape")
            out.append((n, [x["name"] for x in item["labels"] if isinstance(x, dict) and isinstance(x.get("name"), str)]))
        return out

    @classmethod
    def stale_events(cls, repo, n):
        """argv that prints the issue's events, every page (one JSON array per page)."""
        return ["gh", "api", "--paginate", f"repos/{repo}/issues/{n}/events"]

    @staticmethod
    def claim_state(raw):
        """gh's JSON → (open, [label names]). Raises ValueError on an unexpected shape."""
        data = json.loads(raw)
        if not isinstance(data, dict) or not isinstance(data.get("labels"), list):
            raise ValueError("unexpected issue shape")
        names = [x["name"] for x in data["labels"] if isinstance(x, dict) and isinstance(x.get("name"), str)]
        return str(data.get("state", "")).upper() == "OPEN", names


class GitHubSplit:
    """The GitHub adapter of split.py: `gh api` reads, and the write forms of issue-create,
    issue-labels and comment-create."""

    TRUSTED = ("OWNER", "MEMBER", "COLLABORATOR")

    def __init__(self, repo, split):
        self.repo = repo
        self.split = split

    def gh(self, argv):
        """gh's stdout (bytes). Raises split.NotFound on HTTP 404/410, split.Fail otherwise."""
        try:
            proc = subprocess.run(["gh", *argv], check=False, stdin=subprocess.DEVNULL,
                                  stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        except OSError as e:
            raise self.split.Fail(f"could not run gh: {e.strerror or type(e).__name__}") from None
        if proc.returncode != 0:
            err = proc.stderr.decode("utf-8", "replace")
            if "(HTTP 404)" in err or "(HTTP 410)" in err:
                raise self.split.NotFound()
            sys.stderr.write(err)
            raise self.split.Fail(f"gh exited with code {proc.returncode} on {argv[-1]}")
        return proc.stdout

    def json(self, argv):
        try:
            return json.loads(self.gh(argv).decode("utf-8"))
        except (UnicodeDecodeError, ValueError):
            raise self.split.Fail(f"unexpected answer: not JSON from {argv[-1]}") from None

    def pages(self, endpoint):
        try:
            return self.split.parse_pages(self.gh(["api", "--paginate", endpoint]).decode("utf-8"))
        except (self.split.GhError, UnicodeDecodeError) as e:
            raise self.split.Fail(f"unexpected answer from {endpoint}: {e}") from None

    def shape_comment(self, c):
        if not isinstance(c, dict) or type(c.get("id")) is not int:
            raise self.split.Fail("unexpected answer: a comment has no id")
        m = re.search(r"/issues/([1-9][0-9]*)$", str(c.get("issue_url") or ""))
        return {"id": c["id"], "issue": int(m.group(1)) if m else None,
                "trusted": c.get("author_association") in self.TRUSTED,
                "body": c.get("body") or "", "created_at": c.get("created_at"),
                "updated_at": c.get("updated_at") or c.get("created_at")}

    def shape_issue(self, i):
        if not isinstance(i, dict) or type(i.get("number")) is not int or not isinstance(i.get("labels"), list):
            raise self.split.Fail("unexpected answer: not an issue")
        return {"number": i["number"], "open": i.get("state") == "open",
                "labels": [x.get("name") for x in i["labels"] if isinstance(x, dict)],
                "body": i.get("body") or "", "created_at": i.get("created_at"),
                "pr": "pull_request" in i, "trusted": i.get("author_association") in self.TRUSTED}

    def comment(self, parent, cid):
        return self.shape_comment(self.json(["api", f"repos/{self.repo}/issues/comments/{cid}"]))

    def comments(self, n):
        return [self.shape_comment(c) for c in self.pages(f"repos/{self.repo}/issues/{n}/comments")]

    def issue(self, n):
        return self.shape_issue(self.json(["api", f"repos/{self.repo}/issues/{n}"]))

    @staticmethod
    def body_trusted(item):
        return item["trusted"]

    def issues_since(self, since):
        items = self.pages(f"repos/{self.repo}/issues?state=all&since={since}&per_page=100")
        return [x for x in (self.shape_issue(i) for i in items) if not x["pr"]]

    def plan_url(self, parent, cid):
        return f"https://github.com/{self.repo}/issues/{parent}#issuecomment-{cid}"

    def body_file(self, body):
        fd, path = tempfile.mkstemp(prefix="forge-split-", suffix=".md")
        with os.fdopen(fd, "w", encoding="utf-8") as f:
            f.write(body)
        return path

    def write(self, verb, args, body=None):
        path = self.body_file(body) if body is not None else None
        try:
            if path:
                args["--body-file"] = path
            return self.gh(GitHub.command(verb, self.repo, args)[1:]).decode("utf-8", "replace")
        except self.split.NotFound:
            raise self.split.Fail(f"{verb}: not found") from None
        finally:
            if path:
                os.unlink(path)

    def create_issue(self, title, body):
        out = self.write("issue-create", {"--title": title}, body)
        m = re.search(r"/issues/([1-9][0-9]*)\s*$", out)
        if not m:
            raise self.split.Fail("unexpected answer: gh issue create printed no issue URL")
        return int(m.group(1))

    def add_labels(self, n, names):
        self.write("issue-labels", {"n": str(n), "--add": names})

    def create_comment(self, n, body):
        self.write("comment-create", {"kind": "issue", "n": str(n)}, body)


def split_verb(verb, kind, backend, repo, a):
    """split-check, issue-split and issue-part, on either forge (their logic is split.py's)."""
    path = os.path.join(HERE, "split.py")
    try:
        spec = importlib.util.spec_from_file_location("split", path)
        split = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(split)
    except Exception as e:
        sys.stderr.write(f"forge: {path} cannot be loaded ({type(e).__name__}): render the squad again (render.sh)\n")
        return 3
    fx = backend.split_adapter(repo, split) if kind == "gitlab" else GitHubSplit(repo, split)
    try:
        if verb == "split-check":
            out = split.split_check(fx, a["parent"], a["comment_id"])
        elif verb == "issue-part":
            out = split.issue_part(fx, a["n"])
        else:
            fd = open_lock(verb)
            if fd is None:
                return 1
            try:
                fcntl.flock(fd, fcntl.LOCK_EX)
                out = split.issue_split(fx, a["parent"])
            finally:
                os.close(fd)
    except split.Refused as e:
        sys.stderr.write(f"forge: {verb}: refused: {e}\n")
        return 5
    except (split.Fail, split.NotFound) as e:
        sys.stderr.write(f"forge: {verb}: {e or 'not found'}\n")
        return 1
    sys.stdout.buffer.write(out.encode("utf-8"))
    sys.stdout.flush()
    return 0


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
    if HUMAN_OWNED in names:
        return f"has {HUMAN_OWNED}"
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


# --- The queue: taken.json --------------------------------------------------------------------

class BadQueue(Exception):
    pass


def queue_key(any_labels):
    """The queue's key for a list of --any labels: sorted and joined with ','."""
    return ",".join(sorted(any_labels))


def load_queue():
    """(the queue, its raw bytes or None when absent). Raises BadQueue."""
    try:
        with open(QUEUE, "rb") as f:
            raw = f.read()
    except FileNotFoundError:
        return {}, None
    except OSError:
        raise BadQueue() from None
    try:
        data = json.loads(raw.decode("utf-8"))
    except (ValueError, UnicodeDecodeError):
        raise BadQueue() from None
    if not isinstance(data, dict):
        raise BadQueue()
    for value in data.values():
        if not isinstance(value, list) or not all(type(x) is int for x in value):
            raise BadQueue()
    return data, raw


def save_queue(queue):
    """Replace taken.json atomically (a temporary file in the same folder, then a rename), mode 0600."""
    fd, tmp = tempfile.mkstemp(prefix=".taken.", suffix=".tmp", dir=HERE)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as f:
            json.dump(queue, f)
            f.write("\n")
        os.chmod(tmp, 0o600)
        os.replace(tmp, QUEUE)
    except BaseException:
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise


def bad_queue():
    sys.stderr.write(f"forge: {QUEUE} is not a valid queue\n")
    return 3


def open_lock(verb):
    try:
        return os.open(CLAIM_LOCK, os.O_RDWR | os.O_CREAT, 0o600)
    except OSError as e:
        sys.stderr.write(f"forge: {verb}: cannot open {CLAIM_LOCK}: {e.strerror or type(e).__name__}\n")
        return None


def call(verb, argv, stdout=subprocess.PIPE):
    """Run a forge command: the CompletedProcess, or None when it could not be started."""
    try:
        return subprocess.run(argv, check=False, stdout=stdout)
    except OSError as e:
        sys.stderr.write(f"forge: {verb}: could not run {argv[0]}: {e.strerror or type(e).__name__}\n")
        return None


def read_issue(verb, backend, repo, n):
    """(open, [label names]) of issue n, re-read from the forge; None when it cannot be read."""
    if hasattr(backend, "issue_state"):
        return backend.issue_state(verb, repo, n, quiet=True)
    proc = call(verb, backend.claim_read(repo, str(n)))
    if proc is None or proc.returncode != 0:
        return None
    try:
        return backend.claim_state(proc.stdout)
    except (ValueError, TypeError, KeyError):
        return None


def took(verb, queue, anys, n):
    """issue-take, once #n is locked: record it in the queue under its --any key."""
    queue = {k: [x for x in v if x != n] for k, v in queue.items()}
    key = queue_key(anys)
    queue[key] = queue.get(key, []) + [n]
    try:
        save_queue(queue)
    except OSError as e:
        sys.stderr.write(f"forge: {verb}: #{n} is locked but {QUEUE} cannot be written: "
                         f"{e.strerror or type(e).__name__}\n")
        return 1
    print(f"claimed #{n}", flush=True)
    return 0


def take(backend, repo, a):
    """issue-take: 0 took the oldest free issue, 4 no free issue, 1 on any forge failure."""
    verb, anys, without, lock = "issue-take", a["--any"], a.get("--without", []), a["--lock"]
    try:
        load_queue()
    except BadQueue:
        return bad_queue()
    # The list is read before the lock, to keep each hold short; the lock check is the re-read.
    candidates = set()
    for label in anys:
        if hasattr(backend, "labelled"):
            issues = backend.labelled(verb, repo, label)
            if issues is None:
                return 1
            for n, names in issues:
                if any(x in names for x in anys) and not any(x in names for x in without) and lock not in names:
                    candidates.add(n)
            continue
        proc = call(verb, backend.take_list(repo, label))
        if proc is None:
            return 1
        if proc.returncode != 0:
            sys.stderr.write(f"forge: {verb}: could not list the issues with {label}\n")
            return 1
        try:
            issues = backend.take_issues(proc.stdout)
        except (ValueError, TypeError, KeyError):
            sys.stderr.write(f"forge: {verb}: could not list the issues with {label}: unexpected answer\n")
            return 1
        for n, names in issues:
            if any(x in names for x in anys) and not any(x in names for x in without) and lock not in names:
                candidates.add(n)
    fd = open_lock(verb)
    if fd is None:
        return 1
    try:
        fcntl.flock(fd, fcntl.LOCK_EX)
        for n in sorted(candidates):
            if hasattr(backend, "issue_state"):
                state = backend.issue_state(verb, repo, n)
                if state is None:
                    return 1
                if not_free(*state, {"--with": [], "--any": anys, "--without": without, "--lock": lock}):
                    continue
                try:
                    queue, _ = load_queue()
                except BadQueue:
                    return bad_queue()
                if not backend.set_lock(verb, repo, n, lock, add=True):
                    return 1
                return took(verb, queue, anys, n)
            proc = call(verb, backend.claim_read(repo, str(n)))
            if proc is None:
                return 1
            if proc.returncode != 0:
                sys.stderr.write(f"forge: {verb}: could not read #{n}\n")
                return 1
            try:
                is_open, names = backend.claim_state(proc.stdout)
            except (ValueError, TypeError, KeyError):
                sys.stderr.write(f"forge: {verb}: could not read #{n}: unexpected answer\n")
                return 1
            if not_free(is_open, names, {"--with": [], "--any": anys, "--without": without, "--lock": lock}):
                continue
            try:
                queue, _ = load_queue()
            except BadQueue:
                return bad_queue()
            proc = call(verb, backend.claim_edit(repo, str(n), lock), stdout=sys.stderr.fileno())
            if proc is None:
                return 1
            if proc.returncode != 0:
                sys.stderr.write(f"forge: {verb}: could not add {lock} to #{n}\n")
                return 1
            return took(verb, queue, anys, n)
        sys.stderr.write(f"forge: {verb}: no free issue with {','.join(anys)}\n")
        return 4
    finally:
        os.close(fd)


def taken(backend, repo, a):
    """issue-taken: 0 the topic taken for the bot, 4 nothing taken, 1 when a number could not be read."""
    verb, anys, lock = "issue-taken", a["--any"], a["--lock"]
    # A topic the owner took over after its precheck is never the bot's own: its lock is released.
    without = a.get("--without", []) + [HUMAN_OWNED]
    key = queue_key(anys)
    fd = open_lock(verb)
    if fd is None:
        return 1
    try:
        fcntl.flock(fd, fcntl.LOCK_EX)
        try:
            queue, _ = load_queue()
        except BadQueue:
            return bad_queue()
        tried = list(queue.get(key, []))
        if not tried:
            sys.stderr.write(f"forge: {verb}: nothing taken for {key}\n")
            return 4
        order = list(tried)
        found = None
        unreadable = False
        for n in reversed(tried):
            state = read_issue(verb, backend, repo, n)
            if state is not None:
                is_open, names = state
                mine = is_open and lock in names and any(x in names for x in anys)
                if mine and not any(x in names for x in without):
                    order.remove(n)
                    found = (n, next(x for x in anys if x in names))
                    break
                if mine:
                    # Blocked or taken over after its precheck took it: release the lock the precheck took.
                    if hasattr(backend, "set_lock"):
                        if not backend.set_lock(verb, repo, n, lock, add=False):
                            state = None
                    else:
                        proc = call(verb, backend.take_release(repo, str(n), lock), stdout=sys.stderr.fileno())
                        if proc is None or proc.returncode != 0:
                            state = None
                if state is not None:
                    order.remove(n)
                    continue
            unreadable = True
            order.remove(n)
            order.insert(0, n)
            sys.stderr.write(f'forge: {verb}: cannot read #{n}; it stays in {QUEUE} under "{key}"\n')
        if order != tried:
            queue[key] = order
            try:
                save_queue(queue)
            except OSError as e:
                sys.stderr.write(f"forge: {verb}: {QUEUE} cannot be written: {e.strerror or type(e).__name__}\n")
                return 1
        if found:
            print(f"#{found[0]} {found[1]}", flush=True)
            return 0
        if unreadable:
            return 1
        sys.stderr.write(f"forge: {verb}: nothing taken for {key}\n")
        return 4
    finally:
        os.close(fd)


# --- Stale locks: issue-stale and issue-locked-at ---------------------------------------------

GITHUB_ONLY = "GitLab is not supported, the check runs on GitHub only"
STAMP = "%Y-%m-%dT%H:%M:%SZ"
COMMENT_HEAD = re.compile(r"--- comment \S+ by @\S+ \((?:OWNER|MEMBER|COLLABORATOR)\) at \S+(?:, edited \S+)?")


def json_pages(raw):
    """One or more JSON arrays of objects written one after the other (gh api --paginate) → one
    list, as comments.py's parse_pages reads them. Raises ValueError."""
    text = raw.decode("utf-8") if isinstance(raw, bytes) else raw
    decoder = json.JSONDecoder()
    items, pos, end, pages = [], 0, len(text), 0
    while True:
        while pos < end and text[pos] in " \t\r\n":
            pos += 1
        if pos >= end:
            break
        value, pos = decoder.raw_decode(text, pos)
        if not isinstance(value, list) or not all(isinstance(x, dict) for x in value):
            raise ValueError("unexpected page shape")
        items.extend(value)
        pages += 1
    if not pages:
        raise ValueError("empty output")
    return items


def lock_set_at(events, lock):
    """The created_at of the latest `labeled` event of the lock (a datetime), or None."""
    latest = None
    for e in events:
        label = e.get("label")
        if e.get("event") != "labeled" or not isinstance(label, dict) or label.get("name") != lock:
            continue
        when = datetime.datetime.strptime(str(e.get("created_at")), STAMP).replace(tzinfo=datetime.timezone.utc)
        if latest is None or when >= latest:
            latest = when
    return latest


def read_lock_time(backend, repo, n, lock, quiet=False):
    """(True, set datetime or None) read from the issue's events, or (False, None) on a failure."""
    stderr = subprocess.DEVNULL if quiet else None
    try:
        proc = subprocess.run(backend.stale_events(repo, n), check=False, stdout=subprocess.PIPE, stderr=stderr)
    except OSError:
        return False, None
    if proc.returncode != 0:
        return False, None
    try:
        return True, lock_set_at(json_pages(proc.stdout), lock)
    except (ValueError, TypeError, KeyError, AttributeError, UnicodeDecodeError):
        return False, None


def list_locked(backend, repo, lock, quiet=False):
    """The ascending numbers of the open issues carrying the lock, with their labels; None on a failure."""
    stderr = subprocess.DEVNULL if quiet else None
    try:
        proc = subprocess.run(backend.take_list(repo, lock), check=False, stdout=subprocess.PIPE, stderr=stderr)
    except OSError:
        return None
    if proc.returncode != 0:
        return None
    try:
        issues = backend.take_issues(proc.stdout)
    except (ValueError, TypeError, KeyError, AttributeError):
        return None
    seen = {}
    for n, names in issues:
        if lock in names and n not in seen:
            seen[n] = names
    return [(n, seen[n]) for n in sorted(seen)]


def trusted_comments(repo, n):
    """The bodies of the issue's trusted comments, oldest first, through comments.py; None on a failure."""
    argv = [sys.executable, os.path.join(HERE, "comments.py"), "-R", repo, "issue", str(n)]
    try:
        proc = subprocess.run(argv, check=False, stdout=subprocess.PIPE)
    except OSError:
        return None
    if proc.returncode != 0:
        return None
    try:
        lines = proc.stdout.decode("utf-8").split("\n")
    except UnicodeDecodeError:
        return None
    bodies, current = [], None
    i = 0
    while i < len(lines):
        if COMMENT_HEAD.fullmatch(lines[i]) and i + 1 < len(lines) and lines[i + 1].startswith("http"):
            current = []
            bodies.append(current)
            i += 2
            continue
        if current is not None:
            current.append(lines[i])
        i += 1
    return bodies


def marker_line(body, name, value):
    """Whether a line of the body is exactly `<!-- factory:<name>=<value> -->`, whitespace around aside."""
    want = f"<!-- factory:{name}={value} -->"
    return any(line.strip() == want for line in body)


def next_label(body):
    for line in body:
        m = re.fullmatch(r"<!-- factory:next=(\S+) -->", line.strip())
        if m:
            return m.group(1)
    return "-"


def stale_action(a, names, bodies, set_text):
    """(action, label) for a stale lock, or None when there is nothing to do (criterion 10)."""
    asked, go, no_go = a["--asked"] in names, a["--go"] in names, a["--no-go"] in names
    if any(marker_line(b, "stale-relay", set_text) for b in bodies):
        return None
    marked = [b for b in bodies if marker_line(b, "stale-lock", set_text)]
    if marked:
        label = next_label(marked[-1])
        if asked and no_go:
            return "no-go", label
        if asked and go:
            return "go", label
        decided = any(marker_line(b, "stale-decided", set_text) for b in bodies)
        if not asked and not go and not no_go and not decided:
            return "ask", label
        return None
    first = next((x for x in a["--inputs"] if x in names), "-")
    return ("escalate-relay" if asked else "escalate"), first


def stale(backend, repo, a):
    """issue-stale: 0 at least one line printed, 4 nothing to do or off, 1 a forge failure."""
    verb, lock, limit = "issue-stale", a["--lock"], a["--hours"]
    if limit == 0:
        sys.stderr.write(f"forge: {verb}: the check is off (--hours 0)\n")
        return 4
    issues = list_locked(backend, repo, lock)
    if issues is None:
        sys.stderr.write(f"forge: {verb}: could not list the issues with {lock}\n")
        return 1
    now = datetime.datetime.now(datetime.timezone.utc)
    printed = failed = 0
    for n, names in issues:
        if any(name.casefold() == HUMAN_OWNED for name in names):
            continue
        ok, when = read_lock_time(backend, repo, n, lock)
        if not ok:
            sys.stderr.write(f"forge: {verb}: could not read #{n}\n")
            failed += 1
            continue
        if when is None:
            set_text, age = "unknown", "-"
        else:
            seconds = (now - when).total_seconds()
            if seconds < limit * 3600:
                continue
            set_text, age = when.strftime(STAMP), str(int(seconds // 60))
        bodies = trusted_comments(repo, n)
        if bodies is None:
            sys.stderr.write(f"forge: {verb}: could not read #{n}\n")
            failed += 1
            continue
        found = stale_action(a, names, bodies, set_text)
        if found:
            print(f"#{n} {found[0]} {set_text} {age} {found[1]}", flush=True)
            printed += 1
    if printed:
        return 0
    if failed:
        return 1
    sys.stderr.write(f"forge: {verb}: no stale lock to act on\n")
    return 4


def locked_at(backend, repo, a):
    """issue-locked-at: 0 the set time printed, 4 the issue does not carry the lock, 1 a forge failure."""
    verb, lock, n = "issue-locked-at", a["--lock"], int(a["n"])
    issues = list_locked(backend, repo, lock, quiet=True)
    if issues is None:
        sys.stderr.write(f"forge: {verb}: could not read #{n}\n")
        return 1
    if n not in dict(issues):
        sys.stderr.write(f"forge: {verb}: #{n} does not carry {lock}\n")
        return 4
    ok, when = read_lock_time(backend, repo, n, lock, quiet=True)
    if not ok:
        sys.stderr.write(f"forge: {verb}: could not read #{n}\n")
        return 1
    print("unknown" if when is None else when.strftime(STAMP), flush=True)
    return 0


# --- The release queue: release-queue ---------------------------------------------------------

RELEASE_GO = re.compile(r"<!-- factory:release-go head=([0-9a-f]{40}) -->")
ANY_HEAD = re.compile(r"--- (comment|review|inline) \S+ by @\S+ \(\S+\) at (\S+?)(?:,| on |$)")
GO_TIME = re.compile(r"([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2})(?:\.[0-9]+)?(Z|[+-][0-9]{2}:[0-9]{2})")


def self_read(argv):
    """Run a read verb of this helper (the same forge.json, so the same backend): its stdout, or None."""
    command = [sys.executable, os.path.abspath(__file__), *argv]
    try:
        proc = subprocess.run(command, check=False, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE)
    except OSError:
        return None
    if proc.returncode != 0:
        return None
    try:
        return proc.stdout.decode("utf-8")
    except UnicodeDecodeError:
        return None


def go_time(value):
    """A created_at → YYYY-MM-DDTHH:MM:SSZ in UTC, fractions dropped; None when it is not a time."""
    m = GO_TIME.fullmatch(value)
    if not m:
        return None
    zone = "+00:00" if m.group(2) == "Z" else m.group(2)
    try:
        when = datetime.datetime.fromisoformat(m.group(1) + zone)
    except ValueError:
        return None
    return when.astimezone(datetime.timezone.utc).strftime(STAMP)


def latest_go(out):
    """(time, head) of the latest trusted issue comment holding a release-go marker, or None.
    Raises ValueError when a comment's time cannot be read."""
    lines = out.split("\n")
    found, current, i = None, None, 0
    while i < len(lines):
        m = ANY_HEAD.match(lines[i])
        if m and i + 1 < len(lines) and lines[i + 1].startswith("http"):
            current = None
            if m.group(1) == "comment":
                when = go_time(m.group(2))
                if when is None:
                    raise ValueError("unexpected comment time")
                current = when
            i += 2
            continue
        if current is not None:
            g = RELEASE_GO.fullmatch(lines[i].strip())
            if g:
                found = (current, g.group(1))
        i += 1
    return found


def release_queue(backend, repo, a):
    """release-queue: 0 at least one line printed, 4 none, 1 a read failed (nothing printed)."""
    verb, steps, without = "release-queue", a["--steps"], a["--without"]
    raw = self_read(["issue-list", "-R", repo])
    try:
        issues = GitHub.take_issues(raw) if raw is not None else None
    except (ValueError, TypeError, KeyError, AttributeError):
        issues = None
    if issues is None:
        sys.stderr.write(f"forge: {verb}: could not list the open issues\n")
        return 1
    rows = []
    for n, names in sorted(dict(issues).items()):
        if any(name.casefold() == HUMAN_OWNED for name in names):
            continue
        if any(x in names for x in without):
            continue
        label = next((x for x in steps if x in names), None)
        if label is None:
            continue
        out = self_read(["comments", "-R", repo, "issue", str(n)])
        try:
            found = latest_go(out) if out is not None else False
        except ValueError:
            found = False
        if found is False:
            sys.stderr.write(f"forge: {verb}: could not read the comments of #{n}\n")
            return 1
        if found:
            rows.append((found[0], n, found[1], label))
    if not rows:
        sys.stderr.write(f"forge: {verb}: no topic holds a release Go\n")
        return 4
    rows.sort(key=lambda r: (r[0], r[1]))
    sys.stdout.write("".join(f"#{n} {when} {head} {label}\n" for when, n, head, label in rows))
    sys.stdout.flush()
    return 0


BINARY = os.path.join(HERE, "bin", "squad")


def handover(argv):
    """Run `bin/squad forge <argv>` for this call when the binary is there (#59): its exit code.

    None, and the Python code runs, when SQUAD_FORGE_PYTHON=1 is set, when there is no binary,
    or when it cannot be started (not executable, built for another platform). An argv list, no
    shell; its stdin, stdout and stderr are this process's own, and its home is this file's
    folder, as for this code (forge.json, claim.lock, taken.json)."""
    if os.environ.get("SQUAD_FORGE_PYTHON") == "1" or not os.path.isfile(BINARY):
        return None
    try:
        proc = subprocess.run([BINARY, "forge", *argv], env=dict(os.environ, SQUAD_HOME=HERE), check=False)
    except OSError:
        return None
    rc = proc.returncode
    return 128 - rc if rc < 0 else rc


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
    if verb in ("issue-stale", "issue-locked-at"):
        if backend is not GitHub:
            sys.stderr.write(f"forge: {verb}: {GITHUB_ONLY}\n")
            return 3
        return stale(backend, repo, args) if verb == "issue-stale" else locked_at(backend, repo, args)
    if verb == "release-queue":
        return release_queue(backend, repo, args)
    if verb == "issue-claim":
        return claim(backend, repo, args)
    if verb == "issue-take":
        return take(backend, repo, args)
    if verb == "issue-taken":
        return taken(backend, repo, args)
    if verb in SPLIT_VERBS:
        return split_verb(verb, kind, backend, repo, args)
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
    rc = handover(sys.argv[1:])
    sys.exit(main(sys.argv[1:]) if rc is None else rc)
