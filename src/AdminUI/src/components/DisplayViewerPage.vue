<template>
  <v-container ref="rootEl" fluid class="pa-0 display-root" :class="{ 'alarmbox-off': !alarmBoxVisible }">
    <!-- Toolbar. As the page narrows (fitBar), it first hides the alarm box,
         then narrows the screen list, moves pan and then zoom into the "more"
         menu, hides the clock, and finally moves slideshow / Time Machine too. -->
    <v-toolbar
      v-show="!barHidden"
      density="compact"
      color="surface"
      class="display-bar"
      :style="{ paddingLeft: BAR_PAD_PX + 'px', paddingRight: barReserve + 'px' }"
      flat
    >
      <div ref="toolsEl" class="bar-tools">
      <v-select
        v-model="selectedScreen"
        :items="screenItems"
        :label="$t('displayViewer.screen')"
        density="compact"
        variant="outlined"
        hide-details
        :style="{ width: selectWidth + 'px' }"
        class="mr-2 bar-select"
        @update:model-value="onSelectScreen"
      ></v-select>
      <v-btn icon size="small" variant="text" :title="withKey($t('displayViewer.prev'), ',')" @click="navAdjacent(-1)">
        <v-icon>mdi-chevron-left</v-icon>
      </v-btn>
      <v-btn icon size="small" variant="text" :title="withKey($t('displayViewer.next'), '.')" @click="navAdjacent(1)">
        <v-icon>mdi-chevron-right</v-icon>
      </v-btn>

      <v-divider vertical class="mx-1"></v-divider>
      <v-btn v-for="a in inlineViewActions" :key="a.op" icon size="small" variant="text" :title="withKey($t(a.label), a.key)" @click="zp(a.op)">
        <v-icon>{{ a.icon }}</v-icon>
      </v-btn>
      <v-menu v-if="menuViewActions.length || playInMenu" location="bottom">
        <template #activator="{ props: menuProps }">
          <v-btn v-bind="menuProps" icon size="small" variant="text" :title="$t('displayViewer.moreTools')">
            <v-icon>mdi-dots-vertical</v-icon>
          </v-btn>
        </template>
        <v-list density="compact">
          <v-list-item v-for="a in menuViewActions" :key="a.op" :prepend-icon="a.icon" :title="withKey($t(a.label), a.key)" @click="zp(a.op)"></v-list-item>
          <template v-if="playInMenu">
            <v-list-item
              :prepend-icon="slideshow ? 'mdi-pause' : 'mdi-play'"
              :title="$t('displayViewer.slideshow')"
              @click="toggleSlideshow"
            ></v-list-item>
            <v-list-item
              prepend-icon="mdi-history"
              :base-color="tmActive ? 'warning' : undefined"
              :title="$t('displayViewer.timeMachine')"
              @click="toggleTimeMachine"
            ></v-list-item>
          </template>
        </v-list>
      </v-menu>

      <v-divider vertical class="mx-1"></v-divider>
      <v-btn v-if="!playInMenu" icon size="small" variant="text" :title="$t('displayViewer.slideshow')" @click="toggleSlideshow">
        <v-progress-circular
          v-if="slideshow"
          :model-value="slideProgress"
          size="24"
          width="2.5"
          color="primary"
        >
          <v-icon size="14">mdi-pause</v-icon>
        </v-progress-circular>
        <v-icon v-else>mdi-play</v-icon>
      </v-btn>
      <v-btn
        v-if="!playInMenu"
        icon
        size="small"
        variant="text"
        :color="tmActive ? 'warning' : undefined"
        :title="$t('displayViewer.timeMachine')"
        @click="toggleTimeMachine"
      >
        <v-icon>mdi-history</v-icon>
      </v-btn>
      <v-btn
        v-if="alarmBeep"
        icon
        size="small"
        variant="text"
        color="error"
        :title="withKey($t('displayViewer.silence'), 'F9')"
        @click="silenceBeep"
      >
        <v-icon>mdi-bell-off</v-icon>
      </v-btn>
      </div>

      <v-spacer></v-spacer>
      <span class="text-body-small mr-2 display-status">{{ statusMsg }}</span>
    </v-toolbar>

    <!-- Display update date/time, stacked (date over time); sits left of the alarm
         box when it is shown, otherwise moves all the way to the right -->
    <div
      v-show="clockShown"
      ref="clockEl"
      class="display-datetime"
      :class="{ 'text-warning': tmActive, 'dt-no-alarmbox': !alarmBoxVisible, 'dt-passive': barHidden }"
      :title="withKey($t('displayViewer.toggleToolbar'), 'F10') + '\n' + withKey($t('displayViewer.snapshot'), 'Shift+Enter')"
    >
      <div class="dd-date">{{ tmActive ? tmDate : clockDate }}</div>
      <div class="dd-time">{{ tmActive ? tmTimeStr : clockTime }}</div>
    </div>

    <!-- Time Machine controls -->
    <div v-if="tmActive" class="tm-bar" @keydown.esc.stop="exitTimeMachine">
      <div class="tm-row">
        <strong><v-icon size="small">mdi-history</v-icon> {{ $t('displayViewer.timeMachine') }}</strong>
        <div class="tm-fields">
          <input type="date" :value="tmDate" min="2013-01-01" :max="localDateStr(tmNow)"
            :aria-label="$t('eventsViewer.columns.date')" @change="editTime($event)" />
          <input type="time" step="1" :value="tmTimeStr" :aria-label="$t('eventsViewer.columns.time')"
            @change="editTime($event)" />
        </div>
        <div class="tm-steps" dir="ltr">
          <v-btn v-for="step in [-60, -1, 1, 60]" :key="step" size="small" variant="tonal"
            :disabled="step < 0 ? tmInstant <= tmMin : tmInstant >= tmNow.getTime()"
            @click="seek(tmInstant + step * 1000)">
            {{ step < 0 ? '−' : '+' }}{{ Math.abs(step) === 60 ? '1 min' : '1 s' }}
          </v-btn>
        </div>
        <div class="tm-playback">
          <v-btn class="tm-play" size="small" variant="flat"
            :icon="tmPlaying ? 'mdi-pause' : 'mdi-play'"
            :aria-label="tmPlayLabel" :title="tmPlayLabel"
            :disabled="!tmPlaying && (!validStep || tmInstant >= tmNow.getTime() || !tmResult)"
            @click="togglePlayback" />
          <label>{{ $t('displayViewer.tmStep') }}
            <input type="number" min="1" step="1" v-model.number="tmStep" :aria-invalid="!validStep" /> s
          </label>
          <label>{{ $t('displayViewer.tmEvery') }}
            <select v-model.number="tmInterval">
              <option v-for="seconds in [0.5, 1, 2, 5, 10, 30, 60]" :key="seconds" :value="seconds">
                {{ seconds }} s
              </option>
            </select>
          </label>
        </div>
        <span role="status" class="tm-status">
          <template v-if="!tmResult">
            <v-progress-circular indeterminate size="14" width="2" /> {{ $t('displayViewer.tmLoading') }}
          </template>
          <template v-else-if="tmResult.failed">{{ $t('common.error') }}</template>
          <template v-else-if="!tmResult.found">{{ $t('tabularViewer.noData') }}</template>
          <template v-else>{{ $t('displayViewer.tmPoints', tmResult) }}</template>
        </span>
        <v-btn size="small" icon="mdi-refresh" variant="text" :title="$t('common.refresh')"
          :aria-label="$t('common.refresh')" @click="seek(tmInstant)" />
        <v-btn class="tm-live" size="small" variant="flat" :title="withKey($t('displayViewer.timeMachineExit'), 'Esc')"
          @click="exitTimeMachine">
          {{ $t('displayViewer.timeMachineExit') }}
        </v-btn>
      </div>
      <div class="tm-track" dir="ltr">
        <span>{{ hms(tmStart) }}</span>
        <input type="range" :min="tmStart" :max="tmEnd" step="1000" :value="tmInstant"
          :aria-label="$t('displayViewer.timeMachine')" :aria-valuetext="tmDate + ' ' + tmTimeStr"
          @input="seek($event.target.valueAsNumber)" />
        <span v-if="tmDate !== localDateStr(tmNow)">{{ hms(tmEnd) }}</span>
      </div>
    </div>

    <!-- SVG mount -->
    <div ref="svgContainer" class="svg-container" :class="{ 'tm-pending': tmActive && !tmResult }" @wheel.prevent="onWheel"></div>

    <!-- Point Info + Command dialogs (shared component) -->
    <PointInfoDialog v-if="infoOpen" :key="infoKey" ref="pointInfoRef" v-model="infoOpen"
      :point-key="infoKey" :anchor="infoAnchor" :direct-command="directCommand" @saved="onPointSaved" />

    <!-- Beep sounds -->
    <audio ref="criticalSound" src="/sounds/critical.wav"></audio>
    <audio ref="nonCriticalSound" src="/sounds/noncritical.wav"></audio>
  </v-container>
