import { shallowReactive } from 'vue'
import { newRequestId } from '../requestId.js'

export function createWriteJournal(key, execute, storage, canSubmitWithoutStorage) {
  const state = shallowReactive({ job: null, busy: false, error: '' })
  let persisted = false
  try {
    storage ??= window.sessionStorage
    const saved = JSON.parse(storage.getItem(key))
    if (saved?.requestId && saved?.kind && saved?.input) {
      state.job = saved
      persisted = true
    }
  } catch { state.error = '上次提交记录无法读取，请先核对服务端记录。' }
  function complete() {
    if (persisted) {
      try { storage.removeItem(key) } catch { /* A recovered request still uses its original ID. */ }
    }
    persisted = false
    state.job = null
  }
  async function retry() {
    if (state.busy || !state.job) return
    state.busy = true
    state.error = ''
    try {
      const result = await execute(state.job)
      complete()
      return result
    } catch (error) {
      if (error.status >= 400 && error.status < 500 && error.status !== 401) {
        complete()
        state.error = error.message
      } else {
        state.error = persisted
          ? '提交结果待确认。请检查最新记录，再用原请求确认结果。'
          : '提交结果待确认。本次办理内容只保留在当前页面，请先核对最新状态，再用原请求确认结果。'
      }
      throw error
    } finally {
      state.busy = false
    }
  }
  return {
    state, retry,
    async run(kind, input) {
      if (state.job || state.busy) throw new Error('请先确认上一笔提交的结果。')
      const job = { kind, input: JSON.parse(JSON.stringify(input)), requestId: newRequestId() }
      try {
        storage.setItem(key, JSON.stringify(job))
        persisted = true
      } catch (error) {
        if (!canSubmitWithoutStorage?.(job)) throw error
      }
      state.job = job
      return retry()
    },
  }
}
