import { test, expect } from '@playwright/test'

import type { Presentation } from '../src/api/types'

test('点击带可选参数的命令后显示参数提示，输入参数后收起并可发送', async ({ page, request }) => {
  await request.patch('/api/v1/settings', { data: { onboarded: true } })
  const created = await request.post('/api/v1/saves', { data: { work_id: 'aint.misty-harbor' } })
  expect(created.ok()).toBeTruthy()
  const { id } = await created.json()
  const savePath = `/api/v1/saves/${id}`
  const presentation: Presentation = await request.get(savePath).then((r) => r.json())
  const follow = presentation.ui.commands.find((c) => c.name === 'follow')!
  follow.args = [{ name: 'who', hint: '人物名' }]
  await page.route(`**${savePath}`, (route) => route.fulfill({ json: presentation }))
  await page.goto(`/play/${id}`)

  const input = page.getByRole('textbox', { name: '写下你的行动……' })
  await input.fill('/hel')
  await input.press('Tab')
  await expect(input).toHaveValue('/help ')
  await expect(page.getByRole('option', { name: /\/help/ })).toBeVisible()
  await input.press('Enter')
  const help = page.getByRole('dialog', { name: '命令', exact: true })
  await expect(help).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(help).toHaveCount(0)

  await page.getByRole('button', { name: '跟随', exact: true }).click()
  await expect(input).toHaveValue('/follow ')
  await expect(input).toBeFocused()
  const palette = page.getByRole('listbox', { name: '命令' })
  const hint = palette.getByRole('option')
  await expect(hint).toContainText('/follow [人物名]')
  await expect(hint).toContainText(follow.description)
  await page.keyboard.insertText('林舟')
  await expect(palette).toHaveCount(0)
  const [submitted] = await Promise.all([
    page.waitForResponse((r) => r.url().endsWith(`${savePath}/turns`) && r.request().method() === 'POST'),
    input.press('Enter'),
  ])
  expect(submitted.ok()).toBeTruthy()
  expect(submitted.request().postDataJSON()).toMatchObject({ command: { name: 'follow', args: { who: '林舟' } } })
})

test('生成中刷新与换设备可恢复正文、停止并继续', async ({ page, request, browser }) => {
  const created = await request.post('/api/v1/saves', { data: { work_id: 'aint.misty-harbor' } })
  expect(created.ok()).toBeTruthy()
  const save = await created.json()
  await request.patch('/api/v1/settings', { data: { reading: { typewriter: 'instant' }, onboarded: true } })
  await page.goto(`/play/${save.id}`)
  const input = page.getByRole('textbox', { name: '写下你的行动……' })
  await input.fill('/ooc 连接测试')
  await page.getByRole('button', { name: '发送', exact: true }).click()
  await expect(page.getByText('重连测试正文', { exact: false })).toBeVisible()
  await page.reload()
  await expect(page.getByRole('button', { name: '停止', exact: true })).toBeVisible()
  await expect(page.getByText('重连测试正文', { exact: false })).toBeVisible()
  await page.getByRole('button', { name: '上下文与成本', exact: true }).click()
  await expect(page.getByRole('spinbutton', { name: '每回合模型调用上限', exact: true })).toBeDisabled()
  await page.getByRole('button', { name: '上下文与成本', exact: true }).click()

  const device = await browser.newContext()
  try {
    const other = await device.newPage()
    await other.goto(page.url())
    await expect(other.getByRole('button', { name: '停止', exact: true })).toBeVisible()
    await expect(other.getByText('重连测试正文', { exact: false })).toBeVisible()
    await other.getByRole('button', { name: '停止', exact: true }).click()
    await expect(other.getByRole('button', { name: '停止', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: '停止', exact: true })).toHaveCount(0)
    await other.getByRole('textbox', { name: '写下你的行动……' }).fill('继续向前')
    await other.getByRole('button', { name: '发送', exact: true }).click()
    await expect(other.locator('article button').filter({ hasText: '继续前行' }).last()).toBeVisible()
    await expect(page.locator('article button').filter({ hasText: '继续前行' }).last()).toBeVisible()
  } finally {
    await device.close()
  }
})

