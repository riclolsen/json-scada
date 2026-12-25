<template>
  <v-dialog v-model="open" max-width="820" scrollable>
    <v-card>
      <v-card-title>{{ $t('equipment.uns.settings') }}</v-card-title>
      <v-card-text>
        <v-progress-linear v-if="loading && !form" indeterminate></v-progress-linear>
        <v-alert v-if="problem" type="error" variant="tonal" density="compact" class="mb-3">{{ problem }}</v-alert>

        <template v-if="form">
          <p class="text-body-medium mb-3">{{ $t('equipment.uns.settingsHint') }}</p>

          <v-select
            v-if="publishers.connections.length > 1"
            :model-value="form._id"
            :items="publishers.connections"
            item-title="name"
            item-value="_id"
            :label="$t('equipment.uns.connection')"
            @update:model-value="select"
          ></v-select>

          <v-card v-if="form._id" variant="tonal" class="pa-3 mb-4">
            <div class="d-flex flex-wrap ga-2 align-center">
              <v-chip size="small" :color="stats?.isConnected ? 'success' : 'error'">
                {{ $t(stats?.isConnected ? 'equipment.uns.connected' : 'equipment.uns.disconnected') }}
              </v-chip>
              <v-chip v-if="stats && stats.source !== 'ok'" size="small" color="warning">
                {{ $t('equipment.uns.sourceUnavailable') }}
              </v-chip>
              <v-chip v-if="service" size="small" variant="outlined">{{ serviceState }}</v-chip>
              <v-progress-circular v-else-if="asking" size="18" width="2" indeterminate></v-progress-circular>
              <v-spacer></v-spacer>
              <template v-if="service?.manageable">
                <v-btn v-if="!running" size="small" variant="text" :loading="busy === 'start'" @click="control('start')">
                  {{ $t('common.start') }}
                </v-btn>
                <template v-else>
                  <v-btn size="small" variant="text" :loading="busy === 'restart'" @click="control('restart')">
                    {{ $t('admin.protocolDriverInstances.restart') }}
                  </v-btn>
                  <v-btn size="small" variant="text" :loading="busy === 'stop'" @click="control('stop')">
                    {{ $t('common.stop') }}
                  </v-btn>
                </template>
              </template>
            </div>
            <div v-if="stats" class="text-body-small mt-2">
              {{ $t('equipment.uns.status', {
                assets: stats.assets ?? 0, skipped: stats.skippedAssets ?? 0, waiting: stats.spoolPending ?? 0,
              }) }}
            </div>
          </v-card>

          <v-row density="compact">
            <v-col cols="12">
              <v-switch
                v-model="form.enabled"
                :label="$t('equipment.uns.publisherEnabled')"
                color="primary"
                density="compact"
                hide-details
              ></v-switch>
            </v-col>
            <v-col cols="12">
              <v-combobox
                v-model="form.endpointURLs"
                :label="$t('equipment.uns.broker')"
                placeholder="mqtts://broker:8883"
                multiple
                chips
                closable-chips
                :delimiters="[' ', ',']"
                :hint="$t('equipment.uns.brokerHint')"
                persistent-hint
                :error-messages="badUrl ? $t('admin.protocolConnections.rulesInvalidEndpoint') : ''"
              ></v-combobox>
            </v-col>
            <v-col cols="12" sm="6">
              <v-text-field
                v-model.trim="form.publishTopicRoot"
                :label="$t('equipment.uns.enterprise')"
                placeholder="acme"
                :hint="$t('equipment.uns.enterpriseHint')"
                persistent-hint
                :error-messages="badEnterprise ? $t('admin.protocolConnections.rulesInvalidTopic') : ''"
              ></v-text-field>
            </v-col>
            <v-col cols="12" sm="6">
              <v-text-field
                v-model.trim="form.clientId"
                :label="$t('admin.protocolConnections.clientId')"
                :placeholder="'json-scada-uns-' + form.protocolDriverInstanceNumber"
                persistent-placeholder
              ></v-text-field>
            </v-col>
            <v-col cols="12" sm="6">
              <v-text-field
                v-model.trim="form.username"
                :label="$t('admin.protocolConnections.username')"
                autocomplete="off"
              ></v-text-field>
            </v-col>
            <v-col cols="12" sm="6">
              <v-text-field
                v-model="form.password"
                type="password"
                :label="$t('admin.protocolConnections.password')"
                autocomplete="new-password"
              ></v-text-field>
            </v-col>
          </v-row>

          <v-expansion-panels variant="accordion" class="mt-2">
            <v-expansion-panel :title="$t('admin.protocolConnections.tlsParameters')">
              <v-expansion-panel-text>
                <v-switch
                  v-model="form.useSecurity"
                  :label="$t('equipment.uns.tls')"
                  color="primary"
                  density="compact"
                  hide-details
                ></v-switch>
                <template v-if="form.useSecurity">
                  <v-switch
                    v-model="form.chainValidation"
                    :label="$t('equipment.uns.verify')"
                    color="primary"
                    density="compact"
                    hide-details
                  ></v-switch>
                  <v-text-field
                    v-for="f in certificateFields"
                    :key="f.field"
                    v-model.trim="form[f.field]"
                    :label="$t('admin.protocolConnections.' + f.label)"
                  ></v-text-field>
                </template>
              </v-expansion-panel-text>
            </v-expansion-panel>
            <v-expansion-panel :title="$t('admin.protocolConnections.options')">
              <v-expansion-panel-text>
                <v-alert v-if="!options" type="warning" variant="tonal" density="compact">
                  {{ $t('equipment.uns.badOptions') }}
                </v-alert>
                <v-row v-else density="compact">
                  <v-col cols="12">
                    <v-switch
                      v-model="options.telemetryRetain"
                      :label="$t('equipment.uns.retain')"
                      :hint="$t('equipment.uns.retainHint')"
                      persistent-hint
                      color="primary"
                      density="compact"
                    ></v-switch>
                  </v-col>
                  <v-col v-for="f in numberOptions" :key="f.key" cols="12" sm="6">
                    <v-text-field
                      v-model.number="options[f.key]"
                      type="number"
                      :min="f.min"
                      :label="$t('equipment.uns.' + f.key)"
                      :placeholder="String(OPTION_DEFAULTS[f.key])"
                      persistent-placeholder
                    ></v-text-field>
                  </v-col>
                </v-row>
              </v-expansion-panel-text>
            </v-expansion-panel>
          </v-expansion-panels>
        </template>
      </v-card-text>
      <v-card-actions>
        <v-spacer></v-spacer>
        <v-btn variant="text" @click="open = false">{{ $t('common.close') }}</v-btn>
        <v-btn color="primary" variant="tonal" :disabled="!valid || !!busy" :loading="busy === 'save'" @click="save">
          {{ $t('common.save') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup>
  // Broker and service of the Unified Namespace publisher (MQTT-UNS driver).
  // Less used settings (cipher list, TLS versions, model selection) are in the
  // protocol connection of the Admin page.
  import { computed, onUnmounted, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import {
    controlPublisher, instanceOf, loadPublishers, loadServices, newPublisher, OPTION_DEFAULTS, readOptions, savePublisher,
    validEnterprise, validUrl, writeOptions,
  } from '../lib/unsPublisher'

  const emit = defineEmits(['notify', 'loaded'])
  const open = defineModel('open', { type: Boolean })
  const { t } = useI18n()

  const publishers = ref({ connections: [], instances: [] })
  const services = ref([])
  const form = ref(null)
  const options = ref(null)
  const loading = ref(false)
  const asking = ref(false)
  const problem = ref('')
  const busy = ref('')

  const certificateFields = [
    { field: 'rootCertFilePath', label: 'rootCertificateFilePath' },
    { field: 'localCertFilePath', label: 'localCertificateFilePath' },
    { field: 'privateKeyFilePath', label: 'privateCertificateFile' },
  ]
  const numberOptions = [
    { key: 'pollIntervalMs', min: 100 },
    { key: 'heartbeatSeconds', min: 0 },
    { key: 'spoolMaxMB', min: 1 },
    { key: 'spoolMaxHours', min: 1 },
    { key: 'replayMessagesPerSecond', min: 1 },
  ]

  const saved = computed(() => publishers.value.connections.find((c) => c._id === form.value?._id))
  // the publisher writes its stats every 30 s
  const stats = computed(() => {
    const s = saved.value?.stats
    return s && Date.now() - new Date(s.timeTag).getTime() < 90000 ? s : null
  })
  const service = computed(() => instanceOf(services.value, saved.value))
  const running = computed(() => ['RUNNING', 'PAUSED', 'STARTING', 'STOPPING'].includes(service.value?.state))
  const serviceState = computed(() => {
    const s = service.value
    const state = !s.manageable ? 'notManageable' : !s.installed ? 'notInstalled' : s.restartPending ? 'restartPending' : s.state
    return t('admin.protocolDriverInstances.serviceStates.' + state)
  })

  const badUrl = computed(() => form.value.endpointURLs.some((u) => !validUrl(u)))
  const badEnterprise = computed(() => !!form.value.publishTopicRoot && !validEnterprise(form.value.publishTopicRoot))
  const valid = computed(
    () => !!form.value && form.value.endpointURLs.length > 0 && !badUrl.value && validEnterprise(form.value.publishTopicRoot))

  function select(id) {
    const c = publishers.value.connections.find((x) => x._id === id)
    form.value = c ? { ...newPublisher(), ...c, endpointURLs: [...(c.endpointURLs || [])] } : newPublisher()
    options.value = readOptions(form.value)
  }

  // Only informative: the settings can be edited without it. One request at a
  // time, as the server can take longer than the refresh interval.
  async function loadStates() {
    if (asking.value) return
    asking.value = true
    services.value = await loadServices().catch(() => services.value)
    asking.value = false
  }

  // Refreshes the status; the form is filled only when it is opened.
  async function load(fill) {
    loading.value = true
    loadStates()
    try {
      publishers.value = await loadPublishers()
      // a refresh keeps the error of the last action
      if (fill) {
        problem.value = ''
        select(publishers.value.connections[0]?._id)
      }
      emit('loaded', publishers.value.connections[0]?.publishTopicRoot || '')
    } catch (e) {
      problem.value = e.message
    } finally {
      loading.value = false
    }
  }

  async function run(name, work) {
    busy.value = name
    try {
      await work()
      problem.value = ''
    } catch (e) {
      problem.value = e.message
    } finally {
      busy.value = ''
    }
  }

  const save = () =>
    run('save', async () => {
      const body = { ...form.value }
      if (options.value) body.options = writeOptions(options.value)
      delete body.stats // written by the publisher
      const r = await savePublisher(body, publishers.value.instances)
      emit('notify', t(r.restartScheduled ? 'equipment.uns.savedRestart' : 'equipment.uns.saved'))
      const id = form.value._id
      await load(false)
      select(id || publishers.value.connections.at(-1)?._id)
    })

  const control = (op) =>
    run(op, async () => {
      await controlPublisher(op, form.value)
      await load(false)
    })

  let timer = null
  watch(open, (v) => {
    clearInterval(timer)
    if (!v) return
    form.value = null
    problem.value = ''
    load(true)
    timer = setInterval(() => {
      if (!document.hidden && !busy.value) load(false)
    }, 5000)
  })
  onUnmounted(() => clearInterval(timer))
</script>
