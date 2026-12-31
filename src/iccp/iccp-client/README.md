# ICCP/TASE.2 Client Driver for JSON-SCADA

This driver implements an ICCP/TASE.2 (IEC 60870-6-503) client for JSON-SCADA.

It connects to remote ICCP/TASE.2 servers to read real-time data and
write it to the MongoDB `realtimeData` collection using the standard
JSON-SCADA `sourceDataUpdate` mechanism. Commands from the `commandsQueue`
collection are forwarded to the remote ICCP server.

The driver is implemented in **Golang**.

The ICCP/TASE2 library is not publicly available, but the driver code is open source.

## Architecture

The ICCP client:

- **Connects** to one or more remote ICCP/TASE.2 servers (one per
  protocol connection), optionally over TLS (secure ICCP, IEC 62351-3).
- **Reads** tag configurations from the `realtimeData` MongoDB collection
  (tags assigned to this connection via `protocolSourceConnectionNumber`).
- **Subscribes** to live data updates via ICCP Data Set Transfer Sets
  (DSTS), one per domain with mapped tags: the driver obtains a transfer set
  through the domain's `Next_DSTransfer_Set` (or the first one listed, for
  servers without it), recreates a dataset (`JSSCADA_DS`) on the server
  containing exactly the mapped points of the domain and activates
  change-based (RBE) reporting plus periodic integrity snapshots. Every
  change is requested (`AllChangesReported`), so a point that changes several
  times within the 1 s buffer time is reported each time; a server that
  refuses the option is subscribed without it (latest value only). When the
  dataset cannot be created it falls back to the existing dataset holding
  the most mapped points.
- **Polls** every mapped point not reported by a DSTS subscription
  periodically via chunked ICCP `ReadMultiple` calls (integrity polling at
  configurable interval).
- **Decodes** ICCP typed points (RealQ, StateQTimeTag, ...Extended,
  ...QTimeTagExtended, etc.): value, quality (invalid / held-suspect /
  non-telemetered source flags) and the source timestamp (GMT seconds, with
  milliseconds for the 802 Ed.2 QTimeTagExtended types) are mapped into the
  `sourceDataUpdate` document. Points without a time stamp, or with one the
  server flags invalid (TimeStampQuality), store a null `timeTagAtSource` and
  `timeTagAtSourceOk` false.
- **Maps** ICCP states to digital values: On (closed) is 1, Off (open) 0;
  the in-between state is 0 flagged invalid and transient, the invalid
  state 0 flagged invalid.
- **Invalidates** the tags of a connection (keeping their last value) when
  the association fails or drops, and a single point when the server does
  not return it. An invalidation that finds the writer's queue full is
  retried until queued, or replaced by a newer value of the point.
- **Writes** acquired values to MongoDB using bulk writes with the
  `sourceDataUpdate` sub-document pattern. The updates of one point are
  written in the order received.
- **Watches** the `commandsQueue` MongoDB collection via change streams
  and forwards commands to the remote ICCP server as `WriteDataValue`
  calls (values are coerced to the type the server declares for the
  control point). A tag with `protocolSourceCommandUseSBO` is first
  selected on the same association (a read of `<point>_SBO`); the operate
  follows only a successful select. Right before the select and the write,
  the command must not have expired (10 s) and the node must still be the
  one that was active when it arrived; a command of a node that was
  deactivated meanwhile is left in the queue, unsent. A numeric value that
  the tag's ASDU type or the control point's type cannot hold (not finite,
  out of range, negative for unsigned, fractional for integer) cancels the
  command instead of being wrapped or truncated. A write succeeds only on a single explicit success result;
  an empty, multiple or unrecognized response is reported as indeterminate
  and the command is cancelled.
- **Supports** redundancy/high-availability via the standard JSON-SCADA
  protocol driver instance mechanism: only the active node keeps the ICCP
  associations up and writes data, unless `keepProtocolRunningWhileInactive`
  is `true` (associations stay up on the inactive node, which then neither
  writes data nor sends commands).

## Configuration

### Driver Instance

Create a document in the `protocolDriverInstances` collection:

