<script setup>
import { computed, ref, shallowRef } from 'vue'
import { FileSpreadsheet, Sparkles, Upload } from 'lucide-vue-next'
import { newRequestId } from '../requestId.js'
import { currentWorkspaceModel } from '../auth-session.js'
import { buildSelectionMatrixSheet } from './tableAiTools.js'

const props = defineProps({
  user: { type: Object, required: true },
  request: { type: Function, required: true },
  repository: { type: Object, required: true },
})
const emit = defineEmits(['created'])

const dialog = ref(null), fileInput = ref(null)
const engineer = computed(() => props.user?.member_role === 'ENGINEER')
const owner = computed(() => props.user?.member_role === 'OWNER')

const tab = ref('summary')
const prompt = ref('')
const requirementText = ref('')
const busy = ref(false), creating = ref(false), error = ref(''), statusText = ref('')
const preview = shallowRef(null)

const presets = computed(() => {
  if (engineer.value) {
    return [{ id: 'projects_by_stage', label: '客户项目阶段统计', hint: '按阶段汇总在途与验收项目数（带合计公式）' }]
  }
  return [
    { id: 'orders_by_vendor', label: '按厂商经营对账汇总', hint: owner.value ? '含订单总额、渠道成本、直购佣金与净收益公式' : '按厂商汇总订单笔数与成交总额（带合计公式）' },
    { id: 'orders_by_customer', label: '按客户成交对账汇总', hint: '合并项目采购与厂商直购订单并植入 SUM 公式' },
    { id: 'renewals_summary', label: '年度授权续费跟进表', hint: '按到期日升序汇总剩余天数与回访备注' },
    { id: 'projects_by_stage', label: '客户项目阶段统计', hint: '按项目阶段统计数量与典型客户' },
  ]
})

function open(initialTab = 'summary') {
  tab.value = engineer.value ? 'summary' : initialTab
  error.value = ''
  statusText.value = ''
  preview.value = null
  dialog.value?.showModal()
}

function close() {
  if (!busy.value && !creating.value) dialog.value?.close()
}

async function generateSummary(presetId = 'auto') {
  if (busy.value) return
  busy.value = true
  error.value = ''
  statusText.value = '正在按当前岗位权限聚合业务数据并生成公式表…'
  preview.value = null
  try {
    preview.value = await props.request('/api/ai/tables/assist', {
      method: 'POST',
      body: { preset: presetId, prompt: prompt.value.trim() },
    })
    statusText.value = preview.value.summary || '已生成表格预览，确认后可直接创建并盖章导出。'
  } catch (cause) {
    error.value = cause.message
    statusText.value = ''
  } finally { busy.value = false }
}

async function extractRequirementFile(event) {
  const file = event.target.files?.[0]
  if (!file || busy.value) return
  busy.value = true
  error.value = ''
  statusText.value = `正在解析附件「${file.name}」…`
  try {
    const buffer = await file.arrayBuffer()
    const bytes = new Uint8Array(buffer)
    let binary = ''
    for (let i = 0; i < bytes.length; i += 0x8000) {
      binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
    }
    const result = await props.request('/api/ai/extract-attachment', {
      method: 'POST',
      body: {
        filename: file.name,
        mime_type: file.type || 'application/octet-stream',
        data_base64: btoa(binary),
      },
      timeout: 45000,
    })
    const extracted = (result?.text || '').trim()
    if (!extracted) throw new Error('未能从附件中提取有效文本，请更换清晰图片或文档。')
    requirementText.value = requirementText.value ? `${requirementText.value}\n\n${extracted}` : extracted
    statusText.value = `已从「${file.name}」提取 ${extracted.length} 字需求内容。`
  } catch (cause) {
    error.value = cause.message
    statusText.value = ''
  } finally {
    if (fileInput.value) fileInput.value.value = ''
    busy.value = false
  }
}

function localFallbackParse(text) {
  const modules = ['财务', '库存', '采购', '生产排程', '工序', '质检', '审批', '合同', '文档', 'MES', 'WMS', 'OA']
    .filter(item => text.toUpperCase().includes(item.toUpperCase()))
  const emp = Number(text.match(/(\d+)\s*人/)?.[1]) || null
  const lic = Number(text.match(/(\d+)\s*(?:个|位|名|席)?\s*(?:授权|账号|席位)|(?:授权|席位)\s*[:：]?\s*(\d+)/)?.slice(1).find(Boolean)) || null
  const deploy = ['私有化部署', '私有部署', '本地部署', '云部署', 'SaaS'].find(m => text.includes(m)) || ''
  return {
    enterprise_type: text.includes('制造') ? '制造业' : '',
    employee_count: emp,
    required_modules: modules,
    deployment_mode: deploy === '私有化部署' ? '私有部署' : deploy,
    license_count: lic,
    version: '',
    missing_fields: lic ? [] : ['授权席位数'],
  }
}

