<script setup>
import '@carbon/web-components/es/components/search/search.js'
import { onMounted, ref } from 'vue'

const props = defineProps({
  label: { type: String, required: true },
  placeholder: { type: String, required: true },
  visibleLabel: Boolean,
  maxlength: Number,
})
const model = defineModel({ type: String, default: '' })
const search = ref(null)
let composing = false

// Carbon exposes its inner input as a part, but has no maxlength property.
onMounted(async () => {
  if (props.maxlength == null) return
  const host = search.value
  await host.updateComplete
  host.shadowRoot?.querySelector('[part="input"]')?.setAttribute('maxlength', props.maxlength)
})

function finishComposition(event) {
  composing = false
  model.value = event.composedPath()[0].value
}
</script>

<template>
  <div class="carbon-search">
    <span v-if="visibleLabel" class="carbon-search-label" aria-hidden="true">{{ label }}</span>
    <cds-search ref="search" type="search" size="md" :label-text="label" :placeholder="placeholder"
      close-button-label-text="清除搜索" :value.prop="model" @compositionstart="composing = true"
      @compositionend="finishComposition" @cds-search-input="event => { if (!composing) model = event.detail.value }" />
  </div>
</template>

<style scoped>
.carbon-search { min-width: 0; width: min(100%, 320px); }
.carbon-search-label { display: block; margin-bottom: 4px; color: var(--ui-ink-secondary); font-size: var(--ui-text-xs); }
cds-search { display: block; }
cds-search::part(input) { font-family: var(--ui-font); }
@media (max-width: 760px) {
  cds-search::part(input), cds-search::part(close-button) { min-height: 44px; }
  cds-search::part(input) { font-size: 16px; }
}
</style>
