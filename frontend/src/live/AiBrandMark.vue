<script setup>
defineProps({
  size: { type: Number, default: 48 },
  compact: { type: Boolean, default: false },
})

const segment =
  'M 18.6 22.4 L 18.6 11.62 Q 18.6 9.12 20.77 7.87 L 21.83 7.25 Q 24 6 26.17 7.25 L 37.42 13.75 Q 39.59 15 39.59 17.5 L 39.59 21'
</script>

<template>
  <svg
    xmlns="http://www.w3.org/2000/svg"
    class="pl-ai-brand-mark"
    :class="{ 'is-compact': compact }"
    :width="size"
    :height="size"
    viewBox="3 3 42 42"
    fill="none"
    stroke="currentColor"
    :stroke-width="compact ? 2.7 : 2.15"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
    focusable="false"
  >
    <path :d="segment" />
    <path :d="segment" transform="rotate(120 24 24)" />
    <path :d="segment" transform="rotate(240 24 24)" />
  </svg>
</template>
