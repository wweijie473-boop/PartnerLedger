<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { currentWorkspaceModel } from '../auth-session.js'
import { UiBadge, UiButton, UiIcon } from '../ui/index.js'
import { copyText } from '../ui/clipboard.js'
import AiApprovalDialog from './AiApprovalDialog.vue'
import AiActionCards from './AiActionCards.vue'
import AiBrandMark from './AiBrandMark.vue'
import AiWorkspaceActions from './AiWorkspaceActions.vue'
import { handleAiLinkClick, navigateInternalPath } from './aiActionHelper.js'
import { formatBubbleHtml } from './aiMarkdown.js'
import { buildMorningBriefing } from './aiMorningBriefing.js'
import { shouldSendOnEnter, useAiWorkspacePreferences } from './aiWorkspacePreferences.js'
import { ACCEPTED_ATTACHMENT_TYPES, useAiAttachment } from './useAiAttachment.js'
import { useAiComposerDrafts } from './useAiComposerDrafts.js'
import { skillShortcuts as allShortcuts, useAiConversation, workspaceSkills } from './useAiConversation.js'
import { canUseDealerSkill } from './aiSkillCatalog.js'
import { useVoiceInput } from './useVoiceInput.js'

const props = defineProps({
  request: Function,
  organizationId: String,
  userId: String,
  memberRole: { type: String, required: true },
  organizationName: { type: String, default: '' },
  initialProject: { type: String, default: '' },
  badges: { type: Object, default: null },
})
const emit = defineEmits(['open-project', 'open-projects', 'open-opportunity', 'navigate'])

const skillShortcuts = computed(() => allShortcuts.filter(skill => canUseDealerSkill(props.memberRole, skill.id)))
const log = ref(null)
const composerInput = ref(null)
const workspaceActions = ref(null)
const skillPopoverRef = ref(null)
const skillTopBtnRef = ref(null)
const skillPlusBtnRef = ref(null)
const skillsExpanded = ref(false)
const sidebarCollapsed = ref(false)
const mobileSidebarOpen = ref(false)
const searchOpen = ref(false)
const sessionQuery = ref('')
const copiedUrl = ref('')
const copiedTurn = ref(null)
const showScrollBottom = ref(false)

const { theme, enterSends, setTheme, setEnterSends } = useAiWorkspacePreferences()
const modelLabel = ref(currentWorkspaceModel()?.model ?? '')

function onProseClick(event) {
  handleAiLinkClick(event, 'dealer', (view, params) => emit('navigate', view, params))
}

function handleWorkspaceSiteAction(action) {
  if (action?.type === 'navigate' && action.auto_open && action.path) {
    navigateInternalPath(action.path, 'dealer', (view, params) => emit('navigate', view, params))
  }
}

const {
  input, turns, sessions, activeSessionId, projects, selectedId, selectedProject, inquiryProjects,
  loadingProjects, projectError, working, isStreaming, approval, approvalOpen, approvalError, pendingWrite, recoveryError,
  inquiryStepsPreview, applyMarkupToApproval, refreshApprovalMatches, refreshVisitPreview, formatMoneyCents,
  startNewSession, switchSession, renameSession, deleteSession, stopGeneration,
  loadProjects, dispatch, fillManually, closeApproval, reopenApproval, declineApproval, approve, reviewSavedDraft, recoverWrite,
} = useAiConversation(props, log, { onSiteAction: handleWorkspaceSiteAction })

const {
  starting, recording, transcribing, autoSending, waveformBars, voiceError,
  startVoice, finishVoice, sendVoice, cancelVoice,
} = useVoiceInput({
  request: props.request,
  input,
  onReady: () => nextTick(() => composerInput.value?.focus()),
  onSend: () => submitComposer(),
})

const {
  fileInputRef, attachment, extracting, attachmentError, isDragging,
  openFilePicker, clearAttachment, onFileChange, onDragOver, onDragLeave, onDrop, consumePrompt,
} = useAiAttachment({
  request: props.request,
  role: 'dealer',
  onReady: () => nextTick(() => composerInput.value?.focus()),
})

useAiComposerDrafts({ sessions, activeSessionId, input, attachment, clearAttachment })

const localBadges = ref({ total: 0, pages: {}, items: [] })
const effectiveBadges = computed(() => props.badges ?? localBadges.value)
const morningBriefing = computed(() => buildMorningBriefing('dealer', effectiveBadges.value, projects.value))

const dormantLoading = ref(false), dormantError = ref('')
const dormantReport = ref(null)
async function scanDormantRadar() {
  if (dormantLoading.value) return
  dormantLoading.value = true
  dormantError.value = ''
  try {
    dormantReport.value = await props.request('/api/ai/insights/dormant-opportunities')
  } catch (cause) {
    dormantError.value = cause.message
  } finally { dormantLoading.value = false }
}

