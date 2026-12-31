---
name: ads-configuration
description: Configure and troubleshoot the JSON-SCADA Beckhoff TwinCAT ADS driver. Use to connect a TwinCAT PLC over ADS or Secure ADS, set up the AMS route, create tags by variable name or direct address, import variables from the symbol table, enable commands or notifications, or find why an ADS connection has no data.
---

# Configure the Beckhoff ADS driver

The `ADS` driver is a client of TwinCAT PLCs: it polls (or subscribes) the variables that the tags
name and writes commands. It is **experimental and not tried on TwinCAT**: say so, and verify values
against the PLC before anyone relies on them.

The [driver README](../../../src/ads-go/README.md) has every setting, value conversion and statistic.
Through MCP, call `get_protocol_driver_documentation` with `protocolDriver` `ADS`.

## Ask the user first

| Need | Why |
|---|---|
| IP address of the PLC (its AMS router) and AMS NetID | `ipAddresses`, `amsNetId` |
| TwinCAT version and runtime ports | `amsPort`: 851, 852... (TwinCAT 3), 801, 811... (TwinCAT 2) |
| IP address of the driver host, of both nodes if redundant | The route on the PLC |
| Which variables to read, which may be written | Tags, `topics`, `commandsEnabled` |
| Plain or Secure ADS | Plain ADS has no encryption or authentication |

Never guess NetIDs, addresses or variable names.

## Steps

1. **Route on the PLC (the user does this).** In TwinCAT, add a static route with the driver's AMS
   NetID and host IP address. The NetID is `localAmsNetId`, or that IP address followed by `.1.1`.
   Each redundant node needs its own route. The firewall of the PLC allows TCP 48898 (8016 for
   Secure ADS), and UDP 48899 when `amsNetId` is empty. The driver never adds a route: never ask for
   the PLC password.
2. **Driver instance.** Find an enabled `ADS` instance (`list_protocol_driver_instances`), else
   `create_driver_instance`.
3. **Check the draft** with `ads_check_configuration` (`settings`), and fix every error.
4. **Connection.** `create_protocol_connection` with the ADS fields in `settings`. Keep
   `commandsEnabled`, `useNotifications` and `autoCreateTags` off at first.

   ```json
   {
     "ipAddresses": ["192.168.0.10"],
     "amsNetId": "192.168.0.10.1.1",
     "amsPort": 851,
     "pollingInterval": 1000,
     "giInterval": 300
   }
   ```

5. **Prove the link** with one known variable (step 6), then `diagnose_connection`: expect
   `stats.status` `connected`, the runtime `state` in Run and `tagsRefused` 0.
6. **Tags**, one of the two ways below.
7. **Verify** values and quality with `search_tags` or `get_tag_value`, compared with the PLC.

**One connection per PLC.** An AMS router keeps one TCP connection per remote IP address. Put all
runtimes of a PLC into one connection, told apart by the common address. Another ADS program on the
driver host (second instance, PLC4X, TwinCAT itself) breaks the session.

## Tags by hand

`create_tag` with `protocolSourceConnectionNumber` and:

| Field | Value |
|---|---|
| `protocolSourceObjectAddress` | Variable name, not case sensitive (`MAIN.fbTank.fLevel`, `GVL.aTemp[3]`), or direct address (`%MW10`, `16#4020:100`) |
| `protocolSourceASDU` | PLC type. Optional for a variable (if given it must match). Required for a direct address: elementary type of the same size |
| `protocolSourceCommonAddress` | AMS port of the runtime; empty: `amsPort` |
| `type` | `analog` numbers and times, `digital` BOOL, `string` STRING, `json` structures and arrays |

Check addresses first with `ads_check_configuration` (`addresses`). Prefer names: a direct address
does not follow a change of the program.

## Tags from the symbol table

There is no browse call: the driver reads the symbol table itself when `autoCreateTags` is on.

1. Set `topics` first, as whole path segments: `MAIN.fbTank` (all under it), `GVL.*.fValue`,
   `MAIN.aTemp[3]`. Without filters it creates up to 20000 tags.
2. `update_protocol_connection` with `topics` and `autoCreateTags: true`.
3. List the result with `search_tags` by group1 (the connection name); set descriptions, units,
   limits and priorities with `update_tag`. No tag is ever removed by the driver.

Pointers, references, interfaces, system constants and arrays of over 100 elements are skipped
unless a filter names them.

## Commands

Only when the user asks to write to the PLC.

- Set `commandsEnabled: true` on the connection, and create a tag with `origin` `command` and the
  same address fields. Link it with `commandOfSupervised` / `supervisedOfCommand` (point keys).
- The value sent is (value - `kconv2`) / `kconv1`; `kconv1` `-1` inverts a BOOL. STRING takes
  `valueString`.
- Not written: read-only variables, pointers, references, structures, arrays, `%I`, `%Q` and index
  groups from `0xF000`.
- `autoCreateCommandTags` makes `<tag>;cmd` for most variables: use narrow `topics`.
- A command is sent once. `no confirmation from the PLC` means it **may have been executed**: check
  the PLC before sending it again.
- Never send a test command without the user's explicit agreement on the point and value.

## Notifications

Leave `useNotifications` off unless short changes or PLC time stamps matter: it is the least tested
part. `notificationCycle`, `notificationMaxDelay` and `maxNotifications` tune it; the rest is polled.
Keep `giInterval` below the `invalidDetectTimeout` of the tags, with or without notifications.

## Secure ADS (experimental)

`useSecurity: true`, port 8016, `localCertFilePath` and `privateKeyFilePath` (PEM, on the driver
host, trusted by the router), and exactly one of `peerCertFilesPaths` or `rootCertFilePath`. TwinCAT
3.1 needs TLS 1.3 set in `StaticRoutes.xml`. There is no fallback to plain ADS. Never put key
contents in a setting.

## Troubleshoot

Run `diagnose_connection`, then `ads_check_configuration` with the `connectionNumber`.

| Symptom | Action |
|---|---|
| `no answer from the AMS router: add a route` | Add the route with the NetID and address shown |
| `connection refused` | TwinCAT not running, or port closed |
| `NetID ... is not known by the router` | Correct `amsNetId` |
| `no runtime at AMS port` | Correct the common address or `amsPort` |
| `sessions keep ending` | Another ADS program on the driver host uses the PLC |
| Connected, tags invalid | Runtime not in Run, or see `refusedReasons` |
| `configuration error` | `lastError` names the setting |
| Poll overruns | Raise `pollingInterval`; `singleRequests` true means one round trip per variable |

A saved change needs a restart of the driver instance when the write result says so.
