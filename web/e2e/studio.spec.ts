import { expect, test } from '@playwright/test'

test('从文件名拖入目录后，已打开的标签和未保存内容一起跟随文件', async ({ page, request, isMobile }) => {
  test.skip(isMobile, '触屏使用操作菜单，保留手指滚动')
  await request.patch('/api/v1/settings', { data: { onboarded: true } })
  const { id } = await (await request.post('/api/v1/drafts', { data: { title: '临时手稿' } })).json()
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  try {
    await page.goto(`/edit/${id}`)
    await button('新建文件').click()
    const input = page.getByRole('textbox', { name: '文件名' })
    await input.fill('note.md')
    await input.press('Enter')
    await expect(page.getByRole('tab', { name: 'note.md', exact: true })).toHaveAttribute('aria-selected', 'true')
    const editor = page.getByRole('main').getByRole('textbox')
    await editor.click()
    await page.keyboard.insertText('留一封信')
    const file = button('note.md').getByText('note.md')
    await file.dragTo(button('prompts'))
    await expect(page.getByRole('tab', { name: 'prompts/note.md', exact: true })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    await button('保存').click()
    await expect
      .poll(async () => {
        const result = await request.get(`/api/v1/drafts/${id}/file`, { params: { path: 'prompts/note.md' } })
        return (await result.json()).text
      })
      .toContain('留一封信')
  } finally {
    await page.close()
    await request.delete(`/api/v1/works/${id}`)
  }
})

test('编辑中生成书架版本时保存当前内容，随后开局绑定该版本', async ({ page, request }) => {
  const title = '灯塔值夜人'
  await request.patch('/api/v1/settings', { data: { onboarded: true } })
  await page.goto('/studio')
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  await button('创建作品').first().click()
  await page.getByRole('textbox', { name: '作品名' }).fill(title)
  const creating = page.waitForResponse('**/api/v1/drafts')
  await button('确定').click()
  const { id } = await (await creating).json()
  try {
    await expect(page).toHaveURL(new RegExp('/edit/' + id + '$'))
    const editor = page.getByRole('main').getByRole('textbox')
    await editor.click()
    await editor.press('Control+End')
    const marker = '在黄昏点亮港口的灯。'
    await page.keyboard.insertText(marker)
    await expect(editor).toContainText(marker)
    await button('生成书架版本').click()
    const publishing = page.waitForResponse('**/api/v1/drafts/*/version')
    await button('保存并生成书架版本').click()
    const { result } = await (await publishing).json()
    expect(result.created).toBe(true)
    const file = await request.get(`/api/v1/drafts/${id}/file`, { params: { path: 'prompts/narrator.md' } })
    expect((await file.json()).text).toContain(marker)
    await button('返回创作').click()
    await expect(page.getByRole('main').getByText(title, { exact: true })).toBeVisible()
    await page.getByRole('link', { name: '书架', exact: true }).click()
    await page
      .getByRole('region', { name: '全部作品' })
      .getByRole('link', { name: new RegExp(title) })
      .click()
    await button('开始新故事').first().click()
    const creatingSave = page.waitForResponse(
      (r) => r.url().endsWith('/api/v1/saves') && r.request().method() === 'POST',
    )
    await button('开始').click()
    const save = await (await creatingSave).json()
    expect(save.work_version_id).toBe(result.version_id)
    await expect(page).toHaveURL(new RegExp('/play/' + save.id + '$'))
    await expect(page.locator('[data-turn]').first()).toBeVisible()
  } finally {
    await page.close()
    await request.delete(`/api/v1/works/${id}`)
  }
})
