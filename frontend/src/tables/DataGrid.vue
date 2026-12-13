<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch, watchEffect } from 'vue'
import { Ellipsis, ListFilter, Redo2, Search, Undo2 } from 'lucide-vue-next'
import { clipboardTSV, columnName, internalClipboard, keyFor, MAX_CHANGES, parseAddress, readClipboard, validateCell } from './cells.js'
import { displayCell } from './formulas.js'
import { createSaveQueue } from './saveQueue.js'
import { createWindowCache } from './windowCache.js'
import GridSearch from './GridSearch.vue'
import './grid.css'

const props = defineProps({
  source: { type: Object, required: true },
  recoveryKey: { type: String, default: '' },
  readOnly: Boolean,
  studio: Boolean,
  draft: Boolean,
  draftLabel: { type: String, default: '报价草稿' },
})
const emit = defineEmits(['metadata', 'dirty-change'])
const rowHeight = 32, headerHeight = props.studio ? 36 : 40, indexWidth = props.studio ? 42 : 54, cellWidth = 148
const sheet = shallowRef(null)
const grid = ref(null), editorElement = ref(null), searchDialog = ref(null)
const viewport = ref({ x: 0, y: 0, width: 800, height: 420 })
const selected = ref({ row: 0, col: 0 }), anchor = ref(selected.value)
const editor = ref(null), bar = ref(''), barFocused = ref(false)
const editingError = ref(''), readError = ref(''), storageError = ref(false)
const loading = ref(true), applying = ref(false)
const epoch = ref(0)
const state = shallowRef({ dirty: false, running: false, error: null, overlay: new Map() })
const undoStack = shallowRef([]), redoStack = shallowRef([])
const freeze = ref(true), widths = ref({}), projection = shallowRef(null)
const viewForm = ref({ column: 0, filter: '', order: '', first: 1, last: 1 })
const viewBusy = ref(false), viewError = ref('')
const viewDisclosure = ref(null), toolsDisclosure = ref(null)
let cache, queue, observer, editCommit, refreshing = false, closed = false, cachedRecovery

const editable = computed(() => sheet.value?.canEdit && !props.readOnly)
const canEditColumn = col => editable.value && !sheet.value?.columns[col]?.readOnly
const standardWidth = computed(() => {
  if (!props.studio || !sheet.value) return cellWidth
  const fit = Math.floor((viewport.value.width - indexWidth) / sheet.value.columns.length)
  return Math.min(cellWidth, Math.max(94, fit))
})
function validateColumn(col, input) {
  const column = sheet.value.columns[col]
  return column.validate ? column.validate(input) : validateCell(column.kind, input)
}
const columnLayout = computed(() => {
  let left = indexWidth
  return (sheet.value?.columns || []).map((_, col) => {
    const width = widths.value[col] ?? standardWidth.value
    const position = { left, width }
    left += width
    return position
  })
})
const rowCount = computed(() => projection.value?.rows.length ?? sheet.value?.rowCount ?? 0)
const originalRow = position => projection.value?.rows[position] ?? position
const positions = computed(() => new Map(projection.value?.rows.map((row, index) => [row, index])))
const shownRow = row => projection.value ? positions.value.get(row) ?? -1 : row
const cellStyle = col => ({ left: columnLayout.value[col].left + 'px', width: columnLayout.value[col].width + 'px' })
const canvas = computed(() => sheet.value && {
  width: columnLayout.value.at(-1).left + columnLayout.value.at(-1).width + 'px',
  height: headerHeight + rowCount.value * rowHeight + 'px',
  ...(props.studio && { '--grid-index-width': indexWidth + 'px', '--grid-header-height': headerHeight + 'px' }),
})
function indices(start, length, capacity, size, overscan) {
  const first = Math.max(0, Math.floor(start / size) - overscan)
  const last = Math.min(capacity, Math.ceil((start + length) / size) + overscan)
  return Array.from({ length: last - first }, (_, i) => i + first)
}
const rows = computed(() => indices(viewport.value.y, viewport.value.height, rowCount.value, rowHeight, 5)
  .map(position => ({ position, row: originalRow(position) })))
