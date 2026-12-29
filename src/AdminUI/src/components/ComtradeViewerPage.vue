<template>
  <v-container fluid class="pa-1 ct-root">
    <div class="ct-bar bg-surface mb-1 px-2">
      <v-icon color="primary">mdi-sine-wave</v-icon>
      <span class="text-title-medium">{{ $t('comtrade.title') }}</span>
      <span v-if="record" class="text-body-medium ml-2">
        {{ record.station }} — {{ record.recorder }}
        <span class="text-medium-emphasis ml-2">
          {{ $t('comtrade.trigger') }}: {{ record.trigger.text }} ({{ $t('comtrade.deviceTime') }})
        </span>
      </span>
      <v-spacer></v-spacer>
      <template v-if="record">
        <v-btn-toggle v-model="side" density="compact" variant="outlined" mandatory :disabled="!hasRatios"
          :title="hasRatios ? '' : $t('comtrade.noRatios')">
          <v-btn value="file" size="small">{{ $t('comtrade.asRecorded') }}</v-btn>
          <v-btn value="primary" size="small">{{ $t('comtrade.primary') }}</v-btn>
          <v-btn value="secondary" size="small">{{ $t('comtrade.secondary') }}</v-btn>
        </v-btn-toggle>
        <v-btn icon size="small" variant="text" :title="$t('comtrade.zoomIn')" @click="zoom(0.5)">
          <v-icon>mdi-magnify-plus-outline</v-icon>
        </v-btn>
        <v-btn icon size="small" variant="text" :title="$t('comtrade.zoomOut')" @click="zoom(2)">
          <v-icon>mdi-magnify-minus-outline</v-icon>
        </v-btn>
        <v-btn icon size="small" variant="text" :title="$t('comtrade.zoomAll')" @click="zoomAll">
          <v-icon>mdi-fit-to-page-outline</v-icon>
        </v-btn>
        <v-btn icon size="small" variant="text" :color="overlay ? 'primary' : undefined"
          :title="$t('comtrade.overlay')" @click="overlay = !overlay">
          <v-icon>mdi-layers-outline</v-icon>
        </v-btn>
        <v-btn icon size="small" variant="text" :title="$t('comtrade.exportCsv')" @click="exportCsv">
          <v-icon>mdi-file-delimited-outline</v-icon>
        </v-btn>
        <v-btn icon size="small" variant="text" :title="$t('comtrade.exportPng')" @click="exportPng">
          <v-icon>mdi-file-image-outline</v-icon>
        </v-btn>
        <v-btn v-if="recordId" icon size="small" variant="text" :title="$t('files.download')"
          @click="saveUrl(downloadUrl({ record: recordId }))">
          <v-icon>mdi-download</v-icon>
        </v-btn>
        <v-btn v-if="eventsLink" size="small" variant="text" :href="eventsLink" target="_blank">
          {{ $t('dashboard.eventsViewer') }}
        </v-btn>
      </template>
      <v-btn size="small" variant="tonal" color="primary" @click="fileInput.click()">
        {{ $t('comtrade.openLocal') }}
      </v-btn>
      <input ref="fileInput" type="file" multiple accept=".cfg,.dat,.hdr,.inf,.cff" class="d-none"
        @change="openLocal" />
    </div>

    <v-progress-linear v-if="loading" indeterminate color="primary"></v-progress-linear>
    <v-alert v-if="errorText" type="error" density="compact" variant="tonal" class="mb-1">{{ errorText }}</v-alert>
    <v-alert v-if="record?.warnings.length" type="warning" density="compact" variant="tonal" class="mb-1">
      <span v-for="(w, i) in record.warnings" :key="i" class="mr-4">
        {{ $t('comtrade.warnings.' + w.code, { value: w.value }) }}
      </span>
    </v-alert>
    <div v-if="!record && !loading && !errorText" class="text-medium-emphasis pa-6">{{ $t('comtrade.hint') }}</div>

    <div v-if="record" class="ct-body">
      <div class="ct-side bg-surface">
        <v-text-field v-model="search" :label="$t('equipment.search')" density="compact" variant="outlined"
          hide-details clearable class="ma-1"></v-text-field>
        <div class="text-label-medium px-2">{{ $t('comtrade.analogChannels') }}</div>
        <label v-for="c in shownAnalogList" :key="'a' + c.k" class="ct-channel">
          <input v-model="analogOn[c.k]" type="checkbox" />
          <span class="ct-swatch" :style="{ background: colorOf(c.k) }"></span>
          <span>{{ c.id }}</span>
          <span class="text-medium-emphasis">{{ c.unit }}</span>
        </label>
        <div class="text-label-medium px-2 mt-2">
          {{ $t('comtrade.digitalChannels') }}
          <a href="#" class="ml-2" @click.prevent="allDigitals = !allDigitals">
            {{ $t(allDigitals ? 'comtrade.onlyChanging' : 'comtrade.showAll') }}
          </a>
        </div>
        <label v-for="c in shownDigitalList" :key="'d' + c.k" class="ct-channel">
          <input type="checkbox" :checked="isDigitalOn(c.k)" @change="digitalOn[c.k] = $event.target.checked" />
          <span>{{ c.id }}</span>
        </label>
      </div>

      <div ref="scroller" class="ct-plot">
        <canvas ref="canvas" tabindex="0" :aria-label="$t('comtrade.plotHelp')" :title="$t('comtrade.plotHelp')"
          @pointerdown="down" @pointermove="move" @pointerup="up" @wheel="wheel" @keydown="keys"
          @contextmenu.prevent></canvas>
      </div>

      <div class="ct-side ct-values bg-surface pa-2">
        <div class="text-body-small">
          <div>A: {{ seconds(cursorA - (record.triggerOffset || 0)) }}</div>
          <div>B: {{ seconds(cursorB - (record.triggerOffset || 0)) }}</div>
          <div>Δ: {{ seconds(cursorB - cursorA) }}
            <span v-if="cursorB !== cursorA">({{ (1 / Math.abs(cursorB - cursorA)).toFixed(2) }} Hz)</span>
          </div>
        </div>
        <table class="ct-table mt-2">
          <thead>
            <tr>
              <th></th>
              <th>A</th>
              <th>B</th>
              <th>RMS</th>
              <th>{{ $t('comtrade.fundamental') }}</th>
              <th>∠</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="v in values" :key="v.k">
              <td><span class="ct-swatch" :style="{ background: colorOf(v.k) }"></span>{{ v.id }}</td>
              <td>{{ fmt(v.a) }}</td>
              <td>{{ fmt(v.b) }}</td>
              <td>{{ fmt(v.rms) }}</td>
              <td>{{ v.phasor ? fmt(v.phasor.mag) : '—' }}</td>
              <td>{{ v.phasor ? angle(v.phasor) : '—' }}</td>
            </tr>
          </tbody>
        </table>

        <canvas ref="phasorCanvas" width="240" height="240" class="ct-phasors mt-2"
          :aria-label="$t('comtrade.phasors')"></canvas>

        <div class="text-label-medium mt-2">{{ $t('comtrade.sequence') }}</div>
        <div class="d-flex ga-1">
          <v-select v-for="(label, i) in ['A', 'B', 'C']" :key="label" v-model="abc[i]" :items="analogItems"
            :label="label" density="compact" variant="outlined" hide-details></v-select>
        </div>
        <table v-if="sequences" class="ct-table">
          <tbody>
            <tr v-for="name in ['zero', 'positive', 'negative']" :key="name">
              <td>{{ $t('comtrade.' + name) }}</td>
              <td>{{ fmt(sequences[name].mag) }}</td>
              <td>{{ angle(sequences[name]) }}</td>
            </tr>
          </tbody>
        </table>

        <div class="text-label-medium mt-3">{{ $t('comtrade.harmonics') }}</div>
        <v-select v-model="harmonicOf" :items="analogItems" density="compact" variant="outlined"
          hide-details></v-select>
        <div class="ct-harmonics">
          <div v-for="h in harmonicBars" :key="h.order" class="ct-harmonic"
            :title="`${h.order}: ${fmt(h.mag)} (${h.percent.toFixed(1)} %)`">
            <div :style="{ height: Math.min(100, h.percent) + '%' }"></div>
            <span>{{ h.order }}</span>
          </div>
        </div>
        <pre v-if="record.header" class="ct-header mt-3">{{ record.header }}</pre>
      </div>
    </div>
  </v-container>
