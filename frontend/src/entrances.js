export const entrances = [
  { role: 'dealer', label: '代理商', icon: 'dealer', caption: '渠道经营', description: '把客户想要的功能整理成询价，核对厂商回复，再把软件和实施服务一起报给客户。' },
  { role: 'vendor', label: '软件厂商', icon: 'vendor', caption: '渠道供给', description: '收到询价后给出可供的软件版本、授权价格和交付周期，供货后登记交付结果。' },
  { role: 'customer', label: '企业客户', icon: 'customer', caption: '采购与验收', description: '说清楚想解决的业务问题，核对采购方案和费用，上线后在项目里完成验收。' },
]

export function organizationLogo(name = '', role = '') {
  if (role === 'dealer' && name.includes('助飞')) return '/brand/zhufei-logo.png'
  if (role === 'vendor' && name.includes('畅捷通')) return '/brand/chanjet-logo.png'
  if (role === 'vendor' && name === '美萍') return '/brand/meiping-logo.webp'
  return ''
}
