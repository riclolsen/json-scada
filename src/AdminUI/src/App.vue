<template>
  <v-app :theme="theme">
    <AppSidebar
      v-if="!embedded"
      :logged-in-user="loggedInUser || ''"
      :isLDAPUser="isLDAPUser"
      :is-admin="isAdmin"
      :rights="userRights"
      :theme="theme"
      :locale="currentLocale"
      :available-locales="availableLocales"
      :version="version"
      @update:locale="(l) => (currentLocale = l)"
      @toggle-theme="toggleTheme"
      @logout="logout"
      @change-password="openChangePasswordDialog"
    />

    <!-- Change Password Dialog -->
    <v-dialog scrollable v-if="loggedInUser" v-model="showChangePasswordDialog" max-width="400px">
      <v-card>
        <v-card-title>{{ $t('login.changePassword') }}</v-card-title>
        <v-card-text>
          <v-text-field v-model="loggedInUser" :label="$t('login.username')" type="text" disabled></v-text-field>

          <v-text-field v-model="currentPassword" :label="$t('login.currentPassword')" type="password"
            required></v-text-field>

          <v-text-field v-model="newPassword" :label="$t('login.newPassword')" type="password" required></v-text-field>
          <v-text-field v-model="confirmNewPassword" :label="$t('login.confirmNewPassword')" type="password"
            required></v-text-field>
        </v-card-text>
        <v-card-actions>
          <v-alert v-if="errorMessage" type="error" density="compact">
            {{ errorMessage }}
          </v-alert>
          <v-btn color="orange" variant="tonal" @click="showChangePasswordDialog = false">
            {{ $t('common.cancel') }}
          </v-btn>
          <v-btn color="primary" variant="tonal" @click="changePwd">
            {{ $t('common.save') }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-main class="flex-grow-1" style="min-width: 0">
      <router-view></router-view>
    </v-main>
  </v-app>
</template>

<script setup>
import { ref, watch, provide, onMounted, computed } from 'vue'
import { useTheme } from 'vuetify'
import { useI18n } from 'vue-i18n'
import { useRouter, useRoute } from 'vue-router'
import { STORAGE_KEY, getStoredLocale, ensureLocale } from './i18n'
import { getUserObj, getUserSetting, setUserSetting } from './lib/viewerHelpers'
import AppSidebar from './components/AppSidebar.vue'

const THEME_STORAGE_KEY = 'user-theme'

const version = ref('v0.82-alpha')
const router = useRouter()
const route = useRoute()
const vuetifyTheme = useTheme()
const i18n = useI18n()
const { locale, t } = i18n

// theme and language are kept per user (see getUserSetting)
const getStoredTheme = () => getUserSetting(THEME_STORAGE_KEY) || 'dark'
const theme = ref(getStoredTheme())

// `?embed=1`: the page runs inside an iframe (Display Viewer hover preview,
// #foreign_object) or a bare popup — no side panel
// (read from the URL too: the first render happens before the router resolves)
const isEmbedFlag = (v) => v === '1' || v === 'true'
const embedded = computed(
  () =>
    isEmbedFlag(route.query.embed) ||
    isEmbedFlag(new URLSearchParams(window.location.hash.split('?')[1] || '').get('embed'))
)
provide('embedded', embedded)

// Map route paths to i18n keys for the browser tab title
const pageTitle = computed(() => {
  const map = {
    '/login': 'login.title',
    '/dashboard': 'nav.home',
    '/display-viewer': 'dashboard.displayViewer',
    '/alarms-viewer': 'dashboard.alarmsViewer',
    '/tabular-viewer': 'dashboard.tabularViewer',
    '/events-viewer': 'dashboard.eventsViewer',
    '/sec-events-viewer': 'dashboard.secEventsViewer',
    '/plc-programs': 'dashboard.plcPrograms',
    '/trend-viewer': 'trendViewer.title',
    '/log-viewer': 'dashboard.logViewer',
    '/about': 'dashboard.about',
    '/dbx': 'dashboard.dbx',
    '/admin': 'dashboard.admin',
    '/cim-ems': 'dashboard.cimEms',
    '/grafana': 'dashboard.grafana',
    '/metabase': 'dashboard.metabase',
    '/nodered': 'dashboard.nodered',
    '/n8n': 'dashboard.n8n',
    '/apollo': 'dashboard.apollo',
    '/custom-developments': 'dashboard.customDevelopments',
    '/svg-edit': 'dashboard.svgedit',
  }
  const key = map[route.path]
  return key ? t(key) : ''
})
watch(
  pageTitle,
  (title) => (document.title = title ? title + ' · ' + t('app.title') : t('app.title')),
  { immediate: true }
)

const currentLocale = ref(locale.value)
const loggedInUser = ref('')
provide('loggedInUser', loggedInUser)
// a user who signs in gets their own theme and language back
watch(loggedInUser, (name) => {
  if (!name) return
  const th = getStoredTheme()
  if (th !== theme.value) {
    theme.value = th
    vuetifyTheme.global.name.value = th
  }
  const loc = getStoredLocale()
  if (loc !== currentLocale.value) currentLocale.value = loc
})
const isLDAPUser = ref(false)
const showChangePasswordDialog = ref(false)
const newPassword = ref('')
const confirmNewPassword = ref('')
const currentPassword = ref('')
const errorMessage = ref('')

// admin-only and right-gated menu entries follow the signed-in user's
// rights: the cookie written at sign-in, overridden by the current boolean
// rights answered by the periodic session check (role changes made later)
const liveRights = ref(null)
const userRights = computed(() => {
  if (!loggedInUser.value) return {}
  const rights = getUserObj()?.rights || {}
  return liveRights.value ? { ...rights, ...liveRights.value } : rights
})
const isAdmin = computed(() => !!userRights.value.isAdmin)

const availableLocales = [
  { title: 'English', value: 'en' },
  { title: 'Español', value: 'es' },
  { title: 'Français', value: 'fr' },
  { title: 'Italiano', value: 'it' },
  { title: 'Português', value: 'pt' },
  { title: 'Deutsch', value: 'de' },
  { title: 'Русский', value: 'ru' },
  { title: 'Українська', value: 'uk' },
  { title: 'العربية', value: 'ar' },
  { title: 'فارسی', value: 'fa' },
  { title: '日本語', value: 'ja' },
  { title: '中文', value: 'zh' },
  { title: 'پښتو', value: 'ps' },
]

onMounted(() => {
  vuetifyTheme.global.name.value = theme.value
  router.isReady().then(checkLogin)
  setInterval(checkLogin, 15000)
})

const toggleTheme = () => {
  theme.value = theme.value === 'light' ? 'dark' : 'light'
  vuetifyTheme.global.name.value = theme.value
  setUserSetting(THEME_STORAGE_KEY, theme.value, { alsoShared: true })
}

const setLoggedInUser = (username) => {
  sessionRevision++
  liveRights.value = null // the new sign-in cookie is current
  const account = getUserObj()
  loggedInUser.value = account?.username || username
  isLDAPUser.value = !!account?.isLDAPUser
  if (import.meta.env.VITE_DBX === 'true' && account?.rights?.isAdmin) checkLogin()
}

const logout = () => {
  sessionRevision++
  liveRights.value = null
  loggedInUser.value = null
  fetch('/Invoke/auth/signout', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
    },
  })
    .then((response) => response.json())
    .then((data) => {
      if (data.ok) {
        router.push('/login')
      } else {
        console.error('Logout failed!')
      }
    })
    .catch((error) => {
      console.error('Error during logout:', error)
    })
}