async function generateSelectionMatrix() {
  const text = requirementText.value.trim()
  if (!text || busy.value) return
  busy.value = true
  error.value = ''
  preview.value = null
  statusText.value = '正在解析客户采购需求并核对厂商产品知识库…'
  try {
    const provider = currentWorkspaceModel()
    let parsed
    try {
      parsed = await props.request('/api/ai/parse-requirement', {
        method: 'POST',
        body: provider ? { text, provider } : { text },
        timeout: 30000,
      })
    } catch {
      parsed = localFallbackParse(text)
    }
    const matched = await props.request('/api/ai/match-products', {
      method: 'POST',
      body: {
        required_modules: parsed.required_modules || [],
        deployment_mode: parsed.deployment_mode || '',
        license_count: parsed.license_count ?? null,
        version: parsed.version || '',
      },
    })
    const items = Array.isArray(matched?.items) ? matched.items : Array.isArray(matched) ? matched : []
    if (!items.length) throw new Error('目录中暂无已录入知识库的已发布产品，请先在产品目录完善知识库。')
    preview.value = buildSelectionMatrixSheet(text, parsed, items)
    statusText.value = preview.value.description
  } catch (cause) {
    error.value = cause.message
    statusText.value = ''
  } finally { busy.value = false }
}

async function saveAsSheet() {
  if (!preview.value || creating.value) return
  creating.value = true
  error.value = ''
  try {
    const records = preview.value.records.length ? preview.value.records : [preview.value.columns.map(() => '')]
    const created = await props.repository.importCSV({
      requestId: newRequestId(),
      name: preview.value.name,
      rowCount: records.length,
      visibility: 'org_edit',
      columns: preview.value.columns,
      records,
    })
    dialog.value?.close()
    emit('created', created)
  } catch (cause) {
    error.value = cause.message
  } finally { creating.value = false }
}

defineExpose({ open })
</script>

