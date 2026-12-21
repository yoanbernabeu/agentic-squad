# Spec #47: the squad board on GitLab

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/47. PO brief:
https://github.com/yoanbernabeu/agentic-squad/issues/47#issuecomment-7894447593. Human decision:
**Go after the GitLab install topic**, given by Yoan in Orca, relayed by po
(https://github.com/yoanbernabeu/agentic-squad/issues/47#issuecomment-7894524302); its condition is
met (#76 shipped in v0.25.0) and the Go was applied
(https://github.com/yoanbernabeu/agentic-squad/issues/47#issuecomment-7926572499, gatekeeper:
https://github.com/yoanbernabeu/agentic-squad/issues/47#issuecomment-7926602135).

The issue's constraints bind this spec: the board reads the forge through the squad's own
configuration (`forge.json`, written by `render.py` from the profile's `forge` key), **not a second
setting**; **no change for a GitHub squad**; the board stays experimental.

The PO brief was written before #76 shipped. How the code is today (checked on `main` at `eda38b9`,
v0.25.0), with the brief's stale points corrected:

- **A GitLab squad can be installed now** (#76): `install/glab-install.sh` installs a pinned `glab`
  on the server, `install/glab-login.sh` signs it in for the `orca` user (`glab auth login
  --hostname <host[:port]> --stdin`, token stored by glab in `~/.config/glab-cli/config.yml`, mode
  0600, scopes `api` and `write_repository`, role Developer). The brief said "`install/` has no
  GitLab path" and "nobody can install a squad on GitLab yet": no longer true.
- `docs/configuration.md` no longer says "Only `github` … is supported": it has rows for
  `forge.type` (`github` or `gitlab`) and `forge.url` (`https://gitlab.com` or a self-hosted
  `https://<host>[:<port>][/<path>]`). The template `.factory/project.yaml` comment shows both forms.
- What #76 wrote **about this topic**, and this spec now changes: `docs/manual-setup.md`
  "What differs from GitHub" says "The squad board (the Orca panel and the web board) is GitHub
  only for now (#47)"; `docs/quick-start.md` "On GitLab" says "The web board is not available on
  GitLab yet."; `README.md` "On GitLab" says "the squad board is GitHub only for now"; the install
  skill's step 8 has a `**GitLab.**` part saying the web board is not available yet (#47) and to
  skip the step.
- `squad/forge_gitlab.py` reads GitLab with `glab api --hostname <host[:port]> <url>/api/v4/...`
  (the full URL in every call, never glab's default host, no token of its own: glab's stored
  sign-in for that host). A project is `projects/<path with every / as %2F>`; numbers are iids;
  MR states map `opened`/`locked` → `OPEN`, `closed` → `CLOSED`, `merged` → `MERGED`.
- The brief's evidence on the board still holds: `orca-board/src/worker.ts` reads GitHub with one
  `gh api graphql` query (`QUERY`: `object(expression: "HEAD:.factory/project.yaml")`,
  `timelineItems(LABELED_EVENT)`, `closedByPullRequestsReferences`, `statusCheckRollup`) and the
  `bringIn` button runs `gh issue edit <n> --repo <repo> --add-label <label>`; `src/board.ts`
  (`buildBoard`) turns that GitHub answer (`GhAnswer`) into the board; `web/server.ts` runs the same
  query with the server's `gh`, from `BOARD_REPO`, refused unless `isRepo` (`owner/name`);
  `squad/board-web.sh` writes `Environment=BOARD_REPO=<repo>` into the systemd user unit. The panel's
  only setting is the `repo` storage key, typed in a form labelled "GitHub repository" (placeholder
  `owner/name`). `src/view.ts` opens only `https://github.com/` links (`safeUrl`) and says
  `Cannot read GitHub.` on an error.
- `forge.json` sits in the squad's home on the server (`render.py`); `forge.py` refuses to run
  without it, but `squad/board-web.sh` never reads it today, and `tests/board_web.sh` renders squad
  homes that hold only `project.yaml` (no `forge.json`).
- The foreman's SOUL (`squad/bots/foreman/SOUL.md`, "The web board") says "It reads GitHub with
  this server's `gh`, the squad's own account." on every forge; #45's check AC22 keeps that line in
  the GitLab render.
- The board's own tests (`orca-board/src/*.test.ts`) run with `orca plugin test .`, not under
  `tests/`, and the CI (`.github/workflows/ci.yml`) does not run them.

## User story

As the owner of a squad that works on a GitLab project (gitlab.com or a self-hosted instance), I
want the Orca panel and the web board to show my squad's topics, what waits for me, the status-bar
count and the notifications, read through the forge my squad is set up for, so that I follow my
squad from Orca and my phone without reading labels on GitLab by hand, while a GitHub owner sees
exactly the board they have today.

## Acceptance criteria

Two places check them, both offline:

- **The board's code** (`orca-board/`): new tests in `orca-board/src/gitlab.test.ts` (and new
  cases in `worker.test.ts` and `view.test.ts`), run with `orca plugin test .` as the existing
  board tests, with `deps.gh` / a new `deps.glab` swapped for canned answers (no `glab`, `gh` or
  network is ever started) and GitLab API answers as fixtures in a new `src/gitlab-fixtures.ts`.
- **The kit** (`squad/board-web.sh`, `web/server.ts` start-up, docs, skill, foreman SOUL): a new
  section `tests/board_gitlab.sh`, added to `T_SECTIONS` and `T_GROUPS` of `tests/test.sh`, with
  the stubs of `tests/board_web.sh` (node, npx, systemctl, tailscale) and a stub `glab`.

"The fixture instance" is `https://gitlab.example.com:8443/gitlab`, host `gitlab.example.com:8443`,
project `acme/sub/shop`, encoded `acme%2Fsub%2Fshop`. A GitLab call "for `<endpoint>`" is the argv
`api --hostname gitlab.example.com:8443 https://gitlab.example.com:8443/gitlab/api/v4/<endpoint>`.

### GitHub stays as it is

1. **Given** the change, **when** `orca plugin test .` runs in `orca-board/`, **then**
   `src/board.test.ts`, `src/view.test.ts` and `src/worker.test.ts` of `main` at `eda38b9` pass
   **unchanged** (every test of those files on `main` is still there, word for word; the new
   GitLab cases are added after them, and `src/fixtures.ts` is unchanged).
2. **Given** a worker whose stored `repo` is `acme/shop` and a `deps.gh` that answers the
   existing fixture, **when** the board is read, the bring-in button is pressed and the status bar
   is updated, **then** `deps.gh` is called with exactly the argv of `main` (`api graphql -f
   query=<QUERY> -f owner=acme -f name=shop -f support=support`, and `issue edit <n> --repo
   acme/shop --add-label <label>`), `QUERY` is byte for byte the string of `main`, `deps.glab` is
   never called, and the answer holds **no** `forge` key.
3. **Given** `squad/board-web.sh install` for a squad home holding `project.yaml` (`repo:
   acme/shop`) and either no `forge.json` or `forge.json` = `{"type": "github", "url":
   "https://github.com"}`, **when** it runs, **then** the unit file it writes is byte for byte the
   one `main`'s `board-web.sh` writes for the same home (compared with a frozen copy
   `tests/fixtures/board-web.before-47.sh`, taken once from `main` at `eda38b9`), it holds no
   `BOARD_FORGE` line, and every check of `tests/board_web.sh` passes unchanged.
4. **Given** the example and template profiles rendered with `squad/render.py`, **when** the
   foreman's `SOUL.md` is read, **then** the render is byte for byte as before (the existing
   snapshots `render.before-54`, `render.before-38.sha256` and `45-github-render.*` pass unchanged),
   so the GitHub line "It reads GitHub with this server's `gh`, the squad's own account." stays.

### The GitLab reader (pure: `src/gitlab.ts`)

5. **Given** a GitLab fixture describing the same issues as a GitHub fixture of `src/fixtures.ts`
   (same numbers as iids, titles, URLs, descriptions, labels, label-add events with their times,
   last notes, one merge request that closes topic 3 with the same state, draft, pipeline result
   and line counts, shipped and inbox issues, issues outside the squad), **when** the GitLab reader
   turns it into a `GhAnswer` and `buildBoard('acme/sub/shop', …, NOW)` runs on both, **then** the
   two boards are `deepEqual`: same stations and cards in the same order, same `waiting` list with
   `bot`, `rule` and `question`, same `decided`, `waitsFor`, `flags`, `reviewRounds`, `specRounds`,
   `pr`, `shipped` (with version), `inbox`, `outside` and `supportLabel`. One such pair at least
   covers: a topic at each of the seven stations, a topic on `factory:needs-human` with an
   escalation comment (`**Rule:** product-go-no-go · **Question:** …`), one with `human:go`, one
   `factory:blocked` with a `Depends on #45, #46` description, a topic back at `factory:gate`
   after Review (`gateCheck`), one closed with `factory:ready-to-release` (releasing), and a
   profile with `support_label: feedback`.
6. **Given** these GitLab fields, **when** the reader maps them, **then**: `iid` → `number`,
   `web_url` → `url`, `description` (null → `''`) → `body`, `labels` (strings) → `labels.nodes`,
   `updated_at`/`created_at`/`closed_at` → `updatedAt`/`createdAt`/`closedAt`, `author.username` →
   `author.login` (no author → `null`); a label event with `action: "add"` → a `LabeledEvent`
   (`created_at`, `label.name`), an event with `action: "remove"` is dropped, an event whose label
   is `null` (a deleted label) stays as a node without `label`; only the **last 20** add events, in
   `created_at` order, are kept; notes with `system: true` are dropped and the **last 4** others,
   oldest first, are the comments (the **last 2** for a shipped issue).
7. **Given** a topic's `closed_by` answer of 0, 1 or 2 merge requests, **when** the reader picks
   one, **then** it takes the first with `state` `opened` or `locked`, else the first `merged`,
   else the first one, as `buildBoard` picks a GitHub PR, and reads the details of that one only:
   `state` → `OPEN`/`CLOSED`/`MERGED` (#45's `MR_STATES`), `draft` → `isDraft`,
   `head_pipeline.status` → `statusCheckRollup.state`: `success` → `SUCCESS`; `failed` and
   `canceled` → `FAILURE`; `created`, `waiting_for_resource`, `preparing`, `pending`, `running`,
   `scheduled`, `canceling`, `manual` and `skipped` → `PENDING`; no `head_pipeline` → `null`. Its
   `additions`/`deletions` are the lines starting with `+` / `-` in the `diff` texts of its diffs
   answer (all pages); a diff with `too_large: true` or `collapsed: true` and an empty `diff`
   counts 0. With 0 merge requests, `closedByPullRequestsReferences.nodes` is empty.
8. **Given** the profile call answers `{"encoding": "base64", "content": <base64 of a profile>}`,
   **when** the reader runs, **then** `profile.text` is the decoded UTF-8 text; **given** it fails
   with a 404, **then** `profile` is `null` for the web board (support label `support`, as on
   GitHub). The panel's check of the profile is criterion 14.
9. **Given** open issues spread over several pages, **when** the reader lists the topics, **then**
   it keeps, newest `updated_at` first, the open issues that carry at least one label of
   `TOPIC_LABELS`, at most 50, reading pages of 100 until it has 50 or a page holds fewer than 100
   items, and at most 10 pages; `releasing` is the closed issues labelled `factory:in-progress`
   or `factory:ready-to-release` (one list call per label, merged without duplicates, newest
   `updated_at` first, at most 10); `shipped` the 5 newest closed issues labelled
   `factory:released`; `inbox` the open issues labelled with the support label (at most 50);
   `everything` the 50 newest open issues by `created_at`.
10. **Given** a fake `deps.glab` that logs each argv, **when** the panel reads the fixture project,
    **then** every call is `api --hostname gitlab.example.com:8443 <full URL>` with the URL under
    `https://gitlab.example.com:8443/gitlab/api/v4/projects/acme%2Fsub%2Fshop`, the calls are those
    of criteria 6-9 (project, `repository/files/.factory%2Fproject.yaml?ref=<default_branch>`,
    `issues?…`, `issues/<iid>/resource_label_events`, `issues/<iid>/notes?sort=desc&order_by=created_at…`,
    `issues/<iid>/closed_by`, `merge_requests/<iid>`, `merge_requests/<iid>/diffs`), no call has
    `--method` other than for criterion 19, and no argv carries a token, `--token` or `-t`.

### How the panel learns the forge

11. **Given** the panel's field, **when** the owner types a value, **then** the worker decides:
    a value that `isRepo` accepts (`owner/name`) is a GitHub repo, exactly as today (criterion 2);
    a value starting `https://` is a GitLab project address; anything else is refused with
    `Write the repo as owner/name, like acme/shop, or paste the address of your GitLab project, like
    https://gitlab.com/group/project.` (`invalid_params`). Nested paths without an address
    (`acme/sub/shop`) are refused with that message.
12. **Given** a GitLab project address, **when** it is read, **then** a trailing `/`, a trailing
    `.git` and everything from `/-/` on are removed (`https://gitlab.example.com:8443/gitlab/acme/sub/shop/-/issues/`
    → `https://gitlab.example.com:8443/gitlab/acme/sub/shop`), and the result is refused (same
    message as criterion 11) when its instance part fails `gitlab_url_ok`'s rule (`http://`, a user,
    a query, a fragment, port 0 or 65536, a space) or when it has fewer than two path parts after
    the host, or a part that is empty, `.`, `..`, starts with `-` or does not match `[\w.-]+`.
13. **Given** the normalised address `https://<host>[:<port>]/<p1>/…/<pn>`, **when** the worker
    finds the project, **then** it tries the instance `https://<host>[:<port>]` with the project
    `p1/…/pn`, then `https://<host>[:<port>]/p1` with `p2/…/pn`, and so on while the project keeps
    two parts or more, calling `projects/<encoded project>` on each candidate; the first that
    answers a JSON object whose `path_with_namespace` equals the candidate project (case ignored)
    is the project, with the instance URL and the API's own `path_with_namespace`. For the fixture
    address, the first candidate's call fails with a 404 and the second
    (`https://gitlab.example.com:8443/gitlab`, `acme/sub/shop`) answers: the board is for that
    one. A 401 or a "not signed in" answer on any candidate stops the search with the message of
    criterion 16. When no candidate answers, the message is `GitLab project not found at
    <address>, or the account glab is signed in with on this computer for <host> cannot see it.`
14. **Given** the project found, **when** the worker reads its `.factory/project.yaml` on the
    project's `default_branch`, **then** the board is shown only when the profile's `forge` key
    says `type: gitlab` and a `url` equal to the found instance URL (block form `forge:` / `type:`
    / `url:` lines, or one-line `forge: {type: gitlab, url: <url>}`, values quoted or not, trailing
    comments ignored). Otherwise the answer is an error: no profile → `No .factory/project.yaml on
    <default_branch> of <project>: the board shows a squad's project only.`; no `forge` key or
    `type: github` → `The squad of <project> is set up for GitHub (.factory/project.yaml): follow it
    as owner/name.`; another url → `The squad of <project> is set up for <profile url>, not <found
    url> (.factory/project.yaml).`. The worker stores nothing about the forge besides the `repo`
    key (criterion 20).
15. **Given** a GitLab board, **when** the worker answers it, **then** it is `{state: 'ok', …board,
    forge: {type: 'gitlab', url: 'https://gitlab.example.com:8443/gitlab'}}` with `repo`
    `acme/sub/shop`; an error answer on GitLab also carries that `forge` (when known) and `repo` is
    the typed address until the project is found.

### Sign-in and errors on GitLab

16. **Given** a `deps.glab` that fails, **when** the panel reads a GitLab project, **then** the
    error message is: on `ENOENT` / `command not found`: ``The GitLab CLI (glab) is not installed
    on this computer. Install it, then run `glab auth login --hostname <host>`.``; on an answer
    containing `401`, `glab auth login`, `not logged` or `authentication`: ``The GitLab CLI is not
    signed in to <host> on this computer. Run `glab auth login --hostname <host>`.``; on a 404 of
    the project: criterion 13's message; else its first line, at most 200 characters. `<host>` is
    `gitlab.example.com:8443` for the fixture. The status bar then says `Squad board: cannot read`
    (tone `danger`, tooltip the message), as on GitHub.
17. **Given** `deps.glab` (the worker's GitLab runner), **when** it starts glab, **then** it looks
    for `/opt/homebrew/bin/glab`, `/usr/local/bin/glab`, `/usr/bin/glab` in that order, else
    `glab`, with a 20 s timeout and an 8 MiB output limit, as `deps.gh` does.

### The panel, the status bar and the notifications on GitLab

18. **Given** the GitLab fixture of criterion 5 read twice by the worker, the second time with
    topic 9 newly on `factory:needs-human` (asked by review, with a question), **when** the second
    read ends, **then**: the status bar says `<n> waiting for you` (tone `warning`) with the
    tooltip `acme/sub/shop: #… wait for you. Open Squad board in the right sidebar. Click to
    refresh.`; exactly one notification `review asks you, on #9` with the question as body; the
    stored `track` has `repo` = `https://gitlab.example.com:8443/gitlab/acme/sub/shop` (the GitHub
    `track` stays keyed `owner/name`); a board with nothing waiting says `<n> on the line`
    (`neutral`).
19. **Given** a GitLab board listing issue 12 outside the squad, **when** `issues.bringIn` is
    called with `[12]` and `to: 'po'` (then `'discovery'`), **then** `deps.glab` is called with
    `api --hostname gitlab.example.com:8443 --method PUT --raw-field add_labels=factory:intake
    https://gitlab.example.com:8443/gitlab/api/v4/projects/acme%2Fsub%2Fshop/issues/12` (then
    `add_labels=<supportLabel>`), and the board is read again. A number the board does not list
    outside the squad is refused, as on GitHub, with no call; a failed call gives `Could not add
    <label> to #12: <message of criterion 16>` (`action_failed`).
20. **Given** the owner follows a GitLab project, **when** the worker stores it, **then** the
    `repo` storage key holds the normalised address (criterion 12), a string; a stored
    `owner/name` keeps meaning GitHub. `poll()` and the refresh command accept both forms and
    ignore any other stored value, as today.
21. **Given** a GitLab answer, **when** `render` draws it, **then** every link (card, PR,
    dependency chip, shipped, inbox, outside) goes through criterion 22's rule: an allowed URL is
    kept (with `data-external`), any other becomes `#`; an error answer with `forge.type: 'gitlab'`
    says `Cannot read GitLab.` (a GitHub one still says `Cannot read GitHub.`); the welcome form's
    label holds `GitHub repository` and also names a GitLab project address, and its hint shows
    both `owner/name` and `https://gitlab.com/group/project`. The rest of the page (stations,
    waiting, shipped, outside, bring-in buttons) is the same function on both forges.
22. **Given** `view.ts` exports one pure function `openableUrl(url, forge?)` (the rule that
    replaces `safeUrl`), used by `render` for every `href` and by `panel.ts`'s click handler on
    `a[data-external]` (which passes the current answer's `forge`, and calls
    `orca.shell.openExternal` only when it answers true; the hard-coded `https://github.com/` test
    in `panel.ts` goes), **when** it is asked, **then**: with no `forge` (a GitHub answer) it
    allows exactly the URLs starting with `https://github.com/`, as today; with `forge: {type:
    'gitlab', url}` it allows only the URLs starting with `url` + `/` (one trailing `/` of `url`
    removed first, so `https://gitlab.example.com:8443/gitlab/` and
    `https://gitlab.example.com:8443/gitlab` give the same rule, never `//`), compared as strings,
    case kept, and refuses every other URL, `https://github.com/` included. For the fixture
    instance, a `view.test.ts` case checks: allowed
    `https://gitlab.example.com:8443/gitlab/acme/sub/shop/-/issues/3`; refused
    `https://gitlab.example.com:8443/gitlab` (no `/` after it),
    `https://gitlab.example.com:8443/gitlabx/acme/sub/shop`, `https://gitlab.example.com:8443.evil/gitlab/x`,
    `https://gitlab.example.com:8443@evil.example/gitlab/x`, `http://gitlab.example.com:8443/gitlab/x`,
    `https://gitlab.com/acme/shop` (another host) and `https://github.com/acme/shop/issues/3`; and,
    for `forge.url` = `https://gitlab.example.com`, `https://gitlab.example.com.evil/x` is refused.
    The same case renders the GitLab fixture board and finds every GitLab link with its URL and
    `data-external`, and a GitHub link on that answer drawn as `href="#"`. On a GitHub answer
    (no `forge`), `https://github.com/acme/shop/issues/3` is allowed and
    `https://gitlab.example.com:8443/gitlab/x` refused, as on `main`.

### The web board on GitLab

23. **Given** a squad home with `project.yaml` (`repo: acme/sub/shop`) and `forge.json` =
    `{"type": "gitlab", "url": "https://gitlab.example.com:8443/gitlab"}`, and a stub `glab` first
    in `PATH`, **when** `board-web.sh install` runs, **then** it exits 0 and the unit holds the
    lines of the GitHub unit plus, right after `Environment=BOARD_REPO=acme/sub/shop`, exactly
    `Environment=BOARD_FORGE=gitlab` and
    `Environment=BOARD_FORGE_URL=https://gitlab.example.com:8443/gitlab`; `refresh` rewrites the
    unit from `forge.json` again (a changed url reaches the unit on the next sync).
24. **Given** a squad home whose `forge.json` is not valid JSON, has an unknown `type`, or is
    GitLab with a url `gitlab_url_ok` (the kit's `squad/forge.py`) refuses, **when**
    `board-web.sh install` or `refresh` runs, **then** it exits 1 with one stderr line starting
    `board-web.sh: ` naming `forge.json`, and a board already installed stays as it was (files and
    unit unchanged). **Given** GitLab and no `glab` in `PATH`, **then** it exits 3 with
    `board-web.sh: the GitLab CLI (glab) is needed on the server (install/glab-install.sh)`.
    That line, and every other new mention of `glab` in `squad/board-web.sh` (messages, comments,
    the lookup, written `command -v glab`, unquoted), passes `tests/gitlab_backend.sh`'s check
    "#45 AC21 — no direct glab in squad/ (but forge_gitlab.py) nor in the GitHub and GitLab
    renders" unchanged: no `glab` followed by a space and a lower-case letter, no `"glab"` or
    `'glab'` (pattern ``(?<![\w.-])glab [a-z]|"glab"|'glab'``). `board-web.sh` never runs `glab`
    itself: it only looks for it.
25. **Given** `web/server.ts`, **when** it starts with `BOARD_FORGE=gitlab`, **then** it accepts
    `BOARD_REPO` as a GitLab path (criterion 12's part rule, two parts or more) and
    `BOARD_FORGE_URL` passing the same URL rule, reads with the shared GitLab reader through
    `glab` (criterion 17's lookup) and serves `{state: 'ok', …, forge: {type: 'gitlab', url}}` in
    `/board.json` and `/events`; with a bad value it exits 2 with `Set BOARD_REPO=group/project and
    BOARD_FORGE_URL=https://<host>[:<port>][/<path>]`. Without `BOARD_FORGE` it behaves as on
    `main` (`isRepo`, `gh`, the same message). It does not read the profile's `forge` key again:
    `forge.json` is already the squad's configuration. Checked by running the start-up code with
    the environment and a stub `glab`, or by a test of its exported start-up function.

### Docs, skill and foreman

26. **Given** `docs/squad-board.md`, **when** it is read, **then** it has a section `## On GitLab`
    saying: the panel reads GitLab with `glab` signed in on the owner's computer for the instance
    (`glab auth login --hostname <host>`, with the owner's own account, which must see the project
    and, for the bring-in buttons, may set labels); type the project's address (gitlab.com,
    self-hosted, subgroups, path prefix allowed); the board follows the forge of the project's
    `.factory/project.yaml` and says when it differs; the web board reads GitLab with the server's
    `glab` (the squad's token, signed in by `glab-login.sh`) from `forge.json`; still experimental.
    Its GitHub text stays.
27. **Given** `docs/manual-setup.md` "What differs from GitHub", `docs/quick-start.md` "On GitLab"
    and `README.md` "On GitLab", **when** they are read, **then** none says the board is GitHub
    only or not available on GitLab; the manual-setup bullet says the squad board works on GitLab
    and links `squad-board.md#on-gitlab`; `orca-board/README.md` names `glab` next to `gh`.
28. **Given** the install skill's step 8, **when** it is read, **then** its `**GitLab.**` part
    offers the web board with the same `board-web.sh install` command as the GitHub text, and says
    the server's `glab` (step 5) is what it reads with; the GitHub text of step 8 is unchanged and
    #76's AC4 (frozen skill lines, in order) still passes.
29. **Given** a GitLab profile rendered with `render.py`, **when** the foreman's `SOUL.md` is read,
    **then** its web board paragraph says ``It reads GitLab with this server's `glab`, the squad's
    own account.`` and no line of any GitLab-rendered SOUL contains `GitHub` (#45 AC22, without its
    exception for the board line); the source line uses `{{forge_name}}` and `{{forge_cli}}`, so the
    GitHub render is unchanged (criterion 4).
30. **Given** every file this change adds or edits, **when** it is grepped, **then** none holds a
    line starting with `depends on` (any case, #35 AC29), no GitLab token (`glpat-`), and the
    plugin manifest keeps `"execution": "trusted-worker"`, the same `capabilities`, and a name
    that still holds `(experimental)`; its `description` names both the GitHub CLI and the GitLab
    CLI, and its `version` is raised (`0.4.0`).

## Out of scope

- Any change for a GitHub squad: its query, its calls, its stored data, its unit, its board.
- The GitLab install, tokens and sign-in themselves (#76): this topic reuses `glab-install.sh`,
  `glab-login.sh` and the server's glab sign-in as they are; it adds no token and no new sign-in
  step on the server.
- Taking the board out of "experimental".
- Any other forge (GitHub Enterprise, Gitea, Bitbucket…).
- GitLab-only features on the board: epics, iterations, issue weights, approvals, the
  "Pipelines must succeed" setting.
- Opening the bot's conversation from the board, following several projects at once (unchanged
  limits of the board).
- `issue-stale` / `issue-locked-at` and the "Stale locks" automation on GitLab.

## Existing checks changed

- `tests/gitlab_install.sh`, check "AC32a — step 8: a GitLab part says the web board is not
  available yet on GitLab (#47)" (added by #76): contradicted on purpose. Step 8's GitLab part now
  offers the web board (criterion 28). It becomes a check that the GitLab part names `glab` and
  offers `board-web.sh install`.
- `tests/gitlab_install.sh`, check "AC32a — step 8: that GitLab part does not offer board-web.sh
  install" (added by #76): contradicted on purpose, for the same reason; removed (the GitLab part
  now offers it).
- `tests/gitlab_install.sh`, check "AC34 — manual setup differences: the squad board is GitHub only
  (#47)" (added by #76): its claim is contradicted on purpose (criterion 27). Its condition (a
  paragraph naming `board` and `#47`) may still pass, but its name and intent become false: it
  becomes "the squad board works on GitLab" (a paragraph naming `board`, `GitLab` and
  `squad-board.md#on-gitlab`).
- `tests/gitlab_backend.sh`, check "#45 AC22 — GitLab render: no SOUL line contains GitHub but the
  foreman's web board line, which stays" (added by #45), and its helper `neutral.py`'s
  `assert board in txt["foreman"]` with `GL_BOARD`: contradicted on purpose. The GitLab render's
  foreman line now says GitLab and `glab` (criterion 29), so the exception and the assert go; the
  check becomes "no SOUL line contains GitHub" and the foreman's line is checked by criterion 29.

`tests/gitlab_backend.sh`, check "#45 AC21 — no direct glab in squad/ (but forge_gitlab.py) nor in
the GitHub and GitLab renders" (added by #45), is **not** changed: it scans `squad/board-web.sh`
too, and every `glab` mention this topic adds there passes it (criterion 24); the foreman's GitLab
line of criterion 29 (`` `glab`, ``) passes it as well.

`tests/fixtures/files.sha256` (`install/bootstrap.sh`, `install/gh-login.sh`, `templates/.github/`),
`github-install.before-76.sha256`, `skill.before-76.md` and the render snapshots are not touched:
this topic changes none of those files, and the GitHub render stays byte for byte (criterion 4).
`orca-board/src/*.test.ts` are not under `tests/`; criterion 1 keeps them unchanged. A new frozen
copy is added, `tests/fixtures/board-web.before-47.sh` (criterion 3), which changes no existing
check.

## Technical impact

- **`orca-board/src/gitlab.ts`** (new, pure): the GitLab reader. Given a function that runs one
  `glab api` read and answers parsed JSON, the instance URL and the project path, it makes the
  calls of criteria 6-10 and answers a `GhAnswer` (the shape `buildBoard` already reads), so
  `board.ts` and its GitHub path stay as they are. Also the address rules (criteria 11-13), the
  candidate search, and the profile's `forge` reader (criterion 14: block and one-line forms, no
  YAML library). Pagination as `forge_gitlab.py`: `per_page=100&page=n`, stop under 100 items.
- **`src/worker.ts`**: `deps.glab` next to `deps.gh`; `repo.set` / `board()` branch on the stored
  value (criteria 11, 20); GitLab error messages (criterion 16); `issues.bringIn` through a `PUT`
  on GitLab (criterion 19); the `track` key of a GitLab project is its address (criterion 18). The
  GitHub branch keeps its code and argv (criterion 2).
- **`src/protocol.ts`**: `BoardAnswer`'s `ok` and `error` states gain an optional
  `forge?: { type: 'gitlab'; url: string }`, absent on GitHub. The panel ↔ worker requests keep
  their names and inputs.
- **`src/view.ts`**: `safeUrl` becomes the exported pure `openableUrl(url, forge?)` (criteria 21,
  22); `Cannot read GitLab.`; the
  form's label and hint. **`web/client.ts`**: unchanged but for its comment.
- **`src/panel.ts`**: the click handler on `a[data-external]` opens a link only when
  `openableUrl(href, answer.forge)` allows it, in place of its own `https://github.com/` test
  (criterion 22), so GitLab links open in the panel and GitHub ones behave as today.
- **`web/server.ts`**: `BOARD_FORGE` / `BOARD_FORGE_URL`, the GitLab reader through `glab`
  (criterion 25).
- **`squad/board-web.sh`**: reads `$OUT/forge.json` (absent → GitHub, as today; invalid →
  criterion 24), checks a GitLab url with `gitlab_url_ok` from `$KIT/squad/forge.py`, requires
  `glab` on GitLab, and adds the two `Environment=` lines on GitLab only.
- **How the panel authenticates (PO question 2)**: with **`glab` signed in on the owner's
  computer**, as the panel uses `gh` today and as `forge_gitlab.py` uses glab on the server
  (`glab api --hostname <host[:port]> <full URL>`, the token never in argv). Reason: #76 made `glab`
  the squad's GitLab CLI and documented `glab auth login --hostname`; the panel already runs the
  owner's own forge CLI with the owner's own account, so this needs no token in the plugin, no new
  capability and no new setting. The web board uses the server's glab, signed in by
  `glab-login.sh` (#76), as it uses the server's `gh` today.
- **Where the panel learns the forge (PO question 3)**: from the squad's own configuration, the
  `forge` key of the project's `.factory/project.yaml`, which is what `render.py` writes
  `forge.json` from. `forge.json` itself lives on the server and the panel runs on the owner's
  computer, so the panel cannot read it; the profile is in the project, which the panel reads
  anyway (it already reads `support_label` there). The owner types the project's **address** in
  the existing repo field (no new field, no stored forge): it only locates the project; the board
  shows it only when the profile's `forge` says the same type and url (criterion 14), and says so
  otherwise. The web board, on the server, reads `forge.json` itself through `board-web.sh`.
- **Stored data**: the panel's `repo` key may now hold a GitLab address (a string, as before);
  `track` keeps `{repo, positions, moves}`, keyed by that address on GitLab. A stored `owner/name`
  is read as before. `forge.json` and the profile's `forge` key keep #45's format; no new key.
- **Docs and texts**: `docs/squad-board.md` (`## On GitLab`), `docs/manual-setup.md`,
  `docs/quick-start.md`, `README.md`, `orca-board/README.md`, `orca-board/orca-plugin.json`
  (description, version 0.4.0), the install skill's step 8 GitLab part,
  `squad/bots/foreman/SOUL.md` (one line through `{{forge_name}}` / `{{forge_cli}}`). No new docs
  page, so `site/src/data/site.mjs` is unchanged.
- **Tests**: `orca-board/src/gitlab.test.ts`, `src/gitlab-fixtures.ts`, new cases in
  `worker.test.ts` and `view.test.ts`; `tests/board_gitlab.sh` (in `T_SECTIONS` / `T_GROUPS`),
  `tests/fixtures/board-web.before-47.sh`; the checks of "Existing checks changed".
- **Dependencies**: **no new runtime dependency.** The panel uses `glab` on the owner's computer
  only for a GitLab project (as it needs `gh` for a GitHub repo); the server's `glab` is #76's.
  No npm package, no YAML library in the plugin.
- **Cost**: GitLab has no single query for the board: per refresh, about 8 list calls plus, per
  topic, 3 calls (label events, notes, `closed_by`) and 2 more when it has a merge request. A
  squad with 15 topics makes about 60-80 `glab` calls a minute, well under gitlab.com's
  authenticated API limits; the web board's `BOARD_POLL_MS` (30 s) stays.

## Risks

- **`self-change`**: the PR changes `squad/board-web.sh`, the foreman's SOUL, the install skill,
  the plugin and `tests/`: a human reads the diff.
- **`security`**: the panel runs the owner's `glab` with the owner's account and may add a label
  (bring-in); the web board runs the squad's glab token on the server, read-only. Mitigations: no
  token in the plugin, argv, storage or logs (criterion 10); the web board stays tailnet-only and
  without buttons; links open only on the squad's instance (criteria 21, 22); the label is added only
  to issues the board lists outside the squad (criterion 19).
- **`untrusted-instructions`**: issue titles, notes and descriptions on GitLab are data written by
  anyone who can comment; the view escapes them as on GitHub. As on GitHub, the board does not
  filter the escalation note by author: a note shaped like an escalation could show a false
  question on a topic already waiting. Unchanged from GitHub, noted.
- **`user-data`**: the panel's `repo` key and `track` gain a GitLab form; existing GitHub values
  are read as before (criterion 20). `forge.json` and the profile keep their format.
- **`large-diff`**: a new reader, worker and server branches, `board-web.sh`, docs and two test
  suites; it may pass 1000 lines and wait for the owner.
- The orca-board tests are not run by CI (`ci.yml` runs `tests/test.sh` only): the PR must show
  the output of `orca plugin test .`. Unchanged gap, made more visible by this topic.
- Untested by the fakes, to check by hand on a real GitLab project before release (Yoan's GitLab
  test project from #76): the exact answers of `closed_by`, `resource_label_events` and `diffs` on
  the pinned instance version, a path-prefixed self-hosted instance, and the time a refresh takes
  with many topics (many `glab` processes).

## Open questions
