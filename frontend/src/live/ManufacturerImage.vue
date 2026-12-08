<script setup>
import { onUnmounted, ref, watch } from 'vue'
import { UiButton, UiField } from '../ui/index.js'
import { manufacturerPreviewPath } from './manufacturerMedia.js'

const props = defineProps({
  modelValue: { type: String, default: '' },
  label: { type: String, required: true },
  request: { type: Function, required: true },
  disabled: Boolean,
})
const emit = defineEmits(['update:modelValue', 'preview', 'busy'])
const preview = ref('')
const busy = ref(false)
const error = ref('')
let objectURL = ''
let upload
let removed = false

function updatePreview(url) {
  preview.value = url
  emit('preview', url)
}

watch(() => props.modelValue, async (value, _, cleanup) => {
  const controller = new AbortController()
  cleanup(() => {
    controller.abort()
    if (objectURL) URL.revokeObjectURL(objectURL)
    objectURL = ''
  })
  const path = manufacturerPreviewPath(value)
  updatePreview(path ? '' : value)
  if (!path) return
  try {
    const image = await props.request(path + '?size=thumb', { asBlob: true, signal: controller.signal })
    if (!controller.signal.aborted) {
      objectURL = URL.createObjectURL(image)
      updatePreview(objectURL)
    }
  } catch (cause) {
    if (!controller.signal.aborted) error.value = cause.message
  }
}, { immediate: true })

async function choose(event) {
  const file = event.target.files[0]
  event.target.value = ''
  if (!file || busy.value) return
  error.value = ''
  if (file.size > 5 * 1024 * 1024) {
    error.value = '单张图片最多 5 MB。'
    return
  }
  busy.value = true
  emit('busy', true)
  upload = new AbortController()
  try {
    const result = await props.request('/api/manufacturer-media', { method: 'POST', file, signal: upload.signal })
    if (!removed) emit('update:modelValue', result.url)
  } catch (cause) {
    if (!removed) error.value = cause.message
  } finally {
    if (!removed) {
      busy.value = false
      emit('busy', false)
    }
  }
}

onUnmounted(() => {
  removed = true
  upload?.abort()
  if (busy.value) emit('busy', false)
})
</script>

<template>
  <div class="manufacturer-image">
    <UiField :label="label" v-slot="{ control }">
      <input v-bind="control" type="file" accept="image/jpeg,image/png,image/webp" :disabled="disabled || busy" @change="choose">
    </UiField>
    <div v-if="preview" class="image-preview">
      <img :src="preview" :alt="label" referrerpolicy="no-referrer">
      <UiButton compact variant="text" :disabled="disabled || busy" @click="emit('update:modelValue', '')">移除</UiButton>
    </div>
    <p v-if="busy" role="status">正在处理图片…</p>
    <p v-if="error" role="alert">{{ error }}</p>
  </div>
</template>

<style scoped>
.manufacturer-image { display:grid; gap:6px; min-width:0; }
.image-preview { display:flex; flex-wrap:wrap; align-items:center; gap:8px; }
.image-preview img { width:88px; height:59px; object-fit:contain; background:var(--ui-surface-muted); border:1px solid var(--ui-border); }
.manufacturer-image p { margin:0; }
.manufacturer-image [role=alert] { color:var(--ui-danger-ink); }
</style>
