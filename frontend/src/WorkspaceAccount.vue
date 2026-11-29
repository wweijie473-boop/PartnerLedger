<script setup>
import { computed } from 'vue'
import { UiIcon } from './ui/index.js'

const props = defineProps({
  label: { type: String, required: true },
  organization: { type: String, required: true },
  href: { type: String, default: '' },
  logo: { type: String, default: '' },
})

const isWordmark = computed(() => props.logo.includes('chanjet'))
const isZhufei = computed(() => props.logo.includes('zhufei'))
</script>

<template>
  <component :is="href ? 'a' : 'button'" class="workspace-account" :href="href || undefined"
    :type="href ? undefined : 'button'" :aria-label="'账号：' + label + '，' + organization"
    :title="label + ' · ' + organization">
    <span
      v-if="logo"
      class="workspace-avatar workspace-avatar-logo"
      :class="{ 'is-wordmark': isWordmark, 'is-zhufei': isZhufei }"
      aria-hidden="true"
    >
      <img v-if="isWordmark" :src="logo" height="20" alt="" />
      <img v-else :src="logo" width="22" height="22" alt="" />
    </span>
    <span v-else class="workspace-avatar" aria-hidden="true">{{ [...organization][0] ?? '渠' }}</span>
    <span class="workspace-account-text">
      <strong>{{ label }}</strong>
      <small>{{ organization }}</small>
    </span>
    <UiIcon name="chevron-right" :size="14" />
  </component>
</template>

<style scoped>
.workspace-account {
  display: flex;
  align-items: center;
  gap: 7px;
  min-height: 34px;
  padding: 3px 6px;
  border: 0;
  border-radius: var(--ui-radius-sm);
  background: transparent;
  color: var(--ui-ink);
  text-align: left;
  text-decoration: none;
}
.workspace-account:hover, .workspace-account:focus-visible {
  background: var(--ui-accent-bg);
  color: var(--ui-link);
}
.workspace-avatar {
  display: grid;
  width: 26px;
  height: 26px;
  flex: none;
  place-items: center;
  border-radius: 50%;
  background: var(--ui-accent-bg);
  color: var(--ui-link);
  font-size: 13px;
  font-weight: 600;
}
.workspace-avatar-logo {
  overflow: hidden;
  background: #fff;
}
.workspace-avatar-logo img {
  display: block;
  object-fit: contain;
}
.workspace-avatar-logo.is-zhufei img {
  /* Account for the artwork's uneven white margins. */
  transform: translate(9.2%, 3.4%);
}
.workspace-avatar-logo.is-wordmark {
  width: auto;
  height: 26px;
  padding: 2px 5px;
  border: 1px solid var(--ui-border);
  border-radius: 6px;
}
.workspace-avatar-logo.is-wordmark img {
  width: auto;
  height: 20px;
}
.workspace-account-text { min-width: 0; max-width: clamp(84px, 13vw, 136px); }
.workspace-account-text > * {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  line-height: 1.25;
}
.workspace-account-text strong { font-size: 13px; font-weight: 500; }
.workspace-account-text small { font-size: 11px; color: var(--ui-ink-muted); }
.workspace-account > svg { color: var(--ui-ink-muted); }
@media (max-width: 760px) {
  .workspace-account { min-height: 38px; }
  .workspace-account-text { max-width: min(125px, 29vw); }
}
</style>
