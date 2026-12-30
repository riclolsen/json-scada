<template>
  <v-container fluid class="pa-1 sec-root">
    <div class="viewer-query bg-surface mb-1 px-2">
      <div class="sec-heading">
        <v-icon color="primary" size="20">mdi-shield-alert-outline</v-icon>
        <span class="text-title-medium text-truncate" :title="$t('secEvents.title')">{{ $t('secEvents.title') }}</span>
      </div>
      <v-btn class="sec-filters-toggle" variant="tonal" size="small" prepend-icon="mdi-filter-variant"
        :aria-expanded="filtersOpen" aria-controls="sec-filters" @click="filtersOpen = !filtersOpen">
        {{ $t('admin.common.filters') }}{{ categories.length ? ' (' + categories.length + ')' : '' }}
      </v-btn>
      <div id="sec-filters" class="sec-filters" :class="{ 'is-open': filtersOpen }">
        <v-text-field :label="$t('secEvents.from')" v-model="from" type="datetime-local" step="1"
          density="compact" variant="outlined" hide-details />
        <v-text-field :label="$t('secEvents.to')" v-model="to" type="datetime-local" step="1"
          density="compact" variant="outlined" hide-details :placeholder="$t('secEvents.now')" />
        <v-select v-model="minSeverity" :items="severityItems" density="compact" variant="outlined" hide-details
          :label="$t('secEvents.minSeverity')" />
        <v-select v-model="categories" :items="categoryItems" multiple density="compact" variant="outlined"
          hide-details clearable :label="$t('secEvents.category')">
          <template #selection="{ item, index }">
            <span v-if="index === 0" class="text-truncate" :title="categories.join(', ')">
              {{ item.title }}{{ categories.length > 1 ? ' +' + (categories.length - 1) : '' }}
            </span>
          </template>
        </v-select>
      </div>
      <div class="sec-search">
        <v-text-field v-model="text" density="compact" variant="outlined" hide-details clearable
          :placeholder="$t('secEvents.filterHint')" :aria-label="$t('secEvents.filterHint')" @keydown.enter="search" />
        <v-btn size="small" color="primary" variant="tonal" :loading="loading" @click="search">
          {{ $t('secEvents.find') }}
        </v-btn>
      </div>
      <v-checkbox v-model="autoRefresh" :label="$t('secEvents.autoRefresh')" density="compact" hide-details
        class="sec-auto flex-grow-0" :title="$t('secEvents.autoRefresh')" />
      <v-btn class="sec-auto-toggle" :icon="autoRefresh ? 'mdi-sync' : 'mdi-sync-off'" size="small"
        :variant="autoRefresh ? 'tonal' : 'text'" :color="autoRefresh ? 'primary' : undefined"
        :title="$t('secEvents.autoRefresh')" :aria-label="$t('secEvents.autoRefresh')"
        :aria-pressed="autoRefresh" @click="autoRefresh = !autoRefresh" />
      <v-btn icon size="small" variant="text" :title="$t('secEvents.exportCsv')" :aria-label="$t('secEvents.exportCsv')"
        :disabled="!rows.length" @click="exportCsv">
        <v-icon>mdi-download</v-icon>
      </v-btn>
    </div>

    <div class="sev-bar mb-1 px-2">
      <div class="sec-levels">
        <button v-for="(s, i) in SEVERITIES" :key="s" type="button" :class="['sev-chip', 'sev-' + s]"
          :aria-pressed="i === minSeverity" :style="{ opacity: i < minSeverity ? 0.45 : 1 }"
          :title="$t('secEvents.showFrom', { s: severityName(i) })" @click="setMin(i)">
          {{ severityName(i) }} <b>{{ bySeverity[s] || 0 }}</b>
        </button>
      </div>
      <span class="text-body-small">
        <b>{{ rows.length }}</b> / {{ total }}{{ totalCapped ? '+' : '' }} {{ $t('secEvents.events') }}
        <template v-if="lastUpdate"> — {{ lastUpdate }}</template>
      </span>
      <span v-if="truncated" class="text-body-small text-warning">
        {{ $t('secEvents.limited', { n: rows.length }) }}
      </span>
    </div>

    <v-alert v-if="errorText" type="error" density="compact" variant="tonal" class="mb-1">{{ errorText }}</v-alert>

    <ResizableGrid viewer="security" :headers="headers" :items="rows" density="compact" fixed-header height="100%"
      item-value="_id" :item-height="36" class="sec-grid" :no-data-text="$t('secEvents.noData')" @click:row="openRow">
      <!-- Match the column order and let Vuetify measure the visible rows. -->
      <template #item="{ item, itemRef, props: row }">
        <tr :ref="itemRef" class="v-data-table__tr v-data-table__tr--clickable" @click="row.onClick">
          <td>{{ fmtDate(item.timeTag) }} <span class="sec-time">{{ fmtTime(item.timeTag) }}</span></td>
          <td><span :class="['sev-chip', 'small', 'sev-' + item.severity]">{{ severityName(item.severityLevel) }}</span></td>
          <td :title="kindTitle(item)">{{ item.kind }}</td>
          <td :title="item.protocolDriver + ' ' + item.protocolDriverInstanceNumber">
            {{ item.protocolConnectionNumber }} {{ item.connectionName }}
          </td>
          <td>{{ item.peerAddress || item.peerIp }} <span v-if="item.peerMac" class="text-medium-emphasis">{{ item.peerMac }}</span></td>
          <td>{{ item.objectRef }}</td>
          <td>{{ item.action }}</td>
          <td :title="detailText(item)">{{ detailText(item) }}</td>
          <td>{{ item.source }}</td>
          <td>{{ item.count > 1 ? '×' + item.count : '' }}</td>
        </tr>
      </template>
    </ResizableGrid>

    <!-- Event detail -->
    <v-dialog v-model="dialog" max-width="760" opacity="0.16" scrollable>
      <v-card v-if="selected">
        <v-card-title class="d-flex align-center">
          <span :class="['sev-chip', 'sev-' + selected.severity, 'mr-2']">{{ severityName(selected.severityLevel) }}</span>
          <span class="text-wrap text-break">{{ selected.kind }}</span>
          <v-spacer></v-spacer>
          <v-btn icon variant="text" size="small" :aria-label="$t('common.close')" @click="dialog = false"><v-icon>mdi-close</v-icon></v-btn>
        </v-card-title>
        <v-card-text>
          <pre class="sec-json">{{ JSON.stringify(selected, null, 2) }}</pre>
        </v-card-text>
      </v-card>
    </v-dialog>
  </v-container>
