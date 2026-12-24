// Settings of the Unified Namespace publisher (src/uns-publisher), edited in the
// Equipment Models page. They are an ordinary protocol connection and driver
// instance of the MQTT-UNS driver, saved through the same auth/* routes as the
// Admin page, which also restarts the service after a change.

const DRIVER = 'MQTT-UNS'

// Defaults of the "options" JSON: keep in step with src/uns-publisher/lib/options.js
export const OPTION_DEFAULTS = {
  pollIntervalMs: 1000,
  telemetryRetain: true,
  heartbeatSeconds: 0,
  spoolMaxMB: 512,
  spoolMaxHours: 72,
  replayMessagesPerSecond: 500,
}

const CONNECTION_DEFAULTS = {
  protocolDriver: DRIVER,
  protocolDriverInstanceNumber: 1,
  name: 'UNS',
  description: 'Unified Namespace publisher',
  enabled: true,
  commandsEnabled: false,
  autoCreateTags: false,
  endpointURLs: [],
  publishTopicRoot: '',
  topics: [],
  clientId: '',
  username: '',
  password: '',
  useSecurity: false,
  chainValidation: true,
  rootCertFilePath: '',
  localCertFilePath: '',
  privateKeyFilePath: '',
  passphrase: '',
  options: '',
}

async function api(route, body) {
  const res = await fetch('/Invoke/auth/' + route, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body || {}),
  })
  const json = await res.json().catch(() => ({}))
  if (!res.ok || json.error) throw new Error(json.error || json.message || 'HTTP ' + res.status)
  return json
}

const number = (v) => Number(v?.$numberDouble ?? v)

const own = (list) => (list || []).filter((x) => x.protocolDriver === DRIVER)

export async function loadPublishers() {
  const [connections, instances] = await Promise.all([
    api('listProtocolConnections'), api('listProtocolDriverInstances'),
  ])
  return { connections: own(connections), instances: own(instances) }
}

// Service states, apart because the server can take seconds to ask for them.
export const loadServices = async () => own((await api('listDriverProcessStatus')).statuses)

export const instanceOf = (list, connection) =>
  list.find((x) => number(x.protocolDriverInstanceNumber) === number(connection?.protocolDriverInstanceNumber))

// The options of a connection over the defaults, or null when they are not JSON.
export function readOptions(connection) {
  const text = connection?.options
  if (typeof text !== 'string' || text.trim() === '') return { ...OPTION_DEFAULTS }
  try {
    const given = JSON.parse(text)
    return given && typeof given === 'object' && !Array.isArray(given) ? { ...OPTION_DEFAULTS, ...given } : null
  } catch {
    return null
  }
}

// Only what differs from the defaults is stored.
export const writeOptions = (options) => {
  const set = Object.entries(options).filter(([k, v]) => v !== '' && v !== null && v !== OPTION_DEFAULTS[k])
  return set.length ? JSON.stringify(Object.fromEntries(set)) : ''
}

export const newPublisher = () => ({ ...CONNECTION_DEFAULTS, endpointURLs: [], topics: [] })

export const validUrl = (v) => /^(mqtts?|wss?):\/\/[^\s/]+(\/\S*)?$/.test(v)
export const validEnterprise = (v) => !!v && !/[+#]|^\/|\/$|\/\/|^\$/.test(v)

export async function savePublisher(form, instances) {
  let connection = form
  if (!connection._id) {
    const { _id } = await api('createProtocolConnection')
    // the server chose its number
    const created = (await api('listProtocolConnections')).find((c) => c._id === _id)
    connection = { ...form, _id, protocolConnectionNumber: number(created.protocolConnectionNumber) }
  }
  let result
  try {
    result = await api('updateProtocolConnection', connection)
  } catch (e) {
    if (!form._id) await api('deleteProtocolConnection', { _id: connection._id }).catch(() => {})
    throw e
  }
  if (!instanceOf(instances, connection)) {
    const { _id } = await api('createProtocolDriverInstance')
    await api('updateProtocolDriverInstance', {
      _id,
      protocolDriver: DRIVER,
      protocolDriverInstanceNumber: number(connection.protocolDriverInstanceNumber),
      enabled: true,
      logLevel: 1,
      nodeNames: [], // any node: one is active at a time
    })
  }
  return result
}

// op: start, stop or restart
export const controlPublisher = (op, connection) =>
  api(op + 'ProtocolDriverInstance', {
    protocolDriver: DRIVER,
    protocolDriverInstanceNumber: number(connection.protocolDriverInstanceNumber),
  })

// Last segment of an asset's topic when it has no unsName: a display copy of
// unsNameOf in src/mcp-json-scada-db/src/jsonscada/data-model.ts.
const defaultName = (assetId) =>
  assetId.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase()
    .replace(/[^a-z0-9_-]+/g, '_').replace(/^[_-]+/, '').slice(0, 64)

export const topicOf = (instance) =>
  instance.unsPath ? instance.unsPath + '/' + (instance.unsName ?? defaultName(instance.assetId)) : ''

export const validPath = (v) =>
  !!v && v.split('/').length <= 8 && v.split('/').every((s) => /^[a-z0-9][a-z0-9_-]{0,63}$/.test(s))
