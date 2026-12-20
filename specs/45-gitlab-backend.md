# Spec #45: a GitLab backend for the forge helper

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/45. Human decision: **Go**, given by
Yoan in Orca, relayed by po
(https://github.com/yoanbernabeu/agentic-squad/issues/45#issuecomment-7884941306) and applied by
the gatekeeper. Binding answers:
1. The 4 actions bots still do with raw `gh` (post a comment, open an issue, close a PR, list
   runs) get `forge.py` verbs **in this topic**, and the bot instructions switch to them.
2. **One topic**, not split.
3. Self-hosted GitLab support floor: **the last 3 minor releases** of GitLab.

How the code is today (checked on `main` at `dce17b2`, v0.12.0 plus one commit):

- `squad/forge.py` has **20 verbs** (`VERBS`, `squad/forge.py:135-156`): `issue-next`,
  `issue-count`, `issue-claim`, `issue-list`, `issue-search`, `issue-view`, `issue-deps`,
  `issue-labels`, `issue-body`, `issue-close`, `cr-view`, `cr-diff`, `cr-checks`, `cr-ready`,
  `cr-merge`, `cr-create`, `release-create`, `run-watch`, `label-create`, `comments`.
  `BACKENDS = {"github": GitHub}`. A GitHub verb is one `gh` argv whose stdin, stdout, stderr and
  exit code are passed through; `issue-claim` alone runs `claim_read` / `claim_state` /
  `claim_edit` under `claim.lock`. `comments` and `issue-deps` run `comments.py` and `deps.py`.
- What the bots read: `issue-next` prints one number or nothing, `issue-count` one integer (both
  read by the prechecks of `squad/automations.yaml`); `issue-view` prints gh JSON with
  `number,title,body,author,labels,state`; `cr-view` adds `headRefName,isDraft`; `issue-list`
  prints gh JSON with `number,labels,body`; `issue-search` prints gh's tab-separated list.
- `load_config()` (`squad/forge.py:204-232`) reads `forge.json` next to the helper: an object with
  `type` and an optional `url` that must be in `backend.URLS` (`("https://github.com",)`); any
  other key, type or URL exits 3. `squad/render.py:38-101` (`FORGES`, `forge_of`) writes it from
  the profile's `forge` key, with the same checks, and requires `repo` to match
  `[\w.-]+/[\w.-]+` (`squad/render.py:144`).
- `squad/comments.py` trusts `author_association` in `OWNER`, `MEMBER`, `COLLABORATOR`;
  `squad/deps.py` imports `fetch` and `trusted` from it and calls `gh api`. Both are GitHub-only.
- Raw `gh` in the bot instructions: no `gh` command is written anywhere in `squad/bots/`,
  `squad/automations.yaml`, `squad/FLOW.md` or `templates/` (`tests/forge_helper.sh` #33 AC9
  checks it). The 4 actions are prose ("post a comment", "open one opportunity issue", "Close the
  linked PR too", "If a deploy workflow runs, follow it (`run-watch ... <run-id>`)" with no way to
  get the id), and `squad/bots/COMMON.md:9` says they "still use `gh` directly". `COMMON.md:9` and
  `:28` are the only two lines of `COMMON.md` naming `gh`; outside it, only the web board line
  of `squad/bots/foreman/SOUL.md:52` (below) names `gh`.
- GitHub-only wording in rendered instructions: "GitHub" in `COMMON.md:24,49,50,52`,
  `review/SOUL.md:19`, `release/SOUL.md:12`, `render.py`'s `language_rule` and
  `owner_language_rule`; `https://github.com/{{repo}}/issues/<s>` in `release/SOUL.md:16` and
  `gatekeeper/SOUL.md:17`; the trusted associations in `COMMON.md:28`. Since v0.12.0 (#49),
  `squad/bots/foreman/SOUL.md:52` also says "It reads GitHub with this server's `gh`, the
  squad's own account." about the web board (`squad/board-web.sh`), which is the board's, out of
  scope here (#47).
- Test homes that copy `forge.py` without any GitLab module: `tests/forge_helper.sh:39`
  (`forge.py` and `comments.py`), `tests/automation_interval.sh:214-215` (the same),
  `tests/topic_deps.sh:32-33` (`forge.py`, `comments.py`, `deps.py`). The #33 AC9 `gh` scan
  leaves out `squad/forge.py`, `squad/comments.py` and `squad/deps.py`
  (`tests/forge_helper.sh:381`).
- Tests that assert today's GitHub-only state: `tests/forge_helper.sh:295` (`type gitlab` exits
  3) and `:361` (render `{type: gitlab}` names `github` in its error).
  `tests/forge_helper.sh:214-215` freezes the sha256 of `squad/comments.py`, which this spec
  leaves unchanged.

## User story

As a team whose code lives on GitLab (gitlab.com or our own instance), I want the squad's same
bot instructions, prechecks and scripts to work on our GitLab project, with the same trust rule
as on GitHub, so that we can run the squad without moving to GitHub, while GitHub squads see no
change.

## Acceptance criteria

Every criterion is checked with a fake `glab` (and the existing fake `gh`) first in `PATH`, which
logs its argv and the content of its `--input` file and answers from fixtures. No network, no real
GitLab. "A GitLab home" is a folder with the helper's files and a valid GitLab `forge.json`.
`<H>` is the glab host and `<API>` the API base of criterion 2. Examples use
`-R grp/sub/proj`, encoded `grp%2Fsub%2Fproj` (`<P>`).

**Config and render**

1. **`forge.json` for GitLab.** Given `forge.json` `{"type": "gitlab", "url": <url>}`, when any
   verb runs, then it is accepted only when `<url>` is a string that matches
   `https://<host>[:<port>][/<path>]`: `<host>` made of letters, digits, `.` and `-`; `<port>` an
   integer 1-65535 without leading zero; `<path>` one or more segments of `[A-Za-z0-9._~-]`
   separated by single `/`; no trailing `/`, no `?`, `#`, `@` or whitespace. Accepted:
   `https://gitlab.com`, `https://git.example.com:8443/gitlab`, `https://10.0.0.5`. Refused with
   exit 3, empty stdout, one `forge: ` line naming the `forge.json` path and `url`, and no
   `glab` or `gh` call: `url` absent, `null`, `""`, a number, `http://gitlab.example.com`,
   `gitlab.example.com`, `https://gitlab.example.com/`, `https://u@gitlab.example.com`,
   `https://gitlab.example.com?x=1`, `https://gitlab.example.com:0`,
   `https://gitlab.example.com:65536`, `https://:443`. GitHub keeps its rules (only
   `https://github.com`); an unknown `type` still exits 3 and its message lists
   `github, gitlab`. An unknown key still exits 3.
2. **The host is always passed.** Given a valid GitLab `forge.json`, when a verb makes a GitLab
   call, then every call is `glab api --hostname <H> <URL>` (a read) or
   `glab api --hostname <H> --method <PUT|POST> --header 'Content-Type: application/json' --input <file> <URL>`
   (a write, `<file>` a JSON object the helper writes and removes afterwards), where `<H>` is
   the url's `<host>[:<port>]` and `<URL>` is the full URL `<API>/<endpoint>` with
   `<API>` = `<url>/api/v4`. For `https://git.example.com:8443/gitlab`, `issue-view -R grp/sub/proj 7`
   calls exactly `glab api --hostname git.example.com:8443 https://git.example.com:8443/gitlab/api/v4/projects/grp%2Fsub%2Fproj/issues/7`.
   No GitLab call is ever made without `--hostname`, and `gh` is never called in a GitLab home.
3. **Project paths.** Given a GitLab home, when `-R` is `group/project` or a nested
   `group/sub/.../project` (each part `[\w.-]+`, not `.` or `..`), then it is accepted and
   URL-encoded as one path (`/` → `%2F`). Given a GitHub home, `-R o/r/x` still exits 2 with
   today's message and no call. Given a missing or invalid `forge.json`, `-R o/r/x` also still
   exits 2 with today's usage message, empty stdout and no call, as today (`main()` checks the
   arguments before it loads the config, `squad/forge.py:398-408`): a nested `-R` is accepted
   only once a valid GitLab `forge.json` is read, and a config error (exit 3, criterion 1) is
   reported only for arguments valid on every forge.
4. **Render.** Given a profile with `forge: {type: gitlab, url: <url>}`, when `render.py` runs,
   then `<out>/forge.json` is exactly `{"type": "gitlab", "url": "<url>"}` plus a newline, `repo`
   may have nested groups, and `<out>/forge_gitlab.py` is a byte copy of
   `squad/forge_gitlab.py` with mode 0755. A `url` that criterion 1 refuses, or a blank or
   absent `url` with `type: gitlab`, fails the render (exit 1, one `render: ` line naming
   `forge.url`, nothing written). A profile without `forge`, or with GitHub, renders the same
   `forge.json` as today. Every render (GitHub too) ships `forge_gitlab.py`.

**GitLab read verbs: the GitHub output shapes**

5. **Numbers are iids.** Given a GitLab issue with `"id": 9001, "iid": 7`, when any verb names it
   or prints it, then the API path uses `7` and the output shows `7`; `9001` never appears in an
   output, no JSON output has a key `iid`, `id`, `merge_request`, `description` or
   `source_branch`, and no state is printed as `opened`.
6. **Pagination.** Given a list read (`issue-next`, `issue-count`, `issue-list`, `comments`,
   `issue-deps` notes, `cr-diff`, `cr-checks` jobs and bridges, `label-create` lookup), when it runs, then the
   helper asks `per_page=100&page=1`, `page=2`, ... and stops after the first page with fewer
   than 100 items; a fixture of 100 + 100 + 3 items gives exactly 3 calls and 203 items. More
   than 100 pages: exit 1, `forge: <verb>: too many pages`, nothing on stdout.
7. **`issue-next`, `issue-count`, `issue-list`.** Given open issues read from
   `projects/<P>/issues?state=opened&order_by=created_at&sort=desc`, when they run, then the
   selection is computed by the helper from each issue's `labels` (a list of names), with the
   GitHub semantics: `issue-next` prints the iid of the first issue (newest first) that has at
   least one `--with` label and no `--without` label, plus a newline, or nothing; `issue-count`
   prints the count of issues with every `--with` label, at least one `--any` label and no
   `--without` label, plus a newline (`0` when none); `issue-list` prints a JSON array, newest
   first, of `{"number": <iid>, "labels": [{"name": <label>}, ...], "body": <description, null → "">}`.
8. **`issue-view` and `cr-view`.** Given an issue or merge request answer, then `issue-view`
   prints a JSON object with exactly the keys `number`, `title`, `body`, `author`, `labels`,
   `state`, and `cr-view` the same plus `headRefName` (= `source_branch`) and `isDraft`
   (= `draft`, a boolean). `author` is `{"login": <username>, "name": <name>}`, `labels` as in
   criterion 7, `body` is `description` (`null` → `""`). State mapping: issue `opened` → `OPEN`,
   `closed` → `CLOSED`; merge request `opened` and `locked` → `OPEN`, `closed` → `CLOSED`,
   `merged` → `MERGED`. A merge request is read at `projects/<P>/merge_requests/<n>`.
9. **`issue-search`.** Given `--label a,b [--search <words>]`, then the helper reads
   `projects/<P>/issues?state=opened&labels=a,b[&search=<words, URL-encoded>]&order_by=created_at&sort=desc&per_page=30&page=1`
   (one page, as `gh issue list`'s default limit of 30) and prints one line per issue:
   `<iid>\tOPEN\t<title>\t<label names joined by ", ">\t<updated_at>`.
10. **`cr-diff`.** Given the answer of `projects/<P>/merge_requests/<n>/diffs`, then it prints,
    per file in API order: `diff --git a/<old_path> b/<new_path>`, then `--- /dev/null` when
    `new_file` is true else `--- a/<old_path>`, then `+++ /dev/null` when `deleted_file` is true
    else `+++ b/<new_path>`, then the file's `diff` text unchanged (a final newline added when
    missing).
    **A truncated diff fails closed.** GitLab's diff limits leave a file's `diff` empty and set
    `too_large` and/or `collapsed` to true. When any entry of the answer (any page) has
    `too_large` true or `collapsed` true, `cr-diff` exits 1, prints nothing on stdout and writes
    exactly one stderr line starting `forge: cr-diff: ` (as `gh pr diff` fails on a too-large
    diff). A field that is absent or `false` does not trigger it. Fixtures: one entry with
    `"too_large": true` (other entries normal) → exit 1; one entry with `"collapsed": true`
    (other entries normal) → exit 1; both fields `false` everywhere → the normal output.
11. **`cr-checks [--watch]`.** Given the merge request's `head_pipeline`, its jobs
    (`projects/<P>/pipelines/<id>/jobs`) and its bridge (trigger) jobs
    (`projects/<P>/pipelines/<id>/bridges`, which the jobs read does not list), both read with
    criterion 6's pagination, then it prints one line per job, then one per bridge, the same way:
    `<name>\t<result>\t<duration in whole seconds>s\t<web_url>` (duration empty when `null`), with
    result `pass` for `success` (and for `failed` with `allow_failure` true), `fail` for
    `failed` and `canceled`, `skipping` for `skipped` and `manual`, `pending` for every other
    status. Exit code: 1 when any line is `fail`, else 8 when any is `pending`, else 0. No
    `head_pipeline`: `no checks reported on the '<source_branch>' branch` on stderr, exit 1.
    With `--watch`, it reads again every 10 seconds while a line is `pending`, then prints the
    final lines and exits as above. Fixtures: every job passed and the only failure is a bridge
    (`failed`, `allow_failure` false) → a `fail` line for it and exit 1; every job passed and a
    bridge `pending` (or `running`) → a `pending` line and exit 8.
12. **`comments`: GitLab trust.** Given `comments -R <repo> issue|pr <n>`, when it runs, then it
    reads the notes of `projects/<P>/issues/<n>/notes` or `projects/<P>/merge_requests/<n>/notes`
    (`sort=asc&order_by=created_at`), skips notes with `"system": true`, and keeps a note only
    when its author is trusted: the helper reads `projects/<P>/members/all?user_ids[]=<author id>`
    (once per distinct author per run) and the author is trusted when the answer holds an
    object with that `id` and an integer `access_level` ≥ 30. Fixtures: Guest (10), Reporter
    (20), an empty answer (non-member) and a member with `access_level` 5 are **hidden**;
    Developer (30), Maintainer (40) and Owner (50) are **shown**, including a member whose
    answer comes from a parent group (`members/all` lists inherited members). A hidden note
    leaves no trace in stdout or stderr. Output, sorted as `comments.py` sorts (time, kind, id):
    `--- comment <id> by @<username> (<ROLE>) at <created_at>[, edited <updated_at>]` or, for a
    note with `"type": "DiffNote"`,
    `--- inline <id> by @<username> (<ROLE>) at <created_at> on <path>:<line>[, edited <updated_at>]`
    (`position.new_path` and `new_line`, else `old_path` and `old_line`, `?` when no line), then
    `<url>/<repo>/-/issues/<n>#note_<id>` (or `/-/merge_requests/`), then the body with `\r\n`
    turned into `\n`, then a blank line. `<ROLE>` is `DEVELOPER` (30-39), `MAINTAINER` (40-49)
    or `OWNER` (50 and above). No trusted note: `No comments from trusted authors.`. Any failed
    call or unexpected answer (a members read included): exit 1, nothing on stdout, one
    `forge: comments: ` line.
13. **`issue-deps`: GitLab trust and states.** Given an issue, when `issue-deps` runs, then it
    takes the `Depends on` lines with the parser of `squad/deps.py` (imported, not copied) from
    the description (rule below) and from trusted non-system notes (criterion 12's test), skips
    its own number, and reads each dependency with `projects/<P>/issues?iids[]=<m>`. It prints
    `#<m> <state>` per line, ascending: `open` (`opened`), `not-planned` (`closed` and carrying
    the label `factory:not-planned`), `completed` (any other `closed`), `not-found` (empty
    answer). A `Depends on` in a note written by a Guest, Reporter or non-member is ignored; one
    by a Developer, Maintainer or Owner (direct or group) counts. The topic itself not found
    (empty answer): exit 1, nothing on stdout.
    **The description fails closed.** On GitLab a Planner or Reporter can edit any issue's
    description and a Guest one assigned to them, while `author` stays the original author. So
    the description's `Depends on` lines count only when the issue's `author` **and** the author
    of every note of the issue with `"system": true` whose `body` starts with
    `changed the description` (GitLab writes one per edit, on Free too) are trusted by criterion
    12's test (Developer or above, direct or inherited). Otherwise every `Depends on` line of the
    description is ignored (the trusted notes still count). The helper reads every page of the
    notes (criterion 6) for this, and a failed members read exits 1 as in criterion 17.
    Fixtures: a description by a Developer, never edited → its `Depends on` counts; the same
    description with a `changed the description` system note by a Reporter → ignored; by a
    Guest → ignored; by a non-member → ignored; by a Maintainer → counts; two edit notes, one by
    a Maintainer then one by a Reporter → ignored; a description by a Reporter edited by a
    Maintainer → ignored. This is the only place where the helper treats an issue or merge
    request description as trusted: `issue-view`, `cr-view` and `issue-list` print the
    description as data and make no trust claim about it.

**GitLab write verbs**

14. **Issues.** Given a GitLab home, each verb makes exactly these writes (JSON body shown) and
    prints the issue's `web_url` plus a newline on success:
    `issue-labels` → PUT `projects/<P>/issues/<n>` with `{"add_labels": "a,b"}` and/or
    `{"remove_labels": "c"}` (both in one call when both are given); `issue-body` → PUT with
    `{"description": <the file's content, UTF-8>}`; `issue-close --reason completed` → PUT
    `{"state_event": "close", "remove_labels": "factory:not-planned"}`; `--reason not-planned` →
    PUT `{"state_event": "close", "add_labels": "factory:not-planned"}`. `issue-claim` keeps its
    contract (exit 0, 4 or 1, `claimed #<n>`, `claim.lock`): read `projects/<P>/issues/<n>`, free
    when `state` is `opened` and the labels match, then PUT `{"add_labels": "<lock>"}`.
15. **Merge requests.** `cr-create` → POST `projects/<P>/merge_requests` with `source_branch`,
    `target_branch`, `title` (prefixed with `Draft: ` when `--draft`) and `description`, prints
    `web_url`. `cr-ready` reads the merge request; when its title starts (case ignored) with
    `Draft:`, `[Draft]` or `(Draft)`, it PUTs `{"title": <title without that prefix and the
    spaces after it>}`; when not a draft, no write and exit 0. `cr-merge --method merge` → PUT
    `projects/<P>/merge_requests/<n>/merge` with `{"should_remove_source_branch": true}`;
    `squash` adds `"squash": true`; `rebase` first PUTs `.../rebase` with `{}`, reads
    `.../merge_requests/<n>?include_rebase_in_progress=true` every 2 seconds until
    `rebase_in_progress` is false (exit 1 when `merge_error` is not null, or after 60 reads),
    then merges as `merge`. It prints `web_url` on success.
16. **Releases, runs, labels.** `release-create vX.Y.Z --notes-file <f>` → POST
    `projects/<P>/releases` with `{"tag_name": "vX.Y.Z", "name": "vX.Y.Z", "description": <f>}`,
    prints `_links.self`. `run-watch <id>` reads `projects/<P>/pipelines/<id>` every 3 seconds
    until `status` is none of `created`, `waiting_for_resource`, `preparing`, `pending`,
    `running`, `scheduled`, `canceling`, then prints `<id> <status> <web_url>` and exits 0 (as
    `gh run watch` without `--exit-status`). `label-create <name> --color <rrggbb> --description <d>`
    reads `projects/<P>/labels?search=<name>&include_ancestor_groups=false`; with an exact-name
    match it PUTs `projects/<P>/labels/<label id>` with `{"new_name": <name>, "color": "#<rrggbb>", "description": <d>}`,
    otherwise it POSTs `projects/<P>/labels` with `{"name", "color": "#<rrggbb>", "description"}`.
17. **GitLab failures.** Given a GitLab verb, when a `glab` call exits non-zero, cannot be
    started, or answers something that is not the JSON shape expected, then the helper stops at
    that call, writes nothing on stdout, passes `glab`'s stderr through, adds one `forge: <verb>: `
    line, and exits 1 (`issue-claim` and `cr-checks` keep their own codes 4 and 8 for their own
    meanings only). A body or notes file that cannot be read as UTF-8: exit 1, no call.

**The 4 new verbs, on both forges**

18. **Grammar.** Four verbs are added, with `forge.py`'s argument rules (exit 2 and no call on a
    usage error, e.g. a missing `--body-file`, kind `mr`, number `0`):
    `comment-create -R <repo> issue|pr <n> --body-file <file>`,
    `issue-create -R <repo> --title <title> --body-file <file> [--label <labels>]`,
    `cr-close -R <repo> <n>`, `run-list -R <repo> [--branch <name>]`. The docstring lists them
    and no longer says "Only GitHub is supported".
19. **On GitHub,** each is one `gh` call, passed through like the other verbs, exactly:
    `gh issue comment <n> -R <repo> --body-file <file>` / `gh pr comment <n> -R <repo> --body-file <file>`;
    `gh issue create -R <repo> --title <title> --body-file <file>` (+ `--label <a,b>` when given);
    `gh pr close <n> -R <repo>`;
    `gh run list -R <repo> --limit 20 --json databaseId,workflowName,headBranch,status,conclusion,createdAt,url`
    (+ `--branch <name>` when given).
20. **On GitLab:** `comment-create` → POST `projects/<P>/issues/<n>/notes` (or
    `merge_requests/<n>/notes`) with `{"body": <file>}`, prints
    `<url>/<repo>/-/issues/<n>#note_<id>` (or `/-/merge_requests/`); `issue-create` → POST
    `projects/<P>/issues` with `title`, `description` and, when given, `labels` (`"a,b"`), prints
    `web_url`; `cr-close` → PUT `projects/<P>/merge_requests/<n>` with
    `{"state_event": "close"}`, prints `web_url`; `run-list` → reads
    `projects/<P>/pipelines?order_by=id&sort=desc&per_page=20&page=1` (+ `&ref=<name>`) and
    prints a JSON array of `{"databaseId": <id>, "workflowName": <name or "">, "headBranch": <ref>, "status", "conclusion", "createdAt": <created_at>, "url": <web_url>}`
    with `running`/`canceling` → `in_progress`, ""; `success` → `completed`, `success`;
    `failed` → `completed`, `failure`; `canceled` → `completed`, `cancelled`; `skipped` →
    `completed`, `skipped`; `manual` → `completed`, `action_required`; any other status →
    `queued`, "".

**One set of bot instructions, GitHub unchanged**

21. **The instructions use the verbs.** Given the rendered SOULs, then `COMMON.md`'s Tools line
    names `comment-create`, `issue-create`, `cr-close` and `run-list`, says every forge action goes
    through the helper and never `{{forge_cli}}` or the API directly, and no longer says "still use
    `gh` directly"; discovery's step 4 names `issue-create`, the gatekeeper's "Close the linked PR
    too" names `comment-create` and `cr-close`, release's step 5 names `run-list` to find the run
    id. #33 AC9 (no direct `gh` in `squad/` or the render) still passes and also holds for `glab`;
    the `glab` scan leaves out `squad/forge_gitlab.py`, as the `gh` scan leaves out `forge.py`,
    `comments.py` and `deps.py` (`tests/forge_helper.sh:381`).
22. **Forge-neutral wording.** `render.py` gains the placeholders `forge_name` (`GitHub` |
    `GitLab`), `forge_cli` (`gh` | `glab`), `issue_url` (`https://github.com/<repo>/issues/` |
    `<url>/<repo>/-/issues/`), `trusted_authors`, `squad_authors` and `forge_terms` (`""` on
    GitHub), and uses them in every place listed in Context (the GitHub value of each reproduces
    today's text exactly, `language_rule` and `owner_language_rule` included), except the foreman's
    web board line. Rendered for GitLab, no SOUL contains `GitHub`, `github.com/<repo>` or `author_association` words
    (`COLLABORATOR`), the trust sentence names `DEVELOPER`, `MAINTAINER` or `OWNER` (direct or
    inherited from a group), and `forge_terms` says that a PR is a merge request and an issue
    number is its iid. The one line this check leaves out is the foreman's web board line, the
    line of `squad/bots/foreman/SOUL.md` (`:52` on `dce17b2`) whose text contains "It reads
    GitHub with this server's `gh`, the squad's own account."; the check finds it by that text,
    not by its number, and it stays as it is (the board is #47's). Any other line containing
    `GitHub` in a SOUL rendered for GitLab fails the check.
23. **GitHub byte-identical.** Before the code changes, the tests freeze in `tests/fixtures/` the
    render of the example profile (`examples/la-douloureuse`) and of the template profile
    (`templates/.factory`) (the #30 pattern, never a git comparison, #37). Both fixtures, before
    and after, are rendered exactly as the v0.9.0 `automations` fixtures are in
    `tests/automation_interval.sh` (`ai_render`): from a fresh, empty working directory holding
    only the profile's `.factory/` copied into `ld/`, with `HOME` set to a folder inside it, run
    exactly
    `python3 <kit>/squad/render.py --project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad`
    (the same fixed `--project`, `--out`, `--clone` and `--kit` for both profiles, so no path of
    the test machine reaches a rendered file and no normalisation is needed). The comparison
    covers every file under `squad/` after the render, found by walking the tree (names and
    contents): `policy.yaml`, `FLOW.md`, `labels.yaml`, `automations.yaml`, `comments.py`,
    `deps.py`, `forge.py`, `forge.json` and `bots/<bot>/SOUL.md` for each bot. `project.yaml` is
    left out (a copy of the input profile). No runtime file exists there to exclude: `render.py`
    never writes `claim.lock` (created by `forge.py issue-claim` at run time) and the `--out` is
    fresh, so a `claim.lock` or any file not in the frozen tree fails the check. Then: every
    compared file is byte-identical to its frozen copy (same mode for the `.py` files, 0755)
    except `forge.py`, which may differ, and the new `forge_gitlab.py`, the only file allowed
    to be absent from the frozen tree; and in the rendered SOULs (`bots/<bot>/SOUL.md`, a line
    diff against the frozen copy) every **added** line names at least one of the 4 new verbs
    (`comment-create`, `issue-create`, `cr-close`, `run-list`), and the **removed** lines are
    exactly the rendered form of the lines criterion 21 replaces, found by their text (not their
    number), as they read in `squad/bots/` on `main` at `6afaf95`:
    - in `COMMON.md` (so in every rendered SOUL that appends it, all but the foreman's), the
      line that starts "- Tools: the squad's forge helper," and contains "actions it has no
      verb for, such as posting a comment, opening an issue, closing a PR or listing runs, still
      use `gh` directly, as today";
    - in `discovery/SOUL.md`, the line that starts "4. For each confirmed group, open" and
      contains "opportunity issue labelled" (the line before its "Title:" and "Body:" items);
    - in `gatekeeper/SOUL.md`, the `human:no-go` line: the line that contains "comment the
      decision, remove" and "Close the linked PR too, with a comment.";
    - in `release/SOUL.md`, the line that starts "If a deploy workflow runs, follow it" (after
      3 spaces of indent) and contains "run-watch -R" and "then check that".
    No other line is removed. The SOULs of the other bots that append `COMMON.md` differ only by
    its line; the foreman's SOUL (no `COMMON.md`) does not differ. Every existing check of
    `bash tests/test.sh` passes unchanged, except `tests/forge_helper.sh:295` and `:361` (they assert that GitLab is
    refused) which change to this spec's rules. `squad/comments.py` and `squad/deps.py` stay
    byte-identical (the #33 AC3 sha256 still holds).
24. **GitLab code is loaded only for GitLab.** `forge.py` imports `forge_gitlab.py` (from its own
    folder) only when `forge.json` is valid and its `type` is `gitlab`, after the config checks
    and before any call. Given a home holding `forge.py` (and `comments.py`, `deps.py` as the
    test homes copy them) but no `forge_gitlab.py`: with a GitHub `forge.json`, or none, every
    verb behaves exactly as today (same stdout, stderr, exit code and `gh` calls), so the test
    homes of `tests/forge_helper.sh:39`, `tests/automation_interval.sh:214` and
    `tests/topic_deps.sh:32`, which copy `forge.py` without `forge_gitlab.py`, keep passing, as
    does a home installed before this topic; with a GitLab `forge.json`, any verb exits 3 with
    empty stdout, exactly one stderr line, starting `forge: ` and naming the missing
    `forge_gitlab.py`, and no `glab` or `gh` call. Control: a GitHub home whose
    `forge_gitlab.py` is a file that exits 99 when imported behaves exactly as today; the same
    file in a GitLab home makes the verb exit 99 (the module is imported). An unknown `type`
    still exits 3 listing `github, gitlab` without importing anything.

## Out of scope

- Installing and signing in `glab`, the token and its scope, `install/` and `apply.sh` on GitLab,
  the GitLab CI guard (`factory-guard` equivalent), GitLab issue templates, the docs, the template
  `project.yaml` comment and `FLOW.md` / `policy.yaml` wording: #46.
- The board: #47, including the foreman SOUL's web board line ("It reads GitHub with this
  server's `gh`, the squad's own account.") and `squad/board-web.sh`. Forgejo / Gitea: #25. GitHub Enterprise.
- Premium-only GitLab features (issue links "blocked by", epics, multiple approvers rules).
- GitLab approvals, "review" batches (GitLab has no review body: `comments pr` shows notes only),
  incidents and tasks as distinct kinds, confidential-issue handling, `http://` instances, IPv6
  literals in `url`.
- PR #43's `issue-take` / `issue-taken` (see Risks).

## Technical impact

- **`squad/forge_gitlab.py` (new):** the `GitLab` backend class (`URLS` replaced by a url check),
  every verb of criteria 5-20, the trust test, and `issue-deps` importing `numbers`/`parse` from
  `deps.py`. GitLab code lives only there, so a Forgejo backend later is one more module and one
  `BACKENDS` entry, with no change to GitHub or GitLab code.
- **`squad/forge.py`:** `BACKENDS` names `github` and `gitlab`; GitHub is the class in
  `forge.py`, GitLab is imported from `forge_gitlab.py` only when `forge.json` says `gitlab`
  (criterion 24), so a home or a test home holding `forge.py` alone keeps working; the backend interface
  grows from "one argv" to "run a verb" (GitHub keeps one passed-through argv, identical to
  today); `load_config` delegates the url check to the backend; the 4 new verbs; nested `-R` per
  criterion 3; docstring.
- **`squad/render.py`:** `FORGES` / `forge_of` accept GitLab with a required url; nested repo
  for GitLab (`repo_name` = the part after the last `/`, the same on GitHub); the 6 placeholders;
  copy `forge_gitlab.py`.
- **`squad/bots/COMMON.md`, `discovery`, `gatekeeper`, `release`, `review` SOULs:** criteria 21-22.
  The foreman SOUL is not changed (its web board line is #47's).
- **`forge.json` format:** `{"type": "gitlab", "url": "https://<host>[:<port>][/<path>]"}`; GitHub
  unchanged. Not user data: rendered, never edited.
- **glab vs API:** every GitLab call goes through `glab api` (one authenticated HTTP client, the
  sign-in is #46's) with an explicit `--hostname` and a **full URL**, so the helper builds every
  URL itself and never relies on glab's default host (gitlab.com outside a clone) nor on its
  support of instances under a path. Pagination, filters and output shapes are done by the helper
  in Python (no glab-specific output format is parsed, no `--paginate`, no 404 parsing: the
  `iids[]=` and `user_ids[]=` filters answer `[]` instead). Only REST v4 endpoints and fields named
  in this spec are used, all present in GitLab 17.0 and later except the `too_large` and
  `collapsed` attributes of `merge_requests/<n>/diffs`, documented from GitLab 18.4; all are in
  each of the last 3 minor releases; none is Premium-only. `cr-diff` reads
  `merge_requests/<n>/diffs` and stops on a truncated entry (criterion 10); `cr-checks` reads the
  merge request, `pipelines/<id>/jobs` and `pipelines/<id>/bridges` (criterion 11). `glab` options used: `api`, `--hostname`, `--method`,
  `--header`, `--input`.
- **Dependencies:** `glab` on GitLab squads only (runtime, installed by #46). No Python package.
- **Tests:** a fake `glab` like the #33 fake `gh`; the frozen GitHub render in `tests/fixtures/`; the `glab`
  side of the #33 AC9 scan, leaving out `squad/forge_gitlab.py` (criterion 21); homes without
  `forge_gitlab.py` (criterion 24).

## Risks

- **`security`:** this changes who the squad trusts on GitLab (comments and `Depends on`). A
  wrong access-level mapping lets anyone with a GitLab account steer a bot. Mitigation: fail
  closed (criteria 12, 13, 17), fixtures per role. Inherited access through an *invited* group
  (project shared with a group) depends on `members/all`; reviewers should check it.
- **`security`, edited descriptions:** on GitLab a Planner or Reporter can edit any issue's
  description, and a Guest one assigned to them, while the description keeps its original
  author. Trusting the author alone would let them add a `Depends on` to a Developer's issue and
  block or unblock work. Mitigation: criterion 13 fails closed, counting the description's lines
  only when the author and every editor seen in the system notes are trusted, with fixtures per
  editor role. **Assumption:** each edit writes a system note whose body starts with
  `changed the description`, on every tier. GitLab's docs confirm that system notes (Free tier)
  record description changes, but do not print the exact wording; it is GitLab's wording as seen
  on the issue page, and the description *history* view is Premium. If the wording differed, an
  edit would go unseen (fail open), so Dev confirms it on a real Free instance or GitLab's
  source for the pinned version and escalates if it differs. Edits by the same user within a
  few minutes may be grouped into one note: still one note naming that editor, so the rule holds.
- **`self-change`:** the PR changes `squad/` (forge, render, SOULs): every squad's guardrails.
  A human reads the diff. GitHub parity is held by criterion 23.
- **`new-dependency`:** `glab` becomes a runtime dependency of GitLab squads.
- **`large-diff`:** code + tests likely exceed 1000 lines.
- **Homes without `forge_gitlab.py`:** existing test homes copy `forge.py` alone, and a home
  rendered before this topic has no `forge_gitlab.py` until its next render. A top-level import
  would break every verb there, GitHub included. Criterion 24 imports it only for GitLab and,
  when it is missing, fails closed (exit 3, no call).
- **Foreman web board on GitLab:** the foreman's line "It reads GitHub with this server's `gh`"
  stays in a GitLab render (criterion 22 leaves it out) and is wrong there until #47 makes the
  board forge-neutral. It describes `board-web.sh`, not a bot action, so no bot acts on it.
- **not-planned on GitLab Free:** GitLab has no close reason, so `issue-close --reason
  not-planned` adds `factory:not-planned` (created by GitLab on first use, not in `labels.yaml`,
  so GitHub is unchanged). A Reporter can add or remove that label: adding it only blocks
  dependents (safe); removing it from a no-go'd topic would unblock them, as an issue author can
  re-close as completed on GitHub.
- **`rebase` on GitLab** rebases then merges with the project's merge method: on a project set
  to "merge commit" it still makes a merge commit, unlike GitHub's rebase merge.
- **glab and full URLs:** criterion 2 relies on `glab api` accepting a full URL (inherited from
  `gh api`). Dev confirms it on the glab version #46 pins; if not, it escalates rather than
  dropping `--hostname`.
- **PR #43 (spec for #41)** adds `issue-take` and `issue-taken`, built on `issue-claim`'s
  `claim_read`/`claim_edit`. Whichever merges second must give the other's verbs a GitLab
  implementation; keeping the `claim_*` interface in the GitLab backend makes that small.
- **Truncated diffs:** GitLab's diff limits (200 KB patch by default, not configurable on
  gitlab.com) empty a file's `diff` in `merge_requests/<n>/diffs`. Criterion 10 fails closed on
  `too_large` or `collapsed` true, so review never approves a diff it did not see. Both field
  names are in GitLab's API docs for this endpoint (added in 18.4: `collapsed` = diff left out but
  fetchable on request, `too_large` = left out and not retrievable). On an instance older than
  18.4 (below the support floor) the fields may be absent and a truncated diff would pass as an
  empty one: Dev confirms both fields on the pinned version's fixture and escalates if absent.
- **Bridge jobs:** a downstream pipeline triggered from the merge request pipeline appears only in
  `pipelines/<id>/bridges`; criterion 11 reads it so a failed or pending trigger is not missed.
- Existing GitLab label `factory:not-planned` or a group label named like a squad label may
  collide; `label-create` only touches project labels.

## Open questions

