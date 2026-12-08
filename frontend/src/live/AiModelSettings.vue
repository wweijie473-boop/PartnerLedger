<script setup>
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { ElDialog } from 'element-plus'
import { UiButton, UiField } from '../ui/index.js'
import { currentWorkspaceModel, saveWorkspaceModel } from '../auth-session.js'

const props = defineProps({
  open: Boolean,
  request: { type: Function, required: true },
  busy: Boolean,
})
const emit = defineEmits(['close', 'change'])
const secure = Boolean(globalThis.isSecureContext)
const mode = ref('platform')
const endpoint = ref('')
const model = ref('')
const key = ref('')
const error = ref('')
const checking = ref(false)
const savedConfig = shallowRef(null)
let controller = null

watch(() => props.open, open => {
  if (!open) {
    controller?.abort()
    savedConfig.value = null
    key.value = ''
    return
  }
  const saved = currentWorkspaceModel()
  savedConfig.value = saved
  mode.value = saved ? 'custom' : 'platform'
  endpoint.value = saved?.endpoint ?? ''
  model.value = saved?.model ?? ''
  key.value = ''
  error.value = ''
})

onBeforeUnmount(() => controller?.abort())

const canReuseKey = computed(() => Boolean(savedConfig.value?.api_key && savedConfig.value.endpoint === endpoint.value.trim()))
const canSave = computed(() => !props.busy && !checking.value && (mode.value === 'platform' || (
  secure && endpoint.value.trim() && model.value.trim() && (key.value.trim() || canReuseKey.value)
)))

function selectMode(value) {
  mode.value = value
  error.value = ''
}

async function apply() {
  if (!canSave.value) return
  error.value = ''
  if (mode.value === 'platform') {
    saveWorkspaceModel(null)
    emit('change', '')
    emit('close')
    return
  }

  const config = {
    endpoint: endpoint.value.trim(),
    model: model.value.trim(),
    api_key: key.value.trim() || (canReuseKey.value ? savedConfig.value.api_key : ''),
  }
  controller = new AbortController()
  const { signal } = controller
  checking.value = true
  try {
    const response = await props.request('/api/ai/workspace/model/check', {
      method: 'POST', body: config, signal, timeout: 20000,
    })
    if (signal.aborted) return
    if (!response?.connected || !saveWorkspaceModel(config)) {
      error.value = '未能启用，请确认当前登录及连接状态后重试。'
      return
    }
    emit('change', config.model)
    emit('close')
  } catch (cause) {
    if (!signal.aborted) error.value = cause.message || '连接测试失败，请检查配置。'
  } finally {
    checking.value = false
    controller = null
  }
}
</script>

<template>
  <ElDialog :model-value="open" title="模型 API" width="min(480px, calc(100vw - 24px))" align-center
    :close-on-click-modal="false" @update:model-value="value => { if (!value) emit('close') }">
    <div class="ai-model-settings">
      <div class="ai-preference-options" role="group" aria-label="模型调用方式">
        <button type="button" :aria-pressed="mode === 'platform'" :disabled="checking" @click="selectMode('platform')">平台双层保障</button>
        <button type="button" :aria-pressed="mode === 'custom'" :disabled="checking" @click="selectMode('custom')">自定义 API</button>
      </div>
      <p v-if="mode === 'platform'">默认由平台主接口提供服务，暂不可用时自动切换到备用接口。</p>
      <p v-else-if="!secure" role="status">通过 HTTPS 打开工作台后，即可填写自定义 API。</p>
      <template v-else>
        <p>填写支持流式输出与工具调用的 Chat Completions 接口。</p>
        <UiField label="API 地址" hint="可填基础地址或完整的 /chat/completions 地址。" v-slot="{ control }">
          <input v-bind="control" v-model="endpoint" type="url" placeholder="https://api.example.com/v1"
            maxlength="512" autocomplete="off" :disabled="checking" />
        </UiField>
        <UiField label="模型名称" v-slot="{ control }">
          <input v-bind="control" v-model="model" maxlength="160" autocomplete="off" :disabled="checking" />
        </UiField>
        <UiField label="API Key" v-slot="{ control }">
          <input v-bind="control" v-model="key" type="password" maxlength="2048" autocomplete="new-password"
            :placeholder="canReuseKey ? '已配置，留空继续使用' : ''" :disabled="checking" />
        </UiField>
        <p class="ai-model-disclosure">API Key 仅保留在当前浏览器的登录会话。启用后，对话和助手读取的相关业务信息会发送到所选服务。</p>
      </template>
      <p v-if="error" class="form-error" role="alert">{{ error }}</p>
    </div>
    <template #footer>
      <UiButton compact @click="emit('close')">取消</UiButton>
      <UiButton compact variant="primary" :disabled="!canSave" :loading="checking" @click="apply">
        {{ mode === 'platform' ? '使用平台 API' : '测试并启用' }}
      </UiButton>
    </template>
  </ElDialog>
</template>
