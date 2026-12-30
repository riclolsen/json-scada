<template>
  <v-container fluid class="pa-1 tabular-root" :style="rootStyle">
    <!-- Toolbar -->
    <ViewerToolbar :more-below="isAlarmsViewer ? 620 : 1100" class="mb-1"
      :tools-active="!isAlarmsViewer && (showOnlyCommandable || showOnlyAbnormal)">
      <template v-if="!isAlarmsViewer">
        <v-select :label="$t('tabularViewer.station')" v-model="filterStation" :items="group1List" density="compact" variant="outlined" hide-details
          class="mr-2" style="max-width: 200px" @update:model-value="onStationChange"></v-select>
        <v-select :label="$t('tabularViewer.bay')" v-model="filterBay" :items="bayList" density="compact" variant="outlined" hide-details class="mr-2"
          style="max-width: 200px" @update:model-value="onFilterChange"></v-select>
      </template>

      <v-btn v-if="isAlarmsViewer" size="small" variant="tonal" color="warning" class="mr-2"
        :disabled="!userHasRight('ackAlarms')" @click="ackAll">
        {{ $t('tabularViewer.ackAll') }} (F8)
      </v-btn>
      <v-btn v-if="alarmBeep && isAlarmsViewer" icon size="small" variant="text" color="error"
        :title="withKey($t('tabularViewer.silenceBeep'), 'F9')" @click="silenceBeep">
        <v-icon>mdi-bell-off</v-icon>
      </v-btn>
      <template #tools>
        <template v-if="!isAlarmsViewer">
          <v-checkbox v-model="showOnlyCommandable" :label="$t('tabularViewer.showCommandable')" :title="withKey($t('tabularViewer.showCommandable'), '1')" density="compact"
            hide-details class="mr-2"></v-checkbox>
          <v-checkbox v-model="showOnlyAbnormal" :label="$t('tabularViewer.showAbnormal')" :title="withKey($t('tabularViewer.showAbnormal'), '2')" density="compact" hide-details
            class="mr-2"></v-checkbox>
        </template>
        <v-btn icon size="small" variant="text" :title="$t('tabularViewer.toggleKeyCols')"
          @click="showKeyCols = !showKeyCols">
          <v-icon>mdi-key</v-icon>
        </v-btn>
        <v-btn icon size="small" variant="text" :title="withKey($t('tabularViewer.fontUp'), '+')" @click="fontInc(1)">
          <v-icon>mdi-format-font-size-increase</v-icon>
        </v-btn>
        <v-btn icon size="small" variant="text" :title="withKey($t('tabularViewer.fontDown'), '-')" @click="fontInc(-1)">
          <v-icon>mdi-format-font-size-decrease</v-icon>
        </v-btn>
        <v-btn icon size="small" variant="text" :title="$t('tabularViewer.copy')" @click="copyGrid">
          <v-icon>mdi-content-copy</v-icon>
        </v-btn>
        <v-btn v-if="isAlarmsViewer" icon size="small" variant="text" :title="$t('tabularViewer.beep')"
          @click="toggleBeep">
          <v-icon>{{ beepOn ? 'mdi-volume-high' : 'mdi-volume-off' }}</v-icon>
        </v-btn>
      </template>
      <template #status>
        <v-spacer></v-spacer>
        <v-checkbox v-model="blockUpdates" :label="$t('tabularViewer.blockUpdates')" density="compact" hide-details
          class="mr-2"></v-checkbox>
        <span class="text-body-small mr-2">
          <b>{{ visibleRows.length }}</b> / {{ rows.length }} — {{ lastUpdate }}
        </span>
        <span class="text-body-small fan">{{ fanState }}</span>
      </template>
    </ViewerToolbar>

    <!-- Alarms-viewer filter chips -->
    <div v-if="isAlarmsViewer" class="chips-bar mb-1">
      <v-btn size="x-small" variant="tonal" class="mr-1" @click="selectAllStations(true)">
        {{ $t('tabularViewer.selectAll') }}
      </v-btn>
      <v-btn size="x-small" variant="tonal" class="mr-2" @click="selectAllStations(false)">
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
          <span class="badge"
            :style="{ backgroundColor: colorOfPriority(pri.minNack), borderColor: colorOfPriority(pri.minNack) }">{{
              pri.nack }}</span>
          <span class="badge ack"
            :style="{ backgroundColor: colorOfPriority(pri.minAck), borderColor: colorOfPriority(pri.minAck) }">{{
              pri.ack
            }}</span>
        </button>
      </span>
      <span class="chip-group">
        <button v-for="st in stationChips" :key="'st' + st.id" class="alm-chip"
          :aria-pressed="!filterOut[st.id]" @click="toggleFilterOut(st.id)">
          {{ st.id }}
          <span class="badge"
            :style="{ backgroundColor: colorOfPriority(st.minNack), borderColor: colorOfPriority(st.minNack) }">{{
              st.nack
            }}</span>
          <span class="badge ack"
            :style="{ backgroundColor: colorOfPriority(st.minAck), borderColor: colorOfPriority(st.minAck) }">{{ st.ack
            }}</span>
        </button>
      </span>
    </div>

    <!-- Data grid -->
    <ResizableGrid viewer="tabular" :headers="headers" :items="tableRows"
      :no-data-text="failed ? $t('tabularViewer.serverFail') : $t('tabularViewer.noData')" density="compact"
      fixed-header :height="'100%'" :item-height="rowHeight" item-value="key" class="tabular-grid"
      :style="{ '--row-height': rowHeight + 'px' }" :row-props="rowProps" @click:row="onRowClick">
      <!-- Keep the virtual scroller's row measurements and click handling. -->
      <template #item="{ item: tableRow, itemRef, props: row }">
        <tr v-for="item in [currentRow(tableRow)]" :key="item.key" :ref="itemRef" class="v-data-table__tr v-data-table__tr--clickable"
          :style="row.style" @click="row.onClick">
          <template v-if="showKeyCols">
            <td>{{ item.key }}</td>
            <td>{{ item.tag }}</td>
          </template>
          <td><span class="station d-inline-block text-truncate"
            :style="isAlarmsViewer ? { color: colorOfStation(item.station) } : undefined">{{ item.station }}</span></td>
          <td class="descr-cell"><span class="d-block text-truncate" :title="item.descr">{{ item.descr }}</span></td>
          <td><span class="reading d-inline-block text-truncate" :title="item.valueStr"
            :class="{ analog: item.flags & Flags.ANALOG }">{{ item.valueStr }}</span></td>
          <td class="nowrap-cell"><span :class="['qualif', qualifPillClass(item)]"
            :style="qualifPillStyle(item)">{{ item.qualifier }}</span></td>
          <td class="nowrap-cell">{{ alarmTime(item) }}</td>
          <td class="nowrap-cell">{{ fieldTime(item) }}</td>
        </tr>
      </template>
    </ResizableGrid>

    <!-- Point Info + Command dialogs (shared component) -->
    <PointInfoDialog v-if="infoOpen" v-model="infoOpen" :point-key="infoKey" />

    <!-- Beep sounds -->
    <audio v-if="isAlarmsViewer" ref="criticalSound" src="/sounds/critical.wav"></audio>
    <audio v-if="isAlarmsViewer" ref="nonCriticalSound" src="/sounds/noncritical.wav"></audio>
  </v-container>
