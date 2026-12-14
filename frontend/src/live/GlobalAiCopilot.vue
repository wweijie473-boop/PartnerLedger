<script setup>
import { computed, nextTick, onUnmounted, reactive, ref, watch } from 'vue'
import { currentWorkspaceModel } from '../auth-session.js'
import AiBrandMark from './AiBrandMark.vue'
import AiActionCards from './AiActionCards.vue'
import { handleAiLinkClick, navigateInternalPath } from './aiActionHelper.js'
import { formatBubbleHtml } from './aiMarkdown.js'
import { streamWorkspaceChat } from './aiStreamClient.js'

const props = defineProps({
  role: { type: String, required: true }, // 'dealer' | 'vendor' | 'customer'
  memberRole: { type: String, default: 'OWNER' },
  organizationName: { type: String, default: '' },
  pageContext: { type: Object, required: true },
  request: { type: Function, required: true },
})
const emit = defineEmits(['navigate', 'refresh'])

const open = ref(false)
const input = ref('')
const working = ref('')
const isStreaming = ref(false)
const log = ref(null)
const inputEl = ref(null)
const turns = ref([])
let turnSeq = 0
let abortCtrl = null

const fullAiView = computed(() => (props.role === 'dealer' ? 'requirement' : 'ai-assistant'))
const roleSubtitle = computed(() => {
  if (props.role === 'vendor') return '厂商全站副驾'
  if (props.role === 'customer') return '客户采购副驾'
  return '代理商全站副驾'
})

const quickPrompts = computed(() => {
  const title = props.pageContext?.title || '当前页面'
  if (props.role === 'customer') {
    return [
      { label: `讲解「${title}」怎么用`, text: `请把当前页面「${title}」的网页链接调出来，结合界面一步步教我怎么用。` },
      { label: '帮我买软件去付款', text: '帮我查一下软件商城在售的直购软件，我想直接买 1 套并去付款。' },
      { label: '我的待办项目与报价', text: '帮我看看目前名下有哪些待确认报价或待验收的采购项目？' },
    ]
  }
  if (props.role === 'vendor') {
    return [
      { label: `讲解「${title}」怎么用`, text: `请把当前页面「${title}」的网页链接调出来，结合界面一步步教我怎么用。` },
      { label: '全渠道待办盘点', text: '帮我盘点目前待我厂处理的渠道询价、直购收款和售后工单。' },
      { label: '产品知识库体检', text: '帮我体检一下本厂所有产品的知识库完整度和高频询价缺口。' },
    ]
  }
  return [
    { label: `讲解「${title}」怎么用`, text: `请把当前页面「${title}」的网页链接调出来，结合界面一步步教我怎么用。` },
    { label: '修改客户信息', text: '先帮我查一下所有客户档案，告诉我怎么一句话直接修改联系人或备注。' },
    { label: '帮客户一键开单', text: '我想帮已关联客户一键开一单软件直购单，请列出可选客户和商品。' },
    { label: '带我去盖章表格', text: '把表格工作台的网页链接调出来并带我过去，结合界面讲怎么上传公章和导出带章 Excel。' },
  ]
})

function scrollToBottom() {
  nextTick(() => {
    if (log.value) log.value.scrollTop = log.value.scrollHeight
  })
}

watch(open, (val) => {
  if (val) {
    nextTick(() => inputEl.value?.focus())
    scrollToBottom()
  }
})

onUnmounted(() => {
  abortCtrl?.abort()
})

function toggleDrawer() {
  open.value = !open.value
}

function clearChat() {
  if (isStreaming.value) return
  turns.value = []
}

function stopGeneration() {
  if (abortCtrl) {
    abortCtrl.abort()
    abortCtrl = null
  }
}

function onBubbleClick(event) {
  handleAiLinkClick(event, props.role, (view, params) => emit('navigate', view, params))
}

function handleActionEvent(action, pendingActions) {
  if (!action || typeof action !== 'object') return
  pendingActions.push(action)
  if (action.type === 'navigate' && action.auto_open && action.path) {
    navigateInternalPath(action.path, props.role, (view, params) => emit('navigate', view, params))
  } else if (action.type === 'refresh') {
    emit('refresh')
  }
}

function openFullWorkspace() {
  open.value = false
  emit('navigate', fullAiView.value)
}

