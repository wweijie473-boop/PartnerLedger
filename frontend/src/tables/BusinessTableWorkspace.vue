<script setup>
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { Download, FileSpreadsheet, Printer, RefreshCw, Stamp } from 'lucide-vue-next'
import { operations, operationsTime } from '../live/channelOperations.js'
import { readRetailCatalog } from '../live/retailRequest.js'
import { newRequestId } from '../requestId.js'
import DataGrid from './DataGrid.vue'
import SealSettingsDialog from './SealSettingsDialog.vue'
import { reports, businessGrid, businessCSV, downloadBlob, filterRecords, printDocument, todayBeijingDate } from './businessTables.js'

const props = defineProps({
  user: { type: Object, required: true }, request: { type: Function, required: true },
  source: { type: String, required: true }, icon: { type: [Object, Function], required: true },
})
// The parent keys each workspace by source so filters, requests and previews are isolated.
const report = reports[props.source]
const customers = props.source === 'customers'
const engineer = props.user.member_role === 'ENGINEER'
const owner = computed(() => props.user.member_role === 'OWNER')
const printPath = operations + '/customer-print'
const tablePath = operations + '/business-tables/' + props.source
const controller = new AbortController()
const records = shallowRef([]), loading = ref(false), error = ref('')
const columns = shallowRef([])
const emptyFilters = () => ({ search: '', status: '', origin: '', from: '', to: '' })
const form = ref(emptyFilters()), filters = ref(emptyFilters())
const statuses = computed(() => [...new Set(records.value.map(row => row.status).filter(Boolean))])
const origins = computed(() => [...new Set(records.value.map(row => row.origin).filter(Boolean))])
const matching = computed(() => filterRecords(records.value, props.source, filters.value))
const gridSource = computed(() => businessGrid(props.source, columns.value, matching.value))
const gridKey = ref(0)
watch(matching, () => { gridKey.value += 1 })

const printDialog = ref(null), sealDialog = ref(null), printContent = ref(null)
const printError = ref('')
const settings = shallowRef({ has_seal: false, can_stamp: false, seal_preview: '' })
const options = ref([]), stamp = ref(false), previewRows = shallowRef([])
const issued = shallowRef(null), issuing = ref(false), stampLoading = ref(false), printing = ref(false)
let submission
const maxPrintRows = 1000
const fields = computed(() => columns.value.filter(field => options.value.includes(field.key)))
const draftRows = computed(() => previewRows.value.map(row => fields.value.map(field => row[field.key] ?? '')))
const printRows = computed(() => issued.value?.rows ?? draftRows.value)
const printColumns = computed(() => issued.value
  ? issued.value.columns.map(key => columns.value.find(field => field.key === key))
  : fields.value)
const printable = computed(() => fields.value.length > 0 && previewRows.value.length > 0 && previewRows.value.length <= maxPrintRows)
const sealImage = computed(() => {
  if (issued.value) return issued.value.seal ? 'data:image/png;base64,' + issued.value.seal : ''
  if (stamp.value && settings.value.seal_preview) return 'data:image/png;base64,' + settings.value.seal_preview
  return ''
})
const signatureDate = computed(() => issued.value ? todayBeijingDate(new Date(issued.value.created_at)) : todayBeijingDate())

const request = (path, options) => props.request(path, { ...options, signal: controller.signal })
const printRequest = (path, options) => request(printPath + path, options)

onBeforeUnmount(() => controller.abort())
onMounted(loadRecords)

async function readCustomers() {
  const rows = await readRetailCatalog(request, operations + '/customers')
  return rows.map(row => ({ ...row, status: row.linked ? '已关联' : row.prospect ? '潜在客户' : '直购客户' }))
}

async function loadRecords() {
  if (loading.value) return
  loading.value = true
  error.value = ''
  records.value = []
  try {
    let keys = customers ? Object.keys(report.labels) : null
    const rows = customers ? await readCustomers() : await readRetailCatalog(async path => {
      const page = await request(path)
      if (keys && keys.join() !== page.columns.join()) throw new Error('岗位权限已变更，请刷新表格。')
      keys = page.columns
      return page
    }, tablePath)
    columns.value = keys.map(key => ({ key, label: report.labels[key] }))
    records.value = rows
  } catch (cause) { error.value = cause.message }
  finally { loading.value = false }
}

