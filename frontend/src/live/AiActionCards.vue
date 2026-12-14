<script setup>
import { reactive } from 'vue'
import { formatCentsYuan, navigateInternalPath, submitQuickPurchaseOrder } from './aiActionHelper.js'

const props = defineProps({
  actions: { type: Array, default: () => [] },
  role: { type: String, required: true },
  request: { type: Function, required: true },
})
const emit = defineEmits(['navigate', 'refresh'])

const purchaseState = reactive({})

function stateFor(idx, action) {
  if (!purchaseState[idx]) {
    purchaseState[idx] = {
      quantity: Math.max(1, Number(action.quantity) || 1),
      busy: false,
      error: '',
      createdOrder: null,
    }
  }
  return purchaseState[idx]
}

function openPath(path) {
  navigateInternalPath(path, props.role, (view, params) => emit('navigate', view, params))
}

async function confirmQuickPurchase(idx, action) {
  const st = stateFor(idx, action)
  if (st.busy || st.createdOrder) return
  st.busy = true
  st.error = ''
  try {
    const created = await submitQuickPurchaseOrder(props.request, action, st.quantity)
    st.createdOrder = created
    emit('refresh')
    if (action.mode === 'customer_direct' && created?.id) {
      openPath(`/login/customer?view=retail-orders&order_id=${encodeURIComponent(created.id)}`)
    }
  } catch (cause) {
    st.error = cause?.message || '下单失败，请核对商品状态后重试。'
  } finally {
    st.busy = false
  }
}
</script>

<template>
  <div v-if="actions?.length" class="ai-action-cards">
    <template v-for="(action, idx) in actions" :key="idx">
      <!-- Page navigation & UI walkthrough card -->
      <section v-if="action.type === 'navigate'" class="ai-site-card ai-site-card-nav" data-testid="ai-nav-card">
        <div class="ai-site-card-head">
          <div class="ai-site-card-title-row">
            <span class="ai-site-pill">页面直达与界面指引</span>
            <strong>{{ action.label }}</strong>
          </div>
          <code class="ai-site-url">{{ action.path }}</code>
        </div>
        <p v-if="action.summary" class="ai-site-summary">{{ action.summary }}</p>
        <ol v-if="action.guide_steps?.length" class="ai-site-steps">
          <li v-for="(step, sIdx) in action.guide_steps" :key="sIdx">{{ step }}</li>
        </ol>
        <div class="ai-site-card-foot">
          <button type="button" class="ai-site-btn-primary" @click="openPath(action.path)">
            {{ action.auto_open ? '已打开页面 · 再次定位' : '立即打开该页面 →' }}
          </button>
        </div>
      </section>

      <!-- Real-time direct data update receipt -->
      <section v-else-if="action.type === 'refresh'" class="ai-site-card ai-site-card-refresh" data-testid="ai-refresh-card">
        <div class="ai-site-refresh-row">
          <span class="ai-site-check">✓</span>
          <div class="ai-site-refresh-copy">
            <strong>{{ action.summary || '数据已实时写入并同步刷新界面' }}</strong>
            <span>无需手动刷新，相关台账已自动更新</span>
          </div>
          <button v-if="action.path" type="button" class="ai-site-btn-ghost" @click="openPath(action.path)">
            前往查看
          </button>
        </div>
      </section>

      <!-- Sensitive financial confirmation card: Quick Purchase / Assisted Order -->
      <section v-else-if="action.type === 'quick_purchase'" class="ai-site-card ai-site-card-purchase" data-testid="ai-purchase-card">
        <div class="ai-site-card-head">
          <div class="ai-site-card-title-row">
            <span class="ai-site-pill is-amber">人工核对确认</span>
            <strong>{{ action.mode === 'customer_direct' ? '一键下单 · 确认后直达付款' : '代客一键开单 · 人工确认' }}</strong>
          </div>
        </div>
        <div class="ai-purchase-grid">
          <div v-if="action.customer_name" class="ai-purchase-row">
            <span>目标客户</span>
            <strong>{{ action.customer_name }}</strong>
          </div>
          <div v-if="action.reseller_name" class="ai-purchase-row">
            <span>专属代理商</span>
            <strong>{{ action.reseller_name }}</strong>
          </div>
          <div class="ai-purchase-row">
            <span>软件商品</span>
            <strong>{{ action.product_name }} {{ action.product_version }}</strong>
          </div>
          <div class="ai-purchase-row">
            <span>软件厂商</span>
            <span>{{ action.manufacturer }}（{{ action.annual ? '年度订阅授权' : '标准授权' }}）</span>
          </div>
          <div class="ai-purchase-row">
            <span>实时单价</span>
            <span>¥{{ action.unit_yuan }}</span>
          </div>
          <div class="ai-purchase-row">
            <span>订购套数</span>
            <input
              v-model.number="stateFor(idx, action).quantity"
              type="number"
              min="1"
              max="10000"
              class="ai-purchase-qty"
              :disabled="stateFor(idx, action).busy || Boolean(stateFor(idx, action).createdOrder)"
              aria-label="订购套数"
            />
          </div>
          <div class="ai-purchase-row is-total">
            <span>应付总额</span>
            <strong>¥{{ formatCentsYuan((Number(action.unit_cents) || 0) * Math.max(1, Number(stateFor(idx, action).quantity) || 1)) }}</strong>
          </div>
        </div>
        <p v-if="stateFor(idx, action).error" class="ai-site-error">{{ stateFor(idx, action).error }}</p>
        <div v-if="stateFor(idx, action).createdOrder" class="ai-purchase-done">
          <span>✓ 订单 #{{ stateFor(idx, action).createdOrder.id }} 已生成</span>
          <button
            type="button"
            class="ai-site-btn-primary"
            @click="openPath(action.mode === 'customer_direct' ? `/login/customer?view=retail-orders&order_id=${encodeURIComponent(stateFor(idx, action).createdOrder.id)}` : '/login/dealer?view=retail-orders')"
          >
            {{ action.mode === 'customer_direct' ? '前往付款页 →' : '查看代客订单 →' }}
          </button>
        </div>
        <div v-else class="ai-site-card-foot">
          <span class="ai-site-hint">敏感交易需本人确认，点击后即刻创建正式订单</span>
          <button
            type="button"
            class="ai-site-btn-primary"
            :disabled="stateFor(idx, action).busy"
            @click="confirmQuickPurchase(idx, action)"
          >
            {{ stateFor(idx, action).busy ? '正在生成订单…' : (action.mode === 'customer_direct' ? '确认下单并前往付款' : '确认一键开单') }}
          </button>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped>
