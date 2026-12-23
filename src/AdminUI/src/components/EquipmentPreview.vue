<template>
  <div>
    <div class="d-flex flex-wrap ga-2 align-center mb-3">
      <v-select v-model="view" :items="views" :label="$t('equipment.view')" density="compact" hide-details class="field"></v-select>
      <v-autocomplete
        v-model="assetId"
        :items="assets"
        :label="$t('equipment.assetId')"
        density="compact"
        hide-details
        clearable
        class="field"
      ></v-autocomplete>
      <v-btn color="primary" variant="tonal" prepend-icon="mdi-play" :loading="busy" @click="run">
        {{ $t('equipment.runPreview') }}
      </v-btn>
      <span class="text-body-small text-medium-emphasis">{{ $t('equipment.previewHint') }}</span>
    </div>
    <v-alert v-if="error" type="error" variant="tonal" density="compact" class="mb-3">{{ error }}</v-alert>
    <template v-if="result">
      <v-data-table
        :headers="headers"
        :items="result.rows"
        :items-per-page="25"
        :items-per-page-text="$t('common.itemsPerPageText')"
        :no-data-text="$t('equipment.noRows')"
        density="compact"
        class="preview-table"
      ></v-data-table>
      <div v-if="result.truncated" class="text-body-small mt-1">{{ $t('equipment.truncated', { n: result.rows.length }) }}</div>
    </template>
  </div>
</template>

<script setup>
  // Runs a compiled view of the edited model without deploying it (read-only):
  // the last hour of history, the last day of aggregates.
  import { computed, ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { BUCKETS, modelApi } from '../lib/equipmentModel'

  const props = defineProps({ model: { type: Object, required: true } })
  const { t } = useI18n()
  const view = ref('realtime')
  const assetId = ref(null)
  const result = ref(null)
  const error = ref('')
  const busy = ref(false)

  const views = computed(() => [
    { value: 'realtime', title: t('equipment.views.realtime') },
    { value: 'history', title: t('equipment.views.history') },
    { value: 'assets', title: t('equipment.views.assets') },
    ...BUCKETS.map((b) => ({ value: b, title: t('equipment.views.aggregate', { bucket: b }) })),
  ])
  const assets = computed(() => props.model.instances.map((i) => i.assetId))

  const isTime = (column) => column === 'time' || column.endsWith('_time')
  function text(column, v) {
    if (v === null || v === undefined) return '—'
    if (Array.isArray(v)) return v.join(', ')
    if (isTime(column)) return new Date(v).toLocaleString()
    return typeof v === 'number' ? String(Number(v.toPrecision(7))) : String(v)
  }
  const headers = computed(() => result.value.columns.map((c) => ({
    title: c, key: c, nowrap: true, value: (row) => text(c, row[c]), sortRaw: (a, b) => compare(a[c], b[c]),
  })))
  const compare = (a, b) => (a === b ? 0 : a === null ? -1 : b === null ? 1 : a < b ? -1 : 1)

  async function run() {
    busy.value = true
    error.value = ''
    const bucket = BUCKETS.includes(view.value) ? view.value : undefined
    try {
      result.value = await modelApi('previewModel', {
        model: props.model, view: bucket ? 'aggregate' : view.value, bucket, assetId: assetId.value,
      })
    } catch (e) {
      result.value = null
      error.value = e.message
    } finally {
      busy.value = false
    }
  }
</script>

<style scoped>
  .field {
    flex: 0 1 220px;
    min-width: 160px;
  }
  .preview-table {
    border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
    border-radius: 8px;
    font-variant-numeric: tabular-nums;
  }
</style>
