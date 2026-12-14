// Preview code runs in a separate JS VM. Only JSON values cross the bridge.
// Never pass a browser object, DOM node, request function or engine to guest code.
import { newQuickJSWASMModuleFromVariant } from 'quickjs-emscripten-core'
import variant from '@jitl/quickjs-singlefile-browser-release-sync'

const visual = new Set([
  'display', 'visibility', 'opacity', 'fill', 'fill-opacity', 'stroke', 'stroke-opacity',
  'stroke-width', 'stroke-dasharray', 'stroke-dashoffset', 'transform', 'cursor',
  'font-size', 'font-weight', 'text-anchor', 'x', 'y', 'cx', 'cy', 'r', 'rx', 'ry',
  'width', 'height', 'd', 'points',
])

// This source is evaluated only inside QuickJS.
const bootstrap = `
  const call = (...args) => JSON.parse(bridge(JSON.stringify(args)))
  function node(id) {
    if (id == null) return null
    const properties = prefix => new Proxy({}, {
      get: (_, key) => call('read', id, prefix + key),
      set: (_, key, value) => { call('write', id, prefix + key, String(value)); return true }
    })
    return {
      id, style: properties('style:'), dataset: properties('data:'),
      getAttribute: key => call('read', id, key),
      setAttribute: (key, value) => call('write', id, key, String(value)),
      getAttributeNS: (_, key) => call('read', id, key),
      setAttributeNS: (_, key, value) => call('write', id, key, String(value)),
      get textContent() { return call('read', id, 'textContent') },
      set textContent(value) { call('write', id, 'textContent', String(value)) },
      getElementById: key => node(call('lookup', key))
    }
  }
  const SVGDoc = node(''), document = SVGDoc, window = globalThis
  const ShowHideTranslate = (target, x = 0, y = 0) =>
    call('toggle', typeof target === 'string' ? target : target.id, x, y)
  window.ShowHideTranslate = ShowHideTranslate
  const values = field => new Proxy({}, { get: (_, key) => call(field, key) })
  const V = values('value'), F = values('flags'), S = values('string'), T = values('time')
  const $V = tag => call('value', tag), $S = (tag, path) => call('str', tag, path)
  const $J = (tag, path) => call('json', tag, path)
  const WebSAGE = { V, F, S, T, getValue: $V, getFlags: tag => call('flags', tag),
    getJson: $J, getStr: $S, valorTagueado: $V }
  const $W = WebSAGE
`

export async function createPreviewScripts(engine) {
  const module = await newQuickJSWASMModuleFromVariant(variant)
  const vm = module.newContext()
  vm.runtime.setMemoryLimit(16 * 1024 * 1024)
  vm.runtime.setMaxStackSize(512 * 1024)
  let deadline
  vm.runtime.setInterruptHandler(() => performance.now() > deadline)
  let current
  function access([op, id, key, value]) {
    if (typeof id !== 'string' && typeof id !== 'number') return
    switch (op) {
      case 'value': return engine.getValue(id)
      case 'flags': return engine.getFlags(id)
      case 'string': return engine.getState(id)?.valueStr
      case 'time': return engine.getState(id)?.alarmTime
      case 'json': return engine.getJson(id, key ?? undefined)
      case 'str': return engine.getStr(id, key ?? undefined)
    }
    const el = id === '' ? engine.svgEl : id === nullId ? current : engine.svgEl.getElementById(id)
    if (!el || el.namespaceURI !== 'http://www.w3.org/2000/svg') return
    if (op === 'lookup') return id
    if (op === 'toggle') return engine.showHideTranslate(el, Number(key), Number(value))
    if (typeof key !== 'string') return
    const style = key.startsWith('style:')
    const data = key.startsWith('data:')
    const name = style || data ? key.slice(key.indexOf(':') + 1).replace(/[A-Z]/g, c => '-' + c.toLowerCase()) : key
    const attr = data ? 'data-' + name : name
    if (op === 'read') {
      if (key === 'textContent') return el.textContent
      return style ? el.style.getPropertyValue(name) : el.getAttribute(attr)
    }
    if (op !== 'write' || typeof value !== 'string') return
    if (key === 'textContent' && ['text', 'tspan', 'title', 'desc'].includes(el.localName)) {
      el.textContent = value
    } else if (data && /^[a-z0-9-]+$/.test(name)) {
      el.setAttribute(attr, value)
    } else if (visual.has(name) && /^[\w #.,%()+-]*$/.test(value) && !/url/i.test(value)) {
      if (style) el.style.setProperty(name, value)
      else el.setAttribute(name, value)
    }
  }
  const nullId = '\u0000current'
  const bridge = vm.newFunction('bridge', arg => {
    const result = access(JSON.parse(vm.getString(arg)))
    return vm.newString(JSON.stringify(result ?? null))
  })
  vm.setProp(vm.global, 'bridge', bridge)
  bridge.dispose()

  function evaluate(source) {
    deadline = performance.now() + 50
    const result = vm.evalCode(source)
    if (result.error) {
      result.error.dispose()
      engine.onStatus('Preview script stopped or unsupported')
      return
    }
    const value = result.value
    try {
      if (['number', 'boolean', 'string'].includes(vm.typeof(value))) return vm.dump(value)
    } finally {
      value.dispose()
    }
  }
  evaluate(bootstrap)
  return {
    run(source, el, expression = false, event) {
      current = el
      const id = JSON.stringify(el?.id || nullId)
      const evt = event ? JSON.stringify({ type: event.type, key: event.key, button: event.button }) : 'null'
      const body = expression ? 'return (' + source + ')' : source
      return evaluate('(function(thisobj,evt){' + body + '\n})(node(' + id + '),' + evt + ')')
    },
    dispose: () => vm.dispose(),
  }
}
