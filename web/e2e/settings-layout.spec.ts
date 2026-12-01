import { expect, test } from '@playwright/test'

const sections = {
  providers: '模型',
  background: '后台任务',
  audio: '音频',
  context: '上下文',
  reading: '阅读与外观',
  storage: '存储',
  access: '访问与分发',
  developer: '开发者选项',
  about: '关于',
}

test('切换所有设置分区，长名称、路径与自定义预算均在内容区内', async ({ page, request, isMobile }) => {
  const settings = await (await request.get('/api/v1/settings')).json()
  const info = await (await request.get('/api/v1/system/info')).json()
  const [model] = await (await request.get('/api/v1/models')).json()
  const provider = {
    id: 'layout-provider',
    name: '公开作品的模型服务',
    protocol: 'openai-responses',
    key_masked: '•••• 1234',
    price_multiplier: 1,
  }
  await page.route('**/api/v1/settings', (r) =>
    r.fulfill({ json: { ...settings, onboarded: true, context: { ...settings.context, budget: 180000 } } }),
  )
  await page.route('**/api/v1/system/info', (r) =>
    r.fulfill({
      json: {
        ...info,
        fake_llm: false,
        data_dir: `C:/AINT/${'workspace-directory/'.repeat(6)}aint-data`,
        build: { ...info.build, version: 'preview-'.repeat(12) },
      },
    }),
  )
  await page.route('**/api/v1/providers', (r) => r.fulfill({ json: [provider] }))
  await page.route('**/api/v1/models', (r) =>
    r.fulfill({
      json: [{ ...model, display_name: 'interactive-narrative-preview-'.repeat(4), provider_id: provider.id }],
    }),
  )
  await page.goto('/settings')
  for (const [route, title] of Object.entries(sections)) {
    if (isMobile) {
      await page.getByRole('button', { name: /切换设置分区/ }).click()
      await page.getByRole('menuitem', { name: title, exact: true }).click()
    } else {
      await page
        .getByRole('navigation', { name: '设置', exact: true })
        .getByRole('link', { name: title, exact: true })
        .click()
    }
    await expect(page).toHaveURL(`/settings/${route}`)
    const section = page.getByRole('heading', { name: title, exact: true, level: 2 }).locator('../..')
    await expect(section.getByRole('heading', { level: 3 }).first()).toBeVisible()
    if (route === 'context') await expect(section.getByRole('radio', { name: '180k' })).toBeChecked()
    if (route === 'providers')
      await expect(section.getByText('interactive-narrative-preview-'.repeat(4), { exact: true })).toBeVisible()
    expect(
      await section.evaluate((el) => {
        const { left, right } = el.getBoundingClientRect()
        return (
          [...el.querySelectorAll('button, input, select, [role="slider"], [data-slot="toggle-group"], h3')].every(
            (control) => {
              const rect = control.getBoundingClientRect()
              return rect.left >= left - 1 && rect.right <= right + 1
            },
          ) && el.scrollWidth <= el.clientWidth + 1
        )
      }),
      title,
    ).toBe(true)
    for (const control of await section.locator('button:not([disabled]), input, select, [role="slider"]').all()) {
      await control.scrollIntoViewIfNeeded()
      await expect(control).toBeInViewport({ ratio: 0.99 })
    }
  }
  let copied = ''
  await page.exposeFunction('captureSettingsInfo', (text: string) => {
    copied = text
  })
  await page.evaluate(() => {
    Object.defineProperty(navigator, 'clipboard', { value: { writeText: Reflect.get(window, 'captureSettingsInfo') } })
  })
  await page.getByRole('button', { name: '复制运行信息' }).click()
  await expect.poll(() => copied).toContain(`提示词版本：${info.prompt_version}`)
})

test('调整总音量时同步显示百分比，刷新后保留音量', async ({ page, request }) => {
  const original = await (await request.get('/api/v1/settings')).json()
  try {
    await request.patch('/api/v1/settings', { data: { onboarded: true, audio: { master: 0.5 } } })
    await page.goto('/settings/audio')
    const slider = page.getByRole('slider', { name: '总音量' })
    await expect(slider).toHaveAttribute('aria-valuetext', '50%')
    const saved = page.waitForResponse(
      (r) => r.url().endsWith('/api/v1/settings') && r.request().method() === 'PATCH' && r.ok(),
    )
    await slider.press('ArrowRight')
    await saved
    await expect(page.getByText('55%', { exact: true })).toBeVisible()
    await page.reload()
    await expect(slider).toHaveAttribute('aria-valuetext', '55%')
  } finally {
    await request.patch('/api/v1/settings', { data: { audio: original.audio, onboarded: original.onboarded } })
  }
})