</template>

<script setup>
import ResizableGrid from './ResizableGrid.vue'
import ViewerToolbar from './ViewerToolbar.vue'
import { ref, shallowRef, defineAsyncComponent, reactive, computed, watch, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useTheme } from 'vuetify'
import { DarkColors, readable, priorityBadge } from '../lib/viewerColors'
import { useRouter } from 'vue-router'
import { loadViewersConfig, getViewersConfig } from '../lib/viewersConfig'
import * as opc from '../lib/opcClient'
import { gridStream } from '../lib/gridStream'
import { onAccessDenied } from '../lib/opcClient'
import {
  OpcAcknowledge,
  Flags,
  BEEP_POINTKEY,
} from '../lib/opcCodes'
import {
  userHasRight,
  getUserSetting,
  setUserSetting,
  copyRowsToClipboard,
  getUserGroup1List,
  formatDateTime,
  formatAlarmTime,
  withKey,
} from '../lib/viewerHelpers'

const PointInfoDialog = defineAsyncComponent(() => import('./PointInfoDialog.vue'))

const props = defineProps({
  mode: { type: String, default: '' },
})

const { t } = useI18n()
const vuetifyTheme = useTheme()
const isDark = computed(() => vuetifyTheme.global.current.value.dark)
const router = useRouter()
const route = router.currentRoute
const pageRecord = route.value.matched.at(-1)

