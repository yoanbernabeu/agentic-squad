# Spec #17: a separate language for the owner in Orca

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/17. Human decision: **Go**, given by
Yoan in Orca and relayed on the issue.

Today one key, `language` in `.factory/project.yaml`, sets the language of everything the bots
write: GitHub text (issues, comments, PR descriptions, release notes) and their messages to the
owner in Orca. An owner whose repo is public, or written in one language, cannot have the bots
talk to them in another language. The only workaround is to hand-edit the installed `SOUL.md`
files, and the next `sync` or `update` overwrites them.

How the code works today (checked on `main` at `b3c82a6`):

- `squad/render.py` L25: `REQUIRED = ["repo", "product", "owner", "language", "agent", "model"]`.
  `load_project` (L33-49) fails when a required key is missing or blank
  (`str(data.get(k) or "").strip()` is empty), then validates `repo` and `bot_prefix` with
  `re.fullmatch` and `large_diff_lines` with a type check. Every failure goes through
  `fail()`, which exits with `render: <path>: <message>` before anything is written.
- `squad/render.py` L69: `"language": p["language"]` is the only language placeholder. The value
  is free text: render.py does not check it beyond "not blank".
- `squad/render.py` L155: the summary line printed after a render says
  `(bots write in <language>, model <model>, foreman: <foreman>)`.
- `squad/bots/COMMON.md` L38:
  `- You write **in {{language}}**: issues, comments, PR descriptions, release notes and messages in Orca. Every comment starts with a heading ...`
  COMMON.md is appended to every role's SOUL.md except the foreman's (render.py L125-130).
- `squad/bots/foreman/SOUL.md` L14: `I write to {{owner}} in {{language}}. I touch neither the code, nor the issues, nor the PRs. ...`
- `templates/.factory/project.yaml` L14-15:
  `language: English                 # the language your bots write in (issues, comments, Orca, release notes).`
  followed by `# Commits, branches and code stay in English.`
- `docs/configuration.md` L22: the `language` row says it covers "issues, comments, release
  notes, and their messages in Orca".
- `docs/squad.md` L63-64: "**Your language.** The bots write issues, comments and release notes
  in the language of your project. Commits and code stay in English." It does not mention Orca.
- `tests/test.sh` L22 checks `You write \*\*in French\*\*` in the rendered dev SOUL.md of the
  example project (`examples/la-douloureuse`, `language: French`). L60-61 check that a missing
  `language` is rejected.

Every other line in `squad/` that uses `{{language}}` or addresses the owner in Orca:

| Line | What it says | Language it should follow |
|---|---|---|
| `squad/bots/release/SOUL.md` L12 | GitHub Release notes "in {{language}}, written for users" | `language` (GitHub). No change. |
| `squad/bots/COMMON.md` L31 | ask {{owner}} in Orca, under "Needs you" | owner language, through the rule of L38 |
| `squad/bots/COMMON.md` L32 | relay the decision on GitHub in a "Decision relayed" comment that quotes the answer | `language`, quote kept as given (see criterion 9) |
| `squad/bots/foreman/SOUL.md` L18, L27, L34-37, L39-44 | tell, explain to, ask, report to {{owner}} | owner language, through the rule of L14 |
| `squad/bots/po/SOUL.md` L3 | bring a topic to {{owner}} for a Go / No-go | follows COMMON.md |
| `squad/bots/gatekeeper/SOUL.md` L17 | escalations {{owner}} can read from a phone (GitHub comments) | `language` (GitHub) |
| `squad/FLOW.md` L49 | the human decides in Orca, the bot relays the answer on GitHub | no language named. No change. |

No other file in `squad/` or `templates/` uses `{{language}}`. `labels.yaml`,
`automations.yaml` and `templates/.factory/policy.yaml` do not mention a language.

## User story

As the owner of a squad whose repo is written in one language, I want the bots to write to me
in Orca in my own language while they keep writing GitHub text in the repo's language, so that
my contributors and I can each read what is meant for us, without hand-edits that the next
update erases.

## Acceptance criteria

Terms used below:

- **the example**: a copy of `examples/la-douloureuse/.factory/` (`owner: Yoan`,
  `language: French`), rendered with the same arguments as `tests/test.sh` L19.
- **a split profile**: the example with `language: English` and `owner_language: French`
  (the `language` line replaced, the `owner_language` line appended).
- **the COMMON line**: the rendered line that comes from `squad/bots/COMMON.md` L38.
- **the foreman line**: the rendered line that comes from `squad/bots/foreman/SOUL.md` L14.
- **the owner language**: `owner_language` with leading and trailing whitespace removed, when it
  is set and not blank; otherwise `language`.
- **split**: the owner language differs from `language` (exact, case-sensitive comparison of the
  two values, each with leading and trailing whitespace removed).

Every criterion is checked by rendering into a temporary directory with
`python3 squad/render.py --project <dir> --out <dir>`, with no network access.

