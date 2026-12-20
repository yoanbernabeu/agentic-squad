# Spec #54: opt-in auto-Go for topics the owner labels as their own

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/54. Human decision: **Go**, given by
Yoan in Orca, relayed by po and applied by the gatekeeper. Yoan's answers bind this spec and
override the po brief where they differ:

- The setting is **opt-in, off by default**. A squad that does not opt in keeps today's
  behaviour exactly: its rendered instructions do not change.
- The setting lives in **`policy.yaml`**, as an exception to the `product-go-no-go` rule.
- A topic proves it is the owner's by an **explicit act of the owner: a label the owner adds
  themselves**. Authorship alone never counts (the bots post with the owner's token, and
  discovery's opportunities show the owner as author). Members and collaborators never count.
- With the setting on and the label present, po still posts its brief, then hands over to
  `factory:ready-for-spec` with no "Needs a human", only if the size is S or M, its
  recommendation is Go, the brief has no question for the owner, and no other policy rule
  applies (for example `untrusted-instructions`). Otherwise po escalates as today. The brief
  says why the decision was skipped. The owner can still say No-go afterwards, before the spec
  is approved.
- It works on any forge behind `forge.py` (GitLab comes with #45): the check is a
  deterministic `forge.py` verb that fails closed, never a bot reading author fields itself.

Today every topic stops at intake: `squad/bots/po/SOUL.md` step 5 always posts a "Needs a
human" (rule `product-go-no-go`) and adds `factory:needs-human`. On this repo nearly every
decision was a Go on a topic the owner had opened themselves.

How the code works today (checked on `origin/main` at `6afaf95`):

- `squad/render.py` reads `.factory/policy.yaml` (or `templates/.factory/policy.yaml` when the
  project has none), fills its placeholders, checks that it still parses (`yaml.safe_load`) and
  writes it to `<out>/policy.yaml`. It never reads any rule's fields: the policy only reaches the
  bots as that file. The SOULs are rendered from `squad/bots/<role>/SOUL.md` plus
  `squad/bots/COMMON.md` (every role but the foreman), with `fill()`, which fails on an unknown
  `{{placeholder}}`. The bots are written to `<out>/bots/` **before** the policy is read.
- `squad/bots/po/SOUL.md` step 5: "Ask for the decision (rule `product-go-no-go`): a "Needs a
  human" comment with `<!-- factory:next=factory:ready-for-spec -->`, then remove
  `factory:intake` and `factory:in-progress` and add `factory:needs-human`."
- `squad/bots/COMMON.md`, "What you may do": bots add and remove only `factory:*` and
  `{{support_label}}:*` labels; "What you never do": add `human:go` / `human:no-go` on their own
  initiative (one exception: relaying an answer given in Orca), edit the policy or the protected
  paths, or waive a policy rule.
- `squad/forge.py`: verbs are checked by `parse()` (`VERBS` table) and mapped to one argv by the
  `GitHub` backend (`BACKENDS = {"github": GitHub}`). `issue-labels --add/--remove` and
  `issue-claim --lock` are the only verbs that add a label to an issue. `comments` and
  `issue-deps` run helper scripts (`comments.py`, `deps.py`) that `render.py` copies into the
  squad home. Exit codes: 2 usage error (nothing called), 3 config error, otherwise the forge
  command's own code.
- `squad/comments.py` trusts `author_association` `OWNER`, `MEMBER`, `COLLABORATOR`: a
  GitHub-only field, and one that a bot using the owner's token also gets (`OWNER`).
- Issues are opened by bots with `gh` directly (`forge.py` has no verb for it, COMMON.md
  "The ground"): discovery's opportunities do so with the squad's token.
- `templates/.github/ISSUE_TEMPLATE/new-topic.yml` applies `factory:intake`; no template applies
  any other `factory:` or owner label.
- The gatekeeper relays decisions only on issues labelled `factory:needs-human` **and**
  `human:go` or `human:no-go` (`squad/automations.yaml` "Relay human decisions", gatekeeper
  SOUL "Input 2"). On `human:no-go` it closes the issue as not planned, closes the linked PR and
  the topic's feedback issues.

What the po brief got wrong or left out:

- **A `human:no-go` alone is not picked up after an auto-Go.** The relay needs
  `factory:needs-human` too, and a topic po handed to `factory:ready-for-spec` does not carry
  it. Changing the relay is out of scope, so the way to say No-go afterwards is to add
  **both** `factory:needs-human` and `human:no-go`: the gatekeeper's existing relay then closes
  the topic and its PR, unchanged (criterion 13). The brief tells the owner so.
- **`untrusted-instructions` and `self-change` are not in the default policy.** They are in
  this repo's `.factory/policy.yaml` only; `templates/.factory/policy.yaml` has
  `product-go-no-go` and `release` under `always`. So "no other policy rule applies" means the
  rules of the squad's own rendered `policy.yaml`, whatever they are (criterion 10).
- The brief put the setting "in `.factory/`" and its scope listed "the `product-go-no-go` rule
  wording": per the decision, the setting is a key **on** that rule in `policy.yaml`; the rule's
  `when` and `why` are not reworded.
- The label check cannot be done by `issue-view`: it gives the author's login but neither the
  repo owner nor who added a label. This spec adds one read-only verb, `issue-owner-topic`.

**What can be guaranteed, and what cannot.** On GitHub, the forge records who added a label
(the `labeled` event's `actor`). With a dedicated bot account (#26), a label added by a bot
shows the bot's login, so the check tells the owner's act apart from a bot's for certain. With
the owner's token, a label added by a bot also shows the owner's login: no forge read can tell
them apart. This spec therefore guarantees, deterministically:

1. the label name `owner:topic` is reserved: `forge.py` refuses to add it, in any letter case
   (`issue-labels --add`, `issue-claim --lock`), on every squad, with the setting on or off;
   `gh` and GitHub match a label name to the repo's labels ignoring case, so `Owner:Topic`
   would add the same label;
2. no instruction of any bot, and no issue template of the kit, adds it, and the only verbs the
   bots are told to use for labels go through `forge.py`;
3. the check reads the forge's own record of who last added the label, and answers `yes` only
   when that actor is the repo's owner account, a person (not an app or a bot account), on an
   open issue that the owner also authored and that still carries the label; anything else,
   any forge error or any unknown field answers "not proven" (fails closed).

What is left is a bot with the owner's token adding `owner:topic` **outside** `forge.py` (a raw
`gh` call, or `gh issue create --label`), against its instructions. That is named under Risks.

## User story

As the owner of a squad, I want to mark a topic I opened as mine with a label, and let po send
it straight to spec when it is small, recommended and clear, so that I stop being asked for a
Go on topics I had already decided I want, while every other topic still waits for my decision.

## Acceptance criteria

Terms used below:

- **The key** is `skip_for_owner_topics`, a field of the rule whose `id` is `product-go-no-go`
  in `.factory/policy.yaml`. **On** means its value, as `yaml.safe_load` reads it, is the boolean
  `true`. **Off** means the key is absent, `false` or `null`.
- **Where the key is looked for** (the policy is owner-edited, so any shape must be handled):
  in the filled policy as `yaml.safe_load` reads it, on every item that is a mapping, of every
  top-level section whose value is a list. Anything else is skipped without error: a document
  that is not a mapping (an empty file reads as `None`), a section whose value is not a list, an
  item that is not a mapping. An item is a `product-go-no-go` item when its `id` is exactly the
  string `product-go-no-go`, in whatever section. The key is **on** when at least one
  `product-go-no-go` item carries it with `true` and none carries it with `false` or `null`;
  it is **off** in every other valid case: no `product-go-no-go` item, no item carrying the key,
  or every item carrying it with `false` or `null`. `product-go-no-go` items without the key are
  ignored for this. The refusals are those of criterion 3: an invalid value, the key on another
  rule, or two `product-go-no-go` items carrying it, one with `true` and one with `false` or
  `null`. Several items carrying the same value (`true` twice) give that value. Render never
  ends in a traceback on a policy that renders today.
- **The label** is `owner:topic`.
- **R** is `o/r`; **the home** is a folder holding copies of `squad/forge.py`,
  `squad/comments.py`, `squad/deps.py` and `squad/owner.py` and a GitHub `forge.json`, as in
  `tests/forge_helper.sh` and `tests/topic_deps.sh`.
- **The fake gh** is a `gh` first in `PATH` that logs its argv, prints a fixture chosen by the
  endpoint, and exits with a fixture exit code (and stderr); no network.
- **Rendered** means rendered by `squad/render.py` from a copy of the example profile
  (`examples/la-douloureuse`) whose `.factory/policy.yaml` is edited per case.
- **Whitespace collapsed**: runs of spaces and newlines replaced by one space before matching.
- **The rendered instructions and config** are, in a render's `<out>`: every file under
  `<out>/bots/`, and `labels.yaml`, `automations.yaml` and `FLOW.md`. They leave out the other
  files `render.py` writes: `policy.yaml`, `project.yaml` and `forge.json` (copies of the
  profile), and the helpers `forge.py`, `comments.py`, `deps.py` and `owner.py`, copied as is
  into every home whatever the key (so `forge.py` and `owner.py` name `owner:topic` and
  `issue-owner-topic` on every render, off included).
- Every criterion runs in `tests/test.sh` or a file it sources (expected:
  `tests/owner_topic.sh`). Every check name starts with `#54 ACn`. Criteria on bot behaviour are
  checked on the rendered files, like #31, #33 and #36 do.

### The setting

1. **Off renders exactly as before.** Given the example profile rendered nine times: its policy
   as shipped (no key), with `skip_for_owner_topics: false` on `product-go-no-go`, with
   `skip_for_owner_topics: null`, with no `.factory/policy.yaml` at all (the template is
   used), and with these owner-edited shapes (see Terms, "Where the key is looked for"), one
   case each: an empty `.factory/policy.yaml` (zero bytes); the shipped policy with its `always`
   section removed; the shipped policy with the `product-go-no-go` rule removed; `always` whose
   value is a string (`always: "none"`) instead of a list; and an `always` list with one extra
   item that is a string (`- just a note`) besides the shipped rules,
   then each render exits 0 and its stderr holds no `Traceback`; every file under `<out>/bots/`,
   `<out>/labels.yaml`, `<out>/automations.yaml` and
   `<out>/FLOW.md` is byte-identical across the nine renders; in none of the nine renders do
   the rendered instructions and config (see Terms; not `policy.yaml` nor the helpers) hold the
   strings `owner:topic`, `issue-owner-topic` or `skip_for_owner_topics`; no rendered SOUL holds a `{{`; and the rendered po SOUL holds
   today's step 5 sentence, whitespace collapsed: "Ask for the decision (rule
   `product-go-no-go`): a "Needs a human" comment with
   `<!-- factory:next=factory:ready-for-spec -->`, then remove `factory:intake` and
   `factory:in-progress` and add `factory:needs-human`."

2. **On changes only po and the labels.** Given the example profile rendered with
   `skip_for_owner_topics: true` on `product-go-no-go`,
   then, compared with the render of criterion 1 (no key): every rendered SOUL but po's is
   byte-identical; `automations.yaml` and `FLOW.md` are byte-identical; `labels.yaml` differs
   only by the label of criterion 4; the po SOUL holds the section of criterion 9 and still
   holds the step 5 sentence of criterion 1 (the escalation path is kept).

3. **Invalid values are refused before anything is written.** Given the example policy with,
   one case each: `skip_for_owner_topics: "true"` (a quoted string), `skip_for_owner_topics: 1`,
   `skip_for_owner_topics: [true]`, `skip_for_owner_topics: maybe`, or
   `skip_for_owner_topics: true` on a rule other than `product-go-no-go` (for example
   `release`), or two items with `id: product-go-no-go` (the shipped one in `always`, a second
   one added to `always`) carrying `skip_for_owner_topics: true` and
   `skip_for_owner_topics: false`,
   when `render.py --project <copy> --out <empty dir>` runs,
   then it exits non-zero, stderr holds one line starting `render: ` that names `policy.yaml`
   and `skip_for_owner_topics`, and `<empty dir>` is still empty (the policy is checked before
   any file is written). With `--out` pointing at a home rendered earlier, that home's
   `bots/po/SOUL.md` is unchanged. (`yes`/`no`/`on`/`off` unquoted are read by
   `yaml.safe_load` as booleans and behave as `true`/`false`; the docs show only `true` and
   `false`.) Not refused: two `product-go-no-go` items both carrying
   `skip_for_owner_topics: true` render as on, byte-identical to the render of criterion 2.

### The label

4. **Created only when on.** Given the render of criterion 2,
   then the rendered `labels.yaml` holds, in addition to today's labels,
   `{ name: "owner:topic", color: "0052cc", description: "Added by the owner, by hand: my own topic (po may skip the Go)" }`,
   and `apply.sh` creates it like the others with the fake gh
   (`forge.py label-create -R <repo> owner:topic --color 0052cc --description ...`). Off, the
   rendered `labels.yaml` does not hold it (criterion 1).

5. **`forge.py` refuses to add it, on every squad.** Given the home and the fake gh, one case
   each:
   `forge.py issue-labels -R o/r 12 --add owner:topic`,
   `forge.py issue-labels -R o/r 12 --add factory:intake,owner:topic`,
   `forge.py issue-labels -R o/r 12 --remove factory:intake --add owner:topic`,
   `forge.py issue-claim -R o/r 12 --with factory:intake --lock owner:topic`,
   `forge.py issue-labels -R o/r 12 --add Owner:Topic`,
   `forge.py issue-labels -R o/r 12 --add factory:intake,OWNER:TOPIC`,
   `forge.py issue-claim -R o/r 12 --with factory:intake --lock Owner:Topic`,
   then each exits 2, stderr names `owner:topic` as reserved for the owner, and the fake gh
   logs no call. The match ignores letter case and nothing else: each name of `--add` (the
   value split on `,`, as `parse()` does today, with no trimming) and the value of `--lock` is
   refused when `name.casefold() == "owner:topic"`. A name with whitespace in or around it
   (`--add "factory:intake, owner:topic"`, `--lock " owner:topic"`) is already a usage error
   today (the existing label format check: exit 2, no gh call), so no trimmed form reaches gh.
   Not refused by this rule: `--add owner:topics` (a different name), and `--remove` in any
   case. Still allowed, with the fake gh logging the usual argv:
   `issue-labels -R o/r 12 --add owner:topics`,
   `issue-labels -R o/r 12 --remove owner:topic`,
   `issue-labels -R o/r 12 --remove Owner:Topic` and
   `label-create -R o/r owner:topic --color 0052cc --description x`. The refusal does not
   depend on the setting (`forge.py` does not read the policy). The read-only check of
   criterion 6 stays exact and case-sensitive (6.4, 6.5).

### The `issue-owner-topic` verb

6. **Verb, calls and output.** Given the home and the fake gh,
   when `python3 <home>/forge.py issue-owner-topic -R o/r 12` runs,
   then it runs `python3 <home>/owner.py -R o/r 12` as an argv (no shell), which calls, in this
   order and only these: `gh api repos/o/r`, `gh api repos/o/r/issues/12`,
   `gh api --paginate repos/o/r/issues/12/events`. The grammar is the one of every verb (`-R`
   then `<n>` matching `[1-9][0-9]*`); a bad repo or number exits 2 and calls nothing.
   It exits 0 and prints exactly `yes` (one line) when **all** of these hold, and exits 0 and
   prints exactly `no` (one line) otherwise, with one line `owner.py: <reason>` on stderr naming
   the first condition that failed:
   1. the repo's `owner.type` is `User` (an organisation-owned repo has no single owner: `no`);
   2. the issue object has no `pull_request` key and its `state` is `open`;
   3. the issue's `user.login` equals the repo's `owner.login`, and `user.type` is `User`;
   4. one of the issue's `labels[].name` is exactly `owner:topic`;
   5. among the events (all pages, in the order the forge returns them) whose `event` is
      `labeled` and whose `label.name` is exactly `owner:topic`, the **last** one exists, its
      `actor.login` equals the repo's `owner.login`, its `actor.type` is `User`, and its
      `performed_via_github_app` is absent or `null`.
   Logins are compared exactly, as the forge returns them.

7. **Decision table.** Given repo owner `alice` (`type: User`) unless said otherwise, and issue
   #12 open, authored by `alice`, carrying `owner:topic`,
   then the output is:

   | Case | Output |
   |---|---|
   | last `labeled` `owner:topic` event by `alice` (`User`, no app) | `yes` |
   | the same, after an earlier `labeled` by `squad-bot` and an `unlabeled` by `alice` | `yes` |
   | last `labeled` `owner:topic` event by `squad-bot` (`User`, a collaborator bot account), an earlier one by `alice` | `no` |
   | last `labeled` event by `alice` with `performed_via_github_app` set | `no` |
   | last `labeled` event by `github-actions[bot]` (`type: Bot`) | `no` |
   | last `labeled` event by `bob` (`User`, a `MEMBER` or `COLLABORATOR`) | `no` |
   | label applied by `alice`, then removed: no `owner:topic` in `labels` | `no` |
   | `owner:topic` in `labels` but no `labeled` event for it in any page | `no` |
   | events only for other labels (`factory:intake` by `alice`) | `no` |
   | a label named `Owner:Topic` or `owner:topics` added by `alice`, no `owner:topic` | `no` |
   | issue authored by `bob` (`COLLABORATOR`), label added by `alice` | `no` |
   | issue authored by `alice` but closed | `no` |
   | #12 is a pull request (`pull_request` key present) | `no` |
   | repo owner `acme` with `type: Organization`, everything else by `acme`'s members | `no` |
   | the `labeled` event is on page 2 of the events, by `alice` | `yes` |

8. **Failure: fails closed.** Given the fake gh exits non-zero on any of the three calls
   (including `(HTTP 404)`), or prints invalid JSON, JSON of the wrong shape (an array for the
   repo or the issue, an object for the events, an `owner` or `actor` that is not an object), or
   a required field missing or not a string (`owner.login`, `owner.type`, `user.login`,
   `user.type`, `state`, `labels[].name`, `actor.login`, `actor.type` of the event read in
   criterion 6.5),
   then `issue-owner-topic` exits 1, prints nothing on stdout and one line starting `owner.py:`
   on stderr, never a traceback. No input makes it print `yes` unless criterion 6 holds: the
   check asserts that stdout is never `yes` in every failure case. No call other than the three
   of criterion 6 is ever made (no write: no `issue edit`, no `--method`/`-X` other than GET,
   no `-f`/`-F` field).

### po

9. **po's section, on.** Given the rendered po SOUL with the key on,
   then it holds a section (inserted before step 5's escalation applies; criterion 2 keeps step
   5's sentence) that says, whitespace collapsed:
   - the policy's `product-go-no-go` rule has `skip_for_owner_topics: true`: this is the
     policy's own exception, set by {{owner}} (the rendered owner name), not a waiver;
   - after posting the brief (steps 1 to 4, unchanged), and only then, run
     `python3 <squad home>/forge.py issue-owner-topic -R <repo> <n>`;
   - hand over without asking **only when all** hold: the verb exited 0 and printed exactly
     `yes`; the brief's **Size** is S or M; the recommendation is Go; the brief has no question
     for {{owner}}; and no other rule of `<squad home>/policy.yaml` applies at intake
     (criterion 10);
   - then the handover is one command,
     `python3 <squad home>/forge.py issue-labels -R <repo> <n> --remove factory:intake,factory:in-progress --add factory:ready-for-spec`,
     with no "Needs a human" comment, no `factory:needs-human`, and no "Needs you" in Orca;
   - on the path of "Before step 1" case 4 (po added `factory:blocked`, then the second
     `issue-deps` call showed no open dependency), the handover is still one command and also
     removes `factory:blocked`:
     `python3 <squad home>/forge.py issue-labels -R <repo> <n> --remove factory:intake,factory:in-progress,factory:blocked --add factory:ready-for-spec`
     (otherwise spec's precheck skips a topic that still carries `factory:blocked` and it
     stalls); when that path escalates instead, case 4's own command applies, unchanged;
   - in every other case (the verb printed `no`, failed, or printed anything else; size L; a
     No-go; any question; any other rule) go on with step 5 as today;
   - never add, remove or ask anyone to add `owner:topic`; never read who opened the issue or
     who added a label in any other way (no `issue-view` author, no events, no web page) to
     decide this.
   The check asserts the order: the `issue-owner-topic` command comes after the brief steps and
   before the `--add factory:ready-for-spec` command, the five conditions are all named
   (`yes`, `S or M`, `Go`, `no question`, `other rule`), and both handover commands above are
   present verbatim, whitespace collapsed (the one with `factory:blocked` named with case 4).

10. **Which other rules count.** Given the same rendered po SOUL,
    then it says that "another rule applies" means any rule of the rendered `policy.yaml`, other
    than `product-go-no-go`, whose `when` can be judged on the issue at intake (for example
    `untrusted-instructions`, when the squad's policy has it, or a rule the owner added about
    topics), and that rules about a spec, a PR, a diff, CI or a release (`self-change`,
    `release`, `spec`, `process` and `size` sections) are applied later by their bots as today
    and do not stop the handover. When in doubt, po escalates.

11. **The brief says why.** Given the same rendered po SOUL,
    then, on the handover path, the brief (the same comment, or one edit of it before the
    handover) ends with a line starting `**Decision:** skipped` that names the label `owner:topic`,
    the size, the Go recommendation, and says no question and no other rule applied; and a line
    telling {{owner}} how to stop it: "To say No-go, add `factory:needs-human` and
    `human:no-go` to this issue; the gatekeeper closes it as not planned." On the escalation
    path with the key on and the verb printing `yes` (size L, No-go, questions or another rule),
    the "Needs a human" **Context** names which condition kept the decision with {{owner}}.

12. **Decision table, end to end.** Given a `decide` function written in the test from
    criterion 9's rules (inputs: key on/off, verb exit code and stdout, size, recommendation,
    number of questions, another rule applies yes/no, reached through "Before step 1" case 4
    yes/no; output: `skip` or `ask`, and on `skip` the labels removed), and the fake gh
    for the verb's stdout,
    then:
    - key off, everything else favourable → `ask`;
    - key on, `yes`, S, Go, 0 questions, no rule → `skip`, removing
      `factory:intake,factory:in-progress`; the same with M → `skip`;
    - key on, `yes`, M, Go, 0 questions, no rule, through case 4 → `skip`, removing
      `factory:intake,factory:in-progress,factory:blocked` in the same command;
    - key on, `yes`, L, through case 4 → `ask`, with case 4's own command (`factory:blocked`
      removed, `factory:needs-human` added);
    - key on, `yes`, L → `ask`;
    - key on, `yes`, M, No-go → `ask`;
    - key on, `yes`, M, Go, 1 question → `ask`;
    - key on, `yes`, M, Go, 0 questions, `untrusted-instructions` applies → `ask`;
    - key on, `no` (label added by a bot account, by a collaborator, or removed; issue by a
      collaborator; org-owned repo) → `ask`;
    - key on, exit 1 (forge error) → `ask`;
    - key on, exit 0 with stdout `yes\n` followed by anything else, or `YES` → `ask`.
    And the rendered po SOUL holds these cases' rules (a grammar check on the text, like #36
    criterion 16).

