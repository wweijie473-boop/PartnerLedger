<script setup>
import '@carbon/web-components/es/components/breadcrumb/breadcrumb.js'
import '@carbon/web-components/es/components/breadcrumb/breadcrumb-item.js'
import '@carbon/web-components/es/components/breadcrumb/breadcrumb-link.js'
import { followWorkspaceLink } from '../workspaceNavigation.js'

defineProps({ href: { type: String, required: true } })
const emit = defineEmits(['back'])
</script>

<template>
  <cds-breadcrumb size="sm" aria-label="页面位置">
    <cds-breadcrumb-item>
      <cds-breadcrumb-link :href="href" @click="followWorkspaceLink($event, () => emit('back'))"><slot /></cds-breadcrumb-link>
    </cds-breadcrumb-item>
  </cds-breadcrumb>
</template>
