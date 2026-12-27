---
name: install-squad
description: Set up an agentic squad end to end from this kit - an Ubuntu server running Orca headless behind Tailscale, a team of Orca bots working on one GitHub or GitLab repo, and the repo's .factory/ profile. Use when the user asks to install, set up, deploy or resume their squad, or to add the squad to a repo.
---

# Install a squad

You are running inside Orca, on the user's computer, in a clone of the agentic-squad kit.
You set the squad up **with** the user: you run every scripted step, and you stop for the
steps only they can do (a login in a browser, a token, a click in Orca). Follow the steps in
order. Every step is idempotent: when resuming, check what is already done and skip it.

Keep a checklist (a todo list) of the 9 steps below and update it as you go.

## Ground rules

- **Never print, log or paste a secret**: GitHub tokens, Tailscale auth keys, Claude logins, Orca
  pairing links (`orca://pair?...`). Secrets are typed by the user in a terminal you open for
  them, or passed from one command to the next inside a single shell pipeline.
- **Ask before any write outside this machine and the server**: commits or PRs on the user's
  repo, issues, repository settings. Show what you will do, then wait for a yes.
- Interactive steps run in a terminal you open with
  `orca terminal create --title "<what>" --command "<cmd>" --focus`: the user types there,
  you watch with `orca terminal read` / `orca terminal wait`.
- Write to the user in their language. The kit, the commits and the files stay in English.
- If a step fails, read the error, fix the cause, and re-run only that step. Never work around
  a check (checksum, guard, permission).

## 1. Gather the inputs

Ask in one message, with defaults:
- the server: `user@host` and SSH port of an **Ubuntu 24.04** server they can reach as root
  (4 vCPU and 8 GB of RAM recommended; agents running in parallel need the memory);
- the GitHub repo the squad will work on (`owner/name`);
- the name of the server in Orca and in their tailnet (default `agentic-squad`);
- whether this server will host other squads later. If so, set `bot_prefix` in the profile
  (step 2): the bots become `<prefix>-foreman`, `<prefix>-po`... and never clash between projects.
- the forge: **GitHub or GitLab** (default GitHub). For GitLab only, ask instead of the GitHub repo:
  the instance URL (default `https://gitlab.com`; a self-hosted instance is allowed,
  `https://<host>[:<port>][/<path>]`) and the project path (`group/project`, subgroups allowed:
  `group/subgroup/project`).

On GitLab, remove the trailing `/` characters of the instance URL the user gives, and nothing else
(no other rewrite): `https://gitlab.example.com/` becomes `https://gitlab.example.com`. That one
url is the one step 2 writes in `forge.url` (the render validation of step 2 then refuses any
url the forge helper refuses) and the one step 5 passes as `<url>` to `glab-login.sh`.

Then check the client side yourself and report:
- `orca --version`: recommend the latest Orca app. It must not be older than the server's Orca,
  and a new server gets the latest stable one (step 3).
- `tailscale status`: Tailscale must be installed and logged in on this computer. If not,
  stop and point the user to https://tailscale.com/download.
- `ssh -p <port> -o BatchMode=yes <user@host> true`: SSH works with a key.
- `gh auth status`: only needed on this computer for step 2 (reading the repo).
  On GitLab it is not needed: step 2 reads the project with `git clone`.

## 2. The repo's profile (`.factory/`)

Check whether the repo already has `.factory/project.yaml` (`gh api repos/<repo>/contents/.factory/project.yaml`).

If not, draft it:
1. Clone the repo into a temporary folder and read it: README, package manager and lockfile,
   scripts (test, lint, typecheck, build), test framework and test folder, CI workflows,
   deploy workflow, default branch, the language of its issues.
2. Fill `templates/.factory/project.yaml` from what you found. Ask the user only what the code
   cannot tell: `owner` (how the bots address them), `language` (the language the bots write
   in), `timezone`, `bot_prefix` (see step 1), and a short `context` paragraph if the README is thin.
   Ask in the same message, with its default, for `large_diff_lines`: the PR size (in lines,
   generated files and lockfiles aside) above which the squad waits for them before release.
   1000 by default; leave the field out if they keep the default.
