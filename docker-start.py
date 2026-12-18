"""Expand the image once, offline, before handing PID 1 to the requested command."""
from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path
import re
import subprocess
import sys

STORE = Path("/opt/scada-image")
READY = STORE / "ready"


def mount_points():
    # A bind mount can hide a shipped directory, e.g. a custom driver.
    # Never populate such a mount with files from the compressed image.
    with open("/proc/self/mountinfo") as mounts:
        for line in mounts:
            path = line.split()[4]
            if path.startswith(("/app/", "/usr/")) or path in ("/app", "/usr"):
                yield Path(re.sub(r"\\([0-7]{3})", lambda m: chr(int(m[1], 8)), path))


def prepare():
    mounts = list(mount_points())
    excludes = [f"--exclude={p.relative_to('/')}" for p in mounts]
    jar = Path("/app/json-scada/metabase/metabase.jar")

    def extract(archive):
        if archive.name == "metabase.py":
            if not any(jar.is_relative_to(p) for p in mounts):
                subprocess.run([sys.executable, "-I", archive], check=True)
        else:
            subprocess.run(["tar", "-C", "/", "--anchored", "--no-wildcards",
                            *excludes, "-xJf", archive], check=True)

    print("Preparing JSON-SCADA runtime files...", flush=True)
    with ThreadPoolExecutor(5) as pool:
        list(pool.map(extract, [STORE / "metabase.py", *STORE.glob("*.tar.xz")]))
    READY.touch()


# Swarm runs individual programs as mongodb or jsonscada without initializing
# the all-in-one stack. Their files are present in the image from the start.
if os.geteuid() == 0 and not READY.exists() and sys.argv[1] != "id":
    prepare()

os.execvp(sys.argv[1], sys.argv[1:])
