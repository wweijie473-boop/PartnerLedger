<script setup>
import '@carbon/web-components/es/components/tile/clickable-tile.js'
import { followWorkspaceLink } from '../workspaceNavigation.js'
import UiIcon from './UiIcon.vue'

defineProps({
  href: { type: String, required: true },
  label: { type: String, required: true },
  icon: { type: String, required: true },
  value: Number,
})
const emit = defineEmits(['navigate'])
</script>

<template>
  <cds-clickable-tile :href="href" link-role="link" :class="{ 'has-value': value != null }"
    @click="followWorkspaceLink($event, () => emit('navigate'))">
    <span class="tile-label"><UiIcon :name="icon" :size="16" /><span>{{ label }}</span></span>
    <strong v-if="value != null" class="tile-value">{{ value }}</strong>
    <UiIcon class="tile-arrow" name="forward" :size="16" />
  </cds-clickable-tile>
</template>

<style scoped>
cds-clickable-tile {
  display: block;
  min-width: 0;
  height: 100%;
  --cds-layer: var(--carbon-layer);
  --cds-layer-hover: var(--carbon-hover);
}
cds-clickable-tile::part(link) {
  position: relative;
  display: flex;
  align-items: center;
  box-sizing: border-box;
  inline-size: 100%;
  min-inline-size: 0;
  min-height: 48px;
  height: 100%;
  padding: 12px 36px 12px 12px;
  font: inherit;
  line-height: 1.4;
}
cds-clickable-tile.has-value::part(link) {
  flex-direction: column;
  align-items: start;
  justify-content: space-between;
  gap: 12px;
  min-height: 96px;
  padding-inline-end: 12px;
}
.tile-label { display: flex; gap: 8px; align-items: start; min-width: 0; overflow-wrap: anywhere; }
.tile-label svg { flex: none; margin-top: 2px; }
.tile-value {
  max-inline-size: calc(100% - 20px);
  font-size: clamp(20px, 4vw, 28px);
  font-weight: 400;
  line-height: 1;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}
.tile-arrow { position: absolute; inset-inline-end: 12px; color: var(--ui-accent); }
.has-value .tile-arrow { inset-block-end: 12px; }
</style>
