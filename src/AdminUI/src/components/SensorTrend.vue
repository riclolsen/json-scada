<template>
  <div class="trend">
    <svg ref="svg" :viewBox="`0 0 ${W} ${H}`" role="img" :aria-label="label" @mousemove="move" @mouseleave="at = null">
      <g v-for="y in ticks" :key="y">
        <line :x1="L" :x2="W - R" :y1="py(y)" :y2="py(y)" class="trend-grid" />
        <text :x="L - 6" :y="py(y) + 4" text-anchor="end">{{ number(y) }}</text>
      </g>
      <text :x="L" :y="H - 4">{{ day(x0) }}</text>
      <text :x="W - R" :y="H - 4" text-anchor="end">{{ day(x1) }}</text>
      <template v-if="bars">
        <rect v-for="r in rows" :key="r[0]" :x="px(r[0]) + 1" :width="Math.max(1, px(r[0] + DAY) - px(r[0]) - 2)"
          :y="py(r[1])" :height="py(0) - py(r[1])" rx="2" class="trend-bar" />
      </template>
      <path v-else :d="path" class="trend-line" />
      <g v-if="usual">
        <line :x1="L" :x2="W - R" :y1="py(usual)" :y2="py(usual)" class="trend-usual" />
        <text :x="L + 4" :y="py(usual) - 4">{{ $t('sensorHealth.usual') }}</text>
      </g>
      <g v-if="begin > x0">
        <line :x1="px(begin)" :x2="px(begin)" :y1="T" :y2="H - B" class="trend-since" />
        <text :x="px(begin) - 4" :y="T + 10" text-anchor="end">{{ $t('sensorHealth.since') }}</text>
      </g>
      <line v-if="at" :x1="mid(at)" :x2="mid(at)" :y1="T" :y2="H - B" class="trend-cross" />
      <circle v-if="at && !bars" :cx="px(at[0])" :cy="py(at[1])" r="4" class="trend-dot" />
    </svg>
    <div class="trend-tip text-body-small">
      <template v-if="at">{{ bars || daily ? day(at[0]) : new Date(at[0]).toLocaleString() }}: <b>{{ number(at[1]) }}</b> {{ unit }}</template>
    </div>
  </div>
</template>

<script setup>
// Statistics behind a sensor finding: one value an hour (line) or a day (bars, or
// a line with daily).
import { computed, ref } from 'vue'

const props = defineProps({
  rows: { type: Array, required: true }, // [ms, value], by time
  bars: { type: Boolean, default: false },
  daily: { type: Boolean, default: false },
  usual: { type: Number, default: 0 },
  since: { type: [String, Number], default: '' },
  unit: { type: String, default: '' },
  label: { type: String, default: '' },
})
const [W, H, L, R, T, B] = [640, 200, 56, 8, 8, 20]
const DAY = 24 * 3600 * 1000
const GAP = 6 * 3600 * 1000 // no line over hours without values, or over days

const svg = ref(null)
const at = ref(null)
const begin = computed(() => new Date(props.since).getTime())
const x0 = computed(() => props.rows[0][0])
const x1 = computed(() => props.rows.at(-1)[0] + (props.bars ? DAY : 0))
const y1 = computed(() => props.rows.reduce((m, r) => Math.max(m, r[1]), props.usual))
const y0 = computed(() => props.rows.reduce((m, r) => Math.min(m, r[1]), Math.min(0, props.usual)))
const px = (x) => L + ((x - x0.value) / (x1.value - x0.value || 1)) * (W - L - R)
const py = (y) => T + (1 - (y - y0.value) / (y1.value - y0.value || 1)) * (H - T - B)
const mid = (r) => px(r[0] + (props.bars ? DAY / 2 : 0))

const ticks = computed(() => {
  const span = y1.value - y0.value || 1
  const mag = 10 ** Math.floor(Math.log10(span / 3))
  const step = [1, 2, 5, 10].map((k) => k * mag).find((s) => span / s <= 4) || mag * 10
  const out = []
  for (let k = Math.ceil(y0.value / step); k * step <= y1.value; k++) out.push(k * step)
  return out
})
const path = computed(() =>
  props.rows
    .map((r, i) => (i && r[0] - props.rows[i - 1][0] <= (props.daily ? 3 * DAY : GAP) ? 'L' : 'M') + px(r[0]).toFixed(1) + ' ' + py(r[1]).toFixed(1))
    .join('')
)
const number = (v) => (v || 0).toLocaleString(undefined, { maximumSignificantDigits: 3 })
// the days are those of UTC
const day = (v) => new Date(v).toLocaleDateString(undefined, props.bars || props.daily ? { timeZone: 'UTC' } : {})

function move(e) {
  const box = svg.value.getBoundingClientRect()
  const x = ((e.clientX - box.left) / box.width) * W
  at.value = props.rows.reduce((a, r) => (Math.abs(mid(r) - x) < Math.abs(mid(a) - x) ? r : a), props.rows[0])
}
</script>

<style scoped>
.trend svg {
  width: 100%;
  display: block;
  direction: ltr;
}
.trend text {
  font-size: 11px;
  fill: rgba(var(--v-theme-on-surface), 0.7);
  paint-order: stroke;
  stroke: rgb(var(--v-theme-surface));
  stroke-width: 3;
}
.trend-grid {
  stroke: rgba(var(--v-theme-on-surface), 0.12);
}
.trend-line {
  fill: none;
  stroke: rgb(var(--v-theme-primary));
  stroke-width: 2;
  stroke-linejoin: round;
}
.trend-bar,
.trend-dot {
  fill: rgb(var(--v-theme-primary));
}
.trend-dot {
  stroke: rgb(var(--v-theme-surface));
  stroke-width: 2;
}
.trend-usual,
.trend-since {
  stroke: rgba(var(--v-theme-on-surface), 0.6);
  stroke-dasharray: 4 3;
}
.trend-cross {
  stroke: rgba(var(--v-theme-on-surface), 0.4);
}
.trend-tip {
  min-height: 20px;
}
</style>
