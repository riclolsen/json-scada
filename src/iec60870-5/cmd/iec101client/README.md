# IEC 60870-5-101 Client Protocol Driver

This driver implements a client for the IEC 101 protocol. It can have multiple connections to IEC-101 servers on multiple computers, if needed.

To configure the driver it is necessary to create one or more driver instances and at least one connection per instance. Also the tags intended to be updated should be configured appropriately.

## Configure a driver instance

To create a new IEC 101 client instance, insert a new document in the _protocolDriverInstances_ collection using a command like this:

    use json_scada_db_name
    db.protocolDriverInstances.insert({
            protocolDriver: "IEC60870-5-101",
            protocolDriverInstanceNumber: 1,
            enabled: true,
            logLevel: 1,
            nodeNames: ["mainNode"],
            activeNodeName: "mainNode",
            activeNodeKeepAliveTimeTag: new Date(),
            keepProtocolRunningWhileInactive: false
        });

- _**protocolDriver**_ [String] - Name of the protocol driver, must be "IEC60870-5-101". **Mandatory parameter**.
- _**protocolDriverInstanceNumber**_ [Double] - Number of the instance. Use 1 to N to number instances. For the same driver instance numbers should be unique. The instance number makes possible to run use multiple processes of the driver, each one with a distinct configuration. **Mandatory parameter**.
- _**enabled**_ [Boolean] - Controls the enabling of the instance. Use false here to disable the instance. **Mandatory parameter**.
- _**logLevel**_ [Double] - Number code for log level (0=minimum,1=basic,2=detailed,3=debug). Too much logging (levels 2 and 3) can affect performance. **Mandatory parameter**.
- _**nodeNames**_ [Array of Strings]- Array of node names that can run the instance. Use more than one node for redundancy. Each redundant instance running on separate nodes will have the same connections and data enabled for scanning and update. **Mandatory parameter**.
- _**activeNodeName**_ [String] - Name of the protocol driver that is currently active. This is updated by the drivers for redundancy control.**Optional**.
- _**activeNodeKeepAliveTimeTag**_ [Date] - This is updated regularly by the active driver. **Optional**.
- _**keepProtocolRunningWhileInactive**_ [Boolean] - Define a driver will keep the protocol running while not the main active driver. Currently only the _false_ value is supported. **Optional**.

Changes in the _protocolDriverInstances_ config requires that the driver instances processes be restarted to be effective.

## Configure client connections to IEC-101 servers

Each instance for this driver can have many client connection defined that must be described in the _protocolConnections_ collection.

    use json_scada_db_name
    db.protocolConnections.insert({
        protocolDriver: "IEC60870-5-101",
        protocolDriverInstanceNumber: 1,
        protocolConnectionNumber: 62,
        name: "KAK1",
        description: "KAK1 Station IEC-101",
        enabled: true,
        commandsEnabled: true,
        autoCreateTags: true,
        portName: "COM3",
        baudRate: 9600,
        parity: "Even",
        stopBits: "One",
        handshake: "None",
        timeoutForACK: 1000,
        timeoutRepeat: 1000,
        useSingleCharACK: true,
        sizeOfLinkAddress: 1,
        localLinkAddress: 1,
        remoteLinkAddress: 206,
        sizeOfCOT: 1,
        sizeOfCA: 1,
        sizeOfIOA: 2,
        giInterval: 300,
        testCommandInterval: 15,
        timeSyncInterval: 650
    });

