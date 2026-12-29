<!-- Settings of a Telegraf plugin, or of a table in them, from the description
  the driver took from the executable. What the description does not have can be
  added by name. A setting that is cleared is left out: the plugin then uses its
  default, which is shown as a placeholder. -->
<template>
  <div>
    <v-text-field v-if="settings.length > 12" v-model="query" density="compact" hide-details clearable class="mb-3"
      prepend-inner-icon="mdi-magnify" :label="$t('admin.telegraf.plugins.search')"></v-text-field>

    <template v-for="s in shown" :key="s.name">
      <v-card v-if="editorOf(s) === 'table'" variant="outlined" class="pa-3 mb-3">
        <div class="text-title-small">{{ s.name }}</div>
        <div v-if="s.help" class="help mb-2">{{ s.help }}</div>
        <TelegrafSettings :table="s.name" :settings="s.settings || []" :model-value="modelValue[s.name] || {}"
          @update:model-value="(v) => set(s.name, Object.keys(v).length ? v : undefined)" />
      </v-card>

      <v-card v-else-if="editorOf(s) === 'tables'" variant="outlined" class="pa-3 mb-3">
        <div class="text-title-small">{{ s.name }}</div>
        <div v-if="s.help" class="help mb-2">{{ s.help }}</div>
        <v-card v-for="(entry, i) in modelValue[s.name] || []" :key="i" variant="tonal" class="pa-3 mb-2">
          <div class="d-flex justify-space-between align-center mb-2">
            <span class="text-body-small">{{ s.name }} {{ i + 1 }}</span>
            <v-btn icon="mdi-delete-outline" variant="text" size="small" :title="$t('admin.common.delete')"
              @click="setEntry(s.name, i, null)"></v-btn>
          </div>
          <TelegrafSettings :table="s.name" :settings="s.settings || []" :model-value="entry"
            @update:model-value="(v) => setEntry(s.name, i, v)" />
        </v-card>
        <v-btn variant="tonal" size="small" prepend-icon="mdi-plus"
          @click="set(s.name, [...(modelValue[s.name] || []), {}])">{{ $t('admin.telegraf.plugins.addEntry') }}</v-btn>
      </v-card>

      <v-text-field v-else-if="editorOf(s) === 'secret'" :model-value="modelValue[s.name]?.[SECRET_KEY] || ''"
        :label="s.name" prepend-inner-icon="mdi-key" :hint="$t('admin.telegraf.plugins.secretHint')" persistent-hint
        autocomplete="off" class="mb-3" :append-inner-icon="s.secret ? undefined : 'mdi-key-remove'"
        @click:append-inner="set(s.name, undefined)"
        @update:model-value="(v) => set(s.name, v || !s.secret ? { [SECRET_KEY]: v || '' } : undefined)"></v-text-field>

      <v-select v-else-if="editorOf(s) === 'bool'" :model-value="modelValue[s.name] ?? null"
        :items="[{ title: 'true', value: true }, { title: 'false', value: false }]" clearable :label="s.name"
        :placeholder="sampleText(s)" persistent-placeholder :hint="s.help" persistent-hint class="mb-3"
        @update:model-value="(v) => set(s.name, v ?? undefined)"></v-select>

      <v-combobox v-else-if="editorOf(s) === 'list'" multiple chips closable-chips
        :model-value="(modelValue[s.name] || []).map(itemText)" :label="s.name" :placeholder="sampleText(s)"
        persistent-placeholder :hint="s.help" persistent-hint class="mb-3" :error-messages="errors[s.name]"
        @update:model-value="(v) => setList(s, v)"></v-combobox>

      <v-textarea v-else-if="editorOf(s) === 'json'" :model-value="jsonText(modelValue[s.name])" rows="2" auto-grow
        :label="s.name + ' (JSON)'" :placeholder="s.sample || ''" persistent-placeholder :hint="s.help" persistent-hint
        class="mb-3" :error-messages="errors[s.name]" @change="(e) => setJson(s.name, e.target.value)"></v-textarea>

      <v-textarea v-else-if="editorOf(s) === 'text'" :model-value="modelValue[s.name] ?? ''" rows="2" auto-grow
        :label="s.name" :placeholder="sampleText(s)" persistent-placeholder :hint="s.help" persistent-hint class="mb-3"
        @update:model-value="(v) => set(s.name, v || undefined)"></v-textarea>

      <v-text-field v-else :model-value="s.type === 'unknown' ? looseText(modelValue[s.name]) : (modelValue[s.name] ?? '')"
        :type="s.type === 'int' || s.type === 'float' ? 'number' : 'text'" step="any" :label="s.name"
        :placeholder="sampleText(s)" persistent-placeholder :hint="s.help" persistent-hint class="mb-3"
        :append-inner-icon="s.type === 'string' ? 'mdi-key-outline' : undefined"
        @click:append-inner="set(s.name, { [SECRET_KEY]: '' })"
        @change="(e) => set(s.name, parseValue(s.type, e.target.value))"></v-text-field>
    </template>

    <v-btn v-if="hidden || showAll" variant="text" size="small" class="mb-3" @click="showAll = !showAll">
      {{ showAll ? $t('admin.telegraf.plugins.less') : $t('admin.telegraf.plugins.more', { count: hidden }) }}
    </v-btn>
    <div class="d-flex align-center ga-2">
      <v-text-field v-model="newName" density="compact" hide-details :label="$t('admin.telegraf.plugins.otherSetting') + (table ? ` (${table})` : '')"
        @keydown.enter.prevent="addOther"></v-text-field>
      <v-btn variant="tonal" size="small" :disabled="!newName.trim()" @click="addOther">
        {{ $t('admin.telegraf.plugins.add') }}
      </v-btn>
    </div>
  </div>