</template>

<script setup>
import { ref, defineAsyncComponent, computed, watch, inject, nextTick, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { loadViewersConfig, getViewersConfig } from '../lib/viewersConfig'
import { onAccessDenied, writeAck } from '../lib/opcClient'
import { OpcAcknowledge, OpcStatusCodes } from '../lib/opcCodes'
import { userHasRight, withKey } from '../lib/viewerHelpers'
import { SageEngine } from '../lib/sage/sageEngine'
import { ALARM_BOX_WIDTH_PX } from '../lib/sage/sageAlarmBox'
import { loadScreenList, screenUrl } from '../lib/screenList'

const PointInfoDialog = defineAsyncComponent(() => import('./PointInfoDialog.vue'))

const router = useRouter()
const route = router.currentRoute

const svgContainer = ref(null)
const screenItems = ref([])
const selectedScreen = ref('')
const alarmBeep = ref(0)
const statusMsg = ref('')
const clockDate = ref('')
const clockTime = ref('')
const alarmBoxShown = ref(false)
const rootEl = ref(null)
const slideshow = ref(false)
const slideProgress = ref(0) // 0-100, time elapsed toward the next slideshow advance
// ?embed=1 (hover preview, #foreign_object): no side panel and no toolbar
const embedded = inject('embedded', ref(false))
const barHidden = ref(embedded.value)

// --- Toolbar fitting ---
// The alarm box and the clock sit over the toolbar's right end. When the page
// is too narrow for everything, fitBar raises `compact` one level at a time
// until the toolbar fits:
//   1 hide the alarm box   2 narrow the screen list   3 pan buttons -> menu
//   4 zoom buttons -> menu  5 hide the clock   6 slideshow / Time Machine -> menu,
//     narrowest screen list
const BAR_PAD_PX = 8
const CLOCK_GAP_PX = 16 // clock to toolbar content and to the alarm box
const STATUS_MIN_PX = 8
const MAX_COMPACT = 6
const toolsEl = ref(null)
const clockEl = ref(null)
const compact = ref(0)
const clockWidth = ref(70)
const alarmBoxVisible = computed(() => alarmBoxShown.value && (barHidden.value || compact.value < 1))
const clockShown = computed(() => barHidden.value || compact.value < 5)
const selectWidth = computed(() => (compact.value < 2 ? 280 : compact.value < 6 ? 180 : 120))
const playInMenu = computed(() => compact.value >= 6)
const zoomActions = [
  { op: 'in', icon: 'mdi-magnify-plus', label: 'displayViewer.zoomIn', key: '+' },
  { op: 'out', icon: 'mdi-magnify-minus', label: 'displayViewer.zoomOut', key: '-' },
]
const panActions = [
  { op: 'up', icon: 'mdi-arrow-up', label: 'displayViewer.panUp', key: '↑' },
  { op: 'down', icon: 'mdi-arrow-down', label: 'displayViewer.panDown', key: '↓' },
  { op: 'left', icon: 'mdi-arrow-left', label: 'displayViewer.panLeft', key: '←' },
  { op: 'right', icon: 'mdi-arrow-right', label: 'displayViewer.panRight', key: '→' },
  { op: 'center', icon: 'mdi-image-filter-center-focus', label: 'displayViewer.center', key: 'Home' },
]
const inlineViewActions = computed(() => [
  ...(compact.value < 4 ? zoomActions : []),
  ...(compact.value < 3 ? panActions : []),
])
const menuViewActions = computed(() => [
  ...(compact.value >= 4 ? zoomActions : []),
  ...(compact.value >= 3 ? panActions : []),
])
// room kept free at the toolbar's right end for the clock and the alarm box
const barReserve = computed(
  () =>
    (alarmBoxVisible.value ? ALARM_BOX_WIDTH_PX : 0) +
    (clockShown.value ? clockWidth.value + CLOCK_GAP_PX : BAR_PAD_PX)
)

let fitSeq = 0
async function fitBar() {
  const seq = ++fitSeq
  const root = rootEl.value?.$el
  if (!root || barHidden.value) {
    compact.value = 0
    return
  }
  const width = root.clientWidth
  for (let level = 0; level <= MAX_COMPACT; level++) {
    compact.value = level
    await nextTick()
    if (seq !== fitSeq || disposed) return // a newer fit took over
    if (clockShown.value && clockEl.value && clockEl.value.offsetWidth)
      clockWidth.value = clockEl.value.offsetWidth
    const needed = BAR_PAD_PX + (toolsEl.value?.scrollWidth || 0) + STATUS_MIN_PX + barReserve.value
    if (needed <= width) return
  }
}
let barObserver = null

const infoOpen = ref(false)
const directCommand = ref(false)
const infoKey = ref(0)
const infoAnchor = ref(null)
const pointInfoRef = ref(null)

// --- Time Machine (historical replay) ---
const tmActive = ref(false)
const tmMin = new Date(2013, 0, 1).getTime()
const tmNow = ref(new Date())
const tmInstant = ref(Date.now())
const tmResult = ref(null)
let tmDebounce = null
let tmClock = null
const tmDate = computed(() => localDateStr(new Date(tmInstant.value)))
const hms = (ms) => new Date(ms).toTimeString().slice(0, 8)
const tmTimeStr = computed(() => hms(tmInstant.value))
const tmStart = computed(() => new Date(tmInstant.value).setHours(0, 0, 0, 0))
const tmEnd = computed(() => Math.min(new Date(tmInstant.value).setHours(23, 59, 59, 0), tmNow.value.getTime()))
const { t } = useI18n()
const tmPlaying = ref(false)
const tmStep = ref(60)
const tmInterval = ref(2)
const validStep = computed(() => Number.isSafeInteger(tmStep.value) && tmStep.value > 0)
const tmPlayLabel = computed(() => t(tmPlaying.value ? 'displayViewer.tmPause' : 'displayViewer.tmPlay'))
let playbackTimer = null

function pausePlayback() {
  clearTimeout(playbackTimer)
  tmPlaying.value = false
}

function advancePlayback() {
  const next = tmInstant.value + tmStep.value * 1000
  seek(next, true)
  if (next >= tmNow.value.getTime()) pausePlayback()
}

function togglePlayback() {
  if (tmPlaying.value) return pausePlayback()
  tmPlaying.value = true
  advancePlayback()
}

// Schedule only after the previous snapshot and all plots have finished.
function schedulePlayback() {
  clearTimeout(playbackTimer)
  if (!tmPlaying.value || !tmResult.value) return
  if (tmResult.value.failed) return pausePlayback()
  playbackTimer = setTimeout(advancePlayback, tmInterval.value * 1000)
}

watch(tmInterval, schedulePlayback)
watch(tmStep, () => {
  if (!validStep.value) pausePlayback()
})

function updateNow() {
  tmNow.value = new Date(Math.floor(Date.now() / 1000) * 1000)
}

function editTime({ target }) {
  const isDate = target.type === 'date'
  if (target.value && target.validity.valid) {
    const date = isDate ? target.value : tmDate.value
    const time = isDate ? tmTimeStr.value : target.value
    seek(new Date(date + 'T' + time).getTime())
  }
  target.value = isDate ? tmDate.value : tmTimeStr.value
}

function localDateStr(d) {
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

function toggleTimeMachine() {
  if (tmActive.value) {
    exitTimeMachine()
    return
  }
  if (!engine) return
  if (slideshow.value) toggleSlideshow()
  tmActive.value = true
  updateNow()
  tmClock = setInterval(updateNow, 1000)
  engine.enterTimeMachine()
  seek(tmNow.value.getTime())
}

function exitTimeMachine() {
  pausePlayback()
  tmActive.value = false
  clearInterval(tmClock)
  clearTimeout(tmDebounce)
  if (engine) engine.exitTimeMachine()
}

function seek(ms, playback = false) {
  if (!playback) pausePlayback()
  if (!Number.isFinite(ms) || !engine || !tmActive.value) return
  updateNow()
  tmInstant.value = Math.min(tmNow.value.getTime(), Math.max(tmMin, ms))
  tmResult.value = null
  engine.prepareReplay(new Date(tmInstant.value))
  clearTimeout(tmDebounce)
  tmDebounce = setTimeout(async () => {
    const result = await engine.gotoTime()
    if (result) {
      tmResult.value = result
      schedulePlayback()
    }
  }, playback ? 0 : 180)
}

const criticalSound = ref(null)
const nonCriticalSound = ref(null)

let engine = null
let beepTimer = null
// set on unmount: async work still running then must not start timers again
let disposed = false
let slideTimer = null
let slideStart = 0

async function openPoint(key, pos, action) {
  if (action === 'ack') {
    if (!userHasRight('ackAlarms')) return
    try {
      const response = await writeAck({ pointId: key, action: OpcAcknowledge.AckOneAlarm })
      const result = response?.Body?.ResponseHeader?.ServiceResult
      if (result !== OpcStatusCodes.Good && result !== OpcStatusCodes.GoodNoData)
        statusMsg.value = t('common.error')
    } catch {
      statusMsg.value = t('common.error')
    }
    return
  }
  directCommand.value = action === 'command'
  infoKey.value = key
  infoAnchor.value = pos || null
  infoOpen.value = true
}

// clear the selected-object highlight when the dialog closes
watch(infoOpen, (open) => {
  if (!open && engine) engine.clearHighlight()
})

// after the dialog writes properties (e.g. a blocking annotation), re-read that
// point's full info so the pinned-annotation badge appears without a reload
function onPointSaved(key) {
  if (engine) engine.refreshPoint(key)
}

function loadScreenByRef(ref, svgText) {
  const url = screenUrl(ref)
  if (!url || !engine) return
  selectedScreen.value = matchItemValue(ref)
  loadedScreenRef = ref
  pausePlayback()
  engine.loadScreen(url, { svgText }).then(() => {
    if (!disposed && tmActive.value && loadedScreenRef === ref) seek(tmInstant.value)
  }).catch((e) => (statusMsg.value = e.message))
  // reflect in route without reload
  router.replace({
    path: '/display-viewer',
    query: embedded.value ? { screen: ref, embed: '1' } : { screen: ref },
  })
}

// the screen was changed from outside by the URL, e.g. an events viewer
// notification click reusing this window (no remount on a query-only change)
let loadedScreenRef = null
watch(
  () => route.value.query.screen,
  (ref) => {
    if (ref && ref !== loadedScreenRef) loadScreenByRef(ref)
  }
)

// Map a loose ref to a dropdown item value when possible
function matchItemValue(ref) {
  const found = screenItems.value.find(
    (it) => it.value === ref || it.value.endsWith('/' + ref) || it.value.endsWith('/' + ref + '.svg')
  )
  return found ? found.value : ref
}

function onSelectScreen(val) {
  loadScreenByRef(val)
}

function navAdjacent(dir) {
  if (screenItems.value.length === 0) return
  const idx = screenItems.value.findIndex((it) => it.value === selectedScreen.value)
  const next = idx + dir
  if (next >= 0 && next < screenItems.value.length) loadScreenByRef(screenItems.value[next].value)
}

function zp(op) {
  if (engine) engine.zoomPan(op)
}
function onWheel(ev) {
  if (engine) engine.wheelZoom(ev)
}

// advance to the next screen, wrapping to the first at the end (loop)
function slideAdvance() {
  if (screenItems.value.length === 0) return
  const idx = screenItems.value.findIndex((it) => it.value === selectedScreen.value)
  const next = (idx + 1) % screenItems.value.length
  loadScreenByRef(screenItems.value[next].value)
}

// drive the slideshow: fill the ring over the interval, then load the next screen
function slideTick() {
  const interval = (getViewersConfig().ScreenViewer_SlideShowInterval || 10) * 1000
  const elapsed = Date.now() - slideStart
  if (elapsed >= interval) {
    slideStart = Date.now()
    slideProgress.value = 0
    slideAdvance()
  } else {
    slideProgress.value = Math.min(100, (elapsed / interval) * 100)
  }
}

function toggleSlideshow() {
  slideshow.value = !slideshow.value
  clearInterval(slideTimer)
  slideProgress.value = 0
  if (slideshow.value) {
    slideStart = Date.now()
    slideTimer = setInterval(slideTick, 100)
  }
}

function silenceBeep() {
  writeAck({ pointId: 0, action: OpcAcknowledge.SilenceBeep })
  alarmBeep.value = 0
}

// Jump to the Nth screen in the list (1-based, as in the legacy 1..0 shortcuts).
function selectScreenByIndex(n) {
  const it = screenItems.value[n - 1]
  if (it) loadScreenByRef(it.value)
}

// Jump to the screen whose title carries a "{X}" mnemonic matching the pressed key.
function selectScreenByLetter(ch) {
  const up = ch.toUpperCase()
  const it = screenItems.value.find((i) => {
    const p = i.title.indexOf('{')
    return p !== -1 && (i.title.charAt(p + 1) || '').toUpperCase() === up
  })
  if (it) {
    loadScreenByRef(it.value)
    return true
  }
  return false
}

// Toggle the top toolbar to maximize the screen area (legacy hideShowBar / F10 / numpad*).
function hideShowBar() {
  barHidden.value = !barHidden.value
}

// Serialize the current SVG and open it in a new window so it can be saved (legacy shift+enter).
function snapshotSvg() {
  if (!engine || !engine.svgEl) return
  const blob = new Blob([new XMLSerializer().serializeToString(engine.svgEl)], {
    type: 'image/svg+xml',
  })
  const url = URL.createObjectURL(blob)
  window.open(url, 'SVG Snapshot')
}

function onKeydown(e) {
  const tag = (e.target && e.target.tagName) || ''
  if (tag === 'INPUT' || tag === 'SELECT' || tag === 'TEXTAREA' || (e.target && e.target.isContentEditable)) return

  // Escape: close the command dialog first (it's :persistent here, so it won't
  // close itself), then leave Time Machine, then close the point-info dialog.
  if (e.key === 'Escape') {
    if (pointInfoRef.value && pointInfoRef.value.commandOpen) {
      pointInfoRef.value.closeCommand()
    } else if (tmActive.value) {
      exitTimeMachine()
    } else {
      infoOpen.value = false
    }
    return
  }

  // F9: silence the alarm beep.
  if (e.key === 'F9') {
    silenceBeep()
    e.preventDefault()
    return
  }

  // F10 or numpad * : hide/show the toolbar.
  if (e.key === 'F10' || e.code === 'NumpadMultiply') {
    hideShowBar()
    e.preventDefault()
    return
  }

  // Shift+Enter: open a saveable SVG snapshot of the current screen.
  if (e.key === 'Enter' && e.shiftKey) {
    snapshotSvg()
    e.preventDefault()
    return
  }

  // Zoom / pan (numpad + main keys). Skip when a modifier is held so the legacy
  // point-navigation chords (shift/ctrl + arrows) don't get hijacked into panning.
  if (!e.shiftKey && !e.ctrlKey && !e.altKey && !e.metaKey) {
    switch (e.code) {
      case 'NumpadAdd':
      case 'Numpad9':
        zp('in')
        e.preventDefault()
        return
      case 'NumpadSubtract':
      case 'Numpad3':
        zp('out')
        e.preventDefault()
        return
      case 'ArrowUp':
      case 'Numpad8':
        zp('up')
        e.preventDefault()
        return
      case 'ArrowDown':
      case 'Numpad2':
        zp('down')
        e.preventDefault()
        return
      case 'ArrowLeft':
      case 'Numpad4':
        zp('left')
        e.preventDefault()
        return
      case 'ArrowRight':
      case 'Numpad6':
        zp('right')
        e.preventDefault()
        return
      case 'Home':
      case 'Numpad5':
      case 'Numpad7':
        zp('center')
        e.preventDefault()
        return
      default:
        break
    }
    // '+' / '-' on the main row also zoom (numpad handled above via e.code).
    if (e.key === '+') {
      zp('in')
      return
    }
    if (e.key === '-') {
      zp('out')
      return
    }
  }

  // Screen navigation: ',' previous, '.' next (main keys, no modifiers).
  if (!e.shiftKey && !e.ctrlKey && !e.altKey && !e.metaKey) {
    if (e.key === ',') {
      navAdjacent(-1)
      return
    }
    if (e.key === '.') {
      navAdjacent(1)
      return
    }
    // Digits 1..9 / 0 select the 1st..9th / 10th screen in the list.
    if (e.code && e.code.startsWith('Digit')) {
      const d = e.code.slice(5)
      selectScreenByIndex(d === '0' ? 10 : Number(d))
      return
    }
    // Letter mnemonics from "{X}" in the screen titles.
    if (e.key.length === 1 && /[a-zA-Z]/.test(e.key)) {
      selectScreenByLetter(e.key)
    }
  }
}

onMounted(async () => {
  onAccessDenied(() => router.push('/login'))
  const entry = route.value
  const svgText = entry.meta.svgText
  delete entry.meta.svgText
  const screens = loadScreenList()
  const cfg = await (entry.meta.viewerConfig || loadViewersConfig())
  if (disposed) return

  engine = new SageEngine({
    container: svgContainer.value,
    cfg,
    onOpenPoint: openPoint,
    onAlarmBeep: (v) => (alarmBeep.value = v),
    onStatus: (m) => (statusMsg.value = m),
    onScreenLink: (screen) => loadScreenByRef(screen),
    // update the displayed date/time only on a data refresh, using the server time
    onUpdateTime: (d) => {
      clockDate.value = d.toLocaleDateString()
      clockTime.value = d.toLocaleTimeString()
    },
    onAlarmBox: (visible) => (alarmBoxShown.value = visible),
    alarmBoxHost: rootEl.value?.$el || null,
    substitutedText: t('tabularViewer.quality.substituted'),
  })

  const { screen, SELTELA, SVGFILE } = route.value.query
  const initial = screen || SELTELA || SVGFILE
  if (initial) loadScreenByRef(initial, route.value === entry ? svgText : null)

  window.addEventListener('keydown', onKeydown)
  if (typeof ResizeObserver !== 'undefined' && rootEl.value?.$el) {
    barObserver = new ResizeObserver(() => fitBar())
    barObserver.observe(rootEl.value.$el)
  }
  fitBar()

  // Only the default screen needs the menu. A link may have changed while
  // the server was resolving the display list, so match the current selection.
  const items = await screens
  if (disposed) return
  screenItems.value = items
  if (loadedScreenRef) selectedScreen.value = matchItemValue(loadedScreenRef)
  else if (items.length) loadScreenByRef(items[0].value)
})

watch(alarmBeep, (active) => {
  clearInterval(beepTimer)
  if (!active || disposed) return
  beepTimer = setInterval(() => {
    if (alarmBeep.value && nonCriticalSound.value) nonCriticalSound.value.play().catch(() => {})
  }, 1500)
})

// toolbar contents or the alarm box changed: fit again
watch([tmActive, alarmBoxShown, alarmBeep, barHidden, () => clockDate.value.length], () => fitBar())

onUnmounted(() => {
  disposed = true
  pausePlayback()
  if (barObserver) barObserver.disconnect()
  if (engine) engine.dispose()
  clearInterval(beepTimer)
  clearInterval(slideTimer)
  clearTimeout(tmDebounce)
  clearInterval(tmClock)
  window.removeEventListener('keydown', onKeydown)
})
</script>

<style scoped>
.display-root {
  position: relative; /* holds the alarm box (top right) */
  height: 100vh;
  display: flex;
  flex-direction: column;
  /* The mimic is operated by mouse/keyboard, not read as a document — keep
     panning, double-clicks and shortcuts from selecting labels/SVG text. */
  user-select: none;
  -webkit-user-select: none;
}
.svg-container {
  flex: 1 1 auto;
  overflow: hidden;
  position: relative;
}
/* Show the incoming layout without presenting authored values as live. */
.svg-container[inert] :deep(> svg) {
  filter: blur(3px) saturate(0.65);
  opacity: 0.85;
}
.svg-container :deep(svg) {
  width: 100%;
  height: 100%;
}
.tm-bar {
  container-type: inline-size;
  flex: 0 0 auto;
  padding: 6px 12px;
  background: var(--tm-bg, #225c47);
  color: white;
  font-size: 0.82rem;
  font-variant-numeric: tabular-nums;
  max-height: 48vh;
  overflow: auto;
}
.tm-row, .tm-playback, .tm-fields, .tm-steps, .tm-track, .tm-status {
  display: flex;
  align-items: center;
  gap: 6px;
}
.tm-row {
  flex-wrap: wrap;
  gap: 5px 10px;
}
@container (max-width: 580px) {
  .tm-row strong { order: -2; }
  .tm-live { order: -1; margin-inline-start: auto; }
  .tm-fields, .tm-steps { flex: 1 0 100%; }
  .tm-fields input, .tm-steps :deep(.v-btn) { flex: 1; }
  .tm-status { margin-inline-end: auto; }
}
.tm-playback {
  flex-wrap: wrap;
  gap: 8px;
}
.tm-playback label {
  white-space: nowrap;
}
.tm-playback input {
  width: 72px;
}
.tm-playback input[aria-invalid="true"] {
  outline: 2px solid #ffb74d;
}
.tm-fields input, .tm-playback input, .tm-playback select {
  color-scheme: light;
  color: #152c24;
  background: white;
  padding: 3px 5px;
  border-radius: 4px;
  min-width: 0;
  height: 30px;
}
.tm-steps :deep(.v-btn) {
  min-width: 44px;
  padding-inline: 8px;
  text-transform: none;
  letter-spacing: normal;
}
.tm-status {
  margin-inline-start: auto;
}
.tm-track {
  margin-top: 4px;
  font: 12px monospace;
}
.tm-track input {
  flex: 1;
  min-width: 40px;
  height: 24px;
  accent-color: #ffcf75;
  cursor: ew-resize;
}
.tm-pending {
  pointer-events: none;
}
/* the toolbar's padding-right (barReserve) keeps the status text clear of the
   clock and of the alarm box, which sit over the toolbar's right end */
.bar-tools {
  display: flex;
  align-items: center;
  flex: 0 0 auto;
}
.bar-select {
  flex: 0 0 auto;
}
/* hidden to give the toolbar room (fitBar) */
.display-root.alarmbox-off :deep(.sage-alarm-box) {
  display: none !important;
}
.display-status {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* Display update date/time — stacked, anchored just left of the alarm box
   (alarm box is fixed at top:0, right:0, width 372), inside the toolbar row. */
.display-datetime {
  position: fixed;
  top: 4px;
  right: 380px;
  z-index: 7;
  text-align: right;
  line-height: 1.05;
  /* hover only: the hint lists the F10 and Shift+Enter shortcuts */
  cursor: default;
  user-select: none;
  font-family: tahoma, sans-serif;
  /* follow the theme like the rest of the toolbar text */
  color: rgb(var(--v-theme-on-surface));
}
/* over the display while the toolbar is hidden: let clicks reach the points */
.display-datetime.dt-passive {
  pointer-events: none;
}
.display-datetime .dd-date {
  font-size: 10px;
  opacity: 0.9;
}
.display-datetime .dd-time {
  font-size: 15px;
  font-weight: 700;
}
/* no alarm box -> use the full right edge */
.display-datetime.dt-no-alarmbox {
  right: 8px;
}
</style>