async function sendPrompt(override) {
  const text = String(override ?? input.value).trim()
  if (!text || isStreaming.value) return
  if (override === undefined) input.value = ''

  turns.value.push(reactive({ id: ++turnSeq, role: 'user', text }))
  scrollToBottom()

  const history = turns.value
    .filter(item => (item.role === 'user' || item.role === 'assistant') && item.text?.trim())
    .slice(-14)
    .map(item => ({ role: item.role, content: item.text.slice(0, 3500) }))

  const pendingActions = []
  let assistantTurn = null
  let routedIntent = null

  const ensureAssistantTurn = () => {
    if (!assistantTurn) {
      assistantTurn = reactive({
        id: ++turnSeq,
        role: 'assistant',
        text: '',
        streaming: true,
        siteActions: [],
        routeSkill: null,
      })
      turns.value.push(assistantTurn)
    }
    return assistantTurn
  }

  const ctrl = new AbortController()
  abortCtrl = ctrl
  isStreaming.value = true
  working.value = '正在结合当前页面理解你的指令'

  try {
    await streamWorkspaceChat({
      messages: history,
      provider: currentWorkspaceModel(),
      pageContext: props.pageContext,
      signal: ctrl.signal,
      onStatus(label) {
        if (label) working.value = label
      },
      onAction(act) {
        handleActionEvent(act, pendingActions)
        const target = ensureAssistantTurn()
        target.siteActions.push(act)
        scrollToBottom()
      },
      onRoute(route) {
        routedIntent = route
        const target = ensureAssistantTurn()
        target.routeSkill = route
        if (!target.text) {
          target.text = '该操作涉及敏感业务审批单，需要你在人工审批弹窗中逐项核对参数后执行。点击下方按钮即可打开 AI 工作台完成审批办理。'
        }
      },
      onDelta(chunk) {
        const target = ensureAssistantTurn()
        target.text += chunk
        working.value = '正在生成回复'
        scrollToBottom()
      },
      onDone() {
        if (assistantTurn) {
          assistantTurn.streaming = false
        }
      },
    })
    if (!assistantTurn && !routedIntent && pendingActions.length) {
      const target = ensureAssistantTurn()
      target.streaming = false
      target.siteActions.push(...pendingActions)
    }
    if (assistantTurn) assistantTurn.streaming = false
  } catch (cause) {
    if (cause?.name === 'AbortError') {
      if (assistantTurn) {
        assistantTurn.streaming = false
        if (assistantTurn.text) assistantTurn.text += '\n\n（已停止生成）'
      }
    } else {
      const target = ensureAssistantTurn()
      target.streaming = false
      target.text = target.text
        ? `${target.text}\n\n（连接中断：${cause?.message || '请稍后重试'}）`
        : (cause?.message || 'AI 副驾暂时不可用，请稍后重试。')
    }
  } finally {
    if (abortCtrl === ctrl) abortCtrl = null
    isStreaming.value = false
    working.value = ''
    scrollToBottom()
  }
}

function onKeydown(event) {
  if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
    event.preventDefault()
    sendPrompt()
  }
}
</script>

