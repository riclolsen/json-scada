/*
 * SAGE Display Viewer engine — native rewrite of the core of websage.js.
 *
 * Parses SAGE/Inkscape-tagged SVG screens (inkscape:label JSON tag-objects),
 * collects referenced points, subscribes to realtime changes, and
 * animates the SVG each refresh (color/bar/rotate/opac/slider/get-text/text-map/
 * tooltips), plus point-access click wiring, zoom/pan, blink and beep status.
 *
 * Advanced legacy features (Vega charts, live trend plots on <rect>, radar,
 * camera/foreign-object, Time Machine historical replay) are recognized but
 * deferred — see the methods marked DEFERRED.
 *
 * {json:scada} - Copyright 2020-2026 - Ricardo L. Olsen
 */

import { SageUpdates } from './sageUpdates'
import { displayStream } from './displayStream'
import * as opc from '../opcClient'
import { Flags, OpcNamespaceMongodb, OpcStatusCodes, OpcValueTypes } from '../opcCodes'
import { buildColorTable, traduzCor } from './sageColors'
import { printf } from './sageFormat'
import { mdiHandPointingLeft, mdiLock } from '@mdi/js'
import { initRadarChart, drawRadar, initArcChart, drawArc } from './sageCharts'
import { PreviewOverlay } from './sagePreview'
import { PinnedAnnotationsPanel } from './sagePinned'
import { AlarmBoxPanel } from './sageAlarmBox'
import { parseJsonRef, compileJsonPath, walkJson, parseValueJson, scanScriptTagRefs, JSON_PREFIX } from './sageJson'
import { parseStrRef, compileStrSelector, applyStr, STR_PREFIX } from './sageStr'

// "security card" badge shape (port of websage.js produzEtiq) shown next to a
// point that carries an annotation or has alarms inhibited.
const SECURITY_CARD_PATH =
  'M0.413787841796875 0.5425290489196777L0.413787841796875 5.095224800109864' +
  'L7.873085021972656 11.345515670776367L12.482757568359375 6.48417896270752' +
  'L5.6939697265625 0.38820165634155274L0.4976043701171875 0.31103796005249024' +
  'L0.413787841796875 0.6196927452087402'

const MDI_BADGE_SCALE = 0.6 // 24x24 icons to about the size of the card
const BADGE_STEP = 15 // from a tag or lock badge to the substitution badge beside it

const RETNOK = '?#?'
const SVGNS = 'http://www.w3.org/2000/svg'
const INHIBITED_SHOW_MS = 3000 // gray alarms-inhibited badges: shown after load / access
const INKNS = 'http://www.inkscape.org/namespaces/inkscape'

// SMIL animation helpers exposed to screen scripts (legacy $W.Animate/RemoveAnimate)
function animateEl(obj, type, attrs) {
  if (!obj || !obj.appendChild) return
  const a = document.createElementNS(SVGNS, type || 'animate')
  if (attrs) for (const k in attrs) a.setAttributeNS(null, k, attrs[k])
  obj.appendChild(a)
  if (typeof a.beginElement === 'function') {
    try {
      a.beginElement()
    } catch (e) {
      /* ignore */
    }
  }
  return a
}
function removeAnimateEl(obj) {
  if (!obj || !obj.querySelectorAll) return
  obj.querySelectorAll('animate, animateTransform, animateMotion, animateColor').forEach((n) => n.remove())
}

// linear RGB mix (chroma.mix substitute for color interpolation anchors)
function rgbMix(a, b, t) {
  const ctx = document.createElement('canvas').getContext('2d')
  const parse = (c) => {
    ctx.fillStyle = c
    const h = ctx.fillStyle
    return [parseInt(h.slice(1, 3), 16), parseInt(h.slice(3, 5), 16), parseInt(h.slice(5, 7), 16)]
  }
  const ca = parse(a)
  const cb = parse(b)
  const tt = Math.max(0, Math.min(1, t))
  const mix = ca.map((v, i) => Math.round(v + (cb[i] - v) * tt))
  return `rgb(${mix[0]},${mix[1]},${mix[2]})`
}

export class SageEngine {
  constructor({ container, cfg, onOpenPoint, onAlarmBeep, onStatus, onScreenLink, onUpdateTime, onAlarmBox, alarmBoxHost, substitutedText }) {
    this.container = container
    this.cfg = cfg
    this.onOpenPoint = onOpenPoint || (() => {})
    this.onAlarmBeep = onAlarmBeep || (() => {})
    this.onStatus = onStatus || (() => {})
    this.onScreenLink = onScreenLink || (() => {})
    this.onUpdateTime = onUpdateTime || (() => {})
    this.onAlarmBox = onAlarmBox || (() => {}) // reports alarm-box visibility
    this.substitutedText = substitutedText || '' // tooltip of the substitution badge
    this.colorTable = buildColorTable(cfg)

    this.retryStreamAt = 0
    this.stream = null
    this.screenQueries = new Map() // recent request shapes only, never point values or DOM
    this.svgEl = null
    this.bindings = []
    this.updates = null
    this.liveBindings = []
    this.plotBindings = []
    this.annotEls = [] // elements anchoring a pinned-annotation badge
    // Gray alarms-inhibited badges show only briefly: for the whole screen after
    // it loads, and for one point after it is accessed (INHIBITED_SHOW_MS).
    this.inhibitedUntil = 0
    this.inhibitedUntilByKey = new Map()
    this.inhibitedTimers = new Set()
    this._plotsFilled = false
    this.preview = new PreviewOverlay(cfg)
    this.pinnedPanel = new PinnedAnnotationsPanel(cfg)
    this.pinnedTimer = null
    this.alarmBox = new AlarmBoxPanel(cfg, (key, ev) => this.pointClick(ev, key), alarmBoxHost)
    this.screenFilter = '' // group1 filter from #set_filter markup
    this.queryKeys = new Set()
    this.jsonKeys = new Set() // points whose valueJson is requested (subset of queryKeys)
    this.jsonRefs = new Map() // '!JSON <tag> <path>' -> parsed ref (+ last good value)
    this.jsonPaths = new Map() // $J path cache: path -> compiled segments
    this.strRefs = new Map() // '!STR <tag> <selector>' -> parsed ref (+ last good value)
    this.strSels = new Map() // $S selector cache: selector -> compiled ops
    this.valueByKey = new Map()
    this.keyByTag = new Map()
    this.zoom = {
      x: 0,
      y: 0,
      w: cfg.ScreenViewer_SVGMaxWidth,
      h: cfg.ScreenViewer_SVGMaxHeight,
    }
    this.fitZoom = null
    this.refreshTimer = null
    this.blinkTimer = null
    this.blinkOn = true
    this.blinkList = new Set()
    this.blinkOpacity = new Map()
    this.disposed = false
    this.loadSeq = 0 // bumped per loadScreen: a superseded load stops at its next await
    this.pass = 0
    this.timeMachine = false // historical-replay mode (pauses realtime polling)
    this.historySeq = 0
    this.tmTime = null
    this.highlightEl = null // animated box around the selected object

    // per-refresh script bindings (#exec_on_update / script evt exec_on_update)
    this.execOnUpdate = []
    // tooltips whose text contains inline !EVAL ... !END expressions
    this.dynTooltips = []
    this.setupScriptApi()
  }

  // Build the value/flag lookups (V/F/S/T) and the $W/WebSAGE compat object that
  // screen-authored !EVAL expressions and exec/script snippets reference (ported
  // from the legacy global WebSAGE arrays/functions).
  setupScriptApi() {
    const byKey = (k) => (typeof k === 'string' || typeof k === 'number' ? this.valueByKey.get(parseInt(k)) : undefined)
    const proxy = (pick) =>
      new Proxy(
        {},
        {
          get: (_t, k) => {
            this.updates?.read(k)
            const st = byKey(k)
            return st ? pick(st) : pick(null)
          },
        }
      )
    this._V = proxy((st) => (st ? st.value : 0))
    this._F = proxy((st) => (st ? st.flags : 0))
    this._S = proxy((st) => (st ? st.valueStr : ''))
    this._T = proxy((st) => (st ? st.alarmTime : ''))
    this._$V = (t) => this.getValue(t)
    this._$J = (t, path) => this.getJson(t, path)
    this._$S = (t, sel) => this.getStr(t, sel)
    this._scriptApi = {
      V: this._V,
      F: this._F,
      S: this._S,
      T: this._T,
      getValue: this._$V,
      getFlags: (t) => this.getFlags(t),
      getJson: this._$J,
      getStr: this._$S,
      valorTagueado: (t, o) => this.valorTagueado(t, o),
      Animate: (obj, type, attrs) => animateEl(obj, type, attrs),
      RemoveAnimate: (obj) => removeAnimateEl(obj),
    }
  }

  // Names and values in scope for screen expressions and scripts.
  scriptScope(el) {
    return {
      names: ['thisobj', 'SVGDoc', 'V', 'F', 'S', 'T', 'WebSAGE', '$W', '$V', '$J', '$S'],
      args: [
        el, this.svgEl, this._V, this._F, this._S, this._T, this._scriptApi, this._scriptApi,
        this._$V, this._$J, this._$S,
      ],
    }
  }

  // Evaluate a screen expression and return its value (for !EVAL). Returns
  // undefined on error. `el` is exposed as `thisobj`.
  evalValue(expr, el) {
    if (this.editorPreview) return this.previewScripts?.run(expr, el, true)
    try {
      const { names, args } = this.scriptScope(el)
      // eslint-disable-next-line no-new-func
      return new Function(...names, 'return (' + expr + ')')(...args)
    } catch (e) {
      return undefined
    }
  }

  // Run a screen script snippet (statements) with the compat API in scope.
  runScript(src, el) {
    if (this.editorPreview) return this.previewScripts?.run(src, el)
    try {
      const { names, args } = this.scriptScope(el)
      // eslint-disable-next-line no-new-func
      new Function(...names, src)(...args)
    } catch (e) {
      /* ignore screen-script errors */
    }
  }

  // --- valueJson access -------------------------------------------------------
  // Read a point and request its valueJson on every refresh.
  registerJsonTag(tag) {
    const s = String(tag).trim()
    if (s === '' || s.charAt(0) === '#' || s.charAt(0) === '%' || s.charAt(0) === '!') return
    this.queryKeys.add(s)
    this.jsonKeys.add(s)
  }

  // Register the points referenced by literal $J('TAG') / $V('TAG') calls in
  // screen source, so they are read from the first refresh.
  scanScriptRefs(src) {
    for (const t of scanScriptTagRefs(src, 'J')) this.registerJsonTag(t)
    for (const t of scanScriptTagRefs(src, 'V')) this.collectPoint(t)
    for (const t of scanScriptTagRefs(src, 'S')) this.collectPoint(t)
  }

  jsonRef(s) {
    let ref = this.jsonRefs.get(s)
    if (ref === undefined) {
      ref = parseJsonRef(s)
      this.jsonRefs.set(s, ref)
    }
    return ref
  }

  // Display state of a `!JSON <tag> <path>` reference (see memberState).
  // Undefined if the parent point is unknown or the reference is malformed.
  jsonState(s) {
    const ref = this.jsonRef(String(s).trim())
    if (!ref) return undefined
    const parent = this.getState(ref.tag)
    if (!parent) return undefined
    const v = parent.json === undefined ? undefined : walkJson(parent.json, ref.segs)
    return { ...this.memberState(parent, ref, v), json: v }
  }

