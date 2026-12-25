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

import ch.qos.logback.classic.Level;
import com.mongodb.MongoWriteException;
import com.mongodb.client.MongoCollection;
import com.mongodb.client.model.Filters;
import com.mongodb.client.model.Updates;
import java.util.Date;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.ServiceLoader;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import org.apache.plc4x.java.api.PlcConnection;
import org.apache.plc4x.java.api.PlcConnectionFactory;
import org.apache.plc4x.java.api.PlcDriver;
import org.apache.plc4x.java.api.PlcDriverManager;
import org.apache.plc4x.java.api.messages.PlcReadRequest;
import org.bson.Document;
import org.bson.conversions.Bson;
import org.bson.types.ObjectId;
import org.slf4j.LoggerFactory;

/**
 * PLC4J Client - Generic PLC protocol driver for {json:scada}, based on Apache
 * PLC4X for Java. Registers in MongoDB as protocolDriver "PLC4X".
 */
public final class Plc4jClient {

  /** Version from the jar manifest (written by the build from pom.xml). */
  private static final String VERSION =
      Plc4jClient.class.getPackage() != null
          && Plc4jClient.class.getPackage().getImplementationVersion() != null
          ? Plc4jClient.class.getPackage().getImplementationVersion()
          : "dev";
  public static final String SOFTWARE_VERSION =
      "{json:scada} PLC4J Generic PLC Protocol Driver v." + VERSION
          + " - Copyright 2020-2026 Ricardo L. Olsen";
  public static final String DRIVER_NAME = "PLC4X";

  private static final long PING_TIMEOUT_SECONDS = 5;
  /** Wait after a failed connection attempt, so an unreachable PLC is not hammered. */
  private static final long RETRY_DELAY_MS = 5000;

  /**
   * Connection attempts run off the supervision loop: PLC4X connects can block for
   * many seconds and the loop must keep the redundancy keep-alive advancing.
   */
  private static final ExecutorService CONNECT_POOL = Executors.newCachedThreadPool(r -> {
    Thread t = new Thread(r, "plc-connect");
    t.setDaemon(true);
    return t;
  });

  private Plc4jClient() {}

  public static void main(String[] args) {
    Log.log(SOFTWARE_VERSION);
    Log.log("Usage plc4j-client [instance number] [log level] [config file name] [point filter]");

    ConfigLoader.Result cfgRes = ConfigLoader.load(args);
    Log.level = cfgRes.logLevel;
    setLibLogLevel(cfgRes.logLevel);
    Log.log("Log level set to: " + cfgRes.logLevel);

    listRegisteredDrivers();

    MongoWriter writer = new MongoWriter(cfgRes.cfg, cfgRes.instanceNumber);
    Thread writerThread = new Thread(writer, "mongo-writer");
    writerThread.start();

    RedundancyManager redundancy = new RedundancyManager(cfgRes.cfg);
    // Heartbeat is independent of connection attempts, PLC close, and stats writes.
    Executors.newSingleThreadScheduledExecutor(r -> {
      Thread t = new Thread(r, "redundancy");
      t.setDaemon(true);
      return t;
    }).scheduleWithFixedDelay(() -> {
      try {
        MongoCollection<Document> instances = writer.instancesColl;
        ObjectId id = writer.instanceId;
        if (instances == null || id == null) {
          RedundancyManager.isActive = false;
        } else {
          redundancy.process(instances, id);
          if (instances != writer.instancesColl) {
            RedundancyManager.isActive = false;
          }
        }
      } catch (Exception e) {
        RedundancyManager.isActive = false;
        Log.log("Redundancy - " + e);
      }
    }, 0, 1, TimeUnit.SECONDS);
    AutoTagCreator autoTagCreator = new AutoTagCreator();
    PlcConnectionFactory connectionFactory = PlcDriverManager.getDefault().getConnectionFactory();

    // keep retrying protocol reconnection when disconnected
    while (true) {
      List<ProtocolConnection> conns = writer.protocolConns;
      MongoCollection<Document> rtDataColl = writer.rtDataColl;
      MongoCollection<Document> instancesColl = writer.instancesColl;
      ObjectId instanceId = writer.instanceId;
      if (conns == null || conns.isEmpty() || rtDataColl == null || instancesColl == null
          || instanceId == null) {
        RedundancyManager.isActive = false;
        RedundancyManager.sleepMs(1000);
        continue;
      }
      if (!RedundancyManager.isActive) {
        // the standby node must not stay connected to the PLCs (or write commands)
        for (ProtocolConnection pc : conns) {
          pc.closeQuietly();
          pc.forgetLastValues();
        }
        RedundancyManager.sleepMs(1000);
        continue;
      }
      for (ProtocolConnection pc : conns) {
        startConnectIfNeeded(pc, connectionFactory, rtDataColl, autoTagCreator, writer);
      }
      updateConnectionStats(writer.connectionsColl, conns, cfgRes.cfg.nodeName);
      RedundancyManager.sleepMs(1000);
    }
  }

