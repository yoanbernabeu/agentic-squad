#!/usr/bin/env python3
"""The forge helper's old command, for the bots that still hold it (#59).

render copies this file into each squad's home as <home>/forge.py. The bots now call
<home>/bin/squad forge <verb> -R <repo> ...; a bot rendered by an older kit, or a session started
before the sync, may still run python3 <home>/forge.py <verb> ...: this hands the call, unchanged,
to <home>/bin/squad forge, whose output and exit code are this script's.
"""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
BINARY = os.path.join(HERE, "bin", "squad")

if __name__ == "__main__":
    os.environ["SQUAD_HOME"] = HERE
    try:
        os.execv(BINARY, [BINARY, "forge", *sys.argv[1:]])
    except OSError as e:
        sys.exit(f"forge.py: cannot run the squad binary {BINARY} ({e.strerror}): sync the squad (render.sh, apply.sh)")
