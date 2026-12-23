'use strict'

// Integration test of the equipment model editor against PostgreSQL. It needs
// a disposable database made with sql/create_tables.sql, reached through the
// libpq variables of the server's role, for example
//   PGHOST=127.0.0.1 PGPORT=55432 PGUSER=json_scada PGPASSWORD=json_scada \
//   PGDATABASE=json_scada JS_TEST_EQUIPMENT_MODELS=1 node --test app/services/equipment-models.test.js
// It creates and drops the model eqtest and the tags EQTEST_*.

const assert = require('node:assert/strict')
const { after, before, test } = require('node:test')
const { Pool } = require('pg')
const models = require('./equipment-models')

const skip = process.env.JS_TEST_EQUIPMENT_MODELS !== '1' && 'set JS_TEST_EQUIPMENT_MODELS=1 and a disposable database'

test('templates are listed as specifications without instances', async () => {
  const templates = await models.listTemplates()
  assert.ok(templates.some((t) => t.name === 'power_transformer'))
  assert.ok(templates.every((t) => t.attributes.length && !t.instances.length))
})

test('PostgreSQL', { skip }, async (t) => {
  const pool = new Pool()
  const spec = () => ({
    name: 'eqtest', schema: 'models', version: 1,
    properties: [{ name: 'rated', type: 'number' }],
    attributes: [
      { name: 'mw', unit: 'MW' },
      { name: 'oil', required: false },
      { name: 'loading', expression: 'mw / rated * 100' },
    ],
    instances: [{ assetId: 'EQTEST_A', properties: { rated: 50 }, bindings: { mw: 'EQTEST_A_MW', oil: 'EQTEST_A_OIL' } }],
  })
  const clean = async () => {
    await pool.query("DELETE FROM realtime_data WHERE tag LIKE 'EQTEST\\_%'")
    await pool.query(`DROP VIEW IF EXISTS models.eqtest_dependent, models.eqtest_history, models.eqtest_realtime,
      models.eqtest_1h, models.eqtest_assets, models.eqtest_model`)
  }
  before(async () => {
    await clean()
    for (const tag of ['EQTEST_A_MW', 'EQTEST_A_OIL', 'EQTEST_B_MW'])
      await pool.query('INSERT INTO realtime_data VALUES ($1, now(), $2)',
        [tag, { value: 25, invalid: false, type: 'analog', unit: 'MW', origin: 'supervised' }])
  })
  after(async () => {
    await clean()
    await pool.end()
  })
  const views = async () => (await pool.query(
    "SELECT viewname FROM pg_views WHERE viewname LIKE 'eqtest%' ORDER BY 1")).rows.map((r) => r.viewname)
  let current

  await t.test('validation reports errors, and tag issues of a valid model', async () => {
    const bad = await models.validate(pool, { ...spec(), name: 'Bad Name' })
    assert.equal(bad.valid, false)
    assert.equal(bad.errors[0].path, 'name')
    const good = await models.validate(pool, spec())
    assert.equal(good.valid, true)
    assert.ok(good.tagIssues.some((i) => /no history/.test(i.message)))
  })

  await t.test('preview runs without deploying', async () => {
    const r = await models.preview(pool, spec(), { view: 'realtime' })
    assert.equal(r.rows[0].loading, 50)
    assert.deepEqual(await views(), [])
    await assert.rejects(models.preview(pool, spec(), { view: 'x' }), models.ModelError)
  })

  await t.test('the dry run changes nothing and the deployment creates the views', async () => {
    const plan = await models.deploy(pool, spec(), null, false)
    assert.equal(plan.action, 'create')
    assert.deepEqual(plan.blockers, [])
    assert.deepEqual(await views(), [])
    await models.deploy(pool, spec(), null, true)
    assert.deepEqual(await views(), ['eqtest_assets', 'eqtest_history', 'eqtest_model', 'eqtest_realtime'])
    current = await models.getModel(pool, 'models', 'eqtest')
    assert.equal(current.model.version, 1)
    assert.ok((await models.listModels(pool)).some((m) => m.name === 'eqtest' && m.instances === 1))
    const { rows } = await pool.query("SELECT has_table_privilege('grafana', 'models.eqtest_realtime', 'SELECT') AS yes, has_table_privilege('grafana', 'models.eqtest_model', 'SELECT') AS spec")
    assert.deepEqual(rows[0], { yes: true, spec: false })
  })

  await t.test('new assets are proposed from the tag names', async () => {
    const { proposals } = await models.findInstances(pool, spec())
    // other tags of the database may follow the same naming
    const own = proposals.filter((p) => p.assetId.startsWith('EQTEST_'))
    assert.deepEqual(own.map((p) => [p.assetId, p.complete]), [['EQTEST_B', true]])
  })

  await t.test('an existing model is not overwritten without its revision', async () => {
    await assert.rejects(models.deploy(pool, spec(), null, true), /already deployed/)
    await assert.rejects(models.deploy(pool, spec(), 'other', true), /changed by someone else/)
  })

  await t.test('redeploying unchanged keeps the version, a change increments it', async () => {
    const same = await models.deploy(pool, current.model, current.revision, true)
    assert.deepEqual([same.unchanged, same.version], [true, 1])
    const old = current.revision
    const next = { ...current.model, aggregates: ['1h'] }
    const r = await models.deploy(pool, next, old, true)
    assert.deepEqual([r.unchanged, r.version, r.action], [false, 2, 'update'])
    assert.ok((await views()).includes('eqtest_1h'))
    await assert.rejects(models.deploy(pool, next, old, true), /changed by someone else/)
    current = await models.getModel(pool, 'models', 'eqtest')
  })

  await t.test('a removed attribute recreates the views and keeps their grants and options', async () => {
    await pool.query('GRANT SELECT ON models.eqtest_history TO PUBLIC')
    await pool.query('ALTER VIEW models.eqtest_model SET (security_barrier = true)')
    const next = structuredClone(current.model)
    next.attributes = next.attributes.filter((a) => a.name !== 'oil')
    delete next.instances[0].bindings.oil
    const r = await models.deploy(pool, next, current.revision, true)
    assert.equal(r.action, 'recreate')
    assert.ok(!r.notes.some((n) => /GRANT/.test(n))) // restored by the deployment itself
    const { rows } = await pool.query("SELECT relacl::text AS acl FROM pg_class WHERE relname = 'eqtest_history'")
    assert.match(rows[0].acl, /[{,]=r\//)
    current = await models.getModel(pool, 'models', 'eqtest')
    await pool.query('ALTER VIEW models.eqtest_model SET (security_barrier = true)')
    await models.deploy(pool, { ...current.model, description: 'x' }, current.revision, true)
    const opt = await pool.query("SELECT reloptions FROM pg_class WHERE relname = 'eqtest_model'")
    assert.deepEqual(opt.rows[0].reloptions, ['security_barrier=true'])
    current = await models.getModel(pool, 'models', 'eqtest')
  })

  await t.test('dependent views block a recreation and a deletion, which change nothing', async () => {
    await pool.query('CREATE VIEW models.eqtest_dependent AS SELECT * FROM models.eqtest_realtime')
    const next = structuredClone(current.model)
    next.properties = []
    next.attributes = next.attributes.filter((a) => a.name !== 'loading')
    next.instances[0].properties = {}
    const plan = await models.deploy(pool, next, current.revision, false)
    assert.match(plan.blockers[0], /eqtest_dependent depends on/)
    await assert.rejects(models.deploy(pool, next, current.revision, true), models.ModelError)
    const before = await views()
    await assert.rejects(models.remove(pool, 'models', 'eqtest', current.revision), /depend/)
    assert.deepEqual(await views(), before)
    await pool.query('DROP VIEW models.eqtest_dependent')
  })

  await t.test('deleting drops every view of the model', async () => {
    await assert.rejects(models.remove(pool, 'models', 'eqtest', 'old'), models.ModelError)
    await models.remove(pool, 'models', 'eqtest', current.revision)
    assert.deepEqual(await views(), [])
  })
})
