import { test, expect } from '@playwright/test'

test('桌面目录记住收起偏好，手机目录支持搜索和跳转', async ({ page, request }, info) => {
  const created = await request.post('/api/v1/saves', { data: { work_id: 'aint.misty-harbor' } })
  expect(created.ok()).toBeTruthy()
  const save = await created.json()
  await request.patch('/api/v1/settings', {
    data: { reading: { typewriter: 'instant', reduce_motion: 'system' }, theme: 'dark', onboarded: true },
  })
  await page.goto(`/play/${save.id}`)
  await expect(page.locator('article').last()).toBeVisible()
  const toggle = page.getByRole('button', { name: '回合目录', exact: true })
  const nav = page.getByRole('navigation', { name: '回合目录' })

  if (info.project.name === 'desktop') {
    if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click()
    await nav.getByRole('button').first().click()
    await expect(toggle).toHaveAttribute('aria-expanded', 'true')
    await toggle.click()
    await page.reload()
    await expect(toggle).toHaveAttribute('aria-expanded', 'false')

    // 缩到平板后使用独立的抽屉状态，返回桌面仍记住收起偏好。
    await page.setViewportSize({ width: 900, height: 1000 })
    await toggle.click()
    await expect(page.getByRole('dialog', { name: '回合目录' })).toBeVisible()
    await page.setViewportSize({ width: 1280, height: 1000 })
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  } else {
    await expect(toggle).toHaveAttribute('aria-expanded', 'false')
    await toggle.click()
    const dialog = page.getByRole('dialog', { name: '回合目录' })
    await expect(dialog).toBeVisible()
    await expect(nav.getByRole('textbox')).toBeFocused()
    await nav.getByRole('textbox').fill('不存在的回合内容')
    await expect(nav).toContainText('没有匹配的已加载回合')
    await page.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)
    await expect(toggle).toBeFocused()
    await toggle.click()
    await nav.getByRole('textbox').fill('')
    await nav.getByRole('button').first().click()
    await expect(dialog).toHaveCount(0)
    await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  }
  await page.goto('/')
  await request.delete(`/api/v1/saves/${save.id}`)
})
