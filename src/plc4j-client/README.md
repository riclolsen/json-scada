# {json:scada} PLC4J Client (PLC4X for Java)

A generic PLC client driver for JSON-SCADA. Based on the Apache PLC4X/PLC4J project (the Java reference implementation of PLC4X).

    https://github.com/apache/plc4x
    https://plc4x.apache.org/users/protocols/modbus.html

**This driver registers in MongoDB as `protocolDriver: "PLC4X"`** and is the PLC4X driver shipped with JSON-SCADA. It uses the same MongoDB configuration (instances, connections, tags) as the retired Go `plc4x-client`, so existing PLC4X configurations keep working unchanged. If you still run that old Go binary, only ONE executable may serve a given instance number — running both would make them dispute the active role and double-poll devices; give them distinct instance numbers instead.

This driver is built on **Apache PLC4X 1.0.0** and supports the protocols provided by that release: Modbus (TCP/RTU/ASCII), S7 (including s7-light), ADS, OPC UA, KNXnet/IP, EtherNet/IP (and Logix), Allen-Bradley Ethernet (`ab-eth`), Mitsubishi SLMP (`slmp`), Schneider UMAS (`umas`) and the PLC4X proxy protocol (`plc4x`), plus the `simulated` driver for testing. The PLC4J drivers for S7 and EtherNet/IP are more mature than their Go counterparts. Only Modbus TCP was tested with real equipment. Any help with testing other protocols is welcome.

For Beckhoff TwinCAT PLCs prefer the native [ADS driver](../ads-go/README.md). Do not run both against one PLC from one host: the AMS router keeps a single TCP connection for each remote address, so each one breaks the other.

Note: BACnet/IP and C-Bus are **not** available here. Those two drivers were last published for PLC4X 0.13.1 and are absent from the whole 1.x line (including the 1.1.0 development builds), and 0.13.1 artifacts cannot be mixed into a 1.x build because the SPI was restructured. They can be re-enabled in `pom.xml` if a later release ships them again. For BACnet/IP use the [BACNET driver](../bacnet-go/README.md).

Discovery and Subscription features are currently not supported by this driver.

## Requirements

- JRE or JDK 17+ to run (Temurin/Adoptium suggested).
- JDK 17+ and Apache Maven to build.

## Build

    cd src/plc4j-client
    mvn package

This produces the self-contained `target/plc4j-client.jar`. Copy it to the JSON-SCADA `bin` folder together with the launcher script (`plc4j-client.bat` on Windows, `plc4j-client.sh` on Linux).

To build against the Apache PLC4X development line (currently 1.1.0-SNAPSHOT, fetched from the ASF snapshot repository) instead of the pinned release:

    mvn -Pplc4x-dev package

The default build stays on the latest PLC4X release so that JSON-SCADA builds are reproducible; snapshots are rebuilt upstream without notice. Any other version can be selected with `mvn -Dplc4x.version=<version> package`.

## Configure a driver instance

To create a new instance, insert a new document in the _protocolDriverInstances_ collection using the Admin UI or a Mongodb command like below.

    use json_scada_db_name
    db.protocolDriverInstances.insert({
            protocolDriver: "PLC4X",
            protocolDriverInstanceNumber: 1,
            enabled: true,
            logLevel: 1,
            nodeNames: ["mainNode"],
            activeNodeName: "mainNode",
            activeNodeKeepAliveTimeTag: new Date(),
            keepProtocolRunningWhileInactive: false
        });

