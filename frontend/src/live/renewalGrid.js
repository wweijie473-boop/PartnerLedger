import { safeSpreadsheetText } from '../tables/cells.js'
import { chinaDate, renewalDays } from './renewalDates.js'

const noteColumn = 3
export const renewalNoteLimit = 300
export const renewalColumns = [
  { label: '客户', kind: 'text' },
  { label: '订单号', kind: 'text' },
  { label: '到期日', kind: 'text' },
  { label: '跟进备注', kind: 'text', validate: value =>
    Array.from(value.trim()).length > renewalNoteLimit ? '跟进备注最多 ' + renewalNoteLimit + ' 个字符。' : '' },
  { label: '收款状态', kind: 'text' },
  { label: '产品 / 授权', kind: 'text' },
  { label: '收款日期', kind: 'text' },
  { label: '到期情况', kind: 'text' },
  { label: '最近跟进', kind: 'text' },
].map((column, index) => ({ ...column, readOnly: index !== noteColumn }))
const sources = { promotion: '扫码购买', assisted: '代客下单', direct: '商城直购' }

export function filterRenewals(records, { search = '', from = '', to = '', range = 'all' }, now = new Date()) {
  const keyword = search.trim().toLowerCase()
  return records.filter(row => {
    const text = [row.customer, row.product_name, row.product_version, row.order_id, sources[row.source]].join(' ').toLowerCase()
    if (!text.includes(keyword) || from && row.due_at < from || to && row.due_at > to) return false
    if (range === 'all') return true
    const days = renewalDays(row.due_at, now)
    return range === 'overdue' ? days < 0 : days >= 0 && days <= Number(range)
  }).sort((left, right) => left.due_at.localeCompare(right.due_at))
}

function renewalCells(row, drafts) {
  const days = renewalDays(row.due_at)
  return [
    row.customer, row.order_id, row.due_at, drafts?.get(row.id) ?? row.note ?? '', row.paid_at ? '已收款' : '未收款',
    [row.product_name, row.product_version, row.quantity + ' 份', sources[row.source]].filter(Boolean).join(' · '),
    row.paid_at ? chinaDate(row.paid_at) : '', days === 0 ? '今日到期' : days < 0 ? '逾期 ' + -days + ' 天' : '剩余 ' + days + ' 天',
    row.contacted_at ? chinaDate(row.contacted_at) : '',
  ]
}

export function renewalSource(records, drafts) {
  const initial = records.map(row => renewalCells(row))
  let revision = 1
  return {
    getSheet: async () => ({ id: 'renewal-follow-up', name: '续费跟进记录', rowCount: records.length, columns: renewalColumns, revision, canEdit: true }),
    getWindow: async ({ row, col, height, width }) => {
      const cells = []
      for (let y = row; y < Math.min(row + height, records.length); y++) {
        for (let x = col; x < Math.min(col + width, renewalColumns.length); x++) {
          const input = x === noteColumn ? drafts.get(records[y].id) ?? initial[y][x] : initial[y][x]
          if (input) cells.push({ row: y, col: x, input })
        }
      }
      return { revision, cells }
    },
    saveChanges: async ({ cells }) => {
      for (const cell of cells) {
        if (cell.col !== noteColumn || !records[cell.row]) throw new Error('只能编辑跟进备注。')
      }
      for (const cell of cells) {
        const row = records[cell.row]
        if (cell.input === initial[cell.row][noteColumn]) drafts.delete(row.id)
        else drafts.set(row.id, cell.input)
      }
      return { revision: ++revision }
    },
  }
}

export function renewalCSV(records) {
  const matrix = [renewalColumns.map(col => col.label), ...records.map(row => renewalCells(row))]
  return '\uFEFF' + matrix.map(row => row.map(input => {
    const safe = safeSpreadsheetText(String(input ?? ''))
    return '"' + safe.replaceAll('"', '""') + '"'
  }).join(',')).join('\r\n') + '\r\n'
}