  // Display state of a member `v` taken from a parent point's valueJson or
  // valueString: booleans behave as digitals (true = on: value 0, state bits
  // 0x02), numbers/strings as analogs (objects/arrays as their JSON text).
  // Quality, alarm, annotation and manual bits come from the parent. A missing
  // member (undefined/null) keeps the last value found (ref.last), flagged failed.
  memberState(parent, ref, v) {
    const inherited = parent.flags & ~(0x03 | 0x20)
    let found
    if (typeof v === 'boolean') found = { value: v ? 0 : 1, base: v ? 0x02 : 0x01, valueStr: String(v) }
    else if (typeof v === 'number') found = { value: v, base: 0x20, valueStr: String(v) }
    else if (typeof v === 'string') found = { value: v, base: 0x20, valueStr: v }
    else if (v !== undefined && v !== null) {
      const txt = JSON.stringify(v)
      found = { value: txt, base: 0x20, valueStr: txt }
    }
    let flags
    if (found) {
      ref.last = found
      flags = found.base | inherited
    } else {
      // never show a live last value during historical replay
      found = (!this.timeMachine && ref.last) || { value: 0, base: 0x20, valueStr: '' }
      flags = found.base | inherited | 0x80
    }
    return { ...parent, value: found.value, valueStr: found.valueStr, flags }
  }

  // --- valueString access -----------------------------------------------------
  strRef(s) {
    let ref = this.strRefs.get(s)
    if (ref === undefined) {
      ref = parseStrRef(s)
      this.strRefs.set(s, ref)
    }
    return ref
  }

  // Display state of a `!STR <tag> <selector>` reference (see memberState).
  // Undefined if the parent point is unknown or the reference is malformed.
  strState(s) {
    const ref = this.strRef(String(s).trim())
    if (!ref) return undefined
    const parent = this.getState(ref.tag)
    if (!parent) return undefined
    const v = typeof parent.valueString === 'string' ? applyStr(parent.valueString, ref.ops) : undefined
    return this.memberState(parent, ref, typeof v === 'number' && isNaN(v) ? undefined : v)
  }

  // $S(tag[, selector]) for scripts and !EVAL: a point's raw valueString, or the
  // selector result (e.g. "$.split(';')[1]"); undefined when absent. A point
  // not yet read is requested from the next refresh on.
  getStr(tag, sel) {
    if (tag === undefined || tag === null) return undefined
    const t = String(tag).trim()
    if (!this.queryKeys.has(t)) this.collectPoint(t)
    const st = this.getState(t)
    if (!st || typeof st.valueString !== 'string') return undefined
    if (sel === undefined || sel === null || String(sel).trim() === '' || String(sel).trim() === '$') return st.valueString
    const p = String(sel)
    let ops = this.strSels.get(p)
    if (ops === undefined) {
      ops = compileStrSelector(p)
      this.strSels.set(p, ops)
    }
    return ops ? applyStr(st.valueString, ops) : undefined
  }

  // $J(tag[, path]) for scripts and !EVAL: the parsed valueJson of a point (or
  // the member at `path`, e.g. '$.pumps[0].speed'); undefined when absent. A
  // point not yet read is requested from the next refresh on.
  getJson(tag, path) {
    if (tag === undefined || tag === null) return undefined
    const t = String(tag).trim()
    if (!this.jsonKeys.has(t)) this.registerJsonTag(t)
    const st = this.getState(t)
    if (!st || st.json === undefined) return undefined
    if (path === undefined || path === null || String(path).trim() === '' || String(path).trim() === '$') return st.json
    const p = String(path)
    let segs = this.jsonPaths.get(p)
    if (segs === undefined) {
      segs = compileJsonPath(p)
      this.jsonPaths.set(p, segs)
    }
    return segs ? walkJson(st.json, segs) : undefined
  }

  // Replace inline `!EVAL <expr> !END <tail>` segments in `text` with the
  // evaluated (numeric→%1.3f) result. Used by dynamic tooltips / text.
  evalInline(text, el) {
    let out = String(text)
    let guard = 0
    while (out.indexOf('!EVAL') !== -1 && guard++ < 32) {
      const pini = out.indexOf('!EVAL')
      const pend = out.indexOf('!END', pini + 1)
      const exprEnd = pend === -1 ? out.length : pend
      const expr = out.substring(pini + 5, exprEnd)
      let val = this.evalValue(expr, el)
      const n = Number(val)
      if (val !== undefined && val !== null && isFinite(n)) val = printf('%1.3f', n)
      const tail = pend === -1 ? '' : out.substring(pend + 4)
      out = out.substring(0, pini) + (val == null ? '' : val) + tail
    }
    return out
  }

  // --- screen load -----------------------------------------------------------
  async loadScreen(svgUrl, opts = {}) {
    const seq = ++this.loadSeq
    // disposed or a newer loadScreen started while this one awaited
    const stale = () => this.disposed || seq !== this.loadSeq
    this.stop()
    this.bindings = []
    this.updates = null
    this.liveBindings = []
    this.plotBindings = []
    this.annotEls = []
    this.execOnUpdate = []
    this.dynTooltips = []
    this._plotsFilled = false
    this.preview.hide()
    this.pinnedPanel.hide()
    this.alarmBox.hide()
    this.onAlarmBox(false)
    this.clearHighlight()
    this.screenFilter = ''
    this.queryKeys.clear()
    this.jsonKeys.clear()
    this.jsonRefs.clear()
    this.strRefs.clear()
    // Reset to pass 0 so this screen's first refresh does a FULL read (askInfo):
    // group1/group2(bay)/descr/stateText/limits only come back on the full read.
    // Without this, switching screens (engine reused) left pass>0, so new points
    // got value-only reads and labels like BAY#/DCR# stayed blank until a reload.
    this.pass = 0
    this.valueByKey.clear()
    this.keyByTag.clear()
    this.editorPreview = !!opts.previewSvg
    // On revisits overlap a fresh full read with fetching and parsing the SVG.
    // A superseded load may never await the speculative request.
    const previous = !this.editorPreview && !this.timeMachine && Date.now() < this.retryStreamAt && this.screenQueries.get(svgUrl)
    const started = performance.now()
    const pending = previous && this.readDisplay(previous.keys, true, previous.jsonKeys)
    if (pending) pending.catch(() => {})

    let text
    if (!this.editorPreview) {
      if (opts.svgText) {
        text = await opts.svgText
        if (stale()) return
      }
      if (text == null) {
        const resp = await fetch(svgUrl)
        if (stale()) return
        text = await resp.text()
        if (stale()) return
      }
    }
    // Measure the viewport before insertion to avoid laying out the whole
    // authored SVG only to invalidate it immediately with the fitted viewBox.
    const width = this.container.clientWidth
    const height = this.container.clientHeight
    if (this.editorPreview) {
      // The guest VM has no access to browser globals or command transport.
      const { createPreviewScripts } = await import('./previewScripts')
      if (stale()) return
      const scripts = await createPreviewScripts(this)
      if (stale()) {
        scripts.dispose()
        return
      }
      this.previewScripts = scripts
      const svg = document.importNode(opts.previewSvg, true)
      svg.querySelectorAll('script,foreignObject,animate,animateMotion,animateTransform,set').forEach(el => el.remove())
      for (const el of [svg, ...svg.querySelectorAll('*')]) {
        for (const attr of [...el.attributes]) {
          if (/^on/i.test(attr.localName) || (el.localName === 'a' && attr.localName === 'href')) {
            el.removeAttributeNode(attr)
          }
        }
      }
      this.container.replaceChildren(svg)
    } else {
      // Keep the preview measurable, but block clicks and keyboard focus
      // until the first refresh has applied the screen's bindings.
      this.container.inert = true
      this.container.innerHTML = text
    }
    this.svgEl = this.container.querySelector('svg')
    if (!this.svgEl) {
      this.container.inert = false
      throw new Error('No <svg> root in ' + svgUrl)
    }

    // initial viewBox from authored size (read BEFORE overriding width/height)
    this.computeInitialZoom(opts, width, height)
    this.svgEl.setAttribute('width', '100%')
    this.svgEl.setAttribute('height', '100%')
    this.applyViewBox()
    this.setBackground(this.cfg.VisorTelas_BackgroundSVG || this.cfg.ScreenViewer_Background)

    // expose ShowHideTranslate for screen scripts (e.g. the section "eye" toggles),
    // scoped to this engine's SVG.
    window.ShowHideTranslate = (idorobj, xd, yd) => this.showHideTranslate(idorobj, xd, yd)

    if (this.editorPreview) {
      for (const script of opts.previewSvg.querySelectorAll('script')) {
        if (script.hasAttribute('href') || script.hasAttributeNS('http://www.w3.org/1999/xlink', 'href')) continue
        this.scanScriptRefs(script.textContent)
        this.runScript(script.textContent, this.svgEl)
      }
    } else await this.runEmbeddedScripts()
    if (stale()) return
    try {
      this.parse()
      if (!this.editorPreview) {
        this.screenQueries.delete(svgUrl)
        if (this.queryKeys.size) {
          this.screenQueries.set(svgUrl, { keys: [...this.queryKeys], jsonKeys: new Set(this.jsonKeys) })
          if (this.screenQueries.size > 8) this.screenQueries.delete(this.screenQueries.keys().next().value)
        }
      }
      // A slow SVG download must not show data older than a polling interval.
      const fresh = pending && performance.now() - started < this.cfg.ScreenViewer_RefreshTime * 1000
      await this.refresh(fresh ? previous : null, pending)
    } finally {
      // A failed read still leaves the screen usable while polling retries.
      if (!stale()) this.container.inert = false
    }
    if (stale()) return
    this.startPinnedAnnotations()
  }

  // --- pinned documental annotations (#PIN notes) ----------------------------
  // If the screen declared a group1 filter via #set_filter, periodically fetch
  // that group1's points and list those whose `notes` contain "#PIN".
  startPinnedAnnotations() {
    clearInterval(this.pinnedTimer)
    this.pinnedTimer = null
    this.pinnedPanel.hide()
    if (!this.screenFilter) return
    this.refreshPinnedAnnotations()
    const sec = this.cfg.ScreenViewer_PinnedAnnotationsRefresh || 9.5
    this.pinnedTimer = setInterval(() => this.refreshPinnedAnnotations(), sec * 1000)
  }

