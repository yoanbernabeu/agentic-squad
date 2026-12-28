# Squad board

> **Very experimental.** A first try at following the squad from inside Orca. It may break with
> any Orca or kit release, its look and data will change, and it is not part of the install. Use
> it to try the idea, not to rely on it.

An Orca panel that shows the squad without leaving Orca, in two views.

**Building**: a pixel-art building, a floor per step, each bot at its desk. Press a floor to see what
its bots do and their topics, and to open a bot, its work or its question in Orca. On GitHub, you can
also answer Go or No-go there.

**List**, the same topics without the drawing:

- **Waiting for you**: the topics the squad stopped on, each with the bot that asked, the policy
  rule behind it and its question, and the issues no bot picks up, with buttons that bring them in.
- **In progress**: every other topic the squad has in hand. The face of the bot at work turns in
  its ring; a topic between two bots shows the next one, faded, in a slow dotted ring. Under each,
  a small track of the seven steps says where it stands (hover a step to see its bots), and the
  line of state says only what is not as it should be: checks failing after Dev (at Tests
  and Dev they fail on purpose: the red phase), a day at one step, a third review round.
- **Waiting for another topic**: the topics filed in advance with `Depends on #n`, which carry
  `factory:blocked` until what they wait for ships. Each shows, instead of the track of steps, a
  chip per topic it waits for with where that one stands now ("#45 Spec, at work", "#41 needs
  you"); no bot takes them meanwhile, so they are never flagged as stuck.
- **Shipped this week**, folded at the end.

A click on a topic shows its last step, where to answer and its links. Orca's status bar counts
what waits for you, and a notification tells you when a topic starts waiting.

It refreshes every minute, and at once with the refresh button.

The same board, with both views, also runs as a read-only web page served by the squad's server, for
the phone: `web/` (its server and page), installed by `squad/board-web.sh`. See
[the docs page](../docs/squad-board.md#on-your-phone-the-web-board).

The web board also reads a GitLab project, with the server's `glab` (`src/glab.ts`): `src/gitlab.ts`
turns GitLab's answers into the shape of GitHub's, so both forges make the same board.

The Orca panel works on GitLab too: paste the address of the project instead of `owner/name`. It reads
the project with the `glab` signed in on your computer (`glab auth login --hostname <host>`). See
[the docs page](../docs/squad-board.md#on-gitlab).

## How it works

The panel (`src/panel.html`, drawn by `src/view.ts`) asks the plugin's worker (`src/worker.ts`).
The worker reads the repo with **the GitHub CLI signed in on your computer** (`gh api graphql`), in
one small query a minute, and turns the answer into the board (`src/board.ts`). It changes
only labels, and only on a click: the one that brings an issue outside the squad in (`issues.bringIn`:
the feedback label, or `factory:intake`), on an issue the board lists outside the squad only, and the
owner's answer (`topic.decide`, `src/ask.ts`: `human:go` or `human:no-go`, GitHub only), on a topic that
waits for them and while the question is still the one they read. It keeps in the plugin's storage where each topic
stood at the last read (`trackMoves`), to mark what moved; the panel keeps there what you chose
to see and when you last looked.

What the bots do comes from the squad's paired Orca server (`src/live.ts`), with the `orca` command of
your computer (`orca worktree ps --environment <server>`), every 12 seconds while the building is shown.
`src/scene.ts` turns the board and these jobs into floors, and `src/stage.ts` draws them on canvases. The
buttons that open a bot follow Orca's own link, `orca://bot/<id>`: a plugin's `workspace.open` does not
reach a paired server.

`src/page.ts` puts the page, the building and its open floor in place, for the panel (`src/panel.ts`) and
for the web page (`web/client.ts`). On the web, all that HTML first goes through `readOnly` (`web/page.ts`),
which keeps only the buttons that show something and the links to the forge: a new button of the panel
does not reach the web page until it is added to that list.

The server of the web board (`web/live.ts`) reads two things from the Orca it runs beside, with its
command: the activity (`orca worktree ps --environment local`), and the question of each waiting topic
(`orca bot item list`), after the comment that asks it on the forge, taken from members only. It reads
them only while a page is open, one command at a time, 12 seconds after the last round, and a question
once a minute. It sends the page what it draws and nothing else, in `/events`: no path, no prompt, no
session.

The words are in `src/words.ts`: English in the code, and its French translation, chosen by the
profile's `owner_language`, else `language`. The question of a waiting topic comes from the bot's item in Orca
(`askedInOrca`) only when its text links the very comment that is answered, and that comment was not
edited since; `topic.decide` always checks the comment on the forge.

The worker runs on your computer, not on the squad's server: it does not use the bots' token.
`gh` must be installed and signed in (`gh auth login`) with an account that can see the repo.

For a GitLab project, `src/address.ts` reads the address, and the worker looks for the instance and
the project it names, reads them with `glab` through `src/gitlab.ts`, and checks that the `forge` key
of `.factory/project.yaml` names that instance. A read is many calls, so only one runs at a time and
the requests share it.

## Install it

See [the docs page](../docs/squad-board.md#install-it). In short, from your clone of the kit:

```sh
orca plugin install "$PWD/orca-board"    # prints the access it asks for, and the --approve command
```

To work on it, load the folder instead: `orca plugin dev load ./orca-board`. Orca reloads it on
each save.

## Develop

```sh
orca plugin validate .
orca plugin test .                    # src/*.test.ts: the board, the view, the worker, GitLab
npx -p typescript@5 tsc -p . --noEmit # types, after `orca plugin types .`
orca plugin shot local.squad-board --panel squad-board --width 420
```

The panel is in pixel art (`src/pixel.css`, over `src/panel.css`), with its own night colours in both
themes. Its words keep the interface font: a pixel font is hard to read at these sizes. The web board
uses both, and `web/index.html` adds what a phone needs. Colour carries meaning only: amber for what waits for you, red
for what is wrong. The bots' avatars (`assets/bots/`) are made small from
`squad/bots/<bot>/avatar.png`.
