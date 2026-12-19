"""Seed the Docker image's shared DBX workspace once, after DBX starts."""
import json
from pathlib import Path
import time
from urllib.request import Request, urlopen

marker = Path("/var/lib/dbx/.local-connections")
if not marker.exists():
    profiles = [
        dict(id="local-mongo", name="MongoDB", db_type="mongodb", port=27017, username=""),
        dict(id="local-pg", name="PostgreSQL", db_type="postgres", port=5432, username="postgres"),
    ]
    for profile in profiles:
        profile.update(host="127.0.0.1", database="json_scada", password="")

    api = "http://127.0.0.1:4224/dbx/api/connection/"
    for attempt in range(60):
        try:
            with urlopen(api + "list", timeout=5) as response:
                existing = {item["id"] for item in json.load(response)}
            break
        except OSError:
            if attempt == 59:
                raise
            time.sleep(1)

    missing = [item for item in profiles if item["id"] not in existing]
    if missing:
        request = Request(api + "save", json.dumps({"configs": missing}).encode(),
                          {"Content-Type": "application/json"})
        with urlopen(request, timeout=15) as response:
            json.load(response)
    marker.touch()
