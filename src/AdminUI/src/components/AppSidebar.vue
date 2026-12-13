<template>
  <header v-if="login" class="login-bar">
    <div class="brand">
      <NavIcon name="pulse" class="brand-mark" />
      <span class="brand-name">{json:scada}</span>
      <span class="brand-version">{{ version }}</span>
    </div>
    <div class="login-tools">
      <AppearanceTools login :theme="theme" :locale="locale" :available-locales="availableLocales"
        @update:locale="$emit('update:locale', $event)" @toggle-theme="$emit('toggle-theme')" />
    </div>
  </header>

  <v-navigation-drawer v-else
    v-model="open"
    :rail="isRail"
    :permanent="!mobile"
    :temporary="mobile"
    :width="252"
    :rail-width="60"
    class="app-sidebar"
    :class="{ 'is-rail': isRail }"
  >
    <!-- brand -->
    <template #prepend>
      <router-link to="/dashboard" class="brand" :title="version" @click="closeIfMobile">
        <NavIcon name="pulse" class="brand-mark" />
        <div v-if="!isRail" class="brand-text">
          <div class="brand-name">{json:scada}</div>
          <div class="brand-version">{{ version }}</div>
        </div>
      </router-link>
      <QuickNavigation v-if="loggedInUser" :items="destinations" :rail="isRail" @navigate="closeIfMobile" />
    </template>

    <!-- navigation -->
    <v-list v-if="loggedInUser" density="compact" nav class="nav-list">
      <template v-for="(entry, i) in menu" :key="entry.key">
        <v-list-subheader v-if="entry.group && !isRail" class="nav-group">
          {{ $t('nav.groups.' + entry.group) }}
        </v-list-subheader>
        <v-divider v-else-if="entry.group && i > 0" class="my-1 mx-2"></v-divider>

        <v-menu
          v-if="entry.item"
          :disabled="!isRail"
          open-on-hover
          :open-on-click="false"
          location="end"
          offset="8"
          :open-delay="120"
          :close-delay="120"
        >
          <template #activator="{ props: menuProps }">
            <v-list-item
              v-bind="menuProps"
              :to="entry.item.route || undefined"
              :href="entry.item.route ? undefined : entry.item.page"
              :target="entry.item.route ? undefined : '_blank'"
              :title="isRail ? undefined : $t(entry.item.titleKey)"
              :aria-label="$t(entry.item.titleKey)"
              color="primary"
              rounded="lg"
              class="nav-item"
              @click="closeIfMobile"
            >
              <template #prepend>
                <NavIcon :name="entry.item.id" class="nav-item-icon" />
              </template>
              <template v-if="!isRail" #append>
                <v-btn
                  icon
                  variant="text"
                  size="x-small"
                  class="nav-newwin"
                  :href="entry.item.page"
                  target="_blank"
                  :title="$t('nav.openNewWindow')"
                  :aria-label="$t('nav.openNewWindow')"
                  @click.stop
                >
                  <NavIcon name="openNew" :size="16" />
                </v-btn>
              </template>
            </v-list-item>
          </template>

          <!-- rail flyout: name + same / new window -->
          <v-list density="compact" class="nav-flyout" elevation="6" rounded="lg">
            <v-list-subheader class="font-weight-bold">{{ $t(entry.item.titleKey) }}</v-list-subheader>
            <v-list-item
              v-if="entry.item.route"
              :to="entry.item.route"
              :title="$t('nav.openHere')"
              rounded="lg"
            >
              <template #prepend><NavIcon name="openHere" :size="18" class="mr-3" /></template>
            </v-list-item>
            <v-list-item :href="entry.item.page" target="_blank" :title="$t('nav.openNewWindow')" rounded="lg">
              <template #prepend><NavIcon name="openNew" :size="18" class="mr-3" /></template>
            </v-list-item>
          </v-list>
        </v-menu>
      </template>
    </v-list>

    <!-- user, preferences, collapse -->
    <template #append>
      <v-divider></v-divider>
      <div class="nav-footer" :class="{ stacked: isRail }">
        <!-- user -->
        <v-menu v-if="loggedInUser" location="end" offset="8">
          <template #activator="{ props: menuProps }">
            <button v-bind="menuProps" type="button" class="nav-user" :aria-label="loggedInUser">
              <v-avatar size="30" color="primary" variant="tonal" class="nav-avatar">{{ initials }}</v-avatar>
              <span v-if="!isRail" class="nav-user-name">{{ loggedInUser }}</span>
              <NavIcon v-if="!isRail" name="chevronRight" :size="16" class="nav-user-more" />
              <v-tooltip v-if="isRail" activator="parent" location="end">{{ loggedInUser }}</v-tooltip>
            </button>
          </template>
          <v-list density="compact" class="nav-flyout" elevation="6" rounded="lg">
            <v-list-subheader class="font-weight-bold">{{ loggedInUser }}</v-list-subheader>
            <v-list-item
              v-if="!isLDAPUser"
              :title="$t('login.changePassword')"
              rounded="lg"
              @click="$emit('change-password')"
            >
              <template #prepend><NavIcon name="password" :size="18" class="mr-3" /></template>
            </v-list-item>
            <v-list-item :title="$t('app.logout')" rounded="lg" @click="$emit('logout')">
              <template #prepend><NavIcon name="logout" :size="18" class="mr-3" /></template>
            </v-list-item>
          </v-list>
        </v-menu>

        <div class="nav-tools">
          <AppearanceTools :is-rail="isRail" :theme="theme" :locale="locale" :available-locales="availableLocales"
        @update:locale="$emit('update:locale', $event)" @toggle-theme="$emit('toggle-theme')"
            @navigate="closeIfMobile" />

          <!-- collapse / expand -->
          <v-btn
            v-if="!mobile"
            icon
            variant="text"
            size="small"
            :aria-label="$t(isRail ? 'nav.expand' : 'nav.collapse')"
            @click="toggleRail"
          >
            <NavIcon :name="isRail ? 'expand' : 'collapse'" :size="20" />
            <v-tooltip activator="parent" :location="isRail ? 'end' : 'top'">
              {{ $t(isRail ? 'nav.expand' : 'nav.collapse') }}
            </v-tooltip>
          </v-btn>
        </div>
      </div>
    </template>
  </v-navigation-drawer>

  <!-- small screens: the panel slides in over the page -->
  <v-btn
    v-if="!login && mobile && !open"
    icon
    size="small"
    color="primary"
    class="nav-fab"
    :class="{ 'home-menu': route.path === homeItem.route }"
    :aria-label="$t('nav.menu')"
    @click="open = true"
  >
    <NavIcon name="menu" :size="20" />
  </v-btn>
