<script setup>
import { computed, defineAsyncComponent, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { requestApi } from '../api.js'
import { accountPath, currentSession, saveSession } from '../auth-session.js'
import { useSessionAccount } from '../useSessionAccount.js'
import { UiState } from '../ui/index.js'
import StorefrontView from './StorefrontView.vue'
import { customerOrderLink, promotionCheckoutIdentityLink, readRetailCatalog, retailApi } from './retailRequest.js'

const RetailDesk = defineAsyncComponent(() => import('./RetailDesk.vue'))

const params = new URLSearchParams(location.search)
const code = params.get('code') || ''
const vendor = params.get('vendor') || ''
const product = params.get('product') || ''
const showCheckout = Boolean(code && /^[1-9]\d{0,19}$/.test(product))
const checkoutSignIn = showCheckout ? promotionCheckoutIdentityLink(code, product) : ''
const { account } = useSessionAccount()
const products = ref([])
const storefront = ref(null)
const name = computed(() => storefront.value?.name || '软件商城')
const settings = computed(() => storefront.value?.settings || {})
const checkoutProduct = computed(() => products.value.find(item => item.product_id === product && item.unit_cents > 0))
const loading = ref(true)
const error = ref('')
const controller = new AbortController()
onUnmounted(() => controller.abort())

async function checkoutRequest(path, options) {
  const active = currentSession()
  if (!active) {
    location.replace(checkoutSignIn)
    throw new DOMException('登录已失效', 'AbortError')
  }
  try {
    const result = await requestApi(path, { ...options, token: active.token })
    if (currentSession() !== active) throw new DOMException('登录会话已变化', 'AbortError')
    return result
  } catch (cause) {
    if (cause.status === 401 && currentSession() === active) {
      saveSession(null)
      location.replace(checkoutSignIn)
    }
    throw cause
  }
}

function openOrder(view, { order_id: id } = {}) {
  if (view === 'retail-orders' && id) location.assign(customerOrderLink(id))
}

onMounted(async () => {
  try {
    const query = new URLSearchParams(code ? { code } : vendor ? { vendor } : {})
    products.value = await readRetailCatalog(async path => {
      const page = await requestApi(path, { signal: controller.signal })
      if (page.storefront) storefront.value = page.storefront
      return page
    }, retailApi + '/marketplace?' + query)
    document.title = name.value + ' · 渠智链'
  } catch (cause) {
    if (!controller.signal.aborted) error.value = cause.message
  } finally {
    loading.value = false
  }
  if (showCheckout && !error.value) {
    await nextTick()
    document.getElementById('storefront-checkout')?.scrollIntoView()
  }
})
</script>

<template>
  <main v-if="loading || error" class="storefront-status">
    <UiState v-if="loading" state="loading" title="正在读取软件商城" />
    <UiState v-else state="error" :title="error"><a :href="code || vendor ? '/retail-store' : '/'">{{ code || vendor ? '浏览软件商城' : '返回渠智链' }}</a></UiState>
  </main>
  <main v-else>
    <StorefrontView :name="name" :settings="settings" :products="products" :code="code" :marketplace="!code && !vendor">
      <template #checkout>
        <section v-if="showCheckout" id="storefront-checkout" class="storefront-checkout" aria-labelledby="storefront-checkout-title">
          <h2 id="storefront-checkout-title">{{ checkoutProduct ? '订购' + checkoutProduct.name : '商品暂不可订购' }}</h2>
          <template v-if="checkoutProduct">
            <RetailDesk v-if="account?.organization?.kind === 'CUSTOMER'" mode="checkout" title="订购" role="customer"
              :identity="account.id" :request="checkoutRequest" embedded @navigate="openOrder" />
            <p v-else-if="account">当前登录的是非企业客户账号。<a :href="accountPath">前往账号页</a>退出后，可用企业客户账号订购。</p>
            <div v-else class="storefront-sign-in">
              <p>登录或注册企业客户账号，返回本专区继续下单。</p>
              <a :href="checkoutSignIn" class="storefront-sign-in-link">企业客户登录</a>
              <a :href="promotionCheckoutIdentityLink(code, product, 'register')" class="storefront-sign-in-link">注册企业账号</a>
            </div>
          </template>
          <p v-else>该商品当前没有可用的直购报价。<a href="#storefront-products">返回商品目录</a></p>
        </section>
      </template>
    </StorefrontView>
  </main>
</template>

<style scoped>
.storefront-status { width:min(1120px,calc(100% - 32px)); margin:24px auto; }
.storefront-checkout { margin-bottom:24px; padding:clamp(16px, 4vw, 26px); border:1px solid #dce1e8; background:var(--store-surface); }
.storefront-checkout h2 { margin:0 0 14px; font-size:1.35rem; }
.storefront-sign-in { display:flex; flex-wrap:wrap; align-items:center; gap:8px 14px; }
.storefront-sign-in p { flex-basis:100%; margin:0; }
.storefront-sign-in-link { display:inline-flex; align-items:center; min-height:44px; color:var(--store-accent); font-weight:600; }
</style>