</template>

<script setup>
/*
 * Security events viewer: the secEvents collection written by the protocol
 * drivers, through POST /Invoke/auth/listSecEvents (needs a role with the
 * viewSecEvents right; the menu entry is shown only to those users).
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 */
import ResizableGrid from './ResizableGrid.vue'
import { ref, shallowRef, computed, onMounted, onBeforeUnmount, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getUserSetting, setUserSetting } from '../lib/viewerHelpers'

const { t } = useI18n()

const SEVERITIES = ['info', 'notice', 'warning', 'alert', 'critical']
const CATEGORIES = [
  'connection',
  'tls',
  'peer',
  'association',
  'auth',
  'identity',
  'protocol',
  'sequence',
  'access',
  'control',
  'configuration',
  'unsolicited',
  'flood',
  'resource',
  'file',
  'meta',
]
const REFRESH_MS = 10000
const SETTINGS_KEY = 'sec_settings'

const pad = (n) => String(n).padStart(2, '0')
function toLocalInput(d) {
  return (
    d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()) + 'T' +
    pad(d.getHours()) + ':' + pad(d.getMinutes()) + ':' + pad(d.getSeconds())
  )
}

const filtersOpen = ref(false)
const from = ref(toLocalInput(new Date(Date.now() - 24 * 3600 * 1000)))
const to = ref('')
const minSeverity = ref(1)
const categories = ref([])
const text = ref('')
const autoRefresh = ref(true)

const rows = shallowRef([])
const total = ref(0)
const totalCapped = ref(false)
const truncated = ref(false)
const bySeverity = ref({})
const loading = ref(false)
const errorText = ref('')
const lastUpdate = ref('')
const dialog = ref(false)
const selected = shallowRef(null)
let timer = null
let pending

try {
  const s = JSON.parse(getUserSetting(SETTINGS_KEY) || '{}')
  if (Number.isInteger(s.minSeverity)) minSeverity.value = s.minSeverity
  if (Array.isArray(s.categories)) categories.value = s.categories.filter((c) => CATEGORIES.includes(c))
  if (typeof s.autoRefresh === 'boolean') autoRefresh.value = s.autoRefresh
} catch (e) {
  // keep the defaults
}
watch([minSeverity, categories, autoRefresh], () => {
  setUserSetting(
    SETTINGS_KEY,
    JSON.stringify({ minSeverity: minSeverity.value, categories: categories.value, autoRefresh: autoRefresh.value })
  )
  schedule()
})

