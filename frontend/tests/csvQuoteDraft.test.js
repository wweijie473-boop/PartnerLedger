import assert from 'node:assert/strict'
import test from 'node:test'
import { checkCSVCells, parseCSV, prepareCSV } from '../src/tables/csv.js'
import { quoteDraftCSV, quoteDraftSource, validateQuoteDraft } from '../src/channel/quoteDraft.js'

test('CSV 导入保留前导零、引号和换行，错误提示定位到列', () => {
  const { columns, records } = prepareCSV(parseCSV('\uFEFF编号,说明,日期\r\n001,"逗号,和""引用""\n第二行",2026-02-30\r\n'), true)
  assert.deepEqual(records, [['001', '逗号,和"引用"\n第二行', '2026-02-30']])
  assert.equal(checkCSVCells(records, columns, 2), '')
  columns[2].kind = 'date'
  assert.match(checkCSVCells(records, columns, 2), /第 2 条记录，C 列/)
  assert.throws(() => parseCSV('a,b\n"x"oops,2'), /第 2 条记录、第 1 列/)
})

test('对客报价只提交有效的草稿行，保留小数的原始精度', async () => {
  let lines = quoteDraftCSV(parseCSV('项目,数量,单价（元）\n软件许可,2,15.30'))
  const source = quoteDraftSource('project-1', () => lines, next => { lines = next })
  assert.deepEqual((await source.getWindow({ row: 0, col: 2, height: 1, width: 1 })).cells,
    [{ row: 0, col: 2, input: '15.30' }])
  assert.deepEqual(await source.saveChanges({ cells: [{ row: 0, col: 1, input: '3' }] }), { revision: 2 })
  assert.deepEqual(validateQuoteDraft(lines), [{ label: '软件许可', quantity: 3, unitPrice: '15.30' }])
  assert.throws(() => quoteDraftCSV(parseCSV('软件许可,1,15.301')), /第 1 行/)
  assert.throws(() => quoteDraftCSV(parseCSV('软件许可,1,0')), /报价合计/)
})
