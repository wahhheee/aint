import '@/i18n'
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'

import { hostAction } from '@/platform/bridge'
import { TransferGroup } from './TransferGroup'

vi.mock('@/platform/bridge', () => ({ hostAction: vi.fn(), tellHost: vi.fn(), appRoot: '/app' }))

afterEach(() => {
  cleanup()
  vi.resetAllMocks()
  vi.unstubAllGlobals()
})

const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }))
const fill = (label: string, value: string) => fireEvent.change(screen.getByLabelText(label), { target: { value } })
const submit = (name: string) => fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name }))
const summary = { created_at: 1, expanded_bytes: 100, works: 1, saves: 1, drafts: 0, nodes: 1, providers: 2 }

it('验证密码后才请求加密导出，取消包含密钥时不会降级为普通备份', async () => {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe = vi.fn()
      unobserve = vi.fn()
      disconnect = vi.fn()
    },
  )
  const action = vi.mocked(hostAction).mockResolvedValue('ok')
  render(<TransferGroup />)
  click('加密导出')
  fill('备份密码', '夜色下的邮局 123')
  fill('再次输入备份密码', '不同的密码')
  submit('加密导出')
  expect(action).not.toHaveBeenCalled()
  fill('再次输入备份密码', '夜色下的邮局 123')
  fireEvent.click(screen.getByRole('switch'))
  submit('加密导出')
  expect(action).toHaveBeenCalledWith(
    'backupEncrypted',
    JSON.stringify({ password: '夜色下的邮局 123', include_keys: false }),
  )
  expect(screen.queryByLabelText('备份密码')).toBeNull()
  await screen.findByRole('button', { name: '普通导出' })
})

it('同一份加密包可以重试解锁，取消后丢弃已解锁凭据，旧版密钥需主动勾选', async () => {
  const action = vi
    .mocked(hostAction)
    .mockResolvedValueOnce(JSON.stringify({ locked: true, token: 'locked' }))
    .mockRejectedValueOnce(new Error('解锁失败'))
    .mockResolvedValueOnce(JSON.stringify({ token: 'unlocked', key_count: 1, summary }))
    .mockResolvedValueOnce('')
    .mockResolvedValueOnce(JSON.stringify({ legacy: true, token: 'legacy', key_count: 1, summary }))
    .mockResolvedValueOnce('')
  render(<TransferGroup />)
  click('选择文件')
  await screen.findByLabelText('备份密码')
  fill('备份密码', '错误密码')
  submit('解锁备份')
  await screen.findByText('解锁失败')
  expect(screen.getByLabelText<HTMLInputElement>('备份密码').value).toBe('')
  fill('备份密码', '夜色下的邮局 123')
  submit('解锁备份')
  expect((await screen.findByRole('switch')).getAttribute('aria-checked')).toBe('true')
  click('取消')
  expect(action).toHaveBeenLastCalledWith('discard', 'unlocked')
  click('选择文件夹')
  const toggle = await screen.findByRole('switch')
  expect(toggle.getAttribute('aria-checked')).toBe('false')
  fireEvent.click(toggle)
  click('备份并替换')
  expect(action).toHaveBeenLastCalledWith('restore', JSON.stringify({ token: 'legacy', include_keys: true }))
  await screen.findByRole('button', { name: '选择文件夹' })
})
