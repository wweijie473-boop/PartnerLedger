<script setup>
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { Download, Printer, RefreshCw, Stamp, Users } from 'lucide-vue-next'
import { operations, operationsTime } from '../live/channelOperations.js'
import { readRetailCatalog } from '../live/retailRequest.js'
import { newRequestId } from '../requestId.js'
import DataGrid from './DataGrid.vue'
import { customerColumns, customerGrid, customerPrintCSV, filterCustomers, printCustomerDocument } from './customerPrint.js'

const props = defineProps({ user: { type: Object, required: true }, request: { type: Function, required: true } })
const owner = computed(() => props.user.member_role === 'OWNER')
const printPath = operations + '/customer-print'
const controller = new AbortController()
const records = shallowRef([]), loading = ref(false), error = ref('')
const search = ref(''), customerType = ref('')
const filters = ref({ search: '', type: '' })
const matching = computed(() => filterCustomers(records.value, filters.value.search, filters.value.type))
const gridSource = computed(() => customerGrid(matching.value))
const gridKey = ref(0)
watch(matching, () => { gridKey.value += 1 })

const printDialog = ref(null), sealDialog = ref(null), printContent = ref(null)
const printError = ref(''), sealError = ref(''), sealNotice = ref('')
const settings = shallowRef({ has_seal: false, can_stamp: false })
const history = shallowRef([])
const options = ref(['name', 'status']), stamp = ref(false), previewRows = shallowRef([])
const issued = shallowRef(null), issuing = ref(false), stampLoading = ref(false), printing = ref(false)
const sealBusy = ref(false), sealFile = ref(null), uploadField = ref(null), confirmRemoval = ref(false)
let submission
const maxPrintRows = 1000
const fields = computed(() => customerColumns.filter(field => options.value.includes(field.key)))
const draftRows = computed(() => previewRows.value.map(row => fields.value.map(field => row[field.key] ?? '')))
const printRows = computed(() => issued.value?.rows ?? draftRows.value)
const printColumns = computed(() => issued.value
  ? issued.value.columns.map(key => customerColumns.find(field => field.key === key))
  : fields.value)
const printable = computed(() => fields.value.length > 0 && previewRows.value.length > 0 && previewRows.value.length <= maxPrintRows)
const sealImage = computed(() => issued.value?.seal ? 'data:image/png;base64,' + issued.value.seal : '')

const request = (path, options) => props.request(path, { ...options, signal: controller.signal })
const printRequest = (path, options) => request(printPath + path, options)

onBeforeUnmount(() => controller.abort())
onMounted(loadCustomers)

async function loadCustomers() {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    records.value = await readRetailCatalog(request, operations + '/customers')
  } catch (cause) { error.value = cause.message }
  finally { loading.value = false }
}

function applyFilters() {
  filters.value = { search: search.value, type: customerType.value }
}

async function openPrint() {
  previewRows.value = matching.value
  options.value = ['name', 'status']
  stamp.value = false
  issued.value = null
  submission = undefined
  printError.value = ''
  stampLoading.value = true
  printDialog.value.showModal()
  try { settings.value = await printRequest('/settings') }
  catch (cause) {
    settings.value = { has_seal: false, can_stamp: false }
    printError.value = cause.message
  } finally { stampLoading.value = false }
}

async function issue() {
  if (!printable.value || issuing.value || issued.value || stamp.value && !settings.value.can_stamp) return
  const payload = { customer_ids: previewRows.value.map(row => row.id), columns: fields.value.map(field => field.key), stamp: stamp.value }
  const key = JSON.stringify(payload)
  if (submission?.key !== key) submission = { key, id: newRequestId() }
  issuing.value = true
  printError.value = ''
  try {
    issued.value = await printRequest('/documents', { method: 'POST', body: { ...payload, request_id: submission.id } })
  } catch (cause) { printError.value = cause.message }
  finally { issuing.value = false }
}

