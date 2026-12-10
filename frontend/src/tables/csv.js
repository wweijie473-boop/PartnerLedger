import { MAX_COLS, columnName, validateCell } from './cells.js'

export const CSV_MAX_BYTES = 850 * 1024
export const CSV_MAX_ROWS = 10_000
const CSV_MAX_CELLS = 50_000

export async function readCSV(file) {
  if (file.size > CSV_MAX_BYTES) throw new Error('CSV 文件不能超过 850 KiB。')
  let text
  try { text = new TextDecoder('utf-8', { fatal: true }).decode(await file.arrayBuffer()) }
  catch { throw new Error('请将文件另存为 UTF-8 CSV 后重试。') }
  return parseCSV(text)
}

export function parseCSV(text) {
  if (!text) throw new Error('CSV 文件为空。')
  const records = []
  let row = [], field = '', quoted = false, closed = false, cells = 0
  const invalid = () => new Error('CSV 第 ' + (records.length + 1) + ' 条记录、第 ' + (row.length + 1) + ' 列的引号格式无效。')
  function finishField() {
    if (row.length >= MAX_COLS || ++cells > CSV_MAX_CELLS) throw new Error('CSV 最多支持 128 列和 50,000 格。')
    row.push(field)
    field = ''
    closed = false
  }
  function finishRecord() {
    finishField()
    if (records.length > CSV_MAX_ROWS) throw new Error('CSV 最多支持 10,000 行数据。')
    records.push(row)
    row = []
  }
  text = text.replace(/^\uFEFF/, '')
  for (let index = 0; index < text.length; index++) {
    const char = text[index]
    if (quoted) {
      if (char === '"' && text[index + 1] === '"') { field += '"'; index++ }
      else if (char === '"') { quoted = false; closed = true }
      else field += char
    } else if (char === ',') finishField()
    else if (char === '\r' || char === '\n') {
      finishRecord()
      if (char === '\r' && text[index + 1] === '\n') index++
      if (index === text.length - 1) return records
    } else if (char === '"' && !field && !closed) quoted = true
    else if (char === '"' || closed) throw invalid()
    else field += char
  }
  if (quoted) throw invalid()
  finishRecord()
  return records
}

export function prepareCSV(matrix, hasHeader) {
  const records = hasHeader ? matrix.slice(1) : matrix
  if (!records.length || records.length > CSV_MAX_ROWS) throw new Error('CSV 需包含 1 至 10,000 行数据。')
  const width = matrix.reduce((max, row) => Math.max(max, row.length), 0)
  if (width * records.length > CSV_MAX_CELLS) throw new Error('补齐列后超过 50,000 格，请拆分文件。')
  const columns = Array.from({ length: width }, (_, col) => ({
    label: (hasHeader ? matrix[0][col]?.trim() : '') || '字段 ' + columnName(col), kind: 'text',
  }))
  return { columns, records: records.map(row => Array.from({ length: width }, (_, col) => row[col] ?? '')) }
}

export function checkCSVCells(records, columns, firstRow = 1) {
  for (let row = 0; row < records.length; row++) {
    for (let col = 0; col < columns.length; col++) {
      const value = records[row][col]
      const kind = columns[col].kind
      const error = kind !== 'text' && value.startsWith('=') ? 'CSV 导入按文本读取公式，请选择纯文本列。' : validateCell(kind, value)
      if (error) return '第 ' + (row + firstRow) + ' 条记录，' + columnName(col) + ' 列：' + error
    }
  }
  return ''
}