  /**
   * Publishes stats.isConnected (PLC connection open) per connection, read by
   * the data processor's communication status tags. Active node only, as the
   * caller runs on the active node.
   */
  static void updateConnectionStats(
      MongoCollection<Document> connsColl, List<ProtocolConnection> conns, String nodeName) {
    if (connsColl == null) {
      return;
    }
    for (ProtocolConnection pc : conns) {
      PlcConnection c = pc.plcConn;
      boolean connected = c != null && c.isConnected();
      Bson filter = Filters.eq("protocolConnectionNumber", pc.protocolConnectionNumber);
      Bson update = Updates.combine(
          Updates.set("stats.nodeName", nodeName),
          Updates.set("stats.timeTag", new Date()),
          Updates.set("stats.isConnected", connected));
      try {
        connsColl.updateOne(filter, update);
      } catch (MongoWriteException e) {
        // Connections are documented (and created by the Admin UI) with
        // "stats: null", and MongoDB cannot create fields under a null element,
        // so replace that null with an empty document and write the stats again.
        try {
          connsColl.updateOne(
              Filters.and(filter, Filters.eq("stats", null)),
              Updates.set("stats", new Document()));
          connsColl.updateOne(filter, update);
        } catch (Exception retryError) {
          Log.log(pc.name + ": error updating connection stats - " + retryError);
        }
      } catch (Exception e) {
        Log.log(pc.name + ": error updating connection stats - " + e);
      }
    }
  }

  /** Starts an asynchronous connection attempt when the PLC is not connected. */
  static void startConnectIfNeeded(
      ProtocolConnection pc,
      PlcConnectionFactory connectionFactory,
      MongoCollection<Document> rtDataColl,
      AutoTagCreator autoTagCreator,
      MongoWriter writer) {
    if (pc.retired) {
      return;
    }
    PlcConnection c = pc.plcConn;
    if (c != null && c.isConnected()) {
      return;
    }
    if (System.currentTimeMillis() < pc.nextAttemptMs
        || !pc.connecting.compareAndSet(false, true)) {
      return;
    }
    CONNECT_POOL.execute(() -> {
      try {
        connectAndScan(pc, connectionFactory, rtDataColl, autoTagCreator, writer);
      } catch (Exception e) {
        Log.log(pc.name + ": error setting up connection - " + e);
        pc.closeQuietly();
      } finally {
        if (pc.plcConn == null) {
          SourceDataUpdater.invalidate(writer, pc);
          pc.nextAttemptMs = System.currentTimeMillis() + RETRY_DELAY_MS;
        }
        pc.connecting.set(false);
      }
    });
  }

