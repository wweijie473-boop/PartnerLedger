import { onUnmounted, ref, watch } from 'vue'

export function parseSseFrames(chunkBuffer, onFrame) {
  let buffer = chunkBuffer
  let boundary = buffer.indexOf('\n\n')
  while (boundary !== -1) {
    const raw = buffer.slice(0, boundary)
    buffer = buffer.slice(boundary + 2)
    if (raw.trim() && !raw.trimStart().startsWith(':')) {
      let eventName = 'message'
      const dataLines = []
      for (const line of raw.split('\n')) {
        if (line.startsWith('event:')) eventName = line.slice(6).trim()
        else if (line.startsWith('data:')) dataLines.push(line.slice(5).trimStart())
      }
      if (dataLines.length) {
        try {
          onFrame(eventName, JSON.parse(dataLines.join('\n')))
        } catch {}
      }
    }
    boundary = buffer.indexOf('\n\n')
  }
  return buffer
}

export function useWorkspaceEvents({ session, user, onEvent, fetchImpl = globalThis.fetch }) {
  const connected = ref(false)
  let abortCtrl = null
  let reconnectTimer = null
  let disposed = false

  function stopStream() {
    connected.value = false
    if (reconnectTimer) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
    if (abortCtrl) {
      abortCtrl.abort()
      abortCtrl = null
    }
  }

  function scheduleReconnect(delayMs) {
    if (disposed || reconnectTimer) return
    reconnectTimer = setTimeout(() => {
      reconnectTimer = null
      if (!disposed && session.value?.token && user.value?.id) {
        openStream()
      }
    }, delayMs)
  }

  async function openStream() {
    stopStream()
    const token = session.value?.token
    if (disposed || !token || !user.value?.id || typeof fetchImpl !== 'function') return

    const ctrl = new AbortController()
    abortCtrl = ctrl
    try {
      const response = await fetchImpl('/api/workspace/events', {
        method: 'GET',
        headers: {
          Authorization: `Bearer ${token}`,
          Accept: 'text/event-stream',
        },
        cache: 'no-store',
        signal: ctrl.signal,
      })
      if (ctrl.signal.aborted || disposed) return
      const contentType = response.headers?.get?.('content-type') || ''
      if (!response.ok) {
        if (response.status >= 500) scheduleReconnect(5000)
        return
      }
      if (!contentType.includes('text/event-stream') || !response.body) {
        return
      }

      connected.value = true
      const reader = response.body.getReader()
      const decoder = new TextDecoder('utf-8')
      let buffer = ''
      try {
        while (true) {
          const { value, done } = await reader.read()
          if (done) break
          buffer += decoder.decode(value, { stream: true }).replace(/\r\n/g, '\n')
          buffer = parseSseFrames(buffer, (eventName, payload) => {
            if (eventName === 'update' && payload) {
              onEvent?.(payload)
            }
          })
        }
      } finally {
        reader.releaseLock()
      }
      if (!ctrl.signal.aborted && !disposed) {
        connected.value = false
        scheduleReconnect(3500)
      }
    } catch {
      if (!ctrl.signal.aborted && !disposed) {
        connected.value = false
        scheduleReconnect(5000)
      }
    }
  }

  watch(
    () => [session.value?.token || '', user.value?.id || ''],
    ([token, uid]) => {
      if (token && uid) openStream()
      else stopStream()
    },
    { immediate: true },
  )

  onUnmounted(() => {
    disposed = true
    stopStream()
  })

  return { connected, stopStream }
}
