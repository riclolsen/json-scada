<template>
  <v-container fluid class="pa-1 alarms-root" :style="rootStyle">
    <!-- Toolbar -->
    <ViewerToolbar class="mb-1" :choices="modes" :model-value="mode" @update:model-value="onModeChange"
      :compact-below="650" :more-below="900">
      <template v-if="isRealtime">
        <v-btn size="small" variant="tonal" color="warning" class="mr-2" :disabled="!userHasRight('ackAlarms')"
          @click="ackAll">
          {{ $t('tabularViewer.ackAll') }} (F8)
        </v-btn>
        <v-checkbox v-model="unackedOnly" :label="$t('alarmsViewer.unackedOnly')" density="compact" hide-details
          class="mr-2 flex-grow-0"></v-checkbox>
        <v-btn icon size="small" variant="text" :title="$t('tabularViewer.beep')" @click="toggleBeep">
          <v-icon>{{ beepOn ? 'mdi-volume-high' : 'mdi-volume-off' }}</v-icon>
        </v-btn>
        <v-btn v-if="alarmBeep" icon size="small" variant="text" color="error"
          :title="withKey($t('tabularViewer.silenceBeep'), 'F9')" @click="silenceBeep">
          <v-icon>mdi-bell-off</v-icon>
        </v-btn>
      </template>
      <template #tools>
        <v-menu :close-on-content-click="false" location="bottom end">
          <template #activator="{ props }">
            <v-btn v-bind="props" icon size="small" variant="text" :disabled="!prefsReady"
              :title="$t('admin.common.columns')" :aria-label="$t('admin.common.columns')">
              <v-icon>mdi-view-column-outline</v-icon>
            </v-btn>
          </template>
          <v-list density="compact" min-width="220" role="menu" :aria-label="$t('admin.common.columns')">
            <v-list-item v-for="column in optionalColumns" :key="column.key" :title="column.title" link
              :prepend-icon="visibleColumns.includes(column.key) ? 'mdi-checkbox-marked' : 'mdi-checkbox-blank-outline'"
              role="menuitemcheckbox" :aria-checked="visibleColumns.includes(column.key)"
              @click="toggleColumn(column.key)" />
          </v-list>
        </v-menu>
        <v-btn icon size="small" variant="text" :title="withKey($t('tabularViewer.fontUp'), '+')" @click="fontInc(1)">
          <v-icon>mdi-format-font-size-increase</v-icon>
        </v-btn>
        <v-btn icon size="small" variant="text" :title="withKey($t('tabularViewer.fontDown'), '-')" @click="fontInc(-1)">
          <v-icon>mdi-format-font-size-decrease</v-icon>
        </v-btn>
        <v-btn icon size="small" variant="text" :title="$t('tabularViewer.copy')" @click="copyGrid">
          <v-icon>mdi-content-copy</v-icon>
        </v-btn>
      </template>
      <template #status>
        <v-spacer></v-spacer>
        <!-- always visible: what is suppressed does not show as an alarm -->
        <router-link v-if="suppressedCount" to="/suppressed-points" class="suppressed-link text-body-small mr-3">
          <v-icon size="small">mdi-bell-sleep-outline</v-icon>
          {{ $t('suppression.counter', { n: suppressedCount }) }}
        </router-link>
        <span class="text-body-small mr-2">
          <b>{{ shownCount }}</b> / {{ modeRows.length }} {{ $t('alarmsViewer.alarms') }}
          <template v-if="showCards"> — {{ $t('alarmsViewer.incidents.count', { n: split.cards.length }) }}</template>
          <template v-if="lastUpdate"> — {{ lastUpdate }}</template>
        </span>
        <span class="text-body-small fan">{{ fanState }}</span>
      </template>
    </ViewerToolbar>

    <!-- Historical query -->
    <div v-if="mode === 'historical'" class="viewer-query bg-surface mb-1 px-2">
      <v-text-field :label="$t('alarmsViewer.hist.from')" v-model="histFrom" type="datetime-local" step="1" density="compact" variant="outlined"
        hide-details class="mr-2" style="max-width: 270px"></v-text-field>
      <v-text-field :label="$t('alarmsViewer.hist.to')" v-model="histTo" type="datetime-local" step="1" density="compact" variant="outlined"
        hide-details class="mr-2" style="max-width: 270px"></v-text-field>
      <v-text-field :label="$t('alarmsViewer.hist.filter')" v-model="histText" density="compact" variant="outlined" hide-details clearable class="mr-2"
        style="max-width: 200px" :placeholder="$t('alarmsViewer.hist.filterHint')"
        @keydown.enter="histSearch"></v-text-field>
      <v-btn size="small" color="primary" variant="tonal" :loading="histLoading" @click="histSearch">
        {{ $t('alarmsViewer.hist.find') }}
      </v-btn>
      <span v-if="histLimited" class="text-body-small text-warning ml-2">
        {{ $t('alarmsViewer.hist.limited', { n: rows.length }) }}
      </span>
    </div>

    <!-- Station / priority filter chips -->
    <div class="chips-bar mb-1">
      <v-btn size="x-small" variant="tonal" class="mr-1" @click="selectAllStations(false)">
        {{ $t('tabularViewer.selectAll') }}
      </v-btn>
      <v-btn size="x-small" variant="tonal" class="mr-2" @click="selectAllStations(true)">
        {{ $t('tabularViewer.unselectAll') }}
      </v-btn>
      <v-btn v-for="sel in cfg.TabularViewer_CustomFiltersSelectors" :key="sel.name" size="x-small" variant="tonal"
        class="mr-1" @click="applyCustomSelector(sel)">
        {{ sel.name }}
      </v-btn>
      <span class="chip-group">
        <button v-for="pri in priorityChips" :key="'pri' + pri.id" class="alm-chip"
          :aria-pressed="!filterOut[pri.id]" @click="toggleFilterOut(pri.id)">
          {{ pri.id }}
          <span class="badge" :style="badgeStyle(pri.minNack)">{{ pri.nack }}</span>
          <span class="badge ack" :style="badgeStyle(pri.minAck)">{{ pri.ack }}</span>
        </button>
      </span>
      <span class="chip-group">
        <button v-for="st in stationChips" :key="'st' + st.id" class="alm-chip"
          :aria-pressed="!filterOut[st.id]" @click="toggleFilterOut(st.id)">
          {{ st.id }}
          <span class="badge" :style="badgeStyle(st.minNack)">{{ st.nack }}</span>
          <span class="badge ack" :style="badgeStyle(st.minAck)">{{ st.ack }}</span>
        </button>
      </span>
    </div>

    <v-alert v-if="incidentWarning" type="warning" density="compact" variant="tonal" class="mb-1">
      {{ incidentWarning }}
    </v-alert>
    <v-alert v-if="actionError" type="error" density="compact" variant="tonal" class="mb-1" closable
      @click:close="actionError = ''">{{ actionError }}</v-alert>

    <!-- Alarm list. In the Incidents mode: the alarms outside incidents and
         those of priority 0, above the cards -->
    <ResizableGrid viewer="alarms" v-if="!showCards || visibleRows.length" :headers="headers" :items="visibleRows"
      :no-data-text="failed ? $t('tabularViewer.serverFail') : $t('tabularViewer.noData')" density="compact"
      fixed-header :height="'100%'" :item-height="rowHeight" item-value="rowId" class="alarms-grid"
      :style="gridStyle" :row-props="rowProps" @click:row="onRowClick">
      <!-- Keep Vuetify's virtual measurements and click handling, but render
           native cells only for the columns the operator has selected. -->
      <template #item="{ item, itemRef, props: row }">
        <tr :ref="itemRef" class="v-data-table__tr v-data-table__tr--clickable"
          :style="row.style" @click="row.onClick">
          <td v-for="col in headers" :key="col.key" :class="col.cellProps?.class">
            <span v-if="col.key === 'descr'" class="d-block text-truncate" :title="item.descr"><b
                v-if="item.repeats">{{ $t('alarmsViewer.incidents.chattering') }} ×{{ item.repeats }}&ensp;</b>{{ item.descr }}</span>
            <span v-else-if="col.key === 'displayValue'" class="d-inline-block text-truncate"
              :title="String(item.displayValue)" style="max-width: 240px">{{ item.displayValue }}</span>
            <span v-else-if="col.key === 'text'" class="d-inline-block text-truncate"
              :title="item.text" style="max-width: 320px">{{ item.text }}</span>
            <span v-else-if="col.key === 'station'" class="d-inline-block text-truncate"
              :style="{ maxWidth: '100px', color: colorOfStation(item.station) }">{{ item.station }}</span>
            <span v-else-if="col.key === 'state'" :class="['state', item.active ? 'state-active' : 'state-normal']">
              {{ item.active ? activeLabel : normalLabel }}
            </span>
            <span v-else-if="col.key === 'priority'" class="qualif pill"
              :style="priorityPillStyle(item)">{{ item.priority }}{{ isRowAcked(item) ? '' : 'L' }}{{ extraOccurrences(item) }}</span>
            <template v-else>{{ item[col.key] }}</template>
          </td>
        </tr>
      </template>
    </ResizableGrid>

    <AlarmIncidentCards v-if="showCards" class="alarms-cards" :cards="split.cards" :throttled="throttled" :cfg="cfg"
      :row-height="rowHeight + 4" :can-ack="userHasRight('ackAlarms')" :busy="ackingCard" :format-time="formatTime"
      :color-of-priority="colorOfPriority" :color-of-station="colorOfStation" @ack="ackCard" @info="openInfo"
      @changed="pollNow" @error="actionError = $event" />

    <!-- Point Info + Command dialogs (shared component) -->
    <PointInfoDialog v-if="infoOpen" v-model="infoOpen" :point-key="infoKey" />

    <!-- Beep sounds -->
    <audio ref="criticalSound" src="/sounds/critical.wav"></audio>
    <audio ref="nonCriticalSound" src="/sounds/noncritical.wav"></audio>
  </v-container>
