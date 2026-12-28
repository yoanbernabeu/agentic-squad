# Spec #142: the web board with the look, the activity and the language of the Orca panel

## Context

- Issue: https://github.com/yoanbernabeu/agentic-squad/issues/142. PO brief, with its 14 success
  criteria: https://github.com/yoanbernabeu/agentic-squad/issues/142#issuecomment-8148436208.
- Related and shipped: #47 (the web board on GitLab), #104 (the Orca panel on GitLab).

How it is today (read on `main` at `456b176`):

- **The page draws the old list.** `web/client.ts` never sets `ui.view`, never calls `speak`, and
  after drawing removes two kinds of buttons only (`data-bring`, `data-change-repo`). On a GitHub
  error the repo form stays on the page.
- **The panel's views draw more**: `data-answer`, `data-decide`, `data-open-bot` and others
  (`src/view.ts`). The code that puts the building and its open floor in the page is in
  `src/panel.ts` (`draw`, `drawBuilding`), tied to Orca's plugin API.
- **The question.** `src/ask.ts` reads it in full on GitHub, from trusted authors only. The one-line
  question and its rule, on both forges, come from `escalation` in `src/board.ts`, which has no
  such filter: `QUERY` does not even ask who wrote a comment. GitLab has no full read.
- **Orca's text.** `askedInOrca` (`src/live.ts`) returns a bot's text only when it holds the asking
  comment's `#issuecomment-<id>` or `#note_<id>`. It stops waiting after 6 s, but leaves the command
  running up to 15 s.
- **The install** (`internal/cli/boardweb.go`) copies `index.html`, `app.webmanifest`, `panel.css`
  and `assets/bots/`. `pixel.css` is missing. There are no font files: the panel uses the
  interface font.
- **The service** is a systemd user unit with no sandboxing option. Its `PATH` is systemd's default,
  its `HOME` the user's.

Checked on this server, read-only, with the service's own `HOME` and `PATH` and an otherwise nearly
empty environment (`env -i`): `/usr/local/bin/orca-ide`, the link `install/bootstrap.sh` makes and one
of the places `src/live.ts` looks in, answered `worktree ps --environment local` in 0.5 s and
`bot item list` in 0.4 s. `gh` answered too. Not checked: the same calls from inside the running
service (it was not touched), a server with two squads, and GitLab (`glab` is not installed here).

## User story

As the owner of a squad, I want the web board to show on my phone the same building, activity,
language and questions as the Orca panel, still read-only, so that I can tell what the squad does and
what it asks, and open Orca only to answer.

## Acceptance criteria

Where each check lives:

- **[Go]**: the Go suite, run by CI, written by the tests role in `internal/cli`. It installs with the
  existing fakes (`boardWorld`) and reads the sources, the page and the docs as text.
- **[TS]**: `orca-board/src/*.test.ts`, not run by CI and outside the tests lane, so written by dev.
  Everything is faked: `gh`, `glab`, Orca's command, the clock. No test opens a network connection
  outside the machine. `client.ts` and `server.ts` act as soon as they are imported, so what these
  criteria check lives in modules the tests can import (`web/page.ts`, `web/live.ts`).

"The web page" is what `web/client.ts` puts on screen. "Both forges" means one GitHub case and one
GitLab case. A "trusted" author is defined in criterion 14.

### The look

1. **[Go]** Given a squad home, when `board-web install` runs, or `refresh` on a board installed
   without `pixel.css`, then `board-web/board/pixel.css` is byte for byte `orca-board/src/pixel.css`,
   beside the files copied today. `index.html` has `class="pixel"` on `<html>` and links
   `./panel.css`, then `./pixel.css`. Neither stylesheet holds `@import`, `@font-face` or `url(`, so
   nothing else is to be copied. The build and `systemctl` calls, the output and exit codes of
   `status` and `remove`, and the unit of a squad with no prefix stay those of `main`.
