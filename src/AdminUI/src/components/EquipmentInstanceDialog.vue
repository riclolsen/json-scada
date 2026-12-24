<template>
  <v-dialog v-model="open" max-width="820" scrollable>
    <v-card v-if="form">
      <v-card-title>{{ $t('equipment.instance') }}</v-card-title>
      <v-card-text>
        <v-row density="compact">
          <v-col cols="12" sm="6">
            <v-text-field
              v-model.trim="form.assetId"
              :label="$t('equipment.assetId')"
              :error-messages="duplicate ? $t('equipment.nameProblems.duplicate') : ''"
              autofocus
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6">
            <v-text-field v-model.trim="form.parent" :label="$t('equipment.parent')"></v-text-field>
          </v-col>
          <v-col cols="12">
            <v-text-field v-model="form.description" :label="$t('equipment.description')"></v-text-field>
          </v-col>
          <template v-if="model.uns?.enabled">
            <v-col cols="12" sm="8">
              <v-text-field
                v-model.trim="form.unsPath"
                :label="$t('equipment.uns.path')"
                :hint="$t('equipment.uns.pathHint')"
                persistent-hint
                placeholder="site/area/line"
              ></v-text-field>
            </v-col>
            <v-col cols="12" sm="4">
              <v-text-field
                v-model.trim="form.unsName"
                :label="$t('equipment.uns.name')"
                :hint="$t('equipment.uns.nameHint')"
                persistent-hint
              ></v-text-field>
            </v-col>
          </template>
        </v-row>

        <template v-if="model.properties.length">
          <div class="section">{{ $t('equipment.properties') }}</div>
          <v-row density="compact">
            <v-col v-for="p in model.properties" :key="p.name" cols="12" sm="6" md="4">
              <v-select
                v-if="p.type === 'boolean'"
                v-model="form.properties[p.name]"
                :items="booleans"
                :label="p.name"
                clearable
              ></v-select>
              <v-text-field
                v-else
                v-model="form.properties[p.name]"
                :type="p.type === 'number' ? 'number' : 'text'"
                step="any"
                :label="p.name"
              ></v-text-field>
            </v-col>
          </v-row>
        </template>

        <div class="section">{{ $t('equipment.bindings') }}</div>
        <div v-if="!bound.length" class="text-body-small">{{ $t('equipment.noBound') }}</div>
        <div v-for="a in bound" :key="a.name" class="mb-3">
          <equipment-tag-picker
            v-model="form.bindings[a.name]"
            :label="a.name + (a.unit ? ' [' + a.unit + ']' : '') + (a.required === false ? '' : ' *')"
          />
        </div>
      </v-card-text>
      <v-card-actions>
        <v-spacer></v-spacer>
        <v-btn variant="text" @click="open = false">{{ $t('common.cancel') }}</v-btn>
        <v-btn color="primary" variant="tonal" :disabled="!form.assetId || duplicate" @click="apply">{{ $t('common.ok') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup>
  // One instance (asset) of an equipment model: its property values and the
  // tag bound to each attribute.
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { clone, compact, isBound, propertyValue } from '../lib/equipmentModel'
  import EquipmentTagPicker from './EquipmentTagPicker.vue'

  const props = defineProps({
    model: { type: Object, required: true },
    index: { type: Number, default: -1 }, // -1: a new instance
    source: { type: Object, default: null }, // copied into a new instance
  })
  const emit = defineEmits(['apply'])
  const open = defineModel('open', { type: Boolean })
  const { t } = useI18n()
  const form = ref(null)

  const booleans = computed(() => [
    { value: true, title: t('common.true') },
    { value: false, title: t('common.false') },
  ])
  const bound = computed(() => props.model.attributes.filter(isBound))
  const duplicate = computed(() =>
    props.model.instances.some((i, n) => n !== props.index && i.assetId === form.value.assetId))

  watch(open, (v) => {
    if (!v) return
    const i = clone(props.model.instances[props.index] || props.source || {})
    if (props.index < 0) delete i.unsName // a copy needs its own topic
    form.value = { assetId: '', parent: '', description: '', unsPath: '', unsName: '', ...i, properties: i.properties || {}, bindings: i.bindings || {} }
  }, { immediate: true })

  function apply() {
    const { properties, bindings, ...rest } = form.value
    const values = compact(Object.fromEntries(
      props.model.properties.map((p) => [p.name, propertyValue(p.type, properties[p.name])])))
    const tags = compact(Object.fromEntries(
      bound.value.map((a) => [a.name, String(bindings[a.name] ?? '').trim()])))
    emit('apply', { ...compact(rest), properties: values, bindings: tags })
    open.value = false
  }
</script>

<style scoped>
  .section {
    font-size: 0.75rem;
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    opacity: 0.7;
    margin: 12px 0 10px;
  }
</style>
