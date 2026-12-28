# Squad board

A panel in Orca that shows where each topic stands, which bot has it, and what waits for you.
**Very experimental:** it may break with any release of Orca or of the kit, and it is not part of
the install.

<p align="center"><img src="img/squad-board.webp" width="380" alt="The squad board in Orca: a pixel-art building with a floor per step, each bot at its desk, the topics they have in hand, and what shipped this week folded under it"></p>

## What it shows

The panel in Orca has two views, **Building** and **List**, and so has the
[web board](#on-your-phone-the-web-board), which only shows: it has none of the buttons that change
something or open Orca.

**Building.** The squad as a building, a floor per step, each bot at its desk. A bot at work types,
one with nothing to do sleeps, and the sign of a floor says what happens there: "#45, 6m", "2 at
work, 1 queued", "#41 needs you". Press a floor to look inside: what each of its bots does and last
wrote, then its topics, with their links. Feedback is on the roof, the foreman in the machine room.

What the bots do comes from the squad's Orca server, so the server must be paired with the Orca of
your computer. When it is not, or does not answer, the line under the building says so, and the
building shows what GitHub or GitLab says alone.

The buttons take you to the bot, in the Orca of your computer:

- **Go to the agent**, on a topic being worked on, opens the bot's item for it, or the bot's page
  when no item names the topic;
- **Decide in Orca**, on a topic that waits for you, opens the bot's question;
- **Open in Orca** opens the bot's page.

What the button opened, or why it could not, is written under it.

**List.** What waits for you, and what the squad has in hand, as below.

**In your language.** The panel speaks French when your profile's `owner_language` (or `language`,
when it is empty) is French, and English otherwise. What GitHub or GitLab says, such as the titles of
the issues, stays as it is written there. The web board does the same.

**Waiting for you.** Each topic the squad stopped on, with the bot that asked, the policy rule
behind it and its question. A click shows where to answer: that bot in Orca, under "Needs you",
or the `human:go` and `human:no-go` labels on the topic, on the forge.

The issues no bot will ever pick up are there too, as one line: no `factory:*` label, and not the
feedback label (`support_label`, `support` by default), as when a user opens one with `bug` or
`idea`. **Send all to discovery** adds the feedback label: discovery groups them with the rest of
the feedback and opens an opportunity for the PO, and the release bot answers the user once it
ships. **Look at them** lists them one by one, each with who opened it, **Send to discovery** and
**Send to the PO** (`factory:intake`).

**Answering from the panel.** On GitHub, a topic that waits for you has an **Answer** button in both
views: it shows the bot's whole question, then **Go** and **No-go**. The question is the one the bot
asks you in Orca, in your language, with the text on GitHub folded under it. It shows the
question as written on the issue when it is not sure that both are the same, or when the squad's
server does not answer. Your answer is the `human:go` or
`human:no-go` label, added with your account. If the question changed since you opened it, nothing is
sent and the panel asks you to read it again. To add a condition or ask something back, answer the
bot in Orca. The web board and GitLab projects have no such button.

**In progress.** Every other topic, those a bot works on first, then those that look wrong, then
those between two bots:

- a bot at work shows its face, with an arc turning around it;
- a topic between two bots (one done, the next one not started yet) shows the next bot, faded, in
  a slow dotted ring;
- a topic that looks wrong shows a red mark: at the same step for more than a day, checks
  failing after Dev, or on its third review round. At Tests and Dev, failing checks are the plan
  (the tests are written before the code): the line says "tests fail, as planned", without red.