.ai-action-cards {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 10px;
}

.ai-site-card {
  border-radius: 12px;
  border: 1px solid #d9e2ec;
  background: #f8fafc;
  padding: 12px 14px;
  font-size: 13px;
  color: #102a43;
}

.ai-site-card-nav {
  background: linear-gradient(180deg, #f8fbff 0%, #f1f7ff 100%);
  border-color: #c8defd;
}

.ai-site-card-refresh {
  background: #f0fdf4;
  border-color: #bbf7d0;
}

.ai-site-card-purchase {
  background: linear-gradient(180deg, #fffdf7 0%, #fff8eb 100%);
  border-color: #fcd34d;
}

.ai-site-card-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  margin-bottom: 6px;
}

.ai-site-card-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.ai-site-pill {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  background: #dbeafe;
  color: #1d4ed8;
}

.ai-site-pill.is-amber {
  background: #fef3c7;
  color: #b45309;
}

.ai-site-url {
  font-size: 11.5px;
  color: #2563eb;
  background: rgba(255, 255, 255, 0.85);
  border: 1px solid #dbeafe;
  border-radius: 6px;
  padding: 2px 7px;
  word-break: break-all;
}

.ai-site-summary {
  margin: 0 0 8px;
  color: #334e68;
  line-height: 1.5;
}

.ai-site-steps {
  margin: 0 0 10px;
  padding-left: 18px;
  color: #243b53;
  line-height: 1.55;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.ai-site-card-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.ai-site-hint {
  font-size: 11.5px;
  color: #627d98;
}

.ai-site-btn-primary {
  border: 0;
  border-radius: 8px;
  background: #0f62fe;
  color: #ffffff;
  font-size: 12.5px;
  font-weight: 600;
  padding: 7px 14px;
  cursor: pointer;
  transition: background-color 0.14s ease;
}

.ai-site-btn-primary:hover:not(:disabled) {
  background: #0353e9;
}

.ai-site-btn-primary:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.ai-site-btn-ghost {
  border: 1px solid #86efac;
  border-radius: 8px;
  background: #ffffff;
  color: #15803d;
  font-size: 12px;
  font-weight: 600;
  padding: 5px 10px;
  cursor: pointer;
  white-space: nowrap;
}

.ai-site-refresh-row {
  display: flex;
  align-items: center;
  gap: 10px;
}

.ai-site-check {
  display: inline-grid;
  place-items: center;
  width: 24px;
  height: 24px;
  border-radius: 999px;
  background: #16a34a;
  color: #ffffff;
  font-weight: 700;
  flex-shrink: 0;
}

.ai-site-refresh-copy {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.ai-site-refresh-copy span {
  font-size: 11.5px;
  color: #15803d;
}

.ai-purchase-grid {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 8px 0 10px;
  padding: 10px 12px;
  border-radius: 9px;
  background: rgba(255, 255, 255, 0.85);
  border: 1px solid #fde68a;
}

.ai-purchase-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  font-size: 12.5px;
}

.ai-purchase-row > span:first-child {
  color: #627d98;
}

.ai-purchase-row.is-total {
  padding-top: 6px;
  margin-top: 2px;
  border-top: 1px dashed #fcd34d;
  font-size: 14px;
}

.ai-purchase-row.is-total strong {
  color: #b45309;
  font-size: 16px;
}

.ai-purchase-qty {
  width: 78px;
  height: 28px;
  padding: 0 8px;
  border: 1px solid #cbd5e1;
  border-radius: 6px;
  font-size: 13px;
  text-align: right;
}

.ai-purchase-done {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 10px;
  border-radius: 8px;
  background: #dcfce7;
  color: #166534;
  font-weight: 600;
}

.ai-site-error {
  margin: 0 0 8px;
  color: #b91c1c;
  font-size: 12px;
}
</style>
