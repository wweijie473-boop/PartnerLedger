<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { UiButton, UiCard, UiField, UiState } from '../ui/index.js'
import CarbonPageHeader from '../ui/CarbonPageHeader.vue'
import StorefrontView from './StorefrontView.vue'
import ManufacturerImage from './ManufacturerImage.vue'
import { manufacturerPreviewPath } from './manufacturerMedia.js'
import { retailApi } from './retailRequest.js'

const props = defineProps({ request: { type: Function, required: true } })
const emit = defineEmits(['navigate'])
const endpoint = retailApi + '/manufacturer-storefront'
const store = ref(null)
const loading = ref(true)
const readController = new AbortController()
const saving = ref('')
const notice = ref('')
const error = ref('')
const uploads = ref(0)
const logoPreview = ref('')
const coverPreview = ref('')
const trackUpload = busy => { uploads.value += busy ? 1 : -1 }
const previewSettings = computed(() => {
  const settings = { ...store.value?.settings }
  if (manufacturerPreviewPath(settings.logo)) settings.logo = logoPreview.value
  if (manufacturerPreviewPath(settings.cover)) settings.cover = coverPreview.value
  return settings
})
const themes = [['blue', '商务蓝'], ['green', '松石绿'], ['amber', '暖橙'], ['ink', '墨紫']]

async function load() {
  loading.value = true
  error.value = ''
  const { signal } = readController
  try {
    store.value = await props.request(endpoint, { signal })
  } catch (cause) {
    if (!signal.aborted) error.value = cause.message
  } finally {
    loading.value = false
  }
}

async function save(publish) {
  if (saving.value || uploads.value || !store.value) return
  saving.value = publish ? 'publish' : 'draft'
  notice.value = ''
  error.value = ''
  try {
    const result = await props.request(endpoint, { method: 'PUT', body: { settings: store.value.settings, publish } })
    store.value.settings = result.settings
    if (publish) store.value.published = true
    notice.value = publish ? '专区已发布，已有推广码将显示新版。' : '草稿已保存。'
  } catch (cause) {
    error.value = cause.message
  } finally {
    saving.value = ''
  }
}

onMounted(load)
onUnmounted(() => readController.abort())
</script>

<template>
  <section>
    <CarbonPageHeader title="商城设置" description="编辑本厂商的公开专区。发布后，客户打开你的专区或扫码时会看到新版。">
      <template #actions>
        <UiButton @click="emit('navigate', 'catalog')">管理商品</UiButton>
        <a v-if="store?.published" :href="'/retail-store?vendor=' + store.id" target="_blank" rel="noopener">查看已发布专区</a>
      </template>
    </CarbonPageHeader>
    <UiState v-if="loading" state="loading" title="正在读取商城设置" />
    <UiState v-else-if="!store" state="error" :title="error || '商城暂不可用'"><UiButton @click="load">重新读取</UiButton></UiState>
    <div v-else class="store-editor">
      <UiCard title="专区设置">
        <form class="store-editor-form" @submit.prevent="save($event.submitter?.value === 'publish')">
          <fieldset :disabled="!!saving">
            <UiField label="专区标题" required v-slot="{ control }">
              <input v-bind="control" v-model.trim="store.settings.title" required maxlength="60">
            </UiField>
            <UiField label="专区介绍" v-slot="{ control }">
              <textarea v-bind="control" v-model.trim="store.settings.intro" maxlength="300" rows="4"></textarea>
            </UiField>
            <UiField label="商品区标题" required v-slot="{ control }">
              <input v-bind="control" v-model.trim="store.settings.catalog_title" required maxlength="30">
            </UiField>
            <ManufacturerImage v-model="store.settings.logo" label="品牌标志" :request="request"
              @preview="logoPreview = $event" @busy="trackUpload" />
            <ManufacturerImage v-model="store.settings.cover" label="专区主图" :request="request"
              @preview="coverPreview = $event" @busy="trackUpload" />
            <details>
              <summary>使用外部图片地址</summary>
              <UiField label="品牌标志地址" hint="支持公开的 HTTPS 图片地址。" v-slot="{ control }">
                <input v-bind="control" v-model.trim="store.settings.logo" inputmode="url" maxlength="1000">
              </UiField>
              <UiField label="专区主图地址" v-slot="{ control }">
                <input v-bind="control" v-model.trim="store.settings.cover" inputmode="url" maxlength="1000">
              </UiField>
            </details>
            <div class="store-editor-options">
              <UiField label="主题配色" v-slot="{ control }">
                <select v-bind="control" v-model="store.settings.theme">
                  <option v-for="[value, label] in themes" :key="value" :value="value">{{ label }}</option>
                </select>
              </UiField>
              <UiField label="商品布局" v-slot="{ control }">
                <select v-bind="control" v-model="store.settings.layout"><option value="grid">卡片</option><option value="list">列表</option></select>
              </UiField>
            </div>
          </fieldset>
          <p v-if="error" role="alert">{{ error }}</p>
          <p v-if="notice" role="status">{{ notice }}</p>
          <div class="store-editor-actions">
            <UiButton type="submit" :loading="saving === 'draft'" :disabled="!!saving || uploads > 0">保存草稿</UiButton>
            <UiButton type="submit" value="publish" variant="primary" :loading="saving === 'publish'" :disabled="!!saving || uploads > 0">发布专区</UiButton>
          </div>
        </form>
      </UiCard>
      <section class="store-editor-preview" aria-label="专区预览">
        <h2>专区预览</h2>
        <StorefrontView :name="store.name" :settings="previewSettings" :products="store.items" preview />
      </section>
    </div>
  </section>
</template>

<style scoped>
.store-editor { display:grid; grid-template-columns:minmax(280px,1fr) minmax(0,1.65fr); gap:18px; align-items:start; }
.store-editor-form,.store-editor-form fieldset { display:grid; gap:14px; }
.store-editor-form fieldset { border:0; padding:0; min-width:0; margin:0; }
.store-editor-form p { margin:0; }
.store-editor-form [role=alert] { color:var(--ui-danger-ink,#a2191f); }
.store-editor-actions { display:flex; flex-wrap:wrap; gap:8px; }
.store-editor-options { display:grid; grid-template-columns:1fr 1fr; gap:12px; }
.store-editor-preview { min-width:0; border:1px solid var(--ui-border); }
.store-editor-preview > h2 { font-size:1rem; margin:12px 16px; }
@media(max-width:900px) { .store-editor { grid-template-columns:minmax(0,1fr); } }
</style>
