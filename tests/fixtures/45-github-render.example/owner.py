#!/usr/bin/env python3
"""Say whether an issue is the owner's own topic: `yes` or `no`, failing closed.

Usage:
    owner.py -R <owner>/<name> <n>

Prints `yes` only when all of these hold, in this order (the first that fails is named on
stderr, and `no` is printed):
    1. the repo belongs to one person's account (`owner.type` is `User`);
    2. #<n> is an open issue, not a pull request;
    3. the issue was opened by that account (`user.login` is the owner's login, `user.type` User);
    4. the issue carries the label `owner:topic` (exact name);
    5. the last `labeled` event for `owner:topic` was made by that account, in person
       (`actor.type` User, no `performed_via_github_app`).
Logins are compared exactly. The forge's own record is read: the repo, the issue and its events.

Exit codes: 0 with `yes` or `no` on stdout (and, for `no`, one `owner.py:` line on stderr naming
the reason), 2 on a usage error (nothing is called), 1 when a gh call fails or its output is not
the expected JSON (nothing on stdout, one `owner.py:` line on stderr). It only reads.
"""
import json
import re
import subprocess
import sys

LABEL = "owner:topic"
REPO = re.compile(r"[\w.-]+/[\w.-]+")
NUMBER = re.compile(r"[1-9][0-9]*")
USAGE = "usage: owner.py -R <owner>/<name> <n>"


class GhError(Exception):
    pass


class No(Exception):
    pass


def usage(msg):
    sys.stderr.write(f"owner.py: {msg}\n{USAGE}\n")
    sys.exit(2)


def parse_args(argv):
    if len(argv) != 3 or argv[0] != "-R":
        usage("expected -R <owner>/<name> followed by a number")
    repo, number = argv[1], argv[2]
    if not REPO.fullmatch(repo) or any(part in (".", "..") for part in repo.split("/")):
        usage("the repo must look like owner/name")
    if not NUMBER.fullmatch(number):
        usage("the number must be a positive whole number without leading zeros")
    return repo, number


def gh_api(args):
    """The text gh prints for `gh api <args>`. Raises GhError when gh fails."""
    try:
        proc = subprocess.run(["gh", "api", *args], capture_output=True, check=False)
    except OSError:
        raise GhError("could not run gh") from None
    if proc.returncode != 0:
        raise GhError(f"gh exited with code {proc.returncode}")
    try:
        return proc.stdout.decode("utf-8")
    except UnicodeDecodeError:
        raise GhError("invalid JSON: output is not UTF-8") from None


def get_object(endpoint):
    try:
        value = json.loads(gh_api([endpoint]))
    except ValueError:
        raise GhError("invalid JSON") from None
    if not isinstance(value, dict):
        raise GhError("wrong shape: expected a JSON object")
    return value


def get_pages(endpoint):
    """Every item of `gh api --paginate <endpoint>`: one or more JSON arrays of objects."""
    text = gh_api(["--paginate", endpoint])
    decoder = json.JSONDecoder()
    items, pos, end, pages = [], 0, len(text), 0
    while True:
        while pos < end and text[pos] in " \t\r\n":
            pos += 1
        if pos >= end:
            break
        try:
            value, pos = decoder.raw_decode(text, pos)
        except ValueError:
            raise GhError("invalid JSON") from None
        if not isinstance(value, list) or not all(isinstance(x, dict) for x in value):
            raise GhError("wrong shape: expected a JSON array of objects")
        items.extend(value)
        pages += 1
    if not pages:
        raise GhError("invalid JSON: empty output")
    return items


def field(obj, key, what):
    """obj[key], which must be a string."""
    value = obj.get(key)
    if not isinstance(value, str):
        raise GhError(f"wrong shape: {what} is missing or not a string")
    return value


def mapping(obj, key, what):
    value = obj.get(key)
    if not isinstance(value, dict):
        raise GhError(f"wrong shape: {what} is missing or not an object")
    return value


def decide(repo, number):
    """`yes`, or raises No (a condition is false) or GhError (anything cannot be read)."""
    endpoint = f"repos/{repo}"
    try:
        owner = mapping(get_object(endpoint), "owner", "owner")
        login, kind = field(owner, "login", "owner.login"), field(owner, "type", "owner.type")
    except GhError as e:
        raise GhError(f"{endpoint}: {e}") from None
    if kind != "User":
        raise No(f"the repo's owner {login} is not a person's account (type {kind})")

    endpoint = f"repos/{repo}/issues/{number}"
    try:
        issue = get_object(endpoint)
        user = mapping(issue, "user", "user")
        author, author_type = field(user, "login", "user.login"), field(user, "type", "user.type")
        state = field(issue, "state", "state")
        labels = issue.get("labels")
        if not isinstance(labels, list):
            raise GhError("wrong shape: labels is missing or not a list")
        names = [field(x if isinstance(x, dict) else {}, "name", "labels[].name") for x in labels]
    except GhError as e:
        raise GhError(f"{endpoint}: {e}") from None
    if "pull_request" in issue:
        raise No(f"#{number} is a pull request")
    if state != "open":
        raise No(f"#{number} is not open (state {state})")
    if author != login or author_type != "User":
        raise No(f"#{number} was not opened by the owner {login} (author {author}, type {author_type})")
    if LABEL not in names:
        raise No(f"#{number} does not carry {LABEL}")

    endpoint = f"repos/{repo}/issues/{number}/events"
    try:
        events = get_pages(endpoint)
        added = [e for e in events if e.get("event") == "labeled"
                 and isinstance(e.get("label"), dict) and e["label"].get("name") == LABEL]
        if not added:
            raise No(f"no labeled event for {LABEL} on #{number}")
        last = added[-1]
        actor = mapping(last, "actor", "actor")
        actor_login, actor_type = field(actor, "login", "actor.login"), field(actor, "type", "actor.type")
    except GhError as e:
        raise GhError(f"{endpoint}: {e}") from None
    if actor_login != login or actor_type != "User":
        raise No(f"{LABEL} was last added by {actor_login} (type {actor_type}), not by the owner {login}")
    if last.get("performed_via_github_app") is not None:
        raise No(f"{LABEL} was last added through an app, not by the owner in person")
    return "yes"


def line(e):
    """One line, whatever the forge's strings hold."""
    return " ".join(str(e).split())


def main(argv):
    repo, number = parse_args(argv)
    try:
        out = decide(repo, number)
    except No as e:
        sys.stderr.write(f"owner.py: {line(e)}\n")
        out = "no"
    except GhError as e:
        sys.stderr.write(f"owner.py: {line(e)}\n")
        return 1
    except Exception as e:  # never a traceback: one line, nothing on stdout
        sys.stderr.write(f"owner.py: unexpected error ({type(e).__name__})\n")
        return 1
    sys.stdout.write(out + "\n")
    sys.stdout.flush()
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
