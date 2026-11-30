<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { requestApi } from '../api.js'
import { formatCents } from '../channel/quoteMoney.js'
import { UiIcon, UiState } from '../ui/index.js'
import { customerCheckoutLink, readRetailCatalog, retailApi } from './retailRequest.js'

const params = new URLSearchParams(location.search)
const code = params.get('code') || ''
const valid = /^[a-f\d]{32}$/.test(code)
const endpoint = '/store/' + code
const products = ref([])
const brand = computed(() => products.value[0]?.manufacturer || '厂商订购专区')
const loading = ref(true)
const error = ref('')
const money = cents => formatCents(BigInt(cents))
const controller = new AbortController()
onUnmounted(() => controller.abort())

onMounted(async () => {
  try {
    if (!valid) throw new Error('请从代理商提供的推广二维码或订购链接进入。')
    products.value = await readRetailCatalog(path => requestApi(path, { signal: controller.signal }), retailApi + endpoint)
    if (products.value[0]) document.title = products.value[0].manufacturer + ' · 软件订购'
  } catch (cause) {
    if (!controller.signal.aborted) error.value = cause.message
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div class="retail-store">
    <header class="store-header">
      <div class="store-wrap store-brand">
        <UiIcon name="catalog" :size="24" />
        <span>{{ brand }}</span>
        <a class="store-tag" href="/">渠智链</a>
      </div>
    </header>
    <main class="store-wrap">
      <UiState v-if="loading" state="loading" title="正在读取订购信息" />
      <UiState v-else-if="error" state="error" :title="error" />
      <template v-else-if="products.length">
        <section class="store-intro">
          <h1>企业软件订购</h1>
          <p>从厂商目录选择产品，以企业客户身份登录并确认订单。订购费用由厂商收取。</p>
        </section>
        <div class="store-catalog">
          <article v-for="item in products" :key="item.product_id" class="store-product">
            <span v-if="item.category" class="product-category">{{ item.category }}</span>
            <h2>{{ item.name }}</h2>
            <p class="product-version">{{ item.version }}{{ item.annual ? ' · 年度授权' : '' }}</p>
            <p v-if="item.summary || item.description">{{ item.summary || item.description }}</p>
            <div class="product-action">
              <strong>{{ money(item.unit_cents) }} <small>／份</small></strong>
              <a class="store-order-link" :href="customerCheckoutLink(code, item.product_id)" :aria-label="'登录并订购' + item.name">登录并订购</a>
            </div>
          </article>
        </div>
      </template>
      <UiState v-else title="厂商暂未上架可订购产品" />
    </main>
    <footer class="store-wrap store-footer">渠智链 · 厂商订购专区</footer>
  </div>
</template>

<style scoped>
.retail-store { min-height:100vh; color:var(--ui-ink); background:var(--ui-canvas); }
.store-wrap { width:min(1080px, calc(100% - 36px)); margin-inline:auto; }
.store-header { border-bottom:1px solid var(--ui-border); background:var(--ui-surface); }
.store-brand { min-height:66px; display:flex; align-items:center; gap:10px; font-size:18px; font-weight:700; }
.store-tag { margin-left:auto; font-size:13px; color:var(--ui-ink-secondary); font-weight:600; }
.store-intro { margin-block:24px; padding:clamp(24px,6vw,56px); background:var(--ui-ink); color:var(--ui-surface); }
.store-intro h1 { margin:0; font-size:clamp(30px,5vw,48px); font-weight:400; }
.store-intro p { margin:12px 0 0; color:var(--carbon-header); }
.store-catalog { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(280px,100%),1fr)); gap:16px; }
.store-product { display:flex; flex-direction:column; gap:10px; padding:24px; border:1px solid var(--ui-border); background:var(--ui-surface); }
.store-product h2,.store-product p { margin:0; }
.product-category,.product-version,.store-footer { color:var(--ui-ink-secondary); font-size:13px; }
.product-action { display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:12px; margin-top:auto; padding-top:16px; }
.product-action strong { font-size:22px; }
.product-action small { font-size:12px; color:var(--ui-ink-secondary); font-weight:400; }
.store-order-link { display:inline-flex; align-items:center; min-height:var(--ui-control-height); padding-inline:16px; background:var(--ui-accent); color:var(--ui-on-accent); font-weight:500; text-decoration:none; }
.store-order-link:hover { background:var(--ui-accent-hover); }
.store-footer { padding-block:24px; }
</style>
