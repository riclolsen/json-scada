"""Residual reports of weeks, from the real estimator, for the drift detection of src/alarm-analytics.

  python tools/drift_history.py out.jsonl --days 45 --per-day 6 --drift "TAG=2.0@25" [--drift ...]

One estimate of the Svedala demo model stands for some hours. The load follows the day and the week. Every meter
has a small error of its own that does not change, and noise. A drifting meter gets an offset, in MW, Mvar or kV,
that grows from the given day until 5 days later, then stays. The study cycle is the one of the driver, with an
in-memory database. Writes one report (the `se-residuals` artifact, with the simulated `snapshotTime`) per line.
`--list` shows the tags. Needs the test dependencies and `tools/fetch_test_models.py --relicap`.
"""
from __future__ import annotations

import argparse
import json
import logging
import math
import multiprocessing
import sys
from concurrent.futures import ProcessPoolExecutor
from datetime import datetime, timedelta, timezone
from pathlib import Path

HERE = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(HERE))

import mongomock  # noqa: E402
import numpy as np  # noqa: E402
import pypowsybl.loadflow as lf  # noqa: E402

from cim_ems import demo  # noqa: E402
from cim_ems.cycle import StudyCycle  # noqa: E402
from cim_ems.demo_field import lf_params  # noqa: E402
from cim_ems.models.importer import import_cgmes  # noqa: E402
from cim_ems.snapshot import PointState  # noqa: E402

PACKAGE = HERE / "tests/data/conformity/relicap_Svedala.zip"
START = datetime(2026, 9, 1, tzinfo=timezone.utc)
RAMP_DAYS = 5.0
SWING, DAY_NOISE, LOAD_NOISE = 0.15, 0.05, 0.02     # daily curve, level of a day, each load
METER_ERROR, METER_NOISE = 0.5, 0.3                 # of the sigma of the binding


class Cache:
    states: dict = {}

    def points(self):
        return self.states


class NoPublisher:
    def publish(self, run_id, time, values):
        return 0

    def invalidate(self, *args):
        pass


class Reports(StudyCycle):
    """Keeps the residual report instead of storing it."""
    report: dict | None = None

    def _store_residuals(self, run_id, snap, res, rows):
        self.report = {"runId": run_id, "connectionNumber": self.number, "measurements": rows}


def play(job) -> list[dict]:
    package, seed, days, per_day, drifts, first, last = job
    logging.disable(logging.WARNING)
    field = import_cgmes(package)
    points = demo.field_points(field)
    bindings = demo.bindings_for(field, points)
    analogs = [b for b in bindings if b.kind == "analog"]
    error = dict(zip((b.tag for b in analogs), np.random.default_rng(seed).normal(0, METER_ERROR, len(analogs))))
    levels = np.random.default_rng(seed + 1).normal(0, DAY_NOISE, days)
    loads = field.get_loads()
    base_p, base_q = loads.p0.copy(), loads.q0.copy()

    cache = Cache()
    conn = {"protocolConnectionNumber": demo.EMS_CONNECTION[0], "name": "EMS", "runStateEstimation": True,
            "loadFlowParameters": {"distributedSlack": True, "balanceType": "PROPORTIONAL_TO_GENERATION_P_MAX"},
            "estimatorParameters": {"badDataThreshold": 4.0}}
    cycle = Reports(mongomock.MongoClient()["t"], conn, {"modelId": demo.MODEL_ID, "revision": 1},
                    import_cgmes(package), bindings, cache, NoPublisher(), None, "a")
    out = []
    for i in range(first, last):
        day, hour = divmod(i * 24 / per_day, 24)
        rng = np.random.default_rng([seed, i])
        week = 0.85 if (START + timedelta(days=day)).weekday() >= 5 else 1.0
        factor = week * (0.9 + SWING * math.sin((hour - 9) / 24 * 2 * math.pi) + levels[int(day)])
        each = 1 + rng.normal(0, LOAD_NOISE, len(base_p))
        field.update_loads(id=list(base_p.index), p0=list(base_p.values * factor * each),
                           q0=list(base_q.values * factor * each))
        if lf.run_ac(field, lf_params())[0].status.name != "CONVERGED":
            continue
        meter = demo.Measurer(field)
        now = datetime.now(timezone.utc)
        opened = field.get_switches()["open"]
        states = {}
        for b in bindings:
            if b.kind == "switch":
                v = 0.0 if opened[b.element_id] else 1.0
            else:
                v = meter.value(b.element_id, b.side, b.quantity)
                if v is None:
                    continue
                v += b.sigma * (error[b.tag] + rng.normal(0, METER_NOISE))
                if b.tag in drifts:
                    size, start = drifts[b.tag]
                    v += size * min(max((day + hour / 24 - start) / RAMP_DAYS, 0), 1)
            states[b.tag] = PointState(v, time_tag=now, time_tag_at_source=now)
        cache.states = states
        cycle.report = None
        cycle.run_once()
        if cycle.report:
            out.append({**cycle.report, "runId": i + 1,
                        "snapshotTime": str(START + timedelta(days=day, hours=hour))})
    return out


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("out", nargs="?", default="-")
    ap.add_argument("--package", default=str(PACKAGE))
    ap.add_argument("--seed", type=int, default=1)
    ap.add_argument("--days", type=int, default=45)
    ap.add_argument("--per-day", type=int, default=6)
    ap.add_argument("--drift", action="append", default=[], metavar="TAG=SIZE@DAY")
    ap.add_argument("--jobs", type=int, default=8)
    ap.add_argument("--list", action="store_true")
    a = ap.parse_args()
    if a.list:
        for p in demo.field_points(import_cgmes(a.package)):
            if p.kind == "analog":
                print(p.tag)
        return 0
    drifts = {}
    for d in a.drift:
        tag, rest = d.rsplit("=", 1)
        size, day = rest.split("@")
        drifts[tag] = (float(size), float(day))
    n = a.days * a.per_day
    step = math.ceil(n / a.jobs)
    jobs = [(a.package, a.seed, a.days, a.per_day, drifts, i, min(i + step, n)) for i in range(0, n, step)]
    # the load flow library does not survive a fork
    pool = ProcessPoolExecutor(a.jobs, mp_context=multiprocessing.get_context("spawn"))
    with pool, (sys.stdout if a.out == "-" else open(a.out, "w")) as f:
        for part in pool.map(play, jobs):
            for r in part:
                f.write(json.dumps(r) + "\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
