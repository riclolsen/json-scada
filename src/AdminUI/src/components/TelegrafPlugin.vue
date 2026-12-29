<!-- Settings of a plugin of the Telegraf that a driver instance runs. The active
  driver node reads them from the executable. -->
<template>
  <div class="mb-3">
    <v-progress-linear v-if="loading" indeterminate class="mb-2"></v-progress-linear>
    <v-alert v-if="error" type="warning" variant="tonal" density="compact" class="mb-3">
      {{ $t('admin.telegraf.plugins.notDescribed') }} {{ error }}
      <v-btn size="small" variant="tonal" class="ms-2" @click="load">{{ $t('admin.telegraf.plugins.retry') }}</v-btn>
    </v-alert>
    <div v-if="description" class="text-body-small text-medium-emphasis mb-3">
      {{ description.summary }}
      <a :href="docs" target="_blank" rel="noopener noreferrer">{{ $t('admin.telegraf.plugins.docs') }}</a>
    </div>
    <TelegrafSettings v-if="!loading" :key="kind + plugin" v-model="config" :settings="description?.settings || []" />
  </div>
</template>

<script setup>
  import { ref, computed, watch } from 'vue'
  import { askPlugins } from '../lib/telegraf'
  import TelegrafSettings from './TelegrafSettings.vue'

  const props = defineProps({
    kind: { type: String, required: true }, // inputs or outputs
    plugin: { type: String, required: true },
    instance: { type: Number, required: true },
  })
  const config = defineModel({ type: Object, required: true })

  const description = ref(null)
  const loading = ref(false)
  const error = ref('')
  const docs = computed(
    () => `https://github.com/influxdata/telegraf/tree/master/plugins/${props.kind}/${encodeURIComponent(props.plugin)}`
  )

  let asked = 0
  async function load() {
    const mine = ++asked
    description.value = null
    error.value = ''
    loading.value = true
    try {
      const answer = await askPlugins(props.instance, props.kind, props.plugin)
      if (mine === asked) description.value = answer
    } catch (err) {
      if (mine === asked) error.value = err.message
    }
    if (mine === asked) loading.value = false
  }
  watch(() => [props.kind, props.plugin, props.instance], load, { immediate: true })
</script>
