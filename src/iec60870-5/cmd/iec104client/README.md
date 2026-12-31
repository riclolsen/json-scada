# IEC 60870-5-104 Client Protocol Driver

This driver implements a client for the IEC 104 protocol. It can have multiple connections to IEC-104 servers on multiple computers, if needed.

To configure the driver it is necessary to create one or more driver instances and at least one connection per instance. Also the tags intended to be updated should be configured appropriately.

## Configure a driver instance

To create a new IEC 104 client instance, insert a new document in the _protocolDriverInstances_ collection using a command like this:

    use json_scada_db_name
    db.protocolDriverInstances.insert({
            protocolDriver: "IEC60870-5-104",
            protocolDriverInstanceNumber: 1,
            enabled: true,
            logLevel: 1,
            nodeNames: ["mainNode"],
            activeNodeName: "mainNode",
            activeNodeKeepAliveTimeTag: new Date(),
            keepProtocolRunningWhileInactive: false
        });

- _**protocolDriver**_ [String] - Name of the protocol driver, must be "IEC60870-5-104". **Mandatory parameter**.
- _**protocolDriverInstanceNumber**_ [Double] - Number of the instance. Use 1 to N to number instances. For the same driver instance numbers should be unique. The instance number makes possible to run use multiple processes of the driver, each one with a distinct configuration. **Mandatory parameter**.
- _**enabled**_ [Boolean] - Controls the enabling of the instance. Use false here to disable the instance. **Mandatory parameter**.
- _**logLevel**_ [Double] - Number code for log level (0=minimum,1=basic,2=detailed,3=debug). Too much logging (levels 2 and 3) can affect performance. **Mandatory parameter**.
- _**nodeNames**_ [Array of Strings]- Array of node names that can run the instance. Use more than one node for redundancy. Each redundant instance running on separate nodes will have the same connections and data enabled for scanning and update. **Mandatory parameter**.
- _**activeNodeName**_ [String] - Name of the protocol driver that is currently active. This is updated by the drivers for redundancy control.**Optional**.
- _**activeNodeKeepAliveTimeTag**_ [Date] - This is updated regularly by the active driver. **Optional**.
- _**keepProtocolRunningWhileInactive**_ [Boolean] - Define a driver will keep the protocol running while not the main active driver. Currently only the _false_ value is supported. **Optional**.

Changes in the _protocolDriverInstances_ config requires that the driver instances processes be restarted to be effective.

## Configure client connections to IEC-104 servers

Each instance for this driver can have many client connection defined that must be described in the _protocolConnections_ collection.

    use json_scada_db_name
    db.protocolConnections.insert({
        protocolDriver: "IEC60870-5-104",
        protocolDriverInstanceNumber: 1,
        protocolConnectionNumber: 61,
        name: "KAW2",
        description: "KAW2 Station IEC-104",
        enabled: true,
        commandsEnabled: true,
        autoCreateTags: true,
        ipAddressLocalBind: "",
        ipAddresses: ["192.168.0.21:2404", "192.168.0.22:2404"],
        localLinkAddress: 1,
        remoteLinkAddress: 205,
        giInterval: 300,
        testCommandInterval: 5,
        timeSyncInterval: 650,
        sizeOfCOT: 2,
        sizeOfCA: 2,
        sizeOfIOA: 3,
        k: 12,
        w: 8,
        t0: 10,
        t1: 15,
        t2: 10,
        t3: 20,
        stats: null
    });

