<script setup>
import { useId } from 'vue'

defineProps({
  size: { type: Number, default: 58 },
  compact: { type: Boolean, default: false },
})

const uid = useId()
// Precision curved hollow chain-link loop (outer r=23.2, inner r=14.8, cap r=4.2, span -156.5deg to -23.5deg)
const hollowLinkPath =
  'M 10.72 22.74 A 23.2 23.2 0 0 1 53.28 22.74 A 4.2 4.2 0 0 1 45.57 26.09 A 14.8 14.8 0 0 0 18.43 26.09 A 4.2 4.2 0 0 1 10.72 22.74 Z'
// Hollow 4-point AI star core
const hollowStarPath =
  'M 32 21.6 C 32.8 27.4 36.6 31.2 42.4 32 C 36.6 32.8 32.8 36.6 32 42.4 C 31.2 36.6 27.4 32.8 21.6 32 C 27.4 31.2 31.2 27.4 32 21.6 Z'
</script>

<template>
  <svg
    xmlns="http://www.w3.org/2000/svg"
    class="pl-ai-brand-mark"
    :class="{ 'is-compact': compact }"
    :width="size"
    :height="size"
    viewBox="5 5 54 54"
    fill="none"
    aria-hidden="true"
    focusable="false"
  >
    <defs>
      <linearGradient :id="`${uid}-l1`" x1="10" y1="12" x2="54" y2="26" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="var(--pl-ai-c1, #1347D4)" />
        <stop offset="100%" stop-color="var(--pl-ai-c2, #2563EB)" />
      </linearGradient>
      <linearGradient :id="`${uid}-l2`" x1="10" y1="12" x2="54" y2="26" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="var(--pl-ai-c2, #2563EB)" />
        <stop offset="100%" stop-color="var(--pl-ai-c3, #3B82F6)" />
      </linearGradient>
      <linearGradient :id="`${uid}-l3`" x1="10" y1="12" x2="54" y2="26" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="var(--pl-ai-c3, #3B82F6)" />
        <stop offset="100%" stop-color="var(--pl-ai-c4, #0EA5E9)" />
      </linearGradient>
      <linearGradient :id="`${uid}-star`" x1="22" y1="22" x2="42" y2="42" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="var(--pl-ai-star-top, #0EA5E9)" />
        <stop offset="100%" stop-color="var(--pl-ai-star-btm, #1D4ED8)" />
      </linearGradient>
      <clipPath :id="`${uid}-under`">
        <rect x="0" y="0" width="28" height="64" />
      </clipPath>
      <mask :id="`${uid}-weave`" maskUnits="userSpaceOnUse" x="0" y="0" width="64" height="64">
        <rect x="0" y="0" width="64" height="64" fill="#ffffff" />
        <g :clip-path="`url(#${uid}-under)`">
          <path
            :d="hollowLinkPath"
            transform="rotate(240 32 32)"
            stroke="#000000"
            :stroke-width="compact ? 6.4 : 5.6"
            stroke-linejoin="round"
          />
        </g>
      </mask>
    </defs>

    <g :stroke-width="compact ? 2.75 : 2.25" stroke-linecap="round" stroke-linejoin="round">
      <g :mask="`url(#${uid}-weave)`">
        <path :d="hollowLinkPath" :stroke="`url(#${uid}-l1)`" />
      </g>
      <g transform="rotate(120 32 32)">
        <g :mask="`url(#${uid}-weave)`">
          <path :d="hollowLinkPath" :stroke="`url(#${uid}-l2)`" />
        </g>
      </g>
      <g transform="rotate(240 32 32)">
        <g :mask="`url(#${uid}-weave)`">
          <path :d="hollowLinkPath" :stroke="`url(#${uid}-l3)`" />
        </g>
      </g>
    </g>

    <path
      :d="hollowStarPath"
      :stroke="`url(#${uid}-star)`"
      :stroke-width="compact ? 2.5 : 2.1"
      stroke-linejoin="round"
    />
  </svg>
</template>
