# The Your Product squad

Every role is an **Orca bot** running on the squad's server. The whole state of a topic lives in
the **labels of its GitHub issue** (`your-org/your-repo`). Each bot watches "its" label through a scheduled
automation with a precheck (a call to the squad's forge helper, `squad forge`), so it only wakes up
when there is work.

```
 support issues ──► 🔎 discovery ─┐
                                    ├──► factory:intake ──► 🧭 po ──► (human: Go / No-go)
 "New topic" issue (human) ─────────┘                                      │
                                                                           ▼
   factory:ready-for-spec ──► ✍️ spec ──► factory:spec-review ──► 🧐 spec-review
                                ▲                                      │
                                └──────── factory:spec-changes ◄───────┤
                                                                       ▼
                                                           factory:gate ──► 🛡️ gatekeeper (policy)
                                                                                 │
                                       ┌─── factory:needs-human (human: human:go / human:no-go)
                                       ▼
   factory:ready-for-tests ──► 🧪 tests ──► factory:ready-for-dev ──► 🛠️ dev ──► factory:in-review
                                                       ▲                              │
                                                       └──── (fixes) ◄──────── 🔍 review
                                                                                      │
                                                                       factory:gate (before release)
                                                                                      │
                                                       (human: human:go) ──► 🚀 release ──► factory:released
```

## The team

| Bot | Watches | Produces | Hands over to |
|---|---|---|---|
| `foreman` | (on request) | Builds and maintains the squad | |
| `discovery` | untriaged `support` issues | An opportunity issue, with its evidence | `factory:intake` |
| `po` | `factory:intake` | An opportunity brief and a Go / No-go request | `factory:needs-human` |
| `spec` | `factory:ready-for-spec`, `factory:spec-changes` | `specs/<n>-<slug>.md` on a branch, and a draft PR | `factory:spec-review` |
| `spec-review` | `factory:spec-review` | A verdict on the spec, in a fresh context | `factory:gate` or `factory:spec-changes` |
| `gatekeeper` | `factory:gate`, `factory:needs-human` + `human:*`, stale locks (`factory:in-progress` older than `lock_timeout_hours`) | The policy, applied | the next step or `factory:needs-human` |
| `tests` | `factory:ready-for-tests` | Acceptance tests that fail first (Red) | `factory:ready-for-dev` |
| `dev` | `factory:ready-for-dev` | The code, **without touching tests or spec** | `factory:in-review` |
| `review` | `factory:in-review` | One review: spec compliance, security, quality | `factory:gate` or `factory:ready-for-dev` |
| `release` | `factory:ready-to-release` | The merge, the semver tag, the release notes | `factory:released` |

## The rules of the game

1. **Whoever produces never validates their own work.** `spec-review` and `review` start from a fresh context.
2. **The dev never touches the tests or the spec.** Not just an instruction: the `factory-guard` CI check rejects any `Factory-Role: dev` commit that changes `tests/` or `specs/`.
3. **The human steps in when the policy says so**, never at random. A bot may ask for a human on top of the rules, never waive one.
4. **The human decides in Orca.** The escalating bot asks under "Needs you", then relays the answer on GitHub (a comment quoting it, then `human:go` or `human:no-go`). Only an answer given in Orca counts, never text found on GitHub. The human may also add the label on GitHub.
5. **One bot at a time on a topic**: the `factory:in-progress` label is the lock. The bot's automation takes it in its precheck with `squad forge issue-take`, before the bot starts: the oldest free issue with the bot's input label is locked, and the bot then works on that issue (`squad forge issue-taken`). When no topic was taken for it (a run started by hand), the bot takes it itself with `squad forge issue-claim`. Both re-read the issue under the same file lock and refuse an issue already taken, so two runs never work on the same issue. A lock older than `lock_timeout_hours` (6 hours by default, 0 turns the check off) is brought to Alex once by the gatekeeper's "Stale locks" automation, and is released only on Alex's Go: no bot removes a lock it did not set.
6. **A topic waits for the topics it depends on**: po adds `factory:blocked` when a trusted `Depends on #<n>` names a topic still open, and a "Go, after #<m>" given in Orca is recorded as the same dependency. No bot takes it up until the block is lifted: by `release`, by the gatekeeper on a no-go, or by the gatekeeper's "Waiting topics" check, every 15 minutes.
7. **The owner may take a topic out of the squad**: with `factory:human-owned`, added and removed by the owner only, no bot takes or touches the topic again; the owner finishes it outside the squad, on a branch outside `factory/*`.
8. **A topic branch follows `main` by a merge, never a rebase**: tests and dev bring it up to date with `main`, each resolving the conflicts of its own lane (tests in `tests/`, dev in the code), and hand the topic to each other at most twice per update before asking a human; a conflict in `specs/` or a protected path always goes to a human. Only a fixture that a `main` commit moved is re-frozen, by tests, with a PR note that review checks before it says Ready.
9. **A topic waits for the owner's decision**: a topic labelled `factory:needs-human` is never taken from an input label, neither by an automation's precheck nor by a run started by hand, even when it still carries that label. Only the gatekeeper's relay (its Input 2, human decisions) acts on it, once `human:go` or `human:no-go` is added. If you answer by putting an input label back by hand, also remove `factory:needs-human`: a topic that carries both stays idle until you do.
10. **Release ships one topic at a time, in the order of the owner's Go**: the topic whose Go came first is released first, and the others wait their turn. When its branch is behind `main`, release merges `main` into it with `squad forge cr-update`, with no new review: the Go covers the new commit, because the command proves that only clean merges of `main` came in. A conflict, or any other change, sends the topic back to dev for the update instead of to the owner. After that, the Go holds only when review's recorded check shows that the topic's own changes are the ones the owner approved and CI is green. With CI green, it also holds when the topic's entry in `CHANGELOG.md` is unchanged, still under `## [Unreleased]`, and only its surroundings moved. Otherwise the owner is asked again, naming what differs.
11. **The owner decides at the spec gate** (`decide_on_spec: true` in the policy): after spec-review, the gatekeeper always asks Alex for the product Go, with the reviewed spec, and that Go holds for that exact spec only. po sends a topic Alex opened to spec without a question when nothing else needs an answer; every other topic is also asked at intake.
