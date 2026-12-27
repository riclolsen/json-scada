<template>
  <v-card variant="outlined" class="ma-2 pa-3" :title="$t('files.settings.title')">
    <v-switch :model-value="!!value.enabled" :label="$t('files.settings.enabled')" color="primary" inset
      density="compact" hide-details @update:model-value="set('enabled', $event)"></v-switch>
    <template v-if="value.enabled">
      <v-textarea :model-value="lines(value.directories)" :label="$t('files.settings.directories')"
        :hint="$t('files.settings.directoriesHint')" persistent-hint rows="2" auto-grow density="compact"
        variant="outlined" class="mb-2" @update:model-value="set('directories', $event)"></v-textarea>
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

const props = defineProps({ modelValue: { type: Object, default: null } })
const emit = defineEmits(['update:modelValue'])

const value = computed(() => props.modelValue || {})
const fields = [
  { key: 'group1', type: 'text', fallback: '' },
  { key: 'scanInterval', type: 'number', fallback: 300 },
  { key: 'maxFileSizeMB', type: 'number', fallback: 64 },
  { key: 'allowedHours', type: 'text', fallback: '' },
]
const switches = ['autoRetrieve', 'deleteSourceAfterStore', 'allowDelete', 'allowSend']

const lines = (v) => (Array.isArray(v) ? v.join('\n') : v || '')
// a new object: the edited connection is a shallow copy of the table item
const set = (key, v) => emit('update:modelValue', { ...value.value, [key]: v })
</script>
