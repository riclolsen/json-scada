<template>
  <!-- The same landscape is cropped to a panorama on the welcome page. -->
  <svg v-once class="landscape" aria-hidden="true"
    :viewBox="panorama ? '0 200 1240 565' : '0 0 1600 960'"
    :preserveAspectRatio="panorama ? 'xMinYMid meet' : 'xMinYMid slice'">
    <defs>
      <linearGradient id="sky" x2="0" y2="1">
        <stop stop-color="#08162c" />
        <stop offset=".31" stop-color="#194667" />
        <stop offset=".51" stop-color="#5398a7" />
        <stop offset=".66" stop-color="#ffbf84" />
        <stop offset="1" stop-color="#233754" />
      </linearGradient>
      <radialGradient id="dusk">
        <stop stop-color="#fff0ad" />
        <stop offset=".2" stop-color="#ffad70" />
        <stop offset=".48" stop-color="#fc9781" stop-opacity=".58" />
        <stop offset="1" stop-color="#b86487" stop-opacity="0" />
      </radialGradient>
      <linearGradient id="shade">
        <stop stop-color="#061322" stop-opacity="0" />
        <stop offset="1" stop-color="#061322" stop-opacity=".86" />
      </linearGradient>
      <linearGradient id="mist" x2="0" y2="1">
        <stop stop-color="#4795a7" stop-opacity="0" />
        <stop offset="1" stop-color="#4795a7" stop-opacity=".54" />
      </linearGradient>
      <g id="pylon" fill="none" stroke="currentColor" stroke-linejoin="round">
        <path stroke-width="4" d="M-55 490 -15 268 -10 121 -24 23 0 0 24 23 10 121 15 268 55 490
          M-40 490 -12 305H12L40 490M-23 23H23M-13 100H13M-12 169H12M-14 226H14M-16 268H16"/>
        <path stroke-width="2.2" d="M-22 24 16 69 -11 100 11 137 -12 169 14 226 -15 268 21 305 -28 352 37 403 -52 475
          M22 24 -16 69 11 100 -11 137 12 169 -14 226 15 268 -21 305 28 352 -37 403 52 475
          M-28 352H28M-37 403H37M-49 464H49M-14 198H14M-16 247H16M-15 70H15"/>
        <g v-for="(width, index) in [84, 105, 90]" :key="width" :transform="'translate(0 ' + (66 + index * 77) + ')'">
          <path stroke-width="3" :d="'M-' + width + ' 0H' + width + 'L14 -24H-14Z'"/>
          <path stroke-width="2" d="M-69 -1 -53 -11 -40 0 -28 -18 -13 0 13 -23 28 0 40 -15 53 0 66 -7"/>
          <g v-for="x in [-width, width]" :key="x" :transform="'translate(' + x + ' 0)'">
            <path stroke-width="3" d="M0 0V33"/>
            <path stroke-width="7" stroke-dasharray="2 2" d="M0 3V29"/>
          </g>
        </g>
        <circle cy="1" r="3.5" fill="#ff8a69" stroke="none"/>
      </g>
    </defs>
    <rect width="1600" height="960" fill="url(#sky)"/>
    <path :d="stars" stroke="#cdf4ff" opacity=".54" stroke-width="1.6" stroke-linecap="round"/>
    <ellipse cx="602" cy="611" rx="674" ry="360" fill="url(#dusk)"/>
    <circle cx="602" cy="577" r="76" fill="#fff1c2"/>
    <path fill="#fee4af" opacity=".52" d="M258 546l119-5 36-7 65 3 52 5 168 3zm202 35 61-6 57 2 22 3zm147-19 83-6 63-2 18-5 133 8zM0 451l85 5 120 16L0 478z"/>
    <path v-for="ridge in ridges" :key="ridge.fill" v-bind="ridge"/>
    <path :d="town" stroke="#ffc784" stroke-width="2.6" stroke-linecap="round"/>
    <path :d="hills" fill="#12334a"/>
    <path :d="hills" fill="url(#mist)"/>
    <g v-for="(tower,i) in towers" :key="tower.x" :color="tower.ink">
      <path :d="cables[i]" stroke="currentColor" fill="none" :stroke-width="tower.scale * 1.55"/>
      <use href="#pylon" :transform="'translate(' + tower.x + ' ' + tower.y + ') scale(' + tower.scale + ')'"/>
    </g>
    <path :d="forest" fill="#0a1b2e"/>
    <path :d="foreground" fill="#071324"/>
    <rect x="660" width="940" height="960" fill="url(#shade)"/>
  </svg>
