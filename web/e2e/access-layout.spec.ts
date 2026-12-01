import { expect, test, type Page } from '@playwright/test'

async function showBanner(page: Page) {
  await page.route('**/api/v1/auth/status', (route) => route.fulfill({ json: { enabled: false, authenticated: true, exposed: true } }))
}

async function expectPageFits(page: Page) {
  await expect(page.getByRole('link', { name: '设置访问密码' })).toBeInViewport({ ratio: 1 })
  expect(await page.evaluate(() => document.documentElement.scrollHeight - innerHeight)).toBe(0)
}

test('访问提示下的书架、作品详情与设置在内容区内滚动', async ({ page }) => {
  await showBanner(page)
  for (const path of ['/', '/works/aint.inverted-stars', '/settings/access']) {
    await page.goto(path)
    const main = page.getByRole('main')
    await expect(main.getByRole('heading').first()).toBeVisible()
    await expect(main).toBeInViewport({ ratio: 1 })
    await main.evaluate((el) => el.scrollTo(0, el.scrollHeight))
    await expectPageFits(page)
  }
})

test('访问提示下的阅读输入栏完整可见', async ({ page, request }) => {
  const response = await request.post('/api/v1/saves', { data: { work_id: 'aint.misty-harbor' } })
  expect(response.ok()).toBeTruthy()
  const save = await response.json()
  await showBanner(page)
  await page.goto(`/play/${save.id}`)
  await expect(page.getByRole('button', { name: '发送', exact: true })).toBeInViewport({ ratio: 1 })
  await expectPageFits(page)
})

test('访问提示下的编辑器顶栏和底部状态栏完整可见', async ({ page, request, isMobile }) => {
  const response = await request.post('/api/v1/drafts', { data: { title: '横幅布局测试' } })
  expect(response.ok()).toBeTruthy()
  const draft = await response.json()
  await showBanner(page)
  await page.goto(`/edit/${draft.id}`)
  const editor = page.getByRole('main')
  await expect(editor.getByRole('heading', { name: '横幅布局测试' })).toBeVisible()
  await expect(editor.getByRole('button', { name: '问题', exact: true })).toBeInViewport({ ratio: 1 })
  const banner = page.getByRole('alert').filter({ hasText: '设置访问密码' })
  const bounds = (await banner.boundingBox())!
  expect((await editor.boundingBox())!.y).toBeCloseTo(bounds.y + bounds.height, 0)
  await expectPageFits(page)

  if (isMobile) {
    // 模拟软键盘弹出后可见视口的高度和顶部偏移。
    await page.evaluate(() => {
      const viewport = window.visualViewport!
      Object.defineProperties(viewport, { height: { value: 400, configurable: true }, offsetTop: { value: 60, configurable: true } })
      viewport.dispatchEvent(new Event('resize'))
    })
    const keyboardBanner = (await banner.boundingBox())!
    const keyboardEditor = (await editor.boundingBox())!
    expect(keyboardBanner.y).toBe(60)
    expect(keyboardEditor.y).toBeCloseTo(keyboardBanner.y + keyboardBanner.height, 0)
    expect(keyboardEditor.y + keyboardEditor.height).toBeCloseTo(460, 0)
  }
})

test('访问设置按需编辑密码和令牌，监听地址与保存按钮对齐', async ({ page, request }) => {
  await page.route('**/api/v1/auth/status', (route) => route.fulfill({ json: { enabled: true, authenticated: true, exposed: false } }))
  let token = ''
  await page.route('**/api/v1/settings/github-token', (route) => {
    if (route.request().method() === 'PUT') token = route.request().postDataJSON().token
    return route.fulfill({ json: { configured: Boolean(token) } })
  })
  const settings = await (await request.get('/api/v1/settings')).json()
  await page.route('**/api/v1/settings', (route) => route.fulfill({ json: { ...settings, onboarded: true } }))
  await page.goto('/settings/access')
  await expect(page.getByRole('heading', { name: '设备访问' })).toBeVisible()
  await expect(page.locator('input[type="password"]')).toHaveCount(0)
  const listen = page.getByRole('textbox', { name: '监听地址' })
  const save = page.getByRole('button', { name: '保存', exact: true })
  const inputBox = (await listen.boundingBox())!
  const buttonBox = (await save.boundingBox())!
  expect(inputBox.y).toBeCloseTo(buttonBox.y, 0)
  expect(inputBox.x + inputBox.width).toBeLessThan(buttonBox.x)
  expect(buttonBox.x + buttonBox.width).toBeLessThanOrEqual(page.viewportSize()!.width)

  const dialog = page.getByRole('dialog')
  const edit = page.getByRole('button', { name: '修改密码' })
  await edit.click()
  await expect(dialog.locator('input[type="password"]')).toHaveCount(3)
  await dialog.getByLabel('当前密码').fill('临时输入')
  await dialog.getByRole('button', { name: '清除访问密码' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: '取消' }).click()
  await dialog.getByRole('button', { name: '取消' }).click()
  await expect(edit).toBeFocused()
  await edit.click()
  await expect(dialog.getByLabel('当前密码')).toBeEmpty()
  await dialog.getByRole('button', { name: '取消' }).click()

  await page.getByRole('button', { name: '添加令牌' }).click()
  await dialog.getByLabel('GitHub 令牌').fill('test-token')
  await dialog.getByRole('button', { name: '保存' }).click()
  await page.getByRole('button', { name: '管理令牌' }).click()
  expect(token).toBe('test-token')
  await expect(dialog.getByLabel('新令牌')).toBeEmpty()
  await dialog.getByRole('button', { name: '删除令牌' }).click()
  await expect(page.getByRole('button', { name: '添加令牌' })).toBeVisible()
  expect(token).toBe('')
})
