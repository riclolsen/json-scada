---
name: iec61131-programming
description: Author, configure, validate, deploy, roll back, and diagnose JSON-SCADA IEC 61131-3 soft-PLC projects through local files, the runtime CLI, PLC Programs, or MCP. Use for Structured Text, LD, FBD, SFC, scan tasks, tag bindings, setpoints, alarms, retained state, and command methods on this runtime.
---

# JSON-SCADA soft-PLC programming

Identify the target project, IEC61131 connection numbers, project source, and requested action. One connection runs one project, and several MongoDB connections can use the same deployment. Project editing, deployment, and sending an operator command are separate actions.

For the complete manifest, binding rules, and CLI flags, read the [driver README](../../../src/iec61131-go/README.md). With MCP alone, fetch `skill://configure-iec61131/SKILL.md` for connection setup and `skill://configure-iec61131/references/driver.md` for the installed driver README when available. Read skill files with `resources/read`.

## Author and check

- Put one `PROGRAM` in each scheduled source. Use `.st`, `.ld`, `.fbd`, or `.sfc`. Unscheduled sources are libraries. Put variables shared across tasks or bound to SCADA in `VAR_EXTERNAL` and keep their types consistent. Use the installed runtime to check the supported dialect.
- Use `inputs` to bind scalar variables to SCADA tags. Give the logic a BOOL `qualityVariable` if it must distinguish bad input from a valid value. Set `inputMaxAgeMs` when stale values matter. Use `state` for initial values, retained state, and scalar `operatorWritable` setpoints.
- With `autoCreateTags`, the active node creates supervised tags and separate `.CMD` tags for writable setpoints. Use `tags` for names, units, history, and digital or analog alarm settings. Project-declared fields are applied at deployment. The data processor turns published values into live tag values and alarms.
- For a command-driven operation, define a `methods` entry binding scalar arguments and an Execute/Done/Busy/Error handshake. Clear the completion flags when Execute drops. Keep operations spanning scans in explicit state. Completion, errors, and timeout are reported through the command acknowledgement. Set `commandOutputs` and enable `allowPlcCommands` only when the project needs to command another driver's tags.

For a minimal local check, save these as `main.st` and `project.json` in the same folder:

```iecst
PROGRAM Main
VAR_EXTERNAL
    Setpoint : REAL;
    Indicated : REAL;
END_VAR
Indicated := Setpoint * 2.0;
END_PROGRAM
```

```json
{
  "name": "scale_demo",
  "mainTask": { "program": "main.st", "scanMs": 200 },
  "state": [{ "variable": "Setpoint", "init": 10, "operatorWritable": true }]
}
```

Run `iec61131-runtime check --dir <directory>`. For an MCP project object, include `sources` entries with `name`, `language` (`ST` for this example), and `text`, then pass the full object to `iec61131_check`. Check the reported globals against the manifest and resolve source diagnostics before deploying. For a larger simulation with real HMI bindings, commands, alarms, and methods, use the [level control demo](../../../src/iec61131-go/examples/level_control/README.md).

## Configure, deploy, and verify

1. Set up an IEC61131 driver instance and an enabled connection assigned to that instance. Use `projectName` and `projectSource: mongodb` for managed deployment, or `projectSource: file` and `projectDir` for a file-backed connection. File mode can apply changes to the live connection after two consistent reads of the directory. Validate edits in a separate directory first.
2. In MongoDB mode, save the working copy and deploy it separately. Use **PLC Programs**, or `iec61131-runtime push --dir <directory>` followed by `iec61131-runtime deploy --project <name>`. Pass `--config <file>` to select the intended installation. The `iec61131Deploy` right gives full rights in the API (edit, save, deploy, rollback); admin alone can edit but not deploy.
3. After deployment, confirm the expected version or hash on each affected connection. Check `stats.isConnected`, `stats.scanCount`, the active node, and live tag quality. Investigate bad inputs, scan overruns, and the last deploy diagnostics before retrying. Test the behavior in a simulation or on the intended test connection. For a rollback, select a previously deployed version from history and verify that the connections load it.

## Work through MCP

- For a new connection, inspect `list_driver_processes` and `get_protocol_connection_template` for `IEC61131`. Use the driver instance and protocol connection tools to create or update the required records.
- Use `iec61131_list_projects` for saved and deployed versions, connections, and `canEdit` / `canDeploy`. Use `iec61131_get_project` with `deployed: true` for both copies or `version` for a history snapshot. The PLC tools require the configured admin API. File-backed projects are listed separately and managed on the driver host.
- Run `iec61131_check` with `project` for a candidate or `name` for the saved copy. Use `iec61131_save_project` with `create: true` for a new project. Saving can retain a draft with diagnostics and leaves the running copy alone.
- Run `iec61131_deploy` with `name` and optionally `rollbackVersion` to preview diagnostics, changes, and affected connections. If the saved version changes after the preview, preview again. Use `confirm: true` with `version` set to the version the preview reported (a newer save is refused) when the requested action authorizes deployment of that version, then check `iec61131_status` after the driver polls. Check per-node deploy results as well as connection runtime status.
- Target the actual command tag when testing an authorized setpoint or method command. `send_command` accepts a numeric value, which a method assigns to its first argument. For multiple named arguments use a command interface that accepts a JSON object encoded in `valueString`. A short wait can end before a long method completes. Check its final acknowledgement and feedback before resending.
