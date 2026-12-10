<script setup>
import { computed, ref } from 'vue'
import { organizationLogo } from '../entrances.js'
import { formatCents } from '../channel/quoteMoney.js'
import { UiIcon, UiState } from '../ui/index.js'
import { customerCheckoutLink, customerInquiryLink, promotionStoreCheckoutLink } from './retailRequest.js'
import { imageThumbnail } from './manufacturerMedia.js'

const props = defineProps({
  name: { type: String, required: true },
  settings: { type: Object, required: true },
  products: { type: Array, required: true },
  code: { type: String, default: '' },
  marketplace: Boolean,
  preview: Boolean,
})
const emit = defineEmits(['checkout'])
const logo = computed(() => props.settings.logo || (props.marketplace ? '/brand/partnerledger-logo.png' : organizationLogo(props.name, 'vendor')))
const search = ref('')
const manufacturer = ref('')
const category = ref('')
const categoryName = item => item.category || '未分类'
const manufacturers = computed(() => [...new Map(props.products.map(item => [item.manufacturer_id, item.manufacturer])).entries()]
  .sort((left, right) => left[1].localeCompare(right[1], 'zh-CN')))
const categories = computed(() => [...new Set(props.products.map(categoryName))].sort((left, right) => left.localeCompare(right, 'zh-CN')))
const matching = computed(() => {
  const terms = search.value.normalize('NFKC').trim().toLocaleLowerCase('zh-CN').split(/\s+/).filter(Boolean)
  return props.products.filter(item => {
    const text = [item.name, item.manufacturer, item.version, categoryName(item)].join(' ').normalize('NFKC').toLocaleLowerCase('zh-CN')
    return (!manufacturer.value || item.manufacturer_id === manufacturer.value) &&
      (!category.value || categoryName(item) === category.value) && terms.every(term => text.includes(term))
  })
})
const authorization = item => item.annual ? '年度授权' : item.license_term || '以厂商说明为准'
const manufacturerLink = id => '/retail-store?' + new URLSearchParams({ vendor: id })
const hasDirectOffers = computed(() => props.products.some(item => item.unit_cents > 0))
const checkoutLink = product => props.code ? promotionStoreCheckoutLink(props.code, product) : customerCheckoutLink('', product)

