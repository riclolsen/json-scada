<template>
  <button class="trigger" :class="{ rail }" :aria-label="t('workspace.search')" aria-keyshortcuts="Control+k Meta+k"
    :title="t('workspace.search') + ' (' + shortcut + ')'" @click="show">
    <NavIcon name="search" :size="18" />
    <template v-if="!rail">
      <span>{{ t('workspace.search') }}</span>
      <kbd>{{ shortcut }}</kbd>
    </template>
  </button>
  <dialog ref="dialog" :aria-label="t('workspace.search')" @keydown.stop @click.self="dialog.close()">
    <div class="search">
      <NavIcon name="search" :size="22" />
      <input v-model="query" autofocus :placeholder="t('workspace.search')" :aria-label="t('workspace.search')"
        @keydown.down.prevent="move(1)" @keydown.up.prevent="move(-1)" @keydown.enter.prevent="choose" />
      <button :aria-label="t('common.close')" @click="dialog.close()"><kbd>Esc</kbd></button>
    </div>
    <div ref="list" class="results">
      <a v-for="(item, index) in matches" :key="item.titleKey" :class="{ selected: active === index }"
        :href="item.route ? router.resolve(item.route).href : item.page"
        :target="item.route ? undefined : '_blank'" rel="noopener"
        @click="navigate($event, item)">
        <NavIcon :name="item.id" :size="20" />
        <span>{{ item.label }}</span>
        <NavIcon :name="item.route ? 'arrow' : 'openNew'" :size="17" />
      </a>
      <p v-if="!matches.length" role="status">{{ t('workspace.noResults') }}</p>
    </div>
  </dialog>
</template>

<script setup>
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import NavIcon from './NavIcon.vue'

const props = defineProps({ items: Array, rail: Boolean })
const emit = defineEmits(['navigate'])
const router = useRouter()
const { t } = useI18n()
const shortcut = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘ K' : 'Ctrl K'
const dialog = ref(null)
const list = ref(null)
const query = ref('')
const active = ref(0)
const matches = computed(() => {
  const term = query.value.trim().toLocaleLowerCase()
  return props.items.map((item) => ({
    ...item,
    label: (item.section ? t('dashboard.admin') + ' / ' : '') + t(item.titleKey),
  })).filter((item) => item.label.toLocaleLowerCase().includes(term))
})

watch(matches, () => {
  active.value = 0
  if (list.value) list.value.scrollTop = 0
})

function show() {
  query.value = ''
  active.value = 0
  list.value.scrollTop = 0
  dialog.value.showModal()
}
function move(delta) {
  const length = matches.value.length
  if (!length) return
  active.value = (active.value + delta + length) % length
  list.value.children[active.value].scrollIntoView({ block: 'nearest' })
}
function choose(event) {
  if (!event.isComposing && matches.value.length) list.value.children[active.value].click()
}
function navigate(event, item) {
  if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return
  if (item.route) {
    event.preventDefault()
    router.push(item.route)
  }
  dialog.value.close()
  emit('navigate')
}
function shortcutKey(event) {
  if (!(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== 'k') return
  if (document.querySelector('.v-dialog.v-overlay--active')) return
  event.preventDefault()
  event.stopPropagation()
  if (!dialog.value.open) show()
}
onMounted(() => window.addEventListener('keydown', shortcutKey, true))
onUnmounted(() => window.removeEventListener('keydown', shortcutKey, true))
</script>

<style scoped>
input, button { font: inherit; background: transparent; border: none; color: inherit; }
button { cursor: pointer; }
.trigger, .search, a {
  display: flex;
  align-items: center;
  gap: 12px;
}
.trigger {
  width: calc(100% - 24px);
  margin: 0 12px 8px;
  padding: 0 10px;
  height: 36px;
  background: rgba(var(--v-theme-on-surface), .04);
  color: var(--ui-muted);
  border: 1px solid var(--ui-line);
  border-radius: 8px;
  font-size: .84rem;
}
.trigger.rail { justify-content: center; }
kbd {
  padding: 1px 5px;
  font: 500 .72rem system-ui;
  border: 1px solid var(--ui-line);
  border-radius: 5px;
}
dialog {
  margin: 12vh auto auto;
  width: min(520px, 92vw);
  color: rgb(var(--v-theme-on-surface));
  background: rgb(var(--v-theme-surface));
  border: 1px solid var(--ui-line);
  border-radius: 16px;
  box-shadow: 0 20px 80px #0004;
}
dialog::backdrop { background: #020b19a6; }
.search { padding: 18px; border-bottom: 1px solid var(--ui-line); }
input, span { flex: 1; text-align: start; min-width: 0; outline: none; color: inherit; }
.results { padding: 8px; max-height: 54vh; overflow: auto; }
a, p {
  padding: 11px 12px;
  font-size: .9rem;
  color: inherit;
  border-radius: 8px;
  text-decoration: none;
}
a:hover, .trigger:hover { background: rgba(var(--v-theme-on-surface), .08); }
.selected { color: rgb(var(--v-theme-primary)); background: rgba(var(--v-theme-primary), .12); }
</style>
