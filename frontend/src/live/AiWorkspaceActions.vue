<script setup>
import { onMounted, onUnmounted, ref, useId } from 'vue'
import { ElDialog } from 'element-plus'
import { UiButton, UiField, UiIcon } from '../ui/index.js'
import AiModelSettings from './AiModelSettings.vue'

const props = defineProps({
  theme: { type: String, required: true },
  enterSends: Boolean,
  session: Object,
  hasTurns: Boolean,
  busy: Boolean,
  request: { type: Function, required: true },
  modelLabel: { type: String, default: '' },
})
const emit = defineEmits(['update:theme', 'update:enter-sends', 'rename', 'delete', 'model-change'])

const toolbar = ref(null)
const settingsButton = ref(null)
const moreButton = ref(null)
const panel = ref('')
const settingsId = useId()
const moreId = useId()
const renameFormId = useId()
const dialog = ref('')
const target = ref(null)
const title = ref('')
const nameField = ref(null)
const modelSettingsOpen = ref(false)

function togglePanel(name) {
  panel.value = panel.value === name ? '' : name
}

function dismissOutside(event) {
  if (panel.value && !toolbar.value?.contains(event.target)) panel.value = ''
}

function dismissOnEscape(event) {
  if (event.key !== 'Escape' || !panel.value) return
  const button = panel.value === 'settings' ? settingsButton.value : moreButton.value
  panel.value = ''
  button?.focus()
}

onMounted(() => {
  document.addEventListener('pointerdown', dismissOutside)
  document.addEventListener('focusin', dismissOutside)
  document.addEventListener('keydown', dismissOnEscape)
})

onUnmounted(() => {
  document.removeEventListener('pointerdown', dismissOutside)
  document.removeEventListener('focusin', dismissOutside)
  document.removeEventListener('keydown', dismissOnEscape)
})

function openDialog(mode, session) {
  if (props.busy || !session) return
  panel.value = ''
  target.value = session
  title.value = session.title
  dialog.value = mode
}

function confirmDelete(session) {
  openDialog('delete', session)
}

function openModelSettings() {
  panel.value = ''
  modelSettingsOpen.value = true
}

defineExpose({ confirmDelete })

function saveTitle() {
  if (props.busy || !title.value.trim() || !target.value) return
  emit('rename', target.value.id, title.value)
  dialog.value = ''
}

function focusName() {
  nameField.value?.focus()
  nameField.value?.select()
}

function deleteConversation() {
  if (props.busy || !target.value) return
  emit('delete', target.value.id)
  dialog.value = ''
}
</script>

<template>
  <div ref="toolbar" class="ai-toolbar-actions">
    <div v-if="hasTurns" class="ai-toolbar-control">
      <button ref="moreButton" type="button" class="ai-topbar-icon-btn" aria-label="对话操作" title="对话操作"
        :aria-expanded="panel === 'more'" :aria-controls="moreId" @click="togglePanel('more')">
        <UiIcon name="more" :size="17" />
      </button>
      <div v-show="panel === 'more'" :id="moreId" class="ai-toolbar-panel ai-conversation-actions" role="group" aria-label="对话操作">
        <button type="button" :disabled="busy" @click="openDialog('rename', session)">
          <UiIcon name="edit" :size="15" /> 重命名对话
        </button>
        <button type="button" class="is-danger" :disabled="busy" @click="confirmDelete(session)">
          <UiIcon name="trash" :size="15" /> 删除对话
        </button>
      </div>
    </div>

    <div class="ai-toolbar-control">
      <button ref="settingsButton" type="button" class="ai-topbar-icon-btn" aria-label="工作台设置" title="工作台设置"
        :aria-expanded="panel === 'settings'" :aria-controls="settingsId" @click="togglePanel('settings')">
        <UiIcon name="settings" :size="17" />
      </button>
      <div v-show="panel === 'settings'" :id="settingsId" class="ai-toolbar-panel ai-preferences" role="group" aria-label="工作台设置">
        <h2>工作台设置</h2>
        <div class="ai-preference-row">
          <span>外观</span>
          <div class="ai-preference-options" role="group" aria-label="外观">
            <button type="button" :aria-pressed="theme === 'light'" @click="emit('update:theme', 'light')">
              <UiIcon name="sun" :size="14" /> 浅色
            </button>
            <button type="button" :aria-pressed="theme === 'dark'" @click="emit('update:theme', 'dark')">
              <UiIcon name="moon" :size="14" /> 深色
            </button>
          </div>
        </div>
        <div class="ai-preference-row">
          <span>回车键</span>
          <div class="ai-preference-options" role="group" aria-label="回车键">
            <button type="button" :aria-pressed="enterSends" @click="emit('update:enter-sends', true)">发送</button>
            <button type="button" :aria-pressed="!enterSends" @click="emit('update:enter-sends', false)">换行</button>
          </div>
        </div>
        <p>{{ enterSends ? 'Shift + Enter 换行' : 'Ctrl / ⌘ + Enter 发送' }}</p>
        <button type="button" class="ai-model-settings-link" :disabled="busy" @click="openModelSettings">
          <span>模型 API</span>
          <span>{{ modelLabel ? '自定义 API' : '平台双层保障' }}</span>
          <UiIcon name="chevron-right" :size="13" />
        </button>
      </div>
    </div>

    <ElDialog :model-value="Boolean(dialog)" :title="dialog === 'rename' ? '重命名对话' : '删除对话'"
      width="min(420px, calc(100vw - 32px))" align-center :close-on-click-modal="false"
      @update:model-value="value => { if (!value) dialog = '' }"
      @open-auto-focus="focusName">
      <form v-if="dialog === 'rename'" :id="renameFormId" @submit.prevent="saveTitle">
        <UiField label="对话名称" v-slot="{ control }">
          <input ref="nameField" v-bind="control" v-model="title" maxlength="48" autocomplete="off" />
        </UiField>
      </form>
      <p v-else>删除「{{ target?.title }}」？这条对话记录将从当前浏览器移除。</p>
      <template #footer>
        <UiButton compact @click="dialog = ''">取消</UiButton>
        <UiButton v-if="dialog === 'rename'" compact type="submit" :form="renameFormId" variant="primary"
          :disabled="busy || !title.trim()">保存</UiButton>
        <UiButton v-else compact variant="danger" :disabled="busy" @click="deleteConversation">删除</UiButton>
      </template>
    </ElDialog>
    <AiModelSettings :open="modelSettingsOpen" :request="request" :busy="busy"
      @close="modelSettingsOpen = false" @change="emit('model-change', $event)" />
  </div>
</template>
