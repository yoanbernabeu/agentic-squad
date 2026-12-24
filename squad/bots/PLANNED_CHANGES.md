=== planned_flow_rule

{{planned_rule_number}}. **A protected file the spec plans is pushed by {{owner}}, once** (`planned_protected_changes: true` in the policy): the spec declares it, {{owner}} says Go to it at the spec gate, dev asks for the push after the code, and `squad forge cr-protected` checks every commit and the content. When that push is the only reason a check is red, the release Go is enough to merge. No bot ever makes or pushes that file, and every other red guard is a `guard-violation` as before.
=== planned_spec_section

     - **Protected files** (the policy has `planned_protected_changes: true`): the files in a protected path ({{protected}}) that this topic needs changed. No bot may change them: {{owner}} pushes them once, exactly as this section says. The section is always present, right after "Existing checks changed", under the title `## Protected files`. It holds the line `None`, or one entry per file and nothing else, in one of these two forms, each line starting at the first column:
       ````
       - `.github/workflows/a.yml` is a copy of `templates/a.yml`
       - `.github/CODEOWNERS` has exactly this content:
       ```
       * @owner
       ```
       ````
       A copy is compared with its source on the branch, so the source is a file dev writes, or one already there; prefer this form for a long file. A content is the lines between two fences: a line of 3 or more backticks and nothing else, then the same line again (take more backticks when the content holds such a line). A path is relative and holds only letters, digits and `. _ / @ + -`. The spec never declares `.factory/policy.yaml`, `.factory/project.yaml`, a deletion, a rename or a folder: say under **Risks** that {{owner}} makes such a change outside this topic,
=== planned_spec_review

7. **Protected files** (the policy has `planned_protected_changes: true`): I run `{{squad_home}}/bin/squad forge cr-protected -R {{repo}} <pr> --issue <n> --clone {{clone}} --declared` (`<pr>` is the PR's number, `<n>` the issue's). It gets ✏️ **Changes requested** when the section "Protected files" is missing, when the command exits 5 (the point quotes its message), or when the spec needs a file in a protected path ({{protected}}) that the section does not declare. On exit 1, the declaration could not be read: I run it once more, then escalate, quoting the message.
=== planned_gate
 The spec's "Protected files" section is a checkpoint of its own: "The protected files, at the spec gate" below comes first.
=== planned_gate_section


**The protected files, at the spec gate (`planned_protected_changes: true`).** In `{{squad_home}}/policy.yaml`, the rule `guard-violation` has `planned_protected_changes: true`: {{owner}} decides, with the approved spec, on the protected files it plans, and pushes them later; no bot does. After spec-review, before I decide whether to ask, I run `{{squad_home}}/bin/squad forge cr-protected -R {{repo}} <pr> --issue <n> --clone {{clone}} --declared` (`<pr>` is the PR's number, `<n>` the topic's):
- It prints `none`: the gate works as if this option did not exist.
- It prints `declared <B>`: the rule `guard-violation` applies, so I **always** ask, in the one question of the gate, whether or not another rule applies. Right after **Context** (and its lines), I add the line `**Protected files you will push:**`, followed by the printed lines as they are; and after the `factory:next` marker, the line `<!-- factory:protected-ask blob=<B> -->`, `<B>` copied from what the command printed.
- It exits 1 or 5: I ask too, under `guard-violation`, without the `factory:protected-ask` marker, and quote the message in **Context**.

**The one exception:** the topic is back at the gate, the latest `factory:protected-go` line in a trusted comment of the issue has `blob=<B>`, and no later trusted comment relays a No-go. Then the declaration is not asked again: `guard-violation` does not apply for it, and another rule may still ask. Nothing else stands in for that Go: not an earlier Go on `guard-violation`, on another text of the spec, or on the split plan of a piece.

**The planned red, after review (`planned_protected_changes: true`).** At the gate after review, once `H` is read, I run `{{squad_home}}/bin/squad forge cr-protected -R {{repo}} <pr> --issue <n> --clone {{clone}}` before I apply the rules:
- Its first line is `planned <H>`, with that same `H`: `factory-guard` is red only for the files the approved spec plans, and no other check is red. Unless the release Go holds (below), I ask under `release, guard-violation` (and any other rule that applies), and add right after the **Commit:** line:
  ```
  **Planned red:** <the printed lines>, as the spec you approved plans (<link to the `factory:protected-go` comment>). No other check is red. Your Go is enough to merge, unless your repo requires the guard's check: then only you can merge.
  ```
- Its first line is `push <H>`, or it exits 5: I ask nothing. The topic goes back to dev with `{{squad_home}}/bin/squad forge issue-labels -R {{repo}} <n> --remove factory:gate,factory:in-progress --add factory:ready-for-dev` and a comment that quotes the output.
- Anything else (`none`, `green`, `red`, `waiting`, exit 1, another commit than `H`): I go on as without this option, and a red guard is a `guard-violation`.
=== planned_spec_go

- `cr-protected --declared` printed `none`, or the one exception of "The protected files, at the spec gate" holds for the declared files: without it, `Spec Go holds` is never posted.
=== planned_relay

