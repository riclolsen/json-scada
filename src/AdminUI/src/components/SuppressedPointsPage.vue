<template>
  <v-container fluid class="pa-1 sup-root">
    <div class="sup-bar bg-surface mb-1 px-2">
      <v-icon class="mr-2" color="primary">mdi-bell-sleep-outline</v-icon>
      <span class="text-title-medium mr-4">{{ $t('suppression.title') }}</span>
      <v-tabs v-model="tab" density="compact" color="primary">
        <v-tab value="points">{{ $t('suppression.tabs.points') }} ({{ rows.length }})</v-tab>
        <v-tab value="busiest">{{ $t('suppression.tabs.busiest') }}</v-tab>
        <v-tab value="log">{{ $t('suppression.tabs.log') }}</v-tab>
        <v-tab v-if="isAdmin" value="policies">{{ $t('suppression.tabs.policies') }}</v-tab>
      </v-tabs>
      <v-spacer></v-spacer>
      <v-text-field v-if="tab !== 'policies'" v-model="search" :label="$t('alarmsViewer.hist.filter')"
        density="compact" variant="outlined" hide-details clearable class="sup-filter"></v-text-field>
      <v-btn icon size="small" variant="text" :title="$t('common.refresh')" :aria-label="$t('common.refresh')"
        :loading="loading" @click="refresh">
        <v-icon>mdi-refresh</v-icon>
      </v-btn>
    </div>

    <v-alert v-if="service && !service.running" type="warning" density="compact" variant="tonal" class="mb-1">
      {{ $t(service.installed ? 'suppression.serviceStopped' : 'suppression.serviceMissing') }}
    </v-alert>
    <v-alert v-else-if="service?.error" type="warning" density="compact" variant="tonal" class="mb-1">
      {{ service.error }}
    </v-alert>
    <v-alert v-if="errorText" type="error" density="compact" variant="tonal" class="mb-1">{{ errorText }}</v-alert>

    <v-data-table-virtual v-if="tab === 'points'" :headers="headers" :items="rows" :search="search || ''"
      density="compact" fixed-header height="100%" item-value="pointKey" class="sup-grid"
      :no-data-text="$t('suppression.noPoints')">
      <template #[`item.tag`]="{ item }">
        <a href="#" class="sup-tag" @click.prevent="openInfo(item)">{{ item.tag }}</a>
        <div class="text-body-small text-medium-emphasis">{{ item.group1 }} — {{ item.description }}</div>
      </template>
      <template #[`item.value`]="{ item }">
        <span class="text-no-wrap">{{ item.exists ? item.valueString || item.value : '—' }}</span>
        <v-chip v-if="item.inAlarmState" size="x-small" color="error" variant="flat" class="ml-2">
          {{ $t('suppression.inAlarm') }}
        </v-chip>
      </template>
      <template #[`item.level`]="{ item }">
        <v-chip size="small" :color="levelOf(item.level).color" variant="tonal" :title="levelHint(item)">
          {{ $t(levelOf(item.level).text) }}
        </v-chip>
        <v-chip v-if="item.level >= 3 && item.shelved" size="small" color="warning" variant="tonal" class="ml-1"
          :title="$t('suppression.shelveHint')">
          {{ $t('suppression.shelved') }}
        </v-chip>
        <v-chip v-if="item.needsReview" size="small" color="error" variant="tonal" class="ml-1">
          {{ $t('suppression.needsReview') }}
        </v-chip>
      </template>
      <template #[`item.by`]="{ item }">{{ item.auto ? $t('suppression.automatic') : item.by }}</template>
      <template #[`item.reason`]="{ item }">
        {{ item.reason }}<span v-if="item.policy" class="text-medium-emphasis"> ({{ item.policy }})</span>
      </template>
      <template #[`item.since`]="{ item }"><span class="text-no-wrap">{{ fmt(item.since) }}</span></template>
      <template #[`item.until`]="{ item }">
        <span class="text-no-wrap">{{ item.auto ? $t('suppression.untilQuiet') : timeLeft(item.until, now) }}</span>
      </template>
      <template #[`item.discarded`]="{ item }">
        <span v-if="item.changes !== null" class="text-no-wrap">{{ item.discarded }} / {{ item.changes }}</span>
      </template>
      <template #[`item.actions`]="{ item }">
        <span class="text-no-wrap">
          <v-btn v-if="canSuppressAny()" size="small" variant="text" @click="change(item)">
            {{ $t(item.auto ? 'admin.common.edit' : 'suppression.extend') }}
          </v-btn>
          <v-btn v-if="canRelease(item)" size="small" variant="tonal" color="primary" @click="releasing = item">
            {{ $t('suppression.release') }}
          </v-btn>
        </span>
      </template>
    </v-data-table-virtual>

    <template v-else-if="tab === 'busiest'">
      <div class="text-body-small text-medium-emphasis px-2 pb-1">{{ $t('suppression.busiestHint') }}</div>
      <v-data-table-virtual :headers="busiestHeaders" :items="busiest" :search="search || ''" density="compact"
        fixed-header height="100%" class="sup-grid" :no-data-text="$t('suppression.noBusiest')">
        <template #[`item.tag`]="{ item }">
          <a href="#" class="sup-tag" @click.prevent="openInfo(item)">{{ item.tag }}</a>
          <div class="text-body-small text-medium-emphasis">{{ item.group1 }} — {{ item.description }}</div>
        </template>
        <template #[`item.level`]="{ item }">
          <v-chip v-if="item.level" size="small" :color="levelOf(item.level).color" variant="tonal">
            {{ $t(levelOf(item.level).text) }}
          </v-chip>
        </template>
        <template #[`item.actions`]="{ item }">
          <v-btn v-if="!item.level && canSuppressAny()" size="small" variant="text"
            @click="change({ ...item, level: 1, reason: '' })">
            {{ $t('suppression.suppressPoint') }}
          </v-btn>
        </template>
      </v-data-table-virtual>
    </template>

    <v-data-table-virtual v-else-if="tab === 'log'" :headers="logHeaders" :items="log" :search="search || ''"
      density="compact" fixed-header height="100%" item-value="_id" class="sup-grid"
      :no-data-text="$t('tabularViewer.noData')">
      <template #[`item.timeTag`]="{ item }"><span class="text-no-wrap">{{ fmt(item.timeTag) }}</span></template>
      <template #[`item.action`]="{ item }">
        {{ $t('suppression.actions.' + item.action) }}
        <v-chip v-if="item.observed" size="x-small" variant="tonal">{{ $t('suppression.observedOnly') }}</v-chip>
      </template>
      <template #[`item.by`]="{ item }">{{ item.by === 'auto' ? $t('suppression.automatic') : item.by }}</template>
    </v-data-table-virtual>

    <AlarmPoliciesTab v-else ref="policiesTab" class="sup-grid" @service="service = $event" />

    <v-dialog :model-value="!!releasing" max-width="420" opacity="0.16" @update:model-value="releasing = null">
      <v-card v-if="releasing">
        <v-card-text>{{ $t('suppression.releaseAsk', { tag: releasing.tag }) }}</v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn color="primary" variant="tonal" :loading="busy" @click="release">{{ $t('suppression.release') }}</v-btn>
          <v-btn variant="text" @click="releasing = null">{{ $t('common.cancel') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
    <SuppressPointDialog v-model="dialog" :point-key="selected.pointKey" :tag="selected.tag"
      :initial-level="selected.level" :initial-reason="selected.auto ? '' : selected.reason" @saved="refresh" />
    <PointInfoDialog v-if="infoOpen" v-model="infoOpen" :point-key="infoKey" @saved="refresh" />
  </v-container>
</template>

<script setup>
// Points whose traffic or alarms are suppressed: by the alarm-analytics
// service (chattering) or by a person for some time. Everything suppressed is
// visible here, with its current state. Also the points written most often.
import { computed, defineAsyncComponent, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { call, canRelease, canSuppressAny, levelOf, timeLeft } from '../lib/suppression'
import { userHasRight } from '../lib/viewerHelpers'
import SuppressPointDialog from './SuppressPointDialog.vue'

const AlarmPoliciesTab = defineAsyncComponent(() => import('./AlarmPoliciesTab.vue'))
const PointInfoDialog = defineAsyncComponent(() => import('./PointInfoDialog.vue'))
const { t } = useI18n()

const REFRESH_MS = 5000
const isAdmin = userHasRight('isAdmin')
const tab = ref('points')
const search = ref('')
const rows = ref([])
const log = ref([])
const busiest = ref([])
const service = ref(null)
const errorText = ref('')
const loading = ref(false)
const now = ref(Date.now())
const dialog = ref(false)
const selected = ref({ pointKey: 0, tag: '', level: 2, reason: '' })
const releasing = ref(null)
const busy = ref(false)
const infoOpen = ref(false)
const infoKey = ref(0)
const policiesTab = ref(null)
let timer = null

const headers = computed(() => [
  { title: t('tabularViewer.columns.id'), key: 'tag', minWidth: 180 },
  { title: t('tabularViewer.dlg.value'), key: 'value' },
  { title: t('alarmsViewer.columns.priority'), key: 'priority', width: 80 },
  { title: t('suppression.level'), key: 'level' },
  { title: t('suppression.reason'), key: 'reason' },
  { title: t('suppression.author'), key: 'by' },
  { title: t('suppression.since'), key: 'since' },
  { title: t('suppression.timeLeft'), key: 'until' },
  { title: t('suppression.discarded'), key: 'discarded' },
  { title: '', key: 'actions', sortable: false },
])
const busiestHeaders = computed(() => [
  { title: t('tabularViewer.columns.id'), key: 'tag', minWidth: 180 },
  { title: t('suppression.policies.connections'), key: 'connection' },
  { title: t('suppression.writesPerMin'), key: 'writes' },
  { title: t('suppression.changesPerMin'), key: 'changes' },
  { title: t('suppression.level'), key: 'level' },
  { title: '', key: 'actions', sortable: false },
])
const logHeaders = computed(() => [
  { title: t('alarmsViewer.columns.time'), key: 'timeTag' },
  { title: t('tabularViewer.columns.id'), key: 'tag' },
  { title: t('tabularViewer.columns.location'), key: 'group1' },
  { title: t('secEvents.columns.action'), key: 'action' },
  { title: t('suppression.reason'), key: 'reason' },
  { title: t('suppression.policy'), key: 'policy' },
  { title: t('suppression.author'), key: 'by' },
])

const fmt = (v) => (v ? new Date(v).toLocaleString() : '')
const levelHint = (item) =>
  t(levelOf(item.level).hint) + (item.throttled && item.level < 3 ? ` (${item.intervalSeconds} s)` : '')

async function load() {
  if (loading.value) return
  loading.value = true
  try {
    const r = await call('listSuppressedPoints')
    rows.value = r.points
    service.value = r.service
    if (tab.value === 'busiest') busiest.value = (await call('listBusiestPoints')).points
    if (tab.value === 'log') log.value = (await call('listSuppressionLog', { days: 30, limit: 1000 })).rows
    errorText.value = ''
  } catch (err) {
    errorText.value = err.message
  } finally {
    loading.value = false
    now.value = Date.now()
  }
}
function refresh() {
  load()
  policiesTab.value?.load()
}

function change(item) {
  selected.value = item
  dialog.value = true
}
function openInfo(item) {
  infoKey.value = item.pointKey
  infoOpen.value = true
}
async function release() {
  busy.value = true
  try {
    await call('releasePoint', { pointKey: releasing.value.pointKey })
    errorText.value = ''
  } catch (err) {
    errorText.value = err.message
  } finally {
    busy.value = false
    releasing.value = null
    load()
  }
}

watch(tab, load)
onMounted(() => {
  load()
  timer = setInterval(() => tab.value !== 'policies' && !document.hidden && load(), REFRESH_MS)
})
onUnmounted(() => clearInterval(timer))
</script>

<style scoped>
.sup-root {
  height: 100vh;
  display: flex;
  flex-direction: column;
}
.sup-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
  min-height: 48px;
}
.sup-filter {
  max-width: 240px;
  min-width: 140px;
}
.sup-grid {
  flex: 1 1 auto;
  min-height: 0;
}
.sup-grid :deep(th),
.sup-grid :deep(td) {
  padding: 0 8px !important;
}
.sup-tag {
  white-space: nowrap;
  color: inherit;
  font-weight: 500;
}
</style>
