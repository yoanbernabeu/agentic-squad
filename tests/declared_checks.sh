# Acceptance tests for #62: a spec declares the existing checks it changes on purpose (an
# "Existing checks changed" section in the spec, check 6 of spec-review, the tests role's
# allowance, the gatekeeper's escalation, the docs). Sourced by tests/test.sh just before
# tests/no_past_state.sh, which stays last. Uses KIT, TMP and check/ok/ko from tests/test.sh.
# Spec: specs/62-declare-changed-checks.md. Every check name starts with "#62 ACn".
#
# Every check reads the kit's current files, or a render of them into $TMP; what must stay
# (criteria 2, 6, 7, 8) is written below as literal text. No test reads the kit's history.

echo "A spec declares the existing checks it changes (#62)"
DC="$TMP/dc"; mkdir -p "$DC"
DC_B="$KIT/squad/bots"; DC_D="$KIT/docs/bots"

# --- Helpers ----------------------------------------------------------------------------------
# dc.py <mode> <file> [args...]: exits 0 when the criterion holds, 1 (with a reason on stderr)
# otherwise. "Whitespace collapsed", "a bullet" and "a numbered item" are as the spec defines
# them.
cat > "$DC/dc.py" <<'PY'
import re, sys

def text(p):
    return open(p, encoding="utf-8").read()

def collapse(s):
    return " ".join(s.split())

def lines(p):
    return text(p).split("\n")

def bullet(ls, i):
    # From the `- ` line i up to the next line starting, after spaces, with `- `, or a blank line.
    out = [ls[i]]
    for l in ls[i + 1:]:
        if not l.strip() or l.lstrip().startswith("- "):
            break
        out.append(l)
    return collapse("\n".join(out))

def item(ls, n):
    # From the line starting `n. ` up to the next line starting `n+1. ` or a blank line.
    for i, l in enumerate(ls):
        if l.startswith(f"{n}. "):
            out = [l]
            for m in ls[i + 1:]:
                if not m.strip() or m.startswith(f"{n + 1}. "):
                    break
                out.append(m)
            return collapse("\n".join(out))
    return None

def bullet_starting(ls, start):
    for i, l in enumerate(ls):
        if l.lstrip().startswith(start):
            return bullet(ls, i)
    return None

def has_all(s, words, ci=False):
    if s is None:
        sys.exit("not found")
    h = s.lower() if ci else s
    miss = [w for w in words if (w.lower() if ci else w) not in h]
    if miss:
        sys.exit(f"missing {miss!r} in: {s}")

def has_none(s, words, ci=False):
    h = s.lower() if ci else s
    hit = [w for w in words if (w.lower() if ci else w) in h]
    if hit:
        sys.exit(f"found {hit!r}")

def section_bullets(ls, lead):
    # The bullets of the list that follows the first line containing `lead`, at one indent.
    i = next(i for i, l in enumerate(ls) if lead in l)
    tops = []
    indent = None
    for j in range(i + 1, len(ls)):
        l = ls[j]
        if not l.strip():
            break
        s = l.lstrip()
        ind = len(l) - len(s)
        if s.startswith("- "):
            if indent is None:
                indent = ind
            if ind < indent:
                break
            if ind == indent:
                tops.append(j)
        elif indent is not None and ind < indent:
            break
    return tops

mode, f, *a = sys.argv[1:]
ls = lines(f)

if mode == "spec-sections":
    # AC1 (order) and AC9 (rendered): the list after "with these sections".
    tops = section_bullets(ls, "with these sections")
    heads = [ls[j].lstrip() for j in tops]
    want = ["Context", "User story", "Acceptance criteria", "Out of scope",
            "Existing checks changed", "Technical impact", "Risks", "Open questions"]
    starts = [next((w for w in want if h.startswith(f"- **{w}**")), None) for h in heads]
    if starts != want:
        sys.exit(f"sections are {heads!r}")
    if a:
        j = tops[want.index("Existing checks changed")]
        has_all(bullet(ls, j), a)
elif mode == "bullet":
    # bullet <file> <start> <words...>: the bullet starting <start> contains every word.
    has_all(bullet_starting(ls, a[0]), a[1:])
elif mode == "review-items":
    # AC2: items 1-5 keep their titles, item 6 is **Existing checks**, in this order.
    want = ["1. **Fidelity to the problem**", "2. **Testability**", "3. **Edge cases**",
            "4. **Consistency with the current code**", "5. **Risks**",
            "6. **Existing checks**"]
    pos = [next((i for i, l in enumerate(ls) if l.startswith(w)), -1) for w in want]
    if -1 in pos or pos != sorted(pos):
        sys.exit(f"positions {pos!r}")
elif mode == "item":
    # item <file> <n> <words...>: numbered item n contains every word.
    has_all(item(ls, int(a[0])), a[1:])
