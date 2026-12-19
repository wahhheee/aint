import { spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

// 测试服务的生命周期比 globalTeardown 更长。等 Playwright 退出、SQLite 解除文件锁才清理。
const data = mkdtempSync(join(tmpdir(), 'aint-e2e-'))
try {
  const cli = fileURLToPath(import.meta.resolve('@playwright/test/cli'))
  const child = spawnSync(process.execPath, [cli, 'test', ...process.argv.slice(2)], {
    stdio: 'inherit',
    env: { ...process.env, AINT_E2E_DATA: data },
  })
  if (child.error) throw child.error
  process.exitCode = child.status ?? 1
} finally {
  rmSync(data, { recursive: true, force: true, maxRetries: 8, retryDelay: 150 })
}