const isAlarmsViewer = computed(
  () => props.mode === 'ALARMS_VIEWER' || route.value.query.mode === 'ALARMS_VIEWER'
)

// --- config & state ----------------------------------------------------------
const cfg = shallowRef(getViewersConfig())
const rows = shallowRef([])
const group1List = shallowRef([''])
const bayList = shallowRef([''])
const filterStation = ref('')
const filterBay = ref('')
const showOnlyCommandable = ref(false)
const showOnlyAbnormal = ref(false)
const blockUpdates = ref(false)
const filterOut = reactive({})
const beepOn = ref(false)
const alarmBeep = ref(0)
const alarmBeepType = ref(0)
const lastUpdate = ref('')
const fanState = ref('(!)')
const fontScale = ref(13)
const showKeyCols = ref(false)
const failed = ref(false)

const criticalSound = ref(null)
const nonCriticalSound = ref(null)

let pollTimer = null
let beepTimer = null
// set on unmount: async work still running then must not start timers again
let disposed = false
let lastSuccess = Date.now()

// point info/command dialog (shared component)
const infoOpen = ref(false)
const infoKey = ref(0)

// --- headers -----------------------------------------------------------------
// shared bits for columns that must show their full text on a single line
const nowrapCol = {
  cellProps: { class: 'nowrap-cell' },
  headerProps: { class: 'nowrap-cell' },
}

const headers = computed(() => {
  const h = []
  if (showKeyCols.value) {
    h.push({ title: t('tabularViewer.columns.pointNum'), key: 'key', width: 70, sortable: false })
    h.push({ title: t('tabularViewer.columns.id'), key: 'tag', width: 230, sortable: false })
  }
  h.push({ title: t('tabularViewer.columns.location'), key: 'station', width: 90, sortable: false })
  // description absorbs the remaining width (max-width:0 on the cell keeps the text truncating)
  h.push({
    title: t('tabularViewer.columns.description'),
    key: 'descr',
    width: '100%',
    sortable: false,
    cellProps: { class: 'descr-cell' },
    headerProps: { class: 'descr-cell' },
  })
  h.push({ title: t('tabularViewer.columns.value'), key: 'value', width: 180, sortable: false })
  // qualifier and the two timestamps size themselves to their content (no fixed
  // width, never wrap) - locale formats vary a lot in length
  h.push({ title: t('tabularViewer.columns.qualifier'), key: 'qualifier', sortable: false, ...nowrapCol })
  h.push({ title: t('tabularViewer.columns.alarmTime'), key: 'alarmTime', value: 'timeTagAlarm', sortable: false, ...nowrapCol })
  h.push({ title: t('tabularViewer.columns.sourceTime'), key: 'fieldTime', value: 'sourceTimestamp', sortable: false, ...nowrapCol })
  return h
})

// --- visible rows (client-side filters) --------------------------------------
const excluded = computed(() => new Set(Object.keys(filterOut).filter((id) => filterOut[id])))
const visibleRows = computed(() => {
  const skip = isAlarmsViewer.value ? excluded.value : null
  const commands = showOnlyCommandable.value
  const abnormal = showOnlyAbnormal.value
  if (!skip?.size && !commands && !abnormal) return rows.value
  return rows.value.filter((r) => {
    if (skip && (skip.has(r.station) || skip.has(String(r.priority)))) return false
    if (commands && !r.commandKey) return false
    if (abnormal && !(r.flags & (Flags.ABNORMAL | Flags.ALARMED))) return false
    return true
  })
})

// Vuetify indexes every row again when its items change. Give it new items only
// when the points or their order change; the cells read the current rows.
const tableRows = computed((old) => {
  const list = visibleRows.value
  return old?.length === list.length && list.every((r, i) => r.key === old[i].key) ? old : list
})
const currentRows = computed(() => new Map(visibleRows.value.map((r) => [r.key, r])))
const currentRow = (item) => currentRows.value.get(item.key) || item

