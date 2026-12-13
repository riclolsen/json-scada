<template>
  <div>
    <div class="admin-toolbar">
      <v-btn
        v-if="canEdit"
        color="primary"
        variant="tonal"
        prepend-icon="mdi-plus"
        @click="newProject"
      >
        {{ $t('admin.iec61131.newProject') }}
      </v-btn>
      <v-btn
        variant="text"
        prepend-icon="mdi-refresh"
        :loading="loadingList"
        @click="fetchProjects"
      >
        {{ $t('admin.iec61131.refresh') }}
      </v-btn>
      <span class="admin-count">{{
        canEdit ? $t('admin.iec61131.hint') : $t('admin.iec61131.deployerHint')
      }}</span>
    </div>

    <v-row dense>
      <!-- project list -->
      <v-col cols="12" md="3">
        <v-card variant="outlined">
          <v-list density="compact" nav>
            <v-list-item
              v-for="p in projects"
              :key="p.name"
              :active="selected && selected.name === p.name && !isNew"
              @click="openProject(p.name)"
            >
              <v-list-item-title class="admin-mono">{{
                p.name
              }}</v-list-item-title>
              <v-list-item-subtitle>
                {{ $t('admin.iec61131.versionShort', { v: p.version || 0 }) }} ·
                {{
                  p.deployed ?
                    $t('admin.iec61131.deployedShort', {
                      v: p.deployed.version,
                    })
                  : $t('admin.iec61131.notDeployed')
                }}
              </v-list-item-subtitle>
              <template #append>
                <v-icon
                  v-if="statusOf(p) !== ''"
                  size="small"
                  :color="statusOf(p) === 'ok' ? 'success' : 'error'"
                  :icon="
                    statusOf(p) === 'ok' ? 'mdi-check-circle' : (
                      'mdi-alert-circle'
                    )
                  "
                ></v-icon>
              </template>
            </v-list-item>
            <v-list-item v-if="projects.length === 0 && !loadingList">
              <v-list-item-subtitle>{{
                $t('admin.iec61131.noProjects')
              }}</v-list-item-subtitle>
            </v-list-item>
          </v-list>
          <template v-if="fileConnections.length">
            <v-divider></v-divider>
            <div class="pa-3 text-body-small">
              {{ $t('admin.iec61131.fileConnections') }}
              <span class="admin-mono">{{
                fileConnections.map((c) => c.name).join(', ')
              }}</span>
            </div>
          </template>
        </v-card>
      </v-col>

      <!-- editor -->
      <v-col cols="12" md="9" v-if="selected">
        <v-card variant="outlined" class="pa-3">
          <div class="d-flex flex-wrap ga-2 align-center mb-3">
            <v-text-field
              v-if="isNew"
              v-model="selected.name"
              :label="$t('admin.iec61131.name')"
              density="compact"
              hide-details="auto"
              style="max-width: 260px"
            ></v-text-field>
            <div v-else class="text-title-medium admin-mono">{{
              selected.name
            }}</div>
            <v-chip v-if="!isNew" size="small" variant="tonal">
              {{
                $t('admin.iec61131.versionShort', { v: selected.version || 0 })
              }}
            </v-chip>
            <v-chip
              v-if="selected.deployed"
              size="small"
              variant="tonal"
              color="primary"
            >
              {{
                $t('admin.iec61131.deployedShort', {
                  v: selected.deployed.version,
                })
              }}
            </v-chip>
            <v-chip v-if="dirty" size="small" color="warning" variant="tonal">
              {{ $t('admin.iec61131.unsaved') }}
            </v-chip>
            <v-spacer></v-spacer>
            <v-btn
              v-if="canEdit"
              variant="tonal"
              prepend-icon="mdi-check-decagram"
              :loading="busy === 'check'"
              @click="checkProject"
            >
              {{ $t('admin.iec61131.check') }}
            </v-btn>
            <v-btn
              v-if="canEdit"
              color="primary"
              variant="tonal"
              prepend-icon="mdi-content-save"
              :loading="busy === 'save'"
              @click="saveProject"
            >
              {{ $t('admin.iec61131.save') }}
            </v-btn>
            <v-btn
              v-if="canDeploy"
              color="primary"
              prepend-icon="mdi-rocket-launch"
              :disabled="isNew || dirty"
              :title="dirty ? $t('admin.iec61131.saveFirst') : ''"
              @click="openDeploy"
            >
              {{ $t('admin.iec61131.deploy') }}
            </v-btn>
            <v-btn
              v-if="!isNew"
              variant="text"
              prepend-icon="mdi-history"
              @click="openHistory"
            >
              {{ $t('admin.iec61131.history') }}
            </v-btn>
            <v-btn
              v-if="!isNew && canEdit"
              variant="text"
              color="error"
              icon="mdi-delete"
              :title="$t('admin.iec61131.delete')"
              @click="deleteDialog = true"
            ></v-btn>
          </div>

          <v-text-field
            v-model="selected.description"
            :readonly="!canEdit"
            :label="$t('admin.iec61131.description')"
            density="compact"
            hide-details="auto"
            class="mb-2"
          ></v-text-field>

          <v-tabs
            v-model="section"
            density="compact"
            color="primary"
            show-arrows
          >
            <v-tab value="sources">{{ $t('admin.iec61131.sources') }}</v-tab>
            <v-tab value="tasks">{{ $t('admin.iec61131.tasks') }}</v-tab>
            <v-tab value="inputs"
              >{{ $t('admin.iec61131.inputs') }} ({{
                selected.inputs.length
              }})</v-tab
            >
            <v-tab value="state"
              >{{ $t('admin.iec61131.state') }} ({{
                selected.state.length
              }})</v-tab
            >
            <v-tab value="commands"
              >{{ $t('admin.iec61131.commandOutputs') }} ({{
                selected.commandOutputs.length
              }})</v-tab
            >
            <v-tab value="tags"
              >{{ $t('admin.iec61131.tagSpecs') }} ({{
                selected.tags.length
              }})</v-tab
            >
            <v-tab value="methods"
              >{{ $t('admin.iec61131.methods') }} ({{
                selected.methods.length
              }})</v-tab
            >
            <v-tab value="check">
              {{ $t('admin.iec61131.diagnostics') }}
              <v-badge
                v-if="checkResult && checkResult.diagnostics.length"
                inline
                :color="checkResult.ok ? 'warning' : 'error'"
                :content="checkResult.diagnostics.length"
              ></v-badge>
            </v-tab>
            <v-tab value="status" v-if="!isNew">{{
              $t('admin.iec61131.status')
            }}</v-tab>
          </v-tabs>
          <v-divider class="mb-3"></v-divider>

          <!-- without isAdmin (a deployer) every field is read-only -->
          <v-defaults-provider :defaults="readonlyDefaults">
            <v-window v-model="section" :touch="false">
              <!-- sources -->
              <v-window-item value="sources">
                <div class="d-flex flex-wrap ga-2 align-center mb-2">
                  <v-chip-group
                    v-model="sourceIndex"
                    mandatory
                    selected-class="text-primary"
                  >
                    <v-chip
                      v-for="(s, i) in selected.sources"
                      :key="i"
                      :value="i"
                      label
                      size="small"
                      class="admin-mono"
                    >
                      {{ s.name }}
                      <span class="ms-1 text-medium-emphasis">{{
                        langOf(s)
                      }}</span>
                    </v-chip>
                  </v-chip-group>
                  <v-btn
                    v-if="canEdit"
                    size="small"
                    variant="text"
                    prepend-icon="mdi-file-plus"
                    @click="addSource"
                  >
                    {{ $t('admin.iec61131.addSource') }}
                  </v-btn>
                </div>
                <template v-if="currentSource">
                  <v-row dense class="mb-1">
                    <v-col cols="12" sm="5">
                      <v-text-field
                        v-model="currentSource.name"
                        :label="$t('admin.iec61131.sourceName')"
                        density="compact"
                        hide-details="auto"
                        @update:model-value="markDirty"
                      ></v-text-field>
                    </v-col>
                    <v-col cols="8" sm="4">
                      <v-select
                        v-model="currentSource.language"
                        :items="languageItems"
                        :label="$t('admin.iec61131.language')"
                        density="compact"
                        hide-details="auto"
                        @update:model-value="markDirty"
                      ></v-select>
                    </v-col>
                    <v-col
                      cols="4"
                      sm="3"
                      class="d-flex align-center justify-end"
                    >
                      <v-btn
                        v-if="canEdit"
                        size="small"
                        variant="text"
                        color="error"
                        prepend-icon="mdi-delete"
                        @click="removeSource"
                      >
                        {{ $t('admin.iec61131.remove') }}
                      </v-btn>
                    </v-col>
                  </v-row>
                  <div class="plc-editor">
                    <pre
                      class="plc-gutter"
                      ref="gutterRef"
                      aria-hidden="true"
                      >{{ gutter }}</pre>
                    <textarea
                      ref="editorRef"
                      v-model="currentSource.text"
                      class="plc-text admin-mono"
                      spellcheck="false"
                      wrap="off"
                      :readonly="!canEdit"
                      @input="markDirty"
                      @scroll="syncGutter"
                      @keydown.tab="canEdit && insertTab($event)"
                    ></textarea>
                  </div>
                  <div class="text-body-small text-medium-emphasis mt-1">{{
                    $t('admin.iec61131.sourceHint')
                  }}</div>
                </template>
              </v-window-item>

              <!-- tasks -->
              <v-window-item value="tasks">
                <v-table density="compact" class="admin-table">
                  <thead>
                    <tr>
                      <th>{{ $t('admin.iec61131.taskName') }}</th>
                      <th>{{ $t('admin.iec61131.program') }}</th>
                      <th>{{ $t('admin.iec61131.scanMs') }}</th>
                      <th></th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr>
                      <td class="admin-mono">{{
                        selected.mainTask.name || 'main'
                      }}</td>
                      <td>
                        <v-select
                          v-model="selected.mainTask.program"
                          :items="programItems"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-select>
                      </td>
                      <td
                        ><v-text-field
                          v-model.number="selected.mainTask.scanMs"
                          type="number"
                          min="10"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></td>
                      <td></td>
                    </tr>
                    <tr v-for="(t, i) in selected.tasks" :key="i">
                      <td
                        ><v-text-field
                          v-model="t.name"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></td>
                      <td
                        ><v-select
                          v-model="t.program"
                          :items="programItems"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-select
                      ></td>
                      <td
                        ><v-text-field
                          v-model.number="t.scanMs"
                          type="number"
                          min="10"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></td>
                      <td
                        ><v-btn
                          v-if="canEdit"
                          icon="mdi-delete"
                          size="small"
                          variant="text"
                          @click="removeRow('tasks', i)"
                        ></v-btn
                      ></td>
                    </tr>
                  </tbody>
                </v-table>
                <v-btn
                  v-if="canEdit"
                  class="mt-2"
                  size="small"
                  variant="text"
                  prepend-icon="mdi-plus"
                  @click="
                    addRow('tasks', { name: '', program: '', scanMs: 100 })
                  "
                >
                  {{ $t('admin.iec61131.addTask') }}
                </v-btn>
                <div class="text-body-small text-medium-emphasis mt-1">{{
                  $t('admin.iec61131.tasksHint')
                }}</div>
              </v-window-item>

              <!-- inputs -->
              <v-window-item value="inputs">
                <v-table density="compact" class="admin-table">
                  <thead>
                    <tr>
                      <th>{{ $t('admin.iec61131.variable') }}</th>
                      <th>{{ $t('admin.iec61131.tag') }}</th>
                      <th>{{ $t('admin.iec61131.field') }}</th>
                      <th>{{ $t('admin.iec61131.qualityVariable') }}</th>
                      <th></th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="(r, i) in selected.inputs" :key="i">
                      <td
                        ><v-text-field
                          v-model="r.variable"
                          density="compact"
                          hide-details
                          class="admin-mono"
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></td>
                      <td
                        ><v-text-field
                          v-model="r.tag"
                          density="compact"
                          hide-details
                          class="admin-mono"
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></td>
                      <td
                        ><v-select
                          v-model="r.field"
                          :items="fieldItems"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-select
                      ></td>
                      <td
                        ><v-text-field
                          v-model="r.qualityVariable"
                          density="compact"
                          hide-details
                          class="admin-mono"
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></td>
                      <td
                        ><v-btn
                          v-if="canEdit"
                          icon="mdi-delete"
                          size="small"
                          variant="text"
                          @click="removeRow('inputs', i)"
                        ></v-btn
                      ></td>
                    </tr>
                  </tbody>
                </v-table>
                <v-btn
                  v-if="canEdit"
                  class="mt-2"
                  size="small"
                  variant="text"
                  prepend-icon="mdi-plus"
                  @click="
                    addRow('inputs', {
                      variable: '',
                      tag: '',
                      field: 'value',
                      qualityVariable: '',
                    })
                  "
                >
                  {{ $t('admin.iec61131.addInput') }}
                </v-btn>
              </v-window-item>

              <!-- state -->
              <v-window-item value="state">
                <v-table density="compact" class="admin-table">
                  <thead>
                    <tr>
                      <th>{{ $t('admin.iec61131.variable') }}</th>
                      <th>{{ $t('admin.iec61131.init') }}</th>
                      <th>{{ $t('admin.iec61131.retain') }}</th>
                      <th>{{ $t('admin.iec61131.operatorWritable') }}</th>
                      <th></th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="(r, i) in selected.state" :key="i">
                      <td
                        ><v-text-field
                          v-model="r.variable"
                          density="compact"
                          hide-details
                          class="admin-mono"
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></td>
                      <td
                        ><v-text-field
                          v-model="r.initText"
                          density="compact"
                          hide-details
                          class="admin-mono"
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></td>
                      <td
                        ><v-checkbox-btn
                          v-model="r.retain"
                          @update:model-value="markDirty"
                        ></v-checkbox-btn
                      ></td>
                      <td
                        ><v-checkbox-btn
                          v-model="r.operatorWritable"
                          @update:model-value="markDirty"
                        ></v-checkbox-btn
                      ></td>
                      <td
                        ><v-btn
                          v-if="canEdit"
                          icon="mdi-delete"
                          size="small"
                          variant="text"
                          @click="removeRow('state', i)"
                        ></v-btn
                      ></td>
                    </tr>
                  </tbody>
                </v-table>
                <v-btn
                  v-if="canEdit"
                  class="mt-2"
                  size="small"
                  variant="text"
                  prepend-icon="mdi-plus"
                  @click="
                    addRow('state', {
                      variable: '',
                      initText: '',
                      retain: false,
                      operatorWritable: false,
                    })
                  "
                >
                  {{ $t('admin.iec61131.addState') }}
                </v-btn>
                <div class="text-body-small text-medium-emphasis mt-1">{{
                  $t('admin.iec61131.stateHint')
                }}</div>
              </v-window-item>

              <!-- command outputs -->
              <v-window-item value="commands">
                <v-table density="compact" class="admin-table">
                  <thead>
                    <tr>
                      <th>{{ $t('admin.iec61131.variable') }}</th>
                      <th>{{ $t('admin.iec61131.commandTag') }}</th>
                      <th>{{ $t('admin.iec61131.mode') }}</th>
                      <th>{{ $t('admin.iec61131.value') }}</th>
                      <th>{{ $t('admin.iec61131.minIntervalMs') }}</th>
                      <th></th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="(r, i) in selected.commandOutputs" :key="i">
                      <td
                        ><v-text-field
                          v-model="r.variable"
                          density="compact"
                          hide-details
                          class="admin-mono"
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></td>
                      <td
                        ><v-text-field
                          v-model="r.commandTag"
                          density="compact"
                          hide-details
                          class="admin-mono"
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></td>
                      <td
                        ><v-select
                          v-model="r.mode"
                          :items="['rising-edge', 'change']"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-select
                      ></td>
                      <td
                        ><v-text-field
                          v-model="r.value"
                          type="number"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></td>
                      <td
                        ><v-text-field
                          v-model.number="r.minIntervalMs"
                          type="number"
                          min="0"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></td>
                      <td
                        ><v-btn
                          v-if="canEdit"
                          icon="mdi-delete"
                          size="small"
                          variant="text"
                          @click="removeRow('commandOutputs', i)"
                        ></v-btn
                      ></td>
                    </tr>
                  </tbody>
                </v-table>
                <v-btn
                  v-if="canEdit"
                  class="mt-2"
                  size="small"
                  variant="text"
                  prepend-icon="mdi-plus"
                  @click="
                    addRow('commandOutputs', {
                      variable: '',
                      commandTag: '',
                      mode: 'rising-edge',
                      value: '',
                      minIntervalMs: 0,
                    })
                  "
                >
                  {{ $t('admin.iec61131.addCommand') }}
                </v-btn>
                <div class="text-body-small text-medium-emphasis mt-1">{{
                  $t('admin.iec61131.commandsHint')
                }}</div>
              </v-window-item>

              <!-- tag properties and alarms -->
              <v-window-item value="tags">
                <v-table density="compact" class="admin-table">
                  <thead>
                    <tr>
                      <th>{{ $t('admin.iec61131.variable') }}</th>
                      <th>{{ $t('admin.iec61131.tagName') }}</th>
                      <th>{{ $t('admin.iec61131.description') }}</th>
                      <th>{{ $t('admin.iec61131.unit') }}</th>
                      <th>{{ $t('admin.iec61131.alarm') }}</th>
                      <th></th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="(r, i) in selected.tags" :key="i">
                      <td class="admin-mono">{{ r.variable }}</td>
                      <td class="admin-mono">{{ r.tag }}</td>
                      <td>{{ r.description }}</td>
                      <td>{{ r.unit }}</td>
                      <td>{{ alarmSummary(r.alarm) }}</td>
                      <td class="text-no-wrap"
                        ><v-btn
                          :icon="canEdit ? 'mdi-pencil' : 'mdi-eye'"
                          size="small"
                          variant="text"
                          @click="openEntry('tags', i)"
                        ></v-btn
                        ><v-btn
                          v-if="canEdit"
                          icon="mdi-delete"
                          size="small"
                          variant="text"
                          @click="removeRow('tags', i)"
                        ></v-btn
                      ></td>
                    </tr>
                  </tbody>
                </v-table>
                <v-btn
                  v-if="canEdit"
                  class="mt-2"
                  size="small"
                  variant="text"
                  prepend-icon="mdi-plus"
                  @click="addEntry('tags')"
                >
                  {{ $t('admin.iec61131.addTagSpec') }}
                </v-btn>
                <div class="text-body-small text-medium-emphasis mt-1">{{
                  $t('admin.iec61131.tagsHint')
                }}</div>
              </v-window-item>

              <!-- methods started by commands -->
              <v-window-item value="methods">
                <v-table density="compact" class="admin-table">
                  <thead>
                    <tr>
                      <th>{{ $t('admin.iec61131.methodName') }}</th>
                      <th>{{ $t('admin.iec61131.execute') }}</th>
                      <th>{{ $t('admin.iec61131.args') }}</th>
                      <th>{{ $t('admin.iec61131.done') }}</th>
                      <th>{{ $t('admin.iec61131.description') }}</th>
                      <th></th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="(r, i) in selected.methods" :key="i">
                      <td class="admin-mono">{{ r.name }}</td>
                      <td class="admin-mono">{{ r.execute }}</td>
                      <td class="admin-mono">{{ r.argsText }}</td>
                      <td class="admin-mono">{{ r.done }}</td>
                      <td>{{ r.description }}</td>
                      <td class="text-no-wrap"
                        ><v-btn
                          :icon="canEdit ? 'mdi-pencil' : 'mdi-eye'"
                          size="small"
                          variant="text"
                          @click="openEntry('methods', i)"
                        ></v-btn
                        ><v-btn
                          v-if="canEdit"
                          icon="mdi-delete"
                          size="small"
                          variant="text"
                          @click="removeRow('methods', i)"
                        ></v-btn
                      ></td>
                    </tr>
                  </tbody>
                </v-table>
                <v-btn
                  v-if="canEdit"
                  class="mt-2"
                  size="small"
                  variant="text"
                  prepend-icon="mdi-plus"
                  @click="addEntry('methods')"
                >
                  {{ $t('admin.iec61131.addMethod') }}
                </v-btn>
                <div class="text-body-small text-medium-emphasis mt-1">{{
                  $t('admin.iec61131.methodsHint')
                }}</div>
              </v-window-item>

              <!-- a tags or methods entry, edited in place -->
              <v-dialog v-model="entryDialog" max-width="720" scrollable>
                <v-card
                  v-if="entry"
                  :title="
                    entryKind === 'tags' ?
                      $t('admin.iec61131.tagSpec')
                    : $t('admin.iec61131.method')
                  "
                >
                  <v-card-text>
                    <v-row dense v-if="entryKind === 'tags'">
                      <v-col cols="12" sm="6"
                        ><v-text-field
                          v-model="entry.variable"
                          :label="$t('admin.iec61131.variable')"
                          :hint="$t('admin.iec61131.tagVariableHint')"
                          class="admin-mono"
                          density="compact"
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col cols="12" sm="6"
                        ><v-text-field
                          v-model="entry.tag"
                          :label="$t('admin.iec61131.tagName')"
                          :hint="$t('admin.iec61131.tagNameHint')"
                          class="admin-mono"
                          density="compact"
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col cols="12"
                        ><v-text-field
                          v-model="entry.description"
                          :label="$t('admin.iec61131.description')"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col
                        cols="12"
                        sm="4"
                        v-for="g in ['group1', 'group2', 'group3']"
                        :key="g"
                        ><v-text-field
                          v-model="entry[g]"
                          :label="$t('admin.iec61131.' + g)"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col cols="6" sm="3"
                        ><v-text-field
                          v-model="entry.unit"
                          :label="$t('admin.iec61131.unit')"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col cols="6" sm="3"
                        ><v-text-field
                          v-model="entry.priority"
                          :label="$t('admin.iec61131.priority')"
                          type="number"
                          min="0"
                          max="9"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col cols="12" sm="6"
                        ><v-select
                          v-model="entry.historize"
                          :items="historizeItems"
                          :label="$t('admin.iec61131.historize')"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-select
                      ></v-col>
                      <v-col cols="12" sm="6"
                        ><v-text-field
                          v-model="entry.stateTextTrue"
                          :label="$t('admin.iec61131.stateTextTrue')"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col cols="12" sm="6"
                        ><v-text-field
                          v-model="entry.stateTextFalse"
                          :label="$t('admin.iec61131.stateTextFalse')"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col cols="12" class="text-title-small mt-2">{{
                        $t('admin.iec61131.alarm')
                      }}</v-col>
                      <v-col cols="12" sm="4"
                        ><v-select
                          v-model="entry.alarm.state"
                          :items="alarmStateItems"
                          :label="$t('admin.iec61131.alarmState')"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-select
                      ></v-col>
                      <v-col cols="12" sm="4"
                        ><v-text-field
                          v-model="entry.alarm.text"
                          :label="$t('admin.iec61131.alarmText')"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col cols="12" sm="4"
                        ><v-text-field
                          v-model="entry.alarm.normalText"
                          :label="$t('admin.iec61131.normalText')"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col cols="4" sm="2" v-for="k in alarmLimits" :key="k"
                        ><v-text-field
                          v-model="entry.alarm[k]"
                          :label="k"
                          type="number"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col cols="8" sm="4"
                        ><v-text-field
                          v-model="entry.alarm.hysteresis"
                          :label="$t('admin.iec61131.hysteresis')"
                          type="number"
                          min="0"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col
                        cols="12"
                        class="text-body-small text-medium-emphasis"
                        >{{ $t('admin.iec61131.alarmHint') }}</v-col
                      >
                    </v-row>
                    <v-row dense v-else>
                      <v-col cols="12" sm="6"
                        ><v-text-field
                          v-model="entry.name"
                          :label="$t('admin.iec61131.methodName')"
                          :hint="$t('admin.iec61131.methodNameHint')"
                          class="admin-mono"
                          density="compact"
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col cols="12" sm="6"
                        ><v-text-field
                          v-model="entry.timeoutMs"
                          :label="$t('admin.iec61131.timeoutMs')"
                          type="number"
                          min="100"
                          density="compact"
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col cols="12"
                        ><v-text-field
                          v-model="entry.description"
                          :label="$t('admin.iec61131.description')"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col cols="12" sm="6"
                        ><v-text-field
                          v-model="entry.execute"
                          :label="$t('admin.iec61131.execute')"
                          class="admin-mono"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col cols="12" sm="6"
                        ><v-text-field
                          v-model="entry.argsText"
                          :label="$t('admin.iec61131.args')"
                          :hint="$t('admin.iec61131.argsHint')"
                          class="admin-mono"
                          density="compact"
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col
                        cols="6"
                        sm="3"
                        v-for="k in ['done', 'busy', 'error', 'errorId']"
                        :key="k"
                        ><v-text-field
                          v-model="entry[k]"
                          :label="$t('admin.iec61131.' + k)"
                          class="admin-mono"
                          density="compact"
                          hide-details
                          @update:model-value="markDirty"
                        ></v-text-field
                      ></v-col>
                      <v-col
                        cols="12"
                        class="text-body-small text-medium-emphasis"
                        >{{ $t('admin.iec61131.methodHint') }}</v-col
                      >
                    </v-row>
                  </v-card-text>
                  <v-card-actions>
                    <v-spacer></v-spacer>
                    <v-btn variant="text" @click="entryDialog = false">{{
                      $t('common.close')
                    }}</v-btn>
                  </v-card-actions>
                </v-card>
              </v-dialog>

              <!-- diagnostics and variables of the last check -->
              <v-window-item value="check">
                <div v-if="!checkResult" class="text-body-medium">{{
                  $t('admin.iec61131.notChecked')
                }}</div>
                <template v-else>
                  <v-alert
                    :type="checkResult.ok ? 'success' : 'error'"
                    variant="tonal"
                    density="compact"
                    class="mb-2"
                  >
                    {{
                      checkResult.ok ?
                        $t('admin.iec61131.checkOk', {
                          n: checkResult.variables.length,
                        })
                      : $t('admin.iec61131.checkErrors')
                    }}
                  </v-alert>
                  <v-list
                    density="compact"
                    v-if="checkResult.diagnostics.length"
                  >
                    <v-list-item
                      v-for="(d, i) in checkResult.diagnostics"
                      :key="i"
                      :prepend-icon="
                        d.severity === 'error' ?
                          'mdi-alert-circle'
                        : 'mdi-alert'
                      "
                      :base-color="d.severity === 'error' ? 'error' : 'warning'"
                      @click="gotoDiagnostic(d)"
                    >
                      <v-list-item-title class="admin-mono">
                        {{ d.source || '' }}{{ d.line ? ':' + d.line : '' }}
                        {{ d.message }}
                      </v-list-item-title>
                    </v-list-item>
                  </v-list>
                  <div class="admin-dialog-section">{{
                    $t('admin.iec61131.variables')
                  }}</div>
                  <v-table density="compact" class="admin-table">
                    <thead>
                      <tr>
                        <th>{{ $t('admin.iec61131.variable') }}</th>
                        <th>{{ $t('admin.iec61131.type') }}</th>
                        <th>{{ $t('admin.iec61131.tasks') }}</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr v-for="v in checkResult.variables" :key="v.name">
                        <td class="admin-mono">{{ v.name }}</td>
                        <td class="admin-mono">{{ v.type }}</td>
                        <td>{{ (v.tasks || []).join(', ') }}</td>
                      </tr>
                    </tbody>
                  </v-table>
                </template>
              </v-window-item>

              <!-- deploy status per connection and node -->
              <v-window-item value="status" v-if="!isNew">
                <v-table density="compact" class="admin-table">
                  <thead>
                    <tr>
                      <th>{{ $t('admin.iec61131.connection') }}</th>
                      <th>{{ $t('admin.iec61131.node') }}</th>
                      <th>{{ $t('admin.iec61131.versionCol') }}</th>
                      <th>{{ $t('admin.iec61131.result') }}</th>
                      <th>{{ $t('admin.iec61131.at') }}</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="(s, k) in selected.deployStatus || {}" :key="k">
                      <td>{{ connectionName(s.connection) }}</td>
                      <td>{{ s.node }}</td>
                      <td>{{ s.version }}</td>
                      <td>
                        <v-chip
                          size="small"
                          :color="s.ok ? 'success' : 'error'"
                          variant="tonal"
                          >{{
                            s.ok ? 'OK' : $t('admin.iec61131.failed')
                          }}</v-chip
                        >
                        <div
                          v-for="(d, i) in s.diagnostics || []"
                          :key="i"
                          class="admin-mono text-body-small"
                          >{{ d.source }}{{ d.line ? ':' + d.line : '' }}
                          {{ d.message }}</div
                        >
                      </td>
                      <td>{{ fmtDate(s.at) }}</td>
                    </tr>
                  </tbody>
                </v-table>
                <div class="admin-dialog-section">{{
                  $t('admin.iec61131.connections')
                }}</div>
                <v-table density="compact" class="admin-table">
                  <tbody>
                    <tr
                      v-for="c in connectionsOfSelected"
                      :key="c.protocolConnectionNumber"
                    >
                      <td>{{ c.protocolConnectionNumber }} {{ c.name }}</td>
                      <td>{{ c.runMode || 'run' }}</td>
                      <td>
                        <v-chip
                          size="small"
                          variant="tonal"
                          :color="c.stats?.isConnected ? 'success' : 'error'"
                        >
                          {{
                            c.stats?.isConnected ?
                              $t('admin.iec61131.running')
                            : $t('admin.iec61131.notRunning')
                          }}
                        </v-chip>
                      </td>
                      <td class="admin-mono text-body-small">{{
                        c.stats?.lastError || ''
                      }}</td>
                    </tr>
                    <tr v-if="connectionsOfSelected.length === 0">
                      <td>{{ $t('admin.iec61131.noConnections') }}</td>
                    </tr>
                  </tbody>
                </v-table>
              </v-window-item>
            </v-window>
          </v-defaults-provider>
        </v-card>
      </v-col>
    </v-row>

    <!-- deploy -->
    <v-dialog v-model="deployDialog" max-width="560">
      <v-card
        :title="
          $t('admin.iec61131.deployTitle', {
            name: selected?.name,
            v: selected?.version,
          })
        "
      >
        <v-card-text>
          <div v-if="changes.length === 0" class="mb-2">{{
            $t('admin.iec61131.noChanges')
          }}</div>
          <v-list density="compact" v-else class="mb-2">
            <v-list-item
              v-for="c in changes"
              :key="c.text"
              :prepend-icon="c.icon"
            >
              <v-list-item-title class="admin-mono">{{
                c.text
              }}</v-list-item-title>
            </v-list-item>
          </v-list>
          <v-text-field
            v-model="deployComment"
            :label="$t('admin.iec61131.comment')"
            density="compact"
            hide-details="auto"
          ></v-text-field>
          <div class="text-body-small text-medium-emphasis mt-2">{{
            $t('admin.iec61131.deployHint')
          }}</div>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="deployDialog = false">{{
            $t('common.cancel')
          }}</v-btn>
          <v-btn
            color="primary"
            :loading="busy === 'deploy'"
            @click="deployProject"
            >{{ $t('admin.iec61131.deploy') }}</v-btn
          >
        </v-card-actions>
      </v-card>
    </v-dialog>

    <!-- history and rollback -->
    <v-dialog v-model="historyDialog" max-width="720">
      <v-card :title="$t('admin.iec61131.history')">
        <v-card-text>
          <v-table density="compact" class="admin-table">
            <thead>
              <tr>
                <th>{{ $t('admin.iec61131.versionCol') }}</th>
                <th>{{ $t('admin.iec61131.at') }}</th>
                <th>{{ $t('admin.iec61131.by') }}</th>
                <th>{{ $t('admin.iec61131.comment') }}</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(h, i) in history" :key="i">
                <td>{{ h.version }}</td>
                <td>{{ fmtDate(h.deployedAt) }}</td>
                <td>{{ h.deployedBy }}</td>
                <td>{{ h.comment }}</td>
                <td>
                  <v-btn
                    v-if="canDeploy"
                    size="small"
                    variant="text"
                    prepend-icon="mdi-backup-restore"
                    :loading="busy === 'rollback' + i"
                    @click="rollback(h, i)"
                  >
                    {{ $t('admin.iec61131.rollback') }}
                  </v-btn>
                </td>
              </tr>
            </tbody>
          </v-table>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="historyDialog = false">{{
            $t('common.close')
          }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <!-- delete -->
    <v-dialog v-model="deleteDialog" max-width="480">
      <v-card :title="$t('admin.iec61131.delete')">
        <v-card-text>
          {{ $t('admin.iec61131.deleteConfirm', { name: selected?.name }) }}
          <v-checkbox
            v-model="deleteHistory"
            :label="$t('admin.iec61131.deleteHistory')"
            hide-details
            density="compact"
          ></v-checkbox>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn variant="text" @click="deleteDialog = false">{{
            $t('common.cancel')
          }}</v-btn>
          <v-btn
            color="error"
            :loading="busy === 'delete'"
            @click="deleteProject"
            >{{ $t('admin.iec61131.delete') }}</v-btn
          >
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-snackbar v-model="snack" :color="snackColor" timeout="6000">{{
      snackText
    }}</v-snackbar>
  </div>
</template>

<script setup>
  import { ref, computed, nextTick, onMounted } from 'vue'
  import { useI18n } from 'vue-i18n'

  // PLC Programs: IEC61131 soft-PLC projects (src/iec61131-go) through the
  // auth/iec61131/* routes of server_realtime_auth. Saving keeps a project with
  // errors; deploying needs a role with iec61131Deploy and a project that compiles.
  const { t } = useI18n()
  const API = '/Invoke/auth/iec61131/'

  const projects = ref([])
  const fileConnections = ref([])
  // what this user may do, answered by listProjects (the routes enforce it)
  const canEdit = ref(false)
  const canDeploy = ref(false)
  const readonlyDefaults = computed(() =>
    canEdit.value ?
      {}
    : {
        VTextField: { readonly: true },
        VSelect: { readonly: true },
        VCheckboxBtn: { readonly: true },
      }
  )
  const loadingList = ref(false)
  const selected = ref(null)
  const isNew = ref(false)
  const dirty = ref(false)
  const section = ref('sources')
  const sourceIndex = ref(0)
  const checkResult = ref(null)
  const busy = ref('')
  const deployDialog = ref(false)
  const deployComment = ref('')
  const historyDialog = ref(false)
  const history = ref([])
  const deleteDialog = ref(false)
  const deleteHistory = ref(false)
  const snack = ref(false)
  const snackText = ref('')
  const snackColor = ref('info')
  const editorRef = ref(null)
  const gutterRef = ref(null)
  // the tags or methods entry open in the entry dialog
  const entryDialog = ref(false)
  const entryKind = ref('tags')
  const entryIndex = ref(0)
  const entry = computed(
    () => selected.value?.[entryKind.value]?.[entryIndex.value] || null
  )

  const languageItems = ['ST', 'LD', 'FBD', 'SFC', 'LIB']
  const fieldItems = [
    'value',
    'valueString',
    'valueJson',
    'invalid',
    'transient',
    'alarmed',
  ]

  const alarmLimits = ['hi', 'hihi', 'hihihi', 'lo', 'lolo', 'lololo']
  const alarmStateItems = computed(() =>
    ['', 'on', 'off', 'change', 'rising', 'none'].map((v) => ({
      value: v,
      title: t('admin.iec61131.alarmStates.' + (v || 'unset')),
    }))
  )
  const historizeItems = computed(() => [
    { value: '', title: t('admin.iec61131.historizeDefault') },
    { value: 'yes', title: t('admin.iec61131.historizeYes') },
    { value: 'no', title: t('admin.iec61131.historizeNo') },
  ])

  // one-line description of a tags entry's alarm
  function alarmSummary(a) {
    if (!a) return ''
    const lim = alarmLimits
      .filter((k) => String(a[k] ?? '').trim() !== '')
      .map((k) => k + ' ' + a[k])
    if (lim.length) return lim.join(', ')
    return a.state ? t('admin.iec61131.alarmStates.' + a.state) : ''
  }

  const notify = (text, color = 'info') => {
    snackText.value = text
    snackColor.value = color
    snack.value = true
  }

  async function post(route, body) {
    const res = await fetch(API + route, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body || {}),
    })
    let json
    try {
      json = await res.json()
    } catch (e) {
      throw new Error(res.statusText || 'HTTP ' + res.status, { cause: e })
    }
    return json
  }

  const fmtDate = (d) => (d ? new Date(d).toLocaleString() : '')

  function statusOf(p) {
    const st = Object.values(p.deployStatus || {})
    if (st.length === 0) return ''
    return (
        st.every(
          (s) => s.ok && (!p.deployed || s.version === p.deployed.version)
        )
      ) ?
        'ok'
      : 'fail'
  }

  const connectionsOfSelected = computed(() => {
    const p = projects.value.find((x) => x.name === selected.value?.name)
    return p ? p.connections || [] : []
  })
  const connectionName = (n) => {
    const c = connectionsOfSelected.value.find(
      (x) => x.protocolConnectionNumber === n
    )
    return c ? n + ' ' + c.name : n
  }

  async function fetchProjects() {
    loadingList.value = true
    try {
      const r = await post('listProjects')
      if (r.error) throw new Error(r.error)
      projects.value = r.projects || []
      fileConnections.value = r.fileConnections || []
      canEdit.value = r.canEdit === true
      canDeploy.value = r.canDeploy === true
    } catch (e) {
      notify(String(e.message || e), 'error')
    } finally {
      loadingList.value = false
    }
  }

  // the editable form of a stored project
  function toForm(p) {
    const f = JSON.parse(JSON.stringify(p))
    f.mainTask = f.mainTask || { program: '', scanMs: 100 }
    for (const k of [
      'tasks',
      'sources',
      'inputs',
      'state',
      'commandOutputs',
      'tags',
      'methods',
    ])
      f[k] = f[k] || []
    const text = (v) => (v === undefined || v === null ? '' : String(v))
    f.tags = f.tags.map(tagForm)
    for (const m of f.methods) {
      m.argsText = (m.args || []).join(', ')
      delete m.args
      m.timeoutMs = text(m.timeoutMs)
      for (const k of ['description', 'done', 'busy', 'error', 'errorId'])
        m[k] = m[k] || ''
    }
    for (const s of f.state)
      s.initText = s.init === undefined || s.init === null ? '' : String(s.init)
    for (const c of f.commandOutputs)
      c.value = c.value === undefined || c.value === null ? '' : String(c.value)
    for (const i of f.inputs) i.field = i.field || 'value'
    return f
  }

  // the editable form of a tags entry: every field present, numbers as text
  function tagForm(e) {
    const text = (v) => (v === undefined || v === null ? '' : String(v))
    const a = e.alarm || {}
    const f = { variable: e.variable || '' }
    for (const k of [
      'tag',
      'description',
      'group1',
      'group2',
      'group3',
      'unit',
      'stateTextTrue',
      'stateTextFalse',
    ])
      f[k] = e[k] || ''
    f.priority = text(e.priority)
    f.historize =
      e.historize === true ? 'yes'
      : e.historize === false ? 'no'
      : ''
    f.alarm = {
      state: a.state || '',
      text: a.text || '',
      normalText: a.normalText || '',
    }
    for (const k of [...alarmLimits, 'hysteresis']) f.alarm[k] = text(a[k])
    return f
  }

  // a tags entry as stored: only the fields that are set
  function tagFromForm(f) {
    const o = { variable: f.variable.trim() }
    for (const k of [
      'tag',
      'description',
      'group1',
      'group2',
      'group3',
      'unit',
      'stateTextTrue',
      'stateTextFalse',
    ]) {
      const v = String(f[k] ?? '').trim()
      if (v) o[k] = v
    }
    const isSet = (v) => String(v ?? '').trim() !== ''
    if (isSet(f.priority)) o.priority = Number(f.priority)
    if (f.historize === 'yes') o.historize = true
    if (f.historize === 'no') o.historize = false
    const al = {}
    if (f.alarm.state) al.state = f.alarm.state
    if (f.alarm.text) al.text = f.alarm.text
    if (f.alarm.normalText) al.normalText = f.alarm.normalText
    for (const k of [...alarmLimits, 'hysteresis'])
      if (isSet(f.alarm[k])) al[k] = Number(f.alarm[k])
    if (Object.keys(al).length) o.alarm = al
    return o
  }

  // a methods entry as stored
  function methodFromForm(m) {
    const o = { name: m.name.trim(), execute: m.execute.trim() }
    if (m.description.trim()) o.description = m.description.trim()
    const args = m.argsText
      .split(/[\s,]+/)
      .map((a) => a.trim())
      .filter((a) => a)
    if (args.length) o.args = args
    for (const k of ['done', 'busy', 'error', 'errorId'])
      if (m[k].trim()) o[k] = m[k].trim()
    if (String(m.timeoutMs ?? '').trim() !== '')
      o.timeoutMs = Number(m.timeoutMs)
    return o
  }

  // the project sent to the server
  function fromForm(f) {
    const parseInit = (s) => {
      const x = String(s ?? '').trim()
      if (x === '') return undefined
      if (/^(true|false)$/i.test(x)) return x.toLowerCase() === 'true'
      const n = Number(x)
      return Number.isFinite(n) ? n : x
    }
    return {
      name: f.name,
      description: f.description || '',
      mainTask: { ...f.mainTask },
      tasks: f.tasks.map((t) => ({ ...t })),
      sources: f.sources.map((s) => ({
        name: s.name,
        language: s.language,
        text: s.text,
      })),
      inputs: f.inputs.map((i) => ({ ...i })),
      state: f.state.map((s) => {
        const o = {
          variable: s.variable,
          retain: !!s.retain,
          operatorWritable: !!s.operatorWritable,
        }
        const v = parseInit(s.initText)
        if (v !== undefined) o.init = v
        return o
      }),
      commandOutputs: f.commandOutputs.map((c) => {
        const o = {
          variable: c.variable,
          commandTag: c.commandTag,
          mode: c.mode,
          minIntervalMs: Number(c.minIntervalMs) || 0,
        }
        if (String(c.value ?? '').trim() !== '') o.value = Number(c.value)
        return o
      }),
      tags: f.tags.map(tagFromForm),
      methods: f.methods.map(methodFromForm),
    }
  }

  function confirmDiscard() {
    return !dirty.value || window.confirm(t('admin.iec61131.discardChanges'))
  }

  async function openProject(name) {
    if (!confirmDiscard()) return
    try {
      const r = await post('getProject', { name })
      if (r.error) throw new Error(r.error)
      selected.value = toForm(r.project)
      isNew.value = false
      dirty.value = false
      checkResult.value = null
      sourceIndex.value = 0
      section.value = 'sources'
    } catch (e) {
      notify(String(e.message || e), 'error')
    }
  }

  function newProject() {
    if (!confirmDiscard()) return
    selected.value = toForm({
      name: '',
      description: '',
      mainTask: { program: 'main.st', scanMs: 100 },
      sources: [
        {
          name: 'main.st',
          language: 'ST',
          text: 'PROGRAM Main\nVAR_EXTERNAL\n    Counter : DINT;\nEND_VAR\n    Counter := Counter + 1;\nEND_PROGRAM\n',
        },
      ],
    })
    isNew.value = true
    dirty.value = true
    checkResult.value = null
    sourceIndex.value = 0
    section.value = 'sources'
  }

  const markDirty = () => (dirty.value = true)

  const currentSource = computed(
    () => selected.value?.sources?.[sourceIndex.value] || null
  )
  const langOf = (s) => s.language || ''
  const programItems = computed(() =>
    (selected.value?.sources || [])
      .filter((s) => s.language !== 'LIB')
      .map((s) => s.name)
  )
  const gutter = computed(() => {
    const n = (currentSource.value?.text || '').split('\n').length
    return Array.from({ length: n }, (_, i) => i + 1).join('\n')
  })
  const syncGutter = (e) => {
    if (gutterRef.value) gutterRef.value.scrollTop = e.target.scrollTop
  }
  function insertTab(e) {
    e.preventDefault()
    const el = e.target
    const s = el.selectionStart
    const src = currentSource.value
    src.text = src.text.slice(0, s) + '    ' + src.text.slice(el.selectionEnd)
    markDirty()
    nextTick(() => el.setSelectionRange(s + 4, s + 4))
  }

  function addSource() {
    const base = 'source'
    let i = selected.value.sources.length + 1
    while (selected.value.sources.some((s) => s.name === base + i + '.st')) i++
    selected.value.sources.push({
      name: base + i + '.st',
      language: 'LIB',
      text: '',
    })
    sourceIndex.value = selected.value.sources.length - 1
    markDirty()
  }
  function removeSource() {
    if (
      !window.confirm(
        t('admin.iec61131.removeSourceConfirm', {
          name: currentSource.value.name,
        })
      )
    )
      return
    selected.value.sources.splice(sourceIndex.value, 1)
    sourceIndex.value = 0
    markDirty()
  }
  function addRow(list, row) {
    selected.value[list].push(row)
    markDirty()
  }
  function removeRow(list, i) {
    selected.value[list].splice(i, 1)
    markDirty()
  }
  function openEntry(kind, i) {
    entryKind.value = kind
    entryIndex.value = i
    entryDialog.value = true
  }
  function addEntry(kind) {
    if (kind === 'tags') addRow('tags', tagForm({}))
    else
      addRow('methods', {
        name: '',
        description: '',
        execute: '',
        argsText: '',
        done: '',
        busy: '',
        error: '',
        errorId: '',
        timeoutMs: '',
      })
    openEntry(kind, selected.value[kind].length - 1)
  }

  // a diagnostic with a source and line selects that line in the editor
  function gotoDiagnostic(d) {
    const i = selected.value.sources.findIndex((s) => s.name === d.source)
    if (i < 0) return
    sourceIndex.value = i
    section.value = 'sources'
    nextTick(() => {
      const el = editorRef.value
      if (!el || !d.line) return
      const lines = selected.value.sources[i].text.split('\n')
      let start = 0
      for (let k = 0; k < d.line - 1 && k < lines.length; k++)
        start += lines[k].length + 1
      const end = start + (lines[d.line - 1] || '').length
      el.focus()
      el.setSelectionRange(start, end)
      el.scrollTop = Math.max(0, (d.line - 5) * 19)
    })
  }

  async function checkProject() {
    busy.value = 'check'
    try {
      const r = await post('checkProject', {
        project: fromForm(selected.value),
      })
      if (r.error) throw new Error(r.error)
      checkResult.value = r.result
      section.value = 'check'
    } catch (e) {
      notify(String(e.message || e), 'error')
    } finally {
      busy.value = ''
    }
  }

  async function saveProject() {
    busy.value = 'save'
    try {
      const r = await post('saveProject', {
        project: fromForm(selected.value),
        create: isNew.value,
      })
      if (r.error) throw new Error(r.error)
      checkResult.value = r.result
      const name = selected.value.name
      dirty.value = false
      await fetchProjects()
      await openProject(name)
      checkResult.value = r.result
      if (r.result && !r.result.ok) {
        section.value = 'check'
        notify(t('admin.iec61131.savedWithErrors', { v: r.version }), 'warning')
      } else notify(t('admin.iec61131.saved', { v: r.version }), 'success')
    } catch (e) {
      notify(String(e.message || e), 'error')
    } finally {
      busy.value = ''
    }
  }

  // what the deploy changes, compared with the deployed copy
  const changes = computed(() => {
    const p = selected.value
    if (!p) return []
    const d = p.deployed
    if (!d)
      return [{ icon: 'mdi-new-box', text: t('admin.iec61131.firstDeploy') }]
    const out = []
    const old = new Map((d.sources || []).map((s) => [s.name, s.text]))
    for (const s of p.sources) {
      if (!old.has(s.name)) out.push({ icon: 'mdi-file-plus', text: s.name })
      else if (old.get(s.name) !== s.text)
        out.push({ icon: 'mdi-file-edit', text: s.name })
      old.delete(s.name)
    }
    for (const n of old.keys()) out.push({ icon: 'mdi-file-remove', text: n })
    for (const k of [
      'mainTask',
      'tasks',
      'inputs',
      'state',
      'commandOutputs',
      'tags',
      'methods',
    ]) {
      const a = JSON.stringify(
        k === 'mainTask' ? fromForm(p)[k] : fromForm(p)[k] || []
      )
      const b = JSON.stringify(
        k === 'mainTask' ? fromForm(toForm(d))[k] : fromForm(toForm(d))[k] || []
      )
      if (a !== b)
        out.push({
          icon: 'mdi-pencil',
          text: t('admin.iec61131.changed', { what: k }),
        })
    }
    return out
  })

  function openDeploy() {
    deployComment.value = ''
    deployDialog.value = true
  }

  async function deployProject() {
    busy.value = 'deploy'
    try {
      const r = await post('deployProject', {
        name: selected.value.name,
        comment: deployComment.value,
        // only the saved version shown here
        version: selected.value.version,
      })
      if (r.result) checkResult.value = r.result
      if (r.error) throw new Error(r.error)
      deployDialog.value = false
      notify(t('admin.iec61131.deployed', { v: r.deployed.version }), 'success')
      const name = selected.value.name
      await fetchProjects()
      await openProject(name)
    } catch (e) {
      notify(String(e.message || e), 'error')
    } finally {
      busy.value = ''
    }
  }

  async function openHistory() {
    try {
      const r = await post('listHistory', { name: selected.value.name })
      if (r.error) throw new Error(r.error)
      history.value = r.history || []
      historyDialog.value = true
    } catch (e) {
      notify(String(e.message || e), 'error')
    }
  }

  async function rollback(h, i) {
    if (!window.confirm(t('admin.iec61131.rollbackConfirm', { v: h.version })))
      return
    busy.value = 'rollback' + i
    try {
      const r = await post('rollbackProject', {
        name: selected.value.name,
        version: h.version,
      })
      if (r.error) throw new Error(r.error)
      historyDialog.value = false
      notify(t('admin.iec61131.deployed', { v: r.deployed.version }), 'success')
      const name = selected.value.name
      await fetchProjects()
      dirty.value = false
      await openProject(name)
    } catch (e) {
      notify(String(e.message || e), 'error')
    } finally {
      busy.value = ''
    }
  }

  async function deleteProject() {
    busy.value = 'delete'
    try {
      const r = await post('deleteProject', {
        name: selected.value.name,
        history: deleteHistory.value,
      })
      if (r.error) throw new Error(r.error)
      deleteDialog.value = false
      selected.value = null
      dirty.value = false
      await fetchProjects()
    } catch (e) {
      notify(String(e.message || e), 'error')
    } finally {
      busy.value = ''
    }
  }

  onMounted(fetchProjects)
  defineExpose({ fetchProjects })
</script>

<style scoped>
  .plc-editor {
    display: flex;
    border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
    border-radius: 6px;
    overflow: hidden;
    height: 460px;
  }
  .plc-gutter {
    margin: 0;
    padding: 8px 6px;
    min-width: 44px;
    text-align: right;
    overflow: hidden;
    user-select: none;
    opacity: 0.5;
    font-family:
      ui-monospace, 'Cascadia Mono', Consolas, 'DejaVu Sans Mono', monospace;
    font-size: 0.8rem;
    line-height: 19px;
    background: rgba(var(--v-theme-on-surface), 0.04);
  }
  .plc-text {
    flex: 1 1 auto;
    padding: 8px;
    border: none;
    outline: none;
    resize: none;
    line-height: 19px;
    white-space: pre;
    overflow: auto;
    color: inherit;
    background: transparent;
    tab-size: 4;
  }
</style>
