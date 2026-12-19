import { hostAction, platform, tellHost } from './bridge'

const roles = ['ui', 'book', 'code'] as const
export type FontRole = (typeof roles)[number]
export type DesktopFont = { name: string; label: string }

export async function systemFonts() {
  return JSON.parse(await hostAction('fonts')) as DesktopFont[]
}

export function currentFont(role: FontRole): DesktopFont | null {
  try {
    const font = JSON.parse(localStorage.getItem('aint.font.' + role) ?? 'null') as DesktopFont | null
    if (font && typeof font.name === 'string' && typeof font.label === 'string') return font
  } catch {
    // 设备上的字体偏好损坏时照常启动。
  }
  return null
}

export function fontStack(role: FontRole, name?: string) {
  const fallback = `var(--system-${role})`
  return name ? `"${CSS.escape(name)}", ${fallback}` : fallback
}

function apply(role: FontRole, font: DesktopFont | null) {
  const style = document.documentElement.style
  if (font) style.setProperty('--font-' + role, fontStack(role, font.name))
  else style.removeProperty('--font-' + role)
  if (role === 'ui') tellHost('uiFont', font?.name)
}

export function setFont(role: FontRole, font: DesktopFont | null) {
  if (font) localStorage.setItem('aint.font.' + role, JSON.stringify(font))
  else localStorage.removeItem('aint.font.' + role)
  apply(role, font)
}

export function initFonts() {
  if (platform !== 'windows') return
  for (const role of roles) apply(role, currentFont(role))
}
