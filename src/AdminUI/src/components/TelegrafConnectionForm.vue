<!-- Fields of a TELEGRAF connection (driver: src/telegraf-go). Edits the
  connection object of the dialog it is in; the server validates it on save. -->
<template>
  <div class="telegraf-form">
    <v-alert v-if="!options" type="error" variant="tonal" density="compact" class="mb-3">
      {{ $t('admin.telegraf.badOptions') }}
      <v-btn size="small" variant="tonal" class="ms-2" @click="reset">{{ $t('admin.telegraf.reset') }}</v-btn>
    </v-alert>
    <v-textarea v-if="!options" v-model="connection.options" label="options" rows="6"></v-textarea>

    <template v-else>
      <v-alert v-if="connection.stats?.configError || connection.stats?.lastError" type="warning" variant="tonal"
        density="compact" class="mb-3">
        {{ connection.stats.configError || connection.stats.lastError }}
      </v-alert>
      <v-alert v-if="pending" type="info" variant="tonal" density="compact" class="mb-3">
        {{ $t('admin.telegraf.pending') }} {{ $t('admin.telegraf.loadsPending') }}
        <v-btn size="small" variant="tonal" class="ms-2" :loading="applying" @click="applyConfig">
          {{ $t('admin.telegraf.apply') }}
        </v-btn>
      </v-alert>
      <div v-if="instance" class="text-body-small text-medium-emphasis mb-2">
        {{ $t('admin.telegraf.revisions', {
          saved: instance.configSavedRevision || 0,
          requested: instance.configRequestedRevision || 0,
          applied: connection.stats?.configAppliedRevision ?? '—',
        }) }}
      </div>

      <v-select :model-value="options.mode" :items="modes" :label="$t('admin.telegraf.mode')"
        @update:model-value="(v) => edit((o) => setMode(o, v, catalog))"></v-select>

      <template v-if="options.mode === 'managed' && options.input">
        <v-row>
          <v-col cols="12" md="6">
            <v-autocomplete :model-value="(generic ? 'any:' : 'profile:') + options.input.plugin" :items="inputItems"
              :loading="listing" :label="$t('admin.telegraf.input')" auto-select-first
              @focus="selectText" @update:model-value="chooseInput"></v-autocomplete>
          </v-col>
          <v-col cols="12" md="6">
            <v-text-field type="number" min="1" :model-value="options.input.intervalMs / 1000"
              :label="$t('admin.telegraf.interval')"
              @update:model-value="(v) => edit((o) => (o.input.intervalMs = Math.round(Number(v) * 1000)))"></v-text-field>
          </v-col>
        </v-row>
        <TelegrafPlugin v-if="generic" kind="inputs" :plugin="options.input.plugin" :instance="instanceNumber"
          :model-value="options.input.config" @update:model-value="(v) => edit((o) => (o.input.config = v))" />
        <template v-for="(setting, name) in generic ? {} : profile?.settings" :key="name">
          <v-switch v-if="setting.type === 'bool'" inset color="primary" hide-details
            :model-value="settingValue(name, setting)" :label="$t('admin.telegraf.settings.' + name)"
            @update:model-value="(v) => edit((o) => setSetting(o, name, v))"></v-switch>
          <v-combobox v-else-if="setting.type === 'stringList' || setting.type === 'oidList'" multiple chips closable-chips
            :model-value="settingValue(name, setting) || []" :label="$t('admin.telegraf.settings.' + name)"
            :hint="setting.type === 'oidList' ? $t('admin.telegraf.oidHint') : ''" persistent-hint
            @update:model-value="(v) => edit((o) => setSetting(o, name, v))"></v-combobox>
          <v-text-field v-else :type="setting.type === 'int' ? 'number' : 'text'"
            :model-value="options.input.settings?.[name] ?? ''" :placeholder="String(setting.default ?? '')"
            persistent-placeholder :label="$t('admin.telegraf.settings.' + name)"
            :hint="setting.type !== 'secret' ? '' : $t('admin.telegraf.' + (setting.format === 'snmpAgent' ? 'snmpSecretHint' : 'secretHint'))"
            persistent-hint
            @update:model-value="(v) => edit((o) => setSetting(o, name, setting.type === 'int' && v !== '' ? Number(v) : v))"></v-text-field>
        </template>
        <v-autocomplete v-if="!generic && profile && !profile.fieldsSetting" multiple chips closable-chips :items="Object.keys(profile.fields)"
          :model-value="selectedFields(options, profile)" :label="$t('admin.telegraf.fields')"
          @update:model-value="(v) => edit((o) => setFields(o, profile, v))"></v-autocomplete>
      </template>

      <template v-if="options.mode === 'output'">
        <v-autocomplete :model-value="options.output.plugin || null" :items="outputItems" :loading="listing"
          :label="$t('admin.telegraf.plugins.output')" auto-select-first @focus="selectText"
          @update:model-value="(v) => v && v !== options.output.plugin && edit((o) => (o.output = { plugin: v, config: {} }))"></v-autocomplete>
        <TelegrafPlugin v-if="options.output.plugin" kind="outputs" :plugin="options.output.plugin"
          :instance="instanceNumber" :model-value="options.output.config || {}"
          @update:model-value="(v) => edit((o) => (o.output.config = v))" />
        <div class="text-title-medium mt-2">{{ $t('admin.telegraf.plugins.source') }}</div>
        <div class="text-body-small text-medium-emphasis mb-2">{{ $t('admin.telegraf.plugins.sourceHint') }}</div>
        <v-combobox multiple chips closable-chips :model-value="options.source.group1 || []" label="group1"
          @update:model-value="(v) => edit((o) => (o.source.group1 = v))"></v-combobox>
        <v-combobox multiple chips closable-chips :model-value="options.source.tags || []"
          :label="$t('admin.telegraf.plugins.tags')" @update:model-value="(v) => edit((o) => (o.source.tags = v))"></v-combobox>
        <v-row>
          <v-col cols="12" md="6">
            <v-text-field type="number" min="1" :model-value="options.source.intervalMs / 1000"
              :label="$t('admin.telegraf.plugins.sendInterval')"
              @update:model-value="(v) => edit((o) => (o.source.intervalMs = Math.round(Number(v) * 1000)))"></v-text-field>
          </v-col>
          <v-col cols="12" md="6">
            <v-text-field :model-value="options.source.measurement || ''" placeholder="jsonscada" persistent-placeholder
              :label="$t('admin.telegraf.measurement')"
              @update:model-value="(v) => edit((o) => (o.source.measurement = v || 'jsonscada'))"></v-text-field>
          </v-col>
        </v-row>
      </template>
      <v-alert v-if="listError && options.mode !== 'external'" type="warning" variant="tonal" density="compact" class="mb-3">
        {{ $t('admin.telegraf.plugins.notListed') }} {{ listError }}
        <v-btn size="small" variant="tonal" class="ms-2" @click="refreshPlugins">{{ $t('admin.telegraf.plugins.retry') }}</v-btn>
      </v-alert>

      <template v-if="options.mode !== 'output'">
      <v-text-field :model-value="options.mapping.namespace" :label="$t('admin.telegraf.namespace')"
        :hint="$t('admin.telegraf.namespaceHint')" persistent-hint
        @update:model-value="(v) => edit((o) => (o.mapping.namespace = v))"></v-text-field>
      <v-row>
        <v-col v-for="i in 3" :key="i" cols="12" md="4">
          <v-text-field :model-value="options.mapping.groups?.[i - 1] || ''" :label="'group' + i"
            @update:model-value="(v) => setGroup(i - 1, v)"></v-text-field>
        </v-col>
      </v-row>
      <v-row>
        <v-col v-for="name in LIMITS" :key="name" cols="12" md="3">
          <v-text-field type="number" min="1" :model-value="options.limits[name] ?? ''"
            :label="$t('admin.telegraf.limits.' + name)" @update:model-value="(v) => setLimit(name, v)"></v-text-field>
        </v-col>
      </v-row>
      </template>

      <template v-if="options.mode === 'external'">
        <v-row>
          <v-col cols="12" md="6">
            <v-text-field v-model="connection.ipAddressLocalBind" placeholder="0.0.0.0:51940"
              :label="$t('admin.protocolConnections.bindIpPort')"></v-text-field>
          </v-col>
          <v-col cols="12" md="6">
            <v-combobox v-model="connection.ipAddresses" multiple chips closable-chips
              :label="$t('admin.telegraf.allowedAddresses')"></v-combobox>
          </v-col>
          <v-col cols="12" md="6">
            <v-text-field v-model="connection.username" :label="$t('admin.telegraf.username')" autocomplete="off"></v-text-field>
          </v-col>
          <v-col cols="12" md="6">
            <v-text-field v-model="connection.password" type="password" :label="$t('admin.telegraf.password')"
              autocomplete="new-password"></v-text-field>
          </v-col>
          <v-col cols="12" md="6">
            <v-text-field v-model="connection.localCertFilePath" :label="$t('admin.telegraf.certFile')"></v-text-field>
          </v-col>
          <v-col cols="12" md="6">
            <v-text-field v-model="connection.privateKeyFilePath" :label="$t('admin.telegraf.keyFile')"></v-text-field>
          </v-col>
        </v-row>
        <div class="d-flex ga-6">
          <v-switch v-model="connection.allowTLSv12" inset color="primary" hide-details label="TLS 1.2"></v-switch>
          <v-switch v-model="connection.allowTLSv13" inset color="primary" hide-details label="TLS 1.3"></v-switch>
        </div>
      </template>

      <template v-if="options.mode === 'external' || generic">
        <div class="text-title-medium mt-2">{{ $t('admin.telegraf.rules') }}</div>
        <div v-if="generic" class="text-body-small text-medium-emphasis mb-2">{{ $t('admin.telegraf.plugins.rulesHint') }}</div>
        <v-card v-for="(rule, r) in options.mapping.rules" :key="r" variant="outlined" class="pa-3 my-2">
          <v-row>
            <v-col cols="12" md="5">
              <v-text-field :model-value="rule.measurement" :label="$t('admin.telegraf.measurement')" hide-details
                @update:model-value="(v) => edit((o) => (o.mapping.rules[r].measurement = v))"></v-text-field>
            </v-col>
            <v-col cols="10" md="6">
              <v-combobox multiple chips closable-chips hide-details :model-value="rule.identityTags || []"
                :label="$t('admin.telegraf.identityTags')"
                @update:model-value="(v) => edit((o) => (o.mapping.rules[r].identityTags = v))"></v-combobox>
            </v-col>
            <v-col cols="2" md="1">
              <v-btn icon="mdi-delete-outline" variant="text" size="small" :title="$t('admin.common.delete')"
                @click="removeRule(r)"></v-btn>
            </v-col>
          </v-row>
          <v-row v-for="(field, name) in rule.fields" :key="name" dense class="align-center">
            <v-col cols="12" md="3"><code>{{ name }}</code></v-col>
            <v-col cols="6" md="2">
              <v-select :model-value="field.type || ''" :items="types" density="compact" hide-details
                :label="$t('admin.telegraf.type')" @update:model-value="(v) => setType(r, name, v)"></v-select>
            </v-col>
            <v-col v-if="field.type === 'digital'" cols="6" md="6">
              <v-text-field :model-value="(field.trueValues || []).join(', ')" density="compact" hide-details
                :label="$t('admin.telegraf.trueValues')"
                @change="(e) => setProperty(r, name, 'trueValues', parseTrueValues(e.target.value))"></v-text-field>
            </v-col>
            <v-col v-else cols="6" md="6">
              <v-text-field v-if="field.type === 'analog'" :model-value="field.unit || ''" density="compact"
                hide-details :label="$t('admin.telegraf.unit')"
                @update:model-value="(v) => setProperty(r, name, 'unit', v)"></v-text-field>
            </v-col>
            <v-col cols="2" md="1">
              <v-btn icon="mdi-close" variant="text" size="x-small" :title="$t('admin.common.delete')"
                @click="edit((o) => delete o.mapping.rules[r].fields[name])"></v-btn>
            </v-col>
          </v-row>
          <div class="d-flex align-center ga-2 mt-2">
            <v-text-field v-model="newField[r]" density="compact" hide-details
              :label="$t('admin.telegraf.fieldName')" @keydown.enter.prevent="addField(r)"></v-text-field>
            <v-btn variant="tonal" size="small" @click="addField(r)">{{ $t('admin.telegraf.addField') }}</v-btn>
          </div>
        </v-card>
        <v-btn variant="tonal" size="small" @click="edit((o) => (o.mapping.rules ||= []).push(newRule()))">
          {{ $t('admin.telegraf.addRule') }}
        </v-btn>
      </template>

      <template v-if="options.mode === 'external'">
        <div class="text-title-medium mt-4">{{ $t('admin.telegraf.agentOutput') }}</div>
        <v-text-field v-model="serverName" density="compact" :label="$t('admin.telegraf.serverName')"></v-text-field>
        <pre class="agent-output">{{ output }}</pre>
        <v-btn variant="tonal" size="small" prepend-icon="mdi-content-copy" @click="copyOutput">
          {{ copied ? $t('admin.telegraf.copied') : $t('admin.telegraf.copy') }}
        </v-btn>
      </template>

      <div class="mt-4">
        <v-btn variant="tonal" :loading="validating" @click="validate">{{ $t('admin.telegraf.validate') }}</v-btn>
      </div>
      <v-alert v-if="result" :type="result.errors.length ? 'error' : result.warnings.length ? 'warning' : 'success'"
        variant="tonal" density="compact" class="mt-2">
        <div v-for="m in [...result.errors, ...result.warnings]" :key="m">{{ m }}</div>
        <div v-if="!result.errors.length && !result.warnings.length">{{ $t('admin.telegraf.valid') }}</div>
      </v-alert>
      <TelegrafPreview :connection="connection" :mode="options.mode" :can-map="generic" @rules="useRules" />

      <details class="mt-3 mb-3">
        <summary>options (JSON)</summary>
        <pre class="agent-output">{{ JSON.stringify(options, null, 2) }}</pre>
      </details>
    </template>
  </div>
