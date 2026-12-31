<template>
  <div class="protocol-connections-tab">
    <AdminSummary v-model="statusTile" :tiles="summaryTiles" />

    <div class="admin-toolbar">
      <v-btn color="primary" variant="flat" prepend-icon="mdi-plus" @click="openAddProtocolConnectionDialog">
        {{ $t('admin.protocolConnections.addProtocolConnection') }}
      </v-btn>
      <v-text-field
        v-model="search"
        class="admin-search"
        density="compact"
        variant="outlined"
        hide-details
        clearable
        prepend-inner-icon="mdi-magnify"
        :label="$t('admin.protocolConnections.search')"
      ></v-text-field>
      <v-select
        v-model="filterDrivers"
        class="admin-search"
        :items="driversInUse"
        :label="$t('admin.protocolConnections.filterDriver')"
        multiple
        chips
        closable-chips
        clearable
        density="compact"
        variant="outlined"
        hide-details
      ></v-select>
      <v-chip v-if="filterInstance !== null" closable label @click:close="filterInstance = null">
        {{ $t('admin.protocolDriverInstances.headers.protocolDriverInstanceNumber') }} {{ filterInstance }}
      </v-chip>
      <v-select
        v-model="filterStatus"
        class="conn-status-select"
        :items="statusItems"
        :label="$t('admin.protocolConnections.filterStatus')"
        density="compact"
        variant="outlined"
        hide-details
      ></v-select>
      <v-spacer></v-spacer>
      <span class="admin-count">{{ $t('admin.common.results', { n: filteredConnections.length }) }}</span>
      <v-btn icon variant="text" size="small" :title="$t('common.refresh')" :loading="loading" @click="fetchProtocolConnections">
        <v-icon>mdi-refresh</v-icon>
      </v-btn>
      <v-btn
        icon
        variant="text"
        size="small"
        :color="autoRefresh ? 'primary' : undefined"
        :title="$t('admin.common.autoRefresh')"
        @click="autoRefresh = !autoRefresh"
      >
        <v-icon>{{ autoRefresh ? 'mdi-timer-sync-outline' : 'mdi-timer-off-outline' }}</v-icon>
      </v-btn>
      <v-btn icon variant="text" size="small" :title="$t('admin.common.exportCsv')" @click="exportCsv">
        <v-icon>mdi-file-delimited-outline</v-icon>
      </v-btn>
    </div>

    <ResizableGrid
      admin="connections"
      v-model:expanded="expanded"
      v-model:items-per-page="itemsPerPage"
      :headers="headers"
      :items="filteredConnections"
      :items-per-page-options="[10, 25, 50, 100, -1]"
      item-value="_id"
      show-expand
      hover
      density="compact"
      class="admin-table"
      :sort-by="[{ key: 'protocolConnectionNumber', order: 'asc' }]"
      :items-per-page-text="$t('common.itemsPerPageText')"
    >
      <template #[`item.status`]="{ item }">
        <v-chip size="small" label variant="tonal" :color="statusOf(item).color" class="conn-status">
          <v-icon start size="10">mdi-circle</v-icon>
          {{ $t('admin.protocolConnections.status.' + statusOf(item).key) }}
        </v-chip>
        <v-chip v-if="scanOffBy[item.protocolConnectionNumber]" size="small" label variant="tonal" color="error"
          class="ml-1" prepend-icon="mdi-database-off-outline" to="/suppressed-points"
          :title="$t('suppression.scanOffCount', { n: scanOffBy[item.protocolConnectionNumber] })">
          {{ scanOffBy[item.protocolConnectionNumber] }}
        </v-chip>
      </template>
      <template #[`item.name`]="{ item }">
        <div class="conn-name">{{ item.name }}</div>
        <div v-if="item.description" class="text-body-small text-medium-emphasis conn-desc">{{ item.description }}</div>
      </template>
      <template #[`item.protocolConnectionNumber`]="{ item }">
        <span class="admin-mono">{{ item.protocolConnectionNumber }}</span>
      </template>
      <template #[`item.protocolDriver`]="{ item }">
        <span class="text-body-small">
          <span class="font-weight-medium">{{ item.protocolDriver }}</span>
          <span class="text-medium-emphasis"> · #{{ item.protocolDriverInstanceNumber }}</span>
        </span>
      </template>
      <template #[`item.endpoint`]="{ item }">
        <span class="admin-mono text-medium-emphasis" :title="endpointsOf(item).join('\n')">
          {{ endpointsOf(item)[0] || '—' }}
          <span v-if="endpointsOf(item).length > 1"> +{{ endpointsOf(item).length - 1 }}</span>
        </span>
      </template>
      <template #[`item.tagCount`]="{ item }">
        <template v-if="commOf(item).TagCount !== undefined">
          <span class="admin-mono">{{ commOf(item).TagCount }}</span>
          <span v-if="commOf(item).InvalidTags" class="text-error text-body-small"> ({{ commOf(item).InvalidTags }} ✕)</span>
        </template>
        <span v-else class="text-disabled">—</span>
      </template>
      <template #[`item.health`]="{ item }">
        <div v-if="commOf(item).Health !== undefined" class="conn-health"
          :title="$t('admin.protocolConnections.healthHint')">
          <v-progress-linear :model-value="commOf(item).Health" :color="healthColor(commOf(item).Health)" height="6"
            rounded></v-progress-linear>
          <span class="text-body-small">{{ Math.round(commOf(item).Health) }}%</span>
        </div>
        <span v-else class="text-disabled">—</span>
      </template>
      <template #[`item.enabled`]="{ item }">
        <v-switch :model-value="!!item.enabled" color="primary" density="compact" hide-details inset
          :loading="toggling === item._id" @update:model-value="(v) => setEnabled(item, v)"></v-switch>
      </template>
      <template #[`item.actions`]="{ item }">
        <div class="admin-row-actions">
          <v-btn icon variant="text" size="x-small" :title="$t('admin.common.edit')"
            @click="openEditProtocolConnectionDialog(item)">
            <v-icon size="18">mdi-pencil-outline</v-icon>
          </v-btn>
          <v-btn icon variant="text" size="x-small" :title="$t('admin.protocolConnections.showTags')"
            @click="emit('show-tags', item.protocolConnectionNumber)">
            <v-icon size="18">mdi-tag-multiple-outline</v-icon>
          </v-btn>
          <v-menu location="bottom end">
            <template #activator="{ props }">
              <v-btn icon variant="text" size="x-small" v-bind="props"><v-icon size="18">mdi-dots-vertical</v-icon></v-btn>
            </template>
            <v-list density="compact">
              <v-list-item prepend-icon="mdi-content-duplicate" @click="openCloneProtocolConnectionDialog(item)">
                <v-list-item-title>{{ $t('admin.common.clone') }}</v-list-item-title>
              </v-list-item>
              <v-list-item prepend-icon="mdi-tag-multiple-outline" @click="emit('show-tags', item.protocolConnectionNumber)">
                <v-list-item-title>{{ $t('admin.protocolConnections.showTags') }}</v-list-item-title>
              </v-list-item>
              <v-divider></v-divider>
              <v-list-item prepend-icon="mdi-delete-outline" base-color="error"
                @click="openDeleteProtocolConnectionDialog(item)">
                <v-list-item-title>{{ $t('common.delete') }}</v-list-item-title>
              </v-list-item>
            </v-list>
          </v-menu>
        </div>
      </template>
      <template #expanded-row="{ columns, item }">
        <tr>
          <td :colspan="columns.length" class="admin-details">
            <div class="admin-details-grid">
              <div>
                <div class="text-label-medium text-uppercase">{{ $t('admin.protocolConnections.headers.stats') }}</div>
                <dl v-if="statsEntries(item).length" class="admin-kv">
                  <template v-for="[k, v] in statsEntries(item)" :key="k">
                    <dt>{{ k }}</dt>
                    <dd class="admin-mono">{{ v }}</dd>
                  </template>
                </dl>
                <div v-else class="text-body-small text-medium-emphasis">{{ $t('admin.protocolConnections.noStats') }}</div>
              </div>
              <div>
                <div class="text-label-medium text-uppercase">{{ $t('admin.protocolConnections.headers.endpoint') }}</div>
                <dl class="admin-kv">
                  <template v-for="e in endpointsOf(item)" :key="e">
                    <dt>•</dt>
                    <dd class="admin-mono">{{ e }}</dd>
                  </template>
                  <template v-if="commOf(item).StatsAge !== undefined">
                    <dt>StatsAge</dt>
                    <dd class="admin-mono">{{ Math.round(commOf(item).StatsAge) }} s</dd>
                  </template>
                  <template v-if="commOf(item).ActiveNode">
                    <dt>ActiveNode</dt>
                    <dd class="admin-mono">{{ commOf(item).ActiveNode }}</dd>
                  </template>
                </dl>
              </div>
            </div>
          </td>
        </tr>
      </template>
    </ResizableGrid>

    <v-snackbar v-model="snackbar.show" :color="snackbar.color" :timeout="3500" location="bottom right">
      {{ snackbar.text }}
    </v-snackbar>
  </div>

  <AdminEditDialog v-model="dialogEditConnection" :width="944" height="min(704px, 92dvh)"
    icon="mdi-lan-connect" :section="connectionSection" :saving="savingConnection" :error="connectionError"
    :title="editedConnection._id ? $t('admin.protocolConnections.editProtocolConnection') : $t('admin.protocolConnections.addProtocolConnection')"
    :context="[editedConnection.protocolDriver, editedConnection.name].filter(Boolean).join(' · ')"
    @save="updateOrCreateProtocolConnection">
    <template #tabs>
      <v-tabs v-model="connectionSection" color="primary" density="comfortable" show-arrows>
        <v-tab v-for="(label, key) in connectionTabs" :key="key" :value="key">{{ label }}</v-tab>
      </v-tabs>
    </template>
    <div v-show="connectionSection === 'general'" class="connection-general">
      <v-text-field v-model="editedConnection.name" variant="outlined" density="compact" hide-details="auto"
        prepend-inner-icon="mdi-lan-connect" clearable :label="$t('admin.protocolConnections.protocolConnectionName')" />
      <v-text-field v-model="editedConnection.protocolConnectionNumber" variant="outlined" density="compact" hide-details="auto"
        prepend-inner-icon="mdi-pound" type="number" min="1" clearable :label="$t('admin.protocolConnections.protocolConnectionNumber')" />
      <v-text-field v-model="editedConnection.description" class="connection-description" variant="outlined"
        density="compact" hide-details="auto" clearable :label="$t('admin.protocolConnections.protocolConnectionDescription')" />
      <v-autocomplete v-model="editedConnection.protocolDriver" :items="driverNameItems" prepend-inner-icon="mdi-cpu-64-bit"
        variant="outlined" density="compact" hide-details="auto" :label="$t('admin.protocolConnections.protocolDriver')" />
      <v-select v-model="editedConnection.protocolDriverInstanceNumber" :items="driverInstancesByType[editedConnection.protocolDriver]"
        variant="outlined" density="compact" hide-details="auto" :label="$t('admin.protocolConnections.protocolDriverInstanceNumber')" />
      <div class="connection-switches">
        <v-switch
          v-model="editedConnection.enabled"
          inset
          color="primary"
          :label="`${$t('common.enabled')}${
            editedConnection.enabled ? $t('common.true') : $t('common.false')
          }`"
          density="compact" hide-details
        ></v-switch>

        <v-switch
          v-if="
            !['TELEGRAF', 'CIM-EMS', 'MQTT-UNS', 'FTP_SFTP'].includes(
              editedConnection.protocolDriver
            )
          "
          v-model="editedConnection.commandsEnabled"
          inset
          color="primary"
          :label="`${$t('admin.protocolConnections.commandsEnabled')}${
            editedConnection.commandsEnabled
              ? $t('common.true')
              : $t('common.false')
          }`"
          density="compact" hide-details
        ></v-switch>

        <v-switch
          density="compact" hide-details
          v-model="editedConnection.autoCreateTags"
          inset
          color="primary"
          :label="`${$t('admin.protocolConnections.autoCreateTags')}${
            editedConnection.autoCreateTags
              ? $t('admin.protocolConnections.autoCreateTagsTrue')
              : $t('admin.protocolConnections.autoCreateTagsFalse')
          }`"
          v-if="
          [
            'OPC-UA',
            'MQTT-SPARKPLUG-B',
            'MQTT',
            'TELEGRAF',
            'IEC61850',
            'PLC4X',
            'MODBUS',
            'SUNSPEC',
            'BACNET',
            'OPC-DA',
            'ICCP',
            'DNP3_SERVER',
            'DNP3',
            'IEC60870-5-104_SERVER',
            'IEC60870-5-104',
            'IEC60870-5-101_SERVER',
            'IEC60870-5-104',
            'N8N',
            'CIM-EMS',
            'IEC61131',
            'ADS',
          ].includes(editedConnection.protocolDriver) ||
          (editedConnection.protocolDriver === 'SPARKPLUG-B' &&
            sparkplugRole !== 'EDGE_NODE')
        "
        ></v-switch>

        <v-switch
          density="compact" hide-details
          :model-value="editedConnection.peerIdentification !== false"
          @update:model-value="(v) => (editedConnection.peerIdentification = !!v)"
          inset
          color="primary"
          :label="`${$t('admin.protocolConnections.peerIdentification')}${
            editedConnection.peerIdentification !== false ? $t('common.true') : $t('common.false')
          }`"
          :title="$t('admin.protocolConnections.peerIdentificationHint')"
          v-if="
            [
              'IEC61850',
              'IEC61850_SERVER',
              'MODBUS',
              'SUNSPEC',
              'BACNET',
              'S7',
              'ADS',
              'MODBUS_SERVER',
              'IEC60870-5-104',
              'IEC60870-5-104_SERVER',
              'IEC60870-5-101',
              'IEC60870-5-103',
              'ICCP',
              'ICCP_SERVER',
              'DNP3',
              'DNP3_SERVER',
              'OPC-UA',
              'OPC-UA_SERVER',
            ].includes(editedConnection.protocolDriver)
          "
        ></v-switch>
      </div>
    </div>
    <div class="connection-parameters">
        <TelegrafConnectionForm
          v-if="editedConnection.protocolDriver === 'TELEGRAF'" v-show="connectionSection === 'protocol'"
          v-model="editedConnection"
        />

        <v-card v-if="connectionTabs.protocol && editedConnection.protocolDriver !== 'TELEGRAF'" v-show="connectionSection === 'protocol'" variant="flat">
          <v-list density="compact">
            <v-list-item
              v-if="
                [
                  'IEC60870-5-101',
                  'IEC60870-5-103',
                  'IEC60870-5-101_SERVER',
                  'IEC60870-5-104',
                  'IEC60870-5-104_SERVER',
                  'PLCTAG',
                  'MODBUS',
                  'DNP3',
                  'DNP3_SERVER',
                  'I104M',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template #default="{ isActive }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :model-value="isActive"
                        :label="
                          $t('admin.protocolConnections.localLinkAddress')
                        "
                        hide-details="auto"
                        v-model="editedConnection.localLinkAddress"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{
                        $t('admin.protocolConnections.localLinkAddressTitle')
                      }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.localLinkAddressHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'IEC60870-5-101',
                  'IEC60870-5-103',
                  'IEC60870-5-101_SERVER',
                  'IEC60870-5-104',
                  'IEC60870-5-104_SERVER',
                  'PLCTAG',
                  'MODBUS',
                  'DNP3',
                  'DNP3_SERVER',
                  'I104M',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template #default="{ isActive }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :model-value="isActive"
                        :label="
                          $t('admin.protocolConnections.remoteLinkAddress')
                        "
                        hide-details="auto"
                        v-model="editedConnection.remoteLinkAddress"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{
                        $t('admin.protocolConnections.remoteLinkAddressTitle')
                      }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{
                        $t('admin.protocolConnections.remoteLinkAddressHint')
                      }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'OPC-UA',
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'PLC4X',
                  'OPC-DA',
                  'ONVIF',
                  'N8N',
                ].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <v-row>
                <v-col>
                  <v-select
                    v-model="editedConnection.endpointURLs"
                    :items="editedConnection.endpointURLs"
                    chips
                    closable-chips
                    :label="$t('admin.protocolConnections.remoteEndpointsUrls')"
                    multiple
                  ></v-select>
                </v-col>
                <v-col>
                  <v-btn
                    color="blue"
                    text
                    variant="tonal"
                    @click="dialogAddURL = true"
                  >
                    <v-icon> mdi-plus </v-icon>
                    {{ $t('admin.protocolConnections.remoteEndpointsAddNew') }}
                  </v-btn>
                </v-col>
              </v-row>
              <v-dialog v-model="dialogAddURL" max-width="450" class="pa-8">
                <v-card>
                  <v-card-title class="text-headline-small">
                    {{ $t('admin.protocolConnections.remoteEndpointsAddNew') }}
                  </v-card-title>

                  <v-card-title class="text-headline-small">
                    <v-text-field
                      autofocus
                      :label="
                        $t('admin.protocolConnections.remoteEndpointsNewUrl')
                      "
                      v-model="newURL"
                      :rules="[
                        rules.required,
                        editedConnection.protocolDriver === 'MQTT-SPARKPLUG-B'
                          ? rules.endpointMQTT
                          : ['SPARKPLUG-B', 'MQTT'].includes(
                              editedConnection.protocolDriver
                            )
                          ? rules.endpointSparkplug
                          : editedConnection.protocolDriver === 'MQTT-UNS'
                          ? rules.endpointUNS
                          : editedConnection.protocolDriver === 'OPC-UA'
                          ? rules.endpointOPC
                          : editedConnection.protocolDriver === 'N8N'
                          ? rules.endpointN8N
                          : rules.endpointOPCDA,
                      ]"
                    ></v-text-field>
                  </v-card-title>

                  <v-card-actions>
                    <v-spacer></v-spacer>

                    <v-btn
                      color="orange darken-1"
                      text
                      variant="tonal"
                      @click="dialogAddURL = false"
                    >
                      {{ $t('common.cancel') }}
                    </v-btn>
                    <v-btn
                      color="blue darken-1"
                      text
                      variant="tonal"
                      @click="addNewURL"
                    >
                      {{ $t('common.ok') }}
                    </v-btn>
                  </v-card-actions>
                </v-card>
              </v-dialog>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'ONVIF',
                  'N8N',
                  'MQTT-UNS',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.options')"
                        hide-details="auto"
                        v-model="editedConnection.options"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.optionsTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.optionsHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'IEC61850',
                  'OPC-DA',
                  'OPC-UA',
                  'ONVIF',
                  'N8N',
                ].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template #default="{ isActive }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :model-value="isActive"
                        :label="$t('admin.protocolConnections.username')"
                        hide-details="auto"
                        v-model="editedConnection.username"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.usernameTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.usernameHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'IEC61850',
                  'OPC-DA',
                  'OPC-UA',
                  'ONVIF',
                  'ICCP',
                  'ICCP_SERVER',
                  'NODE-RED',
                  'N8N',
                ].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template #default="{ isActive }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :model-value="isActive"
                        :label="$t('admin.protocolConnections.password')"
                        hide-details="auto"
                        v-model="editedConnection.password"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.passwordTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.passwordHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item v-if="editedConnection.protocolDriver === 'IEC61131'">
              <v-card variant="outlined" class="pa-3">
                <v-card-title class="text-body-large pa-0 mb-2">
                  {{ $t('admin.protocolConnections.iec61131.title') }}
                </v-card-title>
                <v-row dense>
                  <v-col cols="12" sm="6">
                    <v-text-field
                      :label="$t('admin.protocolConnections.iec61131.projectName')"
                      v-model="editedConnection.projectName"
                      hide-details="auto"
                    ></v-text-field>
                  </v-col>
                  <v-col cols="6" sm="3">
                    <v-select
                      :items="['mongodb', 'file']"
                      :label="$t('admin.protocolConnections.iec61131.projectSource')"
                      v-model="editedConnection.projectSource"
                      hide-details="auto"
                    ></v-select>
                  </v-col>
                  <v-col cols="6" sm="3">
                    <v-select
                      :items="['run', 'stop']"
                      :label="$t('admin.protocolConnections.iec61131.runMode')"
                      v-model="editedConnection.runMode"
                      hide-details="auto"
                    ></v-select>
                  </v-col>
                  <v-col cols="12" v-if="editedConnection.projectSource === 'file'">
                    <v-text-field
                      :label="$t('admin.protocolConnections.iec61131.projectDir')"
                      v-model="editedConnection.projectDir"
                      hide-details="auto"
                    ></v-text-field>
                  </v-col>
                  <v-col
                    cols="6"
                    sm="3"
                    v-for="k in iec61131NumberFields"
                    :key="k"
                  >
                    <v-text-field
                      type="number"
                      min="0"
                      :label="$t('admin.protocolConnections.iec61131.' + k)"
                      v-model.number="editedConnection[k]"
                      hide-details="auto"
                    ></v-text-field>
                  </v-col>
                  <v-col cols="12" sm="6">
                    <v-switch
                      inset
                      color="primary"
                      hide-details
                      :label="$t('admin.protocolConnections.iec61131.invalidateOutputsOnFault')"
                      :model-value="editedConnection.invalidateOutputsOnFault !== false"
                      @update:model-value="(v) => (editedConnection.invalidateOutputsOnFault = !!v)"
                    ></v-switch>
                  </v-col>
                  <v-col cols="12" sm="6">
                    <v-switch
                      inset
                      color="primary"
                      hide-details
                      :label="$t('admin.protocolConnections.iec61131.allowPlcCommands')"
                      v-model="editedConnection.allowPlcCommands"
                    ></v-switch>
                  </v-col>
                </v-row>
                <div class="text-body-small mt-2">
                  {{ $t('admin.protocolConnections.iec61131.hint') }}
                </div>
              </v-card>
            </v-list-item>

            <v-list-item
              v-if="
                editedConnection.protocolDriver === 'CIM-EMS' &&
                editedConnection.loadFlowParameters &&
                editedConnection.publishFilter &&
                editedConnection.estimatorParameters
              "
            >
              <v-card variant="outlined" class="pa-3">
                <v-card-title class="text-body-large pa-0 mb-2">
                  {{ $t('admin.protocolConnections.cimEms.title') }}
                </v-card-title>
                <v-row dense>
                  <v-col cols="12" sm="6">
                    <v-text-field
                      :label="$t('admin.protocolConnections.cimEms.modelId')"
                      v-model="editedConnection.cimModelId"
                      hide-details="auto"
                    ></v-text-field>
                  </v-col>
                  <v-col cols="6" sm="3">
                    <v-text-field
                      type="number"
                      min="1"
                      :label="$t('admin.protocolConnections.cimEms.modelRevision')"
                      v-model="editedConnection.cimModelRevision"
                      hide-details="auto"
                    ></v-text-field>
                  </v-col>
                  <v-col cols="6" sm="3">
                    <v-text-field
                      type="number"
                      min="1"
                      :label="$t('admin.protocolConnections.cimEms.bindingRevision')"
                      v-model="editedConnection.cimBindingRevision"
                      hide-details="auto"
                    ></v-text-field>
                  </v-col>
                  <v-col
                    cols="6"
                    sm="3"
                    v-for="f in cimTimingFields"
                    :key="f.key"
                  >
                    <v-text-field
                      type="number"
                      :min="f.min"
                      :label="$t('admin.protocolConnections.cimEms.' + f.label)"
                      v-model.number="editedConnection[f.key]"
                      hide-details="auto"
                    ></v-text-field>
                  </v-col>
                </v-row>

                <div class="text-title-small mt-4">
                  {{ $t('admin.protocolConnections.cimEms.loadFlow') }}
                </div>
                <v-row dense>
                  <v-col cols="12" sm="6">
                    <v-select
                      :items="cimBalanceTypeItems"
                      :label="$t('admin.protocolConnections.cimEms.balanceType')"
                      v-model="editedConnection.loadFlowParameters.balanceType"
                      hide-details="auto"
                    ></v-select>
                  </v-col>
                  <v-col cols="12" sm="6">
                    <v-select
                      :items="cimVoltageInitModeItems"
                      :label="$t('admin.protocolConnections.cimEms.voltageInitMode')"
                      v-model="editedConnection.loadFlowParameters.voltageInitMode"
                      hide-details="auto"
                    ></v-select>
                  </v-col>
                  <v-col cols="12" sm="6">
                    <v-switch
                      inset
                      color="primary"
                      hide-details
                      :label="$t('admin.protocolConnections.cimEms.distributedSlack')"
                      v-model="editedConnection.loadFlowParameters.distributedSlack"
                    ></v-switch>
                  </v-col>
                  <v-col cols="12" sm="6">
                    <v-switch
                      inset
                      color="primary"
                      hide-details
                      :label="$t('admin.protocolConnections.cimEms.transformerVoltageControl')"
                      v-model="
                        editedConnection.loadFlowParameters.transformerVoltageControlOn
                      "
                    ></v-switch>
                  </v-col>
                </v-row>

                <div class="text-title-small mt-4">
                  {{ $t('admin.protocolConnections.cimEms.publish') }}
                </div>
                <v-row dense>
                  <v-col
                    cols="12"
                    sm="4"
                    v-for="k in ['busVoltages', 'branchFlows', 'branchLoading']"
                    :key="k"
                  >
                    <v-switch
                      inset
                      color="primary"
                      hide-details
                      :label="$t('admin.protocolConnections.cimEms.' + k)"
                      v-model="editedConnection.publishFilter[k]"
                    ></v-switch>
                  </v-col>
                  <v-col cols="12" sm="6">
                    <v-text-field
                      type="number"
                      min="0"
                      :label="$t('admin.protocolConnections.cimEms.minNominalKv')"
                      v-model.number="editedConnection.publishFilter.minNominalKv"
                      hide-details="auto"
                    ></v-text-field>
                  </v-col>
                </v-row>

                <v-row dense class="mt-4">
                  <v-col cols="12" sm="6">
                    <v-switch
                      inset
                      color="primary"
                      hide-details
                      :label="$t('admin.protocolConnections.cimEms.runStateEstimation')"
                      v-model="editedConnection.runStateEstimation"
                    ></v-switch>
                  </v-col>
                  <v-col cols="12" sm="6">
                    <v-text-field
                      type="number"
                      min="1"
                      :disabled="!editedConnection.runStateEstimation"
                      :label="$t('admin.protocolConnections.cimEms.badDataThreshold')"
                      v-model.number="
                        editedConnection.estimatorParameters.badDataThreshold
                      "
                      hide-details="auto"
                    ></v-text-field>
                  </v-col>
                </v-row>

                <v-row dense class="mt-4">
                  <v-col cols="12" sm="6">
                    <v-switch
                      inset
                      color="primary"
                      hide-details
                      :label="$t('admin.protocolConnections.cimEms.runContingency')"
                      v-model="editedConnection.runContingency"
                    ></v-switch>
                  </v-col>
                  <v-col cols="12" sm="6">
                    <v-text-field
                      :disabled="!editedConnection.runContingency"
                      :label="$t('admin.protocolConnections.cimEms.contingencyListId')"
                      v-model="editedConnection.contingencyListId"
                      hide-details="auto"
                    ></v-text-field>
                  </v-col>
                  <v-col
                    cols="6"
                    sm="3"
                    v-for="f in cimContingencyFields"
                    :key="f.key"
                  >
                    <v-text-field
                      type="number"
                      :min="f.min"
                      :disabled="!editedConnection.runContingency"
                      :label="$t('admin.protocolConnections.cimEms.' + f.label)"
                      v-model.number="editedConnection[f.key]"
                      hide-details="auto"
                    ></v-text-field>
                  </v-col>
                </v-row>
              </v-card>
            </v-list-item>

            <v-list-item
              v-if="['OPC-UA'].includes(editedConnection.protocolDriver)"
            >
              <template #default="{ isActive }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="string"
                        :model-value="isActive"
                        :label="$t('admin.protocolConnections.configFileName')"
                        hide-details="auto"
                        v-model="editedConnection.configFileName"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.configFileNameTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.configFileNameHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                (['OPC-UA'].includes(editedConnection.protocolDriver) &&
                  editedConnection.autoCreateTags) ||
                ['OPC-DA', 'OPC-DA_SERVER', 'ICCP'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template #default="{ isActive }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        :model-value="isActive"
                        :label="
                          $t('admin.protocolConnections.publishingInterval')
                        "
                        hide-details="auto"
                        v-model="
                          editedConnection.autoCreateTagPublishingInterval
                        "
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{
                        $t('admin.protocolConnections.publishingIntervalTitle')
                      }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{
                        $t('admin.protocolConnections.publishingIntervalHint')
                      }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                (['OPC-UA'].includes(editedConnection.protocolDriver) &&
                  editedConnection.autoCreateTags) ||
                ['OPC-DA'].includes(editedConnection.protocolDriver)
              "
            >
              <template #default="{ isActive }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        :model-value="isActive"
                        :label="
                          $t('admin.protocolConnections.samplingInterval')
                        "
                        hide-details="auto"
                        v-model="editedConnection.autoCreateTagSamplingInterval"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{
                        $t('admin.protocolConnections.samplingIntervalTitle')
                      }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.samplingIntervalHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                (['OPC-UA'].includes(editedConnection.protocolDriver) &&
                  editedConnection.autoCreateTags) ||
                ['OPC-DA', 'DNP3_SERVER'].includes(editedConnection.protocolDriver)
              "
            >
              <template #default="{ isActive }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        :model-value="isActive"
                        :label="$t('admin.protocolConnections.serverQueueSize')"
                        hide-details="auto"
                        v-model="editedConnection.autoCreateTagQueueSize"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.serverQueueSizeTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.serverQueueSizeHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="['OPC-DA', 'N8N'].includes(editedConnection.protocolDriver)"
            >
              <template #default="{ isActive }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        :model-value="isActive"
                        :label="$t('admin.protocolConnections.deadBand')"
                        hide-details="auto"
                        v-model="editedConnection.deadBand"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.deadBandTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.deadBandHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                 'OPC-UA', 
                 'OPC-DA', 
                 'OPC-DA_SERVER', 
                 'ICCP', 
                 'ICCP_SERVER',
                 'DNP3_SERVER',
                ].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template #default="{ isActive }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        :model-value="isActive"
                        :label="$t('admin.protocolConnections.hoursShift')"
                        hide-details="auto"
                        v-model="editedConnection.hoursShift"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.hoursShiftTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.hoursShiftHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'OPC-UA',
                  'OPC-UA_SERVER',
                  'OPC-DA',
                  'ICCP',
                  'ICCP_SERVER',
                  'ONVIF',
                  'N8N',
                  'MODBUS',
                  'SUNSPEC',
                  'BACNET',
                  'S7',
                  'ADS',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template #default="{ isActive }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        :model-value="isActive"
                        :label="$t('admin.protocolConnections.timeoutMs')"
                        hide-details="auto"
                        v-model="editedConnection.timeoutMs"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.timeoutMsTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.timeoutMsHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'IEC60870-5-101',
                  'IEC60870-5-103',
                  'IEC60870-5-104',
                  'IEC61850',
                  'DNP3',
                  'I104M',
                  'PI_DATA_ARCHIVE_INJECTOR',
                  'PI_DATA_ARCHIVE_CLIENT',
                  'PLC4X',
                  'OPC-UA',
                  'OPC-DA',
                  'ICCP',
                  'ONVIF',
                  'N8N',
                  'MODBUS',
                  'SUNSPEC',
                  'BACNET',
                  'S7',
                  'ADS',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template #default="{ isActive }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :model-value="isActive"
                        :label="$t('admin.protocolConnections.giInterval')"
                        hide-details="auto"
                        v-model="editedConnection.giInterval"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.giIntervalTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.giIntervalHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['IEC60870-5-101', 'IEC60870-5-103', 'IEC60870-5-104'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template #default="{ isActive }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :model-value="isActive"
                        :label="$t('admin.protocolConnections.testCmdInterval')"
                        hide-details="auto"
                        v-model="editedConnection.testCommandInterval"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.testCmdIntervalTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.testCmdIntervalHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['IEC60870-5-101', 'IEC60870-5-103', 'IEC60870-5-104', 'PLCTAG'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template #default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :input-value="active"
                        :label="
                          $t('admin.protocolConnections.timeSyncInterval')
                        "
                        hide-details="auto"
                        v-model="editedConnection.timeSyncInterval"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{
                        $t('admin.protocolConnections.timeSyncIntervalTitle')
                      }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.timeSyncIntervalHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['IEC60870-5-104', 'IEC60870-5-104_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="1"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.k')"
                        hide-details="auto"
                        v-model="editedConnection.k"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.kTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.kHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['IEC60870-5-104', 'IEC60870-5-104_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="1"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.w')"
                        hide-details="auto"
                        v-model="editedConnection.w"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.wTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.wHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['IEC60870-5-104', 'IEC60870-5-104_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="1"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.t0')"
                        hide-details="auto"
                        v-model="editedConnection.t0"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.t0Title') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.t0Hint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['IEC60870-5-104', 'IEC60870-5-104_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="1"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.t1')"
                        hide-details="auto"
                        v-model="editedConnection.t1"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.t1Title') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.t1Hint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['IEC60870-5-104', 'IEC60870-5-104_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="1"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.t2')"
                        hide-details="auto"
                        v-model="editedConnection.t2"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.t2Title') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.t2Hint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['IEC60870-5-104', 'IEC60870-5-104_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="1"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.t3')"
                        hide-details="auto"
                        v-model="editedConnection.t3"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.t3Title') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.t3Hint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'IEC60870-5-101',
                  'IEC60870-5-103',
                  'IEC60870-5-104',
                  'IEC60870-5-101_SERVER',
                  'IEC60870-5-104_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-select
                        :items="itemsSizeOfCOT"
                        :input-value="active"
                        hide-details="auto"
                        v-model="editedConnection.sizeOfCOT"
                        :label="$t('admin.protocolConnections.sizeOfCot')"
                      ></v-select>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.sizeOfCotTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.sizeOfCotHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'IEC60870-5-101',
                  'IEC60870-5-103',
                  'IEC60870-5-104',
                  'IEC60870-5-101_SERVER',
                  'IEC60870-5-104_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-select
                        :items="itemsSizeOfCA"
                        :input-value="active"
                        hide-details="auto"
                        v-model="editedConnection.sizeOfCA"
                        :label="$t('admin.protocolConnections.sizeOfCa')"
                      ></v-select>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.sizeOfCaTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.sizeOfCaHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'IEC60870-5-101',
                  'IEC60870-5-103',
                  'IEC60870-5-104',
                  'IEC60870-5-101_SERVER',
                  'IEC60870-5-104_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-select
                        :items="itemsSizeOfIOA"
                        :input-value="active"
                        hide-details="auto"
                        v-model="editedConnection.sizeOfIOA"
                        label="Size of IOA"
                      ></v-select>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.sizeOfIoaTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.sizeOfIoaHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['IEC60870-5-104_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template>
                <v-switch
                  v-model="editedConnection.serverModeMultiActive"
                  inset
                  color="primary"
                  :label="`${$t('admin.protocolConnections.modeMultiActive')}${
                    editedConnection.serverModeMultiActive
                      ? $t('admin.protocolConnections.modeMultiActiveTrue')
                      : $t('admin.protocolConnections.modeMultiActiveFalse')
                  }`"
                ></v-switch>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'IEC60870-5-104_SERVER',
                  'IEC61850_SERVER',
                  'MODBUS_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="1"
                        :input-value="active"
                        :label="
                          $t('admin.protocolConnections.maxClientConnections')
                        "
                        hide-details="auto"
                        v-model="editedConnection.maxClientConnections"
                      >
                      </v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{
                        $t(
                          'admin.protocolConnections.maxClientConnectionsTitle'
                        )
                      }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{
                        $t('admin.protocolConnections.maxClientConnectionsHint')
                      }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'IEC60870-5-104_SERVER',
                  'IEC60870-5-101_SERVER',
                  'IEC61850_SERVER',
                  'PI_DATA_ARCHIVE_INJECTOR',
                  'PI_DATA_ARCHIVE_CLIENT',
                  'N8N',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="1"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.maxQueueSize')"
                        hide-details="auto"
                        v-model="editedConnection.maxQueueSize"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.maxQueueSizeTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.maxQueueSizeHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <template v-if="isIecServer">
              <v-list-item>
                <v-switch
                  :model-value="editedConnection.localSelectConfirm === true"
                  @update:model-value="
                    editedConnection.localSelectConfirm = $event
                  "
                  inset
                  color="primary"
                  :label="$t('admin.protocolConnections.localSelectConfirm')"
                  :hint="$t('admin.protocolConnections.localSelectConfirmHint')"
                  persistent-hint
                ></v-switch>
              </v-list-item>
              <v-list-item>
                <v-select
                  :items="['ignore', 'reject', 'set']"
                  :model-value="editedConnection.clockSyncMode || 'ignore'"
                  @update:model-value="editedConnection.clockSyncMode = $event"
                  :label="$t('admin.protocolConnections.clockSyncMode')"
                  :hint="$t('admin.protocolConnections.clockSyncModeHint')"
                  persistent-hint
                ></v-select>
              </v-list-item>
              <v-list-item v-if="editedConnection.clockSyncMode === 'set'">
                <v-row>
                  <v-col v-for="field in clockSyncFields" :key="field.name">
                    <v-text-field
                      type="number"
                      min="0"
                      :model-value="
                        editedConnection[field.name] ?? field.default
                      "
                      @update:model-value="
                        editedConnection[field.name] = $event
                      "
                      :label="$t('admin.protocolConnections.' + field.name)"
                      hide-details="auto"
                    ></v-text-field>
                  </v-col>
                </v-row>
              </v-list-item>
            </template>

            <v-list-item
              v-if="
                ['DNP3', 'IEC61850'].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.class0Scan')"
                        hide-details="auto"
                        v-model="editedConnection.class0ScanInterval"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.class0ScanTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.class0ScanHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="['DNP3'].includes(editedConnection.protocolDriver)"
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.class1Scan')"
                        hide-details="auto"
                        v-model="editedConnection.class1ScanInterval"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.class1ScanTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.class1ScanHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="['DNP3'].includes(editedConnection.protocolDriver)"
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.class2Scan')"
                        hide-details="auto"
                        v-model="editedConnection.class2ScanInterval"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.class2ScanTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.class2ScanHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="['DNP3'].includes(editedConnection.protocolDriver)"
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.class3Scan')"
                        hide-details="auto"
                        v-model="editedConnection.class3ScanInterval"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.class3ScanTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.class3ScanHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="['DNP3'].includes(editedConnection.protocolDriver)"
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.timeSyncMode')"
                        hide-details="auto"
                        v-model="editedConnection.timeSyncMode"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.timeSyncModeTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.timeSyncModeHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="['DNP3', 'DNP3_SERVER'].includes(editedConnection.protocolDriver)"
            >
              <v-switch
                v-model="editedConnection.enableUnsolicited"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.enableUnsolicited')}${
                  editedConnection.enableUnsolicited
                    ? $t('admin.protocolConnections.enableUnsolicitedTrue')
                    : $t('admin.protocolConnections.enableUnsolicitedFalse')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>

            <v-list-item
              v-if="['DNP3'].includes(editedConnection.protocolDriver)"
            >
              <v-row>
                <v-col>
                  <v-select
                    v-model="editedConnection.rangeScans"
                    :items="editedConnection.rangeScans"
                    :item-title="
                      (item) =>
                        `G:${item.group} V:${item.variation} A:${item.startAddress}-${item.stopAddress} P:${item.period}s`
                    "
                    :item-value="(item) => item"
                    chips
                    small-chips
                    closable-chips
                    :label="$t('admin.protocolConnections.rangeScans')"
                    multiple
                  ></v-select>
                </v-col>
                <v-col>
                  <v-btn
                    color="blue darken-1"
                    text
                    variant="tonal"
                    @click="dialogAddRangeScan = true"
                  >
                    <v-icon> mdi-plus </v-icon>
                    {{ $t('admin.protocolConnections.rangeScanAddNew') }}
                  </v-btn>
                </v-col>
              </v-row>

              <v-dialog
                v-model="dialogAddRangeScan"
                max-width="400"
                class="pa-8"
              >
                <v-card>
                  <v-card-title class="headline">
                    {{ $t('admin.protocolConnections.rangeScanAddNew') }}
                  </v-card-title>

                  <v-card-title class="headline">
                    <v-text-field
                      :label="$t('admin.protocolConnections.rangeScanGroup')"
                      autofocus
                      type="number"
                      min="1"
                      v-model="newRangeScan.group"
                    ></v-text-field>

                    <v-text-field
                      :label="
                        $t('admin.protocolConnections.rangeScanVariation')
                      "
                      type="number"
                      min="0"
                      v-model="newRangeScan.variation"
                    ></v-text-field>

                    <v-text-field
                      :label="$t('admin.protocolConnections.rangeScanStart')"
                      type="number"
                      min="0"
                      v-model="newRangeScan.startAddress"
                    ></v-text-field>

                    <v-text-field
                      :label="$t('admin.protocolConnections.rangeScanStop')"
                      type="number"
                      min="0"
                      v-model="newRangeScan.stopAddress"
                    ></v-text-field>

                    <v-text-field
                      :label="$t('admin.protocolConnections.rangeScanPeriod')"
                      type="number"
                      min="1"
                      v-model="newRangeScan.period"
                    ></v-text-field>
                  </v-card-title>

                  <v-card-actions>
                    <v-spacer></v-spacer>
                    <v-btn
                      color="orange darken-1"
                      text
                      variant="tonal"
                      @click="dialogAddRangeScan = false"
                    >
                      {{ $t('common.cancel') }}
                    </v-btn>
                    <v-btn
                      color="blue darken-1"
                      text
                      variant="tonal"
                      @click="addNewRangeScan"
                    >
                      {{ $t('common.ok') }}
                    </v-btn>
                  </v-card-actions>
                </v-card>
              </v-dialog>
            </v-list-item>

            <v-list-item
              v-if="
                ['IEC60870-5-101', 'IEC60870-5-103', 'IEC60870-5-101_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="1"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.timeoutAck')"
                        hide-details="auto"
                        v-model="editedConnection.timeoutForACK"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.timeoutAckTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.timeoutAckHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['IEC60870-5-101', 'IEC60870-5-103', 'IEC60870-5-101_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="1"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.timeoutRepeat')"
                        hide-details="auto"
                        v-model="editedConnection.timeoutRepeat"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.timeoutRepeatTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.timeoutRepeatHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['IEC60870-5-101', 'IEC60870-5-103', 'IEC60870-5-101_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-select
                        :items="sizeOfLinkAddressItems"
                        :input-value="active"
                        hide-details="auto"
                        v-model="editedConnection.sizeOfLinkAddress"
                        :label="
                          $t('admin.protocolConnections.sizeOfLinkAddress')
                        "
                      ></v-select>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{
                        $t('admin.protocolConnections.sizeOfLinkAddressTitle')
                      }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{
                        $t('admin.protocolConnections.sizeOfLinkAddressHint')
                      }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['IEC60870-5-101', 'IEC60870-5-103', 'IEC60870-5-101_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <v-switch
                v-model="editedConnection.useSingleCharACK"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.singleCharAck')}${
                  editedConnection.useSingleCharACK
                    ? $t('admin.protocolConnections.singleCharAckTrue')
                    : $t('admin.protocolConnections.singleCharAckFalse')
                }`"
              ></v-switch>
            </v-list-item>

            <v-list-item
              class="ma-0"
              v-if="
                [
                  'ADS',
                  'OPC-UA',
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'OPC-UA_SERVER',
                  'IEC61850',
                  'OPC-DA',
                  'ICCP',
                  'ICCP_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <v-switch
                class="ma-0"
                v-model="editedConnection.useSecurity"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.useSecurity')}${
                  editedConnection.useSecurity
                    ? $t('admin.protocolConnections.useSecurityTrue')
                    : $t('admin.protocolConnections.useSecurityFalse')
                }`"
              ></v-switch>
            </v-list-item>

            <v-list-item
              class="ma-0"
              v-if="
                ['DNP3', 'DNP3_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <v-select
                :items="connectionModeDnp3Items"
                :label="$t('admin.protocolConnections.connectionMode')"
                v-model="editedConnection.connectionMode"
                outlined
              ></v-select>
            </v-list-item>

            <v-list-item
              class="ma-0"
              v-if="['MODBUS', 'SUNSPEC'].includes(editedConnection.protocolDriver)"
            >
              <v-select
                :items="connectionModeModbusItems"
                :label="$t('admin.protocolConnections.connectionMode')"
                v-model="editedConnection.connectionMode"
                outlined
              ></v-select>
            </v-list-item>

            <v-list-item
              class="ma-0"
              v-if="editedConnection.protocolDriver === 'MODBUS_SERVER'"
            >
              <v-select
                :items="connectionModeModbusServerItems"
                :label="$t('admin.protocolConnections.connectionMode')"
                v-model="editedConnection.connectionMode"
                outlined
              ></v-select>
            </v-list-item>
          </v-list>
        </v-card>

        <v-card v-if="connectionTabs.tcp" v-show="connectionSection === 'tcp'" variant="flat">
          <v-list flat density="compact" shaped>
            <v-list-item
              v-if="
                [
                  'IEC60870-5-104_SERVER',
                  'IEC61850_SERVER',
                  'I104M',
                  'MODBUS_SERVER',
                  'NODE-RED',
                  'N8N',
                  'OPC-UA_SERVER',
                  'ICCP_SERVER',
                  'ONVIF',
                ].includes(editedConnection.protocolDriver) ||
                (['DNP3', 'DNP3_SERVER'].includes(
                  editedConnection.protocolDriver
                ) &&
                  (editedConnection.connectionMode !== 'Serial'))
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :rules="[rules.required, rules.ipPort]"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.bindIpPort')"
                        hide-details="auto"
                        v-model="editedConnection.ipAddressLocalBind"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.bindIpPortTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.bindIpPortHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'IEC60870-5-104_SERVER',
                  'IEC60870-5-104',
                  'IEC61850',
                  'IEC61850_SERVER',
                  'DNP3_SERVER',
                  'I104M',
                  'PLCTAG',
                  'MODBUS',
                  'SUNSPEC',
                  'MODBUS_SERVER',
                  'NODE-RED',
                  'N8N',
                  'OPC-UA_SERVER',
                  'ICCP',
                  'ICCP_SERVER',
                ].includes(editedConnection.protocolDriver) ||
                (['DNP3'].includes(editedConnection.protocolDriver) &&
                  (editedConnection.connectionMode.endsWith('Active') ||
                    editedConnection.connectionMode === 'UDP'))
              "
            >
              <v-row>
                <v-col>
                  <v-select
                    v-model="editedConnection.ipAddresses"
                    :items="editedConnection.ipAddresses"
                    chips
                    small-chips
                    closable-chips
                    :label="$t('admin.protocolConnections.remoteIpAddresses')"
                    multiple
                  ></v-select>
                </v-col>
                <v-col>
                  <v-btn
                    color="blue darken-1"
                    text
                    variant="tonal"
                    @click="dialogAddIP = true"
                  >
                    <v-icon> mdi-plus </v-icon>
                    {{ $t('admin.protocolConnections.remoteIpAddressAdd') }}
                  </v-btn>
                </v-col>
              </v-row>

              <v-dialog v-model="dialogAddIP" max-width="400" class="pa-8">
                <v-card>
                  <v-card-title class="headline">
                    {{ $t('admin.protocolConnections.remoteIpAddressAdd') }}
                  </v-card-title>

                  <v-card-title class="headline">
                    <v-text-field
                      autofocus
                      label="New IP"
                      v-model="newIP"
                      :rules="[rules.required, rules.ipPort]"
                    ></v-text-field>
                  </v-card-title>

                  <v-card-actions>
                    <v-spacer></v-spacer>
                    <v-btn
                      color="orange darken-1"
                      text
                      variant="tonal"
                      @click="dialogAddIP = false"
                    >
                      {{ $t('common.cancel') }}
                    </v-btn>

                    <v-btn
                      color="blue darken-1"
                      text
                      variant="tonal"
                      @click="addNewIP"
                    >
                      {{ $t('common.ok') }}
                    </v-btn>
                  </v-card-actions>
                </v-card>
              </v-dialog>
            </v-list-item>
          </v-list>
        </v-card>

        <v-card v-if="connectionTabs.tls" v-show="connectionSection === 'tls'" variant="flat">

          <v-list flat density="compact" shaped>
            <v-list-item
              v-if="
                [
                  'ADS',
                  'IEC60870-5-104',
                  'IEC60870-5-104_SERVER',
                  'IEC61850',
                  'IEC61850_SERVER',
                  'DNP3',
                  'DNP3_SERVER',
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'OPC-UA_SERVER',
                  'OPC-DA',
                  'OPC-UA',
                  'ICCP',
                  'ICCP_SERVER',
                  'MODBUS',
                  'SUNSPEC',
                  'MODBUS_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="
                          $t(
                            'admin.protocolConnections.localCertificateFilePath'
                          )
                        "
                        hide-details="auto"
                        v-model="editedConnection.localCertFilePath"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{
                        $t(
                          'admin.protocolConnections.localCertificateFilePathTitle'
                        )
                      }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{
                        $t(
                          'admin.protocolConnections.localCertificateFilePathHint'
                        )
                      }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['OPC-UA'].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-select
                        :items="securityModeItems"
                        :input-value="active"
                        hide-details="auto"
                        v-model="editedConnection.securityMode"
                        :label="$t('admin.protocolConnections.securityMode')"
                      ></v-select>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.securityModeTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.securityModeHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['OPC-UA'].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-select
                        :items="securityPolicyItems"
                        :input-value="active"
                        hide-details="auto"
                        v-model="editedConnection.securityPolicy"
                        :label="$t('admin.protocolConnections.securityPolicy')"
                      ></v-select>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.securityPolicyTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.securityPolicyHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'OPC-UA',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.pfxFilePath')"
                        hide-details="auto"
                        v-model="editedConnection.pfxFilePath"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.pfxFilePathTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.pfxFilePathHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'OPC-UA',
                  'IEC60870-5-104_SERVER',
                  'IEC60870-5-104',
                  'IEC61850',
                  'IEC61850_SERVER',
                  'ICCP',
                  'ICCP_SERVER',
                  'N8N',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.passphrase')"
                        hide-details="auto"
                        v-model="editedConnection.passphrase"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.passphraseTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.passphraseHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'ADS',
                  'DNP3',
                  'DNP3_SERVER',
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'OPC-UA_SERVER',
                  'IEC61850',
                  'IEC61850_SERVER',
                  'ICCP',
                  'ICCP_SERVER',
                  'MODBUS',
                  'SUNSPEC',
                  'MODBUS_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="
                          $t('admin.protocolConnections.privateCertificateFile')
                        "
                        hide-details="auto"
                        v-model="editedConnection.privateKeyFilePath"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{
                        $t(
                          'admin.protocolConnections.privateCertificateFileTitle'
                        )
                      }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{
                        $t(
                          'admin.protocolConnections.privateCertificateFileHint'
                        )
                      }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['MODBUS', 'SUNSPEC', 'MODBUS_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="password"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.privateKeyPassphrase')"
                        hide-details="auto"
                        v-model="editedConnection.privateKeyPassphrase"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.privateKeyPassphraseTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.privateKeyPassphraseHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'DNP3', 
                  'DNP3_SERVER', 
                  'OPC-DA', 
                  'OPC-DA_SERVER',
                  'MODBUS',
                  'SUNSPEC',
                  'MODBUS_SERVER',
                ].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="
                          $t(
                            'admin.protocolConnections.peerCertificateFilePath'
                          )
                        "
                        hide-details="auto"
                        v-model="editedConnection.peerCertFilePath"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{
                        $t(
                          'admin.protocolConnections.peerCertificateFilePathTitle'
                        )
                      }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{
                        $t(
                          'admin.protocolConnections.peerCertificateFilePathHint'
                        )
                      }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'ADS',
                  'IEC60870-5-104_SERVER',
                  'IEC60870-5-104',
                  'IEC61850',
                  'IEC61850_SERVER',
                  'ICCP',
                  'ICCP_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <v-row>
                <v-col>
                  <v-select
                    v-model="editedConnection.peerCertFilesPaths"
                    :items="editedConnection.peerCertFilesPaths"
                    chips
                    small-chips
                    closable-chips
                    :label="
                      $t('admin.protocolConnections.peerCertificateFilesPaths')
                    "
                    multiple
                  ></v-select>
                </v-col>
                <v-col>
                  <v-btn
                    color="blue darken-1"
                    text
                    variant="tonal"
                    @click="dialogAddCertPath = true"
                  >
                    <v-icon> mdi-plus </v-icon>
                    {{
                      $t(
                        'admin.protocolConnections.peerCertificateFilesPathsAdd'
                      )
                    }}
                  </v-btn>
                </v-col>
              </v-row>
              <v-dialog
                v-model="dialogAddCertPath"
                max-width="400"
                class="pa-8"
              >
                <v-card>
                  <v-card-title class="headline">
                    {{
                      $t(
                        'admin.protocolConnections.peerCertificateFilesPathsAdd'
                      )
                    }}
                  </v-card-title>

                  <v-card-title class="headline">
                    <v-text-field
                      label="New Path"
                      v-model="newCertPath"
                    ></v-text-field>
                  </v-card-title>

                  <v-card-actions>
                    <v-spacer></v-spacer>

                    <v-btn
                      color="orange darken-1"
                      text
                      variant="tonal"
                      @click="dialogAddCertPath = false"
                    >
                      {{ $t('common.cancel') }}
                    </v-btn>

                    <v-btn
                      color="blue darken-1"
                      text
                      variant="tonal"
                      @click="addNewCertPath"
                    >
                      {{ $t('common.ok') }}
                    </v-btn>
                  </v-card-actions>
                </v-card>
              </v-dialog>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'ADS',
                  'IEC60870-5-104',
                  'IEC60870-5-104_SERVER',
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'IEC61850',
                  'IEC61850_SERVER',
                  'ICCP',
                  'ICCP_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="
                          $t(
                            'admin.protocolConnections.rootCertificateFilePath'
                          )
                        "
                        hide-details="auto"
                        v-model="editedConnection.rootCertFilePath"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{
                        $t(
                          'admin.protocolConnections.rootCertificateFilePathTitle'
                        )
                      }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{
                        $t(
                          'admin.protocolConnections.rootCertificateFilePathHint'
                        )
                      }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'DNP3', 
                  'DNP3_SERVER',
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'MODBUS',
                  'SUNSPEC',
                  'MODBUS_SERVER',
                ].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="
                          $t('admin.protocolConnections.opensslCypherList')
                        "
                        hide-details="auto"
                        v-model="editedConnection.cipherList"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{
                        $t('admin.protocolConnections.opensslCypherListTitle')
                      }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{
                        $t('admin.protocolConnections.opensslCypherListHint')
                      }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'DNP3',
                  'DNP3_SERVER',
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'ICCP',
                  'ICCP_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <v-switch
                v-model="editedConnection.allowTLSv10"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.allowTls10')}${
                  editedConnection.allowTLSv10
                    ? $t('admin.protocolConnections.allowTls10True')
                    : $t('admin.protocolConnections.allowTls10False')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'DNP3',
                  'DNP3_SERVER',
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'ICCP',
                  'ICCP_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <v-switch
                v-model="editedConnection.allowTLSv11"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.allowTls11')}${
                  editedConnection.allowTLSv11
                    ? $t('admin.protocolConnections.allowTls11True')
                    : $t('admin.protocolConnections.allowTls11False')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'DNP3',
                  'DNP3_SERVER',
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'ICCP',
                  'ICCP_SERVER',
                  'MODBUS',
                  'SUNSPEC',
                  'MODBUS_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <v-switch
                v-model="editedConnection.allowTLSv12"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.allowTls12')}${
                  editedConnection.allowTLSv12
                    ? $t('admin.protocolConnections.allowTls12True')
                    : $t('admin.protocolConnections.allowTls12False')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'DNP3',
                  'DNP3_SERVER',
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'ICCP',
                  'ICCP_SERVER',
                  'MODBUS',
                  'SUNSPEC',
                  'MODBUS_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <v-switch
                v-model="editedConnection.allowTLSv13"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.allowTls13')}${
                  editedConnection.allowTLSv13
                    ? $t('admin.protocolConnections.allowTls13True')
                    : $t('admin.protocolConnections.allowTls13False')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'IEC60870-5-104',
                  'IEC60870-5-104_SERVER',
                  'IEC61850',
                  'IEC61850_SERVER',
                  'ICCP',
                  'ICCP_SERVER',
                  'MODBUS',
                  'SUNSPEC',
                  'MODBUS_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <v-switch
                v-model="editedConnection.allowOnlySpecificCertificates"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.allowSpecificCerts')}${
                  editedConnection.allowOnlySpecificCertificates
                    ? $t('common.true')
                    : $t('common.false')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'IEC60870-5-104',
                  'IEC60870-5-104_SERVER',
                  'MQTT-SPARKPLUG-B',
                  'SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'IEC61850',
                  'IEC61850_SERVER',
                  'ICCP',
                  'ICCP_SERVER',
                  'MODBUS',
                  'SUNSPEC',
                  'MODBUS_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <v-switch
                v-model="editedConnection.chainValidation"
                inset
                color="primary"
                :label="`${$t(
                  'admin.protocolConnections.certChainValidation'
                )}${
                  editedConnection.chainValidation
                    ? $t('common.true')
                    : $t('common.false')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'OPC-UA',
                  'ICCP',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <v-switch
                v-model="editedConnection.autoAcceptUntrustedCertificates"
                inset
                color="primary"
                :label="`${$t(
                  'admin.protocolConnections.autoAcceptUntrustedCertificates'
                )}${
                  editedConnection.autoAcceptUntrustedCertificates
                    ? $t('common.true')
                    : $t('common.false')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>
          </v-list>
        </v-card>

        <v-card v-if="connectionTabs.pubSub" v-show="connectionSection === 'pubSub'" variant="flat">
          <v-card-subtitle
            v-if="editedConnection.protocolDriver === 'MQTT'"
            class="text-wrap"
          >
            {{ $t('admin.protocolConnections.s7CommandsHint') }}
          </v-card-subtitle>

          <v-list flat density="compact" shaped>
            <v-list-item
              v-if="
                [
                  'MQTT-SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'OPC-UA',
                  'OPC-UA_SERVER',
                  'IEC61850',
                  'IEC61850_SERVER',
                  'PI_DATA_ARCHIVE_INJECTOR',
                  'PI_DATA_ARCHIVE_CLIENT',
                  'PLC4X',
                  'OPC-DA',
                  'OPC-DA_SERVER',
                  'ICCP_SERVER',
                  'NODE-RED',
                  'N8N',
                ].includes(editedConnection.protocolDriver)
                ||
                [
                  'ICCP',
                  'DNP3_SERVER',
                  'IEC60870-5-101_SERVER',
                  'IEC60870-5-104_SERVER',
                  'MODBUS',
                ].includes(editedConnection.protocolDriver) && editedConnection.autoCreateTags
              "
            >
              <v-row>
                <v-col>
                  <v-select
                    v-model="editedConnection.topics"
                    :items="editedConnection.topics"
                    chips
                    small-chips
                    closable-chips
                    :label="$t('admin.protocolConnections.topics')"
                    multiple
                  ></v-select>
                </v-col>
                <v-col>
                  <v-btn
                    color="blue darken-1"
                    text
                    variant="tonal"
                    @click="dialogAddTopic = true"
                  >
                    <v-icon> mdi-plus </v-icon>
                    {{ $t('admin.protocolConnections.topicsAddNew') }}
                  </v-btn>
                </v-col>
              </v-row>

              <v-dialog v-model="dialogAddTopic" max-width="450" class="pa-8">
                <v-card>
                  <v-card-title class="headline">
                    {{ $t('admin.protocolConnections.topicsAddNew') }}
                  </v-card-title>

                  <v-card-title class="headline">
                    <v-text-field
                      autofocus
                      :label="$t('admin.protocolConnections.topicsNew')"
                      v-model="newTopic"
                      :rules="[rules.required, rules.topic]"
                    ></v-text-field>
                  </v-card-title>

                  <v-card-actions>
                    <v-spacer></v-spacer>

                    <v-btn
                      color="orange darken-1"
                      text
                      variant="tonal"
                      @click="dialogAddTopic = false"
                    >
                      {{ $t('common.cancel') }}
                    </v-btn>

                    <v-btn
                      color="blue darken-1"
                      text
                      variant="tonal"
                      @click="addNewTopic"
                    >
                      {{ $t('common.ok') }}
                    </v-btn>
                  </v-card-actions>
                </v-card>
              </v-dialog>
            </v-list-item>

            <v-list-item
              v-if="
                ['ICCP', 'ICCP_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        :rules="[rules.required]"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.localAeQualifier')"
                        hide-details="auto"
                        v-model="editedConnection.localAeQualifier"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.localAeQualifierTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.localAeQualifierHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['ICCP', 'ICCP_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.localApTitle')"
                        hide-details="auto"
                        v-model="editedConnection.localApTitle"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.localApTitleTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.localApTitleHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['ICCP', 'ICCP_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        :rules="[rules.required]"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.remoteAeQualifier')"
                        hide-details="auto"
                        v-model="editedConnection.remoteAeQualifier"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.remoteAeQualifierTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.remoteAeQualifierHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['ICCP', 'ICCP_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.remoteApTitle')"
                        hide-details="auto"
                        v-model="editedConnection.remoteApTitle"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.remoteApTitleTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.remoteApTitleHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['MQTT-SPARKPLUG-B', 'MQTT'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <v-row>
                <v-col>
                  <v-select
                    v-model="editedConnection.topicsAsFiles"
                    :items="editedConnection.topicsAsFiles"
                    chips
                    small-chips
                    closable-chips
                    :label="$t('admin.protocolConnections.topicsAsFiles')"
                    multiple
                  ></v-select>
                </v-col>
                <v-col>
                  <v-btn
                    color="blue"
                    text
                    variant="tonal"
                    @click="dialogAddTopicAsFile = true"
                  >
                    <v-icon> mdi-plus </v-icon>
                    {{ $t('admin.protocolConnections.topicsAddNew') }}
                  </v-btn>
                </v-col>
              </v-row>

              <v-dialog
                v-model="dialogAddTopicAsFile"
                max-width="450"
                class="pa-8"
              >
                <v-card>
                  <v-card-title class="headline">
                    {{ $t('admin.protocolConnections.topicsAsFilesAddNew') }}
                  </v-card-title>

                  <v-card-title class="headline">
                    <v-text-field
                      autofocus
                      :label="$t('admin.protocolConnections.topicsNew')"
                      v-model="newTopicAsFile"
                      :rules="[rules.required, rules.topic]"
                    ></v-text-field>
                  </v-card-title>

                  <v-card-actions>
                    <v-spacer></v-spacer>

                    <v-btn
                      color="orange darken-1"
                      text
                      variant="tonal"
                      @click="dialogAddTopicAsFile = false"
                    >
                      {{ $t('common.cancel') }}
                    </v-btn>

                    <v-btn
                      color="blue darken-1"
                      text
                      @click="addNewTopicAsFile()"
                    >
                      {{ $t('common.ok') }}
                    </v-btn>
                  </v-card-actions>
                </v-card>
              </v-dialog>
            </v-list-item>

            <v-list-item
              v-if="
                ['MQTT-SPARKPLUG-B', 'MQTT'].includes(
                  editedConnection.protocolDriver
                )
              "
              :label="$t('admin.protocolConnections.topicsScripted')"
            >
              <v-row fill-height>
                <v-col fill-height>
                  <v-card density="compact" tile>
                    <v-card-text> Scripted Topics </v-card-text>
                    <template
                      v-for="(item, index) in editedConnection.topicsScripted"
                    >
                      <v-container :key="item.dummy" v-if="true" fluid>
                        <v-card density="compact">
                          <v-card-text density="compact">
                            <v-text-field
                              style="font-size: 1em"
                              density="compact"
                              :label="$t('admin.protocolConnections.topic')"
                              v-model="item.topic"
                              :rules="[rules.required, rules.topic]"
                            ></v-text-field>

                            <v-textarea
                              row-height="20"
                              auto-grow
                              style="font-size: 0.9em; font-family: monospace"
                              class="ma-0"
                              outlined
                              rows="4"
                              density="compact"
                              :label="
                                $t('admin.protocolConnections.topicScript')
                              "
                              v-model="item.script"
                              :rules="[rules.required]"
                            ></v-textarea>

                            <v-btn
                              class="ma-0"
                             
                              x-small
                              color="red"
                              text
                              variant="tonal"
                              @click="deleteTopicScripted(index)"
                            >
                              <v-icon> mdi-minus </v-icon>
                              {{
                                $t('admin.protocolConnections.topicDelete') +
                                ' - ' +
                                item.topic
                              }}
                            </v-btn>
                          </v-card-text>
                        </v-card>
                      </v-container>
                    </template>
                    <v-card-text>
                      <v-btn
                        class="ma-0"
                       
                        x-small
                        color="blue"
                        text
                        variant="tonal"
                        @click="addNewTopicScripted"
                      >
                        <v-icon> mdi-plus </v-icon>
                        {{ $t('admin.protocolConnections.topicsScriptedNew') }}
                      </v-btn>
                    </v-card-text>
                  </v-card>
                </v-col>
              </v-row>
            </v-list-item>

            <v-list-item
              class="mt-4"
              v-if="
                [
                  'MQTT-SPARKPLUG-B',
                  'MQTT',
                  'MQTT-UNS',
                  'PI_DATA_ARCHIVE_INJECTOR',
                  'PI_DATA_ARCHIVE_CLIENT',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.clientId')"
                        hide-details="auto"
                        v-model="editedConnection.clientId"
                        :rules="[rules.subtopic]"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.clientIdTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.clientIdHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['MQTT-SPARKPLUG-B', 'OPC-UA_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.groupId')"
                        hide-details="auto"
                        v-model="editedConnection.groupId"
                        :rules="[rules.subtopic]"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.groupIdTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.groupIdHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['MQTT-SPARKPLUG-B'].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.edgeNodeId')"
                        hide-details="auto"
                        v-model="editedConnection.edgeNodeId"
                        :rules="[rules.subtopic]"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.edgeNodeIdTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.edgeNodeIdHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['MQTT-SPARKPLUG-B'].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.deviceId')"
                        hide-details="auto"
                        v-model="editedConnection.deviceId"
                        :rules="[rules.subtopic]"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.deviceIdTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.deviceIdHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'MQTT-SPARKPLUG-B',
                  'PI_DATA_ARCHIVE_INJECTOR',
                  'PI_DATA_ARCHIVE_CLIENT',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.scadaHostId')"
                        hide-details="auto"
                        v-model="editedConnection.scadaHostId"
                        :rules="[rules.subtopic]"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.scadaHostIdTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.scadaHostIdHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['MQTT-SPARKPLUG-B', 'MQTT', 'MQTT-UNS'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="
                          $t('admin.protocolConnections.publishTopicRoot')
                        "
                        hide-details="auto"
                        v-model="editedConnection.publishTopicRoot"
                        :rules="[rules.topicRoot]"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{
                        $t('admin.protocolConnections.publishTopicRootTitle')
                      }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.publishTopicRootHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>
          </v-list>
        </v-card>


        <v-card v-if="connectionTabs.uaPubSub" v-show="connectionSection === 'uaPubSub'" variant="flat">

          <v-list flat density="compact" shaped>
            <v-list-item v-for="f in uaPubSubFields" :key="f.key">
              <v-row>
                <v-col>
                  <v-combobox
                    v-if="f.list"
                    :label="$t(`admin.protocolConnections.${f.label}`)"
                    hide-details="auto"
                    :model-value="editedConnection[f.key] ?? []"
                    @update:model-value="editedConnection[f.key] = $event"
                    multiple
                    chips
                    closable-chips
                  ></v-combobox>
                  <v-switch
                    v-else-if="f.toggle"
                    :label="$t(`admin.protocolConnections.${f.label}`)"
                    hide-details
                    inset
                    color="primary"
                    :model-value="!!editedConnection[f.key]"
                    @update:model-value="editedConnection[f.key] = $event"
                  ></v-switch>
                  <v-select
                    v-else-if="f.items"
                    :items="f.items"
                    :label="$t(`admin.protocolConnections.${f.label}`)"
                    hide-details="auto"
                    :model-value="editedConnection[f.key] || f.def"
                    @update:model-value="editedConnection[f.key] = $event"
                  ></v-select>
                  <v-text-field
                    v-else
                    :type="f.max === undefined ? 'text' : 'number'"
                    :min="f.min"
                    :max="f.max"
                    :label="$t(`admin.protocolConnections.${f.label}`)"
                    hide-details="auto"
                    :model-value="editedConnection[f.key] ?? f.def"
                    @update:model-value="editedConnection[f.key] = $event"
                    :rules="f.rules"
                  ></v-text-field>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t(`admin.protocolConnections.${f.label}`) }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t(`admin.protocolConnections.${f.hint}`) }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
          </v-list>
        </v-card>

        <v-card v-if="connectionTabs.sparkplug" v-show="connectionSection === 'sparkplug'" variant="flat">
          <v-card-subtitle class="text-wrap">
            {{ $t('admin.protocolConnections.s7CommandsHint') }}
          </v-card-subtitle>

          <v-list flat density="compact" shaped>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-select
                    :items="sparkplugRoleItems"
                    :label="$t('admin.protocolConnections.sparkplugRole')"
                    hide-details="auto"
                    :model-value="sparkplugRole"
                    @update:model-value="editedConnection.sparkplugRole = $event"
                  ></v-select>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.sparkplugRole') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.sparkplugRoleHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
            <v-list-item v-for="f in sparkplugFields" :key="f.key">
              <v-row>
                <v-col>
                  <v-combobox
                    v-if="f.list"
                    :label="$t(`admin.protocolConnections.${f.label}`)"
                    hide-details="auto"
                    :model-value="editedConnection[f.key] ?? []"
                    @update:model-value="editedConnection[f.key] = $event"
                    multiple
                    chips
                    closable-chips
                  ></v-combobox>
                  <v-text-field
                    v-else
                    type="text"
                    :label="$t(`admin.protocolConnections.${f.label}`)"
                    hide-details="auto"
                    :model-value="editedConnection[f.key] ?? ''"
                    @update:model-value="editedConnection[f.key] = $event"
                    :rules="
                      f.key === 'clientId'
                        ? []
                        : f.required
                        ? [rules.required, rules.sparkplugId]
                        : [rules.sparkplugId]
                    "
                  ></v-text-field>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t(`admin.protocolConnections.${f.label}`) }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t(`admin.protocolConnections.${f.hint}`) }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
          </v-list>
        </v-card>

        <v-card v-if="connectionTabs.s7" v-show="connectionSection === 's7'" variant="flat">
          <v-card-subtitle class="text-wrap">
            {{ $t('admin.protocolConnections.s7CommandsHint') }}
          </v-card-subtitle>

          <v-list flat density="compact" shaped>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-combobox
                    :label="$t('admin.protocolConnections.s7Addresses')"
                    hide-details="auto"
                    v-model="editedConnection.ipAddresses"
                    multiple
                    chips
                    closable-chips
                  ></v-combobox>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.s7Addresses') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.s7AddressesHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
            <v-list-item v-for="f in s7Fields" :key="f.key">
              <v-row>
                <v-col>
                  <v-text-field
                    :type="f.max === undefined ? 'text' : 'number'"
                    :min="f.min"
                    :max="f.max"
                    :label="$t(`admin.protocolConnections.${f.label}`)"
                    hide-details="auto"
                    :model-value="editedConnection[f.key] ?? f.def"
                    @update:model-value="editedConnection[f.key] = $event"
                  ></v-text-field>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t(`admin.protocolConnections.${f.label}`) }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t(`admin.protocolConnections.${f.hint}`) }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
          </v-list>
        </v-card>

        <v-card v-if="connectionTabs.ads" v-show="connectionSection === 'ads'" variant="flat">
          <v-card-subtitle class="text-wrap">
            {{ $t('admin.protocolConnections.adsCommandsHint') }}
          </v-card-subtitle>

          <v-list flat density="compact" shaped>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-combobox
                    :label="$t('admin.protocolConnections.adsAddresses')"
                    hide-details="auto"
                    v-model="editedConnection.ipAddresses"
                    multiple
                    chips
                    closable-chips
                  ></v-combobox>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.adsAddresses') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.adsAddressesHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
            <v-list-item v-for="f in adsFields" :key="f.key">
              <v-row>
                <v-col>
                  <v-switch
                    v-if="f.toggle"
                    color="primary"
                    inset
                    hide-details
                    :label="$t(`admin.protocolConnections.${f.label}`)"
                    :model-value="editedConnection[f.key] ?? f.def"
                    @update:model-value="editedConnection[f.key] = !!$event"
                  ></v-switch>
                  <v-combobox
                    v-else-if="f.list"
                    :label="$t(`admin.protocolConnections.${f.label}`)"
                    hide-details="auto"
                    :model-value="editedConnection[f.key] ?? []"
                    @update:model-value="editedConnection[f.key] = $event"
                    multiple
                    chips
                    closable-chips
                  ></v-combobox>
                  <v-text-field
                    v-else
                    :type="f.max === undefined ? 'text' : 'number'"
                    :min="f.min"
                    :max="f.max"
                    :label="$t(`admin.protocolConnections.${f.label}`)"
                    hide-details="auto"
                    :model-value="editedConnection[f.key] ?? f.def"
                    @update:model-value="editedConnection[f.key] = $event"
                  ></v-text-field>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t(`admin.protocolConnections.${f.label}`) }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t(`admin.protocolConnections.${f.hint}`) }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
          </v-list>
        </v-card>

        <v-card v-if="connectionTabs.bacnet" v-show="connectionSection === 'bacnet'" variant="flat">

          <v-list flat density="compact" shaped>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-combobox
                    :label="$t('admin.protocolConnections.bacnetAddresses')"
                    hide-details="auto"
                    v-model="editedConnection.ipAddresses"
                    multiple
                    chips
                    closable-chips
                  ></v-combobox>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.bacnetAddressesTitle') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.bacnetAddressesHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-combobox
                    :label="$t('admin.protocolConnections.deviceInstances')"
                    hide-details="auto"
                    v-model="editedConnection.deviceInstances"
                    multiple
                    chips
                    closable-chips
                  ></v-combobox>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.deviceInstancesTitle') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.deviceInstancesHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-text-field
                    type="text"
                    :label="$t('admin.protocolConnections.bbmdAddress')"
                    hide-details="auto"
                    v-model="editedConnection.bbmdAddress"
                  ></v-text-field>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.bbmdAddressTitle') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.bbmdAddressHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-text-field
                    type="number"
                    min="10"
                    max="65535"
                    :label="$t('admin.protocolConnections.bbmdTtl')"
                    hide-details="auto"
                    :model-value="editedConnection.bbmdTtl ?? 60"
                    @update:model-value="editedConnection.bbmdTtl = $event"
                  ></v-text-field>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.bbmdTtlTitle') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.bbmdTtlHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-text-field
                    type="text"
                    :label="$t('admin.protocolConnections.bindIpPort')"
                    hide-details="auto"
                    v-model="editedConnection.ipAddressLocalBind"
                  ></v-text-field>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.bindIpPortTitle') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.bacnetBindHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-text-field
                    type="text"
                    :label="$t('admin.protocolConnections.networkInterface')"
                    hide-details="auto"
                    v-model="editedConnection.networkInterface"
                  ></v-text-field>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.networkInterfaceTitle') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.networkInterfaceHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-text-field
                    type="number"
                    min="100"
                    max="86400000"
                    :label="$t('admin.protocolConnections.pollingInterval')"
                    hide-details="auto"
                    :model-value="editedConnection.pollingInterval ?? 5000"
                    @update:model-value="editedConnection.pollingInterval = $event"
                  ></v-text-field>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.pollingIntervalTitle') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.pollingIntervalHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-text-field
                    type="number"
                    min="0"
                    max="10"
                    :label="$t('admin.protocolConnections.maxRetries')"
                    hide-details="auto"
                    :model-value="editedConnection.maxRetries ?? 2"
                    @update:model-value="editedConnection.maxRetries = $event"
                  ></v-text-field>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.maxRetriesTitle') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.maxRetriesHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
            <v-list-item>
              <v-switch
                :model-value="editedConnection.useCov ?? true"
                @update:model-value="editedConnection.useCov = $event"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.useCov')}${
                  (editedConnection.useCov ?? true) ? $t('common.true') : $t('common.false')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-text-field
                    type="number"
                    min="10"
                    max="86400"
                    :label="$t('admin.protocolConnections.covLifetime')"
                    hide-details="auto"
                    :model-value="editedConnection.covLifetime ?? 300"
                    @update:model-value="editedConnection.covLifetime = $event"
                  ></v-text-field>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.covLifetimeTitle') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.covLifetimeHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
            <v-list-item>
              <v-switch
                :model-value="editedConnection.covConfirmed ?? false"
                @update:model-value="editedConnection.covConfirmed = $event"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.covConfirmed')}${
                  (editedConnection.covConfirmed ?? false) ? $t('common.true') : $t('common.false')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-text-field
                    type="number"
                    min="0"
                    max="16"
                    :label="$t('admin.protocolConnections.commandPriority')"
                    hide-details="auto"
                    :model-value="editedConnection.commandPriority ?? 8"
                    @update:model-value="editedConnection.commandPriority = $event"
                  ></v-text-field>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.commandPriorityTitle') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.commandPriorityHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-text-field
                    type="number"
                    min="0"
                    max="86400"
                    :label="$t('admin.protocolConnections.priorityCheckInterval')"
                    hide-details="auto"
                    :model-value="editedConnection.priorityCheckInterval ?? 60"
                    @update:model-value="editedConnection.priorityCheckInterval = $event"
                  ></v-text-field>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.priorityCheckIntervalTitle') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.priorityCheckIntervalHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
            <v-list-item>
              <v-switch
                :model-value="editedConnection.autoCreateCommandTags ?? true"
                @update:model-value="editedConnection.autoCreateCommandTags = $event"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.autoCreateCommandTags')}${
                  (editedConnection.autoCreateCommandTags ?? true) ? $t('common.true') : $t('common.false')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>
            <v-list-item>
              <v-row>
                <v-col>
                  <v-combobox
                    :items="bacnetObjectTypeItems"
                    :label="$t('admin.protocolConnections.objectTypes')"
                    hide-details="auto"
                    v-model="editedConnection.objectTypes"
                    multiple
                    chips
                    closable-chips
                  ></v-combobox>
                </v-col>
                <v-col>
                  <v-list-item-title>
                    {{ $t('admin.protocolConnections.objectTypesTitle') }}
                  </v-list-item-title>
                  <v-list-item-subtitle>
                    {{ $t('admin.protocolConnections.objectTypesHint') }}
                  </v-list-item-subtitle>
                </v-col>
              </v-row>
            </v-list-item>
          </v-list>
        </v-card>

        <v-card v-if="connectionTabs.modbus" v-show="connectionSection === 'modbus'" variant="flat">

          <v-list flat density="compact" shaped>
            <template v-if="editedConnection.protocolDriver === 'SUNSPEC'">
              <v-list-item>
                <template v-slot:default="{ active }">
                  <v-row>
                    <v-col>
                      <div>
                        <v-combobox
                          :input-value="active"
                          :label="$t('admin.protocolConnections.unitIds')"
                          hide-details="auto"
                          v-model="editedConnection.unitIds"
                          multiple
                          chips
                          closable-chips
                        ></v-combobox>
                      </div>
                    </v-col>
                    <v-col>
                      <v-list-item-title>
                        {{ $t('admin.protocolConnections.unitIdsTitle') }}
                      </v-list-item-title>
                      <v-list-item-subtitle>
                        {{ $t('admin.protocolConnections.unitIdsHint') }}
                      </v-list-item-subtitle>
                    </v-col>
                  </v-row>
                </template>
              </v-list-item>
              <v-list-item>
                <template v-slot:default="{ active }">
                  <v-row>
                    <v-col>
                      <div>
                        <v-combobox
                          :input-value="active"
                          :label="$t('admin.protocolConnections.baseAddresses')"
                          hide-details="auto"
                          v-model="editedConnection.baseAddresses"
                          multiple
                          chips
                          closable-chips
                        ></v-combobox>
                      </div>
                    </v-col>
                    <v-col>
                      <v-list-item-title>
                        {{ $t('admin.protocolConnections.baseAddressesTitle') }}
                      </v-list-item-title>
                      <v-list-item-subtitle>
                        {{ $t('admin.protocolConnections.baseAddressesHint') }}
                      </v-list-item-subtitle>
                    </v-col>
                  </v-row>
                </template>
              </v-list-item>
              <v-list-item>
                <template v-slot:default="{ active }">
                  <v-row>
                    <v-col>
                      <div>
                        <v-combobox
                          :input-value="active"
                          :label="$t('admin.protocolConnections.modelIds')"
                          hide-details="auto"
                          v-model="editedConnection.modelIds"
                          multiple
                          chips
                          closable-chips
                        ></v-combobox>
                      </div>
                    </v-col>
                    <v-col>
                      <v-list-item-title>
                        {{ $t('admin.protocolConnections.modelIdsTitle') }}
                      </v-list-item-title>
                      <v-list-item-subtitle>
                        {{ $t('admin.protocolConnections.modelIdsHint') }}
                      </v-list-item-subtitle>
                    </v-col>
                  </v-row>
                </template>
              </v-list-item>
              <v-list-item>
                <template v-slot:default="{ active }">
                  <v-row>
                    <v-col>
                      <div>
                        <v-select
                          :input-value="active"
                          :label="$t('admin.protocolConnections.registerType')"
                          hide-details="auto"
                          :items="['holding', 'input']"
                          :model-value="editedConnection.registerType ?? 'holding'"
                          @update:model-value="editedConnection.registerType = $event"
                        ></v-select>
                      </div>
                    </v-col>
                    <v-col>
                      <v-list-item-title>
                        {{ $t('admin.protocolConnections.registerTypeTitle') }}
                      </v-list-item-title>
                      <v-list-item-subtitle>
                        {{ $t('admin.protocolConnections.registerTypeHint') }}
                      </v-list-item-subtitle>
                    </v-col>
                  </v-row>
                </template>
              </v-list-item>
              <v-list-item>
                <template v-slot:default="{ active }">
                  <v-row>
                    <v-col>
                      <div>
                        <v-text-field
                          type="number"
                          min="1"
                          :input-value="active"
                          :label="$t('admin.protocolConnections.maxModels')"
                          hide-details="auto"
                          :model-value="editedConnection.maxModels ?? 256"
                          @update:model-value="editedConnection.maxModels = Number($event)"
                        ></v-text-field>
                      </div>
                    </v-col>
                    <v-col>
                      <v-list-item-title>
                        {{ $t('admin.protocolConnections.maxModelsTitle') }}
                      </v-list-item-title>
                      <v-list-item-subtitle>
                        {{ $t('admin.protocolConnections.maxModelsHint') }}
                      </v-list-item-subtitle>
                    </v-col>
                  </v-row>
                </template>
              </v-list-item>
              <v-list-item>
                <v-switch
                  :model-value="editedConnection.autoCreateCommandTags ?? true"
                  @update:model-value="editedConnection.autoCreateCommandTags = $event"
                  inset
                  color="primary"
                  :label="`${$t('admin.protocolConnections.autoCreateCommandTags')}${
                    (editedConnection.autoCreateCommandTags ?? true)
                      ? $t('admin.protocolConnections.autoCreateCommandTagsTrue')
                      : $t('admin.protocolConnections.autoCreateCommandTagsFalse')
                  }`"
                  class="mb-n6"
                ></v-switch>
              </v-list-item>
              <v-list-item>
                <v-switch
                  :model-value="editedConnection.autoCreateUnimplemented ?? false"
                  @update:model-value="editedConnection.autoCreateUnimplemented = $event"
                  inset
                  color="primary"
                  :label="`${$t('admin.protocolConnections.autoCreateUnimplemented')}${
                    (editedConnection.autoCreateUnimplemented ?? false)
                      ? $t('admin.protocolConnections.autoCreateUnimplementedTrue')
                      : $t('admin.protocolConnections.autoCreateUnimplementedFalse')
                  }`"
                  class="mb-n6"
                ></v-switch>
              </v-list-item>
            </template>
            <v-list-item
              v-if="
                ['MODBUS', 'MODBUS_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-combobox
                        :items="byteOrder16Items"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.byteOrder16')"
                        hide-details="auto"
                        v-model="editedConnection.byteOrder16"
                      ></v-combobox>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.byteOrder16Title') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.byteOrder16Hint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['MODBUS', 'MODBUS_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-combobox
                        :items="byteOrder32Items"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.byteOrder32')"
                        hide-details="auto"
                        v-model="editedConnection.byteOrder32"
                      ></v-combobox>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.byteOrder32Title') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.byteOrder32Hint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['MODBUS', 'MODBUS_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-combobox
                        :items="byteOrder64Items"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.byteOrder64')"
                        hide-details="auto"
                        v-model="editedConnection.byteOrder64"
                      ></v-combobox>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.byteOrder64Title') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.byteOrder64Hint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['MODBUS', 'MODBUS_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-combobox
                        :items="byteOrder16Items"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.byteOrderStr')"
                        hide-details="auto"
                        v-model="editedConnection.byteOrderStr"
                      ></v-combobox>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.byteOrderStrTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.byteOrderStrHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['MODBUS', 'MODBUS_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-select
                        :items="stringEncodingItems"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.stringEncoding')"
                        hide-details="auto"
                        v-model="editedConnection.stringEncoding"
                      ></v-select>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.stringEncodingTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.stringEncodingHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['MODBUS', 'MODBUS_SERVER'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <v-switch
                v-model="editedConnection.useModiconAddresses"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.useModiconAddresses')}${
                  editedConnection.useModiconAddresses
                    ? $t('admin.protocolConnections.useModiconAddressesTrue')
                    : $t('admin.protocolConnections.useModiconAddressesFalse')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>

            <v-list-item
              v-if="
                ['MODBUS', 'SUNSPEC'].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.pollingInterval')"
                        hide-details="auto"
                        v-model="editedConnection.pollingInterval"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.pollingIntervalTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.pollingIntervalHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['MODBUS', 'SUNSPEC'].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.maxRetries')"
                        hide-details="auto"
                        v-model="editedConnection.maxRetries"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.maxRetriesTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.maxRetriesHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                ['MODBUS', 'SUNSPEC'].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.interRequestDelayMs')"
                        hide-details="auto"
                        v-model="editedConnection.interRequestDelayMs"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.interRequestDelayMsTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.interRequestDelayMsHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                editedConnection.protocolDriver === 'MODBUS'
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="1"
                        max="125"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.maxReadRegisters')"
                        hide-details="auto"
                        v-model="editedConnection.maxReadRegisters"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.maxReadRegistersTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.maxReadRegistersHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                editedConnection.protocolDriver === 'MODBUS'
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="1"
                        max="2000"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.maxReadCoils')"
                        hide-details="auto"
                        v-model="editedConnection.maxReadCoils"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.maxReadCoilsTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.maxReadCoilsHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                editedConnection.protocolDriver === 'MODBUS'
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.maxAddressGap')"
                        hide-details="auto"
                        v-model="editedConnection.maxAddressGap"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.maxAddressGapTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.maxAddressGapHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                editedConnection.protocolDriver === 'MODBUS'
              "
            >
              <v-switch
                v-model="editedConnection.useMaskWrite"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.useMaskWrite')}${
                  editedConnection.useMaskWrite
                    ? $t('admin.protocolConnections.useMaskWriteTrue')
                    : $t('admin.protocolConnections.useMaskWriteFalse')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>

            <v-list-item
              v-if="
                ['MODBUS', 'MODBUS_SERVER'].includes(
                  editedConnection.protocolDriver
                ) &&
                (editedConnection.connectionMode === 'Serial' ||
                  editedConnection.connectionMode.includes('RTU'))
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.interFrameDelayMs')"
                        hide-details="auto"
                        v-model="editedConnection.interFrameDelayMs"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.interFrameDelayMsTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.interFrameDelayMsHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                editedConnection.protocolDriver === 'MODBUS_SERVER'
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.clientIdleTimeoutMs')"
                        hide-details="auto"
                        v-model="editedConnection.clientIdleTimeoutMs"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.clientIdleTimeoutMsTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.clientIdleTimeoutMsHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                editedConnection.protocolDriver === 'MODBUS_SERVER'
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-combobox
                        :input-value="active"
                        :label="$t('admin.protocolConnections.serverUnitIds')"
                        hide-details="auto"
                        v-model="editedConnection.serverUnitIds"
                        multiple
                        chips
                        closable-chips
                      ></v-combobox>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.serverUnitIdsTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.serverUnitIdsHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                editedConnection.protocolDriver === 'MODBUS_SERVER'
              "
            >
              <v-switch
                v-model="editedConnection.strictUnitId"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.strictUnitId')}${
                  editedConnection.strictUnitId
                    ? $t('admin.protocolConnections.strictUnitIdTrue')
                    : $t('admin.protocolConnections.strictUnitIdFalse')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>

            <v-list-item
              v-if="
                editedConnection.protocolDriver === 'MODBUS_SERVER'
              "
            >
              <v-switch
                v-model="editedConnection.serveUnmappedAsZero"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.serveUnmappedAsZero')}${
                  editedConnection.serveUnmappedAsZero
                    ? $t('admin.protocolConnections.serveUnmappedAsZeroTrue')
                    : $t('admin.protocolConnections.serveUnmappedAsZeroFalse')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>

            <v-list-item
              v-if="
                editedConnection.protocolDriver === 'MODBUS_SERVER'
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-select
                        :items="invalidValuePolicyItems"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.invalidValuePolicy')"
                        hide-details="auto"
                        v-model="editedConnection.invalidValuePolicy"
                      ></v-select>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.invalidValuePolicyTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.invalidValuePolicyHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                editedConnection.protocolDriver === 'MODBUS_SERVER'
              "
            >
              <v-switch
                v-model="editedConnection.allowWritesToSupervised"
                inset
                color="primary"
                :label="`${$t('admin.protocolConnections.allowWritesToSupervised')}${
                  editedConnection.allowWritesToSupervised
                    ? $t('admin.protocolConnections.allowWritesToSupervisedTrue')
                    : $t('admin.protocolConnections.allowWritesToSupervisedFalse')
                }`"
                class="mb-n6"
              ></v-switch>
            </v-list-item>

          </v-list>
        </v-card>

        <v-card v-if="connectionTabs.serial" v-show="connectionSection === 'serial'" variant="flat">

          <v-list flat density="compact" shaped>
            <v-list-item
              v-if="
                ['IEC60870-5-101', 'IEC60870-5-103'].includes(
                  editedConnection.protocolDriver
                )
              "
            >
              <v-text-field
                type="number"
                min="0"
                max="255"
                :model-value="editedConnection.linkMaxRetries ?? 6"
                @update:model-value="editedConnection.linkMaxRetries = $event"
                :label="$t('admin.protocolConnections.linkMaxRetries')"
                :hint="$t('admin.protocolConnections.linkMaxRetriesHint')"
                persistent-hint
              ></v-text-field>
            </v-list-item>
            <v-list-item
              v-if="
                [
                  'IEC60870-5-101',
                  'IEC60870-5-103',
                  'IEC60870-5-101_SERVER',
                  'DNP3',
                  'DNP3_SERVER',
                  'MODBUS',
                  'SUNSPEC',
                  'MODBUS_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="text"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.commPortName')"
                        hide-details="auto"
                        v-model="editedConnection.portName"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.commPortNameTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.commPortNameHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'IEC60870-5-101',
                  'IEC60870-5-103',
                  'IEC60870-5-101_SERVER',
                  'DNP3',
                  'DNP3_SERVER',
                  'MODBUS',
                  'SUNSPEC',
                  'MODBUS_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="150"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.baudRate')"
                        hide-details="auto"
                        v-model="editedConnection.baudRate"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.baudRateTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.baudRateHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'IEC60870-5-101',
                  'IEC60870-5-103',
                  'IEC60870-5-101_SERVER',
                  'DNP3',
                  'DNP3_SERVER',
                  'MODBUS',
                  'SUNSPEC',
                  'MODBUS_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-select
                        :items="parityItems"
                        :input-value="active"
                        hide-details="auto"
                        v-model="editedConnection.parity"
                        :label="$t('admin.protocolConnections.parity')"
                      ></v-select>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.parityTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.parityHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'IEC60870-5-101',
                  'IEC60870-5-103',
                  'IEC60870-5-101_SERVER',
                  'DNP3',
                  'DNP3_SERVER',
                  'MODBUS',
                  'SUNSPEC',
                  'MODBUS_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-select
                        :items="stopBitsItems"
                        :input-value="active"
                        hide-details="auto"
                        v-model="editedConnection.stopBits"
                        :label="$t('admin.protocolConnections.stopBits')"
                      ></v-select>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.stopBitsTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.stopBitsHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="
                [
                  'IEC60870-5-101',
                  'IEC60870-5-103',
                  'IEC60870-5-101_SERVER',
                  'DNP3',
                  'DNP3_SERVER',
                  'MODBUS',
                  'SUNSPEC',
                  'MODBUS_SERVER',
                ].includes(editedConnection.protocolDriver)
              "
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-select
                        :items="handshakeItems"
                        :input-value="active"
                        hide-details="auto"
                        v-model="editedConnection.handshake"
                        :label="$t('admin.protocolConnections.handshake')"
                      ></v-select>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.handshakeTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.handshakeHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>

            <v-list-item
              v-if="['DNP3', 'DNP3_SERVER'].includes(editedConnection.protocolDriver)"
            >
              <template v-slot:default="{ active }">
                <v-row>
                  <v-col>
                    <div>
                      <v-text-field
                        type="number"
                        min="0"
                        :input-value="active"
                        :label="$t('admin.protocolConnections.asyncOpenDelay')"
                        hide-details="auto"
                        v-model="editedConnection.asyncOpenDelay"
                      ></v-text-field>
                    </div>
                  </v-col>
                  <v-col>
                    <v-list-item-title>
                      {{ $t('admin.protocolConnections.asyncOpenDelayTitle') }}
                    </v-list-item-title>
                    <v-list-item-subtitle>
                      {{ $t('admin.protocolConnections.asyncOpenDelayHint') }}
                    </v-list-item-subtitle>
                  </v-col>
                </v-row>
              </template>
            </v-list-item>
          </v-list>
        </v-card>
        <FileTransferSettings v-if="connectionTabs.files" v-show="connectionSection === 'files'"
          v-model="editedConnection.fileTransfer"
          :connection="editedConnection"
          @set-connection="(key, v) => (editedConnection[key] = v)"
        />
    </div>
  </AdminEditDialog>

  <v-dialog v-model="dialogDelConn" max-width="400">
    <v-card>
      <v-card-title class="text-headline-small">
        {{ $t('admin.protocolConnections.deleteProtocolConnection') }}
      </v-card-title>

      <v-card-text>
        {{ $t('admin.protocolConnections.deleteProtocolConnectionConfirm') }}
      </v-card-text>

      <v-card-actions>
        <v-switch
          v-model="deleteTags"
          inset
          color="red"
          :label="`${
            $t('admin.protocolConnections.deleteConnectionEraseTags') + ' '
          }${deleteTags ? $t('common.true') : $t('common.false')}`"
          class="mb-0"
        ></v-switch>

        <v-spacer></v-spacer>

        <v-btn
          color="orange darken-1"
          text
          variant="tonal"
          @click="dialogDelConn = false"
        >
          {{ $t('common.cancel') }}
        </v-btn>

        <v-btn
          color="red darken-1"
          text
          variant="tonal"
          @click="deleteProtocolConnection()"
        >
          {{ $t('common.delete') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup>
  import AdminEditDialog from './AdminEditDialog.vue'
  import ResizableGrid from './ResizableGrid.vue'
  import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { postJson, fetchAllPages, toCsv, downloadText, fileStamp, loadPref, savePref } from '../lib/adminList'
  import { call as suppressionCall } from '../lib/suppression'
  import AdminSummary from './AdminSummary.vue'
  import FileTransferSettings from './FileTransferSettings.vue'
  import TelegrafConnectionForm from './TelegrafConnectionForm.vue'

  const props = defineProps({
    // the section is shown (auto refresh runs only then)
    active: { type: Boolean, default: false },
    // { driver, instance } from the Driver Instances section
    driverFilter: { type: Object, default: null },
  })
  const emit = defineEmits(['show-tags'])
  const { t } = useI18n()
  const headers = computed(() => [
    { title: t('admin.protocolConnections.headers.status'), key: 'status', sortable: false, width: 120 },
    { title: '#', key: 'protocolConnectionNumber', align: 'end', width: 70 },
    { title: t('admin.protocolConnections.headers.name'), key: 'name' },
    {
      title: t('admin.protocolConnections.headers.protocolDriverAndInstanceNumber'),
      key: 'protocolDriver',
    },
    { title: t('admin.protocolConnections.headers.endpoint'), key: 'endpoint', sortable: false },
    {
      title: t('admin.protocolConnections.headers.tags'),
      key: 'tagCount',
      align: 'end',
      value: (item) => commOf(item).TagCount ?? -1,
    },
    {
      title: t('admin.protocolConnections.headers.health'),
      key: 'health',
      width: 130,
      value: (item) => commOf(item).Health ?? -1,
    },
    { title: t('admin.protocolConnections.headers.enabled'), key: 'enabled', width: 90 },
    { title: '', key: 'actions', sortable: false, align: 'end', width: 110 },
    { title: '', key: 'data-table-expand', width: 40 },
  ])

  // Connection health from the communication status tags kept by the data
  // processor (_System.Conn.<name>.<Point>, group3 = connection name; see
  // docs/schema.md); without them (data processor not running) the status
  // falls back to stats.isConnected
  const commByName = ref({})
  const COMM_PREFIX = '_System.Conn.'
  async function fetchCommStatus() {
    try {
      const { items } = await fetchAllPages(
        '/Invoke/auth/listTags',
        { filter: { tag: { $regex: '^_System\\.Conn\\.' } } },
        'tags',
        20000
      )
      const map = {}
      for (const tg of items) {
        const name = tg.group3
        const prefix = COMM_PREFIX + name + '.'
        if (!name || !tg.tag?.startsWith(prefix)) continue
        const point = tg.tag.slice(prefix.length)
        if (point.startsWith('Stats.')) continue
        const m = (map[name] = map[name] || {})
        if (tg.invalid && point !== 'Status') continue
        m[point] = tg.type === 'string' ? tg.valueString : tg.value
        if (point === 'Status') m.StatusInvalid = !!tg.invalid
      }
      commByName.value = map
    } catch (err) {
      console.warn(err)
    }
  }
  // how many points of each connection have their scan off on purpose
  const scanOffBy = ref({})
  async function fetchScanOff() {
    try {
      const n = {}
      for (const p of (await suppressionCall('listSuppressedPoints')).points)
        if (p.scanOff) n[p.connectionNumber] = (n[p.connectionNumber] || 0) + 1
      scanOffBy.value = n
    } catch (err) {
      console.warn(err)
    }
  }
  const commOf = (item) => commByName.value[item.name] || {}

  function statusOf(item) {
    if (!item.enabled) return { key: 'disabled', color: 'grey' }
    const c = commOf(item)
    if (c.Status !== undefined && !c.StatusInvalid)
      return c.Status ? { key: 'online', color: 'success' } : { key: 'offline', color: 'error' }
    const linkUp = item.stats?.isConnected
    if (linkUp === true) return { key: 'online', color: 'success' }
    if (linkUp === false) return { key: 'offline', color: 'error' }
    return { key: 'unknown', color: 'warning' }
  }
  const healthColor = (h) => (h >= 99 ? 'success' : h >= 80 ? 'warning' : 'error')

  function endpointsOf(item) {
    const list = [
      ...(Array.isArray(item.ipAddresses) ? item.ipAddresses : []),
      ...(Array.isArray(item.endpointURLs) ? item.endpointURLs : []),
    ]
    if (item.ipAddressLocalBind) list.push(item.ipAddressLocalBind)
    if (item.portName) list.push(item.portName)
    return list.filter((e) => e !== undefined && e !== null && String(e).trim() !== '').map(String)
  }
  function statsEntries(item) {
    const st = item.stats
    if (!st || typeof st !== 'object') return []
    return Object.entries(st).map(([k, v]) => [
      k,
      v && typeof v === 'object' ? JSON.stringify(v) : String(v),
    ])
  }

  // list filters (client side: the whole list is read at once)
  const search = ref('')
  const filterDrivers = ref([])
  const filterStatus = ref('all')
  // the Driver Instances section asks for the connections of one instance
  const filterInstance = ref(null)
  watch(
    () => props.driverFilter,
    (f) => {
      if (!f) return
      filterDrivers.value = [f.driver]
      filterInstance.value = f.instance ?? null
      filterStatus.value = 'all'
    },
    { immediate: true }
  )
  watch(filterDrivers, (d) => {
    if (d.length !== 1) filterInstance.value = null
  })

  const expanded = ref([])
  const itemsPerPage = ref(loadPref('connections-page-size', 25))
  watch(itemsPerPage, (n) => savePref('connections-page-size', n))
  const statusItems = computed(() => [
    { title: t('admin.common.all'), value: 'all' },
    ...['online', 'offline', 'unknown', 'disabled'].map((k) => ({
      title: t('admin.protocolConnections.status.' + k),
      value: k,
    })),
  ])
  const driversInUse = computed(() =>
    [...new Set(protocolConnections.value.map((c) => c.protocolDriver).filter(Boolean))].sort()
  )
  const filteredConnections = computed(() => {
    const q = (search.value || '').trim().toLowerCase()
    return protocolConnections.value.filter(
      (c) =>
        (!q ||
          String(c.name || '').toLowerCase().includes(q) ||
          String(c.description || '').toLowerCase().includes(q) ||
          String(c.protocolConnectionNumber) === q ||
          endpointsOf(c).some((e) => e.toLowerCase().includes(q))) &&
        (!filterDrivers.value.length || filterDrivers.value.includes(c.protocolDriver)) &&
        (filterInstance.value === null || c.protocolDriverInstanceNumber === filterInstance.value) &&
        (filterStatus.value === 'all' || statusOf(c).key === filterStatus.value)
    )
  })
  // the status tiles set the status filter
  const statusTile = computed({
    get: () => (filterStatus.value === 'all' ? null : filterStatus.value),
    set: (v) => (filterStatus.value = v || 'all'),
  })

  const summaryTiles = computed(() => {
    const list = protocolConnections.value
    const count = (k) => list.filter((c) => statusOf(c).key === k).length
    const comm = Object.values(commByName.value)
    const sum = (k) => comm.reduce((a, c) => a + (Number(c[k]) || 0), 0)
    const tiles = [
      { key: 'total', icon: 'mdi-lan', color: 'primary', value: list.length, label: t('admin.protocolConnections.summary.total') },
      { key: 'online', filter: 'online', icon: 'mdi-check-network-outline', color: 'success', value: count('online'), label: t('admin.protocolConnections.status.online') },
      { key: 'offline', filter: 'offline', icon: 'mdi-close-network-outline', color: 'error', value: count('offline'), label: t('admin.protocolConnections.status.offline') },
      { key: 'unknown', filter: 'unknown', icon: 'mdi-help-network-outline', color: 'warning', value: count('unknown'), label: t('admin.protocolConnections.status.unknown') },
      { key: 'disabled', filter: 'disabled', icon: 'mdi-minus-network-outline', color: 'grey', value: count('disabled'), label: t('admin.protocolConnections.status.disabled') },
    ]
    if (comm.length) {
      tiles.push(
        { key: 'tags', icon: 'mdi-tag-multiple-outline', color: 'primary', value: sum('TagCount').toLocaleString(), label: t('admin.protocolConnections.summary.tags') },
        { key: 'invalid', icon: 'mdi-alert-circle-outline', color: sum('InvalidTags') ? 'error' : 'success', value: sum('InvalidTags').toLocaleString(), label: t('admin.protocolConnections.summary.invalidTags') }
      )
    }
    return tiles
  })

  const snackbar = ref({ show: false, text: '', color: undefined })
  function notify(text, color) {
    snackbar.value = { show: true, text, color }
  }

  // enable/disable from the list: the whole connection is saved, as the
  // edit dialog does
  const toggling = ref(null)
  async function setEnabled(item, enabled) {
    toggling.value = item._id
    try {
      const connDup = { ...item, enabled }
      delete connDup.id
      const json = await postJson('/Invoke/auth/updateProtocolConnection', connDup)
      if (json.error) notify(t('common.error') + ' ' + json.error, 'error')
    } catch (err) {
      notify(t('common.error') + ' ' + err.message, 'error')
    } finally {
      toggling.value = null
    }
    await fetchProtocolConnections()
  }

  function exportCsv() {
    const cols = [
      { title: 'protocolConnectionNumber', value: (r) => r.protocolConnectionNumber },
      { title: 'name', value: (r) => r.name },
      { title: 'description', value: (r) => r.description },
      { title: 'protocolDriver', value: (r) => r.protocolDriver },
      { title: 'protocolDriverInstanceNumber', value: (r) => r.protocolDriverInstanceNumber },
      { title: 'enabled', value: (r) => !!r.enabled },
      { title: 'status', value: (r) => statusOf(r).key },
      { title: 'endpoints', value: (r) => endpointsOf(r).join(' ') },
      { title: 'tagCount', value: (r) => commOf(r).TagCount },
      { title: 'invalidTags', value: (r) => commOf(r).InvalidTags },
      { title: 'health', value: (r) => commOf(r).Health },
    ]
    downloadText('connections_' + fileStamp() + '.csv', toCsv(filteredConnections.value, cols))
  }

  // the list and status are read again every 5 s while the section is shown
  const autoRefresh = ref(false)
  let refreshTimer = null
  watch([autoRefresh, () => props.active], ([on, active]) => {
    clearInterval(refreshTimer)
    refreshTimer = null
    if (on && active)
      refreshTimer = setInterval(() => {
        if (!document.hidden && !loading.value && !dialogEditConnection.value) fetchProtocolConnections()
      }, 5000)
  })
  onUnmounted(() => clearInterval(refreshTimer))

  const dialogEditConnection = ref(false)
  const editedConnection = ref({})
  const savingConnection = ref(false)
  const connectionError = ref('')
  const connectionSection = ref('general')
  // One set of conditions drives both the tabs and their mounted forms.
  const connectionTabs = computed(() => {
    const { protocolDriver: driver, connectionMode: mode = '', useSecurity, autoCreateTags } = editedConnection.value
    const label = (key) => t('admin.protocolConnections.' + key)
    const tabs = { general: t('admin.rolesManagement.sectionGeneral') }
    if (driver && driver !== 'FTP_SFTP')
      tabs.protocol = driver === 'TELEGRAF' ? 'TELEGRAF' : label('protocolConnectionParameters')

    const dnp3 = ['DNP3', 'DNP3_SERVER'].includes(driver)
    const modbus = ['MODBUS', 'SUNSPEC', 'MODBUS_SERVER'].includes(driver)
    const iec104 = ['IEC60870-5-104', 'IEC60870-5-104_SERVER'].includes(driver)
    const serial = ['IEC60870-5-101', 'IEC60870-5-103', 'IEC60870-5-101_SERVER'].includes(driver)
    const iec61850 = ['IEC61850', 'IEC61850_SERVER'].includes(driver)
    const selectableTransport = dnp3 || modbus
    if (iec104 || iec61850 || (selectableTransport && mode !== 'Serial') ||
      ['I104M', 'PLCTAG', 'NODE-RED', 'N8N', 'OPC-UA_SERVER', 'ICCP', 'ICCP_SERVER'].includes(driver))
      tabs.tcp = label('tcpParameters')

    const hasSecuritySwitch = iec61850 || [
      'MQTT-SPARKPLUG-B', 'SPARKPLUG-B', 'MQTT', 'MQTT-UNS', 'OPC-UA_SERVER',
      'OPC-UA', 'OPC-DA', 'ICCP', 'ICCP_SERVER', 'ADS',
    ].includes(driver)
    if (iec104 || (hasSecuritySwitch && useSecurity) || (dnp3 && mode?.startsWith('TLS')) ||
      (modbus && mode?.includes('TLS')))
      tabs.tls = label('tlsParameters')

    const publish = iec61850 || [
      'MQTT-SPARKPLUG-B', 'MQTT', 'MQTT-UNS', 'OPC-UA_SERVER', 'PI_DATA_ARCHIVE_INJECTOR',
      'PI_DATA_ARCHIVE_CLIENT', 'PLC4X', 'OPC-DA_SERVER', 'ICCP_SERVER', 'NODE-RED', 'N8N',
    ].includes(driver)
    const subscribe = autoCreateTags && [
      'OPC-UA', 'OPC-DA', 'ICCP', 'DNP3_SERVER', 'IEC60870-5-101_SERVER', 'IEC60870-5-104_SERVER', 'MODBUS',
    ].includes(driver)
    if (publish || subscribe) tabs.pubSub = label('pubSubCard')
    if (driver === 'MQTT') tabs.uaPubSub = label('uaPubSubCard')
    if (driver === 'SPARKPLUG-B') tabs.sparkplug = label('sparkplugParameters')
    if (driver === 'S7') tabs.s7 = label('s7Parameters')
    if (driver === 'ADS') tabs.ads = label('adsParameters')
    if (driver === 'BACNET') tabs.bacnet = label('bacnetParameters')
    if (modbus) tabs.modbus = label(driver === 'SUNSPEC' ? 'sunspecParameters' : 'modbusParameters')
    if (serial || (selectableTransport && mode === 'Serial')) tabs.serial = label('serialParameters')
    if (serial || iec104 || iec61850 || dnp3 || ['FTP_SFTP', 'BACNET', 'OPC-UA'].includes(driver))
      tabs.files = t('files.settings.title')
    return tabs
  })
  watch(connectionTabs, (tabs) => {
    if (!tabs[connectionSection.value]) connectionSection.value = 'general'
  })
  watch(dialogEditConnection, (open) => {
    if (open) {
      connectionSection.value = 'general'
      connectionError.value = ''
    }
  })
  const itemsSizeOfCOT = ref([1, 2])
  const itemsSizeOfCA = ref([1, 2])
  const itemsSizeOfIOA = ref([1, 2, 3])
  // clock synchronisation from the master, with the driver's defaults
  const clockSyncFields = [
    { name: 'clockSyncMaxStep', default: 30 },
    { name: 'clockSyncDeadband', default: 20 },
    { name: 'clockSyncMinInterval', default: 10 },
  ]
  const isIecServer = computed(() =>
    ['IEC60870-5-101_SERVER', 'IEC60870-5-104_SERVER'].includes(
      editedConnection.value?.protocolDriver
    )
  )
  const dialogAddIP = ref(false)
  const dialogAddCertPath = ref(false)
  const dialogAddURL = ref(false)
  const dialogAddTopic = ref(false)
  const dialogAddTopicAsFile = ref(false)
  const dialogAddRangeScan = ref(false)
  const dialogDelConn = ref(false)
  const deleteTags = ref(false)
  const newRangeScan = ref({
    group: 1,
    variation: 0,
    startAddress: 0,
    stopAddress: 0,
    period: 300,
  })
  const newIP = ref('')
  const newCertPath = ref('')
  const newURL = ref('')
  const newTopic = ref('')
  const newTopicAsFile = ref('')
  const protocolConnections = ref([])
  const driverInstancesByType = ref({})

  const rules = {
    required: (value) =>
      !!value || t('admin.protocolConnections.rulesRequired'),
    isoSelectors: (value) => {
      const pattern = /^\d+(?:\s+\d+){7}$/
      return (
        pattern.test(value) ||
        t('admin.protocolConnections.rulesInvalidIsoSelector')
      )
    },
    ip: (value) => {
      const pattern = /\b((25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)(\.|$)){4}\b/
      return (
        pattern.test(value) || t('admin.protocolConnections.rulesInvalidIP')
      )
    },
    ipPort: (value) => {
      const pattern =
        /\b(?:(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\.){3}(?:25[0-5]|2[0-4]\d|[01]?\d\d?)(?::\d{0,4})?\b/
      return (
        pattern.test(value) || t('admin.protocolConnections.rulesInvalidIpPort')
      )
    },
    endpointOPC: (value) => {
      let pattern =
        /^opc\.tcp:\/\/[a-zA-Z0-9-_]+[:./\\]+([a-zA-Z0-9 -_./:=&"'?%+@#$!])+$/
      return (
        pattern.test(value) ||
        t('admin.protocolConnections.rulesInvalidEndpoint')
      )
    },
    endpointOPCDA: (value) => {
      let pattern =
        /^opcda:\/\/[a-zA-Z0-9-_]+[:./\\]+([a-zA-Z0-9 -_./:=&"'?%+@#$!])+$/
      return (
        pattern.test(value) ||
        t('admin.protocolConnections.rulesInvalidEndpoint')
      )
    },
    endpointMQTT: (value) => {
      let pattern =
        /^mqtt:\/\/[a-zA-Z0-9-_]+[:./\\]+([a-zA-Z0-9 -_./:=&"'?%+@#$!])+$/
      return (
        pattern.test(value) ||
        t('admin.protocolConnections.rulesInvalidEndpoint')
      )
    },
    endpointN8N: (value) => {
      let pattern = /^https?:\/\/[a-zA-Z0-9-_.]+(:\d{1,5})?(\/[^\s]*)?$/
      return (
        pattern.test(value) ||
        t('admin.protocolConnections.rulesInvalidEndpoint')
      )
    },
    endpointSparkplug: (value) =>
      /^(mqtts?|wss?|tcp|ssl|tls):\/\/[^\s/]+(\/[^\s]*)?$/.test(value) ||
      t('admin.protocolConnections.rulesInvalidEndpoint'),
    sparkplugId: (value) =>
      !/[/+#]/.test(value || '') ||
      t('admin.protocolConnections.rulesInvalidTopic'),
    endpointUNS: (value) =>
      /^(mqtts?|wss?):\/\/[^\s/]+(\/[^\s]*)?$/.test(value) ||
      t('admin.protocolConnections.rulesInvalidEndpoint'),
    // the enterprise of MQTT-UNS can have more than one level
    topicRoot: (value) =>
      editedConnection.value.protocolDriver === 'MQTT-UNS'
        ? (!!value && !/[+#]|^\/|\/$|\/\/|^\$/.test(value)) ||
          t('admin.protocolConnections.rulesInvalidTopic')
        : editedConnection.value.protocolDriver === 'MQTT'
        ? !/[+#]/.test(value || '') ||
          t('admin.protocolConnections.rulesInvalidTopic')
        : rules.subtopic(value),
    subtopic: (value) => {
      return (
        !(
          editedConnection.value.protocolDriver === 'MQTT-SPARKPLUG-B' &&
          (value.includes('#') || value.includes('/') || value.includes('+'))
        ) || t('admin.protocolConnections.rulesInvalidTopic')
      )
    },
    topic: () => {
      return true
    },
    topicScripted: (value) => {
      return (
        rules.topic(value.topic) ||
        t('admin.protocolConnections.rulesInvalidTopic')
      )
    },
  }

  const connectionModeDnp3Items = [
    'TCP Active',
    'TCP Passive',
    'TLS Active',
    'TLS Passive',
    'UDP',
    'Serial',
  ]

  const connectionModeModbusItems = [
    'TCP Active',
    'TLS Active',
    'Serial',
    'RTU over TCP',
    'RTU over TLS',
  ]

  const connectionModeModbusServerItems = [
    'TCP Passive',
    'TLS Passive',
    'Serial',
    'RTU over TCP Passive',
    'RTU over TLS Passive',
  ]

  // object types BACNET creates tags for by default (others can be typed)
  const bacnetObjectTypeItems = [
    'analog-input',
    'analog-output',
    'analog-value',
    'binary-input',
    'binary-output',
    'binary-value',
    'multi-state-input',
    'multi-state-output',
    'multi-state-value',
    'loop',
    'accumulator',
    'pulse-converter',
    'bitstring-value',
    'characterstring-value',
    'date-value',
    'datetime-value',
    'integer-value',
    'large-analog-value',
    'positive-integer-value',
    'time-value',
    'lighting-output',
    'binary-lighting-output',
  ]

  const driverNameItems = [
    'IEC60870-5-104',
    'IEC60870-5-104_SERVER',
    'IEC60870-5-101',
    'IEC60870-5-103',
    'IEC60870-5-101_SERVER',
    'IEC61850',
    'IEC61850_SERVER',
    'DNP3',
    'DNP3_SERVER',
    'MODBUS',
    'SUNSPEC',
    'BACNET',
    'S7',
    'ADS',
    'MODBUS_SERVER',
    'FTP_SFTP',
    'IEC61131',
    'MQTT',
    'SPARKPLUG-B',
    'MQTT-SPARKPLUG-B',
    'MQTT-UNS',
    'OPC-UA',
    'OPC-UA_SERVER',
    'OPC-DA',
    'OPC-DA_SERVER',
    'PLCTAG',
    'PLC4X',
    'TELEGRAF',
    'I104M',
    'ICCP',
    'ICCP_SERVER',
    'PI_DATA_ARCHIVE_INJECTOR',
    'PI_DATA_ARCHIVE_CLIENT',
    'ONVIF',
    'CIM-EMS',
    'NODE-RED',
    'N8N',
  ]

  // S7 connection fields (driver: src/s7-go, defaults: updateProtocolConnection)
  const s7Fields = [
    { key: 'rack', label: 's7Rack', hint: 's7RackHint', min: 0, max: 7, def: 0 },
    { key: 'slot', label: 's7Slot', hint: 's7SlotHint', min: 0, max: 31, def: 1 },
    { key: 'localTsap', label: 's7LocalTsap', hint: 's7LocalTsapHint', def: '' },
    { key: 'remoteTsap', label: 's7RemoteTsap', hint: 's7RemoteTsapHint', def: '' },
    { key: 'ipAddressLocalBind', label: 's7LocalBind', hint: 's7LocalBindHint', def: '' },
    { key: 'pollingInterval', label: 'pollingInterval', hint: 'pollingIntervalHint', min: 50, max: 86400000, def: 1000 },
    { key: 'maxAddressGap', label: 'maxAddressGap', hint: 'maxAddressGapHint', min: 0, max: 400, def: 8 },
    { key: 'maxPduSize', label: 's7MaxPdu', hint: 's7MaxPduHint', min: 240, max: 960, def: 480 },
  ]

  // Beckhoff ADS (driver: src/ads-go, defaults: its Normalize)
  const adsFields = [
    { key: 'amsNetId', label: 'adsNetId', hint: 'adsNetIdHint', def: '' },
    { key: 'amsPort', label: 'adsPort', hint: 'adsPortHint', min: 1, max: 65535, def: 851 },
    { key: 'localAmsNetId', label: 'adsLocalNetId', hint: 'adsLocalNetIdHint', def: '' },
    { key: 'localAmsPort', label: 'adsLocalPort', hint: 'adsLocalPortHint', min: 1, max: 65535, def: 33000 },
    { key: 'ipAddressLocalBind', label: 'adsLocalBind', hint: 'adsLocalBindHint', def: '' },
    { key: 'pollingInterval', label: 'pollingInterval', hint: 'pollingIntervalHint', min: 50, max: 86400000, def: 1000 },
    { key: 'useSumCommands', label: 'adsSumCommands', hint: 'adsSumCommandsHint', toggle: true, def: true },
    { key: 'useNotifications', label: 'adsNotifications', hint: 'adsNotificationsHint', toggle: true, def: false },
    { key: 'notificationCycle', label: 'adsNotificationCycle', hint: 'adsNotificationCycleHint', min: 10, max: 60000, def: 100 },
    { key: 'notificationMaxDelay', label: 'adsMaxDelay', hint: 'adsMaxDelayHint', min: 0, max: 10000, def: 0 },
    { key: 'maxNotifications', label: 'adsMaxNotifications', hint: 'adsMaxNotificationsHint', min: 0, max: 1000, def: 500 },
    { key: 'autoCreateCommandTags', label: 'autoCreateCommandTags', hint: 'adsCommandTagsHint', toggle: true, def: false },
    { key: 'topics', label: 'topics', hint: 'adsTopicsHint', list: true },
  ]

  // OPC UA PubSub of MQTT (driver: src/mqtt-go, defaults: updateProtocolConnection).
  // The fields that only publishing uses need a prefix.
  const uaPubSubFields = computed(() => [
    { key: 'topicsPubSub', label: 'topicsPubSub', hint: 'topicsPubSubHint', list: true },
    { key: 'pubSubFieldPositions', label: 'pubSubFieldPositions', hint: 'pubSubFieldPositionsHint', toggle: true },
    { key: 'pubSubTopicPrefix', label: 'pubSubTopicPrefix', hint: 'pubSubTopicPrefixHint', def: '', rules: [rules.topicRoot] },
    ...(editedConnection.value?.pubSubTopicPrefix
      ? [
          { key: 'pubSubPublisherId', label: 'pubSubPublisherId', hint: 'pubSubPublisherIdHint', def: '', rules: [rules.required, rules.sparkplugId] },
          { key: 'pubSubEncoding', label: 'pubSubEncoding', hint: 'pubSubEncodingHint', def: 'json', items: [{ value: 'json', title: 'JSON' }, { value: 'uadp', title: 'UADP' }] },
          { key: 'pubSubPublishingInterval', label: 'pubSubPublishingInterval', hint: 'pubSubPublishingIntervalHint', min: 0.1, max: 3600, def: 1 },
          { key: 'pubSubKeyFrameInterval', label: 'pubSubKeyFrameInterval', hint: 'pubSubKeyFrameIntervalHint', min: 1, max: 86400, def: 60 },
          { key: 'pubSubGroup1', label: 'sparkplugPublishGroup1', hint: 'sparkplugPublishGroup1Hint', list: true },
        ]
      : []),
  ])

  // SPARKPLUG-B (driver: src/sparkplugb-go, defaults: updateProtocolConnection).
  // Without a role the driver takes it from the IDs, as here.
  const sparkplugRole = computed(() => {
    const c = editedConnection.value || {}
    if (c.sparkplugRole) return c.sparkplugRole
    if (c.scadaHostId) return 'PRIMARY_HOST'
    return c.groupId && c.edgeNodeId ? 'EDGE_NODE' : 'APPLICATION'
  })
  const sparkplugRoleItems = computed(() => [
    { value: 'PRIMARY_HOST', title: t('admin.protocolConnections.sparkplugRolePrimaryHost') },
    { value: 'APPLICATION', title: t('admin.protocolConnections.sparkplugRoleApplication') },
    { value: 'EDGE_NODE', title: t('admin.protocolConnections.sparkplugRoleEdgeNode') },
  ])
  const sparkplugFields = computed(() => {
    const client = { key: 'clientId', label: 'clientId', hint: 'clientIdHint' }
    const topics = { key: 'topics', label: 'topics', hint: 'sparkplugTopicsHint', list: true }
    switch (sparkplugRole.value) {
      case 'EDGE_NODE':
        return [
          { key: 'groupId', label: 'groupId', hint: 'sparkplugIdHint', required: true },
          { key: 'edgeNodeId', label: 'edgeNodeId', hint: 'sparkplugIdHint', required: true },
          { key: 'deviceId', label: 'deviceId', hint: 'sparkplugDeviceIdHint' },
          { key: 'primaryHostId', label: 'sparkplugPrimaryHostId', hint: 'sparkplugPrimaryHostIdHint' },
          { key: 'publishGroup1', label: 'sparkplugPublishGroup1', hint: 'sparkplugPublishGroup1Hint', list: true },
          client,
        ]
      case 'PRIMARY_HOST':
        return [
          { key: 'scadaHostId', label: 'scadaHostId', hint: 'sparkplugIdHint', required: true },
          topics,
          client,
        ]
    }
    return [topics, client]
  })

  // IEC61131 numeric connection fields (driver: src/iec61131-go, defaults: updateProtocolConnection)
  const iec61131NumberFields = [
    'scanPeriodMs',
    'inputReadTimeoutMs',
    'inputMaxAgeMs',
    'outputMinIntervalMs',
  ]

  // CIM-EMS connection fields (driver: src/cim-ems, defaults: updateProtocolConnection)
  const cimTimingFields = [
    { key: 'cycleSeconds', label: 'cycleSeconds', min: 1 },
    { key: 'resultMaxAgeSeconds', label: 'resultMaxAgeSeconds', min: 1 },
    { key: 'switchHoldSeconds', label: 'switchHoldSeconds', min: 0 },
    { key: 'snapshotMaxSkewSeconds', label: 'snapshotMaxSkewSeconds', min: 0 },
  ]
  const cimContingencyFields = [
    { key: 'contingencyIntervalSeconds', label: 'contingencyIntervalSeconds', min: 0 },
    { key: 'contingencyMinGapSeconds', label: 'contingencyMinGapSeconds', min: 0 },
    { key: 'contingencyMinKv', label: 'contingencyMinKv', min: 0 },
    { key: 'contingencyPublishLimit', label: 'contingencyPublishLimit', min: 0 },
    { key: 'contingencyThreads', label: 'contingencyThreads', min: 1 },
  ]
  const cimBalanceTypeItems = [
    'PROPORTIONAL_TO_GENERATION_P_MAX',
    'PROPORTIONAL_TO_GENERATION_P',
    'PROPORTIONAL_TO_GENERATION_REMAINING_MARGIN',
    'PROPORTIONAL_TO_GENERATION_PARTICIPATION_FACTOR',
    'PROPORTIONAL_TO_LOAD',
    'PROPORTIONAL_TO_CONFORM_LOAD',
  ]
  const cimVoltageInitModeItems = ['UNIFORM_VALUES', 'PREVIOUS_VALUES', 'DC_VALUES']

  // Fill the nested CIM-EMS objects (copies, so cancelling the dialog leaves the list row untouched)
  watch(
    () => [editedConnection.value?.protocolDriver, editedConnection.value?._id],
    () => {
      const c = editedConnection.value
      if (!c || c.protocolDriver !== 'CIM-EMS') return
      c.loadFlowParameters = {
        distributedSlack: true,
        balanceType: 'PROPORTIONAL_TO_GENERATION_P_MAX',
        voltageInitMode: 'UNIFORM_VALUES',
        transformerVoltageControlOn: false,
        ...(c.loadFlowParameters || {}),
      }
      c.publishFilter = {
        busVoltages: true,
        branchFlows: true,
        branchLoading: true,
        minNominalKv: 0,
        ...(c.publishFilter || {}),
      }
      c.estimatorParameters = { badDataThreshold: 4, ...(c.estimatorParameters || {}) }
      if (c.cimModelId === undefined) c.cimModelId = ''
      if (c.contingencyListId === undefined) c.contingencyListId = 'AUTO_N1'
      const d = {
        cycleSeconds: 60,
        resultMaxAgeSeconds: 180,
        switchHoldSeconds: 300,
        snapshotMaxSkewSeconds: 10,
        contingencyIntervalSeconds: 300,
        contingencyMinGapSeconds: 10,
        contingencyMinKv: 0,
        contingencyPublishLimit: 200,
        contingencyThreads: 1,
      }
      for (const k in d) if (c[k] === undefined || c[k] === null) c[k] = d[k]
    },
    { immediate: true }
  )

  // Modbus byte orders: named aliases plus any explicit byte permutation.
  // The combobox accepts free text, so e.g. 'BADCFEHG' can be typed directly.
  const byteOrder16Items = ['AB', 'BA']
  const byteOrder32Items = ['ABCD', 'DCBA', 'CDAB', 'BADC']
  const byteOrder64Items = ['ABCDEFGH', 'HGFEDCBA', 'GHEFCDAB', 'BADCFEHG']
  const stringEncodingItems = ['latin1', 'utf8', 'ascii']
  const invalidValuePolicyItems = ['last', 'zero']

  const parityItems = ['None', 'Even', 'Odd', 'Mark', 'Space']
  const stopBitsItems = ['One', 'One5', 'Two']
  const handshakeItems = ['None', 'Rts', 'Xon', 'RtsXon']
  const sizeOfLinkAddressItems = [0, 1, 2]
  const securityModeItems = ['None', 'Sign', 'SignAndEncrypt']
  const securityPolicyItems = ['None', 'Basic128', 'Basic128Rsa15', 'Basic256', 'Basic256Sha256', 'Aes128_Sha256_RsaOaep', 'Aes256_Sha256_RsaPss', 'ECC_brainpoolP256r1', 'ECC_brainpoolP384r1', 'ECC_curve25519', 'ECC_curve448']

  // Lifecycle hooks
  onMounted(async () => {
    await fetchProtocolConnections()
  })

  const updateProtocolConnection = async () => {
    const payload = { ...editedConnection.value }
    delete payload.id
    const json = await postJson('/Invoke/auth/updateProtocolConnection', payload)
    if (json.error) throw new Error(json.error)
    if (json.warnings?.length) notify(json.warnings.join(' '), 'warning')
    dialogEditConnection.value = false
    fetchProtocolConnections()
  }

  const addNewRangeScan = async () => {
    dialogAddRangeScan.value = false
    editedConnection.value.rangeScans.push(
      Object.assign({}, newRangeScan.value)
    )
  }

  const addNewIP = async () => {
    dialogAddIP.value = false
    if (rules.ipPort(newIP.value) !== true) return
    if (
      newIP.value != '' &&
      !editedConnection.value.ipAddresses.includes(newIP.value)
    ) {
      editedConnection.value.ipAddresses.push(newIP.value)
    }
    newIP.value = ''
  }

  const addNewCertPath = async () => {
    dialogAddCertPath.value = false
    if (
      newCertPath.value != '' &&
      !editedConnection.value.peerCertFilesPaths.includes(newCertPath.value)
    ) {
      editedConnection.value.peerCertFilesPaths.push(newCertPath.value)
      newCertPath.value = ''
    }
  }

  const addNewURL = async () => {
    dialogAddURL.value = false
    if (
      editedConnection.value.protocolDriver === 'OPC-UA' &&
      rules.endpointOPC(newURL.value) !== true
    )
      return
    if (
      editedConnection.value.protocolDriver === 'MQTT-SPARKPLUG-B' &&
      rules.endpointMQTT(newURL.value) !== true
    )
      return
    if (
      ['SPARKPLUG-B', 'MQTT'].includes(editedConnection.value.protocolDriver) &&
      rules.endpointSparkplug(newURL.value) !== true
    )
      return
    if (
      editedConnection.value.protocolDriver === 'MQTT-UNS' &&
      rules.endpointUNS(newURL.value) !== true
    )
      return
    if (
      newURL.value != '' &&
      !editedConnection.value.endpointURLs.includes(newURL.value)
    ) {
      editedConnection.value.endpointURLs.push(newURL.value)
      newURL.value = ''
    }
  }

  const addNewTopic = async () => {
    dialogAddTopic.value = false
    if (rules.topic(newTopic.value) !== true) return
    if (
      newTopic.value != '' &&
      !editedConnection.value.topics.includes(newTopic.value)
    ) {
      editedConnection.value.topics.push(newTopic.value)
      newTopic.value = ''
    }
  }

  const addNewTopicAsFile = async () => {
    dialogAddTopicAsFile.value = false
    if (rules.topic(newTopicAsFile.value) !== true) return
    if (
      newTopicAsFile.value != '' &&
      !editedConnection.value.topicsAsFiles.includes(newTopicAsFile.value)
    ) {
      editedConnection.value.topicsAsFiles.push(newTopicAsFile.value)
      newTopicAsFile.value = ''
    }
  }

  const deleteTopicScripted = async (index) => {
    editedConnection.value.topicsScripted.splice(index, 1)
  }

  const addNewTopicScripted = async () => {
    editedConnection.value.topicsScripted.push({
      topic: '',
      script: `// extract values from array of values [ 1.22, 2.34, 3.45 ]
  shared.dataArray = [] // here put the array of returned objects
  // shared.payload contains the message payload as a buffer
  vals = JSON.parse(shared.payload.toString()) 
  cnt = 1
  vals.forEach(elem => {
    // returned objects must contain id and value at least
    shared.dataArray.push({
      id: 'scrVal' + cnt,
      value: elem,
      qualityOk: true,
      timestamp: new Date().getTime()
    })
    cnt++
  })
  
  `,
    })
  }

  const deleteProtocolConnection = async () => {
    dialogDelConn.value = false
    try {
      const response = await fetch('/Invoke/auth/deleteProtocolConnection', {
        method: 'post',
        headers: {
          Accept: 'application/json',
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({
          protocolConnectionNumber:
            editedConnection.value.protocolConnectionNumber,
          protocolDriver: editedConnection.value.protocolDriver,
          protocolDriverInstanceNumber:
            editedConnection.value.protocolDriverInstanceNumber,
          deleteTags: deleteTags.value,
          _id: editedConnection.value._id,
        }),
      })
      const json = await response.json()
      if (json.error) console.warn(json)
      fetchProtocolConnections() // refreshes connections
    } catch (err) {
      console.warn(err)
    }
  }

  const loading = ref(false)
  const fetchProtocolConnections = async () => {
    loading.value = true
    try {
      const response = await fetch('/Invoke/auth/listProtocolConnections')
      const json = await response.json()
      if (!Array.isArray(json)) {
        notify(t('common.error') + ' ' + (json?.error || ''), 'error')
        return
      }
      for (let i = 0; i < json.length; i++) {
        json[i].id = i + 1
      }
      protocolConnections.value = json
      await Promise.all([fetchCommStatus(), fetchScanOff()])
    } catch (err) {
      console.warn(err)
    } finally {
      loading.value = false
    }
  }

  const openAddProtocolConnectionDialog = async () => {
    await fetchProtocolDriverInstancesByType()
    try {
      const response = await fetch('/Invoke/auth/getProtocolConnectionModel')
      const json = await response.json()
      if (json.error || !json.protocolConnection) {
        console.warn(json)
        notify(json.error || t('common.error'), 'error')
        return
      }
      if ('_id' in json.protocolConnection) delete json.protocolConnection._id
      editedConnection.value = Object.assign({}, json.protocolConnection)
      dialogEditConnection.value = true
    } catch (err) {
      console.warn(err)
      notify(err.message || t('common.error'), 'error')
    }
  }

  // copy of a connection as a new one (next free number, name + _COPY);
  // runtime statistics and the revision of saves are left out
  const openCloneProtocolConnectionDialog = async (item) => {
    await fetchProtocolDriverInstancesByType()
    try {
      const response = await fetch('/Invoke/auth/getProtocolConnectionModel')
      const json = await response.json()
      if (json.error || !json.protocolConnection) {
        notify(t('common.error') + ' ' + (json.error || ''), 'error')
        return
      }
      const copy = JSON.parse(JSON.stringify(item))
      for (const f of ['_id', 'id', 'stats', 'configRevision', 'protocolConnectionNumber'])
        delete copy[f]
      const model = { ...json.protocolConnection }
      delete model._id
      editedConnection.value = { ...model, ...copy, name: (item.name || '') + '_COPY' }
      dialogEditConnection.value = true
    } catch (err) {
      notify(t('common.error') + ' ' + err.message, 'error')
    }
  }

  const openEditProtocolConnectionDialog = async (item) => {
    await fetchProtocolDriverInstancesByType()
    editedConnection.value = JSON.parse(JSON.stringify(item))
    dialogEditConnection.value = true
  }

  const openDeleteProtocolConnectionDialog = (item) => {
    deleteTags.value = false
    editedConnection.value = item
    dialogDelConn.value = true
  }

  const updateOrCreateProtocolConnection = async () => {
    if (savingConnection.value) return
    savingConnection.value = true
    connectionError.value = ''
    try {
      if (!editedConnection.value._id) {
        const json = await postJson('/Invoke/auth/createProtocolConnection', {})
        if (json.error || !json._id) throw new Error(json.error || t('common.error'))
        // On a refused update, retry with the allocated ID.
        editedConnection.value._id = json._id
      }
      await updateProtocolConnection()
    } catch (err) {
      connectionError.value = err.message || t('common.error')
    } finally {
      savingConnection.value = false
    }
  }

  async function fetchProtocolDriverInstancesByType() {
    try {
      const res = await fetch('/Invoke/auth/listProtocolDriverInstances')
      const json = await res.json()
      if (json.error) {
        console.warn(json)
        return
      }
      const instances = json
      instances.forEach((instance) => {
        driverInstancesByType.value[instance.protocolDriver] = []
      })
      instances.forEach((instance) => {
        driverInstancesByType.value[instance.protocolDriver].push(
          instance.protocolDriverInstanceNumber
        )
      })
    } catch (err) {
      console.warn(err)
    }
  }
</script>

<style>
  .v-chip {
    max-width: 300px;
  }

  .v-chip__content {
    padding: 0px 4px;
    display: inline-block !important;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .v-textarea textarea {
    line-height: 1.1em !important;
  }
</style>

<style scoped>
  .connection-general, .connection-switches {
    display: grid;
    grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
    gap: 18px 16px;
  }
  .connection-description, .connection-switches {
    grid-column: 1 / -1;
  }
  .connection-switches {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    border-top: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
    padding-top: 12px;
    row-gap: 8px;
  }
  .connection-general :deep(.v-input) {
    min-width: 0;
  }
  .connection-switches :deep(.v-label) {
    white-space: normal;
  }
  .connection-parameters :deep(.v-list-item-subtitle) {
    -webkit-line-clamp: unset;
    overflow-wrap: anywhere;
  }
  .connection-parameters :deep(.v-list-item-title),
  .connection-parameters :deep(.v-card-subtitle) {
    white-space: normal;
  }
  @media (max-width: 640px) {
    .connection-parameters :deep(.v-list-item .v-row > .v-col) {
      flex-basis: 100%;
      min-width: 0;
    }
    .connection-parameters :deep(.v-list-item) {
      padding-inline: 4px;
    }
    .connection-general, .connection-switches {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  .conn-status-select {
    flex: 0 1 170px;
    min-width: 140px;
  }
  .conn-status {
    min-width: 92px;
  }
  .conn-name {
    font-weight: 500;
  }
  .conn-desc {
    max-width: 360px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .conn-health {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 100px;
  }
  .conn-health .v-progress-linear {
    flex: 1 1 auto;
  }
</style>
