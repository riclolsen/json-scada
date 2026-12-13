<template>
  <div class="workspace">
    <header class="welcome">
      <GridLandscape panorama />
      <div class="greeting">
        <div class="today">{{ today }}</div>
        <h1>{{ user ? t('workspace.welcome', { user }) : t('dashboard.title') }}</h1>
        <div v-if="previousLogin" class="last-login">
          <NavIcon name="history" :size="17" />
          {{ t('workspace.lastLogin') }}
          <time :datetime="previousLogin.toISOString()">{{ dateTime(previousLogin) }}</time>
        </div>
        <div v-else-if="user && noHistory" class="last-login">
          <NavIcon name="history" :size="17" />
          {{ t('workspace.noHistory') }}
        </div>
      </div>
    </header>

    <nav class="shortcuts" :aria-label="t('nav.groups.operation')">
      <router-link v-for="item in operation" :key="item.id" :to="item.route" :class="item.id">
        <span class="symbol"><NavIcon :name="item.id" :size="24" /></span>
        <span>{{ t(item.titleKey) }}</span>
        <NavIcon name="arrow" :size="18" class="arrow" />
      </router-link>
    </nav>

    <div class="panels">
      <section class="panel">
        <div class="heading">
          <h2>{{ t('workspace.latest') }}</h2>
          <span v-if="updated && !failed" class="updated">{{ t('workspace.updated', { time: now.toLocaleTimeString(locale) }) }}</span>
          <button :aria-label="t('common.refresh')" :title="t('common.refresh')" :disabled="loading" @click="refresh">
            <NavIcon name="refresh" :size="20" />
          </button>
        </div>
        <v-progress-linear v-if="loading && !updated" color="primary" indeterminate />
        <div v-if="failed" class="empty" role="status">
          <v-icon icon="mdi-cloud-off-outline" size="30" />
          {{ t('tabularViewer.serverFail') }}
          <v-btn variant="tonal" color="primary" :loading="loading" @click="refresh">{{ t('customDev.retry') }}</v-btn>
        </div>
        <div v-else-if="!alarms.length && updated" class="empty">
          <v-icon icon="mdi-bell-check-outline" size="34" />
          {{ t('workspace.noAlarms') }}
        </div>
        <div v-for="alarm in alarms" :key="alarm.rowId" class="alarm row">
          <span class="priority" :title="t('alarmsViewer.columns.priority') + ' ' + alarm.priority">
            P{{ alarm.priority }}
          </span>
          <div class="details">
            <div :title="alarm.descr || alarm.tag">{{ alarm.descr || alarm.tag }}</div>
            <small :title="alarm.tag">{{ alarm.station || alarm.tag }}<template v-if="alarm.text"> · {{ alarm.text }}</template></small>
          </div>
          <span class="state" :class="{ active: alarm.active }">
            {{ t(alarm.active ? 'alarmsViewer.state.active' : 'alarmsViewer.state.normal') }}
          </span>
          <time :title="dateTime(alarm.date)">{{ alarmTime(alarm.date) }}</time>
        </div>
        <router-link class="open" to="/alarms-viewer">
          {{ t('dashboard.alarmsViewer') }} <NavIcon name="arrow" :size="17" />
        </router-link>
      </section>

      <section class="panel">
        <div class="heading">
          <h2>{{ t('workspace.displays') }}</h2>
          <span class="updated">{{ screens?.length }}</span>
        </div>
        <label class="filter">
          <NavIcon name="search" :size="17" />
          <input v-model="query" type="search" :aria-label="t('workspace.searchDisplays')"
            :placeholder="t('workspace.searchDisplays')" />
        </label>
        <v-progress-linear v-if="!screens" indeterminate color="primary" />
        <div v-else-if="!matches.length" class="empty">
          <NavIcon name="display" :size="30" />
          {{ t(screens.length ? 'workspace.noResults' : 'workspace.noDisplays') }}
        </div>
        <v-virtual-scroll v-else :items="matches" :height="276" :item-height="46" class="screens">
          <template #default="{ item }">
            <div class="screen">
              <router-link :to="{ path: '/display-viewer', query: { screen: item.value } }" :title="item.title">
                <NavIcon name="display" :size="18" />
                <span>{{ item.name }}</span>
              </router-link>
              <button :class="{ pinned: pins.has(item.value) }" :aria-pressed="pins.has(item.value)"
                :title="pinLabel(item)" :aria-label="pinLabel(item) + ' ' + item.name" @click="togglePin(item.value)">
                <NavIcon name="star" :size="18" />
              </button>
            </div>
          </template>
        </v-virtual-scroll>
      </section>
    </div>
  </div>
</template>

