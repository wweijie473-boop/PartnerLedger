import { ref } from 'vue'

export const ACCEPTED_ATTACHMENT_TYPES = '.txt,.md,.csv,.tsv,.json,.docx,.xlsx,.png,.jpg,.jpeg,.webp'
const MAX_FILE_BYTES = 4 * 1024 * 1024
const MAX_EXCERPT_CHARS = 1400

const defaultRoleInstruction = {
  dealer: '请结合以下上传附件中的客户需求内容，帮我提取需求字段并匹配推荐畅捷通软件产品：',
  vendor: '请从以下上传的产品规格附件中提取模块、席位与部署方式，准备录入产品知识库：',
  customer: '请根据以下上传的企业采购需求附件，帮我梳理数字化痛点并发起采购立项：',
}

export function composePromptWithAttachment(rawInput, attachment, role = 'dealer') {
  const typed = String(rawInput ?? '').trim()
  if (!attachment?.text) return typed

  const rawText = String(attachment.text).trim()
  const chars = [...rawText]
  const excerpt = chars.length > MAX_EXCERPT_CHARS
    ? chars.slice(0, MAX_EXCERPT_CHARS).join('') + '…'
    : rawText

  const lead = typed || defaultRoleInstruction[role] || defaultRoleInstruction.dealer
  const combined = `${lead}\n【附件《${attachment.filename}》解析内容】\n${excerpt}`
  const totalChars = [...combined]
  return totalChars.length > 1950 ? totalChars.slice(0, 1949).join('') + '…' : combined
}

function readFileAsBase64(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      const result = String(reader.result || '')
      const comma = result.indexOf(',')
      resolve(comma >= 0 ? result.slice(comma + 1) : result)
    }
    reader.onerror = () => reject(new Error('读取本地文件失败，请重试。'))
    reader.readAsDataURL(file)
  })
}

export function useAiAttachment({ request, role = 'dealer', onReady }) {
  const fileInputRef = ref(null)
  const attachment = ref(null)
  const extracting = ref(false)
  const attachmentError = ref('')
  const isDragging = ref(false)

  function openFilePicker() {
    if (extracting.value) return
    attachmentError.value = ''
    fileInputRef.value?.click()
  }

  function clearAttachment() {
    attachment.value = null
    attachmentError.value = ''
    if (fileInputRef.value) fileInputRef.value.value = ''
  }

  async function processFile(file) {
    if (!file || extracting.value) return
    attachmentError.value = ''
    if (file.size === 0) {
      attachmentError.value = '所选文件内容为空。'
      return
    }
    if (file.size > MAX_FILE_BYTES) {
      attachmentError.value = '附件大小不能超过 4 MB。'
      return
    }
    extracting.value = true
    try {
      const dataBase64 = await readFileAsBase64(file)
      const res = await request('/api/ai/extract-attachment', {
        method: 'POST',
        body: {
          filename: file.name,
          mime_type: file.type || '',
          data_base64: dataBase64,
        },
        timeout: 45000,
      })
      if (!res?.text?.trim()) {
        throw new Error('未能从附件中识别出有效文字内容。')
      }
      const cleanText = res.text.trim()
      attachment.value = {
        filename: res.filename || file.name,
        kind: res.kind || 'document',
        text: cleanText,
        charCount: [...cleanText].length,
      }
      onReady?.()
    } catch (cause) {
      attachmentError.value = cause.message || '附件解析失败，请上传 Word、Excel、文本或清晰图片。'
    } finally {
      extracting.value = false
      if (fileInputRef.value) fileInputRef.value.value = ''
    }
  }

  function onFileChange(event) {
    const file = event.target?.files?.[0]
    if (file) processFile(file)
  }

  function onDragOver(event) {
    if (event.dataTransfer?.types?.includes('Files')) {
      event.preventDefault()
      isDragging.value = true
    }
  }

  function onDragLeave(event) {
    if (!event.currentTarget?.contains(event.relatedTarget)) {
      isDragging.value = false
    }
  }

  function onDrop(event) {
    isDragging.value = false
    const file = event.dataTransfer?.files?.[0]
    if (file) {
      event.preventDefault()
      processFile(file)
    }
  }

  function consumePrompt(rawInput) {
    const prompt = composePromptWithAttachment(rawInput, attachment.value, role)
    if (attachment.value && prompt) {
      clearAttachment()
    }
    return prompt
  }

  return {
    fileInputRef,
    attachment,
    extracting,
    attachmentError,
    isDragging,
    openFilePicker,
    clearAttachment,
    onFileChange,
    onDragOver,
    onDragLeave,
    onDrop,
    consumePrompt,
  }
}