function submitComposer() {
  if (extracting.value || working.value || loadingProjects.value || pendingWrite.value) return
  if (approval.value) { reopenApproval(); return }
  if (attachment.value) {
    const combined = consumePrompt(input.value)
    input.value = ''
    if (combined) dispatch(combined)
    return
  }
  dispatch()
}

const fitLabels = {
  matched: ['符合已知条件', 'success'],
  needs_confirmation: ['待核实', 'warning'],
  mismatch: ['有条件不符', 'danger'],
}
const checkLabels = { met: '符合', unknown: '待核实', missing: '不符' }

const busy = computed(() => Boolean(working.value || approval.value || pendingWrite.value))
const sessionBusy = computed(() => busy.value || loadingProjects.value || extracting.value || starting.value || recording.value || transcribing.value)
const orgLabel = computed(() => props.organizationName || '当前代理商组织')
const activeSession = computed(() => sessions.value.find(item => item.id === activeSessionId.value) ?? sessions.value[0])

const filteredSessions = computed(() => {
  const kw = sessionQuery.value.trim().toLowerCase()
  if (!kw) return sessions.value
  return sessions.value.filter(sess => sess.title.toLowerCase().includes(kw))
})

const projectSessionGroups = computed(() => {
  const byProject = new Map()
  for (const sess of filteredSessions.value) {
    if (!sess.selectedProjectId) continue
    const proj = projects.value.find(item => String(item.id) === String(sess.selectedProjectId))
    const key = String(sess.selectedProjectId)
    if (!byProject.has(key)) {
      byProject.set(key, {
        projectId: key,
        title: proj?.title || `项目 #${key}`,
        sessions: [],
      })
    }
    byProject.get(key).sessions.push(sess)
  }
  return [...byProject.values()]
})

const recentSessions = computed(() =>
  filteredSessions.value.filter(sess => !sess.selectedProjectId),
)

function syncComposerHeight() {
  const el = composerInput.value
  if (!el) return
  el.style.height = 'auto'
  const nextHeight = Math.min(el.scrollHeight, 168)
  el.style.height = nextHeight + 'px'
  el.style.overflowY = el.scrollHeight > 168 ? 'auto' : 'hidden'
}

watch(input, () => nextTick(syncComposerHeight))

function selectSession(id) {
  switchSession(id)
  mobileSidebarOpen.value = false
}

function handleNewSession() {
  startNewSession(Boolean(attachment.value))
  mobileSidebarOpen.value = false
  nextTick(() => composerInput.value?.focus())
}

function toggleSidebar() {
  if (window.matchMedia('(max-width: 860px)').matches) {
    mobileSidebarOpen.value = !mobileSidebarOpen.value
  } else {
    sidebarCollapsed.value = !sidebarCollapsed.value
  }
}

function toggleSearch() {
  searchOpen.value = !searchOpen.value
  if (!searchOpen.value) sessionQuery.value = ''
}

function triggerSkill(skill) {
  skillsExpanded.value = false
  dispatch(skill.prompt)
}

async function copyConfirmLink(url) {
  if (!await copyText(url)) return
  copiedUrl.value = url
  setTimeout(() => { if (copiedUrl.value === url) copiedUrl.value = '' }, 2400)
}

async function copyTurnText(turn) {
  if (!await copyText(turn?.text)) return
  copiedTurn.value = turn
  setTimeout(() => { if (copiedTurn.value === turn) copiedTurn.value = null }, 2000)
}

function onLogScroll() {
  const el = log.value
  if (!el || !turns.value.length) {
    showScrollBottom.value = false
    return
  }
  showScrollBottom.value = el.scrollHeight - el.scrollTop - el.clientHeight > 120
}

function scrollToBottom() {
  if (log.value) {
    log.value.scrollTo({ top: log.value.scrollHeight, behavior: 'smooth' })
  }
}

function handleOutsidePointer(event) {
  if (!skillsExpanded.value) return
  const t = event.target
  if (skillPopoverRef.value?.contains(t) || skillTopBtnRef.value?.contains(t) || skillPlusBtnRef.value?.contains(t)) return
  skillsExpanded.value = false
}

function handleGlobalKeydown(event) {
  if (event.key === 'Escape' && skillsExpanded.value) {
    skillsExpanded.value = false
  }
}

onMounted(async () => {
  document.addEventListener('pointerdown', handleOutsidePointer)
  document.addEventListener('keydown', handleGlobalKeydown)
  if (!props.badges && props.request) {
    try {
      const res = await props.request('/api/workspace/badges')
      if (res && Array.isArray(res.items)) localBadges.value = res
    } catch {}
  }
})

onUnmounted(() => {
  document.removeEventListener('pointerdown', handleOutsidePointer)
  document.removeEventListener('keydown', handleGlobalKeydown)
})

function onEnter(event) {
  if (!shouldSendOnEnter(event, enterSends.value)) return
  event.preventDefault()
  skillsExpanded.value = false
  submitComposer()
}
</script>