- _**protocolDriver**_ [String] - Name of the protocol driver, must be "IEC60870-5-101". **Mandatory parameter**.
- _**protocolDriverInstanceNumber**_ [Double] - Number of the instance. Use 1 to N to number instances. For the same driver instance numbers should be unique. The instance number makes possible to run use multiple processes of the driver, each one with a distinct configuration. **Mandatory parameter**.
- _**protocolConnectionNumber**_ [Double] - Number code for the protocol connection. This must be unique for all connections over all drivers on a system. This number is be used to define the connection that can update a tag. **Mandatory parameter**.
- _**name**_ [String] - Name for a connection. Will be used for logging. **Mandatory parameter**.
- _**description**_ [String] - Description for the purpose of a connection. Just documental. **Optional parameter**.
- _**enabled**_ [Boolean] - Controls the enabling of the connection. Use false here to disable the connection. **Mandatory parameter**.
- _**commandsEnabled**_ [Boolean] - Allows to disable commands (messages in control direction) for a connection. Use false here to disable commands. **Mandatory parameter**.
- _**peerIdentification**_ [Boolean] - Records the peer's identity in _stats.peerIdentity_ when the connection is (re)established, and reports its changes as security events. Default: true. **Optional parameter**.
- _**portName**_ [String] - Comm port name, e.g. "COM1", "/dev/ttyS0", or `host:port` (numeric port) to carry the FT1.2 frames over TCP. **Mandatory parameter**.
- _**baudRate**_ [Double] - Comm port baud rate. **Mandatory parameter**.
- _**parity**_ [String] - Comm port parity Even|None|Odd|Mark|Space. **Mandatory parameter**.
- _**stopBits**_ [String] - Comm port number of stop bits One|One5|Two. **Mandatory parameter**.
- _**handshake**_ [String] - Comm port handshake option None|Xon|Rts|RtsXon. **Mandatory parameter**.
- _**timeoutForACK**_ [Double] - Comm port timeout for ACK of the link layer message (ms). **Mandatory parameter**.
- _**timeoutRepeat**_ [Double] - Comm port timeout for repeated transmission of link layer messages (ms). **Mandatory parameter**.
- _**timeoutMessage**_ [Double] - Pacing between link layer messages (ms); when greater than 0 it sets the library's send-message timeout. **Optional parameter**.
- _**timeoutCharacter**_ [Double] - Accepted for compatibility with older configurations; it has no effect. **Optional parameter**.
- _**useSingleCharACK**_ [Boolean] - Indicates if the secondary link layer will use single char ACK (E5). **Mandatory parameter**.
- _**sizeOfLinkAddress**_ [Double] - Size of the link layer address field of the LPCI. Can be 0, 1, or 2. **Mandatory parameter**.
- _**localLinkAddress**_ [Double] - Local link address for the connection (originator address). **Mandatory parameter**.
- _**remoteLinkAddress**_ [Double] - Remote link address of the server (originator address). **Optional parameter**.
- _**giInterval**_ [Double] - General station interrogation period in seconds. **Optional parameter**.
- _**testCommandInterval**_ [Double] - Interval to send test command messages in seconds. Use zero to disable test command messages. **Optional parameter**.
- _**timeSyncInterval**_ [Double] - Time interval in seconds to send time sync messages. Use zero to disable. **Mandatory parameter**.
- _**sizeOfCOT**_ [Double] - Size of Cause Of Transmission protocol field in bytes (1 or 2). **Mandatory parameter**.
- _**sizeOfCA**_ [Double] - Size of Command Address protocol field in bytes (1 or 2). **Mandatory parameter**.
- _**sizeOfIOA**_ [Double] - Size of Information Object Address protocol field in bytes (1, 2, or 3). **Mandatory parameter**.
- _**linkMaxRetries**_ [Double] - Repeats of an unanswered link frame before the link is declared down (0 to 255). Default: 6. **Optional parameter**.

## Configure tags for update

Each tag to be update on a connection must have a protocol source set configured.
Only one source connection can update a tag.

Select a tag for a update on a connection as below.

    use json_scada_db_name
    db.realtimeData.updateOne({"tag":"A_TAG_NAME"}, {
        $set: {
            protocolSourceConnectionNumber: 62,
            protocolSourceCommonAddress: 206,
            protocolSourceObjectAddress: 2000,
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
- _**protocolSourceCommandDuration**_ [Double] - Command options, IEC-101 QU field: 0=Unspecified, 1=Short Pulse, 2=Long Pulse, 3=Persistent. Just meaningful for commands. **Mandatory parameter**.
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

The driver reports unexpected or suspicious conditions to the _secEvents_ collection, listed by the Security Events viewer of the Admin UI: go-iecp5 checks the FT1.2 link (frames, FCB repeats, foreign link addresses); the driver adds the end of initialisation of the device, the commands it did not send or the device refused (with the tag), stale queued commands, command floods and unnecessary commands. With _peerIdentification_ on, the driver records the device's address (the TCP peer of a terminal server, or the serial port), link address, IP, MAC address and TLS certificate in _stats.peerIdentity_ and reports a change between connections, also across driver restarts. See [Security events and peer identification](../../README.md#security-events-and-peer-identification) for the event kinds and the _stats.peerIdentity_ document.

## Command Line Arguments

This driver has the following command line arguments.

- _**1st arg. - Instance Number**_ [Integer] - Instance number to be executed. **Optional argument, default=1**.
- _**2nd arg. - Log. Level**_ [Integer] - Log level (0=minimum,1=basic,2=detailed,3=debug). **Optional argument, default=1**.
- _**3rd arg. - Config File Path/Name**_ [String] - Complete path/name of the JSON-SCADA config file. **Optional argument, default="../conf/json-scada.json"**.

## Example of JSON-SCADA Protocol Driver Instances and Connections Numbering

![Driver instances and connections](https://github.com/riclolsen/json-scada/raw/master/docs/JSON-SCADA_Connections.png 'Driver Instances and Connections Numbering')