const columns = computed(() => columnLayout.value.flatMap(({ left, width }, col) =>
  left + width >= viewport.value.x - cellWidth * 2 && left < viewport.value.x + viewport.value.width + cellWidth * 2 ? [col] : []))
const address = computed(() => columnName(selected.value.col) + (selected.value.row + 1))
const bounds = computed(() => ({
  top: Math.min(shownRow(selected.value.row), shownRow(anchor.value.row)), bottom: Math.max(shownRow(selected.value.row), shownRow(anchor.value.row)),
  left: Math.min(selected.value.col, anchor.value.col), right: Math.max(selected.value.col, anchor.value.col),
}))
const status = computed(() => {
  if (state.value.error?.status === 409) return '保存冲突'
  if (state.value.error) return '待重试'
  if (state.value.running) return '正在保存'
  return state.value.dirty ? '待保存' : '已保存'
})
const domID = (r, c) => 'cell-' + sheet.value.id + '-' + r + '-' + c
const activeID = computed(() => sheet.value && rows.value.some(item => item.row === selected.value.row) && columns.value.includes(selected.value.col)
  ? domID(selected.value.row, selected.value.col) : undefined)

function recover() {
  if (!props.recoveryKey) return null
  try {
    const draft = JSON.parse(sessionStorage.getItem(props.recoveryKey))
    if (!Number.isSafeInteger(draft?.revision) || !Array.isArray(draft.groups)) return null
    const groups = [...draft.groups, ...(draft.batch ? [draft.batch.cells] : [])]
    if (groups.some(group => !Array.isArray(group) || group.length === 0 || group.length > MAX_CHANGES ||
      group.some(c => !Number.isInteger(c?.row) || !Number.isInteger(c?.col) || typeof c?.input !== 'string'))) return null
    return draft
  } catch { storageError.value = true; return null }
}
function changed(value) {
  const wasDirty = state.value.dirty
  state.value = value
  if (wasDirty !== value.dirty) emit('dirty-change', value.dirty)
  if (!value.dirty && !value.running && value.observed > value.revision) void refresh()
  if (!props.recoveryKey) return
  try {
    const next = JSON.stringify(value.recovery)
    if (cachedRecovery === next) return
    if (value.recovery) sessionStorage.setItem(props.recoveryKey, next)
    else sessionStorage.removeItem(props.recoveryKey)
    cachedRecovery = next
    storageError.value = false
  } catch { storageError.value = true }
}
function connect(meta) {
  cache?.close()
  sheet.value = meta
  if (!viewForm.value.order && !viewForm.value.filter && !projection.value) viewForm.value.last = Math.min(meta.rowCount, 10000)
  cache = createWindowCache({
    source: props.source, sheet: meta,
    onData: () => { epoch.value++ },
    onError: error => {
      readError.value = error.message
      if ([401, 403, 404].includes(error.status)) {
        sheet.value = { ...sheet.value, canEdit: false }
        cache.invalidate()
        cache.close()
      }
    },
    onRemote: revision => {
      if (!state.value.dirty && (editor.value || barFocused.value || applying.value)) return
      queue.observe(revision)
      if (!state.value.dirty) void refresh()
    },
  })
  epoch.value++
  emit('metadata', meta)
}
async function initialize() {
  loading.value = true
  readError.value = ''
  try {
    const meta = await props.source.getSheet()
    if (closed) return
    queue = createSaveQueue({
      revision: meta.revision, save: props.source.saveChanges, recover: meta.canEdit && !props.readOnly ? recover() : null,
      onChange: changed, onSaved: (cells, revision) => cache.confirm(cells, revision),
    })
    const initial = queue.state()
    if (meta.canEdit && !props.readOnly) changed(initial)
    connect(meta)
  } catch (error) { readError.value = error.message }
  finally { loading.value = false }
}
async function refresh(keep) {
  if (!sheet.value) return initialize()
  if (refreshing || state.value.running || keep === undefined &&
    (state.value.dirty || editor.value || barFocused.value || applying.value)) return false
  refreshing = true
  const recoveringRead = Boolean(readError.value)
  try {
    const meta = await props.source.getSheet()
    if (closed) return false
    readError.value = ''
    if (keep && (!meta.canEdit || props.readOnly)) {
      editingError.value = '当前账号已无编辑权限，改动仍保存在当前标签页。'
      return false
    }
    if (keep === undefined && !recoveringRead && meta.revision === state.value.revision &&
      meta.revision === sheet.value.revision && meta.canEdit === sheet.value.canEdit) return true
    if (keep === false) { editor.value = null; barFocused.value = false; editingError.value = '' }
    connect(meta)
    queue.reconcile(meta.revision, Boolean(keep))
    undoStack.value = []; redoStack.value = []
    return true
  } catch (error) { readError.value = error.message; return false }
  finally { refreshing = false }
}