</template>

<script setup>
// COMTRADE viewer: a record of the file catalog (?record=<id>) or files opened
// from this computer, which never leave the browser. The parser runs in a
// worker (lib/comtrade); times are shown as written in the file.
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useTheme } from 'vuetify'
import { downloadUrl, fileApi, fileBytes, saveUrl } from '../lib/files'
import { downloadText } from '../lib/adminList'
import { getUserSetting, setUserSetting } from '../lib/viewerHelpers'
import {
  envelope, harmonics, indexAt, nearest, phasor, rms, scaleTo, sequence, toCsv,
} from '../lib/comtrade/analysis'
import ComtradeWorker from '../lib/comtrade/worker?worker'

const { t } = useI18n()
const route = useRoute()
const theme = useTheme()

const LEFT = 130 // width of the channel names on the plot
const AXIS = 22
const ANALOG_ROW = 110
const DIGITAL_ROW = 18
const COLORS = ['#e53935', '#fdd835', '#1e88e5', '#43a047', '#8e24aa', '#fb8c00', '#00acc1', '#6d4c41']

const record = shallowRef(null)
const recordId = ref('')
const errorText = ref('')
const loading = ref(false)
const search = ref('')
const side = ref('file')
const overlay = ref(false)
const allDigitals = ref(false)
const analogOn = reactive({})
const digitalOn = reactive({})
const view = reactive({ t0: 0, t1: 1 })
const cursorA = ref(0)
const cursorB = ref(0)
const abc = ref([0, 1, 2])
const harmonicOf = ref(0)
const canvas = ref(null)
const scroller = ref(null)
const phasorCanvas = ref(null)
const fileInput = ref(null)
let worker = null
let drag = null
let frame = 0
let observer = null
let disposed = false
let loadSequence = 0

