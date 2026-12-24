# Spec #47: the squad's web board on GitLab

## Context

- Issue: https://github.com/yoanbernabeu/agentic-squad/issues/47. PO brief:
  https://github.com/yoanbernabeu/agentic-squad/issues/47#issuecomment-7894447593.
- Yoan's first Go, "after the GitLab install topic" (#76, shipped in v0.25.0):
  https://github.com/yoanbernabeu/agentic-squad/issues/47#issuecomment-7894524302.
- Yoan's Go to cut the topic in two:
  https://github.com/yoanbernabeu/agentic-squad/issues/47#issuecomment-8024125220. This spec is the
  first piece, the web board. The Orca panel on GitLab is
  https://github.com/yoanbernabeu/agentic-squad/issues/104.

The issue's constraints bind this spec: the board reads the forge through the squad's own
configuration (`forge.json`, written by `squad render` from the profile's `forge` key), **not a second
setting**; **no change for a GitHub squad**; the board stays experimental.

How the code is today (checked on `main` at `2ac27c1`, v0.31.0):

- **The server can read GitLab** (#76): `install/glab-install.sh` installs a pinned `glab`
  (`/usr/local/bin/glab`, 1.140.0), `install/glab-login.sh` signs it in for the `orca` user (token
  stored by glab in `~/.config/glab-cli/config.yml`, mode 0600).
- `forge.json` sits in the squad's home on the server and is read by `LoadConfig` of
  `internal/forge/env.go`: it accepts only an object with a known `type` (`github`, `gitlab`), a
  `url` (`https://github.com`, or one that `GitLabURLOK` accepts) and no other key.
- `squad forge`'s GitLab adapter, `internal/forge/gitlab/gitlab.go`, reads with `glab api --hostname
  <host[:port]> <url>/api/v4/...` (the full URL in every call, never glab's default host). A project
  is `projects/<path with every / as %2F>` (`Project`); numbers are iids; `mrStates` maps
  `opened`/`locked` → `OPEN`, `closed` → `CLOSED`, `merged` → `MERGED`.
- **The web board's install is Go**: `BoardWeb` in `internal/cli/boardweb.go` (`squad board-web`)
  builds the board, writes the systemd user unit with `Environment=BOARD_REPO=<repo>`, and never
  reads `forge.json`. `squad/board-web.sh` is only a shim over it; the messages still start with
  `board-web.sh: `.
- **The web board's server**, `orca-board/web/server.ts`, runs the query of `src/worker.ts`
  (`QUERY`) with the server's `gh` every 30 s, and `src/board.ts` (`buildBoard`) turns the answer
  (`GhAnswer`) into the board. It refuses a `BOARD_REPO` that is not `isRepo` (`owner/name`). When
  `gh` fails, the board becomes `{state: 'error', repo, message}`, the message being the first line
  of `gh`'s error, at most 200 characters; the next good read brings the board back.
- **The page** is drawn by `src/view.ts`, shared with the Orca panel: it opens only
  `https://github.com/` links (`safeUrl`; `src/panel.ts` repeats that test on a click), says `Cannot
  read GitHub.` on an error, and adds the panel's repo form, labelled "GitHub repository", under it.
  `web/client.ts` removes the buttons that change something: the page is read-only.
- **Texts that say the board is GitHub only**: `docs/manual-setup.md` "What differs from GitHub",
  `docs/quick-start.md` "On GitLab", `README.md` "On GitLab", the `**GitLab.**` part of the install
  skill's step 8, and the foreman's SOUL (`squad/bots/foreman/SOUL.md`, "The web board": "It reads
  GitHub with this server's `gh`"), which `TestGitLabRenderSpeaksGitLab` lets through.
- The board's own tests (`orca-board/src/*.test.ts`) run with `orca plugin test .`, not in the CI
  (`.github/workflows/ci.yml`: Go tests and the website). They are outside the tests lane of this
  repo (`tests/`, `**/*_test.go`, `**/testdata/`).

## User story

As the owner of a squad that works on a GitLab project (gitlab.com or a self-hosted instance), I
want the web board to show my squad's topics and what waits for me, read through the forge my squad
is set up for, so that I follow my squad from my phone without reading labels on GitLab by hand,
while a GitHub owner sees exactly the board they have today.

## Acceptance criteria

Two places check them, both offline:

- **The board's code** (`orca-board/`): new tests in `orca-board/src/gitlab.test.ts` (criteria 5-12,
  17 and 18) and new cases in `src/view.test.ts` (13 and 14), run with `orca plugin test .`, with a
  canned `glab` (no `glab`, `gh` or network is ever started) and GitLab API answers as fixtures in a
  new `src/gitlab-fixtures.ts`. These files are outside the tests lane: factory-guard refuses them
  in a commit of the tests role, so dev writes them, from the criteria. Criterion 1 is the existing
  tests, run the same way.
- **The kit** (`squad board-web`, docs, skill, foreman SOUL): Go tests, run by `go test ./...` and
  the CI, written by the tests role. Criteria 3, 15 and 16, the source lines of 2 and 14, and the
  texts of 19-21 and 23: a new `internal/cli/boardweb_gitlab_test.go`, on `boardWorld` of
  `boardweb_test.go` (temporary HOME, fake node, npx, systemctl and tailscale) with a stub `glab`
  added to its `PATH`, and `kitRoot(t)` for the texts. Criteria 4 and 22: `internal/render`.

The files that must not change (criteria 1, 2 and 23) are read in the PR's diff, at review.

"The fixture instance" is `https://gitlab.example.com:8443/gitlab`, host `gitlab.example.com:8443`,
project `acme/sub/shop`, encoded `acme%2Fsub%2Fshop`. A GitLab call "for `<endpoint>`" is the argv
`api --hostname gitlab.example.com:8443 https://gitlab.example.com:8443/gitlab/api/v4/<endpoint>`.

### GitHub stays as it is

1. **Given** the change, **when** `orca plugin test .` runs in `orca-board/`, **then** every test
   of `src/board.test.ts`, `src/view.test.ts` and `src/worker.test.ts` of `main` at `2ac27c1` is
   still there, word for word, and passes; the new cases of `view.test.ts` come after them, and
   `src/fixtures.ts` is unchanged.
2. **Given** a GitHub squad, **when** the panel or the web board reads its repo, **then** nothing
   differs from `main`: `src/worker.ts` and `src/board.ts` are unchanged (so are `QUERY`, the
   panel's `gh` calls and its stored data); `web/server.ts` without `BOARD_FORGE` still calls
   `gh(['api', 'graphql', '-f', ` with `QUERY` and the `owner`, `name` and `support` fields as
   written on `main`, never starts `glab`, and its answers hold **no** `forge` key.
3. **Given** `squad board-web install` (`BoardWeb`) for a squad home holding `project.yaml`
   (`repo: acme/shop`) and either no `forge.json` or `forge.json` = `{"type": "github", "url":
   "https://github.com"}`, **when** it runs, **then** the unit file it writes is byte for byte the
   one `main` writes for the same home, which `TestBoardWebListensOnTheTailnetAddressOnly` of
   `internal/cli/boardweb_test.go` spells out in full; it holds no `BOARD_FORGE` line; the calls
   it makes are those of `main`; and every `TestBoardWeb...` test of that file passes unchanged.
4. **Given** the GitHub reference profiles (`default`, which is the template, `roles` and
   `prefixed`) rendered by `internal/render`, **when** `TestRenderMatchesTheGoldenFiles` runs,
   **then** their subtests pass with `internal/render/testdata/golden/{default,roles,prefixed}/`
   unchanged, so the GitHub line "It reads GitHub with this server's `gh`, the squad's own
   account." stays, byte for byte.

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
   `state` → `OPEN`/`CLOSED`/`MERGED` (as `mrStates` of `internal/forge/gitlab/gitlab.go`), `draft` → `isDraft`,
   `head_pipeline.status` → `statusCheckRollup.state`: `success` → `SUCCESS`; `failed` and
   `canceled` → `FAILURE`; `created`, `waiting_for_resource`, `preparing`, `pending`, `running`,
   `scheduled`, `canceling`, `manual` and `skipped` → `PENDING`; no `head_pipeline` → `null`. Its
   `additions`/`deletions` are the lines starting with `+` / `-` in the `diff` texts of its diffs
   answer (all pages); a diff with `too_large: true` or `collapsed: true` and an empty `diff`
   counts 0. With 0 merge requests, `closedByPullRequestsReferences.nodes` is empty.
8. **Given** the profile call answers `{"encoding": "base64", "content": <base64 of a profile>}`,
   **when** the reader runs, **then** `profile.text` is the decoded UTF-8 text; **given** it fails
   with a 404 (an error holding `(HTTP 404)`), **then** `profile` is `null` (support label
   `support`, as on GitHub). Any other failed call fails the whole read (criterion 18).
9. **Given** open issues spread over several pages, **when** the reader lists the topics, **then**
   it keeps, newest `updated_at` first, the open issues that carry at least one label of
   `TOPIC_LABELS`, at most 50, reading pages of 100 until it has 50 or a page holds fewer than 100
   items, and at most 10 pages; `releasing` is the closed issues labelled `factory:in-progress`
   or `factory:ready-to-release` (one list call per label, merged without duplicates, newest
   `updated_at` first, at most 10); `shipped` the 5 newest closed issues labelled
   `factory:released`; `inbox` the open issues labelled with the support label (at most 50);
   `everything` the 50 newest open issues by `created_at`.
10. **Given** a fake `glab` that logs each argv, **when** the web board reads the fixture project,
    **then** every call is exactly `api --hostname gitlab.example.com:8443 <full URL>`, four
    arguments and no other, so always a GET with no token in it, with the URL under
    `https://gitlab.example.com:8443/gitlab/api/v4/projects/acme%2Fsub%2Fshop`, the calls are those
    of criteria 6-9 (project, `repository/files/.factory%2Fproject.yaml?ref=<default_branch>`,
    `issues?…`, `issues/<iid>/resource_label_events`, `issues/<iid>/notes?sort=desc&order_by=created_at…`,
    `issues/<iid>/closed_by`, `merge_requests/<iid>`, `merge_requests/<iid>/diffs`).

### The answer, and the page

11. **Given** a web board on GitLab, **when** the server answers, **then** a board is `{state: 'ok',
    …board, forge: {type: 'gitlab', url: 'https://gitlab.example.com:8443/gitlab'}}` with `repo`
    `acme/sub/shop`, and every error answer, the first `Reading the line…` included, carries the
    same `forge` and `repo`.
12. **Given** the glab runner of `src/glab.ts`, called with a fake `existsSync` and `execFile`,
    **when** it starts glab, **then** it starts the first that exists of `/opt/homebrew/bin/glab`,
    `/usr/local/bin/glab` and `/usr/bin/glab`, else `glab`, with a 20 s timeout and an 8 MiB output
    limit, as the server's `gh` does.
13. **Given** a GitLab answer, **when** `render` draws it, **then** every link (card, PR,
    dependency chip, shipped, inbox, outside) goes through criterion 14's rule: an allowed URL is
    kept (with `data-external`), any other becomes `#`; an error answer with `forge.type: 'gitlab'`
    says `Cannot read GitLab.`, shows its message, and has no repo form (that form says "GitHub
    repository", and it is the panel's). An error with no `forge` still says `Cannot read GitHub.`
    with the form. The rest of the page (stations, waiting, shipped, outside) is the same function
    on both forges.
14. **Given** `view.ts` exports one pure function `openableUrl(url, forge?)` (the rule that
    replaces `safeUrl`), used by `render` for every `href` and by `panel.ts`'s click handler on
    `a[data-external]` (which passes the current answer's `forge`, absent today, and calls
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

15. **Given** a squad home with `project.yaml` (`repo: acme/sub/shop`) and `forge.json` =
    `{"type": "gitlab", "url": "https://gitlab.example.com:8443/gitlab"}`, and a stub `glab` in
    `PATH`, **when** `board-web install` runs, **then** it exits 0 and the unit holds the lines of
    the GitHub unit plus, right after `Environment=BOARD_REPO=acme/sub/shop`, exactly
    `Environment=BOARD_FORGE=gitlab` and
    `Environment=BOARD_FORGE_URL=https://gitlab.example.com:8443/gitlab`; `refresh` rewrites the
    unit from `forge.json` again (a changed url reaches the unit on the next sync). The stub `glab`
    is never run: `board-web` only looks for it, with `lookPath`, as it does for node and npx.
16. **Given** a squad home whose `forge.json` is there but refused by `LoadConfig` of
    `internal/forge/env.go` (not valid JSON, an unknown `type`, GitLab with a url `GitLabURLOK`
    refuses…), **when** `board-web install` runs, or `refresh` on an installed board, **then** it
    exits 1 with one stderr line, `board-web.sh: ` followed by that error, which names the file
    (for example `board-web.sh: <home>/forge.json is not valid JSON`), nothing is built or
    started, and a board already installed stays as it was (files and unit unchanged). Only an
    absent `forge.json` means GitHub (criterion 3). **Given** GitLab and no `glab` in `PATH`,
    **then** it exits 3 with `board-web.sh: the GitLab CLI (glab) is needed on the server
    (install/glab-install.sh)` on one line, and nothing changes either. `status`, `remove`, and
    `refresh` when no board is installed (exit 0, no output), do not read `forge.json` and behave
    as on `main`.
17. **Given** `web/server.ts`, **when** it starts with `BOARD_FORGE=gitlab`, **then** it accepts
    `BOARD_REPO` as a GitLab path: two parts or more separated by `/`, each made only of letters,
    digits, `_`, `.` and `-`, and none empty, `.`, `..` or starting with `-`; and `BOARD_FORGE_URL`
    by the rule of `GitLabURLOK` (`internal/forge/env.go`):
    `https://<host>[:<port>][/<path>]`, host of letters, digits, `.` and `-`, port 1 to 65535 with
    no leading 0, path parts of letters, digits, `.`, `_`, `~` and `-`, so no `http://`, user,
    query, fragment, space or trailing `/`. It then reads with the GitLab reader through `glab`
    (criterion 12) and serves the answers of criterion 11 in `/board.json` and `/events`. With a bad
    or missing value, or a `BOARD_FORGE` that is neither empty nor `gitlab`, it exits 2 with `Set
    BOARD_REPO=group/project and BOARD_FORGE_URL=https://<host>[:<port>][/<path>]`. Without
    `BOARD_FORGE` it behaves as on `main` (`isRepo`, `gh`, exit 2 with `Set
    BOARD_REPO=owner/name`). It does not read the profile's `forge` key: `forge.json` is already the
    squad's configuration. Checked through the exported functions `server.ts` calls for its start-up
    (environment in; settings, or the message and exit code 2, out) and for its GitLab read and
    answers, with a canned `glab`.
18. **Given** a read of the board that fails on GitLab, **when** the server answers, **then** it is
    `{state: 'error', repo, forge, message}`, as for a failed `gh` today: the message is glab's own,
    at most 200 characters, and the next good read brings the board back. glab's own message is its
    stderr with every line trimmed, the empty lines and a line that is only `ERROR` (the title glab
    puts above some errors) left out, and the rest joined by one space; with nothing on stderr, it
    is Node's error. So, with glab 1.140.0:

    | On the server | `message` |
    |---|---|
    | glab is missing | `spawn glab ENOENT` |
    | the token is expired, revoked or refused | `glab: 401 Unauthorized (HTTP 401)` |
    | the project is not found, or glab's account cannot see it (GitLab says the same of a private project when glab is not signed in) | `glab: 404 Project Not Found (HTTP 404)` |
    | anything else, such as an instance that does not answer | glab's own message, such as `Get "https://…": tls: failed to verify certificate: …` |

### Docs, skill and foreman

19. **Given** `docs/squad-board.md`, **when** it is read, **then** it has a section `## On GitLab`
    saying: the web board works on GitLab (gitlab.com or self-hosted), installed with the same
    command; it reads the project with the server's `glab` (the squad's token, signed in by
    `glab-login.sh`), read-only, from the squad's `forge.json`, with nothing more to set; the Orca
    panel, its status bar and its notifications are still GitHub only for now, with a link to
    https://github.com/yoanbernabeu/agentic-squad/issues/104; still experimental. Its GitHub text
    stays.
20. **Given** `docs/manual-setup.md` "What differs from GitHub", `docs/quick-start.md` "On GitLab"
    and `README.md` "On GitLab", **when** they are read, **then** each says that the web board works
    on GitLab and that the Orca panel does not yet, and none says that the web board, or the whole
    squad board, is GitHub only or not available; the manual-setup bullet links
    `squad-board.md#on-gitlab`; `orca-board/README.md` says that the web board reads a GitLab
    project with the server's `glab`, and still says the panel reads with `gh`.
21. **Given** the install skill's step 8 (`.claude/skills/install-squad/SKILL.md`), **when** it is
    read, **then** its `**GitLab.**` part offers the web board with the same `board-web.sh install`
    command as the GitHub text, and says that the server's `glab` (step 5) is what it reads with and
    that the Orca panel is GitHub only for now; the GitHub text of step 8 (from its heading to the
    `**GitLab.**` part) is, word for word, the one of `main` at `2ac27c1`.
22. **Given** the GitLab reference profile rendered by `internal/render`, **when** the foreman's
    `SOUL.md` is read, **then** its web board paragraph says ``It reads GitLab with this server's
    `glab`, the squad's own account.`` and no line of any GitLab-rendered SOUL contains `GitHub`
    (#45 AC22, without its exception for the board line); the source line uses `{{forge_name}}`
    and `{{forge_cli}}`, which `forgeValues` of `internal/render/render.go` already gives, so the
    GitHub render is unchanged (criterion 4). Checked by `TestGitLabRenderSpeaksGitLab` and the
    GitLab golden files (see "Existing checks changed").
23. **Given** every file this change adds or edits outside `specs/` and the tests lane, **when** it
    is grepped, **then** none holds a line starting with `depends on` (any case, after spaces or a
    bullet: the squad reads such a line as a dependency) nor a GitLab token (`glpat-`). The plugin
    manifest, `orca-board/orca-plugin.json`, is unchanged: it describes the panel, which still reads
    GitHub only and behaves as before.

## Out of scope

- **The Orca panel on GitLab**: https://github.com/yoanbernabeu/agentic-squad/issues/104. It covers
  the project's address given in the panel and the search for its instance, the check of the
  profile's `forge` key, the owner's own `glab` and its sign-in messages, the status bar, the
  notifications, the bring-in buttons, what the panel stores, its welcome form, manifest and docs.
- Any change for a GitHub squad: its query, its calls, its stored data, its unit, its board.
- The GitLab install, tokens and sign-in themselves (#76): the server's glab is used as it is, with
  no new token and no new sign-in step.
- Taking the board out of "experimental".
- Any other forge (GitHub Enterprise, Gitea, Bitbucket…).
- GitLab-only features on the board: epics, iterations, issue weights, approvals, the
  "Pipelines must succeed" setting.
- Any button on the web board, and following several projects at once (unchanged limits).
- `issue-stale` / `issue-locked-at` and the "Stale locks" automation on GitLab.

## Existing checks changed

- `internal/render/protocol_test.go`, `TestGitLabRenderSpeaksGitLab` (#45's AC22, ported to Go by
  #59): it lets a line naming `GitHub` through when it is the foreman's and holds "squad board".
  Contradicted on purpose: that line now says GitLab and `glab` (criterion 22). The exception goes
  (and the words "but the foreman's board line, which reads the board's own source" of its
  comment), no SOUL line may name `GitHub`, and the test gains the foreman's new sentence.
- `internal/render/testdata/golden/gitlab/bots/foreman/SOUL.md`, read by
  `TestRenderMatchesTheGoldenFiles`, subtest `gitlab` (added by #59): the frozen render holds the
  sentence that changes. Its line 52 takes the sentence of criterion 22; no other line and no other
  golden file changes.

**Not changed, but the new text must pass them:**

- `internal/render/protocol_test.go`, `TestRuleEveryForgeActionGoesThroughTheHelper` (#33, #45 AC21,
  #77 AC19): no file under `squad/` runs `glab` (`runsGlab`) and no rendered instruction calls `gh`,
  `glab` or an API directly (`directForgeCall`). The foreman's new line (`` `glab`, ``) passes both.
  `internal/cli/boardweb.go` is not under `squad/`, and `squad/board-web.sh` does not change.
- `internal/cli/boardweb_test.go`, every `TestBoardWeb...` (criterion 3). Among them,
  `TestBoardWebListensOnTheTailnetAddressOnly` reads the source of `web/server.ts`: the request
  handler still starts with the `fromTailnet` check, then `GET` only, and the lines
  `const host = process.env.BOARD_HOST ?? '127.0.0.1'` and `.listen(port, host, ` stay as written.
  `TestBoardWebRefreshesOnlyAnInstalledBoard` wants a silent `refresh` when nothing is installed
  (criterion 16).
- `internal/cli/handover_test.go`, `TestShimsHandOverToTheBinary`, and `internal/cli/apply_test.go`:
  the shim, the `no squad rendered` message and `apply`'s board refresh do not change.
- The checksums `internal/guard/testdata/pinned.sha256` and `tests/fixtures/files.sha256`: this topic
  changes none of the files they pin.
- `orca-board/src/*.test.ts`: criterion 1 keeps them (outside the tests lane).

No test on `main` reads the skill's step 8, the docs' GitLab texts or the plugin manifest.

## Technical impact

- **`orca-board/src/gitlab.ts`** (new, pure: it imports no Node module): the GitLab reader. Given a
  function that runs one `glab api` read and answers its text, the instance URL and the project
  path, it makes the calls of criteria 6-10 and answers a `GhAnswer` (the shape `buildBoard` already
  reads), so `board.ts` stays as it is. Pagination as `internal/forge/gitlab`:
  `per_page=100&page=n`, stop under 100 items.
- **`orca-board/src/glab.ts`** (new): the glab runner of criteria 12 and 18, the twin of `deps.gh`
  of `src/worker.ts`. It lives in its own file because `worker.ts` does not change here and
  `server.ts` cannot be imported by a test (it listens as soon as it is imported). It only exports:
  importing it does nothing. It is in `src/` so that #104 can use it from the worker.
- **`orca-board/web/gitlab.ts`** (new): the start-up settings, the GitLab read and its answers
  (criteria 11, 17, 18), as exported functions with no side effect on import, like
  `web/tailnet.ts`. The environment is an argument.
- **`web/server.ts`**: takes its settings from there and, on GitLab, reads through it. The `gh`
  function and its call stay. A GitLab read is many calls and can last longer than `BOARD_POLL_MS`:
  while one runs, the next tick is skipped, so reads never pile up.
- **`src/protocol.ts`**: `BoardAnswer`'s `ok` and `error` states gain an optional
  `forge?: { type: 'gitlab'; url: string }`, absent on GitHub. The requests between the panel and
  its worker do not change.
- **`src/view.ts`**: `safeUrl` becomes the exported pure `openableUrl(url, forge?)`, and the GitLab
  error page (criteria 13, 14). **`src/panel.ts`**: only its click handler, which uses that rule.
  **`src/worker.ts`**, **`src/board.ts`** and **`web/client.ts`**: unchanged.
- **`internal/cli/boardweb.go`** (`BoardWeb`): reads `<home>/forge.json` with
  `forge.Env.LoadConfig` (absent → GitHub, as today; refused → criterion 16), which already checks a
  GitLab url with `GitLabURLOK`; requires `glab` on GitLab; adds the two `Environment=` lines on
  GitLab only. Its comment and the help of `board-web` in **`cmd/squad/main.go`** add `glab` to what
  exit code 3 means and `forge.json` to exit code 1. **`squad/board-web.sh`**, the shim, is
  unchanged.
- **Where the web board learns the forge (PO question 3)**: from `forge.json`, through `squad
  board-web` and the unit's environment. **How it signs in (PO question 2)**: with the server's
  `glab`, signed in by `glab-login.sh` (#76), as it uses the server's `gh` today; the token is never
  in an argument, the unit or a file of the board.
- **The plugin manifest does not change**: its description ("Reads the repo with the GitHub CLI
  signed in on this computer") is about the panel and stays true, and nothing the plugin does
  changes, so its version stays `0.3.0`.
- **Stored data**: none changes. `forge.json` keeps #45's format and is only read; the two new
  lines of the unit are rewritten at each sync.
- **Docs and texts**: `docs/squad-board.md` (`## On GitLab`), `docs/manual-setup.md`,
  `docs/quick-start.md`, `README.md`, `orca-board/README.md`, the install skill's step 8 GitLab
  part, `squad/bots/foreman/SOUL.md` (one line through `{{forge_name}}` / `{{forge_cli}}`), and an
  entry under `## [Unreleased]` of `CHANGELOG.md`. No new docs page, so `site/src/data/site.mjs` is
  unchanged.
- **Tests**: in the tests lane, `internal/cli/boardweb_gitlab_test.go` (new) and the two files of
  "Existing checks changed"; outside it, written by dev, `orca-board/src/gitlab.test.ts`,
  `src/gitlab-fixtures.ts`, and new cases in `view.test.ts`.
- **Size outside the tests lane**, estimated: about 410 lines of code and docs: code about 350
  (`src/gitlab.ts` 200, `src/glab.ts` 25, `web/gitlab.ts` 45, `web/server.ts` 20, `boardweb.go` and
  `main.go` 40, `view.ts`, `panel.ts` and `protocol.ts` 20), docs, skill, SOUL and changelog about
  60. The board's own tests and fixtures, counted apart: about 480 more, since `*.test.ts` is not in
  `paths.tests`. About 890 in all.
- **Dependencies**: **no new runtime dependency.** The server's `glab` is #76's. No npm package.
- **Cost**: GitLab has no single query for the board: per read, about 8 calls plus, per topic, 3
  (label events, notes, `closed_by`) and 2 more when it has a merge request, and 1 per shipped
  issue. A squad with 15 topics makes about 80 `glab` calls per read, so at most about 160 a minute
  at `BOARD_POLL_MS` (30 s, unchanged), well under gitlab.com's authenticated API limits.

## Risks

- **`self-change`**: the PR changes the foreman's SOUL (`squad/`) and the install skill
  (`.claude/skills/`), and the code behind `squad/board-web.sh` on every server
  (`internal/cli/boardweb.go`): a human reads the diff.
- **`security`**: the web board runs the squad's glab token on the server. Mitigations: every call
  is a GET, pinned to the squad's instance with `--hostname` and the full URL (criterion 10); no
  token in the code, an argument, the unit or a log; the board stays tailnet-only, GET-only and
  without buttons; links open only on the squad's instance (criteria 13, 14); a refused `forge.json`
  leaves the installed board as it was (criterion 16). An error page shows the project's API address
  at most, to the tailnet only.
- **`untrusted-instructions`**: issue titles, notes and descriptions on GitLab are data written by
  anyone who can comment; the view escapes them as on GitHub. As on GitHub, the board does not
  filter the escalation note by author: a note shaped like an escalation could show a false
  question on a topic already waiting. Unchanged from GitHub, noted.
- **`large-diff`**: about 890 lines outside the tests lane, under the 1,000 of `large_diff_lines`
  but close to it, more than half of them the board's own tests. Above 1,000, the PR waits for the
  owner.
- The orca-board tests are not run by the CI, so the PR must show the output of `orca plugin test .`.
  On the squad's server, Orca 1.4.308 cannot run them (`Cannot find module …
  orca-test-register.mjs`, on `main` too): dev needs an Orca that ships its test harness, or says in
  the PR how the tests were run. Dev also writes both the code and these tests, with no failing test
  from the tests role first: review compares them with criteria 1, 5-14, 17 and 18 one by one.
- Untested by the fakes, to check by hand on a real GitLab project before release (Yoan's GitLab
  test project from #76): the exact answers of `closed_by`, `resource_label_events` and `diffs` on
  the instance's version, a path-prefixed self-hosted instance, and the time a read takes with many
  topics (many `glab` processes).

## Open questions

None.
