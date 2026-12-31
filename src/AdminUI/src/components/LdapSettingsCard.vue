<template>
  <v-card variant="outlined" :loading="!!busy">
    <v-card-item prepend-icon="mdi-account-key-outline">
      <v-card-title>LDAP / Active Directory</v-card-title>
      <template #append>
        <v-btn
          icon="mdi-refresh"
          variant="text"
          :aria-label="$t('common.refresh')"
          :disabled="!!busy"
          @click="load"
        />
      </template>
    </v-card-item>
    <v-card-text>
      <v-form v-if="form" :disabled="!!busy" @submit.prevent>
        <v-defaults-provider :defaults="fieldDefaults">
          <div class="d-flex flex-wrap align-center ga-4 mb-3">
            <v-switch
              v-model="form.enabled"
              color="primary"
              hide-details
              :label="$t('admin.ldap.enable')"
            />
            <v-btn
              size="small"
              variant="tonal"
              :disabled="!!busy"
              @click="preset(false)"
              >LDAP · uid</v-btn
            >
            <v-btn
              size="small"
              variant="tonal"
              :disabled="!!busy"
              @click="preset(true)"
              >AD · sAMAccountName</v-btn
            >
          </div>
          <v-alert
            v-if="form.url?.startsWith('ldap:') || !form.rejectUnauthorized"
            type="warning"
            variant="tonal"
            density="compact"
            class="mb-4"
          >
            {{ $t('admin.ldap.warning') }}
          </v-alert>
          <div class="fields">
            <v-text-field
              v-model.trim="form.url"
              label="LDAP URL"
              placeholder="ldaps://dc.example.org:636"
            />
            <v-checkbox
              v-model="form.rejectUnauthorized"
              :label="$t('admin.ldap.verify')"
              :disabled="!!busy || !form.url?.startsWith('ldaps:')"
            />
            <v-text-field
              v-model.trim="form.bindDN"
              label="Bind DN"
              autocomplete="off"
            />
            <v-text-field
              v-model="form.bindCredentials"
              type="password"
              autocomplete="new-password"
              :label="'Bind · ' + $t('login.password')"
              :hint="
                form.passwordSet ? $t('admin.userManagement.passwordKeep') : ''
              "
              persistent-hint
            />
            <v-text-field
              v-model.trim="form.searchBase"
              :label="$t('admin.ldap.base')"
              placeholder="DC=example,DC=org"
            />
            <v-text-field
              v-model.trim="form.searchFilter"
              :label="$t('admin.ldap.filter')"
              :hint="placeholder"
              persistent-hint
            />
          </div>
          <v-expansion-panels multiple variant="accordion" class="my-3">
            <v-expansion-panel>
              <v-expansion-panel-title>
                <v-icon size="18" class="me-2">mdi-account-details-outline</v-icon>
                {{ $t('admin.ldap.attribute') }} · {{ $t('admin.ldap.hours') }}
              </v-expansion-panel-title>
              <v-expansion-panel-text>
                <div class="fields pt-2">
                  <v-text-field
                    v-model.trim="form.attributes.username"
                    :label="$t('admin.ldap.attribute') + ' · ' + $t('login.username')"
                  />
                  <v-text-field
                    v-model.trim="form.attributes.email"
                    :label="$t('admin.ldap.attribute') + ' · Email'"
                  />
                  <v-text-field
                    v-model.trim="form.attributes.displayName"
                    :label="$t('admin.ldap.attribute') + ' · displayName'"
                  />
                  <v-text-field
                    v-model.number="form.maxSessionHours"
                    type="number"
                    min="0"
                    step="any"
                    :label="$t('admin.ldap.hours')"
                  />
                </div>
              </v-expansion-panel-text>
            </v-expansion-panel>
            <v-expansion-panel>
              <v-expansion-panel-title>
                <v-icon size="18" class="me-2">mdi-shield-account-outline</v-icon>
                {{ $t('admin.tabs.rolesManagement') }} · {{ $t('admin.ldap.map') }}
              </v-expansion-panel-title>
              <v-expansion-panel-text>
                <div class="fields pt-2">
                  <v-select
                    v-model="form.defaultRole"
                    :items="roles"
                    :label="$t('admin.ldap.defaultRole')"
                  />
                  <v-text-field
                    v-model.trim="form.groupSearchBase"
                    :placeholder="form.searchBase"
                    :label="$t('admin.ldap.groupBase')"
                  />
                </div>
                <div v-for="(group, index) in form.groups" :key="index" class="fields">
                  <v-text-field v-model.trim="group.dn" label="Group DN" />
                  <div class="d-flex align-start">
                    <v-select
                      v-model="group.role"
                      :items="roles"
                      :label="$t('admin.tabs.rolesManagement')"
                    />
                    <v-btn
                      icon="mdi-delete-outline"
                      variant="text"
                      :aria-label="$t('common.delete')"
                      :disabled="!!busy"
                      @click="form.groups.splice(index, 1)"
                    />
                  </div>
                </div>
                <v-btn
                  variant="text"
                  prepend-icon="mdi-plus"
                  :disabled="!!busy"
                  @click="form.groups.push({ dn: '', role: '' })"
                  >{{ $t('admin.ldap.map') }}</v-btn
                >
              </v-expansion-panel-text>
            </v-expansion-panel>
          </v-expansion-panels>
          <v-divider class="my-4" />
          <p class="mb-4">{{ $t('admin.ldap.help') }}</p>
          <div class="fields">
            <v-text-field
              v-model.trim="testUsername"
              :label="$t('login.username')"
              autocomplete="off"
            />
            <v-text-field
              v-model="testPassword"
              type="password"
              autocomplete="new-password"
              :label="$t('login.password')"
            />
          </div>
          <div class="d-flex flex-wrap ga-3">
            <v-btn
              variant="tonal"
              color="primary"
              prepend-icon="mdi-connection"
              :loading="busy === 'test'"
              :disabled="!!busy"
              @click="submit('test')"
              >{{ $t('admin.ldap.test') }}</v-btn
            >
            <v-btn
              color="primary"
              variant="flat"
              prepend-icon="mdi-content-save-outline"
              :loading="busy === 'update'"
              :disabled="!!busy"
              @click="submit('update')"
              >{{ $t('common.save') }}</v-btn
            >
          </div>
        </v-defaults-provider>
      </v-form>
      <v-alert
        v-if="message"
        class="mt-4"
        role="status"
        :type="error ? 'error' : 'success'"
        variant="tonal"
        >{{ message }}</v-alert
      >
    </v-card-text>
  </v-card>
