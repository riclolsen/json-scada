<template>
  <v-dialog v-model="open" scrollable :persistent="saving" :max-width="width" :height="height">
    <v-card class="admin-editor" rounded="lg">
      <v-card-title class="d-flex align-center ga-2">
        <v-icon color="primary" size="22">{{ icon }}</v-icon>
        <span class="editor-title text-title-medium text-wrap">{{ title }}</span>
        <span v-if="context" class="editor-context text-body-medium text-medium-emphasis text-truncate" :title="context">{{ context }}</span>
        <v-spacer />
        <v-btn icon="mdi-close" variant="text" size="small" :aria-label="$t('common.close')"
          :disabled="saving" @click="open = false" />
      </v-card-title>
      <slot name="tabs" />
      <v-divider />
      <v-card-text ref="body" class="editor-body" :inert="saving">
        <slot />
      </v-card-text>
      <v-divider />
      <v-alert v-if="error" role="alert" type="error" variant="tonal" density="compact" class="editor-error mx-4 mt-3">
        {{ error }}
      </v-alert>
      <v-card-actions class="px-4">
        <v-spacer />
        <v-btn variant="text" :disabled="saving" @click="open = false">{{ $t('common.cancel') }}</v-btn>
        <v-btn color="primary" variant="flat" prepend-icon="mdi-check" :loading="saving" @click="$emit('save')">
          {{ $t('common.save') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup>
  import { ref, watch } from 'vue'

  const open = defineModel({ type: Boolean, required: true })
  const props = defineProps({
    title: { type: String, required: true },
    context: String,
    icon: { type: String, required: true },
    width: Number,
    height: String,
    section: String,
    saving: Boolean,
    error: String,
  })
  defineEmits(['save'])
  const body = ref(null)
  watch(() => props.section, () => body.value?.$el.scrollTo(0, 0), { flush: 'post' })
</script>

<style scoped>
  .admin-editor .editor-body {
    padding: 22px 24px;
    scrollbar-gutter: stable;
  }
  .editor-error {
    max-height: 20vh;
    overflow: auto;
    overflow-wrap: anywhere;
    flex: none;
  }
  .editor-title {
    max-width: calc(100% - 90px);
    overflow-wrap: anywhere;
    flex-shrink: 0;
  }
  .admin-editor :deep(.v-tab) {
    max-width: 100%;
  }
  @media (max-width: 640px) {
    .admin-editor .editor-body {
      padding: 18px 14px;
      scrollbar-gutter: auto;
    }
    .admin-editor .v-card-title {
      padding-inline: 12px;
    }
  }
</style>