  static void connectAndScan(
      ProtocolConnection pc,
      PlcConnectionFactory connectionFactory,
      MongoCollection<Document> rtDataColl,
      AutoTagCreator autoTagCreator,
      MongoWriter writer) {

    if (pc.plcConn != null && pc.plcConn.isConnected()) {
      return;
    }
    pc.closeQuietly();

    autoTagCreator.getAutoKeyInitialValue(rtDataColl, pc);

    if (pc.endpointURLs == null || pc.endpointURLs.isEmpty()) {
      Log.log("No server endpoint for connection: " + pc.name);
      return;
    }

    String connUrl =
        normalizeUrl(pc.endpointURLs.get(pc.reconnectCount % pc.endpointURLs.size()));
    pc.reconnectCount++;
    Log.log("Instance: " + pc.protocolDriverInstanceNumber + " Connection: "
        + pc.protocolConnectionNumber + " " + pc.name);
    Log.log(pc.name + ": Server endpoint URL: " + connUrl);

    String protocolId = pc.endpointURLs.get(0).split(":")[0].toLowerCase(Locale.ROOT);
    pc.addrSeparator = TopicParser.addrSeparatorForScheme(protocolId);

    // try to connect to plc
    PlcConnection connection;
    try {
      connection = connectionFactory.getConnection(connUrl);
    } catch (Exception e) {
      Log.log(pc.name + ": Error connecting to PLC: "
          + (e.getMessage() != null ? e.getMessage() : e.toString()));
      return;
    }
    synchronized (pc) {
      if (pc.retired || !RedundancyManager.isActive) {
        // Configuration reloaded or node deactivated while connecting.
        pc.close(connection);
        return;
      }
      pc.plcConn = connection;
    }

    // try to ping the plc (tolerated when the driver doesn't support ping)
    if (!pingOk(pc.name, connection)) {
      Log.log(pc.name + ": Couldn't ping device");
      pc.closeQuietly();
      return;
    }

    // log metadata of connection
    try {
      var md = connection.getMetadata();
      if (!md.isReadSupported()) {
        Log.log(pc.name + ": This connection doesn't support read operations");
        pc.closeQuietly();
        return;
      }
      if (!md.isWriteSupported()) {
        Log.log(pc.name + ": This connection doesn't support write operations");
      }
      if (!md.isBrowseSupported()) {
        Log.log(pc.name + ": This connection doesn't support browsing");
      }
      if (!md.isSubscribeSupported()) {
        Log.log(pc.name + ": This connection doesn't support subscriptions");
      }
    } catch (Exception e) {
      Log.log(pc.name + ": error checking connection metadata - " + e);
    }

    // build a read-request with all topics; each topic is validated on its own
    // request so that one invalid address does not discard the others
    PlcReadRequest.Builder reqBld = connection.readRequestBuilder();
    Map<String, PlcReadRequest> singles = new LinkedHashMap<>();
    pc.endiannessByTag.clear();
    pc.arrayLengthByTag.clear();
    int validTopics = 0;
    for (String topic : pc.topics) {
      TopicParser.ParsedTopic pt = TopicParser.parse(topic, pc.addrSeparator);
      if (pt.address.isEmpty()) {
        continue;
      }
      if (pt.arrayLength < 0) {
        Log.log(pc.name + ": error parsing array number from address: " + pt.address);
        continue;
      }
      // the configured address stays the PLC4X tag name (and the realtimeData
      // key); only the address handed to PLC4X may have been translated
      try {
        PlcReadRequest probe = connection.readRequestBuilder()
            .addTagAddress(pt.address, pt.plc4xAddress).build();
        var status = probe.getTagResponseCode(pt.address);
        if (probe.getTag(pt.address) == null
            || (status != null && status != org.apache.plc4x.java.api.types.PlcResponseCode.OK)) {
          throw new IllegalArgumentException("PLC4X rejected topic: " + status);
        }
        reqBld.addTagAddress(pt.address, pt.plc4xAddress);
        singles.put(pt.address, probe);
      } catch (Exception e) {
        Log.log(pc.name + ": invalid address '" + pt.address + "', topic ignored - "
            + (e.getMessage() != null ? e.getMessage() : e.toString()));
        continue;
      }
      validTopics++;
      pc.endiannessByTag.put(pt.address, pt.endianness);
      if (pt.arrayLength > 1) {
        pc.arrayLengthByTag.put(pt.address, pt.arrayLength);
      }
      if (!pt.plc4xAddress.equals(pt.address) && Log.level >= Log.LEVEL_BASIC) {
        Log.log(pc.name + ": legacy array address '" + pt.address
            + "' sent to PLC4X as '" + pt.plc4xAddress + "'");
      }

      if (pc.autoCreateTags) {
        if (pt.arrayLength > 1) {
          for (int i = 0; i < pt.arrayLength; i++) {
            Document rtd = RtDataTagDefaults.newTagDocument();
            rtd.put("tag", pt.jsTagName.isEmpty() ? "" : pt.jsTagName + "[" + i + "]");
            rtd.put("protocolSourceConnectionNumber", (double) pc.protocolConnectionNumber);
            rtd.put("protocolSourceObjectAddress", pt.address + "[" + i + "]");
            rtd.put("protocolSourceASDU", pt.endianness);
            rtd.put("group1", DRIVER_NAME);
            rtd.put("group2", pc.name);
            rtd.put("group3", pt.address);
            rtd.put("type", pt.jsType);
            autoTagCreator.autoCreateTag(rtd, rtDataColl, pc);
            if (Log.level >= Log.LEVEL_BASIC) {
              Log.log(pc.name + ": tagName: " + rtd.getString("tag") + " address: "
                  + pt.address + "[" + i + "]");
            }
          }
        } else {
          Document rtd = RtDataTagDefaults.newTagDocument();
          rtd.put("tag", pt.jsTagName);
          rtd.put("protocolSourceConnectionNumber", (double) pc.protocolConnectionNumber);
          rtd.put("protocolSourceObjectAddress", pt.address);
          rtd.put("protocolSourceASDU", pt.endianness);
          rtd.put("group1", DRIVER_NAME);
          rtd.put("group2", pc.name);
          rtd.put("group3", pt.address);
          rtd.put("type", pt.jsType);
          autoTagCreator.autoCreateTag(rtd, rtDataColl, pc);
          if (Log.level >= Log.LEVEL_BASIC) {
            Log.log(pc.name + ": tagName: " + rtd.getString("tag") + " address: " + pt.address);
          }
        }
      } else if (Log.level >= Log.LEVEL_BASIC) {
        Log.log(pc.name + ": address: " + pt.address);
      }
    }

    PlcReadRequest readRequest;
    try {
      if (validTopics == 0) {
        throw new IllegalStateException("no valid topic configured");
      }
      readRequest = reqBld.build();
    } catch (Exception e) {
      Log.log(pc.name + ": error preparing read-request: " + e);
      pc.closeQuietly();
      return;
    }
    Thread scanThread =
        new Thread(new ScanTask(pc, writer, connection, readRequest, singles), pc.name + "-scan");
    scanThread.setDaemon(true);
    scanThread.start();
  }

