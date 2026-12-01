import assert from 'node:assert/strict'
import test from 'node:test'
import { promotionScanOrigin } from '../src/live/retailRequest.js'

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
