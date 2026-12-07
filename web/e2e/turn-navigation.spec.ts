import { expect, test } from '@playwright/test'
import type { Timeline, TimelineNode } from '../src/api/types'

test('侧边导航逐回合平滑翻页，收起后让出正文，阅读设置可完全隐藏入口', async ({ page, request }) => {
  const settings = '/api/v1/settings'
  const original = await request.get(settings).then((r) => r.json())
  expect(original.reading.turn_navigation).toBe(true)
  await request.patch(settings, { data: { onboarded: true, reading: { reduce_motion: 'off' } } })
  const { id } = await request.post('/api/v1/saves', { data: { work_id: 'aint.misty-harbor' } }).then((r) => r.json())
  const base = `/api/v1/saves/${id}`
  const timeline: Timeline = await request.get(`${base}/timeline`).then((r) => r.json())
  const opening = timeline.nodes.find((node) => node.kind === 'turn')!
  const nodes: TimelineNode[] = Array.from({ length: 7 }, (_, i) => ({
    ...opening,
    id: `turn-${i}`,
    turn_no: i,
    display: [{ t: 'text', markup: '沿着码头走。\n\n'.repeat(i > 4 ? 1 : 36) }],
  }))
  // 将历史拆成两页，末尾放两个很短的回合，覆盖自然滚动范围不足一屏的情况。
  await page.route(`**${base}/timeline?*`, (route) => {
    const older = new URL(route.request().url()).searchParams.has('before')
    return route.fulfill({ json: { ...timeline, nodes: older ? nodes.slice(0, 2) : nodes.slice(2), has_more: !older } })
  })
  const play = `/play/${id}`
  const nav = page.getByRole('navigation', { name: '回合快捷导航' })
  const up = nav.getByRole('button', { name: '向上跳到回合开头' })
  const down = nav.getByRole('button', { name: '向下跳到回合开头' })
  const atTurn = async (i: number) => {
    await expect
      .poll(() =>
        page
          .locator(`[data-turn="${i}"]`)
          .evaluate((el) =>
            Math.abs(el.getBoundingClientRect().top - el.closest('.reader-scroll')!.getBoundingClientRect().top - 40),
          ),
      )
      .toBeLessThanOrEqual(1)
  }
  try {
    await page.goto(play)
    const middle = page.locator('[data-turn="3"]')
    await expect(middle).toBeAttached()
    const expand = nav.getByRole('button', { name: '展开回合快捷导航' })
    if (await expand.isVisible()) await expand.click()
    await middle.evaluate((el) => {
      const scroll = el.closest('.reader-scroll')!
      scroll.scrollTop += el.getBoundingClientRect().top - scroll.getBoundingClientRect().top + 150
    })
    const immediateDistance = await up.evaluate((button: HTMLButtonElement) => {
      const scroll = document.querySelector('.reader-scroll')!
      const before = scroll.scrollTop
      button.click()
      return Math.abs(scroll.scrollTop - before)
    })
    expect(immediateDistance).toBeLessThanOrEqual(1)
    await atTurn(3)
    // 在同一帧连按，第二次仍然要前进；首屏已加载历史耗尽时自动向前翻页。
    await up.evaluate((button: HTMLButtonElement) => {
      button.click()
      button.click()
      button.click()
    })
    await atTurn(0)
    await down.click()
    await atTurn(1)
    await down.click()
    await atTurn(2)
    await down.evaluate((button: HTMLButtonElement) => {
      for (let i = 0; i < 4; i++) button.click()
    })
    await atTurn(6)
    await up.click()
    await atTurn(5)
    await nav.getByRole('button', { name: '收起回合快捷导航' }).click()
    await expect(nav.getByRole('button')).toHaveCount(1)
    await expect
      .poll(() =>
        nav.evaluate(
          (el) =>
            el.getBoundingClientRect().left -
            document.querySelector('.reader-scroll > .reader-column')!.getBoundingClientRect().right,
        ),
      )
      .toBeGreaterThanOrEqual(0)
    await page.reload()
    await nav.getByRole('button', { name: '展开回合快捷导航' }).click()
    await expect(up).toBeVisible()
    await page.goto('/settings/reading')
    const toggle = page.getByRole('switch', { name: '回合快捷导航' })
    await toggle.click()
    await expect(toggle).not.toBeChecked()
    await page.goto(play)
    await expect(middle).toBeAttached()
    await expect(nav).toHaveCount(0)
  } finally {
    await page.goto('/')
    await request.patch(settings, { data: { reading: original.reading, onboarded: original.onboarded } })
    await request.delete(base)
  }
})

