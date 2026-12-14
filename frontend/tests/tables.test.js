import assert from 'node:assert/strict'
import test from 'node:test'
import { businessCSV, businessGrid, filterRecords, visibleReports } from '../src/tables/businessTables.js'
import { buildSelectionMatrixSheet, cleanCSVRecords } from '../src/tables/tableAiTools.js'
import { clipboardTSV, parseAddress, parseClipboard, validateCell } from '../src/tables/cells.js'
import { displayCell } from '../src/tables/formulas.js'
import { createSaveQueue } from '../src/tables/saveQueue.js'

test('workbook coordinates, Excel multi-line clipboard, safe plain export', () => {
  assert.deepEqual(parseAddress('AA100000'), { row: 99999, col: 26 })
  assert.deepEqual(parseClipboard('型号\t数量\r\n"含\n服务"\t20\r\n'), [['型号', '数量'], ['含\n服务', '20']])
  assert.throws(() => parseClipboard('X\t'.repeat(250)), /250/)
  assert.equal(clipboardTSV([['=WEBSERVICE("url")', '-2']]), '"\'=WEBSERVICE(""url"")"\t-2')
  assert.equal(validateCell('date', '2026-02-29'), '请输入有效日期（YYYY-MM-DD）。')
})

test('bounded formulas evaluate ranges, detect cycles and do not evaluate unlisted functions', () => {
  const cells = [['20', '1200', '=A1*B1'], ['5', '4', '=SUM(A1:B2)'], ['=B3', '=A3', '=WEBSERVICE(foo)']]
  const cols = [0, 1, 2].map(() => ({ kind: 'auto' }))
  const display = (r, c) => displayCell(r, c, (row, col) => cells[row][col], cells.length, cols)
  assert.equal(display(0, 2), '24000')
  assert.equal(display(1, 2), '1229')
  assert.equal(display(2, 0), '#CYCLE!')
  assert.equal(display(2, 2), '#FORMULA!')
})

test('autosave uses the same key after a lost response and protects a newer version', async () => {
  const calls = []
  const queue = createSaveQueue({
    revision: 7, onChange() {}, onSaved() {},
    async save(batch) {
      calls.push(batch)
      if (calls.length === 1) throw Object.assign(new Error('lost response'), { status: 0 })
      return { revision: 8 }
    },
  })
  try {
    queue.add([{ row: 1, col: 1, input: 'value' }])
    assert.equal(await queue.flush(), false)
    assert.equal(await queue.retry(), true)
    assert.deepEqual(calls[0], calls[1])
    queue.add([{ row: 1, col: 1, input: 'updated' }])
    queue.observe(9)
    assert.equal(queue.state().error?.status, 409)
    assert.equal(queue.state().overlay.get('1:1'), 'updated')
    assert.equal(await queue.flush(), false)
    assert.equal(calls.length, 2)
  } finally { queue.stop() }
})

test('business table visibility, filtering, grid window and formula-safe CSV', async () => {
  assert.deepEqual(visibleReports({ organization: { kind: 'RESELLER' }, member_role: 'OWNER' }), ['customers', 'projects', 'orders'])
  assert.deepEqual(visibleReports({ organization: { kind: 'RESELLER' }, member_role: 'CONSULTANT' }), ['customers', 'projects', 'orders'])
  assert.deepEqual(visibleReports({ organization: { kind: 'RESELLER' }, member_role: 'ENGINEER' }), ['projects'])
  assert.deepEqual(visibleReports({ organization: { kind: 'CUSTOMER' }, member_role: 'OWNER' }), [])

  const orderRows = [
    { id: 'c10', number: '10', origin: '项目采购', customer: '星辰制造', title: 'ERP 升级', product: 'T+Cloud', manufacturer: '畅捷通', created: '2026-12-01', status: '已完成', amount: '449.97', cost: '300.00' },
    { id: 'r10', number: '10', origin: '推广获客', customer: '海河商贸', title: '', product: '好会计', manufacturer: '畅捷通', created: '2026-12-10', status: '厂商已确认收款', amount: '152.00' },
  ]
  const filtered = filterRecords(orderRows, 'orders', { search: '海河', origin: '推广获客', status: '厂商已确认收款', from: '2026-12-05', to: '2026-12-12' })
  assert.deepEqual(filtered.map(row => row.id), ['r10'])

  const fields = [{ key: 'number', label: '订单号' }, { key: 'customer', label: '客户名称' }]
  const grid = businessGrid('orders', fields, filtered)
  assert.equal((await grid.getSheet()).canEdit, false)
  assert.deepEqual((await grid.getWindow({ row: 0, col: 0, height: 5, width: 5 })).cells, [
    { row: 0, col: 0, input: '10' },
    { row: 0, col: 1, input: '海河商贸' },
  ])

  const csv = businessCSV([{ label: '项目名称' }, { label: '金额' }], [['=HYPERLINK("x")', '449.97']])
  assert.equal(csv, '\uFEFF"项目名称","金额"\r\n"\'=HYPERLINK(""x"")","449.97"\r\n')
})

test('selection matrix builder and CSV smart cleaner normalize and deduplicate cleanly', () => {
  const sheet = buildSelectionMatrixSheet('需要财务和库存模块，云部署，30席', {
    enterprise_type: '制造业',
    employee_count: 100,
    required_modules: ['财务', '库存'],
    deployment_mode: '云部署',
    license_count: 30,
  }, [{
    product: { name: 'T+Cloud', version: '2026' },
    category: 'ERP',
    status: 'matched',
    checks: [
      { field: 'module', value: '财务', status: 'met', detail: '目录包含' },
      { field: 'module', value: '库存', status: 'missing', detail: '目录未包含' },
      { field: 'deployment', value: '云部署', status: 'met', detail: '支持云部署' },
      { field: 'license', value: '30', status: 'met', detail: '在范围内' },
    ],
    sources: [{ title: '产品白皮书', reference: 'P12' }],
  }])
  assert.ok(sheet.name.startsWith('软件选型比选与偏离应答表-'))
  assert.equal(sheet.columns[2].label, 'T+Cloud 2026')
  assert.ok(sheet.records.some(r => r[1] === '财务' && r[2].includes('✓ 满足')))
  assert.ok(sheet.records.some(r => r[1] === '库存' && r[2].includes('✗ 不满足')))
  assert.ok(sheet.records.some(r => r[0] === '厂商资料出处' && r[2].includes('产品白皮书 P12')))

  const cleaned = cleanCSVRecords([{ label: '企业' }, { label: '日期' }], [
    ['  星辰  制造  ', '2026/12/5'],
    ['星辰 制造', '2026年12月5日'],
    ['   ', ''],
    ['', '2026.12.14'],
  ])
  assert.deepEqual(cleaned.records, [
    ['星辰 制造', '2026-12-05'],
    ['', '2026-12-14'],
  ])
  assert.equal(cleaned.stats.removedDuplicates, 1)
  assert.equal(cleaned.stats.removedBlankRows, 1)
  assert.equal(cleaned.stats.normalizedDates, 3)
  assert.equal(cleaned.stats.missingKeyRows, 1)
})
