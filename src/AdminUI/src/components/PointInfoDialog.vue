<template>
  <div>
    <!-- Point Info dialog -->
    <!-- Anchored (display viewer) dialogs are :persistent so the page's own Esc
         handler controls the close order; a click outside still dismisses the
         topmost dialog only (Vuetify reports click:outside to the top overlay). -->
    <v-dialog v-if="!commandOnly" v-model="open" max-width="520" scrollable :content-class="cornerClass" :persistent="anchor !== null" no-click-animation @click:outside="open = false">
      <v-card v-if="info.point">
        <v-card-title class="text-body-large">
          {{ info.point.key }} : {{ info.point.tag }}
        </v-card-title>
        <v-card-subtitle>{{ info.point.station }} - {{ info.point.descr }}</v-card-subtitle>
        <v-card-text>
          <div class="mb-2">
            <b>{{ $t('tabularViewer.dlg.value') }}:</b> {{ info.point.valueStr }}
          </div>
          <div class="mb-2">
            <b>{{ $t('tabularViewer.dlg.quality') }}:</b> {{ info.qualityText }}
          </div>

          <template v-if="info.isAnalog">
            <div v-if="rangeLabel" class="mb-2">
              <b>{{ $t('tabularViewer.dlg.alarmRange') }}:</b> {{ rangeLabel }}
            </div>
            <!-- out-of-range alarm limits, from the most severe high to the most severe low -->
            <v-row dense class="mb-0">
              <v-col v-for="k in limitFields" :key="k" cols="6" class="py-1">
                <v-text-field v-model="info.limits[k]" :label="$t('tabularViewer.dlg.' + k)" type="number" density="compact" variant="outlined" hide-details :disabled="!userHasRight('enterLimits')"></v-text-field>
              </v-col>
            </v-row>
            <v-text-field v-model="info.hysteresis" :label="$t('tabularViewer.dlg.hysteresis')" type="number" density="compact" variant="outlined" hide-details class="mb-2 mt-1" :disabled="!userHasRight('enterLimits')"></v-text-field>
            <div v-if="limitsError" class="text-error text-body-small mb-2">
              {{ $t('tabularViewer.dlg.limitsOrder') }}
            </div>
          </template>

          <v-textarea v-model="info.annotation" :label="$t('tabularViewer.dlg.annotation')" rows="2" density="compact" variant="outlined" hide-details class="mb-2" :disabled="!userHasRight('enterAnnotations')" @update:model-value="updateCommandBlocked"></v-textarea>
          <v-textarea v-model="info.notes" :label="$t('tabularViewer.dlg.notes')" rows="2" density="compact" variant="outlined" hide-details class="mb-2" :disabled="!userHasRight('enterNotes')"></v-textarea>
          <v-checkbox v-model="info.alarmDisabled" :label="$t('tabularViewer.dlg.alarmDisabled')" density="compact" hide-details :disabled="!userHasRight('disableAlarms')"></v-checkbox>

          <!-- Manual value entry / substitution of a process value -->
          <template v-if="info.canSubstitute">
            <v-checkbox v-model="info.substituted" :label="$t('tabularViewer.dlg.substituteValue')" density="compact" hide-details></v-checkbox>
            <div v-if="info.point.substituted && !info.substituted" class="text-body-small mb-2">
              {{ $t('tabularViewer.dlg.substitutionEnds') }}
            </div>
          </template>
          <template v-if="info.canEnterManual || (info.canSubstitute && info.substituted)">
            <v-text-field v-if="info.isAnalog" v-model="info.newValue" :label="$t(info.canSubstitute ? 'tabularViewer.dlg.substituteWith' : 'tabularViewer.dlg.manualValue')" type="number" density="compact" variant="outlined" hide-details class="mb-2"></v-text-field>
            <v-radio-group v-else v-model="info.newValue" inline hide-details density="compact">
              <v-radio :label="info.point.stateTextTrue" :value="1"></v-radio>
              <v-radio :label="info.point.stateTextFalse" :value="0"></v-radio>
            </v-radio-group>
          </template>

          <div v-if="info.commandBlocked" class="text-error text-body-small mt-1">
            {{ $t('tabularViewer.dlg.blockedByAnnotation') }}
          </div>
        </v-card-text>
        <v-card-actions>
          <v-btn
            v-if="info.point.commandKey"
            color="primary"
            variant="tonal"
            :disabled="!userHasRight('sendCommands') || info.commandBlocked"
            @click="openCommand(info.point.commandKey)"
          >
            {{ $t('tabularViewer.dlg.command') }}
          </v-btn>
          <v-btn v-if="canSuppressPoint" variant="text" @click="suppressOpen = true">{{ $t('suppression.shelve') }}</v-btn>
          <v-btn variant="text" @click="openTrend(info.point)">{{ $t('tabularViewer.dlg.trend') }}</v-btn>
          <v-btn variant="text" @click="openCurves(info.point)">{{ $t('tabularViewer.dlg.curves') }}</v-btn>
          <v-spacer></v-spacer>
          <v-btn color="success" variant="tonal" :disabled="limitsError || valueMissing" @click="saveProperties">{{ $t('common.save') }}</v-btn>
          <v-btn variant="text" @click="open = false">{{ $t('common.cancel') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <SuppressPointDialog v-if="suppressOpen" v-model="suppressOpen" :point-key="Number(info.point.key)" :tag="info.point.tag"
      @saved="onSuppressed" />

    <!-- Command dialog -->
    <v-dialog v-model="command.open" max-width="440" scrollable :content-class="cmdContentClass" :persistent="anchor !== null" no-click-animation @click:outside="closeCommand">
      <v-card v-if="command.point">
        <v-card-title class="text-body-large">{{ $t('tabularViewer.cmd.title') }}</v-card-title>
        <v-card-subtitle>{{ command.point.station }} - {{ command.point.descr }}</v-card-subtitle>
        <v-card-text>
          <div class="mb-2 text-body-small">{{ command.cmdTag }}</div>
          <template v-if="command.cmdType === 'digital'">
            <v-radio-group v-model="command.value" hide-details density="compact">
              <v-radio :label="command.stateTextTrue" :value="1"></v-radio>
              <v-radio :label="command.stateTextFalse" :value="0"></v-radio>
            </v-radio-group>
          </template>
          <template v-else-if="command.cmdType === 'analog'">
            <v-text-field v-model="command.value" :label="$t('tabularViewer.cmd.value')" type="number" density="compact" variant="outlined" hide-details></v-text-field>
          </template>
          <template v-else>
            <v-text-field v-model="command.value" :label="$t('tabularViewer.cmd.value')" density="compact" variant="outlined" hide-details></v-text-field>
          </template>
          <div class="mt-2 text-body-small">{{ $t('tabularViewer.cmd.ackStatus') }}: <b>{{ command.ackText }}</b></div>
        </v-card-text>
        <v-card-actions>
          <v-btn color="error" variant="tonal" :disabled="!userHasRight('sendCommands') || commandCooldown || (command.cmdType === 'digital' && command.value === undefined)" @click="executeCommand">
            {{ $t('tabularViewer.cmd.execute') }}
          </v-btn>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="closeCommand">{{ $t('common.cancel') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>

<script setup>
import { reactive, ref, computed, watch, onUnmounted, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import * as opc from '../lib/opcClient'
import { getViewersConfig } from '../lib/viewersConfig'
import { Flags } from '../lib/opcCodes'
import { userHasRight, storageAvailable, decodeQuality } from '../lib/viewerHelpers'
import { canSuppressAny } from '../lib/suppression'

const SuppressPointDialog = defineAsyncComponent(() => import('./SuppressPointDialog.vue'))

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  directCommand: Boolean,
  pointKey: { type: [Number, String], default: 0 },
  // {x,y} client coords of the clicked object; when set, the dialog pins to the
  // opposite corner (so the object stays visible) and drops the scrim.
  anchor: { type: Object, default: null },
})
const emit = defineEmits(['update:modelValue', 'saved'])

// Pin the dialog to the screen corner opposite the clicked object.
const cornerClass = computed(() => {
  const a = props.anchor
  if (!a) return ''
  const w = window.innerWidth || 1
  const h = window.innerHeight || 1
  const vert = a.y < h / 2 ? 'b' : 't' // click on top half -> dialog bottom
  const horz = a.x < w / 2 ? 'r' : 'l' // click on left half -> dialog right
  return 'pi-anchored pi-' + vert + horz
})

// When anchored (display viewer), pin the command dialog to the vertical half
// OPPOSITE the info dialog's corner — i.e. above or below it, whichever has more
// room — on the same horizontal side. (Info dialog sits opposite the click.)
const cmdContentClass = computed(() => {
  const a = props.anchor
  if (!a) return 'cmd-dialog'
  const w = window.innerWidth || 1
  const h = window.innerHeight || 1
  const infoVert = a.y < h / 2 ? 'b' : 't' // info dialog's vertical corner
  const infoHorz = a.x < w / 2 ? 'r' : 'l'
  const cmdVert = infoVert === 'b' ? 't' : 'b' // command goes to the roomier half
  return 'pi-anchored pi-' + cmdVert + infoHorz
})

const { t } = useI18n()
const cfg = () => getViewersConfig()
let infoTimer = null
let logCnt = 0

// Never let the info dialog close while the command dialog is open — selecting
// the command value, clicking its buttons, Esc, focus changes etc. all register
// as activity outside the info dialog. A short grace period after the command
// closes absorbs the same click that dismissed it (which would otherwise reach
// the info dialog's close path right after command.open flipped to false).
let cmdActiveUntil = 0
const open = computed({
  get: () => props.modelValue,
  set: (v) => {
    if (!v && (command.open || suppressOpen.value || Date.now() < cmdActiveUntil)) return
    emit('update:modelValue', v)
  },
})

const qmsg = () => ({
  failed: t('tabularViewer.quality.failed'),
  substituted: t('tabularViewer.quality.substituted'),
  calculated: t('tabularViewer.quality.calculated'),
  manual: t('tabularViewer.quality.manual'),
  neverUpdated: t('tabularViewer.quality.neverUpdated'),
  alarmed: t('tabularViewer.quality.alarmed'),
  inhibited: t('tabularViewer.quality.inhibited'),
  persistent: t('tabularViewer.quality.persistent'),
  frozen: t('tabularViewer.quality.frozen'),
  normal: t('tabularViewer.quality.normal'),
})

const info = reactive({
  point: null,
  qualityText: '',
  isAnalog: false,
  canEnterManual: false,
  canSubstitute: false,
  substituted: false,
  commandBlocked: false,
  limits: Object.fromEntries(
    [...opc.HiLimitFields, ...opc.LoLimitFields].map((k) => [k, ''])
  ),
  hysteresis: '',
  annotation: '',
  notes: '',
  alarmDisabled: false,
  newValue: undefined,
})
// shown in pairs: high levels left, low levels right, most severe first
const limitFields = [
  'hihihiLimit', 'lololoLimit',
  'hihiLimit', 'loloLimit',
  'hiLimit', 'loLimit',
]
// limits from the most severe low to the most severe high: the given ones
// must not decrease
const limitOrder = [...opc.LoLimitFields].reverse().concat(opc.HiLimitFields)
const limitsError = computed(() => {
  const given = limitOrder
    .map((k) => parseFloat(info.limits[k]))
    .filter((v) => !isNaN(v))
  return given.some((v, i) => i > 0 && v < given[i - 1])
})
// a new substitution needs its value
const valueMissing = computed(
  () =>
    info.canSubstitute &&
    info.substituted &&
    !info.point?.substituted &&
    isNaN(parseFloat(info.newValue))
)
const rangeLabel = computed(() =>
  info.point ? opc.alarmRangeLabel(info.point.alarmRange) : ''
)

const command = reactive({
  open: false,
  point: null,
  cmdKey: 0,
  cmdTag: '',
  cmdType: 'digital',
  stateTextTrue: 'ON',
  stateTextFalse: 'OFF',
  value: undefined,
  ackText: '',
  handle: null,
})
const commandOnly = ref(false)
const suppressOpen = ref(false)
const canSuppressPoint = computed(
  () =>
    ['digital', 'analog'].includes(info.point?.type) &&
    info.point.origin !== 'command' &&
    !String(info.point.tag).startsWith('_System.') &&
    canSuppressAny()
)
// the alarms may have been disabled: do not save the old state over it
function onSuppressed(key) {
  suppressOpen.value = false
  emit('saved', key)
  emit('update:modelValue', false)
}
const commandCooldown = ref(false)
let cooldownTimer = null

// Load the point whenever the dialog opens with a key
watch(
  () => [props.modelValue, props.pointKey, props.directCommand],
  ([isOpen, key], _, onCleanup) => {
    if (!isOpen || !key) return
    let stale = false
    onCleanup(() => {
      stale = true
      clearInterval(infoTimer)
    })
    commandOnly.value = props.directCommand
    loadPoint(key, () => stale).catch(() => {
      if (!stale()) emit('update:modelValue', false)
    })
  },
  { immediate: true }
)

async function loadPoint(pointKey, stale) {
  const pts = await opc.readPoints([pointKey], true, cfg())
  if (stale()) return
  if (!pts.length) return emit('update:modelValue', false)
  const p = pts[0]
  info.point = p
  info.isAnalog = (p.flags & Flags.ANALOG) !== 0
  info.qualityText = decodeQuality(p.flags, qmsg())
  for (const k of Object.keys(info.limits))
    info.limits[k] = isFinite(p[k]) ? p[k] : ''
  info.hysteresis = p.hysteresis ?? ''
  info.annotation = p.annotation || ''
  info.notes = p.notes || ''
  info.alarmDisabled = p.alarmDisabled
  info.newValue = undefined
  info.canEnterManual =
    p.manual && (userHasRight('enterManuals') || userHasRight('substituteValues'))
  // the server applies the same rules (services/substitution.js)
  info.canSubstitute =
    ['supervised', 'calculated'].includes(p.origin) &&
    ['digital', 'analog'].includes(p.type) &&
    userHasRight('substituteValues')
  info.substituted = p.substituted
  updateCommandBlocked()
  if (commandOnly.value) {
    if (p.commandKey && userHasRight('sendCommands') && !info.commandBlocked) {
      await openCommand(p.commandKey, stale)
      if (stale() || command.open) return
    }
    // No usable command: keep the point details and any blocking reason visible.
    commandOnly.value = false
  }
  clearInterval(infoTimer)
  infoTimer = setInterval(async () => {
    if (!props.modelValue || !info.point) return
    const upd = await opc.readPoints([info.point.key], true, cfg())
    if (!stale() && upd.length) {
      info.point.valueStr = upd[0].valueStr
      info.point.alarmRange = upd[0].alarmRange
      info.qualityText = decodeQuality(upd[0].flags, qmsg())
    }
  }, 2000)
}

function updateCommandBlocked() {
  info.commandBlocked =
    !!info.point?.commandKey &&
    (info.point.commandBlocked || info.annotation.trim() !== '')
}

async function saveProperties() {
  const p = info.point
  const hs = parseFloat(info.hysteresis)
  const propsToWrite = {
    annotation: info.annotation,
    hysteresis: isNaN(hs) ? 0 : hs,
    notes: info.notes,
  }
  // only when changed here: it can have changed meanwhile
  if (!!info.alarmDisabled !== !!p.alarmDisabled) propsToWrite.alarmDisabled = !!info.alarmDisabled
  // only an analog has limits; an empty limit is written as null (no limit)
  if (info.isAnalog)
    for (const k of Object.keys(info.limits)) {
      const v = parseFloat(info.limits[k])
      propsToWrite[k] = isNaN(v) ? null : v
    }
  if (info.canSubstitute && !info.substituted) {
    // gives the point back its source value
    if (p.substituted) propsToWrite.substituted = false
  } else if (
    (info.canSubstitute || info.canEnterManual) &&
    info.newValue !== undefined &&
    info.newValue !== ''
  ) {
    const nv = parseFloat(info.newValue)
    if (!isNaN(nv)) {
      propsToWrite.newValue = nv
      propsToWrite.substituted = true
    }
  }
  await opc.writeProperties({ pointKey: p.key, props: propsToWrite })
  updateCommandBlocked()
  emit('saved', p.key)
  open.value = false
}

async function openCommand(cmdKey, stale = () => false) {
  const pts = await opc.readPoints([cmdKey], true, cfg())
  if (stale() || !pts.length) return
  const c = pts[0]
  command.point = info.point || c
  command.cmdKey = cmdKey
  command.cmdTag = c.tag
  command.cmdType = c.type
  command.stateTextTrue = c.stateTextTrue || 'ON'
  command.stateTextFalse = c.stateTextFalse || 'OFF'
  command.value = c.type === 'digital' ? undefined : c.valueRaw
  command.ackText = ''
  command.handle = null
  clearTimeout(cooldownTimer)
  commandCooldown.value = false
  cmdActiveUntil = Infinity
  command.open = true
}

// Close the command dialog. Set the grace window SYNCHRONOUSLY (before
// command.open flips) so the very click that dismisses the command can't also
// dismiss the still-open info dialog — Vue's watcher would run too late.
function closeCommand() {
  cmdActiveUntil = Date.now() + 600
  command.open = false
  if (commandOnly.value) emit('update:modelValue', false)
}

async function executeCommand() {
  const isString = command.cmdType !== 'digital' && command.cmdType !== 'analog'
  let value = command.value
  if (!isString) value = parseFloat(value)
  command.ackText = '...'
  const res = await opc.writeCommand({ pointKey: command.cmdKey, value, isString })
  if (!res.ok) {
    command.ackText = t('common.error')
    return
  }
  command.handle = res.handle
  commandCooldown.value = true
  cooldownTimer = setTimeout(() => { commandCooldown.value = false }, 5000)
  logCommand(command.cmdKey, value)
  pollCommandAck()
}

async function pollCommandAck() {
  if (!command.open || !command.cmdKey) return
  const r = await opc.readCommandAck({ cmdKey: command.cmdKey, clientHandle: command.handle })
  switch (r.status) {
    case 'ok':
      command.ackText = t('tabularViewer.cmd.ok')
      break
    case 'waiting':
      command.ackText = '???'
      setTimeout(pollCommandAck, 1000)
      break
    case 'rejected':
      command.ackText = r.message
        ? t('tabularViewer.cmd.canceled') + ': ' + r.message
        : t('tabularViewer.cmd.rejected')
      break
    default:
      setTimeout(pollCommandAck, 1000)
  }
}

function logCommand(point, value) {
  if (!storageAvailable('localStorage')) return
  const stored = localStorage.getItem('lastlogcnt')
  if (stored !== null) logCnt = parseInt(stored)
  logCnt = (logCnt + 1) % 1000
  const idx = ('00' + logCnt).slice(-3)
  localStorage[idx] = new Date().toString() + ' Point:' + point + ' Value:' + value
  localStorage['lastlogcnt'] = logCnt
}

function openTrend(p) {
  window.open(
    '/#/trend-viewer?point=' + p.key + '&embed=1',
    'trend' + p.key,
    'height=480,width=900,resizable=yes'
  )
}
function openCurves(p) {
  const url =
    p.flags & Flags.ANALOG
      ? '/grafana/d/78X6BmvMk/json-scada-history-analog?var-point_tag=' + p.tag
      : '/grafana/d/LsXOaz47z/json-scada-history-digital?var-point_tag=' + p.tag
  window.open(url, 'History ' + p.tag, 'height=600,width=1000,resizable=yes')
}

// Release cooldown when command dialog closes
watch(() => command.open, (isOpen) => {
  if (isOpen) {
    cmdActiveUntil = Infinity
  } else {
    cmdActiveUntil = Date.now() + 500 // grace period so the closing click can't dismiss the info dialog
    clearTimeout(cooldownTimer)
    commandCooldown.value = false
  }
})

onUnmounted(() => {
  clearInterval(infoTimer)
  clearTimeout(cooldownTimer)
})

// Let the host (display viewer) close the command dialog from its global Esc
// handler — the command dialog is :persistent there, so it ignores its own Esc.
const commandOpen = computed(() => command.open)
defineExpose({ commandOpen, closeCommand })
</script>

<style>
/* Shift command dialog down so it doesn't cover info dialog's manual value field */
.cmd-dialog {
  transform: translateY(60px) !important;
}
/* Pin the point-info dialog to the screen corner opposite the clicked object,
   overriding the overlay's centering transform. */
.pi-anchored {
  position: fixed !important;
  transform: none !important;
  margin: 0 !important;
  max-height: calc(100vh - 64px) !important;
}
.pi-anchored.pi-tr {
  top: 56px !important;
  right: 8px !important;
  left: auto !important;
  bottom: auto !important;
}
.pi-anchored.pi-tl {
  top: 56px !important;
  left: 8px !important;
  right: auto !important;
  bottom: auto !important;
}
.pi-anchored.pi-br {
  bottom: 8px !important;
  right: 8px !important;
  top: auto !important;
  left: auto !important;
}
.pi-anchored.pi-bl {
  bottom: 8px !important;
  left: 8px !important;
  top: auto !important;
  right: auto !important;
}
</style>
