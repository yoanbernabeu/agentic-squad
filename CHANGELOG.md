# Changelog

Notable changes to agentic-squad. The kit follows [semantic versioning](https://semver.org/)
from its first release.

## Unreleased

### Added
- The kit: ten bots (foreman, discovery, po, spec, spec-review, gatekeeper, tests, dev, review,
  release), their scheduled automations and labels, rendered for any repo from a
  `.factory/project.yaml` profile and a `.factory/policy.yaml` policy.
- The `install-squad` skill: the whole install from Orca, with the user only signing in.
- `install/bootstrap.sh`: an Ubuntu 24.04 server running Orca headless behind Tailscale.
- The `factory-guard` CI check: each bot stays in its lane. On a squad branch, a commit without
  a `Factory-Role` trailer is held to the dev's lane.
- Updates: ask the foreman to "update". `squad/update.sh` compares the installed kit with the
  latest version, and installs it after your Go, keeping the old one as a backup.
- Very experimental: `orca-board/`, an Orca panel that shows at a glance what waits for you and
  why, and every topic the squad has in hand: the face of the bot at work, a small track of the
  steps, and only what is stuck or failing. With what moved since your last look, the issues no
  bot picks up and a button that brings them in, the topics shipped this week, a status bar
  count and a notification when a topic starts waiting. Not part of the install.
- Bot name prefixes, for several squads on one server (`bot_prefix`).
- A configurable size above which a PR waits for a human (`large_diff_lines`, 1000 by default).
- The website and docs, at https://agentic-squad.yoandev.co.
- An avatar for each bot (`squad/bots/<bot>/avatar.png`), to use as its picture in Orca.
- A docs page for each bot: what wakes it up, what it may change, who it hands over to and
  when it asks for you.