</template>

<script setup>
import { ref, computed, watch } from 'vue'
import { useDisplay } from 'vuetify'
import AppearanceTools from './AppearanceTools.vue'
import QuickNavigation from './QuickNavigation.vue'
import { useRoute } from 'vue-router'
import NavIcon from './NavIcon.vue'
import { visibleGroups, aboutItem, homeItem, adminSections } from '../lib/navItems'
import { getUserSetting, setUserSetting } from '../lib/viewerHelpers'

const props = defineProps({
  loggedInUser: { type: String, default: '' },
  isLDAPUser: { type: Boolean, default: false },
  isAdmin: { type: Boolean, default: false },
  rights: { type: Object, default: () => ({}) },
  theme: { type: String, default: 'dark' },
  locale: { type: String, default: 'en' },
  availableLocales: { type: Array, default: () => [] },
  version: { type: String, default: '' },
})
defineEmits(['update:locale', 'toggle-theme', 'logout', 'change-password'])

const route = useRoute()
const login = computed(() => !route.path || route.path === '/login')
const { smAndDown } = useDisplay()
const mobile = computed(() => smAndDown.value)

// collapsed (icons only) state survives reloads; per user in this browser
const RAIL_KEY = 'nav-rail'
function readRail() {
  return getUserSetting(RAIL_KEY) === '1'
}
const rail = ref(readRail())
// another user signing in gets their own panel state
watch(
  () => props.loggedInUser,
  (name) => {
    if (name) rail.value = readRail()
  }
)
const isRail = computed(() => rail.value && !mobile.value)
function toggleRail() {
  rail.value = !rail.value
  setUserSetting(RAIL_KEY, rail.value ? '1' : '0')
}

// permanent on desktop, slide-in on small screens
const open = ref(!mobile.value)
watch(mobile, (m) => (open.value = !m))
function closeIfMobile() {
  if (mobile.value) open.value = false
}

// flat list: home, then each group (header + items)
const menu = computed(() => {
  const out = [{ key: 'home', item: homeItem }]
  for (const g of visibleGroups(props.isAdmin, props.rights)) {
    out.push({ key: 'g-' + g.key, group: g.key })
    for (const it of g.items) out.push({ key: it.id, item: it })
  }
  return out
})

const destinations = computed(() => {
  const items = menu.value.filter((entry) => entry.item).map((entry) => entry.item)
  if (props.isAdmin) {
    for (const section of adminSections) {
      items.push({ id: section.icon, titleKey: section.titleKey, route: '/admin?tab=' + section.key, section: true })
    }
  }
  return [...items, aboutItem]
})

const initials = computed(() => (props.loggedInUser || '?').slice(0, 2).toUpperCase())
</script>

