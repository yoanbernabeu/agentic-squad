# Squad board

> **Very experimental.** A first try at following the squad from inside Orca. It may break with
> any Orca or kit release, its look and data will change, and it is not part of the install. Use
> it to try the idea, not to rely on it.

An Orca panel that answers two questions at a glance, without leaving Orca:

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
- **Shipped this week**, folded at the end, open by itself when something shipped since your last
  look.

A click on a topic shows its last step, where to answer and its links. Orca's status bar counts
what waits for you, and a notification tells you when a topic starts waiting.

It refreshes every minute, and at once with the refresh button.

The same board also runs as a read-only web page served by the squad's server, for the phone:
`web/` (its server and page), installed by `squad/board-web.sh`. See
[the docs page](../docs/squad-board.md#on-your-phone-the-web-board).

The web board also reads a GitLab project, with the server's `glab` (`src/glab.ts`): `src/gitlab.ts`
turns GitLab's answers into the shape of GitHub's, so both forges make the same board.

The Orca panel works on GitLab too: paste the address of the project instead of `owner/name`. It reads
the project with the `glab` signed in on your computer (`glab auth login --hostname <host>`). See
[the docs page](../docs/squad-board.md#on-gitlab).

## How it works

The panel (`src/panel.html`, drawn by `src/view.ts`) asks the plugin's worker (`src/worker.ts`).
The worker reads the repo with **the GitHub CLI signed in on your computer** (`gh api graphql`), in
one small query a minute, and turns the answer into the board (`src/board.ts`). It changes one
thing, and only on a click: the label that brings an issue outside the squad in (`issues.bringIn`:
the feedback label, or `factory:intake`), on an issue the board lists outside the squad only. It keeps in the plugin's storage where each topic
stood at the last read (`trackMoves`), to mark what moved; the panel keeps there what you chose
to see and when you last looked.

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

The look is Orca's own: its theme variables (light or dark), interface font, borders and radius,
so the panel reads as part of Orca. Colour carries meaning only: amber for what waits for you, red
for what is wrong. The bots' avatars (`assets/bots/`) are made small from
`squad/bots/<bot>/avatar.png`.
