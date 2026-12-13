/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

'use strict'

const { Client, Filter, FilterParser, DN } = require('ldapts')
const config = require('../config/auth.config')
const db = require('../models')

class LdapError extends Error {}
const key = 'ldap'

async function current() {
  const saved = await db.systemSetting.collection.findOne(
    { key },
    { readPreference: 'primary' }
  )
  return saved ? runtime(saved) : config.ldap
}

function sameAccount(settings, previous) {
  return (
    previous.url === settings.url &&
    previous.bindDN === settings.bindDN &&
    (previous.tlsOptions.rejectUnauthorized !== false) ===
      settings.rejectUnauthorized
  )
}

function runtime(saved) {
  // Keep deployment secrets in the environment when no replacement was entered.
  const inherited = saved.useStartupPassword && sameAccount(saved, config.ldap)

  return {
    ...saved,
    bindCredentials:
      inherited ? config.ldap.bindCredentials : saved.bindCredentials,
    tlsOptions: {
      ...config.ldap.tlsOptions,
      rejectUnauthorized: saved.rejectUnauthorized,
    },
    groupMapping: Object.fromEntries(
      saved.groups.map(({ dn, role }) => [dn.toLowerCase(), role])
    ),
  }
}

function publicSettings(s) {
  // Never offer the shipped public demo directory as a test destination.
  if (!s.key && !s.enabled && s.url === 'ldap://ldap.forumsys.com:389') {
    s = {
      ...s,
      url: '',
      bindDN: '',
      bindCredentials: '',
      searchBase: '',
      groupSearchBase: '',
      groupMapping: {},
    }
  }
  const {
    enabled,
    url,
    bindDN,
    searchBase,
    searchFilter,
    groupSearchBase,
    defaultRole,
    maxSessionHours,
  } = s
  const { username, email, displayName } = s.attributes
  return {
    enabled,
    url,
    bindDN,
    searchBase,
    searchFilter,
    groupSearchBase,
    defaultRole,
    maxSessionHours,
    attributes: { username, email, displayName },
    rejectUnauthorized: s.tlsOptions.rejectUnauthorized !== false,
    passwordSet: Boolean(s.bindCredentials),
    groups:
      s.groups ??
      Object.entries(s.groupMapping).map(([dn, role]) => ({ dn, role })),
  }
}

function draft(body, previous) {
  function field(value, name, optional = false) {
    if (
      typeof value !== 'string' ||
      value.length > 2048 ||
      value.includes('\0') ||
      (!optional && !value.trim())
    )
      throw new LdapError('Invalid ' + name)
    return value.trim()
  }
  const { enabled, rejectUnauthorized, maxSessionHours, attributes, groups } =
    body
  if (typeof enabled !== 'boolean' || typeof rejectUnauthorized !== 'boolean')
    throw new LdapError('Invalid LDAP or TLS switch')
  if (!Number.isFinite(maxSessionHours) || maxSessionHours <= 0)
    throw new LdapError('Session hours must be positive')
  const url = field(body.url, 'URL')
  if (
    !/^ldaps?:\/\/(?:[a-zA-Z0-9._-]+|\[[a-fA-F0-9:]+\])(?::[0-9]{1,5})?\/?$/.test(
      url
    ) ||
    !URL.canParse(url) ||
    new URL(url).port === '0'
  )
    throw new LdapError(
      'Expected ldap://host or ldaps://host with an optional port'
    )
  const bindDN = field(body.bindDN, 'bind DN', true)
  let bindCredentials = body.bindCredentials ?? ''
  if (typeof bindCredentials !== 'string' || bindCredentials.length > 4096)
    throw new LdapError('Invalid bind password')
  let useStartupPassword = false
  if (
    bindDN &&
    !bindCredentials &&
    sameAccount({ url, bindDN, rejectUnauthorized }, previous)
  ) {
    useStartupPassword = !previous.key || previous.useStartupPassword === true
    bindCredentials = previous.bindCredentials
  }
  if (Boolean(bindDN) !== Boolean(bindCredentials))
    throw new LdapError(
      'Supply both bind DN and password. Re-enter the password after changing server, account or TLS verification.'
    )
  const searchFilter = field(body.searchFilter, 'search filter')
  if (!searchFilter.includes('{{username}}'))
    throw new LdapError('Filter must include {{username}}')
  try {
    FilterParser.parseString(searchFilter.replaceAll('{{username}}', 'test'))
  } catch {
    throw new LdapError('Invalid LDAP search filter')
  }
  const attrs = {}
  for (const name of ['username', 'email', 'displayName']) {
    const attr = field(attributes?.[name], name + ' attribute')
    if (!/^[a-zA-Z][a-zA-Z0-9-]*$/.test(attr))
      throw new LdapError('Invalid attribute ' + name)
    attrs[name] = attr
  }
  const seen = new Set()
  if (!Array.isArray(groups) || groups.length > 500)
    throw new LdapError('Invalid group mappings')
  return {
    key,
    enabled,
    url,
    bindDN,
    bindCredentials: useStartupPassword ? '' : bindCredentials,
    useStartupPassword,
    searchFilter,
    rejectUnauthorized,
    maxSessionHours,
    searchBase: field(body.searchBase, 'search base'),
    groupSearchBase: field(body.groupSearchBase, 'group search base', true),
    defaultRole: field(body.defaultRole, 'default role'),
    attributes: attrs,
    groups: groups.map((row) => {
      const dn = field(row?.dn, 'group DN')
      if (seen.has(dn.toLowerCase())) throw new LdapError('Duplicate group DN')
      seen.add(dn.toLowerCase())
      return { dn, role: field(row?.role, 'role') }
    }),
  }
}