</template>

<script setup>
import ResizableGrid from './ResizableGrid.vue'
import ViewerToolbar from './ViewerToolbar.vue'
// Alarms Viewer: Normal shows unacknowledged or active alarms. Aggregated
// shows the latest of these per tag. Historical shows occurrences in a period.
// A click acknowledges one occurrence in Normal and the whole point in
// Aggregated. F8 acknowledges all realtime alarms. Incidents shows a card for
// each incident of the alarm-analytics service and the other alarms above.
// Shift/Alt click opens the point.
import { ref, shallowRef, defineAsyncComponent, reactive, computed, watch, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useTheme } from 'vuetify'
import { DarkColors, readable, priorityBadge } from '../lib/viewerColors'
import { loadViewersConfig, getViewersConfig } from '../lib/viewersConfig'
import * as opc from '../lib/opcClient'
import { onAccessDenied } from '../lib/opcClient'
import { OpcAcknowledge, BEEP_POINTKEY } from '../lib/opcCodes'
import {
  userHasRight,
  getUserSetting,
  setUserSetting,
  copyRowsToClipboard,
  getUserGroup1List,
  withKey,
  formatDateTime,
} from '../lib/viewerHelpers'

import { countSuppressed } from '../lib/suppression'
import { splitIncidents, ackAlarms } from '../lib/alarmIncidents'