const colorOf = (k) => COLORS[k % COLORS.length]
const fmt = (v) => (Number.isFinite(v) ? Number(v.toPrecision(5)).toString() : '—')
const angle = (p) => ((p.angle * 180) / Math.PI).toFixed(1) + '°'
const seconds = (v) => (record.value ? (v * 1000).toFixed(3) + ' ms' : '')
const factor = (k) => scaleTo(record.value.analogs[k], side.value) ?? 1
const hasRatios = computed(() => !!record.value?.analogs.some((c) => scaleTo(c, 'primary') !== null))

const matches = (c) => !search.value || c.id.toLowerCase().includes(search.value.toLowerCase())
const shownAnalogList = computed(() =>
  (record.value?.analogs || []).map((c, k) => ({ ...c, k })).filter(matches))
const changing = computed(() =>
  (record.value?.digital || []).map((d, k) => d.some((v) => v !== record.value.digitals[k].normal)))
const isDigitalOn = (k) => digitalOn[k] ?? (allDigitals.value || changing.value[k])
const shownDigitalList = computed(() =>
  (record.value?.digitals || [])
    .map((c, k) => ({ ...c, k }))
    .filter((c) => matches(c) && (allDigitals.value || changing.value[c.k] || digitalOn[c.k])))
const analogs = computed(() => (record.value?.analogs || []).map((c, k) => k).filter((k) => analogOn[k]))
const digitals = computed(() => (record.value?.digitals || []).map((c, k) => k).filter(isDigitalOn))
const analogItems = computed(() => (record.value?.analogs || []).map((c, k) => ({ title: c.id, value: k })))

const values = computed(() => {
  const r = record.value
  if (!r) return []
  const a = nearest(r.time, cursorA.value)
  const b = nearest(r.time, cursorB.value)
  return analogs.value.map((k) => {
    const f = factor(k)
    const v = r.analog[k]
    const p = phasor(r, v, a)
    return {
      k,
      id: r.analogs[k].id,
      a: v[a] * f,
      b: v[b] * f,
      rms: rms(r, v, a) * f,
      phasor: p && { ...p, mag: p.mag * f },
    }
  })
})

const sequences = computed(() => {
  const r = record.value
  if (!r) return null
  const i = nearest(r.time, cursorA.value)
  const p = abc.value.map((k) => {
    if (!r.analog[k]) return null
    const x = phasor(r, r.analog[k], i)
    const f = factor(k)
    return x && { re: x.re * f, im: x.im * f }
  })
  return p.every(Boolean) ? sequence(...p) : null
})

const harmonicBars = computed(() => {
  const r = record.value
  if (!r || !r.analog[harmonicOf.value]) return []
  const list = harmonics(r, r.analog[harmonicOf.value], nearest(r.time, cursorA.value))
  const base = list[0]?.mag || 0
  const f = factor(harmonicOf.value)
  return list.map((h) => ({ order: h.order, mag: h.mag * f, percent: base ? (100 * h.mag) / base : 0 }))
})

