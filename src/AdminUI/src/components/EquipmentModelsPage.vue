<template>
  <v-container fluid class="equipment-page ma-0">
    <div class="d-flex flex-wrap ga-2 align-center mb-3">
      <h1 class="text-title-large me-2">{{ $t('equipment.title') }}</h1>
      <v-menu>
        <template #activator="{ props: menu }">
          <v-btn v-bind="menu" color="primary" variant="tonal" prepend-icon="mdi-plus" append-icon="mdi-menu-down">
            {{ $t('equipment.newModel') }}
          </v-btn>
        </template>
        <v-list density="compact" max-width="460">
          <v-list-item :title="$t('equipment.blank')" @click="startNew()"></v-list-item>
          <v-divider v-if="templates.length"></v-divider>
          <v-list-subheader v-if="templates.length">{{ $t('equipment.templates') }}</v-list-subheader>
          <v-list-item
            v-for="tpl in templates"
            :key="tpl.name"
            :title="tpl.name"
            :subtitle="tpl.description"
            @click="startNew(tpl)"
          ></v-list-item>
        </v-list>
      </v-menu>
      <v-btn variant="text" prepend-icon="mdi-upload" @click="fileInput.click()">{{ $t('equipment.import') }}</v-btn>
      <input ref="fileInput" type="file" accept=".json,application/json" hidden @change="importFile" />
      <v-btn variant="text" prepend-icon="mdi-refresh" :loading="loadingList" @click="fetchModels">
        {{ $t('common.refresh') }}
      </v-btn>
      <v-btn variant="text" prepend-icon="mdi-family-tree" @click="unsDialog = true">{{ $t('equipment.uns.title') }}</v-btn>
      <span class="text-body-small text-medium-emphasis">{{ $t('equipment.hint') }}</span>
    </div>
    <v-alert v-if="listError" type="error" variant="tonal" density="compact" class="mb-3">{{ listError }}</v-alert>

    <v-row density="compact">
      <v-col cols="12" md="3">
        <v-card variant="outlined">
          <v-list density="compact" nav>
            <v-list-item
              v-for="m in models"
              :key="m.schema + '.' + m.name"
              :active="!!revision && model.name === m.name && model.schema === m.schema"
              @click="openModel(m)"
            >
              <v-list-item-title class="mono">{{ m.schema === 'models' ? '' : m.schema + '.' }}{{ m.name }}</v-list-item-title>
              <v-list-item-subtitle>
                v{{ m.version }} · {{ $t('equipment.instanceCount', { n: m.instances }) }}
              </v-list-item-subtitle>
            </v-list-item>
            <v-list-item v-if="!models.length && !loadingList && !listError">
              <v-list-item-subtitle>{{ $t('equipment.noModels') }}</v-list-item-subtitle>
            </v-list-item>
          </v-list>
        </v-card>
      </v-col>

      <v-col v-if="model" cols="12" md="9">
        <v-card variant="outlined" class="pa-3">
          <div class="d-flex flex-wrap ga-2 align-center mb-3">
            <div class="text-title-medium mono">{{ model.name || $t('equipment.newModel') }}</div>
            <v-chip v-if="revision" size="small" variant="tonal" color="primary">
              {{ $t('equipment.deployed', { v: model.version }) }}
            </v-chip>
            <v-chip v-if="dirty" size="small" variant="tonal" color="warning">{{ $t('equipment.notDeployed') }}</v-chip>
            <v-spacer></v-spacer>
            <v-btn variant="tonal" prepend-icon="mdi-check-decagram" :loading="busy === 'validate'" @click="validate">
              {{ $t('equipment.validate') }}
            </v-btn>
            <v-btn color="primary" prepend-icon="mdi-rocket-launch" :loading="busy === 'plan'" @click="planDeploy">
              {{ $t('equipment.deploy') }}
            </v-btn>
            <v-btn variant="text" prepend-icon="mdi-download" @click="exportFile">{{ $t('equipment.export') }}</v-btn>
            <template v-if="revision">
              <v-btn
                variant="text"
                size="small"
                icon="mdi-content-copy"
                :title="$t('equipment.duplicate')"
                :aria-label="$t('equipment.duplicate')"
                @click="duplicateModel"
              ></v-btn>
              <v-btn
                variant="text"
                size="small"
                color="error"
                icon="mdi-delete"
                :title="$t('equipment.deleteModel')"
                :aria-label="$t('equipment.deleteModel')"
                @click="deleteDialog = true"
              ></v-btn>
            </template>
          </div>

          <v-tabs v-model="section" density="compact" color="primary" show-arrows>
            <v-tab value="general">{{ $t('equipment.general') }}</v-tab>
            <v-tab value="attributes">{{ $t('equipment.attributes') }} ({{ model.attributes.length }})</v-tab>
            <v-tab value="instances">{{ $t('equipment.instances') }} ({{ model.instances.length }})</v-tab>
            <v-tab value="preview">{{ $t('equipment.preview') }}</v-tab>
            <v-tab value="problems">
              {{ $t('equipment.problems') }}
              <v-badge
                v-if="problems.length"
                inline
                :color="problems[0].level === 'error' ? 'error' : 'warning'"
                :content="problems.length"
              ></v-badge>
            </v-tab>
          </v-tabs>
          <v-divider class="mb-4"></v-divider>

          <v-window v-model="section" :touch="false">
            <v-window-item value="general">
              <v-row density="compact">
                <v-col cols="12" sm="6">
                  <v-text-field
                    v-model.trim="model.name"
                    :label="$t('equipment.modelName')"
                    :readonly="!!revision"
                    :hint="revision ? $t('equipment.nameFixed') : $t('equipment.nameProblems.identifier')"
                    persistent-hint
                    @update:model-value="touch"
                  ></v-text-field>
                </v-col>
                <v-col cols="12" sm="6">
                  <v-text-field
                    v-model.trim="model.schema"
                    :label="$t('equipment.schema')"
                    :readonly="!!revision"
                    @update:model-value="touch"
                  ></v-text-field>
                </v-col>
                <v-col cols="12">
                  <v-textarea
                    v-model="model.description"
                    :label="$t('equipment.description')"
                    rows="2"
                    auto-grow
                    @update:model-value="touch"
                  ></v-textarea>
                </v-col>
                <v-col cols="12" sm="6">
                  <v-text-field
                    :model-value="model.maxAgeSeconds"
                    type="number"
                    min="1"
                    :label="$t('equipment.maxAge')"
                    :placeholder="String(DEFAULT_MAX_AGE)"
                    persistent-placeholder
                    :hint="$t('equipment.maxAgeHint')"
                    persistent-hint
                    @update:model-value="setOptional('maxAgeSeconds', $event === '' || $event === null ? '' : Number($event))"
                  ></v-text-field>
                </v-col>
                <v-col cols="12" sm="6">
                  <v-select
                    :model-value="model.historyAnchor"
                    :items="boundNames"
                    :label="$t('equipment.historyAnchor')"
                    clearable
                    :hint="$t('equipment.historyAnchorHint')"
                    persistent-hint
                    @update:model-value="setOptional('historyAnchor', $event)"
                  ></v-select>
                </v-col>
                <v-col cols="12">
                  <v-select
                    :model-value="model.aggregates || []"
                    :items="BUCKETS"
                    :label="$t('equipment.aggregates')"
                    multiple
                    chips
                    :hint="$t('equipment.aggregatesHint')"
                    persistent-hint
                    @update:model-value="setAggregates"
                  ></v-select>
                </v-col>
                <v-col cols="12">
                  <v-switch
                    :model-value="model.uns?.enabled === true"
                    :label="$t('equipment.uns.enabled')"
                    :hint="$t('equipment.uns.enabledHint')"
                    persistent-hint
                    color="primary"
                    density="compact"
                    @update:model-value="setOptional('uns', $event ? { ...model.uns, enabled: true } : '')"
                  ></v-switch>
                </v-col>
              </v-row>

              <div class="d-flex align-center mt-4 mb-1">
                <span class="text-title-small">{{ $t('equipment.properties') }}</span>
                <v-spacer></v-spacer>
                <v-btn size="small" variant="text" prepend-icon="mdi-plus" @click="editProperty(-1)">
                  {{ $t('equipment.addProperty') }}
                </v-btn>
              </div>
              <div class="text-body-small text-medium-emphasis mb-2">{{ $t('equipment.propertiesHint') }}</div>
              <v-table v-if="model.properties.length" density="compact" class="grid">
                <tbody>
                  <tr v-for="(p, i) in model.properties" :key="p.name">
                    <td class="mono">{{ p.name }}</td>
                    <td>{{ $t('equipment.types.' + p.type) }}</td>
                    <td>{{ p.description }}</td>
                    <td class="actions">
                      <v-btn v-bind="action('mdi-pencil', 'edit')" @click="editProperty(i)"></v-btn>
                      <v-btn v-bind="action('mdi-delete', 'remove')" color="error" @click="dropProperty(i)"></v-btn>
                    </td>
                  </tr>
                </tbody>
              </v-table>
            </v-window-item>

            <v-window-item value="attributes">
              <div class="d-flex flex-wrap ga-2 align-center mb-2">
                <v-btn size="small" variant="tonal" prepend-icon="mdi-plus" @click="editAttribute(-1)">
                  {{ $t('equipment.addAttribute') }}
                </v-btn>
                <span class="text-body-small text-medium-emphasis">{{ $t('equipment.attributesHint') }}</span>
              </div>
              <v-table v-if="model.attributes.length" density="compact" class="grid">
                <thead>
                  <tr>
                    <th>{{ $t('equipment.name') }}</th>
                    <th>{{ $t('equipment.unit') }}</th>
                    <th>{{ $t('equipment.source') }}</th>
                    <th></th>
                    <th></th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="(a, i) in model.attributes" :key="i" :title="a.description">
                    <td class="mono">{{ a.name }}</td>
                    <td>{{ a.unit }}</td>
                    <td>
                      <span v-if="isBound(a)">{{ $t('equipment.bound') }}</span>
                      <span v-else class="mono">{{ a.expression }}</span>
                    </td>
                    <td>
                      <v-chip v-if="isBound(a) && a.required === false" size="x-small" class="me-1">{{ $t('equipment.optional') }}</v-chip>
                      <v-chip v-if="a.state" size="x-small">{{ $t('equipment.state') }}</v-chip>
                    </td>
                    <td class="actions">
                      <v-btn v-bind="action('mdi-arrow-up', 'moveUp')" :disabled="i === 0" @click="moveAttribute(i, -1)"></v-btn>
                      <v-btn v-bind="action('mdi-arrow-down', 'moveDown')" :disabled="i === model.attributes.length - 1" @click="moveAttribute(i, 1)"></v-btn>
                      <v-btn v-bind="action('mdi-pencil', 'edit')" @click="editAttribute(i)"></v-btn>
                      <v-btn v-bind="action('mdi-delete', 'remove')" color="error" @click="dropAttribute(i)"></v-btn>
                    </td>
                  </tr>
                </tbody>
              </v-table>
            </v-window-item>

            <v-window-item value="instances">
              <div class="d-flex flex-wrap ga-2 align-center mb-2">
                <v-btn size="small" variant="tonal" prepend-icon="mdi-plus" @click="editInstance(-1)">
                  {{ $t('equipment.addInstance') }}
                </v-btn>
                <v-btn
                  size="small"
                  variant="text"
                  prepend-icon="mdi-auto-fix"
                  :disabled="!model.instances.length"
                  :loading="busy === 'find'"
                  :title="$t('equipment.findHint')"
                  @click="findInstances"
                >
                  {{ $t('equipment.findInstances') }}
                </v-btn>
                <v-btn
                  v-if="model.uns?.enabled"
                  size="small"
                  variant="text"
                  prepend-icon="mdi-family-tree"
                  :disabled="!model.instances.length"
                  @click="pathDialog = true"
                >
                  {{ $t('equipment.uns.setPaths') }}
                </v-btn>
                <v-spacer></v-spacer>
                <v-text-field
                  v-model="search"
                  :label="$t('equipment.search')"
                  prepend-inner-icon="mdi-magnify"
                  density="compact"
                  hide-details
                  clearable
                  style="max-width: 280px"
                ></v-text-field>
              </div>
              <v-data-table
                :headers="instanceHeaders"
                :items="instanceRows"
                :search="search || ''"
                :items-per-page="25"
                :items-per-page-text="$t('common.itemsPerPageText')"
                :no-data-text="$t('equipment.noInstances')"
                density="compact"
                class="grid"
              >
                <template #[`item.assetId`]="{ item }"><span class="mono">{{ item.assetId }}</span></template>
                <template #[`item.bound`]="{ item }">
                  <span :class="{ 'text-error': item.missing }">{{ item.bound }} / {{ boundNames.length }}</span>
                </template>
                <template #[`item.topic`]="{ item }">
                  <span v-if="item.topic" class="mono">{{ item.topic }}</span>
                  <span v-else class="text-warning">{{ $t('equipment.uns.notPublished') }}</span>
                </template>
                <template #[`item.actions`]="{ item }">
                  <div class="actions">
                    <v-btn v-bind="action('mdi-pencil', 'edit')" @click="editInstance(item.index)"></v-btn>
                    <v-btn v-bind="action('mdi-content-copy', 'duplicate')" @click="editInstance(-1, model.instances[item.index])"></v-btn>
                    <v-btn v-bind="action('mdi-delete', 'remove')" color="error" @click="dropInstance(item.index)"></v-btn>
                  </div>
                </template>
              </v-data-table>
            </v-window-item>

            <v-window-item value="preview">
              <equipment-preview :key="editorKey" :model="model" />
            </v-window-item>

            <v-window-item value="problems">
              <div v-if="!checked" class="text-body-medium">{{ $t('equipment.notValidated') }}</div>
              <v-alert v-else-if="!problems.length" type="success" variant="tonal" density="compact">
                {{ $t('equipment.noProblems') }}
              </v-alert>
              <v-list v-else density="compact">
                <v-list-item
                  v-for="(p, i) in problems.slice(0, MAX_PROBLEMS)"
                  :key="i"
                  :prepend-icon="p.level === 'error' ? 'mdi-close-circle' : 'mdi-alert'"
                  :base-color="p.level"
                  @click="goto(p.path)"
                >
                  <div class="text-body-medium">{{ p.message }}</div>
                  <div class="mono text-medium-emphasis">{{ p.path }}</div>
                </v-list-item>
              </v-list>
              <div v-if="problems.length > MAX_PROBLEMS" class="text-body-small">
                {{ $t('equipment.truncated', { n: MAX_PROBLEMS }) }}
              </div>
            </v-window-item>
          </v-window>
        </v-card>
      </v-col>
    </v-row>

    <template v-if="model">
      <equipment-attribute-dialog v-model:open="attributeDialog" :model="model" :index="editIndex" @apply="applyAttribute" />
      <equipment-instance-dialog
        v-model:open="instanceDialog"
        :model="model"
        :index="editIndex"
        :source="instanceSource"
        @apply="applyInstance"
      />
    </template>

    <equipment-uns-dialog v-model:open="unsDialog" @notify="notify" @loaded="enterprise = $event" />

    <v-dialog v-model="pathDialog" max-width="560">
      <v-card v-if="model">
        <v-card-title>{{ $t('equipment.uns.setPaths') }}</v-card-title>
        <v-card-text>
          <v-text-field
            v-model.trim="bulkPath"
            :label="$t('equipment.uns.path')"
            :hint="$t('equipment.uns.pathHint')"
            persistent-hint
            placeholder="site/area/line"
            autofocus
          ></v-text-field>
          <v-checkbox v-model="replacePaths" :label="$t('equipment.uns.replacePaths')" density="compact" hide-details></v-checkbox>
          <div class="text-body-medium mt-2">{{ $t('equipment.uns.pathCount', { n: pathTargets.length }) }}</div>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="pathDialog = false">{{ $t('common.cancel') }}</v-btn>
          <v-btn color="primary" variant="tonal" :disabled="!validPath(bulkPath) || !pathTargets.length" @click="applyPaths">
            {{ $t('common.ok') }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="propertyDialog" max-width="480">
      <v-card v-if="property">
        <v-card-title>{{ $t('equipment.property') }}</v-card-title>
        <v-card-text>
          <v-text-field
            v-model.trim="property.name"
            :label="$t('equipment.name')"
            :error-messages="propertyProblem ? $t('equipment.nameProblems.' + propertyProblem) : ''"
            autofocus
          ></v-text-field>
          <v-select v-model="property.type" :items="typeItems" :label="$t('equipment.type')"></v-select>
          <v-text-field v-model="property.description" :label="$t('equipment.description')"></v-text-field>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="propertyDialog = false">{{ $t('common.cancel') }}</v-btn>
          <v-btn color="primary" variant="tonal" :disabled="!!propertyProblem" @click="applyProperty">{{ $t('common.ok') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="findDialog" max-width="760" scrollable>
      <v-card>
        <v-card-title>{{ $t('equipment.findInstances') }}</v-card-title>
        <v-card-text>
          <div v-if="!proposals.length">{{ $t('equipment.noProposals') }}</div>
          <template v-else>
            <p class="mb-2">{{ $t('equipment.proposalsHint') }}</p>
            <v-checkbox
              v-for="p in proposals"
              :key="p.assetId"
              v-model="accepted"
              :value="p.assetId"
              density="compact"
              hide-details
            >
              <template #label>
                <span class="mono me-2">{{ p.assetId }}</span>
                <span class="text-body-small">
                  {{ Object.keys(p.bindings).length }} / {{ boundNames.length }}
                  <span v-if="p.missingRequired.length" class="text-error">
                    {{ $t('equipment.missingTags', { names: p.missingRequired.join(', ') }) }}
                  </span>
                </span>
              </template>
            </v-checkbox>
            <div v-if="proposalsTruncated" class="text-body-small">{{ $t('equipment.truncated', { n: proposals.length }) }}</div>
          </template>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="findDialog = false">{{ $t('common.cancel') }}</v-btn>
          <v-btn color="primary" variant="tonal" :disabled="!accepted.length" @click="addProposals">
            {{ $t('equipment.addSelected', { n: accepted.length }) }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="deployDialog" max-width="640" scrollable>
      <v-card v-if="plan">
        <v-card-title>{{ $t('equipment.deployTitle', { name: plan.name, v: plan.version }) }}</v-card-title>
        <v-card-text>
          <v-alert v-if="plan.blockers.length" type="error" variant="tonal" class="mb-3">
            <div v-for="b in plan.blockers" :key="b">{{ b }}</div>
          </v-alert>
          <p v-else class="mb-3">{{ plan.unchanged ? $t('equipment.unchanged') : $t('equipment.actions.' + plan.action) }}</p>
          <v-alert v-if="plan.warnings.length" type="warning" variant="tonal" density="compact" class="mb-3">
            {{ $t('equipment.warningCount', { n: plan.warnings.length }) }}
          </v-alert>
          <ul v-if="plan.notes.length" class="ps-5 mb-3">
            <li v-for="n in plan.notes" :key="n">{{ n }}</li>
          </ul>
          <div class="mono">{{ plan.views.map((v) => plan.schema + '.' + v).join(', ') }}</div>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="deployDialog = false">{{ $t('common.cancel') }}</v-btn>
          <v-btn
            color="primary"
            variant="tonal"
            :disabled="plan.blockers.length > 0"
            :loading="busy === 'deploy'"
            @click="deploy"
          >
            {{ $t('equipment.deploy') }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="deleteDialog" max-width="480">
      <v-card v-if="model">
        <v-card-title>{{ $t('equipment.deleteModel') }}</v-card-title>
        <v-card-text>{{ $t('equipment.deleteConfirm', { name: model.schema + '.' + model.name }) }}</v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="deleteDialog = false">{{ $t('common.cancel') }}</v-btn>
          <v-btn color="error" variant="tonal" :loading="busy === 'delete'" @click="deleteModel">{{ $t('common.delete') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-snackbar v-model="snack.show" :color="snack.color" :timeout="snack.color === 'error' ? 10000 : 4000">{{ snack.text }}</v-snackbar>
  </v-container>
</template>

<script setup>
  // Equipment models: the JSON-SCADA data models deployed as PostgreSQL views,
  // through the auth/equipmentModels/* routes (isAdmin). The deployed
  // specification is the only stored copy: edits stay in this page until they
  // are deployed or exported to a file.
  import { computed, onMounted, onUnmounted, ref } from 'vue'
  import { onBeforeRouteLeave } from 'vue-router'
  import { useI18n } from 'vue-i18n'
  import { downloadText } from '../lib/adminList'
  import {
    BUCKETS, clone, compact, DEFAULT_MAX_AGE, isBound, modelApi, nameProblem, newModel, parseModel,
    PROPERTY_TYPES, removeAttribute, removeProperty, setAttribute, setProperty,
  } from '../lib/equipmentModel'
  import EquipmentAttributeDialog from './EquipmentAttributeDialog.vue'
  import EquipmentInstanceDialog from './EquipmentInstanceDialog.vue'
  import EquipmentPreview from './EquipmentPreview.vue'
  import EquipmentUnsDialog from './EquipmentUnsDialog.vue'
  import { loadPublishers, topicOf, validPath } from '../lib/unsPublisher'

  const MAX_PROBLEMS = 200
  const { t } = useI18n()

  const models = ref([])
  const templates = ref([])
  const loadingList = ref(false)
  const listError = ref('')
  const fileInput = ref(null)

  const model = ref(null)
  // identifies the deployed specification being edited, null for a new model
  const revision = ref(null)
  const dirty = ref(false)
  const editorKey = ref(0)
  const section = ref('general')
  const search = ref('')
  const busy = ref('')
  const snack = ref({ show: false, text: '', color: 'info' })
  const notify = (text, color = 'success') => (snack.value = { show: true, text, color })

  // Runs one request at a time, showing its error.
  async function run(name, work) {
    if (busy.value) return
    busy.value = name
    try {
      await work()
    } catch (e) {
      notify(e.message, 'error')
    } finally {
      busy.value = ''
    }
  }

  // --- models --------------------------------------------------------------

  async function fetchModels() {
    loadingList.value = true
    try {
      models.value = (await modelApi('listModels')).models
      listError.value = ''
    } catch (e) {
      listError.value = e.message
    } finally {
      loadingList.value = false
    }
  }

  const confirmDiscard = () => !dirty.value || window.confirm(t('equipment.discard'))

  function edit(m, rev, changed) {
    m.properties ??= []
    model.value = m
    revision.value = rev
    dirty.value = changed
    checked.value = null
    search.value = ''
    section.value = 'general'
    editorKey.value++
  }

  function openModel({ schema, name }) {
    if (!confirmDiscard()) return
    run('open', () => load(schema, name))
  }
  async function load(schema, name) {
    const r = await modelApi('getModel', { schema, name })
    edit(r.model, r.revision, false)
  }

  function startNew(template) {
    if (confirmDiscard()) edit(newModel(template), null, true)
  }

  function duplicateModel() {
    if (!confirmDiscard()) return
    edit({ ...clone(model.value), name: '', version: 1 }, null, true)
  }

  // A file with the name of a deployed model becomes an edit of that model.
  async function importFile(event) {
    const [file] = event.target.files
    event.target.value = ''
    if (!file || !confirmDiscard()) return
    const m = parseModel(await file.text())
    if (!m) return notify(t('equipment.badFile'), 'error')
    run('open', async () => {
      const { models: list } = await modelApi('listModels')
      const deployed = list.some((x) => x.name === m.name && x.schema === m.schema)
      const current = deployed && (await modelApi('getModel', { schema: m.schema, name: m.name }))
      edit(current ? { ...m, version: current.model.version } : m, current ? current.revision : null, true)
    })
  }

  const exportFile = () =>
    downloadText((model.value.name || 'model') + '.json', JSON.stringify(model.value, null, 2) + '\n', 'application/json')

  function deleteModel() {
    run('delete', async () => {
      const { schema, name } = model.value
      await modelApi('deleteModel', { schema, name, revision: revision.value })
      deleteDialog.value = false
      model.value = null
      revision.value = null
      dirty.value = false
      notify(t('equipment.deleted', { name }))
      await fetchModels()
    })
  }
  const deleteDialog = ref(false)

  // --- editing -------------------------------------------------------------

  // Every change also makes the last validation stale.
  function touch() {
    dirty.value = true
    checked.value = null
  }
  function setOptional(key, v) {
    if (v === '' || v === null || v === undefined) delete model.value[key]
    else model.value[key] = v
    touch()
  }
  function setAggregates(list) {
    model.value.aggregates = BUCKETS.filter((b) => list.includes(b))
    touch()
  }

  const boundNames = computed(() => model.value.attributes.filter(isBound).map((a) => a.name))
  const editIndex = ref(-1)
  const action = (icon, key) => ({
    icon, size: 'x-small', variant: 'text', title: t('equipment.' + key), 'aria-label': t('equipment.' + key),
  })

  const attributeDialog = ref(false)
  function editAttribute(i) {
    editIndex.value = i
    attributeDialog.value = true
  }
  function applyAttribute(next) {
    setAttribute(model.value, editIndex.value, next)
    touch()
  }
  function moveAttribute(i, by) {
    const list = model.value.attributes
    ;[list[i], list[i + by]] = [list[i + by], list[i]]
    touch()
  }
  function dropAttribute(i) {
    if (!window.confirm(t('equipment.removeConfirm', { name: model.value.attributes[i].name }))) return
    removeAttribute(model.value, i)
    touch()
  }

  const propertyDialog = ref(false)
  const property = ref(null)
  const typeItems = computed(() => PROPERTY_TYPES.map((v) => ({ value: v, title: t('equipment.types.' + v) })))
  const propertyProblem = computed(() =>
    nameProblem(model.value, property.value.name, model.value.properties[editIndex.value]))
  function editProperty(i) {
    editIndex.value = i
    property.value = { name: '', type: 'number', description: '', ...model.value.properties[i] }
    propertyDialog.value = true
  }
  function applyProperty() {
    setProperty(model.value, editIndex.value, compact(property.value))
    propertyDialog.value = false
    touch()
  }
  function dropProperty(i) {
    if (!window.confirm(t('equipment.removeConfirm', { name: model.value.properties[i].name }))) return
    removeProperty(model.value, i)
    touch()
  }

  const instanceDialog = ref(false)
  const instanceSource = ref(null)
  const instanceHeaders = computed(() => [
    { title: t('equipment.assetId'), key: 'assetId' },
    { title: t('equipment.description'), key: 'description' },
    { title: t('equipment.parent'), key: 'parent' },
    { title: t('equipment.bindings'), key: 'bound', filterable: false },
    ...(model.value.uns?.enabled ? [{ title: t('equipment.uns.topic'), key: 'topic' }] : []),
    { title: '', key: 'actions', sortable: false, filterable: false },
  ])
  const instanceRows = computed(() => {
    const required = model.value.attributes.filter((a) => isBound(a) && a.required !== false)
    return model.value.instances.map((i, index) => ({
      index,
      assetId: i.assetId,
      description: i.description || '',
      parent: i.parent || '',
      topic: topicOf(i) && (enterprise.value ? enterprise.value + '/' : '') + topicOf(i),
      bound: Object.keys(i.bindings).length,
      missing: required.some((a) => !i.bindings[a.name]),
    }))
  })
  function editInstance(i, source = null) {
    editIndex.value = i
    instanceSource.value = source
    instanceDialog.value = true
  }
  function applyInstance(next) {
    if (editIndex.value < 0) model.value.instances.push(next)
    else model.value.instances[editIndex.value] = next
    touch()
  }
  function dropInstance(i) {
    if (!window.confirm(t('equipment.removeConfirm', { name: model.value.instances[i].assetId }))) return
    model.value.instances.splice(i, 1)
    touch()
  }

  // --- Unified Namespace -------------------------------------------------------

  const unsDialog = ref(false)
  const enterprise = ref('') // first level of the topics, from the publisher's settings
  const pathDialog = ref(false)
  const bulkPath = ref('')
  const replacePaths = ref(false)
  const pathTargets = computed(() => model.value.instances.filter((i) => replacePaths.value || !i.unsPath))
  function applyPaths() {
    for (const i of pathTargets.value) i.unsPath = bulkPath.value
    pathDialog.value = false
    touch()
  }

  const findDialog = ref(false)
  const proposals = ref([])
  const proposalsTruncated = ref(false)
  const accepted = ref([])
  function findInstances() {
    run('find', async () => {
      const r = await modelApi('findInstances', { model: model.value })
      proposals.value = r.proposals
      proposalsTruncated.value = r.truncated
      accepted.value = []
      findDialog.value = true
    })
  }
  function addProposals() {
    for (const p of proposals.value)
      if (accepted.value.includes(p.assetId)) model.value.instances.push({ assetId: p.assetId, bindings: p.bindings })
    findDialog.value = false
    touch()
  }

  // --- validation and deployment ---------------------------------------------

  const checked = ref(null)
  const problems = computed(() => {
    const c = checked.value
    if (!c) return []
    const as = (level) => (x) => ({ ...x, level })
    return [...c.errors.map(as('error')), ...c.warnings.map(as('warning')), ...c.tagIssues.map(as('warning'))]
  })
  function validate() {
    run('validate', async () => {
      checked.value = await modelApi('validateModel', { model: model.value })
      section.value = 'problems'
    })
  }
  // Opens what a problem is about: attributes[2].name, instances[0].bindings,
  // or <asset>.<attribute> for a tag.
  function goto(path) {
    const [, list, index] = /^(attributes|properties|instances)\[(\d+)\]/.exec(path) || []
    const asset = model.value.instances.findIndex((i) => path.startsWith(i.assetId + '.'))
    if (list === 'attributes' && model.value.attributes[index]) {
      section.value = 'attributes'
      editAttribute(Number(index))
    } else if (list === 'properties' && model.value.properties[index]) {
      section.value = 'general'
      editProperty(Number(index))
    } else if (list === 'instances' || asset >= 0) {
      section.value = 'instances'
      editInstance(list ? Number(index) : asset)
    } else section.value = ['attributes', 'instances'].includes(path) ? path : 'general'
  }

  const deployDialog = ref(false)
  const plan = ref(null)
  function planDeploy() {
    run('plan', async () => {
      // structural errors go to the problem list, where they can be opened
      const result = await modelApi('validateModel', { model: model.value })
      checked.value = result
      if (!result.valid) {
        section.value = 'problems'
        return
      }
      plan.value = (await modelApi('planModel', { model: model.value, revision: revision.value })).plan
      deployDialog.value = true
    })
  }
  function deploy() {
    run('deploy', async () => {
      const r = await modelApi('deployModel', { model: model.value, revision: revision.value })
      const { schema, name, version } = r.plan
      deployDialog.value = false
      dirty.value = false
      notify(t('equipment.deployedOk', { name, v: version }))
      const tab = section.value
      await load(schema, name)
      section.value = tab
      await fetchModels()
    })
  }

  // --- unsaved edits -----------------------------------------------------------

  onBeforeRouteLeave(() => confirmDiscard())
  const beforeUnload = (e) => {
    if (dirty.value) e.preventDefault()
  }
  onMounted(async () => {
    window.addEventListener('beforeunload', beforeUnload)
    fetchModels()
    loadPublishers()
      .then((p) => (enterprise.value = p.connections[0]?.publishTopicRoot || ''))
      .catch(() => {})
    // templates are a help only: the page works without them
    templates.value = (await modelApi('listTemplates').catch(() => ({ templates: [] }))).templates
  })
  onUnmounted(() => window.removeEventListener('beforeunload', beforeUnload))
</script>

<style scoped>
  .equipment-page {
    padding: 1rem clamp(8px, 2vw, 20px);
    overflow-wrap: anywhere;
  }
  .mono {
    font-family: ui-monospace, 'Cascadia Mono', Consolas, 'DejaVu Sans Mono', monospace;
    font-size: 0.8rem;
  }
  .grid {
    border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
    border-radius: 8px;
  }
  .actions {
    text-align: end;
    white-space: nowrap;
  }
</style>