  async refreshPinnedAnnotations() {
    if (this.disposed || !this.screenFilter) return
    try {
      const pts = await opc.readFiltered({ station: this.screenFilter }, this.cfg)
      const items = []
      for (const p of pts) {
        if (typeof p.notes === 'string' && p.notes.indexOf('#PIN') !== -1) {
          let d = p.descr || ''
          if (p.bay && d.indexOf(p.bay + ' | ') === 0) d = d.substring((p.bay + ' | ').length)
          items.push({
            sub: p.station || '',
            bay: p.bay || '',
            descr: d,
            note: p.notes.replace(/#PIN/g, '').trim(),
          })
        }
      }
      this.pinnedPanel.render(items)
    } catch (e) {
      /* keep the last rendered list */
    }
  }

  // Toggle display (and optional translate) of an element by id — port of the
  // legacy global ShowHideTranslate(), scoped to this engine's SVG.
  showHideTranslate(idorobj, xd = 0, yd = 0) {
    if (!this.svgEl) return
    const obj = typeof idorobj === 'object' ? idorobj : this.svgEl.getElementById(idorobj)
    if (!obj) return
    obj.style.display = obj.style.display === 'none' ? 'block' : 'none'
    if (obj._inittransform === undefined) obj._inittransform = obj.getAttributeNS(null, 'transform') || ''
    if (parseFloat(xd) !== 0 || parseFloat(yd) !== 0) {
      obj.setAttributeNS(null, 'transform', obj._inittransform + ' translate(' + parseFloat(xd) + ' ' + parseFloat(yd) + ')')
    }
  }

  // Determine the initial viewBox: explicit opts.zoom, else the SVG's authored
  // viewBox or width/height, else the configured max canvas. Caches it as fitZoom
  // so the "center/fit" control returns here.
  computeInitialZoom(opts, width, height) {
    let x = 0
    let y = 0
    let w = 0
    let h = 0
    const vb = this.svgEl.getAttribute('viewBox')
    if (vb) {
      const p = vb.split(/[ ,]+/).map(parseFloat)
      if (p.length === 4 && p[2] > 0) {
        x = p[0]
        y = p[1]
        w = p[2]
        h = p[3]
      }
    }
    if (!w) {
      const pw = parseFloat(this.svgEl.getAttribute('width'))
      const ph = parseFloat(this.svgEl.getAttribute('height'))
      if (pw > 0 && ph > 0) {
        w = pw
        h = ph
      }
    }
    if (!w) {
      w = this.cfg.ScreenViewer_SVGMaxWidth
      h = this.cfg.ScreenViewer_SVGMaxHeight
    }
    // Fit to width for readability (matches the legacy viewer): make the viewBox
    // aspect match the container so content fills the width; taller content is
    // pannable downward. Falls back to the authored box if the container is unsized.
    if (!this.editorPreview && width > 0 && height > 0) {
      h = w * (height / width)
    }
    this.fitZoom = { x, y, w, h }
    this.zoom = opts && opts.zoom ? { ...opts.zoom } : { ...this.fitZoom }
  }

  // Execute scripts embedded in the SVG (authored, trusted content). Guarded.
  async runEmbeddedScripts() {
    const scripts = this.svgEl.getElementsByTagName('script')
    let code = ''
    let skippedExternal = 0
    for (let i = 0; i < scripts.length; i++) {
      const href =
        scripts[i].getAttributeNS('http://www.w3.org/1999/xlink', 'href') ||
        scripts[i].getAttribute('href')
      // Do NOT load external <script href=...> libraries: unlike the standalone
      // legacy display.html (which owns the whole page), here the viewer runs
      // inside the AdminUI SPA. Some screens embed full standalone-SVG GUI
      // frameworks (e.g. pergola.js) that seize document.documentElement and
      // collapse the host app to 0x0. Only run the screen's own inline scripts.
      if (href) {
        skippedExternal++
        continue
      }
      try {
        code += scripts[i].textContent + '\n'
      } catch (e) {
        /* ignore individual script errors */
      }
    }
    if (skippedExternal > 0)
      this.onStatus(`Skipped ${skippedExternal} external screen script(s)`)
    if (code.trim() !== '') {
      this.scanScriptRefs(code)
      try {
        // eslint-disable-next-line no-new-func
        new Function('SVGDoc', code)(this.svgEl)
      } catch (e) {
        this.onStatus('Screen script error: ' + e.message)
      }
    }
  }

  // --- tag parsing -----------------------------------------------------------
  parse() {
    const all = this.svgEl.querySelectorAll('[inkscape\\:label], [*|label]')
    all.forEach((el) => this.parseElement(el))
  }

  getLabel(el) {
    return (
      el.getAttributeNS(INKNS, 'label') ||
      el.getAttribute('inkscape:label') ||
      null
    )
  }

  // Resolve a clone tag like "%n" or "!SLIM%n" against the nearest ancestor
  // group's clone map (["%n=26549", ...]). Returns the tag unchanged if no match.
  resolveCloneTag(el, tag) {
    if (tag == null) return tag
    let s = String(tag)
    if (s.indexOf('%') < 0) return tag
    // Replace EVERY occurrence of EVERY clone-map variable, walking from the
    // nearest ancestor map outward (inner maps win, since their substitution
    // runs first and removes the pattern). Handles multi-var !EVAL expressions
    // like `V[%n]+V[%m]`, not just a single leading %n.
    let node = el.parentNode
    while (node && node !== this.svgEl && node.nodeType === 1) {
      if (node._cloneMap) {
        for (const m of node._cloneMap) {
          const eq = m.indexOf('=')
          if (eq < 0) continue
          const pat = m.substring(0, eq)
          const val = m.substring(eq + 1)
          if (pat && s.indexOf(pat) !== -1) s = s.split(pat).join(val)
        }
      }
      node = node.parentNode
    }
    return s
  }

  parseElement(el) {
    const label = this.getLabel(el)
    if (label) this.parseLabel(el, label)
  }

  parseLabel(el, label) {
    let vec
    try {
      vec = JSON.parse('[' + label + ']')
    } catch (e) {
      return
    }
    // First pass: capture a clone map so descendant %n tags can resolve.
    for (const o of vec) {
      if (o.attr === 'clone' && Array.isArray(o.map)) el._cloneMap = o.map
    }
    // points read by $J('TAG') / $V('TAG') in this label's expressions/scripts
    if (label.indexOf('$J') >= 0 || label.indexOf('$V') >= 0 || label.indexOf('$S') >= 0)
      this.scanScriptRefs(this.resolveCloneTag(el, label))
    for (const tagObj of vec) {
      tagObj.parent = el
      if (tagObj.tag !== undefined) tagObj.tag = this.resolveCloneTag(el, tagObj.tag)
      if (this.editorPreview) {
        // Copied model labels pass through this same filter with the instance's clone map.
        const previewSet = tagObj.attr === 'set' && ['#arc', '#radar', '#copy_xsac_from', '#exec', '#exec_once', '#exec_on_update'].includes(tagObj.tag)
        const plot = tagObj.attr === 'open' && Number(tagObj.istag) === 1
        if (!previewSet && !plot && !['script', 'tooltips', 'get', 'color', 'bar', 'opac', 'rotate', 'slider', 'text'].includes(tagObj.attr)) continue
      }
      switch (tagObj.attr) {
        case 'get':
          this.parseGet(el, tagObj)
          break
        case 'color':
          this.parseColor(el, tagObj)
          break
        case 'bar':
          tagObj.initheight = parseFloat(el.getAttributeNS(null, 'height'))
          this.collectPoint(tagObj.tag)
          this.wirePopup(el, tagObj.tag)
          break
        case 'opac':
          this.collectPoint(tagObj.tag)
          this.wirePopup(el, tagObj.tag)
          break
        case 'rotate':
          tagObj.inittransform = el.getAttributeNS(null, 'transform') || ''
          this.collectPoint(tagObj.tag)
          this.wirePopup(el, tagObj.tag)
          break
        case 'slider':
          this.parseSlider(el, tagObj)
          break
        case 'text':
          this.collectPoint(tagObj.tag)
          this.wirePopup(el, tagObj.tag)
          break
        case 'tooltips':
          this.parseTooltip(el, tagObj)
          break
        case 'popup':
          this.parsePopup(el, tagObj)
          break
        case 'open':
          this.parseOpen(el, tagObj)
          break
        case 'zoom':
          this.parseZoomRegion(el)
          break
        case 'set':
        case 'script':
          this.parseSetScript(el, tagObj)
          break
        default:
          break
      }
      this.bindings.push(tagObj)
      // Keep every binding for highlightByKey, but skip setup-only work on polls.
      if (['get', 'color', 'bar', 'opac', 'rotate', 'slider', 'text'].includes(tagObj.attr) ||
          tagObj.poly || tagObj._vega ||
          (tagObj.attr === 'set' && ['#radar', '#arc', '#exec_on_update'].includes(tagObj.tag)))
        this.liveBindings.push(tagObj)
    }
    // Faceplate: a clone group carries ONE pinned tag for the whole symbol (its
    // primary %-variable point); its internal objects don't get their own (see
    // registerAnnotation). Done after the loop so notrace/block is already set.
    if (el._cloneMap && el._cloneMap.length && el.children && el.children.length) {
      const first = String(el._cloneMap[0])
      const eq = first.indexOf('=')
      const primary = eq >= 0 ? first.substring(eq + 1).trim() : ''
      if (primary) this.registerAnnotation(el, primary)
    }
  }

  parseGet(el, tagObj) {
    const tc = el.textContent || ''
    if (tc.indexOf('|') >= 0) {
      tagObj.txtOFFON = tc.split('|')
    } else {
      tagObj.formatoC = tc
      // single analog reading: hovering it previews the point's trend chart
      // (not for a valueJson/valueString member: the trend would be the parent point's)
      const tag = tagObj.tag
      if (!this.editorPreview && !parseJsonRef(tag) && !parseStrRef(tag))
        this.preview.attach(
        el,
        () => {
          const key = this.resolveKey(tag)
          return key !== undefined ? '/#/trend-viewer?point=' + key + '&embed=1&controls=0' : null
        },
        610,
        340
      )
    }
    this.collectPoint(tagObj.tag)
    this.wirePopup(el, tagObj.tag)
  }

  parseColor(el, tagObj) {
    tagObj.initfill = (el.style && el.style.fill) || el.getAttributeNS(null, 'fill') || ''
    tagObj.initstroke = (el.style && el.style.stroke) || el.getAttributeNS(null, 'stroke') || ''
    if (!Array.isArray(tagObj.list)) return
    tagObj.list.forEach((entry, j) => {
      entry.tag = this.resolveCloneTag(el, entry.tag)
      entry.digitalLimit = parseInt(entry.data)
      entry.analogLimit = parseFloat(entry.data)
      entry.cfill = ''
      entry.cstroke = ''
      entry.cscript = ''
      entry.cattrib = ''
      entry.cattribval = ''
      const param = entry.param || ''
      if (this.editorPreview && param.startsWith('attrib:')) return
      if (param.indexOf('attrib: ') === 0) {
        const arr = param.substr(8).split('=')
        if (arr.length > 1) {
          entry.cattrib = arr[0]
          entry.cattribval = arr[1]
        }
      } else if (param.indexOf('script: ') === 0) {
        entry.cscript = param.substr(8)
      } else {
        const arr = param.split('|')
        entry.cfill = traduzCor(arr[0], this.colorTable, this.cfg)
        entry.cstroke = arr.length > 1 ? traduzCor(arr[1], this.colorTable, this.cfg) : entry.cfill
      }
      this.collectPoint(entry.tag)
      if (j === 0) this.wirePopup(el, entry.tag)
    })
  }

  parseSlider(el, tagObj) {
    tagObj.inittransform = el.getAttributeNS(null, 'transform') || ''
    tagObj.min = parseFloat(tagObj.min)
    tagObj.max = parseFloat(tagObj.max)
    // find the <use> clone referencing this element to read the displacement range
    const id = el.getAttributeNS(null, 'id')
    const uses = this.svgEl.getElementsByTagName('use')
    for (let i = 0; i < uses.length; i++) {
      const href =
        uses[i].getAttributeNS('http://www.w3.org/1999/xlink', 'href') ||
        uses[i].getAttributeNS(null, 'href')
      if (href === '#' + id) {
        const ctf = uses[i].getAttributeNS(null, 'transform') || ''
        uses[i].style.display = 'none'
        const s1 = ctf.indexOf('(')
        let s2 = ctf.indexOf(',')
        const s3 = ctf.indexOf(')')
        if (s2 === -1) s2 = ctf.indexOf(' ')
        if (s2 === -1) s2 = s3
        tagObj.rangex = parseFloat(ctf.substring(s1 + 1, s2)) || 0
        tagObj.rangey = parseFloat(ctf.substring(s2 + 1, s3)) || 0
        break
      }
    }
    this.collectPoint(tagObj.tag)
    this.wirePopup(el, tagObj.tag)
  }

  parseTooltip(el, tagObj) {
    const params = Array.isArray(tagObj.param) ? tagObj.param : [tagObj.param]
    let text = this.resolveCloneTag(el, params.join('\n'))
    const title = document.createElementNS(SVGNS, 'title')
    el.appendChild(title)
    if (text.indexOf('!EVAL') !== -1) {
      // live tooltip: re-evaluate the inline !EVAL expressions each refresh
      this.dynTooltips.push({ titleEl: title, el, template: text })
      title.textContent = this.evalInline(text, el)
    } else {
      title.textContent = text
    }
  }

  updateDynamicTooltips(tips = this.dynTooltips) {
    for (const t of tips) {
      const txt = this.evalInline(t.template, t.el)
      if (t.titleEl.textContent !== txt) t.titleEl.textContent = txt
    }
  }

  parsePopup(el, tagObj) {
    const src = this.resolveCloneTag(el, tagObj.src)
    tagObj.src = src
    if (src === 'block') {
      tagObj.blockPopup = 1
      el.blockPopup = 1
      this.unregisterAnnotation(el) // never show a tag symbol on a blocked object
    } else if (src === 'notrace') {
      el.noTrace = 1
      this.unregisterAnnotation(el) // never show a tag symbol on a notrace object
    } else if (typeof src === 'string' && src.indexOf('preview:') === 0) {
      // hover preview of an arbitrary URL
      this.preview.attach(el, src.substr(8), tagObj.width, tagObj.height)
    } else {
      this.collectPoint(src)
      this.wirePopup(el, src)
      el.pontoPopup = src
    }
  }

  parseOpen(el, tagObj) {
    if (tagObj.istag) {
      // live trend plot drawn into a <rect>
      if (el.tagName !== 'rect') return
      const parts = String(this.resolveCloneTag(el, tagObj.src) || '').split('|')
      tagObj.tag = parts[0]
      tagObj.plotValMin = parseFloat(tagObj.y) || 0
      tagObj.plotValSpan = parseFloat(tagObj.height) || 1
      tagObj.windowSec = Math.abs(parseFloat(tagObj.width)) || 1800
      const poly = document.createElementNS(SVGNS, 'polyline')
      const stroke = (el.style && el.style.stroke) || el.getAttributeNS(null, 'stroke') || 'white'
      const sw = (el.style && el.style.strokeWidth) || el.getAttributeNS(null, 'stroke-width') || 2
      poly.setAttribute('style', `fill:none;stroke:${stroke};stroke-width:${sw}`)
      if (parts[1] && parts[1].trim() !== '') poly.setAttribute('style', parts[1])
      const tfm = el.getAttributeNS(null, 'transform')
      if (tfm) poly.setAttribute('transform', tfm)
      el.parentNode.appendChild(poly)
      tagObj.poly = poly
      tagObj.vals = []
      tagObj.times = []
      tagObj.histLoaded = false
      this.collectPoint(tagObj.tag)
      this.wirePopup(el, tagObj.tag)
      this.plotBindings.push(tagObj)
      return
    }
    const src = String(tagObj.src || '')
    if (src.indexOf('new:') === 0) {
      const url = src.substr(4)
      el.style.cursor = 'pointer'
      el.addEventListener('click', () =>
        window.open(url, '', `height=${tagObj.height},width=${tagObj.width}`)
      )
    } else if (src.indexOf('preview:') === 0) {
      // hover preview of an arbitrary URL
      this.preview.attach(el, src.substr(8), tagObj.width, tagObj.height)
    } else {
      // link to another screen (file name without path/extension)
      const screen = src.trim()
      el.style.cursor = 'pointer'
      el.addEventListener('click', () => this.onScreenLink(screen))
      // hovering a screen link previews that screen (fitted, no toolbar)
      this.preview.attach(el, '/#/display-viewer?screen=' + encodeURIComponent(screen) + '&embed=1')
    }
  }

  parseZoomRegion(el) {
    el.style.cursor = 'pointer'
    el.addEventListener('click', () => {
      const bb = el.getBoundingClientRect()
      const ctm = this.svgEl.getScreenCTM().inverse()
      const p1 = this.toSvgPoint(bb.left, bb.top, ctm)
      const p2 = this.toSvgPoint(bb.right, bb.bottom, ctm)
      this.zoom = {
        x: p1.x,
        y: p1.y,
        w: (p2.x - p1.x) * 2,
        h: (p2.y - p1.y) * 2,
      }
      this.applyViewBox()
      el.style.display = 'none'
    })
  }

  async loadVegaChart(binding, el) {
    const seq = this.loadSeq
    try {
      const { initVegaChart, updateVegaChart } = await import('./sageVega')
      if (this.disposed || seq !== this.loadSeq) return
      await initVegaChart(this, binding, el)
      if (this.disposed || seq !== this.loadSeq || !binding.vw) return
      binding.updateChart = () => updateVegaChart(this, binding)
      // The first point read may have finished while the chart code loaded.
      if (binding.pendingUpdate) binding.updateChart()
    } catch (e) {
      if (!this.disposed && seq === this.loadSeq) this.onStatus('Vega load error: ' + e.message)
    }
  }

  parseSetScript(el, tagObj) {
    // script: attach DOM event handlers (mouseup/down/over/out/move, keydown) that
    // run the param with `thisobj`=element; exec_once runs once at parse. Used e.g.
    // by the "eye" toggles: window.ShowHideTranslate("gDetalhe230",0,0).
    if (tagObj.attr === 'script' && Array.isArray(tagObj.list)) {
      const mouseEvts = ['mouseup', 'mousedown', 'mouseover', 'mouseout', 'mousemove', 'click']
      const vegaEvts = ['vega', 'vega4', 'vega3', 'vega-lite']
      for (const it of tagObj.list) {
        const evt = it.evt
        const param = it.param || ''
        if (vegaEvts.includes(evt)) {
          if (this.editorPreview) continue
          // first line of param = comma-separated point list, rest = the spec
          const nl = param.indexOf('\n')
          tagObj.vegaPoints = (nl >= 0 ? param.slice(0, nl) : '')
            .split(',')
            .map((s) => s.trim())
            .filter(Boolean)
          tagObj.vegaSpec = nl >= 0 ? param.slice(nl + 1) : param
          tagObj._vega = true
          tagObj.isVegaLite = evt === 'vega-lite'
          tagObj.vegaPoints.forEach((p) => this.collectPoint(p))
          this.loadVegaChart(tagObj, el)
        } else if (mouseEvts.includes(evt) || evt === 'keydown') {
          el.addEventListener(evt, (event) => {
            if (this.editorPreview) return this.previewScripts?.run(param, el, false, event)
            try {
              const { names, args } = this.scriptScope(event.currentTarget)
              // eslint-disable-next-line no-new-func
              new Function('evt', ...names, param)(event, ...args)
            } catch (e) {
              this.onStatus('script error: ' + e.message)
            }
          })
          if (evt.indexOf('mouse') >= 0 && el.style && !el.blockPopup) el.style.cursor = 'pointer'
        } else if (evt === 'exec_once') {
          this.runScript(param, el)
        } else if (evt === 'exec_on_update') {
          // run this snippet every refresh
          this.execOnUpdate.push({ el, src: param })
          this.runScript(param, el)
        }
      }
      return
    }
    // #copy_xsac_from: copy the SAGE binding(s) from named model element(s) onto
    // this element, then (re)parse — %n in the copied label resolves against this
    // element's own clone map. This is how cloned measurement blocks get their
    // value bindings from a single model definition.
    if (tagObj.attr === 'set' && tagObj.tag === '#copy_xsac_from' && tagObj.src) {
      const ids = String(tagObj.src).split(',')
      for (const id of ids) {
        const model = this.svgEl.getElementById(id.trim())
        if (model) {
          const ml = this.getLabel(model)
          if (!ml) continue
          // A draft may reference itself directly or through another model.
          const active = (this.activeModels ??= new Set())
          if (active.has(model)) continue
          active.add(model)
          try {
            this.parseLabel(el, ml)
          } finally {
            active.delete(model)
          }
        }
      }
      return
    }
    // #exec / #exec_once: run the script once at load with `thisobj` = element.
    // Authored screens use this e.g. to hide detail layers by default
    // (thisobj.style.display="none";) — revealed later on zoom/interaction.
    if (
      tagObj.attr === 'set' &&
      (tagObj.tag === '#exec' || tagObj.tag === '#exec_once') &&
      tagObj.src
    ) {
      this.runScript(tagObj.src, el)
      return
    }
    // #exec_on_update: run the script on every data refresh (thisobj = element)
    if (tagObj.attr === 'set' && tagObj.tag === '#exec_on_update' && tagObj.src) {
      this.execOnUpdate.push({ el, src: tagObj.src })
      this.runScript(tagObj.src, el)
      return
    }
    // #camera / #foreign_object: replace the placeholder <rect> with a
    // <foreignObject> hosting an <iframe> (camera stream or arbitrary URL).
    if (
      tagObj.attr === 'set' &&
      (tagObj.tag === '#camera' || tagObj.tag === '#foreign_object') &&
      el.tagName === 'rect'
    ) {
      const decor =
        tagObj.prompt || 'width="100%" height="100%" frameborder="0" scrolling="no"'
      const url =
        tagObj.tag === '#camera'
          ? 'camera.html?CameraName=' + encodeURIComponent(tagObj.src || 'CAM001')
          : String(tagObj.src || '')
      const fo = document.createElementNS(SVGNS, 'foreignObject')
      for (const a of ['x', 'y', 'width', 'height', 'transform', 'id', 'style', 'class']) {
        const v = el.getAttributeNS(null, a)
        if (v != null) fo.setAttributeNS(null, a, v)
      }
      fo.innerHTML = `<iframe ${decor} src="${url}"></iframe>`
      el.parentNode.replaceChild(fo, el)
      return
    }
    // #radar (spider chart) / #arc (donut gauge)
    if (tagObj.attr === 'set' && tagObj.tag === '#radar' && tagObj.src) {
      initRadarChart(this, tagObj, el)
      return
    }
    if (tagObj.attr === 'set' && tagObj.tag === '#arc' && tagObj.src) {
      initArcChart(this, tagObj, el)
      return
    }
    // #set_filter: station filter for the (deferred) alarm box
    if (tagObj.attr === 'set' && tagObj.tag === '#set_filter' && tagObj.src) {
      this.screenFilter = tagObj.src
    }
  }

  // --- point collection / value resolution -----------------------------------
  collectPoint(tag) {
    if (tag === undefined || tag === null || tag === '') return
    const s = String(tag).trim()
    if (s.charAt(0) === '#' || s.charAt(0) === '%') return // special object / clone
    if (s.indexOf(JSON_PREFIX) === 0) {
      // valueJson member: read the parent point with its valueJson
      const ref = this.jsonRef(s)
      if (ref) this.registerJsonTag(ref.tag)
      return
    }
    if (s.indexOf(STR_PREFIX) === 0) {
      // valueString member: read the parent point (valueString comes on every read)
      const ref = this.strRef(s)
      if (ref) this.collectPoint(ref.tag)
      return
    }
    if (s.charAt(0) === '!') {
      // special code referencing a trailing point
      const m = s.match(/^!(?:SLIM|ILIM|TAG|DCR|STON|STOFF|STVAL|ALR|ALM|TMP)\s*(.+)$/)
      if (m) this.queryKeys.add(m[1].trim())
      return
    }
    this.queryKeys.add(s)
  }

  wirePopup(el, tag) {
    if (this.editorPreview) return
    if (el.blockPopup || el.pontoPopup !== undefined) return
    if (tag === undefined || String(tag).charAt(0) === '#') return
    // skip dummy/constant tags (legacy: pnt !== 99999 && pnt !== 0) — these are
    // placeholder points used for static coloring, not clickable.
    const n = parseInt(tag)
    if (n === 99999 || n === 0) return
    // One handler per object, even when several bindings target it. An
    // explicit popup replaces the implicit tag and prevents later overrides.
    if (el._popupTag === undefined) {
      el.style.cursor = 'pointer'
      el.addEventListener('click', (ev) => {
        if (!el.blockPopup) this.pointClick(ev, this.resolveKey(el._popupTag), el)
      })
    }
    el._popupTag = tag
    this.registerAnnotation(el, tag)
  }

  pointClick(ev, key, el) {
    ev.stopPropagation()
    if (key === undefined || this.editorPreview) return
    if (this.getFlags(key) & 0x400) {
      this.revealInhibited(key)
      this.updateAnnotations()
    }
    const shortcut = ev.ctrlKey || ev.shiftKey
    if (shortcut) {
      ev.preventDefault()
      if (this.timeMachine || ev.button !== 0 || ev.ctrlKey === ev.shiftKey || ev.altKey || ev.metaKey) return
    }
    if (ev.shiftKey) {
      // Alarm box rows are already filtered to alarmed points.
      if (!el || (this.getFlags(key) & Flags.ALARMED)) this.onOpenPoint(key, null, 'ack')
      return
    }
    if (el) this.highlight(el)
    else this.highlightByKey(key)
    const pos = el ? { x: ev.clientX, y: ev.clientY } : { x: window.innerWidth - 40, y: 60 }
    this.onOpenPoint(key, pos, ev.ctrlKey ? 'command' : 'info')
  }

  // --- selected-object highlight (animated box) ------------------------------
  // Draw a pulsing marching-ants box around `el` while its point dialog is open.
  highlight(el) {
    this.clearHighlight()
    if (!el || typeof el.getBBox !== 'function') return
    let bb
    try {
      bb = el.getBBox()
    } catch (e) {
      return
    }
    let { x, y, width: w, height: h } = bb
    if (x === 0 && y === 0 && w === 0 && h === 0) {
      x = parseFloat(el.getAttributeNS(null, 'x')) || 0
      y = parseFloat(el.getAttributeNS(null, 'y')) || 0
    }
    const MIN = 16
    if (w < MIN) {
      x -= (MIN - w) / 2
      w = MIN
    }
    if (h < MIN) {
      y -= (MIN - h) / 2
      h = MIN
    }
    const pad = 4
    x -= pad
    y -= pad
    w += pad * 2
    h += pad * 2
    const g = document.createElementNS(SVGNS, 'g')
    g.setAttribute('pointer-events', 'none')
    const xfm = el.getAttributeNS(null, 'transform')
    if (xfm) g.setAttribute('transform', xfm)
    const rect = document.createElementNS(SVGNS, 'rect')
    rect.setAttribute('x', x)
    rect.setAttribute('y', y)
    rect.setAttribute('width', w)
    rect.setAttribute('height', h)
    rect.setAttribute('rx', Math.min(8, w / 4))
    rect.setAttribute('fill', 'none')
    rect.setAttribute('stroke', this.cfg.ScreenViewer_TagFillColor || '#ffd400')
    rect.setAttribute('stroke-width', '3')
    rect.setAttribute('stroke-dasharray', '10 6')
    rect.innerHTML =
      '<animate attributeName="stroke-dashoffset" from="0" to="16" dur="0.6s" repeatCount="indefinite"/>' +
      '<animate attributeName="stroke-opacity" values="1;0.35;1" dur="1s" repeatCount="indefinite"/>'
    g.appendChild(rect)
    el.parentNode.appendChild(g)
    this.highlightEl = g
  }

  // Highlight the on-screen element bound to `key` (used for alarm-box clicks
  // where we have the key but not the element).
  highlightByKey(key) {
    for (const b of this.bindings) {
      if (!b.parent) continue
      const t = b.tag !== undefined ? b.tag : b.list && b.list[0] && b.list[0].tag
      if (t !== undefined && this.resolveKey(t) === key) {
        this.highlight(b.parent)
        return
      }
    }
    this.clearHighlight()
  }

  clearHighlight() {
    if (this.highlightEl && this.highlightEl.parentNode) this.highlightEl.parentNode.removeChild(this.highlightEl)
    this.highlightEl = null
  }

  // True if `el` or any ancestor is marked popup `notrace`/`block` — those
  // objects (and everything inside them, e.g. clone groups whose children copy
  // bindings via #copy_xsac_from) must never show a pinned tag symbol.
  isTraceBlocked(el) {
    let node = el
    while (node && node !== this.svgEl && node.nodeType === 1) {
      if (node.noTrace || node.blockPopup) return true
      node = node.parentNode
    }
    return false
  }

  // True if `el` sits INSIDE a faceplate (clone group). Such internal objects
  // don't carry their own pinned tag — the faceplate group does (registered in
  // parseLabel), so the symbol shows a single tag instead of one per element.
  insideFaceplate(el) {
    let node = el.parentNode
    while (node && node !== this.svgEl && node.nodeType === 1) {
      if (node._cloneMap) return true
      node = node.parentNode
    }
    return false
  }

  isDummyTag(tag) {
    const n = parseInt(tag)
    return n === 99999 || n === 99989 || n === 0
  }

  // Register `el` as the anchor for `tag`'s pinned-annotation badge. The badge
  // itself is created lazily the first time the point actually carries an
  // annotation or has alarms inhibited (see updateAnnotations). One per element.
  // Skipped for: popup `notrace`/`block` objects (directly or via an ancestor),
  // objects inside a faceplate clone group, and dummy points. parse() runs in
  // document order so a group's flags are set before its children are parsed.
  registerAnnotation(el, tag) {
    if (el._annotTag !== undefined || this.isTraceBlocked(el) || this.insideFaceplate(el)) return
    const s = String(tag).trim()
    if (s === '' || s.charAt(0) === '#' || s.charAt(0) === '%' || this.isDummyTag(s)) return
    el._annotTag = s
    this.annotEls.push(el)
  }

  // Remove any pinned-annotation registration/badge from `el`. Called when an
  // element is (later) marked popup `notrace`/`block` so its tag symbol never
  // appears, regardless of the order its SAGE bindings were parsed.
  unregisterAnnotation(el) {
    const i = this.annotEls.indexOf(el)
    if (i >= 0) this.annotEls.splice(i, 1)
    el._annotTag = undefined
    for (const name of ['_annotBadge', '_substBadge']) {
      if (el[name]) el[name].remove()
      el[name] = null
    }
  }

  // Create the (hidden) badge `name` anchored to the bottom-right of `el`:
  // _annotBadge (tag or lock) or _substBadge (pointing hand).
  ensureBadge(el, name) {
    if (el[name]) return el[name]
    let bb
    try {
      bb = el._bbox || el.getBBox()
      el._bbox = bb
    } catch (e) {
      return null
    }
    let x = bb.x + bb.width
    let y = bb.y + bb.height
    if (x === 0 && y === 0) {
      x = parseFloat(el.getAttributeNS(null, 'x')) || 0
      y = parseFloat(el.getAttributeNS(null, 'y')) || 0
    }
    const xfm = el.getAttributeNS(null, 'transform') || ''
    const badge = document.createElementNS(SVGNS, 'path')
    badge._anchor = `${xfm} translate(${x} ${y}) scale(${this.cfg.ScreenViewer_SecurityCardScale || 1})`
    badge.setAttributeNS(null, 'stroke-width', '1.1')
    badge.setAttributeNS(null, 'stroke-opacity', '0.9')
    badge.setAttributeNS(null, 'fill-opacity', '0.8')
    badge.setAttributeNS(null, 'cursor', 'pointer')
    badge.style.display = 'none'
    const title = document.createElementNS(SVGNS, 'title')
    badge.appendChild(title)
    badge.addEventListener('click', (ev) => this.pointClick(ev, this.resolveKey(el._annotTag), el))
    el.parentNode.appendChild(badge)
    el[name] = badge
    return badge
  }

  hideBadge(badge) {
    if (!badge) return
    badge.style.display = 'none'
    badge.firstElementChild.textContent = ''
  }

  // Show the gray alarms-inhibited badges for INHIBITED_SHOW_MS: of every point
  // (key undefined, screen load) or of one accessed point, then hide them again.
  revealInhibited(key) {
    const until = Date.now() + INHIBITED_SHOW_MS
    if (key === undefined) this.inhibitedUntil = until
    else this.inhibitedUntilByKey.set(key, until)
    const timer = setTimeout(() => {
      this.inhibitedTimers.delete(timer)
      if (key !== undefined && this.inhibitedUntilByKey.get(key) <= Date.now()) this.inhibitedUntilByKey.delete(key)
      if (!this.disposed) this.updateAnnotations()
    }, INHIBITED_SHOW_MS + 50)
    this.inhibitedTimers.add(timer)
  }

  inhibitedShown(key, now) {
    return now < this.inhibitedUntil || now < (this.inhibitedUntilByKey.get(key) || 0)
  }

  // Per-refresh: show a pinned badge on every point that has an annotation
  // (yellow, tooltip = annotation text) or, briefly (revealInhibited), has alarms
  // inhibited (gray); hide it otherwise. Port of websage.js visibEtiq. A point
  // whose command is blocked shows a lock instead of the tag, and a value
  // substituted by the operator a pointing hand, beside the other badge if any.
  updateAnnotations(elements = this.annotEls) {
    const now = Date.now()
    for (const el of elements) {
      const st = this.getState(el._annotTag)
      if (!st) {
        if (el._badgeState) {
          this.hideBadge(el._annotBadge)
          this.hideBadge(el._substBadge)
          el._badgeState = null
        }
        continue
      }
      const note = st.annotation || ''
      const inhibited = (st.flags & 0x400) !== 0 && this.inhibitedShown(this.resolveKey(el._annotTag), now)
      // same rule as the server: an annotation blocks the command
      const locked = st.hasCommand && (st.commandBlocked || note.trim() !== '')
      const pinned = locked || note !== '' || inhibited
      const substituted = (st.flags & Flags.SUBSTITUTED) !== 0
      const last = el._badgeState
      if (last && last.note === note && last.locked === locked && last.pinned === pinned &&
          last.substituted === substituted && last.text === this.substitutedText) continue
      el._badgeState = { note, locked, pinned, substituted, text: this.substitutedText }
      if (substituted) {
        const hand = this.ensureBadge(el, '_substBadge')
        if (hand) {
          hand.setAttributeNS(null, 'd', mdiHandPointingLeft)
          hand.setAttributeNS(null, 'transform',
            `${hand._anchor} translate(${pinned ? BADGE_STEP : 0} 0) scale(${MDI_BADGE_SCALE})`)
          hand.setAttributeNS(null, 'fill', this.cfg.ScreenViewer_TagFillColor)
          hand.setAttributeNS(null, 'stroke', this.cfg.ScreenViewer_TagStrokeColor)
          hand.firstElementChild.textContent = this.substitutedText
          hand.style.display = ''
        }
      } else this.hideBadge(el._substBadge)
      if (!pinned) {
        this.hideBadge(el._annotBadge)
        continue
      }
      const badge = this.ensureBadge(el, '_annotBadge')
      if (!badge) continue
      badge.setAttributeNS(null, 'd', locked ? mdiLock : SECURITY_CARD_PATH)
      badge.setAttributeNS(null, 'transform', locked ? `${badge._anchor} scale(${MDI_BADGE_SCALE})` : badge._anchor)
      if (locked || note !== '') {
        badge.setAttributeNS(null, 'fill', this.cfg.ScreenViewer_TagFillColor)
        badge.setAttributeNS(null, 'stroke', this.cfg.ScreenViewer_TagStrokeColor)
        badge.setAttributeNS(null, 'opacity', '0.8')
        badge.firstElementChild.textContent = note.replace(/[|^]/g, '\n')
      } else {
        badge.setAttributeNS(null, 'fill', this.cfg.ScreenViewer_TagInhAlmFillColor)
        badge.setAttributeNS(null, 'stroke', this.cfg.ScreenViewer_TagInhAlmStrokeColor)
        badge.setAttributeNS(null, 'opacity', '0.5')
        badge.firstElementChild.textContent = ''
      }
      badge.style.display = ''
    }
  }

  resolveKey(tag) {
    const t = parseInt(tag)
    if (!isNaN(t) && this.valueByKey.has(t)) return t
    const s = String(tag).trim()
    if (this.keyByTag.has(s)) return this.keyByTag.get(s)
    if (s.indexOf(JSON_PREFIX) === 0) {
      // a valueJson member opens / highlights its parent point
      const ref = this.jsonRef(s)
      return ref ? this.resolveKey(ref.tag) : undefined
    }
    if (s.indexOf(STR_PREFIX) === 0) {
      const ref = this.strRef(s)
      return ref ? this.resolveKey(ref.tag) : undefined
    }
    return isNaN(t) ? undefined : t
  }

  getState(tag) {
    this.updates?.read(tag)
    const t = parseInt(tag)
    if (!isNaN(t)) return this.valueByKey.get(t)
    const s = String(tag).trim()
    if (s.indexOf(JSON_PREFIX) === 0) return this.jsonState(s)
    if (s.indexOf(STR_PREFIX) === 0) return this.strState(s)
    if (this.keyByTag.has(s)) return this.valueByKey.get(this.keyByTag.get(s))
    return undefined
  }

  getValue(tag) {
    const st = this.getState(tag)
    return st ? st.value : 0
  }
  getFlags(tag) {
    const st = this.getState(tag)
    return st ? st.flags : undefined
  }

  // Resolve a tag/number/special-code to a value (ports valorTagueado).
  valorTagueado(tag, obj) {
    this.updates?.read(tag)
    if (tag === '' || tag === undefined) return RETNOK
    const t = parseInt(tag)
    if (!isNaN(t) && String(tag).indexOf('!') !== 0) {
      const st = this.valueByKey.get(t)
      if (!st) {
        this.markInvalid(obj)
        return RETNOK
      }
      return st.value
    }
    const s = String(tag).trim()
    if (this.keyByTag.has(s)) return this.valueByKey.get(this.keyByTag.get(s)).value
    if (s.charAt(0) === '#' || s.charAt(0) === '%') return RETNOK

    // !JSON <tag> <path> / !STR <tag> <selector> : member of the point's
    // valueJson / valueString
    if (s.indexOf(JSON_PREFIX) === 0 || s.indexOf(STR_PREFIX) === 0) {
      const st = s.indexOf(JSON_PREFIX) === 0 ? this.jsonState(s) : this.strState(s)
      if (!st) {
        this.markInvalid(obj)
        return RETNOK
      }
      return st.value
    }

    // !EVAL <expr> [!END ...] : evaluate the expression (thisobj = element)
    if (s.indexOf('!EVAL') === 0) {
      const pend = s.indexOf('!END', 5)
      const expr = s.substring(5, pend === -1 ? s.length : pend)
      const v = this.evalValue(expr, obj)
      return v === undefined ? RETNOK : v
    }

    const sub = (n) => {
      let x = s.substr(n).trim()
      this.updates?.read(x)
      if (isNaN(parseInt(x))) x = this.keyByTag.get(x)
      else x = parseInt(x)
      return x
    }
    if (s.indexOf('!SLIM') === 0) {
      const st = this.valueByKey.get(sub(5))
      return st && isFinite(st.hiLimit) ? st.hiLimit : 999999
    }
    if (s.indexOf('!ILIM') === 0) {
      const st = this.valueByKey.get(sub(5))
      return st && isFinite(st.loLimit) ? st.loLimit : -999999
    }
    if (s.indexOf('!TAG') === 0) {
      const st = this.valueByKey.get(sub(4))
      return st ? st.tag : ''
    }
    if (s.indexOf('!DCR') === 0) {
      const st = this.valueByKey.get(sub(4))
      return st ? st.descr : ''
    }
    if (s.indexOf('!STON') === 0) {
      const st = this.valueByKey.get(sub(5))
      return st ? st.stateTextTrue : ''
    }
    if (s.indexOf('!STOFF') === 0) {
      const st = this.valueByKey.get(sub(6))
      return st ? st.stateTextFalse : ''
    }
    if (s.indexOf('!STVAL') === 0) {
      const st = this.valueByKey.get(sub(6))
      if (!st) return ''
      if ((st.flags & 0x03) === 0x02) return st.stateTextTrue
      if ((st.flags & 0x03) === 0x01) return st.stateTextFalse
      return ''
    }
    if (s.indexOf('!ALR') === 0) {
      const st = this.valueByKey.get(sub(4))
      return st && st.flags & 0x100 ? 1 : 0
    }
    if (s.indexOf('!ALM') === 0) {
      const st = this.valueByKey.get(sub(4))
      return st && (st.flags & 0x800 || st.flags & 0x100) ? 1 : 0
    }
    if (s.indexOf('!TMP') === 0) {
      const st = this.valueByKey.get(sub(4))
      return st ? st.alarmTime : ''
    }
    this.markInvalid(obj)
    return RETNOK
  }

  interpretaFormatoC(fmt, valr, flg) {
    if (valr === RETNOK) return valr
    if (fmt === undefined || fmt === '') fmt = isNaN(parseFloat(valr)) ? '%s' : '%1.1f'
    if (typeof flg !== 'undefined' && flg & 0x20) {
      // directional arrow codes for analogs
      if (/[udrla]\^/.test(fmt)) {
        const v = valr
        fmt = fmt.replace('u^', String.fromCharCode(v >= 0 ? 0x2191 : 0x2193))
        fmt = fmt.replace('d^', String.fromCharCode(v >= 0 ? 0x2193 : 0x2191))
        fmt = fmt.replace('r^', String.fromCharCode(v >= 0 ? 0x21a3 : 0x21a2))
        fmt = fmt.replace('l^', String.fromCharCode(v >= 0 ? 0x21a2 : 0x21a3))
        fmt = fmt.replace('a^', '')
        return printf(fmt, Math.abs(valr))
      }
    }
    if (fmt.indexOf('%') < 0) return String(valr)
    return printf(fmt, valr)
  }

  markInvalid(obj) {
    if (obj && obj.style) obj.style.visibility = 'collapse'
  }

  // --- refresh loop ----------------------------------------------------------
  readDisplay(keys, full, jsonKeys) {
    return Promise.all([
      opc.readPoints(keys, full, this.cfg, jsonKeys),
      this.editorPreview ? [] : opc.readPoints([opc.BEEP_POINTKEY], true, this.cfg),
    ])
  }

  stopStream() {
    this.stream?.stop()
    this.stream = null
  }

  async subscribe(keys, stale) {
    if (this.editorPreview || !keys.length || Date.now() < this.retryStreamAt) return
    if (this.stream?.count === keys.length && this.stream.jsonCount === this.jsonKeys.size) return
    this.stopStream()
    try {
      const stream = displayStream(keys, this.jsonKeys, this.cfg, (points, removed, time, initial) => {
        if (stale()) return
        if (initial) {
          this.valueByKey.clear()
          this.keyByTag.clear()
        }
        const changed = new Set()
        for (const key of removed) {
          const tag = this.valueByKey.get(key)?.tag
          this.keyByTag.delete(tag)
          this.valueByKey.delete(key)
          changed.add(key).add(tag)
        }
        this.ingest(points, true, initial ? undefined : changed)
        this.onUpdateTime(new Date(time))
        if (initial) this.applyBindings()
        else this.applyChanges(changed)
      }, () => {
        if (stale()) return
        this.stream = null
        this.retryStreamAt = Date.now() + 3000
        this.onStatus('Server error')
        clearTimeout(this.refreshTimer)
        this.refresh()
      })
      this.stream = stream
      const ready = await stream.initial
      if (ready || stale() || this.stream !== stream) return
    } catch {
      // Older servers and standalone MongoDB installations still support reads.
    }
    this.stopStream()
    this.retryStreamAt = Date.now() + 30000
  }

  async refresh(previous, pending) {
    const seq = this.loadSeq
    const historySeq = this.historySeq
    const stale = () => this.disposed || seq !== this.loadSeq || this.timeMachine || historySeq !== this.historySeq
    if (stale()) return
    try {
      const keys = [...this.queryKeys]
      await this.subscribe(keys, stale)
      if (stale()) return
      const live = this.stream
      const full = this.pass === 0
      // Scripts and edited SVGs can change the request even at the same URL.
      const matches = !live && full && previous && previous.keys.length === keys.length &&
        keys.every((key, i) => previous.keys[i] === key) &&
        previous.jsonKeys.size === this.jsonKeys.size &&
        [...this.jsonKeys].every((key) => previous.jsonKeys.has(key))
      const [points, beep] = await (matches
        ? pending
        : this.readDisplay(live ? [] : keys, full, this.jsonKeys))
      if (stale()) return
      if (live !== this.stream) return
      const changed = new Set()
      if (!live && keys.length > 0) {
        this.ingest(points, full, changed)
        // report the server's data timestamp so the display clock updates only
        // on a real data update, using the server time (not the client clock)
        if (points.serverTime) this.onUpdateTime(new Date(points.serverTime))
      }
      // after first data load, prefill live-plot histories (needs key->tag map)
      if (!this._plotsFilled && this.plotBindings.length > 0) {
        this._plotsFilled = true
        this.fillAllPlots()
      }
      // beep status
      this.onAlarmBeep(beep.length && beep[0].valueRaw ? 1 : 0)
      // The socket already painted the snapshot. Keep the periodic tick for
      // clock-dependent scripts and plots even when no points change.
      if (full || this.editorPreview) {
        if (!live) this.applyBindings()
        if (full) this.revealInhibited()
        this.updateAnnotations()
      } else this.applyChanges(changed, true)
      this.refreshAlarmBox() // fire-and-forget; current alarms for the #set_filter group1
      this.pass++
      this.onStatus(this.editorPreview && keys.length && !points.length ? 'No point data received' : '')
    } catch (e) {
      if (!stale()) this.onStatus('Server error')
    }
    if (stale()) return
    clearTimeout(this.refreshTimer) // a refresh started meanwhile scheduled one
    this.refreshTimer = setTimeout(
      () => this.refresh(),
      this.cfg.ScreenViewer_RefreshTime * 1000
    )
  }

  // Refresh the embedded alarm box with the current alarms of the screen's
  // group1 filter (#set_filter). No filter -> no box.
  async refreshAlarmBox() {
    if (this.disposed || this.timeMachine || !this.screenFilter) return
    if (this._alarmBusy) return
    this._alarmBusy = true
    try {
      const pts = await opc.readFiltered(
        { station: this.screenFilter, onlyAlarms: true },
        this.cfg
      )
      // keep the server's result order (legacy almbox adds rows as returned, no
      // client-side sort) so the listed alarms match the old viewer exactly
      const items = pts.map((p) => {
        let d = p.descr || ''
        if (p.bay && d.indexOf(p.bay + ' | ') === 0) d = d.substring((p.bay + ' | ').length)
        return {
          key: p.key,
          sub: p.station || '',
          bay: p.bay || '',
          descr: d,
          valueStr: p.valueStr || '',
          alarmTime: p.alarmTime || '',
        }
      })
      if (this.disposed || this.timeMachine) return // left the page or entered replay meanwhile
      this.alarmBox.render(items)
      this.onAlarmBox(items.length > 0) // box is shown only when there are alarms
    } catch (e) {
      /* keep last list */
    } finally {
      this._alarmBusy = false
    }
  }

  // --- Time Machine (historical replay) --------------------------------------
  // Enter pauses realtime polling so historical snapshots aren't overwritten.
  enterTimeMachine() {
    this.stopStream()
    this.timeMachine = true
    clearTimeout(this.refreshTimer)
    this.refreshTimer = null
    // historical replay shows past values; live-only overlays don't apply
    this.preview.hide()
    this.alarmBox.hide() // alarms are realtime — hidden during replay (legacy)
    this.onAlarmBox(false)
  }

  // Exit resumes realtime polling (next refresh reloads live values).
  exitTimeMachine() {
    if (!this.timeMachine) return
    this.resetPlots()
    this.clearReplayValues()
    this.applyBindings()
    this.timeMachine = false
    this.tmTime = null
    this.pass = 0
    this.refresh()
  }

  resetPlots() {
    ++this.historySeq
    this._plotsFilled = false
    for (const b of this.plotBindings) {
      b.vals = []
      b.times = []
      b.histLoaded = false
      b.poly.removeAttribute('points')
    }
  }

  // Invalidate pending reads immediately, even while the slider is moving.
  prepareReplay(date) {
    this.tmTime = date
    this.resetPlots()
    this.clearReplayValues()
  }

  clearReplayValues() {
    this.valueByKey.forEach((st) => {
      st.value = 0
      st.valueStr = ''
      st.flags = (st.flags & 0x20) | 0x83
      // the historian keeps no valueJson: !JSON members show failed in replay
      st.json = undefined
      st.jsonRaw = undefined
      // valueString is replayed only for points whose history holds text
      st.valueString = undefined
    })
  }

  async gotoTime() {
    const date = this.tmTime
    const seq = this.loadSeq
    const historySeq = this.historySeq
    const stale = () => this.disposed || seq !== this.loadSeq || historySeq !== this.historySeq
    if (!date || stale()) return
    // A screen opened during replay needs its key-to-tag map before history reads.
    if (!this.pass && this.queryKeys.size) {
      try {
        const points = await opc.readPoints([...this.queryKeys], true, this.cfg, this.jsonKeys)
        if (stale()) return
        this.ingest(points, true)
        this.pass++
        this.clearReplayValues()
      } catch {
        if (!stale()) return { failed: true }
        return
      }
    }
    const tags = [...this.valueByKey.values()].map((st) => st.tag).filter(Boolean)
    const [snapshot, ...plots] = await Promise.allSettled([
      opc.readHistorySnapshot(tags, date),
      ...this.plotBindings.map((b) => this.fillPlotHistory(b, date)),
    ])
    if (stale()) return
    if (snapshot.status === 'fulfilled') {
      const snap = snapshot.value
      for (const s of snap) {
        const key = this.keyByTag.get(s.tag)
        if (key === undefined) continue
        const st = this.valueByKey.get(key)
        if (!st) continue
        // the historian keeps changes: an old sample is still the value at that
        // time, its own quality tells whether it was valid
        const qflag = (s.quality & 0x80000000) !== 0 ? 0x80 : 0
        if (s.type === OpcValueTypes.Boolean) {
          st.value = s.value ? 0 : 1 // OSHMI: on(true)=0, off(false)=1
          st.flags = (s.value ? 0x02 : 0x01) | qflag
          st.valueStr =
            s.valueString || (st.value === 0 ? st.stateTextTrue || '' : st.stateTextFalse || '')
        } else {
          const num = typeof s.value === 'number' ? s.value : parseFloat(s.value)
          st.value = isNaN(num) ? 0 : num
          st.flags = 0x20 | qflag
          st.valueStr = String(s.value)
          if (typeof s.value === 'string') st.valueString = s.value
        }
      }
    }
    this.applyBindings()
    this.updateAnnotations()
    return {
      failed: snapshot.status === 'rejected' || plots.some((p) => p.status === 'rejected'),
      found: snapshot.value?.length || 0,
      total: tags.length,
    }
  }

  // Map normalized points into display-semantics value state (V/F arrays).
  // `full` (first pass) carries static props (group/descr/stateText/limits);
  // later value-only passes preserve them.
  ingest(points, full, changed) {
    points.forEach((p) => {
      let value
      let flags
      if (p.type === 'digital') {
        value = p.valueRaw ? 0 : 1 // OSHMI: on(true)=0, off(false)=1
        flags = p.valueRaw ? 0x02 : 0x01
      } else if (p.type === 'analog') {
        value = parseFloat(p.valueRaw)
        flags = 0x20
      } else {
        value = parseFloat(p.valueRaw)
        flags = 0
      }
      if (p.quality !== OpcStatusCodes.Good) flags |= 0x80
      if (p.alarmed) flags |= 0x100
      if (p.alarmDisabled) flags |= 0x400
      if (p.annotation) flags |= 0x200
      if (p.manual) flags |= 0x0c
      if (p.substituted) flags |= Flags.SUBSTITUTED
      if (p.frozen) flags |= 0x1000
      if (p.flags & 0x800) flags |= 0x800
      const prev = this.valueByKey.get(p.key)
      // valueJson comes back only when requested (undefined otherwise: keep the
      // last one); a json/string point without it carries its JSON as the value
      let jsonRaw = prev ? prev.jsonRaw : undefined
      let json = prev ? prev.json : undefined
      if (p.valueJson !== undefined) {
        let raw = p.valueJson
        if ((raw === null || raw === '') && (p.type === 'json' || p.type === 'string')) raw = p.valueRaw
        if (raw !== jsonRaw && (typeof raw !== 'object' || JSON.stringify(raw) !== JSON.stringify(jsonRaw))) {
          jsonRaw = raw
          json = parseValueJson(raw)
        }
      }
      // raw valueString (for !STR / $S) comes on every read, value-only included
      const valueString = typeof p.valueString === 'string' ? p.valueString : undefined
      if (prev && !full) {
        // value-only update: keep static fields, refresh dynamic ones. The
        // operator's marks (annotation, alarm inhibit, command block,
        // substitution) come on every read, also when set by another user.
        if (changed && (!Object.is(prev.value, value) || prev.flags !== flags ||
            prev.annotation !== (p.annotation || '') || prev.commandBlocked !== p.commandBlocked ||
            prev.jsonRaw !== jsonRaw || prev.valueString !== valueString))
          changed.add(p.key).add(p.tag)
        prev.value = value
        prev.flags = flags
        prev.annotation = p.annotation || ''
        prev.commandBlocked = p.commandBlocked
        prev.jsonRaw = jsonRaw
        prev.json = json
        prev.valueString = valueString
      } else {
        const next = {
          jsonRaw,
          json,
          valueString,
          value,
          valueStr: p.valueStr,
          flags,
          stateTextTrue: p.stateTextTrue,
          stateTextFalse: p.stateTextFalse,
          hiLimit: p.hiLimit,
          loLimit: p.loLimit,
          alarmTime: p.alarmTime,
          tag: p.tag,
          descr: p.descr,
          bay: p.bay,
          station: p.station,
          annotation: p.annotation || '',
          commandBlocked: p.commandBlocked,
          hasCommand: !!p.commandKey || p.origin === 'command',
        }
        if (prev && prev.tag !== p.tag) {
          this.keyByTag.delete(prev.tag)
          changed?.add(prev.tag)
        }
        if (changed && (!prev || Object.keys(next).some(k => !Object.is(prev[k], next[k]))))
          changed.add(p.key).add(p.tag)
        this.valueByKey.set(p.key, next)
      }
      this.keyByTag.set(p.tag, p.key)
    })
  }

  // Re-read a single point's FULL properties (askInfo) and re-apply. Used after
  // the point dialog writes an annotation / alarm-inhibit / limits so the change
  // (e.g. the pinned-annotation badge) shows immediately, without waiting for a
  // screen reload — annotation/limits only come back on a full read. A short
  // delay + one retry covers the write's propagation into the realtime store.
  async refreshPoint(key) {
    if (this.disposed || key === undefined || key === null) return
    for (let attempt = 0; attempt < 2 && !this.disposed; attempt++) {
      await new Promise((r) => setTimeout(r, attempt === 0 ? 400 : 1200))
      try {
        const cur = this.valueByKey.get(key)
        const want =
          this.jsonKeys.has(String(key)) || (cur && this.jsonKeys.has(cur.tag)) ? new Set([String(key)]) : undefined
        const points = await opc.readPoints([key], true, this.cfg, want)
        if (this.timeMachine || this.disposed) return
        if (points.length) {
          const changed = new Set()
          this.ingest(points, true, changed)
          if (points[0].alarmDisabled) {
            this.revealInhibited(key)
            changed.add(key).add(points[0].tag)
          }
          this.applyChanges(changed)
          if (points[0].annotation || points[0].alarmDisabled) return // change landed
        }
      } catch (e) {
        /* retry */
      }
    }
  }

  // Build the reverse index on the integrity pass. Recompute all bindings
  // sharing an element together so one quiet point cannot cancel another alarm.
  applyBindings() {
    const index = this.timeMachine || this.editorPreview ? null : new SageUpdates()
    this.updates = index
    const groups = new Map()
    for (const b of this.liveBindings) {
      if (!b.parent) continue
      // parseSetScript also registered this in execOnUpdate with the script API.
      if (index && b.attr === 'set' && b.tag === '#exec_on_update') continue
      if (!groups.has(b.parent)) groups.set(b.parent, [])
      groups.get(b.parent).push(b)
    }
    const add = (run, clock) => index ? index.add(run, clock) : run()
    for (const [el, bindings] of groups) {
      add(() => this.applyElement(el, bindings), bindings.some(b => b.poly))
    }
    this.syncBlinkTimer()
    for (const e of this.execOnUpdate) add(() => this.runScript(e.src, e.el))
    for (const t of this.dynTooltips) add(() => this.updateDynamicTooltips([t]))
    if (index) {
      for (const el of this.annotEls) index.add(() => this.updateAnnotations([el]))
    }
  }

  applyChanges(changed, tick = false) {
    if (!this.updates) return this.applyBindings()
    this.updates.flush(changed, tick)
    this.syncBlinkTimer()
  }

  applyElement(el, bindings) {
    this.blinkList.delete(el)
    for (const b of bindings) {
      // Vega loads asynchronously and may not read its points on the first pass.
      if (this.updates && b.vegaPoints) {
        for (const tag of b.vegaPoints) this.getState(tag)
      }
      let vt = RETNOK
      if (b.tag !== undefined) vt = this.valorTagueado(b.tag, el)
      if (vt === RETNOK && b.attr !== 'color' && b.attr !== 'set' && b.attr !== 'script') continue
      try {
        this.applyOne(b, el, vt)
      } catch (e) {
        /* keep animating other elements */
      }
    }
    if (!this.blinkList.has(el) && this.blinkOpacity.has(el)) {
      const opacity = this.blinkOpacity.get(el)
      if (opacity === null) el.removeAttribute('opacity')
      else el.setAttribute('opacity', opacity)
      this.blinkOpacity.delete(el)
    }
  }

  syncBlinkTimer() {
    if (this.blinkList.size && !this.blinkTimer) this.startBlink()
    if (!this.blinkList.size && this.blinkTimer) {
      clearInterval(this.blinkTimer)
      this.blinkTimer = null
    }
  }

  applyOne(b, el, vt) {
    switch (b.attr) {
      case 'get':
        this.applyGet(b, el, vt)
        break
      case 'color':
        this.applyColor(b, el)
        break
      case 'bar': {
        let h = (b.initheight * (vt - b.min)) / (b.max - b.min)
        if (h < 0) h = 0
        if (h > b.initheight) h = b.initheight
        if (el.getAttribute('height') !== String(h)) el.setAttribute('height', h)
        this.blinkIfAlarmed(b.tag, el)
        break
      }
      case 'opac':
        el.style.opacity = (vt - b.min) / (b.max - b.min)
        this.blinkIfAlarmed(b.tag, el)
        break
      case 'rotate': {
        const bb = el.getBBox()
        const tcx =
          parseFloat(el.getAttributeNS(INKNS, 'transform-center-x') || el.getAttributeNS(null, 'inkscape:transform-center-x')) || 0
        const tcy =
          parseFloat(el.getAttributeNS(INKNS, 'transform-center-y') || el.getAttributeNS(null, 'inkscape:transform-center-y')) || 0
        const xcen = bb.x + bb.width / 2 + tcx
        const ycen = bb.y + bb.height / 2 - tcy
        const ang = ((vt - b.min) / (b.max - b.min)) * 360
        const transform = `${b.inittransform} rotate(${ang} ${xcen} ${ycen}) `
        if (el.getAttribute('transform') !== transform) el.setAttribute('transform', transform)
        this.blinkIfAlarmed(b.tag, el)
        break
      }
      case 'slider': {
        let v = vt
        if (v > b.max) v = b.max
        if (v < b.min) v = b.min
        const prop = (v - b.min) / (b.max - b.min)
        const transform = `${b.inittransform} translate(${prop * b.rangex} ${prop * b.rangey}) `
        if (el.getAttribute('transform') !== transform) el.setAttribute('transform', transform)
        this.blinkIfAlarmed(b.tag, el)
        break
      }
      case 'text':
        this.applyTextMap(b, el, vt)
        break
      case 'open':
        if (b.istag && b.poly) this.updatePlot(b, el, vt)
        break
      case 'script':
        // vega chart: re-render with current data each refresh
        if (b.updateChart) b.updateChart()
        else b.pendingUpdate = true
        break
      case 'set':
        if (b.tag === '#radar') {
          drawRadar(this, b, el)
          break
        }
        if (b.tag === '#arc') {
          drawArc(this, b, el)
          break
        }
        // #exec_on_update: re-run the script every refresh
        if (!this.editorPreview && b.tag === '#exec_on_update' && b.src) {
          try {
            // eslint-disable-next-line no-new-func
            new Function('thisobj', 'SVGDoc', b.src)(el, this.svgEl)
          } catch (e) {
            /* keep animating */
          }
        }
        break
      default:
        break
    }
  }

  // --- live trend plots ------------------------------------------------------
  fillAllPlots() {
    const seq = this.loadSeq
    const historySeq = this.historySeq
    this.plotBindings.forEach((b, i) => {
      // stagger the historian queries slightly
      setTimeout(() => {
        if (!this.disposed && seq === this.loadSeq && historySeq === this.historySeq)
          this.fillPlotHistory(b).catch(() => {}) // realtime samples still accumulate
      }, 200 * i)
    })
  }

  async fillPlotHistory(b, end = new Date()) {
    // members of valueJson / valueString: realtime samples only (the history is the parent's)
    if (parseJsonRef(b.tag) || parseStrRef(b.tag)) return
    let tag = b.tag
    if (/^\d+$/.test(tag)) tag = this.valueByKey.get(Number(tag))?.tag
    if (!tag) return
    const seq = this.loadSeq
    const historySeq = this.historySeq
    const begin = new Date(end.getTime() - b.windowSec * 1000)
    const hist = await opc.readHistory(tag, begin, end, OpcNamespaceMongodb, this.timeMachine)
    if (this.disposed || seq !== this.loadSeq || historySeq !== this.historySeq) return
    b.vals = hist.map((h) => typeof h.value === 'boolean' ? (h.value ? 0 : 1) : h.value)
    b.times = hist.map((h) => h.time)
    b.histLoaded = true
  }

  updatePlot(b, el, vt) {
    const now = this.tmTime?.getTime() ?? Date.now()
    if (!this.timeMachine) {
      b.vals.push(vt)
      b.times.push(now)
    }
    let bb
    try {
      bb = el.getBBox()
    } catch (e) {
      return
    }
    const right = bb.x + bb.width
    const top = bb.y
    const bottom = bb.y + bb.height
    const win = b.windowSec * 1000
    let pts = ''
    for (let k = b.vals.length - 1; k >= 0; k--) {
      const age = now - b.times[k]
      if (age < 0 || age > win) {
        b.vals.splice(k, 1)
        b.times.splice(k, 1)
        continue
      }
      const xx = right - (age / win) * bb.width
      let yy = bottom - ((b.vals[k] - b.plotValMin) / b.plotValSpan) * bb.height
      if (yy > bottom) yy = bottom
      if (yy < top) yy = top
      pts += xx.toFixed(2) + ' ' + yy.toFixed(2) + (k === 0 ? '' : ',')
    }
    b.poly.setAttribute('points', pts)
  }

  applyGet(b, el, vt) {
    const flags = this.getFlags(b.tag)
    if (!Object.is(vt, b.lastValue) || flags !== b.lastFlags || b.formatted === undefined) {
      b.formatted = b.txtOFFON !== undefined
        ? b.txtOFFON[vt === 0 ? 1 : 0]
        : this.interpretaFormatoC(b.formatoC, vt, flags)
      b.lastValue = vt
      b.lastFlags = flags
    }
    const target = el.firstElementChild?.nodeName === 'tspan' ? el.firstElementChild : el
    if (target.textContent !== b.formatted) target.textContent = b.formatted
    this.blinkIfAlarmed(b.tag, el, flags)
  }

  applyTextMap(b, el, vt) {
    if (!Array.isArray(b.map)) return
    const ft = this.getFlags(b.tag)
    const digital = (ft & 0x20) === 0
    let txt = ''
    for (const entry of b.map) {
      const poseq = entry.indexOf('=')
      const ch = entry.substring(0, 1)
      const thr = entry.substring(0, poseq)
      const rhs = entry.substring(poseq + 1)
      if (digital) {
        const val = parseInt(thr)
        if ((ft & 0x03) >= val || (ch === 'a' && ft & 0x100) || (ch === 'f' && ft & 0x80)) txt = rhs
      } else {
        const val = parseFloat(thr)
        if (vt >= val || (ch === 'a' && ft & 0x100) || (ch === 'f' && ft & 0x80)) txt = rhs
      }
    }
    const target = el.firstChild?.tagName === 'tspan' ? el.firstChild : el
    if (target.textContent !== txt) target.textContent = txt
    this.blinkIfAlarmed(b.tag, el)
  }

  applyColor(b, el) {
    if (!Array.isArray(b.list)) return
    let tag, vt, ft
    let match, next, value
    for (let j = 0; j < b.list.length; j++) {
      const entry = b.list[j]
      if (j === 0 || tag !== entry.tag) {
        tag = entry.tag
        vt = this.valorTagueado(tag, el)
        ft = this.getFlags(tag) ?? 0x20
        if (vt !== RETNOK) this.blinkIfAlarmed(tag, el, ft)
      }
      if (vt === RETNOK) continue
      const ch = entry.data
      const digital = (ft & 0x20) === 0
      const limit = entry.digitalLimit
      const matches = digital
        ? !isNaN(limit) && ((ft & 0x03) >= limit || (ft & 0x83) >= (limit | 0x80))
        : (ch === 'n' && ft & 0x800) || (ch === 'c' && ft & 0x1000) || vt >= entry.analogLimit
      if (matches || (ch === 'a' && ft & 0x100) || (ch === 'f' && ft & 0x80)) {
        // Last match wins. Only interpolate its colors, even for long ramps.
        match = entry
        next = digital ? null : b.list[j + 1]
        value = vt
      }
    }

    const attrib = match?.cattrib || ''
    const attribval = match?.cattribval
    const script = match?.cscript || ''
    if (attrib !== '') {
      if (el.getAttributeNS(null, attrib) !== attribval) el.setAttributeNS(null, attrib, attribval)
    } else if (script !== '') {
      // per-color inline script: reset to authored colors, then run the snippet
      // (e.g. $W.Animate(thisobj, ...)) with thisobj = element.
      if (el.style) {
        el.style.fill = b.initfill
        el.style.stroke = b.initstroke
      }
      this.runScript(script, el)
    } else if (el.style) {
      let fill = match?.cfill || ''
      let stroke = match?.cstroke || ''
      if (next) {
        fill = this.interpColor(fill, next.cfill, value, match.analogLimit, next.analogLimit)
        stroke = this.interpColor(stroke, next.cstroke, value, match.analogLimit, next.analogLimit)
      } else if (match && next !== null) {
        if (fill[0] === '@') fill = fill.slice(1)
        if (stroke[0] === '@') stroke = stroke.slice(1)
      }
      // CSSOM normalizes colors. Compare both the requested and serialized
      // values so scripts or other bindings can still change the same element.
      fill = fill || b.initfill
      stroke = stroke || b.initstroke
      if (fill !== b.lastFill || el.style.fill !== b.cssFill) {
        el.style.fill = fill
        b.lastFill = fill
        b.cssFill = el.style.fill
      }
      if (stroke !== b.lastStroke || el.style.stroke !== b.cssStroke) {
        el.style.stroke = stroke
        b.lastStroke = stroke
        b.cssStroke = el.style.stroke
      }
    }
  }

  interpColor(curr, next, vt, val, proxval) {
    if (next && next[0] === '@') {
      const a = curr[0] === '@' ? curr.substring(1) : curr
      const b = next.substring(1)
      const t = (vt - val) / (proxval - val)
      return rgbMix(a, b, t)
    }
    return curr[0] === '@' ? curr.slice(1) : curr
  }

  // --- blink -----------------------------------------------------------------
  blinkIfAlarmed(tag, el, f = this.getFlags(tag)) {
    if (f !== undefined && f & 0x100 && !(f & 0x400)) this.blinkList.add(el)
  }
  startBlink() {
    this.blinkOn = true
    this.blinkTimer = setInterval(() => {
      this.blinkOn = !this.blinkOn
      for (const el of this.blinkList) {
        if (!this.blinkOpacity.has(el)) this.blinkOpacity.set(el, el.getAttribute('opacity'))
        el.setAttribute('opacity', this.blinkOn ? 1 : 0.25)
      }
    }, 500)
  }

  // --- zoom / pan ------------------------------------------------------------
  toSvgPoint(clientX, clientY, ctm) {
    const pt = this.svgEl.createSVGPoint()
    pt.x = clientX
    pt.y = clientY
    return pt.matrixTransform(ctm || this.svgEl.getScreenCTM().inverse())
  }
  applyViewBox() {
    if (!this.svgEl) return
    const z = this.zoom
    this.svgEl.setAttribute('viewBox', `${z.x} ${z.y} ${z.w} ${z.h}`)
  }
  zoomPan(op, mul = 1) {
    const z = this.zoom
    const W = this.cfg.ScreenViewer_SVGMaxWidth
    switch (op) {
      case 'in':
        z.w *= 0.9
        z.h *= 0.9
        break
      case 'out':
        z.w *= 1.1
        z.h *= 1.1
        break
      case 'up':
        z.y += (mul * 20 * z.w) / W
        break
      case 'down':
        z.y -= (mul * 20 * z.w) / W
        break
      case 'left':
        z.x += (mul * 30 * z.w) / W
        break
      case 'right':
        z.x -= (mul * 30 * z.w) / W
        break
      case 'center':
        this.zoom = this.fitZoom ? { ...this.fitZoom } : { x: 0, y: 0, w: this.cfg.ScreenViewer_SVGMaxWidth, h: this.cfg.ScreenViewer_SVGMaxHeight }
        this.applyViewBox()
        return
      default:
        break
    }
    this.applyViewBox()
  }
  wheelZoom(ev) {
    const ctm = this.svgEl.getScreenCTM().inverse()
    const p = this.toSvgPoint(ev.clientX, ev.clientY, ctm)
    const z = this.zoom
    const factor = ev.deltaY < 0 ? 0.95 : 1.05
    const w = z.w
    const h = z.h
    z.w *= factor
    z.h *= factor
    z.x += (w - z.w) * ((p.x - z.x) / w)
    z.y += (h - z.h) * ((p.y - z.y) / h)
    this.applyViewBox()
  }

  setBackground(color) {
    if (this.svgEl) this.svgEl.style.backgroundColor = color
    if (this.container) this.container.style.backgroundColor = color
  }

  // --- lifecycle -------------------------------------------------------------
  stop() {
    this.stopStream()
    this.updates = null
    this.previewScripts?.dispose()
    this.previewScripts = null
    clearTimeout(this.refreshTimer)
    clearInterval(this.blinkTimer)
    clearInterval(this.pinnedTimer)
    for (const timer of this.inhibitedTimers) clearTimeout(timer)
    this.inhibitedTimers.clear()
    this.inhibitedUntil = 0
    this.inhibitedUntilByKey.clear()
    this.refreshTimer = null
    this.blinkTimer = null
    this.blinkList.clear()
    this.blinkOpacity.clear()
    this.pinnedTimer = null
  }
  dispose() {
    this.disposed = true
    this.stop()
    this.preview.dispose()
    this.pinnedPanel.dispose()
    this.alarmBox.dispose()
    this.clearHighlight()
    if (this.container) this.container.innerHTML = ''
  }
}
