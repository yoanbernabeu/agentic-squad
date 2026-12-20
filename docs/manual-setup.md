# Manual setup

Every step the `install-squad` skill runs, in order, for those who prefer to do it by hand.

In the tables, 🤖 is a command to run and ✋ is you, in a browser or in Orca.

Placeholders: `<host>` your server (`root@1.2.3.4`), `<port>` its SSH port, `<name>` the server's
name in Orca and Tailscale (`agentic-squad`), `<repo>` your repo (`owner/name`), `<repo-name>` its name.

## 1. Your computer

| # | | Step |
|---|---|---|
| 1.1 | ✋ | Install [Tailscale](https://tailscale.com/download) and log in. |
| 1.2 | ✋ | Install [Orca](https://github.com/stablyai/orca), ideally the version pinned in `install/bootstrap.sh`. |

## 2. Your repo's profile

| # | | Step |
|---|---|---|
| 2.1 | 🤖 | Copy `templates/.factory/` to the root of your repo and fill in `project.yaml`. Edit `policy.yaml` if you like. |
| 2.2 | 🤖 | Copy `templates/.github/workflows/factory-guard.yml` and `templates/.github/ISSUE_TEMPLATE/` into your repo's `.github/`. |
| 2.3 | 🤖 | Check the profile renders: `uv run --no-project --with pyyaml python3 squad/render.py --project <your-clone> --out /tmp/squad`. |
| 2.4 | ✋ | Commit and merge to the default branch. The squad reads `.factory/` from there. |

## 3. The server

| # | | Step |
|---|---|---|
| 3.1 | 🤖 | `scp -P <port> install/bootstrap.sh install/gh-login.sh <host>:` (side by side: the bootstrap installs `gh-login.sh` into `/home/orca`). |
| 3.2 | 🤖 | `ssh -t -p <port> <host> 'TS_HOSTNAME=<name> NODE_MAJOR=24 bash bootstrap.sh'` (drop `NODE_MAJOR` if your project doesn't use Node; add `EXTRA_APT="..."` for other tools). |
| 3.3 | ✋ | The script stops on a `https://login.tailscale.com/...` link: open it and approve the machine. To skip this, pass `TS_AUTHKEY=tskey-...`. |
| 3.4 | 🤖 | Run the same command again. It installs the Orca service, bound to the Tailscale IP only, and prints that IP. |

The bootstrap always installs yq v4 (mikefarah), pinned and checksum-checked, at `/usr/local/bin/yq`. Do not add `EXTRA_APT=yq` for it: apt's `yq` is a different tool (kislyuk/yq) that fails with `jq: Unknown option -o=json`.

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
| 6.1 | 🤖 | From the kit: `git archive --format=tar HEAD \| ssh -p <port> <host> 'mkdir -p /home/orca/agentic-squad && tar -x -C /home/orca/agentic-squad && chown -R orca:orca /home/orca/agentic-squad'` |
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