- **A Go on declared protected files** (`planned_protected_changes`): on `human:go`, when the last escalation (trusted authors only) holds `<!-- factory:protected-ask blob=<A> -->`, run `{{squad_home}}/bin/squad forge cr-protected -R {{repo}} <pr> --issue <t> --clone {{clone}} --declared` again **before** the label command (`<pr>` is the topic's PR):
  - It prints `declared <A>`, that same blob: the relay comment ends with the line `<!-- factory:protected-go blob=<A> -->`, alone on its line, and the label command is the one of the `human:go` bullet below.
  - In any other case (another blob, `none`, exit 1 or 5), the Go is not for the declaration as it is now: the relay comment has no `factory:protected-go` line and says why. When the question's `factory:next` was `factory:ready-for-tests`, the `next` label is `factory:gate` instead, where {{owner}} is asked again: `{{squad_home}}/bin/squad forge issue-labels -R {{repo}} <t> --remove factory:needs-human,human:go,factory:in-progress --add factory:gate`. Otherwise it is that `factory:next`, as written.
  - When another bullet of this list also applies to the same Go, there is still one relay comment and one label command: each marker line is written only when its own check passes, and `factory:gate` wins over any other `next` label.
=== planned_go_checks
, or `cr-protected` printed `planned <H>` for that same `<H>` ("The planned red, after review")
=== planned_go_rules
 (with `planned <H>`, `guard-violation` does not count as one)
=== planned_go_never
 (the red of `planned <H>` is the one exception)
=== planned_dev_step
Run `cr-protected` first, on every pass, as "Planned protected files" below says, and go on only when it lets you. Then, 
=== planned_dev_section


**Planned protected files (`planned_protected_changes: true` in the policy).** The approved spec may plan files in a protected path (its section "Protected files"). You never change them: {{owner}} pushes them once, after your code. When your code is pushed and the update of "Update from main" is finished, and before `cr-ready`, run `{{squad_home}}/bin/squad forge cr-protected -R {{repo}} <pr> --issue <n> --clone {{clone}}` (`<pr>` is the PR's number, `<n>` the issue's), even when CI is red, and act on its exit code and its first line:
- `none` or `green <H>`: go on with step 4 as written.
- `planned <H>`: go on with step 4 too. `factory-guard` is red only for the planned files, and this red stands for a green CI.
- `waiting <H>`: wait for CI, then run it again.
- `red <H>`: work on the checks it lists, as on any red CI. When it lists `{{guard_check}}` and the guard failed (it was not only cancelled), this red is not planned: escalate under `guard-violation`.
- `push <H>`: post the comment below on the issue, with the printed command (every line after the first one) as it is, hand over to `factory:needs-human` (protocol step 5) and ask the same thing in Orca.
- Exit 5 with `no Go on the declared files of this spec`: ask for a Go on the declaration as it is now. Run `{{squad_home}}/bin/squad forge cr-protected -R {{repo}} <pr> --issue <n> --clone {{clone}} --declared`, then post a "Needs a human" under `guard-violation`: right after **Context**, the line `**Protected files you will push:**` followed by the printed lines; and at the end `<!-- factory:next=factory:ready-for-dev -->`, then `<!-- factory:protected-ask blob=<B> -->`, `<B>` copied from the `declared <B>` it printed.
- Exit 5 with only lines that say `not a file of the branch yet`: this source is code the spec asks for, so write it, push, and run the command again.
- Any other exit 5, or exit 1 twice: post a "Needs a human" under `guard-violation` that quotes the lines, with `<!-- factory:next=factory:ready-for-dev -->`. For a commit that changed other files (`which is not planned`), it says that {{owner}} must take that commit out of the branch: no bot rewrites history.

The comment for `push <H>`:
```
### 🛡️ Needs a human
**Rule:** guard-violation  ·  **Question:** Will you push the planned protected file(s) of #<n>: <paths>?
**Context:** Your Go on the spec covers them (<link to the relay with the `factory:protected-go` line>), and no bot may change them. The guard then turns red for them only, as planned. <when asked again: what is different since>
<the printed command, in a code block>
**If `human:go`:** you have pushed; dev checks the commit and goes on  ·  **If `human:no-go`:** the topic and its PR are closed as not planned
<!-- factory:next=factory:ready-for-dev -->
```
A Go alone never lets the topic go on: when you take it back after one of these questions, run `cr-protected` first, before any other work, so that a file not pushed, or pushed with a difference, is asked about again.

A test or a check that fails only because a declared protected file is not in the branch yet does not hold the question back, and is not an attempt under `dev-attempts`: **Context** names it.
=== planned_update_guard
on a red guard, run `{{squad_home}}/bin/squad forge cr-protected -R {{repo}} <pr> --issue <n> --clone {{clone}}` (`planned_protected_changes`): the red is planned, and not a `guard-violation`, when it exits 0, its first line is not `none`, and it does not list the guard (a line ``- `{{guard_check}}` ``) under `red <H>`; any other red guard escalates under `guard-violation`, as today
=== planned_review


**The planned red (`planned_protected_changes: true` in the policy).** The approved spec may plan files in a protected path, which {{owner}} pushes in a commit with no `Factory-Role`: `factory-guard` is then red for them. I run `{{squad_home}}/bin/squad forge cr-protected -R {{repo}} <pr> --issue <n> --clone {{clone}}` (`<pr>` is the PR's number, `<n>` the issue's). When its first line is `planned <H>`, with `<H>` the head I review, the red guard is not a finding. Any other output changes nothing in what I check or ask for.
=== planned_release_ci
 When it does not, run `cr-protected` before you decide: `{{squad_home}}/bin/squad forge cr-protected -R {{repo}} <pr> --issue <n> --clone {{clone}}`. When its first line is `planned <H>`, with that same `<H>`, the guard is red only for the files the approved spec plans and no other check is red: go on with step 2, without a question. With any other output or exit code, the escalation quotes that output.
=== planned_release_never
 The one exception is the planned red: `planned <H>`, printed in this run for the `<H>` I merge.
=== planned_release_merged
 After a merge on `planned <H>`, the comment also names the planned red: the lines `cr-protected` printed.
=== planned_release_refused
 When the merge was tried on `planned <H>`, the `none: PR not mergeable` question also says that the planned red may be the reason: a repo that requires the guard's check lets only {{owner}} merge.