// the Events Viewer a minute before the trigger, in device time
const eventsLink = computed(() => {
  const ms = record.value?.trigger.ms
  if (ms === null || ms === undefined) return ''
  const iso = new Date(ms - 60000).toISOString()
  return `#/events-viewer?modo=4&date=${iso.slice(0, 10)}&time=${iso.slice(11, 19)}`
})

// ---------------------------------------------------------------------------
// Loading

function parse(input, sequenceNumber) {
  worker?.terminate()
  worker = new ComtradeWorker()
  worker.onmessage = (e) => {
    if (disposed || sequenceNumber !== loadSequence) return
    loading.value = false
    if (e.data.error) errorText.value = e.data.error
    else show(e.data.record)
  }
  worker.onerror = (e) => {
    loading.value = false
    errorText.value = e.message
  }
  worker.postMessage(input, Object.values(input).map((a) => a.buffer))
}

async function load(loader) {
  const sequenceNumber = ++loadSequence
  loading.value = true
  errorText.value = ''
  record.value = null
  try {
    const input = await loader()
    if (disposed || sequenceNumber !== loadSequence) return
    parse(input, sequenceNumber)
  } catch (err) {
    if (sequenceNumber !== loadSequence) return
    loading.value = false
    errorText.value = err.message
  }
}

function loadStored(id) {
  recordId.value = id
  load(async () => {
    const { parts } = await fileApi('getRecord', { id })
    const input = {}
    for (const p of parts) {
      const ext = p.content?.part
      if (p.fileId && ['cfg', 'dat', 'hdr', 'cff'].includes(ext) && !input[ext])
        input[ext] = await fileBytes(p._id)
    }
    return input
  })
}

function openLocal(event) {
  const chosen = [...event.target.files]
  event.target.value = ''
  if (!chosen.length) return
  recordId.value = ''
  load(async () => {
    const input = {}
    for (const f of chosen) {
      const ext = f.name.split('.').pop().toLowerCase()
      if (!['cfg', 'dat', 'hdr', 'cff'].includes(ext)) continue
      if (f.size > 200 * 1024 * 1024) throw new Error(t('comtrade.tooLarge'))
      input[ext] = new Uint8Array(await f.arrayBuffer())
    }
    return input
  })
}

const prefKey = (r) => 'comtrade-' + r.station + '|' + r.recorder

function show(r) {
  for (const o of [analogOn, digitalOn]) for (const k of Object.keys(o)) delete o[k]
  let hidden = []
  try {
    hidden = JSON.parse(getUserSetting(prefKey(r)) || '[]')
  } catch {
    hidden = []
  }
  r.analogs.forEach((c, k) => (analogOn[k] = !hidden.includes(c.id) && k < 64))
  record.value = r
  side.value = 'file'
  const phase = (p) => r.analogs.findIndex((c) => c.phase.toUpperCase() === p)
  abc.value = ['A', 'B', 'C'].map((p, i) => (phase(p) >= 0 ? phase(p) : i))
  harmonicOf.value = 0
  cursorA.value = r.triggerOffset ?? r.time[0]
  cursorB.value = cursorA.value
  zoomAll()
  nextTick(() => {
    observer?.disconnect()
    observer = new ResizeObserver(redraw)
    if (scroller.value) observer.observe(scroller.value)
    redraw()
  })
}

watch(analogOn, () => {
  const r = record.value
  if (!r) return
  const hidden = r.analogs.filter((c, k) => !analogOn[k]).map((c) => c.id)
  setUserSetting(prefKey(r), JSON.stringify(hidden.slice(0, 200)))
})

// ---------------------------------------------------------------------------
// View and cursors

const span = () => record.value.time[record.value.samples - 1] - record.value.time[0]

function setView(t0, t1) {
  const r = record.value
  const first = r.time[0]
  const length = Math.min(Math.max(t1 - t0, span() / r.samples * 4), span() || 1)
  t0 = Math.min(Math.max(t0, first), first + span() - length)
  view.t0 = t0
  view.t1 = t0 + length
}
function zoomAll() {
  setView(record.value.time[0], record.value.time[0] + (span() || 1))
}
function zoom(f, center = (view.t0 + view.t1) / 2) {
  setView(center - (center - view.t0) * f, center + (view.t1 - center) * f)
}
function pan(fraction) {
  const d = (view.t1 - view.t0) * fraction
  setView(view.t0 + d, view.t1 + d)
}

