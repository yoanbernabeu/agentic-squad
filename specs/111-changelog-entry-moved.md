# Spec #111: a release Go holds when only the surroundings of the changelog entry moved

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/111, size L, not split. Yoan gave the Go
on the [opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/111#issuecomment-8037996167)
as written, [relayed on the issue](https://github.com/yoanbernabeu/agentic-squad/issues/111#issuecomment-8038067074).

How it works today (checked on `origin/main` at `eaad326`, v0.34.0):

- **The check.** The "Release Go check" of `squad/bots/review/SOUL.md` is one `sh` block (#77). With
  `<A>` the approved commit, `<H>` the PR head, `<B>` and `<N>` their merge bases with `main`, it
  prints `<approved> <current> <path>` for each file of the diffs `<B>..<A>` and `<N>..<H>`. A
  fingerprint is the SHA-256 of the file's diff with 3 context lines, line numbers dropped, or `-`
  when the file is not in that diff. The result is `same` when `<A>` is an ancestor of `<H>` and every
  line has two equal fingerprints. This spec calls that comparison the **strict check**.
- **Who reads it.** The gatekeeper keeps the Go on `result=same` in review's
  `factory:release-check` marker, and otherwise asks again, naming the files. Release merges a later
  head only on the gatekeeper's `factory:release-holds` marker. Neither reads the fingerprints.
- **The case of #108** (PR #109), replayed: `<A>` = `7b04be2` on `ddca028`, `<H>` = `e272a22` on
  `38f3a46`. 58 files, 57 equal, only `CHANGELOG.md` differs. The topic's three sections are the same
  text. In the first diff the topic adds `## [Unreleased]` above 0.32.2; in the second the heading is
  already on `main`, above 0.33.0.
- **The strict check can also miss a real move** (run). `main` holds four entries of other topics under
  `## [Unreleased]`, `### Added`, and the approved topic adds its own after them. `main` then releases
  them by adding a version heading above, and the merge leaves the topic's entry under that released
  version, with no conflict. The 3 context lines are the same, so the strict check says `same`. The
  issue wants the Go to fall there: criterion 5 covers it.

## User story

As a project owner with several topics in progress, I want my release Go to hold when a topic's
changelog entry is unchanged and only what surrounds it moved, so that I am not asked again for a
change I already approved.

## Acceptance criteria

Criteria 1 to 7 are about the check's block, run as rendered, in a throwaway repo, as
`TestRuleReleaseGoHoldsOnlyWhenOnlyMainCameIn` does. "The Go holds" means `same`; "the Go falls" means
`differs`, naming `CHANGELOG.md`. Unless said otherwise, `<A>` is an ancestor of `<H>` and every other
file is equal.

**Terms**

- **The changelog** is the file `CHANGELOG.md` at the root of the repo: this exact path, no other.
- **Its Unreleased part** goes from the line `## [Unreleased]` to the next line that starts with
  `## `, or to the end of the file. A changelog without that line, whose first `## ` line is a version,
  has an empty Unreleased part just above that version.
- **A side** is a pair: `<B>` and `<A>` for the approved side, `<N>` and `<H>` for the current one.
- **The topic's entry**, on a side, is what the topic adds to the Unreleased part: for each `### `
  section it adds, or adds lines to, in the order of the file, the title line, then the added lines. The title
  belongs to the entry whether the topic or `main` wrote it. The heading `## [Unreleased]` does not.
- A side **is an entry** when its two versions have the recognised format (criterion 6) and all the
  topic does to the changelog is to add its entry, which is not empty: every line outside the Unreleased
  part is unchanged, every section and line that `main` has in it is still there, in the same order, and
  in each section the topic's lines are in one piece, start with a `- ` line, and do not cut an item of
  `main` in two. Blank lines at the start and the end of a section, and around the topic's piece, do not
  count; every other blank line does.

### The Go holds

1. **The case of #108.**
   Given the four versions of `CHANGELOG.md` at `ddca028`, `7b04be2`, `38f3a46` and `e272a22`, kept as
   frozen files (whole, or cut after a few versions),
   When the block runs with them as `<B>`, `<A>`, `<N>` and `<H>`,
   Then the Go holds, although the topic adds `## [Unreleased]` on the approved side and `main` has it
   on the current side.

2. **Only what surrounds the entry changed.**
   Given both sides are an entry, with the same titles and the same lines in the same order, byte for
   byte,
   When the block runs,
   Then the Go holds in each of these cases:
   - `main` shipped another version, and `## [Unreleased]` was on `main` on both sides, on one, or on
     neither;
   - `main` now has another topic's entry under `## [Unreleased]`, in a section with the **same
     title**: the topic's lines sit before or after the other's, under the one title;
   - the same, in a section with a **different title**, above or below the topic's;
   - `main` had another topic's entry under `## [Unreleased]` at the Go, and has shipped it since.

3. **The check says what it compared, and names the changelog.**
   Given the entry is the same on both sides and the strict fingerprints differ,
   When the block runs,
   Then the changelog's line is `<e> <e> CHANGELOG.md (entry moved)`, with `<e>` the SHA-256 (64
   lowercase hexadecimal characters) of the entry. When the strict fingerprints are equal too, the line
   is today's. Every other file keeps its line, there is still one line per file, and the block still
   exits 0.
   And the review SOUL says, on both forges, that this line means "compared by its entry, not by its
   surroundings", and that the comment's row copies the path with `(entry moved)` and its **Result:**
   reads: "only `main` came in (`CHANGELOG.md`: same entry, only its surroundings moved)". The
   comment's heading, its table header and its `factory:release-check` marker, `result=same` included,
   are today's, word for word.
   And the SOUL says that a block that fails, or that prints no line for a file of either diff, is
   never `same`.

### The Go falls

4. **The entry itself changed, or something else did.**
   Given the approved side is an entry, and `main` shipped a version since,
   When the block runs, one test for each case,
   Then the Go falls when, on the current side:
   - a word of the entry changed;
   - two lines of the entry, or two of its sections, changed places;
   - a section title changed (`### Changed` became `### Fixed`);
   - the topic changes a line of a released version; the topic removes one;
   - the topic changes a line of another topic's entry; the topic removes one;
   - the entry is split in two places of its section, around another topic's item;
   - the entry sits inside another topic's item;
   - another file differs too: the result names that file, and the changelog's own line says
     `(entry moved)`;
   - another file differs and the changelog is equal: as today.

5. **The entry landed under a released version.**
   Given the approved side is an entry, and on the current side the topic's lines sit under a version
   that `main` has released,
   When the block runs,
   Then the Go falls, in both cases:
   - the topic's lines and their context changed;
   - the strict fingerprints are equal (the scenario of the Context).

   To get there, when the approved side is an entry and both versions of the current side have the
   recognised format, the entries decide, not the strict check: anything but the same entry gives two
   different fingerprints on the changelog's line. This is the only case where the check is stricter
   than today.

### When the strict check applies

6. **The recognised format, and nothing else.**
   Given the four versions of the changelog,
   When one of them does not have the recognised format, or cannot be read, or the approved side is not
   an entry,
   Then the changelog's line is exactly today's: same two strict fingerprints, no `(entry moved)`. The
   format is recognised when all of this is true:
   - `CHANGELOG.md` exists as a regular file (mode `100644` or `100755`), with the same mode in the two
     versions of its side;
   - it has no carriage return and no NUL byte, and ends with a newline;
   - its first line that starts with `## ` is exactly `## [Unreleased]`, or a version,
     `## [<x>.<y>.<z>…` with an optional `v` before `<x>`; after `## [Unreleased]`, the next one, if
     any, is a version;
   - at most one line of the whole file starts with `## [Unreleased]`, in any case;
   - its Unreleased part holds only blank lines, `### <title>` lines (each title once), items (`- `)
     under a title, and, under an item, lines indented by at least two spaces;
   - no line from the top of the file to the end of the Unreleased part holds ```` ``` ````, `~~~` or
     `<!--`. Below, these are allowed.

   One test for each, where `main` shipped a version since the Go, so that the strict fingerprints
   differ: the Go falls, with
   - a second `## [Unreleased]`; a title twice in the Unreleased part;
   - a code fence in the entry, holding a `## ` line;
   - CRLF line ends; no final newline;
   - a mode change by the topic; `CHANGELOG.md` a symbolic link; `CHANGELOG.md` renamed by the topic
     after the Go;
   - versions written `## 1.2.0`, with no brackets; free text in the Unreleased part.

   And with CRLF line ends, or versions with no brackets, when `main` changed nothing near the entry,
   the Go holds as today.

7. **No other file, and no other result, changes.**
   Given a project with no `CHANGELOG.md`, or one whose topic does not touch it, or an entry that moved
   in the same way in `docs/CHANGELOG.md`, `changelog.md` or `CHANGES.md`,
   When the block runs,
   Then its output is today's: the last three fall. The existing cases of
   `TestRuleReleaseGoHoldsOnlyWhenOnlyMainCameIn` pass as they are, and `<A>` not an ancestor of `<H>`
   still makes the Go fall, even with `(entry moved)`.

### Both forges, and the docs

8. **The same on GitHub and GitLab.**
   Given the review SOUL rendered for the `default` and `gitlab` profiles,
   When the check's block is read in each,
   Then the two are identical, there is one such block, and it calls no forge command: only `git` and
   the standard text tools.

9. **The docs say when a Go holds.**
   Given rule 8 of `squad/FLOW.md`, `docs/bots/review.md`, `docs/bots/gatekeeper.md` and
   `docs/bots/release.md`,
   When they are read,
   Then each says that the Go also holds when the topic's entry in `CHANGELOG.md` is unchanged, still
   under `## [Unreleased]`, and only its surroundings moved. `docs/bots/review.md` also says that the
   changelog must be the root `CHANGELOG.md`, with `## [Unreleased]` and `## [x.y.z]` headings, and
   that any other one is compared strictly.
   And the section of `CHANGELOG.md` that links `/issues/111` tells it to users.

Red phase: criteria 1 to 3, the case of 5 with equal fingerprints, and 9 are red today, and so is
the `(entry moved)` line of criterion 4. The rest passes today and must keep passing.

## Out of scope

- The same tolerance for any other file: the neighbouring line of `tests/test.sh` on PR #87 still asks
  for a new Go.
- How changelog entries are written, one file per entry, and the changelogs of other formats.
- The release order, and which topic goes first.
- How the PR is merged (#110).
- The gatekeeper's and release's instructions, the markers, and who resolves a changelog conflict.
- The strict check's own limits for other files: a clean merge that moves a line with its context.

## Existing checks changed

- `internal/render/testdata/golden/{default,gitlab,roles}/bots/review/SOUL.md` and
  `internal/render/testdata/golden/{default,gitlab}/FLOW.md`, read by `TestRenderMatchesTheGoldenFiles`
  (#59): rewritten with `-update`, for the check's block and text (criteria 1 to 6) and rule 8 of the
  flow (criterion 9). No other golden changes.

No other check changes. `TestRuleReleaseGoHoldsOnlyWhenOnlyMainCameIn` (#77) has no changelog in its
repos, and its helper already accepts the line of criterion 3. `TestRuleReleaseShipsInTheOrderOfTheGo`
(#77) still finds the marker, unchanged.

## Technical impact

- `squad/bots/review/SOUL.md` (dev): the block gains the comparison by entry, for `CHANGELOG.md` only;
  the text after it says what the new line means and how the comment reports it. It stays one `sh`
  block, the one that defines `fp()`: the tests find it that way. It is a template: it must not hold
  two braces in a row that the render would read as a placeholder.
- The block reads the versions with `git cat-file`, not from the working tree, and leaves no file in
  it. `git`, `sed`, `sha256sum` and a POSIX `awk` (Ubuntu's is mawk) are enough: no new dependency. A
  prototype of about 65 lines gives the expected result on #108 and on the main cases above, with mawk
  and with gawk, and passes the existing cases of the check.
- `squad/FLOW.md`, `docs/bots/review.md`, `docs/bots/gatekeeper.md`, `docs/bots/release.md`,
  `CHANGELOG.md` (dev): criterion 9.
- `internal/render/release_test.go`, the goldens, and the frozen changelogs under
  `internal/render/testdata/` (tests). The frozen files replace any read of the kit's own history.
- Stored data: none. The markers keep their format.
- Overlap with #110: `CHANGELOG.md` and `docs/bots/release.md`, in other paragraphs. #110 changes
  release's SOUL and its goldens, which this topic leaves alone.
- Squads already installed: "update" renders the new SOUL. A check already posted keeps its result.
- Estimated size outside the tests lane: about 120 lines added, 15 removed.

## Risks

- **self-change**: applies, `squad/` changes. A human reads the diff.
- **release**: applies as usual, and this topic changes when its Go holds. The brief accepts that the
  Go covers the entry's text, its section titles and its place under `## [Unreleased]`, no longer the
  version or the entries next to it. Every other file is compared as today.
- The tolerance could hide a real change. It is limited to one path and one format, both sides must be
  pure additions, and any doubt goes back to the strict check.
- A changelog with a code fence, a comment or free text in its Unreleased part gets no tolerance until
  the next version ships. It costs a question, as today.
- An entry whose first line is the same as the next item's first line can be cut at another place, and
  read as different. It only asks for a new Go.
- The block gets longer, and a bot runs it by copying it. A copy that breaks prints no line, or a wrong
  one, for the changelog: criterion 3 says that this is never `same`.
- No other rule applies: **open-questions** (none), **user-data** (no stored format),
  **new-dependency** (none), **security** (no permission or secret), **large-diff** (about 135 lines),
  **untrusted-instructions** (the issue is the owner's and gives agents no order).

## Open questions

None.
