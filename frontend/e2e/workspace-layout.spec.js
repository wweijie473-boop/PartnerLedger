import { expect, test } from '@playwright/test'

test.use({ launchOptions: { ignoreDefaultArgs: ['--hide-scrollbars'] } })

const height = element => element.evaluate(field => field.getBoundingClientRect().height)
const dealerOrg = { id: '236', name: '天津助飞企业咨询管理有限公司', kind: 'RESELLER' }

async function setupDealerSession(page) {
  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'layout-session', expiresAt: Date.now() + 60_000 }))
  })
  await page.route('**/api/**', async route => {
    const { pathname } = new URL(route.request().url())
    const reply = data => route.fulfill({ json: { code: 200, message: 'success', data } })
    if (pathname === '/api/user/profile') return reply({ id: '1', username: 'test_dealer', organization: dealerOrg })
    if (pathname === '/api/org/current') return reply(dealerOrg)
    if (pathname === '/api/workspace/badges') return reply({ total: 0, pages: {}, items: [] })
    if (pathname === '/api/channel/v1/projects/workspace') {
      return reply({ items: [], counts: { all: 0, mine: 0, partners: 0 }, stages: [], next_cursor: null })
    }
    if (pathname === '/api/channel/v1/opportunities/desk') {
      return reply({ items: [], partners: [], gaps: [], reverseMatches: [], tasks: [] })
    }
    return reply({ items: [], next_cursor: null })
  })
}

test('multiline fields start at their configured height, grow with content, and shrink again', async ({ page }) => {
  await setupDealerSession(page)
  await page.setViewportSize({ width: 390, height: 850 })
  await page.goto('/login/dealer?view=visits')
  const notes = page.getByRole('textbox', { name: '拜访记录' })
  await expect(notes).toHaveCSS('resize', 'none')
  const initial = await height(notes)
  await notes.fill('核对采购模块')
  expect(await height(notes)).toBe(initial)
  const lines = Array.from({ length: 17 }, (_, index) => '客户还需核对第 ' + (index + 1) + ' 项软件部署与授权要求')
  await notes.fill(lines.join('\n'))
  await expect.poll(() => height(notes)).toBeGreaterThan(initial * 2)
  expect(await notes.evaluate(field => field.scrollHeight - field.clientHeight)).toBeLessThanOrEqual(1)
  await page.getByRole('button', { name: '核对两类需求' }).click()
  const additional = page.getByRole('textbox', { name: '附加需求' })
  await expect(additional).toHaveValue(lines.join('；'))
  await expect.poll(() => additional.evaluate(field => field.scrollHeight - field.clientHeight)).toBeLessThanOrEqual(1)
  const wrapped = await height(additional)
  await page.setViewportSize({ width: 1440, height: 850 })
  await expect.poll(() => height(additional)).toBeLessThan(wrapped)
  await page.setViewportSize({ width: 390, height: 850 })
  await expect.poll(() => height(additional)).toBe(wrapped)
  await notes.clear()
  await expect.poll(() => height(notes)).toBe(initial)
})

test('the scrollbar gutter and blue all-functions button stay stable across pages', async ({ page }) => {
  await setupDealerSession(page)
  await page.setViewportSize({ width: 1440, height: 850 })
  await page.goto('/login/dealer')
  await expect(page.getByRole('heading', { name: '代理商工作台' })).toBeVisible()
  const header = page.locator('.pl-bar')
  const readWidth = () => header.evaluate(element => ({
    left: element.getBoundingClientRect().left, width: element.getBoundingClientRect().width,
  }))
  const initial = await readWidth()
  await expect(page.locator('html')).toHaveCSS('scrollbar-gutter', 'stable')
  expect(await page.evaluate(() => document.body.getBoundingClientRect().width)).toBeLessThan(1440)
  const all = page.getByRole('button', { name: '全部功能' })
  await expect(all).toHaveCSS('background-color', 'rgb(3, 83, 233)')
  await expect(all).toHaveCSS('color', 'rgb(255, 255, 255)')
  await all.click()
  await expect(all).toHaveCSS('background-color', 'rgb(0, 67, 206)')
  await page.getByRole('navigation', { name: '全部工作台功能' }).getByRole('button', { name: '记拜访' }).click()
  await page.getByRole('textbox', { name: '拜访记录' }).fill('核对系统权限。\n'.repeat(75))
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollHeight)).toBeGreaterThan(850)
  expect(await readWidth()).toEqual(initial)
  await page.getByRole('navigation', { name: '工作台栏目' }).getByRole('link', { name: '工作总览' }).press('Enter')
  await expect(page.getByRole('heading', { name: '代理商工作台' })).toBeVisible()
  expect(await readWidth()).toEqual(initial)
})

test('site search fits its full placeholder before and after focus', async ({ page }) => {
  await setupDealerSession(page)
  const search = page.getByRole('searchbox', { name: '搜索站内功能' })
  for (const path of ['/', '/login/dealer']) {
    for (const width of [1440, 1201, 1021, 941, 901, 761, 760, 320]) {
      await page.setViewportSize({ width, height: 850 })
      await page.goto(path)
      const compactHome = path === '/' && width <= 760
      if (compactHome) {
        await page.getByRole('button', { name: '打开导航菜单' }).click()
      }
      await expect(search).toBeVisible()
      await expect(search).toHaveCSS('font-size', compactHome ? '16px' : '12px')
      const { available, required } = await search.evaluate(field => {
        const style = getComputedStyle(field)
        const context = document.createElement('canvas').getContext('2d')
        context.font = `${style.fontSize} ${style.fontFamily}`
        return {
          available: field.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight),
          required: context.measureText(field.placeholder).width,
        }
      })
      expect(available, `${path} at ${width}px`).toBeGreaterThan(required)
      const before = await search.boundingBox()
      await search.focus()
      expect(await search.boundingBox()).toEqual(before)
      await search.blur()
    }
  }
})

test('the full directory packs groups within each column and fits a narrow viewport', async ({ page }) => {
  await setupDealerSession(page)
  await page.setViewportSize({ width: 1440, height: 850 })
  await page.goto('/login/dealer')
  const trigger = page.getByRole('button', { name: '全部功能' })
  const directory = page.getByRole('navigation', { name: '全部工作台功能' })
  await trigger.click()
  const columns = () => directory.locator('.workspace-menu-group').evaluateAll(groups => {
    const byColumn = new Map()
    for (const group of groups) {
      const { left, top, bottom } = group.getBoundingClientRect()
      const column = byColumn.get(left) ?? []
      column.push({ top, bottom })
      byColumn.set(left, column)
    }
    return [...byColumn.values()]
  })
  const desktop = await columns()
  expect(desktop).toHaveLength(2)
  for (const column of desktop) {
    for (let index = 1; index < column.length; index++) {
      expect(column[index].top - column[index - 1].bottom).toBeLessThanOrEqual(1)
    }
  }
  await page.setViewportSize({ width: 320, height: 630 })
  expect(await columns()).toHaveLength(1)
  expect(await directory.evaluate(panel => panel.scrollWidth - panel.clientWidth)).toBe(0)
  const lastEntry = directory.getByRole('button').last()
  await lastEntry.scrollIntoViewIfNeeded()
  await expect(lastEntry).toBeInViewport()
})