<template>
  <dialog ref="dialog" class="studio-dialog ai-copilot-dialog" aria-labelledby="ai-copilot-title" @cancel.prevent="close">
    <div class="studio-form">
      <div class="copilot-head">
        <h2 id="ai-copilot-title"><Sparkles aria-hidden="true" />AI 表格副驾驶</h2>
        <div v-if="!engineer" class="copilot-tabs" role="tablist" aria-label="AI 建表模式">
          <button type="button" role="tab" :aria-selected="tab === 'summary'" :class="{ active: tab === 'summary' }" @click="tab = 'summary'; preview = null; error = ''">
            一句话生成公式对账表
          </button>
          <button type="button" role="tab" :aria-selected="tab === 'matrix'" :class="{ active: tab === 'matrix' }" @click="tab = 'matrix'; preview = null; error = ''">
            需求文档 → 选型偏离应答表
          </button>
        </div>
      </div>

      <template v-if="tab === 'summary'">
        <p class="copilot-desc">按当前账号岗位权限读取真实业务台账，自动植入 <code>SUM</code> / 净收益公式，创建后可直接盖透明公章导出 Excel 或打印。</p>
        <div class="copilot-presets">
          <button v-for="item in presets" :key="item.id" type="button" class="copilot-preset-card" :disabled="busy || creating" @click="generateSummary(item.id)">
            <strong>{{ item.label }}</strong>
            <span>{{ item.hint }}</span>
          </button>
        </div>
        <form class="copilot-prompt-row" @submit.prevent="generateSummary('auto')">
          <input v-model="prompt" type="text" :disabled="busy || creating" placeholder="例如：按厂商汇总订单总额、渠道成本和净毛利，或按项目阶段统计进度">
          <button type="submit" class="studio-primary" :disabled="busy || creating">{{ busy ? '生成中…' : 'AI 生成预览' }}</button>
        </form>
      </template>

      <template v-else>
        <p class="copilot-desc">粘贴客户采购需求，或上传 Word / Excel / 需求截图，AI 提取条件并经确定性规则引擎对照厂商知识库，一键生成可编辑、可盖章导出的《软件选型比选与偏离应答表》。</p>
        <div class="copilot-matrix-tools">
          <input ref="fileInput" type="file" class="sr-only" accept=".docx,.xlsx,.csv,.txt,.md,image/png,image/jpeg" @change="extractRequirementFile">
          <button type="button" :disabled="busy || creating" @click="fileInput?.click()"><Upload aria-hidden="true" />导入需求文档 / 截图</button>
        </div>
        <textarea v-model="requirementText" rows="4" :disabled="busy || creating"
          placeholder="例如：120人制造企业，需要财务、库存、生产排程模块，倾向云部署，约 45 个授权席位…"></textarea>
        <div>
          <button type="button" class="studio-primary" :disabled="busy || creating || !requirementText.trim()" @click="generateSelectionMatrix">
            {{ busy ? '正在匹配知识库…' : '解析并生成选型应答表' }}
          </button>
        </div>
      </template>

      <p v-if="statusText" class="copilot-status" role="status">{{ statusText }}</p>
      <p v-if="error" class="studio-alert" role="alert">{{ error }}</p>

      <section v-if="preview" class="copilot-preview" aria-label="生成表格预览">
        <div class="copilot-preview-bar">
          <strong>{{ preview.name }}</strong>
          <span>{{ preview.records.length }} 行 × {{ preview.columns.length }} 列</span>
        </div>
        <div class="copilot-table-scroll" tabindex="0">
          <table>
            <thead><tr><th v-for="(col, idx) in preview.columns" :key="idx" scope="col">{{ col.label }}</th></tr></thead>
            <tbody>
              <tr v-for="(row, rIdx) in preview.records.slice(0, 10)" :key="rIdx">
                <td v-for="(cell, cIdx) in row" :key="cIdx">{{ cell || '—' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <footer>
        <button type="button" :disabled="busy || creating" @click="close">关闭</button>
        <button v-if="preview" type="button" class="studio-primary" :disabled="creating" @click="saveAsSheet">
          <FileSpreadsheet aria-hidden="true" />{{ creating ? '正在创建表格…' : '创建并打开表格（支持盖章导出）' }}
        </button>
      </footer>
    </div>
  </dialog>
</template>

<style scoped>
.ai-copilot-dialog { width:min(820px, calc(100vw - 24px)); max-height:calc(100dvh - 28px); }
.copilot-head { display:flex; align-items:center; justify-content:space-between; gap:12px; flex-wrap:wrap; }
.copilot-head h2 { display:inline-flex; align-items:center; gap:6px; margin:0; }
.copilot-tabs { display:flex; gap:6px; flex-wrap:wrap; }
.copilot-tabs button { min-height:32px; padding:4px 10px; border-radius:6px; font-size:13px; }
.copilot-tabs button.active { background:var(--ui-brand, #0f62fe); color:#fff; border-color:transparent; }
.copilot-desc { margin:0; font-size:13px; color:var(--ui-ink-muted); }
.copilot-presets { display:grid; grid-template-columns:repeat(auto-fit, minmax(210px, 1fr)); gap:8px; }
.copilot-preset-card { display:grid; gap:3px; text-align:left; padding:10px 12px; border:1px solid var(--ui-border); border-radius:8px; background:var(--ui-surface); }
.copilot-preset-card:hover:not(:disabled) { border-color:var(--ui-brand, #0f62fe); }
.copilot-preset-card strong { font-size:13px; color:var(--ui-ink); }
.copilot-preset-card span { font-size:12px; color:var(--ui-ink-muted); line-height:1.4; }
.copilot-prompt-row { display:flex; gap:8px; flex-wrap:wrap; }
.copilot-prompt-row input { flex:1; min-width:220px; }
.copilot-matrix-tools { display:flex; gap:8px; align-items:center; }
.sr-only { position:absolute; width:1px; height:1px; overflow:hidden; clip-path:inset(50%); }
.copilot-status { margin:0; font-size:13px; color:var(--ui-brand, #0f62fe); }
.copilot-preview { display:grid; gap:6px; }
.copilot-preview-bar { display:flex; justify-content:space-between; align-items:center; font-size:13px; }
.copilot-table-scroll { max-height:34dvh; overflow:auto; border:1px solid var(--ui-border); border-radius:6px; }
.copilot-table-scroll table { width:100%; border-collapse:collapse; font-size:12px; }
.copilot-table-scroll :is(th, td) { padding:6px 8px; border:1px solid var(--ui-border); text-align:left; vertical-align:top; white-space:pre-wrap; }
.copilot-table-scroll th { background:var(--ui-surface-muted); font-weight:600; }
</style>