</template>

<script setup>
  import { ref, reactive, computed } from 'vue'
  import { useI18n } from 'vue-i18n'
  import {
    SECRET_KEY, editorOf as editor, itemText, parseItems, looseText, parseValue, sampleText, otherSettings,
  } from '../lib/telegraf'

  const props = defineProps({
    settings: { type: Array, required: true },
    table: { type: String, default: '' }, // name of the table, empty for the plugin itself
    modelValue: { type: Object, required: true },
  })
  const emit = defineEmits(['update:modelValue'])
  const { t } = useI18n()

  const query = ref('')
  const showAll = ref(false)
  const newName = ref('')
  const added = ref([])
  const errors = reactive({})

  const all = computed(() => [...props.settings, ...otherSettings(props.settings, props.modelValue, added.value)])
  const isShown = (s) => showAll.value || s.active || s.other || props.modelValue[s.name] !== undefined
  // a few settings are not worth a button
  const few = computed(() => all.value.length <= 6)
  const shown = computed(() => {
    const q = (query.value || '').trim().toLowerCase()
    if (q) return all.value.filter((s) => s.name.toLowerCase().includes(q) || (s.help || '').toLowerCase().includes(q))
    return few.value ? all.value : all.value.filter(isShown)
  })
  const hidden = computed(() => (query.value || few.value ? 0 : all.value.filter((s) => !isShown(s)).length))

  const editorOf = (s) => editor(s, props.modelValue[s.name])
  const jsonText = (v) => (v === undefined ? '' : JSON.stringify(v, null, 1))

  function set(name, value) {
    delete errors[name]
    const next = { ...props.modelValue }
    if (value === undefined) delete next[name]
    else next[name] = value
    emit('update:modelValue', next)
  }

  function setEntry(name, i, value) {
    const list = [...props.modelValue[name]]
    if (value) list[i] = value
    else list.splice(i, 1)
    set(name, list.length ? list : undefined)
  }

  function setList(s, texts) {
    const items = parseItems(s.item, texts)
    if (!items) errors[s.name] = t('admin.telegraf.plugins.numbersOnly')
    else set(s.name, items.length ? items : undefined)
  }

  function setJson(name, text) {
    if (!text.trim()) return set(name, undefined)
    try {
      set(name, JSON.parse(text))
    } catch (err) {
      errors[name] = err.message
    }
  }

  function addOther() {
    const name = newName.value.trim()
    if (!name) return
    if (props.settings.some((s) => s.name === name)) query.value = name
    else added.value.push(name)
    newName.value = ''
  }
</script>

<style scoped>
  .help,
  :deep(.v-messages__message) {
    white-space: pre-line;
    max-height: 8.5em;
    overflow-y: auto;
  }
  .help {
    font-size: 0.75rem;
    opacity: 0.7;
  }
</style>
