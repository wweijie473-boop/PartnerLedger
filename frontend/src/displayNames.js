const legacyAccount = /^demo[_-]/i
const legacyReference = /^DEMO-(?:TOPUP-\d+|CLAIM-\d+|COMPLETED-TOPUP|PROXY-RECEIPT-\d+|QR-RECEIPT-\d+|COMMISSION-\d+)$/

export function accountDisplayName(account) {
  return legacyAccount.test(account.username) ? `账号 #${account.id}` : account.username
}

export function referenceDisplayName(reference) {
  return legacyReference.test(reference) ? '历史凭证' : reference
}
