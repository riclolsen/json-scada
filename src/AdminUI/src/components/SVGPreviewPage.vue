<template>
  <div ref="surface" class="preview-surface"></div>
</template>

<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import { loadViewersConfig } from '../lib/viewersConfig'
import { SageEngine } from '../lib/sage/sageEngine'

const surface = ref(null)
let engine
let disposed = false

// Only the same-origin editor that created this frame supplies a snapshot.
// Never accept a URL, query-string SVG or arbitrary window messages.
const frame = window.frameElement
function report(message) {
  if (!disposed) frame?.dispatchEvent(new CustomEvent('svg-preview-status', { detail: message }))
}

function onKeydown(event) {
  if (event.key === 'Escape') frame?.dispatchEvent(new Event('svg-preview-close'))
}

function dispose() {
  if (disposed) return
  disposed = true
  window.removeEventListener('keydown', onKeydown)
  engine?.dispose()
}

onMounted(async () => {
  const snapshot = frame?.svgPreviewSnapshot
  if (!snapshot) return
  delete frame.svgPreviewSnapshot
  window.addEventListener('keydown', onKeydown)
  window.addEventListener('pagehide', dispose, { once: true })
  try {
    const cfg = await loadViewersConfig()
    if (disposed) return
    engine = new SageEngine({
      container: surface.value,
      cfg,
      onStatus: (message) => report(message || (engine.queryKeys.size ? 'Live data' : 'No live tags')),
    })
    await engine.loadScreen(null, { previewSvg: snapshot })
  } catch {
    report('Unable to load this display')
  }
})

onUnmounted(() => {
  window.removeEventListener('pagehide', dispose)
  dispose()
})
</script>

<style scoped>
.preview-surface { width: 100%; height: 100dvh; overflow: hidden; line-height: 0 }
</style>