function raw(row, col) {
  void epoch.value
  const key = keyFor(row, col)
  if (state.value.overlay.has(key)) return state.value.overlay.get(key)
  const value = cache?.get(row, col)
  if (value === undefined && !readError.value && state.value.error?.status !== 409) void cache?.load(row, col)
  return value
}
function display(row, col) { return displayCell(row, col, raw, sheet.value.rowCount, sheet.value.columns) }
function inRange(row, col) {
  const { top, bottom, left, right } = bounds.value
  const position = shownRow(row)
  return position >= top && position <= bottom && col >= left && col <= right
}
function measure() {
  if (!grid.value) return
  const el = grid.value
  viewport.value = { x: el.scrollLeft, y: el.scrollTop, width: el.clientWidth, height: el.clientHeight }
}
function select(row, col, extend = false, scroll = true) {
  if (!sheet.value || !rowCount.value) return
  const point = {
    row: Math.max(0, Math.min(sheet.value.rowCount - 1, row)),
    col: Math.max(0, Math.min(sheet.value.columns.length - 1, col)),
  }
  selected.value = point
  if (!extend) anchor.value = point
  if (!scroll || !grid.value) return
  const el = grid.value
  const position = shownRow(point.row)
  if (position < 0) return
  const { left: x, width } = columnLayout.value[point.col]
  const y = headerHeight + rowHeight * position
  if (x < el.scrollLeft + indexWidth) el.scrollLeft = x - indexWidth
  else if (x + width > el.scrollLeft + el.clientWidth) el.scrollLeft = x + width - el.clientWidth
  if (y < el.scrollTop + headerHeight) el.scrollTop = y - headerHeight
  else if (y + rowHeight > el.scrollTop + el.clientHeight) el.scrollTop = y + rowHeight - el.clientHeight
  measure()
}
function focusGrid() { nextTick(() => grid.value?.focus({ preventScroll: true })) }
function closeDisclosure(disclosure, restoreFocus = false) {
  if (!disclosure?.open) return
  disclosure.open = false
  if (restoreFocus) disclosure.querySelector('summary')?.focus()
}
function dismissToolbar(event) {
  for (const disclosure of [viewDisclosure.value, toolsDisclosure.value]) {
    if (disclosure && !disclosure.contains(event.target)) closeDisclosure(disclosure)
  }
}
function openSearch() {
  closeDisclosure(viewDisclosure.value)
  closeDisclosure(toolsDisclosure.value)
  void searchDialog.value?.open(false)
}
function resizeColumn(event) {
  const { value } = event.target
  if (value === 'auto') delete widths.value[selected.value.col]
  else widths.value[selected.value.col] = Number(value)
}
function resetProjection() {
  projection.value = null
  viewForm.value.filter = ''
  viewForm.value.order = ''
  viewError.value = ''
  select(selected.value.row, selected.value.col)
}
async function showView() {
  if (viewBusy.value) return
  viewBusy.value = true
  viewError.value = ''
  try {
    if (!await flush()) throw new Error('请先处理未保存的改动。')
    const { column, first, last, filter, order } = viewForm.value
    const count = last - first + 1
    if (!Number.isInteger(first) || !Number.isInteger(last) || first < 1 || last > sheet.value.rowCount || count < 1 || count > 10000) {
      throw new Error('请选择表格内不超过 10,000 行的范围。')
    }
    const options = { start: first - 1, count, column, filter: filter.trim(), order }
    const view = await props.source.viewRows(options)
    projection.value = { ...view, options }
    if (view.rows.length) select(view.rows.includes(selected.value.row) ? selected.value.row : view.rows[0], selected.value.col)
    else if (grid.value) grid.value.scrollTop = 0
    if (props.studio) closeDisclosure(viewDisclosure.value, true)
  } catch (error) { viewError.value = error.message }
  finally { viewBusy.value = false }
}
function moveRow(from, delta) {
  return originalRow(Math.max(0, Math.min(rowCount.value - 1, shownRow(from) + delta)))
}
function jump(event) {
  const position = parseAddress(event.target.value)
  if (!position || position.row >= sheet.value.rowCount || position.col >= sheet.value.columns.length) {
    editingError.value = '请输入此表范围内的单元格地址。'
    return
  }
  if (shownRow(position.row) < 0) {
    editingError.value = '此行不在当前视图中。请清除筛选后跳转。'
    return
  }
  editingError.value = ''
  select(position.row, position.col)
  event.target.value = address.value
  focusGrid()
}
async function beginEdit(row, col, initial) {
  if (!editable.value || applying.value || state.value.error?.status === 409) return
  if (!canEditColumn(col)) { editingError.value = '此列为只读。'; return }
  const loaded = raw(row, col)
  if (loaded === undefined) {
    await cache.load(row, col)
    if (raw(row, col) === undefined || selected.value.row !== row || selected.value.col !== col) return
  }
  editor.value = { row, col, input: initial ?? raw(row, col) }
  editingError.value = ''
  await nextTick()
  editorElement.value?.focus()
  if (initial === undefined) editorElement.value?.select()
}
async function apply(cells, record = true) {
  if (!editable.value || applying.value || state.value.error?.status === 409) return false
  applying.value = true
  editingError.value = ''
  try {
    const before = [], after = []
    for (const cell of cells) {
      if (!sheet.value.columns[cell.col] || cell.row >= sheet.value.rowCount) throw new Error('所选区域超出表格范围。')
      if (!canEditColumn(cell.col)) throw new Error(columnName(cell.col) + ' 列为只读。')
      const invalid = validateColumn(cell.col, cell.input)
      if (invalid) throw new Error(columnName(cell.col) + (cell.row + 1) + '：' + invalid)
    }
    await Promise.all(cells.map(cell => cache.load(cell.row, cell.col)))
    for (const cell of cells) {
      const previous = raw(cell.row, cell.col)
      if (previous === undefined) throw new Error('等待单元格加载后再编辑。')
      if (previous !== cell.input) {
        before.push({ ...cell, input: previous })
        after.push(cell)
      }
    }
    if (!after.length) return true
    if (state.value.error?.status === 409) return false
    stage(after, before, record)
    return true
  } catch (error) { editingError.value = error.message; return false }
  finally { applying.value = false }
}
function stage(after, before, record) {
  queue.add(after)
  if (record) {
    undoStack.value = [...undoStack.value.slice(-29), { before, after }]
    redoStack.value = []
  }
}
async function locateMatch(match, revision) {
  if (state.value.revision !== revision) await refresh()
  if (shownRow(match.row) < 0) resetProjection()
  select(match.row, match.col)
  focusGrid()
}
async function replaceMatches(matches, revision) {
  if (!editable.value) throw new Error('当前表格为只读。')
  if (!await flush()) throw new Error('请先处理表格中尚未保存的改动。')
  if (state.value.revision !== revision) await refresh()
  if (state.value.revision !== revision || state.value.dirty) throw new Error('表格已有新版本，请重新预览替换。')
  if (!editable.value) throw new Error('当前表格为只读。')

  const before = [], after = []
  for (const { row, col, input, proposed } of matches) {
    if (!sheet.value.columns[col] || !canEditColumn(col) || row < 0 || row >= sheet.value.rowCount ||
      typeof proposed !== 'string' || validateColumn(col, proposed)) {
      throw new Error('替换结果不符合表格列设置。')
    }
    before.push({ row, col, input })
    after.push({ row, col, input: proposed })
  }
  stage(after, before, true)
  if (shownRow(after[0].row) < 0) resetProjection()
  select(after[0].row, after[0].col)
  await queue.flush()
}
function finishEdit(move = '') {
  if (editCommit) return editCommit
  const cell = editor.value
  if (!cell || applying.value) return
  editCommit = apply([{ ...cell }]).then(saved => {
    if (!saved) return
    editor.value = null
    if (move === 'down') select(moveRow(cell.row, 1), cell.col)
    if (move === 'right') select(cell.row, cell.col + 1)
    if (move === 'left') select(cell.row, cell.col - 1)
    if (move) focusGrid()
  }).finally(() => { editCommit = null })
  return editCommit
}
function finishBar() {
  if (editCommit) return editCommit
  if (!barFocused.value) return
  barFocused.value = false
  if (bar.value === raw(selected.value.row, selected.value.col)) return
  editCommit = apply([{ ...selected.value, input: bar.value }]).finally(() => { editCommit = null })
  return editCommit
}
function editorKey(event) {
  if (event.isComposing) return
  if (event.key === 'Escape') { event.preventDefault(); editor.value = null; focusGrid() }
  if (event.key === 'Enter' && !event.altKey || event.key === 'Tab') {
    event.preventDefault()
    void finishEdit(event.key === 'Enter' ? 'down' : event.shiftKey ? 'left' : 'right')
  }
}
async function undo(redo = false) {
  const source = redo ? redoStack : undoStack, destination = redo ? undoStack : redoStack
  const group = source.value.at(-1)
  if (!group || !await apply(redo ? group.after : group.before, false)) return
  destination.value = [...destination.value, group]
  source.value = source.value.slice(0, -1)
}
function selection(transform) {
  const { top, bottom, left, right } = bounds.value
  if ((bottom - top + 1) * (right - left + 1) > MAX_CHANGES) throw new Error('单次操作最多 250 个单元格。')
  const result = []
  for (let row = top; row <= bottom; row++) {
    const items = []
    for (let col = left; col <= right; col++) items.push(transform(originalRow(row), col))
    result.push(items)
  }
  return result
}
function copy(event) {
  if (!rowCount.value || editor.value || event.target !== grid.value) return
  try {
    const matrix = selection((row, col) => {
      const value = raw(row, col)
      if (value === undefined) throw new Error('复制区域仍在加载。')
      return value
    })
    event.clipboardData.setData('text/plain', clipboardTSV(matrix))
    event.clipboardData.setData(internalClipboard, JSON.stringify(matrix))
    event.preventDefault()
  } catch (error) { editingError.value = error.message }
}
function paste(event) {
  if (!rowCount.value || !editable.value || editor.value || event.target !== grid.value) return
  event.preventDefault()
  try {
    const { top, left } = bounds.value
    const matrix = readClipboard(event.clipboardData)
    if (top + matrix.length > rowCount.value) throw new Error('粘贴范围超出当前视图。')
    const edits = matrix.flatMap((line, y) =>
      line.map((input, x) => ({ row: originalRow(top + y), col: left + x, input })))
    void apply(edits)
  } catch (error) { editingError.value = error.message }
}
function key(event) {
  if (!rowCount.value || event.isComposing || event.target !== grid.value) return
  const shortcut = event.key.toLowerCase()
  if (searchDialog.value && (event.ctrlKey || event.metaKey) && ['f', 'h'].includes(shortcut)) {
    event.preventDefault()
    void searchDialog.value.open(shortcut === 'h')
    return
  }
  const { row, col } = selected.value
  const directions = { ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1] }
  if (directions[event.key]) {
    event.preventDefault()
    const [y, x] = directions[event.key]
    select(moveRow(row, y), col + x, event.shiftKey)
  } else if (event.key === 'Tab') {
    const delta = event.shiftKey ? -1 : 1
    if (col + delta >= 0 && col + delta < sheet.value.columns.length) {
      event.preventDefault()
      select(row, col + delta)
    }
  } else if (event.key === 'Enter' || event.key === 'F2') {
    event.preventDefault()
    void beginEdit(row, col)
  } else if (event.key === 'Delete' || event.key === 'Backspace') {
    event.preventDefault()
    try { void apply(selection((r, c) => ({ row: r, col: c, input: '' })).flat()) }
    catch (error) { editingError.value = error.message }
  } else if ((event.ctrlKey || event.metaKey) && ['z', 'y'].includes(event.key.toLowerCase())) {
    event.preventDefault()
    void undo(event.shiftKey || event.key.toLowerCase() === 'y')
  } else if (event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey) {
    event.preventDefault()
    void beginEdit(row, col, event.key)
  }
}
function clickCell(event, row, col) {
  if (editor.value) return
  select(row, col, event.shiftKey, false)
  focusGrid()
}
function beforeUnload(event) {
  if (state.value.dirty || editor.value || barFocused.value && bar.value !== raw(selected.value.row, selected.value.col)) {
    event.preventDefault()
    event.returnValue = ''
  }
}
function onOnline() { if (state.value.dirty) void queue?.retry() }
function onFocus() { if (!state.value.dirty && sheet.value && !editor.value && !barFocused.value) void refresh() }
async function flush() {
  if (editCommit && await editCommit === false) return false
  if (editor.value) await finishEdit()
  if (barFocused.value && await finishBar() === false) return false
  return !editor.value && !applying.value && (await queue?.flush() ?? true)
}
async function fillDown() {
  if (!await flush()) return
  try {
    const { top, bottom } = bounds.value
    if (bottom <= top) return
    await apply(selection((row, col) => {
      const input = raw(originalRow(top), col)
      if (input === undefined) throw new Error('首行仍在加载。')
      if (input.startsWith('=') && sheet.value.columns[col].kind !== 'text') throw new Error('向下填充仅支持文本和数值。')
      return { row, col, input }
    }).slice(1).flat())
  } catch (error) { editingError.value = error.message }
}
defineExpose({ flush, refresh, exportView: () => projection.value?.options })