### Saying No-go afterwards, and the rest of the flow

13. **No-go after an auto-Go uses today's relay.** Given the rendered gatekeeper SOUL and
    `automations.yaml` with the key on,
    then both are byte-identical to the render with the key off (criterion 2), and the relay
    precheck (`issue-count ... --with factory:needs-human --any human:go,human:no-go`) and the
    gatekeeper's `issue-claim --with factory:needs-human --any human:go,human:no-go` match a
    topic labelled `factory:ready-for-spec`, `factory:needs-human` and `human:no-go` (checked with
    the fake gh: the claim's free test of `forge.py` accepts it), so the owner's No-go of
    criterion 11 is relayed and the topic closed as not planned, as for any No-go.

14. **No template or bot adds the label.** Given the kit,
    then no file under `templates/.github/` or `.github/ISSUE_TEMPLATE/` names `owner:topic`
    (ignoring case); and
    in the render of criterion 2, none of the rendered instructions and config (see Terms: the
    files under `<out>/bots/`, `labels.yaml`, `automations.yaml`, `FLOW.md`; not `policy.yaml`,
    `project.yaml`, `forge.json` nor the helpers `forge.py`, `owner.py`, `comments.py`,
    `deps.py`, whose usage text names the reserved label) matches the extended regex
    `(--add|--add-label|--label|--lock)[ =]+[^ ]*owner:topic`, ignoring case (`grep -Ei`), as
    `forge.py` and the forge do (`--remove owner:topic` is not
    used either); `owner:topic` appears in no rendered SOUL other than po's.

### Docs

15. **Docs.** Given the docs,
    then `docs/bots/po.md` "Asks you" says: always, unless `skip_for_owner_topics` is on and the
    topic carries `owner:topic` added by you (size S or M, Go, no question, no other rule); and a
    section explains how to opt in (the key on `product-go-no-go` in `.factory/policy.yaml`,
    then re-render with the squad's update), how to mark a topic (add `owner:topic` by hand,
    as yourself, on an issue you opened), that issues opened by bots, members or collaborators
    never count, that on an organisation-owned repo the check always says `no`, how to say No-go
    afterwards (criterion 11), and that a dedicated bot account (#26) makes the check certain
    while the owner's token relies on the bots not adding the label (Risks).
    `docs/configuration.md` "The policy" mentions the key with a one-line example and links
    there; `templates/.factory/policy.yaml` holds the key as a comment only
    (`# skip_for_owner_topics: true`) under `product-go-no-go`, so the default stays off.
    The usage header of `squad/forge.py` lists
    `issue-owner-topic -R <repo> <n>` and says the label is reserved. `CHANGELOG.md` gets an
    entry.

## Out of scope

- Skipping any other human step: spec open questions, `self-change`, `release`, `spec-rounds`,
  or any rule other than `product-go-no-go`.
- Auto-Go for members or collaborators, or on an issue the owner did not author.
- Organisation-owned repos: the verb answers `no` (no single owner account); a way to name the
  owner's login there is not part of this spec.
- Changing how the gatekeeper relays decisions (a `human:no-go` alone, without
  `factory:needs-human`, is still not relayed; criterion 13 uses the existing relay).
- A GitLab backend for `forge.py` (#45). The verb's contract is forge-neutral (below); only the
  GitHub backend is written here.
- Telling a bot's label from the owner's when both use the owner's token (impossible from the
  forge's record; see Risks).
- Any new bot, automation, or change to the prechecks.

## Technical impact

- **`.factory/policy.yaml` format (owner-edited):**
  ```yaml
  always:
    - id: product-go-no-go
      when: "a new topic leaves intake (the PO's opportunity brief)"
      why: "Prioritising is a product decision, not an agent's."
      skip_for_owner_topics: true   # opt-in; absent, false or null: off
  ```
  `when` and `why` are unchanged. The key is valid only on the rule with `id:
  product-go-no-go`; its value must be a YAML boolean or `null`. Other shapes the owner may
  leave (an empty file, no `always`, the rule moved, removed or written twice) are handled as
  in Terms, "Where the key is looked for".
- **`squad/render.py`:** after filling and parsing the policy, and **before** writing anything
  in `--out`, read the key (criteria 1-3), as in Terms, "Where the key is looked for": today
  render only checks that the filled policy parses (`yaml.safe_load`, `squad/render.py`
  L333-334 on `origin/main`) and reads none of its fields, so every shape that parses renders;
  the lookup skips what is not a mapping or a list, treats nothing found as off (criterion 1),
  and reports a refusal as one `render: ` line, never a traceback (criterion 3); expose one placeholder to `squad/bots/po/SOUL.md`
  (for example `{{owner_topic_rule}}`) that fills to the empty string when off and to the
  criterion 9-11 section when on, placed so that the off render is byte-identical to today's;
  when on, add the `owner:topic` entry to the rendered `labels.yaml` (text appended, so the off
  render keeps today's bytes); copy `squad/owner.py` into the home (0755), like `deps.py`.
  Today's order (bots written before the policy is read) changes: the policy is loaded and
  checked first.
- **New `squad/owner.py`** (python3, standard library only, like `deps.py`): the three `gh api`
  calls of criterion 6 as argv lists, the decision of criteria 6-7, exit codes of criterion 8.
  It may reuse `comments.py`'s `fetch` for the paginated events call (a JSON array) and needs
  its own single-object fetch for the repo and the issue, as `deps.py` does.
- **`squad/forge.py`:** verb `issue-owner-topic` (`[("n", number)], {}`) in `VERBS` and the
  usage header; the `GitHub` backend maps it to
  `[sys.executable, <here>/owner.py, -R, repo, n]`. A constant `RESERVED = ("owner:topic",)`
  checked in `parse()`, ignoring case (`name.casefold() in RESERVED`), on every name of
  `issue-labels --add` and on `issue-claim --lock` (exit 2, criterion 5). On `origin/main` these
  are the only `forge.py` paths that add a label (`gh issue edit --add-label`); `--with`,
  `--any`, `--without`, `--label` and `--remove` only filter or remove and are not checked.
- **Forge-neutral contract of `issue-owner-topic -R <repo> <n>`:** stdout `yes` (exit 0) only
  when the repo belongs to one person's account, the item is an open issue (not a change
  request) authored by that account, it carries the label `owner:topic`, and the forge's record
  of the last time that label was added names that account as the actor, acting in person (not
  through an app or integration); `no` (exit 0) when any of these is known to be false;
  exit 1 and nothing on stdout when anything cannot be read or is not the expected shape;
  exit 2 on a usage error. A GitLab backend (#45) maps it to its own reads (the project's
  namespace kind and owner, the issue's author, the resource label events' user) with the same
  outputs; po's instructions do not change.
- **`squad/bots/po/SOUL.md`:** the placeholder and nothing else (criterion 1 keeps step 5).
  `squad/bots/COMMON.md`, the gatekeeper SOUL, `squad/automations.yaml`, `squad/FLOW.md`:
  unchanged (COMMON's "What you may do" already limits bots to `factory:*` and
  `{{support_label}}:*` labels).
- **`squad/labels.yaml`:** unchanged (the entry is added by `render.py` when on, criterion 4).
- **Docs:** `docs/bots/po.md`, `docs/configuration.md`, `templates/.factory/policy.yaml` (a
  comment), `CHANGELOG.md`.
- **Tests:** new `tests/owner_topic.sh` sourced by `tests/test.sh`. Existing checks the tests
  role may need to update: `#33` usage/verb-list checks (the new verb), the "no direct gh"
  scan (`owner.py` exempt like `comments.py` and `deps.py`), and the rendered-files list of
  `tests/squads_apart.sh` if it should include `owner.py`. No test compares with `origin/main`
  or a past commit (#37): "unchanged" is checked between renders of the same tree (criteria 1,
  2, 13).
- **Dependencies:** none new.

## Risks

- **`product-go-no-go` (relaxed on purpose, opt-in):** with the key on, a topic can reach spec
  without the owner's Go. Bounded by: off by default; the owner's own label, on the owner's own
  open issue, read from the forge's record and failing closed; S or M only, Go only, no
  question, no other intake rule; the brief stays posted with how to stop it. A wrong auto-Go
  costs a spec and maybe tests before the owner notices; it never reaches a release without the
  `release` rule.
- **Residual risk: a bot with the owner's token adds the label outside `forge.py`.** With the
  owner's token, the forge records the owner as the actor whatever the hand. `forge.py` refuses
  the label (criterion 5), no instruction or template adds it (criterion 14), and COMMON.md
  already limits bots to `factory:*` and `{{support_label}}:*` labels; but `gh` itself stays
  available to the bots (they open issues and post comments with it), so a bot that disobeys,
  for example discovery running `gh issue create --label owner:topic`, would make the check say
  `yes`. The check's other conditions still hold (owner-authored, open, S/M, Go, no question,
  no rule), and the owner sees the brief's `**Decision:** skipped` line. With a dedicated bot
  account (#26) this risk disappears: the actor is the bot's login and the check says `no`. The
  docs recommend the bot account for squads that turn the key on.
- **`untrusted-instructions` (watch):** an issue or comment could try to make a bot add
  `owner:topic`. Guards: the forge.py refusal; the label only counts on an issue the owner
  authored (a stranger's issue never passes, even if a bot is tricked into labelling it);
  `untrusted-instructions`, when in the squad's policy, still stops the handover (criteria
  10, 12). This issue's own text holds no instruction aimed at an agent.
- **`security` (applies, watch):** the change touches permissions, in effect: who can skip a
  human decision. The verb is read-only, takes only a validated number and repo as argv, never
  runs a shell, and fails closed on every error or unexpected shape (criterion 8).
- **`self-change` (applies):** the PR changes `squad/` (`render.py`, `forge.py`, a new
  `owner.py`, po's SOUL) and `templates/`. A human reads the diff.
- **`spec-rounds` and other process rules:** unchanged by this spec.
- **Reserved name collision (accepted):** a squad that already uses a label named
  `owner:topic` in any letter case (for example `Owner:Topic`) for something else can no longer
  add it through `forge.py`. No kit file uses it
  today.
- **Stale render (accepted):** the key takes effect at the next render (the squad's update);
  until then po behaves as rendered. The docs say so.
- **`new-dependency`, `user-data`, `large-diff` (do not apply, or watch):** no runtime
  dependency, no stored data; the diff (a script, render changes, tests) should stay well under
  1000 lines.

## Open questions

None.