<template>
  <div class="global-ai-root">
    <!-- Floating launcher button -->
    <button
      v-if="!open"
      type="button"
      class="global-ai-fab"
      data-testid="global-ai-fab"
      aria-label="打开全站 AI 副驾"
      @click="toggleDrawer"
    >
      <AiBrandMark :size="20" />
      <span class="global-ai-fab-label">AI 副驾</span>
    </button>

    <!-- Non-blocking side copilot drawer -->
    <aside
      v-if="open"
      class="global-ai-drawer"
      data-testid="global-ai-drawer"
      aria-label="全站 AI 副驾"
    >
      <header class="global-ai-head">
        <div class="global-ai-brand">
          <AiBrandMark :size="20" />
          <div>
            <strong>渠智链 AI 副驾</strong>
            <span>{{ roleSubtitle }} · {{ organizationName }}</span>
          </div>
        </div>
        <div class="global-ai-head-actions">
          <button type="button" class="global-ai-icon-btn" title="进入全屏 AI 工作台" @click="openFullWorkspace">
            全屏
          </button>
          <button type="button" class="global-ai-icon-btn" title="清空当前对话" :disabled="isStreaming || !turns.length" @click="clearChat">
            清空
          </button>
          <button type="button" class="global-ai-icon-btn" aria-label="收起 AI 副驾" @click="toggleDrawer">
            ✕
          </button>
        </div>
      </header>

      <div class="global-ai-context-bar" data-testid="global-ai-context-bar">
        <span class="global-ai-ctx-dot" aria-hidden="true" />
        <span class="global-ai-ctx-text">
          当前页面：<strong>{{ pageContext?.title || '工作台' }}</strong>
          <code>{{ pageContext?.path }}</code>
        </span>
      </div>

      <div ref="log" class="global-ai-log" @click="onBubbleClick">
        <div v-if="!turns.length" class="global-ai-empty">
          <p class="global-ai-empty-title">随时随地指挥网站，边看页面边办事</p>
          <p class="global-ai-empty-sub">
            我能调出本网站真实网页链接并结合界面一步步讲解、直接修改客户/续费等非敏感信息，也能帮你备好一键开单/买软件去付款确认卡。
          </p>
          <div class="global-ai-chips">
            <button
              v-for="item in quickPrompts"
              :key="item.label"
              type="button"
              class="global-ai-chip"
              @click="sendPrompt(item.text)"
            >
              {{ item.label }}
            </button>
          </div>
        </div>

        <template v-for="turn in turns" :key="turn.id">
          <div class="global-ai-msg" :class="turn.role === 'user' ? 'is-user' : 'is-assistant'">
            <div v-if="turn.role === 'user'" class="global-ai-user-bubble">{{ turn.text }}</div>
            <div v-else class="global-ai-assistant-body">
              <div v-if="turn.text" class="global-ai-md" v-html="formatBubbleHtml(turn.text)" />
              <AiActionCards
                v-if="turn.siteActions?.length"
                :actions="turn.siteActions"
                :role="role"
                :request="request"
                @navigate="(view, params) => emit('navigate', view, params)"
                @refresh="emit('refresh')"
              />
              <div v-if="turn.routeSkill" class="global-ai-route-card">
                <span>需要弹出人工审批单办理（{{ turn.routeSkill.intent }}）</span>
                <button type="button" class="global-ai-route-btn" @click="openFullWorkspace">
                  前往 AI 工作台办理 →
                </button>
              </div>
            </div>
          </div>
        </template>

        <div v-if="working" class="global-ai-status" role="status">
          <span class="global-ai-spinner" aria-hidden="true" />
          <span>{{ working }}…</span>
        </div>
      </div>

      <form class="global-ai-composer" @submit.prevent="sendPrompt()">
        <textarea
          ref="inputEl"
          v-model="input"
          rows="2"
          placeholder="例如：把客户档案链接调出来讲怎么用 / 把某某客户联系人改成张总 / 帮我买 2 套软件去付款…"
          :disabled="isStreaming"
          @keydown="onKeydown"
        />
        <div class="global-ai-composer-foot">
          <span class="global-ai-tip">敏感下单/财务操作需人工确认</span>
          <div class="global-ai-composer-btns">
            <button v-if="isStreaming" type="button" class="global-ai-stop-btn" @click="stopGeneration">停止</button>
            <button v-else type="submit" class="global-ai-send-btn" :disabled="!input.trim()">发送</button>
          </div>
        </div>
      </form>
    </aside>
  </div>
</template>

<style scoped>
.global-ai-root {
  position: fixed;
  right: 22px;
  bottom: 22px;
  z-index: 1200;
}

.global-ai-fab {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 46px;
  padding: 0 18px 0 14px;
  border: 1px solid rgba(15, 98, 254, 0.28);
  border-radius: 999px;
  background: linear-gradient(135deg, #0f62fe 0%, #2563eb 100%);
  color: #ffffff;
  font-size: 14px;
  font-weight: 600;
  box-shadow: 0 12px 28px rgba(15, 98, 254, 0.34);
  cursor: pointer;
  transition: transform 0.16s ease, box-shadow 0.16s ease;
}

.global-ai-fab:hover {
  transform: translateY(-2px);
  box-shadow: 0 16px 34px rgba(15, 98, 254, 0.42);
}

.global-ai-drawer {
  position: fixed;
  top: 14px;
  right: 14px;
  bottom: 14px;
  width: min(440px, calc(100vw - 24px));
  display: flex;
  flex-direction: column;
  border-radius: 16px;
  border: 1px solid #d0d7de;
  background: #ffffff;
  box-shadow: 0 22px 60px rgba(15, 23, 42, 0.22);
  overflow: hidden;
}

.global-ai-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 12px 14px;
  border-bottom: 1px solid #e5e7eb;
  background: linear-gradient(90deg, #f8fbff 0%, #ffffff 100%);
}

.global-ai-brand {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.global-ai-brand strong {
  display: block;
  font-size: 14px;
  color: #0f172a;
}

.global-ai-brand span {
  display: block;
  font-size: 11.5px;
  color: #64748b;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.global-ai-head-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.global-ai-icon-btn {
  border: 1px solid #e2e8f0;
  border-radius: 7px;
  background: #ffffff;
  color: #334155;
  font-size: 12px;
  padding: 4px 8px;
  cursor: pointer;
}

.global-ai-icon-btn:hover:not(:disabled) {
  background: #f1f5f9;
}

.global-ai-icon-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.global-ai-context-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 14px;
  background: #f1f5f9;
  border-bottom: 1px solid #e2e8f0;
  font-size: 12px;
  color: #334155;
}

.global-ai-ctx-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #16a34a;
  flex-shrink: 0;
}