</template>

<script setup>
  import { ref, reactive, computed, watch, onMounted, onUnmounted } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { postJson } from '../lib/adminList'
  import TelegrafPlugin from './TelegrafPlugin.vue'
  import TelegrafPreview from './TelegrafPreview.vue'
  import {
    DEFAULT_OPTIONS, parseOptions, setMode, setPlugin, profileOf, setSetting, selectedFields, setFields,
    newRule, parseTrueValues, agentOutput, setAnyInput, isAnyInput, rulesOf, askPlugins, forgetPlugins,
  } from '../lib/telegraf'

  // the connection being edited: its properties are changed in place
  const connection = defineModel({ type: Object, required: true })
  const { t } = useI18n()
  const LIMITS = ['maxPoints', 'maxNewPointsPerMinute', 'staleAfterMs', 'maxSampleAgeMs']
  const types = ['', 'analog', 'digital', 'string']
  const modes = computed(() => [
    { title: t('admin.telegraf.managed'), value: 'managed' },
    { title: t('admin.telegraf.external'), value: 'external' },
    { title: t('admin.telegraf.plugins.outputMode'), value: 'output' },
  ])

  const catalog = ref(null)
  const instance = ref(null)
  const result = ref(null)
  const validating = ref(false)
  const applying = ref(false)
  const copied = ref(false)
  const newField = reactive({})
  const serverName = ref(window.location.hostname)

  const options = computed(() => parseOptions(connection.value.options))
  const profile = computed(() => profileOf(catalog.value, options.value?.input?.plugin))
  const generic = computed(() => isAnyInput(options.value))
  const instanceNumber = computed(() => Number(connection.value.protocolDriverInstanceNumber) || 1)
  const output = computed(() => agentOutput(connection.value, serverName.value))
  const pending = computed(
    () => (instance.value?.configSavedRevision || 0) > (instance.value?.configRequestedRevision || 0)
  )

  // a new connection starts from the defaults of the driver: nothing is
  // created automatically until asked
  watch(
    connection,
    (c) => {
      result.value = null
      c.ipAddresses ||= []
      if (c.options) return
      c.options = JSON.stringify(DEFAULT_OPTIONS)
      c.autoCreateTags = false
      c.commandsEnabled = false
    },
    { immediate: true }
  )

  function edit(change) {
    const o = parseOptions(connection.value.options)
    change(o)
    connection.value.options = JSON.stringify(o)
    result.value = null
  }
  const reset = () => (connection.value.options = JSON.stringify(DEFAULT_OPTIONS))

  // the plugins of the Telegraf of the instance, by kind
  const plugins = ref([])
  const listing = ref(false)
  const listError = ref('')
  const kind = computed(() => ({ managed: 'inputs', output: 'outputs' })[options.value?.mode] || '')
  const withCurrent = (names, name) => (!name || names.includes(name) ? names : [name, ...names])
  const inputItems = computed(() => [
    ...(catalog.value?.profiles || []).map((p) => ({
      title: `${p.plugin} (${t('admin.telegraf.plugins.profile')})`,
      value: 'profile:' + p.plugin,
    })),
    ...withCurrent(plugins.value, generic.value && options.value.input.plugin).map((p) => ({ title: p, value: 'any:' + p })),
  ])
  const outputItems = computed(() => withCurrent(plugins.value, options.value.output?.plugin))

  let asked = 0
  async function listPlugins() {
    const mine = ++asked
    plugins.value = []
    listError.value = ''
    listing.value = !!kind.value
    if (!kind.value) return
    try {
      const answer = await askPlugins(instanceNumber.value, kind.value)
      if (mine === asked) plugins.value = answer.plugins
    } catch (err) {
      if (mine === asked) listError.value = err.message
    }
    if (mine === asked) listing.value = false
  }
  watch([kind, instanceNumber], listPlugins, { immediate: true })
  function refreshPlugins() {
    forgetPlugins()
    listPlugins()
  }

  // so that typing searches instead of adding to the current name
  const selectText = (e) => setTimeout(() => e.target?.select?.())

  function chooseInput(value) {
    if (!value) return
    const i = value.indexOf(':')
    const [type, name] = [value.slice(0, i), value.slice(i + 1)]
    if (name === options.value.input.plugin && (type === 'any') === generic.value) return
    edit((o) => (type === 'any' ? setAnyInput(o, name) : setPlugin(o, name, catalog.value)))
  }

  // without rules a plugin of the list gives all its metrics
  function removeRule(r) {
    edit((o) => {
      o.mapping.rules.splice(r, 1)
      if (generic.value && !o.mapping.rules.length) delete o.mapping.rules
    })
  }
  const useRules = (rows) => edit((o) => (o.mapping.rules = rulesOf(rows)))
  const settingValue = (name, setting) => options.value.input.settings?.[name] ?? setting.default

  function setGroup(i, v) {
    edit((o) => {
      const groups = [0, 1, 2].map((k) => (k === i ? v : o.mapping.groups?.[k] || ''))
      while (groups.length && !groups[groups.length - 1]) groups.pop()
      if (groups.length) o.mapping.groups = groups
      else delete o.mapping.groups
    })
  }

  function setLimit(name, v) {
    edit((o) => {
      if (v === '' || v === null) delete o.limits[name]
      else o.limits[name] = Number(v)
    })
  }

  function setType(r, name, type) {
    edit((o) => (o.mapping.rules[r].fields[name] = type ? { type } : {}))
  }

  function setProperty(r, name, key, value) {
    edit((o) => {
      if (value === undefined || value === '') delete o.mapping.rules[r].fields[name][key]
      else o.mapping.rules[r].fields[name][key] = value
    })
  }

  function addField(r) {
    const name = (newField[r] || '').trim()
    if (!name) return
    edit((o) => (o.mapping.rules[r].fields[name] ||= {}))
    newField[r] = ''
  }

  async function copyOutput() {
    try {
      await navigator.clipboard.writeText(output.value)
      copied.value = true
      setTimeout(() => (copied.value = false), 2000)
    } catch (err) {
      console.warn(err) // no clipboard off https: the text can be selected
    }
  }

  async function validate() {
    validating.value = true
    try {
      const json = await postJson('/Invoke/auth/validateTelegrafConnection', { connection: connection.value })
      result.value = json.error ? { errors: [String(json.error)], warnings: [] } : json
    } catch (err) {
      result.value = { errors: [err.message], warnings: [] }
    }
    validating.value = false
  }

  async function readInstance() {
    try {
      const list = await (await fetch('/Invoke/auth/listProtocolDriverInstances')).json()
      if (!Array.isArray(list)) return
      instance.value = list.find(
        (i) =>
          i.protocolDriver === 'TELEGRAF' &&
          Number(i.protocolDriverInstanceNumber) === Number(connection.value.protocolDriverInstanceNumber)
      )
    } catch (err) {
      console.warn(err)
    }
  }
  watch(() => connection.value.protocolDriverInstanceNumber, readInstance)

  async function applyConfig() {
    applying.value = true
    try {
      await postJson('/Invoke/auth/applyProtocolDriverInstance', {
        protocolDriver: 'TELEGRAF',
        protocolDriverInstanceNumber: connection.value.protocolDriverInstanceNumber,
      })
    } catch (err) {
      console.warn(err)
    }
    await readInstance()
    applying.value = false
  }

  let timer = null
  onMounted(async () => {
    readInstance()
    timer = setInterval(readInstance, 5000)
    try {
      const json = await (await fetch('/Invoke/auth/telegrafCatalog')).json()
      if (!json.error) catalog.value = json
    } catch (err) {
      console.warn(err)
    }
  })
  onUnmounted(() => clearInterval(timer))
</script>

<style scoped>
  .agent-output {
    white-space: pre;
    overflow-x: auto;
    font-size: 0.8rem;
    padding: 8px;
    border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
    border-radius: 4px;
    margin-bottom: 8px;
    max-height: 320px;
  }
</style>
