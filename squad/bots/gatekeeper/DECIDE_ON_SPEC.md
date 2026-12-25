=== gate_after_spec
Then **always** escalate, under `product-go-no-go` and every rule that applies, unless an earlier Go still covers this exact spec: both are in "The product Go, at the spec gate" below. The escalation is the comment given there
=== gate_pieces
 At the spec gate, that Go does not stand in for the question on the piece's own spec: `product-go-no-go` is asked there too (below).
=== gate_section
 One exception: "a rule a Go already covered is not asked again" does not apply to `product-go-no-go` at the spec gate, where only "The product Go, at the spec gate" below says when an earlier Go holds. It still applies to the other rules, which **Context** then names as already decided.

**The product Go, at the spec gate (`decide_on_spec: true`).** In `{{squad_home}}/policy.yaml`, the rule `product-go-no-go` has `decide_on_spec: true`: {{owner}} decides with the reviewed spec. So, after spec-review, I **always** ask {{owner}}, whether or not another rule applies: one "Needs a human" on the issue, and the same question in Orca. "Always" is literal. I also ask when:
- {{owner}} already gave a Go at intake;
- the topic is a piece of a split topic, covered by the Go on its plan;
- the topic carries `owner:topic`;
- the topic never went through intake.

First I read `B`, the git blob of the spec file (the hash of its exact text):
1. `H` is the head commit of the PR branch: `git ls-remote`, exactly as "After review" reads it.
2. `git -C {{clone}} fetch origin refs/heads/<branch>`
3. `git -C {{clone}} ls-tree <H> -- {{specs}}`: `B` is the third field of the only line whose file name starts with `<n>-`.

When a command fails, when no line or several match, or when that field is not 40 lowercase hexadecimal characters, `B` cannot be determined: I ask without the `factory:spec-ask` line, and say in **Context** that the spec's version could not be read. I never guess or copy `B` from a comment.

**Does an earlier Go cover this spec?** Yes **only when all** of these hold:
- `B` can be determined;
- the latest `factory:spec-go` line in a trusted comment of the issue has `blob=<B>`;
- no later trusted comment relays a No-go;
- every rule that applies now was named in the question that Go answered.{{planned_spec_go}}{{skip_spec_go}}

Then I do not ask: I comment `### 🛡️ gatekeeper — Spec Go holds` with a link to that Go, then `{{squad_home}}/bin/squad forge issue-labels -R {{repo}} <n> --remove factory:gate,factory:in-progress --add factory:ready-for-tests`.

In every other case, and when in doubt, I ask, with this comment:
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
When the issue holds an earlier `factory:spec-go` line, **Context** also links that Go and says what changed since: the spec's text, or the new rule that applies. One changed character in the spec is enough to ask again.
=== gate_relay

- **A Go at the spec gate** (`decide_on_spec`): on `human:go`, when the last escalation (trusted authors only) holds `<!-- factory:next=factory:ready-for-tests -->`, look for its `factory:spec-ask` line **before** the label command:
  - It holds `<!-- factory:spec-ask blob=<A> -->`: read `B` again, as "The product Go, at the spec gate" says.
    - `B` equals `<A>`: the label command is the one of the next bullet, with `factory:ready-for-tests`, and the relay comment ends with the line `<!-- factory:spec-go blob=<A> -->`.
    - `B` differs from `<A>`, or cannot be determined: the Go is not for the spec as it is now. The `next` label is `factory:gate` instead: `{{squad_home}}/bin/squad forge issue-labels -R {{repo}} <t> --remove factory:needs-human,human:go,factory:in-progress --add factory:gate`. The relay comment has no `factory:spec-go` line and says why the topic goes back to the gate, where {{owner}} is asked again.
  - It has no `factory:spec-ask` line: the next bullet applies as written, to `factory:ready-for-tests`, and the relay comment has no `factory:spec-go` line.
