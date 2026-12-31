<!-- Sample of a TELEGRAF connection draft: what each field would become,
  without storing it. The active driver node runs the job. -->
<template>
  <div class="mt-4">
    <div class="text-body-small text-medium-emphasis mb-2">
      {{ $t(`admin.telegraf.preview.${mode}Hint`) }}
    </div>
    <v-btn variant="tonal" prepend-icon="mdi-eye-outline" :loading="!!job" @click="run">
      {{ $t('admin.telegraf.preview.run') }}
    </v-btn>
    <v-btn v-if="job" variant="text" class="ms-2" @click="cancel">{{ $t('common.cancel') }}</v-btn>

    <v-alert v-if="error" type="error" variant="tonal" density="compact" class="mt-2">{{ error }}</v-alert>
    <template v-if="result">
      <v-alert v-if="stale" type="info" variant="tonal" density="compact" class="mt-2">
        {{ $t('admin.telegraf.preview.stale') }}
      </v-alert>
      <v-alert v-if="result.errors.length" type="warning" variant="tonal" density="compact" class="mt-2">
        <div v-for="(line, i) in result.errors" :key="i" class="text-body-small">{{ line }}</div>
      </v-alert>
      <div class="mt-2 d-flex flex-wrap ga-2">
        <v-chip v-for="(n, outcome) in result.counts" :key="outcome" size="small" :color="COLORS[outcome]">
          {{ $t('admin.telegraf.preview.' + outcome) }}: {{ n }}
        </v-chip>
      </div>
      <div v-if="!result.autoCreateTags && result.counts.new" class="text-body-small mt-2">
        {{ $t('admin.telegraf.preview.creationOff') }}
      </div>
      <div v-if="result.missing?.length" class="text-body-small mt-2 text-warning">
        {{ $t('admin.telegraf.preview.missing', { fields: result.missing.join(', ') }) }}
      </div>
      <div v-if="result.unseenCount" class="text-body-small mt-2">
        {{ $t('admin.telegraf.preview.unseen', { count: result.unseenCount }) }}
        <code v-for="a in result.unseen" :key="a" class="d-block">{{ a }}</code>
      </div>
      <ResizableGrid v-if="result.rows.length" density="compact" class="mt-2"
        admin="telegraf-fields" :headers="fieldHeaders">
        <template #body>
          <tr v-for="(row, i) in result.rows" :key="i">
            <td>
              <div>{{ row.measurement }}.{{ row.field }}</div>
              <div class="text-body-small text-medium-emphasis">{{ tagsText(row.tags) }}</div>
            </td>
            <td>
              <v-chip size="x-small" :color="COLORS[row.outcome]">{{ $t('admin.telegraf.preview.' + row.outcome) }}</v-chip>
              <div v-if="row.reason" class="text-body-small">{{ row.reason }}</div>
            </td>
            <td>
              <template v-if="row.tag">
                <div>{{ row.tag }}</div>
                <div class="text-body-small text-medium-emphasis">{{ row.address }} · {{ (row.groups || []).join(' / ') }}</div>
              </template>
            </td>
            <td>
              {{ row.value }} {{ row.unit }}
              <div class="text-body-small text-medium-emphasis">
                {{ [row.type, row.quality, new Date(row.time).toLocaleTimeString()].filter(Boolean).join(' · ') }}
              </div>
            </td>
          </tr>
        </template>
      </ResizableGrid>
      <v-btn v-if="canMap && result.rows.some((r) => r.type)" variant="tonal" size="small" class="mt-2"
        @click="$emit('rules', result.rows)">{{ $t('admin.telegraf.plugins.useRules') }}</v-btn>
      <ResizableGrid v-if="result.tags?.length" density="compact" class="mt-2"
        admin="telegraf-tags" :headers="tagHeaders">
        <template #body>
          <tr v-for="v in result.tags" :key="v.tag">
            <td>
              <div>{{ v.tag }}</div>
              <div class="text-body-small text-medium-emphasis">
                {{ [v.group1, v.group2, v.group3].filter(Boolean).join(' / ') }}
              </div>
            </td>
            <td>
              {{ v.text ?? v.value }}
              <div class="text-body-small text-medium-emphasis">
                {{ [v.invalid ? 'invalid' : 'good', new Date(Number(v.time)).toLocaleString()].join(' · ') }}
              </div>
            </td>
          </tr>
        </template>
      </ResizableGrid>
      <div v-if="result.truncated" class="text-body-small mt-1">{{ $t('admin.telegraf.preview.truncated') }}</div>
    </template>
  </div>
</template>

<script setup>
  import ResizableGrid from './ResizableGrid.vue'
  import { ref, computed, watch, onUnmounted } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { postJson } from '../lib/adminList'

  const props = defineProps({
    connection: { type: Object, required: true },
    mode: { type: String, required: true },
    canMap: Boolean, // the rows can become mapping rules
  })
  defineEmits(['rules'])
  const { t } = useI18n()
  const fieldHeaders = computed(() => ['field', 'outcome', 'point', 'value'].map((key) => ({
    key, title: t('admin.telegraf.preview.' + key),
  })))
  const tagHeaders = computed(() => [
    { key: 'point', title: t('admin.telegraf.preview.point') + ' (' + result.value.tagCount + ')' },
    { key: 'value', title: t('admin.telegraf.preview.value') },
  ])
  const COLORS = { existing: 'blue', new: 'green', conflict: 'red', ignored: 'grey' }

  const job = ref(null) // id of the job that runs
  const result = ref(null)
  const sampled = ref('') // the draft the result is of
  const error = ref('')
  let timer = null

  const draft = () =>
    JSON.stringify([props.connection.options, props.connection.autoCreateTags, props.connection.protocolDriverInstanceNumber])
  const stale = computed(() => sampled.value !== draft())
  const tagsText = (tags) => Object.entries(tags || {}).map(([k, v]) => `${k}=${v}`).join(', ')

  function stop() {
    clearTimeout(timer)
    job.value = null
  }

  async function run() {
    error.value = ''
    result.value = null
    sampled.value = draft()
    job.value = 'submitting'
    try {
      const json = await postJson('/Invoke/auth/previewTelegrafConnection', { connection: props.connection })
      if (job.value !== 'submitting') return // cancelled meanwhile
      if (json.error) return fail(String(json.error))
      job.value = json.id
      poll(json.id)
    } catch (err) {
      fail(err.message)
    }
  }

  function fail(message) {
    error.value = message
    stop()
  }

  function poll(id) {
    timer = setTimeout(async () => {
      let json
      try {
        json = await postJson('/Invoke/auth/getTelegrafPreview', { id })
      } catch (err) {
        if (job.value === id) poll(id) // try again
        return
      }
      if (job.value !== id) return // of an older job
      if (json.error) return fail(String(json.error))
      if (json.status === 'pending' || json.status === 'running') return poll(id)
      if (json.status === 'failed') return fail(json.message || t('common.error'))
      result.value = json.result || null
      stop()
    }, 1000)
  }

  async function cancel() {
    const id = job.value
    stop()
    if (id && id !== 'submitting') await postJson('/Invoke/auth/cancelTelegrafPreview', { id }).catch(() => {})
  }

  // another connection has its own result
  watch(
    () => props.connection._id,
    () => {
      cancel()
      result.value = null
      error.value = ''
    }
  )
  onUnmounted(cancel)
</script>