const severityName = (i) => t('secEvents.severities.' + (SEVERITIES[i] || 'info'))
const severityItems = computed(() => SEVERITIES.map((s, i) => ({ title: severityName(i), value: i })))
const categoryItems = computed(() => CATEGORIES.map((c) => ({ title: c, value: c })))

const headers = computed(() => [
  { title: t('secEvents.columns.time'), key: 'timeTag', width: 175 },
  { title: t('secEvents.columns.severity'), key: 'severity', width: 95 },
  { title: t('secEvents.columns.kind'), key: 'kind' },
  { title: t('secEvents.columns.connection'), key: 'connection' },
  { title: t('secEvents.columns.peer'), key: 'peer' },
  { title: t('secEvents.columns.object'), key: 'objectRef' },
  { title: t('secEvents.columns.action'), key: 'action' },
  { title: t('secEvents.columns.detail'), key: 'detail' },
  { title: t('secEvents.columns.source'), key: 'source' },
  { title: '#', key: 'count', width: 50 },
])

const dateFormat = new Intl.DateTimeFormat()
const timeFormat = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit', second: '2-digit' })
function fmtDate(v) {
  const date = new Date(v)
  return isNaN(date.getTime()) ? '' : dateFormat.format(date)
}
function fmtTime(v) {
  const date = new Date(v)
  return isNaN(date.getTime()) ? '' : timeFormat.format(date)
}
function detailText(e) {
  return [e.detail, e.value && 'value: ' + e.value, e.error && 'error: ' + e.error].filter(Boolean).join(' — ')
}
function kindTitle(e) {
  return [e.category, e.technique && 'MITRE ' + e.technique, e.std62351].filter(Boolean).join(' · ')
}
function setMin(i) {
  minSeverity.value = i
  search()
}

async function search() {
  pending?.abort()
  const request = new AbortController()
  pending = request
  loading.value = true
  try {
    const body = { minSeverity: minSeverity.value, categories: categories.value, limit: 5000 }
    const b = new Date(from.value)
    if (!isNaN(b.getTime())) body.timeBegin = b.toISOString()
    if (to.value) {
      const e = new Date(to.value)
      if (!isNaN(e.getTime())) body.timeEnd = e.toISOString()
    }
    if (text.value) body.text = text.value
    const resp = await fetch('/Invoke/auth/listSecEvents', {
      method: 'POST',
      signal: request.signal,
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify(body),
    })
    const json = await resp.json().catch(() => null)
    if (request.signal.aborted) return
    if (resp.status === 403) throw new Error(t('secEvents.noRight'))
    if (!json || json.error) throw new Error(json?.unavailable ? t('secEvents.unavailable') : json?.error || 'invalid answer')
    rows.value = json.events || []
    total.value = json.total || 0
    totalCapped.value = !!json.totalCapped
    truncated.value = !!json.truncated
    bySeverity.value = json.bySeverity || {}
    errorText.value = ''
    lastUpdate.value = new Date().toLocaleTimeString()
  } catch (err) {
    if (!request.signal.aborted) errorText.value = err.message
  } finally {
    if (pending === request) {
      loading.value = false
      pending = null
    }
  }
}

function schedule() {
  clearInterval(timer)
  timer = null
  // auto refresh only follows the present: a closed period does not change
  if (autoRefresh.value) timer = setInterval(() => !document.hidden && !to.value && !loading.value && search(), REFRESH_MS)
}

function openRow(_, { item }) {
  selected.value = item
  dialog.value = true
}