</template>

<script setup>
defineProps({ panorama: Boolean })
</script>

<script>
// Deterministic paths keep the tree count independent of the viewport size.
let seed = 23
function random() {
  seed = (seed * 16807) % 2147483647
  return seed / 2147483647
}
function dots(count, x, y, width, height) {
  return Array.from({ length: count }, () =>
    'M' + Math.round(x + random() * width) + ' ' + Math.round(y + random() * height) + 'h1'
  ).join('')
}
const stars = dots(148, 0, 0, 1600, 340)
const town = Array.from({ length: 23 }, () =>
  dots(12, random() * 1220, 679 + random() * 44, 48, 9)
).join('')

function ridge(heights, treeHeight = 0) {
  let path = 'M0 970'
  for (let x = 0; x < 1600; x += 4) {
    const i = Math.floor(x / 100)
    const h = heights[i] + (heights[i + 1] - heights[i]) * (x % 100) / 100
    const y = Math.round(h + 4 * Math.sin(x / 12) + 2 * Math.sin(x / 5) + 5 * random())
    path += 'L' + x + ' ' + y
    if (treeHeight) {
      const tip = y - Math.round(random() ** 3 * treeHeight)
      path += 'L' + (x + 2) + ' ' + tip + 'L' + (x + 5) + ' ' + y
    }
  }
  return path + 'L1600 970Z'
}
const ridges = [
  { fill: '#986e7e', d: ridge([512,540,563,555,581,607,590,619,580,552,556,510,573,610,594,532,496]) },
  { fill: '#645a78', d: ridge([503,538,589,602,628,616,641,636,618,623,589,569,586,646,610,604,553]) },
  { fill: '#394d6b', d: ridge([561,595,626,615,639,645,666,653,665,622,613,607,633,638,620,597,571]) },
  { fill: '#24425e', d: ridge([588,649,659,677,649,675,685,671,663,656,631,639,662,681,656,642,626], 8) },
]
const hills = ridge([641,684,717,744,748,731,731,716,711,706,669,655,704,738,729,667,653], 12)
const forest = ridge([655,680,730,743,772,790,806,780,762,731,751,721,746,772,731,689,678], 24)
const foreground = ridge([725,767,779,831,844,854,886,857,830,799,808,774,793,811,752,741,726], 64)

const towers = [
  { x: 946, y: 571, scale: .31, ink: '#243954' },
  { x: 760, y: 503, scale: .48, ink: '#182f49' },
  { x: 317, y: 218, scale: 1.12, ink: '#081b31' },
]
const attachments = [[0, 0], ...[84, 105, 90].flatMap((w, i) =>
  [[-w, 99 + 77 * i], [w, 99 + 77 * i]])]
const cables = towers.map((tower, i) => {
  const next = towers[i - 1] || { x: 1110, y: 604, scale: .19 }
  return attachments.map(([x, y]) => {
    const start = tower.x + tower.scale * x
    const height = tower.y + tower.scale * y
    const end = next.x + next.scale * x
    const dest = next.y + next.scale * y
    const sag = (end - start) * .36
    const lead = i === 2 ? 'M-180 ' + (height - 190) + 'Q50 ' + (height + 65) + ' ' : 'M'
    return lead + start + ' ' + height + 'Q' + (start + end) / 2 + ' ' +
      ((height + dest) / 2 + sag) + ' ' + end + ' ' + dest
  }).join('')
})
</script>

<style scoped>
.landscape {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
}
</style>