const AlarmIncidentCards = defineAsyncComponent(() => import('./AlarmIncidentCards.vue'))
const PointInfoDialog = defineAsyncComponent(() => import('./PointInfoDialog.vue'))
const { t } = useI18n()
const activeLabel = computed(() => t('alarmsViewer.state.active'))
const normalLabel = computed(() => t('alarmsViewer.state.normal'))
const router = useRouter()
const route = router.currentRoute
const vuetifyTheme = useTheme()

// --- state -------------------------------------------------------------------
const cfg = shallowRef(getViewersConfig())
const rows = shallowRef([])
const group1List = shallowRef([])
const modes = computed(() => ['normal', 'incidents', 'aggregated', 'historical'].map((key) => ({
  title: t('alarmsViewer.modes.' + key),
  value: key === 'normal' ? 'realtime' : key,
})))
const mode = ref('realtime')
const isRealtime = computed(() => mode.value !== 'historical')
const unackedOnly = ref(false)
const fontScale = ref(13)
const filterOut = reactive({}) // station names and priorities (as strings) filtered out
const beepOn = ref(false)
const alarmBeep = ref(0)
const alarmBeepType = ref(0)
const lastUpdate = ref('')
const fanState = ref('(!)')
const failed = ref(false)
const suppressedCount = ref(0)
const histFrom = ref('')
const histTo = ref('')
const histText = ref('')
const histLoading = ref(false)
const histLimited = ref(false)

// Incidents mode
const incidents = shallowRef([])
const throttled = shallowRef(new Set())
const incidentsLimited = ref(false)
const incidentService = shallowRef(null)
const ackingCard = ref('')
const actionError = ref('')

const infoOpen = ref(false)
const infoKey = ref(0)
const criticalSound = ref(null)
const nonCriticalSound = ref(null)

let pollTimer = null
let beepTimer = null
let suppressedTimer = null
// set on unmount: async work still running then must not start timers again
let disposed = false
let lastSuccess = Date.now()
let requestId = 0

