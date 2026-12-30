<template>
  <div class="incidents" role="list">
    <div v-if="!cards.length" class="pa-2 text-medium-emphasis">{{ $t('alarmsViewer.incidents.none') }}</div>
    <section v-for="card in cards" :key="card._id" class="incident bg-surface" role="listitem"
      :style="{ borderInlineStartColor: colorOfPriority(card.highestPriority) }" :class="{ acked: !card.unacked }">
      <div class="head">
        <button class="title" :aria-expanded="openId === card._id" @click="toggle(card)">
          <v-icon size="small">{{ openId === card._id ? 'mdi-chevron-down' : 'mdi-chevron-right' }}</v-icon>
          <b>{{ titleOf(card) }}</b>
          <span v-if="card.kind !== 'reconnection'" class="cause">
            <template v-if="card.causeOutside">{{ $t('alarmsViewer.incidents.causeOutside') }}</template>
            <template v-else-if="card.causes.length">
              {{ $t('alarmsViewer.incidents.cause') }}: <b>{{ causeName(card.causes[0]) }}</b>
            </template>
            <template v-else>{{ $t('alarmsViewer.incidents.noCause') }}</template>
          </span>
        </button>
        <v-chip v-if="card.causes.length && card.kind !== 'reconnection'" size="x-small" variant="tonal"
          :title="card.causes[0].tag">
          {{ $t('alarmsViewer.incidents.confidence.' + card.causes[0].confidence) }}
        </v-chip>
        <v-spacer></v-spacer>
        <v-btn v-if="card.ackIds.length" size="x-small" variant="tonal" color="warning" :disabled="!canAck"
          :loading="busy === card._id" @click="$emit('ack', card)">
          {{ $t('alarmsViewer.incidents.ack', { n: card.ackIds.length }) }}
        </v-btn>
      </div>
      <div class="line">
        <span class="mono">{{ formatTime(card.timeBegin) }}</span>
        <span>{{ $t('alarmsViewer.incidents.alarms', { n: card.alarmCount }) }}</span>
        <span>{{ $t('alarmsViewer.incidents.active', { n: card.active }) }}</span>
        <span :class="{ 'font-weight-bold': card.unacked }">{{ $t('alarmsViewer.incidents.unacked', { n: card.unacked }) }}</span>
        <span v-if="card.critical" class="critical" :style="{ color: colorOfPriority(0) }">
          {{ $t('alarmsViewer.incidents.critical', { n: card.critical }) }}
        </span>
      </div>
      <div v-if="card.mayHoldOthers" class="line text-warning">
        <span><v-icon size="small">mdi-alert</v-icon> {{ $t('alarmsViewer.incidents.flood') }}</span>
      </div>
      <template v-if="card.kind !== 'reconnection' && card.causes.length">
        <div class="line text-medium-emphasis">
          <span>{{ $t('alarmsViewer.incidents.why') }}: {{ reasonText(card.causes[0].reasons, t) }}</span>
        </div>
        <div v-if="card.causes.length > 1" class="line text-medium-emphasis">
          <span>{{ $t('alarmsViewer.incidents.also') }}:
            {{ card.causes.slice(1).map((c) => `${causeName(c)} (${t('alarmsViewer.incidents.confidence.' + c.confidence)})`).join(', ') }}
          </span>
        </div>
      </template>
      <div class="line">
        <template v-for="kind in INCIDENT_KINDS" :key="kind">
          <button v-if="card.counts[kind]" class="kind" :aria-expanded="openId === card._id && openKind === kind"
            @click="toggle(card, kind)">
            <v-icon size="small">{{ openId === card._id && openKind === kind ? 'mdi-chevron-down' : 'mdi-chevron-right' }}</v-icon>
            {{ $t('alarmsViewer.incidents.kinds.' + kind) }} {{ card.counts[kind] }}
          </button>
        </template>
      </div>
      <template v-if="openId === card._id">
        <v-progress-linear v-if="!members" indeterminate height="2"></v-progress-linear>
        <v-virtual-scroll v-else :items="shownMembers" :item-height="rowHeight" class="members"
          :style="{ height: Math.min(shownMembers.length, 14) * rowHeight + 2 + 'px' }">
          <template #default="{ item }">
            <div class="member" :class="{ 'font-weight-bold': !item.acked }" :style="{ height: rowHeight + 'px' }">
              <span class="mono">{{ item.eventTime }}</span>
              <span class="station text-truncate" :style="{ color: colorOfStation(item.station) }">{{ item.station }}</span>
              <button class="descr text-truncate" :title="item.tag + ' — ' + item.descr" @click="$emit('info', item.pointKey)">
                <span v-if="item.repeats" class="chattering">{{ $t('alarmsViewer.incidents.chattering') }} ×{{ item.repeats }}</span>
                {{ item.descr }}
              </button>
              <span class="value text-truncate" :title="item.text">{{ item.text }}</span>
              <span class="state">{{ $t(item.active ? 'alarmsViewer.state.active' : 'alarmsViewer.state.normal') }}</span>
              <span class="pill" :style="{ backgroundColor: colorOfPriority(item.priority), opacity: item.acked ? 0.35 : 1 }">
                {{ item.priority }}{{ item.acked ? '' : 'L' }}
              </span>
              <button v-if="canAck && !item.repeats" class="out" :title="$t('alarmsViewer.incidents.remove')"
                :aria-label="$t('alarmsViewer.incidents.remove') + ' ' + item.tag" @click="removing = item">
                <v-icon size="small">mdi-tray-remove</v-icon>
              </button>
              <span v-else class="out"></span>
            </div>
          </template>
        </v-virtual-scroll>
      </template>
    </section>

    <v-dialog :model-value="!!removing" max-width="480" opacity="0.16" @update:model-value="removing = null">
      <v-card v-if="removing">
        <v-card-text>{{ $t('alarmsViewer.incidents.removeAsk', { tag: removing.tag }) }}</v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn @click="removing = null">{{ $t('common.cancel') }}</v-btn>
          <v-btn color="primary" variant="tonal" @click="remove">{{ $t('alarmsViewer.incidents.remove') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>

<script setup>
// Cards of the Incidents mode of the Alarms Viewer. One is open at a time, with
// all its alarms (also those returned and acknowledged) read from the server.
import { ref, shallowRef, computed, watch, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { alarmRows } from '../lib/opcClient'
import { INCIDENT_KINDS, readIncident, removeFromIncident, collapseChattering, reasonText } from '../lib/alarmIncidents'

const props = defineProps({
  cards: { type: Array, required: true },
  throttled: { type: Set, required: true },
  cfg: { type: Object, required: true },
  rowHeight: { type: Number, required: true },
  canAck: Boolean,
  busy: { type: String, default: '' }, // id of the card being acknowledged
  colorOfPriority: { type: Function, required: true },
  colorOfStation: { type: Function, required: true },
  formatTime: { type: Function, required: true },
})
const emit = defineEmits(['ack', 'info', 'changed', 'error'])
const { t } = useI18n()

const openId = ref('')
const openKind = ref('') // '' = all
const members = shallowRef(null)
const removing = shallowRef(null)
let request = 0

const titleOf = (card) => card.kind === 'reconnection'
  ? t('alarmsViewer.incidents.reconnection', { name: card.connection })
  : card.title
const causeName = (c) => c.description || c.tag

const shownMembers = computed(() => {
  const rows = members.value || []
  return collapseChattering(openKind.value ? rows.filter((r) => r.kind === openKind.value) : rows, props.throttled)
})

function toggle(card, kind = '') {
  if (openId.value === card._id && openKind.value === kind) {
    openId.value = ''
    return
  }
  openKind.value = kind
  openId.value = card._id
}

async function load() {
  const id = openId.value
  const mine = ++request
  if (!id) return
  try {
    const r = await readIncident(id)
    if (mine !== request) return
    members.value = alarmRows(r.alarms, props.cfg).map((a) =>
      Object.assign(a, { eventTime: props.formatTime(a.timeTagAtSourceOk && a.timeTagAtSource ? a.timeTagAtSource : a.timeTag) })
    )
  } catch (e) {
    if (mine === request) emit('error', e.message)
  }
}
async function remove() {
  const { _id } = removing.value
  removing.value = null
  try {
    await removeFromIncident(openId.value, _id)
  } catch (e) {
    emit('error', e.message)
  }
  emit('changed')
  load()
}

// a new incident starts empty; numbers that changed are read again
watch(openId, () => (members.value = null))
const openState = computed(() => {
  const c = props.cards.find((card) => card._id === openId.value)
  return c ? [c._id, c.alarmCount, c.active, c.unacked].join() : ''
})
watch(openState, (now) => {
  if (now) load()
  else openId.value = '' // the card is gone
})
onUnmounted(() => request++)
</script>

<style scoped>
.incidents {
  overflow: auto;
}
.incident {
  border: 1px solid var(--ui-line);
  border-inline-start-width: 6px;
  border-radius: 4px;
  margin-bottom: 4px;
  padding: 4px 8px;
}
.incident.acked .title {
  opacity: 0.7;
}
.incident button:not(.v-btn) {
  color: inherit;
  background: none;
  border: 0;
  padding: 1px 2px;
  font: inherit;
  cursor: pointer;
  text-align: start;
}
.incident button:focus-visible {
  outline: 2px solid rgb(var(--v-theme-primary));
}
.head {
  display: flex;
  align-items: center;
  gap: 8px;
}
.title {
  min-width: 0;
}
.cause {
  margin-inline-start: 12px;
}
.line {
  display: flex;
  flex-wrap: wrap;
  column-gap: 14px;
  padding-inline-start: 18px;
}
.critical {
  font-weight: bold;
}
.mono {
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.members {
  margin-top: 4px;
  border-top: 1px solid var(--ui-line);
}
.member {
  display: flex;
  align-items: center;
  gap: 8px;
  line-height: 1;
}
.member .station {
  flex: 0 0 80px;
}
.member .descr {
  flex: 1 1 0;
  min-width: 80px;
}
.member .value {
  flex: 0 1 200px;
}
.member .state {
  flex: 0 0 60px;
  font-size: smaller;
  text-transform: uppercase;
}
.member .pill {
  border-radius: 10px;
  padding: 0 6px;
  color: black;
  font-size: smaller;
}
.member .out {
  flex: 0 0 20px;
}
.chattering {
  font-weight: bold;
}
@media (max-width: 700px) {
  .member .value,
  .member .state {
    display: none;
  }
}
</style>
