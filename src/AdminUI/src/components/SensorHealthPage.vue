<template>
  <v-container fluid class="pa-1 sh-root">
    <div class="sh-bar bg-surface mb-1 px-2">
      <v-icon class="mr-2" color="primary">mdi-heart-pulse</v-icon>
      <span class="text-title-medium mr-4">{{ $t('sensorHealth.title') }}</span>
      <v-btn-toggle v-model="show" mandatory density="compact" color="primary" variant="outlined" class="sh-toggle">
        <v-btn v-for="s in ['active', 'ignored', 'resolved']" :key="s" :value="s" size="small">
          {{ $t('sensorHealth.show.' + s) }} ({{ groups[s].length }})
        </v-btn>
      </v-btn-toggle>
      <v-spacer></v-spacer>
      <v-text-field v-model="search" :label="$t('alarmsViewer.hist.filter')" density="compact" variant="outlined"
        hide-details clearable class="sh-filter"></v-text-field>
      <v-btn icon size="small" variant="text" :title="$t('common.refresh')" :aria-label="$t('common.refresh')"
        :loading="loading" @click="load">
        <v-icon>mdi-refresh</v-icon>
      </v-btn>
    </div>

    <v-alert v-if="service && !service.running" type="warning" density="compact" variant="tonal" class="mb-1">
      {{ $t(service.installed ? 'sensorHealth.serviceStopped' : 'sensorHealth.serviceMissing') }}
    </v-alert>
    <v-alert v-else-if="service?.healthError" type="warning" density="compact" variant="tonal" class="mb-1">
      {{ service.healthError }}
    </v-alert>
    <v-alert v-else-if="service?.referenceError" type="warning" density="compact" variant="tonal" class="mb-1">
      {{ $t('sensorHealth.reference') }}: {{ service.referenceError }}
    </v-alert>
    <v-alert v-else-if="service?.findingsHidden" type="info" density="compact" variant="tonal" class="mb-1">
      {{ $t('sensorHealth.hidden', { n: service.findingsHidden }) }}
    </v-alert>
    <v-alert v-if="errorText" type="error" density="compact" variant="tonal" class="mb-1">{{ errorText }}</v-alert>

    <v-data-table-virtual :headers="headers" :items="groups[show]" :search="search || ''" density="compact"
      fixed-header height="100%" item-value="_id" class="sh-grid"
      :no-data-text="$t(show === 'active' ? 'sensorHealth.none' : 'tabularViewer.noData')">
      <template #[`item.tag`]="{ item }">
        <a v-if="item.pointKey !== null" href="#" class="sh-tag" @click.prevent="openInfo(item)">{{ item.tag }}</a>
        <v-chip v-if="item.points > 1" size="x-small" class="ml-1">{{ $t('sensorHealth.points', { n: item.points }) }}</v-chip>
        <div class="text-body-small text-medium-emphasis">
          {{ [item.group1List.join(', '), item.description, item.connection].filter(Boolean).join(' — ') }}
          <div v-if="item.reference">{{ $t('sensorHealth.reference') }}: {{ item.reference }}</div>
        </div>
      </template>
      <template #[`item.kind`]="{ item }">
        <span class="text-no-wrap" :title="$t('sensorHealth.kindHints.' + item.kind)">
          <v-icon size="small" class="mr-1">{{ ICONS[item.kind] }}</v-icon>{{ $t('sensorHealth.kinds.' + item.kind) }}
        </span>
      </template>
      <template #[`item.value`]="{ item }"><span class="text-no-wrap">{{ amount(item, item.value) }}</span></template>
      <template #[`item.usual`]="{ item }">
        <span v-if="item.kind !== 'clock'" class="text-no-wrap">{{ amount(item, item.usual) }}</span>
      </template>
      <template #[`item.since`]="{ item }"><span class="text-no-wrap">{{ fmt(item.since) }}</span></template>
      <template #[`item.status`]="{ item }">
        {{ $t('sensorHealth.statuses.' + item.status) }}
        <span v-if="item.status === 'ignored' && item.ignoredUntil" class="text-no-wrap">→ {{ date(item.ignoredUntil) }}</span>
        <span v-if="item.status === 'resolved'" class="text-no-wrap">{{ fmt(item.resolvedAt) }}</span>
        <div v-if="item.by || item.note" class="text-body-small text-medium-emphasis">
          {{ [item.by, item.note].filter(Boolean).join(': ') }}
        </div>
      </template>
      <template #[`item.actions`]="{ item }">
        <v-btn size="small" variant="tonal" color="primary" @click="open(item)">{{ $t('sensorHealth.details') }}</v-btn>
      </template>
    </v-data-table-virtual>

    <v-dialog v-model="dialog" max-width="720" opacity="0.16">
      <v-card v-if="selected" :title="$t('sensorHealth.kinds.' + selected.kind) + (selected.tag ? ' — ' + selected.tag : '')"
        :subtitle="selected.description">
        <v-card-text>
          <p class="mb-3">{{ $t('sensorHealth.kindHints.' + selected.kind) }}</p>
          <p v-if="selected.reference" class="mb-3">{{ $t('sensorHealth.reference') }}: {{ selected.reference }}</p>
          <v-progress-linear v-if="trend === null && !dialogError" indeterminate></v-progress-linear>
          <SensorTrend v-else-if="trend?.length > 1" :rows="trend" :bars="selected.kind === 'spikes'" :daily="selected.kind === 'drift'"
            :usual="selected.kind === 'clock' ? 0 : selected.usual" :since="selected.since" :unit="unitOf(selected)"
            :label="$t('sensorHealth.kinds.' + selected.kind)" />
          <p v-else-if="trend" class="text-medium-emphasis">{{ $t('tabularViewer.noData') }}</p>
          <v-alert v-if="dialogError" type="error" density="compact" variant="tonal" class="my-2">{{ dialogError }}</v-alert>
          <template v-if="canEdit">
            <v-text-field v-model="note" :label="$t('sensorHealth.note')" density="compact" variant="outlined"
              maxlength="1000" hide-details class="mt-3"></v-text-field>
            <v-select v-model="days" :items="periods" :label="$t('sensorHealth.ignoreFor')" density="compact"
              variant="outlined" hide-details class="mt-3 sh-days"></v-select>
          </template>
        </v-card-text>
        <v-card-actions class="flex-wrap">
          <v-spacer></v-spacer>
          <template v-if="canEdit">
            <v-btn v-if="selected.status !== 'open'" variant="text" :disabled="busy" @click="set('reopen')">
              {{ $t('sensorHealth.reopen') }}
            </v-btn>
            <v-btn variant="tonal" :disabled="busy" @click="set('ignore')">{{ $t('sensorHealth.ignore') }}</v-btn>
            <v-btn color="primary" variant="tonal" :disabled="busy" @click="set('accept')">{{ $t('sensorHealth.accept') }}</v-btn>
          </template>
          <v-btn variant="text" @click="dialog = false">{{ $t('common.close') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
    <PointInfoDialog v-if="infoOpen" v-model="infoOpen" :point-key="infoKey" />
  </v-container>
</template>

<script setup>
// Analog points with more noise than usual, spikes, a wrong clock or drift, found
// once an hour by the alarm-analytics service (sensorFindings).
import { computed, defineAsyncComponent, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { call } from '../lib/suppression'
import { userHasRight } from '../lib/viewerHelpers'
import SensorTrend from './SensorTrend.vue'

const PointInfoDialog = defineAsyncComponent(() => import('./PointInfoDialog.vue'))
const { t } = useI18n()

const REFRESH_MS = 60000 // the findings change once an hour
const ICONS = { noise: 'mdi-waveform', spikes: 'mdi-chart-bell-curve', clock: 'mdi-clock-alert-outline', drift: 'mdi-scale-unbalanced' }
const canAck = userHasRight('ackAlarms')
const show = ref('active')
const search = ref('')
const rows = ref([])
const service = ref(null)
const errorText = ref('')
const loading = ref(false)
const dialog = ref(false)
const selected = ref(null)
const trend = ref(null)
const dialogError = ref('')
const note = ref('')
const days = ref(30)
const busy = ref(false)
const infoOpen = ref(false)
const infoKey = ref(0)
let timer = null

const groups = computed(() => {
  const g = { active: [], ignored: [], resolved: [] }
  for (const r of rows.value) (g[r.status] || g.active).push(r)
  return g
})
const canEdit = computed(() => canAck && selected.value.status !== 'resolved')
const periods = computed(() => [
  ...[7, 30, 90, 365].map((n) => ({ value: n, title: t('sensorHealth.days', { n }) })),
  { value: 0, title: t('sensorHealth.forever') },
])
const headers = computed(() => [
  { title: t('tabularViewer.columns.id'), key: 'tag', minWidth: 180 },
  { title: t('sensorHealth.kind'), key: 'kind' },
  { title: t('sensorHealth.now'), key: 'value' },
  { title: t('sensorHealth.usual'), key: 'usual' },
  { title: t('sensorHealth.since'), key: 'since' },
  { title: t('sensorHealth.status'), key: 'status' },
  { title: '', key: 'actions', sortable: false },
])

const fmt = (v) => (v ? new Date(v).toLocaleString() : '')
const date = (v) => new Date(v).toLocaleDateString()
const unitOf = (f) => ({ spikes: t('sensorHealth.perDay'), clock: 's' })[f.kind] ?? f.unit
const amount = (f, v) => v.toLocaleString(undefined, { maximumSignificantDigits: 3 }) + ' ' + unitOf(f)

async function load() {
  if (loading.value) return
  loading.value = true
  try {
    const r = await call('listSensorFindings')
    rows.value = r.findings
    service.value = r.service
    errorText.value = ''
  } catch (err) {
    errorText.value = err.message
  } finally {
    loading.value = false
  }
}

async function open(item) {
  selected.value = item
  trend.value = null
  dialogError.value = ''
  note.value = item.note
  dialog.value = true
  let r = []
  try {
    // a device with its first point elsewhere has no trend to see
    if (item.pointKey !== null) r = (await call('getSensorTrend', { id: item._id })).rows
  } catch (err) {
    if (selected.value === item) dialogError.value = err.message
  }
  if (selected.value === item) trend.value = r
}
async function set(action) {
  busy.value = true
  try {
    await call('setSensorFinding', {
      id: selected.value._id,
      action,
      note: action === 'reopen' ? '' : note.value || '',
      ...(action === 'ignore' ? { days: days.value || null } : {}),
    })
    dialog.value = false
    await load()
  } catch (err) {
    dialogError.value = err.message
  } finally {
    busy.value = false
  }
}
function openInfo(item) {
  infoKey.value = item.pointKey
  infoOpen.value = true
}

onMounted(() => {
  load()
  timer = setInterval(() => !document.hidden && load(), REFRESH_MS)
})
onUnmounted(() => clearInterval(timer))
</script>

<style scoped>
.sh-root {
  height: 100vh;
  display: flex;
  flex-direction: column;
}
.sh-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
  min-height: 48px;
}
.sh-toggle {
  height: 32px;
}
.sh-filter {
  max-width: 240px;
  min-width: 140px;
}
.sh-days {
  max-width: 240px;
}
.sh-grid {
  flex: 1 1 auto;
  min-height: 0;
}
.sh-grid :deep(th),
.sh-grid :deep(td) {
  padding: 0 8px !important;
}
.sh-tag {
  white-space: nowrap;
  color: inherit;
  font-weight: 500;
}
</style>
