"""Driver entry point: `python -m cim_ems <instance> <logLevel> <configFile>`.

One process serves all enabled CIM-EMS connections of the instance. Only the active node computes and
publishes; the change-stream caches keep running on every node.
"""
import logging
import sys
import time

from pymongo.errors import PyMongoError

from . import api, mongo
from .bindings import store as bstore
from .cache import PointCache
from .config import load_main_config, parse_args
from .cycle import StudyCycle
from .models import store as mstore
from .publish import ResultPublisher
from .redundancy import DRIVER_NAME, Redundancy

LOG_LEVELS = {0: logging.ERROR, 1: logging.INFO, 2: logging.INFO, 3: logging.DEBUG}
MIN_RUN_INTERVAL = 1.0           # debounce for topology-triggered runs, seconds
RELOAD_CHECK_SECONDS = 10.0
REQUEST_CHECK_SECONDS = 2.0     # polling of cimStudyRequests on the active node
MONGO_RETRY_SECONDS = 10


def revision_sig(db, conn: dict) -> tuple:
    """What a built cycle depends on beyond its connection document: the active model revision and the binding
    revision in use. An activation, rollback or binding save done by another process changes it."""
    mid = conn.get("cimModelId")
    model = db[mongo.MODELS].find_one({"modelId": mid, "status": "active"}, {"revision": 1})
    return (model["revision"] if model else None,
            conn.get("cimBindingRevision") or bstore.latest_revision(db, mid))


def build_cycle(db, conn: dict, node: str, red: Redundancy, log) -> tuple[StudyCycle, PointCache] | None:
    model = mstore.get_active(db, conn["cimModelId"])
    if model is None:
        log.error("%s: model %s has no active revision", conn["name"], conn["cimModelId"])
        return None
    wanted = conn.get("cimModelRevision")
    if wanted and model["revision"] != wanted:
        model = db[mongo.MODELS].find_one({"modelId": conn["cimModelId"], "revision": wanted})
        if model is None or model["status"] not in ("active", "retired", "validated"):
            log.error("%s: model revision %s not usable", conn["name"], wanted)
            return None
    rev = conn.get("cimBindingRevision") or bstore.latest_revision(db, conn["cimModelId"])
    bindings = bstore.load_revision(db, conn["cimModelId"], rev) if rev else []
    bindings, own = bstore.drop_own_points(db, bindings)
    if own:
        log.warning("%s: %d binding(s) refer to CIM-EMS result points and are ignored, e.g. %s",
                    conn["name"], len(own), own[0].tag)
    conn = {**conn, "cimBindingRevision": rev}
    net = mstore.load_network(db, model)
    tags = [b.tag for b in bindings]
    cache = PointCache(db, tags, {b.tag for b in bindings if b.kind in ("switch", "tap")})
    pub = ResultPublisher(db, red, int(conn["protocolConnectionNumber"]), conn["name"],
                          float(conn.get("resultMaxAgeSeconds", 180)), bool(conn.get("autoCreateTags", True)))
    cycle = StudyCycle(db, conn, model, net, bindings, cache, pub, red, node)
    log.info("%s: model %s rev %s, %d approved bindings", conn["name"], model["modelId"], model["revision"], len(bindings))
    return cycle, cache


def main(argv: list[str]) -> int:
    instance, log_level, config_file = parse_args(argv)
    logging.basicConfig(level=LOG_LEVELS.get(log_level, logging.INFO), format="%(asctime)s %(levelname)s %(message)s")
    log = logging.getLogger(DRIVER_NAME)
    cfg = load_main_config(config_file)
    while True:      # wait for MongoDB like the other drivers instead of exiting with a traceback
        try:
            db = mongo.connect(cfg)
            mongo.ensure_indexes(db)
            break
        except PyMongoError as e:
            log.error("MongoDB not available (%s), retrying in %d s", str(e).split(",")[0], MONGO_RETRY_SECONDS)
            time.sleep(MONGO_RETRY_SECONDS)

    red = Redundancy(db, cfg.node_name, instance)
    doc = red.instance_doc()
    if doc is None or not doc.get("enabled"):
        log.error("%s instance %d missing or disabled, exiting", DRIVER_NAME, instance)
        return 1
    log.info("%s instance %d starting on node %s", DRIVER_NAME, instance, cfg.node_name)

    def connections() -> list[dict]:
        return list(db["protocolConnections"].find(
            {"protocolDriver": DRIVER_NAME, "protocolDriverInstanceNumber": instance, "enabled": True}))

    running: dict[int, dict] = {}     # connection number -> {conn, sig, cycle, cache, next_due, last_run}
    was_active, last_reload, last_requests = False, 0.0, 0.0
    # the keep-alive runs in its own thread, so a long study or import does not let a standby take over
    red.start_keepalive()
    while True:
        red.progress()
        active = red.is_active
        if active != was_active:
            log.info("node %s is now %s", cfg.node_name, "ACTIVE" if active else "inactive")
            if active:
                last_reload = 0.0     # taking over: check model and binding revisions before the first study
            was_active = active

        fx = api.Effects()
        if active and time.monotonic() - last_requests > REQUEST_CHECK_SECONDS:
            last_requests = time.monotonic()
            ready = {n for n, r in running.items() if r["cache"].ready.is_set()}
            try:
                fx = api.process_pending(db, cfg.node_name, still_active=red.still_active, connections=ready)
            except PyMongoError as e:
                log.error("study requests: %s", e)
            if fx.reload_models:     # new active model or binding revision: rebuild the affected cycles now
                for num in [n for n, r in running.items() if r["conn"].get("cimModelId") in fx.reload_models]:
                    running.pop(num)["cache"].stop()
                last_reload = 0.0

        if time.monotonic() - last_reload > RELOAD_CHECK_SECONDS:
            last_reload = time.monotonic()
            current = {int(c["protocolConnectionNumber"]): c for c in connections()}
            for num in list(running):
                if num not in current or {k: v for k, v in current[num].items() if k != "_id"} != running[num]["conn"] \
                        or revision_sig(db, current[num]) != running[num]["sig"]:
                    running.pop(num)["cache"].stop()
            for num, conn in current.items():
                if num in running:
                    continue
                sig = revision_sig(db, conn)     # before the build: a change during it rebuilds next check
                built = build_cycle(db, conn, cfg.node_name, red, log)
                if built:
                    cycle, cache = built
                    cache.start()
                    running[num] = {"conn": {k: v for k, v in conn.items() if k != "_id"}, "sig": sig,
                                    "cycle": cycle, "cache": cache, "next_due": 0.0, "last_run": 0.0}

        if active:
            now = time.monotonic()
            for r in running.values():
                if not r["cache"].ready.is_set():
                    continue
                first = not r.get("started")
                triggered = r["cache"].trigger.is_set() and now - r["last_run"] >= MIN_RUN_INTERVAL
                requested = int(r["conn"]["protocolConnectionNumber"]) in fx.rerun
                if first or triggered or requested or now >= r["next_due"]:
                    r["cache"].trigger.clear()
                    r["started"] = True
                    r["cycle"].run_once("start" if first else "topology" if triggered else
                                        "request" if requested else "cycle")
                    r["last_run"] = time.monotonic()
                    r["next_due"] = r["last_run"] + float(r["conn"].get("cycleSeconds", 60))
        time.sleep(0.5)


if __name__ == "__main__":
    try:
        sys.exit(main(sys.argv[1:]))
    except KeyboardInterrupt:
        sys.exit(0)