async function print() {
  if (!issued.value || printing.value) return
  printing.value = true
  printError.value = ''
  try { await printCustomerDocument(printContent.value, '客户信息-' + issued.value.reference.slice(0, 8)) }
  catch { printError.value = '打印预览无法打开，请重试。' }
  finally { printing.value = false }
}

function exportCSV() {
  const uri = URL.createObjectURL(new Blob([customerPrintCSV(fields.value.map(field => field.key), draftRows.value)], { type: 'text/csv;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = uri
  link.download = '客户信息.csv'
  link.click()
  setTimeout(() => URL.revokeObjectURL(uri), 1000)
}

async function refreshSeal() {
  const [nextSettings, audit] = await Promise.all([printRequest('/settings'), printRequest('/history')])
  settings.value = nextSettings
  history.value = audit.items
}

async function openSeal() {
  sealFile.value = null
  confirmRemoval.value = false
  sealError.value = ''
  sealNotice.value = ''
  sealBusy.value = true
  sealDialog.value.showModal()
  try { await refreshSeal() }
  catch (cause) { sealError.value = cause.message }
  finally { sealBusy.value = false }
}

async function updateSeal(path, options, message) {
  if (sealBusy.value) return
  sealBusy.value = true
  sealError.value = ''
  sealNotice.value = ''
  try {
    await printRequest(path, options)
    sealNotice.value = message
    sealFile.value = null
    if (uploadField.value) uploadField.value.value = ''
    confirmRemoval.value = false
    await refreshSeal()
  } catch (cause) { sealError.value = cause.message }
  finally { sealBusy.value = false }
}

function uploadSeal() {
  if (!sealFile.value) return
  if (sealFile.value.size > 1024 * 1024) {
    sealError.value = '公章图片不能超过 1 MiB。'
    return
  }
  return updateSeal('/seal', { method: 'PUT', file: sealFile.value }, '公司公章已保存。')
}

function changeSealAccess(event) {
  const checkbox = event.currentTarget
  const allowed = checkbox.checked
  checkbox.checked = settings.value.consultant_can_stamp
  return updateSeal('/settings', { method: 'PUT', body: { consultant_can_stamp: allowed } }, '用章权限已更新。')
}
</script>

<template>
  <div class="studio-title">
    <div class="studio-sheet-heading">
      <slot name="sidebar-toggle" />
      <span class="studio-sheet-icon"><Users aria-hidden="true" /></span>
      <div><h1>客户信息</h1><p class="studio-visibility">来自代理商客户档案 · 只读</p></div>
    </div>
    <div class="studio-actions">
      <button v-if="owner" type="button" @click="openSeal"><Stamp aria-hidden="true" />公章设置</button>
      <button type="button" class="studio-primary" :disabled="loading || !matching.length" @click="openPrint">
        <Printer aria-hidden="true" />导出与打印
      </button>
    </div>
  </div>

  <form class="customer-view-filters" @submit.prevent="applyFilters">
    <label>查找客户<input v-model="search" type="search" placeholder="企业、联系人或备注"></label>
    <label>客户关系<select v-model="customerType"><option value="">全部</option><option>已关联</option><option>潜在客户</option><option>直购客户</option></select></label>
    <button type="submit">筛选</button>
    <button type="button" :disabled="loading" @click="loadCustomers"><RefreshCw aria-hidden="true" />刷新</button>
  </form>
  <p v-if="error" class="studio-alert" role="alert">{{ error }}</p>
  <p v-if="loading" class="table-message" role="status">正在读取客户档案…</p>
  <DataGrid v-else-if="matching.length" :key="gridKey" :source="gridSource" read-only studio />
  <div v-else-if="!error" class="studio-empty">没有符合条件的客户记录。</div>

  <dialog ref="printDialog" class="studio-dialog customer-print-dialog" aria-labelledby="customer-print-title"
    @cancel="issuing && $event.preventDefault()">
    <form class="studio-form" @submit.prevent="issue">
      <h2 id="customer-print-title">{{ issued ? '客户信息打印版' : '导出与打印' }}</h2>
      <template v-if="!issued">
        <fieldset class="customer-print-fields" :disabled="issuing">
          <legend>导出列</legend>
          <label v-for="column in customerColumns" :key="column.key"><input v-model="options" type="checkbox" :value="column.key">{{ column.label }}</label>
        </fieldset>
        <p>当前筛选共 {{ previewRows.length }} 位客户，单次可生成 1,000 位客户的打印版。</p>
        <label v-if="settings.can_stamp" class="customer-inline-check">
          <input v-model="stamp" type="checkbox" :disabled="issuing || stampLoading">加盖公司公章
        </label>
        <p v-else-if="stampLoading" role="status">正在检查用章权限…</p>
        <p v-else>{{ settings.has_seal ? '当前账号可生成无章打印版。' : '组织上传公章后，授权账号可生成带章打印版。' }}</p>
      </template>
      <div v-if="printColumns.length" class="print-preview-scroll" tabindex="0" aria-label="打印内容预览">
        <section ref="printContent" class="customer-print-page">
          <header class="print-heading">
            <h2>客户信息</h2>
            <p>{{ issued?.organization ?? user.organization.name }}</p>
            <p v-if="issued" class="print-meta">{{ operationsTime(issued.created_at) }} · {{ issued.rows.length }} 条 · 编号 {{ issued.reference }}</p>
          </header>
          <table aria-label="打印客户名单">
            <thead><tr><th v-for="column in printColumns" :key="column.key" scope="col">{{ column.label }}</th></tr></thead>
            <tbody><tr v-for="(row, index) in printRows" :key="index">
              <td v-for="(value, column) in row" :key="column">{{ value || '—' }}</td>
            </tr></tbody>
          </table>
          <div v-if="sealImage || stamp && !issued" class="print-seal">
            <span>公司公章</span>
            <img v-if="sealImage" :src="sealImage" alt="公司公章">
            <span v-else class="print-seal-placeholder">盖章位置</span>
          </div>
        </section>
      </div>
      <p v-if="printError" class="studio-alert" role="alert">{{ printError }}</p>
      <footer>
        <button type="button" :disabled="issuing" @click="printDialog.close()">关闭</button>
        <button v-if="!issued" type="button" :disabled="!fields.length || issuing" @click="exportCSV"><Download aria-hidden="true" />导出 CSV</button>
        <button v-if="!issued" type="submit" class="studio-primary" :disabled="!printable || issuing || stampLoading">{{ issuing ? '正在生成…' : '生成打印版' }}</button>
        <button v-else type="button" class="studio-primary" :disabled="printing" @click="print"><Printer aria-hidden="true" />打印 / 保存 PDF</button>
      </footer>
    </form>
  </dialog>

  <dialog v-if="owner" ref="sealDialog" class="studio-dialog customer-print-dialog" aria-labelledby="seal-settings-title"
    @cancel="sealBusy && $event.preventDefault()">
    <form class="studio-form" @submit.prevent="uploadSeal">
      <h2 id="seal-settings-title">组织公章设置</h2>
      <p>{{ settings.has_seal ? '当前已配置公司公章。上传新图片会替换当前公章。' : '当前尚未配置公章。' }}</p>
      <label>上传公章图片
        <input ref="uploadField" type="file" accept="image/png,image/jpeg,.png,.jpg,.jpeg"
          :disabled="sealBusy" @change="sealFile = $event.target.files[0] || null">
      </label>
      <p>支持 PNG 或 JPG，文件不超过 1 MiB，边长不超过 1024 像素。</p>
      <div class="customer-print-settings-actions">
        <button type="submit" class="studio-primary" :disabled="sealBusy || !sealFile">保存公章</button>
        <button v-if="settings.has_seal && !confirmRemoval" type="button" :disabled="sealBusy" @click="confirmRemoval = true">移除公章</button>
        <template v-if="settings.has_seal && confirmRemoval">
          <span>移除后需要重新上传才能盖章。</span>
          <button type="button" :disabled="sealBusy" @click="updateSeal('/seal', { method: 'DELETE' }, '已移除当前公章。')">确认移除</button>
          <button type="button" :disabled="sealBusy" @click="confirmRemoval = false">取消</button>
        </template>
      </div>
      <label v-if="settings.has_seal" class="customer-inline-check">
        <input type="checkbox" :checked="settings.consultant_can_stamp" :disabled="sealBusy"
          @change="changeSealAccess">
        允许渠道顾问生成带章客户名单
      </label>
      <p v-if="sealError" class="studio-alert" role="alert">{{ sealError }}</p>
      <p v-if="sealNotice" role="status">{{ sealNotice }}</p>
      <section v-if="history.length" class="customer-print-history">
        <h3>最近生成的打印版</h3>
        <details v-for="item in history" :key="item.reference">
          <summary>{{ operationsTime(item.created_at) }} · {{ item.username }} · {{ item.stamped ? '盖章' : '无章' }} · {{ item.selection.customers.length }} 位客户</summary>
          <p>编号 {{ item.reference }}</p>
          <p>列 {{ item.selection.columns.map(key => customerColumns.find(column => column.key === key)?.label).join('、') }}</p>
          <p>客户 {{ item.selection.customers.map(customer => customer.name).join('、') }}</p>
        </details>
      </section>
      <footer><button type="button" :disabled="sealBusy" @click="sealDialog.close()">关闭</button></footer>
    </form>
  </dialog>
</template>

<style scoped>
.customer-view-filters, .customer-print-settings-actions { display:flex; align-items:end; gap:8px; flex-wrap:wrap; margin-bottom:12px; }
.customer-view-filters label { display:grid; gap:3px; font-size:12px; }
.customer-view-filters :is(input, select) { min-width:0; max-width:100%; min-height:34px; padding:5px 8px; border:1px solid var(--ui-border); border-radius:6px; background:var(--ui-surface); color:inherit; }
.customer-view-filters button, .customer-print-settings-actions button { min-height:34px; white-space:nowrap; }
.customer-print-dialog { width:min(760px, calc(100vw - 24px)); max-height:calc(100dvh - 28px); }
.customer-print-dialog footer { flex-wrap:wrap; }
.customer-print-fields { display:flex; gap:6px 15px; flex-wrap:wrap; border:1px solid var(--ui-border); border-radius:6px; }
.customer-print-dialog :is(.customer-print-fields label, .customer-inline-check) { display:inline-flex; gap:5px; align-items:center; }
.print-preview-scroll { max-height:42dvh; min-height:90px; overflow:auto; padding:12px; background:var(--ui-surface-muted); border:1px solid var(--ui-border); border-radius:6px; }
.customer-print-page { min-width:0; padding:14px; color:var(--ui-ink); background:var(--ui-surface); }
.customer-print-page .print-heading { margin-bottom:10px; }
.customer-print-page table { min-width:0; table-layout:fixed; }
.customer-print-page :is(th, td) { width:auto; padding:7px; border:1px solid var(--ui-border); white-space:pre-wrap; overflow-wrap:anywhere; vertical-align:top; }
.print-seal { display:flex; justify-content:end; align-items:center; gap:8px; margin-top:12px; }
.print-seal img, .print-seal-placeholder { width:96px; height:96px; object-fit:contain; }
.print-seal-placeholder { display:grid; place-items:center; border:1px dashed var(--ui-border-strong); color:var(--ui-ink-muted); }
.customer-print-history details { padding:5px 0; border-top:1px solid var(--ui-border); overflow-wrap:anywhere; }
.customer-print-history summary { cursor:pointer; }
@media (max-width:550px) {
  .customer-print-page { padding:6px; }
  .customer-print-page :is(th, td) { padding:4px; font-size:12px; }
}
</style>
