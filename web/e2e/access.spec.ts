import { expect, test } from '@playwright/test'

test('访问设置可以编辑密码和令牌，取消后清除输入', async ({ page, request }) => {
  await page.route('**/api/v1/auth/status', (route) =>
    route.fulfill({ json: { enabled: true, authenticated: true, exposed: false } }),
  )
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
