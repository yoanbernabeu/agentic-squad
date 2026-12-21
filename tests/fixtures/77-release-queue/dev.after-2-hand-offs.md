**After 2 hand-offs.** When 2 trusted markers with `main=<M>` are already on the issue and you cannot finish the update for `M` in your own lane, make no hand-off 3. Post a "Needs a human" in the policy's format with **Rule:** `none: update from main not finished after 2 hand-offs` (a bot may ask for a human on top of the rules), what is left, the two hand-off comments linked, and these lines (`<left>` is what is left in a few words, for example "`{{tests}}a.sh` still conflicts"; `<M7>` and `<next>` as below):
- **Question:** "the update from `main` at `<M7>` is not finished after 2 hand-offs (<left>): will you finish it yourself?"
- **If `human:go`** and **If `human:no-go`:** the same texts as for a conflict in specs or a protected path.

Then `<!-- factory:update-escalated main=<M> -->` and `<!-- factory:next=<the label you would have handed over to> -->`, then `factory:needs-human` and the lock removed in one command, and ask {{owner}} in Orca. With 0 or 1 marker for `M`, hand off instead.

