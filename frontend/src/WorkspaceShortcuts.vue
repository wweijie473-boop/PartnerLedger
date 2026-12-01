<script setup>
import CarbonWorkspaceTile from './ui/CarbonWorkspaceTile.vue'
import { workspaceViewHref } from './workspaceNavigation.js'

defineProps({ pages: { type: Array, required: true } })
defineEmits(['navigate'])
</script>

<template>
  <section v-if="pages.length" class="workspace-section" aria-labelledby="workspace-shortcuts">
    <header class="workspace-section-heading"><h2 id="workspace-shortcuts">常用工作</h2></header>
    <ul class="workspace-shortcuts">
      <li v-for="page in pages" :key="page.id">
        <CarbonWorkspaceTile :href="workspaceViewHref(page.id)" :label="page.label" :icon="page.icon"
          @navigate="$emit('navigate', page.id)" />
      </li>
    </ul>
  </section>
</template>

<style scoped>
.workspace-section { margin-block: var(--ui-space-6); border: 0; }
.workspace-shortcuts {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(150px, 100%), 1fr));
  gap: var(--ui-space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}
</style>
