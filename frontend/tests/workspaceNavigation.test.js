import assert from 'node:assert/strict'
import test from 'node:test'
import { groupWorkspacePages, workspacePages, workspaceShortcuts } from '../src/workspaceNavigation.js'

test('each visible workspace page belongs to one group and shortcuts are available to the same role', () => {
  for (const role of ['dealer', 'vendor', 'customer']) {
    const pages = workspacePages(role)
    const grouped = groupWorkspacePages(pages, role).flatMap(group => group.pages)
    assert.deepEqual(grouped.map(page => page.id).sort(), pages.map(page => page.id).sort())
    assert.equal(new Set(pages.map(page => page.id)).size, pages.length)
    assert.ok(pages.every(page => page.label))
    assert.ok(workspaceShortcuts(pages, role).every(page => grouped.includes(page)))
  }
})

test('direct checkout and role operations keep their formal role constraints', () => {
  const customerCheckout = workspacePages('customer', { directView: 'checkout' })
  assert.ok(customerCheckout.some(page => page.id === 'checkout'))
  assert.ok(groupWorkspacePages(customerCheckout, 'customer').every(group => group.pages.every(page => page.id !== 'checkout')))
  for (const role of ['dealer', 'vendor']) {
    assert.ok(workspacePages(role, { directView: 'checkout' }).every(page => page.id !== 'checkout'))
  }
  assert.deepEqual(workspacePages('dealer').filter(page => page.source === 'dealer-operations').map(page => page.id),
    ['business-overview', 'customers', 'renewals', 'funds-overview', 'funds-transactions', 'funds-invoices',
      'funds-claims', 'application-queue', 'service-tickets'])
  assert.deepEqual(workspacePages('vendor').filter(page => page.source === 'dealer-operations').map(page => page.id),
    ['vendor-finance', 'vendor-tickets'])
  assert.ok(workspacePages('customer').every(page => page.source !== 'dealer-operations'))
})