- _**protocolDriver**_ [String] - Name of the protocol driver, must be "PLC4X". **Mandatory parameter**.
- _**protocolDriverInstanceNumber**_ [Double] - Number of the instance. Use 1 to N to number instances. For the same driver instance numbers should be unique. The instance number makes possible to run use multiple processes of the driver, each one with a distinct configuration. **Mandatory parameter**.
- _**enabled**_ [Boolean] - Controls the enabling of the instance. Use false here to disable the instance. **Mandatory parameter**.
- _**logLevel**_ [Double] - Number code for log level (0=minimum,1=basic,2=detailed,3=debug). Too much logging (levels 2 and 3) can affect performance. **Mandatory parameter**.
- _**nodeNames**_ [Array of Strings]- Array of node names that can run the instance. Use more than one node for redundancy. Each redundant instance running on separate node will have the same connections and data enabled for scanning and update. **Mandatory parameter**.
- _**activeNodeName**_ [String] - Name of the protocol driver that is currently active. This is updated by the drivers for redundancy control. **Optional**.
- _**activeNodeKeepAliveTimeTag**_ [Date] - This is updated regularly by the active driver. **Optional**.
- _**keepProtocolRunningWhileInactive**_ [Boolean] - Define a driver will keep the protocol running while not the main active driver. Currently only the _false_ value is supported. **Optional**.

Changes in the _protocolDriverInstances_ config requires that the driver instances processes be restarted to be effective.

## Configure client connections to PLCs

Each instance for this driver can have many client connections defined that must be described in the _protocolConnections_ collection. Create new connections using the Admin UI or Mongodb commands like below.

    use json_scada_db_name
    db.protocolConnections.insert({
        protocolDriver: "PLC4X",
        protocolDriverInstanceNumber: 1,
        protocolConnectionNumber: 201,
        name: "MODBUS-PLC1",
        description: "PLC device #1 on MODBUS TCP",
        enabled: true,
        commandsEnabled: true,
        autoCreateTags: true,
        endpointURLs: ["modbus-tcp://192.168.0.101:5001?default-unit-identifier=1",
                       "modbus-tcp://192.168.0.102:5001?default-unit-identifier=1"
                      ],
        topics: ["MODBUS_PLC1_REG_1|holding-register:4:UINT|LITTLE_ENDIAN",
                 "MODBUS_PLC1_REG_20N|holding-register:20:INT[10]"
                ],
        giInterval: 300,
        stats: null
    });

- _**protocolDriver**_ [String] - Name of the protocol driver, must be "PLC4X". **Mandatory parameter**.
- _**protocolDriverInstanceNumber**_ [Double] - Number of the instance. Use 1 to N to number instances. For the same driver instance numbers should be unique. The instance number makes possible to run use multiple processes of the driver, each one with a distinct configuration. **Mandatory parameter**.
- _**protocolConnectionNumber**_ [Double] - Number code for the protocol connection. This must be unique for all connections over all drivers on a system. This number is be used to define the connection that can update a tag. **Mandatory parameter**.
- _**name**_ [String] - Name for a connection. Will be used for logging. **Mandatory parameter**.
- _**description**_ [String] - Description for the purpose of a connection. Just documental. **Optional parameter**.
- _**enabled**_ [Boolean] - Controls the enabling of the connection. Use false here to disable the connection. **Mandatory parameter**.
- _**commandsEnabled**_ [Boolean] - Allows to disable commands (messages in control direction) for a connection. Use false here to disable commands. **Mandatory parameter**.
- _**autoCreateTags**_ [Boolean] - Allows to enable automatic creation of tags. **Mandatory parameter**.
- _**endpointURLs**_ [Array of Strings] - Array of PLC4X formatted PLC URL addresses. When having redundant devices, configure multiple entries. The driver will try to connect with the first device, when disconnected it will switch to the next device in the list. Supported protocol prefixes: "modbus-tcp", "modbus-rtu", "modbus-ascii", "s7", "s7-light", "ads", "opcua", "knxnet-ip", "eip", "logix", "ab-eth", "slmp", "umas", "plc4x", "simulated". See PLC4X docs for URL parameters. For Modbus the unit id is `default-unit-identifier` (the `unit-identifier` of earlier releases is accepted and translated). **Mandatory parameter**.
- _**topics**_ [Array of Strings] - Array of PLC tag addresses to be scanned. The format is "TAG_NAME|PLC4X_ADDRESS|ENDIANNESS". A tag name can be provided for automatic creation of tags. See PLC4X docs for the address format. Endianness can be empty (default), LITTLE_ENDIAN, BIG_ENDIAN or REV_ENDIAN (reverse endianness). **Mandatory parameter**.
- _**giInterval**_ [Double] - General station interrogation period in seconds (when absent or zero, 300s is assumed). **Optional parameter**.

