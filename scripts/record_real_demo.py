#!/usr/bin/env python3
"""Record the local Komodo Tunnel demo as an asciinema cast and SVG."""

import json
from pathlib import Path
import subprocess
import sys
import time


def komodo_record_demo():
    komodo_script = Path(__file__).with_name("real_demo.sh")
    komodo_output = Path(sys.argv[1] if len(sys.argv) > 1 else "komodo-demo.cast")
    komodo_start = time.monotonic()
    komodo_header = {
        "version": 2, "width": 80, "height": 28,
        "timestamp": int(time.time()), "title": "Komodo Tunnel",
        "env": {"TERM": "xterm-256color", "SHELL": "/bin/bash"},
    }
    with komodo_output.open("w", encoding="utf-8") as komodo_file:
        print(json.dumps(komodo_header), file=komodo_file)
        with subprocess.Popen(
            ["bash", str(komodo_script)], stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT, text=True, encoding="utf-8",
        ) as komodo_proc:
            for komodo_line in komodo_proc.stdout:
                komodo_elapsed = round(time.monotonic() - komodo_start, 3)
                print(json.dumps([komodo_elapsed, "o", komodo_line]), file=komodo_file)
            if komodo_proc.wait():
                raise SystemExit("Komodo Tunnel demo failed. Check the cast for details.")

    komodo_svg = komodo_output.with_suffix(".svg")
    if komodo_output == komodo_svg:
        raise SystemExit("Use a .cast or .json file for the recording.")
    with komodo_output.open("rb") as komodo_cast:
        subprocess.run(["npx", "svg-term", "--out", str(komodo_svg), "--window",
                        "--height", "28"], stdin=komodo_cast, check=True)
    print(f"Recorded {komodo_output} and {komodo_svg}")


if __name__ == "__main__":
    komodo_record_demo()
