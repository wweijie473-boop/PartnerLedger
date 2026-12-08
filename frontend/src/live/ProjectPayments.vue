<script setup>
import { onUnmounted, ref, watch } from 'vue'
import { formatCents } from '../channel/quoteMoney.js'
import { UiBadge, UiButton, UiCard, UiField, UiState } from '../ui/index.js'
import { operationsTime } from './channelOperations.js'

const props = defineProps({ project: { type: Object, required: true }, request: { type: Function, required: true } })
const rows = ref(null)
const loading = ref(true)
const busy = ref('')
const error = ref('')
const notice = ref('')
const references = ref({})
const base = '/api/channel/v1/projects/' + encodeURIComponent(props.project.id) + '/payments'
const labels = { customer: '客户付代理商', channel: '代理商付厂商' }
const statuses = { unrecorded: '未登记', submitted: '待核对收款', received: '已收款' }
const tones = { unrecorded: 'neutral', submitted: 'warning', received: 'success' }
let reading
let disposed = false
const writing = new AbortController()

async function refresh() {
  reading?.abort()
  const controller = new AbortController()
  reading = controller
  if (!rows.value) loading.value = true
  try {
    const result = await props.request(base, { signal: controller.signal })
    if (!controller.signal.aborted) {
      rows.value = result.items
      error.value = ''
    }
  } catch (cause) {
    if (!controller.signal.aborted) error.value = cause.message
  } finally {
    if (reading === controller) loading.value = false
  }
}

async function save(row) {
  if (busy.value || !row.action) return
  const reference = row.action === 'confirm' ? row.reference : references.value[row.leg]?.trim()
  if (!reference) return
  reading?.abort()
  busy.value = row.leg
  error.value = ''
  notice.value = ''
  try {
    await props.request(`${base}/${row.leg}/${row.action}`, { method: 'POST', body: { reference }, signal: writing.signal })
    if (disposed) return
    delete references.value[row.leg]
    notice.value = row.action === 'confirm' ? '已确认收到全额款项。' : '已提交转账凭证编号。'
    await refresh()
  } catch (cause) {
    if (!disposed) error.value = cause.message
  } finally {
    busy.value = ''
  }
}

watch(() => props.project, () => { if (!busy.value) refresh() }, { immediate: true })
onUnmounted(() => {
  disposed = true
  reading?.abort()
  writing.abort()
})
</script>

<template>
  <UiCard title="项目付款" description="按订单锁定报价全额登记，收款状态与履约进度分别记录。">
    <UiState v-if="loading" state="loading" title="正在读取付款记录" />
    <p v-if="error" class="form-error" role="alert">{{ error }} <UiButton compact variant="text" :disabled="!!busy" @click="refresh">刷新付款记录</UiButton></p>
    <p v-if="notice" role="status">{{ notice }}</p>
    <section v-for="row in rows" :key="row.leg" class="payment-record" :aria-label="labels[row.leg]">
      <header><h3>{{ labels[row.leg] }}</h3><UiBadge :tone="tones[row.status]">{{ statuses[row.status] }}</UiBadge></header>
      <dl class="ch-facts">
        <dt>金额</dt><dd><strong>{{ formatCents(BigInt(row.amountCents)) }}</strong></dd>
        <dt>付款方</dt><dd>{{ row.payer }}</dd>
        <dt>收款方</dt><dd>{{ row.payee }}</dd>
        <template v-if="row.reference"><dt>转账凭证编号</dt><dd>{{ row.reference }}</dd></template>
        <template v-if="row.submittedAt"><dt>登记时间</dt><dd><time :datetime="row.submittedAt">{{ operationsTime(row.submittedAt) }}</time></dd></template>
        <template v-if="row.receivedAt"><dt>收款时间</dt><dd><time :datetime="row.receivedAt">{{ operationsTime(row.receivedAt) }}</time></dd></template>
      </dl>
      <form v-if="row.action === 'submit'" class="payment-form" @submit.prevent="save(row)">
        <UiField label="转账凭证编号" required v-slot="{ control }"><input v-bind="control" v-model.trim="references[row.leg]" required maxlength="100" :disabled="!!busy"></UiField>
        <UiButton type="submit" variant="primary" :loading="busy === row.leg" :disabled="!!busy">提交凭证</UiButton>
      </form>
      <UiButton v-else-if="row.action === 'confirm'" variant="primary" :loading="busy === row.leg" :disabled="!!busy" @click="save(row)">确认已收到全额款项</UiButton>
    </section>
  </UiCard>
</template>

<style scoped>
.payment-record { display:grid; justify-items:start; gap:12px; padding-block:16px; border-top:1px solid var(--ui-border); }
.payment-record header { display:flex; align-items:center; flex-wrap:wrap; gap:8px 12px; }
.payment-record h3 { margin:0; font-size:1rem; }
.payment-form { display:grid; gap:10px; width:min(100%, 420px); }
</style>
