<template>
  <div ref="bar" class="viewer-bar bg-surface px-2">
    <template v-if="choices.length">
      <v-menu v-if="width < compactBelow">
        <template #activator="{ props }">
          <v-btn v-bind="props" class="mr-2" size="small" variant="outlined" append-icon="mdi-chevron-down">
            {{ choices.find(item => item.value === modelValue)?.title ?? fallbackTitle }}
          </v-btn>
        </template>
        <v-list density="compact">
          <v-list-item v-for="item in choices" :key="item.value" :title="item.title" :subtitle="item.key"
            :active="modelValue === item.value" @click="$emit('update:modelValue', item.value)" />
        </v-list>
      </v-menu>
      <v-btn-toggle v-else :model-value="modelValue" mandatory density="compact" variant="outlined"
        divided class="mr-2" @update:model-value="$emit('update:modelValue', $event)">
        <v-btn v-for="item in choices" :key="item.value" :value="item.value" size="small"
          :title="withKey(item.title, item.key)">{{ item.title }}</v-btn>
      </v-btn-toggle>
    </template>
    <slot />
    <v-menu v-if="width < moreBelow" :close-on-content-click="false" location="bottom end">
      <template #activator="{ props }">
        <v-btn v-bind="props" icon size="small" variant="text" :color="toolsActive ? 'primary' : undefined"
          :title="$t('displayViewer.moreTools')"
          :aria-label="$t('displayViewer.moreTools')">
          <v-icon>mdi-dots-horizontal</v-icon>
        </v-btn>
      </template>
      <v-sheet class="viewer-more pa-2" rounded elevation="4">
        <slot name="tools" />
      </v-sheet>
    </v-menu>
    <slot v-else name="tools" />
    <slot name="status" />
  </div>
</template>

<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import { withKey } from '../lib/viewerHelpers'

defineProps({
  choices: { type: Array, default: () => [] },
  modelValue: [Number, String],
  fallbackTitle: String,
  toolsActive: Boolean,
  compactBelow: Number,
  moreBelow: { type: Number, required: true },
})
defineEmits(['update:modelValue'])

// The drawer can change the available width without a window resize.
const bar = ref(null)
const width = ref(0)
const observer = new ResizeObserver(([entry]) => { width.value = entry.contentRect.width })
onMounted(() => observer.observe(bar.value))
onUnmounted(() => observer.disconnect())
</script>

<style scoped>
.viewer-bar, .viewer-more {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  row-gap: 4px;
}
.viewer-bar {
  flex: none;
  min-height: 48px;
  max-height: max(52px, 25dvh);
  overflow: auto;
  scrollbar-width: thin;
  padding-block: 4px;
}
.viewer-more {
  max-width: min(300px, 90vw);
  overflow: auto;
}
.viewer-bar :deep(.v-checkbox), .viewer-more :deep(.v-checkbox) {
  flex: 0 0 auto;
  max-width: 100%;
}
</style>