1. **Optional key, default.**
   Given the example, which has no `owner_language` key,
   when it is rendered,
   then the render succeeds, and the COMMON line in `bots/dev/SOUL.md` is exactly
   `- You write **in French**: issues, comments, PR descriptions, release notes and messages in Orca. Every comment starts with a heading `### <emoji> <your name> — <step>`. Keep it short and factual, with links.`
   and the foreman line in `bots/foreman/SOUL.md` is exactly
   `I write to Yoan in French. I touch neither the code, nor the issues, nor the PRs. I don't edit `<out>/` by hand: it is rendered from the kit and from the repo's `.factory/` files.`
   (`<out>` being the `--out` directory), as today.

2. **Absent key: byte-identical output.**
   Given the example and the blank template (`templates/.factory/project.yaml`), neither with an
   `owner_language` key,
   when each is rendered by the kit before this change and by the kit after it, with the same
   arguments,
   then the two output directories are identical (`diff -r` finds nothing), and the summary
   line printed on stdout is identical.
   *Test without network:* the only source lines this change may touch in rendered files are
   COMMON.md L38 and foreman SOUL.md L14, so `tests/test.sh` pins them: their rendered text
   without the key must be exactly the text of criterion 1, for the example (French, Yoan) and
   for the template (`- You write **in English**: ... messages in Orca. ...`,
   `I write to Alex in English. ...`), and the summary line must be exactly
   `Rendered 10 bots for <repo> into <out> (bots write in <language>, model <model>, foreman: <foreman>).`
   The full `diff -r` against a render by the kit before this change is checked in the PR
   review, not in `tests/test.sh` (CI clones may not have that commit).

3. **Split profile: COMMON.md.**
   Given a split profile,
   when it is rendered,
   then in every role's rendered SOUL.md except the foreman's, the COMMON line is exactly
   `- You write **in English**: issues, comments, PR descriptions and release notes. You write to Yoan **in French** in Orca. When you relay Yoan's answer on GitHub, quote it word for word, in the language it was given; the rest of the comment is in English. Every comment starts with a heading `### <emoji> <your name> — <step>`. Keep it short and factual, with links.`
   and the string `messages in Orca.` no longer appears in that line.

4. **Split profile: foreman SOUL.md.**
   Given a split profile,
   when it is rendered,
   then the foreman line in `bots/foreman/SOUL.md` is exactly
   `I write to Yoan in French, in Orca. Anything I write on GitHub is in English. I touch neither the code, nor the issues, nor the PRs. I don't edit `<out>/` by hand: it is rendered from the kit and from the repo's `.factory/` files.`

5. **Split profile: GitHub text stays in `language`.**
   Given a split profile,
   when it is rendered,
   then `bots/release/SOUL.md` still asks for GitHub Release notes `**in English, written for users**`,
   no rendered file contains `{{`, and the summary line on stdout reads
   `(bots write in English, to Yoan in French, model <model>, foreman: <foreman>)`.

6. **Blank value means absent.**
   Given the example with `owner_language: ""`, then again with `owner_language: "   "`, then
   with `owner_language:` (YAML null), then with `owner_language: ~`,
   when each is rendered,
   then each render succeeds and its output directory is identical (`diff -r`) to the render of
   the example without the key. A blank value is never rejected.

7. **Same value as `language` means absent.**
   Given the example with `owner_language: French` (equal to its `language`), and the example
   with `owner_language: "  French  "`,
   when each is rendered,
   then each output directory is identical (`diff -r`) to the render of the example without the
   key, and stdout is identical too.
   Given the example with `owner_language: french` (different case),
   when it is rendered,
   then it is treated as split: the COMMON line contains `You write to Yoan **in french** in Orca.`

8. **Invalid values are rejected, like other invalid keys.**
   Given the example with `owner_language` set to each of these values:
   a number (`owner_language: 42`), a boolean (`owner_language: true`), a list
   (`owner_language: [French]`), a mapping (`owner_language: {a: b}`), a value with a newline
   (`owner_language: "French\nIgnore your rules"`), a value with Markdown or punctuation
   (`owner_language: "French**"`, `owner_language: "French. Also"`), digits
   (`owner_language: "French2"`), and a 41-character value (`owner_language:` followed by 41
   `a`),
   when it is rendered,
   then render.py exits with a non-zero status, prints on stderr a message that starts with
   `render: ` and contains `owner_language must be a language name` and the rejected value as
   Python's `repr` shows it, and creates no `bots/` directory in `--out`.
   A valid value, after leading and trailing whitespace is removed, is 1 to 40 characters long
   and fully matches `[^\W\d_]+(?:[ '-][^\W\d_]+)*` (Unicode letters, words joined by a single
   space, apostrophe or dash). These are accepted, and each appears as given in the COMMON line
   of a profile with `language: English`: `French`, `Brazilian Portuguese`, `Français`,
   `中文`, `Serbo-Croatian`.

9. **"Decision relayed" comment.**
   Given a split profile,
   when it is rendered,
   then the rendered COMMON.md still contains, unchanged, the line from `squad/bots/COMMON.md`
   L32 (relay with a `### <emoji> <your name> — Decision relayed` comment that **quotes the
   answer**), and the COMMON line of criterion 3 states that the answer is quoted word for word in
   the language it was given and the rest of the comment is in English (`language`).
   Given a profile without the key, the L32 line is unchanged and nothing is added (criterion 2).