```javascript
db.protocolDriverInstances.insert({
    protocolDriver: "ICCP",
    protocolDriverInstanceNumber: 1,
    enabled: true,
    logLevel: 1,
    nodeNames: [],
});
```

- **protocolDriver** [String] - Must be "ICCP". **Mandatory**.
- **protocolDriverInstanceNumber** [Double] - Instance number (1..N). **Mandatory**.
- **enabled** [Boolean] - Enable/disable the instance. **Mandatory**.
- **logLevel** [Double] - Log level (0=min, 1=basic, 2=detailed, 3=debug). **Mandatory**.
- **nodeNames** [Array of Strings] - Node names allowed to run this instance. **Mandatory**.
- **keepProtocolRunningWhileInactive** [Boolean] - Keep the ICCP associations up while this node is not the active one. Default: false. **Optional**.

### Protocol Connection

Create a document in the `protocolConnections` collection:

```javascript
db.protocolConnections.insert({
    protocolDriver: "ICCP",
    protocolDriverInstanceNumber: 1,
    protocolConnectionNumber: 201,
    name: "ICCP_Link_1",
    description: "ICCP link to control center",
    enabled: true,
    commandsEnabled: true,
    endpointURLs: ["192.168.1.60:102"],
    giInterval: 30.0,
    timeoutMs: 15000,
    localApTitle: "1.1.999.2",
    localAeQualifier: 12,
    remoteApTitle: "1.1.999.1",
    remoteAeQualifier: 12,
    password: "",
    hoursShift: 0.0,
    useSecurity: false,
    localCertFilePath: "",
    privateKeyFilePath: "",
    rootCertFilePath: "",
    chainValidation: false,
    peerCertFilesPaths: [],
    allowOnlySpecificCertificates: false,
    autoAcceptUntrustedCertificates: false,
    peerIdentification: true,
    stats: {}
});
```

