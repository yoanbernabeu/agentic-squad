# Spec #114: the owner decides on the spec, not on the brief (opt-in)

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/114, size L, not split
([opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/114#issuecomment-8039038544)).
Yoan's answer is a [Go with option A](https://github.com/yoanbernabeu/agentic-squad/issues/114#issuecomment-8039211822):
a topic is the owner's when the owner is its author and it carries no "opened by a bot" mark. The
`owner:topic` label is not required.

How it works today (checked on `origin/main` at `2163df7`, v0.34.1):

- po's step 5 (`squad/bots/po/SOUL.md`) asks for a product Go on every topic. The one exception is
  `skip_for_owner_topics` (#54, `squad/bots/po/OWNER_TOPICS.md`), which skips the question and moves
  it nowhere.
- After spec-review, the gatekeeper asks only when a `spec`, `process` or `size` rule applies.
  Otherwise the spec goes to tests and the owner never sees it. Its No-go (Input 2) already closes the
  issue and the PR.
- The forge helper opens issues in two places: `issue-create` (discovery, and any bot through
  `COMMON.md`) and `issue-split`, whose pieces already carry a `<!-- factory:part parent=... -->` line.
  Neither says "a bot opened this", and with the owner's token the forge shows the owner as author.
- `issue-body` (discovery, step 5) replaces the whole body, so a mark kept there can be lost.
- `issue-owner-topic` already compares the author with the owner of the repo on both forges, and fails
  closed. Its label check comes after.

### Decisions

- **The option is `decide_on_spec: true`, on the rule `product-go-no-go`**, next to
  `skip_for_owner_topics`, and read by the same code with the same checks.
- **The mark is a line of the issue's body**, `<!-- factory:opened-by-bot -->`, written by the helper.
  Not a label: `gh issue create` fails on a label the repo does not have, and `issue-split` takes any
  `factory:` label on a piece as "already labelled".
- **The mark is always written, option on or off.** The helper does not read the policy.
- **Issues opened before the mark existed never count as the owner's.** The render records when the
  option was turned on, and only an issue opened after that can count. The option and the mark ship in
  the same version, so from that time on every issue the helper opens is marked. The cost is one small
  file and one comparison.
- **A Go is tied to the spec file's git blob**, the hash of its exact text.

## User story

As the owner of a squad, I want to take the product decision once, with the reviewed spec in front of
me, so that I answer two questions on a normal topic and no code is written from a spec I was not
shown.

## Acceptance criteria

Below, "on" and "off" are the state of `decide_on_spec`; `forge` stands for
`<home>/bin/squad forge`; the "gate" is the gatekeeper's checkpoint after spec-review. Criteria on
instructions are checked on the rendered files.

1. **The option is read like `skip_for_owner_topics`, and off changes nothing.**
   - Given a policy whose `product-go-no-go` rule has `decide_on_spec` absent, `false` or null, or a
     policy with no such rule, when the squad is rendered, then the option is off, and every
     `bots/*/SOUL.md`, `FLOW.md`, `labels.yaml`, `automations.yaml` and `forge.json` is byte for byte
     the one of today, with `skip_for_owner_topics` on as well as off.
   - Given one of these policies, when the squad is rendered, then it stops before writing anything,
     with the message:
     - `decide_on_spec: 'yes'`:
       `render: policy.yaml: decide_on_spec must be true or false, got 'yes'` (the same for `1` and
       `[true]`, with the value given);
     - the key on the rule `release`: `render: policy.yaml: decide_on_spec is only allowed on the rule
       product-go-no-go, found on 'release' in 'always'` (one line);
     - `true` on one `product-go-no-go` rule and `false` or null on another: `render: policy.yaml:
       decide_on_spec is set both on and off on two product-go-no-go rules: keep one` (one line).
   - The two keys are independent: each may be on or off, whatever the other is. The messages of
     `skip_for_owner_topics` do not change.
   - The template policy names the key in a comment, `# decide_on_spec: true`, under the rule, after
     the `skip_for_owner_topics` comment. A squad rendered from the template has it off.

2. **On changes po, the gatekeeper and `FLOW.md`, and not the release Go.** Given the same profile
   and policy rendered off then on, when the two homes are compared, then among the files of
   criterion 1 only po's `SOUL.md`, the gatekeeper's `SOUL.md` and `FLOW.md` differ. In the
   gatekeeper's, the "After review" bullet and the sections "A release Go" and "The release Go, after
   review" are byte for byte the same. `FLOW.md` gains one rule that names `decide_on_spec` and says
   that the owner decides at the spec gate. No rendered file keeps an unfilled placeholder.

3. **The helper marks every issue a bot opens**, on GitHub and GitLab.
   - Given a body file, when `forge issue-create` runs, then the body sent is the file's text without
     its trailing newlines, an empty line, `<!-- factory:opened-by-bot -->` and a newline. With an
     empty file, it is the mark and a newline. The title, the labels, the output and the exit code of
     the forge's call are as today.
   - A text that already carries a mark (below) is sent as it is.
   - The caller's file is never changed. On GitHub, the text goes through a temporary file named
     `forge-split-*.md`, as the split verbs do, removed in every case.
   - Given a body file that cannot be read, when the verb runs, then it exits 1 with
     `forge: issue-create: cannot read <path>: <reason>` and calls nothing (GitLab's behaviour today,
     now GitHub's too).
   - **A body carries a mark** when it contains `factory:opened-by-bot` or `<!-- factory:part parent=`,
     anywhere: in a quote, a code block, or with CRLF line ends. `issue-split` does not change: its
     pieces, past ones included, are marked by their `factory:part` line.

4. **The mark survives the bots' edits.** Given an issue, when `forge issue-body` runs on it, then the
   helper first reads the current body (GitHub: `gh issue view <n> -R <repo> --json body`; GitLab:
   `GET` on the issue, its `description`), and:
   - the current body carries a mark and the new text does not: the mark is added to the new text as in
     criterion 3;
   - in every other case the new text is sent as today, so an owner's topic edited by discovery gets no
     mark;
   - the current body cannot be read (the call fails, no JSON, or no string or null body): exit 1, a
     line starting with `forge: issue-body: ` on stderr, and nothing is written. An unreadable body
     file does the same, with criterion 3's message, before any call.

5. **`forge issue-opened-by-owner -R <repo> <n>` says who opened a topic.** It only reads. It prints
   `yes` or `no` and exits 0, with the reason of a `no` on stderr, or prints nothing on stdout and exits
   1 when anything it needs is missing, unreadable or of an unexpected shape.
   - Given all of these, when it runs, then it prints `yes`:
     - the repo belongs to a person (GitHub: `owner.type` is `User`; GitLab: `namespace.kind` is
       `user`);
     - the issue is open and is not a pull request;
     - its author is that person (GitHub: `user.login` equals `owner.login` exactly and `user.type` is
       `User`; GitLab: the author's `id` and `username` both equal the owner's);
     - on GitHub, `performed_via_github_app` of the issue is absent or null;
     - its body (null counts as empty) carries no mark;
     - its `created_at` is strictly later than the time in `<home>/decide-on-spec-since`
       (criterion 6), compared as times, with GitLab's fractions and offsets.
   - Given one of them does not hold, when it runs, then it prints `no`. So `no` for: an organisation's
     or a group's repo, a dedicated bot account as author, a member, a stranger, discovery's
     opportunities, a piece of a split topic, an issue opened before the option was turned on.
   - Given `decide-on-spec-since` missing or not in its format, when it runs, then it exits 1 with
     `forge: issue-opened-by-owner: <path> cannot be read: render the squad again (render.sh)`, before
     any call.
   - It never reads labels: `owner:topic` changes nothing in its answer. `issue-owner-topic` keeps its
     calls, outputs and exit codes.

6. **The render records when the option was turned on.** Given the option on, when the squad is
   rendered, then `<home>/decide-on-spec-since` holds one line, the current UTC time as
   `YYYY-MM-DDTHH:MM:SSZ`, written after `<home>/bin/squad` is in place. Given a file already in that
   format, a later render leaves it as it is; any other content is replaced by the current time. Given
   the option off, the render removes the file if there is one.

7. **On, po sends the owner's topic to spec without a question.** Given a topic for which all of these
   hold, when po has posted its brief, then it hands over with
   `forge issue-labels -R <repo> <n> --remove factory:intake,factory:in-progress --add factory:ready-for-spec`
   (with `factory:blocked` also removed on the path of "Before step 1" case 4), and with no "Needs a
   human", no `factory:needs-human` and no question in Orca:
   - `forge issue-opened-by-owner -R <repo> <n>` exited 0 and printed exactly `yes`;
   - the size is S, M, or `L, not split: <reason>`;
   - the recommendation is Go, and the brief has no question for the owner;
   - no other rule applies, in the meaning `OWNER_TOPICS.md` gives it today;
   - po has not already asked the owner for a decision on this topic at intake.

   The brief then ends with these two lines:
   ```
   > **Decision:** asked with the spec: <owner> opened this topic; size <size>, recommendation Go, no question and no other rule applied, so <owner> decides at the spec gate (`decide_on_spec`).
   > To say No-go before that, add `factory:needs-human` and `human:no-go` to this issue; the gatekeeper closes it as not planned.
   ```
   No sentence of po's instructions then says that a large topic is always asked at intake.

8. **On, po still asks at intake in every other case**, with step 5 as today: a No-go recommendation, a
   question, a split plan, another rule, `no`, a failed check or any other output, or a topic already
   asked about. "Needs a human" says in **Context** which condition kept the question at intake. The rule
   `untrusted-instructions`, when the policy has it, is judged first, on reading the issue: when it
   applies, po posts only its brief and the question, which names it, and the topic does not reach
   `factory:ready-for-spec` (no branch, no spec, no PR) without the owner's Go. po decides who opened the
   topic only from the helper, never from `issue-view` or a label, and never writes, removes or edits a
   mark.

9. **On, the gate always asks, in one question.** Given an approved spec, when the gatekeeper takes
   the topic at the gate, then it posts one "Needs a human" and asks the same thing in Orca, whether or
   not another rule applies, unless criterion 10 says that a Go still covers this spec. The rendered
   instructions no longer say that a topic with no rule goes straight to `factory:ready-for-tests`. The
   comment is:
   ```
   ### 🛡️ Needs a human
   **Rule:** product-go-no-go[, <every other rule that applies>]  ·  **Question:** Go on #<n> as its spec says? <the problem, in one sentence>
   **What changes:** <1 to 3 lines>
   **Out of scope:** <one line, or "nothing listed">
   **Size:** <the brief's size, when there is a brief>, <the spec's estimate of changed lines, or "no estimate">
   **Context:** <link to the spec>, <one line for each other rule>
   **Existing checks changed:** <as today, only when the section is not `None`>
   **If `human:go`:** the tests are written from this spec  ·  **If `human:no-go`:** the topic and its PR are closed as not planned
   <!-- factory:next=factory:ready-for-tests -->
   <!-- factory:spec-ask blob=<B> -->
   ```
   "Always" is literal, and the instructions name these cases: the owner already gave a Go at intake; the
   topic is a piece of a split topic, covered by the Go on its plan; the topic carries `owner:topic`; the
   topic never went through intake. The general rule "a rule a Go already covered is not asked again" does
   not apply to `product-go-no-go` here. It still applies to the other rules, which are then named in
   **Context** as already decided.

   `B` is the spec file's git blob: `H` is the PR branch's head, read with `ls-remote` as at the release
   checkpoint; then `git -C <clone> fetch origin refs/heads/<branch>` and
   `git -C <clone> ls-tree <H> -- <specs>`; `B` is the third field of the only line whose file name starts
   with `<n>-`. When a command fails, when no line or several match, or when the field is not 40
   lowercase hexadecimal characters, `B` cannot be determined: the gatekeeper asks without the
   `factory:spec-ask` line and says so in **Context**.

10. **On, the answer holds for the exact spec the question showed.**
    - Given a `human:go` on a question with `blob=<A>`, when the gatekeeper relays it, then it reads `B`
      again. `B` equals `A`: the topic goes to `factory:ready-for-tests`, and the relay comment ends with
      `<!-- factory:spec-go blob=<A> -->`. `B` differs or cannot be determined: the topic goes to
      `factory:gate` instead, with no `factory:spec-go` line and a relay comment that says why, and the
      gate asks again.
    - Given a `human:go` on a gate question without a `factory:spec-ask` line, then the topic goes to
      `factory:ready-for-tests`, with no `factory:spec-go` line.
    - Given a `human:no-go` there, then the issue is closed as not planned and its PR is closed, by
      Input 2's No-go, unchanged.
    - Given a topic that comes back to the gate, then the earlier Go covers it **only when all** of these
      hold: `B` can be determined; the latest `factory:spec-go` line in a trusted comment has `blob=<B>`;
      no later trusted comment relays a No-go; every rule that applies now was named in the question that
      Go answered. The gatekeeper then comments `### 🛡️ gatekeeper — Spec Go holds` with a link to that Go
      and hands over to `factory:ready-for-tests`.
    - In every other case it asks again with criterion 9's question. When there was an earlier
      `factory:spec-go`, **Context** links it and says what changed since: the spec's text, or the new
      rule. One changed character in the spec is enough.

11. **The two options combine, and the docs say how.** Given both options on, when po has posted a brief,
    then it runs `issue-opened-by-owner` first; when criterion 7 does not hold, it applies the
    `skip_for_owner_topics` path as today (`owner:topic` checked by `issue-owner-topic`, sizes S and M),
    and that path's **Decision** line also says that the owner decides at the spec gate. The gate asks in
    both cases. `docs/configuration.md` holds this table, with the exact key names:

    | `skip_for_owner_topics` | `decide_on_spec` | At intake | At the spec gate |
    |---|---|---|---|
    | off | off | always asked | asked when a rule applies |
    | on | off | not asked for your S and M topics labelled `owner:topic` | asked when a rule applies |
    | off | on | not asked for the topics you opened yourself | always asked |
    | on | on | not asked for either kind | always asked |

    `docs/bots/po.md` and `docs/bots/gatekeeper.md` describe their side, and `docs/how-it-works.md`
    names the option where it says when the owner is asked. The docs also say: how a topic is recognised;
    that a topic opened before the option was turned on, or by a bot at the owner's request, is asked
    about at intake; that on an organisation's or group's repo every topic is asked at both places, so the
    option brings nothing there; what to do before turning it off (see Risks). `CHANGELOG.md` has an
    entry under `[Unreleased]`.

## Out of scope

- Turning the option on in this repo, and any change to `.github/` or the root `.factory/`.
- The release Go, the other policy rules, arbitration between bots (#115), protected paths (#116).
- Marking PRs or comments, or marking past issues.
- Recognising an owner on a repo that belongs to an organisation or a group.
- `issue-create --label owner:topic`, which the helper accepts today (contract case "usage: accepted:
  issue-create --label owner:topic") although `issue-labels` refuses it.
- Checking again, after the gate, that nobody changed the spec by hand.

## Existing checks changed

- `internal/forge/forgetest/testdata/contract/issue-create.json`, every case that reaches the forge, on
  both forges ("happy", its `call-1-*` cases, "passes gh through", "no --label"; table recorded by #59):
  the body sent ends with the mark, and GitHub's `--body-file` is the temporary file. GitHub's
  "no --label" also needs a body file that exists (criterion 3).
- `internal/forge/forgetest/testdata/contract/issue-body.json`, every case that reaches the forge, on
  both forges ("happy", its `call-1-*` cases, "passes gh through"; #59): the current body is read first,
  so there is one more call, and a failure of the first call now exits 1 with nothing written. GitLab's
  two unreadable-file cases do not change (criterion 4).
- `internal/forge/forgetest/testdata/contract/_usage.json`, "usage: accepted: issue-create --label
  owner:topic" for GitHub (#59): its `b.md` does not exist, so the helper stops before `gh`, as the
  GitLab case already does (criterion 3).
- `internal/cli/contract_test.go`, `TestGitLabWriteBody` (#59): the description sent ends with the mark
  (criterion 3).
- `internal/forge/args_test.go`, `TestEveryVerbIsListed` (#59, last changed by #108): 34 verbs become 35
  (criterion 5).
- `internal/guard/testdata/pinned.sha256`, the `templates/.factory/policy.yaml` line, read by
  `TestRuleMergeGuardAndThePoliciesArePinned` (#77): the template gains the commented key (criterion 1).
  The owner reads this change. The other lines do not change.

No other check changes. In particular `internal/render/testdata/golden/`, the frozen copies
`before-108` and `before-110`, `internal/guardrails/`, `issue-owner-topic.json` and `issue-split.json`
stay as they are: they all describe the option off, or verbs that do not change.

## Technical impact

- `internal/render/render.go`, `profile.go` (dev): `ownerTopics` serves both keys; the texts added when
  the option is on; `decide-on-spec-since`.
- `squad/bots/po/`, `squad/bots/gatekeeper/` (dev): one new file each, read only when the option is on,
  as `OWNER_TOPICS.md` is, and placeholders in the two `SOUL.md` that render today's text when it is off.
  `squad/FLOW.md`: one placeholder. No two braces in a row in the new texts, except placeholders.
- `internal/forge/args.go`, `internal/forge/github/`, `internal/forge/gitlab/` (dev): the mark, shared by
  both adapters; `issue-create`, `issue-body`; `issue-opened-by-owner`, which shares the owner and author
  part of `issue-owner-topic`.
- `templates/.factory/policy.yaml`, `docs/`, `CHANGELOG.md` (dev).
- `squad/bots/COMMON.md`, `squad/labels.yaml`, `squad/automations.yaml` and discovery's instructions do
  not change.
- Stored data: a comment line in the body of issues opened by bots, two comment markers
  (`factory:spec-ask`, `factory:spec-go`), one file in the squad's home. Nothing existing is converted.
- Dependencies: none.
- Squads already installed: "update" brings the marks. Nothing else changes until the owner adds the key
  and syncs.
- Estimated size outside the tests lane: about 430 lines added, 40 removed.

## Risks

- **product-go-no-go**: not waived. On, it is asked at the gate, on every topic, with the spec.
- **self-change**: applies, `squad/` and `templates/` change. A human reads the diff.
- **security**: applies, this decides which topics reach a bot that writes a spec without a human answer.
  Every doubt leads back to a question, and no code is written before the gate's Go.
- **release**: applies as usual, and its Go does not change.
- **Accepted limit of option A.** A bot that opens an issue outside the helper, against its
  instructions, with the owner's token, leaves no mark: the topic passes intake. The owner is still asked
  at the gate. A dedicated bot account closes this gap, since the author is then the bot.
- **Who can remove a mark:** anyone who can edit the issue's body: the owner, the repo's collaborators
  with that right, and a bot that edits outside the helper. A topic whose author is the owner then passes
  intake, and the gate still asks. On an issue with another author, removing it changes nothing. Adding a
  mark only brings the question back to intake.
- **Issues opened before the option was turned on** are asked about at intake, once each, even the
  owner's. Two cases still let an unmarked bot issue through intake, not through the gate: the kit is
  rolled back to a version without marks, then updated again with the option on; or another squad,
  not updated, works on the same repo. A server clock that runs late has the same effect for that delay.
- **Turning the option off** while a topic is between intake and the gate: the gatekeeper goes back to
  today's instructions, and that topic could reach tests with no product Go. Off must render today's
  instructions, so they cannot catch it. The docs tell the owner to let these topics pass the gate first.
- **A spec changed by hand on the branch after its Go** and that does not come back to the gate is not
  noticed there, as today.
- A No-go at the gate wastes a spec. The owner accepted this cost with the Go.
- The bots' side is an instruction to a model: the tests check the rendered text and the helper, not a
  live run.
- No other rule applies: **open-questions** (none), **user-data** (no format of users' data changes),
  **new-dependency** (none), **large-diff** (under the limit, tests left out),
  **untrusted-instructions** (the issue is the owner's and gives agents no order).

## Open questions

None.
