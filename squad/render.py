#!/usr/bin/env python3
"""Kept for older kits' updates (#59): render is the kit's binary, `squad render`.

The update of every kit up to v0.29.x (update.sh, and from v0.28.1 its squad binary) checks a
new kit with `python3 <new kit>/squad/render.py --project <clone> --out <dir> --kit <kit>`, once
per squad of the server, before it installs it. This hands those arguments to the new kit's own
binary, <new kit>/bin/squad, fetched first by the new kit's install/squad-binary.sh (SHA256SUMS
checked; nothing fetched when that version is already there). The release: KIT_VERSION when it
names one, else the latest of KIT_SOURCE (what those updates download). Kits up to v0.27.x then
copy the new kit, its bin/squad included, so they install the binary too. No binary: one
message, exit 1, and the update stops with nothing changed.
"""
import json
import os
import re
import subprocess
import sys
import urllib.request

KIT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def fail(why):
    sys.exit(f"render: no squad binary for the new kit ({why}): it cannot be checked, nothing changed")


def latest():
    src = os.environ.get("KIT_SOURCE") or "yoanbernabeu/agentic-squad"
    try:
        with urllib.request.urlopen(f"https://api.github.com/repos/{src}/releases/latest", timeout=30) as r:
            return json.load(r)["tag_name"]
    except Exception as e:  # noqa: BLE001 - any failure means no version
        fail(f"the latest release of {src} could not be read: {e}")


if __name__ == "__main__":
    version = os.environ.get("KIT_VERSION", "")
    version = version if re.fullmatch(r"v\d+\.\d+\.\d+", version) else latest()
    got = subprocess.run(["bash", os.path.join(KIT, "install", "squad-binary.sh"), version], stdout=sys.stderr, check=False)
    if got.returncode != 0:
        fail(f"install/squad-binary.sh {version} exited {got.returncode}")
    binary = os.path.join(KIT, "bin", "squad")
    sys.exit(subprocess.run([binary, "render", "--source", KIT, *sys.argv[1:]], check=False).returncode)