function exportCsv() {
  const cols = ['timeTag', 'severity', 'kind', 'category', 'action', 'source', 'protocolDriver',
    'protocolConnectionNumber', 'connectionName', 'peerAddress', 'peerMac', 'objectRef', 'value',
    'detail', 'error', 'count', 'technique', 'std62351']
  const q = (v) => '"' + String(v ?? '').replace(/"/g, '""') + '"'
  const lines = [cols.join(',')].concat(rows.value.map((r) => cols.map((c) => q(r[c])).join(',')))
  const blob = new Blob([lines.join('\r\n')], { type: 'text/csv' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = 'secEvents-' + toLocalInput(new Date()).replace(/[:T]/g, '-') + '.csv'
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 1000)
}

onMounted(() => {
  search()
  schedule()
})
onBeforeUnmount(() => {
  clearInterval(timer)
  pending?.abort()
})
</script>

<style scoped>
.sec-root {
  container-type: inline-size;
  height: 100vh;
  display: flex;
  flex-direction: column;
}
.sec-root .viewer-query {
  gap: 8px;
  padding-block: 9px;
  max-height: 46dvh;
}
.sec-heading, .sec-search, .sec-levels {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.sec-heading {
  margin-inline-end: auto;
}
.sec-search {
  flex: 1 1 230px;
}
.sec-filters-toggle, .sec-auto-toggle {
  display: none;
}
.sec-filters {
  display: grid;
  flex: 1 1 900px;
  grid-template-columns: 1.25fr 1.25fr .8fr 1fr;
  gap: 8px;
}
.sec-filters > * {
  min-width: 0;
}
.sec-grid {
  flex: 1 1 auto;
  min-height: 0;
  cursor: pointer;
}
.sec-grid :deep(th), .sec-grid td {
  padding-inline: 8px !important;
}
.sec-grid td {
  height: 36px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.sec-grid :deep(table:not([data-sized]) tbody td) {
  max-width: 280px;
}
.sec-grid :deep(table:not([data-sized]) tbody td:nth-child(8)) {
  max-width: 460px;
}
.sev-bar {
  flex: none;
  max-height: 20dvh;
  overflow: auto;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 12px;
}
.sec-levels {
  flex-wrap: wrap;
  margin-inline-end: auto;
}
.sec-levels button {
  min-height: 25px;
}
.sec-levels button[aria-pressed="true"] {
  text-decoration: underline;
  text-underline-offset: 3px;
}
@container (max-width: 1599px) {
  .sec-filters {
    order: 1;
    flex-basis: 100%;
  }
  .sec-search {
    max-width: 480px;
  }
}
@container (max-width: 999px) {
  .sec-filters-toggle {
    display: inline-flex;
  }
  .sec-filters {
    display: none;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    padding-block: 4px;
  }
  .sec-filters.is-open {
    display: grid;
  }
}
@container (max-width: 760px) {
  .sec-heading {
    flex: 1 1 100px;
  }
  .sec-search {
    flex-basis: 180px;
  }
  .sec-heading .v-icon, .sec-auto {
    display: none;
  }
  .sec-auto-toggle {
    display: inline-flex;
  }
  .sec-root .viewer-query {
    padding-block: 5px;
    gap: 4px;
  }
}
@container (max-width: 569px) {
  .sec-filters {
    grid-template-columns: minmax(0, 1fr);
  }
  .sec-levels {
    gap: 4px;
  }
  .sec-levels button {
    padding-inline: 5px;
    font-size: .72rem;
  }
  .sec-grid :deep(th), .sec-grid td {
    padding-inline: 5px !important;
  }
  .sec-grid td:first-child {
    line-height: 1.15;
    font-size: .76rem;
  }
  .sec-time {
    display: block;
  }
  .sec-grid :deep(table:not([data-sized]) th:first-child) {
    width: 100px !important;
  }
}
@container (max-width: 499px) {
  .sec-search {
    order: 1;
    flex-basis: 100%;
    max-width: none;
  }
  .sec-filters {
    order: 2;
  }
  .sec-levels {
    width: 100%;
  }
  .sec-levels button {
    flex: 1 1 auto;
    white-space: normal;
    overflow-wrap: anywhere;
    padding: 3px;
    line-height: 1.3;
  }
  .sec-levels b {
    display: block;
  }
}
.sev-chip {
  display: inline-block;
  padding: 1px 8px;
  border-radius: 10px;
  font-size: 0.8rem;
  cursor: pointer;
  white-space: nowrap;
  color: #fff;
}
.sev-chip.small {
  cursor: default;
  font-size: 0.75rem;
}
.sev-info {
  background: #607d8b;
}
.sev-notice {
  background: #1e88e5;
}
.sev-warning {
  background: #f9a825;
  color: #222;
}
.sev-alert {
  background: #e65100;
}
.sev-critical {
  background: #b71c1c;
}
.sec-json {
  font-size: 0.8rem;
  white-space: pre-wrap;
  word-break: break-all;
}
</style>
