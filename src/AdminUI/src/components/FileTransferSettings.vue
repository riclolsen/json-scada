<template>
  <v-card variant="outlined" class="ma-2 pa-3" :title="$t('files.settings.title')">
    <v-switch :model-value="!!value.enabled" :label="$t('files.settings.enabled')" color="primary" inset
      density="compact" hide-details @update:model-value="set('enabled', $event)"></v-switch>
    <template v-if="connection?.protocolDriver === 'FTP_SFTP'">
      <v-textarea :model-value="(connection.ipAddresses || []).join('\n')" :label="$t('files.settings.ipAddresses')"
        :hint="$t('files.settings.ipAddressesHint')" persistent-hint rows="1" auto-grow density="compact"
        variant="outlined" class="mt-2 mb-2" @update:model-value="setAddresses"></v-textarea>
      <v-select :model-value="protocol" :items="protocols" :label="$t('files.settings.protocol')" density="compact"
        variant="outlined" hide-details class="mb-2" @update:model-value="set('protocol', $event)"></v-select>
      <v-alert v-if="protocol === 'ftp'" type="warning" variant="tonal" density="compact" class="mb-2"
        :text="$t('files.settings.plainFtpWarning')"></v-alert>
      <v-text-field v-for="f in hostFields" :key="f.key" :model-value="connection[f.key] ?? ''"
        :type="f.type || 'text'" :label="$t('files.settings.' + f.label)"
        :hint="f.hint ? $t('files.settings.' + f.label + 'Hint') : undefined" :persistent-hint="!!f.hint"
        :autocomplete="f.type === 'password' ? 'new-password' : 'off'" density="compact" variant="outlined"
        class="mb-2" @update:model-value="setConnection(f.key, $event)"></v-text-field>
      <v-text-field v-if="protocol === 'sftp'" :model-value="value.hostKeyFingerprint ?? ''"
        :label="$t('files.settings.hostKeyFingerprint')" :hint="$t('files.settings.hostKeyFingerprintHint')"
        persistent-hint density="compact" variant="outlined" class="mb-2"
        @update:model-value="set('hostKeyFingerprint', $event)"></v-text-field>
      <v-switch v-if="isTls" :model-value="!!connection.chainValidation"
        :label="$t('files.settings.chainValidation')" color="primary" inset density="compact" hide-details
        @update:model-value="setConnection('chainValidation', !!$event)"></v-switch>
      <v-text-field v-if="protocol !== 'sftp'" :model-value="value.timeZone ?? ''"
        :label="$t('files.settings.timeZone')" :hint="$t('files.settings.timeZoneHint')" persistent-hint
        density="compact" variant="outlined" class="mb-2" @update:model-value="set('timeZone', $event)"></v-text-field>
      <template v-if="protocol !== 'ftp'">
        <v-switch :model-value="!!value.legacyAlgorithms" :label="$t('files.settings.legacyAlgorithms')"
          color="primary" inset density="compact" hide-details
          @update:model-value="set('legacyAlgorithms', $event)"></v-switch>
        <v-alert v-if="value.legacyAlgorithms" type="warning" variant="tonal" density="compact" class="mb-2"
          :text="$t('files.settings.legacyAlgorithmsHint')"></v-alert>
      </template>
      <v-switch :model-value="!!value.recursive" :label="$t('files.settings.recursive')" color="primary" inset
        density="compact" hide-details @update:model-value="set('recursive', $event)"></v-switch>
    </template>
    <template v-if="value.enabled && ['DNP3', 'DNP3_SERVER'].includes(connection?.protocolDriver)">
      <v-text-field :model-value="connection.username ?? ''" :label="$t('files.settings.username')"
        :hint="$t('files.settings.' + (isServer ? 'clientAuthHint' : 'deviceAuthHint'))" persistent-hint autocomplete="off" density="compact"
        variant="outlined" class="mt-2 mb-2" @update:model-value="setConnection('username', $event)"></v-text-field>
      <v-text-field :model-value="connection.password ?? ''" type="password" :label="$t('files.settings.password')"
        autocomplete="new-password" density="compact" variant="outlined" class="mb-2"
        @update:model-value="setConnection('password', $event)"></v-text-field>
    </template>
    <template v-if="value.enabled && isServer">
      <v-text-field v-for="f in serverFields" :key="f.key" :model-value="value[f.key] ?? f.fallback"
        :type="f.type" :label="$t('files.settings.' + f.key)" :hint="$t('files.settings.' + f.hint)"
        persistent-hint density="compact" variant="outlined" class="mt-2 mb-2"
        @update:model-value="set(f.key, $event)"></v-text-field>
      <v-switch :model-value="!!value.allowRemoteDelete" :label="$t('files.settings.allowRemoteDelete')"
        color="primary" inset density="compact" hide-details
        @update:model-value="set('allowRemoteDelete', $event)"></v-switch>
      <div class="text-body-small text-medium-emphasis">{{ $t('files.settings.allowRemoteDeleteHint') }}</div>
      <v-switch :model-value="!!value.allowUpload" :label="$t('files.settings.allowUpload')" color="primary" inset
        density="compact" hide-details @update:model-value="set('allowUpload', $event)"></v-switch>
      <template v-if="value.allowUpload">
        <v-alert type="warning" variant="tonal" density="compact" class="mb-2"
          :text="$t('files.settings.uploadWarning')"></v-alert>
        <v-textarea :model-value="lines(value.uploadPatterns)" :label="$t('files.settings.uploadPatterns')"
          :hint="$t('files.settings.uploadPatternsHint')" persistent-hint rows="2" auto-grow density="compact"
          variant="outlined" class="mt-2 mb-2" @update:model-value="set('uploadPatterns', $event)"></v-textarea>
      </template>
    </template>
    <template v-else-if="value.enabled">
      <v-textarea v-if="!isIec103" :model-value="lines(value.directories)" :label="$t('files.settings.directories')"
        :hint="$t('files.settings.' + directoriesHintKey)" persistent-hint rows="2" auto-grow density="compact"
        variant="outlined" class="mt-2 mb-2" @update:model-value="set('directories', $event)"></v-textarea>
      <v-textarea :model-value="lines(value.patterns)" :label="$t('files.settings.patterns')"
        :hint="$t('files.settings.patternsHint')" persistent-hint rows="2" auto-grow density="compact"
        variant="outlined" class="mb-2" @update:model-value="set('patterns', $event)"></v-textarea>
      <v-text-field v-for="f in fields" :key="f.key" :model-value="value[f.key] ?? f.fallback"
        :type="f.type" :label="$t('files.settings.' + f.key)" :hint="$t('files.settings.' + f.key + 'Hint')"
        persistent-hint density="compact" variant="outlined" class="mb-2"
        @update:model-value="set(f.key, $event)"></v-text-field>
      <div v-for="key in switches" :key="key" class="mb-1">
        <v-switch :model-value="!!value[key]" :label="$t('files.settings.' + key)" color="primary" inset
          density="compact" hide-details @update:model-value="set(key, $event)"></v-switch>
        <div class="text-body-small text-medium-emphasis">{{ $t('files.settings.' + key + 'Hint') }}</div>
      </div>
    </template>
  </v-card>