const openChangePasswordDialog = () => {
  errorMessage.value = ''
  currentPassword.value = newPassword.value = confirmNewPassword.value = ''
  showChangePasswordDialog.value = true
}

const changePwd = () => {
  // Validate passwords
  if (newPassword.value !== confirmNewPassword.value) {
    errorMessage.value = t('login.passwordMismatch')
    setTimeout(() => {
      errorMessage.value = ''
    }, 1500)
    return
  }

  if (
    newPassword.value.trim() === '' ||
    newPassword.value.trim().length < 4
  ) {
    errorMessage.value = t('login.invalidNewPassword')
    setTimeout(() => {
      errorMessage.value = ''
    }, 1500)
    return
  }

  const ck = getUserObj() || {}

  fetch('/Invoke/auth/changePassword', {
    method: 'post',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      username: ck.username,
      currentPassword: currentPassword.value.trim(),
      newPassword: newPassword.value.trim(),
    }),
  })
    .then((res) => res.json())
    .then((data) => {
      if (!('error' in data)) {
        errorMessage.value = ''
        showChangePasswordDialog.value = false
      } else {
        errorMessage.value = t('login.changePasswordFailed')
        setTimeout(() => {
          errorMessage.value = ''
        }, 1500)
      }
    })
    .catch((err) => {
      console.warn(err)
      errorMessage.value = t('login.changePasswordError')
      setTimeout(() => {
        errorMessage.value = ''
      }, 1500)
    })
}

watch(currentLocale, async (newLocale) => {
  try {
    await ensureLocale(i18n, newLocale)
    if (newLocale !== currentLocale.value) return
    locale.value = newLocale
    document.documentElement.lang = newLocale
    setUserSetting(STORAGE_KEY, newLocale, { alsoShared: true })
  } catch (error) {
    console.error(error)
    if (currentLocale.value === newLocale) currentLocale.value = locale.value
  }
})

