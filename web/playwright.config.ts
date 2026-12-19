import { defineConfig, devices } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

// Playwright 会为每个工作进程加载配置。只有启服时才应创建数据目录。
const data = process.env.AINT_E2E_DATA ?? join(tmpdir(), 'aint-e2e-' + randomUUID())

export default defineConfig({
  testDir: './e2e',
  globalSetup: './e2e/global-setup.ts',
  fullyParallel: false,
  workers: 1,
  timeout: 60000,
  use: { baseURL: 'http://127.0.0.1:5179', trace: { mode: 'retain-on-failure', screenshots: false } },
  projects: [
    {
      name: 'narrow',
      use: { ...devices['iPhone SE'], viewport: { width: 320, height: 740 }, defaultBrowserType: 'chromium' },
    },
    { name: 'desktop', use: { ...devices['Desktop Chrome'] } },
    { name: 'mobile', use: { ...devices['iPhone 13'], defaultBrowserType: 'chromium' } },
  ],
  webServer: [
    {
      command: `go run ./cmd/aint serve --data "${data}" --port 7879 --no-browser --fake-llm testdata/fake/m5.yaml`,
      cwd: '..',
      url: 'http://127.0.0.1:7879/api/v1/works',
      reuseExistingServer: false,
      timeout: 120000,
    },
    {
      command: 'pnpm dev --host 127.0.0.1 --port 5179 --strictPort',
      url: 'http://127.0.0.1:5179',
      env: { AINT_API: 'http://127.0.0.1:7879' },
      reuseExistingServer: false,
    },
  ],
})
