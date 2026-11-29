<script setup>
import { ref } from 'vue'

const props = defineProps({
  size: { type: Number, default: 48 },
  compact: { type: Boolean, default: false },
  interactive: { type: Boolean, default: false },
})

const segment =
  'M 18.6 22.4 L 18.6 11.62 Q 18.6 9.12 20.77 7.87 L 21.83 7.25 Q 24 6 26.17 7.25 L 37.42 13.75 Q 39.59 15 39.59 17.5 L 39.59 21'

const angle = ref(0)
const popRef = ref(null)
let lastClickAt = 0
let popAnim = null

function triggerSpin() {
  if (!props.interactive) return
  const now = performance.now()
  const rapid = now - lastClickAt < 320
  lastClickAt = now
  // 840deg (2.33 turns = 7 * 120deg) per single click; 1080deg (3 full turns) on rapid clicks
  angle.value += rapid ? 1080 : 840

  if (popRef.value?.animate) {
    popAnim?.cancel()
    popAnim = popRef.value.animate(
      [
        { transform: 'scale(0.92)' },
        { transform: 'scale(1.15)', offset: 0.36 },
        { transform: 'scale(0.985)', offset: 0.8 },
        { transform: 'scale(1)' },
      ],
      {
        duration: 560,
        easing: 'cubic-bezier(0.22, 1, 0.36, 1)',
      },
    )
  }
}
</script>

<template>
  <button
    v-if="interactive"
    type="button"
    class="ai-hero-emblem-btn"
    aria-label="渠智链 AI 标志"
    @click="triggerSpin"
  >
    <span class="ai-emblem-rotor" :style="{ transform: `rotate(${angle}deg)` }">
      <span ref="popRef" class="ai-emblem-pop">
        <svg
          xmlns="http://www.w3.org/2000/svg"
          class="pl-ai-brand-mark"
          :width="size"
          :height="size"
          viewBox="3 3 42 42"
          fill="none"
          stroke="currentColor"
          stroke-width="2.15"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
          focusable="false"
        >
          <path :d="segment" />
          <path :d="segment" transform="rotate(120 24 24)" />
          <path :d="segment" transform="rotate(240 24 24)" />
        </svg>
      </span>
    </span>
  </button>

  <svg
    v-else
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
