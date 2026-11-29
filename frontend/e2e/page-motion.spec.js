import { expect, test } from '@playwright/test'

async function observeMotion(page) {
  await page.addInitScript(() => {
    const animate = Element.prototype.animate
    window.recordedMotion = []
    Element.prototype.animate = function (frames, options) {
      if (Array.isArray(frames)) {
        window.recordedMotion.push({
          target: this.getAttribute('class') || '',
          homepage: Boolean(this.closest('.pl-portal')),
          duration: options?.duration,
          moved: frames.some(frame => Object.hasOwn(frame, 'translate') || Object.hasOwn(frame, 'transform')),
        })
      }
      return animate.call(this, frames, options)
    }
  })
}

async function mockSignedInWorkspace(page, role) {
  const org = role === 'vendor'
    ? { id: '237', name: '畅捷通', kind: 'MANUFACTURER' }
    : { id: '238', name: '测试企业客户', kind: 'CUSTOMER' }
  const sampleProject = {
    id: '1',
    title: 'ERP 采购试点',
    requirement: '财务与库存协同',
    customerName: '测试企业客户',
    revision: 1,
    stage: 'requested',
    stageLabel: '待整理需求',
    isTodo: false,
    nextStep: '代理商跟进中',
    actions: [],
    timeline: [],
  }
  await page.route('**/api/**', async route => {
    const { pathname } = new URL(route.request().url())
    const reply = data => route.fulfill({ json: { code: 200, message: 'success', data } })
    if (pathname === '/api/user/profile') return reply({ id: '11', username: 'test_' + role, organization: org })
    if (pathname === '/api/org/current') return reply(org)
    if (pathname === '/api/workspace/badges') return reply({ total: 0, pages: {}, items: [] })
    if (pathname === '/api/channel/v1/projects/workspace') {
      return reply({ items: [sampleProject], counts: { all: 1, mine: 0, partners: 1 }, stages: [{ id: 'requested', label: '待整理需求' }], next_cursor: null })
    }
    if (pathname === '/api/channel/v1/projects/1') return reply(sampleProject)
    if (pathname === '/api/products') return reply({ items: [{ id: '34', name: '云序 ERP 专业版', version: 'v5.2', published: true }], next_cursor: null })
    return reply({ items: [], next_cursor: null })
  })
}

test('only the homepage rises and workspace navigation fades the content in place', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'no-preference' })
  await observeMotion(page)
  await page.goto('/')
  await expect.poll(() => page.evaluate(() => window.recordedMotion.some(animation => animation.homepage && animation.moved))).toBe(true)

  await page.goto('/login/customer')
  await expect(page.locator('.access-page')).toHaveCSS('animation-name', 'ui-page-fade')
  await expect(page.locator('[data-ui-entrance-pending]')).toHaveCount(0)

  await mockSignedInWorkspace(page, 'customer')
  await page.evaluate(() => {
    window.recordedMotion = []
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'motion-session', expiresAt: Date.now() + 60_000 }))
  })
  await page.goto('/login/customer')
  const content = page.locator('.workspace-view')
  await expect(content.getByRole('heading', { name: '企业客户工作台' })).toBeVisible()
  await page.getByRole('navigation', { name: '工作台栏目' }).getByRole('button', { name: '采购项目' }).click()
  await expect(content.getByRole('heading', { name: '我的采购项目' })).toBeVisible()
  await content.getByRole('list', { name: '项目列表' }).getByRole('button').first().click()
  await expect(content.getByRole('region', { name: '当前办理' })).toBeVisible()
  await expect(page.locator('[data-ui-entrance-pending]')).toHaveCount(0)
  const animations = await page.evaluate(() => window.recordedMotion.filter(animation => animation.target === 'workspace-view'))
  expect(animations.length).toBeGreaterThanOrEqual(2)
  expect(animations.every(animation => !animation.moved && animation.duration === 140)).toBe(true)
})

test('reduced motion skips both page entrance styles', async ({ page }) => {
  await observeMotion(page)
  await page.goto('/')
  await expect(page.locator('#portal-title')).toBeVisible()
  expect(await page.evaluate(() => window.recordedMotion.some(animation => animation.moved))).toBe(false)
  await page.goto('/login/customer')
  await expect(page.locator('.access-page')).toHaveCSS('animation-name', 'none')

  await mockSignedInWorkspace(page, 'vendor')
  await page.evaluate(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'motion-vendor', expiresAt: Date.now() + 60_000 }))
  })
  await page.goto('/login/vendor')
  await expect(page.locator('.workspace-view')).toBeVisible()
  await page.getByRole('navigation', { name: '工作台栏目' }).getByRole('button', { name: '产品管理' }).click()
  await expect(page.getByRole('heading', { name: '产品目录' })).toBeVisible()
  expect(await page.evaluate(() => window.recordedMotion)).toEqual([])
})
