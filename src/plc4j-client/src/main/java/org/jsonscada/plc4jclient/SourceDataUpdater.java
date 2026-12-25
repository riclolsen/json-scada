/*
 * PLC4J Client - Generic PLC Protocol driver for {json:scada}
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

package org.jsonscada.plc4jclient;

import com.mongodb.client.MongoCollection;
import com.mongodb.client.model.Filters;
import com.mongodb.client.model.Projections;
import com.mongodb.client.model.UpdateManyModel;
import com.mongodb.client.model.WriteModel;
import java.util.ArrayList;
import java.util.Date;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import org.bson.Document;

/**
 * Builds the realtimeData sourceDataUpdate operations. A bad value (failed
 * point, lost connection) keeps the last value of the point: the data processor
 * applies valueAtSource even when it is invalid.
 */
public final class SourceDataUpdater {

  private SourceDataUpdater() {}

  private static final String[] VALUE_FIELDS = {
    "valueAtSource", "valueStringAtSource", "valueJsonAtSource", "valueBsonAtSource"
  };

  /**
   * Reads the stored values of the connection's tags once, so that a restart or a
   * failover while the PLC is unreachable does not overwrite them with zeros.
   */
  static void loadLastValues(MongoCollection<Document> rtData, ProtocolConnection pc) {
    if (pc.lastValuesLoaded || rtData == null) {
      return;
    }
    try {
      for (Document d : rtData
          .find(Filters.eq("protocolSourceConnectionNumber", pc.protocolConnectionNumber))
          .projection(Projections.include("protocolSourceObjectAddress", "sourceDataUpdate"))) {
        if (d.get("protocolSourceObjectAddress") instanceof String address
            && d.get("sourceDataUpdate") instanceof Document sdu) {
          pc.lastValues.putIfAbsent(address, sdu);
        }
      }
      pc.lastValuesLoaded = true;
      pc.lastValuesFailed = false;
    } catch (Exception e) {
      pc.lastValuesFailed = true;
      Log.log(pc.name + ": error reading the stored values - " + e);
    }
  }

  /**
   * Marks every point of the connection invalid, keeping its last value. Done
   * once per outage, by the active node only.
   */
  static void invalidate(MongoWriter writer, ProtocolConnection pc) {
    if (writer == null || pc.invalidated || pc.retired || !RedundancyManager.isActive) {
      return;
    }
    loadLastValues(writer.rtDataColl, pc);
    LinkedHashSet<String> keys = new LinkedHashSet<>();
    for (String topic : pc.topics) {
      TopicParser.ParsedTopic pt = TopicParser.parse(topic, pc.addrSeparator);
      if (pt.address.isEmpty() || pt.arrayLength < 0) {
        continue;
      }
      if (pt.arrayLength > 1) {
        for (int i = 0; i < pt.arrayLength; i++) {
          keys.add(pt.address + "[" + i + "]");
        }
      } else {
        keys.add(pt.address);
      }
    }
    keys.addAll(pc.lastValues.keySet());
    List<WriteModel<Document>> ops = new ArrayList<>();
    for (String key : keys) {
      append(ops, pc, key, sdu(0.0, "", "{}", null, true, "NOT_CONNECTED"), true);
    }
    pc.invalidated = ops.isEmpty() || writer.queue.offer(ops);
  }

  private static Document sdu(
      double value, String valStr, String valJson, Document valBson, boolean bad, String asdu) {
    return new Document()
        .append("valueAtSource", value)
        .append("valueStringAtSource", valStr)
        .append("valueJsonAtSource", valJson)
        .append("valueBsonAtSource", valBson)
        .append("invalidAtSource", bad)
        .append("notTopicalAtSource", false)
        .append("substitutedAtSource", false)
        .append("blockedAtSource", false)
        .append("overflowAtSource", false)
        .append("transientAtSource", false)
        .append("carryAtSource", false)
        .append("asduAtSource", asdu)
        .append("causeOfTransmissionAtSource", 20)
        .append("timeTag", new Date());
  }

  private static void append(
      List<WriteModel<Document>> ops, ProtocolConnection pc, String key, Document sdu,
      boolean bad) {
    if (bad) {
      Document last = pc.lastValues.get(key);
      if (last != null) {
        for (String field : VALUE_FIELDS) {
          if (last.containsKey(field)) {
            sdu.put(field, last.get(field));
          }
        }
      } else if (pc.lastValuesFailed) {
        return; // the stored value is unknown: do not overwrite it
      }
    }
    pc.lastValues.put(key, sdu);
    Document filter = new Document()
        .append("protocolSourceConnectionNumber", pc.protocolConnectionNumber)
        .append("protocolSourceObjectAddress", key);
    ops.add(new UpdateManyModel<>(filter, new Document("$set",
        new Document("sourceDataUpdate", sdu))));
  }

  public static void appendOps(
      List<WriteModel<Document>> ops,
      ProtocolConnection pc,
      String plc4xTagName,
      String asduAtSource,
      ExtractedValue ev,
      int configuredArrayLength) {

    // A failed or short read of a configured array must still invalidate every
    // element tag, so the configured length wins over what was actually read.
    int elements = Math.max(ev.valArrDbl.size(), configuredArrayLength);
    if (elements > 1) {
      // one update per array element, object address = "ADDR[i]"
      for (int i = 0; i < elements; i++) {
        boolean missing = i >= ev.valArrDbl.size();
        double elem = missing ? 0 : ev.valArrDbl.get(i);
        String valStr = String.format(Locale.US, "%f", elem);
        String valJson = valStr;
        if (i < ev.valArrStr.size()) { // text array
          valStr = ev.valArrStr.get(i);
          valJson = ValueExtractor.jsonQuote(valStr);
        }
        boolean bad = ev.bad || missing;
        append(ops, pc, plc4xTagName + "[" + i + "]",
            sdu(elem, valStr, valJson, null, bad, asduAtSource), bad);
      }
      return;
    }

    Document valBson = null;
    if (ev.valJson != null && ev.valJson.trim().startsWith("{")) {
      try {
        valBson = Document.parse(ev.valJson);
      } catch (Exception e) {
        // tolerate unparseable JSON: the value is still published as text
      }
    }
    append(ops, pc, plc4xTagName,
        sdu(ev.valDbl, ev.valStr, ev.valJson, valBson, ev.bad, asduAtSource), ev.bad);
  }
}
