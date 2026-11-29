import test from 'node:test'
import assert from 'node:assert/strict'
import { createVisitDraftStore, splitVisit } from '../src/live/visitDrafts.js'

test('手机拜访草稿刷新后可继续编辑，且不同组织与成员相互隔离', () => {
  const memory = new Map()
  const storage = { getItem: key => memory.get(key), setItem: (key, value) => memory.set(key, value), removeItem: key => memory.delete(key) }
  const own = createVisitDraftStore('live:236:1', storage)
  const fields = splitVisit('ERP 已定，客户还需要 IDE 接口')
  assert.equal(fields.main, 'ERP 已定')
  assert.equal(fields.additional, '客户还需要 IDE 接口')
  assert.equal(fields.category, '')
  const saved = own.save({ text: '拜访一句话', projectId: '42' }, 0)
  const restored = createVisitDraftStore('live:236:1', storage).list()[0]
  assert.equal(restored.id, saved.id)
  assert.equal(createVisitDraftStore('live:236:2', storage).list().length, 0)
  assert.equal(createVisitDraftStore('live:999:1', storage).list().length, 0)
  own.save({ ...restored, text: '更新内容' }, restored.revision)
  assert.throws(() => own.save(restored, restored.revision), /其他页面更新/)
  own.clear()
  assert.equal(own.list().length, 0)
})
