package org.jsonscada.plc4jclient;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.mongodb.client.model.UpdateManyModel;
import com.mongodb.client.model.WriteModel;
import java.util.ArrayList;
import java.util.List;
import org.bson.Document;
import org.junit.jupiter.api.Test;

class SourceDataUpdaterTest {

  private static Document filterOf(WriteModel<Document> m) {
    return (Document) ((UpdateManyModel<Document>) m).getFilter();
  }

  private static boolean invalid(WriteModel<Document> m) {
    Document set = (Document) ((Document) ((UpdateManyModel<Document>) m).getUpdate()).get("$set");
    return ((Document) set.get("sourceDataUpdate")).getBoolean("invalidAtSource");
  }

  @Test
  void failedArrayReadInvalidatesEveryElementTag() {
    ProtocolConnection pc = new ProtocolConnection();
    pc.protocolConnectionNumber = 7;
    List<WriteModel<Document>> ops = new ArrayList<>();
    SourceDataUpdater.appendOps(ops, pc, "holding-register:20:INT[3]", "ERROR",
        ExtractedValue.ofBad(), 3);
    assertEquals(3, ops.size());
    for (int i = 0; i < 3; i++) {
      assertEquals("holding-register:20:INT[3][" + i + "]",
          filterOf(ops.get(i)).getString("protocolSourceObjectAddress"));
      assertTrue(invalid(ops.get(i)));
    }
  }

  @Test
  void shortArrayReadInvalidatesMissingElements() {
    ProtocolConnection pc = new ProtocolConnection();
    ExtractedValue ev = new ExtractedValue();
    ev.valArrDbl.add(1.0);
    ev.valArrDbl.add(2.0);
    List<WriteModel<Document>> ops = new ArrayList<>();
    SourceDataUpdater.appendOps(ops, pc, "a", "INT", ev, 3);
    assertEquals(3, ops.size());
    assertEquals(false, invalid(ops.get(1)));
    assertTrue(invalid(ops.get(2)));
  }

  private static Document sduOf(WriteModel<Document> m) {
    Document set = (Document) ((Document) ((UpdateManyModel<Document>) m).getUpdate()).get("$set");
    return (Document) set.get("sourceDataUpdate");
  }

  @Test
  void badValueKeepsTheLastOne() {
    ProtocolConnection pc = new ProtocolConnection();
    ExtractedValue ev = new ExtractedValue();
    ev.valDbl = 42;
    ev.valStr = "42";
    List<WriteModel<Document>> ops = new ArrayList<>();
    SourceDataUpdater.appendOps(ops, pc, "a", "INT", ev, 0);
    SourceDataUpdater.appendOps(ops, pc, "a", "REMOTE_ERROR", ExtractedValue.ofBad(), 0);
    assertTrue(invalid(ops.get(1)));
    assertEquals(42.0, sduOf(ops.get(1)).getDouble("valueAtSource"));
    assertEquals("42", sduOf(ops.get(1)).getString("valueStringAtSource"));
  }

  @Test
  void lostConnectionInvalidatesEachPointOnce() {
    ProtocolConnection pc = new ProtocolConnection();
    pc.topics = List.of("T|holding-register:1:INT", "A|holding-register:5:INT[2]");
    pc.lastValues.put("holding-register:1:INT", new Document("valueAtSource", 7.0));
    MongoWriter writer = new MongoWriter(new ConfigData(), 1);
    RedundancyManager.isActive = true;
    try {
      SourceDataUpdater.invalidate(writer, pc);
      SourceDataUpdater.invalidate(writer, pc);
    } finally {
      RedundancyManager.isActive = false;
    }
    assertEquals(1, writer.queue.size());
    List<WriteModel<Document>> ops = writer.queue.peek();
    assertEquals(3, ops.size());
    assertTrue(invalid(ops.get(0)));
    assertEquals(7.0, sduOf(ops.get(0)).getDouble("valueAtSource"));
  }

  @Test
  void textArrayElementsKeepTheirText() {
    ProtocolConnection pc = new ProtocolConnection();
    ExtractedValue ev = new ExtractedValue();
    ev.valArrDbl.addAll(List.of(0.0, 0.0));
    ev.valArrStr.addAll(List.of("ab", "cd"));
    List<WriteModel<Document>> ops = new ArrayList<>();
    SourceDataUpdater.appendOps(ops, pc, "a", "List", ev, 2);
    assertEquals("cd", sduOf(ops.get(1)).getString("valueStringAtSource"));
  }

  @Test
  void scalarUsesPlainAddress() {
    ProtocolConnection pc = new ProtocolConnection();
    List<WriteModel<Document>> ops = new ArrayList<>();
    SourceDataUpdater.appendOps(ops, pc, "a", "INT", new ExtractedValue(), 0);
    assertEquals(1, ops.size());
    assertEquals("a", filterOf(ops.get(0)).getString("protocolSourceObjectAddress"));
  }
}
