<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import '@carbon/web-components/es/components/ui-shell/header-nav.js'
import '@carbon/web-components/es/components/ui-shell/header-nav-item.js'
import '@carbon/web-components/es/components/select/select.js'
import '@carbon/web-components/es/components/select/select-item.js'
import PortalHeader from './PortalHeader.vue'
import WorkspaceAccount from './WorkspaceAccount.vue'
import { organizationLogo } from './entrances.js'
import { followWorkspaceLink, groupWorkspacePages, workspaceViewHref } from './workspaceNavigation.js'
import { UiIcon } from './ui/index.js'
import { vPageFade } from './ui/pageFade.js'
import './workspace.css'

const props = defineProps({
  nav: { type: Array, required: true },
  view: { type: String, required: true },
  detailKey: { type: String, default: '' },
  organization: { type: String, required: true },
  accountLabel: { type: String, required: true },
  environment: { type: String, required: true },
  role: { type: String, default: '' },
  badges: { type: Object, default: () => ({}) },
})
const emit = defineEmits(['navigate', 'account'])
const pageBadge = id => {
  const n = Number(props.badges?.[id])
  return Number.isInteger(n) && n > 0 ? (n > 99 ? '99+' : String(n)) : ''
}
const groupBadge = group => {
  const sum = (group?.pages ?? []).reduce((acc, p) => {
    const n = Number(props.badges?.[p.id])
    return acc + (Number.isInteger(n) && n > 0 ? n : 0)
  }, 0)
  return sum > 0 ? (sum > 99 ? '99+' : String(sum)) : ''
}
const accountLogo = computed(() => organizationLogo(props.organization, props.role))
const groups = computed(() => groupWorkspacePages(props.nav, props.role))
const currentPage = computed(() => props.nav.find(page => page.id === props.view))
const currentGroup = computed(() => groups.value.find(group => group.id === (currentPage.value?.group || props.view)))
const topGroups = computed(() => groups.value.filter(group => group.pinned || group.id === currentGroup.value?.id))
const groupPages = computed(() => currentGroup.value?.pages ?? [])
const showGroupPages = computed(() => groupPages.value.length > 1 || currentPage.value?.direct)
const menuOpen = ref(false)
const menu = ref(null)
const menuTrigger = ref(null)
const directory = ref(null)
const content = ref(null)

async function toggleMenu() {
  menuOpen.value = !menuOpen.value
  if (menuOpen.value) {
    await nextTick()
    if (directory.value) directory.value.scrollTop = 0
  }
}

function dismissMenu(returnFocus = false) {
  menuOpen.value = false
  if (returnFocus) menuTrigger.value?.focus()
}

function leaveMenu(event) {
  if (!menu.value?.contains(event.relatedTarget)) dismissMenu()
}
function outsideMenu(event) {
  if (menuOpen.value && !menu.value?.contains(event.target)) dismissMenu()
}

function escapeMenu(event) {
  if (!menuOpen.value) return
  event.preventDefault()
  event.stopPropagation()
  dismissMenu(true)
}

async function navigateFromMenu(id) {
  emit('navigate', id)
  dismissMenu()
  await nextTick()
  content.value?.focus({ preventScroll: true })
}

watch(() => props.view, () => dismissMenu())
onMounted(() => document.addEventListener('pointerdown', outsideMenu))
onUnmounted(() => document.removeEventListener('pointerdown', outsideMenu))
</script>