- _**protocolDriver**_ [String] - Name of the protocol driver, must be "IEC60870-5-104". **Mandatory parameter**.
- _**protocolDriverInstanceNumber**_ [Double] - Number of the instance. Use 1 to N to number instances. For the same driver instance numbers should be unique. The instance number makes possible to run use multiple processes of the driver, each one with a distinct configuration. **Mandatory parameter**.
- _**protocolConnectionNumber**_ [Double] - Number code for the protocol connection. This must be unique for all connections over all drivers on a system. This number is be used to define the connection that can update a tag. **Mandatory parameter**.
- _**name**_ [String] - Name for a connection. Will be used for logging. **Mandatory parameter**.
- _**description**_ [String] - Description for the purpose of a connection. Just documental. **Optional parameter**.
- _**enabled**_ [Boolean] - Controls the enabling of the connection. Use false here to disable the connection. **Mandatory parameter**.
- _**commandsEnabled**_ [Boolean] - Allows to disable commands (messages in control direction) for a connection. Use false here to disable commands. **Mandatory parameter**.
- _**peerIdentification**_ [Boolean] - Records the peer's identity in _stats.peerIdentity_ when the connection is (re)established, and reports its changes as security events. Default: true. **Optional parameter**.
- _**ipAddressLocalBind**_ [String] - Not used for this driver. **Optional parameter**.
- _**ipAddresses**_ [Array of Strings] - Array of IP addresses and ports for IEC-104 servers to be scanned (only the first 2 servers are currently supported). When there are 2 servers configured, only one is connected and scanned at each time, servers are swapped when disconnected. **Mandatory parameter**.
- _**localLinkAddress**_ [Double] - Local link address for the connection (originator address). **Mandatory parameter**.
- _**remoteLinkAddress**_ [Double] - Remote link address of the server (originator address). **Optional parameter**.
- _**giInterval**_ [Double] - General station interrogation period in seconds. **Optional parameter**.
- _**testCommandInterval**_ [Double] - Interval to send test command messages in seconds. Use zero to disable test command messages. **Optional parameter**.
- _**timeSyncInterval**_ [Double] - Time interval in seconds to send time sync messages. Use zero to disable. **Mandatory parameter**.
- _**sizeOfCOT**_ [Double] - Size of Cause Of Transmission protocol field in bytes (1 or 2). **Mandatory parameter**.
- _**sizeOfCA**_ [Double] - Size of Command Address protocol field in bytes (1 or 2). **Mandatory parameter**.
- _**sizeOfIOA**_ [Double] - Size of Information Object Address protocol field in bytes (1, 2, or 3). **Mandatory parameter**.
- _**k**_ [Double] - Protocol _k_ parameter. An invalid k/w/t0..t3 set (a value out of range, or t2 not less than t1) is logged at startup and replaced as a whole by the library defaults (k=12, w=8, t0=30, t1=15, t2=10, t3=20). **Mandatory parameter**.
- _**w**_ [Double] - Protocol _w_ parameter. Should not exceed two thirds of _k_ (e.g. k=12, w=8); a larger value is accepted with a startup warning. **Mandatory parameter**.
- _**t0**_ [Double] - Protocol _t0_ timeout in seconds. **Mandatory parameter**.
- _**t1**_ [Double] - Protocol _t1_ timeout in seconds. **Mandatory parameter**.
- _**t2**_ [Double] - Protocol _t2_ timeout in seconds. Must be less than _t1_. **Mandatory parameter**.
- _**t3**_ [Double] - Protocol _t3_ timeout in seconds. **Mandatory parameter**.
- _**stats**_ [Object] - Protocol statistics updated by the driver. **Mandatory parameter**.

Parameters needed only for TLS encrypted connections (when there are redundant servers, the same set of certificates is applied to connections to both servers).

- _**localCertFilePath**_ [String] - Path to file that contains the local certificate (\*.pfx) that will be presented to the remote side of the connection. **Optional parameter**.
- _**passphrase**_ [String] - Password to the local certificate file (\*.pfx). **Optional parameter**.
- _**peerCertFilePath**_ [String] - Path to certificate file used to verify the peer (server) (\*.cer). **Optional parameter**.
- _**peerCertFilesPaths**_ [Array of Strings] - Paths to additional peer certificate files (\*.cer), used together with _peerCertFilePath_. **Optional parameter**.
- _**rootCertFilePath**_ [String] - Path to CA certificate file to check the certificate provided by the server - not required when _chainValidation=false_. Without _rootCertFilePath_ the system root certificates are used. **Optional parameter**.
- _**allowOnlySpecificCertificates**_ [bool] - Indicates whether the driver allows only specific certificates. With _chainValidation=true_ they must also pass the chain validation. Default: false. **Optional parameter**.
- _**chainValidation**_ [bool] - Indicates whether the drivers performs a X509 chain validation against the registered CA certificates. Default: false. **Optional parameter**.

### Usage of TLS on RHEL8 Linux

Errors on TLS connections may be encountered when using TLS on Linux.

To solve this problem on client side edit the following file.

    /etc/pki/tls/openssl.cnf

Change the section below to

    [ crypto_policy ]

    .include /etc/crypto-policies/back-ends/opensslcnf.config
    MinProtocol = TLSv1
    CipherString = DEFAULT:@SECLEVEL=2

