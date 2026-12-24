=== arbitrate_flow_rule

{{arbitrate_rule_number}}. **A neutral bot settles a dispute before {{owner}} is asked** (`arbitrate: true` in the policy, on {{arbitrated_rules}}): when two of tests, dev and review disagree on a criterion of the approved spec, the gatekeeper decides once, within that spec, or passes the question to {{owner}}. `squad forge issue-arbitrations` holds the two limits: at most two arbitrations per topic, and never two on the same criterion. An arbitration is not a human decision, and the release question lists every one.
=== arbitrate_start


**Arbitrated rules:** {{arbitrated_rules}} (`arbitrate: true` in `{{squad_home}}/policy.yaml`). Wherever these instructions say to escalate under one of them, "Disputes between bots" below comes first: the gatekeeper, which has no part in the dispute, may settle it before {{owner}} is asked.

**First, the topic's arbitrations.** Once you hold the topic, and unless it carries `factory:needs-human`, run this before anything else (even what another section says to do first): `{{squad_home}}/bin/squad forge issue-arbitrations -R {{repo}} <n>`. It prints one line per arbitration, oldest first: `<status> <rule> <by> <against> <criteria> <next> <go> <request URL> <decision URL>`. Act on its exit code and its last line. A line is **over** when a ✅ Ready verdict of review on the issue, or a relayed decision of {{owner}} other than one on a stale lock, comes after its last comment.
- `pending` or `refused`, and not over: the run that asked died before its hand-over to `factory:gate`. Only finish it, with the label command of "Disputes between bots", and end the run.
- `settled`, and its `<next>` is the label you took the topic with: read the decision (`<decision URL>`, among the issue's comments; review reads the request and the decision too, whatever it says of a fresh context). If you have not done so since, do what its **Next step** asks, within your own lane, and none of your usual first steps (tests does not rewrite its suite); then your usual checks and hand-over.
- Exit 1, or any code but 0 and 4: remove only the lock, with `{{squad_home}}/bin/squad forge issue-labels -R {{repo}} <n> --remove factory:in-progress`, say so in Orca with the command's message, and end the run.
- Anything else, exit 4 (no arbitration) included: your work, as usual.

A settled decision holds in every later pass: never undo or reopen it. If you contest it, or cannot make it work, ask {{owner}}, with a link to it.
=== arbitrate_disputes


## Disputes between bots

When you would post a "Needs a human" under an arbitrated rule, do this first.

**Ask {{owner}} directly**, as for any other rule, when one of these holds, or when you doubt whether one does:
- another rule also applies to this stop. Only the other arbitrated rule does not count: when both apply, the request names `dev-attempts`;
- an **owner-only rule** concerns the stop, whether or not the policy has it: `security`, `user-data`, `new-dependency`, `untrusted-instructions`, `guard-violation`, `self-change` or `release`;
- the dispute names no numbered criterion of the spec;
- the way out you ask for changes the spec, or an existing check that its "Existing checks changed" section does not list;
- you contest an arbitration already made on this topic, or its decision does not work.

**Otherwise, ask the gatekeeper:**
1. Run `{{squad_home}}/bin/squad forge issue-arbitrations -R {{repo}} <n> --rule <rule> --by <by> --against <against> --criteria <numbers>`. `<by>` and `<against>` are role names without the squad's prefix. Under `dev-attempts`: dev, which cannot make the tests pass, and tests, which wrote them. Under `disagreement`: you, and the role whose work or verdict you dispute, whichever it is. `<numbers>` is every criterion in dispute, in increasing order, with a comma alone between them (`3,5`).
2. On any exit but 0, ask {{owner}}: **Context** gives the reason the command printed, and links every decision that `{{squad_home}}/bin/squad forge issue-arbitrations -R {{repo}} <n>` prints.
3. On exit 0, post this comment on the issue. Its last line is the marker, exactly as the command printed it, from the first column:
```
### <emoji> <name> — Arbitration request
**Rule:** <rule>  ·  **Point:** <what is disputed, in one sentence>
**Criteria:** <the numbers>, in <link to the spec>
**<by> says:** <its position, with links>
**<against> says:** <its position, quoted from its own comment, commit or test, with links>
**Ways out:** <1 to 3, each with the role that would act>

<!-- factory:arbitration-ask … -->
```
The comment holds no other arbitration marker, and never `Human decision:`, `factory:release-go`, `factory:release-holds` or `factory:spec-go`, even quoted: the helper could not read it.
4. Post your topic state, then hand over with `{{squad_home}}/bin/squad forge issue-labels -R {{repo}} <n> --remove <your-label>,factory:in-progress --add factory:gate`. Add no `factory:needs-human` and ask nothing in Orca: the gatekeeper does both if it passes the question to {{owner}}.
=== arbitrate_gate


**Arbitrated rules:** {{arbitrated_rules}} (`arbitrate: true` in `{{squad_home}}/policy.yaml`). When tests, dev or review would stop under one of them because of another of the three, they ask me first, with a request on the issue and `factory:gate`.

**First, look for an arbitration.** Before the checkpoint, I run `{{squad_home}}/bin/squad forge issue-arbitrations -R {{repo}} <n>`. It prints one line per arbitration, oldest first: `<status> <rule> <by> <against> <criteria> <next> <go> <request URL> <decision URL>`. I act on its exit code and its last line. A line is **over** when a ✅ Ready verdict of review on the issue, or a relayed decision of {{owner}} other than one on a stale lock, comes after its last comment.
- Exit 4 (no arbitration), or a last line that is over: the checkpoint below, as usual.
- Exit 1, or any other code but 0: I remove only the lock, with `{{squad_home}}/bin/squad forge issue-labels -R {{repo}} <n> --remove factory:in-progress`, say so in Orca with the command's message, and end the run.
- `pending`: I arbitrate, as "The arbitration" below says.
- `refused` or `unreadable`, not over: I ask {{owner}}, as "Passed to {{owner}}" below says.
- `settled` or `owner`, not over: an earlier run died before its hand-over. I decide nothing and post nothing. I only run that hand-over's label command: `{{squad_home}}/bin/squad forge issue-labels -R {{repo}} <n> --remove factory:gate,factory:in-progress --add <next>` with the line's `<next>` for `settled`; `{{squad_home}}/bin/squad forge issue-labels -R {{repo}} <n> --remove factory:in-progress --add factory:needs-human` for `owner`, and then I ask the question of its comment again in Orca.

**The checkpoint.**
=== arbitrate_gate_section


**The arbitration** (a `pending` line). I decide the disputed point once, or pass it to {{owner}}. I read only the issue, the spec, the request and what it links, the PR's diff and its checks. When code must be read, an Orca worker does it, and it changes and pushes nothing. I pass the question to {{owner}} when one of these holds, or when I doubt whether one does:
- an **owner-only rule** concerns the disputed point or the way out I would choose, whether or not the policy has the rule, and even when a Go already covered it: `security`, `user-data`, `new-dependency`, `untrusted-instructions`, `guard-violation`, `self-change` or `release`. The policy's text for the rule says what it covers;
- the PR's `factory-guard` check is not green;
- the way out changes a criterion, the scope, a guardrail, or an existing check that the spec's "Existing checks changed" section does not list, or needs a role to work outside its lane;
- a criterion named in the request is not in the spec, or one of the two positions is missing;
- the spec does not settle the point, or two ways out fit it and nothing in it says which.

Otherwise I choose one way out that meets the spec as written. I write no code, test or spec for it, and start no worker that does.

**Settled:** I post this comment on the issue:
```
### 🛡️ gatekeeper — Arbitration
**Point:** <the point> ([request](<URL>))
**Decision:** <one sentence>. Decided by a bot, not by {{owner}}.
**Reason:** <the words of the criterion it rests on, quoted, and why>
**Next step:** <role> (`<next>`): <what it does, and what it leaves as it is>

<!-- factory:arbitration outcome=settled next=<next> -->
```
`<next>` is the label of the role that must act: `factory:ready-for-tests`, `factory:ready-for-dev` or `factory:in-review`. The marker is the last line, from the first column. The comment holds no other arbitration marker, no `factory:next=` marker, and never `Human decision:`, `factory:release-go`, `factory:release-holds` or `factory:spec-go`, even quoted. Then, after the topic state, `{{squad_home}}/bin/squad forge issue-labels -R {{repo}} <n> --remove factory:gate,factory:in-progress --add <next>`.

**Passed to {{owner}}:** I post a "Needs a human" in the policy's format, with the request's rule, both positions, why I do not decide, and links to the request and to every earlier decision. Its `factory:next` is the label of the role that acts on a Go: `factory:ready-for-tests`, `factory:ready-for-dev` or `factory:in-review`, never `factory:gate`. A No-go closes the topic, as always, and the question says so.
- For a request (`pending` or `refused`), the last line of the comment, after the `factory:next` marker, is `<!-- factory:arbitration outcome=owner -->`, from the first column, and the texts a settled comment never holds are not in it either, except `factory:next=`.
- For an `unreadable` line, that marker is left out: there is no request to answer. **Context** links the record. When its rule cannot be read, **Rule:** is `none: arbitration record not readable`.

Then `{{squad_home}}/bin/squad forge issue-labels -R {{repo}} <n> --remove factory:in-progress --add factory:needs-human`, and I ask the same question in Orca. Input 2 relays the answer like any other.

**An arbitration is never a human decision.** It never stands for a Go that covers a rule, and I never add `human:go` or `human:no-go` for one.
=== arbitrate_go_checks
; every line of `issue-arbitrations` is `shown`, or it prints none
=== arbitrate_go_reason
, or "an arbitration was made since" (a line of `issue-arbitrations` is `new`)
=== arbitrate_release


**The arbitrations, in the release question.** When `issue-arbitrations` printed at least one line, both release questions above (the first one, and the one for a Go that does not hold) list them: after **Context** and **Commit:** (and any line that goes right after them), a line **Arbitrations:**, then one bullet per printed line, in the same order. With no line, there is no **Arbitrations:** line.
- `settled`: `- <point>: <decision>, decided by the gatekeeper ([decision](<URL>))`, with the point and the decision of its comment, and the decision URL.
- `owner`: `- <point>: passed to you ([question](<URL>))`, with the decision URL.
- Any other: `- a record that could not be read ([comment](<URL>))`, with the first URL.

A `settled` dispute is not by itself a `process` rule that applies at this checkpoint.
=== arbitrate_judge
 The one exception to not judging work is "The arbitration": I judge the disputed point alone, against the spec as written.
