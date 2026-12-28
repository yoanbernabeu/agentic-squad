# Quick start

From nothing to your first topic handled by the squad, in about 20 minutes of your time.
The `install-squad` skill does the work; you sign in and click where only you can.

## What you need

- **A server**: Ubuntu 24.04, root access over SSH with your key. 4 vCPU and 8 GB of RAM are
  comfortable; agents running in parallel need the memory.
- **Orca** on your computer.
- **A Tailscale account** (the free plan is enough), with Tailscale running on your computer.
- **A Claude subscription.**
- **The GitHub or GitLab repo** the squad will work on, with a test command. The squad works test-first.

## Install

1. Clone the kit and open it in Orca:
   ```sh
   git clone https://github.com/yoanbernabeu/agentic-squad.git
   ```
2. In an agent chat on that folder, ask: **install my squad**.
3. Answer its first questions: your server's address and SSH port, your repo, a name for the server,
   and whether the server will host other squads later.

It reads your repo to draft its profile, then asks only what the code cannot tell:

| Question | Default |
|---|---|
| How the bots address you | |
| The language your bots write in | |
| Your timezone, for the schedules | |
| A bot name prefix, if the server will host several squads | none |
| The PR size, in lines, above which the squad waits for you before release | 1000 |
| A short description of your product, if your README is thin | |

All of these live in `.factory/project.yaml`; you can change them later
(see [Configuration](configuration.md)).

The skill then goes through nine steps. Here is where it needs you:

![The install, in nine steps: you answer questions, merge the profile, approve the server, sign in, create the foreman, accept the bots, choose the web board and open a first topic; the skill does the rest](img/install.svg)

| Step | What you do |
|---|---|
| Your repo's profile | Read the `.factory/` files it drafted for your repo, then merge the PR it opens. |
| The server | Open the Tailscale link it shows, and approve the machine. |
| Claude | Sign in to Claude in the browser window it opens. |
| GitHub | Choose the bots' token: your own fine-grained token, limited to your repo, or the token of a [bot account](manual-setup.md#a-dedicated-bot-account-optional) that is a collaborator on that repo only (recommended for public repos, so readers can tell your words from the bots'). It tells you exactly how; paste the token in the terminal it opens. The token is never displayed. |
| The foreman | Create one bot in Orca, the foreman, on your server. |
| The squad | Accept the nine "Create bot" cards the foreman offers. |
| The web board | Say yes or no: it is optional. |
| Your first topic | Say whether it may open a first issue for you, then answer the PO's Go / No-go. |

## On GitLab

Your project lives on GitLab (gitlab.com or a self-hosted instance)? Answer **GitLab** when the
skill asks for the forge, then give your instance URL (default `https://gitlab.com`) and your
project path (`group/project`). The steps stay the same, except two:

- **The server**: the skill also installs `glab`, GitLab's CLI.
- **The token step**: instead of the GitHub token, you create a GitLab token limited to the
  project: a project access token (self-managed GitLab, or gitlab.com Premium or Ultimate), or the
  personal access token of a bot account that is a Developer member of the project (gitlab.com
  Free). Role Developer, scopes `api` and `write_repository`, an expiry date; paste it in the
  terminal the skill opens. It is never displayed.

The web board works on GitLab too, and so does the Orca panel. Every detail:
[Manual setup, On GitLab](manual-setup.md#on-gitlab).

## Your first topic

Open an issue in your repo with the **New topic** template: a small, real problem.
Within a few minutes the PO bot picks it up, writes an opportunity brief and asks you,
in Orca, for a Go or a No-go. Say Go, and watch the topic go through spec, review, tests,
code and review. You will be asked again before anything ships.

## Next

- [How it works](how-it-works.md): the flow, the roles and the guardrails.
- [Configuration](configuration.md): your profile, your policy, the bots' language.
- [Troubleshooting](troubleshooting.md), if something gets stuck.
