<script setup>
import { computed, markRaw, nextTick, onMounted, ref, shallowRef } from 'vue'
import { Blocks, BriefcaseBusiness, ReceiptText, Download, LockKeyhole, PanelLeftClose, PanelLeftOpen, Plus, Settings2, Table2, Upload, Users } from 'lucide-vue-next'
import { accountDisplayName } from '../displayNames.js'
import { requestApi } from '../api.js'
import { newRequestId } from '../requestId.js'
import { vPageFade } from '../ui/pageFade.js'
import { accountPath, currentSession, saveSession, sessionFromCredentials } from '../auth-session.js'
import { columnName, MAX_COLS, MAX_ROWS } from './cells.js'
import DataGrid from './DataGrid.vue'
import BusinessTableWorkspace from './BusinessTableWorkspace.vue'
import { reports, visibleReports } from './businessTables.js'
import { createTableRepository } from './httpSource.js'
import { checkCSVCells, CSV_MAX_BYTES, prepareCSV, readCSV } from './csv.js'
import './studio.css'

const user = ref(null), sheets = shallowRef([]), nextCursor = ref(null)
const selected = shallowRef(null), source = shallowRef(null), grid = ref(null)
const username = ref(''), password = ref(''), busy = ref(false), initializing = ref(true)
const error = ref(''), dialogError = ref(''), dialog = ref(null), editing = ref(null)
const submitBusy = ref(false)
const readingCSV = ref(false)
const sidebarOpen = ref(true), collapseSidebar = ref(null), expandSidebar = ref(null)
const businessSource = ref('')
let previousSubmission

const labels = { private: '仅自己', org_read: '组织内可查看', org_edit: '组织内可编辑' }
const kinds = { auto: '通用', text: '纯文本', number: '数值', date: '日期', checkbox: '布尔值' }
const recoveryKey = computed(() => 'partnerledger:table-draft:' + user.value?.organization.id + ':' + user.value?.id + ':' + selected.value?.id)
const sheetGroups = computed(() => [
  { title: '我的表格', icon: Table2, items: sheets.value.filter(item => item.isOwner) },
  { title: '共享表格', icon: Users, items: sheets.value.filter(item => !item.isOwner) },
])
const businessSources = computed(() => visibleReports(user.value))
const reportIcons = { customers: Users, projects: BriefcaseBusiness, orders: ReceiptText }
const defaultColumns = () => Array.from({ length: 8 }, (_, i) => ({ label: '字段 ' + columnName(i), kind: 'auto' }))

async function toggleSidebar() {
  sidebarOpen.value = !sidebarOpen.value
  await nextTick()
  const toggle = sidebarOpen.value ? collapseSidebar.value : expandSidebar.value
  toggle?.focus()
}

async function authorized(path, options) {
  const active = currentSession()
  if (!active) {
    clearSession()
    throw new Error('登录已失效，请重新登录。')
  }
  try {
    const result = await requestApi(path, { ...options, token: active.token })
    if (currentSession() !== active) throw new DOMException('Session changed', 'AbortError')
    return result
  } catch (failure) {
    if (failure.status === 401 && currentSession() === active) clearSession()
    throw failure
  }
}
const repository = createTableRepository(authorized)