The file name and section can be different on other Linux distros.

## Configure tags for update

Each tag to be update on a connection must have a protocol source set configured.
Only one source connection can update a tag.

Select a tag for a update on a connection as below.

    use json_scada_db_name
    db.realtimeData.updateOne({"tag":"A_TAG_NAME"}, {
        $set: {
            protocolSourceConnectionNumber: 61,
            protocolSourceCommonAddress: 205,
            protocolSourceObjectAddress: 1000,
            protocolSourceASDU: 13,
            protocolSourceCommandDuration: 0,
            protocolSourceCommandUseSBO: false,
            kconv1: 1,
            kconv2: 0
            }
    });

- _**protocolConnectionNumber**_ [Double] - Number code for the protocol connection. Only this protocol connection can update the tag. **Mandatory parameter**.
- _**protocolSourceCommonAddress**_ [Double] - Common Address of ASDU. There can be more than one common address in the same connection. **Mandatory parameter**.
- _**protocolSourceObjectAddress**_ [Double] - Object address. This address combined with _protocolSourceCommonAddress_ must be unique for the connection. **Mandatory parameter**.
- _**protocolSourceASDU**_ [Double] - Source ASDU TI type. This is documental for supervised points, the protocol driver will update the tag using any supported ASDU type. This parameter is important for command points. **Mandatory parameter**.
- _**protocolSourceCommandDuration**_ [Double] - Command options, IEC-104 QU field: 0=Unspecified, 1=Short Pulse, 2=Long Pulse, 3=Persistent. Just meaningful for commands. **Mandatory parameter**.
- _**protocolSourceCommandUseSBO**_ [Boolean] - Use Select-Before-Operate control sequence. Just meaningful for commands. **Mandatory parameter**.
- _**kconv1**_ [Double] - Analog conversion factor: multiplier. Use -1 to invert digital values. **Mandatory parameter**.
- _**kconv2**_ [Double] - Analog conversion factor: adder. **Mandatory parameter**.

## Automatic tag creation (autoCreateTags)

The optional connection parameter _**autoCreateTags**_ [Boolean, default false] lets the driver bootstrap the point list directly from a live server. When it is set to `true`, the first time a value is received for a {Common Address, Object Address} pair that has no tag yet in the _realtimeData_ collection, a new supervised tag is inserted automatically.

- The tag is named `<connectionName>;<commonAddress>;<objectAddress>` and created as _digital_ or _analog_ according to the received ASDU type, with `origin: "supervised"` and `invalid: true` until the next update.
- New tag keys (`_id`) are allocated inside a partition reserved for the connection — the range `[protocolConnectionNumber × 1000000, (protocolConnectionNumber + 1) × 1000000)`. Choose _protocolConnectionNumber_ values so these partitions do not overlap each other or your manually numbered tags.
- Addresses already present are preloaded at startup, so restarting the driver never re-creates existing tags.
- Only monitored (supervised) points are created; command tags are never auto-created and must be configured manually.

Once the tags exist you can rename, group, scale (`kconv1`/`kconv2`) and edit them normally. Set _autoCreateTags_ back to `false` when the address map is stable.

## File transfer