**Waiting for another topic.** The topics filed in advance with `Depends on #n`: they carry
`factory:blocked`, and no bot takes them until what they wait for ships. Instead of the track of
steps, each shows a chip per topic it waits for, with where that one stands now ("#45 Spec, at
work", "#41 needs you", "#46 waiting too"). It has a paused mark and is never flagged as stuck.
The section shows only when there are some.

Under each topic, a small track of the seven steps, from intake to release: the steps done, the
one it is at, those to come. Hover a step to see its bots. Beside it, who has the topic and only
what is not as it should be. A click shows the last step a bot wrote and the links to the issue
and its pull request.

**What moved.** A topic that changed step since your last look says where it came from ("from
Review", "new question", "you answered"), for a day or until you mark it as seen: in Orca, by a
press on "1 new" at the top.

**Shipped this week.** The topics released in the last seven days, with their version, folded at
the end, in Orca and on the web board, until you open them.

It reads the repo every minute, and at once with the refresh button.

**Without opening it.** Orca's status bar says how many topics wait for you, or how many are on
the line; a click on it reads the repo again. When a topic starts waiting for you, a desktop
notification says which bot asks and its question. Both work while the panel is closed, as long
as the plugin is enabled.

## Install it

You need the GitHub CLI on your computer, signed in with an account that can see the repo
(`gh auth login`). The board reads the repo with it, on your computer: it does not use the bots'
token. It changes only labels on GitHub, and only when you press a button: the one that brings an
issue outside the squad in, and your Go or No-go, with your account. On GitLab, it reads the project
with [`glab`](#the-orca-panel-on-gitlab), GitLab's CLI, and changes only the label that brings an
issue in.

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

A new version may ask for your approval again. Until you give it, Orca hides the panel: run the
command it prints, with its `--approve <fingerprint>`.

On another computer, clone the kit there first: the plugin is installed from the folder.

## On your phone: the web board

The Orca mobile app shows no plugin. The squad's server can serve the same board as a web page,
read-only, to your tailnet only: open it on any device signed in to Tailscale, and add it to the
phone's home screen. It updates live, and has no buttons that change GitHub.

It looks like the panel, with the same two views, the building and the list, and it opens on the one
you chose last:

- **The live activity.** The page shows which bot works, on which topic and since when, and a press on
  a floor shows what each of its bots does and last wrote. It comes from the Orca of the server, so
  there is nothing to pair. When Orca does not answer, the page says so and shows what GitHub or GitLab
  says alone.
- **The full questions.** Under each topic that waits for you, the page shows the whole question, as the
  bot asks it in Orca, with the text on GitHub or GitLab folded under it. It shows the text of the forge
  alone when it is not sure that both are the same. Only a question written by a member of the repo is
  shown.
- **Your language**, French or English, by the same rule as the panel.

The page changes nothing: you answer the bot in Orca, or with the `human:go` and `human:no-go` labels
on the topic. The server reads the activity and the questions only while a page is open on a screen.

Any device of your tailnet can read the page, and a bot's last message is shown as the bot wrote it.

The install offers it, and the foreman too ("web board", or after an "update"). By hand, on the
server, as `orca`, with your squad's `SQUAD_HOME`:

```sh
SQUAD_HOME=~/.squad ~/agentic-squad/squad/board-web.sh install   # prints http://<tailscale-ip>:8787/board/
```

- It needs Node.js on the server (`bootstrap.sh` with `NODE_MAJOR=24`).
- It reads the bots of this squad only, by their `bot_prefix`, when the server has several squads.
- It reads GitHub with the server's `gh`, the squad's own account, not yours. On GitLab, it reads the project with the server's `glab`.
- It listens on the server's Tailscale address only, and refuses any client outside the tailnet.
- Each squad of a server gets its own port (8787, 8788…) and its own user service
  (`squad-board-web`, or `squad-board-web-<bot_prefix>`).
- To choose the address or the port, set `BOARD_HOST` or `BOARD_PORT` at the first `install`. Without
  them, the board takes the server's Tailscale address and the first port from 8787 that no other squad's
  board holds. `BOARD_HOST` is not checked: give an address of your tailnet, never `0.0.0.0`, which would
  open the port on every network of the server, the internet included.
- The address and the port are kept: a later `install` or sync ignores both variables. To change them, run
  `board-web.sh remove`, then `install` again with the new values.
- Every sync rebuilds it from the kit, so an update reaches it. `board-web.sh status` says where
  it is, `board-web.sh remove` takes it away.

## On GitLab

The web board and the Orca panel follow a GitLab project, each with its own account. Like the rest
of the board, they are experimental there.

### The web board on GitLab

The web board works on GitLab too, on gitlab.com or on a self-hosted instance. You install it with
the same command, `board-web.sh install` ([above](#on-your-phone-the-web-board)):

- It reads the project with the server's `glab` and the squad's token, the one `glab-login.sh`
  signed in, read-only.
- It takes the instance from the squad's `forge.json`, which the render writes from your profile:
  there is nothing more to set.
- Its links open pages of your instance only.
- When it cannot read the project, it shows `glab`'s own message, such as
  `glab: 401 Unauthorized (HTTP 401)` for an expired token.

### The Orca panel on GitLab

The Orca panel works on GitLab too, on gitlab.com or on a self-hosted instance, and so do its count
in the status bar and its notifications. It is experimental, as on GitHub. In **Squad board
(experimental)**, paste the address of your project, such as `https://gitlab.com/group/project`: any
page of the project does. Subgroups work, and so does an instance under a path
(`https://example.com/gitlab/group/project`).

- It reads the project with the `glab` of your computer, not the server's: install
  [GitLab's CLI](https://gitlab.com/gitlab-org/cli), then sign in with
  `glab auth login --hostname <host>`. Use an account that can see the project and, for the buttons
  that bring an issue in, set its labels.
- It shows a project only when the `forge` key of its `.factory/project.yaml` names the same
  instance: `type: gitlab`, and its `url`.
- Its links open pages of your instance only.
- When it cannot read the project, it says why: `glab` missing, not signed in, a project your account
  cannot see, or `glab`'s own message.
- A read takes several calls for each topic, so it can last a minute or more on a busy project. The
  panel shows the last board meanwhile.

## What it cannot do

- **Open a bot's conversation itself.** Orca's links stop at a bot or one of its items. When the
  board knows which chat has the topic, it names the tab to press.
- **Read a topic whose step labels were renamed.** It knows the labels of
  [the flow](how-it-works.md#the-flow), as the kit creates them.
- **Follow several repos at once.** One repo per panel; "Follow another repo" switches.

## Its code

[`orca-board/`](../orca-board/README.md): the panel, its worker and their tests.