test('导航跟随正文右侧留白，空间不足时贴边收起并保留宽屏偏好', async ({ page, request }, info) => {
  test.skip(info.project.name !== 'desktop')
  await request.patch('/api/v1/settings', { data: { onboarded: true } })
  const { id } = await request.post('/api/v1/saves', { data: { work_id: 'aint.misty-harbor' } }).then((r) => r.json())
  const nav = page.getByRole('navigation', { name: '回合快捷导航' })
  const expand = nav.getByRole('button', { name: '展开回合快捷导航' })
  const fold = nav.getByRole('button', { name: '收起回合快捷导航' })
  const geometry = () =>
    nav.evaluate((el) => {
      const column = document.querySelector('.reader-scroll > .reader-column')!
      return {
        textGap: Math.round(el.getBoundingClientRect().left - column.getBoundingClientRect().right),
        edgeGap: Math.round(column.parentElement!.getBoundingClientRect().right - el.getBoundingClientRect().right),
      }
    })
  const besideText = () => expect.poll(async () => (await geometry()).textGap).toBe(16)
  try {
    await page.setViewportSize({ width: 2500, height: 900 })
    await page.goto(`/play/${id}`)
    await expect(fold).toBeVisible()
    await besideText()
    await expect(fold.locator('svg')).toHaveCSS('rotate', '180deg')
    await fold.click()
    await expect(expand.locator('svg')).toHaveCSS('rotate', '0deg')
    await besideText()
    await page.setViewportSize({ width: 375, height: 800 })
    await expect(expand).toBeVisible()
    await expect.poll(async () => (await geometry()).edgeGap).toBe(0)
    expect((await geometry()).textGap).toBeGreaterThanOrEqual(0)
    await expect(expand.locator('svg')).toHaveCSS('rotate', '180deg')
    await expand.click()
    await expect(fold.locator('svg')).toHaveCSS('rotate', '0deg')
    await page.setViewportSize({ width: 2500, height: 900 })
    await expect(expand).toBeVisible()
    await besideText()
    await expand.click()

    // 固定窗口宽度，单独改变字号和版心宽度，两者都应触发重新定位。
    await page.setViewportSize({ width: 900, height: 800 })
    const root = page.locator('.work-root').first()
    await root.evaluate((el: HTMLElement) => {
      el.style.setProperty('--reading-width', '40em')
      el.style.setProperty('--reading-size', '18px')
    })
    await besideText()
    await root.evaluate((el: HTMLElement) => el.style.setProperty('--reading-size', '22px'))
    await expect(expand).toBeVisible()
    await expect.poll(async () => (await geometry()).edgeGap).toBe(0)
    await root.evaluate((el: HTMLElement) => el.style.setProperty('--reading-width', '32em'))
    await expect(fold).toBeVisible()
    await besideText()

    await page.setViewportSize({ width: 1220, height: 800 })
    await root.evaluate((el: HTMLElement) => el.style.setProperty('--reading-width', '34em'))
    await expect(expand).toBeVisible()
    await page.getByRole('button', { name: '回合目录', exact: true }).click()
    await expect(fold).toBeVisible()
    await besideText()
  } finally {
    await page.goto('/')
    await request.delete(`/api/v1/saves/${id}`)
  }
})
