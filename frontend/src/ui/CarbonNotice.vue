<script setup>
import '@carbon/web-components/es/components/notification/inline-notification.js'

defineProps({ kind: { type: String, default: 'info' } })
</script>

<template>
  <cds-inline-notification class="carbon-notice" :kind="kind" :role="kind === 'error' ? 'alert' : 'status'"
    low-contrast hide-close-button>
    <span slot="subtitle"><slot /></span>
  </cds-inline-notification>
</template>

<style scoped>
.carbon-notice { margin-block: 8px; min-inline-size: 0; max-inline-size: 100%; font-family: var(--ui-font); overflow-wrap: anywhere; }
</style>