function applyFilters() {
  filters.value = { ...form.value }
}

function resetFilters() {
  form.value = emptyFilters()
  applyFilters()
}

async function openPrint() {
  previewRows.value = matching.value
  options.value = [...report.defaults]
  stamp.value = false
  issued.value = null
  submission = undefined
  printError.value = ''
  stampLoading.value = true
  printDialog.value.showModal()
  if (engineer) { stampLoading.value = false; return }
  try {
    const next = await printRequest('/settings')
    settings.value = next
    // Auto-stamp whenever the organization has uploaded a seal and this role is permitted to use it.
    stamp.value = Boolean(next.can_stamp)
  } catch (cause) {
    settings.value = { has_seal: false, can_stamp: false, seal_preview: '' }
    printError.value = cause.message
  } finally { stampLoading.value = false }
}

async function issue() {
  if (!printable.value || issuing.value || issued.value || stamp.value && !settings.value.can_stamp) return
  const payload = { [customers ? 'customer_ids' : 'ids']: previewRows.value.map(row => row.id), columns: fields.value.map(field => field.key), stamp: stamp.value }
  const key = JSON.stringify(payload)
  if (submission?.key !== key) submission = { key, id: newRequestId() }
  issuing.value = true
  printError.value = ''
  try {
    issued.value = await request((customers ? printPath : tablePath) + '/documents', { method: 'POST', body: { ...payload, request_id: submission.id } })
  } catch (cause) { printError.value = cause.message }
  finally { issuing.value = false }
}

async function print() {
  if (!issued.value || printing.value) return
  printing.value = true
  printError.value = ''
  try { await printDocument(printContent.value, report.title + '-' + issued.value.reference.slice(0, 8)) }
  catch { printError.value = '打印预览无法打开，请重试。' }
  finally { printing.value = false }
}

async function exportXLSX() {
  if (!printable.value || issuing.value || stampLoading.value || stamp.value && !settings.value.can_stamp) return
  issuing.value = true
  printError.value = ''
  try {
    const payload = {
      [customers ? 'customer_ids' : 'ids']: previewRows.value.map(row => row.id),
      columns: fields.value.map(field => field.key),
      stamp: stamp.value,
    }
    const blob = await request((customers ? printPath : tablePath) + '/xlsx', {
      method: 'POST',
      body: payload,
      asBlob: true,
      timeout: 30000,
    })
    downloadBlob(blob, report.title + '.xlsx')
  } catch (cause) { printError.value = cause.message }
  finally { issuing.value = false }
}

async function exportCSV() {
  if (issuing.value || !fields.value.length) return
  issuing.value = true
  printError.value = ''
  try {
    const selected = fields.value
    const ids = previewRows.value.map(row => row.id)
    const rows = []
    if (customers) {
      const fresh = new Map((await readCustomers()).map(row => [row.id, row]))
      for (const id of ids) {
        if (!fresh.has(id)) throw new Error('客户档案已变更，请刷新表格。')
        rows.push(selected.map(field => fresh.get(id)[field.key] ?? ''))
      }
    } else {
      // Recheck the current member's access on every chunk. Only download a complete export.
      for (let i = 0; i < ids.length; i += maxPrintRows) {
        const body = { ids: ids.slice(i, i + maxPrintRows), columns: selected.map(field => field.key) }
        const data = await request(tablePath + '/export', { method: 'POST', body })
        rows.push(...data.rows)
      }
    }
    downloadBlob(new Blob([businessCSV(selected, rows)], { type: 'text/csv;charset=utf-8' }), report.title + '.csv')
  } catch (cause) { printError.value = cause.message }
  finally { issuing.value = false }
}

function openSeal() {
  sealDialog.value?.open()
}
</script>

