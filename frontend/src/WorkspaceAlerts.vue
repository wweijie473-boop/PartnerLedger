<script setup>
import '@carbon/web-components/es/components/tile/tile.js'
import '@carbon/web-components/es/components/link/link.js'
import { followWorkspaceLink, workspaceViewHref } from './workspaceNavigation.js'
import { UiIcon } from './ui/index.js'

defineProps({ items: { type: Array, required: true }, total: { type: Number, required: true } })
const emit = defineEmits(['navigate'])
</script>

<template>
  <section v-if="items.length" class="workspace-alerts" aria-labelledby="workspace-alerts-title">
    <cds-tile>
      <h2 id="workspace-alerts-title">跨端协同待办（{{ total }}）</h2>
      <ul>
        <li v-for="alert in items" :key="alert.view">
          <cds-link :href="workspaceViewHref(alert.view)" @click="followWorkspaceLink($event, () => emit('navigate', alert.view))">
            {{ alert.description }}
            <UiIcon slot="icon" name="forward" :size="16" />
          </cds-link>
        </li>
      </ul>
    </cds-tile>
  </section>
</template>

<style scoped>
.workspace-alerts { margin-block-end: var(--ui-space-6); }
cds-tile {
  display: block;
  min-height: 0;
  border-inline-start: 3px solid var(--ui-accent);
  --cds-layer: var(--carbon-layer);
}
h2 { margin: 0 0 4px; font-size: 16px; font-weight: 600; line-height: 1.5; }
ul { display: flex; flex-wrap: wrap; gap: 0 24px; margin: 0; padding: 0; list-style: none; }
li { min-width: 0; max-width: 100%; }
cds-link::part(link) { min-height: 36px; padding-block: 4px; overflow-wrap: anywhere; }
@media (max-width: 540px) {
  ul { flex-direction: column; }
  cds-link::part(link) { min-height: 44px; }
}
</style>
