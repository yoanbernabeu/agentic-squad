# Spec #104: the Orca panel on GitLab

## Context

- Issue: https://github.com/yoanbernabeu/agentic-squad/issues/104. PO brief:
  https://github.com/yoanbernabeu/agentic-squad/issues/104#issuecomment-8024196796. Yoan's Go, once
  #47 had shipped: https://github.com/yoanbernabeu/agentic-squad/issues/104#issuecomment-8032909233.
- This is the second half of https://github.com/yoanbernabeu/agentic-squad/issues/47, whose web board
  shipped in v0.32.0. Its first text, approved before the cut, covered the panel too
  (`specs/47-board-gitlab.md` at `7d0c8db`); this spec corrects it against what #47 shipped.

How it is today (checked on `main` at `430c22a`, v0.32.1; #103 did not touch `orca-board/`):

- **The panel reads GitHub only.** `orca-board/src/worker.ts` ignores a stored `repo` that is not
  `isRepo` (`owner/name`), runs one `gh api graphql` query per refresh (`deps.gh`, `QUERY`), and adds
  a label with `gh issue edit` (`issues.bringIn`). It is unchanged since before #47.
- **The GitLab reader is there and is reused as it is**: `readGitLab(run, url, repo)` in
  `src/gitlab.ts` answers a `GhAnswer` for `buildBoard`, and `glab(args)` in `src/glab.ts` runs the
  owner's `glab` without a shell and fails with glab's message on one line.
- **So are the forge and its links**: `BoardAnswer` has an optional `forge: {type: 'gitlab', url}`
  (`src/protocol.ts`), `openableUrl(url, forge?)` in `src/view.ts` is the only rule for links, and
  `src/panel.ts` already passes the answer's `forge` to it.
- On a GitLab error, `render` draws no form and no way to choose another project: right for the web
  board, a dead end for the panel.
- `isProject` and `isInstance` (the rule of `GitLabURLOK`, `internal/forge/env.go`) are private to
  `web/gitlab.ts`.

What was checked on `glab` itself (1.140.0, the kit's pin, against gitlab.com and a local fake server):

- Signed out, `glab api` still sends the request, without a token, exits 1, and its message has no
  word about signing in: a private project answers `glab: 404 Project Not Found (HTTP 404)`, as one
  the account cannot see. Only `/api/v4/user` tells them apart: `glab: 401 Unauthorized (HTTP 401)`.
- A page that is not the API gives `glab: HTTP 404`, or HTML with exit 0 after a redirect.
- `glab auth login --hostname <host>` keeps the token for an instance under a path too, and
  `glab api --hostname <host> <full URL>` then sends it.
- **`glab api --hostname <host>:<port>` is refused** (`error parsing --hostname: invalid hostname.`),
  in 1.60.0, 1.90.0, 1.120.0, 1.140.0 and 1.141.0, even when signed in to that `<host>:<port>`. The
  web board and `squad forge` make that same call: see "Out of scope" and "Risks".

## User story

As the owner of a squad that works on a GitLab project, on gitlab.com or on my own instance, I want
the Orca panel, its status-bar count and its notifications to follow that project, so that I see in
Orca what waits for me, as a GitHub owner does.

## Acceptance criteria

Criteria 1-12 and the form of 13 are checked by the board's own tests, offline, with a canned
`deps.glab` and `deps.gh`; the `timeoutMs` of criterion 10, the manifest of 13, and 14, by Go tests of
the tests lane.

"The fixture" is the one of `src/gitlab-fixtures.ts`: instance `https://gitlab.example.com:8443/gitlab`,
project `acme/sub/shop`, `<host>` = `gitlab.example.com:8443`. "GET `<url>`" is the argv `api
--hostname <host> <url>`. Backticks inside a quoted message are part of it.

### GitHub stays as it is

1. **Given** the change, **when** the board's tests run, **then** every test of `src/*.test.ts` on
   `main` at `430c22a` is still there, word for word, and passes, with `src/fixtures.ts` unchanged.
   **Given** a stored `acme/shop`, **when** it is read, refreshed, and an issue is brought in,
   **then** `deps.gh` gets exactly the argv of `main`, `deps.glab` is never called, the answers have
   no `forge` key, and the storage holds `repo` = `acme/shop` and `track.repo` = `acme/shop`.

### The project's address

2. **Given** the panel's field, **when** a value is submitted, **then**, once trimmed:

   | Typed | Stored in `repo` |
   |---|---|
   | `acme/shop` (what `isRepo` accepts) | `acme/shop`, a GitHub repo as today |
   | `https://gitlab.com/group/project` | the same |
   | `https://gitlab.example.com:8443/gitlab/acme/sub/shop.git/` | `https://gitlab.example.com:8443/gitlab/acme/sub/shop` |
   | `https://gitlab.com/group/sub/project/-/issues?state=opened` | `https://gitlab.com/group/sub/project` |
   | `https://GitLab.com:443/Group/Project` | `https://gitlab.com/Group/Project` |

   That is: cut from the first `/-/`, then drop the trailing `/`, then one trailing `.git`; the host
   in lower case, `:443` dropped, the path's case kept. What is left is an accepted address if:
   - it is `https://<host>/<p1>/…/<pn>`, on another host than `github.com`, and no part is empty, `.`,
     `..` or starts with `-`;
   - at least one pair (instance, project) of criterion 4 passes both rules, as they are in the code.
     `isProject`: two parts or more, each of `A-Z a-z 0-9 _ . -` only, not `.` or `..`, not starting
     with `-`. `isInstance`: `https://`, a host of `A-Z a-z 0-9 . -` only, a port from 1 to 65535 (no
     leading 0) if any, and any number of path parts, each of `A-Z a-z 0-9 _ . ~ -` only.

   So the last two parts take the project's characters, and `~` may only stand before them. Characters
   are read as typed: nothing is decoded or encoded.
3. **Given** any other value, **when** it is submitted, **then** the request fails with code
   `invalid_params` and `Write the repo as owner/name, like acme/shop, or paste the address of your
   GitLab project, like https://gitlab.com/group/project.` (one line), nothing is stored and no
   command runs. So no address is stored that no try of criterion 4 can match. Refused, for example:
   `acme/sub/shop`, `gitlab.com/group/sub/project`, `http://gitlab.com/group/project`,
   `https://gitlab.com/group`, `https://github.com/acme/shop`, `https://me@gitlab.com/group/project`, a
   port `0` or `65536`, and, outside what criterion 2 cuts, a query, a fragment, a space, `$(id)`, and a
   path part that is empty, `.`, `..` or starts with `-`. After `https://gitlab.example.com/`:

   | Path typed | Result |
   |---|---|
   | `~git/acme/shop` | stored; its only pair is `https://gitlab.example.com/~git` with `acme/shop` |
   | `acme/pro~ject`, `pro~ject/shop`, `acme/pro~ject/shop` | refused: `~` in one of the last two parts |
   | `acme/a%2Fb`, `acme/é`, `acme/a:b`, `acme/a@b` | refused: neither rule takes these characters |
   | `a%2Fb/acme/shop`, `é/acme/shop`, `a:b/acme/shop`, `a@b/acme/shop` | refused, for the same reason |
4. **Given** a stored address `https://<host>/<p1>/…/<pn>`, **when** the worker looks for the
   project, **then** it tries, in this order, the instance `https://<host>` with the project
   `p1/…/pn`, then `https://<host>/p1` with `p2/…/pn`, and so on while the project has two parts or
   more, keeping only the pairs that `isInstance` and `isProject` accept (at least one, by
   criterion 2). Each try is one GET `<instance>/api/v4/projects/<project, each / as %2F>`. The first
   answer that is a JSON object whose
   `path_with_namespace` equals the project, case ignored, gives the instance and the project's path
   as GitLab writes it. An HTTP 401, 403 or 404, or an answer that is not that object, moves to the
   next try; any other failure stops the search with criterion 7's message. For the fixture, the
   first try gets `glab: HTTP 404` and the second one finds `acme/sub/shop`. The project found is
   kept in memory, not stored: the next reads do not search again, until a read fails or the address
   changes.

### The squad's forge

5. **Given** the project found, **when** it is read with `readGitLab`, **then** the answer is
   `{state: 'ok', …board, forge: {type: 'gitlab', url: <instance>}}` with `repo` the project's path,
   only if the `forge` key of the `.factory/project.yaml` that `readGitLab` returned has `type:
   gitlab` and a `url` that names the same instance (compared after criterion 2's host rule). It is
   read as a block (`forge:`, then indented `type:` and `url:` in any order) or on one line (`forge:
   {type: gitlab, url: …}`), values quoted or not, comments ignored, a commented or indented `forge:`
   not counted. It is checked at every read, with no call added. Otherwise no board is shown, no
   topic is tracked or notified, and the message is:

   | Profile | `message` |
   |---|---|
   | none | `No .factory/project.yaml on the default branch of <project>: the board shows a squad's project only.` |
   | no `forge`, or `type` absent or `github` | `The squad of <project> is set up for GitHub (.factory/project.yaml): follow it as owner/name.` |
   | another `url`, or none (`<url>` is then `no url`) | `The squad of <project> is set up for <url>, not <instance> (.factory/project.yaml).` |

### What the panel says when it cannot read

6. **Given** no try of criterion 4 found the project, **when** the search ends, **then** the worker
   sends GET `<instance>/api/v4/user` for the same instances, in the same order, up to the first
   JSON object with a `username`. If one answers so, or if none answers HTTP 401, the project is
   "not visible"; otherwise glab is "not signed in".
7. **Given** a GitLab project that cannot be read, at any call, **when** the worker answers,
   **then** it is `{state: 'error', repo, message, forge: {type: 'gitlab', url}}`: the project's path
   and its instance once found, else the stored address and `https://<host>`. `message` is, with
   `<host>` holding its port if any:

   | Cause | `message` |
   |---|---|
   | glab missing (`ENOENT`) | ``The GitLab CLI (glab) is not installed on this computer. Install it, then run `glab auth login --hostname <host>`.`` |
   | not signed in (criterion 6), or HTTP 401 while a project found is read | ``The GitLab CLI (glab) is not signed in to <host> on this computer, or its token has expired. Run `glab auth login --hostname <host>`.`` |
   | not visible (criterion 6) | ``GitLab project not found at <address>, or the account glab is signed in with cannot see it. Check the address, or run `glab auth login --hostname <host>` with another account.`` |
   | anything else | glab's own message, at most 200 characters |

8. **Given** a GitLab error, **when** `render` draws it, **then** the page says `Cannot read
   GitLab.` and the message, and has a `data-change-repo` button, `Follow another repository`, which
   leads to the welcome form. It still has no `data-repo-form`; the web board, whose `client.ts`
   removes every `data-change-repo`, looks as before.

### Status bar, notifications and bring-in

9. **Given** the fixture read twice, the second time with topic 9 newly on `factory:needs-human`
   after Review, with a question, **when** the second read ends, **then** the status bar says `1
   waiting for you` (`warning`), its tooltip starts with `acme/sub/shop: #9 wait for you.`, exactly
   one notification is shown, `review asks you, on #9` with the question, and `track.repo` is the
   stored address. With nothing waiting it says `<n> on the line` (`neutral`); on an error, `Squad
   board: cannot read` (`danger`) with the message as tooltip.
10. **Given** a GitLab read, which can last longer than the minute between two polls and than the 30 s
    Orca gives a panel's request, **then**, "the last answer" being that of the last read that ended,
    a board or an error, kept in memory and forgotten when the stored address changes:

    | Request for the stored address | A read of it runs | None runs |
    |---|---|---|
    | `board.get` without `force`, a last answer exists | the last answer at once, whatever its age; no read starts | the same |
    | `board.get` without `force`, no last answer | waits for that read and returns its answer | starts one and waits for it |
    | `board.get` with `force: true`, `repo.set`, a refresh | waits for that read and returns its answer, even with a last answer; no other read starts after it | starts one and waits for it |
    | a poll | starts nothing | starts one |

    - An answer waited for is returned as it is, a board or an error (`{state: 'error', …}`).
    - A read that ends with another answer than the last one, or with the first one, posts
      `board.changed` itself.
    - A read is dropped if, when it ends, its address is not the stored one, or if the read of a
      bring-in (criterion 11) started after it for the same address. It then changes nothing: no last
      answer, post, status bar, storage or notification.
    - A request that waits for a dropped read never returns that read's answer. If the stored address
      changed, it returns, when that read ends, what a `board.get` without `force` sent then would: the
      answer for the new address. If a bring-in replaced the read, it returns the answer of the read
      that replaced it.
    - A new address does not wait for the read of the old one: its own read starts at once.
    - `src/panel.ts` passes `timeoutMs: 120_000`, Orca's maximum, with each of its requests.

    Each case is tested with a `deps.glab` held pending, then released.
11. **Given** a GitLab board that lists issue 12 outside the squad, **when** `issues.bringIn` gets
    `[12]` for `po` (or `discovery`), **then** `deps.glab` gets exactly `api --hostname <host>
    --method PUT --raw-field add_labels=factory:intake
    <instance>/api/v4/projects/acme%2Fsub%2Fshop/issues/12` (or `add_labels=<supportLabel>`), then the
    board is read again, and posted, by a read that starts as soon as the last PUT has answered, even
    if another one runs: that one, started before, may lack the label, so it is dropped as criterion 10
    says. Requests that come while the new read runs join it. A number the board does not list
    outside the squad is refused as on GitHub, with no call. A failure gives `Could not add <label>
    to #12: <message of criterion 7>` (`action_failed`); a PUT whose answer's `labels` lack the label
    is one, with `GitLab did not add it: this account may not set labels on the project.`
12. **Given** a GitLab answer, **when** the panel draws it, **then** a link is kept only if it starts
    with the answer's `forge.url` + `/` (so https, that instance, and never `https://github.com/`),
    else it is `#`; and `<img src=x onerror=alert(1)>` as an issue's title, question, author or
    label, in an error message (from the profile's `url`) or in a bring-in failure is shown escaped.
    Every GitLab call reaches `deps.glab` as an array of arguments, with no shell, and none holds a
    token.

### The form, the docs and the manifest

13. **Given** the welcome form, **when** it is drawn, **then** its label is `GitHub repository or
    GitLab project address`, its placeholder is still `owner/name`, and a hint says `Like acme/shop,
    or https://gitlab.com/group/project.`. **Given** `orca-board/orca-plugin.json`, **then** its
    `description` names the GitHub CLI and the GitLab CLI, its `version` is `0.4.0`, its `name` keeps
    `(experimental)`, and `execution` and `capabilities` are those of `main`.
14. **Given** the docs, **when** they are read, **then**:
    - `docs/squad-board.md`, `## On GitLab`, keeps what it says of the web board and says of the
      panel: paste the project's address, gitlab.com or self-hosted, subgroups and an instance under
      a path included; it reads with `glab` signed in on the owner's computer (`glab auth login
      --hostname <host>`), with an account that can see the project and, for the bring-in buttons, set
      its labels; it shows a project only when the `forge` key of its `.factory/project.yaml` names
      the same instance; the status bar and the notifications work too; it is experimental. It no
      longer links issue 104;
    - `docs/manual-setup.md` ("What differs from GitHub"), `docs/quick-start.md` and `README.md` ("On
      GitLab"), `orca-board/README.md` and the `**GitLab.**` part of step 8 of
      `.claude/skills/install-squad/SKILL.md` say that the panel works on GitLab;
    - no file of `docs/`, `site/src/`, `orca-board/` or `.claude/skills/`, nor `README.md`, says that
      the panel is GitHub only or does not work on GitLab. Released entries of `CHANGELOG.md` stay;
    - no file added or edited outside `specs/` and the tests lane has a line that starts with
      `depends on` (any case, after spaces or a bullet), nor `glpat-`.

## Out of scope

- The web board, and any change to what `src/gitlab.ts` and `src/glab.ts` do.
- **An instance on a port.** glab refuses the kit's `--hostname <host>:<port>`, so `squad forge` and
  the web board cannot read one either, and no squad can run there today. The panel accepts such an
  address and shows glab's message. The fix belongs to the whole kit, in an issue of its own.
- A second setting for the forge; a token in the plugin.
- Any other forge; GitLab-only features (epics, weights, approvals).
- Following several projects at once; taking the board out of "experimental".
- Any change for a GitHub squad, beyond the words of the form and of its refusal (criteria 3, 13).

## Existing checks changed

All in `internal/cli/boardweb_gitlab_test.go`, added by #47, because they require the texts to say
that the panel does not work on GitLab yet:

- `TestBoardGitLabDocs`, "AC19 — squad-board.md has a section On GitLab for the web board": it wants
  "GitHub only" said of the panel and the link to issue 104. Both go (criterion 14); the rest stays.
- `TestBoardGitLabDocs`, "AC20 — … says that the web board works on GitLab and the Orca panel not
  yet" (three subtests: `docs/manual-setup.md`, `docs/quick-start.md`, `README.md`): each wants a limit
  on the panel. It becomes the opposite; the web board's part stays.
- `TestBoardGitLabInstallSkill`, "AC21 — the GitLab part of step 8 offers the web board": it wants
  "GitHub only" said of the panel. It becomes the opposite; the rest stays.

No fixture or frozen copy changes: `internal/cli/testdata/install-skill-step-8-github.md`,
`internal/guard/testdata/pinned.sha256`, `tests/fixtures/files.sha256` and the golden renders cover
nothing this topic edits.

The new texts must still pass the other checks of that file: "squad-board.md keeps its GitHub text"
(so `## Install it` keeps `and type the repo your squad works on, as owner/name.`), the README
sentence `The worker reads the repo with the GitHub CLI signed in on your computer (gh api graphql)`,
the GitHub text of step 8, and `TestBoardGitLabSources` on `view.ts`, `panel.ts` and `server.ts`.

## Technical impact

- **`orca-board/src/address.ts`** (new, pure): the address of criteria 2 and 3, the tries of
  criterion 4, the profile's `forge` key (no YAML library), and `isProject` and `isInstance`, moved
  from **`web/gitlab.ts`**, which imports them and behaves as before.
- **`src/worker.ts`**: `deps.glab`, which is `glab` of `src/glab.ts`; the search, the read through
  `readGitLab` and `buildBoard`, the messages, the read that requests share (criterion 10), and
  the `PUT`. The GitHub branch keeps its code.
- **`src/view.ts`**: the form's words, and the button of criterion 8. **`src/panel.ts`**: the timeout.
  `src/protocol.ts` changes in its comments only; `src/board.ts`, `src/gitlab.ts`, `src/glab.ts`,
  `web/server.ts`, `web/client.ts` and everything in Go but the tests: unchanged.
- **Texts**: `orca-plugin.json`, the six files of criterion 14, and `CHANGELOG.md` (`[Unreleased]`).
- **Stored data**: the `repo` key may now also hold a GitLab address, still a string, and
  `track.repo` holds the same value; no key is added. A stored `owner/name` keeps its meaning, with no
  migration. An older version of the plugin ignores an address and asks for the repo again.
- **Dependencies**: no package. A GitLab owner needs `glab` on their computer, as a GitHub owner
  needs `gh`; a GitHub owner needs nothing new.
- **Cost**: per read, #47's reader makes about 8 calls plus 3 to 5 per topic: about 80 for 15 topics,
  so at most about 80 a minute with the poll. The search adds calls only when the project is not known yet.
- **Tests**: the tests role changes and extends `internal/cli/boardweb_gitlab_test.go` (criterion 14,
  the manifest of 13, and the `timeoutMs` of 10, read in the source). Dev writes the board's tests of
  criteria 1 to 12 and of the form of 13 in `src/worker.test.ts`, `src/view.test.ts` and a new `src/address.test.ts`;
  `src/gitlab-fixtures.ts` gains the answers they need. These files are outside the tests lane and the
  CI does not run them, so **the PR must show their output**.
- **Running the board's tests**: `orca plugin test .` still fails with Orca 1.4.308 on the squad's
  server (`Cannot find module '/opt/resources/plugins/declarative/orca-test-register.mjs'`: the server
  build ships without it). This works there, from `orca-board/`, and passes the 64 tests of `main`:
  `node --import <dir>/register.mjs --test 'src/*.test.ts'` (Node 24). `register.mjs` is a stand-in of
  about 35 lines kept outside the repo: `registerHooks` of `node:module` adds `.ts` to relative
  imports and maps `orca/testing` to a small module with `node:test`, `node:assert/strict`, and a
  `mockHost` and `mountWorker` that keep storage, host calls and posts in memory. It is not Orca's own
  mock host; on a computer whose Orca ships the harness, `orca plugin test .` is the reference.
- **Size outside the tests lane**, estimated: about 265 lines of code and docs (`address.ts` 75,
  `worker.ts` 115, `view.ts`, `panel.ts` and `web/gitlab.ts` 25, texts 50) and about 335 of board
  tests: about 600, the size of the approved brief.

## Risks

- **`security`**: the panel runs `glab` with the owner's account, on an address the owner types, and
  can add a label. Mitigations: a strict address (criterion 3); arguments, never a shell, and no token
  in them (12); calls only to the host typed; links to the instance only, forge text escaped (12); a
  label only on an issue the board lists outside the squad (11). Until the instance is found, the
  owner's token for that host is sent to up to one address per path part of that same host.
- **`user-data`**: the stored `repo` and `track` gain a second form; GitHub values are read and
  written as before (criterion 1).
- **`self-change`**: the PR edits `.claude/skills/install-squad/SKILL.md` (one sentence).
- **`new-dependency`**: none added to the plugin; `glab` is needed on the owner's computer for a
  GitLab project only.
- **`large-diff`**: about 600 lines, plus this spec, which the gate counted on #47: under 1,000, but
  a fix round has little room.
- **Never run on a real GitLab project**: #47's reader, and this panel, are only tested with canned
  answers. Before release, by hand, on Yoan's GitLab test project: the board, a notification, a
  bring-in, and the messages with `glab` missing, signed out, and on a project it cannot see.
- Not verified, to look at in that check: `glab` reading its token from the system keyring when Orca
  starts it (seen only with a token in its config file); what GitLab answers to `add_labels` from an
  account that may not set labels (criterion 11 covers a refusal and a silent drop); how long a read
  takes with many topics; an instance under a path, seen only with a fake server.
- An instance on a port does not work anywhere in the kit with the glab versions checked, although
  the docs announce `https://<host>[:<port>]`: it needs its own issue.

## Open questions

None.
