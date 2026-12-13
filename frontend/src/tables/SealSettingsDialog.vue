<script setup>
import { computed, onBeforeUnmount, ref, shallowRef } from 'vue'
import { ImageUp, X } from 'lucide-vue-next'
import { operations, operationsTime } from '../live/channelOperations.js'
import { historyColumnLabel, historyReportTitle, todayBeijingDate } from './businessTables.js'

const props = defineProps({
  request: { type: Function, required: true },
  organizationName: { type: String, default: '' },
})
const emit = defineEmits(['updated'])

const printPath = operations + '/customer-print'
const maxBytes = 6 * 1024 * 1024
const dialog = ref(null), uploadField = ref(null)
const busy = ref(false), error = ref(''), notice = ref('')
const sealFile = ref(null), localPreviewUrl = ref(''), dragging = ref(false), confirmRemoval = ref(false)
let dragDepth = 0
const settings = shallowRef({ has_seal: false, can_stamp: false, consultant_can_stamp: false, seal_preview: '' })
const history = shallowRef([])

const previewSrc = computed(() => settings.value.seal_preview ? 'data:image/png;base64,' + settings.value.seal_preview : '')
const today = computed(() => todayBeijingDate())

function historyRows(selection) {
  return selection.records ?? selection.customers ?? []
}

function clearLocalFile() {
  if (localPreviewUrl.value) {
    URL.revokeObjectURL(localPreviewUrl.value)
    localPreviewUrl.value = ''
  }
  sealFile.value = null
  if (uploadField.value) uploadField.value.value = ''
}

onBeforeUnmount(clearLocalFile)

function formatSize(bytes) {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / (1024 * 1024)).toFixed(2) + ' MB'
}

function isSupportedImage(file) {
  if (!file) return false
  if (file.type === 'image/png' || file.type === 'image/jpeg') return true
  return /\.(png|jpe?g)$/i.test(file.name || '')
}

function selectFile(file) {
  if (!file || busy.value) return
  error.value = ''
  notice.value = ''
  if (!isSupportedImage(file)) {
    error.value = '请拖入或选择 PNG 或 JPG 格式的图片。'
    return
  }
  if (file.size > maxBytes) {
    error.value = '图片文件不能超过 6 MiB。'
    return
  }
  clearLocalFile()
  sealFile.value = file
  localPreviewUrl.value = URL.createObjectURL(file)
}

function onFileInput(event) {
  const file = event.target.files?.[0]
  if (file) selectFile(file)
}

function openPicker() {
  if (!busy.value) uploadField.value?.click()
}

function onDragEnter(event) {
  if (busy.value) return
  event.preventDefault()
  dragDepth += 1
  dragging.value = true
}

function onDragOver(event) {
  if (busy.value) return
  event.preventDefault()
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy'
  dragging.value = true
}

function onDragLeave(event) {
  event.preventDefault()
  dragDepth = Math.max(0, dragDepth - 1)
  if (dragDepth === 0) dragging.value = false
}

function onDrop(event) {
  event.preventDefault()
  dragDepth = 0
  dragging.value = false
  if (busy.value) return
  const file = event.dataTransfer?.files?.[0]
  if (file) selectFile(file)
}

function onPaste(event) {
  if (busy.value) return
  const items = event.clipboardData?.items
  if (!items) return
  for (const item of items) {
    if (item.kind === 'file' && (item.type === 'image/png' || item.type === 'image/jpeg')) {
      const file = item.getAsFile()
      if (file) {
        event.preventDefault()
        selectFile(file)
        return
      }
    }
  }
}

async function refresh() {
  const [nextSettings, audit] = await Promise.all([
    props.request(printPath + '/settings'),
    props.request(printPath + '/history'),
  ])
  settings.value = nextSettings
  history.value = audit.items
  emit('updated', nextSettings)
}

async function open() {
  clearLocalFile()
  dragDepth = 0
  dragging.value = false
  confirmRemoval.value = false
  error.value = ''
  notice.value = ''
  busy.value = true
  dialog.value.showModal()
  try { await refresh() }
  catch (cause) { error.value = cause.message }
  finally { busy.value = false }
}

function close() {
  if (busy.value) return
  clearLocalFile()
  dragDepth = 0
  dragging.value = false
  dialog.value.close()
}

async function mutate(path, options, message) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await props.request(printPath + path, options)
    notice.value = message
    clearLocalFile()
    confirmRemoval.value = false
    await refresh()
  } catch (cause) { error.value = cause.message }
  finally { busy.value = false }
}

