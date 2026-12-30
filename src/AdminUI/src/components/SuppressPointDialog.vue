<template>
  <v-dialog v-model="open" max-width="460" opacity="0.16">
    <v-card>
      <v-card-title class="text-body-large">{{ $t('suppression.suppressPoint') }}</v-card-title>
      <v-card-subtitle>{{ tag }}</v-card-subtitle>
      <v-card-text>
        <v-radio-group v-model="level" density="compact" hide-details class="mb-3">
          <v-radio :value="2" :disabled="!canSuppress(2)">
            <template #label>
              <span><b>{{ $t('suppression.shelve') }}</b> — {{ $t('suppression.shelveHint') }}</span>
            </template>
          </v-radio>
          <v-radio :value="1" :disabled="!canSuppress(1)">
            <template #label>
              <span><b>{{ $t('suppression.throttle') }}</b> — {{ $t('suppression.throttleHint') }}</span>
            </template>
          </v-radio>
          <v-radio :value="3" :disabled="!canSuppress(3)">
            <template #label>
              <span><b>{{ $t('suppression.scanOff') }}</b> — {{ $t('suppression.scanOffHint') }}</span>
            </template>
          </v-radio>
        </v-radio-group>
        <div class="text-body-small mb-1">{{ $t('suppression.duration') }}</div>
        <v-btn-toggle v-model="minutes" mandatory density="compact" color="primary" variant="outlined" class="mb-3">
          <v-btn v-for="d in durations" :key="d.minutes" :value="d.minutes" size="small">{{ d.title }}</v-btn>
        </v-btn-toggle>
        <v-text-field v-model="reason" :label="$t('suppression.reason')" maxlength="200" density="compact"
          variant="outlined" hide-details autofocus @keydown.enter="save"></v-text-field>
        <v-alert v-if="protection" type="warning" variant="tonal" density="compact" class="mt-3">
          {{ $t('suppression.protectedAsk', { why: protection }) }}
        </v-alert>
        <v-alert v-if="errorText" type="error" variant="tonal" density="compact" class="mt-3">{{ errorText }}</v-alert>
      </v-card-text>
      <v-card-actions>
        <v-spacer></v-spacer>
        <v-btn :color="protection ? 'warning' : 'primary'" variant="tonal" :loading="saving"
          :disabled="!reason.trim() || !canSuppress(level)" @click="save">
          {{ protection ? $t('common.confirm') : $t(ACTIONS[level]) }}
        </v-btn>
        <v-btn variant="text" @click="open = false">{{ $t('common.cancel') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup>
// Shelves or throttles a point, or stops its scan, for some time, with a reason. Also changes the
// end and the reason of a point already suppressed.
import { computed, ref, watch } from 'vue'
import { call, canSuppress } from '../lib/suppression'

const props = defineProps({
  modelValue: Boolean,
  pointKey: { type: Number, default: 0 },
  tag: { type: String, default: '' },
  initialLevel: { type: Number, default: 2 },
  initialReason: { type: String, default: '' },
})
const emit = defineEmits(['update:modelValue', 'saved'])

const ACTIONS = { 1: 'suppression.throttle', 2: 'suppression.shelve', 3: 'suppression.scanOff' }
const DURATIONS = [
  { minutes: 15, title: '15 min' },
  { minutes: 60, title: '1 h' },
  { minutes: 480, title: '8 h' },
  { minutes: 1440, title: '24 h' },
]
const LONG_DURATIONS = [
  { minutes: 480, title: '8 h' },
  { minutes: 1440, title: '24 h' },
  { minutes: 10080, title: '7 d' },
  { minutes: 43200, title: '30 d' },
  { minutes: 129600, title: '90 d' },
]
const open = computed({ get: () => props.modelValue, set: (v) => emit('update:modelValue', v) })
const level = ref(2)
const minutes = ref(60)
const durations = computed(() => (level.value === 3 ? LONG_DURATIONS : DURATIONS))
const reason = ref('')
const protection = ref('')
const errorText = ref('')
const saving = ref(false)

watch(
  () => [props.modelValue, props.pointKey],
  () => {
    if (!props.modelValue) return
    level.value = [props.initialLevel, 2, 1].find(canSuppress) ?? 2
    minutes.value = level.value === 3 ? 1440 : 60
    reason.value = props.initialReason
    protection.value = errorText.value = ''
  },
  { immediate: true }
)

watch(durations, (list) => {
  if (!list.some((d) => d.minutes === minutes.value)) minutes.value = level.value === 3 ? 1440 : 60
})

async function save() {
  if (saving.value || !reason.value.trim() || !canSuppress(level.value)) return
  saving.value = true
  errorText.value = ''
  try {
    const r = await call('suppressPoint', {
      pointKey: props.pointKey,
      level: level.value,
      minutes: minutes.value,
      reason: reason.value.trim(),
      confirmed: protection.value !== '',
    })
    if (r.confirm) {
      protection.value = r.confirm // asks once more
      return
    }
    emit('saved', props.pointKey)
    open.value = false
  } catch (err) {
    errorText.value = err.message
  } finally {
    saving.value = false
  }
}
</script>
