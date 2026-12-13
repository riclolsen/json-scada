'use strict'

// Unit tests of the camera driver helpers (node --test)

const test = require('node:test')
const assert = require('node:assert/strict')
const http = require('http')
const crypto = require('crypto')
const Log = require('../simple-logger')
const U = require('../camera-utils')

Log.levelCurrent = -1 // silence driver logs

test('parseLocalBind', async (t) => {
  const bind = (s) => U.parseLocalBind({ ipAddressLocalBind: s })
  await t.test('ip:port binds to that address', () =>
    assert.deepEqual(bind('127.0.0.1:9001'), { host: '127.0.0.1', port: 9001 }))
  await t.test('bare port, 0.0.0.0 and * listen on all interfaces', () => {
    assert.deepEqual(bind('9002'), { host: '', port: 9002 })
    assert.deepEqual(bind('0.0.0.0:9003'), { host: '', port: 9003 })
    assert.deepEqual(bind('*:9004'), { host: '', port: 9004 })
  })
  await t.test('IPv6 with and without brackets', () => {
    assert.deepEqual(bind('[::1]:9005'), { host: '::1', port: 9005 })
    assert.deepEqual(bind('::1:9006'), { host: '::1', port: 9006 })
  })
  await t.test('hostnames and surrounding spaces', () =>
    assert.deepEqual(bind(' localhost:9007 '), { host: 'localhost', port: 9007 }))
  await t.test('invalid values are rejected', () => {
    for (const s of ['', '127.0.0.1', '127.0.0.1:0', '127.0.0.1:65536', 'host:abc', '1.2.3.4:90x'])
      assert.equal(bind(s), null, s)
    assert.equal(U.parseLocalBind({}), null)
    assert.equal(U.parseLocalBind({ ipAddressLocalBind: 9001 }), null)
  })
})

test('parseFfmpegOptions', async (t) => {
  const parse = (options) => U.parseFfmpegOptions({ name: 'T', options })
  await t.test('defaults when empty or missing', () => {
    const expected = { input: [], output: ['-r', '30', '-s', '320x240'] }
    assert.deepEqual(parse(undefined), expected)
    assert.deepEqual(parse('  '), expected)
  })
  await t.test('user output options are merged over the defaults', () =>
    assert.deepEqual(parse('{"-r": 25, "-b:v": "800k"}').output,
      ['-r', '25', '-s', '320x240', '-b:v', '800k']))
  await t.test('null or false removes a default, "" or true is a bare flag', () =>
    assert.deepEqual(parse('{"-s": null, "-r": false, "-an": "", "-dn": true}').output,
      ['-an', '-dn']))
  await t.test('inputOptions go to the input arguments', () =>
    assert.deepEqual(parse('{"inputOptions": {"-rtsp_transport": "tcp", "-timeout": 5000000}}'),
      { input: ['-rtsp_transport', 'tcp', '-timeout', '5000000'], output: ['-r', '30', '-s', '320x240'] }))
  await t.test('single-quoted legacy pseudo-JSON is accepted', () =>
    assert.deepEqual(parse("{'-r': 15, '-s': '640x480'}").output, ['-r', '15', '-s', '640x480']))
  await t.test('invalid JSON or non-object falls back to defaults', () => {
    for (const s of ['{bad', '[1,2]', '42', 'null'])
      assert.deepEqual(parse(s).output, ['-r', '30', '-s', '320x240'], s)
  })
  await t.test('invalid keys and values are ignored', () => {
    const r = parse('{"r": 10, "-x": {"a": 1}, "-y": [1], "inputOptions": "tcp"}')
    assert.deepEqual(r, { input: [], output: ['-r', '30', '-s', '320x240'] })
  })
})

test('injectCredentials and maskUrl', async (t) => {
  await t.test('credentials are added when the URL has none', () =>
    assert.equal(U.injectCredentials('rtsp://cam/s1', { username: 'ad min', password: 'p@ss' }),
      'rtsp://ad%20min:p%40ss@cam/s1'))
  await t.test('existing credentials are kept', () =>
    assert.equal(U.injectCredentials('rtsp://u:p@cam/s1', { username: 'x', password: 'y' }),
      'rtsp://u:p@cam/s1'))
  await t.test('no username leaves the URL unchanged', () =>
    assert.equal(U.injectCredentials('rtsp://cam/s1', {}), 'rtsp://cam/s1'))
  await t.test('invalid URLs pass through', () => {
    assert.equal(U.injectCredentials('not a url', { username: 'u' }), 'not a url')
    assert.equal(U.maskUrl('not a url'), 'not a url')
  })
  await t.test('maskUrl hides user and password', () => {
    assert.equal(U.maskUrl('rtsp://user:secret@cam:554/s1'), 'rtsp://****:****@cam:554/s1')
    assert.equal(U.maskUrl('http://cam/onvif'), 'http://cam/onvif')
  })
})

