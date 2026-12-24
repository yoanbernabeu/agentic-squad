1. **Check before acting**: the linked PR is ready (not a draft). Then start an Orca worker on the topic's branch that changes and pushes nothing; after `git fetch origin`, `H` is `git rev-parse origin/<branch>` and `M` is `git rev-parse origin/main` (`<branch>` is the `headRefName` of `/home/orca/.squad/bin/squad forge cr-view -R your-org/your-repo <pr>`). `A` is the approved commit: the `head=` of the latest trusted `<!-- factory:release-go head=<A> -->` marker on the issue. `H` is **covered** when `H` is `A`, or when the issue holds a trusted `<!-- factory:release-holds approved=<A> head=<H> -->` posted after the comment that holds that latest `factory:release-go` marker (a topic with no `factory:release-go` marker, whose Go came before the queue existed, is covered by that Go).
   - When `git merge-base --is-ancestor origin/main <H>` fails (the branch is behind `main`, whether it conflicts or not), or `H` is not covered: do not merge and do not escalate. Comment on the issue, with `<M7>`, `<H7>` and `<A7>` the first 7 characters of `M`, `H` and `A`:
     ```
     ### 🚀 release — Update from main before release
     <`main` at `<M7>` is not in the branch | the branch head `<H7>` is not the approved commit `<A7>` and no "Release Go holds" names it>: back to dev for the update from main, then CI, review and the gate. Your Go is kept if only `main` comes in.

     <!-- factory:release-update main=<M> head=<H> -->
     ```
     then `/home/orca/.squad/bin/squad forge issue-labels -R your-org/your-repo <n> --remove factory:ready-to-release,factory:in-progress --add factory:ready-for-dev`, and end the run.
   - Up to date and covered: CI must be green, `/home/orca/.squad/bin/squad forge cr-checks -R your-org/your-repo <pr>` exits 0. CI red or pending: do not merge; escalate with **Rule:** `none: CI not green`.
   - I never merge a head that is not covered, and I never merge on a CI that is not green.
