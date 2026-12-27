<template>
  <v-container fluid class="pa-1 files-root">
    <div class="files-bar bg-surface mb-1 px-2">
      <v-icon class="mr-2" color="primary">mdi-folder-download-outline</v-icon>
      <span class="text-title-medium mr-4">{{ $t('files.title') }}</span>
      <v-tabs v-model="tab" density="compact" color="primary">
        <v-tab value="stored">{{ $t('files.tabs.stored') }}</v-tab>
        <v-tab v-if="rights.retrieveFiles" value="devices">{{ $t('files.tabs.devices') }}</v-tab>
        <v-tab value="transfers">{{ $t('files.tabs.transfers') }}</v-tab>
        <v-tab v-if="servers.length" value="published">{{ $t('files.tabs.published') }}</v-tab>
        <v-tab v-if="rights.sendFiles" value="quarantine">{{ $t('files.tabs.quarantine') }}</v-tab>
      </v-tabs>
      <v-spacer></v-spacer>
      <span v-if="storage" class="text-body-small text-medium-emphasis mr-2">
        {{ formatSize(storage.bytes) }} / {{ formatSize(storage.maxBytes) }}
      </span>
      <v-btn icon size="small" variant="text" to="/comtrade-viewer" :title="$t('comtrade.title')">
        <v-icon>mdi-sine-wave</v-icon>
      </v-btn>
      <v-btn icon size="small" variant="text" :title="$t('common.refresh')" :loading="loading" @click="refresh">
        <v-icon>mdi-refresh</v-icon>
      </v-btn>
    </div>

    <v-alert v-if="storage && storage.bytes >= storage.maxBytes" type="warning" density="compact" variant="tonal"
      class="mb-1">{{ $t('files.storageFull') }}</v-alert>
    <v-alert v-if="errorText" type="error" density="compact" variant="tonal" class="mb-1" closable
      @click:close="errorText = ''">{{ errorText }}</v-alert>
    <v-alert v-if="infoText" type="info" density="compact" variant="tonal" class="mb-1" closable
      @click:close="infoText = ''">{{ infoText }}</v-alert>

    <!-- stored files, published files and quarantine: records of the catalog -->
    <template v-if="['stored', 'published', 'quarantine'].includes(tab)">
      <div class="files-filters">
        <v-text-field v-model="filter.text" :label="$t('alarmsViewer.hist.filter')" density="compact"
          variant="outlined" hide-details clearable></v-text-field>
        <v-select v-model="filter.connectionNumber" :items="connectionItems" :label="$t('files.device')"
          density="compact" variant="outlined" hide-details clearable></v-select>
        <v-select v-if="tab === 'stored'" v-model="filter.type" :items="typeItems" :label="$t('files.type')"
          density="compact" variant="outlined" hide-details clearable></v-select>
        <v-text-field v-model="filter.begin" type="date" :label="$t('files.from')" density="compact"
          variant="outlined" hide-details></v-text-field>
        <v-text-field v-model="filter.end" type="date" :label="$t('files.to')" density="compact"
          variant="outlined" hide-details></v-text-field>
        <v-spacer></v-spacer>
        <v-btn v-if="rights.sendFiles && tab === 'stored'" size="small" variant="tonal" @click="uploadDialog = true">
          {{ $t('files.upload') }}
        </v-btn>
        <template v-if="selected.length">
          <v-btn size="small" variant="tonal" color="primary" @click="downloadSelected">
            {{ $t('files.download') }} ({{ selectedParts.length }})
          </v-btn>
          <template v-if="rights.retrieveFiles">
            <v-btn size="small" variant="tonal" @click="verify">{{ $t('files.verify') }}</v-btn>
            <v-btn size="small" variant="tonal" @click="keep(!selectedParts.every((p) => p.keep))">
              {{ $t(selectedParts.every((p) => p.keep) ? 'files.unkeep' : 'files.keep') }}
            </v-btn>
          </template>
          <template v-if="rights.sendFiles">
            <v-btn v-if="tab === 'quarantine'" size="small" variant="tonal" color="warning" @click="release">
              {{ $t('files.release') }}
            </v-btn>
            <v-btn v-if="tab === 'stored' && servers.length" size="small" variant="tonal" @click="openPublish(true)">
              {{ $t('files.publish') }}
            </v-btn>
            <v-btn v-if="tab === 'published'" size="small" variant="tonal" @click="openPublish(false)">
              {{ $t('files.unpublish') }}
            </v-btn>
            <v-btn v-if="tab === 'stored' && senders.length" size="small" variant="tonal" @click="openSend">
              {{ $t('files.send') }}
            </v-btn>
          </template>
          <v-btn v-if="rights.deleteFiles" size="small" variant="tonal" color="error" @click="openDelete">
            {{ $t('files.delete') }}
          </v-btn>
        </template>
      </div>
      <v-data-table-virtual v-model="selected" :headers="headers" :items="rows" item-value="recordKey" show-select
        show-expand density="compact" fixed-header height="100%" class="files-grid"
        :no-data-text="$t('files.noFiles')">
        <template #[`item.name`]="{ item }">
          <span class="text-no-wrap font-weight-medium">{{ item.name }}</span>
          <v-chip v-if="item.parts.length > 1" size="x-small" variant="tonal" class="ml-1">{{ item.parts.length }}</v-chip>
          <v-icon v-if="item.keep" size="x-small" class="ml-1" :title="$t('files.keep')">mdi-lock-outline</v-icon>
        </template>
        <template #[`item.time`]="{ item }">
          <span class="text-no-wrap">{{ item.trigger || fmt(item.time) }}</span>
          <span v-if="item.trigger" class="text-body-small text-medium-emphasis ml-1">({{ $t('comtrade.deviceTime') }})</span>
        </template>
        <template #[`item.size`]="{ item }"><span class="text-no-wrap">{{ formatSize(item.size) }}</span></template>
        <template #[`item.status`]="{ item }">
          <v-chip size="small" variant="tonal" :color="statusColor(item.status)" :title="item.error">
            {{ $t('files.status.' + item.status) }}
          </v-chip>
          <v-chip v-if="item.incomplete" size="small" variant="tonal" color="warning" class="ml-1">
            {{ $t('files.incomplete') }}
          </v-chip>
          <v-chip v-if="item.error === 'verification failed'" size="small" color="error" class="ml-1">
            {{ $t('files.verifyFailed') }}
          </v-chip>
        </template>
        <template #[`item.actions`]="{ item }">
          <span class="text-no-wrap">
            <v-btn v-if="item.viewId" size="small" variant="text" color="primary"
              :to="`/comtrade-viewer?record=${item.viewId}`">{{ $t('files.view') }}</v-btn>
            <v-btn v-if="item.downloadable" icon size="x-small" variant="text" :title="$t('files.download')"
              @click="downloadRecord(item)">
              <v-icon>mdi-download</v-icon>
            </v-btn>
          </span>
        </template>
        <template #expanded-row="{ columns, item }">
          <tr>
            <td :colspan="columns.length">
              <div v-for="p in item.parts" :key="p._id" class="files-part">
                <a v-if="p.fileId" :href="downloadUrl({ id: p._id })" download>{{ p.name }}</a>
                <span v-else>{{ p.name }}</span>
                <span>{{ formatSize(p.size) }}</span>
                <span class="text-medium-emphasis">{{ p.sourcePath }}</span>
                <span class="text-medium-emphasis">{{ p.direction }} · {{ p.createdBy }} · {{ fmt(p.createdAt) }}</span>
                <span v-if="p.sourceDeletedAt" class="text-medium-emphasis">
                  {{ $t('files.deletedOnDevice') }} {{ fmt(p.sourceDeletedAt) }}
                </span>
                <code>{{ p.sha256 }}</code>
                <span v-if="p.publishedTo?.length">{{ $t('files.publishedTo') }}: {{ p.publishedTo.map(nameOf).join(', ') }}</span>
                <span v-if="p.error" class="text-error">{{ p.error }}</span>
              </div>
            </td>
          </tr>
        </template>
      </v-data-table-virtual>
      <v-pagination v-if="total > PAGE_SIZE" v-model="page" :length="Math.ceil(total / PAGE_SIZE)" density="compact"
        class="mt-1"></v-pagination>
    </template>

    <!-- browse the folders of a device -->
    <template v-else-if="tab === 'devices'">
      <div class="files-filters">
        <v-select v-model="device" :items="clientItems" :label="$t('files.device')" density="compact"
          variant="outlined" hide-details></v-select>
        <v-text-field v-model="folder" :label="$t('files.folder')" density="compact" variant="outlined" hide-details
          @keyup.enter="browse()"></v-text-field>
        <v-btn size="small" variant="tonal" color="primary" :disabled="!device" :loading="browsing" @click="browse()">
          {{ $t('files.list') }}
        </v-btn>
        <v-btn size="small" variant="tonal" :disabled="!device" :loading="browsing" @click="test">
          {{ $t('files.test') }}
        </v-btn>
        <v-spacer></v-spacer>
        <template v-if="chosen.length">
          <v-btn size="small" variant="tonal" color="primary" @click="retrieve">
            {{ $t('files.retrieve') }} ({{ chosen.length }})
          </v-btn>
          <v-btn v-if="rights.deleteFiles && current?.allowDelete && current?.capabilities?.delete !== false"
            size="small" variant="tonal" color="error" @click="deleteDevice = true">
            {{ $t('files.deleteOnDevice') }}
          </v-btn>
        </template>
      </div>
      <div v-if="current" class="text-body-small text-medium-emphasis px-2 pb-1">
        {{ current.protocolDriver }} —
        {{ $t(current.isConnected === false ? 'files.disconnected' : 'files.connected') }}
        <span v-if="capabilities"> — {{ $t('files.capabilities') }}: {{ capabilities }}</span>
      </div>
      <v-alert v-if="!clientItems.length" type="info" density="compact" variant="tonal">
        {{ $t('files.noConnections') }}
      </v-alert>
      <v-data-table-virtual v-model="chosen" :headers="deviceHeaders" :items="entries" item-value="path" show-select
        :item-selectable="(e) => !e.isDir" density="compact" fixed-header height="100%" class="files-grid"
        :no-data-text="$t('files.noEntries')">
        <template #[`item.name`]="{ item }">
          <v-icon size="small" class="mr-1">{{ item.isDir ? 'mdi-folder-outline' : 'mdi-file-outline' }}</v-icon>
          <a v-if="item.isDir" href="#" @click.prevent="browse(item.path)">{{ item.name }}</a>
          <span v-else>{{ item.name }}</span>
        </template>
        <template #[`item.size`]="{ item }">{{ item.isDir ? '' : formatSize(item.size) }}</template>
        <template #[`item.time`]="{ item }">{{ fmt(item.time) }}</template>
        <template #[`item.stored`]="{ item }">
          <v-chip v-if="item.stored" size="x-small" variant="tonal" :color="statusColor(item.stored.status)">
            {{ $t('files.status.' + item.stored.status) }}
          </v-chip>
        </template>
      </v-data-table-virtual>
    </template>

    <!-- requests of the drivers -->
    <v-data-table-virtual v-else :headers="requestHeaders" :items="requests" density="compact" fixed-header
      height="100%" class="files-grid" :no-data-text="$t('files.noRequests')">
      <template #[`item.createdAt`]="{ item }"><span class="text-no-wrap">{{ fmt(item.createdAt) }}</span></template>
      <template #[`item.type`]="{ item }">{{ $t('files.requestTypes.' + item.type) }}</template>
      <template #[`item.device`]="{ item }">{{ nameOf(item.protocolConnectionNumber) }}</template>
      <template #[`item.what`]="{ item }">
        <span class="files-what" :title="targets(item)">{{ targets(item) }}</span>
      </template>
      <template #[`item.status`]="{ item }">
        <v-chip size="small" variant="tonal" :color="statusColor(item.status)">
          {{ $t('files.requestStatus.' + item.status) }}
        </v-chip>
        <div v-if="item.status === 'running' && item.progress?.files" class="files-progress">
          <v-progress-linear :model-value="percent(item.progress)" color="primary"></v-progress-linear>
          <span class="text-body-small">
            {{ item.progress.file }}/{{ item.progress.files }} · {{ formatSize(item.progress.bytes) }}
          </span>
        </div>
        <div v-if="item.error" class="text-body-small text-error">{{ item.error }}</div>
      </template>
      <template #[`item.actions`]="{ item }">
        <v-btn v-if="rights.retrieveFiles && ['pending', 'running'].includes(item.status)" size="small" variant="text"
          @click="act('cancelRequest', { id: item._id })">{{ $t('common.cancel') }}</v-btn>
      </template>
    </v-data-table-virtual>

    <!-- delete: the stored copy and the file on the device are separate choices -->
    <v-dialog v-model="deleteDialog" max-width="480">
      <v-card :title="$t('files.delete')">
        <v-card-text>
          <v-checkbox v-model="deleteStored" :label="$t('files.deleteStoredCopy', { n: selectedParts.length })"
            hide-details density="compact"></v-checkbox>
          <v-checkbox v-for="d in deviceTargets" :key="d.number" v-model="d.on" hide-details density="compact"
            :label="$t('files.deleteFileOnDevice', { n: d.paths.length, device: d.name })"></v-checkbox>
          <v-alert v-if="!deleteStored && unverified" type="warning" density="compact" variant="tonal" class="mt-2">
            {{ $t('files.noVerifiedCopy') }}
          </v-alert>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="deleteDialog = false">{{ $t('common.cancel') }}</v-btn>
          <v-btn color="error" variant="flat" :disabled="!deleteStored && !deviceTargets.some((d) => d.on)"
            @click="doDelete">{{ $t('files.delete') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="deleteDevice" max-width="480">
      <v-card :title="$t('files.deleteOnDevice')">
        <v-card-text>
          <div>{{ $t('files.deleteFileOnDevice', { n: chosen.length, device: current?.name }) }}</div>
          <div v-for="p in chosen" :key="p" class="text-body-small">{{ p }}</div>
          <v-alert v-if="chosenUnverified" type="warning" density="compact" variant="tonal" class="mt-2">
            {{ $t('files.noVerifiedCopy') }}
          </v-alert>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="deleteDevice = false">{{ $t('common.cancel') }}</v-btn>
          <v-btn color="error" variant="flat" @click="doDeleteDevice">{{ $t('files.delete') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="publishDialog" max-width="420">
      <v-card :title="$t(publishOn ? 'files.publish' : 'files.unpublish')">
        <v-card-text>
          <v-select v-model="target" :items="serverItems" :label="$t('files.device')" density="compact"
            variant="outlined" hide-details></v-select>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="publishDialog = false">{{ $t('common.cancel') }}</v-btn>
          <v-btn color="primary" variant="flat" :disabled="!target" @click="doPublish">{{ $t('common.ok') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="sendDialog" max-width="480">
      <v-card :title="$t('files.send')">
        <v-card-text>
          <v-select v-model="target" :items="senderItems" :label="$t('files.device')" density="compact"
            variant="outlined"></v-select>
          <v-text-field v-model="sendDir" :label="$t('files.folder')" density="compact" variant="outlined"></v-text-field>
          <div class="mb-2">{{ $t('files.sendConfirm', { name: selectedParts[0]?.name }) }}</div>
          <v-text-field v-model="sendName" density="compact" variant="outlined" hide-details></v-text-field>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="sendDialog = false">{{ $t('common.cancel') }}</v-btn>
          <v-btn color="warning" variant="flat" :disabled="!target || sendName !== selectedParts[0]?.name"
            @click="doSend">{{ $t('files.send') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="uploadDialog" max-width="480">
      <v-card :title="$t('files.upload')">
        <v-card-text>
          <v-file-input v-model="uploadFiles" multiple :label="$t('files.choose')" density="compact"
            variant="outlined"></v-file-input>
          <v-text-field v-model="uploadGroup" :label="$t('files.station')" density="compact" variant="outlined"
            hide-details></v-text-field>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="uploadDialog = false">{{ $t('common.cancel') }}</v-btn>
          <v-btn color="primary" variant="flat" :disabled="!uploadFiles?.length" :loading="uploading"
            @click="doUpload">{{ $t('files.upload') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </v-container>
</template>

<script setup>
// Files retrieved from devices by the drivers, the folders of the devices and
// the requests the drivers execute. What a user may do comes from the server.
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { downloadUrl, fileApi, formatSize, saveUrl } from '../lib/files'
import { getUserGroup1List, userHasRight } from '../lib/viewerHelpers'

const { t } = useI18n()
const PAGE_SIZE = 100
const FAST_MS = 2000
const SLOW_MS = 15000

const tab = ref('stored')
const rights = reactive({
  isAdmin: userHasRight('isAdmin'),
  retrieveFiles: userHasRight('retrieveFiles'),
  deleteFiles: userHasRight('deleteFiles'),
  sendFiles: userHasRight('sendFiles'),
})
const connections = ref([])
const records = ref([])
const total = ref(0)
const page = ref(1)
const storage = ref(null)
const requests = ref([])
const selected = ref([])
const filter = reactive({ text: '', connectionNumber: null, type: null, begin: '', end: '' })
const errorText = ref('')
const infoText = ref('')
const loading = ref(false)

const device = ref(null)
const folder = ref('')
const entries = ref([])
const chosen = ref([])
const browsing = ref(false)

const deleteDialog = ref(false)
const deleteStored = ref(true)
const deviceTargets = ref([])
const deleteDevice = ref(false)
const publishDialog = ref(false)
const publishOn = ref(true)
const sendDialog = ref(false)
const sendDir = ref('')
const sendName = ref('')
const target = ref(null)
const uploadDialog = ref(false)
const uploadFiles = ref([])
const uploadGroup = ref(getUserGroup1List()?.[0] || '')
const uploading = ref(false)

let timer = null
let disposed = false
let loadSequence = 0

const item = (c) => ({ title: `${c.name} (${c.protocolDriver})`, value: c.connectionNumber })
const clients = computed(() => connections.value.filter((c) => !c.server))
const servers = computed(() => connections.value.filter((c) => c.server))
const senders = computed(() => clients.value.filter((c) => c.allowSend && c.capabilities?.write !== false))
const clientItems = computed(() => clients.value.map(item))
const serverItems = computed(() => servers.value.map(item))
const senderItems = computed(() => senders.value.map(item))
const connectionItems = computed(() => connections.value.map(item))
const current = computed(() => clients.value.find((c) => c.connectionNumber === device.value))
const capabilities = computed(() =>
  Object.entries(current.value?.capabilities || {})
    .filter(([, on]) => on)
    .map(([k]) => t('files.caps.' + k))
    .join(', '))
const typeItems = computed(() => [
  { title: 'COMTRADE', value: 'comtrade' },
  { title: t('files.otherFiles'), value: 'file' },
])
const nameOf = (n) => connections.value.find((c) => c.connectionNumber === n)?.name || n
const fmt = (v) => (v ? new Date(v).toLocaleString() : '')

// one row per record
const rows = computed(() =>
  records.value
    .filter((r) => r.parts.length)
    .map((r) => {
      const main = r.parts.find((p) => ['cfg', 'cff'].includes(p.content?.part)) || r.parts[0]
      const header = main.content?.header
      const has = (ext) => r.parts.some((p) => p.fileId && p.content?.part === ext)
      const bad = r.parts.find((p) => p.status !== 'stored')
      return {
        recordKey: r.recordKey,
        parts: r.parts,
        name: r.parts.length > 1 ? main.name.replace(/\.[^.]*$/, '') : main.name,
        station: main.group1,
        device: main.connectionName || t('files.directions.' + main.direction),
        time: main.sourceTime || main.createdAt,
        trigger: header?.triggerTime || '',
        size: r.parts.reduce((s, p) => s + (p.size || 0), 0),
        status: (bad || main).status,
        error: r.parts.map((p) => p.error).find(Boolean) || '',
        incomplete: r.parts.some((p) => p.content?.incomplete),
        keep: r.parts.every((p) => p.keep),
        downloadable: r.parts.some((p) => p.fileId),
        viewId: has('cff') || (has('cfg') && has('dat')) ? main._id : null,
      }
    }))
const selectedParts = computed(() =>
  rows.value.filter((r) => selected.value.includes(r.recordKey)).flatMap((r) => r.parts))
const unverified = computed(() => selectedParts.value.some((p) => !p.fileId || !p.verifiedAt))
const chosenUnverified = computed(() =>
  entries.value.some((e) => chosen.value.includes(e.path) && !e.stored?.verified))

const headers = computed(() => [
  { title: t('files.time'), key: 'time' },
  { title: t('files.station'), key: 'station' },
  { title: t('files.device'), key: 'device' },
  { title: t('files.name'), key: 'name' },
  { title: t('files.size'), key: 'size' },
  { title: t('files.statusTitle'), key: 'status' },
  { title: '', key: 'actions', sortable: false },
])
const deviceHeaders = computed(() => [
  { title: t('files.name'), key: 'name' },
  { title: t('files.size'), key: 'size' },
  { title: t('files.time'), key: 'time' },
  { title: t('files.tabs.stored'), key: 'stored', sortable: false },
])
const requestHeaders = computed(() => [
  { title: t('files.time'), key: 'createdAt' },
  { title: t('files.requestType'), key: 'type' },
  { title: t('files.device'), key: 'device' },
  { title: t('files.name'), key: 'what' },
  { title: t('suppression.author'), key: 'createdBy' },
  { title: t('files.statusTitle'), key: 'status', minWidth: 160 },
  { title: '', key: 'actions', sortable: false },
])

const statusColor = (s) =>
  ({ stored: 'success', done: 'success', failed: 'error', quarantine: 'warning', unknown: 'warning',
    running: 'primary', transferring: 'primary', pending: 'info' })[s]
const percent = (p) => (p.size > 0 ? (100 * p.bytes) / p.size : 0)
const targets = (r) =>
  (r.params?.paths || r.params?.files?.map((f) => f.path) || [r.params?.path || '']).join(', ')

function fail(err) {
  errorText.value = err.message
}

async function loadConnections() {
  const r = await fileApi('listConnections')
  connections.value = r.connections
  Object.assign(rights, r.rights)
  if (!device.value) device.value = clients.value[0]?.connectionNumber ?? null
}

async function loadFiles() {
  const sequence = ++loadSequence
  const query = { ...filter, page: page.value, limit: PAGE_SIZE }
  if (query.begin) query.begin = new Date(query.begin + 'T00:00:00').toISOString()
  if (query.end) query.end = new Date(query.end + 'T23:59:59.999').toISOString()
  if (tab.value === 'quarantine') query.status = 'quarantine'
  if (tab.value === 'published') query.published = true
  const r = await fileApi('listFiles', query)
  if (sequence !== loadSequence) return
  records.value = r.records
  total.value = r.total
  storage.value = r.storage
  // keep only selections that are still shown
  const shown = new Set(r.records.map((x) => x.recordKey))
  selected.value = selected.value.filter((k) => shown.has(k))
}

async function loadRequests() {
  requests.value = (await fileApi('listRequests', { limit: 100 })).requests
}

async function load() {
  clearTimeout(timer)
  if (disposed) return
  let running = false
  try {
    if (!document.hidden) {
      if (tab.value === 'transfers') await loadRequests()
      else if (tab.value !== 'devices') await loadFiles()
      running = requests.value.some((r) => ['pending', 'running'].includes(r.status))
    }
  } catch (err) {
    fail(err)
  }
  if (disposed) return
  clearTimeout(timer)
  timer = setTimeout(load, running ? FAST_MS : SLOW_MS)
}

async function refresh() {
  loading.value = true
  try {
    await loadConnections()
    await load()
  } catch (err) {
    fail(err)
  } finally {
    loading.value = false
  }
}

async function act(route, body) {
  try {
    const r = await fileApi(route, body)
    errorText.value = ''
    await load()
    return r
  } catch (err) {
    fail(err)
    return null
  }
}

// waits for a request to end, for listing and testing a device
async function result(requestId) {
  for (;;) {
    const [r] = (await fileApi('listRequests', { id: requestId })).requests
    if (!r || !['pending', 'running'].includes(r.status)) return r
    await new Promise((resolve) => setTimeout(resolve, 700))
    if (disposed) return null
  }
}

async function ask(route, body) {
  browsing.value = true
  errorText.value = ''
  infoText.value = ''
  try {
    const connection = device.value
    const r = await result((await fileApi(route, body)).requestId)
    if (!r || connection !== device.value) return null
    if (r.status !== 'done') throw new Error(r.error || t('files.requestStatus.' + r.status))
    return r.result
  } catch (err) {
    fail(err)
    return null
  } finally {
    browsing.value = false
  }
}

async function browse(path = folder.value) {
  chosen.value = []
  entries.value = []
  const r = await ask('requestList', { connectionNumber: device.value, path })
  if (!r) return
  folder.value = r.directory
  entries.value = r.entries
  if (r.truncated) infoText.value = t('files.truncated')
}

async function test() {
  const r = await ask('requestTest', { connectionNumber: device.value })
  if (!r) return
  infoText.value = t('files.testOk', { n: r.count ?? 0 })
  if (r.entries) {
    folder.value = r.directory
    entries.value = r.entries
  }
  await loadConnections().catch(fail)
}

async function retrieve() {
  const ok = await act('requestRetrieve', { connectionNumber: device.value, paths: chosen.value })
  if (!ok) return
  chosen.value = []
  tab.value = 'transfers'
}

async function doDeleteDevice() {
  deleteDevice.value = false
  if (await act('requestDeleteSource', { connectionNumber: device.value, paths: chosen.value })) {
    chosen.value = []
    tab.value = 'transfers'
  }
}

const ids = () => selectedParts.value.map((p) => p._id)

function downloadSelected() {
  const list = selectedParts.value.filter((p) => p.fileId).map((p) => p._id)
  if (list.length) saveUrl(downloadUrl(list.length === 1 ? { id: list[0] } : { ids: list.join(',') }))
}
function downloadRecord(row) {
  const stored = row.parts.filter((p) => p.fileId)
  saveUrl(downloadUrl(stored.length === 1 ? { id: stored[0]._id } : { record: stored[0]._id }))
}
async function verify() {
  const r = await act('verify', { ids: ids() })
  if (r) infoText.value = t('files.verified', { ok: r.results.filter((x) => x.ok).length, n: r.results.length })
}
const keep = (on) => act('setKeep', { ids: ids(), keep: on })
const release = () => act('releaseQuarantine', { ids: ids() })

function openDelete() {
  deleteStored.value = true
  // files the device still has, per connection that allows deleting
  deviceTargets.value = clients.value
    .filter((c) => c.allowDelete)
    .map((c) => ({
      number: c.connectionNumber,
      name: c.name,
      on: false,
      paths: selectedParts.value
        .filter((p) => p.protocolConnectionNumber === c.connectionNumber && p.direction === 'retrieved' &&
          !p.sourceDeletedAt)
        .map((p) => p.sourcePath),
    }))
    .filter((d) => d.paths.length)
  deleteDialog.value = true
}
async function doDelete() {
  deleteDialog.value = false
  const list = ids()
  // the device first: the catalog then knows which entries to drop
  for (const d of deviceTargets.value.filter((x) => x.on))
    await act('requestDeleteSource', { connectionNumber: d.number, paths: d.paths })
  if (deleteStored.value) await act('deleteFiles', { ids: list })
  selected.value = []
}

function openPublish(on) {
  publishOn.value = on
  target.value = servers.value[0]?.connectionNumber ?? null
  publishDialog.value = true
}
async function doPublish() {
  publishDialog.value = false
  await act(publishOn.value ? 'publish' : 'unpublish', { ids: ids(), connectionNumber: target.value })
}

function openSend() {
  if (selectedParts.value.length < 1) return
  target.value = senders.value[0]?.connectionNumber ?? null
  sendDir.value = senders.value[0]?.directories?.[0] || ''
  sendName.value = ''
  sendDialog.value = true
}
async function doSend() {
  sendDialog.value = false
  if (await act('requestSend', { ids: ids(), connectionNumber: target.value, directory: sendDir.value }))
    tab.value = 'transfers'
}

async function doUpload() {
  uploading.value = true
  const form = new FormData()
  form.append('group1', uploadGroup.value)
  for (const f of [uploadFiles.value].flat()) form.append('files', f)
  try {
    await fileApi('upload', form)
    uploadDialog.value = false
    uploadFiles.value = []
    await load()
  } catch (err) {
    fail(err)
  } finally {
    uploading.value = false
  }
}

watch(tab, () => {
  infoText.value = ''
  errorText.value = ''
  selected.value = []
  records.value = []
  page.value = 1
  load()
})
watch(filter, () => {
  page.value = 1
  load()
})
watch(page, load)
watch(device, () => {
  entries.value = []
  chosen.value = []
  folder.value = current.value?.directories?.[0] || ''
})

onMounted(refresh)
onUnmounted(() => {
  disposed = true
  clearTimeout(timer)
})
</script>

<style scoped>
.files-root {
  height: 100vh;
  display: flex;
  flex-direction: column;
}
.files-root > .v-alert {
  flex: 0 0 auto;
}
.files-bar,
.files-filters {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
  min-height: 48px;
}
.files-filters > .v-input {
  flex: 0 1 210px;
  min-width: 140px;
}
.files-grid {
  flex: 1 1 auto;
  min-height: 0;
}
.files-grid :deep(th),
.files-grid :deep(td) {
  padding: 0 8px !important;
}
.files-part {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  font-size: 12px;
  padding: 2px 0;
}
.files-what {
  display: inline-block;
  max-width: 340px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  vertical-align: middle;
}
.files-progress {
  max-width: 180px;
}
</style>