function uploadSeal() {
  if (!sealFile.value) return
  if (sealFile.value.size > maxBytes) {
    error.value = '图片文件不能超过 6 MiB。'
    return
  }
  return mutate('/seal', { method: 'PUT', file: sealFile.value }, '公司公章已识别并保存，导出 Excel 与打印时将自动盖章。')
}

function changeSealAccess(event) {
  const checkbox = event.currentTarget
  const allowed = checkbox.checked
  checkbox.checked = settings.value.consultant_can_stamp
  return mutate('/settings', { method: 'PUT', body: { consultant_can_stamp: allowed } }, '用章权限已更新。')
}

defineExpose({ open })
</script>

<template>
  <dialog ref="dialog" class="studio-dialog seal-settings-dialog" aria-labelledby="seal-settings-title"
    @cancel.prevent="close" @paste="onPaste">
    <form class="studio-form" @submit.prevent="uploadSeal">
      <h2 id="seal-settings-title">组织公章设置</h2>
      <p>{{ settings.has_seal ? '当前已配置公司公章。导出 Excel（.xlsx）和打印时将自动盖在右下部落款处，拖入或上传新图片会替换当前公章。' : '当前尚未配置公章。将电子公章或带章照片拖入下方区域并保存后，导出 Excel（.xlsx）和打印时会自动盖在右下部落款处。' }}</p>

      <div v-if="previewSrc" class="seal-preview-card" aria-label="当前公章落款效果预览">
        <span class="seal-preview-caption">智能抠图落款效果预览（已自动透明去底并裁剪居中）</span>
        <div class="seal-preview-signature">
          <span class="seal-preview-org">{{ organizationName || '公司名称' }}</span>
          <span class="seal-preview-date">{{ today }}</span>
          <img :src="previewSrc" alt="当前公司公章预览" class="seal-preview-image">
        </div>
      </div>

      <div class="seal-dropzone" :class="{ 'is-dragging': dragging, 'is-disabled': busy, 'has-file': Boolean(sealFile) }"
        role="button" tabindex="0" aria-label="拖动公章图片到此处或点击选择图片"
        @click="openPicker" @keydown.enter.prevent="openPicker" @keydown.space.prevent="openPicker"
        @dragenter="onDragEnter" @dragover="onDragOver" @dragleave="onDragLeave" @drop="onDrop">
        <input ref="uploadField" class="seal-file-input" type="file" accept="image/png,image/jpeg,.png,.jpg,.jpeg"
          aria-label="选择公章图片" :disabled="busy" @change="onFileInput" @click.stop>
        <template v-if="sealFile">
          <div class="seal-picked">
            <img :src="localPreviewUrl" alt="待上传公章原图预览" class="seal-picked-thumb">
            <div class="seal-picked-meta">
              <strong>{{ sealFile.name }}</strong>
              <span>{{ formatSize(sealFile.size) }} · 点击或重新拖入可替换</span>
            </div>
            <button type="button" class="seal-picked-clear" aria-label="清除已选图片" :disabled="busy"
              @click.stop="clearLocalFile"><X aria-hidden="true" /></button>
          </div>
        </template>
        <template v-else>
          <ImageUp class="seal-drop-icon" aria-hidden="true" />
          <strong class="seal-drop-title">{{ dragging ? '松开鼠标即可放入公章图片' : '将公章图片拖到此处，或点击选择 / Ctrl+V 粘贴' }}</strong>
          <span class="seal-drop-hint">支持透明 PNG、白底图，或手机拍的带公章文件照（自动抠红章、去黑字并裁剪，≤ 6 MiB / 4096 像素）</span>
        </template>
      </div>

      <div class="seal-settings-actions">
        <button type="submit" class="studio-primary" :disabled="busy || !sealFile">保存公章</button>
        <button v-if="settings.has_seal && !confirmRemoval" type="button" :disabled="busy" @click="confirmRemoval = true">移除公章</button>
        <template v-if="settings.has_seal && confirmRemoval">
          <span>移除后需要重新上传才能盖章。</span>
          <button type="button" :disabled="busy" @click="mutate('/seal', { method: 'DELETE' }, '已移除当前公章。')">确认移除</button>
          <button type="button" :disabled="busy" @click="confirmRemoval = false">取消</button>
        </template>
      </div>
      <label v-if="settings.has_seal" class="seal-inline-check">
        <input type="checkbox" :checked="settings.consultant_can_stamp" :disabled="busy"
          @change="changeSealAccess">
        允许销售顾问在业务表和自定义表格使用公章
      </label>
      <p v-if="error" class="studio-alert" role="alert">{{ error }}</p>
      <p v-if="notice" role="status">{{ notice }}</p>
      <section v-if="history.length" class="seal-print-history">
        <h3>最近生成的打印版</h3>
        <details v-for="item in history" :key="item.reference">
          <summary>{{ operationsTime(item.created_at) }} · {{ item.username }} · {{ item.stamped ? '盖章' : '无章' }} · {{ historyReportTitle(item.selection.source) }} · {{ historyRows(item.selection).length }} 条</summary>
          <p>编号 {{ item.reference }}</p>
          <p>列 {{ item.selection.columns.map(key => historyColumnLabel(item.selection.source, key)).join('、') }}</p>
          <p>记录 {{ historyRows(item.selection).map(record => record.name).join('、') }}</p>
        </details>
      </section>
      <footer><button type="button" :disabled="busy" @click="close">关闭</button></footer>
    </form>
  </dialog>