  /**
   * PLC4X 1.0.0 names the Modbus unit id "default-unit-identifier" and ignores
   * the "unit-identifier" of earlier configurations (reading unit 1 instead).
   */
  static String normalizeUrl(String url) {
    if (!url.toLowerCase(Locale.ROOT).startsWith("modbus-")
        || url.contains("default-unit-identifier=")) {
      return url;
    }
    return url.replaceFirst("([?&])unit-identifier=", "$1default-unit-identifier=");
  }

  /**
   * Pings the PLC. Drivers that do not implement ping are treated as reachable
   * (several PLC4J drivers throw/complete exceptionally with "not supported"
   * for ping).
   */
  static boolean pingOk(String connName, PlcConnection conn) {
    if (conn == null) {
      return false;
    }
    java.util.concurrent.Future<?> future = null;
    try {
      future = conn.ping();
      future.get(PING_TIMEOUT_SECONDS, TimeUnit.SECONDS);
      return true;
    } catch (UnsupportedOperationException e) {
      return true;
    } catch (Exception e) {
      if (e instanceof TimeoutException && future != null) {
        future.cancel(true);
      }
      String msg = e.getMessage() != null ? e.getMessage().toLowerCase(Locale.ROOT) : "";
      if (msg.contains("not supported") || msg.contains("unsupported")
          || msg.contains("not implemented")) {
        return true;
      }
      Log.log(connName + ": ping error - " + e);
      return false;
    }
  }

  /** Logs the PLC4X drivers available on the classpath (fat-jar self check). */
  static void listRegisteredDrivers() {
    try {
      StringBuilder sb = new StringBuilder("Registered PLC4X drivers:");
      for (PlcDriver driver : ServiceLoader.load(PlcDriver.class)) {
        sb.append(" ").append(driver.getProtocolCode());
      }
      Log.log(sb.toString());
    } catch (Throwable e) {
      Log.log("Error listing PLC4X drivers - " + e);
    }
  }

  /** Maps the driver log level to the SLF4J/logback level of the PLC4J internals. */
  static void setLibLogLevel(int logLevel) {
    try {
      ch.qos.logback.classic.Logger root = (ch.qos.logback.classic.Logger)
          LoggerFactory.getLogger(org.slf4j.Logger.ROOT_LOGGER_NAME);
      if (logLevel >= Log.LEVEL_DEBUG) {
        root.setLevel(Level.DEBUG);
      } else if (logLevel >= Log.LEVEL_DETAILED) {
        root.setLevel(Level.INFO);
      } else {
        root.setLevel(Level.WARN);
      }
    } catch (Throwable e) {
      Log.log("Error setting library log level - " + e);
    }
  }
}
