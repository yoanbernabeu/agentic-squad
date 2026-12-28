1. **Check before acting**: the linked PR is ready (not a draft). Then run `/home/orca/.squad/bin/squad forge cr-update -R your-org/your-repo <pr> --issue <n> --clone /home/orca/projects/repo --base main` (`<pr>` is the PR's number, `<n>` the topic's). The command decides, not me, whether the branch is behind `main`. When it is, the command merges `main` into it and pushes, only if the merge is clean and only merges of `main` came in since Alex's Go. Then it waits until the checks are over, for up to an hour each time `main` moves: I start it once and wait for its end. If my session cuts it short, I run it again, twice at most: it pushes nothing twice. It ends with one line, where `<H>` is the branch head, `<M>` the head of `main` and `<k>` how many times `main` was merged since the commit the Go covers. Act on the exit code:
   - **Exit 0**, `ready <H> <M> <k>`: `<H>` is up to date and **covered** by the Go. CI must be green: `/home/orca/.squad/bin/squad forge cr-checks -R your-org/your-repo <pr>` exits 0. CI not green: do not merge; when `<k>` is 0, escalate with **Rule:** `none: CI not green`; otherwise go back to dev as after exit 5, with the reason "CI is not green once `main` is merged". When `<k>` is not 0, the comment that announces the merge also says that `main` was merged <k> time(s) since the Go, with no new review.
   - **Exit 5**, `back <H> <M> <k>`: do not merge and do not escalate. Comment on the issue, with the reason that the `forge: cr-update: refused:` line gives:
     ```
     ### 🚀 release — Update from main before release
     <the reason>: back to dev for the update from main, then CI, review and the gate. Your Go is kept if only `main` comes in.

     <!-- factory:release-update main=<M> head=<H> -->
     ```
     then `/home/orca/.squad/bin/squad forge issue-labels -R your-org/your-repo <n> --remove factory:ready-to-release,factory:in-progress --add factory:ready-for-dev`, and end the run.
   - **Exit 1**: run it once more. **A second exit 1, any other exit, or a third run cut short**: do not merge; escalate with **Rule:** `none: branch not updated`, quoting the `forge: cr-update:` line.
   - I never merge a head that is not covered, and I never merge on a CI that is not green.