- **protocolDriver** [String] - Must be "ICCP". **Mandatory**.
- **protocolDriverInstanceNumber** [Double] - Instance number. **Mandatory**.
- **protocolConnectionNumber** [Double] - Unique connection number. **Mandatory**.
- **name** [String] - Connection name for logging. **Mandatory**.
- **description** [String] - Description. **Optional**.
- **enabled** [Boolean] - Enable/disable connection. **Mandatory**.
- **commandsEnabled** [Boolean] - Enable command forwarding. **Mandatory**.
- **endpointURLs** [Array of Strings] - Server endpoints as `host`, `host:port` or `[ipv6]:port` (port default 102; a scheme prefix such as `iccp://` is ignored). After a failed connect the driver tries the next endpoint in the list. **Mandatory**.
- **giInterval** [Double] - Integrity poll interval in seconds. Default: 30. **Optional**.
- **timeoutMs** [Double] - Timeout in ms for establishing the association and for each request. Default: 30000. **Optional**.
- **localApTitle** [String] - Local AP Title (e.g. "1.1.999.2"). Gets a default if empty. **Optional**.
- **localAeQualifier** [Integer] - Local AE Qualifier. Default: 12. **Optional**.
- **remoteApTitle** [String] - Remote AP Title (server's identity). **Mandatory**.
- **remoteAeQualifier** [Integer] - Remote AE Qualifier. Default: 12. **Optional**.
- **password** [String] - ACSE authentication password. **Optional**.
- **hoursShift** [Double] - Hours added to source time tags (to correct a peer sending local time instead of UTC). Default: 0. **Optional**.
- **useSecurity** [Boolean] - Enable TLS (secure ICCP). Default: false. **Optional**.
- **localCertFilePath** [String] - Client certificate (PEM) for mutual TLS. **Optional**.
- **privateKeyFilePath** [String] - Client private key (PEM) for mutual TLS. **Optional**.
- **rootCertFilePath** [String] - CA certificate (PEM) to verify the server. **Optional**.
- **chainValidation** [Boolean] - Verify the server certificate chain. **Optional**.
- **peerCertFilesPaths** [Array of Strings] - Server certificates (PEM or DER) accepted with `allowOnlySpecificCertificates`. **Optional**.
- **allowOnlySpecificCertificates** [Boolean] - Accept only a server whose certificate is one of `peerCertFilesPaths`, also with `autoAcceptUntrustedCertificates`. The host name is not checked, and the chain is checked only when `chainValidation` applies. Without a certificate in the list the driver does not connect and logs `TLS setup failed`. Default: false. **Optional**.
- **autoAcceptUntrustedCertificates** [Boolean] - Accept untrusted server certificates (overrides chain validation). A connection that becomes `ICCP` in the Admin UI is saved with `false`, whatever it is sent: turn it on in a later save. Default: false. **Optional**.
- **peerIdentification** [Boolean] - Identify the server on every association into `stats.peerIdentity` and report a change of its identity (see [Security Events](#security-events)). When false, no identification request (MMS Identify or the VMD and TASE.2 objects) is sent. Default: true. **Optional**.
- **stats** [Object] - Protocol statistics (updated by driver): `nodeName`, `timeTag`, `isConnected`, those of the [suppressed points](#suppressed-points) and, with `peerIdentification`, `peerIdentity`. **Mandatory**.

### Tuning (`json-scada.json` or environment)

| `json-scada.json` key | Environment variable | Default | Meaning |
|---|---|---|---|
| `iccpMaxTPDUSizeParam` | `JS_ICCPCLIENT_MAX_TPDU_SIZE_PARAM` | `16` | ISO transport TPDU size exponent offered to the server (7..16; anything else becomes 16) |

The environment variable wins over the configuration file.

## Tag Configuration

Each tag to be updated by this connection must have its
`protocolSourceConnectionNumber` set to the connection number and
`protocolSourceObjectAddress` set to the ICCP `Domain/Item` reference.

### Supervised tags (data read from ICCP server)

```javascript
db.realtimeData.updateOne({"tag": "Transformer1.Voltage"}, {
    $set: {
        protocolSourceConnectionNumber: 201.0,
        protocolSourceObjectAddress: "SUB_A/Real_01",
        protocolSourceASDU: "float32",
        origin: "supervised"
    }
});
```

- **protocolSourceConnectionNumber** [Double] - Connection number. **Mandatory**.
- **protocolSourceObjectAddress** [String] - ICCP address as `Domain/Item`. **Mandatory**.
- **protocolSourceASDU** [String] - Data type hint (float32, int32, boolean, etc.). **Mandatory**.
- **origin** [String] - Must be "supervised". **Mandatory**.

### Command tags (data written to ICCP server)

```javascript
db.realtimeData.updateOne({"tag": "Breaker1.Command"}, {
    $set: {
        protocolSourceConnectionNumber: 201.0,
        protocolSourceObjectAddress: "SUB_A/Command_01",
        protocolSourceASDU: "boolean",
        origin: "command"
    }
});
```

- **protocolSourceObjectAddress** [String] - ICCP address as `Domain/Item`. **Mandatory**.
- **protocolSourceASDU** [String] - Data type (boolean, float, double, int32, string, etc.). **Mandatory**.
- **origin** [String] - Must be "command". **Mandatory**.

## Suppressed points

The driver limits the traffic of the points listed in the `pointSuppressions` collection, written by the alarm analytics service for chattering points or by an operator who shelves a point. A change passes at once if none was sent in the last interval of the point. Otherwise the newest value is held and written when the interval ends, so the final state always arrives, at most one interval late, with its own source time. The changes in between are counted and discarded.

- Every entry has an end time that the driver applies by itself. If the entries cannot be read, the driver keeps the ones it has until they end.
- The entries are read when the `scanRevision` field of the driver instance changes, when the node becomes active, and once a minute in case a change was not announced.
- Values held when the link is lost are discarded: they must not make the points valid again.
- `stats.scanRevision` is the revision in use, and `stats.scanOff` tells that the driver can set a scan off. `stats.suppressedPoints`, only present when there are suppressed points, has the `pointKey`, the `changes` received, the values `discarded` and the start of the counting (`since`) of each one. `stats.busiestPoints` has up to ten points of the connection with the most `writes` in the last full minute, and their `changes`. Points below 6 writes per minute are not listed.

**Scan off.** A person can set the scan of a point off for a limited time. The driver then writes no value of it, and marks it as invalid, not topical and blocked. The tag and its address stay, so `autoCreateTags` creates no second tag. This survives a restart of the driver and a takeover by the other node. The point is left out of the polls, and its values in transfer set reports are discarded. At the end the last value received meanwhile is written. If there was none, the point is read once.

## Security Events

The driver writes cyber-security events to the `secEvents` collection (see
[docs/schema.md](../../../docs/schema.md#secevents-collection); the Admin UI
Security Events viewer lists them). Each connection has a report-only tase2
security policy, shared by its successive associations: nothing is refused
because of it.

Detected by the tase2 library (`source: "library"`), among others:

- failed connects by phase (`conn.dial_failed`, at most one event per
  10 minutes while the server stays unreachable, with the count);
- TLS: a rejected server certificate (`tls.cert_rejected`), our
  certificate rejected by the server, weak parameters;
- malformed PDUs (`proto.*`), responses and rejects for requests not
  pending, reports of transfer sets this client did not configure, report
  time stamps going backwards (`unsol.*`, `seq.*`);
- MAC address changes for the same IP and certificate changes
  (`peer.mac_changed`, `tls.cert_changed`).

Routine informational events are not stored.

Detected by the driver (`source: "driver"`):

- the server's identity, read on every association with the standard
  services and objects: MMS Identify (or the VMD `VendorName`,
  `ModelName`, `Revision` variables), `TASE2_Version`,
  `Supported_Features` and the `Bilateral_Table_ID` of each domain with
  mapped points, plus its address, MAC, certificate and AP title, published
  in `stats.peerIdentity` (see [docs/schema.md](../../../docs/schema.md#peer-identification));
  `peer.identified` at the first identification and `peer.identity_changed`
  when a value changes (compared with the stored identity, so across
  restarts too; the MAC and certificate history of the library is seeded
  from it);
- `access.unknown_object`, `access.denied`: a configured point the server
  does not have or refuses (once per association);
- `access.tag_unknown`: a command for a tag that is not a command tag of
  the connection; `cmd.rejected`: a command on a connection with
  `commandsEnabled` false, or refused by the server; `cmd.object_unknown`:
  a command for a control point the server does not have;
  `cmd.wrong_type`: a value the control point's type does not take;
- `flood.controls`: more than 10 commands to the server within 10 s;
- `cmd.unnecessary`: a digital command that would not change the state of
  the tag's `supervisedOfCommand` point (opening an open breaker).

## Logging

Library messages (the `iso`, `mms` and `tase2` layers) go through the driver
log, filtered by the same `logLevel`: library errors at 0, informational
messages at 2 (detailed) and protocol debug at 3. Messages about one
association are prefixed with the connection name and the transport
context, e.g.

```
TASE2 ICCP_CLI1 [conn 3 10.0.0.9:40001 1.1.999.2/12] mms - ...
```

## Command Line Arguments

- **1st arg - Instance Number** [Integer] - Instance number. Default: 1.
- **2nd arg - Log Level** [Integer] - Log level (0-3). Default: 1.
- **3rd arg - Config File** [String] - Path to json-scada.json. Default: `../../conf/json-scada.json`.

## Building and Running

```bash
cd iccp-client
go build -o iccp-client .
./iccp-client [instance] [logLevel] [configFile]
```

## Data Flow

```
ICCP Server ──DSTS Report───> [ICCP Client Driver] ──sourceDataUpdate──> MongoDB realtimeData
ICCP Server ──ReadMultiple──> [ICCP Client Driver] ──sourceDataUpdate──> MongoDB realtimeData
MongoDB commandsQueue ──CS──> [ICCP Client Driver] ──WriteDataValue───> ICCP Server
```

DSTS reporting is preferred; `ReadMultiple` polling covers domains where no
transfer set could be activated.

## License

GNU General Public License v3.0