<script setup>
import { computed, inject, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { getUserObj, getUserSetting, setUserSetting } from '../lib/viewerHelpers'
import { navGroups } from '../lib/navItems'
import { loadScreenList } from '../lib/screenList'
import { readAlarms } from '../lib/opcClient'
import { getViewersConfig } from '../lib/viewersConfig'
import GridLandscape from './GridLandscape.vue'
import NavIcon from './NavIcon.vue'

const { t, locale } = useI18n()
const user = inject('loggedInUser')
const operation = navGroups.find((group) => group.key === 'operation').items
const noHistory = getUserObj()?.previousLoginAt === null
const previousLogin = computed(() => {
  const account = getUserObj()
  if (user.value !== account?.username || !account?.previousLoginAt) return null
  const date = new Date(account.previousLoginAt)
  return Number.isFinite(date.getTime()) ? date : null
})
const now = ref(new Date())
const today = computed(() => now.value.toLocaleDateString(locale.value, { dateStyle: 'full' }))
function dateTime(date) {
  return date.toLocaleString(locale.value, { dateStyle: 'medium', timeStyle: 'medium' })
}
function alarmTime(date) {
  return date.toDateString() === now.value.toDateString()
    ? date.toLocaleTimeString(locale.value, { timeStyle: 'medium' })
    : date.toLocaleDateString(locale.value, { month: 'short', day: 'numeric' })
}

const screens = shallowRef(null)
const query = ref('')
const pins = ref(new Set())
const pinKey = 'dashboard-pins'
try {
  const saved = JSON.parse(getUserSetting(pinKey))
  if (Array.isArray(saved)) pins.value = new Set(saved)
} catch { /* Ignore a malformed browser preference. */ }

function pinLabel(item) {
  return t(pins.value.has(item.value) ? 'workspace.unpin' : 'workspace.pin')
}
function togglePin(value) {
  if (pins.value.has(value)) pins.value.delete(value)
  else pins.value.add(value)
  setUserSetting(pinKey, JSON.stringify([...pins.value]))
}
const matches = computed(() => {
  const term = query.value.trim().toLocaleLowerCase()
  const favorites = []
  const others = []
  for (const item of screens.value || []) {
    if (!item.search.includes(term)) continue
    if (pins.value.has(item.value)) favorites.push(item)
    else others.push(item)
  }
  return favorites.concat(others)
})

const alarms = shallowRef([])
const updated = ref(false)
const loading = ref(false)
const failed = ref(false)
let disposed = false
let timer

async function refresh() {
  if (disposed || loading.value || document.hidden) return
  loading.value = true
  try {
    const data = await readAlarms({ mode: 'realtime', limit: 5 }, getViewersConfig())
    if (disposed) return
    alarms.value = data.alarms.slice(0, 5)
    now.value = new Date()
    updated.value = true
    failed.value = false
  } catch {
    if (!disposed) {
      alarms.value = []
      failed.value = true
    }
  } finally {
    if (!disposed) loading.value = false
  }
}

onMounted(async () => {
  refresh()
  timer = setInterval(refresh, 30000)
  document.addEventListener('visibilitychange', refresh)
  const list = await loadScreenList()
  if (disposed) return
  screens.value = list.map((item) => ({
    ...item,
    name: item.title.replace(/\s*(?:\[\d\])?\s*\{[A-Z]\}$/, '') || item.title || item.value,
    search: [item.title, item.group, item.value].join(' ').toLocaleLowerCase(),
  }))
})
onUnmounted(() => {
  disposed = true
  clearInterval(timer)
  document.removeEventListener('visibilitychange', refresh)
})
</script>

<style scoped>
.workspace {
  container-type: inline-size;
  max-width: 1520px;
  margin: auto;
  padding: clamp(20px, 3vw, 48px);
  --gap: clamp(14px, 1.6vw, 24px);
}
.welcome {
  position: relative;
  overflow: hidden;
  color: #f4faff;
  background: #112639;
  border-radius: 18px;
  min-height: 208px;
  display: flex;
  align-items: center;
}
.landscape {
  transform: scaleX(-1);
  mask-image: linear-gradient(to right, black 0%, black min(30%, 310px), transparent min(58%, 568px));
}
.greeting {
  position: relative;
  padding: 32px;
  max-width: 62%;
  overflow-wrap: anywhere;
}
.today {
  font-size: .84rem;
  font-weight: 550;
  color: #87e5f0;
}
h1 {
  margin: 8px 0 14px;
  font-size: clamp(1.8rem, 3vw, 2.6rem);
  font-weight: 650;
  line-height: 1.18;
  letter-spacing: -.035em;
}
.last-login, .heading, .row, .open, .screen, .screen a, .filter, .shortcuts a {
  display: flex;
  align-items: center;
}
.last-login { gap: 6px; flex-wrap: wrap; color: #c3d4e5; font-size: .84rem; }
.last-login time { color: white; }
.shortcuts, .panels { display: grid; gap: var(--gap); }
.shortcuts { grid-template-columns: repeat(4, minmax(0, 1fr)); margin: var(--gap) 0; }
a { color: inherit; text-decoration: none; }
.shortcuts a, .panel {
  background: rgb(var(--v-theme-surface));
  border: 1px solid var(--ui-line);
  border-radius: 14px;
  box-shadow: 0 2px 4px #05182805;
}
.shortcuts a {
  gap: 14px;
  padding: 22px 18px;
  font-size: .93rem;
  font-weight: 600;
  line-height: 1.35;
  overflow-wrap: anywhere;
  transition: border-color .15s, background .15s;
}
.symbol {
  flex: none;
  display: grid;
  place-items: center;
  width: 44px;
  height: 44px;
  border-radius: 12px;
  background: rgba(var(--tone), .13);
  color: rgb(var(--tone));
}
.display { --tone: var(--v-theme-primary); }
.alarms { --tone: 245, 102, 112; }
.tabular { --tone: 96, 155, 250; }
.events { --tone: 168, 134, 245; }
.arrow { margin-inline-start: auto; color: var(--ui-muted); }
.shortcuts a:hover { border-color: rgb(var(--tone)); background: rgba(var(--tone), .07); }
.panels { grid-template-columns: minmax(0, 1.6fr) minmax(300px, 1fr); }
.panel {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: 0 22px;
}
.heading { gap: 8px; min-height: 66px; }
h2 { font-size: 1.08rem; margin: 0 auto 0 0; font-weight: 640; letter-spacing: -.02em; }
.updated, .alarm time { font-size: .78rem; color: var(--ui-muted); font-variant-numeric: tabular-nums; }
button, input { background: transparent; font: inherit; border: 0; color: inherit; }
button {
  display: grid;
  place-items: center;
  flex: none;
  width: 34px;
  height: 34px;
  border-radius: 8px;
  cursor: pointer;
  color: var(--ui-muted);
}
button:hover, .screen:hover { background: rgba(var(--v-theme-on-surface), .06); }
.row { min-height: 58px; gap: 12px; border-top: 1px solid var(--ui-line); }
.priority, .state { font-weight: 600; font-size: .73rem; border-radius: 6px; padding: 3px 7px; }
.priority { background: rgba(var(--v-theme-on-surface), .07); }
.state { color: var(--ui-muted); }
.state.active { background: rgba(var(--v-theme-error), .12); color: #ff8686; }
.v-theme--light .state.active { color: #ab2938; }
.details { font-size: .87rem; font-weight: 550; flex: 1; min-width: 0; }
.details div, .details small, .screen span { display: block; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.details small { color: var(--ui-muted); font-size: .76rem; font-weight: 400; }
.open {
  gap: 8px;
  border-top: 1px solid var(--ui-line);
  margin-top: auto;
  min-height: 54px;
  color: rgb(var(--v-theme-primary));
  font-size: .85rem;
  font-weight: 600;
}
.open:hover { text-decoration: underline; }
.filter {
  border: 1px solid var(--ui-line);
  border-radius: 8px;
  padding: 0 12px;
  height: 38px;
  gap: 10px;
  font-size: .86rem;
  color: var(--ui-muted);
  background: rgba(var(--v-theme-background), .6);
}
.filter:focus-within { border-color: rgb(var(--v-theme-primary)); }
input { width: 100%; min-width: 0; outline: none; color: rgb(var(--v-theme-on-surface)); }
input::placeholder { color: var(--ui-muted); }
.screens { margin: 10px -8px 16px; scrollbar-width: thin; }
.screen { padding-inline: 8px; border-radius: 8px; }
.screen a { flex: 1; min-width: 0; gap: 12px; height: 46px; font-size: .88rem; }
.screen a .nav-icon { color: var(--ui-muted); }
.screen a:hover { color: rgb(var(--v-theme-primary)); }
.pinned .nav-icon { color: #da921b; fill: currentColor; }
.empty {
  flex: 1;
  display: grid;
  place-content: center;
  justify-items: center;
  gap: 12px;
  min-height: 180px;
  color: var(--ui-muted);
  font-size: .9rem;
  text-align: center;
}
@container (max-width: 1020px) {
  .shortcuts a { flex-wrap: wrap; gap: 10px; padding: 16px; }
  .shortcuts a span:nth-child(2) { order: 3; width: 100%; }
}
@container (max-width: 810px) {
  .panels { grid-template-columns: minmax(0, 1fr); }
}
@media (max-width: 700px) {
  .workspace { padding: 14px; }
}
@container (max-width: 660px) {
  .shortcuts { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .greeting { padding: 36px 20px 20px; max-width: 100%; }
  .today { padding-right: 36px; }
  .landscape { opacity: .3; }
  .panel { padding: 0 14px; }
  .row { display: grid; grid-template-columns: auto 1fr auto; gap: 1px 8px; padding: 8px 0; }
  .row .priority, .row .details { grid-row: span 2; }
  .row .state, .row time { justify-self: end; }
  .details div { white-space: normal; overflow-wrap: anywhere; }
  .alarm time { font-size: .7rem; }
  .heading { flex-wrap: wrap; gap: 4px; padding: 10px 0; }
  .updated { font-size: .7rem; }
}
</style>