function clearSession() {
  saveSession(null)
  user.value = null; sheets.value = []; selected.value = null; source.value = null
  businessSource.value = ''
}
async function signin() {
  busy.value = true
  error.value = ''
  try {
    const result = await requestApi('/api/auth/login', { method: 'POST', body: { username: username.value.trim(), password: password.value } })
    saveSession(sessionFromCredentials(result))
    password.value = ''
    user.value = result.user
    await loadWorkspace()
  } catch (failure) { error.value = failure.message }
  finally { busy.value = false }
}
async function logout() {
  if (grid.value && !await grid.value.flush()) {
    error.value = '表格仍有待保存改动，请先在表格中处理。'
    return
  }
  try { await authorized('/api/auth/logout', { method: 'POST' }); clearSession() }
  catch (failure) { error.value = failure.message }
}
async function loadList(after) {
  const page = await repository.list(after)
  sheets.value = after ? [...sheets.value, ...page.items] : page.items
  nextCursor.value = page.nextCursor
}
async function loadWorkspace() {
  const params = new URLSearchParams(location.search)
  const preferred = params.get('sheet')
  await loadList()
  if (businessSources.value.includes(params.get('source'))) {
    await openBusiness(params.get('source'))
    return
  }
  if (preferred) {
    try {
      const meta = await repository.source(preferred).getSheet()
      openSheet(meta)
      return
    } catch (failure) { error.value = failure.message }
  }
  if (sheets.value.length) openSheet(sheets.value[0])
}
async function more() {
  busy.value = true
  try { await loadList(nextCursor.value) } catch (failure) { error.value = failure.message }
  finally { busy.value = false }
}
function metadata(meta) {
  if (selected.value?.id === meta.id) selected.value = meta
  if (sheets.value.some(item => item.id === meta.id)) sheets.value = sheets.value.map(item => item.id === meta.id ? meta : item)
}
function openSheet(meta) {
  businessSource.value = ''
  selected.value = meta
  source.value = markRaw(repository.source(meta.id))
  const url = new URL(location.href)
  url.searchParams.delete('source')
  url.searchParams.set('sheet', meta.id)
  history.replaceState(null, '', url)
}
async function pick(meta) {
  if (!businessSource.value && selected.value?.id === meta.id) return
  error.value = ''
  busy.value = true
  try {
    if (grid.value && !await grid.value.flush()) throw new Error('请先处理当前表格的未保存改动。')
    openSheet(meta)
  } catch (failure) { error.value = failure.message }
  finally { busy.value = false }
}
async function openBusiness(key) {
  if (!businessSources.value.includes(key) || businessSource.value === key) return
  error.value = ''
  busy.value = true
  try {
    if (grid.value && !await grid.value.flush()) throw new Error('请先处理当前表格的未保存改动。')
    businessSource.value = key
    const url = new URL(location.href)
    url.searchParams.delete('sheet')
    url.searchParams.set('source', key)
    history.replaceState(null, '', url)
  } catch (failure) { error.value = failure.message }
  finally { busy.value = false }
}
async function openDialog(mode) {
  dialogError.value = ''
  previousSubmission = undefined
  error.value = ''
  if (mode === 'create') {
    editing.value = { mode, name: '', rowCount: 1000, visibility: 'private', columns: defaultColumns(), originalWidth: 0, minRows: 1 }
  } else if (mode === 'import') {
    editing.value = { mode, name: '', visibility: 'private', matrix: null, records: [], columns: [], hasHeader: true, originalWidth: 0 }
  } else if (mode === 'export') {
    editing.value = { mode, first: 1, last: Math.min(selected.value.rowCount, 10000), view: grid.value.exportView(), useView: false }
  } else {
    if (!await grid.value.flush()) { error.value = '请先处理当前表格的未保存改动。'; return }
    try {
      const meta = await source.value.getSheet()
      editing.value = { mode, name: meta.name, rowCount: meta.rowCount, visibility: meta.visibility,
        columns: meta.columns.map(column => ({ ...column })), originalWidth: meta.columns.length,
        minRows: meta.rowCount, revision: meta.revision }
    } catch (failure) { error.value = failure.message; return }
  }
  dialog.value.showModal()
}
function addColumn() {
  if (editing.value.columns.length < MAX_COLS) editing.value.columns.push({ label: '字段 ' + columnName(editing.value.columns.length), kind: 'auto' })
}
function closeDialog() { if (!submitBusy.value) dialog.value.close() }
function prepareImport(form) {
  dialogError.value = ''
  try { Object.assign(form, prepareCSV(form.matrix, form.hasHeader)) }
  catch (failure) {
    form.records = []
    form.columns = []
    dialogError.value = failure.message
  }
}
async function chooseCSV(event) {
  const file = event.target.files[0]
  if (!file) return
  const form = editing.value
  readingCSV.value = true
  form.records = []
  form.matrix = null
  form.columns = []
  dialogError.value = ''
  try {
    const matrix = await readCSV(file)
    if (editing.value !== form) return
    form.matrix = matrix
    form.name ||= file.name.replace(/\.csv$/i, '').slice(0, 120)
    prepareImport(form)
  } catch (failure) {
    if (editing.value === form) dialogError.value = failure.message
  } finally { readingCSV.value = false }
}
async function submitSettings() {
  if (submitBusy.value) return
  const form = editing.value
  const settings = { name: form.name.trim(), rowCount: form.rowCount, visibility: form.visibility,
    columns: form.columns.map(column => ({ label: column.label.trim(), kind: column.kind })) }
  if (form.mode === 'import') {
    if (readingCSV.value || !form.records.length) return
    const failure = checkCSVCells(form.records, settings.columns, form.hasHeader ? 2 : 1)
    if (failure) { dialogError.value = failure; return }
    Object.assign(settings, { rowCount: form.records.length, records: form.records })
  }
  const key = JSON.stringify(settings)
  if (form.mode === 'import' && new TextEncoder().encode(key).length + 100 > CSV_MAX_BYTES) {
    dialogError.value = '解析后的数据超过 850 KiB，请拆分 CSV 后重试。'
    return
  }
  if (previousSubmission?.key !== key) previousSubmission = { key, id: newRequestId() }
  submitBusy.value = true
  dialogError.value = ''
  try {
    if (form.mode === 'create' || form.mode === 'import') {
      if (grid.value && !await grid.value.flush()) throw new Error('请先处理当前表格的未保存改动。')
      const write = form.mode === 'import' ? repository.importCSV : repository.create
      const result = await write({ requestId: previousSubmission.id, ...settings })
      if (!sheets.value.some(item => item.id === result.id)) sheets.value = [result, ...sheets.value]
      openSheet(result)
    } else {
      await source.value.saveChanges({ requestId: previousSubmission.id, revision: form.revision, cells: [], settings })
      await grid.value.refresh()
    }
    dialog.value.close()
  } catch (failure) { dialogError.value = failure.status === 409 ? '表格设置有新版本，请关闭后重新打开并核对。' : failure.message }
  finally { submitBusy.value = false }
}
async function exportSheet() {
  if (submitBusy.value) return
  submitBusy.value = true
  dialogError.value = ''
  try {
    const { first, last, view, useView } = editing.value
    const count = last - first + 1
    if (!useView && (!Number.isInteger(first) || !Number.isInteger(last) || first < 1 ||
        last > selected.value.rowCount || count < 1 || count > 10000)) throw new Error('请选择表格内不超过 10,000 行的范围。')
    if (!await grid.value.flush()) throw new Error('请先保存改动。')
    const active = currentSession()
    if (!active) {
      clearSession()
      throw new Error('登录已失效，请重新登录。')
    }
    const filename = selected.value.name
    const params = new URLSearchParams(useView ? { ...view, view: '1' } : { start: first - 1, count, exact: '1' })
    const response = await fetch(source.value.exportURL + '?' + params, {
      headers: { Authorization: 'Bearer ' + active.token, Accept: 'text/csv' },
      cache: 'no-store', redirect: 'error', signal: AbortSignal.timeout(30000),
    })
    if (currentSession() !== active) return
    if (response.status === 401) { clearSession(); throw new Error('登录已失效，请重新登录。') }
    if (!response.ok) throw new Error('导出失败，导出范围或数据量可能超过限制。')
    const href = URL.createObjectURL(await response.blob())
    const download = document.createElement('a')
    download.href = href
    download.download = filename.replace(/[\\/]/g, '-') + '.csv'
    download.click()
    setTimeout(() => URL.revokeObjectURL(href), 1000)
    dialog.value.close()
  } catch (failure) { dialogError.value = failure.message }
  finally { submitBusy.value = false }
}

