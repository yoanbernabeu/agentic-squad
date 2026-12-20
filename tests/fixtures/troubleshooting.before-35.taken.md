It does not hold back the bot's later topics: each scheduled run gets the topic its own precheck
just took (`forge.py issue-take`, then `forge.py issue-taken`), and only a run whose own precheck
took nothing newer (for example "Run now") is handed this one. The issue's number may stay in
`taken.json`, in the squad's home. For an issue that still exists this needs no hand edit: it is
dropped by the next `issue-taken` that reaches it once the issue is unlocked, or replaced by the
next `issue-take` of that issue.
