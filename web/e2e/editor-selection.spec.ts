import { expect, test } from '@playwright/test'

function readColor(el: Element, property: string) {
  const context = document.createElement('canvas').getContext('2d')!
  context.fillStyle = getComputedStyle(el).getPropertyValue(property)
  context.fillRect(0, 0, 1, 1)
  return Array.from(context.getImageData(0, 0, 1, 1).data).slice(0, 3)
}

function contrast(foreground: number[], background: number[]) {
  const luminance = (rgb: number[]) => {
    const [r, g, b] = rgb.map((n) => n / 255).map((n) => (n <= 0.04045 ? n / 12.92 : ((n + 0.055) / 1.055) ** 2.4))
    return 0.2126 * r + 0.7152 * g + 0.0722 * b
  }
  const a = luminance(foreground)
  const b = luminance(background)
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
}

for (const theme of ['light', 'dark'] as const) {
  test(`编辑器在${theme === 'dark' ? '深' : '浅'}色下区分选区与同词标记`, async ({ page, request, isMobile }) => {
    await request.patch('/api/v1/settings', { data: { onboarded: true, theme } })
    const draft = await request.post('/api/v1/drafts', { data: { title: '编辑器选区' } })
    await expect(draft).toBeOK()
    const { id } = await draft.json()
    await page.goto(`/edit/${id}`)
    if (isMobile) await page.getByRole('button', { name: '文件', exact: true }).click()
    await page.getByRole('button', { name: 'work.yaml', exact: true }).click()
    const content = page.locator('.cm-content[data-language="yaml"]')
    await expect(page.locator('html')).toHaveCSS('color-scheme', theme)
    await expect(page.getByRole('tab', { name: 'work.yaml' })).toHaveAttribute('aria-selected', 'true')
    const sample = 'features:\n  free_input: true\n  ooc: true\n  force_choices: true'
    await content.fill(sample)
    const line = content.locator('.cm-line').filter({ hasText: 'force_choices: true' })
    await content.press('Control+End')
    for (let i = 0; i < 4; i++) await content.press('Shift+ArrowLeft')
    const selected = line.locator('.cm-selectedText')
    await expect(selected).toHaveText('true')
    const match = content.locator('.cm-line').filter({ hasText: 'free_input:' }).locator('.cm-selectionMatch')
    await expect(match).toHaveText('true')
    await expect(match).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
    await expect(match).toHaveCSS('text-decoration-line', 'underline')
    const fill = await selected.evaluate(readColor, 'background-color')
    const ink = await selected.evaluate(readColor, 'color')
    expect(contrast(ink, fill)).toBeGreaterThanOrEqual(4.5)
    const paper = await page.locator('.cm-editor').evaluate(readColor, 'background-color')
    const separation = contrast(paper, fill)
    expect(separation).toBeGreaterThanOrEqual(1.5)
    expect(separation).toBeLessThan(3)
    const underline = await match.evaluate(readColor, 'text-decoration-color')
    expect(contrast(underline, paper)).toBeGreaterThanOrEqual(3)
    const layer = page.locator('.cm-selectionBackground').first()
    expect(await layer.evaluate(readColor, 'background-color')).toEqual(fill)

    await content.press('Shift+Home')
    const keyText = line.locator('.cm-selectedText').filter({ hasText: 'force_choices' })
    const keyInk = await keyText.evaluate(readColor, 'color')
    expect(keyInk).not.toEqual(ink)
    expect(contrast(keyInk, fill)).toBeGreaterThanOrEqual(4.5)
    await content.press('ArrowRight')
    await expect(content.locator('.cm-selectedText')).toHaveCount(0)
  })
}
