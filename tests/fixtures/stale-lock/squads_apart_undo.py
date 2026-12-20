#!/usr/bin/env python3
"""Prints tests/squads_apart.sh with #35's edits undone (#33 AC12 checks the sha256 of the result).

#35 adds an eleventh automation ("Stale locks"), so the #24 checks that count ten automations
count eleven; nothing else in tests/squads_apart.sh changes. Each pair is (#35's text, the text
before it); each must occur exactly once.

    squads_apart_undo.py tests/squads_apart.sh | sha256sum
"""
import sys

PAIRS = [('  "Relay human decisions" "Write acceptance tests" "Implement" "Code review" "Ship"\n  "Stale locks")  # #35 AC4: an eleventh automation, the gatekeeper\'s "Stale locks", last\n', '  "Relay human decisions" "Write acceptance tests" "Implement" "Code review" "Ship")\n'), ('check "AC1 — every automation\'s bot is ld-<role> as today" "[ \\"\\$(sa_autobots \'$SA/o1/automations.yaml\' | grep -vc \'^ld-\')\\" = 0 ] && [ \\"\\$(sa_autobots \'$SA/o1/automations.yaml\' | wc -l)\\" = 11 ]"\ncheck "AC1 — no two automations share a name" "[ \\"\\$(sa_names \'$SA/o1/automations.yaml\' | sort | uniq -d | wc -l)\\" = 0 ] && [ \\"\\$(sa_names \'$SA/o1/automations.yaml\' | wc -l)\\" = 11 ]"\n', 'check "AC1 — every automation\'s bot is ld-<role> as today" "[ \\"\\$(sa_autobots \'$SA/o1/automations.yaml\' | grep -vc \'^ld-\')\\" = 0 ] && [ \\"\\$(sa_autobots \'$SA/o1/automations.yaml\' | wc -l)\\" = 10 ]"\ncheck "AC1 — no two automations share a name" "[ \\"\\$(sa_names \'$SA/o1/automations.yaml\' | sort | uniq -d | wc -l)\\" = 0 ] && [ \\"\\$(sa_names \'$SA/o1/automations.yaml\' | wc -l)\\" = 10 ]"\n'), ('  [ "$(sa_count "$h" "^orca-ide${T}automations${T}edit")" = 11 ] || return 1\n', '  [ "$(sa_count "$h" "^orca-ide${T}automations${T}edit")" = 10 ] || return 1\n'), ('sys.exit(0 if len(ld)==11 and len(set(ld))==11 and all(n.startswith(\\"ld: \\") for n in ld) else 1)\' \'$H15.orca/autos.json\'"\n', 'sys.exit(0 if len(ld)==10 and len(set(ld))==10 and all(n.startswith(\\"ld: \\") for n in ld) else 1)\' \'$H15.orca/autos.json\'"\n'), ('check "AC16 — first pass migrated and renamed (state after 14 and 15)" "[ -L \'$H16/.squad\' ] && [ \\$(sa_rc ac16r1) = 0 ] && [ \\$(sa_rc ac16a1) = 0 ] && [ \\"\\$(grep -c \\"^orca-ide${T}automations${T}edit\\" \'$SA/run/ac16.log1\')\\" = 11 ]"\n', 'check "AC16 — first pass migrated and renamed (state after 14 and 15)" "[ -L \'$H16/.squad\' ] && [ \\$(sa_rc ac16r1) = 0 ] && [ \\$(sa_rc ac16a1) = 0 ] && [ \\"\\$(grep -c \\"^orca-ide${T}automations${T}edit\\" \'$SA/run/ac16.log1\')\\" = 10 ]"\n')]

text = open(sys.argv[1], encoding="utf-8").read()
for new, old in PAIRS:
    if text.count(new) != 1:
        sys.exit("squads_apart_undo.py: an edit of #35 is not there once")
    text = text.replace(new, old)
sys.stdout.write(text)
