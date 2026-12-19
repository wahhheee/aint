import { expect, test } from '@playwright/test'
import type { Timeline, TimelineNode } from '../src/api/types'

test('连续翻页可越过已载入历史，收起和禁用偏好可恢复', async ({ page, request }) => {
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
    await expect(page.locator(`[data-turn="${i}"] p`).first()).toBeInViewport()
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
    await up.click()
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
    await expect(up).toBeHidden()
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