</template>

<style scoped>
.seal-settings-dialog { width:min(760px, calc(100vw - 24px)); max-height:calc(100dvh - 28px); }
.seal-settings-actions { display:flex; align-items:center; gap:8px; flex-wrap:wrap; margin-bottom:4px; }
.seal-settings-actions button { min-height:34px; white-space:nowrap; }
.seal-inline-check { display:inline-flex; gap:6px; align-items:center; }
.seal-preview-card { display:grid; gap:6px; padding:10px 14px; border:1px solid var(--ui-border); border-radius:6px; background:var(--ui-surface-muted); }
.seal-preview-caption { font-size:12px; color:var(--ui-ink-muted); }
.seal-preview-signature { position:relative; align-self:end; justify-self:end; min-width:190px; min-height:110px; padding:14px 18px; display:flex; flex-direction:column; justify-content:center; align-items:flex-end; gap:4px; background:#fff; border:1px solid var(--ui-border); border-radius:4px; }
.seal-preview-org { font-weight:600; color:#1b2635; font-size:13px; }
.seal-preview-date { color:#455467; font-size:12px; }
.seal-preview-image { position:absolute; right:18px; top:50%; transform:translateY(-50%); width:104px; height:104px; object-fit:contain; mix-blend-mode:multiply; pointer-events:none; }
.seal-dropzone { position:relative; display:flex; flex-direction:column; align-items:center; justify-content:center; gap:6px; min-height:116px; padding:16px; border:1.5px dashed var(--ui-border-strong, #9daab9); border-radius:8px; background:var(--ui-surface-muted); text-align:center; cursor:pointer; transition:border-color 140ms ease, background-color 140ms ease, box-shadow 140ms ease; }
.seal-dropzone:hover:not(.is-disabled), .seal-dropzone:focus-visible { border-color:var(--ui-brand, #0f62fe); background:color-mix(in srgb, var(--ui-brand, #0f62fe) 6%, var(--ui-surface)); outline:none; }
.seal-dropzone.is-dragging { border-color:var(--ui-brand, #0f62fe); border-style:solid; background:color-mix(in srgb, var(--ui-brand, #0f62fe) 11%, var(--ui-surface)); box-shadow:0 0 0 3px color-mix(in srgb, var(--ui-brand, #0f62fe) 18%, transparent); }
.seal-dropzone.is-disabled { opacity:0.6; cursor:not-allowed; }
.seal-dropzone.has-file { align-items:stretch; text-align:left; min-height:84px; padding:12px 14px; }
.seal-file-input { position:absolute; width:1px; height:1px; overflow:hidden; clip-path:inset(50%); }
.seal-drop-icon { width:26px; height:26px; color:var(--ui-brand, #0f62fe); }
.seal-drop-title { font-size:14px; color:var(--ui-ink); }
.seal-drop-hint { font-size:12px; color:var(--ui-ink-muted); max-width:520px; line-height:1.45; }
.seal-picked { display:flex; align-items:center; gap:12px; width:100%; }
.seal-picked-thumb { width:56px; height:56px; object-fit:contain; border-radius:6px; border:1px solid var(--ui-border); background:#fff; flex-shrink:0; }
.seal-picked-meta { display:grid; gap:2px; min-width:0; flex:1; }
.seal-picked-meta strong { font-size:13px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
.seal-picked-meta span { font-size:12px; color:var(--ui-ink-muted); }
.seal-picked-clear { min-width:30px; min-height:30px; padding:4px; display:grid; place-items:center; border-radius:6px; flex-shrink:0; }
.seal-print-history details { padding:5px 0; border-top:1px solid var(--ui-border); overflow-wrap:anywhere; }
.seal-print-history summary { cursor:pointer; }
</style>