// Vuetify indexes the raw timestamps. Format only visible or copied cells,
// keeping the distinct alarm and field time rules (including milliseconds).
const timeOptions = computed(() => {
  const options = cfg.value.TabularViewer_LocaleDateTimeOptions
  return options && Object.keys(options).length ? options : undefined
})
function timeColumn(key, format) {
  const cache = new WeakMap()
  return (row) => {
    if (!cache.has(row))
      cache.set(row, format(row[key], cfg.value.TabularViewer_LocaleDateTime, timeOptions.value))
    return cache.get(row)
  }
}
const alarmTime = timeColumn('timeTagAlarm', formatAlarmTime)
const fieldTime = timeColumn('sourceTimestamp', formatDateTime)

// --- row & cell styling ------------------------------------------------------
function brighten(color) {
  // Lighten an rgb()/named color toward white.
  const ctx = document.createElement('canvas').getContext('2d')
  ctx.fillStyle = color
  const hex = ctx.fillStyle // normalized to #rrggbb
  const r = parseInt(hex.slice(1, 3), 16)
  const g = parseInt(hex.slice(3, 5), 16)
  const b = parseInt(hex.slice(5, 7), 16)
  const mix = (c) => Math.round(c + (255 - c) * 0.45)
  return `rgb(${mix(r)},${mix(g)},${mix(b)})`
}

const textColors = computed(() => {
  const dark = isDark.value
  const c = cfg.value
  const ack = dark ? DarkColors.ack : c.TabularViewer_AckTxtColor
  return {
    ack,
    inhibited: readable(brighten(ack), dark),
    alarm: dark ? DarkColors.alarm : c.TabularViewer_AlmTxtColor,
    critical: readable(c.ColorOfPriority[0], dark),
    fail: dark ? DarkColors.fail : c.TabularViewer_FailTxtColor,
  }
})

function rowProps({ item }) {
  const q = currentRow(item).qualifier
  const pri = parseInt(q.charAt(0))
  const colors = textColors.value
  let color
  const acked = q.indexOf('L') === -1
  if (acked) {
    color = q.indexOf('I') !== -1 ? colors.inhibited : colors.ack
  } else {
    color = pri === 0 ? colors.critical : colors.alarm
  }
  if (q.indexOf('F') !== -1) color = colors.fail
  return {
    style: {
      color,
      fontWeight: pri === 0 ? 'bold' : 'normal',
      cursor: 'pointer',
    },
  }
}

function qualifPillClass(item) {
  const q = item.qualifier
  return q.indexOf('L') !== -1 || q.indexOf('P') !== -1 ? 'pill' : ''
}
function qualifPillStyle(item) {
  const q = item.qualifier
  const pri = parseInt(q.charAt(0))
  if (q.indexOf('L') !== -1 || q.indexOf('P') !== -1) {
    return {
      ...priorityBadge(colorOfPriority(pri), q.indexOf('L') !== -1, isDark.value),
      borderRadius: '10px',
      textAlign: 'center',
      padding: '0 6px',
    }
  }
  return {}
}

function colorOfPriority(pri) {
  const arr = cfg.value.ColorOfPriority
  const i = isNaN(pri) ? arr.length - 1 : pri
  return arr[Math.min(i, arr.length - 1)]
}
const stationIndex = computed(() => {
  const m = {}
    ;[...group1List.value].sort().forEach((s, i) => (m[s] = i))
  return m
})
function colorOfStation(station) {
  const arr = cfg.value.ColorOfSubstation
  const idx = stationIndex.value[station] || 0
  return readable(arr[idx % arr.length], isDark.value)
}

const rowHeight = computed(() => Math.round(fontScale.value + 5))

const rootStyle = computed(() => ({
  '--tab-font-size': fontScale.value + 'px',
  '--row-height': rowHeight.value + 'px',
  fontFamily: cfg.value.TabularViewer_Font,
}))

// --- data fetch / polling ----------------------------------------------------
let activeRead = null
let ready = false

function samePoint(r, prev) {
  return r.key === prev.key && r.tag === prev.tag && r.station === prev.station &&
    r.bay === prev.bay && r.descr === prev.descr && Object.is(r.value, prev.value) &&
    r.valueStr === prev.valueStr && r.flags === prev.flags && r.qualifier === prev.qualifier &&
    r.priority === prev.priority && r.commandKey === prev.commandKey &&
    r.sourceTimestamp === prev.sourceTimestamp && r.timeTagAlarm === prev.timeTagAlarm
}

