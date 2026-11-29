import test from 'node:test'
import assert from 'node:assert/strict'
import { projectHandlerLabel } from '../src/channel/domain.js'
import { previewPartnerMatches, suggestOpportunity } from '../src/channel/opportunities.js'
import { createHttpOpportunityRepository } from '../src/channel/httpOpportunities.js'

test('拜访备注可在保存前预匹配伙伴，模糊接口需求自动生成待澄清问题', () => {
  const { category, source, target, suggestedNote } = suggestOpportunity('ERP 已定，客户还想把 ERP 工单同步到 MES。')
  const criteria = { category, source, target }
  assert.deepEqual(criteria, { category: 'integration', source: 'erp', target: 'mes' })

  const partners = [
    { id: 'PPL-1', name: '智造系统集成团队', owner: '王经理', category: 'integration', source: 'erp', target: 'mes', evidence: '已验收 ERP → MES 工单同步案例。' },
    { id: 'PPL-2', name: '财务实施顾问组', owner: '李顾问', category: 'training', source: 'erp', target: '', evidence: '' },
  ]
  const preview = previewPartnerMatches(criteria, partners)
  assert.equal(preview.matches.length, 1)
  assert.equal(preview.matches[0].owner, '王经理')
  assert.match(preview.brief, /ERP → MES/)

  const unclear = previewPartnerMatches(suggestOpportunity('ERP 已定，客户还需要 IDE 接口，原厂没有'), partners)
  assert.equal(suggestOpportunity('ERP 已定，客户还需要 IDE 接口，原厂没有').suggestedNote, '客户还需要 IDE 接口')
  assert.ok(unclear.questions.length > 0)
  assert.deepEqual(unclear.matches, [])
})

test('项目当前经办方标签按角色与阶段准确区分本方与协作方', () => {
  assert.equal(projectHandlerLabel({ stage: 'completed', isTodo: false }, 'dealer'), '协作已完成')
  assert.equal(projectHandlerLabel({ stage: 'requested', isTodo: true }, 'dealer'), '代理商（本方）')
  assert.equal(projectHandlerLabel({ stage: 'inquired', isTodo: false }, 'dealer'), '软件厂商')
  assert.equal(projectHandlerLabel({ stage: 'sales_quoted', isTodo: false }, 'dealer'), '企业客户')
})

test('商机 HTTP 适配器保留版本与幂等键，不在失败时写入假记录', async () => {
  const calls = [], failure = Object.assign(new Error('版本冲突'), { status: 409 })
  const repo = createHttpOpportunityRepository(async (url, options) => {
    calls.push({ url, options })
    if (options) throw failure
    return { items: [] }
  })
  assert.deepEqual(await repo.opportunityDesk(), { items: [] })
  await assert.rejects(repo.actOpportunity('A/B', 'win', { outcome: '完成' }, 4, 'same-id'), { status: 409, requestId: 'same-id' })
  assert.match(calls[1].url, /A%2FB\/actions\/win$/)
  assert.deepEqual(calls[1].options.body, { payload: { outcome: '完成' }, revision: 4, requestId: 'same-id' })
})