</template>

<script setup>
  import { onMounted, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { postJson } from '../lib/adminList'

  const { t } = useI18n()
  const form = ref(null)
  const roles = ref([])
  const testUsername = ref('')
  const testPassword = ref('')
  const busy = ref('')
  const message = ref('')
  const error = ref(false)
  const field = { variant: 'outlined', density: 'compact', hideDetails: 'auto' }
  const fieldDefaults = { VTextField: field, VSelect: field, VCheckbox: { density: 'compact', hideDetails: true } }
  const placeholder = '{{username}}'

  watch(
    [form, testUsername, testPassword],
    () => {
      message.value = ''
    },
    { deep: true, flush: 'sync' }
  )

  function preset(ad) {
    const attribute = ad ? 'sAMAccountName' : 'uid'
    form.value.attributes.username = attribute
    form.value.searchFilter = '(' + attribute + '=' + placeholder + ')'
  }

  async function load() {
    busy.value = 'load'
    try {
      const [result, list] = await Promise.all([
        postJson('/Invoke/auth/getLdapSettings', {}),
        postJson('/Invoke/auth/listRoles', {}),
      ])
      if (!result.settings || !Array.isArray(list))
        throw new Error(result.error || list.error)
      roles.value = list.map((role) => role.name).sort()
      form.value = { ...result.settings, bindCredentials: '' }
      testUsername.value = ''
      testPassword.value = ''
    } catch (err) {
      error.value = true
      message.value = err.message || t('common.error')
    } finally {
      busy.value = ''
    }
  }

  async function submit(action) {
    busy.value = action
    const body = { ...form.value }
    if (action === 'test' && (testUsername.value || testPassword.value)) {
      body.testUsername = testUsername.value
      body.testPassword = testPassword.value
    }
    testPassword.value = ''
    message.value = ''
    try {
      const result = await postJson(
        '/Invoke/auth/' + action + 'LdapSettings',
        body
      )
      if (result.error || !(result.settings || result.ok))
        throw new Error(result.error)
      error.value = false
      if (result.settings) {
        form.value = { ...result.settings, bindCredentials: '' }
        message.value = t('admin.ldap.saved')
      } else {
        message.value = t('admin.ldap.connected')
        if (result.username)
          message.value +=
            ' · ' + result.username + ' · ' + result.roles.join(', ')
      }
    } catch (err) {
      error.value = true
      message.value = err.message || t('common.error')
    } finally {
      busy.value = ''
    }
  }
  onMounted(load)
</script>

<style scoped>
  .fields {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 22rem), 1fr));
    gap: 16px;
    margin-bottom: 16px;
  }
  .fields > * {
    min-width: 0;
  }
</style>
