<template>
  <div class="overflow-auto pa-2">
    <v-alert type="info" density="compact" variant="tonal" class="mb-3">{{ $t('suppression.policies.hint') }}</v-alert>
    <v-alert v-if="errorText" type="error" density="compact" variant="tonal" class="mb-3">{{ errorText }}</v-alert>

    <v-card variant="outlined" class="mb-4">
      <v-card-title class="d-flex align-center text-title-medium">
        {{ $t('suppression.tabs.policies') }}
        <v-spacer></v-spacer>
        <v-btn size="small" color="primary" variant="tonal" prepend-icon="mdi-plus" :disabled="!mayEdit" @click="edit(null)">
          {{ $t('suppression.policies.add') }}
        </v-btn>
      </v-card-title>
      <v-table density="compact">
        <thead>
          <tr>
            <th>{{ $t('suppression.policies.order') }}</th>
            <th>{{ $t('suppression.policies.name') }}</th>
            <th>{{ $t('suppression.policies.mode') }}</th>
            <th>{{ $t('suppression.policies.points') }}</th>
            <th>{{ $t('suppression.policies.lastDays') }}</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="p in policies" :key="p._id" :class="{ 'text-disabled': !p.enabled }">
            <td>{{ p.order }}</td>
            <td>{{ p.name }}</td>
            <td><v-chip size="small" variant="tonal" :color="MODE_COLOR[p.mode]">{{ p.enabled ? modeName(p.mode) : $t('suppression.policies.disabled') }}</v-chip></td>
            <td>{{ matchText(p.match) }}</td>
            <td>{{ useText(p.name) }}</td>
            <td class="text-no-wrap text-right">
              <v-btn icon size="x-small" variant="text" :title="$t('admin.common.edit')" :aria-label="$t('admin.common.edit')" :disabled="!mayEdit" @click="edit(p)"><v-icon>mdi-pencil</v-icon></v-btn>
              <v-btn icon size="x-small" variant="text" :title="$t('common.delete')" :aria-label="$t('common.delete')" :disabled="!mayEdit" @click="deleting = p"><v-icon>mdi-delete</v-icon></v-btn>
            </td>
          </tr>
          <!-- what applies when no policy matches -->
          <tr class="text-medium-emphasis">
            <td></td>
            <td>{{ $t('suppression.policies.builtIn') }}</td>
            <td><v-chip size="small" variant="tonal" :color="MODE_COLOR.observe">{{ modeName('observe') }}</v-chip></td>
            <td>{{ $t('suppression.policies.otherPoints') }}</td>
            <td>{{ useText('') }}</td>
            <td></td>
          </tr>
        </tbody>
      </v-table>
    </v-card>

    <v-card variant="outlined">
      <v-card-title class="text-title-medium">{{ $t('suppression.policies.settings') }}</v-card-title>
      <v-card-text>
        <v-combobox v-model="settings.protectedTags" :label="$t('suppression.policies.protectedTags')" multiple chips
          closable-chips density="compact" variant="outlined" :hint="$t('suppression.policies.protectedHint')"
          persistent-hint class="mb-2"></v-combobox>
        <v-checkbox v-model="settings.protectForwarded" :label="$t('suppression.policies.protectForwarded')"
          density="compact" hide-details class="mb-2"></v-checkbox>
        <div class="d-flex flex-wrap ga-2">
          <v-number-input v-model="settings.budgetPercent" :min="0" :max="100" :precision="null" control-variant="hidden"
            :label="$t('suppression.policies.budgetPercent')" density="compact" variant="outlined" hide-details
            class="pol-budget"></v-number-input>
          <v-number-input v-model="settings.budgetPoints" :min="0" control-variant="hidden"
            :label="$t('suppression.policies.budgetPoints')" density="compact" variant="outlined" hide-details
            class="pol-budget"></v-number-input>
        </div>
      </v-card-text>
      <v-card-actions>
        <v-spacer></v-spacer>
        <span v-if="saved" class="text-success mr-2">{{ $t('admin.common.saved') }}</span>
        <v-btn color="primary" variant="tonal" :loading="busy" :disabled="!mayEdit" @click="saveSettings">{{ $t('common.save') }}</v-btn>
      </v-card-actions>
    </v-card>

    <v-dialog v-model="dialog" max-width="640" opacity="0.16" scrollable>
      <v-card>
        <v-card-title class="text-body-large">{{ form.name || $t('suppression.policies.add') }}</v-card-title>
        <v-card-text>
          <v-alert v-if="formError" type="error" density="compact" variant="tonal" class="mb-3">{{ formError }}</v-alert>
          <div class="d-flex flex-wrap ga-2 align-center mb-2">
            <v-text-field v-model="form.name" :label="$t('suppression.policies.name')" maxlength="100" density="compact" variant="outlined" hide-details class="pol-wide"></v-text-field>
            <v-number-input v-model="form.order" control-variant="hidden" :label="$t('suppression.policies.order')" density="compact" variant="outlined" hide-details class="pol-field"></v-number-input>
            <v-checkbox v-model="form.enabled" :label="$t('suppression.policies.enabled')" density="compact" hide-details></v-checkbox>
          </div>
          <v-radio-group v-model="form.mode" density="compact" hide-details class="mb-3">
            <v-radio v-for="m in MODES" :key="m" :value="m">
              <template #label><span><b>{{ modeName(m) }}</b> — {{ $t('suppression.policies.modeHints.' + m) }}</span></template>
            </v-radio>
          </v-radio-group>
          <v-checkbox v-model="form.shelve" :label="$t('suppression.policies.mayShelve')" density="compact" hide-details class="mb-2"></v-checkbox>

          <div class="text-title-small mb-1">{{ $t('suppression.policies.points') }}</div>
          <div class="text-body-small mb-2">{{ $t('suppression.policies.matchHint') }}</div>
          <v-combobox v-model="form.match.group1" :label="$t('tabularViewer.columns.location')" multiple chips closable-chips density="compact" variant="outlined" hide-details class="mb-2"></v-combobox>
          <v-combobox v-model="form.match.tags" :label="$t('suppression.policies.tags')" multiple chips closable-chips density="compact" variant="outlined" hide-details class="mb-2"></v-combobox>
          <v-combobox v-model="form.connections" :label="$t('suppression.policies.connections')" multiple chips closable-chips density="compact" variant="outlined" hide-details class="mb-2"></v-combobox>
          <div class="d-flex flex-wrap ga-2 mb-3">
            <v-select v-model="form.type" :items="typeItems" :label="$t('suppression.policies.type')" density="compact" variant="outlined" hide-details class="pol-field"></v-select>
            <v-number-input v-model="form.match.priorityMin" :min="0" :max="9" control-variant="hidden" :label="$t('suppression.policies.priorityMin')" density="compact" variant="outlined" hide-details class="pol-wide"></v-number-input>
          </div>

          <div class="text-title-small mb-2">{{ $t('suppression.policies.limits') }}</div>
          <div class="d-flex flex-wrap ga-2">
            <v-number-input v-for="f in LIMITS" :key="f.key" v-model="form.limits[f.key]" :min="f.min" :max="f.max"
              control-variant="hidden" :label="$t('suppression.policies.' + f.key)" density="compact" variant="outlined"
              hide-details class="pol-wide"></v-number-input>
          </div>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn color="primary" variant="tonal" :loading="busy" :disabled="!form.name.trim()" @click="savePolicy">{{ $t('common.save') }}</v-btn>
          <v-btn variant="text" @click="dialog = false">{{ $t('common.cancel') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog :model-value="!!deleting" max-width="420" opacity="0.16" @update:model-value="deleting = null">
      <v-card v-if="deleting">
        <v-card-text>{{ $t('suppression.policies.deleteAsk', { name: deleting.name }) }}</v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn color="error" variant="tonal" :loading="busy" @click="removePolicy">{{ $t('common.delete') }}</v-btn>
          <v-btn variant="text" @click="deleting = null">{{ $t('common.cancel') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>

<script setup>
// Policies of the chatter control and its site settings (alarmPolicies), for
// admins. The alarm-analytics service reads them every 30 s.
import { userHasRight } from '../lib/viewerHelpers'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { call } from '../lib/suppression'

// saving or deleting a policy needs the right to disable alarms
const mayEdit = userHasRight('disableAlarms')

const emit = defineEmits(['service'])
const { t } = useI18n()

const MODES = ['observe', 'enforce', 'off']
const MODE_COLOR = { observe: 'info', enforce: 'success', off: 'grey' }
// ranges of policyOf in server_realtime_auth
const LIMITS = [
  { key: 'changes', min: 2, max: 1000000, value: 5 },
  { key: 'analogChanges', min: 2, max: 1000000, value: 60 },
  { key: 'windowSeconds', min: 20, max: 600, value: 60 },
  { key: 'quietMinutes', min: 1, max: 1440, value: 10 },
  { key: 'throttleSeconds', min: 1, max: 60, value: 10 },
]

const policies = ref([])
const use = ref([])
const settings = ref({ protectedTags: [], protectForwarded: false, budgetPercent: 2, budgetPoints: 5 })
const errorText = ref('')
const formError = ref('')
const busy = ref(false)
const saved = ref(false)
const dialog = ref(false)
const deleting = ref(null)
const newForm = () => ({
  name: '', order: 10, enabled: true, mode: 'observe', shelve: true, type: '', connections: [],
  match: { group1: [], tags: [], priorityMin: 0 },
  limits: Object.fromEntries(LIMITS.map((f) => [f.key, f.value])),
})
const form = ref(newForm())

const modeName = (m) => t('suppression.policies.modes.' + m)
const typeItems = computed(() => [
  { title: t('admin.common.all'), value: '' },
  { title: t('suppression.policies.digital'), value: 'digital' },
  { title: t('suppression.policies.analog'), value: 'analog' },
])

function matchText(m = {}) {
  const parts = []
  if (m.group1?.length) parts.push(m.group1.join(', '))
  if (m.tags?.length) parts.push(m.tags.join(', '))
  if (m.types?.length === 1) parts.push(t('suppression.policies.' + m.types[0]))
  if (m.connections?.length) parts.push(t('suppression.policies.connections') + ' ' + m.connections.join(', '))
  if (m.priorityMin > 0) parts.push(t('suppression.policies.priorityMin') + ' ' + m.priorityMin)
  return parts.join(' · ') || t('suppression.policies.everyPoint')
}
// e.g. "Throttled: 3 (observed only) · Reported: 1"
function useText(policy) {
  return (
    use.value
      .filter((u) => u.policy === policy)
      .map((u) => t('suppression.actions.' + u.action) + ': ' + u.points +
        (u.observed ? ' (' + t('suppression.observedOnly') + ')' : ''))
      .join(' · ') || '—'
  )
}

async function run(action, onError) {
  busy.value = true
  try {
    await action()
    onError.value = ''
    return true
  } catch (err) {
    onError.value = err.message
    return false
  } finally {
    busy.value = false
  }
}

async function load(withSettings = false) {
  await run(async () => {
    const r = await call('listAlarmPolicies')
    policies.value = r.policies
    use.value = r.use
    if (withSettings) settings.value = r.settings // keeps what is being edited
    emit('service', r.service)
  }, errorText)
}

function edit(p) {
  const f = newForm()
  if (p) {
    Object.assign(f, { _id: p._id, name: p.name, order: p.order, enabled: p.enabled, mode: p.mode,
      shelve: p.maxLevel !== 1, type: p.match?.types?.length === 1 ? p.match.types[0] : '',
      connections: (p.match?.connections || []).map(String) })
    f.match = { group1: [...(p.match?.group1 || [])], tags: [...(p.match?.tags || [])], priorityMin: p.match?.priorityMin || 0 }
    for (const l of LIMITS)
      f.limits[l.key] = (l.key === 'throttleSeconds' ? p.throttleSeconds : p.chatter?.[l.key]) ?? l.value
  }
  form.value = f
  formError.value = ''
  dialog.value = true
}

async function savePolicy() {
  const f = form.value
  const { throttleSeconds, ...chatter } = f.limits
  const ok = await run(
    () => call('saveAlarmPolicy', {
      ...(f._id ? { _id: f._id } : {}),
      name: f.name, order: f.order, enabled: f.enabled, mode: f.mode, maxLevel: f.shelve ? 2 : 1,
      match: { ...f.match, types: f.type ? [f.type] : [], connections: f.connections.map(Number) },
      chatter, throttleSeconds,
    }),
    formError
  )
  if (!ok) return
  dialog.value = false
  load()
}

async function removePolicy() {
  await run(() => call('deleteAlarmPolicy', { _id: deleting.value._id }), errorText)
  deleting.value = null
  load()
}

async function saveSettings() {
  saved.value = await run(() => call('saveAlarmPolicySettings', settings.value), errorText)
  setTimeout(() => { saved.value = false }, 3000)
}

onMounted(() => load(true))
defineExpose({ load: () => load() })
</script>

<style scoped>
.pol-field {
  flex: 0 1 180px;
  min-width: 150px;
}
.pol-budget {
  flex: 0 1 300px;
}
.pol-wide {
  flex: 1 1 240px;
}
</style>