<style scoped>
.brand {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 72px;
  padding: 0 14px;
  color: inherit;
  text-decoration: none;
  overflow: hidden;
}
.is-rail .brand {
  padding: 0;
  justify-content: center;
}
.brand-mark {
  width: 35px;
  height: 35px;
  padding: 5px;
  background: #56d9ea;
  color: #072336;
  border-radius: 10px;
  flex: 0 0 auto;
}
.brand-text {
  min-width: 0;
  line-height: 1.15;
}
.brand-name {
  font-weight: 700;
  font-size: 1.02rem;
  letter-spacing: 0.01em;
  white-space: nowrap;
}
.brand-version {
  font-size: 0.72rem;
  opacity: 0.6;
  white-space: nowrap;
}
.nav-list {
  padding: 6px 8px;
}
.nav-group {
  font-size: 0.68rem;
  font-weight: 600;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  opacity: 0.8;
  min-height: 30px;
  padding-inline-start: 12px !important;
}
.nav-item {
  min-height: 38px !important;
  margin-bottom: 2px;
}
.nav-item-icon {
  margin-inline-end: 12px;
  opacity: 0.85;
}
.nav-item.v-list-item--active .nav-item-icon {
  opacity: 1;
}
.is-rail .nav-item {
  grid-template-columns: 1fr;
  justify-items: center;
  padding-inline: 0 !important;
}
.is-rail .nav-item :deep(.v-list-item__content),
.is-rail .nav-item :deep(.v-list-item__spacer) {
  display: none;
}
.is-rail .nav-item-icon {
  margin-inline-end: 0;
}
.nav-item :deep(.v-list-item-title) {
  font-size: .875rem;
  font-weight: 500;
  white-space: normal;
  line-height: 1.3;
}
.nav-item:not(.v-list-item--active) { color: rgba(var(--v-theme-on-surface), .8); }
.nav-item :deep(.v-list-item__spacer) { display: none; }
.login-bar {
  position: absolute;
  top: 0;
  inset-inline: 0;
  z-index: 2;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 3vw;
  color: #f6fbff;
}
.login-bar .brand-name { font-size: clamp(1rem, 1.8vw, 1.4rem); letter-spacing: -.02em; }
.login-bar .brand-mark { width: 40px; height: 40px; }
.login-tools { display: flex; gap: 4px; }
@media (max-width: 600px) {
  .login-bar { padding: 6px 10px; }
  .login-bar .brand { padding: 0; }
  .login-bar .brand-version { display: none; }
  .login-tools { gap: 0; }
}
/* footer: user row + tool buttons (stacked in rail mode) */
.nav-footer {
  padding: 6px 8px 8px;
}
.nav-user {
  border: 0;
  background: transparent;
  cursor: pointer;
  font: inherit;
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 5px 6px;
  border-radius: 8px;
  color: inherit;
  text-align: start;
}
.nav-user:hover,
.nav-user:focus-visible,
.nav-user[aria-expanded='true'] {
  background: rgba(var(--v-theme-on-surface), 0.06);
}
.stacked .nav-user {
  justify-content: center;
  padding: 5px 0;
}
.nav-avatar {
  font-size: 0.7rem;
  font-weight: 700;
}
.nav-user-name {
  flex: 1 1 auto;
  min-width: 0;
  font-size: 0.875rem;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.nav-user-more {
  opacity: 0.5;
}
.nav-tools {
  display: flex;
  justify-content: space-between;
  margin-top: 4px;
}
.stacked .nav-tools {
  flex-direction: column;
  align-items: center;
  gap: 2px;
}
/* thin scrollbar matching the theme when the menu does not fit */
/* navigation chrome: clicks and drags must not select its text */
.app-sidebar {
  user-select: none;
  -webkit-user-select: none;
}
.app-sidebar :deep(.v-navigation-drawer__content) {
  scrollbar-width: thin;
  scrollbar-color: rgba(var(--v-theme-on-surface), 0.25) transparent;
}
/* "open in new window" appears on hover/focus (always on touch screens) */
.nav-newwin {
  opacity: 0;
  transition: opacity 0.15s;
}
.nav-item:hover .nav-newwin,
.nav-item:focus-within .nav-newwin,
.nav-newwin:focus-visible {
  opacity: 0.8;
}
@media (hover: none) {
  .nav-newwin {
    opacity: 0.7;
  }
}
.nav-flyout {
  min-width: 200px;
}
.nav-fab {
  position: fixed;
  left: 10px;
  bottom: 10px;
  z-index: 1010;
}
.nav-fab.home-menu {
  position: absolute;
  top: 26px;
  right: 26px;
  bottom: auto;
  left: auto;
}
</style>
