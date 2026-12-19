# Troubleshooting

Problems met while building and running the kit, and their fix.

## The bots fail with "Claude isn't signed in"
The Claude account was added but not **selected**: Orca stays on its `system` account.
`sudo -iu orca orca-ide account select --agent claude --account <id>`.

## An automation never runs, and nothing says why
Its precheck exits non-zero, so the run is skipped silently. Run the precheck by hand as the
`orca` user (`orca-ide automations show <id>` prints it). Common causes: `gh` is not signed in for
the `orca` user, or the label in the precheck does not exist on the repo.

## The release is tagged but GitHub Pages refuses to deploy
The `github-pages` environment only accepts the default branch. Allow tags:
`gh api -X POST repos/<repo>/environments/github-pages/deployment-branch-policies -f name='v*' -f type=tag`.

## `render.sh` says `.factory/project.yaml` is missing
The squad reads the profile from the **default branch**. Merge the profile PR, then run it again.

## `render.sh` says a folder "holds another squad"
`render: <home> holds another squad (...): nothing written`. The folder belongs to another squad
(another `repo` or `bot_prefix` in its `project.yaml`), or its `project.yaml` cannot be read: the
kit refuses to overwrite it, and wrote nothing.
- It really is another squad's folder: render this squad into its own home instead. With no
  `SQUAD_HOME`, `render.sh` picks it from the profile (`~/.squad`, or `~/.squad-<bot_prefix>`).
- It is this squad's own home, for example after `repo` changed in `.factory/project.yaml`: move
  the old home aside, never delete it (`mv <home> <home>.old`; `update.sh` ignores that backup),
  then render again with `SQUAD_HOME=<home> <kit>/squad/render.sh <clone>`, then ask the squad's
  foreman to "sync".

## Two prefixed squads already overwrote each other (older kits)
With older kits, every squad rendered into the same `~/.squad`, so on a server with two prefixed
squads it holds only the last one rendered. That one moves to its own `~/.squad-<prefix>` by
itself on its next "update" + "sync", and `~/.squad` becomes a link to it. The other squad's
definitions are gone from the server; recover it by hand, as `orca`, in this order:
1. Render it again into its own home:
   `SQUAD_HOME=~/.squad-<prefix> <kit>/squad/render.sh <its clone>`.
2. Install it: `SQUAD_HOME=~/.squad-<prefix> <kit>/squad/apply.sh`. This installs new SOULs that
   name `~/.squad-<prefix>`, and renames that squad's automations to `<prefix>: <name>`.
3. Only then ask its foreman to "sync".

Its foreman cannot do steps 1 and 2 itself: until step 2, its SOUL runs `render.sh` and
`apply.sh` with no argument and no `SQUAD_HOME`, so a "sync" would reach the other squad's home
through the `~/.squad` link.

## `orca-ide status` reports "Browser automation has no backend"
Expected: the server package has no built-in browser. The squad does not need it.

## On Linux the CLI is `orca-ide`, not `orca`
GNOME's screen reader already owns `/usr/bin/orca`.

## Memory limits per terminal are ignored
`ORCA_TERMINAL_MEMORY_MAX` needs cgroup v2. Some VPS (OpenVZ containers on cgroup v1) don't have it:
size the server instead (8 GB of RAM for agents running in parallel).

## Copying files from a Mac adds `._*` files on the server
macOS `tar` adds resource forks. Use `git archive` (as the skill does), or
`tar --no-mac-metadata --no-xattrs`.

## Nested quotes break with `sudo -iu`
`sudo -i` runs a login shell that re-parses the command. For commands with nested quotes, use
`sudo -u orca -H bash -c '...'`.
