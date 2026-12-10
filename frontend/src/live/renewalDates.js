const dateInChina = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit' })
const dayInMs = 86400000

export const chinaDate = value => dateInChina.format(new Date(value))

export function renewalDays(dueAt, now = new Date()) {
  return (Date.parse(chinaDate(dueAt)) - Date.parse(chinaDate(now))) / dayInMs
}

export function currentRenewalWeek(now = new Date()) {
  const today = Date.parse(chinaDate(now))
  const daysSinceMonday = (new Date(today).getUTCDay() + 6) % 7
  const monday = today - daysSinceMonday * dayInMs
  const dateAt = days => new Date(monday + days * dayInMs).toISOString().slice(0, 10)
  return { from: dateAt(0), to: dateAt(6) }
}
