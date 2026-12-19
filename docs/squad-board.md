# Squad board

A panel in Orca that shows where each topic stands, which bot has it, and what waits for you.
**Very experimental:** it may break with any release of Orca or of the kit, and it is not part of
the install.

<p align="center"><img src="img/squad-board.webp" width="380" alt="The squad board in Orca: a topic waiting for you on top, with the bot that asked and its question, then the line of numbered stations, with a topic at dev and one at review, each carried by its bot"></p>

## What it shows

**Waiting for you.** The topics the squad stopped on are named on top, each with the station it
stopped at and how long it has waited. A click brings you to it.

**The line at a glance.** One stop per station with its count, coloured: yellow where a topic
waits for you, red where one is stuck or its checks fail. A click brings you to the station.

**Filters.** Show all topics, only those for you, those stuck or failing, or those a bot is
working on, and find one by number or title. The board remembers your choice.

**The line.** One numbered station per step, from intake to release. A topic waiting for you
stays at the station where it stopped, first there, as a lit sheet: the bot that asked, its
question, the policy rule behind it, and where to answer: that bot in Orca, under "Needs you", or
the `human:go` and `human:no-go` labels on the topic, on GitHub.

Every other topic is a box carried by the bot whose turn it is, and the bot's light is on while
it works on it. A box shows:

- how long the topic has been at this station;
- its pull request: draft or ready, the checks, the size of the change;
- the review round, from the second one on;
- the last step a bot wrote on the issue.

In each station, the topics waiting for you come first, then those that look wrong, then those a
bot is working on, then the queue. A topic looks wrong when it has been at the same station for
more than a day (**stuck**), when its checks fail, or from its third review round. Past three
topics, a station shows one line per topic, with a red dot for what looks wrong; a click shows
the topic whole. In a narrow panel, the empty stations fit in one line under the line.

**What moved.** A topic that changed station since your last look carries where it came from
("from Review", "new", "you answered"), for a day or until you press **Mark as seen**.

**The bots.** "Bots" shows each bot with the topics it carries and the one it works on: who is
loaded, who has nothing to do.

**Outside the squad.** The open issues no bot will ever pick up: no `factory:*` label, and not
the feedback label (`support_label`, `support` by default), as when a user opens one with `bug`
or `idea`. Each shows who opened it and when. **Send to discovery** adds the feedback label:
discovery groups it with the rest of the feedback and opens an opportunity for the PO, and the
release bot answers the user once it ships. **Straight to the PO** adds `factory:intake`. **Send
all to discovery** does it for every one.

**Shipped this week.** The topics released in the last seven days, with their version, folded
until you open it.

It reads the repo every minute, and at once with the refresh button. Widen the panel and the line
runs from left to right.

**Without opening it.** Orca's status bar says how many topics wait for you, or how many are on
the line; a click on it reads the repo again. When a topic starts waiting for you, a desktop
notification says which bot asks and its question. Both work while the panel is closed, as long
as the plugin is enabled.

## Install it

You need the GitHub CLI on your computer, signed in with an account that can see the repo
(`gh auth login`). The board reads the repo with it, on your computer: it does not use the bots'
token. It changes one thing on GitHub, and only when you press a button: the label that brings
an issue outside the squad in, with your account.

From your clone of the kit:

```sh
orca plugin install "$PWD/orca-board"
```

Orca lists what the plugin may do (run its own code on your computer, keep the repo name in its
storage, show notifications) and prints the same command with `--approve <fingerprint>`: run it
to install.

Then open **Squad board (experimental)** in Orca's right sidebar, and type the repo your squad
works on, as `owner/name`.

To get a newer version, update your clone of the kit, then:

```sh
orca plugin update local.squad-board
```

On another computer, clone the kit there first: the plugin is installed from the folder.

## What it cannot do

- **Open the bot's conversation.** An Orca plugin sees only the workspaces of the computer it runs
  on, not the bots of the squad's paired server, so the sheet tells you which bot to answer.
- **Read a topic whose step labels were renamed.** It knows the labels of
  [the flow](how-it-works.md#the-flow), as the kit creates them.
- **Follow several repos at once.** One repo per panel; "Follow another repo" switches.

## Its code

[`orca-board/`](../orca-board/README.md): the panel, its worker and their tests.