function setPoints(data, alarms) {
  const prev = rows.value
  if (data.length === prev.length && data.every((r, i) => r === prev[i] || samePoint(r, prev[i]))) return
  rows.value = data
  if (alarms) return
  const bays = new Set([''])
  for (const row of data) if (row.bay) bays.add(row.bay)
  if (bays.size !== bayList.value.length || !bayList.value.every((bay) => bays.has(bay)))
    bayList.value = [...bays].sort()
}

// Changes arrive by WebSocket. Without it the grid is read again by HTTP, and
// the socket is tried from time to time.
const STREAM_RETRY_MS = 15000
let stream = null
let streamRetryAt = 0

function gotData(data, alarms) {
  setPoints(data, alarms)
  lastSuccess = Date.now()
  failed.value = false
}
function showUpdateTime() {
  lastUpdate.value = new Date().toLocaleTimeString()
}

async function openStream(selection, read) {
  const opening = gridStream(selection, cfg.value, (data) => {
    if (disposed || read.signal.aborted) return
    gotData(data, selection.onlyAlarms)
    showUpdateTime()
  }, () => {
    if (stream !== opening) return
    stream = null
    restartPolling()
  }, showUpdateTime)
  read.signal.addEventListener('abort', opening.stop)
  const open = await opening.initial
  if (read.signal.aborted) return
  if (open) stream = opening
  else streamRetryAt = Date.now() + STREAM_RETRY_MS
}

async function pollTick() {
  const alarms = isAlarmsViewer.value
  if (disposed || blockUpdates.value || (!alarms && !filterStation.value)) return
  // one controller for a selection while its stream is open
  const read = activeRead || new AbortController()
  activeRead = read
  fanState.value = '.'
  const selection = {
    station: alarms ? '' : filterStation.value,
    bay: alarms ? '' : filterBay.value,
    onlyAlarms: alarms,
  }
  try {
    if (!stream && Date.now() >= streamRetryAt) await openStream(selection, read)
    if (disposed || read !== activeRead) return
    if (!stream) {
      const data = await opc.readFiltered({ ...selection, gridOnly: true }, cfg.value, read)
      if (disposed || read !== activeRead) return
      gotData(data, alarms)
    }
    if (alarms) await pollBeepStatus(read)
    if (disposed || read !== activeRead) return
    if (!stream) showUpdateTime()
  } catch (e) {
    if (disposed || read !== activeRead) return
    fanState.value = 'E'
  }
  if (!stream) {
    activeRead = null
    if (Date.now() - lastSuccess > 15000) {
      rows.value = []
      failed.value = true
    }
  } else if (!alarms) return // nothing left to poll
  clearTimeout(pollTimer)
  const base = cfg.value.TabularViewer_RefreshTime * 1000
  pollTimer = setTimeout(pollTick, alarms ? base / 1.5 : base / 1.25)
}

// Invalidate in-flight reads and the stream before changing the selection or
// pausing. A paused grid keeps its snapshot and does not run the server-stall
// timeout.
function restartPolling() {
  activeRead?.abort()
  activeRead = null
  stream = null
  clearTimeout(pollTimer)
  lastSuccess = Date.now()
  if (ready && !blockUpdates.value) pollTick()
}
watch(blockUpdates, restartPolling)

const alarmInfo = computed(() => {
  const info = Object.create(null)
  const ensure = (id, isSubst) => {
    if (!info[id]) info[id] = { ack: 0, nack: 0, minAck: 10, minNack: 10, isSubst }
    return info[id]
  }
  rows.value.forEach((r) => {
    const pri = r.priority
    const nack = r.qualifier.indexOf('L') !== -1
    const p = ensure(String(pri), false)
    const s = ensure(r.station, true)
    if (nack) {
      p.nack++
      s.nack++
      if (pri < s.minNack) s.minNack = pri
      p.minNack = pri
    } else {
      p.ack++
      s.ack++
      if (pri < s.minAck) s.minAck = pri
      p.minAck = pri
    }
  })
  return info
})

