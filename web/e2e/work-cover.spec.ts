import { expect, test, type Locator } from '@playwright/test'

async function expectImageCover(cover: Locator, original: boolean) {
  const image = original ? cover : cover.locator('img')
  await expect(image).toHaveAttribute('src', /\/api\/v1\/assets\//)
  await expect.poll(() => image.evaluate((el) => (el as HTMLImageElement).naturalWidth)).toBeGreaterThan(0)
  if (original) {
    await expect(image).toHaveCSS('border-radius', '4px')
    await expect(image).toHaveCSS('box-shadow', 'none')
  }
  await expect(cover.locator('svg')).toHaveCount(original ? 0 : 1)
}

test('封面原图开关控制书架、继续阅读和详情页的装订效果', async ({ page, request }) => {
  const original = await request.get('/api/v1/settings').then((r) => r.json())
  expect(original.prefer_original_cover).toBe(true)
  const save = await request.post('/api/v1/saves', { data: { work_id: 'aint.misty-harbor' } }).then((r) => r.json())
  try {
    await request.patch('/api/v1/settings', { data: { onboarded: true } })
    const toggle = page.getByRole('switch', { name: '直接显示作品封面原图' })
    const shelf = page.getByRole('region', { name: '全部作品' })
    const cover = shelf.getByRole('img', { name: '雾港来信' })
    const slip = page.locator(`a[href="/play/${save.id}"]`).getByRole('img', { name: '雾港来信' })
    const generated = shelf.getByRole('img', { name: '第一个故事（示例）' })
    for (const plain of [true, false]) {
      await page.goto('/')
      await expectImageCover(cover, plain)
      await expectImageCover(slip, plain)
      await expect(generated.locator('svg')).toBeVisible()
      await expect(generated.getByText('第一个故事（示例）')).toBeVisible()
      await cover.click()
      await expect(page.getByRole('button', { name: '开始新故事', exact: true })).toBeVisible()
      await expectImageCover(page.getByRole('main').getByRole('img', { name: '雾港来信' }), plain)

      await page.goto('/settings/reading')
      await expect(toggle).toBeChecked({ checked: plain })
      await toggle.click()
      await expect(toggle).toBeChecked({ checked: !plain })
      await page.reload()
      await expect(toggle).toBeChecked({ checked: !plain })
    }
  } finally {
    await request.patch('/api/v1/settings', {
      data: { prefer_original_cover: original.prefer_original_cover, onboarded: original.onboarded },
    })
    await request.delete(`/api/v1/saves/${save.id}`)
  }
})
