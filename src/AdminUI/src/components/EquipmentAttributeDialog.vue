<template>
  <v-dialog v-model="open" max-width="640" scrollable>
    <v-card v-if="form">
      <v-card-title>{{ $t('equipment.attribute') }}</v-card-title>
      <v-card-text>
        <v-btn-toggle v-model="derived" mandatory density="compact" variant="outlined" class="mb-4">
          <v-btn :value="false" prepend-icon="mdi-tag-outline">{{ $t('equipment.bound') }}</v-btn>
          <v-btn :value="true" prepend-icon="mdi-function-variant">{{ $t('equipment.derived') }}</v-btn>
        </v-btn-toggle>
        <v-row density="compact">
          <v-col cols="12" sm="8">
            <v-text-field
              v-model.trim="form.name"
              :label="$t('equipment.name')"
              :error-messages="problem ? $t('equipment.nameProblems.' + problem) : ''"
              autofocus
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="4">
            <v-text-field v-model.trim="form.unit" :label="$t('equipment.unit')"></v-text-field>
          </v-col>
          <v-col cols="12">
            <v-text-field v-model="form.description" :label="$t('equipment.description')"></v-text-field>
          </v-col>
          <v-col v-if="derived" cols="12">
            <v-textarea
              v-model="form.expression"
              :label="$t('equipment.expression')"
              :hint="$t('equipment.expressionHint')"
              persistent-hint
              rows="2"
              auto-grow
              class="mono"
              spellcheck="false"
            ></v-textarea>
            <div class="d-flex flex-wrap ga-1 mt-3">
              <v-chip v-for="n in names" :key="n" size="small" class="mono" @click="insert(n)">{{ n }}</v-chip>
            </div>
            <v-checkbox v-model="form.residual" density="compact" hide-details :label="$t('equipment.residualHint')"></v-checkbox>
          </v-col>
          <template v-else>
            <v-col cols="12" sm="4">
              <v-text-field v-model="form.scale" type="number" step="any" :label="$t('equipment.scale')" placeholder="1" persistent-placeholder></v-text-field>
            </v-col>
            <v-col cols="12" sm="4">
              <v-text-field v-model="form.offset" type="number" step="any" :label="$t('equipment.offset')" placeholder="0" persistent-placeholder></v-text-field>
            </v-col>
            <v-col cols="12" sm="4">
              <v-text-field
                v-model="form.maxAgeSeconds"
                type="number"
                min="1"
                :label="$t('equipment.maxAge')"
                :placeholder="String(model.maxAgeSeconds || DEFAULT_MAX_AGE)"
                persistent-placeholder
              ></v-text-field>
            </v-col>
            <v-col cols="12">
              <v-checkbox v-model="form.required" density="compact" hide-details :label="$t('equipment.requiredHint')"></v-checkbox>
              <v-checkbox v-model="form.state" density="compact" hide-details :label="$t('equipment.stateHint')"></v-checkbox>
            </v-col>
          </template>
          <template v-if="model.uns?.enabled">
            <v-col cols="12">
              <v-checkbox v-model="form.publish" density="compact" hide-details :label="$t('equipment.uns.publish')"></v-checkbox>
            </v-col>
            <template v-if="form.publish">
              <v-col cols="12" sm="6">
                <v-select
                  v-model="form.category"
                  :items="UNS_CATEGORIES"
                  :label="$t('equipment.uns.category')"
                  :placeholder="!derived && form.state ? 'state' : 'telemetry'"
                  persistent-placeholder
                  clearable
                ></v-select>
              </v-col>
              <v-col cols="12" sm="6">
                <v-text-field
                  v-model="form.deadband"
                  type="number"
                  min="0"
                  step="any"
                  :label="$t('equipment.uns.deadband')"
                  placeholder="0"
                  persistent-placeholder
                ></v-text-field>
              </v-col>
            </template>
          </template>
        </v-row>
      </v-card-text>
      <v-card-actions>
        <v-spacer></v-spacer>
        <v-btn variant="text" @click="open = false">{{ $t('common.cancel') }}</v-btn>
        <v-btn color="primary" variant="tonal" :disabled="!!problem || (derived && !form.expression.trim())" @click="apply">
          {{ $t('common.ok') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup>
  // One attribute of an equipment model: bound to a tag of each instance, or
  // derived by an expression over what is declared before it.
  import { computed, ref, watch } from 'vue'
  import { compact, DEFAULT_MAX_AGE, isBound, nameProblem, UNS_CATEGORIES } from '../lib/equipmentModel'

  const props = defineProps({
    model: { type: Object, required: true },
    index: { type: Number, default: -1 }, // -1: a new attribute
  })
  const emit = defineEmits(['apply'])
  const open = defineModel('open', { type: Boolean })
  const form = ref(null)
  const derived = ref(false)

  const original = computed(() => props.model.attributes[props.index])
  watch(open, (v) => {
    if (!v) return
    const a = original.value || {}
    derived.value = !isBound(a)
    form.value = {
      name: '', unit: '', description: '', expression: '', scale: '', offset: '', maxAgeSeconds: '',
      category: null, deadband: '',
      ...a,
      publish: a.publish !== false,
      required: a.required !== false,
      state: a.state === true,
      residual: a.residual === true,
    }
  }, { immediate: true })

  const problem = computed(() => nameProblem(props.model, form.value.name, original.value))
  // what an expression may use: numeric properties and the attributes before it
  const names = computed(() => [
    ...props.model.properties.filter((p) => p.type === 'number'),
    ...props.model.attributes.filter((a, i) =>
      a !== original.value && (isBound(a) || props.index < 0 || i < props.index)),
  ].map((x) => x.name))
  const insert = (n) => (form.value.expression = (form.value.expression.trimEnd() + ' ' + n).trimStart())

  function apply() {
    const { expression, scale, offset, maxAgeSeconds, required, state, residual, ...common } = form.value
    const number = (v) => (v === '' || v === null ? undefined : Number(v))
    common.deadband = number(common.deadband)
    common.publish = common.publish ? undefined : false
    emit('apply', compact(derived.value
      ? { ...common, expression: expression.trim(), residual: residual || undefined }
      : {
          ...common,
          scale: number(scale),
          offset: number(offset),
          maxAgeSeconds: number(maxAgeSeconds),
          required: required ? undefined : false,
          state: state || undefined,
        }))
    open.value = false
  }
</script>

<style scoped>
  .mono,
  .mono :deep(textarea) {
    font-family: ui-monospace, 'Cascadia Mono', Consolas, 'DejaVu Sans Mono', monospace;
    font-size: 0.85rem;
  }
</style>
