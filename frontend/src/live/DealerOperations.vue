<script setup>
import { referenceDisplayName } from '../displayNames.js'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { UiButton, UiCard, UiMetricCard, UiState } from '../ui/index.js'
import CarbonNotice from '../ui/CarbonNotice.vue'
import CarbonPageHeader from '../ui/CarbonPageHeader.vue'
import '@carbon/web-components/es/components/button/button.js'
import { formatCents } from '../channel/quoteMoney.js'
import { compareFinanceQueue, operations, operationsTime, readChannelOperations } from './channelOperations.js'
import DealerCustomers from './DealerCustomers.vue'
import DealerRenewals from './DealerRenewals.vue'
import DealerFunds from './DealerFunds.vue'
import DealerTickets from './DealerTickets.vue'
import './dealer-operations.css'

const props = defineProps({ view: String, title: String, role: String, identity: String, request: Function })
const emit = defineEmits(['navigate'])
const controller = new AbortController()
const loading = ref(true)
const busy = ref(false)
const state = ref(null)
const error = ref('')
const notice = ref('')
const pendingOnly = ref(false)
const applications = computed(() => {
  if (!state.value) return []
  const { topups, invoices, claims } = state.value
  return [
    ...topups.map(row => ({ ...row, type: '预存入账', target: 'funds-transactions', state: row.status === 'credited' ? '已入账' : '待处理' })),
    ...invoices.map(row => ({ ...row, type: '订单开票', reference: '订单 ' + row.order_id, target: 'funds-invoices', state: row.status === 'issued' ? '已开票' : '待处理' })),
    ...claims.map(row => ({ ...row, type: '服务费报销', target: 'funds-claims', state: row.status === 'paid' ? '已报销' : '待处理' })),
  ].filter(row => !pendingOnly.value || !row.handled_at).sort(compareFinanceQueue)
})

async function load() {
  loading.value = true
  error.value = ''
  try {
    const read = path => props.request(path, { signal: controller.signal })
    state.value = await readChannelOperations(read, props.view, props.role)
  } catch (cause) {
    if (!controller.signal.aborted) error.value = cause.message
  } finally {
    loading.value = false
  }
}

async function submit(path, body, message) {
  if (busy.value) return false
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    const isUpdate = /^(customers|renewals|allowances)\//.test(path)
    const method = isUpdate ? 'PUT' : 'POST'
    await props.request(operations + '/' + path, { method, body, signal: controller.signal })
    if (!controller.signal.aborted) {
      notice.value = message
      await load()
    }
    return true
  } catch (cause) {
    if (!controller.signal.aborted) error.value = cause.message
    return false
  } finally {
    busy.value = false
  }
}

async function saveRenewalNotes(entries) {
  const confirmed = new Map(), failures = []
  if (busy.value || loading.value) {
    return { saved: [], failures: entries.map(({ id }) => ({ id, message: '工作台正在刷新，请稍后重试。' })) }
  }
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    for (const { id, note } of entries) {
      try {
        await props.request(operations + '/renewals/' + encodeURIComponent(id), {
          method: 'PUT', body: { note }, signal: controller.signal,
        })
        confirmed.set(id, note)
      } catch (cause) {
        failures.push({ id, message: cause.message })
      }
    }
    if (confirmed.size && !controller.signal.aborted) {
      state.value = { ...state.value, renewals: state.value.renewals.map(row =>
        confirmed.has(row.id) ? { ...row, note: confirmed.get(row.id) } : row) }
      await load()
    }
    return { saved: [...confirmed.keys()], failures }
  } finally { busy.value = false }
}

function refreshOnFocus() {
  if (!busy.value && !loading.value) load()
}

onMounted(() => {
  load()
  window.addEventListener('focus', refreshOnFocus)
})
onUnmounted(() => {
  controller.abort()
  window.removeEventListener('focus', refreshOnFocus)
})
</script>

