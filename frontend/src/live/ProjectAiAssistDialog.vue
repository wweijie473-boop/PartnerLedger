<script setup>
import { computed, ref, shallowRef, watch } from 'vue'
import { ElDialog } from 'element-plus'
import { UiButton } from '../ui/index.js'
import { currentWorkspaceModel } from '../auth-session.js'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  initialTab: { type: String, default: 'translate' },
  project: { type: Object, default: null },
  memberRole: { type: String, default: 'OWNER' },
  request: { type: Function, required: true },
})
const emit = defineEmits(['update:modelValue'])

const isOwner = computed(() => props.memberRole === 'OWNER')
const isEngineer = computed(() => props.memberRole === 'ENGINEER')

const tab = ref('translate')
const mode = ref('customer_to_vendor')
const sourceText = ref('')
const translateBusy = ref(false), translateError = ref(''), copyNotice = ref('')
const translated = shallowRef(null)

const advisorBusy = ref(false), advisorError = ref('')
const advisor = shallowRef(null)

const modeOptions = computed(() => {
  if (isEngineer.value) {
    return [{ id: 'engineer_acceptance_report', label: '实施记录 → 规范验收说明' }]
  }
  return [
    { id: 'customer_to_vendor', label: '客户需求 → 厂商脱敏询价' },
    { id: 'vendor_to_customer', label: '厂商方案 → 客户价值说明' },
    { id: 'engineer_acceptance_report', label: '实施记录 → 规范验收说明' },
  ]
})

watch(() => props.modelValue, open => {
  if (!open) return
  tab.value = props.initialTab === 'advisor' && isOwner.value ? 'advisor' : 'translate'
  mode.value = isEngineer.value ? 'engineer_acceptance_report' : 'customer_to_vendor'
  sourceText.value = props.project?.requirement || props.project?.inquiry?.summary || ''
  translated.value = null
  translateError.value = ''
  copyNotice.value = ''
  advisor.value = null
  advisorError.value = ''
  if (tab.value === 'advisor') loadAdvisor()
})

watch(tab, next => {
  if (next === 'advisor' && !advisor.value && !advisorBusy.value) loadAdvisor()
})

async function runTranslate() {
  const text = sourceText.value.trim()
  if (!text || translateBusy.value) return
  translateBusy.value = true
  translateError.value = ''
  copyNotice.value = ''
  try {
    const provider = currentWorkspaceModel()
    translated.value = await props.request('/api/ai/translate-role-doc', {
      method: 'POST',
      body: {
        mode: mode.value,
        title: props.project?.title || '',
        text,
        ...(provider ? { provider } : {}),
      },
      timeout: 35000,
    })
  } catch (cause) {
    translateError.value = cause.message
  } finally { translateBusy.value = false }
}

async function copyResult() {
  if (!translated.value?.content) return
  try {
    await navigator.clipboard.writeText(translated.value.content)
    copyNotice.value = '已复制到剪贴板。'
  } catch {
    copyNotice.value = '请手动选中上方正文复制。'
  }
}

async function loadAdvisor() {
  if (!props.project?.id || !isOwner.value || advisorBusy.value) return
  advisorBusy.value = true
  advisorError.value = ''
  try {
    advisor.value = await props.request(`/api/ai/insights/quote-advisor/${encodeURIComponent(props.project.id)}`)
  } catch (cause) {
    advisorError.value = cause.code === 'channel_quote_required'
      ? '该项目尚未收到厂商渠道底价，收到渠道报价后即可测算三档对客毛利方案。'
      : cause.message
  } finally { advisorBusy.value = false }
}
</script>