const stationChips = computed(() =>
  Object.keys(alarmInfo.value)
    .filter((k) => alarmInfo.value[k].isSubst)
    .sort()
    .map((k) => ({ id: k, ...alarmInfo.value[k] }))
)
const priorityChips = computed(() =>
  Object.keys(alarmInfo.value)
    .filter((k) => !alarmInfo.value[k].isSubst)
    .sort()
    .map((k) => ({ id: k, ...alarmInfo.value[k] }))
)

async function pollBeepStatus(read) {
  const pts = await opc.readPoints([BEEP_POINTKEY], true, cfg.value)
  if (disposed || read !== activeRead) return
  const beep = pts.find((p) => p.key === BEEP_POINTKEY)
  if (beep) {
    alarmBeepType.value = beep.beepType || 0
    let on = beep.valueRaw ? 1 : 0
    if (on && Array.isArray(beep.beepGroup1List)) {
      const mine = getUserGroup1List()
      if (mine.length > 0) {
        const inter = beep.beepGroup1List.filter((v) => mine.includes(v))
        if (inter.length === 0) on = 0
      }
    }
    alarmBeep.value = on
  }
}

// --- row interactions --------------------------------------------------------
function onRowClick(event, { item: tableRow }) {
  const item = currentRow(tableRow)
  const ctrl = event.ctrlKey || event.button === 1
  const forceInfo = event.altKey || event.shiftKey
  const ack = (isAlarmsViewer.value || ctrl) && !forceInfo
  if (ack) {
    if (item.flags & Flags.ALARMED && userHasRight('ackAlarms')) {
      opc.writeAck({ pointId: item.key, action: OpcAcknowledge.AckOneAlarm | OpcAcknowledge.SilenceBeep })
      // until the server sends the acknowledged point
      rows.value = rows.value.map((r) =>
        r.key === item.key ? { ...r, qualifier: r.qualifier.replace('L', '') } : r)
    }
  } else {
    infoKey.value = item.key
    infoOpen.value = true
  }
}

// --- alarm ack / beep --------------------------------------------------------
function ackAll() {
  opc.writeAck({ pointId: 0, action: OpcAcknowledge.AckAllAlarms | OpcAcknowledge.SilenceBeep })
}
function silenceBeep() {
  opc.writeAck({ pointId: 0, action: OpcAcknowledge.SilenceBeep })
  alarmBeep.value = 0
}
function toggleBeep() {
  beepOn.value = !beepOn.value
  if (beepOn.value && nonCriticalSound.value) nonCriticalSound.value.play().catch(() => { })
}

// --- alarms-viewer filter chips ----------------------------------------------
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
// station filter and font size are kept per user (getUserSetting / setUserSetting)
function persistFilters() {
  setUserSetting('almFilter', JSON.stringify(filterOut))
}
function loadFilters() {
  const s = getUserSetting('almFilter')
  if (s) {
    try {
      Object.assign(filterOut, JSON.parse(s))
    } catch (e) {
      /* ignore */
    }
  }
}

// --- filters / font ----------------------------------------------------------
function onStationChange() {
  filterBay.value = ''
  bayList.value = ['']
  onFilterChange()
}
function onFilterChange() {
  rows.value = []
  failed.value = false
  lastUpdate.value = ''
  restartPolling()
}
function fontInc(dir) {
  const v = fontScale.value + dir
  if (v >= 10 && v <= 30) {
    fontScale.value = v
    setUserSetting('tab_fontsize', v)
  }
}
function copyGrid() {
  copyRowsToClipboard(headers.value, visibleRows.value.map((row) => ({
    ...row, alarmTime: alarmTime(row), fieldTime: fieldTime(row),
  })))
}

// --- keyboard ----------------------------------------------------------------
function onKeydown(e) {
  const tag = (e.target && e.target.tagName) || ''
  const inInput = tag === 'INPUT' || tag === 'TEXTAREA'
  if (e.key === 'F8') {
    ackAll()
    e.preventDefault()
  } else if (e.key === 'F9') {
    silenceBeep()
    e.preventDefault()
  } else if (e.key === 'Escape') {
    infoOpen.value = false
  } else if (!inInput && e.key === '1') {
    showOnlyCommandable.value = !showOnlyCommandable.value
  } else if (!inInput && e.key === '2') {
    showOnlyAbnormal.value = !showOnlyAbnormal.value
  } else if (e.key === '+' || e.key === 'Add') {
    fontInc(1)
  } else if (e.key === '-' || e.key === 'Subtract') {
    fontInc(-1)
  }
}


