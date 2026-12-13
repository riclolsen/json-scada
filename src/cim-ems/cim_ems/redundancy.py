"""Active-node arbitration, as in docs/DEVELOPER_GUIDE.md (protocolDriverInstances keep-alive)."""
from __future__ import annotations

import logging
import os
import threading
import time
from datetime import datetime, timedelta, timezone

from pymongo.database import Database
from pymongo.errors import PyMongoError

KEEPALIVE_TIMEOUT = timedelta(seconds=float(os.environ.get("CIM_EMS_KEEPALIVE_TIMEOUT", 30)))
# the keep-alive thread stops renewing when the driver loop made no progress this long (hung, not just busy)
MAX_BUSY_SECONDS = float(os.environ.get("CIM_EMS_MAX_BUSY_SECONDS", 1800))
DRIVER_NAME = "CIM-EMS"

log = logging.getLogger("CIM-EMS.redundancy")


def utcnow() -> datetime:
    return datetime.now(timezone.utc)


def _aware(d: datetime | None) -> datetime | None:
    if d is not None and d.tzinfo is None:
        return d.replace(tzinfo=timezone.utc)
    return d


class Redundancy:
    """Call `tick()` about once per second. `is_active` tells whether this node may publish."""

    def __init__(self, db: Database, node_name: str, instance: int, timeout: timedelta = KEEPALIVE_TIMEOUT):
        self.col = db["protocolDriverInstances"]
        self.node = node_name
        self.instance = instance
        self.timeout = timeout
        self.is_active = False
        self._progress = time.monotonic()
        self._halt = threading.Event()
        self._thread: threading.Thread | None = None

    # --- keep-alive thread: a long study or import must not cost the active role ---
    def progress(self) -> None:
        """The driver loop calls this every iteration."""
        self._progress = time.monotonic()

    def start_keepalive(self, period: float = 1.0, max_busy: float = MAX_BUSY_SECONDS) -> None:
        self._progress = time.monotonic()
        self._thread = threading.Thread(target=self._keepalive, args=(period, max_busy), name="cim-ems-keepalive",
                                        daemon=True)
        self._thread.start()

    def stop_keepalive(self) -> None:
        self._halt.set()
        if self._thread:
            self._thread.join(timeout=5)

    def _keepalive(self, period: float, max_busy: float) -> None:
        stalled = False
        while True:
            busy = time.monotonic() - self._progress
            if busy < max_busy:
                if stalled:
                    log.warning("driver loop progressing again, keep-alive resumed")
                    stalled = False
                try:
                    self.tick()
                except PyMongoError as e:
                    self.is_active = False
                    log.error("keep-alive: %s", e)
            else:
                if not stalled:
                    log.error("driver loop stalled for %.0f s, keep-alive stopped (a standby may take over)", busy)
                    stalled = True
                self.is_active = False
            if self._halt.wait(period):
                return

    def _key(self) -> dict:
        return {"protocolDriver": DRIVER_NAME, "protocolDriverInstanceNumber": self.instance}

    def instance_doc(self) -> dict | None:
        return self.col.find_one(self._key())

    def tick(self, now: datetime | None = None) -> bool:
        now = now or utcnow()
        doc = self.instance_doc()
        nodes = (doc or {}).get("nodeNames") or []   # empty list: any node, as in the other drivers
        if doc is None or not doc.get("enabled", False) or (nodes and self.node not in nodes):
            self.is_active = False
            return False
        # Atomic take-over: succeeds only if still free, ours, or stale.
        stale = now - self.timeout
        res = self.col.update_one(
            {
                **self._key(),
                "$or": [
                    {"activeNodeName": {"$in": [None, "", self.node]}},
                    {"activeNodeKeepAliveTimeTag": {"$lt": stale}},
                    {"activeNodeKeepAliveTimeTag": None},
                ],
            },
            {"$set": {"activeNodeName": self.node, "activeNodeKeepAliveTimeTag": now}},
        )
        self.is_active = res.modified_count == 1 or res.matched_count == 1
        return self.is_active

    def still_active(self) -> bool:
        """Check immediately before publishing: the node must still own the instance."""
        doc = self.instance_doc()
        return bool(doc and doc.get("activeNodeName") == self.node and doc.get("enabled", False))
