<script setup>
import '@carbon/web-components/es/components/data-table/table-skeleton.js'

defineProps({ label: { type: String, required: true }, columns: { type: Number, required: true } })
</script>

<template>
  <div class="carbon-table-loading">
    <p role="status">{{ label }}</p>
    <cds-table-skeleton :columnCount.prop="columns" :rowCount.prop="3" :showHeader.prop="false"
      :showToolbar.prop="false" size="md" aria-hidden="true" />
  </div>
</template>

<style scoped>
.carbon-table-loading { min-width: 0; overflow: hidden; }
.carbon-table-loading p { padding: 8px 16px; color: var(--ui-ink-secondary); font-size: var(--ui-text-xs); }
</style>
