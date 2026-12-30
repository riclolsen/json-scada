<template>
  <header>
    <div class="identity">
      <div>
        <div class="tag">
          <span v-if="commandTag" class="key">
            <v-icon icon="mdi-flash-outline" size="16" /> {{ $t('tabularViewer.cmd.title') }}
          </span>
          <button type="button" class="key copy" :title="$t('tabularViewer.copy')"
            @click="copy(displayKey)">#{{ displayKey }}</button>
          <h2 class="text-title-medium ma-0 font-weight-bold">
            <button type="button" class="copy" :title="$t('tabularViewer.copy')"
              @click="copy(displayTag)">{{ displayTag }}</button>
          </h2>
        </div>
        <div v-if="commandTag || location" class="location text-body-small">
          <template v-if="commandTag">
            <button type="button" class="copy" :title="$t('tabularViewer.copy')"
              @click="copy(point.tag)">{{ point.tag }}</button>{{ location ? ' · ' : '' }}
          </template>
          {{ location }}
        </div>
      </div>
      <v-btn icon="mdi-close" variant="text" size="small" :aria-label="$t('common.close')"
        :title="withKey($t('common.close'), 'Esc')" @click="$emit('close')" />
    </div>

    <dl class="reading">
      <div>
        <dt>{{ $t(commandTag ? 'tabularViewer.cmd.currentState' : 'tabularViewer.dlg.value') }}</dt>
        <dd class="value">{{ point.valueStr ?? '—' }}</dd>
      </div>
      <div v-if="range">
        <dt>{{ $t('tabularViewer.dlg.alarmRange') }}</dt>
        <dd class="text-error">{{ range }}</dd>
      </div>
      <div>
        <dt>{{ $t('tabularViewer.dlg.quality') }}</dt>
        <dd class="quality">
          <v-icon :icon="alert ? 'mdi-alert-outline' : 'mdi-information-outline'"
            :color="alert ? 'error' : undefined" size="17" />
          <span>{{ quality }}</span>
        </dd>
      </div>
    </dl>
    <v-snackbar v-model="notice.show" location="top" :timeout="1600"
      :color="notice.ok ? undefined : 'error'">
      {{ notice.ok ? $t('admin.common.copied') : $t('tabularViewer.copy') + ' — ' + $t('common.error') }}
    </v-snackbar>
  </header>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { copyText } from '../lib/adminList'
import { alarmRangeLabel } from '../lib/opcClient'
import { Flags } from '../lib/opcCodes'
import { decodeQuality, withKey } from '../lib/viewerHelpers'

const props = defineProps({
  point: { type: Object, required: true },
  commandTag: String,
  commandKey: [Number, String],
})
defineEmits(['close'])
const { t } = useI18n()
const displayKey = computed(() => props.commandKey ?? props.point.key)
const displayTag = computed(() => props.commandTag || props.point.tag)
const notice = ref({ show: false, ok: false })

async function copy(value) {
  const text = String(value)
  const ok = navigator.clipboard?.writeText ? await copyText(text) : copyOnHttp(text)
  notice.value = { show: true, ok }
}

// Plain HTTP installations may lack the Clipboard API. Supply only the requested
// text to the browser's copy event without changing selection or dialog focus.
function copyOnHttp(text) {
  function onCopy(event) {
    event.clipboardData.setData('text/plain', text)
    event.preventDefault()
  }
  document.addEventListener('copy', onCopy)
  try {
    return document.execCommand('copy')
  } catch {
    return false
  } finally {
    document.removeEventListener('copy', onCopy)
  }
}

const location = computed(() => {
  const { station, descr } = props.point
  return [station, descr.replace(/^\s*\|\s*|\s*\|\s*$/g, '')]
    .filter(Boolean).join(' · ')
})
const range = computed(() => alarmRangeLabel(props.point.alarmRange))
const alert = computed(() => props.point.flags & (Flags.FAILED | Flags.ALARMED | Flags.ABNORMAL | Flags.FROZEN))
const quality = computed(() => decodeQuality(props.point.flags, {
  failed: t('tabularViewer.quality.failed'),
  substituted: t('tabularViewer.quality.substituted'),
  calculated: t('tabularViewer.quality.calculated'),
  manual: t('tabularViewer.quality.manual'),
  neverUpdated: t('tabularViewer.quality.neverUpdated'),
  alarmed: t('tabularViewer.quality.alarmed'),
  inhibited: t('tabularViewer.quality.inhibited'),
  persistent: t('tabularViewer.quality.persistent'),
  frozen: t('tabularViewer.quality.frozen'),
  normal: t('tabularViewer.quality.normal'),
}).trim().replaceAll('_', ' '))
</script>

<style scoped>
.identity, .tag, .quality {
  display: flex;
  align-items: center;
  gap: 6px;
}
.identity {
  justify-content: space-between;
  align-items: flex-start;
  margin-bottom: 10px;
}
.tag {
  flex-wrap: wrap;
  gap: 2px 10px;
  min-height: 36px;
}
.copy {
  color: inherit;
  font: inherit;
  text-align: start;
  overflow-wrap: anywhere;
  cursor: pointer;
}
.copy:hover, .copy:focus-visible {
  text-decoration: underline;
  text-underline-offset: 3px;
}
.key {
  padding: 2px 6px;
  background: rgba(var(--v-theme-on-surface), .07);
  border-radius: 5px;
  font-size: 0.8rem;
  font-weight: 600;
}
.location, dt {
  color: var(--ui-muted);
  margin-top: 2px;
}
.reading {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 12px;
  margin: 0;
  padding: 8px 14px 12px;
  border-radius: 10px;
  background: rgba(var(--v-theme-on-surface), .055);
}
.reading > div {
  flex: 1 1 7rem;
}
.reading > div:not(:first-child, :last-child) {
  flex: 0 1 auto;
}
dt {
  font-size: .8rem;
}
dd {
  margin: 0;
  font-weight: 600;
  font-size: .875rem;
  line-height: 1.3;
  min-height: 1.75rem;
  display: flex;
  align-items: center;
}
.value {
  font-size: 1.3rem;
  font-variant-numeric: tabular-nums;
}
</style>