// --- columns -----------------------------------------------------------------
const nowrapCol = { cellProps: { class: 'nowrap-cell' }, headerProps: { class: 'nowrap-cell' } }
// Vuetify reads each column's value for every row before virtualization.
// Index raw timestamps and use the formatted keys only for cells and copy.
const allHeaders = computed(() => [
  { title: t('alarmsViewer.columns.time'), key: 'timeStr', value: 'timeTag', optional: true, ...nowrapCol },
  { title: t('tabularViewer.columns.pointNum'), key: 'pointKey', width: 70, optional: true },
  { title: t('tabularViewer.columns.id'), key: 'tag', width: 230, optional: true },
  { title: t('tabularViewer.columns.location'), key: 'station', width: 90, optional: true },
  {
    title: t('tabularViewer.columns.description'),
    key: 'descr',
    width: '100%',
    cellProps: { class: 'descr-cell' },
    headerProps: { class: 'descr-cell' },
  },
  { title: t('tabularViewer.dlg.value'), key: 'displayValue', ...nowrapCol },
  { title: t('alarmsViewer.columns.alarm'), key: 'text', optional: true, ...nowrapCol },
  { title: t('alarmsViewer.columns.state'), key: 'state', optional: true, ...nowrapCol },
  { title: t('alarmsViewer.columns.priority'), key: 'priority', ...nowrapCol },
  { title: t('alarmsViewer.columns.normalTime'), key: 'normalTimeStr', value: 'timeTagNormal', optional: true, ...nowrapCol },
  { title: t('alarmsViewer.columns.ackTime'), key: 'ackTimeStr', value: 'timeTagAck', optional: true, ...nowrapCol },
  { title: t('alarmsViewer.columns.ackUser'), key: 'ackUser', optional: true, ...nowrapCol },
  { title: t('tabularViewer.columns.sourceTime'), key: 'sourceTimeStr', value: 'timeTagAtSource', optional: true, ...nowrapCol },
].map((header) => ({ ...header, sortable: false })))
const optionalColumns = computed(() => allHeaders.value.filter((header) => header.optional))
const realtimeColumns = ['timeStr', 'station', 'text', 'state']
const historicalColumns = [...realtimeColumns, 'normalTimeStr', 'ackTimeStr', 'ackUser']
const selectedColumns = ref(null)
const visibleColumns = computed(() =>
  selectedColumns.value ?? (isRealtime.value ? realtimeColumns : historicalColumns)
)
const headers = computed(() =>
  allHeaders.value.filter((header) => !header.optional || visibleColumns.value.includes(header.key))
)

function toggleColumn(key) {
  const columns = visibleColumns.value
  selectedColumns.value = columns.includes(key) ? columns.filter((column) => column !== key) : [...columns, key]
}

// --- client-side filters -----------------------------------------------------
const aggregateKey = (row) => row.tag || (row.pointKey ?? row.rowId)

// Aggregated: the newest row per tag and the number of loaded occurrences
// per tag (shown as +N after the priority, as in the Events Viewer)
const aggregation = computed(() => {
  if (mode.value !== 'aggregated') return null
  // The realtime feed is already sorted newest first by timeTag and _id.
  const counts = new Map()
  const newest = []
  for (const row of rows.value) {
    const key = aggregateKey(row)
    const n = counts.get(key)
    if (n === undefined) newest.push(row)
    counts.set(key, (n ?? 0) + 1)
  }
  return { rows: newest, counts }
})

const modeRows = computed(() => aggregation.value?.rows ?? rows.value)

function extraOccurrences(row) {
  const n = aggregation.value?.counts.get(aggregateKey(row)) ?? 1
  return n > 1 ? '+' + (n - 1) : ''
}

const unackedPoints = computed(() => {
  const points = new Set()
  for (const row of rows.value) if (!row.acked) points.add(row.pointKey)
  return points
})

function isRowAcked(row) {
  return mode.value === 'aggregated' ? !unackedPoints.value.has(row.pointKey) : row.acked
}

const excluded = computed(() => new Set(Object.keys(filterOut).filter((id) => filterOut[id])))
// Without the service the incidents are not kept: plain list
const showCards = computed(() => mode.value === 'incidents' && incidentService.value?.running === true)
const incidentWarning = computed(() => {
  const s = incidentService.value
  if (mode.value !== 'incidents' || !s) return ''
  if (!s.running) return t('alarmsViewer.incidents.' + (s.installed ? 'stopped' : 'missing'))
  return s.incidentsError || ''
})
const split = computed(() => {
  if (!showCards.value) return null
  const skip = excluded.value
  const onlyUnacked = unackedOnly.value
  return splitIncidents(rows.value, incidents.value, throttled.value, (r) =>
    !skip.has(r.station) && !skip.has(String(r.priority)) && (!onlyUnacked || !r.acked), incidentsLimited.value)
})
const shownCount = computed(() => split.value
  ? split.value.cards.reduce((n, c) => n + c.shown - c.critical, 0) +
    split.value.rows.reduce((n, r) => n + (r.repeats || 1), 0)
  : visibleRows.value.length)
