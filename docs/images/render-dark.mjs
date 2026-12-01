// 在仓库根目录运行 node docs/images/render-dark.mjs，按浅色原图生成 README 的深色版本。
import { readFile, writeFile } from 'node:fs/promises'

const palette = {
  ink: '#e6edf1',
  sub: '#bac7cd',
  branch: '#7e909e',
  rule: '#43515d',
  gold: '#e5b97a',
  green: '#83d1c1',
  violet: '#bcade1',
  soft: '#94a5ad',
  teal: '#84d7c2',
  plum: '#e0aed4',
  blue: '#9bc6ec',
}

for (const name of ['work-tree', 'reader-vfs', 'work-to-save']) {
  const source = await readFile(new URL(`./${name}.svg`, import.meta.url), 'utf8')
  const dark = source.replace(/(--([a-z]+):\s*)#[\da-f]{6}\b/gi, (_, declaration, key) => {
    if (!Object.hasOwn(palette, key)) throw new Error(`深色色板缺少 ${key}`)
    return declaration + palette[key]
  })
  const notice = `<!-- 由 ${name}.svg 与 render-dark.mjs 生成。 -->\n`
  await writeFile(new URL(`./${name}-dark.svg`, import.meta.url), notice + dark)
}
