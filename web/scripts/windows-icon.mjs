// 用现有 Chromium 光栅化品牌 SVG，保留透明边缘。图标已随源码提交，仅修改设计时需要重建。
import { chromium } from '@playwright/test'
import { readFile, writeFile } from 'node:fs/promises'

// 在常用缩放比例下为 20 DIP 标题栏和 56 DIP 启动画面各提供一张像素对齐的图。
const windowSizes = [1, 1.25, 1.5, 1.75, 2, 2.5, 3].flatMap((scale) => [20 * scale, 56 * scale])
const sizes = [...new Set([256, 128, 96, 72, 64, 48, 40, 36, 32, 28, 24, 16, ...windowSizes])].sort((a, b) => b - a)
const source = await readFile(new URL('../public/favicon.svg', import.meta.url))
const browser = await chromium.launch()
try {
  const page = await browser.newPage()
  const images = await page.evaluate(
    async ({ svg, sizes }) => {
      const img = new Image()
      img.src = 'data:image/svg+xml;base64,' + svg
      await img.decode()
      return sizes.map((size) => {
        const large = document.createElement('canvas')
        large.width = large.height = size * 4
        large.getContext('2d').drawImage(img, 0, 0, large.width, large.height)
        const canvas = document.createElement('canvas')
        canvas.width = canvas.height = size
        const ctx = canvas.getContext('2d')
        ctx.imageSmoothingQuality = 'high'
        ctx.drawImage(large, 0, 0, size, size)
        return canvas.toDataURL('image/png').split(',')[1]
      })
    },
    { svg: source.toString('base64'), sizes },
  )
  const entries = images.map((s) => Buffer.from(s, 'base64'))
  // ICO 表项的宽高只有一个字节，256 像素用 0 表示。
  const header = Buffer.alloc(6 + 16 * sizes.length)
  header.writeUInt16LE(1, 2)
  header.writeUInt16LE(sizes.length, 4)
  let offset = header.length
  entries.forEach((png, i) => {
    const pos = 6 + 16 * i
    header[pos] = header[pos + 1] = sizes[i] % 256
    header.writeUInt16LE(1, pos + 4)
    header.writeUInt16LE(32, pos + 6)
    header.writeUInt32LE(png.length, pos + 8)
    header.writeUInt32LE(offset, pos + 12)
    offset += png.length
  })
  await writeFile(new URL('../../platform/windows/app.ico', import.meta.url), Buffer.concat([header, ...entries]))
} finally {
  await browser.close()
}