const visibleRows = computed(() => {
  if (split.value) return split.value.rows
  const skip = excluded.value
  const onlyUnacked = isRealtime.value && unackedOnly.value
  if (!skip.size && !onlyUnacked) return modeRows.value
  return modeRows.value.filter((r) =>
    !skip.has(r.station) && !skip.has(String(r.priority)) && (!onlyUnacked || !isRowAcked(r))
  )
})

// counts of unacknowledged / acknowledged alarms per priority and station
const alarmInfo = computed(() => {
  const info = Object.create(null)
  const ensure = (id, isStation) => {
    if (!info[id]) info[id] = { ack: 0, nack: 0, minAck: 10, minNack: 10, isStation }
    return info[id]
  }
  for (const r of modeRows.value) {
    const acked = isRowAcked(r)
    for (const e of [ensure(String(r.priority), false), ensure(r.station, true)]) {
      if (acked) {
        e.ack++
        e.minAck = Math.min(e.minAck, r.priority)
      } else {
        e.nack++
        e.minNack = Math.min(e.minNack, r.priority)
      }
    }
  }
  return info
})
const chipsOf = (isStation) =>
  Object.keys(alarmInfo.value)
    .filter((k) => alarmInfo.value[k].isStation === isStation)
    .sort()
    .map((k) => ({ id: k, ...alarmInfo.value[k] }))
const stationChips = computed(() => chipsOf(true))
const priorityChips = computed(() => chipsOf(false))

// --- styling -----------------------------------------------------------------
const isDark = computed(() => vuetifyTheme.global.current.value.dark)

function colorOfPriority(pri) {
  const arr = cfg.value.ColorOfPriority
  const i = isNaN(pri) ? arr.length - 1 : pri
  return arr[Math.max(0, Math.min(i, arr.length - 1))]
}
function badgeStyle(pri) {
  const c = colorOfPriority(pri)
  return { backgroundColor: c, borderColor: c }
}
const stationIndex = computed(() => {
  const m = {}
  ;[...group1List.value].sort().forEach((s, i) => (m[s] = i))
  return m
})
function colorOfStation(station) {
  const arr = cfg.value.ColorOfSubstation
  return readable(arr[(stationIndex.value[station] || 0) % arr.length], isDark.value)
}

function rowProps({ item }) {
  let color
  if (isRowAcked(item)) color = isDark.value ? DarkColors.ack : cfg.value.TabularViewer_AckTxtColor
  else if (item.priority === 0) color = readable(colorOfPriority(0), isDark.value)
  else color = isDark.value ? DarkColors.alarm : cfg.value.TabularViewer_AlmTxtColor
  return {
    style: {
      color,
      fontWeight: item.priority === 0 ? 'bold' : 'normal',
      cursor: 'pointer',
    },
  }
}
function priorityPillStyle(item) {
  return priorityBadge(colorOfPriority(item.priority), !isRowAcked(item), isDark.value)
}

const rowHeight = computed(() => Math.round(fontScale.value + 5))
// the grid takes at most 45% of the page when there are cards under it
const gridStyle = computed(() => ({
  '--row-height': rowHeight.value + 'px',
  ...(showCards.value && split.value.cards.length
    ? { flex: `0 0 min(45%, ${(visibleRows.value.length + 1) * rowHeight.value + 14}px)` }
    : {}),
}))
const formatTime = (v) =>
  formatDateTime(v, cfg.value.TabularViewer_LocaleDateTime, cfg.value.TabularViewer_LocaleDateTimeOptions)
const rootStyle = computed(() => ({
  '--alm-font-size': fontScale.value + 'px',
  '--row-height': rowHeight.value + 'px',
  fontFamily: cfg.value.TabularViewer_Font,
}))

// --- realtime feed -----------------------------------------------------------
// Compare the complete grid snapshot, including optional columns and hidden
// occurrences that affect aggregated acknowledgements. An ID can stay the
// same when an alarm returns to normal or another operator acknowledges it.
function sameAlarm(a, b) {
  return a.rowId === b.rowId && a.pointKey === b.pointKey && a.tag === b.tag &&
    a.station === b.station && a.descr === b.descr && a.displayValue === b.displayValue &&
    a.text === b.text && a.active === b.active && a.priority === b.priority &&
    a.acked === b.acked && a.ackUser === b.ackUser && a.timeTag === b.timeTag &&
    a.timeTagAtSource === b.timeTagAtSource && a.timeTagAck === b.timeTagAck &&
    a.timeTagNormal === b.timeTagNormal && a.incidentId === b.incidentId && a.kind === b.kind
}

