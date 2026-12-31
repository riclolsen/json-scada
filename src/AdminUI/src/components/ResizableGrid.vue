<template>
  <component :is="viewer ? VDataTableVirtual : server ? VDataTableServer : VDataTable"
    ref="grid" class="resizable-grid" :class="{ 'viewer-grid': viewer, 'admin-grid': admin }"
    :headers="headers" :items="items" :mobile="false" :multi-sort="multiSort"
    :disable-sort="plain" :hide-default-footer="plain"
    v-bind="viewer ? { itemHeight } : {}">
    <template v-for="(_, name) in $slots" #[name]="slotProps">
      <slot :name="name" v-bind="slotProps" />
    </template>
    <template v-for="header in headers" :key="header.key" #[`header.${header.key}`]="{ column, getSortIcon, isSorted, sortBy }">
      <div class="v-data-table-header__content" :title="column.title">
        <span class="text-truncate">{{ column.title }}</span>
        <v-icon v-if="!plain && column.sortable" class="v-data-table-header__sort-icon" :icon="getSortIcon(column)" />
        <span v-if="multiSort && isSorted(column)" class="v-data-table-header__sort-badge bg-surface-variant">
          {{ sortBy.findIndex((entry) => entry.key === column.key) + 1 }}
        </span>
      </div>
      <span class="column-grip" role="separator" aria-orientation="vertical" tabindex="0"
        :data-column="column.key" :aria-label="column.title || controlLabel(column.key)"
        :aria-valuemin="minimum(header)" :aria-valuemax="maximum"
        :title="hint" :aria-description="hint"
        @pointerdown.stop="begin" @pointermove="move" @pointerup="finish"
        @pointercancel="cancel" @lostpointercapture="cancel"
        @click.stop @dblclick.stop.prevent="reset(column.key)" @keydown="keydown" />
    </template>
  </component>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { VDataTable, VDataTableServer, VDataTableVirtual } from 'vuetify/components'
import { useI18n } from 'vue-i18n'
import { getUserSetting, setUserSetting, withKey } from '../lib/viewerHelpers'

const props = defineProps({
  viewer: String,
  admin: String,
  server: Boolean,
  multiSort: Boolean,
  headers: { type: Array, required: true },
  items: Array,
  itemHeight: Number,
})
const { t } = useI18n()
const hint = computed(() => withKey(t('tabularViewer.resizeColumn'), '← → / Enter'))
const grid = ref(null)
// Body-only grids (e.g. the roles matrix) supply their own rows.
const plain = computed(() => !props.items)
const controlLabel = (key) => t(key === 'data-table-expand'
  ? 'admin.userActions.headers.details' : 'admin.tags.headers.actions')
function minimum(header) {
  if (!props.admin) return 44
  // Keep edit, expand and switch controls usable even at minimum width.
  if (header.key === 'data-table-expand') return 72
  if (header.key.toLowerCase() === 'actions') return Math.max(120, header.width || 0)
  if (header.key === 'enabled') return 90
  return 64
}
const maximum = 8192
const clamp = (value, index) => Math.min(maximum, Math.max(minimum(props.headers[index]), Math.round(value)))
const storageKey = props.admin ? 'admin-pref-widths-' + props.admin : 'viewer-widths-' + props.viewer
let widths = {}
try {
  const saved = JSON.parse(getUserSetting(storageKey))
  if (saved && typeof saved === 'object' && !Array.isArray(saved)) widths = saved
} catch { /* Ignore invalid browser preferences. */ }

// Read the browser's natural layout on first drag. Keep widths out of the
// headers prop: replacing headers makes Vuetify reindex every item.
let table
let drag
const cells = () => Array.from(table.tHead.rows[0].cells)
const measure = () => cells().map((cell) => cell.getBoundingClientRect().width)
function setCellWidth(cell, width) {
  cell.style.setProperty('--column-width', width + 'px')
  cell.querySelector('.column-grip').setAttribute('aria-valuenow', Math.round(width))
}

function apply(sizes, changed) {
  const row = table.tHead.rows[0]
  // After the first move, only the dragged header and table width change.
  if (changed !== undefined && table.hasAttribute('data-sized')) {
    setCellWidth(row.cells[changed], sizes[changed])
  } else {
    sizes.forEach((width, i) => setCellWidth(row.cells[i], width))
    table.toggleAttribute('data-sized', true)
  }
  table.style.width = sizes.reduce((sum, size) => sum + size, 0) + 'px'
}

