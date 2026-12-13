<script setup>
import { computed, ref, shallowRef } from 'vue'
import { operations, operationsTime } from '../live/channelOperations.js'
import { historyColumnLabel, historyReportTitle, todayBeijingDate } from './businessTables.js'

const props = defineProps({
  request: { type: Function, required: true },
  organizationName: { type: String, default: '' },
})
const emit = defineEmits(['updated'])

const printPath = operations + '/customer-print'
const dialog = ref(null), uploadField = ref(null)
const busy = ref(false), error = ref(''), notice = ref('')
const sealFile = ref(null), confirmRemoval = ref(false)
const settings = shallowRef({ has_seal: false, can_stamp: false, consultant_can_stamp: false, seal_preview: '' })
const history = shallowRef([])

const previewSrc = computed(() => settings.value.seal_preview ? 'data:image/png;base64,' + settings.value.seal_preview : '')
const today = computed(() => todayBeijingDate())

function historyRows(selection) {
  return selection.records ?? selection.customers ?? []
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
  sealFile.value = null
  confirmRemoval.value = false
  error.value = ''
  notice.value = ''
  busy.value = true
  dialog.value.showModal()
  try { await refresh() }
  catch (cause) { error.value = cause.message }
  finally { busy.value = false }
}

async function mutate(path, options, message) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await props.request(printPath + path, options)
    notice.value = message
    sealFile.value = null
    if (uploadField.value) uploadField.value.value = ''
    confirmRemoval.value = false
    await refresh()
  } catch (cause) { error.value = cause.message }
  finally { busy.value = false }
}

function uploadSeal() {
  if (!sealFile.value) return
  if (sealFile.value.size > 6 * 1024 * 1024) {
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
    @cancel="busy && $event.preventDefault()">
    <form class="studio-form" @submit.prevent="uploadSeal">
      <h2 id="seal-settings-title">组织公章设置</h2>
      <p>{{ settings.has_seal ? '当前已配置公司公章。导出 Excel（.xlsx）和打印时将自动盖在右下部落款处，上传新图片会替换当前公章。' : '当前尚未配置公章。上传电子公章图片后，导出 Excel（.xlsx）和打印时会自动盖在右下部落款处。' }}</p>

      <div v-if="previewSrc" class="seal-preview-card" aria-label="当前公章落款效果预览">
        <span class="seal-preview-caption">智能抠图落款效果预览（已自动透明去底并裁剪居中）</span>
        <div class="seal-preview-signature">
          <span class="seal-preview-org">{{ organizationName || '公司名称' }}</span>
          <span class="seal-preview-date">{{ today }}</span>
          <img :src="previewSrc" alt="当前公司公章预览" class="seal-preview-image">
        </div>
      </div>

      <label>上传公章图片
        <input ref="uploadField" type="file" accept="image/png,image/jpeg,.png,.jpg,.jpeg"
          :disabled="busy" @change="sealFile = $event.target.files[0] || null">
      </label>
      <p>支持透明 PNG、白底图，或直接上传手机拍摄的带公章文件照片（自动识别红章、去除灰黄纸底与黑字并裁剪居中，≤ 6 MiB / 4096 像素）。</p>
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
      <footer><button type="button" :disabled="busy" @click="dialog.close()">关闭</button></footer>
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
.seal-print-history details { padding:5px 0; border-top:1px solid var(--ui-border); overflow-wrap:anywhere; }
.seal-print-history summary { cursor:pointer; }
</style>
