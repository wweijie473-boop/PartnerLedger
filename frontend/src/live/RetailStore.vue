<script setup>
import { computed, defineAsyncComponent, onMounted, onUnmounted, ref } from 'vue'
import { ElDialog } from 'element-plus'
import { requestApi } from '../api.js'
import { accountPath, currentSession, saveSession } from '../auth-session.js'
import { formatCents } from '../channel/quoteMoney.js'
import { useSessionAccount } from '../useSessionAccount.js'
import { UiState } from '../ui/index.js'
import StorefrontView from './StorefrontView.vue'
import { customerOrderLink, promotionCheckoutIdentityLink, promotionStoreCheckoutLink, readRetailCatalog, retailApi } from './retailRequest.js'

const RetailDesk = defineAsyncComponent(() => import('./RetailDesk.vue'))

const params = new URLSearchParams(location.search)
const code = params.get('code') || ''
const vendor = params.get('vendor') || ''
const product = ref(params.get('product') || '')
const showCheckout = computed(() => Boolean(code && /^[1-9]\d{0,19}$/.test(product.value)))
const checkoutSignIn = computed(() => promotionCheckoutIdentityLink(code, product.value))
const { account } = useSessionAccount()
const products = ref([])
const storefront = ref(null)
const name = computed(() => storefront.value?.name || '软件商城')
const settings = computed(() => storefront.value?.settings || {})
const checkoutProduct = computed(() => products.value.find(item => item.product_id === product.value && item.unit_cents > 0))
const checkoutTitle = computed(() => checkoutProduct.value ? '订购' + checkoutProduct.value.name : '商品暂不可订购')
const loading = ref(true)
const error = ref('')
const controller = new AbortController()
onUnmounted(() => {
  controller.abort()
  window.removeEventListener('popstate', restoreCheckout)
})

function restoreCheckout() {
  product.value = new URLSearchParams(location.search).get('product') || ''
}

function openCheckout(id) {
  const href = promotionStoreCheckoutLink(code, id)
  try {
    history.pushState({ storefrontCheckout: true }, '', href)
    product.value = id
  } catch {
    location.assign(href)
  }
}

function closeCheckout() {
  product.value = ''
  if (history.state?.storefrontCheckout) {
    history.back()
    return
  }
  const url = new URL(location.href)
  url.searchParams.delete('product')
  if (url.hash === '#storefront-checkout') url.hash = ''
  history.replaceState(history.state, '', url)
}

async function checkoutRequest(path, options) {
  const active = currentSession()
  if (!active) {
    location.replace(checkoutSignIn.value)
    throw new DOMException('登录已失效', 'AbortError')
  }
  try {
    const result = await requestApi(path, { ...options, token: active.token })
    if (currentSession() !== active) throw new DOMException('登录会话已变化', 'AbortError')
    return result
  } catch (cause) {
    if (cause.status === 401 && currentSession() === active) {
      saveSession(null)
      location.replace(checkoutSignIn.value)
    }
    throw cause
  }
}

function openOrder(view, { order_id: id } = {}) {
  if (view === 'retail-orders' && id) location.assign(customerOrderLink(id))
}

onMounted(async () => {
  window.addEventListener('popstate', restoreCheckout)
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
})
</script>

<template>
  <main v-if="loading || error" class="storefront-status">
    <UiState v-if="loading" state="loading" title="正在读取软件商城" />
    <UiState v-else state="error" :title="error"><a :href="code || vendor ? '/retail-store' : '/'">{{ code || vendor ? '浏览软件商城' : '返回渠智链' }}</a></UiState>
  </main>
  <main v-else>
    <StorefrontView :name="name" :settings="settings" :products="products" :code="code" :marketplace="!code && !vendor" @checkout="openCheckout">
      <template #checkout>
        <ElDialog :model-value="showCheckout" :title="checkoutTitle" class="storefront-checkout-dialog"
          width="min(520px, calc(100% - 24px))" align-center destroy-on-close :close-on-click-modal="false"
          @update:model-value="value => { if (!value && showCheckout) closeCheckout() }">
          <section id="storefront-checkout" class="storefront-checkout">
            <template v-if="checkoutProduct">
              <RetailDesk v-if="account?.organization?.kind === 'CUSTOMER'" :key="product" mode="checkout" title="订购" role="customer"
                :identity="account.id" :request="checkoutRequest" embedded @navigate="openOrder" />
              <p v-else-if="account">当前登录的是非企业客户账号。<a :href="accountPath">前往账号页</a>退出后，可用企业客户账号订购。</p>
              <div v-else class="storefront-sign-in">
                <p class="storefront-checkout-price"><strong>{{ formatCents(BigInt(checkoutProduct.unit_cents)) }}</strong>／份<span v-if="checkoutProduct.annual"> · 年度授权</span></p>
                <p>货款付给{{ name }}。登录或注册企业客户账号后，可继续订购。</p>
                <a :href="checkoutSignIn" class="storefront-sign-in-link primary">企业客户登录</a>
                <a :href="promotionCheckoutIdentityLink(code, product, 'register')" class="storefront-sign-in-link">注册企业账号</a>
              </div>
            </template>
            <p v-else>该商品当前没有可用的直购报价。</p>
          </section>
        </ElDialog>
      </template>
    </StorefrontView>
  </main>
</template>

<style scoped>
.storefront-status { width:min(1120px,calc(100% - 32px)); margin:24px auto; }
.storefront-checkout { max-height:60vh; max-height:60dvh; overflow-y:auto; overscroll-behavior:contain; }
.storefront-sign-in { display:flex; flex-wrap:wrap; align-items:center; gap:8px 14px; }
.storefront-sign-in p { flex-basis:100%; margin:0; }
.storefront-checkout-price strong { color:var(--store-ink); font-size:1.3rem; }
.storefront-sign-in-link { display:inline-flex; align-items:center; min-height:44px; padding:0 12px; color:var(--store-accent); font-weight:600; }
.storefront-sign-in-link.primary { color:white; background:var(--store-accent); text-decoration:none; }
</style>