</template>

<script setup>
// The fileTransfer object of a protocol connection. The server normalises it
// (services/file-settings.js), lists are sent as text with one entry per line.
import { computed } from 'vue'

const props = defineProps({
  modelValue: { type: Object, default: null },
  // the whole connection: the FTP_SFTP driver has no other place for its host
  connection: { type: Object, default: null },
})
const emit = defineEmits(['update:modelValue', 'set-connection'])

const value = computed(() => props.modelValue || {})
const fields = [
  { key: 'group1', type: 'text', fallback: '' },
  { key: 'scanInterval', type: 'number', fallback: 300 },
  { key: 'maxFileSizeMB', type: 'number', fallback: 64 },
  { key: 'allowedHours', type: 'text', fallback: '' },
]
const driver = computed(() => props.connection?.protocolDriver)
// a relay only gives its recordings: no folders, nothing to send or delete
const isIec103 = computed(() => driver.value === 'IEC60870-5-103')
const directoriesHintKey = computed(
  () =>
    ({
      BACNET: 'bacnetDirectoriesHint',
      'OPC-UA': 'opcuaDirectoriesHint',
      'IEC60870-5-101': 'iecDirectoriesHint',
      'IEC60870-5-104': 'iecDirectoriesHint',
    })[driver.value] || 'directoriesHint'
)
const switches = computed(() => {
  if (isIec103.value) return ['autoRetrieve']
  // BACnet has no service to delete a file
  if (driver.value === 'BACNET') return ['autoRetrieve', 'allowSend']
  return ['autoRetrieve', 'deleteSourceAfterStore', 'allowDelete', 'allowSend']
})

const protocols = [
  { value: 'sftp', title: 'SFTP (SSH)' },
  { value: 'ftps', title: 'FTPS (explicit TLS)' },
  { value: 'ftps-implicit', title: 'FTPS (implicit TLS)' },
  { value: 'ftp', title: 'FTP' },
]
const protocol = computed(() => value.value.protocol || 'sftp')
const isTls = computed(() => protocol.value.startsWith('ftps'))
const hostFields = computed(() => {
  const out = [
    { key: 'username', label: 'username' },
    { key: 'password', label: 'password', type: 'password' },
  ]
  if (protocol.value === 'ftp') return out
  if (isTls.value)
    out.push(
      { key: 'rootCertFilePath', label: 'rootCertFile' },
      { key: 'peerCertFilePath', label: 'peerCertFile', hint: true },
      { key: 'localCertFilePath', label: 'localCertFile', hint: true }
    )
  out.push({ key: 'privateKeyFilePath', label: 'privateKeyFile', hint: true })
  if (!isTls.value)
    out.push({ key: 'privateKeyPassphrase', label: 'passphrase', type: 'password' })
  return out
})
const isServer = computed(() => !!props.connection?.protocolDriver?.endsWith('_SERVER'))
const serverFields = [
  { key: 'group1', type: 'text', fallback: '', hint: 'group1ServerHint' },
  { key: 'maxFileSizeMB', type: 'number', fallback: 16, hint: 'maxFileSizeMBHint' },
  { key: 'quotaMB', type: 'number', fallback: 256, hint: 'quotaMBHint' },
  { key: 'quotaFiles', type: 'number', fallback: 500, hint: 'quotaFilesHint' },
]
const setConnection = (key, v) => emit('set-connection', key, v)
// spaces and empty lines are dropped by the driver
const setAddresses = (v) => setConnection('ipAddresses', v ? v.split(/[\n,]/) : [])

const lines = (v) => (Array.isArray(v) ? v.join('\n') : v || '')
// a new object: the edited connection is a shallow copy of the table item
const set = (key, v) => emit('update:modelValue', { ...value.value, [key]: v })
</script>
