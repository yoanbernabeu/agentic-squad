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
| `repo` | Your repo, as `owner/name`. |
| `product` | How the bots call your product. |
| `context` | A paragraph every bot reads before every task: what the product does, for whom, and the constraints that matter. Worth writing well. |
| `owner` | How the bots address you. |
| `language` | The language your bots write in: issues, comments, release notes, and their messages in Orca unless `owner_language` is set. Commits, branches and code stay in English. |
| `owner_language` | Optional. The language of the bots' messages to you in Orca. Defaults to `language` when empty or absent; GitHub text (issues, comments, PR descriptions, release notes) stays in `language`. Letters, spaces, apostrophes and dashes, 40 characters at most. |
| `timezone` | For the automation schedules. |
| `bot_prefix` | Optional. Several squads on one server? With `shop`, the bots are `shop-foreman`, `shop-po`, `shop-dev`…, the squad is rendered into its own folder `~/.squad-shop`, and its automations are named `shop: Triage feedback`, `shop: Implement`… An unprefixed squad stays in `~/.squad`, with the automation names unchanged. A prefixed squad that an older kit rendered into `~/.squad` moves to its own folder on its next "update" + "sync", and its automations are renamed, by themselves. |
| `schedule.every_minutes` | Optional. How many minutes the squad waits between two looks for work. Absent, the defaults stay: every 3 minutes, Relay human decisions every 2 and Triage feedback every 10. Set, it applies to all ten automations, those two included. Allowed: 1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30 or 60; any other value stops the render. Takes effect on the next sync. At 1 minute the 10 prechecks make about 600 GitHub API calls per hour, shared by every squad that uses the same `gh` token (5,000 per hour): with several squads, pick a larger value. |
| `large_diff_lines` | Optional, 1000 by default. A PR whose diff is bigger than this, generated files and lockfiles aside, waits for your decision before release. |
| `agent`, `model` | The agent CLI and the model every bot and worker runs. |
| `paths.specs`, `paths.tests` | Where specs and tests live. Each has one owner: only the spec bot writes specs, only the tests bot writes tests. |
| `paths.protected` | Paths no bot ever edits. The CI workflows and `.factory/` itself are protected by default. |
| `commands` | `install`, `check`, `test`, `build`, run from the repo root. `test` is required; leave the others empty if you have none. |
| `test_framework` | Named in the tests bot's instructions. |
| `toolchain.node` | Installs this Node.js major version on the server. |
| `release` | The release branch, the merge method, what a release deploys and the URL to check after it. |
| `support_label` | The label of user feedback issues, triaged by the discovery bot. |
| `forge` | Optional. Where the repo is hosted: `type` and `url`. Only `github` with `https://github.com` is supported for now, and it is the default when the key is absent. Every forge call of the squad goes through one helper, `forge.py`, rendered into the squad's home with a `forge.json`; any other value stops the render. |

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

Add the rules your project needs, in your own words: "the spec changes the payment flow",
"the PR touches the database schema". Remove the ones you don't want. The gatekeeper applies
them as written, so write them as you would for a careful colleague.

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

On every other branch, commits without a trailer are ignored: your own PRs are never blocked.

A merge commit is checked on what its author changed on top of git's automatic merge of its two
parents: its conflict resolutions and any extra change, never what the merge brings in from either
side, so a plain catch-up merge of the base branch passes. Whoever merges the base branch into a
squad branch, a bot or a human, must put the right `Factory-Role` on the merge commit when it
resolves a conflict outside the code (a roleless merge on `factory/*` is held to the dev's lane).
An octopus merge (three or more parents) cannot be checked and fails: merge one branch at a time.
Checking a merge needs git 2.36 or later; with an older git the guard fails on it.