async function save(settings) {
  const names = [settings.defaultRole, ...settings.groups.map((g) => g.role)]
  const existing = await db.role
    .distinct('name', { name: { $in: names } })
    .read('primary')
  if (names.some((name) => !existing.includes(name)))
    throw new LdapError('Select existing roles')
  await db.systemSetting.collection.replaceOne({ key }, settings, {
    upsert: true,
  })
}

// A connection-only test checks the service bind and search base. A test
// with credentials follows the sign-in path up to (but excluding) local writes.
async function connect(s, username, password) {
  const testingBase = username === undefined && password === undefined
  if (
    !testingBase &&
    (typeof username !== 'string' ||
      !username.trim() ||
      typeof password !== 'string' ||
      !password)
  )
    throw new LdapError('Supply both test username and password')
  if (s.key === key && s.bindDN && !s.bindCredentials)
    throw new LdapError('Re-enter the bind password')
  const client = new Client({
    url: s.url,
    timeout: 5000,
    connectTimeout: 5000,
    tlsOptions: s.url.startsWith('ldaps:') ? s.tlsOptions : undefined,
  })
  let stage = 'Connection or service bind failed'
  try {
    let entry
    const search = async () => {
      const { searchEntries } = await client.search(s.searchBase, {
        filter: s.searchFilter.replaceAll('{{username}}', () =>
          Filter.escape(username)
        ),
        attributes: [...new Set([...Object.values(s.attributes), 'memberOf'])],
        sizeLimit: 2,
      })
      if (!searchEntries.length) throw new LdapError('User not found')
      if (searchEntries.length !== 1)
        throw new LdapError('Multiple users matched')
      return searchEntries[0]
    }
    try {
      await client.bind(s.bindDN, s.bindCredentials)
      if (testingBase) {
        stage = 'Search base unavailable'
        const result = await client.search(s.searchBase, {
          scope: 'base',
          filter: '(objectClass=*)',
          attributes: ['1.1'],
        })
        if (!result.searchEntries.length) throw new LdapError(stage)
        return
      }
      stage = 'User search failed'
      entry = await search()
    } catch (err) {
      // Legacy installations can bind directly before searching.
      if (
        testingBase ||
        err instanceof LdapError ||
        (s.key === key && s.bindDN)
      )
        throw err
    }
    stage = 'User bind failed'
    if (entry) {
      await client.bind(entry.dn, password)
    } else {
      const userDN = (attr) =>
        new DN().addPairRDN(attr, username).toString() + ',' + s.searchBase
      let dn = userDN(s.attributes.username)
      try {
        await client.bind(dn, password)
      } catch {
        dn = userDN(s.attributes.displayName)
        await client.bind(dn, password)
      }
      stage = 'User search failed'
      entry = await search()
      if (entry.dn.toLowerCase() !== dn.toLowerCase())
        throw new LdapError('Unexpected user DN')
    }
    // LDAP attribute descriptions are case-insensitive, and the server
    // can return a different spelling (notably sAMAccountName and memberOf).
    const values = new Map(
      Object.entries(entry).map(([k, v]) => [k.toLowerCase(), v])
    )
    const name = values.get(s.attributes.username.toLowerCase())
    if (typeof name !== 'string' || !name.trim())
      throw new LdapError('Missing or ambiguous username attribute')
    const mail = values.get(s.attributes.email.toLowerCase())
    let groups = [].concat(values.get('memberof') || [])
    if (!groups.length && Object.keys(s.groupMapping).length) {
      const dn = Filter.escape(entry.dn)
      const filter =
        '(&(|(objectClass=groupOfUniqueNames)(objectClass=groupOfNames)(objectClass=group))(|(uniqueMember=' +
        dn +
        ')(member=' +
        dn +
        ')))'
      try {
        const result = await client.search(s.groupSearchBase || s.searchBase, {
          scope: 'sub',
          filter,
          attributes: ['1.1'],
        })
        groups = result.searchEntries.map((g) => g.dn)
      } catch {
        if (s.key === key) throw new LdapError('Group search failed')
      }
    }
    const roles = new Set([s.defaultRole])
    for (const group of groups) {
      const role = s.groupMapping[group.toLowerCase()]
      if (typeof role === 'string') roles.add(role)
    }
    return {
      username: name,
      email: (Array.isArray(mail) ? mail[0] : mail) || '',
      ldapDN: entry.dn,
      roles: [...roles],
    }
  } catch (err) {
    throw err instanceof LdapError ? err : new LdapError(stage)
  } finally {
    await client.unbind().catch(() => {})
  }
}

module.exports = {
  runtime,
  current,
  publicSettings,
  draft,
  save,
  connect,
  LdapError,
}
