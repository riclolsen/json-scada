# Custom Developments Example Templates

Use the example templates to create your own custom developments.

Building a template requires Node.js 22.23.4 or newer. Run `npm ci` in the template folder to install its locked dependencies.

The apps are served by the realtime server under `/custom-developments/<folder>/` to signed-in users only (a browser without a session is sent to the login page); the data they read is limited by the rights of the user.

1.  Duplicate the template folder and rename it to your own development name.
2.  Use an AI-enabled text editor edit the project files. We recommend using WindSurf, VS Code with Cline or Copilot extension, Cursor.
3.  Ask the AI assistant to help you write the code to accomplish your development goals.
4.  Import the APIs from the library where you need them.
    ```typescript
    import * as scadaOpcApi from '../lib/scadaOpcApi'
    ```

5.  Mention the APIs in src/lib/scadaOpcApi.ts as the source of the data. Mention the tag names you want to retrieve. Mention the following API calls to retrieve data from the SCADA:

    ```typescript
    // Get the group1 (station names) list
    scadaOpcApi.getGroup1List(): Promise<string[]>

    // Get realtime data from tag names list (value, quality, time, alarm state): poll this one
    scadaOpcApi.getRealTimeData(
        variables: string[]
    ): Promise<DataPoint[]>

    // The same with description, group1, group2, unit, limits and state texts: read it once
    scadaOpcApi.getPointsInfo(
        variables: string[]
    ): Promise<DataPoint[]>

    // Get realtime filtered data by group1, group2 and alarmed status
    scadaOpcApi.getRealtimeFilteredData(
        group1Filter: string,
        group2Filter: string,
        onlyAlarms: boolean
    ): Promise<DataPoint[]>

    // Optional push instead of polling: live changes of tags, of a station/bay or of the
    // active alarms, by WebSocket. Returns the function that ends the subscription
    scadaOpcApi.subscribeRealtimeData(
        request: RealtimeSubscription, // { variables } or { group1, group2, onlyAlarms }
        onUpdate: (update: RealtimeUpdate) => void, // { points, changed, removed, time, snapshot }
        onStatus?: (status: RealtimeStatus) => void // 'connecting' | 'live' | 'error'
    ): () => void

    // Get historical data for a tag
    scadaOpcApi.getHistoricalData(
        tag: string,
        timeBegin: Date,
        timeEnd: Date | null | undefined
    ): Promise<HistoricalData[]> 

    // Get Sequence of Events (SOE) data
    scadaOpcApi.getSoeData (
        group1Filter: string[],
        useSourceTime: boolean,
        aggregate: number,
        limit: number,
        timeBegin: any,
        timeEnd: any
    ): Promise<SoeData[]> 

    // Issue a command for a tag (origin "command"); returns { ok, error, commandHandle }
    scadaOpcApi.issueCommand(
        commandTag: string,
        value: number
    ): Promise<CommandResult>

    // Track the command acknowledgement with the handle from issueCommand
    // (poll until OpcStatusCodes.Good or OpcStatusCodes.Bad)
    scadaOpcApi.getCommandAckStatus(
        commandTag: string,
        commandHandle: string
    ): Promise<OpcStatusCode>

    // Write the given extended properties of a tag
    scadaOpcApi.writeTagProperties(
        tag: string,
        properties: ExtendedProperties
    ): Promise<boolean>

    // Acknowledge alarms/events of a tag (OpcAcknowledge bit mask)
    scadaOpcApi.ackAlarmsEvents(
        tag: string,
        action: number
    ): Promise<boolean>
    ```

    The same file exports the constants an app needs to read results (values in `src/lib/scadaOpcApi.ts`):

    - `OpcStatusCodes`: `Good` 0, `GoodNoData` 0x00A50000, `GoodMoreData` 0x00A60000, `Uncertain` 0x40000000, `Bad` 0x80000000, and the specific `Bad*` codes (`BadTimeout`, `BadUserAccessDenied`, `BadServerNotConnected`, ...).
    - `OpcAcknowledge` bit mask: `AckOneEvent` 0x1, `RemoveOneEvent` 0x2, `AckPointEvents` 0x4, `RemovePointEvents` 0x8, `AckAllEvents` 0x40, `RemoveAllEvents` 0x80, `AckOneAlarm` 0x100, `AckAllAlarms` 0x400, `SilenceBeep` 0x1000.
    - `OpcValueTypes` (`Boolean` 1, `Int32` 6, `Double` 11, `String` 12, `DateTime` 13, ...) and `TimestampsToReturn` (`Source` 0, `Server` 1, `Both` 2, `Neither` 3).
    - Also exported: `OpcNamespaces`, `OpcKeyType`, `OpcServiceCode`, `OpcOperand`, `OpcAttributeId`, `OpcFilterOperator`, `OpcDiagnosticInfoMask`.

    Polling with `getRealTimeData` or `getRealtimeFilteredData` is enough for most apps. Use `subscribeRealtimeData` to show values as they change. In React, subscribe in an effect and return its result, which ends the subscription on unmount:

    ```typescript
    useEffect(
        () => scadaOpcApi.subscribeRealtimeData({ group1: 'KAW2' }, (update) => setPoints(update.points), setStatus),
        []
    )
    ```

    Make one subscription for the page. It reconnects by itself: show the values as old while the status is `error`. A reverse proxy must [forward WebSocket upgrades](../server_realtime_auth/README.md#live-display-subscriptions). To use it in an app made from an older template, replace its `src/lib/scadaOpcApi.ts` with the current one.

6. Build the project and run it.

    ```bash
    npm run build
    ```

7. For a new project, restart the realtime server once to create its route (routes are created at startup; a rebuilt project only needs a page reload).

    ```bash
    sudo supervisorctl restart server_realtime_auth
    ```

    ```powershell
    Restart-Service JSON_SCADA_server_realtime_auth
    ```

8. Access the app in your browser under 'Custom Developments', reload the page to see the changes.

9. Do changes to the code and repeat steps 6 and 8 to see the results.

AI assistants connected to the [MCP server](../mcp-json-scada-db/README.md) get this workflow, the rules and the full `scadaOpcApi` reference from `get_custom_development_guide` (or the `custom-development` prompt), and can check apps (build state, route, referenced tags, command targets) with `check_custom_developments`.

## Example 1: Advanced Dashboard

The Real-time data visualization app: a dashboard of the tags the user picks. It has a station and bay tree with search, value tiles, zoomable trends of history and live values, gauges and bars with the alarm limits, a table, and the current alarms. See its [README](advanced_dashboard/README.md) for the parts you can reuse.

## Example 2: Transformer with Command

This example shows a transformer drawing with measurement boxes and tap changer buttons.

It has been built with Astro and React, with help from the WindSurf editor.
