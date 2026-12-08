import { ref } from 'vue'

const themeKey = 'partnerledger-ai-theme'
const sendKey = 'partnerledger-ai-enter-sends'

export function useAiWorkspacePreferences(storage = globalThis.window?.localStorage) {
  function read(key) {
    try { return storage?.getItem(key) } catch { return null }
  }

  function save(key, value) {
    try { storage?.setItem(key, value) } catch {}
  }

  const theme = ref(read(themeKey) === 'dark' ? 'dark' : 'light')
  const enterSends = ref(read(sendKey) !== 'false')

  function setTheme(value) {
    theme.value = value
    save(themeKey, value)
  }

  function setEnterSends(value) {
    enterSends.value = value
    save(sendKey, String(value))
  }

  return { theme, enterSends, setTheme, setEnterSends }
}

export function shouldSendOnEnter(event, enterSends) {
  if (event.isComposing || event.keyCode === 229 || event.shiftKey || event.altKey) return false
  return event.ctrlKey || event.metaKey || enterSends
}
