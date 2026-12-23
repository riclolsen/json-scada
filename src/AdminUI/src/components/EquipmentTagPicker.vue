<template>
  <v-combobox
    v-model="model"
    v-model:search="search"
    v-model:focused="focused"
    :items="results"
    :loading="searching"
    item-title="tag"
    item-value="tag"
    :return-object="false"
    :label="label"
    :placeholder="$t('equipment.tagHint')"
    no-filter
    clearable
    density="compact"
    hide-details
    class="tag-picker"
  >
    <template #item="{ props: itemProps, item }">
      <v-list-item v-bind="itemProps" :title="item.tag">
        <v-list-item-subtitle>
          {{ [item.description, item.type, item.unit].filter(Boolean).join(' · ') }}
        </v-list-item-subtitle>
      </v-list-item>
    </template>
  </v-combobox>
</template>

<script setup>
  // Tag name with a server search on tag name and description. Any text can be
  // typed: a tag may not exist yet (validation reports unknown tags).
  import { onUnmounted, ref, watch } from 'vue'
  import { escapeRegex, postJson } from '../lib/adminList'

  defineProps({ label: { type: String, default: '' } })
  const model = defineModel({ type: String, default: '' })
  const search = ref('')
  const focused = ref(false)
  const results = ref([])
  const searching = ref(false)
  let timer = null
  let seq = 0

  watch(search, (text) => {
    clearTimeout(timer)
    const q = String(text || '').trim()
    if (!q || !focused.value) return // not for the values shown when a dialog opens
    timer = setTimeout(() => runSearch(q), 300)
  })
  onUnmounted(() => clearTimeout(timer))

  async function runSearch(q) {
    const my = ++seq
    searching.value = true
    const re = { $regex: escapeRegex(q), $options: 'i' }
    try {
      const answers = await Promise.all(
        [{ tag: re }, { description: re }].map((filter) =>
          postJson('/Invoke/auth/listTags', { itemsPerPage: 25, filter })
        )
      )
      if (my !== seq) return
      const found = new Map()
      for (const p of answers.flatMap((a) => a?.tags || []))
        if (p.origin !== 'command' && p.type !== 'string' && p.type !== 'json') found.set(p.tag, p)
      results.value = [...found.values()].slice(0, 40)
    } catch {
      if (my === seq) results.value = [] // the name can still be typed
    } finally {
      if (my === seq) searching.value = false
    }
  }
</script>

<style scoped>
  .tag-picker :deep(input) {
    font-family: ui-monospace, 'Cascadia Mono', Consolas, 'DejaVu Sans Mono', monospace;
    font-size: 0.8rem;
  }
</style>
