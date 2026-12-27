<template>
  <!-- stored files of the file transfer: age and total size, applied once a day by the web server -->
  <v-card variant="outlined" class="sys-card">
    <v-card-item prepend-icon="mdi-folder-clock-outline">
      <v-card-title>{{ $t('files.settings.retentionTitle') }}</v-card-title>
      <v-card-subtitle class="text-wrap">{{ $t('files.settings.retentionHint') }}</v-card-subtitle>
    </v-card-item>
    <v-card-text>
      <v-form @submit.prevent="save">
        <v-text-field v-model.number="days" type="number" min="0" :label="$t('files.settings.retentionDays')"
          :suffix="$t('admin.systemSettings.retentionDays')" variant="outlined" density="comfortable"
          class="mb-1"></v-text-field>
        <v-text-field v-model.number="maxMB" type="number" min="1" suffix="MB"
          :label="$t('files.settings.maxTotalMB')" variant="outlined" density="comfortable" class="mb-1"></v-text-field>
        <v-alert v-if="message" :type="failed ? 'error' : 'success'" variant="tonal" density="compact" class="mb-2">
          {{ message }}
        </v-alert>
        <div class="d-flex">
          <v-spacer></v-spacer>
          <v-btn type="submit" color="primary" variant="flat" prepend-icon="mdi-content-save-outline"
            :loading="saving">{{ $t('common.save') }}</v-btn>
        </div>
      </v-form>
    </v-card-text>
  </v-card>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { fileApi } from '../lib/files'

const days = ref(0)
const maxMB = ref(5120)
const message = ref('')
const failed = ref(false)
const saving = ref(false)

function apply(settings) {
  days.value = settings.filesRetentionDays
  maxMB.value = settings.filesMaxTotalMB
}

async function call(route, body) {
  failed.value = false
  message.value = ''
  try {
    apply((await fileApi(route, body)).settings)
    return true
  } catch (err) {
    failed.value = true
    message.value = err.message
    return false
  }
}

async function save() {
  saving.value = true
  if (await call('saveSettings', { filesRetentionDays: days.value, filesMaxTotalMB: maxMB.value }))
    message.value = 'Ok'
  saving.value = false
}

onMounted(() => call('getSettings'))
</script>