<template>
  <ElDialog :model-value="modelValue" title="AI 项目协作参谋" width="min(94vw, 760px)"
    @update:model-value="emit('update:modelValue', $event)">
    <div class="pai-wrap">
      <div class="pai-tabs" role="tablist" aria-label="项目 AI 辅助模式">
        <button type="button" role="tab" :aria-selected="tab === 'translate'" :class="{ active: tab === 'translate' }" @click="tab = 'translate'">
          防泄密跨角色转译
        </button>
        <button v-if="isOwner" type="button" role="tab" :aria-selected="tab === 'advisor'" :class="{ active: tab === 'advisor' }" @click="tab = 'advisor'">
          老板专属 · AI 报价毛利参谋
        </button>
      </div>

      <section v-if="tab === 'translate'" class="pai-panel">
        <div class="pai-modes">
          <label v-for="opt in modeOptions" :key="opt.id" class="pai-mode-chip" :class="{ active: mode === opt.id }">
            <input v-model="mode" type="radio" :value="opt.id">
            <span>{{ opt.label }}</span>
          </label>
        </div>
        <p class="pai-hint">系统会在发送模型前后双重执行规则脱敏，自动剔除客户手机号、邮箱、对客预算或厂商渠道底价等商业敏感信息。</p>
        <textarea v-model="sourceText" rows="5" class="pai-textarea" :disabled="translateBusy"
          placeholder="粘贴客户原始沟通记录、厂商参数清单或现场实施调试记录…"></textarea>
        <div class="pai-actions">
          <UiButton variant="primary" :loading="translateBusy" :disabled="!sourceText.trim()" @click="runTranslate">一键脱敏转译</UiButton>
        </div>
        <p v-if="translateError" class="pai-error" role="alert">{{ translateError }}</p>
        <div v-if="translated" class="pai-output">
          <div class="pai-output-head">
            <strong>{{ translated.title }}</strong>
            <div class="pai-badges">
              <span v-for="tag in translated.redacted_items" :key="tag" class="pai-redacted-tag">已自动脱敏：{{ tag }}</span>
              <span v-if="!translated.redacted_items?.length" class="pai-safe-tag">未检出敏感泄露项</span>
            </div>
          </div>
          <pre class="pai-result-text">{{ translated.content }}</pre>
          <div class="pai-actions">
            <UiButton compact @click="copyResult">复制正文</UiButton>
            <span v-if="copyNotice" class="pai-notice" role="status">{{ copyNotice }}</span>
          </div>
        </div>
      </section>

      <section v-else class="pai-panel">
        <p v-if="advisorBusy" class="pai-hint" role="status">正在结合本组织历史成交记录测算渠道毛利区间…</p>
        <p v-else-if="advisorError" class="pai-error" role="alert">{{ advisorError }}</p>
        <template v-else-if="advisor">
          <div class="pai-advisor-meta">
            <span>厂商渠道底价：<strong>¥{{ advisor.channel_cost_yuan }}</strong></span>
            <span>参考基准：<strong>{{ advisor.basis === 'org_history' ? `本组织 ${advisor.history_samples} 笔历史成交（中位毛利率 ${advisor.margin_median_pct}%）` : '行业参考基准（暂缺历史成交样本）' }}</strong></span>
          </div>
          <div v-if="advisor.warnings?.length" class="pai-warnings" role="alert">
            <p v-for="(warn, idx) in advisor.warnings" :key="idx">⚠ {{ warn }}</p>
          </div>
          <div class="pai-tiers">
            <article v-for="tier in advisor.tiers" :key="tier.key" class="pai-tier-card" :class="{ recommended: tier.key === 'balanced' }">
              <header>
                <strong>{{ tier.label }}</strong>
                <span class="pai-tier-markup">加价 {{ tier.markup_percent }}%</span>
              </header>
              <div class="pai-tier-price">¥{{ tier.sales_yuan }}</div>
              <div class="pai-tier-profit">预计毛利 ¥{{ tier.profit_yuan }}（毛利率 {{ tier.margin_percent }}%）</div>
              <p class="pai-tier-pitch">{{ tier.pitch }}</p>
            </article>
          </div>
        </template>
      </section>
    </div>
  </ElDialog>
</template>

<style scoped>
.pai-wrap { display:grid; gap:14px; }
.pai-tabs { display:flex; gap:8px; flex-wrap:wrap; border-bottom:1px solid var(--ui-border, #d8dee6); padding-bottom:10px; }
.pai-tabs button { padding:6px 12px; border:1px solid var(--ui-border, #d8dee6); border-radius:6px; background:var(--ui-surface, #fff); cursor:pointer; font-size:13px; }
.pai-tabs button.active { background:#0f62fe; color:#fff; border-color:#0f62fe; }
.pai-panel { display:grid; gap:10px; }
.pai-modes { display:flex; gap:8px; flex-wrap:wrap; }
.pai-mode-chip { display:inline-flex; align-items:center; gap:6px; padding:5px 10px; border:1px solid var(--ui-border, #d8dee6); border-radius:999px; font-size:12px; cursor:pointer; }
.pai-mode-chip.active { border-color:#0f62fe; background:rgba(15, 98, 254, 0.08); color:#0f62fe; font-weight:600; }
.pai-hint { margin:0; font-size:12px; color:#526173; }
.pai-textarea { width:100%; padding:10px; border:1px solid var(--ui-border, #cbd5e1); border-radius:6px; font:inherit; resize:vertical; }
.pai-actions { display:flex; align-items:center; gap:10px; }
.pai-error { margin:0; color:#c62828; font-size:13px; }
.pai-notice { font-size:12px; color:#0f62fe; }
.pai-output { display:grid; gap:8px; padding:12px; border:1px solid #cbd5e1; border-radius:8px; background:#f8fafc; }
.pai-output-head { display:flex; justify-content:space-between; align-items:center; gap:8px; flex-wrap:wrap; }
.pai-badges { display:flex; gap:6px; flex-wrap:wrap; }
.pai-redacted-tag { font-size:11px; padding:2px 8px; border-radius:999px; background:#fff3cd; color:#854d0e; border:1px solid #f5d073; }
.pai-safe-tag { font-size:11px; padding:2px 8px; border-radius:999px; background:#e6f4ea; color:#137333; }
.pai-result-text { margin:0; white-space:pre-wrap; font:inherit; font-size:13px; line-height:1.55; color:#1b2635; }
.pai-advisor-meta { display:flex; gap:16px; flex-wrap:wrap; font-size:13px; padding:10px 12px; border-radius:8px; background:#f4f7fb; }
.pai-warnings { padding:10px 12px; border-radius:8px; background:#fff7ed; border:1px solid #fed7aa; color:#9a3412; font-size:12px; display:grid; gap:4px; }
.pai-warnings p { margin:0; }
.pai-tiers { display:grid; grid-template-columns:repeat(auto-fit, minmax(200px, 1fr)); gap:10px; }
.pai-tier-card { display:grid; gap:6px; padding:12px; border:1px solid #d8dee6; border-radius:8px; background:#fff; }
.pai-tier-card.recommended { border-color:#0f62fe; box-shadow:0 0 0 1px rgba(15, 98, 254, 0.25); }
.pai-tier-card header { display:flex; justify-content:space-between; align-items:center; font-size:13px; }
.pai-tier-markup { font-size:12px; color:#0f62fe; font-weight:600; }
.pai-tier-price { font-size:20px; font-weight:700; color:#1b2635; }
.pai-tier-profit { font-size:12px; color:#137333; font-weight:500; }
.pai-tier-pitch { margin:0; font-size:12px; color:#526173; line-height:1.45; }
</style>
