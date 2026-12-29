import { createRouter, createWebHashHistory } from 'vue-router'
import { screenUrl } from '../lib/screenList'
import { loadViewersConfig } from '../lib/viewersConfig'
import LoginPage from '../components/LoginPage.vue'

const routes = [
  { path: '/', redirect: '/login' },
  { path: '/login', component: LoginPage },
  { path: '/dashboard', component: () => import('../components/DashboardPage.vue') },
  {
    path: '/display-viewer',
    component: () => import('../components/DisplayViewerPage.vue'),
    beforeEnter(to) {
      // Overlap the SVG download and decoding with the lazy viewer bundle.
      // Route-local metadata keeps the result scoped to this navigation.
      to.meta.viewerConfig = loadViewersConfig()
      const { screen, SELTELA, SVGFILE } = to.query
      const url = screenUrl(screen || SELTELA || SVGFILE)
      if (url) {
        to.meta.svgText = fetch(url)
          .then((response) => response.text())
          .catch(() => null)
      }
    },
  },
  { path: '/svg-preview', component: () => import('../components/SVGPreviewPage.vue') },
  { path: '/tabular-viewer', component: () => import('../components/TabularViewerPage.vue') },
  { path: '/alarms-viewer', component: () => import('../components/AlarmsViewerPage.vue') },
  { path: '/events-viewer', component: () => import('../components/EventsViewerPage.vue') },
  { path: '/suppressed-points', component: () => import('../components/SuppressedPointsPage.vue') },
  { path: '/files', component: () => import('../components/FilesPage.vue') },
  { path: '/comtrade-viewer', component: () => import('../components/ComtradeViewerPage.vue') },
  { path: '/sensor-health', component: () => import('../components/SensorHealthPage.vue') },
  { path: '/sec-events-viewer', component: () => import('../components/SecEventsViewerPage.vue') },
  { path: '/trend-viewer', component: () => import('../components/TrendViewerPage.vue') },
  // former paths of the native viewers (kept for bookmarks and saved links)
  { path: '/display-viewer-new', redirect: (to) => ({ path: '/display-viewer', query: to.query }) },
  { path: '/tabular-viewer-new', redirect: (to) => ({ path: '/tabular-viewer', query: to.query }) },
  { path: '/alarms-viewer-new', redirect: (to) => ({ path: '/alarms-viewer', query: to.query }) },
  { path: '/events-viewer-new', redirect: (to) => ({ path: '/events-viewer', query: to.query }) },
  { path: '/log-viewer', component: () => import('../components/LogViewerPage.vue') },
  { path: '/about', component: () => import('../components/AboutPage.vue') },
  { path: '/admin', component: () => import('../components/AdminPage.vue') },
  { path: '/cim-ems', component: () => import('../components/CimEmsPage.vue') },
  { path: '/plc-programs', component: () => import('../components/PlcProgramsPage.vue') },
  { path: '/equipment-models', component: () => import('../components/EquipmentModelsPage.vue') },
  { path: '/grafana', component: () => import('../components/GrafanaPage.vue') },
  { path: '/metabase', component: () => import('../components/MetabasePage.vue') },
  { path: '/apollo', component: () => import('../components/ApolloPage.vue') },
  { path: '/nodered', component: () => import('../components/NodeRedPage.vue') },
  { path: '/n8n', component: () => import('../components/N8nPage.vue') },
  { path: '/custom-developments', component: () => import('../components/CustomDevelopmentsPage.vue') },
  { path: '/svg-edit', component: () => import('../components/SVGEditPage.vue') },
]

if (import.meta.env.VITE_DBX === 'true') {
  routes.push({ path: '/dbx', component: () => import('../components/DbxPage.vue') })
}

const router = createRouter({
  history: createWebHashHistory(),
  routes,
})

export default router
