<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { requestApi } from '../api.js'
import { UiState } from '../ui/index.js'
import StorefrontView from './StorefrontView.vue'
import { readRetailCatalog, retailApi } from './retailRequest.js'

const params = new URLSearchParams(location.search)
const code = params.get('code') || ''
const vendor = params.get('vendor') || ''
const products = ref([])
const storefront = ref(null)
const name = computed(() => storefront.value?.name || products.value[0]?.manufacturer || '厂商订购专区')
const settings = computed(() => storefront.value?.settings || {})
const loading = ref(true)
const error = ref('')
const controller = new AbortController()
onUnmounted(() => controller.abort())

onMounted(async () => {
  try {
    let endpoint
    if (/^[a-f\d]{32}$/.test(code)) endpoint = '/store/' + code
    else if (!code && /^[1-9]\d*$/.test(vendor)) endpoint = '/showroom/' + vendor
    else throw new Error('请从厂商专区链接或代理商推广二维码进入。')
    products.value = await readRetailCatalog(async path => {
      const page = await requestApi(path, { signal: controller.signal })
      if (page.storefront) storefront.value = page.storefront
      return page
    }, retailApi + endpoint)
    document.title = name.value + ' · 渠智链厂商专区'
  } catch (cause) {
    if (!controller.signal.aborted) error.value = cause.message
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <main v-if="loading || error" class="storefront-status">
    <UiState v-if="loading" state="loading" title="正在读取厂商专区" />
    <UiState v-else state="error" :title="error"><a href="/">返回渠智链</a></UiState>
  </main>
  <main v-else>
    <StorefrontView :name="name" :settings="settings" :products="products" :code="code" />
  </main>
</template>

<style scoped>
.storefront-status { width:min(1120px,calc(100% - 32px)); margin:24px auto; }
</style>
