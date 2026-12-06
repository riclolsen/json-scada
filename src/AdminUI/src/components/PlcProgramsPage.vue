<template>
  <v-container fluid class="plc-programs-page ma-0 pa-0">
    <iec61131-tab />
  </v-container>
</template>

<script setup>
  // PLC Programs outside the Admin page, for users whose roles grant
  // iec61131Deploy without isAdmin: the same section, read-only except deploy
  // and rollback (the auth/iec61131/* routes enforce the rights)
  import Iec61131Tab from './Iec61131Tab.vue'
</script>

<style scoped>
  .plc-programs-page {
    padding: 1rem 20px;
  }
</style>