let sessionRevision = 0
function checkLogin() {
  const revision = ++sessionRevision
  const ck = getUserObj() || {}

  fetch('/Invoke/test/user', {
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    method: 'GET',
  })
    .then((resp) => resp.json())
    .then((data) => {
      if (revision !== sessionRevision) return
      if ('ok' in data && data.ok) {
        if (loggedInUser.value !== ck.username)
          loggedInUser.value = ck.username
        // current rights (older servers answer none: the cookie's are kept)
        if (data.rights && typeof data.rights === 'object')
          liveRights.value = data.rights
        isLDAPUser.value = !!ck.isLDAPUser
        if (route.path === '/login' && ck.username) router.replace('/dashboard')
      } else if (data.unavailable) {
        // server database briefly unavailable: keep the session, check again later
      } else {
        loggedInUser.value = ''
        liveRights.value = null
        if (route.path !== '/login') router.push('/login')
      }
    })
    .catch((error) => {
      console.log(
        'There has been a problem with your fetch operation: ' + error.message
      )
    })
}

// Provide the setLoggedInUser function to be used by child components
provide('setLoggedInUser', setLoggedInUser)
</script>

<style>
html {
  overflow-y: auto;
}

.v-application, .v-overlay-container {
  font-family: system-ui, -apple-system, "Segoe UI", sans-serif;
  --ui-line: rgba(var(--v-theme-on-surface), 0.12);
  --ui-muted: rgba(var(--v-theme-on-surface), 0.7);
}
.v-application .v-btn, .v-overlay-container .v-btn {
  text-transform: none;
  letter-spacing: normal;
  font-weight: 600;
}
.v-application .v-btn:not(.v-btn--icon, .v-btn-group .v-btn),
.v-overlay-container .v-btn:not(.v-btn--icon, .v-btn-group .v-btn) {
  border-radius: 8px;
}
.v-dialog .v-card {
  border: 1px solid var(--ui-line);
  border-radius: 16px;
}
/* Long dialog bodies must not squeeze the tab bar and clip the tab marker. */
.v-dialog .v-card > .v-tabs {
  flex: none;
}
.v-application :is(button, a):focus-visible,
.v-overlay-container :is(button, a):focus-visible {
  outline: 2px solid rgb(var(--v-theme-primary));
  outline-offset: -2px;
}

/* Shared by Admin and the independently loaded PLC Programs page. */
.admin-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}
/* Leave room for the grid even with several lines of query fields. */
.viewer-query {
  display: flex;
  flex: none;
  flex-wrap: wrap;
  align-items: center;
  row-gap: 6px;
  padding-block: 6px;
  max-height: max(60px, 32dvh);
  overflow: auto;
  scrollbar-width: thin;
}
.viewer-query .v-text-field {
  flex: 1 1 145px;
  min-width: 0;
}
.viewer-query .v-text-field:has(input[type="datetime-local"]) {
  flex-basis: 270px;
}
.viewer-query .v-text-field:has(input[type="time"]) {
  flex-basis: 160px;
}
.tabular-root .viewer-bar:has(.v-select) {
  padding-top: 8px;
}
.tabular-root .viewer-bar > .v-select {
  flex: 1 1 115px;
  min-width: 0;
}
.display-root > .v-toolbar .v-toolbar__content {
  overflow-x: auto;
  scrollbar-width: thin;
  white-space: nowrap;
}
.display-root > .v-toolbar .v-toolbar__content > * {
  flex-shrink: 0;
}
.display-root > .v-toolbar .v-field {
  min-width: 130px;
}
:is(.alarms-root, .tabular-root, .events-root, .trend-root) .v-btn-toggle .v-btn--active {
  background: rgba(var(--v-theme-primary), .1);
  color: rgb(var(--v-theme-primary));
}
:is(.alarms-root, .tabular-root, .events-root, .sec-root) > :is(.viewer-bar, .viewer-query, .v-table) {
  border-radius: 8px;
  border: 1px solid var(--ui-line);
}
.v-main :is(.alarms-grid, .tabular-grid, .events-grid, .sec-grid) thead tr th {
  background: color-mix(in srgb, rgb(var(--v-theme-on-surface)) 5%, rgb(var(--v-theme-surface))) !important;
  height: max(30px, var(--row-height, 30px)) !important;
  font-weight: 600;
}
@media (max-width: 960px) {
  :is(.alarms-root, .tabular-root, .events-root, .sec-root, .trend-root, .display-root, .cd-root, .about-root) {
    height: 100dvh !important;
  }
}
</style>