<template>
  <div class="workspace-shell">
    <a href="#workspace-content" class="skip-link">跳转到主要内容</a>
    <PortalHeader :workspace-role="role">
      <template #account>
        <WorkspaceAccount :label="accountLabel" :organization="organization" :logo="accountLogo" @click="emit('account')" />
      </template>
      <template #secondary>
        <div class="workspace-subbar">
          <div class="pl-wrap workspace-subbar-inner">
            <cds-header-nav class="workspace-tabs" aria-label="工作台栏目">
              <cds-header-nav-item v-for="group in topGroups" :key="group.id" :href="workspaceViewHref(group.pages[0].id)"
                :class="{ 'mobile-tab': group.featured || group === currentGroup || group.id === (role ? 'overview' : 'home'), 'workspace-featured-tab': group.featured }"
                :aria-current="group === currentGroup ? (showGroupPages ? 'true' : 'page') : undefined"
                @click="followWorkspaceLink($event, () => emit('navigate', group.pages[0].id))">
                <span class="workspace-nav-label">
                  <UiIcon v-if="group.featured" :name="group.icon" :size="18" />
                  <span>{{ group.label }}</span>
                  <span v-if="groupBadge(group)" class="workspace-nav-badge"><span class="workspace-sr">待办 </span>{{ groupBadge(group) }}</span>
                </span>
              </cds-header-nav-item>
            </cds-header-nav>
            <div ref="menu" class="workspace-menu" @focusout="leaveMenu" @keydown.esc="escapeMenu">
              <button ref="menuTrigger" type="button" class="workspace-menu-trigger"
                :aria-expanded="menuOpen" aria-controls="workspace-directory" @click="toggleMenu">
                全部功能 <UiIcon name="chevron-down" :size="13" />
              </button>
              <nav v-show="menuOpen" id="workspace-directory" ref="directory" class="workspace-directory" aria-label="全部工作台功能">
                <div class="workspace-directory-groups">
                  <section v-for="group in groups" :key="group.id" class="workspace-menu-group">
                    <h2 v-if="role && (group.pages.length > 1 || group.label !== group.pages[0].label)">{{ group.label }}</h2>
                    <button v-for="page in group.pages" :key="page.id" type="button"
                      :aria-current="view === page.id ? 'page' : undefined" @click="navigateFromMenu(page.id)">
                      <span>{{ page.label }}</span>
                      <span v-if="pageBadge(page.id)" class="workspace-nav-badge is-inline" aria-hidden="true">{{ pageBadge(page.id) }}</span>
                    </button>
                  </section>
                </div>
              </nav>
            </div>
            <span class="workspace-environment"><UiIcon name="permission" :size="14" />{{ environment }}</span>
          </div>
        </div>
      </template>
    </PortalHeader>
    <main id="workspace-content" ref="content" class="pl-wrap workspace-content" tabindex="-1">
      <div v-if="showGroupPages" class="workspace-subpages" :class="{ 'has-picker': groupPages.length > 4 }">
        <cds-header-nav class="workspace-page-links" aria-label="当前栏目功能">
          <cds-header-nav-item v-for="page in groupPages" :key="page.id" :href="workspaceViewHref(page.id)"
            :aria-current="view === page.id ? 'page' : undefined"
            @click="followWorkspaceLink($event, () => emit('navigate', page.id))">
            <span class="workspace-nav-label">
              <span>{{ page.label }}</span>
              <span v-if="pageBadge(page.id)" class="workspace-nav-badge"><span class="workspace-sr">待办 </span>{{ pageBadge(page.id) }}</span>
            </span>
          </cds-header-nav-item>
          <li v-if="currentPage?.direct" class="workspace-direct-page" aria-current="page">{{ currentPage.label }}</li>
        </cds-header-nav>
        <nav v-if="groupPages.length > 4" class="workspace-page-picker" aria-label="当前栏目功能">
          <cds-select :key="currentGroup.id" label-text="栏目功能" size="lg" :value.prop="view"
            @cds-select-selected="emit('navigate', $event.detail.value)">
            <cds-select-item v-for="page in groupPages" :key="page.id" :value.attr="page.id">{{ page.label }}</cds-select-item>
            <cds-select-item v-if="currentPage?.direct" :value.attr="view" disabled>{{ currentPage.label }}</cds-select-item>
          </cds-select>
        </nav>
      </div>
      <div v-if="$slots.actions" class="workspace-actions workspace-context">
        <slot name="actions" />
      </div>
      <div v-page-fade="view + ':' + detailKey" class="workspace-view"><slot /></div>
    </main>
  </div>
</template>

