# Manual setup

Every step the `install-squad` skill runs, in order, for those who prefer to do it by hand.

In the tables, 🤖 is a command to run and ✋ is you, in a browser or in Orca.

Placeholders: `<host>` your server (`root@1.2.3.4`), `<port>` its SSH port, `<name>` the server's
name in Orca and Tailscale (`agentic-squad`), `<repo>` your repo (`owner/name`), `<repo-name>` its name.

## 1. Your computer

| # | | Step |
|---|---|---|
| 1.1 | ✋ | Install [Tailscale](https://tailscale.com/download) and log in. |
| 1.2 | ✋ | Install [Orca](https://github.com/stablyai/orca), the latest version. It must not be older than the Orca of your server. |

## 2. Your repo's profile

| # | | Step |
|---|---|---|
| 2.1 | 🤖 | Copy `templates/.factory/` to the root of your repo and fill in `project.yaml`. Edit `policy.yaml` if you like. |
| 2.2 | 🤖 | Copy `templates/.github/workflows/factory-guard.yml` and `templates/.github/ISSUE_TEMPLATE/` into your repo's `.github/`. |
| 2.3 | 🤖 | Check the profile renders, in your kit clone: `bin/squad render --project <your-clone> --out /tmp/squad`. Get `bin/squad` first with `go build -o bin/squad ./cmd/squad` (Go installed), or `bash install/squad-binary.sh $(git describe --tags --abbrev=0)` (the latest release's binary, checked against its `SHA256SUMS`). |
| 2.4 | ✋ | Commit and merge to the default branch. The squad reads `.factory/` from there. |

## 3. The server

| # | | Step |
|---|---|---|
| 3.1 | 🤖 | `scp -P <port> install/bootstrap.sh install/gh-login.sh <host>:` (side by side: the bootstrap installs `gh-login.sh` into `/home/orca`). |
| 3.2 | 🤖 | `ssh -t -p <port> <host> 'TS_HOSTNAME=<name> NODE_MAJOR=24 SQUAD_MODEL=<model> bash bootstrap.sh'`, with `<model>` the `model` of your `project.yaml` (drop `NODE_MAJOR` if your project doesn't use Node; add `EXTRA_APT="..."` for other tools). |
| 3.3 | ✋ | The script stops on a `https://login.tailscale.com/...` link: open it and approve the machine. To skip this, pass `TS_AUTHKEY=tskey-...`. |
| 3.4 | 🤖 | Run the same command again. It installs the Orca service, bound to the Tailscale IP only, and prints that IP. |

The bootstrap always installs yq v4 (mikefarah), pinned and checksum-checked, at `/usr/local/bin/yq`. Do not add `EXTRA_APT=yq` for it: apt's `yq` is a different tool (kislyuk/yq) that fails with `jq: Unknown option -o=json`.

The bootstrap installs no Python: the squad does not need it. If your project does (native Node.js modules built by `node-gyp`, for example), add `EXTRA_APT="python3"` to the command of 3.2. A server that is already installed keeps its own Python: running the bootstrap again does not remove it.

### Which Orca the server runs

A new server gets the latest stable Orca, checked against the sha256 digest GitHub publishes with it. Running the bootstrap again never changes an Orca that is already installed, wherever its service runs it from. To choose the version, add `ORCA_VERSION=x.y.z` to the command of 3.2: it installs exactly that version, and refuses one older than the installed Orca.

Later updates depend on the server:

- **x64:** update it from the Orca app paired with the server.
- **arm64:** Orca has no remote update there. Update it with `ORCA_VERSION`, as below.
- **Orca 1.4.308, on any server:** it has no remote update either. Upgrade it once by hand, as below; on x64, the app can do the next ones.

To update by hand, run `ORCA_VERSION=x.y.z bash bootstrap.sh` on the server, with the other options of the first run (`TS_HOSTNAME`, `NODE_MAJOR`, `SQUAD_MODEL`...): without `SQUAD_MODEL`, the server's default model goes back to `claude-opus-5-6`. Do it while no bot is working: the Orca service restarts.

Orca's own terminals set `ORCA_VERSION` to another number. If the bootstrap refuses a value you did not give, run `unset ORCA_VERSION` first.

## 4. Pair your Orca with the server

| # | | Step |
|---|---|---|
| 4.1 | 🤖 | On the server: `sudo -iu orca orca-ide pair --address <tailscale-ip> --json` prints an `orca://pair?...` link. **Keep it secret.** |
| 4.2 | 🤖 | On your computer: `orca environment add --name <name> --pairing-code '<link>'`, then `orca status --environment <name>`. The link can also be pasted in Orca: Settings → Remote Orca Servers → Add server. |

## 5. Accounts

| # | | Step |
|---|---|---|
| 5.1 | ✋ | Claude: `ssh -t -p <port> <host> 'sudo -iu orca orca-ide account add --agent claude'`, then sign in in your browser. |
| 5.2 | 🤖 | **Select** that account: `sudo -iu orca orca-ide account list --agent claude`, then `sudo -iu orca orca-ide account select --agent claude --account <id>`. Without it, bots fail with "Claude isn't signed in". |
| 5.3 | ✋ | GitHub: create a [fine-grained token](https://github.com/settings/personal-access-tokens/new) with access to **your repo only**, and permissions Contents, Issues, Pull requests: *Read and write*, Actions: *Read*. Or use a dedicated bot account, so its token is not yours: see [A dedicated bot account (optional)](#a-dedicated-bot-account-optional). |
| 5.4 | ✋ | `ssh -t -p <port> <host> 'sudo -iu orca bash ~/gh-login.sh <repo>'` and paste the token. It is never displayed and never leaves the server. |

### A dedicated bot account (optional)

By default the bots act with your own token, so everything they do shows your login. A dedicated
bot account is optional, and recommended for public repos: with it, the comments, labels,
branches and PRs the bots make show the bot account's login instead of yours, so a reader can
tell your words and your labels from the bots'. Commits keep the `agentic-squad` git identity
either way.

1. **Create the account.** Sign out (or use a private window) and create a new GitHub account
   for the bots. GitHub allows one machine account per person, next to your own (see the
   [GitHub Terms of Service](https://docs.github.com/en/site-policy/github-terms/github-terms-of-service)).
   Give it its own email address and turn on two-factor authentication.
2. **Invite it.** In your repo, open **Settings → Collaborators** and invite the bot account. On
   a repo owned by your personal account, a collaborator has one permission level, which is
   enough. On an organization repo, give it the **Write** role: Triage and Read cannot push,
   and Maintain and Admin are more than the bots need.
3. **Accept the invitation** while signed in as the bot account (the invitation email, or
   <https://github.com/notifications>). Until you accept the invitation, the account cannot push.
4. **Create its token**, signed in as the bot account. Which token depends on who owns the repo:

| Repo owned by | Bot account is | Token of the bot account |
|---|---|---|
| your personal account | a collaborator | a [classic token](https://github.com/settings/tokens/new), scopes `repo` and `read:org` only. A fine-grained token cannot work here: GitHub does not let one reach a repo where the account is only a collaborator. |
| an organization | a member of it | a [fine-grained token](https://github.com/settings/personal-access-tokens/new), resource owner the organization, `Only select repositories` → your repo, the same permissions as step 5.3. An organization admin may have to approve it. |
| an organization | an outside collaborator | a classic token, as for a personal repo. |

Set an expiry date on the token. Do not add the `workflow` or `delete_repo` scope, nor any
`admin:` scope: the bots do not need them.

**What the token can reach.** A classic token can reach every repository the bot account can reach, with full control. So the bot account must own no repository and be a collaborator on
this repo only; if you invite it elsewhere later, its token reaches there too. Like any GitHub
account, and so any token of it, it can still comment, open issues and fork on public repos. A
fine-grained token also keeps read-only access to all public repositories.

**What changes for you.**

- On GitHub, the bots' comments come as `COLLABORATOR` (or `MEMBER` in an organization); yours stay `OWNER`. The squad shows both.
- If branch protection or rulesets let you bypass them as an admin, that bypass does not cover the bot account: the release bot's merge or tag push can be refused until you allow the bot account in those rules.
- To switch an existing install to the bot account, run step 5.4 again with the new token, then revoke the old one. To go back, do the same with your own fine-grained token, then revoke the bot account's.
- `gh-login.sh` checks that the signed-in account can push to the repo, and prints a `⚠️` line if not (most often: the invitation was not accepted).

## 6. The kit and the repo on the server

| # | | Step |
|---|---|---|
| 6.1 | 🤖 | In your kit clone, run `git describe --tags --exact-match HEAD`. If it prints no `vX.Y.Z`, **stop** before anything is shipped: only a release has a `squad` binary for the server. Check out the latest release with `git checkout "$(git describe --tags --abbrev=0)"`, then start this step again. Once it prints a `vX.Y.Z`, ship the kit: `git archive --format=tar HEAD \| ssh -p <port> <host> 'rm -rf /home/orca/agentic-squad && mkdir -p /home/orca/agentic-squad && tar -x -C /home/orca/agentic-squad && chown -R orca:orca /home/orca/agentic-squad'` |
| 6.1b | 🤖 | `sudo -iu orca bash -lc 'echo vX.Y.Z > ~/agentic-squad/.kit-version && ~/agentic-squad/install/squad-binary.sh'`, with the `vX.Y.Z` printed in 6.1. It fetches that release's `squad` binary for the server, checked against its `SHA256SUMS`, into `~/agentic-squad/bin/squad`; the render copies it into the squad's home. If `squad-binary.sh` exits non-zero, stop: the kit cannot run without the binary. |
| 6.2 | 🤖 | `sudo -iu orca bash -lc 'mkdir -p ~/projects && git clone https://github.com/<repo>.git ~/projects/<repo-name> && orca-ide repo add --path ~/projects/<repo-name>'` |
| 6.3 | 🤖 | `sudo -iu orca /home/orca/agentic-squad/squad/render.sh /home/orca/projects/<repo-name>`: renders the squad into `~/.squad/`, or `~/.squad-<bot_prefix>/` with a `bot_prefix`, and prints the foreman's name (`foreman`, or `<bot_prefix>-foreman`). Its last line is the next command: `Next: SQUAD_HOME=<home> /home/orca/agentic-squad/squad/apply.sh`. |
| 6.4 | 🤖 | `sudo -iu orca env SQUAD_HOME=<home> /home/orca/agentic-squad/squad/agents.sh check`: every agent the profile names (`agent`, and `roles` if set) is installed and signed in. On a ❌ line, install or sign in that agent first: the kit installs only Claude. |

## 7. The squad

| # | | Step |
|---|---|---|
| 7.1 | ✋ | In Orca: Bots → + → New bot, named as the foreman's name from 6.3, computer **`<name>`**, agent Claude → Create. |
| 7.2 | 🤖 | `sudo -iu orca env SQUAD_HOME=<home> /home/orca/agentic-squad/squad/apply.sh`, with the `SQUAD_HOME=...` that `render.sh` printed in 6.3: installs the foreman's instructions and the labels. Exit code 2 and "bots to create first" are expected here. |
| 7.3 | ✋ | Tell the foreman "build the squad", in its chat or with `orca orchestration send --on <name> --to bot:<foreman-name> --type handoff --subject "Build the squad" --body "Build the squad, as your SOUL.md says."` |
| 7.4 | ✋ | Accept the 9 "Create bot" cards. The foreman then installs every bot's instructions and creates the automations, and reports. |

## 8. First run

Open an issue with the **New topic** template. Within a few minutes the PO bot picks it up and
asks you for a Go / No-go in Orca.

## Updating from a fork or a given version

`update.sh` compares the installed kit with the latest release of `yoanbernabeu/agentic-squad`: `check`
changes nothing, `apply` installs it. Two variables change where the new kit comes from. Run these on the
server, as `orca`.

**From a fork**, with `KIT_SOURCE`:

```sh
KIT_SOURCE=<owner>/<repo> ~/agentic-squad/squad/update.sh check
```

**The kit and its `squad` binary then both come from that repo, so its code runs on your server**, with
the bots' rights and their access to your repo. `SHA256SUMS` comes from the same repo: it shows that the
download is intact, not that the code is safe. Use only a repo you trust as much as your own.

The fork needs a release of its own, with the binaries and `SHA256SUMS` attached; without one, the update
stops and changes nothing. `KIT_SOURCE` is not remembered: the foreman's "update" does not set it, and
looks at `yoanbernabeu/agentic-squad` again.

**A given version**, with `KIT_FROM`, a folder that holds the kit at that version:

```sh
mkdir ~/kit-vX.Y.Z
curl -fsSL https://github.com/yoanbernabeu/agentic-squad/archive/refs/tags/vX.Y.Z.tar.gz | tar -xz -C ~/kit-vX.Y.Z --strip-components=1
KIT_FROM=~/kit-vX.Y.Z KIT_VERSION=vX.Y.Z ~/agentic-squad/squad/update.sh check
```

`KIT_VERSION` names the release that the folder holds, and the binary is fetched from that release (of
`KIT_SOURCE`, when you give it too). Without it, the update stops: it does not know which binary to fetch.
Only with `KIT_FROM` does `KIT_VERSION` count: alone, it is ignored and you get the latest release.

When the check says what you expect, run the same command, with the same variables, with `apply` instead
of `check`. Then ask every foreman of the server to "sync".

## On GitLab

The steps above, for a project on GitLab (gitlab.com or a self-hosted instance). What changes:

- **Step 2**: in `.factory/project.yaml`, set `repo:` to the project path (`group/project`,
  subgroups allowed), add `forge:` with `type: gitlab` and `url:` the instance URL, and set
  `paths.protected` as in [The guard on GitLab](#the-guard-on-gitlab). Copy
  `templates/.gitlab/issue_templates/` to `.gitlab/issue_templates/` instead of the `.github/`
  issue templates (if `support_label` is not `support`, change the `/label ~support` line of
  `feedback.md`). Open a merge request with them, and merge it.
- **Step 3**: copy `install/glab-install.sh` and `install/glab-login.sh` next to `bootstrap.sh`.
  After the bootstrap, run `bash glab-install.sh` as root: it installs a pinned `glab`, checked
  against its sha256, and puts `glab-login.sh` into the `orca` user's home. The bootstrap's
  "GitHub token" line does not apply.
- **Step 5**: instead of the GitHub token, create the token below, then run
  `sudo -iu orca bash ~/glab-login.sh <project> <url>` (for example
  `sudo -iu orca bash ~/glab-login.sh my-group/my-project https://gitlab.com`) and paste it: it is
  never displayed. Check that it printed no `⚠️` line, then `sudo -iu orca glab auth status --hostname <hostname>`.
- **Step 6**: clone with `git clone <url>/<project>.git ~/projects/<repo-name>`.

### The token on GitLab

The bots act with one token, of one of two kinds:

- a **project access token**, where the instance offers one: self-managed GitLab (any tier), or
  gitlab.com Premium or Ultimate. Create it in the project, Settings → Access tokens. It reaches
  this one project only.
- otherwise (gitlab.com Free), the **personal access token** of a bot account: a dedicated GitLab
  account, added as a member of this project only, then its token, created while signed in as that
  account (User settings → Access tokens). A personal access token with `api` reaches every
  project the account belongs to: keep the bot account in this project only.

Either way: role **Developer** (it pushes branches and opens merge requests; it never merges to a
protected branch), scopes `api` and `write_repository` only, and an expiry date. When the token
expires the squad stops: create a new one and run `glab-login.sh` again.

`glab-login.sh` reads the token without showing it and hands it to `glab` on its standard input:
it never appears in a command line, the environment, the output or a file of a repo. `glab` keeps
it in the `orca` user's `~/.config/glab-cli/config.yml` (mode 0600, folder 0700), and git pushes
over https through `glab auth git-credential`. The script then checks, as advice only, that the
token has `api` and `write_repository` and nothing more, and that it can push to the project
(Developer or higher); each problem is a `⚠️` line.

### Self-hosted GitLab

The instance URL has the form `https://<host>[:<port>][/<path>]`: https only (an `http://`
instance is refused), no trailing `/` (the skill and `glab-login.sh` remove it), no user, query or
fragment. For example `https://gitlab.example.com`, `https://gitlab.example.com:8443` or
`https://example.com/gitlab`. The same URL goes in `forge.url` and to `glab-login.sh`.

The server must trust the instance's TLS certificate: a certificate signed by a public authority
works as is; for a private CA, add it to the server's trusted certificates
(`/usr/local/share/ca-certificates/`, then `update-ca-certificates`) before step 5.

### The guard on GitLab

Copy `templates/.gitlab/factory-guard.gitlab-ci.yml` into your project as
`.gitlab/factory-guard.gitlab-ci.yml`, and include it from `.gitlab-ci.yml` (create the file when
it is absent; otherwise add the entry to its existing `include:`):

```yaml
include:
  - local: .gitlab/factory-guard.gitlab-ci.yml
```

The job runs in merge request pipelines, in the `test` stage: if your `.gitlab-ci.yml` sets
`stages:`, keep `test` in it. In `.factory/project.yaml`, set `paths.protected` to the four
paths `.github/`, `.factory/`, `.gitlab/` and `.gitlab-ci.yml`.

The guard does not stop a merge request from switching itself off: an MR pipeline runs the MR's
own CI configuration, so removing the include or rewriting the job disables the check. Read every
change to `.gitlab-ci.yml` and `.gitlab/` in a squad merge request before merging it. You may also
turn on "Pipelines must succeed" in the project's merge request settings.

### What differs from GitHub

- The web board works on GitLab, read with the server's `glab`, and so does the Orca panel, read with
  the `glab` of your computer: see [Squad board, On GitLab](squad-board.md#on-gitlab).
- The "Stale locks" automation fails on GitLab: its check runs on GitHub only. Release a stuck
  lock by hand (see [troubleshooting](troubleshooting.md#a-topic-keeps-factoryin-progress-and-no-bot-works-on-it)).
- Merge requests from forks are not supported: the bots work on branches of the project.
- An issue template's `/label` quick action is applied only when the author may set labels. A
  feedback issue from an outsider arrives without the `support` label: add `support` by hand so
  that the discovery bot triages it.
- The bootstrap still installs `gh`, GitHub's CLI, which stays unused on a GitLab squad.
