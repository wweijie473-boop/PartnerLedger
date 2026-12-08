import { watch } from 'vue'

export function useAiComposerDrafts({ sessions, activeSessionId, input, attachment, clearAttachment }) {
  const drafts = new Map()

  watch(sessions, current => {
    const ids = new Set(current.map(session => session.id))
    for (const id of drafts.keys()) {
      if (!ids.has(id)) drafts.delete(id)
    }
  }, { flush: 'sync' })

  watch(activeSessionId, (id, previousId) => {
    if (sessions.value.some(session => session.id === previousId) && (input.value || attachment.value)) {
      drafts.set(previousId, { text: input.value, attachment: attachment.value })
    }

    const draft = drafts.get(id)
    drafts.delete(id)
    input.value = draft?.text ?? ''
    clearAttachment()
    attachment.value = draft?.attachment ?? null
  }, { flush: 'sync' })
}
