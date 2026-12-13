"""Failure paths of publication, binding saves, request routing and the keep-alive."""
import time
from datetime import datetime, timedelta, timezone

import mongomock
import pytest

from cim_ems import api, mongo
from cim_ems.bindings import store as bstore
from cim_ems.bindings.model import Binding
from cim_ems.publish import ResultPublisher, tag_name
from cim_ems.redundancy import Redundancy
from cim_ems.results import ResultValue

T = datetime(2026, 1, 1, tzinfo=timezone.utc)


@pytest.fixture
def db():
    d = mongomock.MongoClient()["t"]
    mongo.ensure_indexes(d)
    d["protocolDriverInstances"].insert_one({"protocolDriver": "CIM-EMS", "protocolDriverInstanceNumber": 1,
                                             "enabled": True, "nodeNames": ["a"], "activeNodeName": "",
                                             "activeNodeKeepAliveTimeTag": None})
    return d


@pytest.fixture
def publisher(db):
    red = Redundancy(db, "a", 1)
    assert red.tick()
    return ResultPublisher(db, red, 9001, "EMS_MAIN", result_max_age=180)


def rv(eid="L1", value=10.0, kind="LF"):
    return ResultValue(kind, eid, "Line " + eid, 1, "P", value, "MW", "SubA", "VL400")


def test_a_point_that_could_not_be_created_is_not_counted_and_is_retried(publisher, db):
    v = rv()
    tag = tag_name("EMS_MAIN", v, False)
    db.realtimeData.create_index("tag", unique=True)
    db.realtimeData.insert_one({"_id": 1.0, "tag": tag})             # another point holds the name
    assert publisher.publish(1, T, [v]) == 0
    assert ("LF", v.address) not in publisher.keys
    db.realtimeData.delete_one({"_id": 1.0})
    assert publisher.publish(2, T, [v]) == 1
    assert db.realtimeData.count_documents({"tag": tag, "sourceDataUpdate.valueAtSource": 10.0}) == 1


def test_invalidate_rewrites_the_whole_source_update(publisher, db):
    publisher.publish(1, T, [rv(value=7.0)])
    assert publisher.invalidate("LF") == 1
    sdu = db.realtimeData.find_one({})["sourceDataUpdate"]
    # a complete subdocument (the processors follow sourceDataUpdate itself), keeping the last value
    assert sdu["invalidAtSource"] is True and sdu["valueAtSource"] == 7.0 and sdu["timeTagAtSourceOk"] is True
    assert sdu["originator"] == "CIM-EMS|9001|invalidate" and sdu["timeTag"] > T.replace(tzinfo=None)


def test_an_empty_binding_set_is_refused(db):
    bstore.save_revision(db, "M", [Binding(kind="analog", element_id="B1", tag="V1", quantity="V", approved=True)])
    with pytest.raises(ValueError):
        bstore.save_revision(db, "M", [])
    assert bstore.latest_revision(db, "M") == 1


def _rerun(db, n, created=None):
    db[mongo.STUDY_REQUESTS].insert_one({"type": "rerun", "params": {"connectionNumber": n}, "status": "pending",
                                         "createdAt": created or datetime.now(timezone.utc)})


def test_a_rerun_waits_for_the_node_running_its_connection(db):
    _rerun(db, 7)
    fx = api.process_pending(db, "a", connections={5})
    assert not fx.rerun and db[mongo.STUDY_REQUESTS].find_one({})["status"] == "pending"
    fx = api.process_pending(db, "a", connections={5, 7})
    assert fx.rerun == {7} and db[mongo.STUDY_REQUESTS].find_one({})["status"] == "done"


def test_a_rerun_nobody_runs_fails_after_a_while(db):
    _rerun(db, 7, created=datetime.now(timezone.utc) - timedelta(seconds=api.RERUN_WAIT_SECONDS + 5))
    api.process_pending(db, "a", connections=set())
    r = db[mongo.STUDY_REQUESTS].find_one({})
    assert r["status"] == "failed" and "no active" in r["error"]


def test_no_request_is_claimed_after_the_role_is_lost(db):
    _rerun(db, 7)
    api.process_pending(db, "a", still_active=lambda: False, connections={7})
    assert db[mongo.STUDY_REQUESTS].find_one({})["status"] == "pending"


def test_keepalive_renews_while_busy_and_stops_when_stalled(db):
    red = Redundancy(db, "a", 1)
    red.start_keepalive(period=0.05, max_busy=0.5)
    try:
        time.sleep(0.2)
        assert red.is_active                                     # no progress call needed for a while
        t1 = db.protocolDriverInstances.find_one({})["activeNodeKeepAliveTimeTag"]
        time.sleep(0.2)
        assert db.protocolDriverInstances.find_one({})["activeNodeKeepAliveTimeTag"] > t1
        time.sleep(0.5)                                          # stalled past max_busy
        assert not red.is_active
        t2 = db.protocolDriverInstances.find_one({})["activeNodeKeepAliveTimeTag"]
        time.sleep(0.2)
        assert db.protocolDriverInstances.find_one({})["activeNodeKeepAliveTimeTag"] == t2
        red.progress()
        time.sleep(0.2)
        assert red.is_active
    finally:
        red.stop_keepalive()


def test_a_revision_change_made_elsewhere_changes_the_cycle_signature(db):
    from cim_ems.__main__ import revision_sig

    db[mongo.MODELS].insert_one({"modelId": "M", "revision": 1, "status": "active"})
    b = Binding(kind="analog", element_id="B1", tag="V1", quantity="V", approved=True)
    bstore.save_revision(db, "M", [b])
    conn = {"cimModelId": "M"}
    before = revision_sig(db, conn)
    bstore.save_revision(db, "M", [b])                              # a binding save by another process
    assert revision_sig(db, conn) != before
    after_bindings = revision_sig(db, conn)
    db[mongo.MODELS].update_one({"revision": 1}, {"$set": {"status": "retired"}})
    db[mongo.MODELS].insert_one({"modelId": "M", "revision": 2, "status": "active"})   # an activation
    assert revision_sig(db, conn) != after_bindings
    assert revision_sig(db, {**conn, "cimBindingRevision": 1})[1] == 1                # a pinned revision stays