<template>
  <section
    class="ai-codex-shell"
    :class="{ 'is-sidebar-collapsed': sidebarCollapsed, 'is-mobile-sidebar-open': mobileSidebarOpen }"
    :data-ai-theme="theme"
    aria-labelledby="ai-workspace-title"
  >
    <div v-if="mobileSidebarOpen" class="ai-sidebar-backdrop" aria-hidden="true" @click="mobileSidebarOpen = false" />

    <aside class="ai-sidebar" aria-label="AI 会话与项目列表">
      <div class="ai-sidebar-top">
        <div class="ai-brand">
          <AiBrandMark :size="20" compact />
          <strong>渠智链 AI</strong>
          <small>代理商</small>
        </div>
        <div class="ai-sidebar-tools">
          <button type="button" class="ai-rail-icon-btn" :aria-pressed="searchOpen" title="搜索历史对话" @click="toggleSearch">
            <UiIcon name="search" :size="15" />
          </button>
          <button type="button" class="ai-rail-icon-btn" title="收起侧栏" @click="toggleSidebar">
            <UiIcon name="sidebar-close" :size="15" />
          </button>
        </div>
      </div>

      <div v-if="searchOpen" class="ai-sidebar-search">
        <input v-model="sessionQuery" type="search" placeholder="筛选历史会话…" aria-label="筛选历史会话" />
      </div>

      <button type="button" class="ai-new-chat-btn" :disabled="sessionBusy" @click="handleNewSession">
        <UiIcon name="new-chat" :size="15" />
        <span>新对话</span>
      </button>

      <div class="ai-sidebar-scroll" aria-label="历史对话列表">
        <template v-if="projectSessionGroups.length">
          <div v-for="group in projectSessionGroups" :key="group.projectId" class="ai-session-group">
            <div class="ai-folder-head">
              <UiIcon name="folder" :size="14" />
              <span>{{ group.title }}</span>
            </div>
            <div v-for="sess in group.sessions" :key="sess.id" class="ai-session-row" :class="{ 'is-active': sess.id === activeSessionId }">
              <button type="button" class="ai-session-btn" :disabled="sessionBusy" @click="selectSession(sess.id)">
                <span>{{ sess.title }}</span>
              </button>
              <button
                v-if="sessions.length > 1 || sess.turns.length"
                type="button"
                class="ai-session-del"
                :disabled="sessionBusy"
                aria-label="删除此对话"
                title="删除此对话"
                @click.stop="workspaceActions?.confirmDelete(sess)"
              >
                <UiIcon name="close" :size="13" />
              </button>
            </div>
          </div>
        </template>

        <div v-if="recentSessions.length" class="ai-session-section">
          <div class="ai-section-label">最近</div>
          <div
            v-for="sess in recentSessions"
            :key="sess.id"
            class="ai-session-row"
            :class="{ 'is-active': sess.id === activeSessionId }"
          >
            <button type="button" class="ai-session-btn" :disabled="sessionBusy" @click="selectSession(sess.id)">
              <span>{{ sess.title }}</span>
            </button>
            <button
              v-if="sessions.length > 1 || sess.turns.length"
              type="button"
              class="ai-session-del"
              :disabled="sessionBusy"
              aria-label="删除此对话"
              title="删除此对话"
              @click.stop="workspaceActions?.confirmDelete(sess)"
            >
              <UiIcon name="close" :size="13" />
            </button>
          </div>
        </div>

        <p v-if="!filteredSessions.length" class="ai-sidebar-empty">未找到匹配对话</p>
      </div>

      <div class="ai-sidebar-foot">
        <span class="ai-org-pill">
          <UiIcon name="dealer" :size="13" />
          <span>{{ orgLabel }}</span>
        </span>
      </div>
    </aside>

    <div class="ai-stage">
      <header class="ai-topbar">
        <div class="ai-topbar-left">
          <button
            type="button"
            class="ai-topbar-icon-btn ai-open-rail-btn"
            aria-label="展开历史会话侧栏"
            title="展开历史会话侧栏"
            @click="toggleSidebar"
          >
            <UiIcon name="sidebar-open" :size="16" />
          </button>
          <button type="button" class="ai-topbar-icon-btn ai-compact-new-chat" aria-label="新对话" title="新对话"
            :disabled="sessionBusy" @click="handleNewSession">
            <UiIcon name="new-chat" :size="16" />
          </button>
          <h1 id="ai-workspace-title" class="ai-topbar-title">{{ turns.length ? (activeSession?.title || 'AI 工作台') : 'AI 工作台' }}</h1>
          <span v-if="selectedProject" class="ai-topbar-project-badge">
            <UiIcon name="folder" :size="12" />
            {{ selectedProject.title }}
          </span>
        </div>

        <div class="ai-topbar-right">
          <button
            ref="skillTopBtnRef"
            type="button"
            class="ai-topbar-pill"
            :aria-expanded="skillsExpanded"
            @click="skillsExpanded = !skillsExpanded"
          >
            <UiIcon name="workflow" :size="14" />
            <span>技能 ({{ skillShortcuts.length }})</span>
          </button>
          <AiWorkspaceActions
            ref="workspaceActions" :theme="theme" :enter-sends="enterSends" :session="activeSession"
            :has-turns="turns.length > 0" :busy="sessionBusy" :request="request" :model-label="modelLabel"
            @update:theme="setTheme" @update:enter-sends="setEnterSends" @rename="renameSession" @delete="deleteSession"
            @model-change="modelLabel = $event"
          />
        </div>
      </header>

      <div ref="log" class="ai-log" :class="{ 'is-empty': !turns.length }" role="log" aria-label="AI 对话记录" @scroll="onLogScroll">
        <div v-if="!turns.length" class="ai-empty-hero">
          <div class="ai-hero-emblem">
            <AiBrandMark :size="48" interactive />
          </div>
          <h2 class="ai-empty-title">今天想推进哪项业务？</h2>
          <p class="ai-empty-sub">自由提问分析客户与经营台账，支持拖拽上传需求文档/图片，一键打包审批执行。</p>

          <section v-if="morningBriefing.length" class="ai-morning-briefing" aria-label="AI 智能晨报待办建议">
            <div class="ai-briefing-head">
              <span class="ai-briefing-badge">
                <UiIcon name="zap" :size="13" />
                <span>今日优先待办建议</span>
              </span>
              <small>实时同步跨端台账</small>
            </div>
            <div class="ai-briefing-list">
              <button
                v-for="item in morningBriefing"
                :key="item.id"
                type="button"
                class="ai-briefing-item"
                :disabled="loadingProjects || !!working || !!pendingWrite"
                @click="dispatch(item.prompt)"
              >
                <span class="ai-briefing-desc">{{ item.description }}</span>
                <span class="ai-briefing-cta">
                  <span>{{ item.actionLabel }}</span>
                  <UiIcon name="forward" :size="13" />
                </span>
              </button>
            </div>
          </section>

          <section v-if="dormantReport || dormantError" class="ai-morning-briefing" aria-label="AI 沉睡商机雷达结果">
            <div class="ai-briefing-head">
              <span class="ai-briefing-badge">
                <UiIcon name="zap" :size="13" />
                <span>沉睡商机主动扫描</span>
              </span>
              <small>{{ dormantReport?.summary || dormantError }}</small>
            </div>
            <div v-if="dormantReport?.items?.length" class="ai-briefing-list">
              <button
                v-for="clue in dormantReport.items.slice(0, 5)"
                :key="clue.id"
                type="button"
                class="ai-briefing-item"
                :disabled="loadingProjects || !!working || !!pendingWrite"
                @click="dispatch(clue.draft_prompt)"
              >
                <span class="ai-briefing-desc">
                  <strong>[{{ clue.signal_label }}] {{ clue.customer }}</strong> · {{ clue.recommended_action }}
                </span>
                <span class="ai-briefing-cta">
                  <span>AI 推进</span>
                  <UiIcon name="forward" :size="13" />
                </span>
              </button>
            </div>
          </section>

          <div class="ai-starter-chips">
            <button
              v-if="selectedProject && selectedProject.actions?.includes('submitInquiry')"
              type="button"
              class="ai-starter-chip is-accent"
              :disabled="loadingProjects || !!working || !!pendingWrite"
              @click="dispatch('请根据当前项目的采购需求整理字段并准备询价草稿')"
            >
              <UiIcon name="ai" :size="14" />
              <span>整理当前项目需求</span>
            </button>
            <button
              v-else
              type="button"
              class="ai-starter-chip is-accent"
              :disabled="loadingProjects || !!working || !!pendingWrite"
              @click="dispatch('帮我梳理名下客户档案，并分析近期最容易成交续费或增购的客户')"
            >
              <UiIcon name="ai" :size="14" />
              <span>分析客户与续费机会</span>
            </button>
            <button
              type="button"
              class="ai-starter-chip"
              :disabled="dormantLoading || loadingProjects || !!working || !!pendingWrite"
              @click="scanDormantRadar"
            >
              <UiIcon name="zap" :size="14" />
              <span>{{ dormantLoading ? '正在扫描台账…' : '扫描沉睡商机' }}</span>
            </button>
            <a href="/tables" class="ai-starter-chip" style="text-decoration: none">
              <UiIcon name="catalog" :size="14" />
              <span>AI 选型表与盖章工作台</span>
            </a>
            <button
              v-for="skill in skillShortcuts.slice(1, 5)"
              :key="skill.id"
              type="button"
              class="ai-starter-chip"
              :disabled="loadingProjects || !!working || !!pendingWrite"
              @click="triggerSkill(skill)"
            >
              <UiIcon :name="skill.icon" :size="14" />
              <span>{{ skill.label }}</span>
            </button>
            <button
              type="button"
              class="ai-starter-chip"
              :disabled="loadingProjects || !!working || !!pendingWrite"
              @click="dispatch('帮我查一下当前项目进展')"
            >
              <UiIcon name="activity" :size="14" />
              <span>查看项目进展</span>
            </button>
          </div>
        </div>

        <div v-else class="ai-stream-column">
          <div v-for="turn in turns" :key="turn.id" class="ai-turn" :class="{ 'is-user': turn.role === 'user' }">
            <template v-if="turn.role === 'user'">
              <div class="ai-user-bubble">{{ turn.text }}</div>
            </template>
            <template v-else>
              <div class="ai-assistant-row">
                <div class="ai-assistant-badge" aria-hidden="true"><AiBrandMark :size="18" compact /></div>
                <div class="ai-turn-content">
                  <div class="ai-prose" :class="{ 'is-streaming': turn.streaming }" @click="onProseClick" v-html="formatBubbleHtml(turn.text)" />

                  <AiActionCards
                    v-if="turn.siteActions?.length"
                    :actions="turn.siteActions"
                    role="dealer"
                    :request="request"
                    @navigate="(view, params) => emit('navigate', view, params)"
                    @refresh="loadProjects"
                  />

                  <button
                    v-if="turn.manualSource"
                    type="button"
                    class="ai-action-chip"
                    :disabled="busy"
                    @click="fillManually(turn.manualSource, turn.fallbackIntent)"
                  >
                    <UiIcon name="permission" :size="14" />
                    <span>手工打开审批单继续办理</span>
                  </button>

                  <ul v-if="turn.stepsLog?.length" class="ai-executed-steps" aria-label="已自动完成的步骤">
                    <li v-for="(stepLabel, idx) in turn.stepsLog" :key="idx">
                      <UiIcon name="check" :size="13" />
                      <span>{{ stepLabel }}</span>
                    </li>
                  </ul>

                  <div v-if="turn.approval" class="ai-result">
                    <div class="ai-result-head">
                      <strong>{{ turn.approval.title }}</strong>
                      <UiBadge :tone="approval === turn.approval ? 'warning' : 'neutral'">
                        {{ approval === turn.approval ? '待人工审批' : '审批已结束' }}
                      </UiBadge>
                    </div>
                    <button v-if="approval === turn.approval" type="button" class="ai-action-chip is-primary" @click="reopenApproval">
                      <UiIcon name="permission" :size="14" />
                      <span>打开审批弹窗</span>
                    </button>
                  </div>

                  <div v-if="turn.matches?.length" class="ai-results">
                    <article v-for="item in turn.matches" :key="item.product.id" class="ai-result">
                      <div class="ai-result-head">
                        <strong>{{ item.product.name }} {{ item.product.version }}</strong>
                        <UiBadge :tone="fitLabels[item.status]?.[1]">{{ fitLabels[item.status]?.[0] ?? '待核实' }}</UiBadge>
                      </div>
                      <ul v-if="item.checks?.length" class="ai-checks">
                        <li v-for="(check, index) in item.checks" :key="index">
                          <span :data-check="check.status">{{ checkLabels[check.status] }}</span>
                          <span>{{ check.value ? check.value + ' · ' : '' }}{{ check.detail }}</span>
                        </li>
                      </ul>
                      <details v-if="item.sources?.length">
                        <summary>查看厂商资料</summary>
                        <div v-for="source in item.sources" :key="source.title + source.reference" class="ai-source">
                          <strong>{{ source.title }}</strong> · {{ source.reference }}<p>{{ source.excerpt }}</p>
                        </div>
                      </details>
                    </article>
                  </div>

                  <article v-if="turn.draft" class="ai-result">
                    <div class="ai-result-head">
                      <strong>询价草稿 <template v-if="turn.product">· {{ turn.product.name }}</template></strong>
                      <UiBadge tone="success">已保存</UiBadge>
                    </div>
                    <p>{{ turn.draft.summary }}</p>
                    <div class="ai-prompts">
                      <button type="button" class="ai-action-chip" @click="emit('open-project', turn.draft.projectId)">
                        <span>打开项目</span>
                        <UiIcon name="open-detail" :size="13" />
                      </button>
                      <button type="button" class="ai-action-chip is-primary" :disabled="busy" @click="reviewSavedDraft(turn)">
                        <UiIcon name="permission" :size="13" />
                        <span>审批发送询价</span>
                      </button>
                    </div>
                  </article>

                  <article v-if="turn.project" class="ai-result">
                    <div class="ai-result-head">
                      <strong>{{ turn.project.title }}</strong>
                      <UiBadge tone="info">{{ turn.project.stageLabel }}</UiBadge>
                    </div>
                    <p v-if="turn.project.order?.id">正式订单号：{{ turn.project.order.id }}</p>
                    <p v-if="turn.project.nextStep">下一步：{{ turn.project.nextStep }}</p>
                    <button type="button" class="ai-action-chip" @click="emit('open-project', turn.project.id)">
                      <span>打开项目</span>
                      <UiIcon name="open-detail" :size="13" />
                    </button>
                  </article>

                  <article v-if="turn.opportunityLink" class="ai-result">
                    <div class="ai-result-head">
                      <strong>团队附加商机</strong>
                      <UiBadge tone="success">已沉淀</UiBadge>
                    </div>
                    <p>{{ turn.opportunityLink.note }}</p>
                    <div class="ai-prompts">
                      <button type="button" class="ai-action-chip" @click="emit('open-opportunity', turn.opportunityLink.id, turn.opportunityLink.projectId)">
                        <span>打开商机拾遗</span>
                        <UiIcon name="open-detail" :size="13" />
                      </button>
                      <button v-if="turn.opportunityLink.projectId" type="button" class="ai-action-chip" @click="emit('open-project', turn.opportunityLink.projectId)">
                        <span>查看关联主项目</span>
                      </button>
                    </div>
                  </article>

                  <article v-if="turn.customersCard" class="ai-result ai-data-card">
                    <ul class="ai-entity-list">
                      <li v-for="cust in turn.customersCard.items.slice(0, 12)" :key="cust.id">
                        <div class="ai-result-head">
                          <strong>{{ cust.name }}</strong>
                          <UiBadge :tone="cust.linked ? 'success' : cust.prospect ? 'warning' : 'info'">
                            {{ cust.linked ? '已关联' : cust.prospect ? '潜在客户' : '直购客户' }}
                          </UiBadge>
                        </div>
                        <small class="ai-entity-meta">联系人：{{ cust.contact || '未填写' }}<template v-if="cust.note"> · {{ cust.note }}</template></small>
                      </li>
                    </ul>
                    <div class="ai-prompts">
                      <button type="button" class="ai-action-chip" @click="emit('navigate', 'customers')">
                        <span>打开客户档案</span>
                        <UiIcon name="open-detail" :size="13" />
                      </button>
                      <button type="button" class="ai-action-chip" @click="emit('navigate', 'assisted')">
                        <span>去代客下单</span>
                      </button>
                    </div>
                  </article>

                  <article v-if="turn.operationsCard" class="ai-result ai-data-card">
                    <div class="ai-mini-metrics">
                      <div><span>客户档案</span><strong>{{ turn.operationsCard.customers }}</strong></div>
                      <div><span>直购订单</span><strong>{{ turn.operationsCard.orders }}</strong></div>
                      <div><span>待结佣金</span><strong>{{ turn.operationsCard.pendingCommissionText }}</strong></div>
                      <div><span>30天内续费</span><strong>{{ turn.operationsCard.renewals30Days }}</strong></div>
                      <div><span>未关闭工单</span><strong>{{ turn.operationsCard.openTickets }}</strong></div>
                    </div>
                    <button type="button" class="ai-action-chip" @click="emit('navigate', 'business-overview')">
                      <span>打开经营看板</span>
                      <UiIcon name="open-detail" :size="13" />
                    </button>
                  </article>

                  <article v-if="turn.projectsList?.length" class="ai-result ai-data-card">
                    <ul class="ai-entity-list">
                      <li v-for="item in turn.projectsList" :key="item.id">
                        <div class="ai-result-head">
                          <strong>{{ item.title }}</strong>
                          <UiBadge :tone="item.isTodo ? 'warning' : 'info'">{{ item.stageLabel }}</UiBadge>
                        </div>
                        <div class="ai-entity-row">
                          <small class="ai-entity-meta">下一步：{{ item.nextStep }}</small>
                          <button type="button" class="ai-action-chip" @click="emit('open-project', item.id)">
                            <span>打开</span>
                            <UiIcon name="open-detail" :size="13" />
                          </button>
                        </div>
                      </li>
                    </ul>
                  </article>

                  <div v-if="turn.chatLinks?.length" class="ai-prompts">
                    <button
                      v-for="link in turn.chatLinks"
                      :key="link.view"
                      type="button"
                      class="ai-action-chip"
                      @click="link.view === 'projects' ? emit('open-projects') : link.view === 'opportunities' ? emit('open-opportunity', '', '') : emit('navigate', link.view)"
                    >
                      <span>{{ link.label }}</span>
                      <UiIcon name="open-detail" :size="13" />
                    </button>
                  </div>

                  <article v-if="turn.navAction" class="ai-result">
                    <div class="ai-prompts">
                      <button type="button" class="ai-action-chip" @click="emit('navigate', turn.navAction.view)">
                        <span>{{ turn.navAction.label }}</span>
                        <UiIcon name="open-detail" :size="13" />
                      </button>
                      <button v-if="turn.navAction.confirmUrl" type="button" class="ai-action-chip" @click="copyConfirmLink(turn.navAction.confirmUrl)">
                        <span>{{ copiedUrl === turn.navAction.confirmUrl ? '确认链接已复制' : '复制客户确认链接' }}</span>
                      </button>
                    </div>
                  </article>

                  <div v-if="!turn.streaming && turn.text" class="ai-turn-toolbar">
                    <button
                      type="button"
                      class="ai-copy-btn"
                      :aria-label="copiedTurn === turn ? '已复制回复' : '复制回复内容'"
                      @click="copyTurnText(turn)"
                    >
                      <UiIcon :name="copiedTurn === turn ? 'check' : 'copy'" :size="12" />
                      <span>{{ copiedTurn === turn ? '已复制' : '复制' }}</span>
                    </button>
                  </div>
                </div>
              </div>
            </template>
          </div>

          <div v-if="working && !turns.some(t => t.streaming)" class="ai-assistant-row ai-thinking-row" role="status">
            <div class="ai-assistant-badge is-pulsing" aria-hidden="true"><AiBrandMark :size="18" compact /></div>
            <div class="ai-thinking-label">
              <span class="ai-shimmer-text">{{ working }}…</span>
            </div>
          </div>
        </div>
      </div>

      <div class="ai-dock">
        <div class="ai-dock-inner">
          <button
            v-if="showScrollBottom"
            type="button"
            class="ai-scroll-bottom-btn"
            aria-label="滚动到最新消息"
            title="回到最新消息"
            @click="scrollToBottom"
          >
            <UiIcon name="arrow-down" :size="15" />
          </button>

          <section v-if="skillsExpanded" ref="skillPopoverRef" class="ai-skill-popover" aria-label="已集成工作流技能">
            <div class="ai-skill-popover-head">
              <strong>选择要调用的业务工作流技能</strong>
              <button type="button" class="ai-rail-icon-btn" aria-label="关闭技能菜单" @click="skillsExpanded = false">
                <UiIcon name="close" :size="14" />
              </button>
            </div>
            <div class="ai-skill-grid">
              <button
                v-for="skill in skillShortcuts"
                :key="skill.id"
                type="button"
                class="ai-skill-card"
                :disabled="loadingProjects || !!working || !!pendingWrite"
                @click="triggerSkill(skill)"
              >
                <span class="ai-skill-card-head">
                  <UiIcon :name="skill.icon" :size="15" />
                  <strong>{{ skill.label }}</strong>
                </span>
                <small>{{ skill.description }}</small>
              </button>
            </div>
          </section>

          <div class="ai-context-strip">
            <div class="ai-context-items">
              <span class="ai-context-chip">
                <UiIcon name="dealer" :size="13" />
                <span>{{ orgLabel }}</span>
              </span>
              <label class="ai-context-select-wrap">
                <UiIcon name="folder" :size="13" />
                <span class="ai-context-select-label" aria-hidden="true">
                  {{ selectedProject ? `${selectedProject.title} · ${selectedProject.id}` : '选择项目（自动识别）' }}
                </span>
                <UiIcon name="chevron-down" :size="12" class="ai-context-chevron" />
                <select
                  v-model="selectedId"
                  aria-label="项目上下文"
                  class="ai-context-native-select"
                  :disabled="!!working || !!approval || loadingProjects"
                >
                  <option value="">选择项目（自动识别）</option>
                  <option v-for="project in projects" :key="project.id" :value="project.id">
                    {{ project.title }} · {{ project.id }}
                  </option>
                </select>
              </label>
            </div>

            <div v-if="working" class="ai-working-inline" role="status">
              <UiIcon name="loading" :size="13" class="ai-spin" />
              <span>{{ working }}…</span>
            </div>
            <div v-else-if="projectError" class="ai-context-error" role="status">
              <span>{{ projectError }}</span>
              <button type="button" :disabled="loadingProjects" @click="loadProjects">重试</button>
            </div>
          </div>

          <form
            class="ai-composer-pod"
            :class="{ 'is-voice-mode': recording || transcribing, 'is-drag-over': isDragging }"
            @dragover="onDragOver"
            @dragleave="onDragLeave"
            @drop="onDrop"
            @submit.prevent="submitComposer"
          >
            <input
              ref="fileInputRef"
              type="file"
              class="ai-hidden-file"
              :accept="ACCEPTED_ATTACHMENT_TYPES"
              aria-label="上传需求文档或图片附件"
              @change="onFileChange"
            />
            <template v-if="recording || transcribing">
              <div class="ai-voice-capsule" role="status" :aria-label="transcribing ? '正在转写语音' : '正在录音'">
                <button
                  type="button"
                  class="ai-voice-circle-btn is-cancel"
                  aria-label="取消录音"
                  title="取消录音"
                  @click="cancelVoice"
                >
                  <UiIcon name="close" :size="16" />
                </button>

                <div class="ai-waveform-track" :class="{ 'is-transcribing': transcribing }" aria-hidden="true">
                  <span
                    v-for="(lvl, idx) in waveformBars"
                    :key="idx"
                    class="ai-wave-bar"
                    :class="{ 'is-active': lvl > 0.02 }"
                    :style="{ height: `${lvl > 0.02 ? Math.round(4 + lvl * 22) : 2}px` }"
                  />
                </div>

                <div class="ai-voice-actions">
                  <button
                    type="button"
                    class="ai-voice-circle-btn is-stop"
                    aria-label="完成说词并转写"
                    title="停止录音并转为文字编辑"
                    :disabled="transcribing"
                    @click="finishVoice"
                  >
                    <UiIcon v-if="transcribing && !autoSending" name="loading" :size="15" class="ai-spin" />
                    <span v-else class="ai-stop-square" aria-hidden="true" />
                  </button>
                  <button
                    type="button"
                    class="ai-voice-circle-btn is-send"
                    aria-label="完成录音并直接发送"
                    title="停止录音并直接发送"
                    :disabled="transcribing"
                    @click="sendVoice"
                  >
                    <UiIcon v-if="transcribing && autoSending" name="loading" :size="15" class="ai-spin" />
                    <UiIcon v-else name="send-up" :size="16" />
                  </button>
                </div>
              </div>
            </template>

            <template v-else>
              <p v-if="voiceError" class="ai-voice-error" role="alert">{{ voiceError }}</p>
              <p v-if="attachmentError" class="ai-voice-error" role="alert">{{ attachmentError }}</p>
              <div v-if="extracting" class="ai-attachment-pill is-loading" role="status">
                <UiIcon name="loading" :size="14" class="ai-spin" />
                <span>正在解析附件内容…</span>
              </div>
              <div v-else-if="attachment" class="ai-attachment-pill" role="status">
                <UiIcon name="attach" :size="14" />
                <strong>{{ attachment.filename }}</strong>
                <small>已提取 {{ attachment.charCount }} 字</small>
                <button type="button" class="ai-attachment-remove" aria-label="移除附件" @click="clearAttachment">
                  <UiIcon name="close" :size="13" />
                </button>
              </div>
              <div v-if="pendingWrite && !working" class="ai-recovery-banner" role="status">
                <span>上次工作流结果待确认。{{ recoveryError }}</span>
                <UiButton compact :disabled="!!working" @click="recoverWrite">用原请求确认结果</UiButton>
              </div>

              <textarea
                ref="composerInput"
                v-model="input"
                aria-label="给渠道业务助手发消息"
                rows="1"
                maxlength="2000"
                placeholder="随心输入业务指令、拖拽上传需求文档/截图，或点击右侧语音输入…"
                :disabled="!!pendingWrite"
                @keydown.enter="onEnter"
              />

              <div class="ai-composer-bar">
                <div class="ai-composer-left">
                  <button
                    ref="skillPlusBtnRef"
                    type="button"
                    class="ai-plus-trigger"
                    :aria-expanded="skillsExpanded"
                    title="打开业务工作流技能面板"
                    @click="skillsExpanded = !skillsExpanded"
                  >
                    <UiIcon name="add" :size="15" />
                  </button>
                  <button
                    type="button"
                    class="ai-attach-trigger"
                    aria-label="上传附件"
                    title="上传文档或截图提取需求（支持 Word/Excel/TXT/图片）"
                    :disabled="extracting || !!working || !!pendingWrite"
                    @click="openFilePicker"
                  >
                    <UiIcon name="attach" :size="15" />
                  </button>
                  <span class="ai-guard-badge">
                    <UiIcon name="shield-check" :size="13" />
                    <span>弹窗审批执行</span>
                  </span>
                </div>

                <div class="ai-composer-right">
                  <span class="ai-model-label" :title="modelLabel || undefined">{{ modelLabel ? `自定义 API · ${modelLabel}` : '平台双层保障 · 自动切换' }}</span>
                  <button
                    type="button"
                    class="ai-mic-btn"
                    aria-label="语音输入"
                    title="语音输入"
                    :disabled="!!working || loadingProjects || !!pendingWrite"
                    @click="startVoice"
                  >
                    <UiIcon name="mic" :size="15" />
                  </button>
                  <button
                    v-if="isStreaming"
                    type="button"
                    class="ai-stop-gen-btn"
                    aria-label="停止生成"
                    title="停止生成回答"
                    @click="stopGeneration"
                  >
                    <span class="ai-stop-square" aria-hidden="true" />
                  </button>
                  <button
                    v-else
                    type="submit"
                    class="ai-send-btn"
                    aria-label="发送"
                    title="发送消息"
                    :disabled="(!input.trim() && !attachment) || extracting || !!working || loadingProjects || !!pendingWrite"
                  >
                    <UiIcon name="send-up" :size="16" />
                  </button>
                </div>
              </div>
            </template>
          </form>
        </div>
      </div>
    </div>

    <AiApprovalDialog
      :open="approvalOpen"
      :approval="approval"
      :error="approvalError"
      :working="working"
      :projects="projects"
      :inquiry-projects="inquiryProjects"
      :skill-labels="workspaceSkills"
      :inquiry-steps-preview="inquiryStepsPreview"
      :format-money-cents="formatMoneyCents"
      @close="closeApproval"
      @decline="declineApproval"
      @approve="approve"
      @refresh-matches="refreshApprovalMatches"
      @apply-markup="applyMarkupToApproval(approval)"
      @refresh-visit="refreshVisitPreview"
      @open-projects="emit('open-projects')"
    />
  </section>
</template>

<style src="./ai-workspace.css"></style>
