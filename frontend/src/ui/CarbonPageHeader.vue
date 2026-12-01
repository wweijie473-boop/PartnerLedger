<script setup>
defineProps({
  title: { type: String, required: true },
  description: String,
  eyebrow: String,
})
</script>

<template>
  <header class="page-heading carbon-page-heading">
    <div class="carbon-page-heading-copy">
      <p v-if="eyebrow" class="workspace-kicker">{{ eyebrow }}</p>
      <h1 class="carbon-page-title">{{ title }}</h1>
      <p v-if="description" class="muted">{{ description }}</p>
    </div>
    <div v-if="$slots.actions" class="workspace-actions"><slot name="actions" /></div>
  </header>
</template>

<style scoped>
main.workspace-content .carbon-page-heading {
  align-items: flex-end;
  gap: 12px 24px;
}
.carbon-page-heading-copy { min-width: 0; overflow-wrap: anywhere; }
</style>
