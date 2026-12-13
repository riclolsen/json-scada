'use strict'

const { test } = require('node:test')
const assert = require('node:assert/strict')
const { Client } = require('ldapts')
const ldap = require('./ldap')
const config = require('../config/auth.config')

const base = 'dc=example,dc=org'
const settings = {
  enabled: false,
  url: 'ldaps://dc.example.org',
  bindDN: 'cn=reader,' + base,
  bindCredentials: 'service-test',
  searchBase: base,
  searchFilter: '(|(sAMAccountName={{username}})(cn={{username}}))',
  attributes: { username: 'sAMAccountName', email: 'mail', displayName: 'cn' },
  groupSearchBase: '',
  groups: [{ dn: 'CN=Operators,' + base, role: 'operator' }],
  defaultRole: 'user',
  maxSessionHours: 1,
  rejectUnauthorized: true,
}

test('only settings are persisted and the password stays server-side', () => {
  const saved = ldap.draft(
    { ...settings, testPassword: 'temporary', tlsOptions: { key: 'unused' } },
    config.ldap
  )
  assert.equal(saved.testPassword, undefined)
  assert.equal(saved.tlsOptions, undefined)
  const previous = ldap.runtime(saved)
  const form = ldap.publicSettings(previous)
  assert.equal(form.passwordSet, true)
  assert.equal(form.bindCredentials, undefined)
  assert.equal(form.tlsOptions, undefined)
  assert.equal(
    ldap.draft(form, previous).bindCredentials,
    settings.bindCredentials
  )
  for (const change of [
    { url: 'ldap://other' },
    { bindDN: 'cn=other' },
    { rejectUnauthorized: false },
  ])
    assert.throws(
      () => ldap.draft({ ...form, ...change }, previous),
      ldap.LdapError
    )
  assert.equal(
    ldap.draft({ ...form, bindDN: '' }, previous).bindCredentials,
    ''
  )
})

test('an inherited startup password is never copied into the database', () => {
  const startup = {
    ...config.ldap,
    url: settings.url,
    bindDN: settings.bindDN,
    bindCredentials: 'startup',
  }
  const saved = ldap.draft({ ...settings, bindCredentials: '' }, startup)
  assert.equal(saved.useStartupPassword, true)
  assert.equal(saved.bindCredentials, '')
  assert.equal(ldap.runtime(saved).bindCredentials, '') // configured endpoint differs
})

test('reject invalid drafts before binding', () => {
  for (const change of [
    { url: 'https://example.org' },
    { url: 'ldap://a:b@example.org' },
    { searchFilter: '(uid=*)' },
    { searchFilter: '(uid={{username}}' },
    { maxSessionHours: 0 },
    { enabled: 'false' },
    { groups: [...settings.groups, ...settings.groups] },
  ])
    assert.throws(
      () => ldap.draft({ ...settings, ...change }, config.ldap),
      ldap.LdapError
    )
})

test('a disabled draft supports a service check and a read-only account test', async (t) => {
  const s = ldap.runtime(ldap.draft(settings, config.ldap))
  const bind = t.mock.method(Client.prototype, 'bind', async () => {})
  const unbind = t.mock.method(Client.prototype, 'unbind', async () => {})
  const entry = {
    dn: 'cn=Alice,' + base,
    samaccountname: 'alice',
    memberof: 'cn=operators,' + base,
  }
  const search = t.mock.method(Client.prototype, 'search', async () => ({
    searchEntries: [entry],
  }))
  assert.equal(await ldap.connect(s), undefined)
  assert.equal(search.mock.calls[0].arguments[1].scope, 'base')
  assert.equal(bind.mock.callCount(), 1)
  await assert.rejects(ldap.connect(s, 'alice', ''), ldap.LdapError)
  assert.equal(bind.mock.callCount(), 1)
  const result = await ldap.connect(s, 'a*', 'test')
  assert.deepEqual(result.roles, ['user', 'operator'])
  assert.equal(result.username, 'alice')
  assert.deepEqual(bind.mock.calls[2].arguments, [entry.dn, 'test'])
  assert.equal(
    search.mock.calls[1].arguments[1].filter,
    '(|(sAMAccountName=a\\2a)(cn=a\\2a))'
  )
  search.mock.mockImplementation(async () => ({
    searchEntries: [entry, entry],
  }))
  await assert.rejects(ldap.connect(s, 'alice', 'test'), /Multiple users/)
  assert.equal(bind.mock.callCount(), 4)
  assert.equal(unbind.mock.callCount(), 3)
})
