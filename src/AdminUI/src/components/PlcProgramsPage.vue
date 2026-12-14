<template>
  <v-container fluid class="plc-programs-page ma-0">
    <iec61131-tab />
  </v-container>
</template>

<script setup>
  // PLC Programs outside the Admin page, for users whose roles grant
  // iec61131Deploy without isAdmin: the same section, with full rights
  // (the auth/iec61131/* routes enforce the rights)
  import Iec61131Tab from './Iec61131Tab.vue'
</script>

<style scoped>
  .plc-programs-page {
    padding: 1rem clamp(8px, 2vw, 20px);
    overflow-wrap: anywhere;
  }
  .plc-programs-page :deep(.admin-count) {
    white-space: normal;
    font-size: .8rem;
    opacity: .7;
  }
</style>
