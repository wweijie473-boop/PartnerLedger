import assert from 'node:assert/strict'
import test from 'node:test'
import { promotionCheckoutIdentityLink, promotionCheckoutReturn, promotionScanOrigin, promotionStoreCheckoutLink } from '../src/live/retailRequest.js'

test('promotion purchase returns to the same storefront and product after customer sign-in or registration', () => {
  const code = 'a'.repeat(32)
  for (const mode of ['login', 'register']) {
    const link = new URL(promotionCheckoutIdentityLink(code, '8', mode), 'https://partnerledger.example')
    assert.equal(link.pathname, '/' + mode + '/customer')
    assert.equal(promotionCheckoutReturn(link.searchParams), promotionStoreCheckoutLink(code, '8'))
  }
  assert.equal(promotionCheckoutReturn(new URLSearchParams({ view: 'checkout', code, product: '8' })), '')
  assert.equal(promotionCheckoutReturn(new URLSearchParams({ view: 'checkout', shop: '1', code: '//example.com', product: '8' })), '')
  assert.equal(promotionCheckoutReturn(new URLSearchParams({ view: 'checkout', shop: '1', code, product: '0' })), '')
})

test('local promotion pages use the configured LAN origin for mobile scans', () => {
  const lan = 'http://192.168.1.10:5186'
  for (const local of ['http://127.0.0.1:5186', 'http://localhost:5186', 'http://[::1]:5186']) {
    assert.equal(promotionScanOrigin(local, lan), lan)
  }
})

test('promotion pages retain their reachable origin and ignore invalid LAN settings', () => {
  const local = 'http://localhost:5186'
  const lan = 'http://192.168.1.10:5186'
  const deployed = 'https://partnerledger.example'
  assert.equal(promotionScanOrigin(deployed, lan), deployed)
  assert.equal(promotionScanOrigin(lan, 'http://192.168.1.20:5186'), lan)
  for (const invalid of ['', 'javascript:alert(1)', 'http://127.0.0.2:5186', 'http://192.168.1.10:5186/retail-store']) {
    assert.equal(promotionScanOrigin(local, invalid), local)
  }
})