2. **[TS]** Given a browser with nothing stored, or an unknown value, when the page starts, then it
   shows the building; given the stored choice `list`, it shows the list. Pressing **Building** or
   **List** stores the choice (`localStorage`, key `squad-board.view`). Both views have the one-line
   top bar. At each start no floor is open and "Shipped this week" is folded, even when something
   shipped since the last visit. When storage is unavailable, the defaults apply and nothing fails.
3. **[TS]** Given both forges and an open floor, when it is drawn, then it shows each bot of the floor,
   what it does and last wrote, then the floor's topics with their links. Pressing the open floor,
   its close button or Escape closes it.
4. **[TS]** Given any HTML from the shared drawing, when it goes to the web page, then one function
   filters it first, by an allow-list. A `<button>` stays only if it has at least one `data-`
   attribute and all of them are among `data-view`, `data-floor-close`, `data-goto`, `data-toggle`,
   `data-outside`, `data-seen` and `data-refresh`. An `<a>` stays only if its sole `data-` attribute is
   `data-external`. Every `<form>`, `<input>`, `<select>` and `<textarea>` is removed. So an unknown
   `<button data-approve="9">`, a button with no `data-` attribute and
   `<button data-toggle="9" data-approve>` are all removed. Checked on made-up HTML and on every state
   of the page (building, each floor, list, unfolded outside issues, error), on both forges.
5. **[Go]** Given the sources, when they are read, then `web/client.ts` and `src/panel.ts` both import
   from a shared `src/page.ts` the code that puts the page, the building and the open floor in place;
   no file of `orca-board/web/` holds `<button` or `<form`; `orca-plugin.json` keeps version `0.6.0`
   and its capabilities; and `orca-board/` has no `package.json`.
6. **[TS]** Given a board with `language: fr`, when the page draws, then its words are French and
   `<html lang>` is `fr`; with no `language`, both are English. The last language is stored
   (`squad-board.language`) and used while there is no board. The new words are:

   | English | French |
   |---|---|
   | `The text on {forge}` | `Le texte sur {forge}` |
   | `The question could not be read here. Read it on {forge}.` | `La question n'a pas pu être lue ici. Lis-la sur {forge}.` |
   | `Live from the squad's server. Press a floor to look inside.` | `En direct du serveur de la squad. Touche un étage pour voir l'intérieur.` |
   | `the squad's server did not answer` | `le serveur de la squad n'a pas répondu` |

   What the forge or its command says, error messages included, is shown as written.
7. **[Go]** Given `web/index.html`, when its `<style>` is read, then:
   - one rule sets `min-height: 44px` for `.btn`, `.tabs button`, `.icon`, `.row`, `.link`, `.dep` and
     `summary`, and `.icon` also has `min-width: 44px`;
   - `env(safe-area-inset-top)`, `-right`, `-bottom` and `-left` are all used, with
     `viewport-fit=cover` kept;
   - `html[lang="fr"]` gives `Voir` and `Masquer` in place of the "Show" and "Hide" that `panel.css`
     writes in English;
   - no rule hides a sideways overflow on `html`, `body` or `main`;
   - `theme-color`, and `theme_color` and `background_color` in `app.webmanifest`, are `#141a33`.
8. **[Go]** Given the device's "reduce motion" setting, then the page's `<style>` stops every animation
   and transition under `prefers-reduced-motion: reduce`, and `web/client.ts` asks for no smooth
   scrolling. Given a hidden page, then `src/stage.ts` still draws only from `requestAnimationFrame`,
   which browsers stop when a page is hidden, and `web/client.ts` listens to `visibilitychange`
   (criterion 10).

### The activity and the questions

9. **[TS]** Given an open page, when the server reads the activity, then it runs exactly
   `worktree ps --environment local --since 7d --limit 200 --json`, stopped after 10 s. The page
   shows which bot works, on which topic and since when, and under the building
   `Live from the squad's server. Press a floor to look inside.` Given a command that is missing,
   fails, times out or answers something unreadable, then the page draws the building from the forge
   alone and says `No live activity: the squad's server did not answer. Showing what GitHub says.`
   (or `GitLab`). The cause goes to the service's log only. The next good read brings the activity
   back.
