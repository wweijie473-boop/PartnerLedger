import assert from 'node:assert/strict'
import test from 'node:test'
import { currentRenewalWeek } from '../src/live/renewalDates.js'
import { filterRenewals, renewalCSV, renewalColumns, renewalSource } from '../src/live/renewalGrid.js'

const row = (id, due, note = '') => ({ id, order_id: id, customer: '客户', product_name: '软件',
  quantity: 2, paid_at: '2026-11-01T01:00:00Z', due_at: due, note })

test('本周按北京时间周一切换，筛选包含周一和周日', () => {
  const now = new Date('2026-12-06T16:00:00Z')
  const week = currentRenewalWeek(now)
  assert.deepEqual(week, { from: '2026-12-07', to: '2026-12-13' })
  const result = filterRenewals([row('2', week.to), row('1', week.from), row('3', '2026-12-14')], week, now)
  assert.deepEqual(result.map(record => record.id), ['1', '2'])
  assert.ok(renewalCSV(result).includes('"已收款"'))
  assert.match(renewalCSV([row('1', week.from, '=示例')]), /"'=示例"/)
})

test('仅备注列可写，切换视图后草稿仍对应原订单号', async () => {
  const entries = [row('42', '2026-12-08'), row('51', '2026-12-12', '原备注')]
  const note = renewalColumns.findIndex(column => !column.readOnly)
  const drafts = new Map()
  const source = renewalSource(entries, drafts)
  await assert.rejects(source.saveChanges({ cells: [{ row: 0, col: note, input: '草稿' }, { row: 1, col: 2, input: '99' }] }), /只能编辑/)
  assert.equal(drafts.size, 0)
  await source.saveChanges({ cells: [{ row: 0, col: note, input: '电话联系' }, { row: 1, col: note, input: '发送方案' }] })
  const filtered = renewalSource([entries[1]], drafts)
  const window = await filtered.getWindow({ row: 0, col: note, height: 1, width: 1 })
  assert.equal(window.cells[0].input, '发送方案')
  await filtered.saveChanges({ cells: [{ row: 0, col: note, input: '原备注' }] })
  assert.deepEqual([...drafts], [['42', '电话联系']])
})
