<script setup>
import CarbonSearch from '../ui/CarbonSearch.vue'
import { computed, onBeforeUnmount, reactive, ref, shallowRef, watch } from 'vue'
import { UiButton, UiCard, UiState } from '../ui/index.js'
import DataGrid from '../tables/DataGrid.vue'
import { currentRenewalWeek } from './renewalDates.js'
import { filterRenewals, renewalCSV, renewalNoteLimit, renewalSource } from './renewalGrid.js'

const props = defineProps({ rows: Array, busy: Boolean, saveNotes: Function })
const emptyFilters = () => ({ search: '', from: '', to: '', range: 'all' })
const filters = reactive(emptyFilters())
const applied = ref(emptyFilters())
const drafts = reactive(new Map())
const grid = ref(null)
const displayed = shallowRef(null)
const switching = ref(false), saving = ref(false)
const writing = ref(false)
const error = ref(''), notice = ref('')
const disabled = computed(() => props.busy || switching.value || saving.value)
let closed = false
let generation = 0
onBeforeUnmount(() => { closed = true })

async function show(next, records = props.rows) {
  if (switching.value) return
  switching.value = true
  try {
    if (grid.value && !await grid.value.flush()) throw new Error('请先完成当前格的编辑。')
    if (closed) return
    const matches = filterRenewals(records, next)
    applied.value = { ...next }
    displayed.value = { key: ++generation, count: matches.length, source: renewalSource(matches, drafts) }
  } catch (cause) { error.value = cause.message }
  finally {
    switching.value = false
    if (!closed && records !== props.rows) void show(applied.value)
  }
}

watch(() => props.rows, () => { if (!saving.value) void show(applied.value) }, { immediate: true })

function applyFilters() {
  error.value = ''
  if (filters.from && filters.to && filters.from > filters.to) {
    error.value = '到期日的结束日期应晚于或等于起始日期。'
    return
  }
  void show(filters)
}

function selectWeek() {
  Object.assign(filters, { ...currentRenewalWeek(), range: 'all' })
  applyFilters()
}

async function save() {
  if (disabled.value) return
  saving.value = true
  error.value = ''
  notice.value = ''
  try {
    if (grid.value && !await grid.value.flush()) throw new Error('请先完成当前格的编辑。')
    const entries = [...drafts].map(([id, value]) => ({ id, note: value.trim() }))
    if (!entries.length) { notice.value = '暂无待保存的备注。'; return }
    const available = new Map(props.rows.map(row => [row.id, row.order_id]))
    const invalid = entries.find(({ id, note }) => !available.has(id) || !note || Array.from(note).length > renewalNoteLimit)
    if (invalid) throw new Error('订单 ' + (available.get(invalid.id) ?? invalid.id) +
      ' 的备注需要填写 1 至 ' + renewalNoteLimit + ' 个字符，且订单仍可跟进。')
    writing.value = true
    const { saved, failures } = await props.saveNotes(entries)
    if (closed) return
    for (const id of saved) drafts.delete(id)
    if (saved.length) notice.value = '已保存 ' + saved.length + ' 条跟进备注。'
    if (failures.length) error.value = failures.length + ' 条备注未保存，草稿已保留。订单 ' +
      (available.get(failures[0].id) ?? failures[0].id) + '：' + failures[0].message
    await show(applied.value)
  } catch (cause) { error.value = cause.message }
  finally { writing.value = false; saving.value = false }
}

function exportWeek() {
  error.value = ''
  const week = currentRenewalWeek()
  const records = filterRenewals(props.rows, week)
  if (!records.length) { notice.value = '本周没有到期订单。'; return }
  const url = URL.createObjectURL(new Blob([renewalCSV(records)], { type: 'text/csv;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = '续费跟进-' + week.from + '至' + week.to + '.csv'
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
  notice.value = '已导出本周 ' + records.length + ' 条到期记录。'
}
</script>

<template>
  <UiCard title="年度授权到期" description="双击跟进备注，或从 Excel 粘贴整列备注，再批量保存。">
    <form class="renewal-filters" @submit.prevent="applyFilters">
      <CarbonSearch v-model="filters.search" class="operations-search" label="搜索订单" placeholder="客户、产品、订单号或来源" visible-label />
      <label>到期范围<select v-model="filters.range"><option value="all">全部</option><option value="7">7 天内</option><option value="30">30 天内</option><option value="90">90 天内</option><option value="overdue">已到期</option></select></label>
      <label>到期日从<input v-model="filters.from" type="date" :max="filters.to || undefined"></label>
      <label>到期日至<input v-model="filters.to" type="date" :min="filters.from || undefined"></label>
      <UiButton type="submit" :disabled="disabled">筛选</UiButton>
      <UiButton :disabled="disabled" @click="selectWeek">查看本周</UiButton>
      <UiButton :disabled="disabled" @click="Object.assign(filters, emptyFilters()); applyFilters()">重置</UiButton>
    </form>
    <div class="operations-actions renewal-actions">
      <UiButton :disabled="disabled" @click="exportWeek">导出本周到期名单</UiButton>
      <UiButton variant="primary" :loading="saving" :disabled="disabled" @click="save">
        批量保存备注{{ drafts.size ? '（' + drafts.size + '）' : '' }}
      </UiButton>
      <small>本周按北京时间周一至周日计算，导出已保存的记录。</small>
    </div>
    <p v-if="error" class="form-error" role="alert">{{ error }}</p>
    <p v-if="notice" role="status">{{ notice }}</p>
    <DataGrid v-if="displayed?.count" :key="displayed.key" ref="grid" :source="displayed.source" :read-only="writing" draft draft-label="跟进备注草稿" />
    <UiState v-else title="没有符合条件的购买记录" />
  </UiCard>
</template>

<style scoped>
.renewal-filters { display:flex; align-items:end; flex-wrap:wrap; gap:10px; }
.renewal-filters label { display:grid; gap:4px; font-size:.875rem; }
.renewal-filters label :is(input,select) { min-height:40px; padding:6px 9px; border:1px solid var(--ui-border-strong); border-radius:4px; background:var(--ui-surface); color:var(--ui-ink); }
.renewal-actions { margin-block:12px; align-items:center; }
.renewal-actions small { color:var(--ui-ink-secondary); }
</style>