10. **[TS]** "A page is open" means: at least one `/events` response has started and has not closed.
    The server ends each one after 300 s, so a phone that vanished counts for 5 minutes at most. The
    page closes its connection when hidden, reconnects at once when shown, and 5 s after a lost
    connection. Given these:
    - with no page open, no activity or question read starts, whatever the time that passes;
    - the first page to open starts a round at once; the next round starts 12 s after the end of the
      last one;
    - a round reads the activity, then each waiting topic's question that is new or was last read 60 s
      ago or more, one command at a time: never two of these commands at once, with 1 or 5 pages open;
    - every open page gets the same result, and one that joins gets the last result at once;
    - when the last page closes, no further command starts and the result is forgotten.

    The board's own read of the forge, every 30 s, stays as it is.
11. **[TS]** Given an activity read holding other bots, other repositories, paths, prompts, session ids
    and tool inputs, when the server sends it, then the browser gets only: for each job, `bot`, `topic`,
    `since` and `tool` (its name); for each bot of the squad, the `text` and time of its last message;
    and the questions of criterion 13. A failed read sends only that it failed.
12. **[Go] [TS]** Given a squad with `bot_prefix: shop`, when `board-web install` or `refresh` runs,
    then the unit holds `Environment=BOARD_BOT_PREFIX=shop` right after the `BOARD_REPO` and
    `BOARD_FORGE…` lines, and has no such line when the prefix is empty [Go]. The server uses this
    value, not the profile read from the forge. Given bots `spec`, `shop-spec` and `shop-eu-spec`
    on one server, then the board with no prefix shows `spec` only, the one with `shop` shows
    `shop-spec` only, and the one with `shop-eu` shows `shop-eu-spec` only; the same holds for the
    bots asked for questions [TS].