function openCheckout(event, product) {
  if (!props.code || event.button > 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  event.preventDefault()
  emit('checkout', product)
}
</script>

<template>
  <div class="storefront" :class="'theme-' + (settings.theme || 'blue')">
    <header class="storefront-brand">
      <div class="storefront-wrap brand-row">
        <img v-if="logo" :src="imageThumbnail(logo)" alt="" referrerpolicy="no-referrer" class="brand-logo">
        <UiIcon v-else name="catalog" :size="26" />
        <strong>{{ name }}</strong>
        <nav v-if="!preview" class="storefront-nav"><a v-if="!marketplace" href="/retail-store">软件商城</a><a href="/">渠智链首页</a></nav>
      </div>
    </header>
    <div class="storefront-wrap">
      <section class="storefront-hero" :class="{ 'has-cover': settings.cover }">
        <div class="hero-text">
          <h1>{{ settings.title || (marketplace ? '软件商城' : '企业软件订购') }}</h1>
          <p v-if="settings.intro">{{ settings.intro }}</p>
          <a v-if="products.length && !preview" href="#storefront-products">查看商品 <span aria-hidden="true">↓</span></a>
        </div>
        <img v-if="settings.cover" :src="settings.cover" alt="" referrerpolicy="no-referrer" class="hero-image">
      </section>
      <slot name="checkout" />
      <section id="storefront-products" class="product-section" aria-labelledby="storefront-catalog-title">
        <h2 id="storefront-catalog-title">{{ marketplace ? '软件目录' : settings.catalog_title || '产品目录' }}</h2>
        <p v-if="code && !hasDirectOffers" class="storefront-purchase-note" role="status">{{ name }}暂未开放直购。已发布的商品可在这里浏览。</p>
        <p v-else-if="code" class="storefront-purchase-note">选择商品后可在本专区下单，货款直接付给{{ name }}。</p>
        <div v-if="products.length && !preview" class="marketplace-filters" role="search" aria-label="搜索软件">
          <label>查找软件<input v-model="search" type="search" placeholder="软件名称、厂商或类别"></label>
          <label v-if="marketplace">厂商<select v-model="manufacturer"><option value="">全部厂商</option><option v-for="[id, label] in manufacturers" :key="id" :value="id">{{ label }}</option></select></label>
          <label>类别<select v-model="category"><option value="">全部类别</option><option v-for="label in categories" :key="label" :value="label">{{ label }}</option></select></label>
        </div>
        <div v-if="matching.length" class="product-grid" :class="{ 'is-list': settings.layout === 'list' }">
          <article v-for="item in matching" :key="item.product_id" class="product-card">
            <img v-if="item.media?.cover" :src="imageThumbnail(item.media.cover)" :alt="item.name" loading="lazy" class="product-cover">
            <p class="product-version">{{ categoryName(item) }} · {{ item.version }}</p>
            <h3><img v-if="item.media?.icon" :src="imageThumbnail(item.media.icon)" loading="lazy" alt="" class="product-icon">{{ item.name }}</h3>
            <a v-if="marketplace" class="manufacturer-link" :href="manufacturerLink(item.manufacturer_id)">{{ item.manufacturer }}专区</a>
            <dl class="product-facts"><dt>授权周期</dt><dd>{{ authorization(item) }}</dd></dl>
            <details class="product-details">
              <summary>商品详情</summary>
              <p v-if="item.description" class="product-description">{{ item.description }}</p>
              <dl class="product-facts"><dt>售后信息</dt><dd>{{ item.support || '请与厂商确认售后安排' }}</dd></dl>
              <figure v-for="(photo, index) in item.media?.gallery" :key="index">
                <img :src="photo.url" :alt="photo.caption || item.name" loading="lazy">
                <figcaption v-if="photo.caption">{{ photo.caption }}</figcaption>
              </figure>
            </details>
            <div class="product-action">
              <strong v-if="item.unit_cents > 0">{{ formatCents(BigInt(item.unit_cents)) }} <small>／份</small></strong>
              <span v-else>{{ code ? '暂未开放直购' : '项目询价' }}</span>
              <a v-if="!preview && item.unit_cents > 0" class="store-order-link" :href="checkoutLink(item.product_id)"
                :aria-label="'立即订购 ' + item.name" :aria-haspopup="code ? 'dialog' : undefined" @click="openCheckout($event, item.product_id)">立即订购</a>
              <a v-if="!preview && !code" class="store-inquiry-link" :href="customerInquiryLink(item.product_id)"
                :aria-label="'发起项目询价 ' + item.name">发起项目询价</a>
            </div>
          </article>
        </div>
        <UiState v-else :title="products.length ? '没有匹配的软件' : '暂无已发布的软件'" />
      </section>
      <footer class="storefront-footer">{{ name }} · 渠智链</footer>
    </div>
  </div>
</template>

<style scoped>
.storefront { --store-accent:#174dda; --store-bg:#eaf0ff; --store-ink:#12285a; --store-surface:#fff; color:var(--store-ink); background:#f7f8fa; overflow-wrap:anywhere; }
.theme-green { --store-accent:#087552; --store-bg:#e6f3ec; --store-ink:#143c32; }
.theme-amber { --store-accent:#8d4514; --store-bg:#fff0de; --store-ink:#542807; }
.theme-ink { --store-accent:#3d3f69; --store-bg:#ededf5; --store-ink:#252641; }
.storefront-wrap { width:min(1120px,calc(100% - 32px)); margin-inline:auto; }
.storefront-brand { background:var(--store-surface); border-bottom:1px solid #dce1e8; }
.brand-row { display:flex; align-items:center; gap:12px; min-height:64px; }
.brand-row strong { font-size:1.125rem; min-width:0; }
.storefront-nav { display:flex; flex-wrap:wrap; gap:10px 18px; justify-content:flex-end; margin-left:auto; }
.storefront-nav a { color:inherit; font-size:.875rem; }
.brand-logo { width:36px; height:36px; flex:none; object-fit:contain; }
.storefront-hero { display:grid; margin-block:24px 32px; background:var(--store-bg); border-left:5px solid var(--store-accent); }
.storefront-hero.has-cover { grid-template-columns:minmax(0,1fr) minmax(0,.9fr); }
.hero-text { padding:clamp(24px,5vw,64px); }
.hero-text h1 { margin:0; font-size:clamp(1.75rem,4.8vw,3.25rem); line-height:1.15; }
.hero-text p { margin:14px 0 0; max-width:48ch; white-space:pre-wrap; }
.hero-text a { display:inline-flex; gap:8px; margin-top:20px; color:var(--store-accent); font-weight:600; }
.hero-image { width:100%; height:100%; max-height:380px; min-height:180px; object-fit:cover; }
.product-section h2 { margin:0 0 14px; font-size:1.35rem; }
.storefront-purchase-note { margin:0 0 16px; padding:10px 12px; background:var(--store-bg); color:inherit; }
.marketplace-filters { display:grid; grid-template-columns:2fr 1fr 1fr; gap:12px; margin-bottom:18px; }
.marketplace-filters label { display:grid; gap:5px; min-width:0; font-size:.875rem; }
.marketplace-filters :is(input, select) { width:100%; min-height:44px; padding:8px 10px; color:inherit; background:#fff; border:1px solid #c1cbdc; }
.product-grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(265px,100%),1fr)); gap:14px; }
.product-grid.is-list { grid-template-columns:minmax(0,1fr); }
.product-card { display:flex; flex-direction:column; gap:8px; padding:20px; border:1px solid #dce1e8; background:var(--store-surface); }
.product-card h3,.product-card p { margin:0; }
.product-card h3 { display:flex; align-items:center; gap:8px; }
.product-icon { width:28px; height:28px; object-fit:contain; flex:none; }
.product-cover { width:100%; aspect-ratio: 16 / 9; object-fit:contain; background:var(--store-bg); }
.product-details summary { cursor:pointer; color:var(--store-accent); }
.product-details figure { margin:10px 0 0; }
.product-details figure img { display:block; width:100%; max-width:760px; height:auto; }
.product-details figcaption { margin-top:4px; font-size:.875rem; }
.product-version,.storefront-footer { font-size:.875rem; }
.product-description { white-space:pre-wrap; }
.manufacturer-link,.store-inquiry-link { color:var(--store-accent); }
.product-facts { display:grid; grid-template-columns:auto 1fr; gap:4px 10px; margin:0; font-size:.875rem; }
.product-facts dd { margin:0; white-space:pre-wrap; }
.product-details[open] > :is(p, dl) { margin-top:8px; }
.product-action { display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:10px; margin-top:auto; padding-top:12px; }
.product-action strong { font-size:1.35rem; }
.product-action small { font-size:.8rem; font-weight:400; }
.store-order-link { display:inline-flex; align-items:center; min-height:44px; padding-inline:14px; background:var(--store-accent); color:#fff; text-decoration:none; }
.store-order-link:hover { text-decoration:underline; }
.store-inquiry-link { display:inline-flex; align-items:center; min-height:44px; }
.storefront-footer { margin-top:26px; padding-block:20px; border-top:1px solid #dce1e8; }
@media(max-width:620px) {
  .marketplace-filters { grid-template-columns:repeat(2,minmax(0,1fr)); }
  .marketplace-filters label:first-child { grid-column:1 / -1; }
  .storefront-hero.has-cover { grid-template-columns:minmax(0,1fr); }
  .hero-image { height:180px; min-height:0; }
}
</style>
