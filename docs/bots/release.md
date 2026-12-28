# release

<img src="../../squad/bots/release/avatar.png" width="220" align="right" alt="The release robot: a postman cap, a paper scarf, a mail bag and a parcel">

The postman. After your Go, release merges, versions, publishes and tells the users who reported
the problem that it is fixed.

## At a glance

- **Wakes up on:** `factory:ready-to-release`, which only happens after your `human:go`, relayed
  by the gatekeeper. Checked every 3 minutes by default (see [`schedule.every_minutes`](../configuration.md)).
- **May change:** it merges `main` into the approved branch, as one merge commit that git alone
  computes, merges the PR, pushes a tag and publishes a release on GitHub or GitLab. It never
  changes code.
- **Hands over to:** nobody: the topic ends with `factory:released`.
- **Asks you:** when the PR is still a draft or CI is not green, when the forge refuses the merge
  (with the reason of the refusal, or saying that it is not known), when it cannot tell whether
  the branch is up to date, or when the deploy fails. A branch that is only behind `main` is not
  a question for you: release updates it, or sends it back to dev when `main` does not merge
  cleanly.

## What it does

Topics are released one at a time, in the order of your Go: the topic whose Go came first goes
first, and the others wait their turn. A topic waiting for your answer leaves the queue and
comes back with its earlier Go.

1. Checks before acting: the PR is out of draft, the branch holds the latest `main`, and your Go
   covers its head. When the branch is behind, release [updates it itself](#the-update-from-main)
   if the merge is clean, and waits for the checks. CI must be green; otherwise nothing is merged:
   the topic goes back to dev when `main` was just merged in, and release asks you when it was not.
   With [`planned_protected_changes`](../configuration.md#a-planned-change-in-a-protected-path) on, a
   guard that is red only for the protected files you pushed as planned does not stop it.
2. Merges the PR, with the merge method of your project, and deletes the branch. Only the approved
   commit is merged: if the head of the branch moved, the forge merges nothing. With `rebase` on
   GitHub, a branch that was updated from `main` is merged with a merge commit instead, since
   GitHub cannot rebase it, and the comment on the topic says so. On GitLab, the project's own
   merge method decides whether a merge commit is made. When the merge is refused, release checks
   everything once more, then asks you, with the reason: for example, a repo setting that does not
   allow merge commits. It never changes that setting itself.
3. Computes the next version from the last `v*` tag: a `feat:` commit makes a minor version,
   otherwise a `fix:` makes a patch. Never a major one without your decision.
4. Tags the release branch and publishes a release on GitHub or GitLab, with notes written
   for your users, in your project's language.
5. Checks the deploy, if your project has one, and that your site answers.
6. Closes the loop: comments "Shipped in vX.Y.Z" on the topic and closes it, writes a short,
   friendly message on each feedback issue it fixes, and closes each one that no other open
   topic links. One still linked by another open topic stays open, and its message says so.
7. Unblocks the waiting topics: for each open topic labelled `factory:blocked`, it reads its
   dependencies again. When none is open any more, it removes `factory:blocked` with an
   "Unblocked" comment, and the topic moves on. When a dependency was closed as not planned, or
   is not found, it asks you whether the topic should go on without it. Between releases, the
   [gatekeeper](gatekeeper.md)'s "Waiting topics" check does the same every 15 minutes.

**A piece of a split topic.** When the topic is a piece of a [split](po.md#large-topics), and
not the last one, release only checks and merges it: the piece is **inactive**, meaning no user
entry point reaches it and no user documentation mentions it, so there is no version, tag,
notes, changelog entry, deploy check or user message. It notes the merge on the original topic
and closes the piece. The last piece is released as any topic: its notes announce the whole
feature and list the pieces, and the original topic is closed with it.

## The update from `main`

Other topics ship while yours waits, so an approved branch is often behind `main`. When the merge
is clean, release merges `main` into the branch itself, with the command `squad forge cr-update`:
git computes the merge, and nobody edits it. Your Go then holds with no new review, because the
command proves that only clean merges of `main` came in since the commit you approved. The comment
that announces the release says how many times `main` was merged.

The topic goes back to dev for the update, then through CI, review and the gate, in these cases:

- `main` conflicts with the branch;
- both sides changed a changelog, even if git merges the two: the entry could land under a version
  that is already released;
- it would be the fourth update since your Go: release merges `main` three times at most;
- the branch holds anything else than clean merges since the commit your Go covers.

Your Go is still kept if review then proves that only `main` came in. It also holds when the
topic's entry in `CHANGELOG.md` is unchanged, still under `## [Unreleased]`, and only its
surroundings moved.

A clean merge can still be wrong in meaning: only CI checks the new commit. The command needs git
2.38 or later on the server.

## What it never does

- Merge without your `human:go`.
- Change code, rewrite history or delete a published tag.
- Retry a failed deploy blindly.

## Why it works this way

Shipping is always your decision: the gatekeeper asks you before every release, whatever the
rest of your policy says. Once you said Go, everything after it is mechanical, and the people
who reported the problem hear back without you writing a word.

## Its instructions

[`squad/bots/release/SOUL.md`](../../squad/bots/release/SOUL.md), plus the
[rules shared by the whole squad](../../squad/bots/COMMON.md).