.global-ai-ctx-text {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.global-ai-ctx-text code {
  font-size: 11px;
  color: #2563eb;
  background: #ffffff;
  border: 1px solid #dbeafe;
  border-radius: 4px;
  padding: 1px 5px;
}

.global-ai-log {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 14px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  background: #fcfdff;
}

.global-ai-empty {
  padding: 10px 4px;
}

.global-ai-empty-title {
  margin: 0 0 6px;
  font-size: 15px;
  font-weight: 700;
  color: #0f172a;
}

.global-ai-empty-sub {
  margin: 0 0 14px;
  font-size: 12.5px;
  line-height: 1.6;
  color: #475569;
}

.global-ai-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.global-ai-chip {
  border: 1px solid #cbd5e1;
  border-radius: 999px;
  background: #ffffff;
  color: #1e293b;
  font-size: 12.5px;
  padding: 6px 12px;
  cursor: pointer;
  transition: border-color 0.14s ease, background-color 0.14s ease;
}

.global-ai-chip:hover {
  border-color: #0f62fe;
  background: #eff6ff;
  color: #0f62fe;
}

.global-ai-msg {
  display: flex;
  flex-direction: column;
}

.global-ai-msg.is-user {
  align-items: flex-end;
}

.global-ai-user-bubble {
  max-width: 86%;
  padding: 9px 13px;
  border-radius: 14px 14px 4px 14px;
  background: #0f62fe;
  color: #ffffff;
  font-size: 13.5px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-word;
}

.global-ai-assistant-body {
  width: 100%;
  font-size: 13.5px;
  line-height: 1.62;
  color: #0f172a;
}

.global-ai-md :deep(.ai-md-p) {
  margin: 0 0 8px;
}

.global-ai-md :deep(.ai-md-p:last-child) {
  margin-bottom: 0;
}

.global-ai-md :deep(.ai-md-list) {
  margin: 4px 0 8px;
  padding-left: 18px;
}

.global-ai-md :deep(.ai-md-h),
.global-ai-md :deep(.ai-md-subh) {
  font-weight: 700;
  margin: 8px 0 4px;
}

.global-ai-route-card {
  margin-top: 8px;
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid #c7d2fe;
  background: #eef2ff;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12.5px;
  color: #3730a3;
}

.global-ai-route-btn {
  border: 0;
  border-radius: 7px;
  background: #4f46e5;
  color: #ffffff;
  font-size: 12px;
  font-weight: 600;
  padding: 6px 10px;
  cursor: pointer;
  white-space: nowrap;
}

.global-ai-status {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: #2563eb;
}

.global-ai-spinner {
  width: 13px;
  height: 13px;
  border-radius: 50%;
  border: 2px solid rgba(37, 99, 235, 0.25);
  border-top-color: #2563eb;
  animation: global-ai-spin 0.8s linear infinite;
}

@keyframes global-ai-spin {
  to { transform: rotate(360deg); }
}

.global-ai-composer {
  border-top: 1px solid #e5e7eb;
  padding: 10px 12px;
  background: #ffffff;
}

.global-ai-composer textarea {
  width: 100%;
  resize: none;
  border: 1px solid #cbd5e1;
  border-radius: 10px;
  padding: 8px 10px;
  font-size: 13px;
  line-height: 1.45;
  font-family: inherit;
  outline: none;
  box-sizing: border-box;
}

.global-ai-composer textarea:focus {
  border-color: #0f62fe;
  box-shadow: 0 0 0 3px rgba(15, 98, 254, 0.12);
}

.global-ai-composer-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 8px;
}

.global-ai-tip {
  font-size: 11.5px;
  color: #64748b;
}

.global-ai-send-btn {
  border: 0;
  border-radius: 8px;
  background: #0f62fe;
  color: #ffffff;
  font-size: 12.5px;
  font-weight: 600;
  padding: 6px 14px;
  cursor: pointer;
}

.global-ai-send-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.global-ai-stop-btn {
  border: 1px solid #fca5a5;
  border-radius: 8px;
  background: #fef2f2;
  color: #b91c1c;
  font-size: 12.5px;
  font-weight: 600;
  padding: 6px 12px;
  cursor: pointer;
}
</style>
