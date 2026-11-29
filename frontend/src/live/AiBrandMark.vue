<script setup>
import { useId } from 'vue'

defineProps({
  size: { type: Number, default: 62 },
  compact: { type: Boolean, default: false },
})

const uid = useId()
const linkPath = 'M 23.8 23.6 L 21.9 17.3 Q 21.2 14.8 24.4 14.3 L 36.0 12.7 Q 39.2 12.2 41.2 14.7 L 47.2 22.0'
const coreStarPath = 'M 32 22.6 C 32.68 27.85 36.15 31.32 41.4 32 C 36.15 32.68 32.68 36.15 32 41.4 C 31.32 36.15 27.85 32.68 22.6 32 C 27.85 31.32 31.32 27.85 32 22.6 Z'
</script>

<template>
  <svg
    xmlns="http://www.w3.org/2000/svg"
    class="pl-ai-brand-mark"
    :class="{ 'is-compact': compact }"
    :width="size"
    :height="size"
    :viewBox="compact ? '8 8 48 48' : '0 0 64 64'"
    fill="none"
    aria-hidden="true"
    focusable="false"
  >
    <defs>
      <linearGradient :id="`${uid}-bg`" x1="6" y1="6" x2="58" y2="58" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="var(--pl-ai-tile-top, #EFF6FF)" />
        <stop offset="100%" stop-color="var(--pl-ai-tile-btm, #DBEAFE)" />
      </linearGradient>
      <linearGradient :id="`${uid}-rim`" x1="6" y1="6" x2="58" y2="58" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="var(--pl-ai-rim-top, rgba(37, 99, 235, 0.28))" />
        <stop offset="100%" stop-color="var(--pl-ai-rim-btm, rgba(14, 165, 233, 0.16))" />
      </linearGradient>
      <radialGradient :id="`${uid}-glow`" cx="32" cy="32" r="22" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#38BDF8" stop-opacity="0.22" />
        <stop offset="100%" stop-color="#2563EB" stop-opacity="0" />
      </radialGradient>
      <linearGradient :id="`${uid}-l1`" x1="20" y1="12" x2="48" y2="24" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="var(--pl-ai-c1, #1347D4)" />
        <stop offset="100%" stop-color="var(--pl-ai-c2, #2563EB)" />
      </linearGradient>
      <linearGradient :id="`${uid}-l2`" x1="48" y1="24" x2="28" y2="52" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="var(--pl-ai-c2, #2563EB)" />
        <stop offset="100%" stop-color="var(--pl-ai-c3, #3B82F6)" />
      </linearGradient>
      <linearGradient :id="`${uid}-l3`" x1="26" y1="50" x2="14" y2="20" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="var(--pl-ai-c3, #3B82F6)" />
        <stop offset="100%" stop-color="var(--pl-ai-c4, #0EA5E9)" />
      </linearGradient>
      <linearGradient :id="`${uid}-core`" x1="23" y1="23" x2="41" y2="41" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="var(--pl-ai-star-top, #0EA5E9)" />
        <stop offset="55%" stop-color="var(--pl-ai-star-mid, #2563EB)" />
        <stop offset="100%" stop-color="var(--pl-ai-star-btm, #1D4ED8)" />
      </linearGradient>
    </defs>

    <template v-if="!compact">
      <rect
        x="4"
        y="4"
        width="56"
        height="56"
        rx="16"
        :fill="`url(#${uid}-bg)`"
        :stroke="`url(#${uid}-rim)`"
        stroke-width="1.25"
      />
      <circle cx="32" cy="32" r="21" :fill="`url(#${uid}-glow)`" />
    </template>

    <g :stroke-width="compact ? 5.1 : 4.5" stroke-linecap="round" stroke-linejoin="round">
      <path :d="linkPath" :stroke="`url(#${uid}-l1)`" />
      <path :d="linkPath" :stroke="`url(#${uid}-l2)`" transform="rotate(120 32 32)" />
      <path :d="linkPath" :stroke="`url(#${uid}-l3)`" transform="rotate(240 32 32)" />
    </g>

    <path :d="coreStarPath" :fill="`url(#${uid}-core)`" />
    <circle v-if="!compact" cx="32" cy="32" r="1.75" fill="var(--pl-ai-pupil, #FFFFFF)" fill-opacity="0.92" />
  </svg>
</template>
