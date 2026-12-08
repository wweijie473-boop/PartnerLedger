import assert from 'node:assert/strict'
import test from 'node:test'
import { compareFinanceQueue, operations, readChannelOperations } from '../src/live/channelOperations.js'

test('工单优先显示待本方处理的记录，其余未关闭工单仍在已关闭工单之前', async () => {
  const tickets = [
    { id: '1', status: 'open', created_at: '2027-01-02T00:00:00Z' },
    { id: '2', status: 'closed', created_at: '2027-01-01T00:00:00Z' },
    { id: '3', status: 'resolved', created_at: '2027-01-03T00:00:00Z' },
    { id: '4', status: 'closed', created_at: '2027-01-04T00:00:00Z' },
    { id: '5', status: 'open', created_at: '2027-01-01T00:00:00Z' },
  ]
  const read = async path => ({ items: path === operations + '/tickets' ? tickets : [], next_cursor: null })
  const dealer = await readChannelOperations(read, 'service-tickets', 'dealer')
  const vendor = await readChannelOperations(read, 'vendor-tickets', 'vendor')
  assert.deepEqual(dealer.tickets.map(row => row.id), ['3', '5', '1', '4', '2'])
  assert.deepEqual(vendor.tickets.map(row => row.id), ['5', '1', '3', '4', '2'])
})

test('财务队列先按提交时间办理待处理申请，再按办理时间倒序显示历史', () => {
  const records = [
    { id: '1', created_at: '2027-01-01T00:00:00Z', handled_at: '2027-01-06T00:00:00Z' },
    { id: '2', created_at: '2027-01-03T02:00:00Z', handled_at: null },
    { id: '3', created_at: '2027-01-02T00:00:00Z', handled_at: '2027-01-04T00:00:00Z' },
    { id: '4', created_at: '2027-01-03T09:00:00+08:00', handled_at: null },
  ]
  assert.deepEqual(records.sort(compareFinanceQueue).map(row => row.id), ['4', '2', '1', '3'])
})