// Only explicit choices persist. Measure the others with automatic layout
// whenever available space, column visibility, font size or data availability changes.
function restore() {
  if (!table?.tHead?.rows.length || !table.parentElement.clientWidth) return
  drag = null
  table.removeAttribute('data-sized')
  table.style.removeProperty('width')
  const custom = props.headers.map(({ key }) => widths[key])
  const natural = measure()
  if (!custom.some(Number.isFinite)) {
    cells().forEach((cell, i) => {
      cell.querySelector('.column-grip').setAttribute('aria-valuenow', Math.round(natural[i]))
    })
    return
  }
  const sizes = natural.map((width, i) => Number.isFinite(custom[i]) ? clamp(custom[i], i) : width)
  const fill = props.headers.findIndex(({ key }) => ['descr', 'detail', 'description', 'summary'].includes(key))
  if (fill >= 0 && !Number.isFinite(custom[fill])) {
    const remaining = table.parentElement.clientWidth - sizes.reduce((sum, size) => sum + size, 0)
    sizes[fill] = Math.max(120, sizes[fill] + remaining)
  }
  apply(sizes)
}

function save() {
  setUserSetting(storageKey, JSON.stringify(widths))
}
function reset(key) {
  delete widths[key]
  save()
  restore()
}
function direction() {
  return getComputedStyle(table).direction === 'rtl' ? -1 : 1
}
function begin(event) {
  if (event.button !== 0 || !event.isPrimary || drag) return
  const grip = event.currentTarget
  grip.setPointerCapture(event.pointerId)
  const index = grip.closest('th').cellIndex
  const sizes = measure()
  drag = { id: event.pointerId, index, sizes, start: sizes[index], x: event.clientX, dir: direction() }
}
function move(event) {
  if (drag?.id !== event.pointerId) return
  const dx = (event.clientX - drag.x) * drag.dir
  if (!dx && !drag.moved) return
  drag.moved = true
  const width = clamp(drag.start + dx, drag.index)
  if (width === drag.sizes[drag.index]) return
  drag.sizes[drag.index] = width
  apply(drag.sizes, drag.index)
}
function finish(event) {
  if (drag?.id !== event.pointerId) return
  if (drag.moved) {
    const width = drag.sizes[drag.index]
    widths[event.currentTarget.dataset.column] = width
    save()
  }
  drag = null
}
function cancel(event) {
  if (drag?.id === event.pointerId) restore()
}
function keydown(event) {
  if (!['ArrowLeft', 'ArrowRight', 'Enter'].includes(event.key)) return
  event.preventDefault()
  event.stopPropagation()
  if (drag) return
  const grip = event.currentTarget
  const key = grip.dataset.column
  if (event.key === 'Enter') return reset(key)
  const index = grip.closest('th').cellIndex
  const sizes = measure()
  const delta = (event.key === 'ArrowRight' ? 1 : -1) * direction() * (event.shiftKey ? 1 : 10)
  sizes[index] = clamp(sizes[index] + delta, index)
  widths[key] = sizes[index]
  apply(sizes, index)
  save()
}

// Wrapping text can change a paginated grid's height during a drag.
let lastWidth
const observer = new ResizeObserver(([entry]) => {
  const width = entry.target.clientWidth
  if (width === lastWidth) return
  lastWidth = width
  restore()
})
onMounted(() => {
  table = grid.value.$el.querySelector('table')
  observer.observe(table.parentElement, { box: 'border-box' })
})
watch([() => props.headers, () => props.items?.length > 0, () => props.itemHeight], restore, { flush: 'post' })
onBeforeUnmount(() => observer.disconnect())
</script>

<style scoped>
.resizable-grid :deep(thead th) {
  position: relative;
  inset-inline-start: auto;
}
.v-data-table-header__content {
  padding-inline-end: 8px;
  overflow: hidden;
}
.column-grip {
  position: absolute;
  inset-block: 0;
  inset-inline-end: 0;
  width: 10px;
  touch-action: none;
  cursor: col-resize;
  user-select: none;
}
@media (pointer: coarse) {
  .column-grip {
    width: 18px;
  }
}
.column-grip::after {
  content: '';
  position: absolute;
  inset-block: 20%;
  inset-inline-end: 2px;
  width: 2px;
  border-radius: 2px;
  background: rgba(var(--v-theme-on-surface), .27);
}
.column-grip:is(:hover, :focus-visible, :active)::after {
  inset-block: 0;
  width: 3px;
  background: rgb(var(--v-theme-primary));
}
.resizable-grid :deep(table[data-sized]) {
  table-layout: fixed;
}
.resizable-grid :deep(table[data-sized] thead tr:first-child th) {
  min-width: 0;
  width: var(--column-width) !important;
}
.viewer-grid :deep(table[data-sized] tbody td:not([colspan])) {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: none;
}
.viewer-grid :deep(table[data-sized] td .text-truncate) {
  max-width: 100% !important;
}
.admin-grid :deep(table[data-sized] tbody td:not([colspan])) {
  overflow-wrap: anywhere;
  overflow: hidden;
  text-overflow: ellipsis;
}
.admin-grid :deep(table[data-sized] td .ua-summary) {
  max-width: 100%;
}
.admin-grid :deep(table[data-sized] td .admin-row-actions) {
  flex-wrap: wrap;
}
</style>