watch(grid, element => { if (element) { observer?.observe(element); measure() } })
watchEffect(() => { if (!barFocused.value) bar.value = raw(selected.value.row, selected.value.col) ?? '' })
onMounted(() => {
  observer = new ResizeObserver(measure)
  if (props.studio) document.addEventListener('pointerdown', dismissToolbar)
  window.addEventListener('beforeunload', beforeUnload)
  window.addEventListener('online', onOnline)
  window.addEventListener('focus', onFocus)
  void initialize()
})
onBeforeUnmount(() => {
  closed = true
  observer?.disconnect()
  queue?.stop()
  cache?.close()
  if (props.studio) document.removeEventListener('pointerdown', dismissToolbar)
  window.removeEventListener('beforeunload', beforeUnload)
  window.removeEventListener('online', onOnline)
  window.removeEventListener('focus', onFocus)
})
</script>

<template>
  <div class="data-grid" :class="{ 'draft-grid': draft, 'studio-grid': studio }">
    <p v-if="loading" role="status" class="table-message">正在加载表格…</p>
    <div v-else-if="!sheet" class="table-message" role="alert">{{ readError }} <button type="button" @click="initialize">重新加载</button></div>
    <template v-else>
      <div class="grid-toolbar">
        <div class="grid-history">
          <button type="button" aria-label="撤销" title="撤销" :disabled="!undoStack.length || !editable" @click="undo()">
            <Undo2 v-if="studio" aria-hidden="true" /><template v-else>撤销</template>
          </button>
          <button type="button" aria-label="重做" title="重做" :disabled="!redoStack.length || !editable" @click="undo(true)">
            <Redo2 v-if="studio" aria-hidden="true" /><template v-else>重做</template>
          </button>
        </div>
        <button v-if="source.search" type="button" class="grid-search-toggle" @click="openSearch">
          <Search v-if="studio" aria-hidden="true" />查找
        </button>
        <details v-if="source.viewRows" ref="viewDisclosure" class="grid-view" @keydown.esc.stop="closeDisclosure(viewDisclosure, true)">
          <summary :class="{ 'grid-view-active': projection }" @click="closeDisclosure(toolsDisclosure)">
            <ListFilter v-if="studio" aria-hidden="true" />筛选与排序<span v-if="projection" class="grid-filter-status">已应用</span>
          </summary>
          <form class="grid-view-options" novalidate @submit.prevent="showView">
            <label>按列<select v-model.number="viewForm.column"><option v-for="(column, col) in sheet.columns" :key="col" :value="col">{{ column.label }}</option></select></label>
            <label>包含<input v-model="viewForm.filter" maxlength="160" /></label>
            <label>顺序<select v-model.number="viewForm.order"><option value="">原顺序</option><option value="asc">升序</option><option value="desc">降序</option></select></label>
            <label>起始行<input v-model.number="viewForm.first" type="number" min="1" :max="sheet.rowCount" /></label>
            <label>结束行<input v-model.number="viewForm.last" type="number" min="1" :max="sheet.rowCount" /></label>
            <p v-if="viewError" class="grid-view-error" role="alert">{{ viewError }}</p>
            <div class="grid-view-actions">
              <button v-if="projection" type="button" :disabled="viewBusy" @click="resetProjection">清除视图</button>
              <button type="submit" :disabled="viewBusy">应用视图</button>
            </div>
          </form>
        </details>
        <component :is="studio ? 'details' : 'div'" ref="toolsDisclosure" class="grid-tools" @keydown.esc.stop="closeDisclosure(toolsDisclosure, true)">
          <summary v-if="studio" title="更多操作" aria-label="更多操作" @click="closeDisclosure(viewDisclosure)"><Ellipsis aria-hidden="true" /></summary>
          <div class="grid-tool-options">
            <button v-if="!draft" type="button" :disabled="!editable || !state.dirty || state.running || state.error?.status === 409" @click="queue.retry()">立即保存</button>
            <button type="button" :aria-pressed="freeze" @click="freeze = !freeze">{{ freeze ? '取消冻结表头' : '冻结表头' }}</button>
            <button type="button" :disabled="!editable || !rowCount || bounds.bottom <= bounds.top" @click="fillDown">向下填充</button>
            <label class="grid-width">{{ studio ? columnName(selected.col) + ' 列宽' : '列宽' }}
              <select :value="widths[selected.col] ?? 'auto'" :aria-label="columnName(selected.col) + ' 列宽'" @change="resizeColumn">
                <option :value="studio ? 88 : 108">窄</option><option value="auto">标准</option><option :value="220">宽</option><option :value="320">加宽</option>
              </select>
            </label>
          </div>
        </component>
        <span class="grid-save-status" :class="{ warning: Boolean(state.error), saved: editable && !draft && status === '已保存' }" role="status">{{ editable ? (draft ? draftLabel : status) : '只读' }}</span>
      </div>
      <p v-if="projection && projection.revision !== state.revision" class="grid-view-stale" role="status">表格有改动，可重新应用视图刷新顺序和结果。</p>
      <div v-if="state.error || readError || editingError || storageError" class="grid-notices" role="alert">
        <span v-if="state.error">{{ state.error.status === 409 ? '检测到其他更新。你的编辑仍在当前标签页。' : state.error.message }}</span>
        <span v-if="readError">{{ readError }}</span><span v-if="editingError">{{ editingError }}</span>
        <span v-if="storageError">无法保存浏览器恢复草稿，请在离开前确认已同步。</span>
        <button v-if="state.error?.status === 409" type="button" @click="refresh(true)">在最新版重放我的改动</button>
        <button v-if="state.error" type="button" @click="refresh(false)">放弃本地改动并刷新</button>
        <button v-if="readError && !state.dirty" type="button" @click="refresh()">重新加载</button>
      </div>
      <div class="grid-formula">
        <input class="grid-address" aria-label="转到单元格" :value="address" @keydown.enter.prevent="jump" />
        <span class="grid-fx" aria-hidden="true">ƒx</span>
        <textarea v-autogrow v-model="bar" rows="1" aria-label="单元格内容" :readonly="!canEditColumn(selected.col) || !rowCount"
          @focus="barFocused = true" @blur="finishBar" @keydown.enter.exact.prevent="finishBar(); focusGrid()" />
      </div>
      <div ref="grid" role="grid" tabindex="0" class="grid-scroll" :aria-label="sheet.name"
        :aria-rowcount="rowCount + 1" :aria-colcount="sheet.columns.length + 1" :aria-activedescendant="activeID"
        @scroll.passive="measure" @keydown="key" @copy="copy" @paste="paste">
        <div class="grid-canvas" :style="canvas">
          <div class="grid-head" :class="{ 'grid-head-scroll': !freeze }" role="row" aria-rowindex="1">
            <div class="grid-corner" role="columnheader" aria-colindex="1">#</div>
            <div v-for="col in columns" :key="col" class="grid-column"
              :class="{ 'grid-axis-active': studio && rowCount && selected.col === col }" role="columnheader" :aria-colindex="col + 2"
              :style="cellStyle(col)" :title="sheet.columns[col].label">
              <span class="grid-column-letter">{{ columnName(col) }}</span><span class="grid-column-name">{{ sheet.columns[col].label }}</span>
            </div>
          </div>
          <div v-for="{ row, position } in rows" :key="row" class="grid-row" role="row" :aria-rowindex="position + 2"
            :style="{ top: headerHeight + position * rowHeight + 'px' }">
            <div class="grid-index" :class="{ 'grid-axis-active': studio && selected.row === row }" role="rowheader" aria-colindex="1">{{ row + 1 }}</div>
            <div v-for="col in columns" :id="domID(row, col)" :key="col" class="grid-cell" role="gridcell"
              :aria-label="columnName(col) + (row + 1)" :aria-colindex="col + 2" :aria-selected="inRange(row, col)" :aria-readonly="!canEditColumn(col)"
              :class="{ selected: inRange(row, col), active: row === selected.row && col === selected.col, 'grid-number': studio && sheet.columns[col].kind === 'number' }"
              :style="cellStyle(col)"
              @pointerdown="clickCell($event, row, col)" @pointerenter="$event.buttons === 1 && !editor && select(row, col, true, false)"
              @dblclick="beginEdit(row, col)">
              <textarea v-if="editor?.row === row && editor?.col === col" :ref="element => { if (element) editorElement = element }"
                v-model="editor.input" rows="1" :aria-label="'编辑 ' + address" @keydown.stop="editorKey" @blur="finishEdit()" />
              <template v-else>{{ display(row, col) }}</template>
            </div>
          </div>
        </div>
      </div>
      <div class="grid-footer"><span>{{ rowCount.toLocaleString() }} 行 · {{ sheet.columns.length }} 列</span>
        <span v-if="!rowCount">当前视图无匹配行</span>
        <span v-if="editable">双击编辑 · Shift 扩选 · 支持从 Excel 粘贴</span>
        <span v-else>只读 · Shift 扩选 · 可复制所选内容</span></div>
      <GridSearch v-if="source.search" ref="searchDialog" :search="source.search" :prepare="flush" :replace="replaceMatches"
        :can-edit="editable" @locate="locateMatch" />
    </template>
  </div>
</template>