3. Copy `templates/.factory/policy.yaml` as is: tell the user it is theirs to edit.
4. Add `templates/.github/workflows/factory-guard.yml` and the two issue templates
   (`templates/.github/ISSUE_TEMPLATE/`). If `support_label` is not `support`, update the
   feedback template's label.
5. Show the files, then **ask** whether to open a PR on their repo with them
   (`chore: add agentic-squad profile`). The squad reads `.factory/` from the default branch,
   so the PR must be merged before step 6. The user merges it.

Validate the profile before moving on: `bin/squad render --project <clone> --out <tmp>`, run in
the kit, must succeed. The kit gets its `bin/squad` with `go build -o bin/squad ./cmd/squad` when
Go is installed, or else with `bash install/squad-binary.sh $(git describe --tags --abbrev=0)`
(the latest release's binary, checked against its `SHA256SUMS`).

**GitLab.** The same steps, with these differences:
- Read the project with `git clone <url>/<project>.git` into a temporary folder, not `gh`: check
  there whether `.factory/project.yaml` already exists.
- In the profile, write `forge:` with `type: gitlab` and the url from step 1, its trailing `/`
  removed (`url: https://gitlab.com`, or the self-hosted url), and `repo:` the project path.
- Set `paths.protected` to `.github/`, `.factory/`, `.gitlab/` and `.gitlab-ci.yml`.
- Copy `templates/.gitlab/factory-guard.gitlab-ci.yml` to `.gitlab/factory-guard.gitlab-ci.yml`
  and `templates/.gitlab/issue_templates/` to `.gitlab/issue_templates/` (not the `.github/` files).
  If `support_label` is not `support`, update the label of `.gitlab/issue_templates/feedback.md`
  (its `/label ~support` line) to that label.
- Add the guard to `.gitlab-ci.yml`: create the file when it is absent, holding the block below;
  when the file exists, add the entry to its existing `include:` (or add the block when it has none).
  When the file sets `stages:`, keep a `test` stage in it: the guard job runs in the `test` stage.
- Show the files, then **ask** whether to open a merge request on their project with them
  (`chore: add agentic-squad profile`); open it only after the user says yes. The user merges it
  before step 6.

```yaml
include:
  - local: .gitlab/factory-guard.gitlab-ci.yml
```

## 3. The server

Copy both scripts side by side (the bootstrap installs `gh-login.sh` into the `orca` user's
home for step 5), then open a terminal for the bootstrap, because the first run prints a
Tailscale login link the user must open:

```sh
scp -P <port> install/bootstrap.sh install/gh-login.sh <user@host>:
orca terminal create --title "Server bootstrap" --focus \
  --command "ssh -t -p <port> <user@host> 'TS_HOSTNAME=<name> NODE_MAJOR=<toolchain.node or empty> SQUAD_MODEL=<model> bash bootstrap.sh'"
```

Tell the user to open the link and approve the machine in Tailscale. When they confirm, run
the same command again yourself (no terminal needed): it installs the Orca service and prints
the server's Tailscale IP. Check `ssh ... 'sudo -iu orca orca-ide status'`.

`orca-ide status` reporting "Browser automation has no backend" is expected on a server.

**Which Orca the server runs.** A new server gets the latest stable Orca. Running the bootstrap again
never changes an Orca that is already installed. `ORCA_VERSION=x.y.z` in the command installs exactly
that version, and refuses one older than the installed Orca. Give it only when the user asks for a
version. Later updates:
- on x64, from the Orca app paired with the server;
- on arm64, which has no remote update, with `ORCA_VERSION`, as below;
- Orca 1.4.308 has no remote update either, on any server: upgrade it once, as below.

To update by hand, run `ORCA_VERSION=x.y.z bash bootstrap.sh` on the server, with the other options of
the first run. Ask the user first, and do it while no bot is working: the Orca service restarts.

**GitLab.** Copy `install/glab-install.sh` and `install/glab-login.sh` too, next to the bootstrap
files (`scp -P <port> install/bootstrap.sh install/gh-login.sh install/glab-install.sh install/glab-login.sh <user@host>:`).
After the bootstrap, run `ssh -t -p <port> <user@host> 'bash glab-install.sh'` as root: it
installs a pinned, checksum-checked `glab` and puts `glab-login.sh` into the `orca` user's home
for step 5. The bootstrap's "GitHub token" line does not apply on GitLab: skip it.

## 4. Pair this Orca with the server

The pairing link is a secret: keep it inside one pipeline.

```sh
link=$(ssh -p <port> <user@host> "sudo -iu orca orca-ide pair --address <tailscale-ip> --json" | grep -o 'orca://pair[^"]*' | head -n1) \
  && orca environment add --name <name> --pairing-code "$link"; unset link
orca status --environment <name>
```

## 5. The accounts (the user types, you watch)

**Claude.** Open a terminal:
`ssh -t -p <port> <user@host> 'sudo -iu orca orca-ide account add --agent claude'`.
The user signs in in their browser. Then select that account yourself, or the bots will fail
with "Claude isn't signed in": `sudo -iu orca orca-ide account list --agent claude` to find it,
then `sudo -iu orca orca-ide account select --agent claude --account <id>`.

**GitHub.** The bots act with the owner's fine-grained token limited to the repo, or with a
dedicated bot account that is a collaborator on that repo only. First ask the user which one:
**their own token**, or a **dedicated bot account** (optional; recommend the bot account when the
repo is public, so readers can tell the owner's words and labels from the bots'). For the bot
account, walk the user through docs/manual-setup.md#a-dedicated-bot-account-optional (create the
account, invite it, accept the invitation as the bot account, then its token: classic or
fine-grained depending on who owns the repo), and skip the recipe below. For their own token, ask
the user to create it at https://github.com/settings/personal-access-tokens/new with:
- Repository access: *Only select repositories* → the repo;
- Permissions: Contents, Issues, Pull requests: *Read and write*; Actions: *Read*;
- an expiry date that suits them.

