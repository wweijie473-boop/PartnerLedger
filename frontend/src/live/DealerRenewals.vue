<script setup>
import CarbonSearch from '../ui/CarbonSearch.vue'
import { computed, ref } from 'vue'
import { UiButton, UiCard, UiState } from '../ui/index.js'
import { renewalDays } from './renewalDates.js'

const props = defineProps({ rows: Array, busy: Boolean, submit: Function })
const range = ref('all')
const search = ref('')
const draft = ref(null)
const date = value => value ? new Date(value).toLocaleDateString('zh-CN', { timeZone: 'Asia/Shanghai' }) : '—'
const sourceLabel = { promotion: '扫码购买', assisted: '代客下单' }
const rows = computed(() => props.rows.map(row => ({ ...row, days: renewalDays(row.due_at) })).filter(row => {
  const text = [row.customer, row.product_name, row.product_version, row.order_id, sourceLabel[row.source]].join(' ').toLowerCase()
  if (!text.includes(search.value.trim().toLowerCase())) return false
  if (range.value === 'all') return true
  if (range.value === 'overdue') return row.days < 0
  return row.days >= 0 && row.days <= Number(range.value)
}).sort((left, right) => left.due_at.localeCompare(right.due_at)))

async function save() {
  const { id, note } = draft.value
  if (await props.submit('renewals/' + id, { note }, '续费跟进已保存。')) draft.value = null
}
</script>

<template>
  <UiCard v-if="draft" :title="'跟进续费 · ' + draft.customer">
    <form class="operations-form" @submit.prevent="save">
      <label>沟通结果与下一步<textarea v-autogrow v-model.trim="draft.note" required maxlength="300" /></label>
      <div class="operations-actions"><UiButton type="submit" variant="primary" :loading="busy">保存跟进</UiButton><UiButton :disabled="busy" @click="draft = null">取消</UiButton></div>
    </form>
  </UiCard>
  <UiCard title="年度授权到期" description="按年度订购的订单在确认收款后进入续费台账。">
    <div class="operations-actions">
      <CarbonSearch v-model="search" class="operations-search" label="搜索订单" placeholder="客户、产品、订单号或来源" visible-label />
      <label class="operations-search">到期范围<select v-model="range"><option value="all">全部</option><option value="7">7 天内</option><option value="30">30 天内</option><option value="90">90 天内</option><option value="overdue">已到期</option></select></label>
    </div>
    <div v-if="rows.length" class="table-scroll">
      <table class="workspace-record-table" role="table" aria-label="续费跟进记录">
        <thead role="rowgroup"><tr role="row"><th scope="col" role="columnheader">客户 / 产品</th><th scope="col" role="columnheader">订单 / 来源</th><th scope="col" role="columnheader">购买日期</th><th scope="col" role="columnheader">到期日 / 剩余天数</th><th scope="col" role="columnheader">最近跟进</th><th scope="col" role="columnheader">操作</th></tr></thead>
        <tbody role="rowgroup"><tr v-for="row in rows" :key="row.id" role="row">
          <td role="cell">{{ row.customer }}<small class="operations-meta">{{ row.product_name }} · {{ row.product_version }} · {{ row.quantity }} 份</small></td>
          <td role="cell"><span class="workspace-mobile-label" aria-hidden="true">订单 / 来源</span>{{ row.order_id }}<small class="operations-meta">{{ sourceLabel[row.source] }}</small></td>
          <td role="cell"><span class="workspace-mobile-label" aria-hidden="true">购买日期</span>{{ date(row.paid_at) }}</td>
          <td role="cell"><span class="workspace-mobile-label" aria-hidden="true">到期日 / 剩余天数</span>{{ date(row.due_at) }}<small class="operations-meta">{{ row.days === 0 ? '今天到期' : row.days > 0 ? `剩余 ${row.days} 天` : `已逾期 ${-row.days} 天` }}</small></td>
          <td role="cell"><span class="workspace-mobile-label" aria-hidden="true">最近跟进</span>{{ row.note || '未跟进' }}<small v-if="row.contacted_at" class="operations-meta">{{ date(row.contacted_at) }}</small></td>
          <td class="workspace-record-action" role="cell"><UiButton variant="text" compact :disabled="busy" @click="draft = { ...row }">记录跟进</UiButton></td>
        </tr></tbody>
      </table>
    </div>
    <UiState v-else title="没有符合条件的购买记录" />
  </UiCard>
</template>