function beforeUnloadGuard(e) {
  e.preventDefault()
  e.returnValue = ''
}

// --- lifecycle ---------------------------------------------------------------
onMounted(async () => {
  onAccessDenied(() => router.push('/login'))
  const [config, stations] = await Promise.all([loadViewersConfig(), opc.getGroup1List()])
  if (disposed) return
  cfg.value = config
  {
    const fs = parseInt(getUserSetting('tab_fontsize'))
    if (!isNaN(fs) && fs >= 10 && fs <= 30) fontScale.value = fs
  }
  group1List.value = stations
  window.addEventListener('keydown', onKeydown)
  ready = true
  applyRoute()
})

// Query-only navigation reuses the mounted page, including an idle grid
// with no station selected and therefore no scheduled poll.
function applyRoute() {
  if (!ready || disposed || route.value.matched.at(-1) !== pageRecord) return
  window.removeEventListener('beforeunload', beforeUnloadGuard)
  if (isAlarmsViewer.value) {
    loadFilters()
    window.addEventListener('beforeunload', beforeUnloadGuard)
  } else {
    filterStation.value = route.value.query.subst || ''
    filterBay.value = route.value.query.bay || ''
    bayList.value = ['']
    alarmBeep.value = 0
  }
  onFilterChange()
}
watch([isAlarmsViewer, () => route.value.query.subst, () => route.value.query.bay], applyRoute)

watch([beepOn, alarmBeep, isAlarmsViewer], () => {
  clearInterval(beepTimer)
  if (disposed || !isAlarmsViewer.value || !beepOn.value || !alarmBeep.value) return
  beepTimer = setInterval(() => {
    const el = alarmBeepType.value === 2 ? criticalSound.value : nonCriticalSound.value
    if (el) el.play().catch(() => { })
  }, 1500)
})

onUnmounted(() => {
  disposed = true
  activeRead?.abort()
  clearTimeout(pollTimer)
  clearInterval(beepTimer)
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('beforeunload', beforeUnloadGuard)
})
</script>

<style scoped src="../styles/alarmFilters.css"></style>
<style scoped>
.tabular-root {
  height: 100vh;
  /* toolbars at the top, the grid takes the rest of the page height */
  display: flex;
  flex-direction: column;
  font-size: var(--tab-font-size, 13px);
  user-select: none;
}

.tabular-root > :not(.tabular-grid) {
  flex: 0 0 auto;
}

.tabular-grid {
  flex: 1 1 0;
  min-height: 0;
  font-size: var(--tab-font-size, 13px);
}

.tabular-grid :deep(td) {
  padding: 0 4px !important;
  line-height: 1;
  height: var(--row-height) !important;
  user-select: none;
}

/* the virtual scroller's spacer rows (one cell, inline height 0) size
   themselves; the fixed row height above would add a blank line */
.tabular-grid :deep(tbody td[colspan][style]) {
  height: 0 !important;
  padding: 0 !important;
}

.tabular-grid :deep(th) {
  padding: 0 4px !important;
  height: var(--row-height) !important;
  user-select: none;
}

/* description column: takes all leftover width, ellipsis at the real cell width */
.tabular-grid :deep(td.descr-cell) {
  max-width: 0;
  overflow: hidden;
}

.tabular-grid :deep(th.descr-cell) {
  min-width: 120px;
}

/* qualifier / timestamps: single line, column grows to fit the whole text */
.tabular-grid :deep(td.nowrap-cell),
.tabular-grid :deep(th.nowrap-cell),
.tabular-grid :deep(th.nowrap-cell .v-data-table-header__content) {
  white-space: nowrap;
  overflow: visible;
  text-overflow: clip;
}

.tabular-grid :deep(tr:nth-child(even) td) {
  background-color: rgba(128, 128, 128, 0.05) !important;
}

.fan {
  font-family: courier, monospace;
  font-weight: bold;
}

.station { max-width: 100px; }
.reading { max-width: 500px; text-align: left; }
.reading.analog { text-align: right; padding-right: 20px; }

.qualif {
  font-size: smaller;
}
</style>