const plotWidth = () => Math.max(50, scroller.value.clientWidth - LEFT)
const timeAt = (x) => view.t0 + ((x - LEFT) / plotWidth()) * (view.t1 - view.t0)

// left drag moves cursor A (the right button or shift, cursor B); dragging
// the time axis or with the middle button pans
function down(e) {
  canvas.value.setPointerCapture(e.pointerId)
  const panning = e.button === 1 || e.offsetY - scroller.value.scrollTop < AXIS
  drag = { panning, x: e.offsetX, cursor: e.button === 2 || e.shiftKey ? cursorB : cursorA }
  if (!panning) move(e)
}
function move(e) {
  if (!drag) return
  if (drag.panning) {
    pan((drag.x - e.offsetX) / plotWidth())
    drag.x = e.offsetX
  } else {
    const r = record.value
    drag.cursor.value = r.time[nearest(r.time, timeAt(e.offsetX))]
  }
}
function up() {
  drag = null
}
function wheel(e) {
  if (e.ctrlKey || e.metaKey) {
    e.preventDefault()
    zoom(e.deltaY > 0 ? 1.25 : 0.8, timeAt(e.offsetX))
  } else if (e.shiftKey || Math.abs(e.deltaX) > Math.abs(e.deltaY)) {
    e.preventDefault()
    pan((e.deltaX || e.deltaY) / plotWidth())
  }
}
function keys(e) {
  const r = record.value
  const step = (d) => {
    const i = Math.min(Math.max(nearest(r.time, cursorA.value) + d, 0), r.samples - 1)
    cursorA.value = r.time[i]
  }
  const action = {
    ArrowLeft: () => step(e.shiftKey ? -10 : -1),
    ArrowRight: () => step(e.shiftKey ? 10 : 1),
    '+': () => zoom(0.5, cursorA.value),
    '-': () => zoom(2, cursorA.value),
    0: zoomAll,
    PageUp: () => pan(-0.5),
    PageDown: () => pan(0.5),
  }[e.key]
  if (action) {
    e.preventDefault()
    action()
  }
}

// ---------------------------------------------------------------------------
// Drawing

function redraw() {
  cancelAnimationFrame(frame)
  frame = requestAnimationFrame(draw)
}