<template>
  <div class="studio-title">
    <div class="studio-sheet-heading">
      <slot name="sidebar-toggle" />
      <span class="studio-sheet-icon"><component :is="icon" aria-hidden="true" /></span>
      <div><h1>{{ report.title }}</h1><p class="studio-visibility">来自{{ report.description }} · 只读</p></div>
    </div>
    <div class="studio-actions">
      <button v-if="owner" type="button" @click="openSeal"><Stamp aria-hidden="true" />公章设置</button>
      <button type="button" class="studio-primary" :disabled="loading || !matching.length" @click="openPrint">
        <Printer aria-hidden="true" />导出与打印
      </button>
    </div>
  </div>

  <form class="customer-view-filters" @submit.prevent="applyFilters">
    <label>查找{{ report.title.slice(0, 2) }}<input v-model="form.search" type="search" :placeholder="report.placeholder"></label>
    <label v-if="source === 'orders'">订单来源<select v-model="form.origin"><option value="">全部</option><option v-for="item in origins" :key="item">{{ item }}</option></select></label>
    <label>{{ report.status }}<select v-model="form.status"><option value="">全部</option><option v-for="item in statuses" :key="item">{{ item }}</option></select></label>
    <template v-if="report.date">
      <label>{{ report.labels[report.date] }}从<input v-model="form.from" type="date" :max="form.to"></label>
      <label>至<input v-model="form.to" type="date" :min="form.from"></label>
    </template>
    <button type="submit">筛选</button>
    <button type="button" @click="resetFilters">重置</button>
    <button type="button" :disabled="loading" @click="loadRecords"><RefreshCw aria-hidden="true" />刷新</button>
    <span v-if="!loading && !error" role="status">已筛选 {{ matching.length }} / {{ records.length }} 条</span>
  </form>
  <p v-if="error" class="studio-alert" role="alert">{{ error }}</p>
  <p v-if="loading" class="table-message" role="status">正在读取{{ report.title }}…</p>
  <DataGrid v-else-if="matching.length" :key="gridKey" :source="gridSource" read-only studio />
  <div v-else-if="!error" class="studio-empty">没有符合条件的记录。</div>

  <dialog ref="printDialog" class="studio-dialog customer-print-dialog" aria-labelledby="customer-print-title"
    @cancel="issuing && $event.preventDefault()">
    <form class="studio-form" @submit.prevent="issue">
      <h2 id="customer-print-title">{{ issued ? report.title + '打印版' : '导出与打印' }}</h2>
      <template v-if="!issued">
        <fieldset class="customer-print-fields" :disabled="issuing">
          <legend>导出列</legend>
          <label v-for="column in columns" :key="column.key"><input v-model="options" type="checkbox" :value="column.key">{{ column.label }}</label>
        </fieldset>
        <p>当前筛选共 {{ previewRows.length }} 条，单次最多打印或导出 Excel 1,000 条（CSV 不限）。</p>
        <label v-if="settings.can_stamp" class="customer-inline-check">
          <input v-model="stamp" type="checkbox" :disabled="issuing || stampLoading">加盖公司公章（自动落于右下部落款区）
        </label>
        <p v-else-if="stampLoading" role="status">正在检查用章权限…</p>
        <p v-else-if="engineer">实施工程师可生成无章打印版与无章表格。</p>
        <p v-else>{{ settings.has_seal ? '当前账号可生成无章打印版。' : '组织上传公章后，导出 Excel 与打印时将自动盖在右下部落款区。' }}</p>
      </template>
      <div v-if="printColumns.length" class="print-preview-scroll" tabindex="0" aria-label="打印内容预览">
        <section ref="printContent" :style="{ '--preview-width': printColumns.length * 94 + 'px' }" class="customer-print-page">
          <header class="print-heading">
            <h2>{{ report.title }}</h2>
            <p>{{ issued?.organization ?? user.organization.name }}</p>
            <p v-if="issued" class="print-meta">{{ operationsTime(issued.created_at) }} · {{ issued.rows.length }} 条 · 编号 {{ issued.reference }}</p>
          </header>
          <table :aria-label="report.title + '打印预览'">
            <thead><tr><th v-for="column in printColumns" :key="column.key" scope="col">{{ column.label }}</th></tr></thead>
            <tbody><tr v-for="(row, index) in printRows" :key="index">
              <td v-for="(value, column) in row" :key="column">{{ value || '—' }}</td>
            </tr></tbody>
          </table>
          <div class="print-signature">
            <div class="print-signature-block">
              <span class="print-signature-org">{{ issued?.organization ?? user.organization.name }}</span>
              <span class="print-signature-date">{{ signatureDate }}</span>
              <img v-if="sealImage" :src="sealImage" alt="公司公章" class="print-seal-overlay">
              <span v-else-if="stamp && !issued" class="print-seal-placeholder">盖章位置</span>
            </div>
          </div>
        </section>
      </div>
      <p v-if="printError" class="studio-alert" role="alert">{{ printError }}</p>
      <footer>
        <button type="button" :disabled="issuing" @click="printDialog.close()">关闭</button>
        <button v-if="!issued" type="button" :disabled="!fields.length || issuing" @click="exportCSV"><Download aria-hidden="true" />导出 CSV</button>
        <button v-if="!issued" type="button" :disabled="!printable || issuing || stampLoading" @click="exportXLSX"><FileSpreadsheet aria-hidden="true" />导出 Excel</button>
        <button v-if="!issued" type="submit" class="studio-primary" :disabled="!printable || issuing || stampLoading">{{ issuing ? '正在生成…' : '生成打印版' }}</button>
        <button v-else type="button" class="studio-primary" :disabled="printing" @click="print"><Printer aria-hidden="true" />打印 / 保存 PDF</button>
      </footer>
    </form>
  </dialog>

  <SealSettingsDialog v-if="owner" ref="sealDialog" :request="request" :organization-name="user.organization.name"
    @updated="settings = $event" />
