import { lineCents } from './quoteMoney.js'

export const QUOTE_MAX_ROWS = 100
export const quoteColumns = [
  { label: '项目', kind: 'text' },
  { label: '数量', kind: 'text' },
  { label: '单价（元）', kind: 'text' },
]
const fields = ['label', 'quantity', 'unitPrice']

export function quoteDraftCSV(records) {
  const header = records[0]?.map(value => value.trim())
  const hasHeader = header?.length === 3 && /^(项目|名称|项目名称)$/.test(header[0]) &&
    header[1] === '数量' && /^(单价|单价[（(]元[）)])$/.test(header[2])
  const rows = hasHeader ? records.slice(1) : records
  if (!rows.length || rows.length > QUOTE_MAX_ROWS) throw new Error('报价 CSV 需包含 1 至 100 行明细。')
  rows.forEach((row, index) => {
    if (row.length !== fields.length) throw new Error('报价 CSV 第 ' + (index + (hasHeader ? 2 : 1)) + ' 条记录需包含项目、数量、单价三列。')
  })
  const lines = rows.map(row => Object.fromEntries(fields.map((key, col) => [key, row[col]])))
  return validateQuoteDraft(lines)
}

export function validateQuoteDraft(draft) {
  const lines = []
  draft.forEach((row, index) => {
    if (!row) return
    const [label, quantity, unitPrice] = fields.map(key => String(row[key] ?? '').trim())
    if (!label && !quantity && !unitPrice) return
    const prefix = '第 ' + (index + 1) + ' 行：'
    if (!label || Array.from(label).length > 120) throw new Error(prefix + '请填写项目名称，最多 120 个字符。')
    if (!/^\d+$/.test(quantity) || Number(quantity) < 1 || Number(quantity) > 1_000_000) throw new Error(prefix + '数量须为 1 至 1,000,000 的整数。')
    if (!/^\d{1,8}(\.\d{1,2})?$/.test(unitPrice)) throw new Error(prefix + '请填写单价，最多两位小数。')
    lines.push({ label, quantity: Number(quantity), unitPrice })
  })
  if (!lines.length) throw new Error('请填写至少一行报价明细。')
  const total = lines.reduce((sum, line) => sum + lineCents(line), 0n)
  if (total <= 0n || total > BigInt(Number.MAX_SAFE_INTEGER)) throw new Error('报价合计须大于零且在可支持的金额范围内。')
  return lines
}

export function quoteDraftSource(id, read, write) {
  let revision = 1
  return {
    getSheet: async () => ({ id, name: '对客报价明细', rowCount: QUOTE_MAX_ROWS, columns: quoteColumns, revision, canEdit: true }),
    getWindow: async ({ row, col, height, width }) => {
      const lines = read()
      const cells = []
      for (let y = row; y < Math.min(row + height, QUOTE_MAX_ROWS); y++) {
        for (let x = col; x < Math.min(col + width, fields.length); x++) {
          const input = String(lines[y]?.[fields[x]] ?? '')
          if (input) cells.push({ row: y, col: x, input })
        }
      }
      return { revision, cells }
    },
    saveChanges: async ({ cells }) => {
      const lines = [...read()]
      for (const { row, col, input } of cells) {
        lines[row] = { ...lines[row], [fields[col]]: input }
      }
      write(lines)
      return { revision: ++revision }
    },
  }
}
