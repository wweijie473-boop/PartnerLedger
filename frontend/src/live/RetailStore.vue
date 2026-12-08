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
const name = computed(() => storefront.value?.name || '软件商城')
const settings = computed(() => storefront.value?.settings || {})
const loading = ref(true)
const error = ref('')
const controller = new AbortController()
onUnmounted(() => controller.abort())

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
})
</script>

<template>
  <main v-if="loading || error" class="storefront-status">
    <UiState v-if="loading" state="loading" title="正在读取软件商城" />
    <UiState v-else state="error" :title="error"><a :href="code || vendor ? '/retail-store' : '/'">{{ code || vendor ? '浏览软件商城' : '返回渠智链' }}</a></UiState>
  </main>
  <main v-else>
    <StorefrontView :name="name" :settings="settings" :products="products" :code="code" :marketplace="!code && !vendor" />
  </main>
</template>

<style scoped>
.storefront-status { width:min(1120px,calc(100% - 32px)); margin:24px auto; }
</style>
