# Troubleshooting

Problems met while building and running the kit, and their fix.

## The bots fail with "Claude isn't signed in"
The Claude account was added but not **selected**: Orca stays on its `system` account.
`sudo -iu orca orca-ide account select --agent claude --account <id>`.

## An automation never runs, and nothing says why
Its precheck exits non-zero, so the run is skipped silently. Run the precheck by hand as the
`orca` user (`orca-ide automations show <id>` prints it). Common causes: `gh`, or `glab` on GitLab,
is not signed in for the `orca` user, or the label in the precheck does not exist on the repo.

## A topic keeps `factory:in-progress` and no bot works on it
A run whose precheck locked the topic did not start, or stopped early (it crashed or timed out).
With the check on, the gatekeeper's "Stale locks" automation brings a lock older than
`lock_timeout_hours` (6 hours by default) to you once: a "Needs a human" naming the role that
holds it, since when, and a link to the last comment. Go releases the lock and the topic goes back
to its input label; No-go keeps it, and that lock is not raised again. When the topic already waits
for your answer to an earlier question, you get a "Stale lock" notice instead: the lock is released
by your Go in Orca, only if it is still the lock the notice named, and your `human:go`/`human:no-go`
still answers the earlier question. No lock is ever released without you.
With the check off (`0`), on a GitLab forge, or before the limit, the manual fix stays: check that
no run is still working on it, then remove `factory:in-progress` by hand. On GitHub and on GitLab, run
this on the server as the `orca` user, with `<home>` the squad's home (`~/.squad`, or
`~/.squad-<bot_prefix>`):

```sh
<home>/bin/squad forge issue-labels -R <repo> <n> --remove factory:in-progress
```

On GitHub, `gh issue edit <n> -R <repo> --remove-label factory:in-progress` does the same from your own
computer. You can also remove the label on the issue's page, on both forges.

A stuck topic does not hold back the bot's later topics: each scheduled run gets the topic its own precheck
just took (`squad forge issue-take`, then `squad forge issue-taken`), and only a run whose own precheck
took nothing newer (for example "Run now") is handed this one. The issue's number may stay in
`taken.json`, in the squad's home. For an issue that still exists this needs no hand edit: it is
dropped by the next `issue-taken` that reaches it once the issue is unlocked, or replaced by the
next `issue-take` of that issue.

## A bot stops with `forge: issue-taken: cannot read #<n>`
`gh`, or `glab` on GitLab, cannot read issue `<n>`. When that lasts (the issue was deleted, transferred or converted to
a discussion after its precheck took it), the scheduled runs still work, but `#<n>` stays in
`taken.json` and every run of that bot started by hand stops on it while it is alone in its list.
Then, and only then, remove it by hand. Check first that the issue is really gone
(`<home>/bin/squad forge issue-view -R <repo> <n>`); if it is only a passing error, wait instead. Run
both commands as the `orca` user, with `<home>` the squad's home:

```sh
flock <home>/claim.lock bash -c 't=$(mktemp "$1.XXXXXX") && jq -ces --argjson n "$2" "if length == 1 and (.[0] | type) == \"object\" and all(.[0][]; type == \"array\") then .[0] | map_values(map(select(. != \$n))) else error(\"not a valid queue\") end" "$1" > "$t" && chmod --reference="$1" "$t" && chown --reference="$1" "$t" && mv -f "$t" "$1" || { rm -f "$t"; exit 1; }' _ <home>/taken.json <n>
```

It holds `claim.lock` (the lock the forge helper's verbs take) for the whole edit: it removes `<n>`
from every list, and keeps every other number in order and the file's owner and mode. If anything
goes wrong (the file is missing or is not a valid queue, `jq` fails), it exits non-zero and leaves
`taken.json` as it was.

The list named in the message can be another bot's, when the bot asked with the wrong labels.

## A bot says `a topic was taken under another list`
`squad forge issue-taken` exited with code 5: the bot asked for its topic with the wrong list of labels,
and a topic is recorded under another list that shares a label with it. No lock and no record of that
other list was changed, and the bot asks again by itself, with the command of its own instructions.

When it happens twice in a run, the bot stops and tells you: the labels of its instructions and those of
its automation's precheck no longer match. Ask the squad's foreman to "sync", and do not edit
`taken.json`: the topic stays there for the right bot.

## The release is tagged but GitHub Pages refuses to deploy
The `github-pages` environment only accepts the default branch. Allow tags:
`gh api -X POST repos/<repo>/environments/github-pages/deployment-branch-policies -f name='v*' -f type=tag`.

## The kit or a squad has no squad binary
The kit's tooling is the `squad` binary: `<kit>/bin/squad` for the scripts of `squad/`, and
`<home>/bin/squad` for the bots (`<home>/bin/squad forge ...`). Without it, `squad/*.sh` print
`no working squad binary in <kit>/bin` and stop, and the bots' forge calls fail. As `orca`, run
`~/agentic-squad/install/squad-binary.sh`: it fetches the binary of the kit's release
(`<kit>/.kit-version`) for the server and checks it against the release's `SHA256SUMS`. Then
ask the squad's foreman to "sync" (or run `render.sh` then `apply.sh`), which copies it into each
home. It exits 1 and installs nothing when it cannot: a kit with no release version (installed
from a checkout: build it with Go, `go build -o bin/squad ./cmd/squad`, or check out a release
tag), a release whose binaries are not attached yet (wait a few minutes), or an archive that does
not match `SHA256SUMS`: do not work around that one, open an issue. There is no Python fallback
any more.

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