13. **[TS]** Given a topic that waits for the owner, when the page draws it in either view, then it shows
    the question in full without a press, then where to answer (the existing sentence "Answer {bot} in
    Orca, under Needs you, or add `human:go` or `human:no-go` on the issue.") and the link to the
    issue. Before the first read it says `Reading the question…`. When the read fails, or no trusted
    question is found, it says `The question could not be read here. Read it on GitHub.` (or
    `GitLab`), and never shows the unfiltered line. A fold the owner opened stays open when the page
    redraws.
14. **[TS]** Given the last 40 comments of a topic, when the server looks for the question, then it takes
    the newest trusted one that holds `**Question:**`, by the rules of `readQuestion` in `src/ask.ts`,
    and ignores a newer one from anyone else. Trusted means:
    - on GitHub, `authorAssociation` is `OWNER`, `MEMBER` or `COLLABORATOR`;
    - on GitLab, the project's `members/all?user_ids%5B%5D=<author id>` answers that same id with an
      `access_level` of 30 or more, as the squad's own helper does. System notes are skipped. A note
      with no author is not trusted. A failed member call means the question cannot be read.

    GitLab is read with `GET` only, each command stopped after 20 s, as `gh` is.
15. **[TS]** Given that trusted comment, when it was not edited (GitHub: `lastEditedAt` is null; GitLab:
    `updated_at` equals `created_at`), then the server runs
    `bot item list --bot <prefixed name> --status needs_you --environment local --json`, stopped after
    5 s. Given an item whose question holds that comment's `#issuecomment-<id>` or `#note_<id>`, not
    followed by another digit, then Orca's text is shown, with the comment folded under it as
    `The text on GitHub` (or `GitLab`). In every other case, that is an edited comment, a link to
    another comment, no item or a failed command, the comment alone is shown, with no fold. For an
    edited comment the command is not run.
16. **[TS]** Given `/board.json` and the `board` event, when the server sends a board, then no card holds
    `question`, `rule` or `askedAt`, in `waiting` or in `stations`. The question and its rule come only
    from the trusted comment of criterion 14.

### Routes, text and docs

17. **[Go] [TS]** Given the server, then its routes are still only `/`, `/board.json`, `/events` and the
    static files: activity and questions travel in `/events`. Every request passes the tailnet check
    first (403 otherwise), then anything but `GET` gets 405. No code line of `orca-board/web/` names
    `decide`, `showBot`, `followLink`, `--add-label`, `add_labels` or `--method`. Static files are sent
    with `Cache-Control: no-cache`, so the next visit after a sync gets the new page [Go]. Over a whole
    round, the fakes see no command but the reads named in this spec [TS].
18. **[TS]** Given `<img src=x onerror=alert(1)>`, `[a](javascript:alert(1))` and
    `[b](https://evil.example/)` in a title, a bot's last message, a forge question and an Orca
    question, when the page draws them on both forges, then no such tag or link exists in the HTML. The
    only links are those `openableUrl` accepts: `https://github.com/`, or the squad's GitLab instance.
    They open in a new tab with `rel="noopener"`.
19. **[Go]** Given `docs/squad-board.md` and `orca-board/README.md`, when they are read, then neither says
    that the web board has the list only, is in English or uses `panel.css` alone. The section
    "On your phone: the web board" says that it has the building and the list, the live activity, the
    owner's language and the full questions; that it reads activity and questions only while a page is
    open; that it changes nothing; and that you answer in Orca or with the labels. The README names
    `src/page.ts` and what the server reads from Orca.

### Delivery steps for the PR (judged by eye, not automated tests)

- The PR shows the result of `orca plugin test orca-board`, or says plainly that it was not run.
- The PR shows screenshots of the branch at 390 px wide: the building, an open floor, a question,
  the list. The owner sees them before the release.
- At 320 px and 390 px, in both views and with a floor open, the PR gives
  `document.documentElement.scrollWidth`: it must not exceed the width of the window.
- On a phone, from the home screen: the notch, the home bar and a return after the screen was off.
  The PR says what was not tried.

Brief's criteria covered: 1 by 2 and 3; 2 by 9; 3 by 6; 4 by 13 to 15; 5 by 4 and 17; 6 by 10;
7 by 12; 8 by 18; 9 by "both forges" and 14; 10 by 7, 8 and the steps; 11 by 1; 12 by 5; 13 by 19;
14 by the steps.

## Out of scope

- Answering from the web board, and buttons that open Orca.
- Any change to how a question is asked or relayed.
- Any new feature or fix in the Orca panel. Its one-line question keeps its missing author filter,
  and it still reads an empty `bot_prefix:` followed by another key as that key's name. Both deserve
  their own topic.
- An author filter on "Last step" and on `Depends on` lines, which both boards read today.
- A new picture in the docs: the present one already shows this building.
- Running `orca-board/src/*.test.ts` in CI.

## Existing checks changed

None

## Protected files

None

## Technical impact

Estimated lines added and removed outside the tests lane. "Look" is criteria 1 to 8, "Data" is
criteria 9 to 16; 17 to 19 are shared between them.

| File | Change | Look | Data |
|---|---|---|---|
| `orca-board/src/page.ts` (new) | puts the page, building and open floor in place, for both boards | 70 | 5 |
| `orca-board/src/panel.ts` | uses `page.ts` | 60 | 0 |
| `orca-board/src/view.ts` | full question, where to answer, live sentence | 10 | 50 |
| `orca-board/src/words.ts`, `pixel.css` (comment) | new words, stale comments | 5 | 11 |
| `orca-board/src/live.ts`, `ask.ts`, `board.ts` | time limits, one server, shared question rule | 0 | 52 |
| `orca-board/src/gitlab.ts` | the question on GitLab | 0 | 45 |
| `orca-board/web/page.ts` (new) | the allow-list, the start state | 45 | 10 |
| `orca-board/web/live.ts` (new) | rounds, open pages, what is sent | 0 | 120 |
| `orca-board/web/server.ts` | `live` event, `no-cache` | 3 | 30 |
| `orca-board/web/client.ts` | views, floors, language, hidden page | 90 | 15 |
| `orca-board/web/index.html`, `app.webmanifest` | phone styles | 35 | 0 |
| `internal/cli/boardweb.go` | `pixel.css`, `BOARD_BOT_PREFIX` | 2 | 5 |
| `docs/squad-board.md`, `orca-board/README.md` | what the web board does | 60 | 45 |
| `orca-board/src/*.test.ts` and fixtures | [TS] tests | 90 | 260 |
| **Total** | | **470** | **648** |

About **1,120 lines** in all, 350 of them TypeScript tests. The spec itself also counts for
`large-diff`.

- **Stored data**: two new `localStorage` keys in the browser, `squad-board.view` and
  `squad-board.language`. Nothing new on the server or in the plugin's storage.
- **Dependencies**: none.
- **Installed boards**: each sync already runs `board-web.sh refresh`, which rebuilds the files and
  rewrites the unit. Nothing is done by hand.
- **Checks to keep passing**: `TestBoardWebListensOnTheTailnetAddressOnly` and
  `TestBoardGitLabSources` read the text of `server.ts` (the handler's first lines, the `gh` call
  with `QUERY`); the exact units in `boardweb_test.go` and `boardweb_gitlab_test.go` have no prefix,
  so criterion 12 leaves them alone; `TestBoardGitLabDocs` pins sentences of `squad-board.md`, among
  them "It updates live, and has no buttons that change GitHub."; `TestOrcaPanelGitLabDocs` reads
  every comment in `orca-board/` for a sentence that limits the panel to GitHub.

## Risks

- **`security`**: the page now shows what bots and comments say, and the server runs Orca's command.
  Criteria 4, 11 and 14 to 18 are the guards. A bot's last message is shown as it wrote it, so it may
  hold a path or a name: any device of the tailnet can read it.
- **`large-diff`**: crossed, unless the topic is cut (see "Open questions").
- **`self-change`**: not met, no file under `squad/`, `install/`, `templates/` or `.claude/skills/`
  changes. The new page still reaches every installed board at its next sync.
- **`user-data`, `new-dependency`**: not met.
- **Forge quota**: with a page open, each waiting topic costs one GitHub query a minute, or a few
  GitLab calls. An edited comment may show Orca's text for about a minute more.
- **Panel regression**: `panel.ts` moves code to `page.ts`, and CI does not run its tests. The PR's
  test result and a look at the panel in Orca cover it.
- **Orca's command**: another Orca version may answer differently. The page then falls back to the
  forge (criterion 9).

## Open questions

1. **Ship this in one piece, or cut it in two?** The squad aims at under about 500 changed lines per
   topic. The brief advises against a cut because no piece could ship alone. The code says one can.
   - **Whole (recommended): criteria 1 to 19, about 1,120 lines.** It crosses `large-diff`, so the
     review is long and Yoan is asked again at review.
   - **Cut: about 470 lines here, about 650 in a second topic.** Here: the building, the list, the
     language, the phone layout and the read-only filter (criteria 1 to 8, and 17 to 19 for what they
     cover). The question stays the forge's one line, as today, and the page says that live activity is
     not read yet. The second topic takes criteria 9 to 16 as written, with all the new reads of Orca and
     of comments.

   Why the whole: the brief's problem is that the owner cannot see on the phone who works or read a
   question in full. The first piece shows only what the forge's labels say of the bots, and one line
   of the question. Both pieces also edit the same page,
   server and docs. The case for the cut is a shorter review, with the sensitive half on its own.
   **Go** means the whole. For the cut, say so with the Go: criteria 9 to 16 then leave this spec
   before the tests start.