async function pollTick() {
  if (disposed || !isRealtime.value) return
  const id = ++requestId
  fanState.value = '.'
  try {
    const withIncidents = mode.value === 'incidents'
    const r = withIncidents
      ? await opc.readAlarmIncidents(cfg.value)
      : await opc.readAlarms({ mode: 'realtime' }, cfg.value)
    if (disposed || id !== requestId) return
    if (withIncidents) {
      incidents.value = r.incidents
      throttled.value = new Set(r.throttled)
      incidentsLimited.value = r.limited
      incidentService.value = r.service
    }
    const prev = rows.value
    if (prev.length !== r.alarms.length || !r.alarms.every((row, i) => sameAlarm(row, prev[i])))
      rows.value = r.alarms
    lastSuccess = Date.now()
    failed.value = false
    lastUpdate.value = new Date().toLocaleTimeString()
    await pollBeepStatus(id)
  } catch (e) {
    if (disposed || id !== requestId) return
    fanState.value = 'E'
  }
  if (disposed || id !== requestId) return
  // failsafe: blank list if the server stalled
  if (Date.now() - lastSuccess > 15000) {
    rows.value = []
    incidentService.value = null // no cards: the grid tells the failure
    failed.value = true
  }
  clearTimeout(pollTimer) // ack-all may have scheduled a poll while this one ran
  pollTimer = setTimeout(pollTick, (cfg.value.TabularViewer_RefreshTime * 1000) / 1.5)
}

async function pollBeepStatus(id) {
  const pts = await opc.readPoints([BEEP_POINTKEY], true, cfg.value)
  if (disposed || id !== requestId) return
  const beep = pts.find((p) => p.key === BEEP_POINTKEY)
  if (!beep) return
  alarmBeepType.value = beep.beepType || 0
  let on = beep.valueRaw ? 1 : 0
  if (on && Array.isArray(beep.beepGroup1List)) {
    const mine = getUserGroup1List()
    if (mine.length > 0 && beep.beepGroup1List.filter((v) => mine.includes(v)).length === 0) on = 0
  }
  alarmBeep.value = on
}

// --- historical query --------------------------------------------------------
// datetime-local input value (local time) of a date
function toInputValue(d) {
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}
function setDefaultPeriod() {
  const now = new Date()
  histTo.value = toInputValue(now)
  histFrom.value = toInputValue(new Date(now.getTime() - 24 * 3600 * 1000))
}
async function histSearch() {
  const begin = new Date(histFrom.value)
  const end = new Date(histTo.value)
  if (isNaN(begin.getTime()) || isNaN(end.getTime())) return
  const id = ++requestId
  histLoading.value = true
  fanState.value = '.'
  try {
    const r = await opc.readAlarms(
      {
        mode: 'historical',
        timeBegin: begin,
        timeEnd: end,
        text: (histText.value || '').trim(),
        limit: cfg.value.EventsViewer_MaxHistoricalEvents || 10000,
      },
      cfg.value,
      60000
    )
    if (disposed || id !== requestId) return
    rows.value = r.alarms
    histLimited.value = r.limited
    failed.value = false
    lastUpdate.value = ''
  } catch (e) {
    if (disposed || id !== requestId) return
    fanState.value = 'E'
    failed.value = true
  } finally {
    if (!disposed && id === requestId) histLoading.value = false
  }
}

function onModeChange(nextMode) {
  const wasRealtime = isRealtime.value
  mode.value = nextMode
  actionError.value = ''
  if (wasRealtime === isRealtime.value) {
    // the rows of the other realtime modes do not tell their incident
    if (nextMode === 'incidents') pollNow()
    return
  }
  requestId++
  rows.value = []
  failed.value = false
  histLoading.value = false
  histLimited.value = false
  lastUpdate.value = ''
  clearTimeout(pollTimer)
  if (isRealtime.value) {
    pollTimer = setTimeout(pollTick, 50)
  } else {
    if (!histFrom.value || !histTo.value) setDefaultPeriod()
  }
  setBeforeUnload(isRealtime.value)
}

