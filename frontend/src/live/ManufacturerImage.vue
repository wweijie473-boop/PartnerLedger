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
const imageTypes = ['image/jpeg', 'image/png', 'image/webp']
const input = ref(null)
const preview = ref('')
const busy = ref(false)
const dragging = ref(false)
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

function uploadUnavailable() {
  return props.disabled || busy.value || input.value?.matches(':disabled')
}

function choose(event) {
  const field = event.currentTarget
  const file = field.files[0]
  field.value = ''
  if (file) uploadImage(file)
}

function dragOver(event) {
  const transfer = event.dataTransfer
  if (!transfer) return
  dragging.value = !uploadUnavailable() && Array.from(transfer.types).includes('Files')
  transfer.dropEffect = dragging.value ? 'copy' : 'none'
}

function dragLeave(event) {
  if (!(event.relatedTarget instanceof Node) || !event.currentTarget.contains(event.relatedTarget)) dragging.value = false
}

function drop(event) {
  dragging.value = false
  const files = event.dataTransfer?.files
  if (uploadUnavailable() || !files?.length) return
  if (files.length > 1) {
    error.value = '每次请拖入一张图片。'
    return
  }
  uploadImage(files[0])
}

async function uploadImage(file) {
  if (uploadUnavailable()) return
  error.value = ''
  const supported = file.type ? imageTypes.includes(file.type) : /\.(jpe?g|png|webp)$/i.test(file.name)
  if (!supported) {
    error.value = '请选择 JPG、PNG 或 WebP 图片。'
    return
  }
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
    <UiField :label="label" hint="支持 JPG、PNG、WebP，单张最多 5 MB。" v-slot="{ control }">
      <label class="image-dropzone" :class="{ 'is-dragging': dragging }" :for="control.id"
        @dragover.prevent="dragOver" @dragleave="dragLeave" @drop.prevent="drop">
        <input ref="input" v-bind="control" :aria-label="label" type="file" :accept="imageTypes.join(',')" :disabled="disabled || busy" @change="choose">
        <span>{{ dragging ? '松开鼠标上传图片' : '拖放图片到这里，或点击选择' }}</span>
      </label>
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
.image-dropzone { position:relative; display:grid; place-items:center; min-height:56px; padding:10px 12px; text-align:center; border:1px dashed var(--ui-border-strong); border-radius:var(--ui-radius-sm); background:var(--ui-surface); cursor:pointer; }
.image-dropzone input { position:absolute; width:1px; height:1px; clip-path:inset(50%); overflow:hidden; white-space:nowrap; }
.image-dropzone:not(:has(input:disabled)):hover, .image-dropzone.is-dragging { border-color:var(--ui-accent); background:var(--ui-accent-bg); color:var(--ui-link); }
.image-dropzone:focus-within { outline:2px solid var(--ui-focus); outline-offset:2px; }
.image-dropzone:has(input:disabled) { background:var(--ui-surface-muted); color:var(--ui-ink-muted); cursor:not-allowed; }
.image-preview { display:flex; flex-wrap:wrap; align-items:center; gap:8px; }
.image-preview img { width:88px; height:59px; object-fit:contain; background:var(--ui-surface-muted); border:1px solid var(--ui-border); }
.manufacturer-image p { margin:0; }
.manufacturer-image [role=alert] { color:var(--ui-danger-ink); }
</style>
