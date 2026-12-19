# Spec #26: an optional, dedicated bot account behind the squad's GitHub token

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/26. Human decision: **Go**, given by
Yoan in Orca and relayed on the issue, with these terms:

- the dedicated bot account is **optional**; the docs recommend it for **public** repos;
- the owner-token path keeps working **unchanged**;
- GitHub Apps are **out of scope**;
- whether this repo itself switches to a bot account is **not decided** and not part of this spec.

Today every bot signs in to GitHub with one token, typed into `install/gh-login.sh`. The docs
only describe a fine-grained token **of the owner**, so comments, labels, branches and PRs all
show the owner's login. On a public repo, a reader cannot tell the owner's words from a bot's,
and the owner cannot tell from the timeline whether they or a bot added a label.

The issue body names two blockers. Checked on `origin/main` at `4ec5e33`, neither holds:

- `.github/workflows/close-external-prs.yml` L14-19 closes a PR only when its
  `author_association` is not `OWNER`, `MEMBER` or `COLLABORATOR` **and** `user.type` is not
  `Bot`. A bot account invited as collaborator opens PRs as `COLLABORATOR`: they stay open.
  This workflow exists only in this repo; `templates/` has no copy, so installed squads never
  had it.
- The trusted-comments spec (#16) trusts `OWNER`, `MEMBER` and `COLLABORATOR`
  (`specs/16-trusted-comments.md` L19 and L76). PR #19 implemented it and is merged on `main`
  (`03ad870`): `squad/comments.py` L20 has
  `TRUSTED = frozenset({"OWNER", "MEMBER", "COLLABORATOR"})`, so a collaborator bot account's
  comments stay trusted. Spec #16's L25 says the squad's comments "come as `OWNER`": true for
  the owner-token path only, harmless for this spec.

Two texts the bots and the owner read say the same, and they are not harmless: on
`origin/main` at `a5c3eb5`, `squad/bots/COMMON.md` L28 (appended to every role's instructions)
says "The squad's own comments come as `OWNER` and are shown.", and `docs/squad.md` L62 says
"Your squad's own comments come as `OWNER`." With a bot account the squad's comments come as
`COLLABORATOR` (or `MEMBER`), and `OWNER` is the human. Criterion 20 rewords both.

How the token is handled today (`origin/main` at `4ec5e33`):

- `install/gh-login.sh` L6: `read -rsp "Paste the GitHub fine-grained token (limited to $repo), then Enter: " token`,
  L7 `gh auth login --hostname github.com --with-token`, then `gh auth setup-git`,
  `gh config set git_protocol https`, `gh auth status`, and a neutral git identity
  (`agentic-squad`, `agentic-squad@users.noreply.github.com`) if none is set. It accepts any
  token and never looks at whose it is.
- `install/bootstrap.sh` L170 prints the reminder `sudo -iu $ORCA_USER bash ~/gh-login.sh <owner/repo>`.
- `docs/manual-setup.md` step 5.3: a fine-grained token, **your repo only**, Contents, Issues,
  Pull requests *Read and write*, Actions *Read*. Step 5.4 runs `gh-login.sh`.
- `docs/quick-start.md` L48: "Create a token limited to your repo (it tells you exactly how)".
- `docs/how-it-works.md` L72: "**Least privilege.** The bots' GitHub token works on one repo only."
- `README.md` L103: "The bots' GitHub token is **fine-grained and limited to one repo**."
- `.claude/skills/install-squad/SKILL.md` section 5, "**GitHub.**" paragraph (L108-116): the same
  fine-grained token recipe, then `gh-login.sh`.

What the bots do with the token (all need the **Write** role, the lowest role that can push):
push branches and commits, open and edit PRs, comment, add and remove labels, create labels
(`squad/apply.sh` L27, `gh label create --force`), merge (`squad/bots/release/SOUL.md` L10),
push tags and create GitHub Releases (`release/SOUL.md` L12), read CI checks.

Nothing in `squad/`, `install/` or `templates/` reads the token's login or compares it with the
repo owner: on `origin/main` at `4ec5e33`,
`grep -rnE '@me|repository_owner|github\.actor|--author[ =]|author_association *(==|!=) *.OWNER|gh api user\b' squad install templates`
finds nothing. `{{owner}}` in the bots' instructions is the owner's display name from
`.factory/project.yaml` (`owner: Yoan`), never a GitHub login.

What GitHub allows (GitHub docs, "Managing your personal access tokens", checked on 2026-12-19):

- A fine-grained token reaches only resources of one **resource owner**: the account itself, or
  an organization it is a **member** of. It cannot be used "to contribute to repositories where
  the user is an outside or repository collaborator". So a bot account invited as collaborator
  on a repo **owned by a personal account** cannot use a fine-grained token: it needs a classic
  token. Fine-grained tokens also always keep read-only access to all public repositories.
- "Outside collaborators can only use personal access tokens (classic) to access organization
  repositories that they are a collaborator on." For an **organization-owned** repo, a bot
  account that is a **member** of the organization can use a fine-grained token, resource owner
  the organization, *Only select repositories* the repo (the organization may require an admin
  to approve it). A bot account that is only an outside collaborator needs a classic token.
- A classic token "can access every repository that you can access". `gh auth login --with-token`
  requires the scopes `repo` and `read:org` on a classic token (`gh auth login --help`: "The
  minimum required scopes for the token are: `repo`, `read:org`, and `gist`"; gh refuses a token
  without `repo` or `read:org`).
- On a repo owned by a personal account, a collaborator has a single permission level (push,
  merge, labels, releases). On an organization repo, **Write** is the lowest role that can push.

## User story

As the owner of a squad on a public repo, I want to give the bots their own GitHub account,
following clear steps that keep its token limited to my repo as far as GitHub allows, so that
anyone reading an issue or PR can tell my words and my labels from the bots', without breaking
an install that already uses my own token.

## Acceptance criteria

Terms used below:

- **contains `X`**: the file contains the string `X`, byte for byte, as `grep -F` finds it
  (case-sensitive). Docs criteria are checked by grepping the file in `tests/`.
- **the bot section**: in `docs/manual-setup.md`, the text from the line
  `### A dedicated bot account (optional)` to the next line that starts with `#`, or the end of
  the file.
- **the stub**: a `gh` script put first on `PATH` that appends each call's arguments, one call
  per line, to a log file, saves its stdin when called with `auth login`, prints nothing and
  exits 0, except for `api repos/<repo> --jq .permissions.push`, which prints the value of
  `$STUB_PUSH` (followed by a newline) and exits with `$STUB_API_RC` (default 0). `HOME` is a
  temporary directory, so `git config --global` writes there. No network is used.
- **running gh-login**: `printf 'tok_SECRET\n' | bash install/gh-login.sh [<arg>]` with the
  stub, capturing exit status, stdout and stderr.

### The owner-token path is unchanged

1. **Same calls, same order, same token.**
   Given the stub with `STUB_PUSH=true`,
   when running gh-login with `owner/repo`,
   then it exits 0; the log holds, in this order, `auth login --hostname github.com --with-token`,
   `auth setup-git`, `config set git_protocol https`, `auth status`; the stdin saved by
   `auth login` is exactly `tok_SECRET` (no newline); `git config --global user.name` is
   `agentic-squad` and `user.email` is `agentic-squad@users.noreply.github.com`; stdout ends with
   the line `✅ GitHub signed in.`; and neither stdout nor stderr contains `tok_SECRET`.
2. **No warning when the account can push.**
   Given the same run as criterion 1,
   then neither stdout nor stderr contains `⚠️` or `cannot push`.
3. **No argument: no access check.**
   Given the stub,
   when running gh-login with no argument,
   then it exits 0, prints `✅ GitHub signed in.`, and the log has no line starting with `api`.
4. **A failed sign-in still stops the script.**
   Given a stub whose `auth login` exits 1,
   when running gh-login with `owner/repo`,
   then the exit status is non-zero, `✅ GitHub signed in.` is not printed, and the log has no
   `auth setup-git` line (as today, through `set -euo pipefail`).

### gh-login.sh mentions the option and checks the invitation

5. **The prompt names both kinds of token.**
   Given `install/gh-login.sh`,
   then the `read -rsp` prompt is exactly
   `Paste the GitHub token for $repo (yours, or your bot account's), then Enter: `
   and the file no longer contains `Paste the GitHub fine-grained token`. The header comment
   (L2) says the token is the owner's fine-grained token or a dedicated bot account's token,
   and points to `docs/manual-setup.md`. The token is still read with `read -rsp` (never
   echoed).
6. **Warning when the account cannot push.**
   Given the stub with `STUB_PUSH=false STUB_API_RC=0`, then again with
   `STUB_PUSH= STUB_API_RC=0` (empty output), then again with `STUB_PUSH=true STUB_API_RC=1`,
   when running gh-login with `owner/repo`,
   then each run exits 0, the log contains the line `api repos/owner/repo --jq .permissions.push`
   after `auth status`, and stdout contains exactly this line:
   `⚠️  This token cannot push to owner/repo, or the check failed. For a bot account: invite it as a collaborator with the Write role, accept the invitation while signed in as that account, then run this script again. See docs/manual-setup.md, step 5.3.`
   followed later by `✅ GitHub signed in.`. The warning is printed unless `gh api` exits 0
   **and** its output is exactly `true`: a non-zero exit from `gh api` always warns, whatever it
   printed (the third run). The warning is not an error: the exit status stays 0.
7. **Only a well-formed repo is checked.**
   Given the stub,
   when running gh-login with each of `your repo`, `owner`, `owner/repo/extra`, `../x`,
   `owner/re po` and `-R/x`,
   then each run exits 0, the log has no line starting with `api`, and no warning is printed.
   The check runs only when the argument fully matches `^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`,
   does not start with `-`, and neither the owner nor the name (the parts before and after the
   `/`) is `.` or `..` (as `squad/comments.py` rejects them). So `../x` is never checked.
8. **No login is compared with the owner.**
   Given `install/gh-login.sh`,
   then it does not contain `gh api user`, `@me` or `.login`: the check asks GitHub whether the
   signed-in account can push, whoever it is.

### Nothing assumes the token's login is the repo owner

9. **Forbidden patterns.**
   Given every file under `squad/`, `install/` and `templates/` (binary files such as
   `avatar.png` skipped),
   when `tests/` greps them with `grep -rnIE`,
   then none matches any of: `@me`, `repository_owner`, `github\.actor`, `--author[ =]`,
   `author_association *(==|!=) *['"]?OWNER['"]?`, `gh api user\b`, `api /user\b`,
   `\.owner\.login`. Each pattern is tested on its own, so a failure names it. A check that
   reads `author_association` against a set that includes `COLLABORATOR` (as #16's
   `comments.py` does) does not match.
10. **The patterns are live.**
    Given, for each pattern of criterion 9, a temporary file holding its sample line:

    | Pattern | Sample line |
    |---|---|
    | `@me` | `gh pr list --author @me` |
    | `repository_owner` | `if: github.repository_owner == 'x'` |
    | `github\.actor` | `if: github.actor == 'x'` |
    | `--author[ =]` | `git log --author=x` |
    | `author_association *(==\|!=) *['"]?OWNER['"]?` | `if: github.event.comment.author_association == 'OWNER'` |
    | `gh api user\b` | `gh api user --jq .login` |
    | `api /user\b` | `gh api /user` |
    | `\.owner\.login` | `gh repo view --json owner --jq .owner.login` |

    (In the table, `\|` stands for the `|` of the pattern.)
    when the same grep (`grep -nIE` with that one pattern) runs on the pattern's file,
    then it matches the sample line, for each of the 8 patterns. This proves criterion 9 does
    not pass by accident.

### The docs

11. **Manual setup: the owner path stays, the option is added.**
    Given `docs/manual-setup.md`,
    then step 5.3 still contains
    `create a [fine-grained token](https://github.com/settings/personal-access-tokens/new) with access to **your repo only**, and permissions Contents, Issues, Pull requests: *Read and write*, Actions: *Read*.`
    and also contains `Or use a dedicated bot account` with a link to
    `#a-dedicated-bot-account-optional`; and the file contains the line
    `### A dedicated bot account (optional)`, placed after the table of section 5 and before
    `## 6.`.
12. **The bot section: why, and when.**
    Given the bot section,
    then it contains `optional`, `recommended for public repos`, and says that comments,
    labels, branches and PRs then show the bot account's login instead of yours, and that
    commits keep the `agentic-squad` identity either way.
13. **The bot section: the account and the invitation.**
    Given the bot section,
    then it contains, in this order: creating a new GitHub account (contains `machine account`
    and links `https://docs.github.com/en/site-policy/github-terms/github-terms-of-service`),
    with its own email and two-factor authentication (contains `two-factor`); inviting it in
    the repo's **Settings → Collaborators** (contains `Settings → Collaborators`) with the
    **Write** role for an organization repo (contains `**Write**`, and says Triage and Read
    cannot push, and Maintain and Admin are more than the bots need); accepting the invitation
    **while signed in as the bot account** (contains `accept the invitation`).
14. **The bot section: which token.**
    Given the bot section,
    then it has a table, or one paragraph per case, covering these three cases, each with its
    token, and contains every listed string:
    - repo owned by **your personal account**: a **classic token** of the bot account, scopes
      `repo` and `read:org` only, link `https://github.com/settings/tokens/new`; it says a
      fine-grained token cannot work here, because GitHub does not let one reach a repo where
      the account is only a collaborator;
    - repo owned by an **organization**, bot account **member** of it: a **fine-grained token**
      of the bot account, resource owner the organization, `Only select repositories` → the
      repo, the same permissions as step 5.3; it says an organization admin may have to approve
      it;
    - repo owned by an organization, bot account **outside collaborator**: a classic token, as
      for a personal repo.
    It also says to set an expiry date, and not to add `workflow`, `delete_repo` or any
    `admin:` scope.
15. **The bot section: what the token can reach, plainly.**
    Given the bot section,
    then it contains `can reach every repository the bot account can reach`, and says that the
    bot account must therefore own no repository and be a collaborator on this repo only; that
    any GitHub account, and so any token of it, can still comment, open issues and fork on public
    repos; and that a fine-grained token also keeps read-only access to all public repositories.
16. **The bot section: what changes for you.**
    Given the bot section,
    then it says: the bots' comments come as `COLLABORATOR` (or `MEMBER` in an organization),
    yours stay `OWNER`; branch protection or rulesets that let you bypass them as an admin do
    not let the bot account bypass them, so the release bot's merge or tag push can be refused
    until the bot account is allowed (contains `branch protection`); to switch an existing
    install, run step 5.4 again with the new token, then revoke the old one (contains
    `revoke`); to go back, do the same with your own fine-grained token.
17. **Quick start.**
    Given `docs/quick-start.md`,
    then the `GitHub` row of the table no longer contains `Create a token limited to your repo`,
    still says the token is never displayed, and says, as criterion 18, that the token is your
    fine-grained token limited to your repo, or a bot account's that is a collaborator on that
    repo only (contains `limited to your repo` and `collaborator on that repo only`); it also
    contains `bot account`, a link to `manual-setup.md#a-dedicated-bot-account-optional`, and
    `recommended for public repos`.
18. **How it works and README: the least-privilege claim stays true.**
    Given `docs/how-it-works.md`,
    then the **Least privilege** bullet no longer contains `works on one repo only.` alone, and
    contains `bot account`, and says the token reaches one repo for writing: a fine-grained token
    limited to it, or a bot account that is a collaborator on that repo only.
    Given `README.md`,
    then the Security model no longer contains `**fine-grained and limited to one repo**` and
    contains `bot account`, with the same meaning.

### The install skill

19. **The skill offers the option.**
    Given `.claude/skills/install-squad/SKILL.md`, section 5's **GitHub.** paragraph,
    then it still contains the fine-grained recipe (`Only select repositories`,
    `Contents, Issues, Pull requests: *Read and write*; Actions: *Read*`), and before it tells
    the skill to ask the user whether the bots should use **their own token** or a **dedicated
    bot account**, recommending the bot account when the repo is public (contains
    `bot account`, `public`, and `docs/manual-setup.md#a-dedicated-bot-account-optional`);
    for the bot account, it tells the skill to walk the user through the bot section and to
    check, after `gh-login.sh`, that no `⚠️` line was printed (contains `⚠️`). The
    `gh-login.sh <repo>` command line is unchanged. The paragraph's opening sentence no longer
    contains `fine-grained token limited to the one repo`; it says, as criterion 18, that the
    bots act with the owner's fine-grained token limited to the repo, or with a bot account
    that is a collaborator on that repo only (contains `collaborator on that repo only`).

### The squad's own instructions and docs

20. **The squad's own comments: both authors.**
    Given `squad/bots/COMMON.md` and `docs/squad.md`,
    when the sentence about the squad's own comments is read,
    then in both files it covers both paths, for example
    ``The squad's own comments come as `OWNER` (owner's token) or as `COLLABORATOR`/`MEMBER` (a dedicated bot account), and are shown.``
    in `COMMON.md`, and
    ``Your squad's own comments come as `OWNER` (your token) or as `COLLABORATOR`/`MEMBER` (a dedicated bot account).``
    in `docs/squad.md`. In each file, the text from `own comments come as` to
    `` `COLLABORATOR`/`MEMBER` `` stays on one line. Checked, for each of the two files, by:
    - `` grep -E 'own comments come as `OWNER`( and are shown)?\.' FILE `` finds nothing (the
      `OWNER`-only wording of `origin/main`, L28 and L62, is gone);
    - `grep -F 'own comments come as' FILE` finds at least one line;
    - `` grep -F 'own comments come as' FILE | grep -vF '`COLLABORATOR`/`MEMBER`' `` finds
      nothing (every such line names both).
    On the `origin/main` files the first and third checks fail; on the example sentences above
    all three pass. The rest of both files is unchanged.

## Out of scope

- GitHub Apps (installation tokens, refresh).
- Making the bot account mandatory, or changing the default recipe: the owner's fine-grained
  token stays the first documented path.
- Having the gatekeeper (or any bot) check **who** added `human:go` / `human:no-go`. It is a
  separate topic now that the two identities can be told apart.
- Switching this repo (`yoanbernabeu/agentic-squad`) to a bot account.
- Any change to `.github/` or `.factory/` (protected), including `close-external-prs.yml`,
  which already accepts collaborators.
- `install/bootstrap.sh`: its reminder (L170) already fits both paths.
- Creating the bot account or its token by script: these steps happen on github.com, by hand.
- `docs/img/where.svg` and its alt text ("a token for that repo only"): unchanged; it stays
  true for writing.
- PR #19 / spec #16: not changed by this spec.

## Technical impact

**Files**

- `install/gh-login.sh`: header comment and prompt (criterion 5); after `gh auth status`, when
  the argument is a well-formed `owner/name` (criterion 7: the full-match regex, no leading
  `-`, and neither part is `.` or `..`), run `gh api "repos/$repo" --jq .permissions.push`
  without letting a failure stop the script, and print the warning of criterion 6 unless
  `gh api` exited 0 and its output is exactly `true`: a non-zero exit always warns, whatever it
  printed. The exit status stays 0 for the check.
  Everything else in the script is unchanged (criterion 1).
- `docs/manual-setup.md`: one sentence and link in step 5.3, the new
  `### A dedicated bot account (optional)` section (criteria 11-16).
- `docs/quick-start.md`: the `GitHub` row, reworded like criterion 18 (criterion 17).
- `docs/how-it-works.md` L72 and `README.md` L103 (criterion 18).
- `.claude/skills/install-squad/SKILL.md`: section 5's **GitHub.** paragraph, including its
  opening sentence (L108, "fine-grained token limited to the one repo"), reworded like
  criterion 18 (criterion 19).
- `squad/bots/COMMON.md` L28: the sentence on the squad's own comments (criterion 20).
- `docs/squad.md` L62: the same sentence (criterion 20).
- `tests/`: the tests bot adds a file (for example `tests/bot_account.sh`) sourced by
  `tests/test.sh`, like `tests/owner_language.sh`, with the `gh` stub.
- The rest of `squad/`, and `templates/`: no change; criterion 9 guards them.

**Stored data**

None. `gh` keeps storing the token as it does today (`gh auth login --with-token`). No new key
in `.factory/project.yaml`.

**Dependencies**

None. `gh` and `bash`, already used.

## Risks

- **`self-change`** (policy): the PR changes `install/`, `.claude/skills/` and
  `squad/bots/COMMON.md` (appended to every role's instructions, so it changes how every bot
  behaves), so a human reads the diff before merge. `install/gh-login.sh` runs on every new
  server; criteria 1-4 pin the owner-token path.
- **`security`** (policy): this spec touches authentication, permissions and a secret (the
  token). The human reviewing should check that: the token is still read with `read -rsp` and
  never printed (criterion 1); the docs never present a classic token as limited to one repo
  (criteria 15, 17, 18 and 19); the scopes asked are the least `gh` accepts (criterion 14).
- **A classic token is broader than a fine-grained one.** It reaches every repo the bot account
  can reach, with full control. That is why the docs require a bot account that owns nothing and
  is a collaborator on this repo only. If the owner later invites it elsewhere, the token
  reaches there too: the docs say so plainly (criterion 15).
- **Wrong GitHub facts in the docs.** Token rules change; the spec's facts were checked on
  2026-12-19 against GitHub's docs and `gh auth login --help`. The docs should link GitHub's
  page rather than copy long lists.
- **Releases blocked by branch protection.** An owner token with admin bypass could merge where
  a Write collaborator cannot. Criterion 16 makes the docs say so; nothing in the squad changes.
- **The `permissions.push` check is advice, not a guarantee.** It reports the account's role,
  not the token's permissions (a fine-grained token without *Contents: write* still shows
  `true`). It catches the common mistake (invitation not accepted); it is a warning only.
- **Trust of comments (#16).** PR #19 is merged (`03ad870`): `squad/comments.py` trusts
  `COLLABORATOR`, so comments by a collaborator bot account stay trusted. If a future change trusts `OWNER` only, a bot account install would break: criterion
  9 catches an `== OWNER` comparison in `squad/`, `install/` or `templates/`.
- No `user-data` (no stored format changes) and no `new-dependency`.

## Open questions