// --- row interactions --------------------------------------------------------
function pollNow() {
  requestId++
  clearTimeout(pollTimer)
  pollTick()
}
function openInfo(pointKey) {
  infoKey.value = pointKey
  infoOpen.value = true
}
// Acknowledges the alarms that were on the screen, and silences the beep as
// the other acknowledgements do. Those that arrived meanwhile stay.
async function ackShown(ids, incidentId = '') {
  ackingCard.value = incidentId
  actionError.value = ''
  try {
    await ackAlarms(ids, incidentId)
    silenceBeep()
  } catch (e) {
    actionError.value = e.message
  } finally {
    ackingCard.value = ''
  }
  if (!disposed && isRealtime.value) pollNow()
}
const ackCard = (card) => ackShown(card.ackIds, card._id)
function onRowClick(event, { item }) {
  const forceInfo = event.altKey || event.shiftKey || mode.value === 'historical'
  const acked = isRowAcked(item)
  if (!forceInfo && !acked && item.repeats && userHasRight('ackAlarms')) {
    ackShown(item.ids)
    return
  }
  if (!forceInfo && !acked && userHasRight('ackAlarms')) {
    const aggregated = mode.value === 'aggregated'
    opc.writeAck({
      pointId: item.pointKey,
      alarmId: aggregated ? undefined : item._id,
      action: OpcAcknowledge.AckOneAlarm | OpcAcknowledge.SilenceBeep,
    })
    if (aggregated) {
      for (const r of rows.value) if (r.pointKey === item.pointKey) r.acked = true
    } else {
      item.acked = true
    }
    // Publish a new shallow array without spreading rows (which would
    // evaluate all of the lazy timestamp fields).
    rows.value = rows.value.slice()
    return
  }
  if (forceInfo || acked) {
    openInfo(item.pointKey)
  }
}
function ackAll() {
  opc.writeAck({ pointId: 0, action: OpcAcknowledge.AckAllAlarms | OpcAcknowledge.SilenceBeep })
  for (const row of rows.value) row.acked = true
  rows.value = rows.value.slice()
  clearTimeout(pollTimer)
  pollTimer = setTimeout(pollTick, 1500)
}
function silenceBeep() {
  opc.writeAck({ pointId: 0, action: OpcAcknowledge.SilenceBeep })
  alarmBeep.value = 0
}
function toggleBeep() {
  beepOn.value = !beepOn.value
  if (beepOn.value && nonCriticalSound.value) nonCriticalSound.value.play().catch(() => {})
}

// --- filter chips (saved per user, shared with the former viewer: almFilter) --
function toggleFilterOut(id) {
  filterOut[id] = !filterOut[id]
  persistFilters()
}
function selectAllStations(filterIt) {
  stationChips.value.forEach((s) => (filterOut[s.id] = filterIt))
  persistFilters()
}
function applyCustomSelector(sel) {
  stationChips.value.forEach((s) => (filterOut[s.id] = !sel.group1List.includes(s.id)))
  persistFilters()
}
function persistFilters() {
  setUserSetting('almFilter', JSON.stringify(filterOut))
}
function loadFilters() {
  try {
    const f = JSON.parse(getUserSetting('almFilter') || 'null')
    if (f && typeof f === 'object')
      for (const [k, v] of Object.entries(f)) if (typeof v === 'boolean') filterOut[k] = v
  } catch (e) {
    /* ignore */
  }
}

// --- per-user settings: mode, visible columns, historical filter -------------
const PREFS_KEY = 'alm_settings'
const prefsReady = ref(false)
function savePrefs() {
  if (!prefsReady.value) return
  setUserSetting(
    PREFS_KEY,
    JSON.stringify({
      mode: mode.value,
      visibleColumns: selectedColumns.value,
      unackedOnly: unackedOnly.value,
      histText: histText.value || '',
    })
  )
}
watch([mode, selectedColumns, unackedOnly, histText], savePrefs)
function loadPrefs() {
  try {
    const p = JSON.parse(getUserSetting(PREFS_KEY) || 'null')
    if (!p || typeof p !== 'object') return
    if (['realtime', 'incidents', 'aggregated', 'historical'].includes(p.mode)) mode.value = p.mode
    if (Array.isArray(p.visibleColumns)) {
      selectedColumns.value = optionalColumns.value.map(({ key }) => key).filter((key) => p.visibleColumns.includes(key))
    } else if (p.showKeyCols === true) {
      selectedColumns.value = optionalColumns.value.map(({ key }) => key)
    }
    if (typeof p.unackedOnly === 'boolean') unackedOnly.value = p.unackedOnly
    if (typeof p.histText === 'string') histText.value = p.histText.slice(0, 200)
  } catch (e) {
    /* ignore */
  }
}

function fontInc(dir) {
  const v = fontScale.value + dir
  if (v >= 10 && v <= 30) {
    fontScale.value = v
    setUserSetting('tab_fontsize', v)
  }
}
function copyGrid() {
  copyRowsToClipboard(headers.value, visibleRows.value)
}