</template>

<style scoped>
.customer-view-filters { display:flex; align-items:end; gap:8px; flex-wrap:wrap; margin-bottom:12px; }
.customer-view-filters span { color:var(--ui-ink-muted); align-self:center; font-size:12px; }
.customer-view-filters label { display:grid; gap:3px; font-size:12px; }
.customer-view-filters :is(input, select) { min-width:0; max-width:100%; min-height:34px; padding:5px 8px; border:1px solid var(--ui-border); border-radius:6px; background:var(--ui-surface); color:inherit; }
.customer-view-filters button { min-height:34px; white-space:nowrap; }
.customer-print-dialog { width:min(760px, calc(100vw - 24px)); max-height:calc(100dvh - 28px); }
.customer-print-dialog footer { flex-wrap:wrap; }
.customer-print-fields { display:flex; gap:6px 15px; flex-wrap:wrap; border:1px solid var(--ui-border); border-radius:6px; }
.customer-print-dialog :is(.customer-print-fields label, .customer-inline-check) { display:inline-flex; gap:5px; align-items:center; }
.print-preview-scroll { max-height:42dvh; min-height:90px; overflow:auto; padding:12px; background:var(--ui-surface-muted); border:1px solid var(--ui-border); border-radius:6px; }
.customer-print-page { min-width:var(--preview-width); padding:14px; color:var(--ui-ink); background:var(--ui-surface); }
.customer-print-page .print-heading { margin-bottom:10px; }
.customer-print-page table { min-width:0; table-layout:fixed; }
.customer-print-page :is(th, td) { width:auto; padding:7px; border:1px solid var(--ui-border); white-space:pre-wrap; overflow-wrap:anywhere; vertical-align:top; }
.print-signature { display:flex; justify-content:end; margin-top:16px; }
.print-signature-block { position:relative; min-width:190px; min-height:108px; padding:14px 16px; display:flex; flex-direction:column; justify-content:center; align-items:flex-end; gap:4px; text-align:right; }
.print-signature-org { font-weight:600; color:var(--ui-ink); }
.print-signature-date { font-size:12px; color:var(--ui-ink-muted); }
.print-seal-overlay { position:absolute; right:16px; top:50%; transform:translateY(-50%); width:108px; height:108px; object-fit:contain; mix-blend-mode:multiply; pointer-events:none; }
.print-seal-placeholder { position:absolute; right:16px; top:50%; transform:translateY(-50%); width:96px; height:96px; display:grid; place-items:center; border:1px dashed var(--ui-border-strong); color:var(--ui-ink-muted); font-size:12px; }
@media (max-width:550px) {
  .customer-print-page { padding:6px; }
  .customer-print-page :is(th, td) { padding:4px; font-size:12px; }
}
</style>