function draw() {
  const r = record.value
  const el = canvas.value
  if (!r || !el || disposed) return
  const dark = theme.global.current.value.dark
  const ink = dark ? '#e0e0e0' : '#212121'
  const grid = dark ? '#424242' : '#e0e0e0'
  const rows = overlay.value ? (analogs.value.length ? [analogs.value] : []) : analogs.value.map((k) => [k])
  const rowHeight = overlay.value ? Math.max(360, scroller.value.clientHeight * 0.6) : ANALOG_ROW
  const width = scroller.value.clientWidth
  const height = AXIS + rows.length * rowHeight + digitals.value.length * DIGITAL_ROW + 4
  const ratio = window.devicePixelRatio || 1
  el.width = width * ratio
  el.height = height * ratio
  el.style.width = width + 'px'
  el.style.height = height + 'px'
  const g = el.getContext('2d')
  g.setTransform(ratio, 0, 0, ratio, 0, 0)
  g.fillStyle = dark ? '#121212' : '#ffffff'
  g.fillRect(0, 0, width, height)
  g.font = '11px sans-serif'
  g.textBaseline = 'middle'

  const plot = plotWidth()
  const x = (time) => LEFT + ((time - view.t0) / (view.t1 - view.t0)) * plot
  const line = (x0, y0, x1, y1, color) => {
    g.strokeStyle = color
    g.beginPath()
    g.moveTo(x0, y0)
    g.lineTo(x1, y1)
    g.stroke()
  }

  // time axis, in milliseconds from the trigger
  const origin = r.triggerOffset ?? 0
  const raw = ((view.t1 - view.t0) * 80) / plot
  const unit = 10 ** Math.floor(Math.log10(raw))
  const step = [1, 2, 5, 10].map((m) => m * unit).find((s) => s >= raw)
  g.fillStyle = ink
  g.textAlign = 'center'
  for (let k = Math.ceil((view.t0 - origin) / step); origin + k * step <= view.t1; k++) {
    const px = x(origin + k * step)
    line(px, AXIS, px, height, grid)
    g.fillText(Number((k * step * 1000).toPrecision(6)) + ' ms', px, AXIS / 2)
  }

  let top = AXIS
  for (const channels of rows) {
    const data = channels.map((k) => ({
      k,
      f: factor(k),
      e: envelope(r.time, r.analog[k], view.t0, view.t1, Math.floor(plot)),
    }))
    // one symmetric scale per unit
    const peak = {}
    for (const d of data) {
      const u = r.analogs[d.k].unit
      const m = Math.max(Math.abs(d.e.lo), Math.abs(d.e.hi)) * d.f
      peak[u] = Math.max(peak[u] || 0, Number.isFinite(m) ? m : 0)
    }
    const middle = top + rowHeight / 2
    line(LEFT, middle, width, middle, grid)
    line(0, top + rowHeight, width, top + rowHeight, grid)
    data.forEach((d, n) => {
      const c = r.analogs[d.k]
      const scale = (rowHeight / 2 - 4) / (peak[c.unit] || 1)
      const y = (v) => middle - v * d.f * scale
      g.strokeStyle = colorOf(d.k)
      g.beginPath()
      const sparse = indexAt(r.time, view.t1) - indexAt(r.time, view.t0) < plot / 2
      if (sparse) {
        // few samples: join them
        let pen = false
        for (let i = Math.max(0, indexAt(r.time, view.t0) - 1); i < r.samples; i++) {
          const v = r.analog[d.k][i]
          if (Number.isNaN(v)) pen = false
          else {
            g[pen ? 'lineTo' : 'moveTo'](x(r.time[i]), y(v))
            pen = true
          }
          if (r.time[i] > view.t1) break
        }
      } else {
        let previous = null
        for (let col = 0; col < d.e.min.length; col++) {
          if (Number.isNaN(d.e.min[col])) continue
          const px = LEFT + col + 0.5
          const [lo, hi] = [y(d.e.min[col]), y(d.e.max[col])]
          if (previous === null) g.moveTo(px, lo)
          else g.lineTo(px, Math.abs(previous - lo) < Math.abs(previous - hi) ? lo : hi)
          g.lineTo(px, lo)
          g.lineTo(px, hi)
          previous = hi
        }
      }
      g.stroke()
      g.textAlign = 'left'
      g.fillStyle = colorOf(d.k)
      g.fillText(c.id, 4, top + 12 + n * 13)
      if (n === 0 || r.analogs[data[n - 1].k].unit !== c.unit) {
        g.fillStyle = ink
        g.fillText('±' + fmt(peak[c.unit]) + ' ' + c.unit, 4, top + rowHeight - 10 - n * 13)
      }
    })
    top += rowHeight
  }

  for (const k of digitals.value) {
    const d = r.digital[k]
    g.textAlign = 'left'
    g.fillStyle = ink
    g.fillText(r.digitals[k].id.slice(0, 20), 4, top + DIGITAL_ROW / 2)
    g.fillStyle = '#ef6c00'
    let from = null
    const end = Math.min(r.samples, indexAt(r.time, view.t1) + 1)
    for (let i = Math.max(0, indexAt(r.time, view.t0) - 1); i <= end; i++) {
      const on = i < end && d[i] === 1
      if (on && from === null) from = Math.max(LEFT, x(r.time[i]))
      else if (!on && from !== null) {
        const to = Math.min(width, x(r.time[Math.min(i, r.samples - 1)]))
        g.fillRect(from, top + 3, Math.max(1, to - from), DIGITAL_ROW - 6)
        from = null
      }
    }
    line(LEFT, top + DIGITAL_ROW, width, top + DIGITAL_ROW, grid)
    top += DIGITAL_ROW
  }

  const marker = (time, color, label, dash = []) => {
    if (time < view.t0 || time > view.t1) return
    g.setLineDash(dash)
    line(x(time), AXIS, x(time), height, color)
    g.setLineDash([])
    g.fillStyle = color
    g.textAlign = 'left'
    g.fillText(label, x(time) + 2, AXIS + 6)
  }
  if (r.triggerOffset !== null) marker(r.triggerOffset, '#d81b60', 'T', [4, 4])
  marker(cursorA.value, '#00897b', 'A')
  if (cursorB.value !== cursorA.value) marker(cursorB.value, '#5e35b1', 'B')
}

