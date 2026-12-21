# Spec #76: install a squad on a GitLab project

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/76. PO brief:
https://github.com/yoanbernabeu/agentic-squad/issues/76#issuecomment-7903828831. Human decision:
**Go**, given by Yoan in Orca, relayed by po
(https://github.com/yoanbernabeu/agentic-squad/issues/76#issuecomment-7904103596) and applied by
the gatekeeper (https://github.com/yoanbernabeu/agentic-squad/issues/76#issuecomment-7904124859),
with two answers that bind this spec:

1. **Token: both, depending on the case.** A **project access token** where the instance offers
   one (self-managed GitLab, any tier; gitlab.com Premium or Ultimate), and the **personal access
   token of a bot account that is a Developer member** of the project where it does not
   (gitlab.com Free). Smallest scopes that work. The token never reaches the repo, the logs, a
   command's output or a bot's comment.
2. **In this topic:** GitLab issue templates (`templates/.gitlab/issue_templates/`), the template
   `templates/.factory/project.yaml` comment and the default protected paths for `.gitlab/` and
   `.gitlab-ci.yml`, and the `squad/update.sh` report listing `templates/.gitlab/` files.

#45 ([spec](45-gitlab-backend.md)) made the forge helper talk to GitLab; #46
([spec](46-gitlab-ci-guard.md), "Split in two" and "Out of scope") shipped the GitLab CI guard and
handed this topic the rest: forge choice and URL at install, `glab` install and sign-in, tokens,
issue templates, `README.md` and `docs/`, the template profile, the `update.sh` report.

How the code is today (checked on `main` at `d487ebe`, v0.23.0):

- `install/bootstrap.sh` (run as root) installs `gh` from GitHub's apt repository in step 3
  (`# --- 3. GitHub CLI`, not pinned, no checksum: apt's signed repository), a pinned and
  checksum-checked yq v4 through the function `install_yq` (lines `install_yq() {` … `}`,
  `YQ_VERSION`, `YQ_SHA256_AMD64`, `YQ_SHA256_ARM64`, `YQ_BIN`), and a pinned Orca server checked
  with `sha256sum --check` (step 5, version stamp `/opt/orca-server/.version`). It copies
  `gh-login.sh` from its own folder into `/home/orca/` (owner `orca`, mode 0755), and ends with a
  "Still to do" message naming `gh-login.sh`. It knows nothing about GitLab.
- **`install/bootstrap.sh` is frozen byte for byte**: its sha256 is a line of
  `tests/fixtures/files.sha256` (`df35f38a…53a4e2fb`), checked by `tests/agent_per_role.sh`
  "#38 AC17" and "#38 AC23" through `tests/snapshot_diff.py file`. Changing it breaks those checks.
  So this spec leaves it unchanged and puts every GitLab server step in two **new** scripts.
- `install/gh-login.sh` (run as the `orca` user) reads the token with `read -rsp`, pipes it to
  `gh auth login --hostname github.com --with-token`, runs `gh auth setup-git`, checks push access
  with `gh api repos/<repo> --jq .permissions.push` (advice only, a `⚠️` line, never stops), sets
  the git identity when unset and ends with `✅ GitHub signed in.`. Tested by
  `tests/bot_account.sh` with a fake `gh` that logs its argv and stdin (`ba_run`, `ba_stdin_is`).
- `squad/render.py` `forge_of` accepts `forge: {type: gitlab, url: ...}` (url required, checked
  by `forge.py`'s `gitlab_url_ok`: `https://<host>[:<port>][/<path>]`, port 1-65535, no trailing
  `/`, user, query or fragment; `http://` refused), accepts a nested `repo`
  (`group/subgroup/.../project`) for GitLab, and writes `<out>/forge.json`
  (`{"type": "gitlab", "url": "..."}`). Its default `paths.protected` is
  `[".github/", ".factory/"]` (`render.py`, `protected = paths.get("protected") or …`).
- `squad/forge_gitlab.py` calls `glab api --hostname <host[:port]> <url>/api/v4/...` (the host is
  `urllib.parse.urlsplit(url).netloc`, the call carries the full URL), with no token or env of its
  own: it relies on `glab`'s stored sign-in for that host. Every verb has a GitLab version except
  `issue-stale` and `issue-locked-at`, which exit 3 with
  `GitLab is not supported, the check runs on GitHub only` (`forge.py`, `GITHUB_ONLY`).
- `squad/apply.sh` creates labels through `forge.py label-create`, so it already works on GitLab.
- `.claude/skills/install-squad/SKILL.md`: 9 steps, GitHub only (a GitHub repo, `gh api` to read
  the profile, `gh-login.sh`, `git clone https://github.com/<repo>.git`).
- `squad/update.sh`: its report has the sections "The squad…" (`squad/`), "Your repo: copy these
  by hand, from templates/ to the root of the repo" (`templates/\.github/`), "Your profile…"
  (`templates/\.factory/`), "The server…" (`install/`), and counts "Other files" outside
  `squad/`, `templates/`, `install/`. A changed `templates/.gitlab/` file falls in no section and
  is not counted.
- `templates/.gitlab/` holds only `factory-guard.gitlab-ci.yml` (#46). Its header says: copy it as
  `.gitlab/factory-guard.gitlab-ci.yml`, add `include: - local: .gitlab/factory-guard.gitlab-ci.yml`
  to `.gitlab-ci.yml`, and on GitLab add `.gitlab/` and `.gitlab-ci.yml` to `paths.protected`.
- `templates/.factory/project.yaml`: `repo:` commented `GitHub "owner/name"`, active
  `paths.protected: [.github/, .factory/]`, and a commented `forge:` block saying "Only GitHub is
  supported for now". The template is rendered by many existing checks and frozen in
  `tests/fixtures/render.before-38.sha256` (profile `template`): its **active values** must not
  change, or those snapshots break.
- `README.md` and `docs/` (`quick-start.md`, `manual-setup.md`, `configuration.md`) cover GitHub
  only; the site (`site/`) reads every `docs/*.md` but lists pages in `site/src/data/site.mjs`, so
  this spec adds sections to existing pages, no new page.

## User story

As an owner whose project lives on GitLab (gitlab.com or a self-hosted instance), I want the
install to ask GitHub or GitLab, install and sign in `glab` for my instance with a least-privilege
token, and tell me how to add the GitLab guard, so that I can run a squad on my GitLab project end
to end, while an owner who answers "GitHub" gets exactly today's install.

## Acceptance criteria

All criteria are checked by `bash tests/test.sh`, offline, in a new section `tests/gitlab_install.sh`
(added to `T_SECTIONS` and `T_GROUPS` of `tests/test.sh`), with fakes first in `PATH` for `uname`,
`curl`, `glab`, `git` where needed, `HOME` a fresh temporary directory, and the fake token
`tok_SECRET_76` (a string that appears nowhere in the kit). "The kit" is the checked-out repo.

### GitHub stays as it is

1. **Given** the kit after this change, **when** `tests/test.sh` runs, **then** every check that
   existed on `main` at `d487ebe` still passes, and no existing file under `tests/` changes except
   `tests/test.sh`, whose only changes are the `gitlab_install` entries in `T_SECTIONS` and
   `T_GROUPS` (and the comment listing the sections).
2. **Given** a new fixture `tests/fixtures/github-install.before-76.sha256`, produced once with
   `sha256sum` from `main` at `d487ebe`, holding exactly these lines in this order:
   `install/bootstrap.sh`, `install/gh-login.sh`, `templates/.github/ISSUE_TEMPLATE/feedback.yml`,
   `templates/.github/ISSUE_TEMPLATE/new-topic.yml`,
   `templates/.github/workflows/factory-guard.yml`, **when** `sha256sum -c --strict` runs on it
   from the kit root, **then** it passes: the GitHub install files are byte for byte unchanged.
3. **Given** `install/bootstrap.sh`, **when** it is grepped, **then** it holds no `glab`, no
   `gitlab` (any case) and no `install_glab`: the GitHub server install neither downloads nor
   mentions `glab`.
4. **Given** `.claude/skills/install-squad/SKILL.md` on `main` at `d487ebe`, frozen once as
   `tests/fixtures/skill.before-76.md`, **when** its lines are compared with the new skill's,
   **then** every line of the frozen copy, except the `description:` line of the front matter,
   appears in the new skill **in the same order** (the new skill only adds lines; blank lines
   count as lines). The new skill still says `Keep a checklist (a todo list) of the 9 steps`.
5. **Given** the example profile (`examples/la-douloureuse/.factory`) and the template profile
   (`templates/.factory`), **when** each is rendered with `squad/render.py`, **then** the output
   is the same as before (the existing snapshots `render.before-54`, `render.before-38.sha256` and
   `45-github-render.*` pass unchanged), and `forge.json` is
   `{"type": "github", "url": "https://github.com"}`.
6. **Given** `templates/.factory/project.yaml` before (frozen once as
   `tests/fixtures/project.template.before-76.yaml`) and after, **when** both are loaded with
   PyYAML, **then** the two mappings are equal: only comments change.

### Installing glab (new `install/glab-install.sh`, run as root, GitLab only)

7. **Given** `install/glab-install.sh`, **when** it is read, **then** it starts with
   `#!/usr/bin/env bash`, has `set -euo pipefail`, defines at top level
   `GLAB_VERSION="X.Y.Z"` (three whole numbers), `GLAB_SHA256_AMD64` and `GLAB_SHA256_ARM64`
   (64 lowercase hex characters each, different from each other), `GLAB_BIN="/usr/local/bin/glab"`
   and `GLAB_STAMP="/usr/local/share/agentic-squad/glab.version"`, and a function from the line
   `install_glab() {` to the next line `}`, called once at top level, unconditionally (no `|| true`,
   no `;`/`&` after it). `bash -n` passes. Its header says it is run as root, only for a GitLab
   project, after `bootstrap.sh`.
8. **Given** the function `install_glab` extracted as `tests/test.sh` extracts `install_yq`, with a
   fake `uname -m` answering `x86_64`, a fake `curl` that logs its URL and writes a fixture
   `.tar.gz` holding `bin/glab` (a small script), the two sha256 variables set to the fixture
   archive's and another value, `GLAB_BIN` and `GLAB_STAMP` in the sandbox, **when** it runs,
   **then** it exits 0; `curl` was called once, with
   `https://gitlab.com/gitlab-org/cli/-/releases/vX.Y.Z/downloads/glab_X.Y.Z_linux_amd64.tar.gz`
   (`X.Y.Z` the sandbox's `GLAB_VERSION`) and `-fsSL`; `GLAB_BIN` is the archive's `bin/glab`,
   byte for byte, mode 0755; `GLAB_STAMP` holds exactly one line, `<version> <archive sha256>`.
9. **Given** the same with `uname -m` answering `aarch64`, **when** it runs, **then** the URL ends
   `glab_X.Y.Z_linux_arm64.tar.gz` and the archive is checked against `GLAB_SHA256_ARM64`.
10. **Given** `uname -m` answering `riscv64`, **when** it runs, **then** it exits non-zero, prints
    one stderr line containing `Unsupported architecture: riscv64`, calls no `curl` and creates
    neither `GLAB_BIN` nor `GLAB_STAMP`.
11. **Given** a `curl` that fails (exit 22), or an archive whose sha256 is not the pinned one, or a
    correct-checksum archive with no `bin/glab` inside, **when** it runs, **then** it exits
    non-zero, prints one stderr line containing `glab vX.Y.Z:` and `download failed`,
    `checksum mismatch` or `no bin/glab in the archive` respectively, and leaves `GLAB_BIN` and
    `GLAB_STAMP` absent (or, when they existed before, byte for byte as they were), and no
    temporary directory behind it in `TMPDIR`.
12. **Given** `GLAB_BIN` present and `GLAB_STAMP` holding `<GLAB_VERSION> <the arch's sha256>`,
    **when** it runs again, **then** it exits 0 with no `curl` call and no output. **Given** a stamp
    naming another version or sha256, or `GLAB_BIN` absent, **then** it downloads and installs
    again as in criterion 8. The re-run test never runs `glab --version` (a fake `glab` earlier in
    `PATH` that logs any call is not called).
13. **Given** `install/glab-install.sh`, **when** it is read, **then** at top level it refuses to
    run when `id -u` is not 0 (`Run me as root.` on stderr, exit 1), and after `install_glab` it
    copies `glab-login.sh` from its own folder to `/home/orca/glab-login.sh` with
    `install -o orca -g orca -m 0755` when that file exists (the same pattern as `bootstrap.sh`'s
    `gh-login.sh` copy), then prints a line naming `sudo -iu orca bash ~/glab-login.sh`.

### Signing glab in (new `install/glab-login.sh`, run as the orca user)

Usage: `glab-login.sh <group/project> [<url>]`. Each run below pipes `tok_SECRET_76\n` on stdin
(unless the criterion says otherwise) with a fake `glab` that logs every argv line and the bytes
of its stdin per call, and answers `api` calls from files of the test.

14. **Given** no `<url>` argument, or an empty one, **when** the script runs, **then** it signs in
    to `gitlab.com`: the first `glab` call is exactly
    `auth login --hostname gitlab.com --stdin --git-protocol https --api-protocol https`.
15. **Given** these `<url>` values, **when** the script runs, **then** the host and url it uses
    are:

    | `<url>` | url used | `--hostname` |
    |---|---|---|
    | `https://gitlab.com` | `https://gitlab.com` | `gitlab.com` |
    | `https://gitlab.example.com/` | `https://gitlab.example.com` | `gitlab.example.com` |
    | `https://gitlab.example.com//` | `https://gitlab.example.com` | `gitlab.example.com` |
    | `https://gitlab.example.com:8443` | `https://gitlab.example.com:8443` | `gitlab.example.com:8443` |
    | `https://example.com/gitlab/` | `https://example.com/gitlab` | `example.com` |

    Trailing `/` characters are removed, nothing else is rewritten. The script prints, before the
    token prompt, one line `GitLab: <url used> (host <hostname>)`, so the install writes the same
    url in the profile.
16. **Given** a `<url>` that, after removing trailing `/`, `forge.py`'s `gitlab_url_ok` refuses —
    at least `http://gitlab.example.com`, `gitlab.example.com`, `https://`, `https:///`,
    `https://user@gitlab.example.com`, `https://gitlab.example.com?x=1`,
    `https://gitlab.example.com#x`, `https://gitlab.example.com:0`,
    `https://gitlab.example.com:65536`, `https://gitlab example.com`, `-https://gitlab.com` —
    **when** the script runs, **then** it exits 2, prints on stderr one line naming the value and
    `expected https://<host>[:<port>][/<path>]` (for `http://…`, the line also says
    `only https`), reads no token and calls neither `glab` nor `git`. And for every value of
    criteria 15 and 16, the script accepts it exactly when `gitlab_url_ok` (imported from the
    kit's `squad/forge.py`) accepts it with its trailing `/` removed.
17. **Given** an empty line on stdin (no token), **when** the script runs, **then** it exits 1,
    prints on stderr `No token given: nothing was signed in.`, and calls neither `glab` nor `git`.
18. **Given** a token, **when** the script runs, **then** the token is read with `read -rs` (not
    shown while typed), the `auth login` call's stdin is exactly `tok_SECRET_76` (no newline), and
    `tok_SECRET_76` appears in **no** `glab` or `git` argv, not in the script's stdout or stderr,
    not in any environment variable of the fake `glab`/`git` (they log `env`), and in no file of
    the kit (`grep -rF tok_SECRET_76` over the kit finds nothing, and `git status --porcelain` in
    the kit is empty after the runs). This holds in every case of criteria 14-23, the failing ones
    included. The script holds no `set -x`, `xtrace` or `--token` and no `-t ` argument to `glab`.
19. **Given** a fake `glab` whose `auth login` exits 1, **when** the script runs, **then** it
    exits non-zero, prints on stderr `❌ glab could not sign in to <hostname>.`, and makes no
    other `glab` or `git` call.
20. **Given** a successful sign-in, **when** the script runs, **then**, in this order: it sets
    git's credential helper for the instance with
    `git config --global --replace-all credential.https://<hostname>.helper ''` then
    `git config --global --add credential.https://<hostname>.helper '!glab auth git-credential'`
    (so pushes over https use glab's stored token, never a file of the repo); sets
    `user.name` `agentic-squad` and `user.email` `agentic-squad@users.noreply.<host without port>`
    only when they are unset (an existing value is kept); and when
    `$XDG_CONFIG_HOME/glab-cli` (or `$HOME/.config/glab-cli` when unset) exists, sets it to mode
    0700 and its `config.yml` to mode 0600 (the test's fake `glab` creates `config.yml` mode 0644).
21. **Given** a successful sign-in, **when** the script checks the token, **then** it calls
    `api --hostname <hostname> <url>/api/v4/personal_access_tokens/self` and, with a valid
    `<group/project>`, `api --hostname <hostname> <url>/api/v4/projects/<group%2Fproject>`
    (every `/` of the path encoded as `%2F`), and prints:
    - with `scopes` lacking `api` or `write_repository`: one line starting `⚠️  This token lacks`
      naming the missing scopes and saying the bots need `api` and `write_repository`;
    - with a scope outside `api`, `read_api`, `read_repository`, `write_repository` (for example
      `sudo`, `admin_mode`, `read_user`): one line starting `⚠️  This token has scopes the squad
      does not need` naming them;
    - when the token call fails or answers no `scopes` list: one line starting
      `⚠️  Could not read this token's scopes`;
    - when the project call fails, or the largest of
      `permissions.project_access.access_level` and `permissions.group_access.access_level` is
      missing or below 30: one line starting `⚠️  This token cannot push to <group/project>`, saying
      it needs the Developer role on the project.
    With scopes `["api", "write_repository"]` and access level 30 or more, it prints no `⚠️` line.
    In every case of this criterion the script exits 0 (advice only, like `gh-login.sh`).
22. **Given** a `<group/project>` that is absent, starts with `-`, has a `.` or `..` part, or does
    not match `[\w.-]+(/[\w.-]+)+`, **when** the script runs, **then** the prompt says
    `your project`, the project call of criterion 21 is skipped (the token call still runs), and the
    exit code is 0 after a successful sign-in.
23. **Given** a run with no `⚠️` line, **when** it ends, **then** its last stdout line is
    `✅ GitLab signed in: <hostname>.` and it exits 0. `bash -n` passes on the script.

### Templates and the update report

24. **Given** `templates/.gitlab/issue_templates/`, **when** it is listed, **then** it holds
    exactly `new-topic.md` and `feedback.md`. `new-topic.md` holds the headings
    `## What is the problem?` (with the hint "Who has it, when, and what it costs them. Describe
    the problem, not a solution.") and `## Evidence`, and ends with the line
    `/label ~"factory:intake"`. `feedback.md` holds `## What happened?`, `## What did you expect?`
    and `## Steps to reproduce`, and ends with the line `/label ~support`. Neither names
    `owner:topic` (any case).
25. **Given** `templates/.factory/project.yaml`, **when** it is read, **then** the `repo:` comment
    names both `GitHub "owner/name"` and `GitLab "group/project"`; the comment of
    `paths.protected` says that on GitLab the list is `.github/`, `.factory/`, `.gitlab/` and
    `.gitlab-ci.yml`; and the commented `forge:` block no longer says `Only GitHub` and shows the
    two forms `type: github` / `url: https://github.com` and `type: gitlab` /
    `url: https://gitlab.com` (or a self-hosted `https://<host>[:<port>][/<path>]`). Criterion 6
    still holds.
26. **Given** an installed kit and a new kit (`KIT_FROM`) that differ by a changed
    `templates/.gitlab/factory-guard.gitlab-ci.yml` and an added
    `templates/.gitlab/issue_templates/feedback.md`, **when** `squad/update.sh check` runs, **then**
    its report holds the section heading
    `## Your repo, GitLab projects only: copy these by hand, from templates/ to the root of the project`
    with the lines `- changed templates/.gitlab/factory-guard.gitlab-ci.yml` and
    `- added   templates/.gitlab/issue_templates/feedback.md`, placed after the "Your repo"
    section (when present) and before the "Your profile" section (when present), and the
    "Other files" count does not include them.
27. **Given** an installed kit and a new kit that differ only by a changed
    `templates/.github/workflows/factory-guard.yml`, **when** `squad/update.sh check` runs,
    **then** its stdout and exit code are byte for byte those of `squad/update.sh` of `main` at
    `d487ebe` (run from a frozen copy, `tests/fixtures/update.before-76.sh`) on the same kits:
    no GitLab heading.

### The install skill

28. **Given** the new `SKILL.md`, **when** its step `## 1. Gather the inputs` is read, **then** it
    asks **GitHub or GitLab** (default GitHub) and, for GitLab only, the instance URL (default
    `https://gitlab.com`, self-hosted allowed) and the project path (`group/project`, subgroups
    allowed) instead of the GitHub repo. It says that the instance URL given there has its trailing
    `/` characters removed (the same rule as criterion 15, nothing else rewritten), and that this
    one url is the one step 2 writes in `forge.url` (then checked by step 2's existing
    `render.py` validation, which refuses any url `gitlab_url_ok` refuses) and the one step 5
    passes as `<url>` to `glab-login.sh`.
29. **Given** step `## 2.`, **when** it is read, **then** it has a GitLab part saying: write
    `forge:` with `type: gitlab` and the url from step 1, trailing `/` removed (criterion 28); set
    `paths.protected` to `.github/`, `.factory/`, `.gitlab/` and `.gitlab-ci.yml`; copy
    `templates/.gitlab/factory-guard.gitlab-ci.yml` to `.gitlab/factory-guard.gitlab-ci.yml` and
    `templates/.gitlab/issue_templates/` to `.gitlab/issue_templates/` (not the `.github/` files)
    and, if `support_label` is not `support`, update the label of `.gitlab/issue_templates/feedback.md`
    (its `/label ~support` line) to that label;
    add to `.gitlab-ci.yml` the block `include:` / `  - local: .gitlab/factory-guard.gitlab-ci.yml`
    (creating the file when absent, adding the entry to an existing `include:` otherwise) and keep
    a `test` stage when the file sets `stages:`; read the project with `git clone`, not `gh`; and
    open a merge request after the owner says yes. The `render.py` validation line stays.
30. **Given** step `## 3.`, **when** it is read, **then** its GitLab part copies
    `install/glab-install.sh` and `install/glab-login.sh` next to the bootstrap files and runs
    `bash glab-install.sh` as root after the bootstrap, and says the bootstrap's "GitHub token" line
    does not apply on GitLab.
31. **Given** step `## 5.`, **when** it is read, **then** it has a paragraph starting `**GitLab.**`
    that: names the two token kinds and when each applies (project access token: self-managed, or
    gitlab.com Premium/Ultimate; a bot account's personal access token: gitlab.com Free), with role
    **Developer**, scopes `api` and `write_repository` only, and an expiry date; holds the command
    `ssh -t -p <port> <user@host> 'sudo -iu orca bash ~/glab-login.sh <project> <url>'`; says the
    token is typed there and never shown, and to check that no `⚠️` line was printed; and checks
    with `sudo -iu orca glab auth status --hostname <hostname>`.
32. **Given** step `## 6.`, **when** it is read, **then** its GitLab clone line is
    `git clone <url>/<project>.git ~/projects/<repo-name>`, and every line naming `squad/apply.sh`
    still carries `SQUAD_HOME=` (the existing #24 check).

32a. **Given** step `## 8.`, **when** it is read, **then** it has a GitLab part saying that on
    GitLab the web board is not available yet (#47), and that part does not offer
    `board-web.sh install` (the GitHub text, which offers it, stays as it is, criterion 4).

### Docs

33. **Given** `README.md`, **when** it is read, **then** it has a heading `## On GitLab` that names
    gitlab.com and self-hosted instances, `glab`, the two token kinds, and links
    `docs/manual-setup.md#on-gitlab`; its "Security model" says the GitLab token is limited to
    one project (project access token) or to a bot account that is a member of that project only.
34. **Given** `docs/manual-setup.md`, **when** it is read, **then** it has `## On GitLab` with the
    subsections `### The token on GitLab`, `### Self-hosted GitLab`, `### The guard on GitLab` and
    `### What differs from GitHub`, in this order. Under them, at least: the two token kinds with
    when each applies, Developer role, scopes `api` and `write_repository`, expiry; the commands
    `bash glab-install.sh` and `sudo -iu orca bash ~/glab-login.sh <project> <url>`; the URL forms
    (`https://<host>[:<port>][/<path>]`, https only, no trailing `/`) and that the server must
    trust the instance's TLS certificate; the guard copy, the `include:` block of criterion 29 and
    the four protected paths, with #46's warning that an MR pipeline runs the MR's own CI
    configuration; and, as differences: the squad board is GitHub only (#47), the "Stale locks"
    automation fails on GitLab (GitHub only), merge requests from forks are not supported,
    issue-template labels (`/label`) are applied only when the author may set labels (feedback from
    outsiders needs `support` added by hand), the bootstrap still installs `gh` (unused).
35. **Given** `docs/quick-start.md`, **when** it is read, **then** it has `## On GitLab` linking
    `manual-setup.md#on-gitlab` and naming the token step. **Given** `docs/configuration.md`,
    **then** its project table has rows for `forge.type` and `forge.url`, and its `## The guard`
    section names `templates/.gitlab/factory-guard.gitlab-ci.yml`.
36. **Given** every file this change adds or edits, **when** it is grepped, **then** none holds a
    line starting with `depends on` (any case; the existing #35 AC29 rule), and none holds a
    string that looks like a GitLab token (`glpat-` followed by characters).

## Out of scope

- The squad board on GitLab (#47), including `squad/board-web.sh`.
- A GitLab version of `close-external-prs` (the kit repo's own workflow).
- The stronger guard protection named by #46 (CI configuration read from another project), GitLab
  "required" checks, and the "Pipelines must succeed" setting beyond a mention in the docs.
- Merge requests from forks.
- Premium-only GitLab features.
- Any change of behaviour on GitHub: `install/bootstrap.sh`, `install/gh-login.sh`,
  `templates/.github/` and the active values of `templates/.factory/project.yaml` stay as they
  are (criteria 1-6).
- `.github/`, `.factory/` at the repo root (protected), and anything outside this repo.
- `issue-stale` / `issue-locked-at` on GitLab (#35/#58 keep them GitHub only).
- `http://` instances, a self-signed CA configured by the kit, glab's keyring storage.
- A new docs page (and so `site/src/data/site.mjs`): GitLab goes in sections of existing pages.

## Existing checks changed

None. The design keeps every frozen file as it is (`install/bootstrap.sh` in
`tests/fixtures/files.sha256`, the template render in `render.before-38.sha256`), and the new skill
and docs only add lines next to the ones existing checks read. `tests/test.sh` gains the new
section in `T_SECTIONS`/`T_GROUPS`, which is how every section is added, not a changed check.

## Technical impact

- **New `install/glab-install.sh`** (root, GitLab only): `install_glab` downloads
  `glab_<version>_linux_<amd64|arm64>.tar.gz` from GitLab's own release page for `gitlab-org/cli`
  (`https://gitlab.com/gitlab-org/cli/-/releases/v<version>/downloads/…`), checks its sha256
  against the pinned constant **before** extracting, extracts only `bin/glab`, installs it to
  `/usr/local/bin/glab` (0755) and writes the stamp. `GLAB_VERSION` is the latest stable release
  when dev implements it, and must provide `auth login --stdin`, `--git-protocol`,
  `--api-protocol` and `auth git-credential`; the PR names the version and where the two sha256
  come from (the release's `checksums.txt`, checked against a download). Needs `curl`, `tar`,
  `sha256sum` (installed by bootstrap step 1). Then installs `glab-login.sh` into `/home/orca/`.
- **New `install/glab-login.sh`** (orca user): URL check and normalisation, token read with
  `read -rsp`, `printf '%s' "$token" | glab auth login --hostname <host> --stdin …`, `unset token`,
  git credential helper and identity, permission fix of glab's config, advice checks, `✅` line.
  glab stores the token in `~/.config/glab-cli/config.yml` of the `orca` user (mode 0600, folder
  0700), as `gh` stores its own in `~/.config/gh/hosts.yml`: on the server, never in a repo.
- **`.claude/skills/install-squad/SKILL.md`**: GitLab parts added to steps 1, 2, 3, 5, 6 and 8; the
  GitHub text unchanged (criterion 4).
- **New `templates/.gitlab/issue_templates/new-topic.md` and `feedback.md`.**
- **`templates/.factory/project.yaml`**: comments only.
- **`squad/update.sh`**: one `section` line for `templates/\.gitlab/`, after the "Your repo" one.
- **`README.md`, `docs/manual-setup.md`, `docs/quick-start.md`, `docs/configuration.md`**: GitLab
  sections.
- **New tests**: `tests/gitlab_install.sh`, fixtures `github-install.before-76.sha256`,
  `skill.before-76.md`, `project.template.before-76.yaml`, `update.before-76.sh`, and the fake
  glab archive built by the test at run time (not committed as a binary).
- **Stored data**: no new key. The profile's `forge: {type: gitlab, url: <url>}` and
  `forge.json` (`{"type": "gitlab", "url": "<url>"}`) keep the #45 format; `paths.protected` keeps
  its format, only its suggested values for GitLab are new.
- **Dependency**: `glab`, a new runtime dependency on GitLab servers only, pinned and checked.
  Not installed on a GitHub install.

## Risks

- **`self-change`**: the PR changes `install/`, `templates/`, `squad/update.sh` and
  `.claude/skills/`: a human reads the diff.
- **`security`**: the topic handles a secret (the GitLab token) and permissions (scopes, role).
  Mitigations: stdin only (criterion 18), never in argv, env, output, logs or the repo; glab's
  config at 0600; least-privilege scopes checked with advice lines (criterion 21); the
  credential helper reads glab's store rather than writing a token to `~/.git-credentials`. A
  bot account's PAT with `api` reaches every project that account belongs to: the docs say to add
  it to this project only. A token that expires stops the squad: the docs say to set an expiry and
  re-run `glab-login.sh` with a new token.
- **`new-dependency`**: `glab`, pinned version and sha256, from GitLab's official release page,
  installed only for GitLab. A wrong pin stops the install (checksum mismatch) rather than running
  an unchecked binary.
- **`user-data`**: the profile and `forge.json` formats do not change (no new key); existing
  profiles render as before.
- **`large-diff`**: the change spans two new scripts, the skill, templates, `update.sh`, four docs
  files and a large test section; it may pass 1000 lines and wait for the owner.
- **Manual end-to-end gate before release (not an automated criterion):** the tests prove the
  scripts with fakes only. Before this topic is released, Yoan installs a squad on a real GitLab
  test project with the new skill: `glab` installed and signed in, the bots take a topic, open a
  merge request, and the guard pipeline runs on it. The release waits for that test; the release
  role asks Yoan for it.
- Untested by the fakes, caught by that gate: the exact `glab` flags of the pinned version, the
  `personal_access_tokens/self` answer for a project access token, and pushing through
  `glab auth git-credential`.
- On GitLab, an issue template's `/label` quick action is ignored when the author cannot set
  labels: feedback from outsiders reaches discovery only once someone adds `support` (documented,
  criterion 34).

## Open questions
