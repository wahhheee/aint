import type { CompletionContext } from '@codemirror/autocomplete'
import { isMap, isSeq, parseDocument, LineCounter } from 'yaml'
import type { Entry, Inspection } from './api'
import guide from '../../../../skills/aint-work/references/format.md?raw'
import { marked } from 'marked'
import DOMPurify from 'dompurify'

interface Schema {
  properties?: Record<string, Schema>
  items?: Schema
  description?: string
  markdownEnumDescriptions?: string[]
  enum?: string[]
  additionalProperties?: Schema | boolean
  $ref?: string
  $defs?: Record<string, Schema>
  anyOf?: Schema[]
}

const schemas = import.meta.glob<Schema>('../../../../schemas/*.schema.json', { eager: true, import: 'default' })
const specs: Record<string, [string, string]> = {
  'work.yaml': ['work', 'work.yaml'],
  'state.yaml': ['state', 'state.yaml'],
  'assets.yaml': ['assets', '素材'],
  'ui/layout.yaml': ['layout', 'ui/layout.yaml 与面板'],
  'ui/theme.yaml': ['theme', 'ui/theme.yaml 与 custom.css'],
  'ui/markup.yaml': ['markup', 'ui/markup.yaml 样式标签'],
}

export function guideFor(path: string, info?: Inspection): [string, string] {
  if (specs[path]) return specs[path]
  if (info?.openings.some((o) => o.file === path)) return ['opening-frontmatter', '开场 `openings`']
  if (path === info?.narrator || path.startsWith('prompts/')) return ['', 'prompts/']
  if (path.startsWith('lore/')) return ['lore-frontmatter', 'lore/ 设定文档']
  if (path.startsWith('commands/')) return ['command-frontmatter', 'commands/ 命令']
  if (path.startsWith('memory/')) return ['memory-frontmatter', 'memory/']
  if (path.endsWith('.liquid')) return ['', 'Liquid 模板']
  if (path.endsWith('.css')) return ['', 'ui/theme.yaml 与 custom.css']
  if (path.startsWith('assets/')) return ['', '素材']

  return ['', '']
}

const chapters = guide.replaceAll('\r\n', '\n').split(/^## /m).slice(1)

export const guideChapters = chapters.map((c) => c.split('\n', 1)[0]).filter((name) => name !== '目录')

export function guideHTML(chapter: string) {
  if (!chapter) return ''
  let md = chapters.find((c) => c.startsWith(chapter + '\n')) ?? ''
  if (chapter.startsWith('开场'))
    md =
      chapters
        .find((c) => c.startsWith('work.yaml\n'))
        ?.split('### ' + chapter + '\n')[1]
        ?.split(/^### /m)[0] ?? ''
  else md = md.slice(md.indexOf('\n') + 1)

  return DOMPurify.sanitize(marked.parse(md, { async: false }), { FORBID_TAGS: ['a', 'img'] })
}

export function keyAt(text: string, position: number) {
  const line = text.slice(0, position).split('\n').pop() ?? ''
  const match = [...line.matchAll(/(?:^|[,{\s-])([\w-]+)\s*:/g)].pop()

  return match?.[1] ?? line.trim().match(/^[\w-]+/)?.[0] ?? ''
}

function schemaAt(root: Schema, parts: string[]) {
  let node: Schema | undefined = root
  for (const key of parts) {
    if (!node) return
    let next: Schema | undefined = node.items ?? node
    if (next.$ref) next = root.$defs?.[next.$ref.split('/').pop()!]
    next = next?.anyOf?.find((s) => s.properties) ?? next
    node =
      next?.properties?.[key] ??
      (typeof next?.additionalProperties === 'object' ? next.additionalProperties : undefined)
  }

  return node?.items ?? node
}

function yamlPath(text: string, pos: number) {
  const doc = parseDocument(text, { lineCounter: new LineCounter() })
  const parts: string[] = []
  let node = doc.contents
  while (node) {
    if (isSeq(node)) {
      node = node.items.find(
        (n) =>
          n &&
          typeof n === 'object' &&
          'range' in n &&
          Array.isArray(n.range) &&
          n.range[0] <= pos &&
          n.range[2] >= pos,
      ) as typeof node
      continue
    }
    if (!isMap(node)) break
    const pair = node.items.find(
      (p) =>
        p.value &&
        typeof p.value === 'object' &&
        'range' in p.value &&
        Array.isArray(p.value.range) &&
        p.value.range[0] <= pos &&
        p.value.range[2] >= pos,
    )
    if (!pair) break
    parts.push(String(pair.key))
    node = pair.value
  }

  return parts
}

export function completions(path: string, entries: Entry[], info: Inspection | undefined) {
  return (ctx: CompletionContext) => {
    const doc = ctx.state.doc.toString()
    const line = ctx.state.doc.lineAt(ctx.pos)
    const prefix = line.text.slice(0, ctx.pos - line.from)
    const link = ctx.matchBefore(/\[\[[^\]]*$/)
    if (link && path.startsWith('lore/'))
      return {
        from: link.from + 2,
        options: (info?.docs ?? []).map((d) => ({ label: d.id, detail: d.title, apply: d.id + ']]' })),
      }
    const [type] = guideFor(path, info)
    const schema = schemas['../../../../schemas/' + type + '.schema.json']
    if (!schema) return null
    const fm = doc.startsWith('---\n')
    const end = fm ? doc.indexOf('\n---', 4) : -1
    if (path.endsWith('.md') && (!fm || (end >= 0 && ctx.pos > end))) return null
    const word = ctx.matchBefore(/[\w./\u0080-\uFFFF-]*$/)
    const key = prefix.match(/([\w-]+)\s*:\s*[\w./\u0080-\uFFFF-]*$/)?.[1]
    let parts = yamlPath(fm ? doc.slice(4, end < 0 ? undefined : end) : doc, Math.max(0, ctx.pos - (fm ? 4 : 0)))
    if (key && parts.at(-1) === key) parts = parts.slice(0, -1)
    let node = schemaAt(schema, parts)
    const field = key ? node?.properties?.[key] : undefined
    let opts: string[]
    if (key) {
      opts =
        field?.enum ??
        (['file', 'template', 'instructions', 'path', 'custom_css', 'cover', 'image', 'avatar'].includes(key)
          ? entries.filter((e) => !e.directory).map((e) => e.path)
          : [])
    } else {
      node = node?.items ?? node
      opts = Object.keys(node?.properties ?? {})
      if (!ctx.explicit && !word?.text) return null
    }

    return {
      from: word?.from ?? ctx.pos,
      options: opts.map((label) => ({
        label,
        type: key ? 'value' : 'property',
        detail: key
          ? field?.markdownEnumDescriptions?.[field.enum?.indexOf(label) ?? -1]
          : node?.properties?.[label]?.description,
        apply: key ? label : label + ': ',
      })),
    }
  }
}