function drawPhasors() {
  const el = phasorCanvas.value
  if (!el) return
  const g = el.getContext('2d')
  const dark = theme.global.current.value.dark
  const c = el.width / 2
  g.clearRect(0, 0, el.width, el.height)
  g.strokeStyle = dark ? '#616161' : '#bdbdbd'
  g.beginPath()
  g.arc(c, c, c - 6, 0, 2 * Math.PI)
  g.moveTo(6, c)
  g.lineTo(el.width - 6, c)
  g.moveTo(c, 6)
  g.lineTo(c, el.height - 6)
  g.stroke()
  const list = values.value.filter((v) => v.phasor)
  const peak = {}
  for (const v of list) {
    const u = record.value.analogs[v.k].unit
    peak[u] = Math.max(peak[u] || 0, v.phasor.mag)
  }
  for (const v of list) {
    const length = ((c - 10) * v.phasor.mag) / (peak[record.value.analogs[v.k].unit] || 1)
    const x = c + length * Math.cos(v.phasor.angle)
    const y = c - length * Math.sin(v.phasor.angle)
    g.strokeStyle = colorOf(v.k)
    g.fillStyle = colorOf(v.k)
    g.beginPath()
    g.moveTo(c, c)
    g.lineTo(x, y)
    g.stroke()
    g.beginPath()
    g.arc(x, y, 3, 0, 2 * Math.PI)
    g.fill()
  }
}

watch([view, cursorA, cursorB, analogs, digitals, overlay, side, () => theme.global.current.value.dark], redraw)
watch(values, () => nextTick(drawPhasors))

function exportCsv() {
  const r = record.value
  downloadText(
    `${r.station || 'record'}_${r.recorder}.csv`.replace(/[^\w.-]+/g, '_'),
    toCsv(r, view.t0, view.t1, analogs.value, digitals.value, factor),
  )
}

function exportPng() {
  const a = document.createElement('a')
  a.href = canvas.value.toDataURL('image/png')
  a.download = 'comtrade.png'
  a.click()
}

onMounted(() => {
  if (route.query.record) loadStored(String(route.query.record))
})
watch(() => route.query.record, (id) => route.path === '/comtrade-viewer' && id && loadStored(String(id)))
onUnmounted(() => {
  disposed = true
  worker?.terminate()
  observer?.disconnect()
  cancelAnimationFrame(frame)
})
</script>

<style scoped>
.ct-root {
  height: 100vh;
  display: flex;
  flex-direction: column;
}
.ct-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  min-height: 48px;
}
.ct-body {
  flex: 1 1 auto;
  min-height: 0;
  display: flex;
  gap: 4px;
}
.ct-side {
  width: 190px;
  overflow: auto;
  flex: 0 0 auto;
}
.ct-values {
  width: 340px;
}
.ct-plot {
  flex: 1 1 auto;
  min-width: 0;
  overflow-y: auto;
  overflow-x: hidden;
}
.ct-plot canvas {
  display: block;
  cursor: crosshair;
  touch-action: pan-y;
}
.ct-channel {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 1px 8px;
  font-size: 12px;
  white-space: nowrap;
}
.ct-swatch {
  display: inline-block;
  width: 8px;
  height: 8px;
  margin-right: 4px;
}
.ct-table {
  width: 100%;
  font-size: 12px;
  border-collapse: collapse;
}
.ct-table td,
.ct-table th {
  text-align: right;
  padding: 0 4px;
}
.ct-table td:first-child {
  text-align: left;
}
.ct-phasors {
  display: block;
  margin-inline: auto;
}
.ct-harmonics {
  display: flex;
  align-items: flex-end;
  gap: 1px;
  height: 90px;
  margin-top: 4px;
}
.ct-harmonic {
  flex: 1 1 0;
  height: 100%;
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
  text-align: center;
  font-size: 8px;
}
.ct-harmonic div {
  background: rgb(var(--v-theme-primary));
  min-height: 1px;
}
.ct-header {
  white-space: pre-wrap;
  font-size: 11px;
}
@media (max-width: 900px) {
  .ct-body {
    flex-direction: column;
    overflow: auto;
  }
  .ct-side,
  .ct-values {
    width: auto;
    max-height: 200px;
  }
  .ct-plot {
    min-height: 360px;
  }
}
</style>