Examples of topics to scan:

- "MODBUS_PLC1_REG_1|holding-register:4:UINT|LITTLE_ENDIAN" - will scan the address 4 holding register, 16 bit unsigned int, little endian, tag will be autocreated as "MODBUS_PLC1_REG_1".
- "MODBUS_PLC1_REG_20N|holding-register:20:INT[10]" - will scan 10 holding registers at address 20, as 16 bit int, default endianness, tags will be named MODBUS_PLC1_REG_20N[0] ... MODBUS_PLC1_REG_20N[9].
- "MODBUS_PLC1_REG_20N|holding-register:20[0..9]:INT" - the same scan written in the PLC4X 1.0.0 array notation.

### Array address notation

PLC4X 1.0.0 changed the array notation: the element count that used to follow the data type became a range placed **before** it, so `holding-register:20:INT[10]` is now written `holding-register:20[0..9]:INT`.

This driver accepts **both** forms. A legacy address is translated to the 1.0.0 form before it is sent to PLC4X, while the text you configured remains the tag identity in `realtimeData` (`protocolSourceObjectAddress`). Existing configurations from earlier PLC4X releases keep working unchanged. The translation is logged at log level 1 or higher.

Array elements are always mapped to tags by position: an address yielding N values produces `TAG[0]` ... `TAG[N-1]` with object addresses `ADDRESS[0]` ... `ADDRESS[N-1]`, regardless of the lower bound used in a range.

Endianness semantics: PLC4X delivers values interpreted with the protocol default byte order (big-endian for Modbus). Use LITTLE_ENDIAN when the device stores little-endian words (bytes are swapped); REV_ENDIAN is an unconditional byte reversal; BIG_ENDIAN or empty keeps the value as delivered by PLC4X.

## Runtime behavior

The active node refreshes its MongoDB heartbeat every second on a dedicated scheduler. PLC connections open asynchronously with a five-second retry delay. Standby nodes close their PLC connections and ignore commands; database session failure retires the old connections before reconnecting. Each scan task belongs to one PLC connection and stops when that connection is replaced. Three consecutive failed reads recycle the connection, and timed-out operations are cancelled.

An address the PLC rejects, a failed read and an unreachable PLC mark the tags invalid and keep their last value (after a restart or a failover, the one stored in the database). An address that breaks the decoding of the common read is read on its own, so that the others still update. Each read may take `giInterval` seconds, at least 30 and at most 60.

Commands to integer types write the nearest integer. Untyped Modbus coils and discrete inputs are digital, untyped registers are `INT`.

Auto-created tags get an `invalidDetectTimeout` of 60000 s or 2.5 times `giInterval`, whichever is larger. Tags created by earlier versions have 0, which makes the data processor turn them invalid between reads; fix them once with:

    db.realtimeData.updateMany(
      { protocolSourceConnectionNumber: { $in: db.protocolConnections.distinct("protocolConnectionNumber", { protocolDriver: "PLC4X" }) },
        origin: "supervised", invalidDetectTimeout: 0 },
      { $set: { invalidDetectTimeout: 60000 } })

Invalid topics are logged and skipped individually. Failed or short array reads invalidate the corresponding element tags. NaN and infinite real samples are marked invalid and represented with valid JSON. Auto-created tag IDs remain BSON doubles, including connection numbers above 2147.

Commands expire after ten seconds and execute in order per connection, so a slow device does not block other connections. Out-of-range and non-finite numeric values are cancelled. Synthetic array-element addresses (`ADDRESS[i]` appended to an array topic) are explicitly rejected for commands; configure a scalar PLC4X address for writable points. The command change stream reopens after errors.

