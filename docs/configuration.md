# Configuration

Two files at the root of your repo drive the squad: `.factory/project.yaml` (your project)
and `.factory/policy.yaml` (when a human decides). The `install-squad` skill drafts both;
you own them from then on.

After changing either one, merge the change, then ask the foreman: **sync**. It renders the
bots' instructions again from the kit and your files, and updates the automations.

![From your files to the squad: the foreman combines the kit with your .factory files and updates the bots, the labels, the automations and the policy](img/sync.svg)

## The project

[`templates/.factory/project.yaml`](../templates/.factory/project.yaml) is the commented template.

| Field | What it does |
|---|---|
| `repo` | Your repo, as `owner/name` on GitHub, or your project, as `group/project` on GitLab (subgroups allowed: `group/subgroup/project`). |
| `product` | How the bots call your product. |
| `context` | A paragraph every bot reads before every task: what the product does, for whom, and the constraints that matter. Worth writing well. |
| `owner` | How the bots address you. |
| `language` | The language your bots write in: issues, comments, release notes, and their messages in Orca unless `owner_language` is set. Commits, branches and code stay in English. |
| `owner_language` | Optional. The language of the bots' messages to you in Orca. Defaults to `language` when empty or absent; GitHub text (issues, comments, PR descriptions, release notes) stays in `language`. Letters, spaces, apostrophes and dashes, 40 characters at most. |
| `timezone` | For the automation schedules. |
| `bot_prefix` | Optional. Several squads on one server? With `shop`, the bots are `shop-foreman`, `shop-po`, `shop-dev`…, the squad is rendered into its own folder `~/.squad-shop`, and its automations are named `shop: Triage feedback`, `shop: Implement`… An unprefixed squad stays in `~/.squad`, with the automation names unchanged. A prefixed squad that an older kit rendered into `~/.squad` moves to its own folder on its next "update" + "sync", and its automations are renamed, by themselves. |
| `schedule.every_minutes` | Optional. How many minutes the squad waits between two looks for work. Absent, the defaults stay: every 3 minutes, Relay human decisions every 2 and Triage feedback every 10. Set, it applies to all ten work automations, those two included. "Stale locks" runs every 10 minutes, or every `every_minutes` when that is larger. "Waiting topics" does the same with 15 minutes. Allowed: 1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30 or 60; any other value stops the render. Takes effect on the next sync. At 1 minute the 10 work prechecks make about 600 GitHub API calls per hour, shared by every squad that uses the same `gh` token (5,000 per hour): with several squads, pick a larger value. The stale-lock check runs on GitHub only: on a GitLab forge, the "Stale locks" precheck fails on every run with `forge: issue-stale: GitLab is not supported, the check runs on GitHub only` and nothing is scanned; the manual fix of [troubleshooting](troubleshooting.md#a-topic-keeps-factoryin-progress-and-no-bot-works-on-it) applies. |
| `lock_timeout_hours` | Optional, 6 by default. Whole hours from 1 to 168; 0 turns the check off (the "Stale locks" automation stays and is skipped); any other value stops the render. Takes effect on the next sync. A topic or feedback issue locked (`factory:in-progress`) for longer than this is brought to you once by the gatekeeper, as a "Needs a human" naming the role, since when and the last comment: Go releases the lock and the issue goes back to its input label, No-go keeps it. No lock is ever released without you. |
| `large_diff_lines` | Optional, 1000 by default. A PR whose diff is bigger than this, the tests (`paths.tests`, their fixtures included), generated files and lockfiles aside, waits for your decision before release. |
| `agent`, `model` | The agent CLI and the model: the default for every role and its workers. The role overrides go under `roles`. The server's own default model (a bot's chat when you write to it) is set at install: see [Settings read only at install](#settings-read-only-at-install). |
| `roles` | Optional (the template sets one, see [Agent and model per role](#agent-and-model-per-role)). An agent and a model per role (the squad's bots except the foreman, which you create by hand in Orca): `agent` and `model` for the role's bot and its automations, `workers.agent` and `workers.model` for the workers it starts. What you leave out falls back: the bot's `agent` and `model` to the top-level ones, the workers' to the bot's. The names are letters, digits and `. _ : / @ + -`. A changed agent of an existing bot is only warned about at the next sync: the bot keeps its old agent, the kit never re-creates it. The install checks that every agent is installed and signed in (`squad/agents.sh check`). A role whose agent changes needs a model that agent runs: render does not check that pairing. See [Agent and model per role](#agent-and-model-per-role). |
| `paths.specs`, `paths.tests` | Where specs and tests live. Each has one owner: only the spec bot writes specs, only the tests bot writes tests. `paths.tests` is a folder, or a list of folders and patterns for tests that live next to the code: see [Tests next to the code](#tests-next-to-the-code). |
| `paths.protected` | Paths no bot ever edits. The CI workflows and `.factory/` itself are protected by default. On GitLab, list `.github/`, `.factory/`, `.gitlab/` and `.gitlab-ci.yml`. |
| `commands` | `install`, `check`, `test`, `build`, run from the repo root. `test` is required; leave the others empty if you have none. The bots run `test` in full once per hand-off, and only the affected part while they iterate. Several bots share the server, so cap the test runner's parallel jobs in the command itself, for example `test: go test -p 3 ./...` or `test: npx vitest run --maxWorkers=3`: the bots keep the limit they find. |
| `test_framework` | Named in the tests bot's instructions. |
| `toolchain.node` | The Node.js major version your project needs on the server. Read only at install, never by a sync: see [Settings read only at install](#settings-read-only-at-install). |
| `release` | The release branch, the merge method, what a release deploys and the URL to check after it. With `rebase`, a branch that was updated from `main` cannot be rebased by GitHub: it is merged with a merge commit, so `main` gets one for those topics, and the repo must allow merge commits. Release makes that update itself when `main` merges cleanly (see [release](bots/release.md)), which needs git 2.38 or later on the server. On GitLab, the project's merge method decides whether a merge commit is made, and nothing is rebased. |
| `support_label` | The label of user feedback issues, triaged by the discovery bot. |
| `forge` | Optional. Where the repo is hosted: `type` and `url`. GitHub (`https://github.com`) is the default when the key is absent. Every forge call of the squad goes through one helper, `squad forge` (`<home>/bin/squad`), with the `forge.json` rendered into the squad's home (`<home>/bin/squad forge --help` lists its verbs); any other value stops the render. |
| `forge.type` | `github` or `gitlab`. On GitLab, see [Manual setup, On GitLab](manual-setup.md#on-gitlab). |
| `forge.url` | The instance URL. For `github`, only `https://github.com`. For `gitlab`, `https://gitlab.com` or a self-hosted `https://<host>[:<port>][/<path>]`: https only, no trailing `/`, no user, query or fragment. |

### Settings read only at install

`install/bootstrap.sh` sets two things on the server when it is installed, and a **sync** never changes
them:

| In `project.yaml` | Option of the bootstrap | What it sets on the server |
|---|---|---|
| `toolchain.node` | `NODE_MAJOR` | The Node.js major version. Without the option, Node.js is neither installed nor changed. |
| `model` | `SQUAD_MODEL` | Claude's default model, the one a bot's chat uses. Without the option, it is `claude-opus-5-6`. |

The bootstrap does not read `project.yaml`: you, or the `install-squad` skill, give it the values. To
change one later, change it in `project.yaml`, then run the bootstrap again on the server, as root,
while no bot is working (the Orca service restarts):

```sh
TS_HOSTNAME=<name> NODE_MAJOR=<major> SQUAD_MODEL=<model> bash bootstrap.sh
```

Give it all the other options of the first run too, such as `EXTRA_APT`. Never leave `SQUAD_MODEL` out,
even to change only Node.js: the default model would go back to `claude-opus-5-6`.

## Agent and model per role

Each role runs the top-level `agent` and `model` unless `roles` says otherwise. The template
sets a model per role by default, so that the strongest (and most expensive) model works only
where it pays:

| Role | Model in the template | Why |
|---|---|---|
| `spec`, `tests`, `dev` | `model` (Opus) | They write the spec, the tests and the code: the work that is hardest to get right. |
| `spec-review`, `review` | `claude-sonnet-5-5` | They read and judge against a written spec and its tests. |
| `gatekeeper` (both automations), `po`, `discovery`, `release` | `claude-haiku-5-5` | They read labels, apply written rules and follow a script; every hard call goes to you anyway. |

The gatekeeper writes more comments than any other role (a checkpoint, a relayed decision): on a
smaller model, the same topic costs far less. To put every role back on one model, delete the
whole `roles:` block of your `project.yaml` (or one entry of it, for that role alone), then
**sync**. A profile without `roles` keeps one agent and one model for everything.

Two other forms, neither of them the default. A review on another model:

```yaml
roles:
  review:
    model: claude-fable-5-2
```

The gatekeeper's automations back on a larger model, the other roles on `model`:

```yaml
roles:
  gatekeeper:
    model: claude-sonnet-5-5
```

A role's `workers` key changes only the workers it starts (for instance
`dev: {workers: {agent: codex, model: gpt-5.5}}`): its bot keeps its own agent and model. The kit
installs only Claude: any other agent is yours to install and sign in on the server.

## The policy

[`templates/.factory/policy.yaml`](../templates/.factory/policy.yaml) is the default policy.
Each rule has an `id`, a `when` written in plain words, and optionally a `why`. Rules are
grouped by when they are checked:

- `always`: the product Go / No-go on every new topic, and the release.
- `spec`: checked on the approved spec, before any test is written.
- `process`: loops and guardrails, checked at every checkpoint.
- `size`: checked on the PR before release.

A rule can use any field of `project.yaml` as a placeholder: the default `large-diff` rule reads
`the PR diff exceeds {{large_diff_lines}} lines`, so you change the threshold in `project.yaml`.

The template's defaults keep you in the loop where it matters (the product Go, the release,
`guard-violation`, `security`, `user-data`) and ask less elsewhere: `large-diff` leaves the tests
folder out (a test suite and its fixtures are often most of a diff, and the bots read them),
`dev-attempts` allows 5 attempts, and **one question per checkpoint**: when several rules apply at
once (for instance `release` and `large-diff` after review), you get one "Needs a human" that
names them all, and a rule you already said Go to on a topic is not asked again unless what it is
about changed.

Add the rules your project needs, in your own words: "the spec changes the payment flow",
"the PR touches the database schema". Remove the ones you don't want. The gatekeeper applies
them as written, so write them as you would for a careful colleague.

The `product-go-no-go` rule takes three optional keys, all off by default and independent of each
other. Only `true` or `false` are accepted, and only on that rule: anything else stops the render.

- `skip_for_owner_topics: true`: the PO skips your Go on small topics you opened and labelled
  `owner:topic` yourself. See [the PO's page](bots/po.md#your-own-topics) before turning it on.
- `decide_on_spec: true`: you decide on the reviewed spec, not on the brief. The PO sends the topics
  you opened yourself to spec without asking, and the gatekeeper always asks you at the spec gate,
  before any test or code is written. See [below](#deciding-on-the-spec).
- `owner_may_skip_tests: true`: an approved spec may say that a topic needs no new test, and how each
  criterion is checked instead. You are always asked first. See [below](#skipping-new-tests).

| `skip_for_owner_topics` | `decide_on_spec` | At intake | At the spec gate |
|---|---|---|---|
| off | off | always asked | asked when a rule applies |
| on | off | not asked for your S and M topics labelled `owner:topic` | asked when a rule applies |
| off | on | not asked for the topics you opened yourself | always asked |
| on | on | not asked for either kind | always asked |

"Not asked" at intake always supposes that nothing else needs you: the PO still asks when it
recommends a No-go, has a question, proposes a split plan, or when another rule applies. The release
Go is the same in all four cases.

The `guard-violation` rule takes one optional key, off by default and read in the same way:

- `planned_protected_changes: true`: a protected file that your approved spec plans is pushed by you,
  once, and your release Go is then enough to merge, even though the guard is red for that file. See
  [below](#a-planned-change-in-a-protected-path).

The `disagreement` and `dev-attempts` rules each take one optional key, also off by default:

- `arbitrate: true`: the gatekeeper may settle the dispute before you are asked. See
  [below](#settling-disputes-between-bots).

### Deciding on the spec

With `decide_on_spec: true`, add the key under the `product-go-no-go` rule, then ask the foreman for
"update", then "sync".

- **Which topics skip the question at intake.** A topic counts as yours when the forge says that you
  opened it and its body carries no mark of a bot. With your own token, the forge names you as the
  author of what the bots open too, so the forge helper adds a hidden line,
  `<!-- factory:opened-by-bot -->`, to every issue it opens. No label is needed.
- **Topics opened before you turned the option on** are asked about at intake, once each, even yours:
  older issues carry no mark. The render records the time in `decide-on-spec-since`, in the squad's
  home.
- **A topic that a bot opened, even at your request,** is asked about at intake: it carries the mark.
- **On a repo that belongs to an organisation or a group**, there is no single owner to recognise:
  every topic is asked about at both places, intake and the spec gate, so the option brings nothing
  there.
- **Your Go holds for the exact spec you were shown.** When the spec's text changes afterwards, even
  by one character, or when a new rule applies, the gatekeeper asks you again.
- **A bot that opens an issue outside the helper**, against its instructions and with your own token,
  leaves no mark: its topic passes intake, and you are still asked at the spec gate. A dedicated bot
  account closes this gap.
- **Before you turn it off**, let the topics that passed intake without a question go through the
  spec gate. Once it is off, the gatekeeper asks there only when a rule applies, so such a topic could
  reach the tests without your product Go.

### A planned change in a protected path

No bot may change a protected path (`.github/`, `.factory/`), so a topic that needs a new CI workflow
stops you several times for something you already decided. With `planned_protected_changes: true` under
the `guard-violation` rule (then "update" and "sync", as above), it goes like this:

1. **The spec declares the files**, in its section "Protected files". It holds `None`, or one entry per
   file, in one of two forms: a copy of another file of the branch, or the exact content.

   ````
   - `.github/workflows/a.yml` is a copy of `templates/a.yml`
   - `.github/CODEOWNERS` has exactly this content:
   ```
   * @owner
   ```
   ````

2. **You say Go at the spec gate.** The gatekeeper always asks when the section declares a file, and
   lists what you will push. Your Go holds for that exact spec: if its text changes, you are asked again.
3. **You push the files, once.** When its code is on the branch, dev asks you, with the command to paste
   in a clone of the repo. It writes the declared files, commits them alone, and pushes that commit to the
   topic's branch, or refuses if the branch moved. Read a copy's source first: this is its final content.
   Do not add a `Factory-Role` or another file to that commit.
4. **The squad checks.** `squad forge cr-protected` checks every commit of the branch against the guard's
   lanes, the content of each file, and that the guard is the only red check. If the source changes
   later, the copy no longer matches and dev asks you again.
5. **You say Go to the release.** The question names the planned red, and that Go is enough to merge.

What to know before you turn it on:

- **What is never covered:** `.factory/policy.yaml` and `.factory/project.yaml`, which no spec may declare;
  a deletion, a rename, a folder or a symlink; a file name with a space or a special character. Any other
  red guard, a file that is not declared, or another red check stops the topic as before.
- **When your repo requires the guard's check** (branch protection), the forge refuses the squad's merge:
  only you can merge, and release says so. The squad never gets around it.
- **Who pushed cannot be proven** when the bots use your token. What is checked is the content, the path
  and the commit, and the release question shows them.
- **Topics already past the spec gate** have no "Protected files" section: nothing changes for them.

### Settling disputes between bots

When two bots disagree, or when dev cannot make the tests pass, the topic stops and waits for you, even
when the spec you approved already holds the answer. Put `arbitrate: true` under the `disagreement` rule,
the `dev-attempts` rule, or both (then "update" and "sync", as above), and a bot outside the dispute looks
at it first. It is off by default, each rule has its own key, and no other rule takes it.

- **Who arbitrates.** The gatekeeper, and only between two of tests, dev and review: it writes no code,
  test or spec, so it is never a party. A dispute with any other bot comes to you.
- **What it decides.** One way out that meets the spec as written, once, in a comment that quotes the
  criterion it rests on. When the spec does not settle the point, or when it doubts, it asks you.
- **The two limits.** At most two arbitrations per topic, and never two on the same point: two disputes
  are on the same point when they share one criterion number of the spec. A dispute tied to no criterion
  comes to you. `squad forge issue-arbitrations` checks this, not the bots.
- **What always comes to you.** Anything that one of these seven rules covers, even if your policy does
  not have the rule or you already said Go to it: `security`, `user-data`, `new-dependency`,
  `untrusted-instructions`, `guard-violation`, `self-change` and `release`.
- **You see every decision.** The release question lists the topic's arbitrations, with links. An
  arbitration is never a Go, and one made after your release Go makes the gatekeeper ask you again.
- **It works the same on GitHub and GitLab.**
- **Give the gatekeeper's workers a strong model** (`roles.gatekeeper.workers.model` in `project.yaml`):
  they read the code of the dispute.
- **Before you turn it off**, let the disputes under way end. Once it is off, the gatekeeper does not know
  a request that waits at `factory:gate`, and the release question no longer lists past decisions.

### Skipping new tests

Some topics have nothing a new test could cover: a patched build tool, a wording fix. With
`owner_may_skip_tests: true` under the `product-go-no-go` rule (then "update" and "sync", as above), an
approved spec may say so, and the topic goes straight to dev when you agree. The spec then holds this
section:

````
## No new automated test

Reason: a patched version of a build tool, no code of ours changes.

- Criterion 1: CI check `site`
- Criterion 2: command, reaches the network
```
pnpm --dir site audit
```
- Criterion 3: command
```
test "$(grep -c domutils site/package.json)" -eq 1
```
````

- **Every criterion needs a check**: a CI check, by its name, or a command, which passes when it exits 0.
  A topic where only some criteria can be tested declares nothing and goes through tests, and so does one
  that changes an existing test.
- **A CI check must already run on the spec's PR.** One that starts only for some files may be missing
  there: the spec then uses a command.
- **You are always asked at the spec gate**, even after a Go at intake or on a split plan. The question in
  Orca holds the whole list, commands included, word for word. Your Go covers that exact spec: if its text
  changes, even by one character, you are asked again.
- **The commands run on the squad's server, with the bots' rights**, by dev, then by review. There is no
  sandbox. A command must need no secret, write only in the worktree, a temporary folder or a tool's
  cache, and say when it reaches the network, but these limits are instructions: read each command before
  your Go. The bots run the approved text only, taken from the version you saw.
- **You see the results on the PR**: dev and review each post what every check gave. Review never says
  ready when one does not pass.
- **The way back.** When dev or review finds that the change needs code a test can cover, the topic goes
  back to tests, once, without a question. The checks you approved still run.
- **A check that cannot be run**, or that can never pass, comes back to you. On your Go, the spec is
  corrected, and you are asked about the new text.
- `squad forge cr-declared-checks` reads the section, your Go and the CI checks, on GitHub and GitLab.
- **Before you turn it off**, let the topics under way finish. Once it is off, the bots do not know the
  section, and review asks for tests.

## The guard

The `factory-guard` workflow reads `paths` from `.factory/project.yaml` **on the PR's base
branch**, so a PR cannot widen its own lane. It checks every commit that carries a
`Factory-Role` trailer.

On the squad's branches (`factory/*`), a commit without a trailer is held to the dev's lane:
it may change the code, never the tests, the specs or the protected paths. A bot cannot get
around the guard by leaving its trailer out. If you fix a test or a spec yourself on a squad
branch, add the matching trailer (`Factory-Role: tests` or `Factory-Role: spec`) to your commit.
Put it in the **final trailer block** of the message, with `Co-Authored-By:` and any other
trailer, and no blank line between them: git reads trailers only in the last paragraph. A
`Factory-Role:` line in its own paragraph gives no role, so the commit is held to the dev's lane;
the guard then adds `Factory-Role line found but not parsed as a trailer` to its error.

```
test: fix the rounding test

Refs #12

Factory-Role: tests
Co-Authored-By: A. Person <a.person@example.com>
```

### Tests next to the code

`paths.tests` is a folder by default (`tests/`): a string, matched as the start of each path, as it
always was. When your tests live next to the code (Go's `_test.go` files, `*.spec.ts` files beside
the components), give a list instead. Each item is a folder or a pattern:

```yaml
paths:
  tests:
    - tests/                # a folder: an item ending in / takes everything under it
    - "**/*_test.go"        # a pattern, matched on the whole path
    - "**/testdata/"        # every testdata/ folder, wherever it is
```

- An item ending in `/` is a folder: it takes every file under it, wherever the folder sits in the
  pattern (`tests/`, `**/testdata/`).
- Any other item is matched on the whole path, from the repo root: `*` matches any characters
  within one folder name, `?` one character, and a `**` folder any number of folders, none
  included (`**/*_test.go` takes `main_test.go` and `internal/a/a_test.go`).
- Nothing else is special: no `[...]` or `{a,b}`, no `!`. An item with `[`, `]`, `{`, `}` or `\`,
  an empty or absolute one (`/tests/`), one with `**` inside a name (`a**`), and one made only of
  `*`, `?` and `/` (it would take every file) are refused.

The tests bot may change only the files the list takes; the dev bot, none of them. Quote the
patterns that start with `*`: YAML reads an unquoted `*` as an alias. Paths are matched as git
stores them: spaces, quotes and accented letters in a name change nothing.

A list that is empty, that holds anything but text, or a pattern the guard refuses stops the
render (`squad render` names the item) and fails every PR's `factory-guard` check until you fix it
on the base branch: a mistake never opens a lane.

**Before you use a list, copy the kit's new `factory-guard.yml` into your repo** (and on GitLab,
`.gitlab/factory-guard.gitlab-ci.yml`), in its own PR, merged first. A `factory-guard.yml` from
before the list form reads a list as one strange folder name: no path matches it, so the tests bot
can change nothing, and the dev bot may change the tests, both the folder and the test files. With
a list written as `- item` lines, the old guard's check of the dev bot breaks altogether and lets
it change anything, specs and protected paths included.

On GitLab, the same guard is a CI job: copy `templates/.gitlab/factory-guard.gitlab-ci.yml` into
your project as `.gitlab/factory-guard.gitlab-ci.yml` and include it from `.gitlab-ci.yml` (see
[The guard on GitLab](manual-setup.md#the-guard-on-gitlab)).

On every other branch, commits without a trailer are ignored: your own PRs are never blocked.
This is where you finish a topic you have taken over (`factory:human-owned`): see
[Taking a topic over](how-it-works.md#taking-a-topic-over).

A merge commit is checked on what its author changed on top of git's automatic merge of its two
parents: its conflict resolutions and any extra change, never what the merge brings in from either
side, so a plain catch-up merge of the base branch passes. Whoever merges the base branch into a
squad branch, a bot or a human, must put the right `Factory-Role` on the merge commit when it
resolves a conflict outside the code (a roleless merge on `factory/*` is held to the dev's lane).
An octopus merge (three or more parents) cannot be checked and fails: merge one branch at a time.
Checking a merge needs git 2.36 or later; with an older git the guard fails on it.