elif mode == "item-ci":
    has_all(item(ls, int(a[0])), a[1:], ci=True)
elif mode == "after-item":
    # after-item <file> <start n> <start n+1>: the item starting <start n+1> follows <start n>.
    p = next((i for i, l in enumerate(ls) if l.startswith(a[0])), -1)
    q = next((i for i, l in enumerate(ls) if l.startswith(a[1])), -1)
    if p < 0 or q < 0 or q < p:
        sys.exit(f"positions {p} {q}")
elif mode == "step2":
    # AC4: one bullet of step 2's list (from `2. ` to `3. `) contains every word.
    s = next(i for i, l in enumerate(ls) if l.startswith("2. "))
    e = next(i for i, l in enumerate(ls) if l.startswith("3. "))
    found = [bullet(ls, i) for i in range(s, e) if ls[i].lstrip().startswith("- ")]
    for b in found:
        if all(w in b for w in a):
            sys.exit(0)
    sys.exit(f"no bullet of step 2 holds {a!r}")
elif mode == "contains":
    has_all(text(f), a)
elif mode == "line":
    # line <file> <start> <words...>: the line starting <start> contains every word.
    l = next((l for l in ls if l.startswith(a[0])), None)
    has_all(l, a[1:])
elif mode == "none-ci":
    has_none(text(f), a, ci=True)
elif mode == "between":
    # between <file> <from> <to> <words...>: text from <from> to <to>, collapsed, has every word.
    t = text(f)
    i = t.index(a[0]); j = t.index(a[1], i)
    has_all(collapse(t[i:j]), a[2:])
elif mode == "docs-sections":
    # AC10: in "What it does", **Existing checks changed** sits between Out of scope and
    # Technical impact, and holds the words.
    s = next(i for i, l in enumerate(ls) if l.startswith("## What it does"))
    e = next(i for i, l in enumerate(ls) if i > s and l.startswith("## "))
    starts = ["- **Out of scope**", "- **Existing checks changed**", "- **Technical impact**"]
    pos = [next((i for i in range(s, e) if ls[i].lstrip().startswith(w)), -1) for w in starts]
    if -1 in pos or pos != sorted(pos):
        sys.exit(f"positions {pos!r}")
    has_all(bullet(ls, pos[1]), a)
elif mode == "noplaceholder":
    if "{{" in text(f):
        sys.exit("placeholder left")
else:
    sys.exit(f"dc.py: unknown mode {mode}")
PY
dc() { python3 "$DC/dc.py" "$@"; }

# Rendered example project, as tests/test.sh renders it, in its own folder.
mkdir -p "$DC/ld"; cp -R "$KIT/examples/la-douloureuse/.factory" "$DC/ld/"
python3 "$KIT/squad/render.py" --project "$DC/ld" --out "$DC/out" \
  --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad >/dev/null 2>&1 || true
DC_R="$DC/out/bots"

# --- The spec template ------------------------------------------------------------------------
# AC1
check "#62 AC1 — spec SOUL: the sections are Context, User story, Acceptance criteria, Out of scope, Existing checks changed, Technical impact, Risks, Open questions, in this order" \
  "dc spec-sections '$DC_B/spec/SOUL.md'"
check "#62 AC1 — spec SOUL: the Existing checks changed bullet names {{tests}}, fixtures, the file, the check's name, the issue that added it, why and \`None\`" \
  "dc spec-sections '$DC_B/spec/SOUL.md' '{{tests}}' fixtures 'the file' \"the check's name\" 'the issue that added it' why '\`None\`'"

# --- spec-review ------------------------------------------------------------------------------
# AC2
check "#62 AC2 — spec-review SOUL: checks 1-5 keep their titles, followed by 6. **Existing checks**" \
  "dc review-items '$DC_B/spec-review/SOUL.md'"
check "#62 AC2 — spec-review SOUL: item 6 reads {{tests}} on {{release_branch}}, looks for what the spec contradicts, and asks for the file, the check's name, the issue that added it and why under \"Existing checks changed\"" \
  "dc item '$DC_B/spec-review/SOUL.md' 6 '{{tests}}' '{{release_branch}}' contradict '\"Existing checks changed\"' 'the file' \"the check's name\" 'the issue that added it' why 'Changes requested'"
# AC3
check "#62 AC3 — spec-review SOUL: item 6 requests changes for a check not listed or a missing section" \
  "dc item '$DC_B/spec-review/SOUL.md' 6 'not listed' 'missing section'"