onMounted(async () => {
  try {
    if (currentSession()) {
      user.value = await authorized('/api/user/profile')
      await loadWorkspace()
    }
  } catch (failure) { error.value = failure.message }
  finally { initializing.value = false }
})
</script>

<template>
  <div class="studio-page" :class="{ 'studio-signed-in': user && !initializing }">
    <header class="studio-top"><div class="studio-top-inner">
      <a href="/" class="studio-brand"><span class="studio-brand-icon"><Blocks aria-hidden="true" /></span>渠智链</a>
      <span class="studio-crumb">表格工作台</span>
      <template v-if="user">
        <a class="studio-identity" :href="accountPath">{{ user.organization.name }} · {{ accountDisplayName(user) }}</a>
        <button type="button" class="studio-quiet" @click="logout">退出</button>
      </template>
    </div></header>
    <p v-if="initializing" class="table-message" role="status">正在核验会话…</p>
    <main v-else-if="!user" class="studio-auth">
      <h1>登录表格工作台</h1>
      <p>使用你的 PartnerLedger 账号管理表格。</p>
      <form @submit.prevent="signin">
        <label>用户名<input v-model="username" autocomplete="username" required /></label>
        <label>密码<input v-model="password" type="password" autocomplete="current-password" required /></label>
        <p v-if="error" role="alert" class="studio-alert">{{ error }}</p>
        <button type="submit" class="studio-primary" :disabled="busy">{{ busy ? '正在登录…' : '登录' }}</button>
      </form>
    </main>
    <main v-else class="studio-content" :class="{ 'studio-sidebar-closed': !sidebarOpen }">
      <aside v-show="sidebarOpen" id="studio-sheet-list" class="studio-list" aria-labelledby="studio-list-title">
        <div class="studio-list-heading">
          <h2 id="studio-list-title">表格列表</h2>
          <button ref="collapseSidebar" type="button" class="studio-quiet studio-icon" aria-label="收起表格列表"
            title="收起表格列表" aria-controls="studio-sheet-list" aria-expanded="true" @click="toggleSidebar">
            <PanelLeftClose aria-hidden="true" />
          </button>
        </div>
        <div class="studio-list-actions">
          <button type="button" class="studio-primary" :disabled="busy" @click="openDialog('create')"><Plus aria-hidden="true" />新建表格</button>
          <button type="button" class="studio-quiet" :disabled="busy" @click="openDialog('import')"><Upload aria-hidden="true" />导入 CSV</button>
        </div>
        <nav v-if="sheets.length || businessSources.length" class="studio-groups" aria-label="业务表格、我的表格和共享表格">
          <div v-if="businessSources.length" class="studio-group">
            <h3>业务表格</h3>
            <ul>
              <li v-for="key in businessSources" :key="key">
                <button type="button" class="studio-quiet" :disabled="busy" :aria-current="businessSource === key ? 'page' : undefined" @click="openBusiness(key)">
                  <component :is="reportIcons[key]" aria-hidden="true" /><span>{{ reports[key].title }}</span>
                </button>
              </li>
            </ul>
          </div>
          <div v-for="group in sheetGroups" :key="group.title" class="studio-group">
            <template v-if="group.items.length">
              <h3>{{ group.title }}</h3>
              <ul>
                <li v-for="item in group.items" :key="item.id">
                  <button type="button" class="studio-quiet" :title="item.name" :disabled="busy"
                    :aria-current="!businessSource && selected?.id === item.id ? 'page' : undefined" @click="pick(item)">
                    <component :is="group.icon" aria-hidden="true" /><span>{{ item.name }}</span>
                  </button>
                </li>
              </ul>
            </template>
          </div>
        </nav>
        <button v-if="nextCursor" type="button" class="studio-quiet" :disabled="busy" @click="more">加载更多</button>
      </aside>
      <article v-page-fade.changes="selected?.id" class="studio-work">
        <p v-if="error" role="alert" class="studio-alert">{{ error }}</p>
        <BusinessTableWorkspace v-if="businessSource" :key="businessSource" :source="businessSource" :icon="reportIcons[businessSource]" :user="user" :request="authorized">
          <template #sidebar-toggle>
            <button v-if="!sidebarOpen" ref="expandSidebar" type="button" class="studio-quiet studio-icon" aria-label="展开表格列表"
              title="展开表格列表" aria-controls="studio-sheet-list" aria-expanded="false" @click="toggleSidebar">
              <PanelLeftOpen aria-hidden="true" />
            </button>
          </template>
        </BusinessTableWorkspace>
        <template v-else>
        <div class="studio-title">
          <div class="studio-sheet-heading">
            <button v-if="!sidebarOpen" ref="expandSidebar" type="button" class="studio-quiet studio-icon" aria-label="展开表格列表"
              title="展开表格列表" aria-controls="studio-sheet-list" aria-expanded="false" @click="toggleSidebar">
              <PanelLeftOpen aria-hidden="true" />
            </button>
            <span class="studio-sheet-icon"><Table2 aria-hidden="true" /></span>
            <div>
              <h1>{{ selected?.name || '表格工作台' }}</h1>
              <p v-if="selected" class="studio-visibility">
                <LockKeyhole v-if="selected.visibility === 'private'" aria-hidden="true" /><Users v-else aria-hidden="true" />
                {{ labels[selected.visibility] }}
              </p>
            </div>
          </div>
          <div v-if="selected" class="studio-actions">
            <button v-if="selected.isOwner" type="button" class="studio-quiet studio-icon" title="表格设置" aria-label="表格设置"
              :disabled="busy" @click="openDialog('settings')"><Settings2 aria-hidden="true" /></button>
            <button type="button" :disabled="busy" @click="openDialog('export')"><Download aria-hidden="true" />导出 CSV</button>
          </div>
        </div>
        <DataGrid v-if="selected" :key="selected.id" ref="grid" :source="source" :recovery-key="recoveryKey" studio @metadata="metadata" />
        <div v-else class="studio-empty">创建空白表格，或打开共享表格。</div>
        </template>
      </article>
    </main>
    <dialog ref="dialog" class="studio-dialog" @cancel.prevent="closeDialog">
      <form v-if="editing?.mode === 'export'" class="studio-form" @submit.prevent="exportSheet">
        <h2>导出 CSV</h2>
        <label v-if="editing.view">导出内容
          <select v-model="editing.useView"><option :value="false">指定行号</option><option :value="true">当前筛选与排序结果</option></select>
        </label>
        <div v-if="!editing.useView" class="studio-range">
          <label>起始行<input v-model.number="editing.first" type="number" min="1" :max="selected.rowCount" required /></label>
          <label>结束行<input v-model.number="editing.last" type="number" min="1" :max="selected.rowCount" required /></label>
        </div>
        <p v-if="!editing.useView">行号从 1 开始，每次最多导出 10,000 行。</p>
        <p v-if="dialogError" role="alert" class="studio-alert">{{ dialogError }}</p>
        <footer><button type="button" :disabled="submitBusy" @click="closeDialog">取消</button>
          <button type="submit" class="studio-primary" :disabled="submitBusy">下载 CSV</button></footer>
      </form>
      <form v-else-if="editing" class="studio-form" @submit.prevent="submitSettings">
        <h2>{{ { create: '新建表格', import: '从 CSV 新建表格', settings: '表格设置' }[editing.mode] }}</h2>
        <template v-if="editing.mode === 'import'">
          <label>CSV 文件<input type="file" accept=".csv,text/csv" :disabled="readingCSV || submitBusy" @change="chooseCSV" /></label>
          <p>支持 UTF-8 CSV，最大 850 KiB。默认按文本导入，保留编号中的前导零。</p>
          <label v-if="editing.matrix"><span><input v-model="editing.hasHeader" type="checkbox" @change="prepareImport(editing)" /> 首行为表头</span></label>
          <template v-if="editing.records.length">
            <p>共 {{ editing.records.length }} 行，以下预览前 5 行。</p>
            <div class="studio-fields csv-preview" tabindex="0" aria-label="CSV 数据预览">
              <table><thead><tr><th v-for="(column, index) in editing.columns" :key="index" scope="col">{{ column.label }}</th></tr></thead>
                <tbody><tr v-for="(row, index) in editing.records.slice(0, 5)" :key="index">
                  <td v-for="(cell, col) in row" :key="col">{{ cell }}</td>
                </tr></tbody>
              </table>
            </div>
          </template>
        </template>
        <label>表格名称<input v-model="editing.name" maxlength="120" required /></label>
        <label>可见范围<select v-model="editing.visibility"><option v-for="(label, id) in labels" :key="id" :value="id">{{ label }}</option></select></label>
        <label v-if="editing.mode !== 'import'">行数<input v-model.number="editing.rowCount" type="number" :min="editing.minRows" :max="MAX_ROWS" required /></label>
        <div class="studio-fields">
          <div v-for="(column, i) in editing.columns" :key="i" class="studio-column-edit">
            <span>{{ columnName(i) }}</span>
            <input :aria-label="columnName(i) + '列名称'" v-model="column.label" maxlength="80" required />
            <select :aria-label="columnName(i) + '列类型'" v-model="column.kind" :disabled="i < editing.originalWidth">
              <option v-for="(label, id) in kinds" :key="id" :value="id">{{ label }}</option>
            </select>
          </div>
        </div>
        <div v-if="editing.mode !== 'import'" class="studio-actions">
          <button type="button" :disabled="editing.columns.length >= MAX_COLS" @click="addColumn">添加列</button>
          <button type="button" :disabled="editing.columns.length <= Math.max(1, editing.originalWidth)" @click="editing.columns.pop()">移除最后一列</button>
        </div>
        <p v-if="dialogError" role="alert" class="studio-alert">{{ dialogError }}</p>
        <footer><button type="button" :disabled="submitBusy" @click="closeDialog">取消</button>
          <button type="submit" class="studio-primary" :disabled="submitBusy || editing.mode === 'import' && (!editing.records.length || readingCSV)">{{ { create: '创建表格', import: '确认导入', settings: '保存设置' }[editing.mode] }}</button></footer>
      </form>
    </dialog>
  </div>
</template>