test('阅读、选项、调试、设置、目录与分支', async ({ page, request }) => {
  const created = await request.post('/api/v1/saves', {
    data: { work_id: 'aint.first-story', settings: { pace: 'short', reasoning: 'low' } },
  })
  expect(created.ok()).toBeTruthy()
  const save = await created.json()
  await request.patch('/api/v1/settings', {
    data: {
      reading: { typewriter: 'instant' },
      theme: 'dark',
      onboarded: true,
      dismissed_warnings: { model_switch: false },
    },
  })
  const [fake] = await request.get('/api/v1/models').then((r) => r.json())
  await page.route('**/api/v1/models', (route) =>
    route.fulfill({
      json: [
        {
          ...fake,
          id: save.settings.narrator_model,
          display_name: '演示执笔模型',
          provider_id: 'provider-a',
          caps: { ...fake.caps, reasoning: 'effort' },
        },
        {
          ...fake,
          id: 'second-model',
          display_name: '演示执笔模型',
          provider_id: 'provider-b',
          caps: { ...fake.caps, reasoning: 'effort' },
        },
      ],
    }),
  )
  await page.route('**/api/v1/providers', (route) =>
    route.fulfill({
      json: [
        { id: 'provider-a', name: '供应商甲' },
        { id: 'provider-b', name: '供应商乙' },
      ],
    }),
  )
  let releaseEvents!: () => void
  const eventsReady = new Promise<void>((resolve) => {
    releaseEvents = resolve
  })
  let submitted = false
  page.on('request', (r) => {
    if (r.method() === 'POST' && r.url().endsWith('/turns')) submitted = true
  })
  await page.route(`**/saves/${save.id}/events`, async (route) => {
    await eventsReady
    await route.continue()
  })
  await page.goto(`/play/${save.id}`)
  await expect(page.getByRole('button', { name: '模型与推理' })).toBeVisible()
  expect(submitted).toBe(false)
  releaseEvents()
  const debug = page.getByRole('button', { name: '调试', exact: true })
  await expect(debug).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  const choice = page.locator('article button').filter({ hasText: '继续前行' }).last()
  await expect(choice).toBeVisible()
  const initial = await request.get(`/api/v1/saves/${save.id}/timeline`).then((r) => r.json())
  await choice.click()
  await expect(page.locator('[data-turn]')).toHaveCount(initial.nodes.length + 1)
  await expect(page.locator('.prose-book').last()).toContainText('远处的灯亮了')
  await expect(page.locator('.prose-book').last()).not.toContainText('<br/>')
  for (let n = 0; n < 4; n++) {
    await choice.click()
    await expect(page.locator('[data-turn]')).toHaveCount(initial.nodes.length + 2 + n)
  }
  const toolbar = page.getByRole('group', { name: '输入与游玩设置' })
  await toolbar.getByRole('button', { name: '模型与推理' }).click()
  await expect(page.getByRole('slider', { name: '推理强度' })).toBeVisible()
  await expect(page.getByRole('spinbutton')).toHaveCount(0)
  await page.getByRole('button', { name: '选择主笔模型' }).click()
  await expect(page.getByRole('group', { name: '供应商甲', exact: true })).toBeVisible()
  await page.getByRole('group', { name: '供应商乙', exact: true }).getByRole('button', { name: '演示执笔模型' }).click()
  await page.getByRole('slider', { name: '推理强度' }).focus()
  await page.keyboard.press('ArrowRight')
  await toolbar.getByRole('button', { name: '模型与推理', exact: true }).click()
  await expect(page.getByRole('alertdialog')).toContainText('文风')
  await page.getByRole('checkbox', { name: '不再提示' }).check()
  await page.getByRole('button', { name: '取消', exact: true }).click()
  await expect(page.getByRole('alertdialog')).toHaveCount(0)
  await expect(page.getByRole('slider', { name: '推理强度' })).toHaveCount(0)
  const cancelled = await request.get(`/api/v1/saves/${save.id}`).then((r) => r.json())
  expect(cancelled.save.settings.narrator_model).toBe(save.settings.narrator_model)
  expect(cancelled.save.settings.reasoning).toBe('low')
  await toolbar.getByRole('button', { name: '模型与推理', exact: true }).click()
  await expect(page.getByRole('slider', { name: '推理强度' })).toHaveAttribute('aria-valuetext', '低')
  await page.getByRole('button', { name: '选择主笔模型' }).click()
  await expect(page.getByRole('group', { name: '供应商甲', exact: true }).getByRole('button')).toHaveAttribute(
    'aria-pressed',
    'true',
  )
  await page.getByRole('group', { name: '供应商乙', exact: true }).getByRole('button', { name: '演示执笔模型' }).click()
  await page.getByRole('slider', { name: '推理强度' }).focus()
  await page.keyboard.press('ArrowRight')
  await toolbar.getByRole('button', { name: '模型与推理', exact: true }).click()
  await expect(page.getByRole('checkbox', { name: '不再提示' })).not.toBeChecked()
  await page.getByRole('button', { name: '确定', exact: true }).click()
  await expect(page.getByRole('alertdialog')).toHaveCount(0)
  await expect(page.getByRole('slider', { name: '推理强度' })).toHaveCount(0)
  const settings = await request.get('/api/v1/settings').then((r) => r.json())
  const info = await request.get('/api/v1/system/info').then((r) => r.json())
  await toolbar.getByRole('button', { name: '上下文与成本' }).click()
  await expect(page.getByRole('slider', { name: '推理强度' })).toHaveCount(0)
  await expect(page.getByRole('combobox', { name: '主笔模型' })).toHaveCount(0)
  const budget = page.getByRole('spinbutton', { name: '整理阈值（token）', exact: true })
  await expect(budget).toHaveValue('')
  await expect(budget).toHaveAttribute('placeholder', String(settings.context.budget))
  const calls = page.getByRole('spinbutton', { name: '每回合模型调用上限' })
  await expect(calls).toHaveValue('')
  await expect(calls).toHaveAttribute('placeholder', String(settings.context.max_calls || info.turn_defaults.max_calls))
  await calls.fill('8')
  await toolbar.getByRole('button', { name: '上下文与成本', exact: true }).click()
  await expect(calls).toHaveCount(0)
  await toolbar.getByRole('button', { name: '篇幅（当前存档）', exact: true }).click()
  await page.getByRole('menuitem', { name: /长.*2000/ }).click()
  await expect(toolbar.getByRole('button', { name: '篇幅（当前存档）', exact: true })).toHaveText('长')
  const updated = await request.get(`/api/v1/saves/${save.id}`).then((r) => r.json())
  expect(updated.save.settings.max_calls).toBe(8)
  expect(updated.save.settings.pace).toBe('long')
  expect(updated.save.settings.narrator_model).toBe('second-model')
  expect(updated.save.settings.reasoning).toBe('medium')
  await page.reload()
  await expect(toolbar.getByRole('button', { name: '篇幅（当前存档）', exact: true })).toHaveText('长')
  if (test.info().project.name !== 'desktop') await page.getByRole('button', { name: '回合目录', exact: true }).click()
  const nav = page.getByRole('navigation', { name: '回合目录' })
  await expect(nav).toBeVisible()
  await nav.getByRole('button').first().click()
  await expect(page.getByRole('button', { name: '回到最新', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '回到最新', exact: true }).click()
  const dimensions = await page.evaluate(() => ({ width: innerWidth, scroll: document.documentElement.scrollWidth }))
  expect(dimensions.scroll).toBeLessThanOrEqual(dimensions.width)
  const latest = page.locator('[data-turn]').last()
  await latest.getByRole('button', { name: '回合操作', exact: true }).click()
  await page.getByRole('menuitem', { name: '重新生成', exact: true }).click()
  await expect(page.getByRole('button', { name: '上一个版本', exact: true }).last()).toBeVisible()
  await latest.getByRole('button', { name: '回合操作', exact: true }).click()
  await page.getByRole('menuitem', { name: '修改正文', exact: true }).click()
  await page.getByRole('dialog').getByRole('textbox').fill('灯火映在水面上。')
  await page.getByRole('dialog').getByRole('button', { name: '保存', exact: true }).click()
  await expect(latest).toContainText('灯火映在水面上。')
  await latest.getByRole('button', { name: '上一个版本', exact: true }).click()
  await expect(latest).toContainText('远处的灯亮了')
  await request.patch(`/api/v1/saves/${save.id}`, { data: { settings: { keep_recent: 1 } } })
  const compact = await request.post(`/api/v1/saves/${save.id}/compact`)
  expect(compact.ok()).toBeTruthy()
  await expect
    .poll(async () => {
      const tl = await request.get(`/api/v1/saves/${save.id}/timeline`).then((r) => r.json())
      return tl.nodes.some((n: { kind: string }) => n.kind === 'compaction')
    })
    .toBeTruthy()
  await expect(page.getByText('正在整理记忆', { exact: true })).toHaveCount(0)

  await page.goto('/')
  await request.delete(`/api/v1/saves/${save.id}`)
})

test('缺少本机密钥时可以退出设置，失败的自动保存不会重试或发送回合', async ({ page, request }) => {
  await request.patch('/api/v1/settings', { data: { onboarded: true, dismissed_warnings: { model_switch: true } } })
  const save = await request.post('/api/v1/saves', { data: { work_id: 'aint.misty-harbor' } }).then((r) => r.json())
  const [model] = await request.get('/api/v1/models').then((r) => r.json())
  await page.route('**/api/v1/providers', (route) =>
    route.fulfill({
      json: [
        { id: 'a', name: '本机未配置', protocol: 'anthropic', key_masked: '' },
        { id: 'b', name: '密钥已变更', protocol: 'anthropic', key_masked: '***' },
      ],
    }),
  )
  await page.route('**/api/v1/models', (route) =>
    route.fulfill({
      json: [
        { ...model, id: save.settings.narrator_model, display_name: '原模型', provider_id: 'a' },
        { ...model, id: 'other', display_name: '备选模型', provider_id: 'b' },
      ],
    }),
  )
  let attempts = 0
  await page.route(`**/api/v1/saves/${save.id}`, (route) => {
    if (route.request().method() !== 'PATCH') return route.continue()
    attempts++
    return route.fulfill({ status: 400, json: { error: { code: 'model_missing', message: '密钥已不可用' } } })
  })
  await page.goto(`/play/${save.id}`)
  const toolbar = page.getByRole('group', { name: '输入与游玩设置' })
  const trigger = toolbar.getByRole('button', { name: '模型与推理' })
  const input = page.getByRole('textbox', { name: '写下你的行动……' })
  await input.fill('需要保留下来的输入')
  await trigger.click()
  const switcher = page.getByRole('button', { name: '选择主笔模型' })
  await expect(page.getByRole('link', { name: '去设置' })).toBeVisible()
  await switcher.click()
  await expect(page.getByRole('button', { name: '原模型', exact: true })).toBeDisabled()
  await page.getByRole('button', { name: '备选模型' }).click()
  await expect(switcher).toContainText('备选模型')
  await toolbar.getByRole('button', { name: '发送', exact: true }).click()
  await expect(page.getByText('密钥已不可用')).toBeVisible()
  await expect(switcher).toHaveCount(0)
  await expect(input).toHaveValue('需要保留下来的输入')
  await trigger.click()
  await expect(switcher).toContainText('原模型')
  await page.keyboard.press('Escape')
  await expect(switcher).toHaveCount(0)
  const budget = toolbar.getByRole('button', { name: '上下文与成本' })
  const calls = page.getByRole('spinbutton', { name: '每回合模型调用上限' })
  await budget.click()
  await calls.fill('99')
  await page.getByRole('button', { name: '放弃更改' }).click()
  await expect(calls).toHaveCount(0)
  expect(attempts).toBe(1)

  await page.route('**/api/v1/models', (route) => route.fulfill({ json: [] }))
  await page.reload()
  await expect(trigger).toContainText('原模型已不可用')
  await trigger.click()
  await switcher.click()
  await page.getByRole('link', { name: '前往模型设置' }).click()
  await expect(page).toHaveURL(/\/settings\/providers$/)
  expect(attempts).toBe(1)
})

test('后台任务默认关闭与模型设置入口', async ({ page, request }) => {
  await page.goto('/settings/background')
  await expect(page.getByRole('combobox', { name: '退出时生成标题' })).toHaveValue('off')
  await page.goto('/settings/providers')
  await expect(page.getByRole('heading', { name: '模型' }).first()).toBeVisible()
  const settings = await request.get('/api/v1/settings').then((r) => r.json())
  expect(settings.play.helpers).toBe(false)
})