test('parseAuthChallenges', () => {
  const c = U.parseAuthChallenges(
    'Digest realm="cam, one", qop="auth,auth-int", algorithm=SHA-256, nonce="n1", ' +
      'Digest realm="r2", algorithm=MD5, nonce="n\\"2", Basic realm="b"')
  assert.equal(c.length, 3)
  assert.deepEqual(c[0], { scheme: 'digest', params: { realm: 'cam, one', qop: 'auth,auth-int', algorithm: 'SHA-256', nonce: 'n1' } })
  assert.deepEqual(c[1], { scheme: 'digest', params: { realm: 'r2', algorithm: 'MD5', nonce: 'n"2' } })
  assert.deepEqual(c[2], { scheme: 'basic', params: { realm: 'b' } })
  assert.deepEqual(U.parseAuthChallenges(''), [])
})

// HTTP server answering 401 with the given challenges and checking the
// client's Basic/Digest credentials (user admin, password se"cret)
function authServer(challenges) {
  const USER = 'admin'
  const PASS = 'se"cret'
  const nonce = crypto.randomBytes(8).toString('hex')
  const seen = []
  const server = http.createServer((req, res) => {
    const auth = req.headers.authorization || ''
    seen.push(auth)
    if (auth.startsWith('Basic ')) {
      if (Buffer.from(auth.slice(6), 'base64').toString() === `${USER}:${PASS}`) return res.end('ok')
    } else if (auth.startsWith('Digest ')) {
      const p = {}
      for (const m of auth.slice(7).matchAll(/(\w+)=(?:"([^"]*)"|([^,\s]*))/g)) p[m[1]] = m[2] ?? m[3]
      const algo = (p.algorithm || 'MD5').toUpperCase()
      const H = (s) => crypto.createHash(algo.startsWith('SHA-256') ? 'sha256' : 'md5').update(s).digest('hex')
      let ha1 = H(`${USER}:${p.realm}:${PASS}`)
      if (algo.endsWith('-SESS')) ha1 = H(`${ha1}:${nonce}:${p.cnonce}`)
      const ha2 = H(`GET:${req.url}`)
      const expected = p.qop
        ? H(`${ha1}:${nonce}:${p.nc}:${p.cnonce}:${p.qop}:${ha2}`)
        : H(`${ha1}:${nonce}:${ha2}`)
      if (p.uri === req.url && p.nonce === nonce && p.response === expected) return res.end('ok')
    }
    res.statusCode = 401
    res.setHeader('WWW-Authenticate', challenges.map((c) => c.replace('{nonce}', nonce)))
    res.end()
  })
  return new Promise((resolve) =>
    server.listen(0, '127.0.0.1', () =>
      resolve({ server, seen, url: `http://127.0.0.1:${server.address().port}/snap.jpg?ch=1` })))
}

test('fetchWithAuth', async (t) => {
  const get = async (challenges, user = 'admin', pass = 'se"cret') => {
    const s = await authServer(challenges)
    try {
      const r = await U.fetchWithAuth(s.url, user, pass, 2000)
      return { status: r.status, body: await r.text(), seen: s.seen }
    } finally {
      s.server.close()
    }
  }

  await t.test('digest MD5 with qop=auth', async () => {
    const r = await get(['Digest realm="cam", qop="auth", nonce="{nonce}", opaque="o1"'])
    assert.equal(r.status, 200)
    assert.match(r.seen[1], /opaque="o1"/)
  })
  await t.test('digest without qop (RFC 2069)', async () =>
    assert.equal((await get(['Digest realm="cam", nonce="{nonce}"'])).status, 200))
  await t.test('digest MD5-sess', async () =>
    assert.equal((await get(['Digest realm="cam", qop="auth", algorithm=MD5-sess, nonce="{nonce}"'])).status, 200))
  await t.test('SHA-256 is preferred when several challenges are offered', async () => {
    const r = await get([
      'Digest realm="cam", qop="auth", algorithm=MD5, nonce="{nonce}"',
      'Digest realm="cam", qop="auth,auth-int", algorithm=SHA-256, nonce="{nonce}"',
      'Basic realm="cam"',
    ])
    assert.equal(r.status, 200)
    assert.match(r.seen[1], /algorithm=SHA-256/)
    assert.match(r.seen[1], /qop=auth,/)
  })
  await t.test('basic auth', async () => {
    const r = await get(['Basic realm="cam"'])
    assert.equal(r.status, 200)
    assert.match(r.seen[1], /^Basic /)
  })
  await t.test('only auth-int or unknown algorithms falls back to basic', async () =>
    assert.equal((await get([
      'Digest realm="cam", qop="auth-int", nonce="{nonce}"',
      'Digest realm="cam", algorithm=SHA-512-256, nonce="{nonce}"',
      'Basic realm="cam"',
    ])).status, 200))
  await t.test('wrong password returns the 401', async () =>
    assert.equal((await get(['Digest realm="cam", qop="auth", nonce="{nonce}"'], 'admin', 'bad')).status, 401))
  await t.test('no username: no retry with credentials', async () => {
    const r = await get(['Basic realm="cam"'], '')
    assert.equal(r.status, 401)
    assert.equal(r.seen.length, 1)
  })
})
