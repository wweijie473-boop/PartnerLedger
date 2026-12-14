import { newRequestId } from '../requestId.js'
import { retailApi } from './retailRequest.js'

export function parseInternalPath(rawPath) {
  const path = String(rawPath || '').trim()
  if (!/^\/(?!\/)[A-Za-z0-9_/?=&.%#-]+$/.test(path)) return null
  try {
    const url = new URL(path, 'https://partnerledger.local')
    const portalMatch = /^\/login\/(dealer|vendor|customer)$/.exec(url.pathname)
    const params = {}
    url.searchParams.forEach((value, key) => {
      if (key !== 'view') params[key] = value
    })
    return {
      href: path,
      pathname: url.pathname,
      portal: portalMatch ? portalMatch[1] : '',
      view: url.searchParams.get('view') || (portalMatch ? 'overview' : ''),
      params,
    }
  } catch {
    return null
  }
}

export function navigateInternalPath(rawPath, currentRole, onSpaNavigate) {
  const parsed = parseInternalPath(rawPath)
  if (!parsed) return false
  if (parsed.portal && parsed.portal === currentRole && typeof onSpaNavigate === 'function') {
    onSpaNavigate(parsed.view, parsed.params)
    return true
  }
  window.location.assign(parsed.href)
  return true
}

export function handleAiLinkClick(event, currentRole, onSpaNavigate) {
  const anchor = event?.target?.closest?.('a[data-ai-nav]')
  if (!anchor) return false
  const target = anchor.getAttribute('data-ai-nav') || anchor.getAttribute('href') || ''
  const parsed = parseInternalPath(target)
  if (!parsed) return false
  if (parsed.portal && parsed.portal === currentRole && typeof onSpaNavigate === 'function') {
    event.preventDefault()
    onSpaNavigate(parsed.view, parsed.params)
    return true
  }
  return false
}

export async function submitQuickPurchaseOrder(request, action, quantity) {
  const qty = Math.max(1, Math.min(10000, Math.round(Number(quantity) || 1)))
  const body = {
    product_id: String(action.product_id),
    quantity: qty,
    expected_unit_cents: Number(action.unit_cents),
    expected_annual: Boolean(action.annual),
    request_id: newRequestId(),
  }
  if (action.mode === 'dealer_assisted' && action.customer_id) {
    body.customer_id = String(action.customer_id)
  } else if (action.mode === 'customer_direct' && action.reseller_id) {
    body.reseller_id = String(action.reseller_id)
  }
  return request(retailApi + '/orders', { method: 'POST', body })
}

export function formatCentsYuan(cents) {
  const n = Math.max(0, Math.round(Number(cents) || 0))
  return (n / 100).toFixed(2)
}
