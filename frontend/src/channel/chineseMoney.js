const digits = ['零', '壹', '贰', '叁', '肆', '伍', '陆', '柒', '捌', '玖']
const smallUnits = ['', '拾', '佰', '仟']
const bigUnits = ['', '万', '亿', '兆']

export function centsToChineseRMB(rawCents) {
  let cents
  try {
    cents = typeof rawCents === 'bigint' ? rawCents : BigInt(Math.round(Number(rawCents) || 0))
  } catch {
    cents = 0n
  }
  const negative = cents < 0n
  if (negative) cents = -cents
  if (cents === 0n) return '人民币零元整'

  const yuan = cents / 100n
  const jiao = Number((cents % 100n) / 10n)
  const fen = Number(cents % 10n)

  let integerPart = ''
  if (yuan > 0n) {
    const str = yuan.toString()
    const groups = []
    for (let end = str.length; end > 0; end -= 4) {
      groups.unshift(str.slice(Math.max(0, end - 4), end))
    }

    let needZero = false
    for (let g = 0; g < groups.length; g++) {
      const groupStr = groups[g]
      const groupVal = Number(groupStr)
      const bigUnit = bigUnits[groups.length - 1 - g] ?? ''

      if (groupVal === 0) {
        if (integerPart) needZero = true
        continue
      }

      if (needZero || (integerPart && groupStr.length === 4 && groupStr[0] === '0')) {
        integerPart += '零'
        needZero = false
      }

      let groupChinese = ''
      let zeroInGroup = false
      for (let i = 0; i < groupStr.length; i++) {
        const d = Number(groupStr[i])
        const pos = groupStr.length - 1 - i
        if (d === 0) {
          if (groupChinese) zeroInGroup = true
        } else {
          if (zeroInGroup) {
            groupChinese += '零'
            zeroInGroup = false
          }
          groupChinese += digits[d] + smallUnits[pos]
        }
      }
      integerPart += groupChinese + bigUnit
    }
    integerPart += '元'
  }

  let fractionPart = ''
  if (jiao === 0 && fen === 0) {
    fractionPart = '整'
  } else {
    if (jiao > 0) {
      fractionPart += digits[jiao] + '角'
      if (fen > 0) fractionPart += digits[fen] + '分'
    } else if (fen > 0) {
      if (yuan > 0n) fractionPart += '零'
      fractionPart += digits[fen] + '分'
    }
  }

  return '人民币' + (negative ? '负' : '') + integerPart + fractionPart
}