<template>
  <div class="dealer-operations">
    <CarbonPageHeader :title="title">
      <template #actions><cds-button kind="ghost" size="md" :disabled="loading || busy" @click="load">刷新</cds-button></template>
    </CarbonPageHeader>
    <CarbonNotice v-if="state && error" kind="error">{{ error }}</CarbonNotice>
    <CarbonNotice v-if="notice" kind="success">{{ notice }}</CarbonNotice>
    <UiState v-if="!state && loading" state="loading" title="正在读取运营记录" />
    <UiState v-else-if="!state" state="error" title="无法读取运营记录" :description="error"><UiButton @click="load">重试</UiButton></UiState>
    <template v-else-if="view === 'business-overview'">
      <div class="metric-grid">
        <UiMetricCard label="客户档案" icon="customer" :value="state.totals.customers" interactive @click="emit('navigate', 'customers')" />
        <UiMetricCard label="直购订单" icon="order" :value="state.totals.orders" :description="'推广订单 ' + state.totals.promotion_orders + ' 笔'" interactive @click="emit('navigate', 'retail-orders')" />
        <UiMetricCard label="30 天内到期" icon="time" :value="state.totals.renewals_30_days" interactive @click="emit('navigate', 'renewals')" />
        <UiMetricCard label="待结算佣金" icon="quote" :value="formatCents(BigInt(state.totals.pending_commission_cents))" interactive @click="emit('navigate', 'commission')" />
        <UiMetricCard label="未关闭工单" icon="request" :value="state.totals.open_tickets" interactive @click="emit('navigate', 'service-tickets')" />
      </div>
      <UiCard title="日常办理">
        <div class="operations-actions"><UiButton @click="emit('navigate', 'promotion')">推广获客</UiButton><UiButton @click="emit('navigate', 'assisted')">代客下单</UiButton><UiButton @click="emit('navigate', 'funds-overview')">资金总览</UiButton></div>
      </UiCard>
    </template>
    <DealerCustomers v-else-if="view === 'customers'" :state="state" :busy="busy" :submit="submit" :request="request" @navigate="emit('navigate', $event)" />
    <DealerRenewals v-else-if="view === 'renewals'" :rows="state.renewals" :busy="busy || loading" :save-notes="saveRenewalNotes" />
    <UiCard v-else-if="view === 'application-queue'" title="财务申请记录">
      <label class="operations-check"><input v-model="pendingOnly" type="checkbox"> 仅看待处理申请</label>
      <div v-if="applications.length" class="table-scroll">
        <table class="workspace-record-table" role="table" aria-label="财务申请记录">
          <thead role="rowgroup"><tr role="row"><th scope="col" role="columnheader">申请类型</th><th scope="col" role="columnheader">订单或凭证</th><th scope="col" role="columnheader">提交 / 办理时间</th><th scope="col" role="columnheader">状态</th><th scope="col" role="columnheader">详情</th></tr></thead>
          <tbody role="rowgroup"><tr v-for="item in applications" :key="item.id" role="row">
            <td role="cell">{{ item.type }}<small v-if="item.partner" class="operations-meta">{{ item.partner }}</small></td>
            <td role="cell"><span class="workspace-mobile-label" aria-hidden="true">订单或凭证</span>{{ referenceDisplayName(item.reference) }}</td>
            <td role="cell"><span class="workspace-mobile-label" aria-hidden="true">提交 / 办理时间</span><time :datetime="item.handled_at || item.created_at">{{ operationsTime(item.handled_at || item.created_at) }}</time></td>
            <td role="cell"><span class="workspace-mobile-label" aria-hidden="true">状态</span>{{ item.state }}</td>
            <td class="workspace-record-action" role="cell"><UiButton variant="text" compact @click="emit('navigate', item.target, { application: item.id })">查看明细</UiButton></td>
          </tr></tbody>
        </table>
      </div>
      <UiState v-else title="暂无符合条件的申请" />
    </UiCard>
    <DealerTickets v-else-if="view === 'service-tickets' || view === 'vendor-tickets'" :state="state" :role="role" :identity="identity" :busy="busy" :submit="submit" />
    <DealerFunds v-else :state="state" :view="view" :busy="busy" :submit="submit" @navigate="emit('navigate', $event)" />
  </div>
</template>
