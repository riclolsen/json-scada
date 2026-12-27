<template>
  <svg
    class="nav-icon"
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.75"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
    v-html="ICONS[name] || ICONS.dot"
  ></svg>
</template>

<script setup>
  // JSON-SCADA navigation icon set: 24x24 grid, 1.75 stroke, round caps/joins,
  // drawn with currentColor so they follow the theme and the active-item color.
  defineProps({
    name: { type: String, required: true },
    size: { type: [Number, String], default: 22 },
  })

  const ICONS = {
    // home / welcome
    home: '<path d="M3.5 10.5 12 4l8.5 6.5"/><path d="M5.5 9v10.5h13V9"/><path d="M10 19.5v-5h4v5"/>',
    // display viewer: monitor showing a live process signal
    display:
      '<rect x="2.5" y="3.5" width="19" height="13.5" rx="1.75"/><path d="M9 21h6M12 17v4"/>' +
      '<path d="M5.5 11h3l1.5-3.5 2.5 6.5 1.5-3h4.5"/>',
    // alarms viewer: bell with alert waves
    alarms:
      '<path d="M6.5 16.5V11a5.5 5.5 0 0 1 11 0v5.5l1.5 2h-14z"/><path d="M10 21a2.2 2.2 0 0 0 4 0"/>' +
      '<path d="M3.5 8a9 9 0 0 1 2.4-4M20.5 8a9 9 0 0 0-2.4-4"/>',
    // files: folder with a download arrow
    files:
      '<path d="M3 6.5A1.5 1.5 0 0 1 4.5 5H9l2 2.5h8.5A1.5 1.5 0 0 1 21 9v9a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18z"/>' +
      '<path d="M12 10.5v5.5M9.5 13.5 12 16l2.5-2.5"/>',
    // suppressed points: bell crossed out
    suppressed:
      '<path d="M8.2 6.9A5.5 5.5 0 0 1 17.5 11v3.5M6.5 11v5.5l-1.5 2h12.5"/><path d="M10 21a2.2 2.2 0 0 0 4 0M4 3.5l16.5 17"/>',
    // sensor health: gauge with a trace
    sensorHealth:
      '<path d="M4 15a8 8 0 1 1 16 0M12 15l3.5-5"/><circle cx="12" cy="15" r="1.4"/><path d="M3.5 20H8l1.5-2 2.5 3 2-2 1 1h5.5"/>',
    // tabular viewer: data grid with header row
    tabular:
      '<rect x="3" y="4" width="18" height="16" rx="1.75"/><path d="M3 9h18M3 14.5h18M9.5 9v11"/>',
    // events viewer: event list with clock
    events:
      '<path d="M3 6h10M3 11h7M3 16h5.5"/><circle cx="16.5" cy="15" r="5"/><path d="M16.5 12.5V15l1.8 1.2"/>',
    // CIM-EMS: power network (buses and branches)
    cimEms:
      '<circle cx="5" cy="12" r="2.2"/><circle cx="19" cy="5.5" r="2.2"/><circle cx="19" cy="18.5" r="2.2"/>' +
      '<path d="M7.2 12h4.3M11.5 12l5.6-5.2M11.5 12l5.6 5.2"/><path d="M11.5 9.5v5"/>',
    // Grafana: trend chart on axes
    grafana:
      '<path d="M3.5 3.5v17h17"/><path d="m7 15 4-5 3 3 5.5-7"/><circle cx="19.5" cy="6" r=".6"/>',
    dbx:
      '<ellipse cx="11" cy="5" rx="8" ry="3"/><path d="M3 5v13c0 1.7 3.6 3 8 3M19 5v5M3 11c0 1.7 3.6 3 8 3m3 0 3 3-3 3m5 0h3"/>',
    // Metabase: database / BI
    metabase:
      '<ellipse cx="12" cy="5.5" rx="7" ry="2.5"/><path d="M5 5.5v13c0 1.4 3.1 2.5 7 2.5s7-1.1 7-2.5v-13"/>' +
      '<path d="M5 12c0 1.4 3.1 2.5 7 2.5s7-1.1 7-2.5"/>',
    // security events: shield with an exclamation mark
    secEvents:
      '<path d="M12 3l7.5 3v5.5c0 4.6-3.2 8.2-7.5 9.5-4.3-1.3-7.5-4.9-7.5-9.5V6z"/><path d="M12 8v5"/><path d="M12 16.2v.1"/>',
    // admin: shield with user
    admin:
      '<path d="M12 3l7.5 3v5.5c0 4.6-3.2 8.2-7.5 9.5-4.3-1.3-7.5-4.9-7.5-9.5V6z"/>' +
      '<circle cx="12" cy="10.2" r="2.2"/><path d="M8.6 16.3c.8-1.5 2-2.3 3.4-2.3s2.6.8 3.4 2.3"/>',
    // Node-RED: connected flow nodes
    nodered:
      '<rect x="2.5" y="4" width="7" height="5" rx="1.5"/><rect x="14.5" y="15" width="7" height="5" rx="1.5"/>' +
      '<path d="M9.5 6.5c4.5 0 .5 11 5 11"/>',
    // n8n: branching automation workflow
    n8n:
      '<circle cx="4.5" cy="12" r="2"/><circle cx="12" cy="12" r="2"/><circle cx="19.5" cy="6.5" r="2"/>' +
      '<circle cx="19.5" cy="17.5" r="2"/><path d="M6.5 12H10M14 12c2 0 1.5-5.5 3.5-5.5M14 12c2 0 1.5 5.5 3.5 5.5"/>',
    // Apollo / GraphQL API: hexagon with hub
    apollo:
      '<path d="M12 2.8l8 4.6v9.2l-8 4.6-8-4.6V7.4z"/><circle cx="12" cy="12" r="2"/>' +
      '<path d="M12 10V2.8M10.3 13 4 16.6M13.7 13l6.3 3.6"/>',
    // SVG display editor: bezier pen
    svgedit:
      '<path d="M4 20c1.5-6 5-9.5 10-10.5"/><rect x="2.8" y="18.8" width="2.4" height="2.4" rx=".4"/>' +
      '<rect x="12.8" y="8.3" width="2.4" height="2.4" rx=".4"/><path d="M15.2 8.3 19 4.5"/><circle cx="20" cy="3.8" r="1.2"/>' +
      '<path d="M14 21h6"/>',
    // log viewer: terminal
    logViewer:
      '<rect x="3" y="4" width="18" height="16" rx="1.75"/><path d="m7 9.5 3 2.5-3 2.5M12.5 15H17"/>',
    // custom developments: code
    customDevelopments: '<path d="m8 7-5 5 5 5M16 7l5 5-5 5M13.5 4.5l-3 15"/>',
    // about: info
    about:
      '<circle cx="12" cy="12" r="9"/><path d="M12 11v5.5"/><path d="M12 7.6v.1"/>',
    // admin sections
    users:
      '<circle cx="9" cy="8.5" r="3.5"/><path d="M2.5 19.5c.9-3.3 3.3-5 6.5-5s5.6 1.7 6.5 5"/>' +
      '<path d="M15.5 5.3a3.5 3.5 0 0 1 0 6.4M17.5 14.8c2.1.6 3.4 2.2 4 4.7"/>',
    roles:
      '<path d="M12 3l7.5 3v5.5c0 4.6-3.2 8.2-7.5 9.5-4.3-1.3-7.5-4.9-7.5-9.5V6z"/><path d="m8.8 12 2.2 2.2 4.3-4.4"/>',
    driverInstance:
      '<rect x="6" y="6" width="12" height="12" rx="1.75"/><rect x="9.5" y="9.5" width="5" height="5" rx=".75"/>' +
      '<path d="M9.5 6V3M14.5 6V3M9.5 21v-3M14.5 21v-3M6 9.5H3M6 14.5H3M21 9.5h-3M21 14.5h-3"/>',
    connection:
      '<rect x="2.5" y="9" width="5.5" height="6" rx="1.25"/><rect x="16" y="9" width="5.5" height="6" rx="1.25"/>' +
      '<path d="M8 12h2.5M13.5 12H16"/><path d="m10.5 10 3 4M13.5 10l-3 4"/>',
    tag:
      '<path d="M3.5 4.8v6.4c0 .5.2.9.5 1.2l8.1 8.1a1.6 1.6 0 0 0 2.3 0l6-6a1.6 1.6 0 0 0 0-2.3L12.3 4a1.7 1.7 0 0 0-1.2-.5H4.8c-.7 0-1.3.6-1.3 1.3z"/>' +
      '<circle cx="8" cy="8" r="1.4"/>',
    history:
      '<path d="M3.5 12a8.5 8.5 0 1 0 2.5-6"/><path d="M3.5 4v4h4"/><path d="M12 7.5V12l3 2"/>',
    settings:
      '<circle cx="12" cy="12" r="3"/><path d="M12 2.8v2.4M12 18.8v2.4M2.8 12h2.4M18.8 12h2.4M5.5 5.5l1.7 1.7M16.8 16.8l1.7 1.7M5.5 18.5l1.7-1.7M16.8 7.2l1.7-1.7"/>' +
      '<circle cx="12" cy="12" r="6.6"/>',
    plc:
      '<rect x="3" y="4" width="18" height="16" rx="1.75"/><path d="M3 8.5h18"/>' +
      '<path d="M7 12.5h3M7 16h3M14 12.5v3.5M17 12.5v3.5M14 14.2h3"/>',
    // equipment models: transformer windings with terminals
    equipment:
      '<circle cx="12" cy="8.8" r="4.3"/><circle cx="12" cy="15.2" r="4.3"/><path d="M12 4.5V2M12 22v-2.5"/>',
    // utility icons
    eye: '<path d="M2 12Q12 -3 22 12Q12 27 2 12Z"/><circle cx="12" cy="12" r="3"/>',
    eyeOff: '<path d="M3 3l18 18M9 5q7-2 13 7l-3 4M5 8l-3 4q6 9 14 6"/>',
    refresh: '<path d="M20 10a8 8 0 1 0-.8 6M20 4v6h-6"/>',
    pulse: '<path d="M2 12h5l3.1-9 4.2 18 3.1-9H22" stroke-width="2.35"/>',
    arrow: '<path d="M4 12h16m-7-7 7 7-7 7"/>',
    search: '<circle cx="10.5" cy="10.5" r="6.75"/><path d="m16 16 5 5"/>',
    star: '<path d="m12 2.75 3 6.1 6.7.96-4.85 4.72L18 21.2l-6-3.15-6 3.15 1.15-6.67L2.3 9.81 9 8.85Z"/>',
    openNew:
      '<path d="M14 4h6v6M20 4l-8.5 8.5"/><path d="M18 14v4.5a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 4 18.5v-11A1.5 1.5 0 0 1 5.5 6H10"/>',
    openHere: '<path d="M4 12h12M11 7l5 5-5 5"/><path d="M20 4v16"/>',
    chevronRight: '<path d="m9.5 6 6 6-6 6"/>',
    collapse: '<path d="m11 7-5 5 5 5M18 7l-5 5 5 5"/>',
    expand: '<path d="m13 7 5 5-5 5M6 7l5 5-5 5"/>',
    language:
      '<circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3c2.5 2.6 3.8 5.6 3.8 9s-1.3 6.4-3.8 9c-2.5-2.6-3.8-5.6-3.8-9S9.5 5.6 12 3z"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2.5v2M12 19.5v2M2.5 12h2M19.5 12h2M5.3 5.3l1.4 1.4M17.3 17.3l1.4 1.4M5.3 18.7l1.4-1.4M17.3 6.7l1.4-1.4"/>',
    moon: '<path d="M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z"/>',
    user: '<circle cx="12" cy="8" r="4"/><path d="M4.5 20.5c1.2-3.6 4-5.5 7.5-5.5s6.3 1.9 7.5 5.5"/>',
    logout:
      '<path d="M9 20H5.5A1.5 1.5 0 0 1 4 18.5v-13A1.5 1.5 0 0 1 5.5 4H9"/><path d="m16 16.5 4.5-4.5L16 7.5M20.5 12H9"/>',
    password:
      '<circle cx="8" cy="15" r="4"/><path d="m10.8 12.2 8.7-8.7M16.5 6.5 19 9M14.2 8.8l2 2"/>',
    menu: '<path d="M4 6.5h16M4 12h16M4 17.5h16"/>',
    dot: '<circle cx="12" cy="12" r="3"/>',
  }
</script>

<style scoped>
  .nav-icon {
    flex: 0 0 auto;
    display: block;
  }
</style>