Then open a terminal: `ssh -t -p <port> <user@host> 'sudo -iu orca bash ~/gh-login.sh <repo>'`.
The token is typed there, never shown. Check with `ssh ... 'sudo -iu orca gh auth status'`.
With a bot account, check that `gh-login.sh` printed no `⚠️` line: one means the account
cannot push yet (most often the invitation was not accepted); fix it and run it again.

**GitLab.** The bots act with one token, limited to the project. Ask the user to create one of two
kinds, depending on the instance:
- a **project access token** where the instance offers one: a self-managed GitLab (any tier), or
  gitlab.com Premium or Ultimate (project → Settings → Access tokens);
- otherwise (gitlab.com Free) the **personal access token of a bot account**: a dedicated GitLab
  account, member of this project only, then its token (User settings → Access tokens).
Either way: role **Developer**, scopes `api` and `write_repository` only, and an expiry date
(when it expires the squad stops: run `glab-login.sh` again with a new token).
Then open a terminal: `ssh -t -p <port> <user@host> 'sudo -iu orca bash ~/glab-login.sh <project> <url>'`,
with `<url>` the instance url of step 1. The token is typed there, never shown. Check that
`glab-login.sh` printed no `⚠️` line: one means a missing or extra scope, or a token that cannot
push to the project; fix it and run it again. Then check with
`ssh ... 'sudo -iu orca glab auth status --hostname <hostname>'` (`<hostname>` is the host the
script printed, with its port if any). On GitLab, skip the GitHub part above.

## 6. The kit and the repo on the server

First check, on this computer, that the kit's `HEAD` is a release:

```sh
git describe --tags --exact-match HEAD
```

If it prints no `vX.Y.Z`, **stop** before anything is shipped, and tell the user: only a release
has a `squad` binary for the server, and the kit cannot run without it. The way out is to check out
the latest release with `git checkout "$(git describe --tags --abbrev=0)"`, then start this step
again.

Then ship the kit as committed (no local junk), fetch that release's `squad` binary (`<vX.Y.Z>` is
the tag printed above), clone the repo, register it in Orca and render. Run the commands one by one,
in this order:

```sh
git archive --format=tar HEAD | ssh -p <port> <user@host> \
  'rm -rf /home/orca/agentic-squad && mkdir -p /home/orca/agentic-squad && tar -x -C /home/orca/agentic-squad && chown -R orca:orca /home/orca/agentic-squad'
ssh -p <port> <user@host> "sudo -iu orca bash -lc 'echo <vX.Y.Z> > ~/agentic-squad/.kit-version && ~/agentic-squad/install/squad-binary.sh'"
ssh -p <port> <user@host> "sudo -iu orca bash -lc 'mkdir -p ~/projects && { [ -d ~/projects/<repo-name> ] || git clone https://github.com/<repo>.git ~/projects/<repo-name>; } && orca-ide repo add --path ~/projects/<repo-name>'"
ssh -p <port> <user@host> "sudo -iu orca /home/orca/agentic-squad/squad/render.sh /home/orca/projects/<repo-name>"
```

