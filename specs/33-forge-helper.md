# Spec #33: one forge helper for every GitHub call of the squad

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/33. Human decision: **Go**, given by
Yoan in Orca and relayed on the issue, with three answers that bind this spec:

- `install/` (`gh-login.sh`, `bootstrap.sh`) is **out of scope**: the "no direct `gh`" criterion
  covers `squad/` only.
- The helper **also opens a change request** (today `gh pr create`, which the spec bot's workers
  run without the command being written down).
- Bots, prechecks and scripts call the helper by its **full path**, like `comments.py` today: no
  command on `PATH`, no new install step in `update.sh`.

The squad only works on GitHub, and its GitHub commands are written by hand in the prechecks,
the shared rules, eight SOUL.md files and two scripts. Adding a second forge (GitLab first,
self-hosted included) would mean a second copy of every instruction. This spec moves every
written call behind one helper, `forge.py`, with forge-neutral verbs and **GitHub only** behind
it. Nothing changes on GitHub: the helper makes exactly the `gh` calls the text makes today.

How the code works today (checked on `main` at `2d6397d`, v0.7.0, after #24 and #31):

- `squad/comments.py` is the trusted-comments helper. `squad/render.py` L271-272 copies it
  into the squad's home (`<out>/comments.py`, mode 0755); `squad/bots/COMMON.md` L25-26 calls it
  as `python3 {{squad_home}}/comments.py -R {{repo}} issue <n>` (and `pr <n>`).
  `{{squad_home}}` is the `--out` path given to `render.py` (`variables()`, L191), so the bots
  get an absolute path such as `/home/orca/.squad/comments.py`. `comments.py` L75 runs
  `gh api --paginate <endpoint>` with an argv list, no shell.
- `render.py` fills `{{placeholders}}` in `automations.yaml` too (L249-261), so
  `{{squad_home}}` can be used in a precheck.
- Every written `gh` call in `squad/` is listed in "Technical impact" below.
- `tests/test.sh` stubs commands first in `PATH` (the `gh` stub of the #16 section, L274-301,
  logs its arguments and prints fixtures); `tests/squads_apart.sh` L56-58 has a `gh` stub that
  logs one tab-separated line per call. The #16 checks of `comments.py` (AC1-AC15, AC21) run
  `squad/comments.py` itself.

What the brief got wrong, read on `07370e7` before #24 and #31 merged:

- "7 SOUL.md files": there are **8** with `gh` calls today. #31 added calls to
  `squad/bots/discovery/SOUL.md` (L16, L17, L19), and new ones to gatekeeper (L17, L18, L20) and
  release (L15, L17, L18, L20).
- `squad/apply.sh:27` is now `squad/apply.sh:82` (#24 added the automation renaming above it).
- Two more written calls the brief does not list: `squad/labels.yaml` L1 (a comment naming
  `gh label create --force`) and the escalation step of `COMMON.md` L36 (`--add-label`).
- New verbs needed beyond the brief's list, because of #31: edit an issue's body
  (`gh issue edit --body-file`), close an issue as completed, and list every open issue with its
  labels and body.
- `squad/comments.py:75` and the 10 prechecks of `squad/automations.yaml` are as the brief says.

## User story

As a maintainer of the kit, I want every forge call of the squad to go through one helper with
forge-neutral verbs, GitHub behind it for now, so that adding GitLab later means writing one
backend and its tests, not a second copy of every bot instruction, and so that squads running
on GitHub today see no change at all.

## Acceptance criteria

Terms used below:

- **the helper**: `squad/forge.py`, a `python3` script. **The rendered helper**:
  `<home>/forge.py`, its copy in a rendered squad home, next to `<home>/forge.json` and
  `<home>/comments.py`.
- **the fake gh**: an executable `gh` first in `PATH` that appends one record per call to a log
  (each argument on its own line, then a line `---END---`, so an argument holding spaces stays
  one argument), prints a fixture on stdout and exits with a fixture exit code (0 by default).
  "The gh argv" below is the list of arguments it received, without `gh` itself.
- **a GitHub home**: a folder holding a copy of the helper and of `squad/comments.py`, and a
  `forge.json` holding exactly `{"type": "github", "url": "https://github.com"}`.
- `R` is `o/r`. Every criterion runs in `tests/test.sh` (or a file it sources), with no network.

### The helper's verbs

1. **Grammar.** The helper is called `python3 <dir>/forge.py <verb> -R <owner>/<name> [args]`:
   the verb first, then `-R` and the repo, then the verb's arguments in the order given below.
   The repo must fully match `[\w.-]+/[\w.-]+` with neither part `.` or `..` (the rule of
   `comments.py`). `<n>` (an issue or change request number) and `<run-id>` must fully match
   `[1-9][0-9]*`. Every option value is one argument and must not start with `-`. Labels (in
   `--with`, `--without`, `--any`, `--label`, `--add`, `--remove`) are comma-separated lists of
   names, each non-empty and holding no whitespace, no `"` and no `,`.

2. **Each verb makes exactly the gh call of today.** Given a GitHub home and the fake gh,
   when each line of this table runs,
   then the gh argv recorded is exactly the right-hand column, as one single call, and the
   helper's stdout, stderr and exit code are exactly the fake gh's (fixture text printed
   unchanged, byte for byte; exit codes 0, 1 and 8 passed through):

   | Helper call | gh argv |
   |---|---|
   | `issue-next -R o/r --with factory:intake --without factory:in-progress` | `issue list -R o/r --state open --search "label:factory:intake -label:factory:in-progress" --json number -q .[0].number` |
   | `issue-next -R o/r --with factory:ready-for-spec,factory:spec-changes --without factory:in-progress` | `issue list -R o/r --state open --search "label:factory:ready-for-spec,factory:spec-changes -label:factory:in-progress" --json number -q .[0].number` |
   | `issue-count -R o/r --with factory:needs-human --any human:go,human:no-go` | `issue list -R o/r --state open --label factory:needs-human --json labels -q "[.[] \| select(any(.labels[]; .name == \"human:go\" or .name == \"human:no-go\"))] \| length"` |
   | `issue-list -R o/r` | `issue list -R o/r --state open --limit 1000 --json number,labels,body` |
   | `issue-search -R o/r --label support --search "export csv"` | `issue list -R o/r --label support --search "export csv"` |
   | `issue-search -R o/r --label support` | `issue list -R o/r --label support` |
   | `issue-view -R o/r 7` | `issue view 7 -R o/r --json number,title,body,author,labels,state` |
   | `issue-labels -R o/r 7 --add factory:in-progress` | `issue edit 7 -R o/r --add-label factory:in-progress` |
   | `issue-labels -R o/r 7 --remove factory:spec-review,factory:in-progress --add factory:gate` | `issue edit 7 -R o/r --remove-label factory:spec-review,factory:in-progress --add-label factory:gate` |
   | `issue-labels -R o/r 7 --remove human:go` | `issue edit 7 -R o/r --remove-label human:go` |
   | `issue-body -R o/r 7 --body-file /tmp/b.md` | `issue edit 7 -R o/r --body-file /tmp/b.md` |
   | `issue-close -R o/r 7 --reason not-planned` | `issue close 7 -R o/r --reason "not planned"` |
   | `issue-close -R o/r 7 --reason completed` | `issue close 7 -R o/r --reason completed` |
   | `cr-view -R o/r 9` | `pr view 9 -R o/r --json number,title,body,author,labels,state,headRefName,isDraft` |
   | `cr-diff -R o/r 9` | `pr diff 9 -R o/r` |
   | `cr-checks -R o/r 9` | `pr checks 9 -R o/r` |
   | `cr-checks -R o/r 9 --watch` | `pr checks 9 -R o/r --watch` |
   | `cr-ready -R o/r 9` | `pr ready 9 -R o/r` |
   | `cr-merge -R o/r 9 --method rebase` | `pr merge 9 -R o/r --rebase --delete-branch` |
   | `cr-create -R o/r --base main --head factory/33-forge-helper --title "docs: add spec for #33" --body-file /tmp/pr.md --draft` | `pr create -R o/r --base main --head factory/33-forge-helper --title "docs: add spec for #33" --body-file /tmp/pr.md --draft` |
   | `cr-create -R o/r --base main --head factory/33-x --title T --body-file /tmp/pr.md` | `pr create -R o/r --base main --head factory/33-x --title T --body-file /tmp/pr.md` |
   | `release-create -R o/r v1.2.3 --notes-file /tmp/n.md` | `release create v1.2.3 -R o/r --notes-file /tmp/n.md` |
   | `run-watch -R o/r 4242` | `run watch 4242 -R o/r` |
   | `label-create -R o/r factory:gate --color 5319e7 --description "Checkpoint: the gatekeeper applies the policy"` | `label create factory:gate -R o/r --color 5319e7 --description "Checkpoint: the gatekeeper applies the policy" --force` |

   (Quotes in the table delimit one argument; they are not part of it. `\|` is `|`.)
   Also: `issue-next` with three `--with` labels joins them with `,` after `label:`;
   `issue-count` with one `--any` label gives `select(any(.labels[]; .name == "<l>"))`, and with
   more, one `.name == "<l>"` per label joined by ` or `, in the order given; `cr-merge` accepts
   `--method merge`, `rebase` or `squash` and passes `--merge`, `--rebase` or `--squash`;
   `label-create --description ""` passes an empty description argument.

3. **Trusted comments go through the helper, with the same trust rule.** Given a GitHub home
   and the fake gh serving the fixtures of the #16 section of `tests/test.sh`,
   when `forge.py comments -R o/r issue 7` and `forge.py comments -R o/r pr 7` run,
   then their stdout, stderr, exit code and gh log are byte-identical to those of
   `comments.py -R o/r issue 7` and `comments.py -R o/r pr 7` on the same fixtures, for at least:
   a mix of trusted and untrusted authors, no trusted comment, a gh failure (exit 1) and an
   invalid JSON page. `squad/comments.py` is byte-identical to its version on `main` at
   `2d6397d`, and every check of the #16 section of `tests/test.sh` passes unchanged except the
   two AC16 checks "commands" and "views" (their expected text changes, criterion 11).

4. **Usage errors call nothing.** Given a GitHub home and the fake gh,
   when the helper runs with: no argument; an unknown verb (`issue-delete`); no `-R`; `-R` not
   right after the verb; a bad repo (`o`, `o/r/x`, `../r`); a bad number (`0`, `07`, `-1`, `x`);
   a missing required option (`issue-body` without `--body-file`, `cr-create` without `--base`);
   an unknown option (`cr-diff -R o/r 9 --color`); an option value starting with `-`
   (`--title -x`); a bad label (`--add "a b"`, `--add 'a"b'`, `--with ""`); `issue-labels` with
   neither `--add` nor `--remove`; `--reason later`; `--method fast`; a tag that does not fully
   match `v[0-9]+\.[0-9]+\.[0-9]+` (`1.2.3`, `v1.2`); a colour that is not 6 hex digits
   (`ff00`, `#5319e7`); or an extra argument,
   then it exits with status 2, stdout is empty, stderr's first line starts with `forge: ` and
   the next line is a usage line starting with `usage: forge.py`, and the fake gh log is empty.

5. **The forge comes from the config, never guessed.** Given the fake gh and a folder holding a
   copy of the helper,
   when a valid call (`cr-diff -R o/r 9`) runs with, next to the helper: no `forge.json`; a
   `forge.json` that is not valid JSON; one that is not an object; one with no `type`; one with
   `type` `gitlab`, `forgejo`, `GitHub` or `""`; or one with `type` `github` and `url`
   `https://github.example.com`, `http://github.com` or `https://github.com/`,
   then it exits with status 3, stdout is empty, stderr is one line that starts with `forge: `,
   names the `forge.json` path, and for an unknown type names that type and the supported list
   (`github`), and the fake gh log is empty: nothing falls back to GitHub.
   Arguments are checked first: a usage error with a bad `forge.json` exits 2 (criterion 4).

6. **The helper is safe to run.** `squad/forge.py` starts with `#!/usr/bin/env python3`, is
   executable, imports only the standard library, and passes the no-shell scan of `comments.py`
   (#16 AC14: no `shell=True`, `os.system`, `os.popen`, `sh -c` or string command). At run time,
   gh is started with an argv list (the #16 AC14 run-time check applied to the helper), with
   stdin, stdout and stderr inherited, so `cr-checks --watch` and `run-watch` stream their
   output. When `gh` cannot be started (not on `PATH`), the helper exits with status 1 and a
   `forge: ` line on stderr.

### Config and render

7. **One config key, GitHub by default.** `.factory/project.yaml` accepts an optional mapping
   `forge` with two optional keys, `type` and `url`. Absent, `null` or blank values take the
   defaults `github` and `https://github.com`.
   Given the example project (no `forge` key), and the same with
   `forge: {type: github, url: https://github.com}`,
   when each is rendered with `render.py`,
   then `<out>/forge.json` is exactly the bytes `{"type": "github", "url": "https://github.com"}`
   followed by one newline, `<out>/forge.py` is byte-identical to `squad/forge.py` with mode
   0755, and `<out>/comments.py` is still shipped as today. The template render
   (`templates/.factory`) gives the same `forge.json`.

8. **A wrong forge stops the render.**
   Given the example project with `forge` set to: `{type: gitlab}`, `{type: GitHub}`,
   `{type: github, url: https://gitlab.example.com}`, `{type: github, url: http://github.com}`,
   `{type: github, url: "https://github.com/"}`, `{type: github, extra: 1}`, the string `github`,
   or a list,
   when it is rendered with `render.py` into a folder that does not exist,
   then it exits with status 1, stderr is one line starting with `render: ` that names `forge`
   (and, for an unknown type, the type given and the supported list `github`), and the folder
   still does not exist. Only `github` is supported, and for it only `https://github.com`.

### The squad uses only the helper

9. **No direct `gh` left in `squad/`.** Given the kit,
   when every file under `squad/` other than `squad/forge.py` and `squad/comments.py` is scanned
   (every `.md`, `.yaml`, `.sh` and `.py` file, and `squad/render.sh`, `squad/update.sh`,
   `squad/apply.sh`), and so is every rendered `bots/*/SOUL.md`, `automations.yaml`,
   `labels.yaml` and `FLOW.md` of the example render,
   then no line holds the word `gh` followed by one space and a lowercase letter (the regex
   `(?<![\w.-])gh [a-z]`) or the string `"gh"` or `'gh'`.
   Controls: the scan fails on a copy of the rendered dev SOUL with the line
   `Then run gh pr merge 3.` appended, and on a copy of `squad/apply.sh` with
   `subprocess.run(["gh", "api"])` appended; it passes on the line
   ``Never read comments another way (another `gh` command, the API, the web page).``

10. **Prechecks: same gh call, same verdict.** Given the example rendered into `$TMP/out` and
    the fake gh,
    when each of the 10 rendered prechecks runs with `bash -c '<precheck>'`,
    then each precheck starts with `python3 $TMP/out/forge.py ` and holds
    `-R yoanbernabeu/la-douloureuse ` (the existing "every precheck targets the repo" check passes
    unchanged), the fake gh is called exactly once, with exactly the argv of today:

    | Automation | gh argv |
    |---|---|
    | Triage feedback | `issue list -R <repo> --state open --search "label:support -label:support:triaged" --json number -q .[0].number` (with the example's `support_label`) |
    | Qualify new topics | same, `--search "label:factory:intake -label:factory:in-progress"` |
    | Write or fix specs | same, `--search "label:factory:ready-for-spec,factory:spec-changes -label:factory:in-progress"` |
    | Review specs | same, `--search "label:factory:spec-review -label:factory:in-progress"` |
    | Checkpoints | same, `--search "label:factory:gate -label:factory:in-progress"` |
    | Relay human decisions | `issue list -R <repo> --state open --label factory:needs-human --json labels -q "[.[] \| select(any(.labels[]; .name == \"human:go\" or .name == \"human:no-go\"))] \| length"` |
    | Write acceptance tests | same as the first row, `--search "label:factory:ready-for-tests -label:factory:in-progress"` |
    | Implement | same, `--search "label:factory:ready-for-dev -label:factory:in-progress"` |
    | Code review | same, `--search "label:factory:in-review -label:factory:in-progress"` |
    | Ship | same, `--search "label:factory:ready-to-release -label:factory:in-progress"` |

    and its exit status is the one of today's precheck: for the nine search prechecks, 0 when the
    fake gh prints `12`, non-zero when it prints nothing and exits 0, non-zero when it prints
    nothing and exits 1; for "Relay human decisions", 0 when it prints `2`, non-zero when it
    prints `0`, non-zero when it prints nothing and exits 1.
    The automations' `bot`, `name`, `trigger` and `prompt` are unchanged: in
    `squad/automations.yaml`, only the 10 `precheck` values and the L2 comment differ from `main`
    at `2d6397d` (checked in the PR review, like spec #24 criterion 2; `tests/test.sh` pins the
    10 names and bots as today).

11. **The instructions name the helper's calls.** Given the example rendered into `$TMP/out`
    (`H` is `$TMP/out`, `R` is `yoanbernabeu/la-douloureuse`),
    then every rendered SOUL but the foreman's holds, in its shared rules:
    - `python3 H/forge.py comments -R R issue <n>` and `python3 H/forge.py comments -R R pr <n>`
      in the "Comments: trusted authors only" section (replacing the `comments.py` calls; the
      rest of #16 AC16 holds: OWNER, MEMBER, COLLABORATOR, hidden, "only this way");
    - `python3 H/forge.py issue-view -R R <n>` and `python3 H/forge.py cr-view -R R <n>`;
    - the lock `python3 H/forge.py issue-labels -R R <n> --add factory:in-progress`;
    - the hand-over `python3 H/forge.py issue-labels -R R <n> --remove <your-label>,factory:in-progress --add <next-label>`;
    - the escalation `python3 H/forge.py issue-labels -R R <n> --remove factory:in-progress --add factory:needs-human`;
    - a sentence saying that every label change on an issue goes through `issue-labels`.

    And each role SOUL holds the helper call that replaces its `gh` call:
    - dev: `cr-checks -R R <pr> --watch` and `cr-ready -R R <pr>`;
    - discovery: `issue-view -R R <t>`, `issue-body -R R <t> --body-file <file>`,
      `issue-close -R R <n> --reason not-planned`;
    - foreman: `label-create` (as what `apply.sh` runs);
    - gatekeeper: `issue-close -R R <t> --reason not-planned`, `issue-view -R R <t>`,
      `issue-list -R R`, `issue-close -R R <s> --reason not-planned`;
    - po: `issue-search -R R --label support --search <words>` (`support` is the example's
      `support_label`: the source writes `--label {{support_label}}`);
    - release: `cr-merge -R R <pr> --method rebase` (the example's `release.merge`),
      `release-create -R R vX.Y.Z --notes-file <file>`, `run-watch -R R <run-id>`,
      `issue-close -R R <t> --reason completed`, `issue-view -R R <t>`, `issue-list -R R`,
      `issue-close -R R <s> --reason completed`;
    - review: `cr-diff -R R <pr>` and `cr-checks -R R <pr>`;
    - spec-review: `cr-diff -R R <n>` and `cr-view -R R <n>`;
    - spec: `cr-create -R R --base main --head factory/<n>-<slug> --title <title> --body-file <file> --draft`
      (`main` is the example's `release.branch`: the source writes `--base {{release_branch}}`,
      as `squad/bots/spec/SOUL.md` L21 opens the draft PR "to `{{release_branch}}`" today),
      in the step that opens the draft PR with `Closes #<n>` in its description;

    each prefixed by `python3 H/forge.py `. Every #31 check of `tests/close_feedback.sh`
    still holds with the helper's calls in place of the `gh` ones (same order: the topic is
    closed before `issue-list`; same reasons; discovery's close appears exactly once, in the
    not-confirmed paragraph; step 5 still reads the body and writes it back with
    `--body-file`), and the #16 AC18 scan still passes on every rendered SOUL.
    Given the example project with `release: {branch: develop, merge: squash}` and
    `support_label: feedback`, rendered into `$TMP/out2` (`H2` is `$TMP/out2`),
    when the rendered SOULs are read,
    then the spec SOUL holds `python3 H2/forge.py cr-create -R R --base develop --head factory/<n>-<slug>`
    and no `--base main`, the release SOUL holds `python3 H2/forge.py cr-merge -R R <pr> --method squash`
    and no `--method rebase`, and the po SOUL holds
    `python3 H2/forge.py issue-search -R R --label feedback --search <words>` and no `--label support `.

12. **apply.sh creates the labels through the helper, with the same calls.** Given a home
    rendered by `render.sh`, the Orca stub and the `gh` stub of `tests/squads_apart.sh`,
    when `apply.sh` runs,
    then the `gh` log holds, in the order of `labels.yaml`, one
    `gh label create <name> -R <repo> --color <color> --description <description> --force` per
    label and nothing else from `gh`, and `apply.sh` prints and exits as today.
    Given a rendered home whose `forge.py` was removed,
    when `apply.sh` runs,
    then it installs no SOUL.md, makes no `gh` call, prints on stderr a line starting with
    `apply.sh: ` that names the missing `forge.py` and `render.sh`, and exits with status 1.
    `tests/squads_apart.sh` passes unchanged.

13. **Everything else passes.** `bash tests/test.sh` passes, with every existing check
    unchanged except those this spec names (the two AC16 checks of criterion 3, and the
    `tests/close_feedback.sh` checks whose expected text moves from `gh` to the helper,
    criterion 11), and with at least one check per verb of criterion 2.

## Out of scope

Hard limits:

- Any GitLab or Forgejo backend, and any `type` other than `github` in `forge.json` or
  `.factory/project.yaml`. GitHub Enterprise (a `github` type with another URL) too.
- A trust rule for GitLab: `comments.py` keeps GitHub's (`OWNER`, `MEMBER`, `COLLABORATOR`).
- `templates/.github/workflows/` (the `factory-guard` CI workflow): GitHub Actions by nature.
- Orca's own GitHub triggers and connectors.
- `install/` (`gh-login.sh`, `bootstrap.sh`): forge-specific setup done once by a human.
- A `forge` command on `PATH`, or any new step in `update.sh` or `install/`.

Also not in this topic:

- The forge actions the instructions do not write as a command today, other than opening a
  change request: posting a comment on an issue or a PR, opening an issue (discovery's
  opportunities), closing a PR (gatekeeper's No-go), listing workflow runs to find a run id.
  The bots keep doing them as today. A GitLab topic will need verbs for them.
- Changing what any bot does, in which order, or with which labels: only the way a written
  command is spelled changes.
- `docs/` beyond the new `forge` row of `docs/configuration.md` (no doc page writes a bot's `gh`
  command today), and `CHANGELOG.md` (written at release).

## Technical impact

- **Every written `gh` call in `squad/` today**, all moved to the helper (`grep -rn 'gh '
  squad/` on `2d6397d`, plus the `--add-label` of COMMON L36):
  - `squad/automations.yaml`: the 10 prechecks, L15-17 (Triage feedback), L23-25, L31-33,
    L39-41, L47-49, L55-57 (Relay human decisions: `--label factory:needs-human --json labels
    -q ...`), L63-65, L71-73, L79-81, L87-89. The comment at L2 ("a free `gh` call") is
    reworded to name the helper.
  - `squad/bots/COMMON.md`: L25-26 (`comments.py` issue/pr), L29 (`gh issue view ... --json
    number,title,body,author,labels,state`, `gh pr view ... --json
    number,title,body,author,labels,state,headRefName,isDraft`), L33 (lock, `gh issue edit <n>
    --add-label factory:in-progress`), L35 (hand-over), L36 (escalation `--add-label
    factory:needs-human`). L9 ("Tools: `gh` ...") names the helper as the way to the forge.
  - `squad/bots/dev/SOUL.md`: L14 (`gh pr checks --watch`), L16 (`gh pr ready`).
  - `squad/bots/discovery/SOUL.md`: L16 (`gh issue view <t> -R {{repo}} --json body`), L17
    (`gh issue edit <t> -R {{repo}} --body-file <file>`), L19 (`gh issue close <n> -R {{repo}}
    --reason "not planned"`).
  - `squad/bots/foreman/SOUL.md`: L10 (`gh label create --force`).
  - `squad/bots/gatekeeper/SOUL.md`: L15 (`gh issue close --reason "not planned"`), L17
    (`gh issue view`), L18 (`gh issue list ... --limit 1000 --json number,labels,body`), L20
    (`gh issue close <s> ... "not planned"`).
  - `squad/bots/po/SOUL.md`: L10 (`gh issue list --label {{support_label}} --search ...`).
  - `squad/bots/release/SOUL.md`: L10 (`gh pr merge <pr> --{{merge}} --delete-branch`), L12
    (`gh release create vX.Y.Z --notes-file ...`), L14 (`gh run watch`), L15 (`gh issue close <t>
    ... --reason completed`), L17 (`gh issue view`), L18 (`gh issue list`), L20 (`gh issue close
    <s> ... --reason completed`).
  - `squad/bots/review/SOUL.md`: L9 (`gh pr diff`, `gh pr checks`).
  - `squad/bots/spec-review/SOUL.md`: L9 (`gh pr diff`, `gh pr view ... --json ...`).
  - `squad/bots/spec/SOUL.md`: L21, the draft PR opened without a written command: the
    `cr-create` call is written there.
  - `squad/apply.sh`: L82 (`gh label create "$name" -R "$repo" --color "$color" --description
    "$desc" --force`) becomes `python3 "$OUT/forge.py" label-create -R "$repo" "$name" --color
    "$color" --description "$desc"`, after a check that `$OUT/forge.py` exists (criterion 12).
  - `squad/labels.yaml`: L1, a comment naming `gh label create --force`.
  - `squad/comments.py`: L75 (`gh api --paginate`). Unchanged: it is the GitHub backend of the
    `comments` verb, and the only file besides `forge.py` allowed to call `gh`.
  - `squad/FLOW.md` L5 ("a `gh` precheck"): reworded to name the helper (not a call, but it
    would mislead).
- **Calls that change on purpose, with the same effect on GitHub:**
  - `-R <repo>` is now always passed. Today these calls rely on the current directory's repo
    (COMMON L33, L35; dev L14, L16; foreman L10; gatekeeper L15; po L10; release L10, L12, L14;
    review L9; spec-review L9's `gh pr diff`). The bots run them in the reference clone or a
    worktree of `{{repo}}`, so the repo is the same.
  - The number is now always passed: `gh pr checks`, `gh pr ready`, `gh pr diff` and the
    gatekeeper's topic close name the PR or issue instead of the current branch's.
    `gh run watch` takes the run id instead of an interactive choice the bots cannot make.
  - Discovery reads a body with the full `issue-view` field set (`number,title,body,author,
    labels,state`) instead of `--json body`: a superset, the body is the same.
- **New files:**
  - `squad/forge.py`: the helper, `python3`, standard library only (like `comments.py`). It
    parses the arguments (criterion 1), reads `forge.json` from its own folder, picks the
    backend for `type` (only `github`), builds the `gh` argv of criterion 2 and runs it with
    `subprocess` and an argv list, stdio inherited, returning gh's exit code. Exit codes: 2 usage
    error, 3 config error, 1 when gh cannot start, otherwise gh's. The `comments` verb runs the
    `comments.py` next to it with the same arguments (`-R <repo> issue|pr <n>`). The backends are
    kept apart in the file (one function, or one small class, per forge) so a GitLab backend is
    an addition, not an edit of the GitHub one; the JSON shapes the bots read (`issue-view`,
    `cr-view`, `issue-list`) are GitHub's field names, the contract a future backend maps to.
  - `<home>/forge.py` and `<home>/forge.json`, written by `render.py` next to `comments.py`.
- **Config key and format:** in `.factory/project.yaml`, optional:
  ```yaml
  forge:
    type: github              # the only supported type for now
    url: https://github.com   # the instance URL; for github, only https://github.com
  ```
  Absent, `null` or blank fields take the defaults. `render.py` validates it (criterion 8) and
  writes `<out>/forge.json`: `json.dumps({"type": ..., "url": ...})` plus a newline, keys in this
  order. Existing profiles have no `forge` key and keep working unchanged.
- **`squad/render.py`**: validate `forge` in `load_project` (before anything is written), add
  the copy of `forge.py` (mode 0755) and the write of `forge.json` next to the copy of
  `comments.py` (L271-272), and list both in the module docstring.
- **`templates/.factory/project.yaml`**: a commented `forge` block with the defaults, in a
  "--- The forge ---" section. **`docs/configuration.md`**: one `forge` row in the project
  table. **`README.md`, `docs/`**: no other change.
- **Tests** (written by the tests bot): new checks in `tests/test.sh` or a new file it sources
  (`tests/forge_helper.sh`, following `tests/close_feedback.sh`), and the updates named in
  criteria 3, 11 and 13 to `tests/test.sh` (#16 AC16 "commands" and "views") and
  `tests/close_feedback.sh` (cases `ac1`, `ac2`, `ac2-order`, `ac5`, `ac5-order`, `ac6`, `ac8`,
  `ac9` and the controls built on them, whose expected text names `gh issue close`, `gh issue
  view`, `gh issue edit` and the `gh issue list` lookup).
- **Dependencies:** **none added.** The helper uses the Python standard library only; `gh` is
  already required on the server and stays the only thing that talks to GitHub. `render.py`
  keeps using PyYAML as today.
- **Stored data:** no change of format for existing data. One new optional profile key and one
  new rendered file (`forge.json`), recreated on every render.

## Risks

- **`self-change` (applies):** the PR changes `squad/` (every bot's shared rules, eight SOUL.md
  files, the prechecks, `apply.sh`, `render.py`) and `templates/.factory/project.yaml`, which
  every installed squad receives with the next kit update. A human reads the diff.
- **`large-diff` (likely):** about 20 files, a new script and its tests; with the parity tests
  the diff may pass 1000 lines. The gatekeeper checks it at the size checkpoint.
- **`security` (applies, watch):** the helper becomes the single entry point of every
  authenticated forge call the squad writes, and its arguments come from bots that read
  untrusted issues. Guards: no shell, an argv list, strict validation of the repo, numbers,
  labels, tags and colours, no option value starting with `-` (no flag injection), and no call
  at all on a usage or config error (criteria 4-6). The trust rule of comments is unchanged
  (criterion 3). The new instance URL is not followed or fetched in this topic: for `github`
  only `https://github.com` is accepted.
- **Silent wrong forge (watch):** a typo in `forge.type` must never end up calling GitHub.
  `render.py` refuses it, and the helper refuses it again at run time (criteria 5 and 8).
- **Squads between update and sync (watch):** after `update.sh apply`, the automations in Orca
  keep their old `gh` prechecks until the foreman's sync re-creates them from the new
  `automations.yaml`; render runs first in the sync, so `forge.py` exists before any new
  precheck uses it. Both forms make the same `gh` call, so nothing is lost meanwhile.
- **Behaviour drift on GitHub (watch):** the parity table (criteria 2 and 10) pins every `gh`
  argv; the review checks that the table matches the lines listed in "Technical impact".
- **`new-dependency` (does not apply):** no new runtime dependency.
- **`user-data` (does not apply):** no stored data format changes; the new `forge` key is
  optional and absent from every existing profile, which renders as today.

## Open questions

None.