# --- The tests role ---------------------------------------------------------------------------
# AC4
check "#62 AC4 — tests SOUL: a bullet of step 2 lets the worker change exactly the listed checks and what follows directly, and escalates for any check not listed" \
  "dc step2 '$DC_B/tests/SOUL.md' '\"Existing checks changed\"' 'exactly the listed checks' 'follows directly' fixtures 'frozen copy' 'without escalating' 'not listed' '(rule \`disagreement\`)'"
# AC5
check "#62 AC5 — tests SOUL: step 3's PR comment lists every existing check changed, next to its \"Existing checks changed\" line" \
  "dc item '$DC_B/tests/SOUL.md' 3 'existing check' '\"Existing checks changed\"'"
# AC6
check "#62 AC6 — tests SOUL: still changes only {{tests}}, commits with Factory-Role: tests and test: add acceptance tests for #<n>" \
  "dc contains '$DC_B/tests/SOUL.md' '**change only \`{{tests}}\`**' 'Factory-Role: tests' 'test: add acceptance tests for #<n>'"
check "#62 AC6 — tests SOUL: What I don't do still refuses to weaken a criterion and escalates (rule \`disagreement\`)" \
  "dc line '$DC_B/tests/SOUL.md' \"**What I don't do:**\" 'weaken a criterion of the spec' '(rule \`disagreement\`)'"

# --- The gatekeeper ---------------------------------------------------------------------------
# AC7
check "#62 AC7 — gatekeeper SOUL: After spec-review still applies the spec, process and size sections and escalates with factory:next=factory:ready-for-tests" \
  "dc bullet '$DC_B/gatekeeper/SOUL.md' '- **After spec-review**' 'the \`spec\`, \`process\` and \`size\` sections' 'factory:next=factory:ready-for-tests'"
check "#62 AC7 — gatekeeper SOUL: After spec-review adds **Existing checks changed:** to the escalation unless \`None\`, and the section alone never escalates" \
  "dc bullet '$DC_B/gatekeeper/SOUL.md' '- **After spec-review**' '\"Existing checks changed\"' '\`None\`' '**Existing checks changed:**' 'The section alone never escalates'"

# --- No new policy rule -----------------------------------------------------------------------
# AC8
check "#62 AC8 — templates/.factory/policy.yaml has no rule on existing checks" \
  "dc none-ci '$KIT/templates/.factory/policy.yaml' 'existing check' 'Existing checks changed'"

# --- Rendered ---------------------------------------------------------------------------------
# AC9
for b in spec spec-review tests gatekeeper; do
  check "#62 AC9 — rendered bots/$b/SOUL.md holds Existing checks changed and no {{" \
    "[ -f '$DC_R/$b/SOUL.md' ] && grep -qF 'Existing checks changed' '$DC_R/$b/SOUL.md' && dc noplaceholder '$DC_R/$b/SOUL.md'"
done
check "#62 AC9 — rendered spec SOUL: the Existing checks changed bullet names tests/" \
  "dc spec-sections '$DC_R/spec/SOUL.md' 'tests/'"
check "#62 AC9 — rendered spec-review SOUL: item 6 names tests/" \
  "dc item '$DC_R/spec-review/SOUL.md' 6 'tests/'"

# --- The docs ---------------------------------------------------------------------------------
# AC10
check "#62 AC10 — docs/bots/spec.md: an Existing checks changed bullet between Out of scope and Technical impact, naming tests/, fixtures, the issue that added it, why and \`None\`" \
  "dc docs-sections '$DC_D/spec.md' 'tests/' fixtures 'the issue that added it' why '\`None\`'"
# AC11
check "#62 AC11 — docs/bots/spec-review.md: item 6. **Existing checks:** follows 5. **Risks:**" \
  "dc after-item '$DC_D/spec-review.md' '5. **Risks:**' '6. **Existing checks:**'"
check "#62 AC11 — docs/bots/spec-review.md: item 6 names tests/, contradict, Existing checks changed and changes requested" \
  "dc after-item '$DC_D/spec-review.md' '5. **Risks:**' '6. **Existing checks:**' && dc item-ci '$DC_D/spec-review.md' 6 'tests/' contradict 'Existing checks changed' 'changes requested'"
# AC12
check "#62 AC12 — docs/bots/tests.md: What it does names Existing checks changed, follows directly, fixtures and disagreement" \
  "dc between '$DC_D/tests.md' '## What it does' '## Why it works this way' 'Existing checks changed' 'follows directly' fixtures disagreement"
check "#62 AC12 — docs/bots/tests.md: Asks you covers an existing check not listed" \
  "dc bullet '$DC_D/tests.md' '- **Asks you:**' 'not listed'"
# AC13
check "#62 AC13 — docs/bots/gatekeeper.md: After spec-review shows Existing checks changed and never asks for the section alone" \
  "dc bullet '$DC_D/gatekeeper.md' '- **After spec-review**' 'Existing checks changed' 'The section alone never makes it ask you'"
