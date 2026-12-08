<script setup>
import { computed } from 'vue'
import { organizationLogo } from '../entrances.js'
import { formatCents } from '../channel/quoteMoney.js'
import { UiIcon, UiState } from '../ui/index.js'
import { customerCheckoutLink } from './retailRequest.js'
import { imageThumbnail } from './manufacturerMedia.js'

const props = defineProps({
  name: { type: String, required: true },
  settings: { type: Object, required: true },
  products: { type: Array, required: true },
  code: { type: String, default: '' },
  preview: Boolean,
})
const logo = computed(() => props.settings.logo || organizationLogo(props.name, 'vendor'))
</script>

<template>
  <div class="storefront" :class="'theme-' + (settings.theme || 'blue')">
    <header class="storefront-brand">
      <div class="storefront-wrap brand-row">
        <img v-if="logo" :src="imageThumbnail(logo)" alt="" referrerpolicy="no-referrer" class="brand-logo">
        <UiIcon v-else name="catalog" :size="26" />
        <strong>{{ name }}</strong>
        <a v-if="!preview" href="/">渠智链</a>
      </div>
    </header>
    <div class="storefront-wrap">
      <section class="storefront-hero" :class="{ 'has-cover': settings.cover }">
        <div class="hero-text">
          <h1>{{ settings.title || '企业软件订购' }}</h1>
          <p v-if="settings.intro">{{ settings.intro }}</p>
          <a v-if="products.length && !preview" href="#storefront-products">查看商品 <span aria-hidden="true">↓</span></a>
        </div>
        <img v-if="settings.cover" :src="settings.cover" alt="" referrerpolicy="no-referrer" class="hero-image">
      </section>
      <section id="storefront-products" class="product-section" aria-labelledby="storefront-catalog-title">
        <h2 id="storefront-catalog-title">{{ settings.catalog_title || '可订购软件' }}</h2>
        <div v-if="products.length" class="product-grid" :class="{ 'is-list': settings.layout === 'list' }">
          <article v-for="item in products" :key="item.product_id" class="product-card">
            <img v-if="item.media?.cover" :src="imageThumbnail(item.media.cover)" :alt="item.name" loading="lazy" class="product-cover">
            <p class="product-version">{{ item.version }}{{ item.annual ? ' · 年度授权' : '' }}</p>
            <h3><img v-if="item.media?.icon" :src="imageThumbnail(item.media.icon)" loading="lazy" alt="" class="product-icon">{{ item.name }}</h3>
            <p v-if="item.description" class="product-description">{{ item.description }}</p>
            <details v-if="item.media?.gallery?.length" class="product-details">
              <summary>查看商品详情图</summary>
              <figure v-for="(photo, index) in item.media.gallery" :key="index">
                <img :src="photo.url" :alt="photo.caption || item.name" loading="lazy">
                <figcaption v-if="photo.caption">{{ photo.caption }}</figcaption>
              </figure>
            </details>
            <div class="product-action">
              <strong>{{ formatCents(BigInt(item.unit_cents)) }} <small>／份</small></strong>
              <a v-if="code && !preview" class="store-order-link" :href="customerCheckoutLink(code, item.product_id)"
                :aria-label="'登录并订购' + item.name">登录并订购</a>
            </div>
          </article>
        </div>
        <UiState v-else title="厂商暂未上架可订购产品" />
        <p v-if="products.length && !code && !preview" class="storefront-help">请通过代理商提供的推广链接订购。</p>
      </section>
      <footer class="storefront-footer">{{ name }} · 渠智链厂商专区</footer>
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
.brand-row a { margin-left:auto; flex:none; color:inherit; font-size:.875rem; }
.brand-logo { width:36px; height:36px; flex:none; object-fit:contain; }
.storefront-hero { display:grid; margin-block:24px 32px; background:var(--store-bg); border-left:5px solid var(--store-accent); }
.storefront-hero.has-cover { grid-template-columns:minmax(0,1fr) minmax(0,.9fr); }
.hero-text { padding:clamp(24px,5vw,64px); }
.hero-text h1 { margin:0; font-size:clamp(1.75rem,4.8vw,3.25rem); line-height:1.15; }
.hero-text p { margin:14px 0 0; max-width:48ch; white-space:pre-wrap; }
.hero-text a { display:inline-flex; gap:8px; margin-top:20px; color:var(--store-accent); font-weight:600; }
.hero-image { width:100%; height:100%; max-height:380px; min-height:180px; object-fit:cover; }
.product-section h2 { margin:0 0 14px; font-size:1.35rem; }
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
.product-version,.storefront-help,.storefront-footer { font-size:.875rem; }
.product-description { white-space:pre-wrap; }
.product-action { display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:10px; margin-top:auto; padding-top:12px; }
.product-action strong { font-size:1.35rem; }
.product-action small { font-size:.8rem; font-weight:400; }
.store-order-link { display:inline-flex; align-items:center; min-height:44px; padding-inline:14px; background:var(--store-accent); color:#fff; text-decoration:none; }
.store-order-link:hover { text-decoration:underline; }
.storefront-footer { margin-top:26px; padding-block:20px; border-top:1px solid #dce1e8; }
@media(max-width:620px) {
  .storefront-hero.has-cover { grid-template-columns:minmax(0,1fr); }
  .hero-image { height:180px; min-height:0; }
}
</style>
