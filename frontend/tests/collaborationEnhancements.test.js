import assert from 'node:assert/strict'
import test from 'node:test'
import { centsToChineseRMB } from '../src/channel/chineseMoney.js'
import { buildMorningBriefing } from '../src/live/aiMorningBriefing.js'
import { composePromptWithAttachment } from '../src/live/useAiAttachment.js'
import { parseSseFrames } from '../src/live/useWorkspaceEvents.js'
import { workspacePages } from '../src/workspaceNavigation.js'

test('dealer RBAC filters owner-only finance pages for CONSULTANT and sales/finance pages for ENGINEER', () => {
  const ownerIds = workspacePages('dealer', { memberRole: 'OWNER' }).map(p => p.id)
  assert.ok(ownerIds.includes('funds-overview'))
  assert.ok(ownerIds.includes('commission'))
  assert.ok(ownerIds.includes('requirement'))

  const consultantIds = workspacePages('dealer', { memberRole: 'CONSULTANT' }).map(p => p.id)
  assert.ok(consultantIds.includes('requirement'))
  assert.ok(consultantIds.includes('customers'))
  assert.ok(consultantIds.includes('assisted'))
  assert.ok(!consultantIds.includes('funds-overview'))
  assert.ok(!consultantIds.includes('commission'))
  assert.ok(!consultantIds.includes('business-overview'))

  const engineerIds = workspacePages('dealer', { memberRole: 'ENGINEER' }).map(p => p.id)
  assert.deepEqual(
    engineerIds,
    ['overview', 'projects', 'tickets', 'catalog', 'support', 'service-tickets', 'academy', 'platform', 'account'],
  )
})

test('centsToChineseRMB formats standard Chinese financial uppercase amounts accurately', () => {
  assert.equal(centsToChineseRMB(0n), '人民币零元整')
  assert.equal(centsToChineseRMB(4800000n), '人民币肆万捌仟元整')
  assert.equal(centsToChineseRMB(398000n), '人民币叁仟玖佰捌拾元整')
  assert.equal(centsToChineseRMB(105050n), '人民币壹仟零伍拾元伍角')
  assert.equal(centsToChineseRMB(10002n), '人民币壹佰元零贰分')
  assert.equal(centsToChineseRMB(123456n), '人民币壹仟贰佰叁拾肆元伍角陆分')
})

test('composePromptWithAttachment combines extracted attachment text within safe prompt limits', () => {
  const attachment = {
    filename: '滨海智造采购清单.xlsx',
    text: '员工 160 人，需要畅捷通 T+Cloud 生产委外、批次库存与总账报表模块，50 并发席位。',
  }
  const autoPrompt = composePromptWithAttachment('', attachment, 'dealer')
  assert.ok(autoPrompt.includes('畅捷通'))
  assert.ok(autoPrompt.includes('滨海智造采购清单.xlsx'))
  assert.ok(autoPrompt.includes('50 并发席位'))

  const longAttachment = { filename: 'spec.docx', text: '甲'.repeat(2400) }
  const bounded = composePromptWithAttachment('请帮我整理需求', longAttachment, 'dealer')
  assert.ok([...bounded].length <= 1950)
})

test('buildMorningBriefing maps live badge alerts and todo project stage to one-click prompts', () => {
  const cards = buildMorningBriefing(
    'dealer',
    {
      total: 3,
      items: [
        { view: 'projects', count: 1, description: '1 个客户协作项目待跟进办理' },
        { view: 'renewals', count: 2, description: '2 笔年度授权将在 30 天内到期' },
      ],
    },
    [{ id: '15', isTodo: true, actions: ['salesQuote'] }],
  )
  assert.equal(cards.length, 2)
  assert.ok(cards[0].prompt.includes('对客报价'))
  assert.equal(cards[0].actionLabel, 'AI 办理项目')
  assert.ok(cards[1].prompt.includes('续费'))
})

test('parseSseFrames parses streamed event:update frames and preserves partial trailing chunks', () => {
  const received = []
  const chunk1 = ': connected\n\nevent: update\ndata: {"kind":"project.updated","project_id":"88","cross_org":true}\n\nevent: update\ndata: {"kind":"par'
  const remainder = parseSseFrames(chunk1, (name, data) => received.push([name, data]))
  assert.equal(received.length, 1)
  assert.equal(received[0][0], 'update')
  assert.equal(received[0][1].project_id, '88')

  const rest = parseSseFrames(remainder + 'tial","cross_org":false}\n\n', (name, data) => received.push([name, data]))
  assert.equal(rest, '')
  assert.equal(received.length, 2)
  assert.equal(received[1][1].kind, 'partial')
})
