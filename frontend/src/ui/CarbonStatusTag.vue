<script setup>
import '@carbon/web-components/es/components/tag/tag.js'

defineProps({ tone: { type: String, default: 'neutral' } })
const colors = { neutral: 'gray', brand: 'blue', info: 'blue', success: 'green', warning: 'warm-gray', danger: 'red' }
</script>

<template>
  <cds-tag :type="colors[tone] || colors.neutral" size="sm"><span><slot /></span></cds-tag>
</template>

<style scoped>
cds-tag { margin: 0; max-width: 100%; }
cds-tag > span { white-space: normal; overflow-wrap: anywhere; }
</style>