The second command checks the binary against the release's `SHA256SUMS`. If `squad-binary.sh` exits
non-zero, stop there and tell the user what it printed: do not go on to the render.

On GitLab, the clone in the third command is
`git clone <url>/<project>.git ~/projects/<repo-name>`
(with `<url>` the instance url of step 1 and `<repo-name>` the last part of the project path),
instead of the github.com one.

The last command must print "Rendered 10 bots…" and the foreman's name: `foreman`, or
`<prefix>-foreman` with a `bot_prefix`. Use that name below. Its last line names the squad's home
(`Next: SQUAD_HOME=<home> .../squad/apply.sh`): `/home/orca/.squad`, or
`/home/orca/.squad-<prefix>` with a `bot_prefix`. Keep that `SQUAD_HOME` for step 7. It fails if `.factory/project.yaml` is not on
the default branch yet: go back to step 2.

Then check the agents the profile names, with that `SQUAD_HOME`:

```sh
ssh -p <port> <user@host> "sudo -iu orca env SQUAD_HOME=<home> /home/orca/agentic-squad/squad/agents.sh check"
```

Go to step 7 only on exit 0. On exit 1, tell the user each agent named on a ❌ line (not installed,
or not signed in): the kit installs only Claude, so any other agent is theirs to install and sign
in on the server (`orca-ide account add --agent <agent>`, then `orca-ide account select --agent <agent>`).

## 7. The foreman, then the squad

1. Ask the user to create the first bot in Orca: **Bots → + → New bot**, named exactly as the foreman's name from step 6,
   computer **`<name>`** (the server, not this computer), agent Claude → Create.
2. Install its instructions, with the `SQUAD_HOME` that `render.sh` printed in step 6:
   `ssh ... "sudo -iu orca env SQUAD_HOME=<home> /home/orca/agentic-squad/squad/apply.sh"`.
   It installs the foreman's SOUL and creates the labels. It ends with "bots to create first:"
   and exit code 2: that is expected, the foreman creates them next.
3. Hand over:
   ```sh
   orca orchestration send --on <name> --to bot:<foreman-name> --type handoff \
     --subject "Build the squad" --body "Build the squad, as your SOUL.md says."
   ```
4. The foreman offers 9 "Create bot" cards in Orca: the user accepts each one. The foreman then
   installs every SOUL and creates the 12 automations, and reports a table. Wait for it
   (`orca orchestration check`) and relay the table.

## 8. The web board (optional)

**Offer** the web board: the squad board, served by the server as a page, read-only, to the
user's tailnet only, to follow the squad from a phone (the Orca mobile app shows no plugin). It
needs Node.js on the server: if `NODE_MAJOR` was empty in step 3, run the bootstrap again with
`NODE_MAJOR=24` first. On a yes:

```sh
ssh -p <port> <user@host> "sudo -iu orca env SQUAD_HOME=<home> /home/orca/agentic-squad/squad/board-web.sh install"
```

Give the address it prints. Every sync rebuilds it; `board-web.sh remove` takes it away.

**GitLab.** The web board works on GitLab too: offer it the same way, with the same
`board-web.sh install` command. It reads the project with the server's `glab`, signed in at step
5, and needs no other setting. Tell the user that the Orca panel works on
GitLab too, with the `glab` signed in on their own computer (`docs/squad-board.md`, "On GitLab").

## 9. First run

Check the automations exist: `ssh ... "sudo -iu orca orca-ide automations list"`.

Then **offer** (ask first) to open a first issue with the "New topic" template, about a small
real problem in their repo. Within 3 minutes the PO bot picks it up and asks the user for a
Go / No-go in Orca. That is the squad working.

End with a short summary: the server, the bots, where the human decides (Orca, "Needs you"),
how to change the rules (`.factory/policy.yaml`, then ask the foreman to "sync"), and the
docs in `docs/`.