// --- keyboard ----------------------------------------------------------------
function onKeydown(e) {
  const tag = (e.target && e.target.tagName) || ''
  const inInput = tag === 'INPUT' || tag === 'TEXTAREA'
  if (e.key === 'F8' && isRealtime.value) {
    ackAll()
    e.preventDefault()
  } else if (e.key === 'F9') {
    silenceBeep()
    e.preventDefault()
  } else if (e.key === 'Escape') {
    infoOpen.value = false
  } else if (!inInput && (e.key === '+' || e.key === 'Add')) {
    fontInc(1)
  } else if (!inInput && (e.key === '-' || e.key === 'Subtract')) {
    fontInc(-1)
  }
}

function beforeUnloadGuard(e) {
  e.preventDefault()
  e.returnValue = ''
}
function setBeforeUnload(on) {
  window.removeEventListener('beforeunload', beforeUnloadGuard)
  if (on) window.addEventListener('beforeunload', beforeUnloadGuard)
}

// --- lifecycle ---------------------------------------------------------------
async function pollSuppressed() {
  const n = await countSuppressed()
  if (n !== null) suppressedCount.value = n // unknown: keep the last one
}

onMounted(async () => {
  onAccessDenied(() => router.push('/login'))
  const [config, stations] = await Promise.all([loadViewersConfig(), opc.getGroup1List()])
  if (disposed) return
  cfg.value = config
  {
    const fs = parseInt(getUserSetting('tab_fontsize'))
    if (!isNaN(fs) && fs >= 10 && fs <= 30) fontScale.value = fs
  }
  group1List.value = stations.filter((s) => s !== '')
  loadFilters()
  loadPrefs()
  if (route.value.query.mode === 'historical') mode.value = 'historical'
  setDefaultPeriod()
  prefsReady.value = true
  window.addEventListener('keydown', onKeydown)
  setBeforeUnload(isRealtime.value)
  if (isRealtime.value) pollTick()
  else histSearch()
  pollSuppressed()
  suppressedTimer = setInterval(pollSuppressed, 30000)
})

watch([beepOn, alarmBeep, isRealtime], () => {
  clearInterval(beepTimer)
  if (disposed || !beepOn.value || !alarmBeep.value || !isRealtime.value) return
  beepTimer = setInterval(() => {
    if (beepOn.value && alarmBeep.value && isRealtime.value) {
      const el = alarmBeepType.value === 2 ? criticalSound.value : nonCriticalSound.value
      if (el) el.play().catch(() => {})
    }
  }, 1500)
})

onUnmounted(() => {
  disposed = true
  clearTimeout(pollTimer)
  clearInterval(beepTimer)
  clearInterval(suppressedTimer)
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('beforeunload', beforeUnloadGuard)
})
</script>

<style scoped src="../styles/alarmFilters.css"></style>
<style scoped>
.alarms-root {
  height: 100vh;
  display: flex;
  flex-direction: column;
  font-size: var(--alm-font-size, 13px);
  user-select: none;
}
.suppressed-link {
  color: inherit;
  white-space: nowrap;
}
.alarms-root > :not(.alarms-grid) {
  flex: 0 0 auto;
}
.alarms-grid {
  flex: 1 1 0;
  min-height: 0;
  font-size: var(--alm-font-size, 13px);
}
.alarms-cards {
  flex: 1 1 0 !important;
  min-height: 0;
}
.alarms-grid :deep(td) {
  padding: 0 4px !important;
  line-height: 1;
  height: var(--row-height) !important;
}
/* the virtual scroller's spacer rows size themselves */
.alarms-grid :deep(tbody td[colspan][style]) {
  height: 0 !important;
  padding: 0 !important;
}
.alarms-grid :deep(th) {
  padding: 0 4px !important;
  height: var(--row-height) !important;
}
.alarms-grid :deep(td.descr-cell) {
  max-width: 0;
  overflow: hidden;
}
.alarms-grid :deep(th.descr-cell) {
  min-width: 120px;
}
.alarms-grid :deep(td.nowrap-cell),
.alarms-grid :deep(th.nowrap-cell),
.alarms-grid :deep(th.nowrap-cell .v-data-table-header__content) {
  white-space: nowrap;
}
.alarms-grid :deep(tr:nth-child(even) td) {
  background-color: rgba(128, 128, 128, 0.05) !important;
}
.fan {
  font-family: courier, monospace;
  font-weight: bold;
}
.qualif {
  font-size: smaller;
}
.pill {
  border-radius: 10px;
  padding: 0 6px;
  font-weight: bold;
}
.state {
  font-size: smaller;
  text-transform: uppercase;
}
.state-active {
  font-weight: bold;
}
</style>