With `fileTransfer.enabled` on a connection, the Files page of the Admin UI lists, retrieves, sends and deletes the files of the station, on request or automatically. Settings and storage are described in the [database schema](../../../../docs/schema.md#file-transfer).

- `directories` are the common addresses whose files are listed. Empty uses _remoteLinkAddress_.
- IEC 60870-5 names a file by numbers. It appears as `<object address>-<file number>`, for example `1/30001-2` for file 2 (disturbance data) of object 30001 on common address 1. Patterns apply to that name: `*-2` takes disturbance data only.
- COMTRADE records are recognized by content, as the names have no extension. A retrieved `.cfg` appears as `30001-1.cfg`, and the data file of the same object address with a matching layout as `30001-2.dat`, so the record can be viewed. Retrieve both; a header file stays a separate file.
- To send a stored file (`allowSend`), give it such a name before it is uploaded to the Files page. An extension is accepted and not transmitted. The station decides whether it takes files; many do not.
- A station may discard a file once it is acknowledged, so the driver acknowledges it only after it was stored and verified.
- Some stations have no directory and announce their files instead (F_FR_NA_1). While the directory request gets no answer, the announced files are listed, with the time of the announcement. The first one ever listed is not retrieved automatically, like every file present at the first scan.
- A file is at most 16 MiB, or `maxFileSizeMB` when smaller. A station that stays silent for 60 s ends the transfer. Commands and data continue meanwhile.

## Suppressed points

The driver limits the traffic of the points listed in the `pointSuppressions` collection, written by the alarm analytics service for chattering points or by an operator who shelves a point. A change passes at once if none was sent in the last interval of the point. Otherwise the newest value is held and written when the interval ends, so the final state always arrives, at most one interval late, with its own source time. The changes in between are counted and discarded.

- Every entry has an end time that the driver applies by itself. If the entries cannot be read, the driver keeps the ones it has until they end.
- The entries are read when the `scanRevision` field of the driver instance changes, when the node becomes active, and once a minute in case a change was not announced.
- Values held when the link is lost are discarded: they must not make the points valid again.
- `stats.scanRevision` is the revision in use, and `stats.scanOff` tells that the driver can set a scan off. `stats.suppressedPoints`, only present when there are suppressed points, has the `pointKey`, the `changes` received, the values `discarded` and the start of the counting (`since`) of each one. `stats.busiestPoints` has up to ten points of the connection with the most `writes` in the last full minute, and their `changes`. Points below 6 writes per minute are not listed.

**Scan off.** A person can set the scan of a point off for a limited time. The driver then writes no value of it, and marks it as invalid, not topical and blocked. The tag and its address stay, so `autoCreateTags` creates no second tag. This survives a restart of the driver and a takeover by the other node. At the end the last value received meanwhile is written. If there was none, the driver asks for a general interrogation. A point that the interrogation does not include stays invalid until its next change.

## Security events

The driver reports unexpected or suspicious conditions to the _secEvents_ collection, listed by the Security Events viewer of the Admin UI: go-iecp5 checks every APDU from the server (sequence numbers, malformed frames, unexpected confirmations and unsolicited answers, a restart of the server, MAC address changes mid-session); the driver adds the commands it did not send or the server refused (with the tag), stale queued commands, command floods and unnecessary commands. With _peerIdentification_ on, the driver records the server's address, IP, MAC address (from the neighbour table) and TLS certificate in _stats.peerIdentity_ and reports a change between connections, also across driver restarts. See [Security events and peer identification](../../README.md#security-events-and-peer-identification) for the event kinds and the _stats.peerIdentity_ document.

## Parallel MongoDB writers (EXPERIMENTAL)

With the environment variable _**JS_IEC104_MONGO_WRITERS**_=`N` (N > 1) each batch of _realtimeData_ updates is split by point (connection, common address, object address) into N bulk writes that run in parallel; the next batch starts when all of them are done, so the updates of a point stay in order. Default 1 (one bulk write per batch).

## Source data queue (EXPERIMENTAL)

With the environment variable _**JS_IEC104_SOURCE_DATA_QUEUE**_=`1` the driver inserts each value of a known tag into the _sourceDataQueue_ collection (`{timeTag, pointKey, sourceDataUpdate}`, created with a TTL index of one hour on _timeTag_) instead of updating _realtimeData.sourceDataUpdate_. An existing collection is used as it is. Values of addresses without a tag yet keep the _realtimeData_ update (the address map is reloaded at most every 10 s when such a value arrives). It requires _cs_data_processor_ (Go or Node.js) with `JS_CSDATAPROC_SOURCE_QUEUE=true`; see its README. Queued tags no longer show the raw value in _realtimeData.sourceDataUpdate_. One-way replication (_mongofw_) forwards queued values only with `JS_MONGOFW_SOURCE_QUEUE=true`.

## Command Line Arguments

This driver has the following command line arguments.

- _**1st arg. - Instance Number**_ [Integer] - Instance number to be executed. **Optional argument, default=1**.
- _**2nd arg. - Log. Level**_ [Integer] - Log level (0=minimum,1=basic,2=detailed,3=debug). **Optional argument, default=1**.
- _**3rd arg. - Config File Path/Name**_ [String] - Complete path/name of the JSON-SCADA config file. **Optional argument, default="../conf/json-scada.json"**.

## Example of JSON-SCADA Protocol Driver Instances and Connections Numbering

![Driver instances and connections](https://github.com/riclolsen/json-scada/raw/master/docs/JSON-SCADA_Connections.png 'Driver Instances and Connections Numbering')
