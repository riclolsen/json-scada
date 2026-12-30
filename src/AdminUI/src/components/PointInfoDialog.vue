<template>
  <div>
    <!-- Handle Escape inside each overlay before the viewer's global shortcuts. -->
    <v-dialog v-if="!commandOnly" v-model="open" max-width="540" scrollable
      :aria-label="info.point?.tag" :content-class="cornerClass"
      :persistent="anchor !== null" no-click-animation @keydown.esc.stop="closeInfo" @click:outside="open = false">
      <v-card v-if="info.point" class="point-card">
        <v-card-text>
          <PointDialogHeader :point="info.point" @close="closeInfo" />
          <div class="tools">
            <v-btn v-if="info.point.commandKey" color="primary" variant="tonal"
              :prepend-icon="commandBlocked ? 'mdi-lock-outline' : 'mdi-flash-outline'"
              :loading="loadingCommand" :disabled="saving || !userHasRight('sendCommands') || commandBlocked"
              @click="openCommand(info.point.commandKey)">
              {{ $t('tabularViewer.dlg.command') }}
            </v-btn>
            <v-btn variant="text" prepend-icon="mdi-chart-line" @click="openTrend(info.point)">
              {{ $t('tabularViewer.dlg.trend') }}
            </v-btn>
            <v-btn variant="text" prepend-icon="mdi-chart-timeline-variant" @click="openCurves(info.point)">
              {{ $t('tabularViewer.dlg.curves') }}
            </v-btn>
            <v-btn v-if="canSuppressPoint" :disabled="saving" variant="text" prepend-icon="mdi-bell-sleep-outline"
              @click="suppressOpen = true">{{ $t('suppression.shelve') }}</v-btn>
          </div>
          <div v-if="commandBlocked || commandLoadFailed" role="alert" class="notice text-error">
            <v-icon icon="mdi-alert-outline" size="18" />
            {{ $t(commandBlocked ? 'tabularViewer.dlg.blockedByAnnotation' : 'tabularViewer.serverFail') }}
          </div>

          <div class="fields notes">
            <v-textarea v-model="info.annotation" :label="$t('tabularViewer.dlg.annotation')"
              rows="2" density="compact" variant="outlined" hide-details
              :readonly="!userHasRight('enterAnnotations')" />
            <v-textarea v-model="info.notes" :label="$t('tabularViewer.dlg.notes')"
              rows="2" density="compact" variant="outlined" hide-details :readonly="!userHasRight('enterNotes')" />
          </div>

          <div v-if="info.isAnalog" class="fields limits">
            <v-text-field v-for="k in limitFields" :key="k" v-model="info.limits[k]"
              :label="k.replace('Limit', '').toUpperCase()" :title="$t('tabularViewer.dlg.' + k)"
              :aria-label="$t('tabularViewer.dlg.' + k)" :aria-labelledby="null"
              type="number" step="any" hide-spin-buttons
              density="compact" variant="outlined" persistent-placeholder placeholder="—" hide-details
              :readonly="!userHasRight('enterLimits')" />
          </div>
          <div class="fields settings">
            <v-text-field v-if="info.isAnalog" v-model="info.hysteresis" :label="$t('tabularViewer.dlg.hysteresis')"
              type="number" step="any" density="compact" variant="outlined" hide-details
              :readonly="!userHasRight('enterLimits')" />
            <v-checkbox v-model="info.alarmDisabled" :label="$t('tabularViewer.dlg.alarmDisabled')"
              density="compact" hide-details :disabled="!userHasRight('disableAlarms')" />
            <v-checkbox v-if="info.canSubstitute" v-model="info.substituted"
              :label="$t('tabularViewer.dlg.substituteValue')" density="compact" hide-details />
            <div v-if="info.canSubstitute && info.point.substituted && !info.substituted" class="text-body-small">
              {{ $t('tabularViewer.dlg.substitutionEnds') }}
            </div>
            <template v-if="info.canEnterManual || (info.canSubstitute && info.substituted)">
              <v-text-field v-if="info.isAnalog" v-model="info.newValue"
                :label="$t(info.canSubstitute ? 'tabularViewer.dlg.substituteWith' : 'tabularViewer.dlg.manualValue')"
                type="number" step="any" density="compact" variant="outlined" hide-details />
              <v-radio-group v-else v-model="info.newValue" inline hide-details density="compact" class="wide">
                <v-radio :label="info.point.stateTextTrue" :value="1" />
                <v-radio :label="info.point.stateTextFalse" :value="0" />
              </v-radio-group>
            </template>
          </div>
          <div v-if="limitsError" role="alert" class="notice text-error">
            {{ $t('tabularViewer.dlg.limitsOrder') }}
          </div>
        </v-card-text>
        <v-card-actions>
          <span v-if="saveFailed" role="alert" class="text-error text-body-small me-auto">
            {{ $t('tabularViewer.dlg.saveFailed') }}
          </span>
          <v-btn variant="text" @click="closeInfo">{{ $t(canEdit ? 'common.cancel' : 'common.close') }}</v-btn>
          <v-btn v-if="canEdit" color="primary" variant="flat" prepend-icon="mdi-check"
            :loading="saving" :disabled="loadingCommand || limitsError || valueMissing" @click="saveProperties">{{ $t('common.save') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <SuppressPointDialog v-if="suppressOpen" v-model="suppressOpen" :point-key="Number(info.point.key)" :tag="info.point.tag"
      @saved="onSuppressed" />

    <v-dialog :model-value="command.open" max-width="460" scrollable :content-class="cmdContentClass"
      :aria-label="$t('tabularViewer.cmd.title') + ' ' + command.cmdTag"
      :persistent="anchor !== null" no-click-animation @keydown.esc.stop="closeCommand" @update:model-value="closeCommand" @click:outside="closeCommand">
      <v-card v-if="info.point" class="point-card">
        <v-card-text>
          <PointDialogHeader :point="info.point" :command-tag="command.cmdTag"
            :command-key="command.cmdKey" @close="closeCommand" />
          <v-radio-group v-if="command.cmdType === 'digital'" v-model="command.value"
            :aria-label="$t('tabularViewer.cmd.value')" class="choices" inline hide-details density="compact">
            <v-radio v-for="value in [1, 0]" :key="value" :value="value"
              :label="value ? command.stateTextTrue : command.stateTextFalse"
              :class="{ selected: command.value === value }" />
          </v-radio-group>
          <v-text-field v-else v-model="command.value" class="mt-4" :label="$t('tabularViewer.cmd.value')"
            :type="command.cmdType === 'analog' ? 'number' : 'text'" :suffix="command.unit"
            step="any" density="compact" variant="outlined" hide-details />
          <div v-if="commandBlocked" role="alert" class="notice text-error">
            <v-icon icon="mdi-lock-outline" size="18" /> {{ $t('tabularViewer.dlg.blockedByAnnotation') }}
          </div>
          <div role="status">
            <div v-if="command.status" class="notice">
              <v-progress-circular v-if="command.status === 'pending'" indeterminate size="16" width="2" />
              <v-icon v-else-if="command.status === 'ok'" color="success" icon="mdi-check-circle-outline" size="18" />
              <v-icon v-else color="error" icon="mdi-alert-outline" size="18" />
              <span>{{ $t('tabularViewer.cmd.ackStatus') }} · {{ command.sentValue }} — <b>{{ command.ackText }}</b></span>
            </div>
          </div>
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" @click="closeCommand">{{ $t('common.cancel') }}</v-btn>
          <v-btn color="error" variant="flat" prepend-icon="mdi-flash-outline"
            :disabled="!canExecute" @click="executeCommand">{{ $t('tabularViewer.cmd.execute') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>

<script setup>
import { reactive, ref, computed, watch, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import * as opc from '../lib/opcClient'
import { getViewersConfig } from '../lib/viewersConfig'
import { Flags, OpcStatusCodes } from '../lib/opcCodes'
import { userHasRight, storageAvailable } from '../lib/viewerHelpers'
import PointDialogHeader from './PointDialogHeader.vue'
import { canSuppressAny } from '../lib/suppression'

const SuppressPointDialog = defineAsyncComponent(() => import('./SuppressPointDialog.vue'))

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  directCommand: Boolean,
  pointKey: { type: [Number, String], default: 0 },
  // {x,y} client coords of the clicked object; when set, the dialog pins to the
  // opposite corner (so the object stays visible).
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
  if (!a) return ''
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

// Ignore an outside click bubbling through from the command overlay. Explicit
// Cancel, Escape and a successful save must still work immediately after it.
let cmdActiveUntil = 0
const open = computed({
  get: () => props.modelValue,
  set: (v) => {
    if (!v && Date.now() >= cmdActiveUntil) closeInfo()
  },
})
function closeInfo() {
  if (!command.open && !suppressOpen.value) emit('update:modelValue', false)
}

const saving = ref(false)
const saveFailed = ref(false)
// High and low limits share a column for each severity.
const limitFields = [...opc.HiLimitFields, ...opc.LoLimitFields]
const info = reactive({
  point: null,
  isAnalog: false,
  canEnterManual: false,
  canSubstitute: false,
  substituted: false,
  limits: Object.fromEntries(limitFields.map((k) => [k, ''])),
  hysteresis: '',
  annotation: '',
  notes: '',
  alarmDisabled: false,
  newValue: undefined,
})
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
const canEdit = computed(() => info.canSubstitute || info.canEnterManual ||
  (info.isAnalog && userHasRight('enterLimits')) || userHasRight('enterAnnotations') ||
  userHasRight('enterNotes') || userHasRight('disableAlarms'))
const commandBlocked = computed(() => !!info.point?.commandKey &&
  (info.point.commandBlocked || info.annotation.trim() !== ''))

const command = reactive({
  open: false,
  cmdKey: 0,
  cmdTag: '',
  cmdType: 'digital',
  stateTextTrue: 'ON',
  stateTextFalse: 'OFF',
  value: undefined,
  ackText: '',
  status: '',
  sentValue: '',
  unit: '',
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
const loadingCommand = ref(false)
const commandLoadFailed = ref(false)
const canExecute = computed(() => {
  if (!command.open || !userHasRight('sendCommands') || commandBlocked.value || commandCooldown.value)
    return false
  if (command.cmdType === 'digital') return command.value === 0 || command.value === 1
  if (command.cmdType === 'analog') return Number.isFinite(parseFloat(command.value))
  return true
})
let cooldownTimer = null
let ackTimer = null
let commandSeq = 0

function stopCommand() {
  commandSeq++
  clearTimeout(ackTimer)
  clearTimeout(cooldownTimer)
  commandCooldown.value = false
  loadingCommand.value = false
  command.open = false
}

// Load the point whenever the dialog opens with a key
watch(
  () => [props.modelValue, props.pointKey, props.directCommand],
  ([isOpen, key], _, onCleanup) => {
    if (!isOpen || !key) return
    let stale = false
    onCleanup(() => {
      stale = true
      clearInterval(infoTimer)
      stopCommand()
      info.point = null
    })
    saving.value = saveFailed.value = false
    cmdActiveUntil = 0
    commandLoadFailed.value = false
    commandOnly.value = props.directCommand
    loadPoint(key, () => stale).catch(() => {
      if (!stale) emit('update:modelValue', false)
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
  for (const k of limitFields)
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
  if (commandOnly.value) {
    if (p.commandKey && userHasRight('sendCommands') && !commandBlocked.value) {
      await openCommand(p.commandKey)
      if (stale()) return
    }
    // Fall back to details if the linked command isn't available.
    commandOnly.value = command.open
  }
  // The direct command shortcut also shows the supervised point's live state.
  let refreshing = false
  infoTimer = setInterval(async () => {
    if (refreshing) return
    refreshing = true
    const [update] = await opc.readPoints([p.key], true, cfg()).catch(() => [])
    refreshing = false
    if (stale()) return
    if (!update) {
      info.point.flags |= Flags.FAILED
      return
    }
    info.point.valueStr = update.valueStr
    info.point.alarmRange = update.alarmRange
    info.point.flags = update.flags
    info.point.commandBlocked = update.commandBlocked || !!update.annotation.trim()
  }, 2000)
}

async function saveProperties() {
  if (saving.value || !canEdit.value || limitsError.value || valueMissing.value) return
  saving.value = true
  saveFailed.value = false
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
    for (const k of limitFields) {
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
  const result = await opc.writeProperties({ pointKey: p.key, props: propsToWrite }).catch(() => null)
  if (info.point !== p) return
  saving.value = false
  if (result?.Body?.ResponseHeader?.ServiceResult !== OpcStatusCodes.Good ||
      result.Body.Results?.[0] !== OpcStatusCodes.Good) {
    saveFailed.value = true
    return
  }
  emit('saved', p.key)
  closeInfo()
}

async function openCommand(cmdKey) {
  if (loadingCommand.value || commandBlocked.value || !userHasRight('sendCommands')) return
  const seq = ++commandSeq
  loadingCommand.value = true
  const [c] = await opc.readPoints([cmdKey], true, cfg()).catch(() => [])
  if (seq !== commandSeq) return
  loadingCommand.value = false
  commandLoadFailed.value = !c
  if (!c || commandBlocked.value || suppressOpen.value) return
  command.cmdKey = cmdKey
  command.cmdTag = c.tag
  command.cmdType = c.type
  command.unit = c.type === 'analog' ? c.unit : ''
  command.stateTextTrue = c.stateTextTrue || 'ON'
  command.stateTextFalse = c.stateTextFalse || 'OFF'
  command.value = c.type === 'digital' ? undefined : c.valueRaw
  command.status = ''
  command.open = true
}

function closeCommand() {
  if (!command.open) return
  cmdActiveUntil = Date.now() + 600
  stopCommand()
  if (commandOnly.value) emit('update:modelValue', false)
}

async function executeCommand() {
  if (!canExecute.value || !userHasRight('sendCommands')) return
  const seq = ++commandSeq
  clearTimeout(ackTimer)
  const pointKey = command.cmdKey
  const isString = command.cmdType !== 'digital' && command.cmdType !== 'analog'
  const value = isString ? command.value : parseFloat(command.value)
  command.sentValue = value
  if (command.cmdType === 'digital')
    command.sentValue = value ? command.stateTextTrue : command.stateTextFalse
  else if (command.unit) command.sentValue = value + ' ' + command.unit
  command.status = 'pending'
  command.ackText = t('tabularViewer.cmd.pending')
  commandCooldown.value = true
  const res = await opc.writeCommand({ pointKey, value, isString }).catch(() => null)
  if (res?.ok) logCommand(pointKey, value)
  if (seq !== commandSeq) return
  if (!res?.ok) {
    command.status = 'error'
    command.ackText = t('common.error')
    commandCooldown.value = false
    return
  }
  cooldownTimer = setTimeout(() => { commandCooldown.value = false }, 5000)
  pollCommandAck(seq, res.handle)
}

// A late acknowledgment must never replace the result of another execution.
async function pollCommandAck(seq, clientHandle) {
  const r = await opc.readCommandAck({ cmdKey: command.cmdKey, clientHandle }).catch(() => ({ status: 'unknown' }))
  if (seq !== commandSeq) return
  if (r.status === 'ok') {
    command.status = 'ok'
    command.ackText = t('tabularViewer.cmd.ok')
  } else if (r.status === 'rejected') {
    command.status = 'rejected'
    command.ackText = r.message
      ? t('tabularViewer.cmd.canceled') + ': ' + r.message
      : t('tabularViewer.cmd.rejected')
  } else {
    ackTimer = setTimeout(() => pollCommandAck(seq, clientHandle), 1000)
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

// Let the host (display viewer) close the command dialog from its global Esc
// handler — the command dialog is :persistent there, so it ignores its own Esc.
const commandOpen = computed(() => command.open)
defineExpose({ commandOpen, closeCommand })
</script>

<style scoped>
.point-card {
  overflow-wrap: anywhere;
}
.point-card .v-card-text {
  padding: 16px 18px;
  letter-spacing: normal;
}
.point-card .v-card-actions {
  flex: none;
  flex-wrap: wrap;
  border-top: 1px solid var(--ui-line);
  padding: 10px 18px;
  gap: 8px;
}
.tools {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin-top: 10px;
}
.tools .v-btn {
  flex: 1 0 auto;
  padding-inline: 10px;
  min-height: 36px;
  height: auto;
}
.tools :deep(.v-btn__content) {
  white-space: normal;
}
.notice {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 10px;
  font-size: .875rem;
}
.fields {
  display: grid;
  align-items: center;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  margin-top: 14px;
}
.limits {
  grid-template-columns: repeat(3, minmax(0, 1fr));
  border-top: 1px solid var(--ui-line);
  padding-top: 16px;
}
.fields .wide {
  grid-column: 1 / -1;
}
.fields :deep(.v-field:has([readonly])) {
  background: rgba(var(--v-theme-on-surface), .04);
}
.choices {
  margin-top: 16px;
}
.choices :deep(.v-selection-control-group) {
  gap: 10px;
}
.choices .v-radio {
  flex: 1 1 8rem;
  padding: 6px 10px;
  border-radius: 8px;
  border: 1px solid var(--ui-line);
}
.choices .selected {
  background: rgba(var(--v-theme-primary), .09);
  border-color: rgb(var(--v-theme-primary));
}
.choices :deep(.v-label) {
  flex: 1;
  opacity: 1;
  font-weight: 600;
  white-space: normal;
}
@media (max-width: 520px) {
  .point-card .v-card-text {
    padding: 12px;
  }
  .notes {
    grid-template-columns: minmax(0, 1fr);
  }
  .tools .v-btn {
    flex: 1 0 46%;
    min-width: 0;
  }
  .settings > * {
    grid-column: 1 / -1;
  }
}
</style>

<style>
@media (max-width: 560px) {
  .v-dialog > .v-overlay__content:has(> .point-card) {
    width: calc(100% - 16px);
    margin-inline: 8px;
  }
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