MongoDB TLS settings in the config file support `tlsCaPemFile`, `tlsClientPemFile` (combined certificate chain and private key), `tlsClientPfxFile` (PKCS#12), and `tlsClientKeyPassword`. Supported PEM keys are PKCS#8, encrypted PKCS#8 and unencrypted RSA PKCS#1. Convert SEC1 EC and encrypted PKCS#1 keys to PKCS#8 before use. `tlsInsecure` skips certificate and hostname validation; `tlsAllowChainErrors` skips chain validation; `tlsAllowInvalidHostnames` skips hostname validation. Certificate files enable TLS; validation switches alone preserve the URI's TLS setting.

## Configure tags for update

A tag only updates when its address is also listed in the connection's `topics`.

Each tag to be update on a connection must have a protocol source set configured.
Only one source connection can update a tag.

Select an existing tag for a update on a connection as below. Or create a new tag in Admin UI with parameters as described below.

    use json_scada_db_name
    db.realtimeData.updateOne({"tag":"A_TAG_NAME"}, {
        $set: {
            protocolSourceConnectionNumber: 201,
            protocolSourceCommonAddress: null,
            protocolSourceObjectAddress: "holding-register:4:UINT",
            protocolSourceASDU: "LITTLE_ENDIAN",
            protocolSourceCommandDuration: 0,
            protocolSourceCommandUseSBO: false,
            kconv1: 1.0,
            kconv2: 0.0
            }
    });

- _**protocolConnectionNumber**_ [Double] - Number code for the protocol connection. Only this protocol connection can update the tag. **Mandatory parameter**.
- _**protocolSourceCommonAddress**_ [String] - Common Address of ASDU. Ignored: leave it as null or empty string. **Mandatory parameter**.
- _**protocolSourceObjectAddress**_ [String] - Object address. Use the PLC4X address convention. **Mandatory parameter**.
- _**protocolSourceASDU**_ [String] - Source ASDU TI type. Ignored for supervised tags. For commands, use to force BIG_ENDIAN, LITTLE_ENDIAN or REV_ENDIAN values. Leave empty for PLC4X default option. **Mandatory parameter**.
- _**protocolSourceCommandDuration**_ [Double] - Ignored: use zero here. **Mandatory parameter**.
- _**protocolSourceCommandUseSBO**_ [Boolean] - Ignored: use false here. **Mandatory parameter**.
- _**kconv1**_ [Double] - Analog conversion factor: multiplier. Use -1 to invert digital values. **Mandatory parameter**.
- _**kconv2**_ [Double] - Analog conversion factor: adder. **Mandatory parameter**.

## Command Line Arguments

This driver has the following command line arguments.

- _**1st arg. - Instance Number**_ [Integer] - Instance number to be executed. **Optional argument, default=1**.
- _**2nd arg. - Log. Level**_ [Integer] - Log level (0=minimum,1=basic,2=detailed,3=debug). **Optional argument, default=1**.
- _**3rd arg. - Config File Path/Name**_ [String] - Complete path/name of the JSON-SCADA config file. **Optional argument, default="../conf/json-scada.json"**.

The optional fourth argument is accepted for compatibility but logs that point filtering is unsupported.

Environment variables JS_PLC4X_INSTANCE, JS_PLC4X_LOGLEVEL and JS_CONFIG_FILE can also be used (command line arguments have precedence).

Example:

    java -jar plc4j-client.jar 1 1 c:\json-scada\conf\json-scada.json

Or via the launcher script:

    plc4j-client.bat 1 1

## Example of JSON-SCADA Protocol Driver Instances and Connections Numbering

![Driver instances and connections](https://github.com/riclolsen/json-scada/raw/master/docs/JSON-SCADA_Connections.png 'Driver Instances and Connections Numbering')