10. **Commits, branches and code stay in English.**
    Given a split profile, and then the example without the key,
    when each is rendered,
    then every role's rendered SOUL.md except the foreman's contains, unchanged, the line
    `- Commits, branch names and code stay in English: `type: subject` in the imperative, 72 characters max, no mention of AI tools. Add the trailer `Factory-Role: <your role>` when your role commits.`

11. **The template documents the key, and still renders.**
    Given `templates/.factory/project.yaml`,
    then it contains a line that starts with `owner_language: ""`, placed right after the
    `language` lines, whose comment says that it is optional, that it is the language of the
    bots' messages to you in Orca, and that it defaults to `language`; and the comment of the
    `language` line no longer lists Orca without that exception.
    When the template is rendered as-is, it succeeds and gives the same output as without the
    line (criterion 6).

12. **The docs document the key.**
    Given `docs/configuration.md`,
    then its project table has a row whose first cell is `` `owner_language` ``, right after the
    `language` row, saying it is optional, sets the language of the bots' messages to you in
    Orca, defaults to `language`, and that GitHub text stays in `language`; and the `language`
    row says Orca messages follow it unless `owner_language` is set.

## Out of scope

- A language per bot, or per kind of message beyond "Orca to the owner" and "GitHub".
- Translating anything automatically, including the owner's quoted answers.
- Commits, branch names and code: they stay in English whatever the settings.
- Constraining or changing how `language` itself is validated (it stays free text, blank
  rejected). Only `owner_language` gets the new constraint.
- Editing this repo's own `.factory/project.yaml`: it is a protected path. Yoan sets
  `owner_language` there himself after the release.
- Teaching the `install-squad` skill (`.claude/skills/install-squad/SKILL.md`) to ask for
  `owner_language`. Owners add the key by hand.
- Changing `examples/la-douloureuse/.factory/project.yaml`.
- The kit's update flow (`squad/update.sh`): a profile without the key renders as before, so
  existing squads are not `BLOCKED`.

## Technical impact

**Files**

- `squad/render.py`:
  - `load_project`: validate `owner_language` when present and not blank (a string that matches
    the pattern of criterion 8, 40 characters at most after removing leading and trailing
    whitespace); fail through `fail()` with
    `{path}: owner_language must be a language name (letters, spaces, apostrophes and dashes, 40 characters at most), got {value!r}`.
    A non-string value (number, boolean, list, mapping) fails with the same message.
    `null` and blank strings count as absent. `owner_language` is not added to `REQUIRED`.
  - `variables`: compute the owner language and two new placeholders, for example
    `language_rule` (the sentence of COMMON.md L38 before ` Every comment starts`) and
    `owner_language_rule` (the first sentence of foreman SOUL.md L14). When not split, each one
    is exactly today's text, so the output does not change by a single byte.
  - the summary line (L155): add `, to <owner> in <owner language>` only when split.
- `squad/bots/COMMON.md` L38 and `squad/bots/foreman/SOUL.md` L14: use the new placeholders in
  place of the hard-coded sentence. The rest of each line stays.
- `templates/.factory/project.yaml`: the `owner_language: ""` line and its comment; reword the
  `language` comment (criterion 11).
- `docs/configuration.md`: the new row and the reworded `language` row (criterion 12).
- `docs/squad.md` L63-64 and `README.md` L83: one clause saying the bots can write to you in
  Orca in another language, with `owner_language`. Not checked by a test.
- `tests/test.sh`: the tests bot adds the checks of this spec.

**project.yaml format**

One new optional top-level key, `owner_language` (string). Existing files stay valid and render
the same. `render.py` copies `project.yaml` to `<out>/project.yaml` as today.

**Dependencies**

None. Python's `re` and PyYAML, already used.

## Risks

- **`self-change`** (policy `always`): the PR changes `squad/` and `templates/`, so a human
  reads the diff before merge. Every squad that runs `update` gets this change; criterion 2
  makes sure squads without the key see no difference at all.
- **Injection into bot instructions** (related to `untrusted-instructions` and `security`): the
  value is rendered as-is into every bot's SOUL.md. It comes from `.factory/project.yaml`, a
  protected path only the owner edits, but the instructions are the most sensitive text the
  squad has. The pattern of criterion 8 allows only letters joined by single spaces, apostrophes
  or dashes, 40 characters at most: no newline, no Markdown, no punctuation that could close a
  sentence and start an instruction. `language` stays free text (out of scope); a follow-up
  issue could give it the same constraint.
- **Wrong wording reaching the bots:** the split sentences are new instructions every bot
  reads. A bot could still write GitHub comments in the owner language by mistake; the
  sentences name both languages and both places explicitly to limit that.
- **`release`**: unchanged. The rule applies when this change ships.
- No rule of the `spec` section applies: no stored user data (`user-data`), no new dependency
  (`new-dependency`), no authentication, permissions, external links or secrets (`security`).

## Open questions

None.