<style scoped>
.workspace-shell { min-height: 100vh; background: var(--ui-surface); }
.workspace-subbar { border-top: 1px solid var(--ui-border); background: var(--ui-surface); }
.workspace-shell {
  --cds-background: var(--ui-surface);
  --cds-background-hover: var(--ui-surface-hover);
  --cds-text-primary: var(--ui-ink);
  --cds-text-secondary: var(--ui-ink-secondary);
  --cds-focus: var(--ui-focus);
}
.workspace-subbar-inner {
  position: relative;
  display: flex;
  align-items: center;
  gap: 4px 12px;
}
.workspace-tabs { flex: 1; min-width: 0; }
cds-header-nav { display: block; padding: 0; }
cds-header-nav::part(divider) { display: none; }
cds-header-nav::part(menu-body) { flex-wrap: wrap; }
cds-header-nav-item::part(link), .workspace-direct-page {
  box-sizing: border-box;
  min-height: 44px;
  padding-inline: clamp(8px, 1.05vw, 16px);
  font-family: var(--ui-font);
  white-space: nowrap;
}
cds-header-nav-item[aria-current]::part(link), .workspace-direct-page {
  box-shadow: inset 0 -3px var(--ui-accent);
  color: var(--ui-ink);
  font-weight: 600;
}
.workspace-nav-label, .workspace-direct-page, .workspace-menu-trigger {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.workspace-menu { flex: none; }
.workspace-menu-trigger {
  min-height: 32px;
  margin-block: 3px;
  padding-inline: 12px;
  border: 0;
  border-radius: var(--ui-radius-sm);
  background: var(--ui-accent-hover);
  color: var(--ui-on-accent);
  font-size: 13px;
  font-weight: 600;
  white-space: nowrap;
}
.workspace-menu-trigger:hover, .workspace-menu-trigger[aria-expanded="true"] { background: var(--ui-link); }
.workspace-featured-tab::part(link) {
  --cds-background: var(--ui-accent-bg);
  --cds-background-hover: var(--ui-accent-border);
  color: var(--ui-link);
  font-weight: 650;
}
.workspace-directory {
  position: absolute;
  z-index: 2;
  inset: 100% 0 auto auto;
  width: min(440px, 100%);
  max-height: min(62vh, 480px);
  overflow-y: auto;
  padding: 12px;
  border: 1px solid var(--ui-border);
  border-radius: var(--ui-radius-sm);
  background: var(--ui-surface);
  box-shadow: var(--ui-shadow-dialog);
}
.workspace-directory-groups { columns: 2 140px; column-gap: 12px; }
.workspace-menu-group { break-inside: avoid; padding-bottom: 8px; }
.workspace-menu-group h2 { margin: 0 0 4px; color: var(--ui-ink-muted); font-size: 12px; font-weight: 500; }
.workspace-menu-group button {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  width: 100%;
  min-height: 34px;
  padding: 4px 6px;
  border: 0;
  background: transparent;
  color: var(--ui-ink);
  text-align: left;
  overflow-wrap: anywhere;
}
.workspace-nav-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: 999px;
  background: #d93025;
  color: #ffffff;
  font-size: 11px;
  font-weight: 700;
  line-height: 1;
}
.workspace-nav-badge.is-inline { flex: none; }
.workspace-sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
.workspace-menu-group button:hover, .workspace-menu-group button[aria-current] { background: var(--ui-accent-bg); color: var(--ui-link); }
.workspace-environment {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--ui-ink-muted);
  font-size: 12px;
  white-space: nowrap;
}
.workspace-content { padding-block: clamp(18px, 2vw, 28px) 24px; scroll-margin-top: 120px; }
.workspace-subpages { margin-bottom: 16px; border-bottom: 1px solid var(--ui-border); }
.workspace-page-links cds-header-nav-item::part(link), .workspace-direct-page { min-height: 40px; }
.workspace-direct-page { font-size: 14px; }
.workspace-page-picker { display: none; }
.workspace-context { justify-content: end; margin-bottom: 8px; }
@media (max-width: 860px) {
  .workspace-subbar-inner { flex-wrap: wrap; gap: 0 8px; }
  .workspace-tabs cds-header-nav-item:not(.mobile-tab) { display: none; }
  .workspace-menu-trigger,
  .workspace-page-links cds-header-nav-item::part(link), .workspace-direct-page { min-height: 44px; }
  .workspace-menu-group button { min-height: 40px; }
}
@media (max-width: 540px) {
  .workspace-content { width: calc(100% - 32px); scroll-margin-top: 16px; }
  .workspace-environment { order: 1; flex-basis: 100%; padding-block: 0 5px; }
  .workspace-subpages.has-picker .workspace-page-links { display: none; }
  .workspace-page-picker { display: block; padding-bottom: 8px; }
  .workspace-page-picker cds-select { display: block; --cds-field: var(--ui-canvas); }
}
</style>
