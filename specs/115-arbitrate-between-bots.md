# Spec #115: an arbiter settles disputes between bots before the owner is asked (opt-in)

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/115, size L, not split
([opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/115#issuecomment-8040801143)).
The brief advised a No-go; Yoan's answer is a
[Go](https://github.com/yoanbernabeu/agentic-squad/issues/115#issuecomment-8041389236) on its scope and
its 7 success criteria.

How it works today (checked on `origin/main` at `4bbe212`, v0.36.0):

- `dev-attempts` is raised by dev. `disagreement` is raised by tests (a criterion it cannot test, an
  existing check the spec does not list, a fixture it may not re-freeze) and review (a re-frozen fixture
  it cannot confirm), and by any bot that disputes another's verdict. Both stop the topic with a "Needs a
  human".
- tests, dev and review only get a topic after the spec gate: they work from the approved spec.
- The gatekeeper writes no code, no test, no spec and no verdict. Its "Checkpoints" automation takes
  `factory:gate` topics in a fresh conversation. `factory:gate` is already in the stale-lock scan's
  `--inputs` and in the release queue's `--steps`.
- #114 parses its policy option in `productGoOption` (`internal/render/render.go`), and fills
  placeholders that give today's text when it is off.

### Decisions

- **The arbiter is always the gatekeeper.** It produces nothing a bot can dispute between tests, dev and
  review, so it is never a party. A new bot would have to be created by hand in every squad.
- **Only disputes among tests, dev and review are arbitrated.** A dispute with spec or spec-review is
  about the spec itself, and one with the gatekeeper has no neutral role: both go to the owner.
- **The topic goes through `factory:gate`.** No new label, automation or precheck: an existing squad gets
  the option through "update" and "sync" alone, and `factory:blocked`, `factory:human-owned`,
  `factory:needs-human` and the lock work as for any checkpoint.
- **The point is the set of the spec's criteria in dispute.** Two disputes are on the same point when they
  share one criterion number, whatever their rules or parties. A dispute tied to no criterion goes to the
  owner.
- **The helper decides the limits, the parties and which comments count.** The bots only judge what needs
  reading.

## User story

As the owner of a squad, I want a bot outside a dispute to settle it once, within the spec I approved, so
that a topic only waits for me when the spec does not already hold the answer.

## Acceptance criteria

"On" means that `arbitrate: true` is set on at least one rule, "off" that it is set on none. "Arbitrated
rules" are the rules it is set on. `forge` stands for `<home>/bin/squad forge`. The "arbitration
helper" is `forge issue-arbitrations`. Criteria on instructions are checked on the rendered files.

1. **The option is a key of the two rules, and off changes nothing.**
   - Given a policy whose rules `disagreement` and `dev-attempts` have `arbitrate` absent, `false` or null,
     or a policy without these rules, when the squad is rendered, then every `bots/*/SOUL.md`, `FLOW.md`,
     `labels.yaml`, `automations.yaml` and `forge.json` is byte for byte the one of today.
   - Each rule has its own key: with it on one rule only, that rule alone is arbitrated.
   - Given one of these policies, when the squad is rendered, then it stops before writing anything, with:
     - `arbitrate: 'yes'`: `render: policy.yaml: arbitrate must be true or false, got 'yes'` (the same for
       `1` and `[true]`, with the value given);
     - the key, whatever its value, on `spec-rounds`: `render: policy.yaml: arbitrate is only allowed on the
       rules disagreement and dev-attempts, found on 'spec-rounds' in 'process'` (one line; the same for any
       other rule, with its id and section);
     - `true` on one `disagreement` rule and `false` or null on another: `render: policy.yaml: arbitrate is
       set both on and off on two disagreement rules: keep one` (one line; the same for `dev-attempts`).
   - The keys and messages of `product-go-no-go` do not change, and work together with this one.
   - The template policy has the comment line `    # arbitrate: true` under each of the two rules. A squad
     rendered from the template has it off.

2. **On changes five files.** Given the same profile and policy rendered off then on, when the two homes are
   compared, then among the files of criterion 1 only the `SOUL.md` of tests, dev, review and the gatekeeper,
   and `FLOW.md`, differ: the same labels, automations and prechecks serve both. `FLOW.md` gains one rule
   that names `arbitrate`, the gatekeeper and the two limits. Each of the four `SOUL.md` has one
   line that starts with `**Arbitrated rules:**` and names, in backticks, `disagreement` then `dev-attempts`,
   or only the one that is on. No rendered file keeps an unfilled placeholder. This holds for the default,
   GitLab and prefixed profiles, with `decide_on_spec` on or off.

3. **`forge issue-arbitrations -R <repo> <n>` prints the topic's arbitrations**, on GitHub and GitLab. It
   only reads, and reads only the issue's trusted comments (the same authors as `forge comments`), oldest
   first (by creation time, then id).
   - Given at least one record, then it exits 0 and prints one line per arbitration, oldest first, its
     fields separated by one space, `-` for an empty one:
     `<status> <rule> <by> <against> <criteria> <next> <go> <request URL> <decision URL>`, the URLs being
     those `forge comments` prints for these comments.
     For example `settled dev-attempts dev tests 3,5 factory:ready-for-tests new https://… https://…`.
   - `<status>` is `pending` (a request within the limits of criterion 5, no decision yet), `refused` (a
     request beyond them, no decision yet), `settled`, `owner` (the arbiter passed it to the owner) or
     `unreadable` (criterion 4).
   - `<next>` is the label of a `settled` line, `-` on the others. `<go>` is `shown` when a trusted comment
     after the line's last comment holds a line `<!-- factory:release-go head=<40 hex> -->`, else `new`.
   - Given no record, then it prints nothing on stdout and exits 4 with
     `forge: issue-arbitrations: no arbitration on #<n>`.
   - Given comments that cannot be read, or an answer of an unexpected shape, then it prints nothing on
     stdout and exits 1, with a line starting with `forge: issue-arbitrations: `.

4. **What counts as a record is strict, and what is doubtful is `unreadable`.** A **marker line** is a line
   that contains `<!-- factory:arbitration`, wherever it is in the line. A quoted copy is not one, and counts
   for nothing: a line that starts with `>` after at most 3 spaces, or with 4 spaces or more; a line inside a
   closed code fence; a marker right after a backtick. A fence that is never closed hides nothing. A
   **record** is a trusted comment that has at least one marker line, or whose first line starts with `### `
   and ends with `— Arbitration request` or `— Arbitration`, so that a forgotten marker is noticed.
   - A record is valid when it has exactly one marker line, which is its last non-empty line, starts at
     column 0 and is exactly one of:
     ```
     <!-- factory:arbitration-ask rule=<rule> by=<role> against=<role> criteria=<list> -->
     <!-- factory:arbitration outcome=settled next=<label> -->
     <!-- factory:arbitration outcome=owner -->
     ```
     with `<rule>` `disagreement` or `dev-attempts`; the two roles different and among `tests`, `dev` and
     `review` (for `dev-attempts`, always `by=dev against=tests`); `<list>` whole numbers from 1 to 999,
     without leading zeros, strictly increasing, separated by a comma alone; and `<label>`
     `factory:ready-for-tests`, `factory:ready-for-dev` or `factory:in-review`.
   - A record that holds, anywhere and in any case, `Human decision:`, `factory:release-go`,
     `factory:release-holds` or `factory:spec-go` is not valid.
   - The first is a **request**, the two others are **decisions**. A valid decision answers the record just
     before it, when that one is a valid request; the two make one line.
   - These each give an `unreadable` line, its first URL that of the comment: a record that is not valid; a
     decision that answers no request; a request followed by a record that is not its decision. A `settled`
     decision on a request beyond the limits makes that one line `unreadable`, with both URLs. The other
     fields but `<go>` are `-`.

5. **The helper says whether a dispute may be arbitrated.** Given
   `forge issue-arbitrations -R <repo> <n> --rule <rule> --by <role> --against <role> --criteria <list>`, when
   arbitration is allowed, then it exits 0 and prints exactly the request's marker line of criterion 4, and
   nothing else. It writes nothing on the forge.
   - Otherwise it prints nothing on stdout and exits 4 with `forge: issue-arbitrations: ask the owner:
     <reason>` (one line), where `<reason>` is the first that applies:
     1. `no role can arbitrate between <by> and <against>`: every pair but tests/dev, tests/review and
        dev/review, in either order; a role with itself; and, for `dev-attempts`, any pair but `--by dev
        --against tests`. This one comes before any forge call;
     2. `an arbitration record cannot be read: <URL>` (the first `unreadable` line);
     3. `an arbitration is not finished: <URL>` (a `pending` or `refused` line);
     4. `2 arbitrations already on #<n>: <URL>, <URL>` (two lines or more, the first two);
     5. `criterion <c> was already arbitrated: <URL>` (the lowest number shared with an earlier line, and the
        first line that has it).

     `<URL>` is the line's first one. A line counts whatever its outcome, `owner` included.
   - A request already on the issue is beyond the limits when reason 2, 4 or 5 applies to the lines before
     it. So a request posted without this check is `refused`, never `pending`.
   - Comments that cannot be read exit 1, as in criterion 3.
   - Usage errors (exit 2, no call): some but not all of the four options
     (`issue-arbitrations: give --rule, --by, --against and --criteria together, or none`); a rule other than
     the two, `spec-rounds` and `review-rounds` included; a `--by` or `--against` that is none of `discovery`,
     `po`, `spec`, `spec-review`, `gatekeeper`, `tests`, `dev`, `review` and `release`; a list that is not in
     the form of criterion 4.

6. **On, tests, dev and review ask for an arbitration before the owner.** Given a stop under an arbitrated
   rule, when the bot would post a "Needs a human", then its instructions have it do this first:
   - It asks the owner directly, as today, when one of these holds, or when it doubts whether one does:
     another rule also applies to this stop, except the other arbitrated rule (then the request names
     `dev-attempts`); an owner-only rule concerns the stop (criterion 8); the dispute names no numbered
     criterion of the spec; the way out it asks for changes the spec, or an existing check that "Existing
     checks changed" does not list; it contests an arbitration already made on the topic, or finds that its
     decision does not work.
   - Otherwise it runs the check of criterion 5. The parties of `dev-attempts` are dev, which cannot make
     the tests pass, and tests, which wrote them. The parties of `disagreement` are the bot that disputes
     and the role whose work or verdict it disputes. For any exit but 0 it asks the owner as today, and
     **Context** gives the reason and links every decision that criterion 3's command prints.
   - On exit 0 it posts this on the issue, its last line being the marker as printed, then its topic state,
     then hands over with `forge issue-labels -R <repo> <n> --remove <its label>,factory:in-progress --add
     factory:gate`. It adds no `factory:needs-human` and asks nothing in Orca.
     ```
     ### <emoji> <name> — Arbitration request
     **Rule:** <rule>  ·  **Point:** <what is disputed, in one sentence>
     **Criteria:** <the numbers>, in <link to the spec>
     **<by> says:** <its position, with links>
     **<against> says:** <its position, quoted from its own comment, commit or test, with links>
     **Ways out:** <1 to 3, each with the role that would act>

     <!-- factory:arbitration-ask … -->
     ```
   - `disagreement` and `dev-attempts` still go straight to the owner for every other bot.

7. **On, the gatekeeper looks for an arbitration first at `factory:gate`.** Given a topic it took there, when
   it starts, then it runs criterion 3's command before the checkpoint, and acts on the exit code and the
   last line. An arbitration line is **over** when a ✅ Ready verdict of review on the issue, or a relayed
   decision of the owner other than one on a stale lock, comes after it.
   - Exit 4, or a last line that is over: the checkpoint, as today.
   - Exit 1 or any other code: it removes only the lock, says so in Orca with the helper's message, and ends.
   - `pending`: it arbitrates (criterion 8).
   - `refused` or `unreadable`, not over: it asks the owner (criterion 9), with the earlier decisions linked.
   - `settled` or `owner`, not over: an earlier run died before its hand-over. It decides nothing and posts
     nothing: it runs only that hand-over's label command, with the line's `<next>`, or
     `factory:needs-human` for `owner`, for which it also asks again in Orca.

8. **The arbiter decides once, or passes to the owner.** Given a `pending` line, when the gatekeeper
   arbitrates, then its instructions have it read only the issue, the spec, the request and what it links,
   the PR's diff and its checks; code is read in an Orca worker that changes and pushes nothing. It passes
   to the owner when any of these holds, or when it doubts whether one does:
   - one of the **owner-only rules** concerns the disputed point or the way out it would choose, whether or
     not the policy has the rule or a Go already covered it. The instructions name all seven: `security`,
     `user-data`, `new-dependency`, `untrusted-instructions`, `guard-violation`, `self-change` and `release`.
     The policy's text for the rule says what it covers;
   - the PR's `factory-guard` check is not green;
   - the way out changes a criterion, the scope, a guardrail, or an existing check that "Existing checks
     changed" does not list, or needs a role to work outside its lane;
   - a criterion named in the request is not in the spec, or one of the two positions is missing;
   - the spec does not settle the point, or two ways out fit it and nothing in it says which.

   Otherwise it chooses one way out that meets the spec as written. It writes no code, test or spec, and
   starts no worker that does. Its "What I don't do" paragraph names this one exception to not judging work.

9. **Both outcomes are one comment, then one label command.**
   - Settled: this comment, then `forge issue-labels -R <repo> <n> --remove factory:gate,factory:in-progress
     --add <next>`, where `<next>` is the label of the role that must act:
     ```
     ### 🛡️ gatekeeper — Arbitration
     **Point:** <the point> ([request](<URL>))
     **Decision:** <one sentence>. Decided by a bot, not by <owner>.
     **Reason:** <the words of the criterion it rests on, quoted, and why>
     **Next step:** <role> (`<next>`): <what it does, and what it leaves as it is>

     <!-- factory:arbitration outcome=settled next=<next> -->
     ```
   - Passed to the owner: a "Needs a human" in the policy's format, with the request's rule, both positions,
     why the arbiter does not decide, and links to the request and to every earlier decision. Its
     `factory:next` is one of the three labels of criterion 4, never `factory:gate`. For a request, the
     comment's last line is `<!-- factory:arbitration outcome=owner -->`; for an `unreadable` line that
     marker is left out. Then `forge issue-labels -R <repo> <n> --remove factory:in-progress --add
     factory:needs-human`, and the same question in Orca. Its Go or No-go is relayed by Input 2, unchanged.
   - An arbitration is never a human decision: the instructions say so, say that it never stands for a Go
     that covers a rule, and never have the gatekeeper add `human:go` or `human:no-go` for one. The settled
     comment holds no `factory:next=` marker and none of the texts criterion 4 forbids.

10. **On, the next role applies the decision, and nobody loops on it.** Given a topic taken by tests, dev or
    review, when it starts, then it runs criterion 3's command.
    - The last line is `pending` or `refused`, and not over (criterion 7): the run that asked died before its hand-over. It only finishes
      that hand-over to `factory:gate`, and ends.
    - The last line is `settled` with the label it took the topic with: it reads the decision and, if it has
      not done so since, does what **Next step** asks, within its own lane, and nothing else of its usual
      first steps (tests does not rewrite its suite); then its usual checks and hand-over. In every later
      pass the decision holds: it neither undoes nor reopens it.
    - It contests the decision, or cannot make it work: it asks the owner (criterion 6), with a link to it.
    - Exit 1 or any code but 0 and 4: it removes only the lock, says so in Orca, and ends.
    - Anything else: its work, as today.

11. **The release question lists the topic's arbitrations.** Given a topic with at least one line, when the
    gatekeeper asks for the release Go, in both cases where it does (the first question, and a Go that does
    not hold), then the question has, after **Context** and **Commit:**, a line **Arbitrations:** and one
    bullet per line of criterion 3's command, in its order:
    - `settled`: `- <point>: <decision>, decided by the gatekeeper ([decision](<URL>))`;
    - `owner`: `- <point>: passed to you ([question](<URL>))`;
    - any other: `- a record that could not be read ([comment](<URL>))`.

    With no line, there is no **Arbitrations:** line. A `settled` dispute is not by itself a `process` rule
    that applies at this checkpoint. A release Go holds only when, besides today's conditions, every line is
    `shown`; otherwise the owner is asked again, with the reason "an arbitration was made since".

12. **The docs describe it.** `docs/configuration.md` has a section on `arbitrate` that says: the key and the
    two rules; that it is off by default; who arbitrates and between which roles; the two limits and what
    "the same point" is; the seven owner-only rules; that the release question lists the decisions; that it
    works the same on GitHub and GitLab; to give the gatekeeper's workers a strong model
    (`roles.gatekeeper.workers.model`), since they read the code; and to let disputes under way end before
    turning it off. `docs/how-it-works.md` names the option where it says when the owner is asked.
    `docs/bots/gatekeeper.md`, `tests.md`, `dev.md` and `review.md` describe their side. `CHANGELOG.md` has
    an entry under `[Unreleased]`.

## Out of scope

- Turning the option on in this repo: the root `.factory/policy.yaml` does not change.
- Arbitrating any other rule, `spec-rounds` and `review-rounds` included, or a dispute with spec,
  spec-review or the gatekeeper.
- Any change to the lanes, to `factory-guard`, or to who may say Go.
- Limits or an arbiter that the owner can configure.
- The stale-lock check on GitLab, which does not exist today: a lock left by a dead run is removed by hand
  there, and the arbitration then resumes by criteria 7 and 10.

## Existing checks changed

- `internal/forge/args_test.go`, `TestEveryVerbIsListed` (#59, last changed by #114): 35 verbs become 36
  (criterion 3).
- `internal/guard/testdata/pinned.sha256`, the `templates/.factory/policy.yaml` line, read by
  `TestRuleMergeGuardAndThePoliciesArePinned` (#59, line last changed by #114): the template gains two commented
  keys (criterion 1). The other lines do not change, `squad/labels.yaml` included.

No other check changes. `internal/render/testdata/golden/`, the frozen copies `before-108`, `before-110` and
`before-111`, the counts of `internal/render/rules_test.go`, `internal/guardrails/` and
`tests/fixtures/files.sha256` describe the option off, or files that do not change. The new verb gets its own
contract table, `issue-arbitrations.json`.

## Technical impact

- `internal/arbitration/` (new, dev): the records, the statuses and the limits, as pure functions on a list
  of comments.
- `internal/cli/forge.go`, `internal/forge/args.go` (dev): the verb. The comments come from the split
  adapters (`Comments`, `PlanURL`), which both forges already have, so the adapters do not change.
- `internal/render/render.go`, `profile.go` (dev): `productGoOption` takes the allowed rules, so both options
  share one parser; the placeholders, empty when off.
- `squad/bots/ARBITRATION.md` (new, dev): the texts of the four bots, read only when the option is on, in the
  form of `DECIDE_ON_SPEC.md`. Placeholders in the four `SOUL.md` and in `squad/FLOW.md`.
- `templates/.factory/policy.yaml`, `docs/`, `CHANGELOG.md` (dev).
- `squad/labels.yaml`, `squad/automations.yaml`, `squad/bots/COMMON.md` and the release bot do not change.
- Stored data: two comment markers, `factory:arbitration-ask` and `factory:arbitration`. Nothing existing is
  converted.
- Dependencies: none.
- Squads already installed: "update" brings the verb and the texts, and nothing changes until the owner adds
  the key and syncs.
- Estimated size outside the tests lane: about 480 lines added, 20 removed.

## Risks

- **self-change**: applies, `squad/` and `templates/` change. A human reads the diff.
- **security**: applies, a bot decides where the owner did. It is off by default, bounded by the helper,
  limited to the approved spec, and every decision is shown before the release Go, which stays the owner's.
- **release**: applies as usual.
- **disagreement**, **dev-attempts**: not waived. With the option on, the policy itself says that the
  arbiter comes first.
- **The bots' side is an instruction to a model.** The helper enforces the parties, the limits and the format.
  Whether a way out stays within the spec, or an owner-only rule applies, is the arbiter's judgement: a wrong
  one shows in review, and in the release question.
- **Naming other criteria would present an old point as new.** The limit of two per topic, which no
  criterion number changes, still holds.
- **A trusted author who deletes a request and its decision** removes them from the count. Only the owner,
  the repo's trusted members and the squad's own account can.
- **On a repo where `self-change` covers most of the code**, as a kit's, most disputes still go to the owner.
- **Turning the option off** while a topic waits at `factory:gate`: today's instructions do not know the
  request, and the release question no longer lists past decisions. The docs tell the owner to let disputes
  under way end first.
- **The size is close to the squad's aim** of 500 lines, and #114 came out larger than its own estimate.
- No other rule applies: **open-questions** (none), **user-data** (no format of users' data changes),
  **new-dependency** (none), **large-diff** (under the limit, tests left out), **untrusted-instructions** (the
  issue is the owner's and gives agents no order).

## Open questions

None.
